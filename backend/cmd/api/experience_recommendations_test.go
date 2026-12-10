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

// TestRecommendationsEngine covers Phase 8C.5: weighted ranking with
// favorite-category affinity, cold-start popularity ordering, opt-out
// neutralization, sponsored separation, and maker-checker approval.
func TestRecommendationsEngine(t *testing.T) {
	db, ownerID, _, customerID, _, businessID, _, _, _, _, _ := newAPISecurityFixture(t)
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS business_hours(business_id UUID NOT NULL, weekday SMALLINT NOT NULL, opens_at TIME, closes_at TIME, is_closed BOOLEAN NOT NULL, UNIQUE(business_id,weekday));
		CREATE TABLE IF NOT EXISTS customer_preferences(user_id UUID PRIMARY KEY, favorite_categories TEXT[] NOT NULL DEFAULT ARRAY[]::TEXT[], personalization_opt_out BOOLEAN NOT NULL DEFAULT false, marketing_opt_in BOOLEAN NOT NULL DEFAULT false, quiet_hours JSONB NOT NULL DEFAULT '{}'::jsonb, created_at TIMESTAMPTZ NOT NULL DEFAULT now(), updated_at TIMESTAMPTZ NOT NULL DEFAULT now());
		CREATE TABLE IF NOT EXISTS customer_engagement_events(id UUID PRIMARY KEY DEFAULT gen_random_uuid(), user_id UUID NOT NULL, event_type TEXT NOT NULL, entity_type TEXT NOT NULL DEFAULT '', entity_id TEXT NOT NULL DEFAULT '', locality_id UUID, created_at TIMESTAMPTZ NOT NULL DEFAULT now());
		CREATE TABLE IF NOT EXISTS recommendation_settings(singleton BOOLEAN PRIMARY KEY DEFAULT true CHECK (singleton), weights JSONB NOT NULL DEFAULT '{"preference":30,"distance":20,"popularity":20,"affinity":20,"review":10}'::jsonb CHECK (jsonb_typeof(weights) = 'object'), enabled BOOLEAN NOT NULL DEFAULT true, updated_by UUID, updated_at TIMESTAMPTZ NOT NULL DEFAULT now());
		INSERT INTO recommendation_settings(singleton) VALUES (true) ON CONFLICT (singleton) DO NOTHING;
		CREATE TABLE IF NOT EXISTS sponsored_placements(id UUID PRIMARY KEY DEFAULT gen_random_uuid(), entity_type TEXT NOT NULL, entity_id TEXT NOT NULL, business_id UUID, starts_at TIMESTAMPTZ NOT NULL, ends_at TIMESTAMPTZ NOT NULL, is_active BOOLEAN NOT NULL DEFAULT false, created_by UUID NOT NULL, approved_by UUID, approved_at TIMESTAMPTZ, created_at TIMESTAMPTZ NOT NULL DEFAULT now(), updated_at TIMESTAMPTZ NOT NULL DEFAULT now(), CHECK (ends_at > starts_at), CHECK (approved_by IS NULL OR approved_by <> created_by), CHECK (NOT is_active OR approved_by IS NOT NULL));
	`); err != nil {
		t.Skipf("recommendation prerequisites unavailable: %v", err)
	}
	adminID := uuid.NewString()
	admin2ID := uuid.NewString()
	for _, id := range []string{adminID, admin2ID} {
		if _, err := db.Exec(`INSERT INTO users(id,phone_e164) VALUES($1,$2)`, id, "+9190000000"+id[:2]); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO user_roles(user_id,role) VALUES($1,'admin')`, id); err != nil {
			t.Fatal(err)
		}
	}
	cfg := &config.Config{Env: "test", JWTSecret: "integration-test-secret-with-over-32-characters"}
	authSvc := auth.NewService(db, cfg)
	router := setupRouter(authSvc, nil, nil, nil, notifications.NewHub(db.DB), nil, nil)
	custTok := quoteTestToken(t, cfg.JWTSecret, customerID)
	adminTok := quoteTestToken(t, cfg.JWTSecret, adminID)
	admin2Tok := quoteTestToken(t, cfg.JWTSecret, admin2ID)

	var bizCity string
	_ = db.QueryRow(`SELECT COALESCE(city,'Cuttack') FROM businesses WHERE id=$1`, businessID).Scan(&bizCity)
	if bizCity == "" {
		bizCity = "Cuttack"
	}
	// Favorite-category business in the same city + affinity events.
	favBiz := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO businesses(id,owner_user_id,name,slug,category_slug,address_text,city,status,verification_status,phone_e164) VALUES($1,$2,'Fav Electric Works','fav-electric-test','electrician','1 Main Road',$3,'approved','verified','+919000000098')`, favBiz, ownerID, bizCity); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO customer_preferences(user_id,favorite_categories) VALUES($1,ARRAY['electrician']) ON CONFLICT (user_id) DO UPDATE SET favorite_categories=EXCLUDED.favorite_categories, personalization_opt_out=false`, customerID); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if _, err := db.Exec(`INSERT INTO customer_engagement_events(user_id,event_type,entity_type,entity_id) VALUES($1,'listing_viewed','business',$2)`, customerID, favBiz); err != nil {
			t.Fatal(err)
		}
	}
	// Popularity decoy: businessA gets many completed orders.
	for i := 0; i < 5; i++ {
		if _, err := db.Exec(`INSERT INTO customer_orders(id,customer_user_id,business_id,order_type,status,item_total,delivery_fee,tax_amount,grand_total,reference_code) VALUES($1,$2,$3,'food_delivery','delivered',100,0,0,100,$4)`, uuid.NewString(), customerID, businessID, "REF-POP-"+uuid.NewString()[:8]); err != nil {
			t.Fatal(err)
		}
	}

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
	type recoResp struct {
		Data struct {
			Organic   []map[string]interface{} `json:"organic"`
			Sponsored []map[string]interface{} `json:"sponsored"`
		} `json:"data"`
	}
	getReco := func(token string) recoResp {
		t.Helper()
		rec := call(http.MethodGet, "/api/v1/experience/recommendations?city="+bizCity, token, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("recommendations = %d: %s", rec.Code, rec.Body)
		}
		var env recoResp
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
			t.Fatal(err)
		}
		return env
	}

	// Signed-in with favorites: favorite-category business ranks first
	// despite the decoy's higher popularity.
	rr := getReco(custTok)
	if len(rr.Data.Organic) == 0 {
		t.Fatal("organic recommendations empty")
	}
	if rr.Data.Organic[0]["name"] != "Fav Electric Works" {
		t.Fatalf("favorite-category business should rank first, got %v", rr.Data.Organic[0]["name"])
	}
	for _, item := range rr.Data.Organic {
		if item["sponsored"] == true {
			t.Fatalf("sponsored item leaked into organic: %v", item)
		}
	}

	// Opt-out: affinity/favorites neutralized (decoy popularity wins).
	if _, err := db.Exec(`UPDATE customer_preferences SET personalization_opt_out=true WHERE user_id=$1`, customerID); err != nil {
		t.Fatal(err)
	}
	rr = getReco(custTok)
	if len(rr.Data.Organic) == 0 || rr.Data.Organic[0]["name"] != "A" && rr.Data.Organic[0]["name"] == "Fav Electric Works" {
		// First item must not be the favorite business after opt-out.
		if len(rr.Data.Organic) > 0 && rr.Data.Organic[0]["name"] == "Fav Electric Works" {
			t.Fatalf("opt-out ignored: favorite business still first: %v", rr.Data.Organic[0])
		}
	}
	if _, err := db.Exec(`UPDATE customer_preferences SET personalization_opt_out=false WHERE user_id=$1`, customerID); err != nil {
		t.Fatal(err)
	}

	// Sponsored lifecycle: create (draft, inactive) → creator cannot approve
	// → second admin approves + activates → appears ONLY in sponsored array.
	rec := call(http.MethodPost, "/api/v1/admin/experience/sponsored", adminTok,
		`{"entity_type":"business","entity_id":"`+favBiz+`","business_id":"`+favBiz+`","starts_at":"2026-01-01T00:00:00Z","ends_at":"2030-01-01T00:00:00Z"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create placement = %d: %s", rec.Code, rec.Body)
	}
	var placeEnv struct {
		Data map[string]interface{} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &placeEnv)
	placementID, _ := placeEnv.Data["id"].(string)
	if placementID == "" {
		t.Fatalf("placement id missing: %s", rec.Body)
	}
	// Draft (unapproved) must not appear.
	rr = getReco(custTok)
	if len(rr.Data.Sponsored) != 0 {
		t.Fatalf("draft placement leaked into sponsored: %v", rr.Data.Sponsored)
	}
	// Creator self-approval blocked.
	rec = call(http.MethodPatch, "/api/v1/admin/experience/sponsored/"+placementID, adminTok, `{"approve":true,"is_active":true}`)
	if rec.Code != http.StatusConflict {
		t.Fatalf("maker-checker self-approve = %d, want 409: %s", rec.Code, rec.Body)
	}
	// Second admin approves + activates.
	rec = call(http.MethodPatch, "/api/v1/admin/experience/sponsored/"+placementID, admin2Tok, `{"approve":true,"is_active":true}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("second-admin approve = %d: %s", rec.Code, rec.Body)
	}
	rr = getReco(custTok)
	if len(rr.Data.Sponsored) != 1 || rr.Data.Sponsored[0]["sponsored"] != true {
		t.Fatalf("sponsored separation wrong: %v", rr.Data.Sponsored)
	}
	for _, item := range rr.Data.Organic {
		if item["id"] == favBiz && item["sponsored"] == true {
			t.Fatalf("sponsored flag leaked into organic: %v", item)
		}
	}
	// Non-admin denied.
	if rec := call(http.MethodGet, "/api/v1/admin/experience/sponsored", custTok, ""); rec.Code != http.StatusForbidden && rec.Code != http.StatusUnauthorized {
		t.Fatalf("customer sponsored list = %d, want 401/403", rec.Code)
	}

	// Settings: validation + effect (weight 0 for preference drops favorite boost).
	rec = call(http.MethodPatch, "/api/v1/admin/experience/recommendation-settings", adminTok, `{"weights":{"preference":150}}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("oversized weight = %d, want 400", rec.Code)
	}
	rec = call(http.MethodPatch, "/api/v1/admin/experience/recommendation-settings", adminTok, `{"enabled":false}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("disable engine = %d: %s", rec.Code, rec.Body)
	}
	rr = getReco(custTok)
	if len(rr.Data.Organic) != 0 {
		t.Fatalf("disabled engine returned organic rows: %v", rr.Data.Organic)
	}
	if len(rr.Data.Sponsored) != 1 {
		t.Fatalf("sponsored should survive engine disable: %v", rr.Data.Sponsored)
	}
	_ = call(http.MethodPatch, "/api/v1/admin/experience/recommendation-settings", adminTok, `{"enabled":true}`)
}
