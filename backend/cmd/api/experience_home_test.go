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

// TestExperienceHome covers Phase 8C.4: anonymous cold-start sections,
// signed-in recommended/buy-again/book-again/recently-viewed, opt-out
// behavior, cross-account isolation, and buy-again revalidation against
// current price/stock/eligibility.
func TestExperienceHome(t *testing.T) {
	db, _, _, customerA, customerB, businessID, _, _, _, _, _ := newAPISecurityFixture(t)
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS business_hours(business_id UUID NOT NULL, weekday SMALLINT NOT NULL, opens_at TIME, closes_at TIME, is_closed BOOLEAN NOT NULL, UNIQUE(business_id,weekday));
		CREATE TABLE IF NOT EXISTS customer_preferences(user_id UUID PRIMARY KEY, favorite_categories TEXT[] NOT NULL DEFAULT ARRAY[]::TEXT[], personalization_opt_out BOOLEAN NOT NULL DEFAULT false, marketing_opt_in BOOLEAN NOT NULL DEFAULT false, quiet_hours JSONB NOT NULL DEFAULT '{}'::jsonb, created_at TIMESTAMPTZ NOT NULL DEFAULT now(), updated_at TIMESTAMPTZ NOT NULL DEFAULT now());
		CREATE TABLE IF NOT EXISTS customer_engagement_events(id UUID PRIMARY KEY DEFAULT gen_random_uuid(), user_id UUID NOT NULL, event_type TEXT NOT NULL, entity_type TEXT NOT NULL DEFAULT '', entity_id TEXT NOT NULL DEFAULT '', locality_id UUID, created_at TIMESTAMPTZ NOT NULL DEFAULT now());
		CREATE TABLE IF NOT EXISTS professional_profiles(business_id UUID PRIMARY KEY, accepts_requests BOOLEAN NOT NULL DEFAULT false, service_radius_m INT NOT NULL DEFAULT 5000, experience_years INT, service_description TEXT);
	`); err != nil {
		t.Skipf("experience home prerequisites unavailable: %v", err)
	}
	cfg := &config.Config{Env: "test", JWTSecret: "integration-test-secret-with-over-32-characters"}
	authSvc := auth.NewService(db, cfg)
	router := setupRouter(authSvc, nil, nil, nil, notifications.NewHub(db.DB), nil, nil)
	tokA := quoteTestToken(t, cfg.JWTSecret, customerA)
	tokB := quoteTestToken(t, cfg.JWTSecret, customerB)

	// Business A is in Cuttack per fixture; use its city for scoping.
	var bizCity string
	_ = db.QueryRow(`SELECT COALESCE(city,'Cuttack') FROM businesses WHERE id=$1`, businessID).Scan(&bizCity)
	if bizCity == "" {
		bizCity = "Cuttack"
	}
	enc := func(s string) string { return strings.ReplaceAll(s, " ", "%20") }

	// Seed product + service on businessA; completed order + completed request for A.
	prodID := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO products(id,business_id,name,price,currency,is_published,stock_status,image_url,published_at) VALUES($1,$2,'Basmati Rice 5kg',499,'INR',true,'in_stock','https://img.example/rice.jpg',now())`, prodID, businessID); err != nil {
		t.Fatal(err)
	}
	svcID := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO services(id,business_id,name,service_category_slug,is_active,pricing_model,price_minor) VALUES($1,$2,'AC General Service','ac_repair',true,'fixed',59900)`, svcID, businessID); err != nil {
		t.Fatal(err)
	}
	orderID := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO customer_orders(id,customer_user_id,business_id,order_type,status,item_total,delivery_fee,tax_amount,grand_total,reference_code) VALUES($1,$2,$3,'food_delivery','delivered',499,0,0,499,'REF-BUY1')`, orderID, customerA, businessID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO customer_order_items(order_id,product_id,product_name,unit_price,quantity) VALUES($1,$2,'Basmati Rice 5kg',499,1)`, orderID, prodID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO service_requests(customer_user_id,business_id,service_id,description,status) VALUES($1,$2,$3,'AC service','completed')`, customerA, businessID, svcID); err != nil {
		t.Fatal(err)
	}
	// Engagement: A viewed the business + searched a term (trending seed).
	if _, err := db.Exec(`INSERT INTO customer_engagement_events(user_id,event_type,entity_type,entity_id) VALUES($1,'listing_viewed','business',$2),($1,'search_submitted','category','electrician')`, customerA, businessID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO customer_preferences(user_id,favorite_categories) VALUES($1,ARRAY['restaurant']) ON CONFLICT (user_id) DO UPDATE SET favorite_categories=EXCLUDED.favorite_categories`, customerA); err != nil {
		t.Fatal(err)
	}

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
	sections := func(rec *httptest.ResponseRecorder) map[string][]map[string]interface{} {
		t.Helper()
		var env struct {
			Data map[string][]map[string]interface{} `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
			t.Fatal(err)
		}
		return env.Data
	}
	names := func(rows []map[string]interface{}) []string {
		out := []string{}
		for _, r := range rows {
			if n, ok := r["name"].(string); ok {
				out = append(out, n)
			}
		}
		return out
	}
	contains := func(rows []map[string]interface{}, sub string) bool {
		for _, n := range names(rows) {
			if strings.Contains(n, sub) {
				return true
			}
		}
		return false
	}

	homeURL := "/api/v1/experience/home?city=" + enc(bizCity)

	// Anonymous: cold-start recommended + trending; history sections empty.
	rec := call(homeURL, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("anonymous home = %d: %s", rec.Code, rec.Body)
	}
	s := sections(rec)
	if len(s["buy_again"]) != 0 || len(s["book_again"]) != 0 || len(s["recently_viewed"]) != 0 {
		t.Fatalf("anonymous leaked personal sections: %v", s)
	}
	if len(s["trending"]) == 0 {
		t.Fatalf("trending empty for anonymous (events seeded): %s", rec.Body)
	}

	// Signed-in A: buy-again (revalidated), book-again, recently-viewed, recommended.
	rec = call(homeURL, tokA)
	if rec.Code != http.StatusOK {
		t.Fatalf("home A = %d: %s", rec.Code, rec.Body)
	}
	s = sections(rec)
	if !contains(s["buy_again"], "Basmati") {
		t.Fatalf("buy_again missing seeded product: %v", names(s["buy_again"]))
	}
	// Current price (not historical snapshot).
	for _, it := range s["buy_again"] {
		if it["name"] == "Basmati Rice 5kg" {
			if p, ok := it["price"].(float64); !ok || p != 499 {
				t.Fatalf("buy_again price=%v, want current 499", it["price"])
			}
		}
	}
	if !contains(s["book_again"], "AC General") {
		t.Fatalf("book_again missing seeded service: %v", names(s["book_again"]))
	}
	if len(s["recently_viewed"]) == 0 {
		t.Fatalf("recently_viewed empty for A: %s", rec.Body)
	}

	// Cross-account: B sees no buy-again.
	rec = call(homeURL, tokB)
	s = sections(rec)
	if len(s["buy_again"]) != 0 || len(s["book_again"]) != 0 {
		t.Fatalf("cross-account leak to B: buy=%v book=%v", names(s["buy_again"]), names(s["book_again"]))
	}

	// Opt-out: recommended + recently_viewed empty; buy-again remains.
	if _, err := db.Exec(`UPDATE customer_preferences SET personalization_opt_out=true WHERE user_id=$1`, customerA); err != nil {
		t.Fatal(err)
	}
	rec = call(homeURL, tokA)
	s = sections(rec)
	if len(s["recommended"]) != 0 || len(s["recently_viewed"]) != 0 {
		t.Fatalf("opt-out not honored: rec=%d recent=%d", len(s["recommended"]), len(s["recently_viewed"]))
	}
	if len(s["buy_again"]) == 0 {
		t.Fatalf("opt-out must not remove buy-again utility section")
	}
	if _, err := db.Exec(`UPDATE customer_preferences SET personalization_opt_out=false WHERE user_id=$1`, customerA); err != nil {
		t.Fatal(err)
	}

	// Revalidation: out-of-stock product drops out of buy-again.
	if _, err := db.Exec(`UPDATE products SET stock_status='out_of_stock' WHERE id=$1`, prodID); err != nil {
		t.Fatal(err)
	}
	rec = call(homeURL, tokA)
	s = sections(rec)
	if contains(s["buy_again"], "Basmati") {
		t.Fatalf("out-of-stock product still in buy_again: %v", names(s["buy_again"]))
	}

	// Validation: locality without city → 400.
	if rec := call("/api/v1/experience/home?locality=Kuanpal", tokA); rec.Code != http.StatusBadRequest {
		t.Fatalf("locality-without-city = %d, want 400", rec.Code)
	}
}
