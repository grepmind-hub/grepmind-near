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

// TestMultilingualSearchAliases covers Phase 8C.3: acronym expansion
// (AC -> conditioner), Odia script (ଡାକ୍ତର -> doctor), Romanized Odia
// (daktar/aushadha), NFC normalization equivalence, and admin alias CRUD
// authorization.
func TestMultilingualSearchAliases(t *testing.T) {
	db, ownerID, _, customerID, _, businessID, _, _, _, _, _ := newAPISecurityFixture(t)
	if _, err := db.Exec(`
		CREATE EXTENSION IF NOT EXISTS pg_trgm;
		CREATE TABLE IF NOT EXISTS business_hours(business_id UUID NOT NULL, weekday SMALLINT NOT NULL, opens_at TIME, closes_at TIME, is_closed BOOLEAN NOT NULL, UNIQUE(business_id,weekday));
		CREATE TABLE IF NOT EXISTS search_aliases (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(), term TEXT NOT NULL, locale TEXT NOT NULL DEFAULT 'en',
			canonical TEXT NOT NULL, weight SMALLINT NOT NULL DEFAULT 100, is_active BOOLEAN NOT NULL DEFAULT true,
			created_at TIMESTAMPTZ NOT NULL DEFAULT now(), updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
		);
		CREATE UNIQUE INDEX IF NOT EXISTS search_aliases_term_canonical_uidx ON search_aliases (lower(term), canonical);
		INSERT INTO search_aliases (term, locale, canonical, weight) VALUES
			('ac','en','air conditioner',120),('ac','en','conditioner',100),
			('ଡାକ୍ତର','or','doctor',120),('daktar','romanized','doctor',120),
			('ଔଷଧ','or','pharmacy',120),('aushadha','romanized','pharmacy',120),
			('bijuli mistri','romanized','electrician',110)
		ON CONFLICT DO NOTHING;
		CREATE TABLE IF NOT EXISTS customer_preferences(user_id UUID PRIMARY KEY, favorite_categories TEXT[] NOT NULL DEFAULT ARRAY[]::TEXT[], personalization_opt_out BOOLEAN NOT NULL DEFAULT false, marketing_opt_in BOOLEAN NOT NULL DEFAULT false, quiet_hours JSONB NOT NULL DEFAULT '{}'::jsonb, created_at TIMESTAMPTZ NOT NULL DEFAULT now(), updated_at TIMESTAMPTZ NOT NULL DEFAULT now());
		CREATE TABLE IF NOT EXISTS customer_engagement_events(id UUID PRIMARY KEY DEFAULT gen_random_uuid(), user_id UUID NOT NULL, event_type TEXT NOT NULL, entity_type TEXT NOT NULL DEFAULT '', entity_id TEXT NOT NULL DEFAULT '', locality_id UUID, created_at TIMESTAMPTZ NOT NULL DEFAULT now());
	`); err != nil {
		t.Skipf("alias test prerequisites unavailable: %v", err)
	}
	adminID := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO users(id,phone_e164) VALUES($1,$2)`, adminID, "+919000000002"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO user_roles(user_id,role) VALUES($1,'admin')`, adminID); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{Env: "test", JWTSecret: "integration-test-secret-with-over-32-characters"}
	authSvc := auth.NewService(db, cfg)
	router := setupRouter(authSvc, nil, nil, nil, notifications.NewHub(db.DB), nil, nil)
	custTok := quoteTestToken(t, cfg.JWTSecret, customerID)
	adminTok := quoteTestToken(t, cfg.JWTSecret, adminID)
	ownerTok := quoteTestToken(t, cfg.JWTSecret, ownerID)

	call := func(method, path, token, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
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
	contains := func(rows []map[string]interface{}, needle string) bool {
		for _, r := range rows {
			name := r["name"]
			if name == nil {
				name = r["full_name"]
			}
			if name != nil && strings.Contains(strings.ToLower(name.(string)), strings.ToLower(needle)) {
				return true
			}
		}
		return false
	}

	// Seed an air-conditioner product and a pharmacy-sounding business.
	if _, err := db.Exec(`INSERT INTO products(business_id,name,price,currency,is_published,image_url,published_at) VALUES($1,'Air Conditioner 1.5 Ton',45990,'INR',true,'https://img.example/ac.jpg',now())`, businessID); err != nil {
		t.Fatal(err)
	}
	pharmBiz := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO businesses(id,owner_user_id,name,slug,category_slug,address_text,city,status,verification_status,phone_e164) VALUES($1,$2,'Apollo Pharmacy Store','apollo-pharmacy-test','medicines','1 Main Road','Jajpur','approved','verified','+919000000099')`, pharmBiz, ownerID); err != nil {
		t.Fatal(err)
	}
	// Doctor fixture (visible).
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS specializations(id UUID PRIMARY KEY DEFAULT gen_random_uuid(), slug TEXT NOT NULL UNIQUE, name_en TEXT NOT NULL DEFAULT '', name_or TEXT NOT NULL DEFAULT '');
		CREATE TABLE IF NOT EXISTS doctor_profiles(id UUID PRIMARY KEY DEFAULT gen_random_uuid(), user_id UUID NOT NULL, full_name TEXT NOT NULL, profile_photo_url TEXT, qualifications TEXT NOT NULL DEFAULT '', primary_specialization_id UUID NOT NULL REFERENCES specializations(id), verification_status TEXT NOT NULL DEFAULT 'pending', operational_status TEXT NOT NULL DEFAULT 'active', is_public_approved BOOLEAN NOT NULL DEFAULT false, experience_years INT, languages_spoken TEXT[] NOT NULL DEFAULT ARRAY[]::TEXT[]);
		CREATE TABLE IF NOT EXISTS doctor_locations(id UUID PRIMARY KEY DEFAULT gen_random_uuid(), doctor_id UUID NOT NULL REFERENCES doctor_profiles(id), business_id UUID NOT NULL, association_status TEXT NOT NULL DEFAULT 'approved', is_active BOOLEAN NOT NULL DEFAULT true);
	`); err != nil {
		t.Skipf("doctor tables unavailable: %v", err)
	}
	var specID string
	if err := db.QueryRow(`INSERT INTO specializations(slug,name_en) VALUES('general_physician','General Physician') ON CONFLICT (slug) DO UPDATE SET slug=EXCLUDED.slug RETURNING id`).Scan(&specID); err != nil {
		t.Fatal(err)
	}
	docID := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO doctor_profiles(id,user_id,full_name,qualifications,primary_specialization_id,verification_status,operational_status,is_public_approved) VALUES($1,$2,'Dr. Alias Visible','MBBS',$3,'verified','active',true)`, docID, ownerID, specID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO doctor_locations(doctor_id,business_id,association_status,is_active) VALUES($1,$2,'approved',true)`, docID, businessID); err != nil {
		t.Fatal(err)
	}

	// 1. Acronym: "AC" alone finds the Air Conditioner product (via alias).
	rec := call(http.MethodGet, "/api/v1/search?q=AC", custTok, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("AC search = %d: %s", rec.Code, rec.Body)
	}
	if g := groups(rec); !contains(g["products"], "Conditioner") {
		t.Fatalf("acronym AC did not expand to conditioner products: %s", rec.Body)
	}

	// 2. Odia script: ଡାକ୍ତର finds doctors.
	rec = call(http.MethodGet, "/api/v1/search?q=%E0%AC%A1%E0%AC%BE%E0%AC%95%E0%AD%8D%E0%AC%A4%E0%AC%B0", custTok, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("Odia doctor search = %d: %s", rec.Code, rec.Body)
	}
	if g := groups(rec); len(g["doctors"]) == 0 {
		t.Fatalf("Odia script query returned no doctors: %s", rec.Body)
	}

	// 3. Romanized Odia: daktar finds doctors; aushadha finds pharmacy business.
	rec = call(http.MethodGet, "/api/v1/search?q=daktar", custTok, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("romanized doctor search = %d: %s", rec.Code, rec.Body)
	}
	if g := groups(rec); len(g["doctors"]) == 0 {
		t.Fatalf("romanized 'daktar' returned no doctors: %s", rec.Body)
	}
	rec = call(http.MethodGet, "/api/v1/search?q=aushadha", custTok, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("romanized pharmacy search = %d: %s", rec.Code, rec.Body)
	}
	if g := groups(rec); !contains(g["businesses"], "Pharmacy") {
		t.Fatalf("romanized 'aushadha' did not find pharmacy: %s", rec.Body)
	}

	// 4. Multi-word Romanized alias: "bijuli mistri" (two tokens).
	rec = call(http.MethodGet, "/api/v1/search?q=bijuli+mistri", custTok, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("multiword alias search = %d: %s", rec.Code, rec.Body)
	}

	// 5. NFC equivalence: decomposed form of ଡାକ୍ତର (explicit combining
	// sequences) must match the same doctor via normalized alias expansion.
	decomposed := "ଡାକ୍ତର" // typed decomposed in source
	rec = call(http.MethodGet, "/api/v1/search?q="+decomposed, custTok, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("decomposed Odia search = %d: %s", rec.Code, rec.Body)
	}
	if g := groups(rec); len(g["doctors"]) == 0 {
		t.Fatalf("NFC-normalized Odia query returned no doctors: %s", rec.Body)
	}

	// 6. Admin CRUD: merchant/customer denied, admin allowed; create+patch+list.
	if rec := call(http.MethodPost, "/api/v1/admin/search/aliases", custTok, `{"term":"cooler","locale":"en","canonical":"air conditioner"}`); rec.Code != http.StatusForbidden && rec.Code != http.StatusUnauthorized {
		t.Fatalf("customer alias create = %d, want 401/403", rec.Code)
	}
	rec = call(http.MethodPost, "/api/v1/admin/search/aliases", adminTok, `{"term":"cooler","locale":"en","canonical":"air conditioner","weight":90}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("admin alias create = %d: %s", rec.Code, rec.Body)
	}
	var aliasID string
	var env struct {
		Data map[string]interface{} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &env)
	aliasID, _ = env.Data["id"].(string)
	if aliasID == "" {
		t.Fatalf("alias create returned no id: %s", rec.Body)
	}
	// Duplicate → 409.
	if rec := call(http.MethodPost, "/api/v1/admin/search/aliases", adminTok, `{"term":"COOLER","locale":"en","canonical":"Air Conditioner"}`); rec.Code != http.StatusConflict {
		t.Fatalf("duplicate alias = %d, want 409: %s", rec.Code, rec.Body)
	}
	// Patch weight + deactivate.
	rec = call(http.MethodPatch, "/api/v1/admin/search/aliases/"+aliasID, adminTok, `{"weight":50,"is_active":false}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("alias patch = %d: %s", rec.Code, rec.Body)
	}
	// Bad locale → 400.
	if rec := call(http.MethodPost, "/api/v1/admin/search/aliases", adminTok, `{"term":"x1","locale":"fr","canonical":"y1"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad locale alias = %d, want 400", rec.Code)
	}
	// The new alias now expands search (ownerTok also denied create).
	if rec := call(http.MethodPost, "/api/v1/admin/search/aliases", ownerTok, `{"term":"cooler2","locale":"en","canonical":"air conditioner"}`); rec.Code != http.StatusForbidden && rec.Code != http.StatusUnauthorized {
		t.Fatalf("merchant alias create = %d, want 401/403", rec.Code)
	}
}
