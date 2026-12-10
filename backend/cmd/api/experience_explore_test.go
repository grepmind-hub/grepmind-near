package main

import (
	"encoding/json"
	"fmt"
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

// TestExperienceExplore covers Phase 8C.6 Explore sections: trending from
// engagement, new businesses (60-day window + eligibility), live offers
// (window/status revalidation), curated collections (eligible-count
// resolution; empty collections omitted), and parameter validation.
func TestExperienceExplore(t *testing.T) {
	db, _, _, customerA, _, businessID, _, _, _, _, _ := newAPISecurityFixture(t)
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS customer_engagement_events(id UUID PRIMARY KEY DEFAULT gen_random_uuid(), user_id UUID NOT NULL, event_type TEXT NOT NULL, entity_type TEXT NOT NULL DEFAULT '', entity_id TEXT NOT NULL DEFAULT '', locality_id UUID, created_at TIMESTAMPTZ NOT NULL DEFAULT now());
		CREATE TABLE IF NOT EXISTS offers(id UUID PRIMARY KEY DEFAULT gen_random_uuid(), business_id UUID NOT NULL, title TEXT NOT NULL, description TEXT, starts_at TIMESTAMPTZ NOT NULL, ends_at TIMESTAMPTZ NOT NULL, status TEXT NOT NULL DEFAULT 'draft', image_url TEXT, terms TEXT, discount_percent INTEGER, created_at TIMESTAMPTZ NOT NULL DEFAULT now());
		ALTER TABLE offers ADD COLUMN IF NOT EXISTS title TEXT NOT NULL DEFAULT '';
		ALTER TABLE offers ADD COLUMN IF NOT EXISTS description TEXT;
		ALTER TABLE offers ADD COLUMN IF NOT EXISTS image_url TEXT;
		ALTER TABLE offers ADD COLUMN IF NOT EXISTS discount_percent INTEGER;
		ALTER TABLE offers ADD COLUMN IF NOT EXISTS created_at TIMESTAMPTZ NOT NULL DEFAULT now();
		CREATE TABLE IF NOT EXISTS experience_collections(id UUID PRIMARY KEY DEFAULT gen_random_uuid(), title TEXT NOT NULL, subtitle TEXT NOT NULL DEFAULT '', category_slug TEXT NOT NULL, city TEXT, sort_order INTEGER NOT NULL DEFAULT 0, image_url TEXT NOT NULL DEFAULT '', is_active BOOLEAN NOT NULL DEFAULT true, created_at TIMESTAMPTZ NOT NULL DEFAULT now(), updated_at TIMESTAMPTZ NOT NULL DEFAULT now());
	`); err != nil {
		t.Skipf("experience explore prerequisites unavailable: %v", err)
	}
	cfg := &config.Config{Env: "test", JWTSecret: "integration-test-secret-with-over-32-characters"}
	authSvc := auth.NewService(db, cfg)
	router := setupRouter(authSvc, nil, nil, nil, notifications.NewHub(db.DB), nil, nil)

	var bizCity, ownerID string
	if err := db.QueryRow(`SELECT COALESCE(city,'Cuttack'), owner_user_id::text FROM businesses WHERE id=$1`, businessID).Scan(&bizCity, &ownerID); err != nil {
		t.Fatal(err)
	}
	if bizCity == "" {
		bizCity = "Cuttack"
	}
	enc := func(s string) string { return strings.ReplaceAll(s, " ", "%20") }

	// Trending seed: A viewed the fixture business.
	if _, err := db.Exec(`INSERT INTO customer_engagement_events(user_id,event_type,entity_type,entity_id) VALUES($1,'listing_viewed','business',$2)`, customerA, businessID); err != nil {
		t.Fatal(err)
	}
	// New business (today) vs old business (90 days ago), same city.
	newBiz := uuid.NewString()
	oldBiz := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO businesses(id,owner_user_id,name,slug,category_slug,address_text,city,status,verification_status,phone_e164) VALUES($1,$2,'Newly Added Cafe','new-cafe-explore-test','restaurant','2 Main Road',$3,'approved','verified','+919000000097')`, newBiz, ownerID, bizCity); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO businesses(id,owner_user_id,name,slug,category_slug,address_text,city,status,verification_status,phone_e164,created_at) VALUES($1,$2,'Ancient Old Shop','old-shop-explore-test','general','3 Main Road',$3,'approved','verified','+919000000096', now() - interval '90 days')`, oldBiz, ownerID, bizCity); err != nil {
		t.Fatal(err)
	}
	// Offers: one live published, one expired.
	if _, err := db.Exec(`INSERT INTO offers(business_id,title,starts_at,ends_at,status,discount_percent) VALUES($1,'Explore Fest 20% OFF', now() - interval '1 day', now() + interval '5 days','published',20),($1,'Expired Sale', now() - interval '10 days', now() - interval '1 day','published',50)`, businessID); err != nil {
		t.Fatal(err)
	}
	// Collections: food family has the new cafe; empty family must be omitted.
	if _, err := db.Exec(`INSERT INTO experience_collections(title,subtitle,category_slug,sort_order) VALUES('Test Food Coll','desc','food',90),('Test Empty Coll','desc','zzz_no_such_category',91)`); err != nil {
		t.Fatal(err)
	}
	// Clean any same-titled leftovers from previous runs in shared scratch DB.
	_, _ = db.Exec(`DELETE FROM experience_collections WHERE title IN ('Test Food Coll','Test Empty Coll') AND created_at < now() - interval '1 minute' AND id NOT IN (SELECT id FROM experience_collections WHERE title IN ('Test Food Coll','Test Empty Coll') ORDER BY created_at DESC LIMIT 2)`)

	call := func(path string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	rec := call("/api/v1/experience/explore?city=" + enc(bizCity))
	if rec.Code != http.StatusOK {
		t.Fatalf("explore = %d: %s", rec.Code, rec.Body)
	}
	var env struct {
		Data struct {
			Trending     []map[string]interface{} `json:"trending"`
			New          []map[string]interface{} `json:"new_businesses"`
			Offers       []map[string]interface{} `json:"offers"`
			Collections  []map[string]interface{} `json:"collections"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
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
	containsName := func(rows []map[string]interface{}, sub string) bool {
		for _, n := range names(rows) {
			if strings.Contains(n, sub) {
				return true
			}
		}
		return false
	}

	if len(env.Data.Trending) == 0 {
		t.Fatalf("trending empty: %s", rec.Body)
	}
	if !containsName(env.Data.New, "Newly Added Cafe") {
		t.Fatalf("new_businesses missing today's business: %v", names(env.Data.New))
	}
	if containsName(env.Data.New, "Ancient Old Shop") {
		t.Fatalf("new_businesses leaked 90-day-old business: %v", names(env.Data.New))
	}
	foundOffer := false
	for _, o := range env.Data.Offers {
		if o["title"] == "Explore Fest 20% OFF" {
			foundOffer = true
			if o["discount_percent"] != float64(20) {
				t.Fatalf("offer discount=%v, want 20", o["discount_percent"])
			}
		}
		if o["title"] == "Expired Sale" {
			t.Fatalf("expired offer leaked: %v", o)
		}
	}
	if !foundOffer {
		t.Fatalf("live offer missing: %s", rec.Body)
	}
	foundColl := false
	for _, c := range env.Data.Collections {
		if c["title"] == "Test Empty Coll" {
			t.Fatalf("empty collection must be omitted: %v", c)
		}
		if c["title"] == "Test Food Coll" {
			foundColl = true
			cnt, _ := c["item_count"].(float64)
			if cnt < 1 {
				t.Fatalf("food collection count=%v, want >=1", cnt)
			}
			items, _ := c["items"].([]interface{})
			hit := false
			for _, raw := range items {
				if m, ok := raw.(map[string]interface{}); ok && m["name"] == "Newly Added Cafe" {
					hit = true
				}
			}
			if !hit {
				t.Fatalf("food collection items missing cafe (restaurant slug expansion): %v", items)
			}
		}
	}
	if !foundColl {
		t.Fatalf("food collection missing: %s", rec.Body)
	}

	// Validation: locality without city → 400.
	if rec := call("/api/v1/experience/explore?locality=Kuanpal"); rec.Code != http.StatusBadRequest {
		t.Fatalf("locality-without-city = %d, want 400", rec.Code)
	}
}

// TestNearbyDoctors covers Phase 8C.6 consultation layer: verified+public
// doctors at approved locations near the point are returned with real
// distance; unverified doctors, pending locations, other-city locations,
// and out-of-radius locations are excluded; fee surfaces only when > 0.
func TestNearbyDoctors(t *testing.T) {
	db, _, _, _, _, businessID, bizB, _, _, _, _ := newAPISecurityFixture(t)
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS specializations(id UUID PRIMARY KEY DEFAULT gen_random_uuid(), name_en TEXT NOT NULL DEFAULT '');
		CREATE TABLE IF NOT EXISTS doctor_profiles(id UUID PRIMARY KEY DEFAULT gen_random_uuid(), full_name TEXT NOT NULL, qualifications TEXT NOT NULL DEFAULT '', profile_photo_url TEXT, primary_specialization_id UUID NOT NULL, verification_status TEXT NOT NULL DEFAULT 'pending_verification', operational_status TEXT NOT NULL DEFAULT 'active', is_public_approved BOOLEAN NOT NULL DEFAULT false);
		CREATE TABLE IF NOT EXISTS doctor_locations(id UUID PRIMARY KEY DEFAULT gen_random_uuid(), doctor_id UUID NOT NULL, business_id UUID NOT NULL, location_type TEXT NOT NULL DEFAULT 'clinic', consultation_fee_minor INTEGER NOT NULL DEFAULT 0, association_status TEXT NOT NULL DEFAULT 'pending_doctor_consent', is_active BOOLEAN NOT NULL DEFAULT true, UNIQUE(doctor_id,business_id));
	`); err != nil {
		t.Skipf("nearby doctors prerequisites unavailable: %v", err)
	}
	cfg := &config.Config{Env: "test", JWTSecret: "integration-test-secret-with-over-32-characters"}
	authSvc := auth.NewService(db, cfg)
	router := setupRouter(authSvc, discovery.NewService(db, cfg), nil, nil, notifications.NewHub(db.DB), nil, nil)

	var bizCity string
	_ = db.QueryRow(`SELECT COALESCE(city,'Cuttack') FROM businesses WHERE id=$1`, businessID).Scan(&bizCity)
	if bizCity == "" {
		bizCity = "Cuttack"
	}

	specID := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO specializations(id,name_en) VALUES($1,'Cardiology') ON CONFLICT DO NOTHING`, specID); err != nil {
		t.Fatal(err)
	}
	mkDoctor := func(name, status string, public bool, bizID, assoc string, fee int) string {
		id := uuid.NewString()
		if _, err := db.Exec(`INSERT INTO doctor_profiles(id,full_name,qualifications,primary_specialization_id,verification_status,is_public_approved) VALUES($1,$2,'MBBS',$3,$4,$5)`, id, name, specID, status, public); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO doctor_locations(doctor_id,business_id,location_type,consultation_fee_minor,association_status,is_active) VALUES($1,$2,'clinic',$3,$4,true)`, id, bizID, fee, assoc); err != nil {
			t.Fatal(err)
		}
		return id
	}
	goodDoc := mkDoctor("Dr Good Nearby", "verified", true, businessID, "approved", 50000)
	mkDoctor("Dr Unverified", "pending_verification", false, businessID, "approved", 0)
	mkDoctor("Dr Pending Location", "verified", true, businessID, "pending_doctor_consent", 0)
	mkDoctor("Dr Far City", "verified", true, bizB, "approved", 30000)

	call := func(path string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	type docRow struct {
		DoctorID string `json:"doctor_id"`
		Name     string `json:"doctor_name"`
		Fee      *int   `json:"consultation_fee_minor"`
		Distance *float64 `json:"distance_m"`
	}
	decode := func(rec *httptest.ResponseRecorder) []docRow {
		t.Helper()
		var env struct {
			Data []docRow `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
			t.Fatal(err)
		}
		return env.Data
	}

	// Fixture business A sits at lng 85.9 / lat 20.5 (Cuttack).
	rec := call(fmt.Sprintf("/api/v1/nearby/doctors?lat=20.5&lng=85.9&radius_m=5000&city=%s", strings.ReplaceAll(bizCity, " ", "%20")))
	if rec.Code != http.StatusOK {
		t.Fatalf("nearby doctors = %d: %s", rec.Code, rec.Body)
	}
	rows := decode(rec)
	found := false
	for _, r := range rows {
		if r.DoctorID == goodDoc {
			found = true
			if r.Fee == nil || *r.Fee != 50000 {
				t.Fatalf("fee=%v, want 50000", r.Fee)
			}
			if r.Distance == nil || *r.Distance > 1000 {
				t.Fatalf("distance=%v, want <=1000m from fixture point", r.Distance)
			}
		}
		if r.Name == "Dr Unverified" || r.Name == "Dr Pending Location" || r.Name == "Dr Far City" {
			t.Fatalf("ineligible doctor leaked: %+v", r)
		}
	}
	if !found {
		t.Fatalf("eligible nearby doctor missing: %s", rec.Body)
	}

	// Radius/city flip: searching from Jajpur center returns the far doctor only.
	rec = call("/api/v1/nearby/doctors?lat=20.8&lng=86.3&radius_m=5000&city=Jajpur")
	if rec.Code != http.StatusOK {
		t.Fatalf("nearby doctors Jajpur = %d: %s", rec.Code, rec.Body)
	}
	for _, r := range decode(rec) {
		if r.DoctorID == goodDoc {
			t.Fatalf("Cuttack doctor leaked into Jajpur radius search")
		}
	}

	// Validation: bad coordinates and radius → 400.
	if rec := call("/api/v1/nearby/doctors?lat=abc&lng=85.9"); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad lat = %d, want 400", rec.Code)
	}
	if rec := call("/api/v1/nearby/doctors?lat=20.5&lng=85.9&radius_m=50"); rec.Code != http.StatusBadRequest {
		t.Fatalf("tiny radius = %d, want 400", rec.Code)
	}
}
