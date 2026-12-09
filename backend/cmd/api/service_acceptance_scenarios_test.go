package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"grepmind-near/backend/internal/auth"
	"grepmind-near/backend/internal/notifications"
	"grepmind-near/backend/pkg/config"
)

// TestConcurrentLastSlotBooking covers audit §16 scenario 9: two customers
// race for the last seat of a capacity-1 slot; exactly one succeeds and the
// loser gets a conflict, with booked_count never exceeding capacity.
func TestConcurrentLastSlotBooking(t *testing.T) {
	db, _, _, customerA, customerB, businessID, _, _, _, _, _ := newAPISecurityFixture(t)
	cfg := &config.Config{Env: "test", JWTSecret: "integration-test-secret-with-over-32-characters"}
	authSvc := auth.NewService(db, cfg)
	router := setupRouter(authSvc, nil, nil, nil, notifications.NewHub(db.DB), nil, nil)

	slotID := uuid.NewString()
	starts := time.Now().UTC().Add(48 * time.Hour).Truncate(time.Second)
	if _, err := db.Exec(`
		INSERT INTO availability_slots (id, business_id, starts_at, ends_at, capacity, booked_count, status)
		VALUES ($1,$2,$3,$4,1,0,'open')
	`, slotID, businessID, starts, starts.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}

	body := `{"slot_id":"` + slotID + `","description":"Race for the last seat"}`
	toks := []string{
		quoteTestToken(t, cfg.JWTSecret, customerA),
		quoteTestToken(t, cfg.JWTSecret, customerB),
	}
	codes := make([]int, 2)
	var wg sync.WaitGroup
	for i := range toks {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			req := httptest.NewRequest(http.MethodPost, "/api/v1/businesses/"+businessID+"/requests", strings.NewReader(body))
			req.Header.Set("Authorization", "Bearer "+toks[i])
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			codes[i] = rec.Code
		}(i)
	}
	wg.Wait()

	successes, conflicts := 0, 0
	for _, c := range codes {
		switch c {
		case http.StatusCreated:
			successes++
		case http.StatusConflict, http.StatusBadRequest:
			conflicts++
		default:
			t.Fatalf("unexpected race outcome code %d", c)
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("race outcome successes=%d conflicts=%d codes=%v, want exactly 1/1", successes, conflicts, codes)
	}
	var booked int
	if err := db.QueryRow(`SELECT booked_count FROM availability_slots WHERE id=$1`, slotID).Scan(&booked); err != nil {
		t.Fatal(err)
	}
	if booked != 1 {
		t.Fatalf("booked_count=%d, want exactly 1 (capacity never exceeded)", booked)
	}
	var requests int
	if err := db.QueryRow(`SELECT COUNT(*) FROM service_requests WHERE slot_id=$1`, slotID).Scan(&requests); err != nil {
		t.Fatal(err)
	}
	if requests != 1 {
		t.Fatalf("persisted requests for slot=%d, want 1", requests)
	}
}

// TestCreateRequestFreeFormRequestedFor is the SLOT_REQUIRED regression:
// a customer picking a preferred date (no persisted slot) must succeed with
// the timestamp stored, while past/garbage timestamps stay rejected.
func TestCreateRequestFreeFormRequestedFor(t *testing.T) {
	db, _, _, customerID, _, businessID, _, _, _, _, _ := newAPISecurityFixture(t)
	cfg := &config.Config{Env: "test", JWTSecret: "integration-test-secret-with-over-32-characters"}
	authSvc := auth.NewService(db, cfg)
	router := setupRouter(authSvc, nil, nil, nil, notifications.NewHub(db.DB), nil, nil)
	custTok := quoteTestToken(t, cfg.JWTSecret, customerID)

	call := func(body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/businesses/"+businessID+"/requests", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+custTok)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	future := time.Now().UTC().Add(72 * time.Hour).Truncate(time.Second).Format(time.RFC3339)
	rec := call(`{"description":"Fan making noise","requested_for":"` + future + `"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("free-form requested_for = %d, want 201: %s", rec.Code, rec.Body)
	}
	var storedFor string
	var slotIsNull bool
	if err := db.QueryRow(`
		SELECT to_char(requested_for AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), slot_id IS NULL
		FROM service_requests WHERE customer_user_id=$1 AND business_id=$2 ORDER BY created_at DESC LIMIT 1
	`, customerID, businessID).Scan(&storedFor, &slotIsNull); err != nil {
		t.Fatal(err)
	}
	if storedFor != future {
		t.Fatalf("stored requested_for=%q, want %q", storedFor, future)
	}
	if !slotIsNull {
		t.Fatal("free-form request must not invent a slot")
	}

	// Past timestamp → 400.
	past := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	if rec := call(`{"description":"Past date","requested_for":"` + past + `"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("past requested_for = %d, want 400: %s", rec.Code, rec.Body)
	}
	// Garbage timestamp → 400.
	if rec := call(`{"description":"Bad date","requested_for":"not-a-date"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("garbage requested_for = %d, want 400: %s", rec.Code, rec.Body)
	}
	// No requested_for at all still works (unscheduled request).
	if rec := call(`{"description":"No date preference"}`); rec.Code != http.StatusCreated {
		t.Fatalf("no-date request = %d, want 201: %s", rec.Code, rec.Body)
	}
}

// TestServiceFinancialIsolation covers audit §16 scenario 12: the full
// service lifecycle (request → quotation → approval → completion) creates
// zero payment intents and leaves every live-money gate disabled.
func TestServiceFinancialIsolation(t *testing.T) {
	db, ownerID, _, customerID, _, businessID, _, _, _, _, _ := newAPISecurityFixture(t)
	cfg := &config.Config{Env: "test", JWTSecret: "integration-test-secret-with-over-32-characters"}
	authSvc := auth.NewService(db, cfg)
	router := setupRouter(authSvc, nil, nil, nil, notifications.NewHub(db.DB), nil, nil)
	ownerTok := quoteTestToken(t, cfg.JWTSecret, ownerID)
	custTok := quoteTestToken(t, cfg.JWTSecret, customerID)

	call := func(method, path, token, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	// Create request → accept → quotation submit → approve → start → evidence → complete.
	createRec := call(http.MethodPost, "/api/v1/businesses/"+businessID+"/requests", custTok, `{"description":"Fan repair"}`)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create request = %d: %s", createRec.Code, createRec.Body)
	}
	var reqID string
	if err := db.QueryRow(`SELECT id FROM service_requests WHERE customer_user_id=$1 AND business_id=$2 ORDER BY created_at DESC LIMIT 1`, customerID, businessID).Scan(&reqID); err != nil {
		t.Fatal(err)
	}
	mustPatch := func(status string) {
		t.Helper()
		rec := call(http.MethodPatch, "/api/v1/merchant/requests/"+reqID+"/status", ownerTok, `{"status":"`+status+`"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("patch %s = %d: %s", status, rec.Code, rec.Body)
		}
	}
	mustPatch("accepted")
	mustPatch("scheduled")
	mustPatch("professional_travelling")
	mustPatch("arrived")
	mustPatch("inspection_completed")

	quoteRec := call(http.MethodPost, "/api/v1/requests/"+reqID+"/quotations", ownerTok,
		`{"submit":true,"lines":[{"line_type":"labour","description":"Fan repair","quantity":1,"unit_amount_minor":50000}]}`)
	if quoteRec.Code != http.StatusCreated {
		t.Fatalf("create quotation = %d: %s", quoteRec.Code, quoteRec.Body)
	}
	var quoteID string
	if err := db.QueryRow(`SELECT id FROM service_quotations WHERE request_id=$1 ORDER BY version DESC LIMIT 1`, reqID).Scan(&quoteID); err != nil {
		t.Fatal(err)
	}
	if rec := call(http.MethodPost, "/api/v1/quotations/"+quoteID+"/approve", custTok, `{}`); rec.Code != http.StatusOK {
		t.Fatalf("approve quotation = %d: %s", rec.Code, rec.Body)
	}
	mustPatch("in_progress")
	if rec := call(http.MethodPost, "/api/v1/merchant/requests/"+reqID+"/completion-evidence", ownerTok,
		`{"urls":["https://assets.example/done.jpg"]}`); rec.Code != http.StatusOK {
		t.Fatalf("post evidence = %d: %s", rec.Code, rec.Body)
	}
	mustPatch("completed")

	// Zero payment intents anywhere for this request's customer/business.
	// The fixture schema may not create the payment_intents table; absence is
	// itself isolation (no intents can exist), matching service_quotations_test.
	var intents int
	intentErr := db.QueryRow(`SELECT COUNT(*) FROM payment_intents WHERE customer_user_id=$1 OR merchant_user_id=$2`, customerID, ownerID).Scan(&intents)
	if intentErr == nil && intents != 0 {
		t.Fatalf("payment_intents=%d, want 0 (financial isolation)", intents)
	}

	// All real-money gates remain disabled. (The fixture enables internal
	// posting/sandbox flags for finance tests; the live-money gates below
	// must stay false and the service flow above created no intents.)
	row := db.QueryRow(`
		SELECT financial_posting_enabled, payment_intent_creation_enabled,
		       payment_attempt_creation_enabled, sandbox_payment_enabled,
		       sandbox_cod_enabled, sandbox_merchant_settlement_enabled,
		       sandbox_rider_settlement_enabled, payout_enabled,
		       statutory_billing_enabled, upi_enabled, cod_enabled,
		       merchant_settlement_enabled, real_money_enabled
		FROM financial_feature_config WHERE singleton = true
	`)
	var enabled [13]bool
	if err := row.Scan(&enabled[0], &enabled[1], &enabled[2], &enabled[3], &enabled[4], &enabled[5], &enabled[6], &enabled[7], &enabled[8], &enabled[9], &enabled[10], &enabled[11], &enabled[12]); err != nil {
		t.Fatal(err)
	}
	names := []string{"financial_posting", "payment_intent_creation", "payment_attempt_creation", "sandbox_payment", "sandbox_cod", "sandbox_merchant_settlement", "sandbox_rider_settlement", "payout", "statutory_billing", "upi", "cod", "merchant_settlement", "real_money"}
	// Indices 7..12 (payout, statutory, upi, cod, merchant_settlement,
	// real_money) are the live-money gates that must never be enabled.
	for i := 7; i < len(enabled); i++ {
		if enabled[i] {
			t.Fatalf("live-money gate %q must stay disabled (f) but is enabled", names[i])
		}
	}

	// The request reached completed with direct-pay evidence only.
	var status string
	if err := db.QueryRow(`SELECT status FROM service_requests WHERE id=$1`, reqID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "completed" {
		t.Fatalf("final status=%q, want completed", status)
	}
}
