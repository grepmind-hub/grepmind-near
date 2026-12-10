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

// TestAdminExperience covers Phase 8C.9: aggregate overview counts,
// engagement analytics (series/totals/top terms, window validation),
// collections CRUD with validation, audit rows, and admin-only access.
func TestAdminExperience(t *testing.T) {
	db, _, _, customerA, _, businessID, _, _, _, _, _ := newAPISecurityFixture(t)
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS customer_preferences(user_id UUID PRIMARY KEY, favorite_categories TEXT[] NOT NULL DEFAULT ARRAY[]::TEXT[], personalization_opt_out BOOLEAN NOT NULL DEFAULT false, marketing_opt_in BOOLEAN NOT NULL DEFAULT false, quiet_hours JSONB NOT NULL DEFAULT '{}'::jsonb, created_at TIMESTAMPTZ NOT NULL DEFAULT now(), updated_at TIMESTAMPTZ NOT NULL DEFAULT now());
		CREATE TABLE IF NOT EXISTS customer_engagement_events(id UUID PRIMARY KEY DEFAULT gen_random_uuid(), user_id UUID NOT NULL, event_type TEXT NOT NULL, entity_type TEXT NOT NULL DEFAULT '', entity_id TEXT NOT NULL DEFAULT '', locality_id UUID, created_at TIMESTAMPTZ NOT NULL DEFAULT now());
		CREATE TABLE IF NOT EXISTS customer_saved_items(user_id UUID NOT NULL, entity_type TEXT NOT NULL, entity_id TEXT NOT NULL, business_id UUID, created_at TIMESTAMPTZ NOT NULL DEFAULT now(), PRIMARY KEY (user_id, entity_type, entity_id));
		CREATE TABLE IF NOT EXISTS customer_follows(user_id UUID NOT NULL, business_id UUID NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT now(), PRIMARY KEY (user_id, business_id));
		CREATE TABLE IF NOT EXISTS experience_collections(id UUID PRIMARY KEY DEFAULT gen_random_uuid(), title TEXT NOT NULL, subtitle TEXT NOT NULL DEFAULT '', category_slug TEXT NOT NULL, city TEXT, sort_order INTEGER NOT NULL DEFAULT 0, image_url TEXT NOT NULL DEFAULT '', is_active BOOLEAN NOT NULL DEFAULT true, created_at TIMESTAMPTZ NOT NULL DEFAULT now(), updated_at TIMESTAMPTZ NOT NULL DEFAULT now());
		CREATE TABLE IF NOT EXISTS sponsored_placements(id UUID PRIMARY KEY DEFAULT gen_random_uuid(), entity_type TEXT NOT NULL, entity_id TEXT NOT NULL, business_id UUID, starts_at TIMESTAMPTZ NOT NULL, ends_at TIMESTAMPTZ NOT NULL, is_active BOOLEAN NOT NULL DEFAULT false, created_by UUID NOT NULL, approved_by UUID, approved_at TIMESTAMPTZ, created_at TIMESTAMPTZ NOT NULL DEFAULT now(), updated_at TIMESTAMPTZ NOT NULL DEFAULT now());
		CREATE TABLE IF NOT EXISTS search_aliases(id UUID PRIMARY KEY DEFAULT gen_random_uuid(), term TEXT NOT NULL, locale TEXT NOT NULL DEFAULT 'en', canonical TEXT NOT NULL, weight INTEGER NOT NULL DEFAULT 100, is_active BOOLEAN NOT NULL DEFAULT true, created_at TIMESTAMPTZ NOT NULL DEFAULT now(), updated_at TIMESTAMPTZ NOT NULL DEFAULT now());
		CREATE TABLE IF NOT EXISTS recommendation_settings(singleton BOOLEAN PRIMARY KEY DEFAULT true, weights JSONB NOT NULL DEFAULT '{}'::jsonb, enabled BOOLEAN NOT NULL DEFAULT true, updated_by UUID, updated_at TIMESTAMPTZ NOT NULL DEFAULT now());
		INSERT INTO recommendation_settings(singleton, enabled) VALUES (true, true) ON CONFLICT (singleton) DO NOTHING;
		CREATE TABLE IF NOT EXISTS audit_logs(id UUID PRIMARY KEY DEFAULT gen_random_uuid(), actor_user_id UUID, action TEXT NOT NULL, target_type TEXT, target_id TEXT, created_at TIMESTAMPTZ NOT NULL DEFAULT now());
	`); err != nil {
		t.Skipf("admin experience prerequisites unavailable: %v", err)
	}
	cfg := &config.Config{Env: "test", JWTSecret: "integration-test-secret-with-over-32-characters"}
	authSvc := auth.NewService(db, cfg)
	router := setupRouter(authSvc, discovery.NewService(db, cfg), nil, nil, notifications.NewHub(db.DB), nil, nil)

	adminID := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO users(id,phone_e164) VALUES($1,$2)`, adminID, "+919000000002"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO user_roles(user_id,role) VALUES($1,'admin')`, adminID); err != nil {
		t.Fatal(err)
	}
	adminTok := quoteTestToken(t, cfg.JWTSecret, adminID)
	custTok := quoteTestToken(t, cfg.JWTSecret, customerA)

	// Seed aggregate source data.
	if _, err := db.Exec(`INSERT INTO customer_saved_items(user_id,entity_type,entity_id) VALUES($1,'product','p-seed')`, customerA); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO customer_follows(user_id,business_id) VALUES($1,$2)`, customerA, businessID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO customer_engagement_events(user_id,event_type,entity_type,entity_id) VALUES
		($1,'search_submitted','category','electrician'),
		($1,'search_submitted','category','electrician'),
		($1,'listing_viewed','business',$2)`, customerA, businessID); err != nil {
		t.Fatal(err)
	}

	call := func(method, path, token, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	// Non-admin denied.
	if rec := call(http.MethodGet, "/api/v1/admin/experience/overview", custTok, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("customer overview = %d, want 403", rec.Code)
	}
	if rec := call(http.MethodGet, "/api/v1/admin/experience/overview", "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated overview = %d, want 401", rec.Code)
	}

	// Overview aggregates.
	rec := call(http.MethodGet, "/api/v1/admin/experience/overview", adminTok, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("overview = %d: %s", rec.Code, rec.Body)
	}
	var ovEnv struct {
		Data map[string]interface{} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &ovEnv); err != nil {
		t.Fatal(err)
	}
	if ovEnv.Data["saved_items_total"] != float64(1) {
		t.Fatalf("saved_items_total=%v: %s", ovEnv.Data["saved_items_total"], rec.Body)
	}
	if ovEnv.Data["follows_total"] != float64(1) {
		t.Fatalf("follows_total=%v", ovEnv.Data["follows_total"])
	}
	if ovEnv.Data["recommendations_enabled"] != true {
		t.Fatalf("recommendations_enabled=%v", ovEnv.Data["recommendations_enabled"])
	}
	byType, _ := ovEnv.Data["events_by_type_7d"].(map[string]interface{})
	if byType["search_submitted"] != float64(2) {
		t.Fatalf("events_by_type search_submitted=%v: %s", byType["search_submitted"], rec.Body)
	}

	// Analytics: totals + top terms + window validation.
	rec = call(http.MethodGet, "/api/v1/admin/experience/analytics?days=7", adminTok, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("analytics = %d: %s", rec.Code, rec.Body)
	}
	// Privacy: aggregate-only payload must never embed per-customer ids.
	if strings.Contains(rec.Body.String(), "user_id") {
		t.Fatalf("analytics leaked user identifiers: %s", rec.Body)
	}
	var anEnv struct {
		Data struct {
			Days          int                      `json:"days"`
			Series        []map[string]interface{} `json:"series"`
			TotalsByType  map[string]int64         `json:"totals_by_type"`
			TopSearchTerms []struct {
				Term  string `json:"term"`
				Count int64  `json:"count"`
			} `json:"top_search_terms"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &anEnv); err != nil {
		t.Fatal(err)
	}
	if anEnv.Data.TotalsByType["search_submitted"] != 2 {
		t.Fatalf("analytics search total=%v: %s", anEnv.Data.TotalsByType, rec.Body)
	}
	if len(anEnv.Data.TopSearchTerms) == 0 || anEnv.Data.TopSearchTerms[0].Term != "electrician" || anEnv.Data.TopSearchTerms[0].Count != 2 {
		t.Fatalf("top terms wrong: %+v", anEnv.Data.TopSearchTerms)
	}
	if len(anEnv.Data.Series) == 0 {
		t.Fatalf("analytics series empty: %s", rec.Body)
	}
	if rec := call(http.MethodGet, "/api/v1/admin/experience/analytics?days=99", adminTok, ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("days=99 = %d, want 400", rec.Code)
	}

	// Collections CRUD.
	rec = call(http.MethodPost, "/api/v1/admin/experience/collections", adminTok,
		`{"title":"Test Coll","subtitle":"desc","category_slug":"food","sort_order":5}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create collection = %d: %s", rec.Code, rec.Body)
	}
	var colEnv struct {
		Data struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &colEnv); err != nil {
		t.Fatal(err)
	}
	collID := colEnv.Data.ID
	if collID == "" {
		t.Fatalf("created collection has no id: %s", rec.Body)
	}
	// Validation: missing title → 400.
	if rec := call(http.MethodPost, "/api/v1/admin/experience/collections", adminTok,
		`{"category_slug":"food"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("create without title = %d, want 400: %s", rec.Code, rec.Body)
	}
	// List contains it.
	rec = call(http.MethodGet, "/api/v1/admin/experience/collections", adminTok, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Test Coll") {
		t.Fatalf("list collections = %d: %s", rec.Code, rec.Body)
	}
	// Patch: deactivate + rename.
	rec = call(http.MethodPatch, "/api/v1/admin/experience/collections/"+collID, adminTok,
		`{"title":"Test Coll Renamed","is_active":false}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Test Coll Renamed") {
		t.Fatalf("patch collection = %d: %s", rec.Code, rec.Body)
	}
	// Patch city to a value then clear with explicit null.
	rec = call(http.MethodPatch, "/api/v1/admin/experience/collections/"+collID, adminTok, `{"city":"Jajpur"}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"city":"Jajpur"`) {
		t.Fatalf("patch city = %d: %s", rec.Code, rec.Body)
	}
	rec = call(http.MethodPatch, "/api/v1/admin/experience/collections/"+collID, adminTok, `{"city":null}`)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"city":"Jajpur"`) {
		t.Fatalf("clear city = %d: %s", rec.Code, rec.Body)
	}
	// Delete + audit row.
	rec = call(http.MethodDelete, "/api/v1/admin/experience/collections/"+collID, adminTok, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("delete collection = %d: %s", rec.Code, rec.Body)
	}
	var auditCount int
	_ = db.QueryRow(`SELECT count(*) FROM audit_logs WHERE action='experience.collection.create' AND target_id=$1`, collID).Scan(&auditCount)
	if auditCount < 1 {
		t.Fatalf("expected audit row for collection create, got %d", auditCount)
	}
	// Bogus id → 404 on patch.
	if rec := call(http.MethodPatch, "/api/v1/admin/experience/collections/"+uuid.NewString(), adminTok, `{"title":"x"}`); rec.Code != http.StatusNotFound {
		t.Fatalf("patch bogus = %d, want 404", rec.Code)
	}
}
