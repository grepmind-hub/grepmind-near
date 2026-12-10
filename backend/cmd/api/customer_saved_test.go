package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"grepmind-near/backend/internal/auth"
	"grepmind-near/backend/internal/discovery"
	"grepmind-near/backend/internal/notifications"
	"grepmind-near/backend/pkg/config"
)

// TestCustomerSavedItemsFollowsRecentlyViewed covers Phase 8C.7: typed
// saves with eligibility validation, legacy favorites dual-write in both
// directions, follows toggle, recently-viewed list/single-remove/clear,
// opt-out behavior, and cross-account isolation.
func TestCustomerSavedItemsFollowsRecentlyViewed(t *testing.T) {
	db, _, _, customerA, customerB, businessID, _, _, _, _, _ := newAPISecurityFixture(t)
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS customer_preferences(user_id UUID PRIMARY KEY, favorite_categories TEXT[] NOT NULL DEFAULT ARRAY[]::TEXT[], personalization_opt_out BOOLEAN NOT NULL DEFAULT false, marketing_opt_in BOOLEAN NOT NULL DEFAULT false, quiet_hours JSONB NOT NULL DEFAULT '{}'::jsonb, created_at TIMESTAMPTZ NOT NULL DEFAULT now(), updated_at TIMESTAMPTZ NOT NULL DEFAULT now());
		CREATE TABLE IF NOT EXISTS customer_engagement_events(id UUID PRIMARY KEY DEFAULT gen_random_uuid(), user_id UUID NOT NULL, event_type TEXT NOT NULL, entity_type TEXT NOT NULL DEFAULT '', entity_id TEXT NOT NULL DEFAULT '', locality_id UUID, created_at TIMESTAMPTZ NOT NULL DEFAULT now());
		CREATE TABLE IF NOT EXISTS customer_saved_items(user_id UUID NOT NULL, entity_type TEXT NOT NULL, entity_id TEXT NOT NULL, business_id UUID, created_at TIMESTAMPTZ NOT NULL DEFAULT now(), PRIMARY KEY (user_id, entity_type, entity_id));
		CREATE TABLE IF NOT EXISTS customer_follows(user_id UUID NOT NULL, business_id UUID NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT now(), PRIMARY KEY (user_id, business_id));
		CREATE TABLE IF NOT EXISTS favorites(user_id UUID NOT NULL, business_id UUID NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT now(), PRIMARY KEY (user_id, business_id));
		CREATE TABLE IF NOT EXISTS specializations(id UUID PRIMARY KEY DEFAULT gen_random_uuid(), name_en TEXT NOT NULL DEFAULT '');
		CREATE TABLE IF NOT EXISTS doctor_profiles(id UUID PRIMARY KEY DEFAULT gen_random_uuid(), full_name TEXT NOT NULL, qualifications TEXT NOT NULL DEFAULT '', profile_photo_url TEXT, primary_specialization_id UUID NOT NULL, verification_status TEXT NOT NULL DEFAULT 'pending_verification', operational_status TEXT NOT NULL DEFAULT 'active', is_public_approved BOOLEAN NOT NULL DEFAULT false);
		CREATE TABLE IF NOT EXISTS doctor_locations(id UUID PRIMARY KEY DEFAULT gen_random_uuid(), doctor_id UUID NOT NULL, business_id UUID NOT NULL, location_type TEXT NOT NULL DEFAULT 'clinic', consultation_fee_minor INTEGER NOT NULL DEFAULT 0, association_status TEXT NOT NULL DEFAULT 'pending_doctor_consent', is_active BOOLEAN NOT NULL DEFAULT true, UNIQUE(doctor_id,business_id));
	`); err != nil {
		t.Skipf("saved items prerequisites unavailable: %v", err)
	}
	cfg := &config.Config{Env: "test", JWTSecret: "integration-test-secret-with-over-32-characters"}
	authSvc := auth.NewService(db, cfg)
	router := setupRouter(authSvc, discovery.NewService(db, cfg), nil, nil, notifications.NewHub(db.DB), nil, nil)
	tokA := quoteTestToken(t, cfg.JWTSecret, customerA)
	tokB := quoteTestToken(t, cfg.JWTSecret, customerB)

	prodID := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO products(id,business_id,name,price,currency,is_published,stock_status) VALUES($1,$2,'Saved Rice Bag',250,'INR',true,'in_stock')`, prodID, businessID); err != nil {
		t.Fatal(err)
	}
	svcID := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO services(id,business_id,name,service_category_slug,is_active,pricing_model,price_minor) VALUES($1,$2,'Saved AC Service','ac_repair',true,'fixed',59900)`, svcID, businessID); err != nil {
		t.Fatal(err)
	}
	specID := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO specializations(id,name_en) VALUES($1,'Cardiology') ON CONFLICT DO NOTHING`, specID); err != nil {
		t.Fatal(err)
	}
	docID := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO doctor_profiles(id,full_name,qualifications,primary_specialization_id,verification_status,is_public_approved) VALUES($1,'Dr Saved Test','MBBS',$2,'verified',true)`, docID, specID); err != nil {
		t.Logf("doctor seed skipped: %v", err)
		docID = ""
	}
	if docID != "" {
		_, _ = db.Exec(`INSERT INTO doctor_locations(doctor_id,business_id,location_type,association_status,is_active) VALUES($1,$2,'clinic','approved',true) ON CONFLICT DO NOTHING`, docID, businessID)
	}
	// Recently-viewed seeds for A.
	if _, err := db.Exec(`INSERT INTO customer_engagement_events(user_id,event_type,entity_type,entity_id) VALUES($1,'listing_viewed','business',$2),($1,'product_viewed','product',$3)`, customerA, businessID, prodID); err != nil {
		t.Fatal(err)
	}

	call := func(method, path, token, body string) *httptest.ResponseRecorder {
		t.Helper()
		var rdr *strings.Reader
		if body != "" {
			rdr = strings.NewReader(body)
		} else {
			rdr = strings.NewReader("")
		}
		req := httptest.NewRequest(method, path, rdr)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	savedGroups := func(tok string) map[string][]map[string]interface{} {
		t.Helper()
		rec := call(http.MethodGet, "/api/v1/customer/saved", tok, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("GET saved = %d: %s", rec.Code, rec.Body)
		}
		var env struct {
			Data map[string][]map[string]interface{} `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
			t.Fatal(err)
		}
		return env.Data
	}
	hasName := func(rows []map[string]interface{}, sub string) bool {
		for _, r := range rows {
			if n, ok := r["name"].(string); ok && strings.Contains(n, sub) {
				return true
			}
		}
		return false
	}

	// Unauthenticated → 401.
	if rec := call(http.MethodGet, "/api/v1/customer/saved", "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated saved = %d, want 401", rec.Code)
	}

	// Save product + service → grouped list contains them.
	if rec := call(http.MethodPost, "/api/v1/customer/saved", tokA, `{"entity_type":"product","entity_id":"`+prodID+`"}`); rec.Code != http.StatusCreated {
		t.Fatalf("save product = %d: %s", rec.Code, rec.Body)
	}
	if rec := call(http.MethodPost, "/api/v1/customer/saved", tokA, `{"entity_type":"service","entity_id":"`+svcID+`"}`); rec.Code != http.StatusCreated {
		t.Fatalf("save service = %d: %s", rec.Code, rec.Body)
	}
	g := savedGroups(tokA)
	if !hasName(g["products"], "Saved Rice") {
		t.Fatalf("products group missing saved product: %v", g["products"])
	}
	if !hasName(g["services"], "Saved AC") {
		t.Fatalf("services group missing saved service: %v", g["services"])
	}
	if docID != "" {
		if rec := call(http.MethodPost, "/api/v1/customer/saved", tokA, `{"entity_type":"doctor","entity_id":"`+docID+`"}`); rec.Code != http.StatusCreated {
			t.Fatalf("save doctor = %d: %s", rec.Code, rec.Body)
		}
		if gd := savedGroups(tokA); !hasName(gd["doctors"], "Dr Saved") {
			t.Fatalf("doctors group missing saved doctor: %v", gd["doctors"])
		}
	}

	// Invalid type → 400; bogus entity → 404.
	if rec := call(http.MethodPost, "/api/v1/customer/saved", tokA, `{"entity_type":"alien","entity_id":"x"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid entity_type = %d, want 400", rec.Code)
	}
	if rec := call(http.MethodPost, "/api/v1/customer/saved", tokA, `{"entity_type":"product","entity_id":"`+uuid.NewString()+`"}`); rec.Code != http.StatusNotFound {
		t.Fatalf("bogus entity = %d, want 404: %s", rec.Code, rec.Body)
	}

	// Cross-account: B sees nothing saved; B deleting A's save is a no-op for A.
	gb := savedGroups(tokB)
	if len(gb["products"]) != 0 || len(gb["services"]) != 0 {
		t.Fatalf("cross-account leak to B: %v", gb)
	}
	_ = call(http.MethodDelete, "/api/v1/customer/saved/product/"+prodID, tokB, "")
	if g2 := savedGroups(tokA); !hasName(g2["products"], "Saved Rice") {
		t.Fatalf("B's delete removed A's save: %v", g2["products"])
	}

	// Business save dual-writes legacy favorites.
	if rec := call(http.MethodPost, "/api/v1/customer/saved", tokA, `{"entity_type":"business","entity_id":"`+businessID+`"}`); rec.Code != http.StatusCreated {
		t.Fatalf("save business = %d: %s", rec.Code, rec.Body)
	}
	var favCount int
	_ = db.QueryRow(`SELECT count(*) FROM favorites WHERE user_id=$1 AND business_id=$2`, customerA, businessID).Scan(&favCount)
	if favCount != 1 {
		t.Fatalf("legacy favorites dual-write missing (count=%d)", favCount)
	}
	// Typed delete removes legacy row too.
	if rec := call(http.MethodDelete, "/api/v1/customer/saved/business/"+businessID, tokA, ""); rec.Code != http.StatusOK {
		t.Fatalf("delete business save = %d: %s", rec.Code, rec.Body)
	}
	_ = db.QueryRow(`SELECT count(*) FROM favorites WHERE user_id=$1 AND business_id=$2`, customerA, businessID).Scan(&favCount)
	if favCount != 0 {
		t.Fatalf("legacy favorite not removed by typed delete (count=%d)", favCount)
	}
	// Legacy toggle mirrors back into typed saves.
	if rec := call(http.MethodPost, "/api/v1/businesses/"+businessID+"/favorite", tokA, ""); rec.Code != http.StatusOK {
		t.Fatalf("legacy toggle = %d: %s", rec.Code, rec.Body)
	}
	if g3 := savedGroups(tokA); len(g3["businesses"]) == 0 {
		t.Fatalf("legacy toggle did not mirror into typed saves: %v", g3["businesses"])
	}
	// Toggle back off for cleanliness.
	_ = call(http.MethodPost, "/api/v1/businesses/"+businessID+"/favorite", tokA, "")

	// Follow toggle + list; bogus business → 404.
	rec := call(http.MethodPost, "/api/v1/customer/follows/"+businessID, tokA, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"following":true`) {
		t.Fatalf("follow = %d: %s", rec.Code, rec.Body)
	}
	rec = call(http.MethodGet, "/api/v1/customer/follows", tokA, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), businessID) {
		t.Fatalf("follows list = %d: %s", rec.Code, rec.Body)
	}
	if rec := call(http.MethodPost, "/api/v1/customer/follows/"+uuid.NewString(), tokA, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("bogus follow = %d, want 404", rec.Code)
	}
	rec = call(http.MethodPost, "/api/v1/customer/follows/"+businessID, tokA, "")
	if !strings.Contains(rec.Body.String(), `"following":false`) {
		t.Fatalf("unfollow = %d: %s", rec.Code, rec.Body)
	}

	// Recently viewed: seeded listing+product resolve; single remove; clear all.
	rec = call(http.MethodGet, "/api/v1/experience/recently-viewed", tokA, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("recently-viewed = %d: %s", rec.Code, rec.Body)
	}
	var rvEnv struct {
		Data []map[string]interface{} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &rvEnv); err != nil {
		t.Fatal(err)
	}
	if !hasName(rvEnv.Data, "Saved Rice") {
		t.Fatalf("recently-viewed missing product: %s", rec.Body)
	}
	if rec := call(http.MethodDelete, "/api/v1/experience/recently-viewed/product/"+prodID, tokA, ""); rec.Code != http.StatusOK {
		t.Fatalf("remove recently-viewed = %d: %s", rec.Code, rec.Body)
	}
	rec = call(http.MethodGet, "/api/v1/experience/recently-viewed", tokA, "")
	_ = json.Unmarshal(rec.Body.Bytes(), &rvEnv)
	if hasName(rvEnv.Data, "Saved Rice") {
		t.Fatalf("single remove failed: %s", rec.Body)
	}
	if rec := call(http.MethodDelete, "/api/v1/experience/recently-viewed", tokA, ""); rec.Code != http.StatusOK {
		t.Fatalf("clear recently-viewed = %d: %s", rec.Code, rec.Body)
	}
	rec = call(http.MethodGet, "/api/v1/experience/recently-viewed", tokA, "")
	_ = json.Unmarshal(rec.Body.Bytes(), &rvEnv)
	if len(rvEnv.Data) != 0 {
		t.Fatalf("clear failed, remaining: %s", rec.Body)
	}

	// Opt-out hides recently-viewed but saved items remain.
	if _, err := db.Exec(`INSERT INTO customer_engagement_events(user_id,event_type,entity_type,entity_id) VALUES($1,'listing_viewed','business',$2)`, customerA, businessID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO customer_preferences(user_id,personalization_opt_out) VALUES($1,true) ON CONFLICT (user_id) DO UPDATE SET personalization_opt_out=true`, customerA); err != nil {
		t.Fatal(err)
	}
	rec = call(http.MethodGet, "/api/v1/experience/recently-viewed", tokA, "")
	_ = json.Unmarshal(rec.Body.Bytes(), &rvEnv)
	if len(rvEnv.Data) != 0 {
		t.Fatalf("opt-out must hide recently-viewed: %s", rec.Body)
	}
	if g4 := savedGroups(tokA); !hasName(g4["products"], "Saved Rice") {
		t.Fatalf("opt-out must not wipe explicit saves: %v", g4["products"])
	}
}
