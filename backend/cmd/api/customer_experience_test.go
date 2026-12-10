package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"grepmind-near/backend/internal/auth"
	"grepmind-near/backend/internal/notifications"
	"grepmind-near/backend/pkg/config"
)

// TestCustomerPreferencesAndEngagement covers Phase 8C.1: lazy preference
// defaults, validated PATCH (favorites/opt-out/marketing/quiet-hours/
// language/notifications), closed-enum engagement events with rate
// limiting, and cross-account isolation.
func TestCustomerPreferencesAndEngagement(t *testing.T) {
	db, _, _, customerA, customerB, _, _, _, _, _, _ := newAPISecurityFixture(t)
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS customer_preferences (
			user_id UUID PRIMARY KEY, favorite_categories TEXT[] NOT NULL DEFAULT ARRAY[]::TEXT[],
			personalization_opt_out BOOLEAN NOT NULL DEFAULT false, marketing_opt_in BOOLEAN NOT NULL DEFAULT false,
			quiet_hours JSONB NOT NULL DEFAULT '{}'::jsonb, created_at TIMESTAMPTZ NOT NULL DEFAULT now(), updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
		);
		CREATE TABLE IF NOT EXISTS customer_engagement_events (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(), user_id UUID NOT NULL, event_type TEXT NOT NULL,
			entity_type TEXT NOT NULL DEFAULT '', entity_id TEXT NOT NULL DEFAULT '', locality_id UUID,
			created_at TIMESTAMPTZ NOT NULL DEFAULT now()
		);
	`); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{Env: "test", JWTSecret: "integration-test-secret-with-over-32-characters"}
	authSvc := auth.NewService(db, cfg)
	router := setupRouter(authSvc, nil, nil, nil, notifications.NewHub(db.DB), nil, nil)
	tokA := quoteTestToken(t, cfg.JWTSecret, customerA)
	tokB := quoteTestToken(t, cfg.JWTSecret, customerB)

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
	prefs := func(rec *httptest.ResponseRecorder) map[string]interface{} {
		t.Helper()
		var env struct {
			Data map[string]interface{} `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
			t.Fatal(err)
		}
		return env.Data
	}

	// Defaults before any PATCH.
	rec := call(http.MethodGet, "/api/v1/customer/preferences", tokA, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET prefs = %d: %s", rec.Code, rec.Body)
	}
	d := prefs(rec)
	if d["personalization_opt_out"] != false || d["marketing_opt_in"] != false {
		t.Fatalf("defaults wrong: %v", d)
	}
	if favs, ok := d["favorite_categories"].([]interface{}); !ok || len(favs) != 0 {
		t.Fatalf("favorite_categories default wrong: %v", d["favorite_categories"])
	}

	// PATCH sets favorites/opt-out/marketing/quiet hours/language.
	rec = call(http.MethodPatch, "/api/v1/customer/preferences", tokA,
		`{"favorite_categories":["electrician","grocery"],"personalization_opt_out":true,"marketing_opt_in":true,"quiet_hours":{"start":"22:00","end":"07:00"},"preferred_language":"or"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH prefs = %d: %s", rec.Code, rec.Body)
	}
	d = prefs(rec)
	if d["personalization_opt_out"] != true || d["marketing_opt_in"] != true || d["preferred_language"] != "or" {
		t.Fatalf("patched prefs wrong: %v", d)
	}
	// Persisted on users row too.
	var lang string
	if err := db.QueryRow(`SELECT preferred_language FROM users WHERE id=$1`, customerA).Scan(&lang); err != nil || lang != "or" {
		t.Fatalf("language not persisted on users: %q err=%v", lang, err)
	}

	// Validation rejections.
	for name, body := range map[string]string{
		"bad language":      `{"preferred_language":"fr"}`,
		"too many favs":     `{"favorite_categories":["` + strings.Repeat("a,", 40) + `x"]}`,
		"empty favorite":    `{"favorite_categories":[""]}`,
		"bad quiet key":     `{"quiet_hours":{"until":"07:00"}}`,
		"bad notif prefs":   `{"notification_preferences":{"booking_updates":true}}`,
		"unknown field":     `{"bogus":true}`,
	} {
		if rec := call(http.MethodPatch, "/api/v1/customer/preferences", tokA, body); rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: PATCH = %d, want 400: %s", name, rec.Code, rec.Body)
		}
	}

	// Cross-account isolation: B sees defaults, A's patch invisible.
	rec = call(http.MethodGet, "/api/v1/customer/preferences", tokB, "")
	if code := rec.Code; code != http.StatusOK {
		t.Fatalf("B GET prefs = %d", code)
	}
	if d := prefs(rec); d["personalization_opt_out"] != false {
		t.Fatalf("cross-account leak: B sees A's opt-out: %v", d)
	}

	// Engagement events: valid taxonomy accepted.
	locID := uuid.NewString()
	rec = call(http.MethodPost, "/api/v1/experience/events", tokA,
		`{"event_type":"search_submitted","entity_type":"category","entity_id":"electrician","locality_id":"`+locID+`"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("event = %d: %s", rec.Code, rec.Body)
	}
	rec = call(http.MethodPost, "/api/v1/experience/events", tokA,
		`{"event_type":"listing_viewed","entity_type":"doctor","entity_id":"doc-1"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("doctor view event = %d: %s", rec.Code, rec.Body)
	}

	// Invalid taxonomy rejected.
	for name, body := range map[string]string{
		"bad event":       `{"event_type":"purchased_everything"}`,
		"bad entity":      `{"event_type":"listing_viewed","entity_type":"condition"}`,
		"bad locality":    `{"event_type":"listing_viewed","locality_id":"not-a-uuid"}`,
		"oversized id":    `{"event_type":"listing_viewed","entity_id":"` + strings.Repeat("x", 81) + `"}`,
	} {
		if rec := call(http.MethodPost, "/api/v1/experience/events", tokA, body); rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: POST event = %d, want 400: %s", name, rec.Code, rec.Body)
		}
	}

	// Anonymous denied.
	if rec := call(http.MethodPost, "/api/v1/experience/events", "", `{"event_type":"search_submitted"}`); rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous event = %d, want 401", rec.Code)
	}

	// Rows persisted under A only; B's events are separate.
	var aCount, bCount int
	_ = db.QueryRow(`SELECT COUNT(*) FROM customer_engagement_events WHERE user_id=$1`, customerA).Scan(&aCount)
	_ = db.QueryRow(`SELECT COUNT(*) FROM customer_engagement_events WHERE user_id=$1`, customerB).Scan(&bCount)
	if aCount != 2 || bCount != 0 {
		t.Fatalf("event attribution wrong: A=%d B=%d, want 2/0", aCount, bCount)
	}

	// Rate limit: flood beyond the per-minute cap must eventually 429.
	globalEngagementLimiter.window = map[string][]time.Time{}
	flooded := false
	for i := 0; i < maxEngagementEventsPerMinute+5; i++ {
		rec := call(http.MethodPost, "/api/v1/experience/events", tokB, `{"event_type":"category_selected","entity_type":"category","entity_id":"grocery"}`)
		if rec.Code == http.StatusTooManyRequests {
			flooded = true
			break
		}
		if rec.Code != http.StatusCreated {
			t.Fatalf("flood iter %d = %d: %s", i, rec.Code, rec.Body)
		}
	}
	if !flooded {
		t.Fatal("rate limiter never engaged")
	}
}
