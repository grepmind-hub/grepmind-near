package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"grepmind-near/backend/internal/auth"
	"grepmind-near/backend/internal/discovery"
	"grepmind-near/backend/internal/notifications"
	"grepmind-near/backend/pkg/config"
)

// TestEngagementNotifications covers Phase 8C.10: offer fanout gating
// (follow opt-in, marketing opt-in, opt-out, quiet hours, daily cap,
// dedup), price-drop alerts, reminder scanning with quiet-hours delay,
// and the price-alert endpoints.
func TestEngagementNotifications(t *testing.T) {
	db, _, _, customerA, customerB, businessID, _, _, _, _, _ := newAPISecurityFixture(t)
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS customer_preferences(user_id UUID PRIMARY KEY, favorite_categories TEXT[] NOT NULL DEFAULT ARRAY[]::TEXT[], personalization_opt_out BOOLEAN NOT NULL DEFAULT false, marketing_opt_in BOOLEAN NOT NULL DEFAULT false, quiet_hours JSONB NOT NULL DEFAULT '{}'::jsonb, created_at TIMESTAMPTZ NOT NULL DEFAULT now(), updated_at TIMESTAMPTZ NOT NULL DEFAULT now());
		CREATE TABLE IF NOT EXISTS customer_follows(user_id UUID NOT NULL, business_id UUID NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT now(), PRIMARY KEY (user_id, business_id));
		CREATE TABLE IF NOT EXISTS notifications(id UUID PRIMARY KEY DEFAULT gen_random_uuid(), user_id UUID, business_id UUID, title TEXT NOT NULL, body TEXT NOT NULL, event_type TEXT NOT NULL, reference_id TEXT, payload JSONB DEFAULT '{}', is_read BOOLEAN NOT NULL DEFAULT false, created_at TIMESTAMPTZ NOT NULL DEFAULT now());
		ALTER TABLE notifications ADD COLUMN IF NOT EXISTS dedup_key TEXT;
		CREATE UNIQUE INDEX IF NOT EXISTS notifications_dedup_idx ON notifications (user_id, dedup_key) WHERE dedup_key IS NOT NULL;
		CREATE TABLE IF NOT EXISTS price_alerts(user_id UUID NOT NULL, product_id UUID NOT NULL, baseline_price DOUBLE PRECISION NOT NULL, is_active BOOLEAN NOT NULL DEFAULT true, created_at TIMESTAMPTZ NOT NULL DEFAULT now(), updated_at TIMESTAMPTZ NOT NULL DEFAULT now(), PRIMARY KEY (user_id, product_id));
		CREATE TABLE IF NOT EXISTS specializations(id UUID PRIMARY KEY DEFAULT gen_random_uuid(), name_en TEXT NOT NULL DEFAULT '');
		CREATE TABLE IF NOT EXISTS doctor_profiles(id UUID PRIMARY KEY DEFAULT gen_random_uuid(), full_name TEXT NOT NULL, qualifications TEXT NOT NULL DEFAULT '', profile_photo_url TEXT, primary_specialization_id UUID NOT NULL, verification_status TEXT NOT NULL DEFAULT 'pending_verification', operational_status TEXT NOT NULL DEFAULT 'active', is_public_approved BOOLEAN NOT NULL DEFAULT false);
		CREATE TABLE IF NOT EXISTS doctor_locations(id UUID PRIMARY KEY DEFAULT gen_random_uuid(), doctor_id UUID NOT NULL, business_id UUID NOT NULL, location_type TEXT NOT NULL DEFAULT 'clinic', consultation_fee_minor INTEGER NOT NULL DEFAULT 0, association_status TEXT NOT NULL DEFAULT 'pending_doctor_consent', is_active BOOLEAN NOT NULL DEFAULT true, UNIQUE(doctor_id,business_id));
		ALTER TABLE service_requests ADD COLUMN IF NOT EXISTS doctor_id UUID;
		ALTER TABLE service_requests ADD COLUMN IF NOT EXISTS doctor_location_id UUID;
		ALTER TABLE service_requests ADD COLUMN IF NOT EXISTS requested_for TIMESTAMPTZ;
		ALTER TABLE service_requests ADD COLUMN IF NOT EXISTS consultation_fee_minor INTEGER;
		ALTER TABLE service_requests ADD COLUMN IF NOT EXISTS reference_code TEXT;
	`); err != nil {
		t.Skipf("engagement prerequisites unavailable: %v", err)
	}
	cfg := &config.Config{Env: "test", JWTSecret: "integration-test-secret-with-over-32-characters"}
	authSvc := auth.NewService(db, cfg)
	hub := notifications.NewHub(db.DB)
	router := setupRouter(authSvc, discovery.NewService(db, cfg), nil, nil, hub, nil, nil)
	tokA := quoteTestToken(t, cfg.JWTSecret, customerA)
	ctx := context.Background()

	ist := time.FixedZone("Asia/Kolkata", 5*3600+1800)
	nowIST := time.Now().In(ist)
	quietStart := nowIST.Add(-time.Hour).Format("15:04")
	quietEnd := nowIST.Add(time.Hour).Format("15:04")

	// Users: A follows business (no quiet), B marketing opt-in WITH quiet
	// hours covering now, C follows but opted out of personalization.
	userC := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO users(id,phone_e164) VALUES($1,'+919000000003')`, userC); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO customer_follows(user_id,business_id) VALUES($1,$2),($3,$2)`, customerA, businessID, userC); err != nil {
		t.Fatal(err)
	}
	for _, seed := range []struct {
		user                         string
		marketing, optOut            bool
		quietStart, quietEnd         string
	}{
		{customerA, false, false, "", ""},
		{customerB, true, false, quietStart, quietEnd},
		{userC, true, true, "", ""},
	} {
		quietJSON := "{}"
		if seed.quietStart != "" {
			quietJSON = `{"start":"` + seed.quietStart + `","end":"` + seed.quietEnd + `"}`
		}
		if _, err := db.Exec(`INSERT INTO customer_preferences(user_id,marketing_opt_in,personalization_opt_out,quiet_hours) VALUES($1,$2,$3,$4::jsonb)
			ON CONFLICT (user_id) DO UPDATE SET marketing_opt_in=EXCLUDED.marketing_opt_in, personalization_opt_out=EXCLUDED.personalization_opt_out, quiet_hours=EXCLUDED.quiet_hours`,
			seed.user, seed.marketing, seed.optOut, quietJSON); err != nil {
			t.Fatal(err)
		}
	}

	countNotifs := func(userID, dedupPrefix string) int {
		var n int
		_ = db.QueryRow(`SELECT count(*) FROM notifications WHERE user_id=$1 AND dedup_key LIKE $2`, userID, dedupPrefix+"%").Scan(&n)
		return n
	}

	// Offer fanout: A (follower) notified; B (quiet hours) not; C (opt-out) not.
	offerID := uuid.NewString()
	fanoutOfferPublished(ctx, db, hub, businessID, offerID, "Winter Sale")
	if got := countNotifs(customerA, "offer_published:"); got != 1 {
		t.Fatalf("follower notifications=%d, want 1", got)
	}
	if got := countNotifs(customerB, "offer_published:"); got != 0 {
		t.Fatalf("quiet-hours marketing user notifications=%d, want 0", got)
	}
	if got := countNotifs(userC, "offer_published:"); got != 0 {
		t.Fatalf("opted-out user notifications=%d, want 0", got)
	}
	// Dedup: same offer again → no new row.
	fanoutOfferPublished(ctx, db, hub, businessID, offerID, "Winter Sale")
	if got := countNotifs(customerA, "offer_published:"); got != 1 {
		t.Fatalf("dedup failed, follower notifications=%d, want 1", got)
	}
	// Daily cap: with cap=1, a second distinct offer must not notify A.
	t.Setenv("ENGAGEMENT_PROMO_DAILY_CAP", "1")
	fanoutOfferPublished(ctx, db, hub, businessID, uuid.NewString(), "Second Sale")
	if got := countNotifs(customerA, "offer_published:"); got != 1 {
		t.Fatalf("daily cap failed, follower notifications=%d, want 1", got)
	}
	t.Setenv("ENGAGEMENT_PROMO_DAILY_CAP", "2")

	// Price alerts: create (baseline=current), drop notifies once, delete stops.
	prodID := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO products(id,business_id,name,price,currency,is_published,stock_status) VALUES($1,$2,'Alert Widget',500,'INR',true,'in_stock')`, prodID, businessID); err != nil {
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
	if rec := call(http.MethodPost, "/api/v1/customer/price-alerts", tokA, `{"product_id":"`+prodID+`"}`); rec.Code != http.StatusCreated {
		t.Fatalf("create price alert = %d: %s", rec.Code, rec.Body)
	}
	if rec := call(http.MethodPost, "/api/v1/customer/price-alerts", tokA, `{"product_id":"`+uuid.NewString()+`"}`); rec.Code != http.StatusNotFound {
		t.Fatalf("bogus price alert = %d, want 404", rec.Code)
	}
	rec := call(http.MethodGet, "/api/v1/customer/price-alerts", tokA, "")
	var listEnv struct {
		Data []map[string]interface{} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listEnv); err != nil {
		t.Fatal(err)
	}
	if len(listEnv.Data) != 1 || listEnv.Data[0]["baseline_price"] != float64(500) {
		t.Fatalf("price alert list wrong: %s", rec.Body)
	}
	checkPriceDropAlerts(ctx, db, hub, prodID, 450)
	checkPriceDropAlerts(ctx, db, hub, prodID, 450) // dedup at same price
	if got := countNotifs(customerA, "price_drop:"); got != 1 {
		t.Fatalf("price drop notifications=%d, want 1", got)
	}
	checkPriceDropAlerts(ctx, db, hub, prodID, 400) // lower again → new alert
	if got := countNotifs(customerA, "price_drop:"); got != 2 {
		t.Fatalf("second drop notifications=%d, want 2", got)
	}
	if rec := call(http.MethodDelete, "/api/v1/customer/price-alerts/"+prodID, tokA, ""); rec.Code != http.StatusOK {
		t.Fatalf("delete price alert = %d: %s", rec.Code, rec.Body)
	}
	checkPriceDropAlerts(ctx, db, hub, prodID, 300)
	if got := countNotifs(customerA, "price_drop:"); got != 2 {
		t.Fatalf("inactive alert still fired, count=%d", got)
	}

	// Reminders: appointment for A (no quiet) fires once; service for B
	// (quiet covering now) is delayed.
	specID := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO specializations(id,name_en) VALUES($1,'Cardiology') ON CONFLICT DO NOTHING`, specID); err != nil {
		t.Fatal(err)
	}
	docID := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO doctor_profiles(id,full_name,qualifications,primary_specialization_id,verification_status,is_public_approved) VALUES($1,'Dr Remind','MBBS',$2,'verified',true)`, docID, specID); err != nil {
		t.Fatal(err)
	}
	locID := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO doctor_locations(id,doctor_id,business_id,location_type,consultation_fee_minor,association_status,is_active) VALUES($1,$2,$3,'clinic',50000,'approved',true)`, locID, docID, businessID); err != nil {
		t.Fatal(err)
	}
	apptID := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO service_requests(id,customer_user_id,business_id,doctor_id,doctor_location_id,description,status,requested_for,consultation_fee_minor) VALUES($1,$2,$3,$4,$5,'visit','confirmed', now() + interval '24 hours', 50000)`, apptID, customerA, businessID, docID, locID); err != nil {
		t.Fatalf("appointment seed: %v", err)
	}
	svcReqID := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO service_requests(id,customer_user_id,business_id,description,status,requested_for) VALUES($1,$2,$3,'fix','pending', now() + interval '24 hours')`, svcReqID, customerB, businessID); err != nil {
		t.Fatalf("service seed: %v", err)
	}
	scanDueReminders(ctx, db, hub)
	if got := countNotifs(customerA, "reminder:appointment:"); got != 1 {
		t.Fatalf("appointment reminder count=%d, want 1", got)
	}
	if got := countNotifs(customerB, "reminder:service:"); got != 0 {
		t.Fatalf("quiet-hours service reminder count=%d, want 0 (delayed)", got)
	}
	scanDueReminders(ctx, db, hub)
	if got := countNotifs(customerA, "reminder:appointment:"); got != 1 {
		t.Fatalf("reminder dedup failed, count=%d, want 1", got)
	}
}
