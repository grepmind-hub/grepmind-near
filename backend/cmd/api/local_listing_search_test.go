package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"grepmind-near/backend/internal/auth"
	"grepmind-near/backend/internal/discovery"
	"grepmind-near/backend/internal/moderation"
	"grepmind-near/backend/internal/notifications"
	"grepmind-near/backend/internal/operations"
	"grepmind-near/backend/internal/platformcommerce"
	"grepmind-near/backend/pkg/config"
)

func TestLocalListingSearch(t *testing.T) {
	db, _, _, _, _, shop, outside, _, _, _, _ := newAPISecurityFixture(t)
	if _, err := db.Exec(`ALTER TABLE businesses ADD COLUMN IF NOT EXISTS is_synthetic boolean NOT NULL DEFAULT false`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE businesses SET name='Rice Shop', category_slug='grocery', delivery_enabled=true,
		city=CASE WHEN id=$1 THEN 'Jajpur' ELSE 'Cuttack' END,
		locality=CASE WHEN id=$1 THEN 'Chhatia' ELSE 'Kuanpal' END WHERE id IN ($1,$2)`, shop, outside); err != nil {
		t.Fatal(err)
	}
	product := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO products(id,business_id,name,price,is_published)
		VALUES($1,$2,'Basmati Rice',120,true), (gen_random_uuid(),$2,'Draft Rice',140,false),
		(gen_random_uuid(),$3,'Kuanpal Rice',200,true)`, product, shop, outside); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO services(id,business_id,name,is_active)
		VALUES(gen_random_uuid(),$1,'Rice catering',true),(gen_random_uuid(),$1,'Inactive rice catering',false)`, shop); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{Env: "test"}
	svc := discovery.NewService(db, cfg)
	router := setupRouter(auth.NewService(db, cfg), svc, moderation.NewService(db, cfg), nil,
		notifications.NewHub(db.DB), operations.NewService(db), platformcommerce.NewService(db))
	anonymous := httptest.NewRecorder()
	router.ServeHTTP(anonymous, httptest.NewRequest(http.MethodGet, "/api/v1/admin/businesses/"+shop+"/listing-visibility", nil))
	if anonymous.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous listing visibility returned %d", anonymous.Code)
	}
	type listing struct {
		ID         string `json:"id"`
		Name       string `json:"name"`
		Kind       string `json:"kind"`
		Visibility string `json:"visibility"`
		Orderable  bool   `json:"ordering_enabled"`
	}
	get := func(handler http.HandlerFunc, path string) []listing {
		t.Helper()
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.SetPathValue("id", shop)
		handler(w, req)
		var page struct{ Data []listing }
		if err := json.Unmarshal(w.Body.Bytes(), &page); w.Code != 200 || err != nil {
			t.Fatalf("GET %s returned %d: %s (decode: %v)", path, w.Code, w.Body.String(), err)
		}
		return page.Data
	}
	chhatia := get(router.ServeHTTP, "/api/v1/discovery/search?city=jajpur&locality=chhatia&q=rice")
	if len(chhatia) != 3 {
		t.Fatalf("expected local shop, product and service: %+v", chhatia)
	}
	found := false
	for _, item := range chhatia {
		if item.ID == product && item.Kind == "product" && item.Orderable {
			found = true
		}
	}
	if !found {
		t.Fatalf("orderable product missing: %+v", chhatia)
	}
	kuanpal := get(router.ServeHTTP, "/api/v1/discovery/search?city=Cuttack&locality=Kuanpal&q=rice&kind=product")
	if len(kuanpal) != 1 || kuanpal[0].Name != "Kuanpal Rice" {
		t.Fatalf("unexpected Kuanpal products: %+v", kuanpal)
	}
	admin := get(svc.AdminLocalListingVisibility, "/?q=rice")
	reasons := map[string]string{}
	for _, item := range admin {
		reasons[item.Name] = item.Visibility
	}
	if reasons["Draft Rice"] != "draft" || reasons["Inactive rice catering"] != "inactive_service" ||
		reasons["Basmati Rice"] != "visible" {
		t.Fatalf("invalid visibility reasons: %+v", reasons)
	}
	mismatch := get(svc.AdminLocalListingVisibility, "/?city=Cuttack&locality=Kuanpal&kind=shop")
	if len(mismatch) != 1 || mismatch[0].Visibility != "locality_mismatch" {
		t.Fatalf("wrong-area visibility: %+v", mismatch)
	}
}
