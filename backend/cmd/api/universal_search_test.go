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

// TestUniversalSearch covers Phase 8C.2: grouped cross-entity results,
// typo tolerance (pg_trgm), eligibility gates (unapproved/synthetic never
// returned), autocomplete suggestions, and anonymous access.
func TestUniversalSearch(t *testing.T) {
	db, ownerID, _, customerID, _, businessID, businessBID, _, _, _, _ := newAPISecurityFixture(t)
	if _, err := db.Exec(`
		CREATE EXTENSION IF NOT EXISTS pg_trgm;
		CREATE TABLE IF NOT EXISTS business_hours(business_id UUID NOT NULL, weekday SMALLINT NOT NULL, opens_at TIME, closes_at TIME, is_closed BOOLEAN NOT NULL, UNIQUE(business_id,weekday));
		CREATE TABLE IF NOT EXISTS specializations(id UUID PRIMARY KEY DEFAULT gen_random_uuid(), slug TEXT NOT NULL UNIQUE, name_en TEXT NOT NULL DEFAULT '', name_or TEXT NOT NULL DEFAULT '');
		CREATE TABLE IF NOT EXISTS doctor_profiles(id UUID PRIMARY KEY DEFAULT gen_random_uuid(), user_id UUID NOT NULL, full_name TEXT NOT NULL, profile_photo_url TEXT, qualifications TEXT NOT NULL DEFAULT '', primary_specialization_id UUID NOT NULL REFERENCES specializations(id), verification_status TEXT NOT NULL DEFAULT 'pending', operational_status TEXT NOT NULL DEFAULT 'active', is_public_approved BOOLEAN NOT NULL DEFAULT false, experience_years INT, languages_spoken TEXT[] NOT NULL DEFAULT ARRAY[]::TEXT[]);
		CREATE TABLE IF NOT EXISTS doctor_locations(id UUID PRIMARY KEY DEFAULT gen_random_uuid(), doctor_id UUID NOT NULL REFERENCES doctor_profiles(id), business_id UUID NOT NULL, association_status TEXT NOT NULL DEFAULT 'approved', is_active BOOLEAN NOT NULL DEFAULT true);
		CREATE TABLE IF NOT EXISTS customer_preferences(user_id UUID PRIMARY KEY, favorite_categories TEXT[] NOT NULL DEFAULT ARRAY[]::TEXT[], personalization_opt_out BOOLEAN NOT NULL DEFAULT false, marketing_opt_in BOOLEAN NOT NULL DEFAULT false, quiet_hours JSONB NOT NULL DEFAULT '{}'::jsonb, created_at TIMESTAMPTZ NOT NULL DEFAULT now(), updated_at TIMESTAMPTZ NOT NULL DEFAULT now());
		CREATE TABLE IF NOT EXISTS customer_engagement_events(id UUID PRIMARY KEY DEFAULT gen_random_uuid(), user_id UUID NOT NULL, event_type TEXT NOT NULL, entity_type TEXT NOT NULL DEFAULT '', entity_id TEXT NOT NULL DEFAULT '', locality_id UUID, created_at TIMESTAMPTZ NOT NULL DEFAULT now());
	`); err != nil {
		t.Skipf("search test prerequisites unavailable (extension/tables): %v", err)
	}
	cfg := &config.Config{Env: "test", JWTSecret: "integration-test-secret-with-over-32-characters"}
	authSvc := auth.NewService(db, cfg)
	router := setupRouter(authSvc, nil, nil, nil, notifications.NewHub(db.DB), nil, nil)
	custTok := quoteTestToken(t, cfg.JWTSecret, customerID)

	call := func(path, token string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	groups := func(rec *httptest.ResponseRecorder) map[string][]map[string]interface{} {
		t.Helper()
		var env struct {
			Data map[string][]map[string]interface{} `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
			t.Fatal(err)
		}
		return env.Data
	}

	// Seed: product + services on approved businessA; hidden draft product.
	svcID := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO services(id,business_id,name,service_category_slug,is_active) VALUES($1,$2,'AC General Service','ac_repair',true)`, svcID, businessID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO products(business_id,name,price,currency,is_published,image_url,published_at) VALUES($1,'Air Conditioner 1.5 Ton',45990,'INR',true,'https://img.example/ac.jpg',now())`, businessID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO products(business_id,name,price,currency,is_published) VALUES($1,'Draft Hidden Product',1,'INR',false)`, businessID); err != nil {
		t.Fatal(err)
	}
	// Doctor: verified + public (visible) and unverified (hidden).
	var specID string
	if err := db.QueryRow(`INSERT INTO specializations(slug,name_en) VALUES('general_physician','General Physician') RETURNING id`).Scan(&specID); err != nil {
		t.Fatal(err)
	}
	docID := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO doctor_profiles(id,user_id,full_name,qualifications,primary_specialization_id,verification_status,operational_status,is_public_approved) VALUES($1,$2,'Dr. Visible Test','MBBS',$3,'verified','active',true)`, docID, ownerID, specID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO doctor_locations(doctor_id,business_id,association_status,is_active) VALUES($1,$2,'approved',true)`, docID, businessID); err != nil {
		t.Fatal(err)
	}
	hiddenDocID := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO doctor_profiles(id,user_id,full_name,qualifications,primary_specialization_id,verification_status,operational_status,is_public_approved) VALUES($1,$2,'Dr. Hidden Test','MBBS',$3,'pending','active',false)`, hiddenDocID, ownerID, specID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO doctor_locations(doctor_id,business_id,association_status,is_active) VALUES($1,$2,'approved',true)`, hiddenDocID, businessID); err != nil {
		t.Fatal(err)
	}
	_ = businessBID

	// Grouped results for "AC" (service legitimately contains AC; the
	// Air Conditioner product matches via word similarity on "Conditioner").
	rec := call("/api/v1/search?q=AC", custTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("search AC = %d: %s", rec.Code, rec.Body)
	}
	g := groups(rec)
	if len(g["services"]) == 0 {
		t.Fatalf("expected AC service in results: %s", rec.Body)
	}
	rec = call("/api/v1/search?q=Conditioner", custTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("search Conditioner = %d: %s", rec.Code, rec.Body)
	}
	g = groups(rec)
	if len(g["products"]) == 0 {
		t.Fatalf("expected Air Conditioner product in results: %s", rec.Body)
	}
	for _, p := range g["products"] {
		if strings.Contains(p["name"].(string), "Draft Hidden") {
			t.Fatalf("draft product leaked: %v", p)
		}
	}

	// Typo tolerance: "Plumer" style misspelling of a seeded name.
	rec = call("/api/v1/search?q=Conditoner", custTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("typo search = %d: %s", rec.Code, rec.Body)
	}
	g = groups(rec)
	foundTypo := false
	for _, p := range g["products"] {
		if strings.Contains(p["name"].(string), "Conditioner") {
			foundTypo = true
		}
	}
	if !foundTypo {
		t.Fatalf("typo tolerance failed for 'Conditoner': %s", rec.Body)
	}

	// Doctor eligibility: verified visible, unverified hidden.
	rec = call("/api/v1/search?q=Visible", custTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("doctor search = %d: %s", rec.Code, rec.Body)
	}
	g = groups(rec)
	if len(g["doctors"]) != 1 {
		t.Fatalf("expected exactly 1 visible doctor, got %d: %s", len(g["doctors"]), rec.Body)
	}
	rec = call("/api/v1/search?q=Hidden", custTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("hidden doctor search = %d: %s", rec.Code, rec.Body)
	}
	if g = groups(rec); len(g["doctors"]) != 0 {
		t.Fatalf("unverified doctor leaked: %v", g["doctors"])
	}

	// Anonymous search works (cold start).
	rec = call("/api/v1/search?q=AC", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("anonymous search = %d: %s", rec.Code, rec.Body)
	}

	// Empty query with no filters → empty groups, no error.
	rec = call("/api/v1/search", custTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("empty search = %d: %s", rec.Code, rec.Body)
	}

	// Validation.
	if rec := call("/api/v1/search?q="+strings.Repeat("a", 101), custTok); rec.Code != http.StatusBadRequest {
		t.Fatalf("oversized q = %d, want 400", rec.Code)
	}
	if rec := call("/api/v1/search?q=AC&lat=999", custTok); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad lat = %d, want 400", rec.Code)
	}

	// Suggestions: substring/prefix match returns service/product names.
	rec = call("/api/v1/search/suggestions?q=Conditioner", custTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("suggestions = %d: %s", rec.Code, rec.Body)
	}
	var sugEnv struct {
		Data []map[string]interface{} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &sugEnv); err != nil {
		t.Fatal(err)
	}
	if len(sugEnv.Data) == 0 {
		t.Fatalf("expected suggestions for Conditioner: %s", rec.Body)
	}
	foundKind := false
	for _, s := range sugEnv.Data {
		if s["kind"] == "service" || s["kind"] == "product" {
			foundKind = true
		}
	}
	if !foundKind {
		t.Fatalf("no service/product suggestion for Conditioner: %s", rec.Body)
	}

	// Short query → no DB suggestions (min length), no error.
	rec = call("/api/v1/search/suggestions?q=A", custTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("short suggestions = %d: %s", rec.Code, rec.Body)
	}
}
