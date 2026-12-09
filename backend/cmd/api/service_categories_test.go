package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v4"
	"grepmind-near/backend/internal/auth"
	"grepmind-near/backend/pkg/config"
)

func TestValidateServiceCategoryInput(t *testing.T) {
	valid := serviceCategoryInput{Slug: "electrician", Name: "Electrician"}
	if msg := validateServiceCategoryInput(&valid, true); msg != "" {
		t.Fatalf("expected valid input, got %q", msg)
	}

	badSlug := serviceCategoryInput{Slug: "Electrician!", Name: "Electrician"}
	if msg := validateServiceCategoryInput(&badSlug, true); msg == "" {
		t.Fatal("expected invalid slug error")
	}

	emptyName := serviceCategoryInput{Slug: "plumber", Name: "  "}
	if msg := validateServiceCategoryInput(&emptyName, true); msg == "" {
		t.Fatal("expected empty name error")
	}

	badMode := []string{"teleport"}
	withBadMode := serviceCategoryInput{Slug: "plumber", Name: "Plumber", ServiceModes: &badMode}
	if msg := validateServiceCategoryInput(&withBadMode, true); msg == "" {
		t.Fatal("expected invalid service mode error")
	}

	badPricing := []string{"crypto"}
	withBadPricing := serviceCategoryInput{Slug: "plumber", Name: "Plumber", PricingModels: &badPricing}
	if msg := validateServiceCategoryInput(&withBadPricing, true); msg == "" {
		t.Fatal("expected invalid pricing model error")
	}

	goodPricing := []string{"fixed", "visit_charge"}
	withGoodPricing := serviceCategoryInput{Slug: "plumber", Name: "Plumber", PricingModels: &goodPricing}
	if msg := validateServiceCategoryInput(&withGoodPricing, true); msg != "" {
		t.Fatalf("expected valid pricing models, got %q", msg)
	}
}

func TestServiceCategorySlugPattern(t *testing.T) {
	for _, slug := range []string{"electrician", "ac_repair", "packers_movers", "tv_electronics_repair"} {
		if !serviceCategorySlugPattern.MatchString(slug) {
			t.Fatalf("expected %q to match", slug)
		}
	}
	for _, slug := range []string{"", "A", "x", "-bad", "bad-slug", "bad slug"} {
		if serviceCategorySlugPattern.MatchString(slug) {
			t.Fatalf("expected %q to be rejected", slug)
		}
	}
}

func TestServicePricingValidators(t *testing.T) {
	for _, m := range []string{"fixed", "visit_charge", "hourly", "unit", "quotation", "appointment"} {
		if !isValidPricingModel(m) {
			t.Fatalf("expected %q valid", m)
		}
	}
	if isValidPricingModel("crypto") {
		t.Fatal("expected crypto rejected")
	}
	for _, m := range []string{"exact", "starting_from", "estimate", "after_inspection"} {
		if !isValidPriceType(m) {
			t.Fatalf("expected price type %q valid", m)
		}
	}
	for _, m := range []string{"doorstep", "workshop", "business_location", "urgent"} {
		if !isValidServiceMode(m) {
			t.Fatalf("expected service mode %q valid", m)
		}
	}
}

// TestServiceCategoryAdminAndPublicEndpoints exercises admin CRUD + public list
// against an isolated schema when GREPMIND_TEST_DATABASE_URL is configured.
func TestServiceCategoryAdminAndPublicEndpoints(t *testing.T) {
	db, _, _, customerID, _, _, _, _, _, _, _ := newAPISecurityFixture(t)
	adminID := "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	if _, err := db.Exec(`INSERT INTO users(id, phone_e164) VALUES ($1, '+919900000077') ON CONFLICT (id) DO NOTHING`, adminID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO user_roles(user_id, role) VALUES ($1, 'admin') ON CONFLICT DO NOTHING`, adminID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS service_categories (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			parent_slug TEXT NOT NULL DEFAULT 'services',
			slug TEXT NOT NULL UNIQUE,
			name TEXT NOT NULL,
			name_or TEXT NOT NULL DEFAULT '',
			icon_name TEXT NOT NULL DEFAULT 'handyman',
			description TEXT NOT NULL DEFAULT '',
			service_modes TEXT[] NOT NULL DEFAULT ARRAY['doorstep']::TEXT[],
			pricing_models TEXT[] NOT NULL DEFAULT ARRAY['fixed']::TEXT[],
			verification_required BOOLEAN NOT NULL DEFAULT false,
			is_active BOOLEAN NOT NULL DEFAULT true,
			sort_order INTEGER NOT NULL DEFAULT 100,
			created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
			CHECK (parent_slug = 'services')
		);
	`); err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{Env: "test", JWTSecret: "integration-test-secret-with-over-32-characters"}
	authSvc := auth.NewService(db, cfg)
	router := setupRouter(authSvc, nil, nil, nil, nil, nil, nil)

	adminToken := signTestCategoryToken(t, cfg.JWTSecret, adminID)
	customerToken := signTestCategoryToken(t, cfg.JWTSecret, customerID)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/services/categories", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("public list = %d, want 200: %s", rec.Code, rec.Body)
	}

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/admin/services/categories", bytes.NewReader([]byte(`{"slug":"x","name":"X"}`))))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("anon create = %d, want 401", rec.Code)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/services/categories", bytes.NewReader([]byte(`{"slug":"tester","name":"Tester"}`)))
	req.Header.Set("Authorization", "Bearer "+customerToken)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("customer create = %d, want 403", rec.Code)
	}

	body := []byte(`{"slug":"qa_electrician","name":"QA Electrician","service_modes":["doorstep","urgent"],"pricing_models":["fixed","visit_charge"],"verification_required":true,"sort_order":5}`)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/admin/services/categories", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+adminToken)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("admin create = %d, want 201: %s", rec.Code, rec.Body)
	}
	var created struct {
		Data struct {
			ID   string `json:"id"`
			Slug string `json:"slug"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Data.Slug != "qa_electrician" || created.Data.ID == "" {
		t.Fatalf("unexpected create payload: %+v", created)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/v1/admin/services/categories", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+adminToken)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate create = %d, want 409", rec.Code)
	}

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/services/categories", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("public list after create = %d", rec.Code)
	}
	var list struct {
		Data []serviceCategoryRow `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range list.Data {
		if item.Slug == "qa_electrician" {
			found = true
			if !item.VerificationRequired {
				t.Fatal("expected verification_required true")
			}
			if len(item.ServiceModes) != 2 {
				t.Fatalf("expected 2 service modes, got %v", item.ServiceModes)
			}
		}
	}
	if !found {
		t.Fatal("created category missing from public list")
	}

	patch := []byte(`{"is_active":false}`)
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/admin/services/categories/"+created.Data.ID, bytes.NewReader(patch))
	req.Header.Set("Authorization", "Bearer "+adminToken)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin patch = %d, want 200: %s", rec.Code, rec.Body)
	}

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/services/categories", nil))
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	for _, item := range list.Data {
		if item.Slug == "qa_electrician" {
			t.Fatal("inactive category should not appear in public list")
		}
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/services/categories?include_inactive=true", nil)
	req.Header.Set("Authorization", "Bearer "+adminToken)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin list = %d: %s", rec.Code, rec.Body)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	found = false
	for _, item := range list.Data {
		if item.Slug == "qa_electrician" && !item.IsActive {
			found = true
		}
	}
	if !found {
		t.Fatal("inactive category missing from admin list")
	}
}

func signTestCategoryToken(t *testing.T, secret, subject string) string {
	t.Helper()
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject:   subject,
		Issuer:    "grepmind-near",
		IssuedAt:  jwt.NewNumericDate(time.Now()),
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}).SignedString([]byte(secret))
	if err != nil {
		t.Fatal(err)
	}
	return token
}
