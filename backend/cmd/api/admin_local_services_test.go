package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"grepmind-near/backend/internal/auth"
	"grepmind-near/backend/internal/notifications"
	"grepmind-near/backend/pkg/config"
)

// TestAdminLocalServices covers Phase 8B.9 admin read endpoints: overview
// aggregates, request/quotation/review/professional lists, status filters,
// and the admin-only authorization boundary.
func TestAdminLocalServices(t *testing.T) {
	db, ownerID, _, customerID, _, businessID, _, _, _, _, _ := newAPISecurityFixture(t)

	adminID := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO users(id,phone_e164) VALUES($1,$2)`, adminID, "+919000000001"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO user_roles(user_id,role) VALUES($1,'admin')`, adminID); err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{Env: "test", JWTSecret: "integration-test-secret-with-over-32-characters"}
	authSvc := auth.NewService(db, cfg)
	router := setupRouter(authSvc, nil, nil, nil, notifications.NewHub(db.DB), nil, nil)
	adminTok := quoteTestToken(t, cfg.JWTSecret, adminID)
	ownerTok := quoteTestToken(t, cfg.JWTSecret, ownerID)
	custTok := quoteTestToken(t, cfg.JWTSecret, customerID)

	get := func(path, token string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	newService := func(category string) string {
		t.Helper()
		var id string
		if err := db.QueryRow(`
			INSERT INTO services (id, business_id, name, service_category_slug, is_active)
			VALUES ($1,$2,$3,$4,true) RETURNING id
		`, uuid.NewString(), businessID, "Fixture "+category+" service", category).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	electricianSvc := newService("electrician")
	plumberSvc := newService("plumber")

	newReq := func(status, refCode, serviceID string) string {
		t.Helper()
		var id string
		var ref, svc interface{}
		if refCode != "" {
			ref = refCode
		}
		if serviceID != "" {
			svc = serviceID
		}
		if err := db.QueryRow(`
			INSERT INTO service_requests (customer_user_id, business_id, service_id, description, status, reference_code)
			VALUES ($1,$2,$3,'AC not cooling',$4,$5) RETURNING id
		`, customerID, businessID, svc, status, ref).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}

	completedReq := newReq("completed", "GN-ADM-1", electricianSvc)
	inProgressReq := newReq("in_progress", "GN-ADM-2", electricianSvc)
	_ = newReq("disputed", "", plumberSvc)
	// Legacy rows (pre-8B) can carry a NULL description — the list must
	// still render them instead of failing the whole scan.
	var nullDescReq string
	if err := db.QueryRow(`
		INSERT INTO service_requests (customer_user_id, business_id, service_id, description, status, reference_code)
		VALUES ($1,$2,$3,NULL,'requested','GN-ADM-NULL') RETURNING id
	`, customerID, businessID, electricianSvc).Scan(&nullDescReq); err != nil {
		t.Fatal(err)
	}

	if _, err := db.Exec(`
		INSERT INTO service_quotations (request_id, business_id, version, status, total_minor, payment_disclosure, submitted_at)
		VALUES ($1,$2,1,'submitted',125000,'Pay directly',now())
	`, inProgressReq, businessID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
		INSERT INTO service_quotations (request_id, business_id, version, status, total_minor, payment_disclosure, submitted_at, approved_at, approved_by, approved_snapshot)
		VALUES ($1,$2,1,'approved',90000,'Pay directly',now(),now(),$3,'[]'::jsonb)
	`, completedReq, businessID, customerID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
		INSERT INTO service_request_reviews (request_id, business_id, customer_user_id, rating, comment)
		VALUES ($1,$2,$3,5,'Great work')
	`, completedReq, businessID, customerID); err != nil {
		t.Fatal(err)
	}

	// Authorization: anonymous + non-admin are denied before any data.
	for name, tok := range map[string]string{
		"anonymous": "",
		"merchant":  ownerTok,
		"customer":  custTok,
	} {
		if rec := get("/api/v1/admin/local-services/overview", tok); rec.Code != http.StatusForbidden && rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s overview = %d, want 401/403", name, rec.Code)
		}
	}

	// Overview aggregates real data.
	rec := get("/api/v1/admin/local-services/overview", adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("overview = %d: %s", rec.Code, rec.Body)
	}
	var overviewEnvelope struct {
		Data map[string]interface{} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &overviewEnvelope); err != nil {
		t.Fatal(err)
	}
	data := overviewEnvelope.Data
	if data["completed_requests"].(float64) != 1 {
		t.Fatalf("completed_requests=%v, want 1", data["completed_requests"])
	}
	if data["disputed_requests"].(float64) != 1 {
		t.Fatalf("disputed_requests=%v, want 1", data["disputed_requests"])
	}
	if data["total_requests"].(float64) < 3 {
		t.Fatalf("total_requests=%v, want at least 3 (includes fixture requests)", data["total_requests"])
	}
	if data["reviews_count"].(float64) != 1 {
		t.Fatalf("reviews_count=%v, want 1", data["reviews_count"])
	}
	if data["quotations_awaiting"].(float64) != 1 {
		t.Fatalf("quotations_awaiting=%v, want 1", data["quotations_awaiting"])
	}
	byCategory := data["requests_by_category"].([]interface{})
	foundElectrician := false
	for _, c := range byCategory {
		m := c.(map[string]interface{})
		if m["category"] == "electrician" && m["count"].(float64) == 3 {
			foundElectrician = true
		}
	}
	if !foundElectrician {
		t.Fatalf("requests_by_category missing electrician count 3: %v", byCategory)
	}

	// Requests list + status filter.
	rec = get("/api/v1/admin/local-services/requests?status=completed", adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("completed requests = %d: %s", rec.Code, rec.Body)
	}
	if !strings.Contains(rec.Body.String(), `"reference_code":"GN-ADM-1"`) {
		t.Fatalf("completed list missing GN-ADM-1: %s", rec.Body)
	}
	if strings.Contains(rec.Body.String(), "GN-ADM-2") {
		t.Fatalf("status filter leaked non-completed request: %s", rec.Body)
	}
	rec = get("/api/v1/admin/local-services/requests", adminTok)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "GN-ADM-2") {
		t.Fatalf("all requests missing GN-ADM-2: %d %s", rec.Code, rec.Body)
	}
	if !strings.Contains(rec.Body.String(), "GN-ADM-NULL") {
		t.Fatalf("requests list dropped NULL-description row: %s", rec.Body)
	}

	// Quotations list + status filter.
	rec = get("/api/v1/admin/local-services/quotations?status=submitted", adminTok)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"total_minor":125000`) {
		t.Fatalf("submitted quotations wrong: %d %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), `"total_minor":90000`) {
		t.Fatalf("quotation status filter leaked approved quote: %s", rec.Body)
	}

	// Reviews list.
	rec = get("/api/v1/admin/local-services/reviews", adminTok)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Great work") {
		t.Fatalf("reviews wrong: %d %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), customerID) {
		t.Fatalf("reviews leaked customer identity: %s", rec.Body)
	}

	// Professionals list (fixture inserts one profile for businessA).
	rec = get("/api/v1/admin/local-services/professionals", adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("professionals = %d: %s", rec.Code, rec.Body)
	}
	if !strings.Contains(rec.Body.String(), `"provider_type":"independent"`) {
		t.Fatalf("professionals missing fixture provider: %s", rec.Body)
	}
}
