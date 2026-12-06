package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v4"
	"github.com/google/uuid"
	"grepmind-near/backend/internal/auth"
	"grepmind-near/backend/internal/discovery"
	"grepmind-near/backend/pkg/config"
)

func TestAdminMerchantCatalog(t *testing.T) {
	db, adminID, _, customer, _, businessA, businessB, productID, _, _, _ := newAPISecurityFixture(t)
	// The shared fixture predates the public catalog's food and synthetic flags.
	if _, err := db.Exec(`ALTER TABLE businesses ADD COLUMN IF NOT EXISTS is_synthetic BOOLEAN NOT NULL DEFAULT false;
		ALTER TABLE products ADD COLUMN food_category TEXT, ADD COLUMN preparation_time_min INT`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO user_roles(user_id,role) VALUES($1,'admin')`, adminID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE products SET inventory_mode='finite',available_quantity=3,stock_status='in_stock' WHERE id=$1`, productID); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{Env: "test", JWTSecret: "isolated-merchant-catalog-fixture-secret"}
	mux := http.NewServeMux()
	registerAdminMerchantCatalog(mux, auth.NewService(db, cfg))
	mux.HandleFunc("GET /api/v1/businesses/{id}/products", discovery.NewService(db, cfg).ListProducts)
	creationKey := uuid.NewString()
	call := func(method, path, user, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if method == http.MethodPost {
			r.Header.Set("Idempotency-Key", creationKey)
		}
		if user != "" {
			claims := jwt.RegisteredClaims{Subject: user, Issuer: "grepmind-near", IssuedAt: jwt.NewNumericDate(time.Now()), ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute))}
			token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(cfg.JWTSecret))
			if err != nil {
				t.Fatal(err)
			}
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: got %d, want %d. %s", method, path, w.Code, want, w.Body.String())
		}
		return w
	}
	path := func(id string) string { return "/api/v1/admin/businesses/" + id + "/products" }
	productPath := path(businessB) + "/" + productID
	call(http.MethodGet, path(businessB), "", "", http.StatusUnauthorized)
	call(http.MethodGet, path(businessB), customer, "", http.StatusForbidden)
	call(http.MethodPatch, productPath, customer, "{}", http.StatusForbidden)
	var listed struct{ Data []adminMerchantProduct }
	err := json.Unmarshal(call(http.MethodGet, path(businessB), adminID, "", http.StatusOK).Body.Bytes(), &listed)
	if err != nil || len(listed.Data) != 1 || listed.Data[0].ID != productID {
		t.Fatalf("unexpected catalog: %v, %+v", err, listed)
	}
	version := listed.Data[0].UpdatedAt.Format(time.RFC3339Nano)
	change := fmt.Sprintf(`{"updated_at":%q,"name":"Revised B product","price":120.25,"available_quantity":0,"is_published":true}`, version)
	call(http.MethodPatch, path(businessA)+"/"+productID, adminID, change, http.StatusNotFound)
	call(http.MethodPatch, productPath, adminID, fmt.Sprintf(`{"updated_at":%q,"stock_status":"unknown"}`, version), http.StatusBadRequest)
	var saved struct{ Data adminMerchantProduct }
	err = json.Unmarshal(call(http.MethodPatch, productPath, adminID, change, http.StatusOK).Body.Bytes(), &saved)
	got := saved.Data
	if err != nil || got.ID != productID || got.Name != "Revised B product" || got.Price == nil || *got.Price != 120.25 ||
		got.AvailableQuantity == nil || *got.AvailableQuantity != 0 || got.StockStatus != "out_of_stock" || !got.IsPublished {
		t.Fatalf("unexpected product: %v, %+v", err, got)
	}
	call(http.MethodPatch, productPath, adminID, change, http.StatusConflict)
	call(http.MethodPatch, productPath, adminID, fmt.Sprintf(`{"updated_at":%q}`, got.UpdatedAt.Format(time.RFC3339Nano)), http.StatusOK)
	var before, after string
	err = db.QueryRowx(`SELECT reason::jsonb->'before'->>'name',reason::jsonb->'after'->>'name'
		FROM audit_logs WHERE actor_user_id=$1 AND target_id=$2 AND action='merchant_catalog.product_updated'`, adminID, productID).Scan(&before, &after)
	if err != nil || before != "B product" || after != got.Name {
		t.Fatalf("audit mismatch: %v, %q -> %q", err, before, after)
	}
	var auditCount int
	if err := db.Get(&auditCount, `SELECT count(*) FROM audit_logs WHERE target_id=$1`, productID); err != nil || auditCount != 1 {
		t.Fatalf("audit events=%d, err=%v", auditCount, err)
	}
	var name, status string
	var published bool
	if err := db.QueryRowx(`SELECT name,stock_status,is_published FROM products WHERE id=$1 AND business_id=$2`, productID, businessB).Scan(&name, &status, &published); err != nil || name != got.Name || status != "out_of_stock" || !published {
		t.Fatalf("stored merchant product mismatch: %q, %q, %t, %v", name, status, published, err)
	}
	publicPath := "/api/v1/businesses/" + businessB + "/products"
	if response := call(http.MethodGet, publicPath, "", "", http.StatusOK); !strings.Contains(response.Body.String(), got.Name) {
		t.Fatalf("public catalog did not contain the updated product: %s", response.Body.String())
	}
	call(http.MethodPatch, productPath, adminID, fmt.Sprintf(`{"updated_at":%q,"is_published":false}`, got.UpdatedAt.Format(time.RFC3339Nano)), http.StatusOK)
	if response := call(http.MethodGet, publicPath, "", "", http.StatusOK); strings.Contains(response.Body.String(), productID) {
		t.Fatalf("hidden product remained public: %s", response.Body.String())
	}

	body := `{"name":"New Rice","price":150.25,"inventory_mode":"finite","available_quantity":8}`
	call(http.MethodPost, path(businessA), customer, body, http.StatusForbidden)
	call(http.MethodPost, path(businessA), adminID, `{"name":"New Rice","inventory_mode":"finite"}`, http.StatusBadRequest)
	err = json.Unmarshal(call(http.MethodPost, path(businessA), adminID, body, http.StatusCreated).Body.Bytes(), &saved)
	created := saved.Data
	if err != nil || created.ID != creationKey || created.Name != "New Rice" || created.IsPublished || created.StockStatus != "in_stock" ||
		created.AvailableQuantity == nil || *created.AvailableQuantity != 8 {
		t.Fatalf("unexpected created product: %v, %+v", err, created)
	}
	call(http.MethodPost, path(businessA), adminID, body, http.StatusOK)
	call(http.MethodPost, path(businessB), adminID, body, http.StatusConflict)
	call(http.MethodPost, path(businessA), adminID, `{"name":"Different Rice"}`, http.StatusConflict)
	if err := db.Get(&auditCount, `SELECT count(*) FROM audit_logs WHERE target_id=$1 AND action='merchant_catalog.product_created'
		AND actor_user_id=$2 AND reason::jsonb->>'business_id'=$3`, created.ID, adminID, businessA); err != nil || auditCount != 1 {
		t.Fatalf("product creation audit events=%d, err=%v", auditCount, err)
	}
	merchantAProducts := "/api/v1/businesses/" + businessA + "/products"
	if response := call(http.MethodGet, merchantAProducts, "", "", http.StatusOK); strings.Contains(response.Body.String(), created.ID) {
		t.Fatal("new hidden product appeared in the public catalog")
	}
	call(http.MethodPatch, path(businessA)+"/"+created.ID, adminID, fmt.Sprintf(`{"updated_at":%q,"is_published":true}`, created.UpdatedAt.Format(time.RFC3339Nano)), http.StatusOK)
	if response := call(http.MethodGet, merchantAProducts, "", "", http.StatusOK); !strings.Contains(response.Body.String(), created.ID) {
		t.Fatal("new product was missing from the correct public catalog after publishing")
	}
}
