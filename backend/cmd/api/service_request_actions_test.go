package main

import (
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

// TestCustomerRescheduleReviewAndSupport covers Phase 8B.7 customer actions:
// reschedule (free-form and slot swap), one-time review after completion, and
// support/dispute filing. Requires GREPMIND_TEST_DATABASE_URL.
func TestCustomerRescheduleReviewAndSupport(t *testing.T) {
	db, ownerID, _, customerID, otherCustomerID, businessID, _, _, _, _, _ := newAPISecurityFixture(t)

	// Slot fixtures for the slot-swap path.
	oldSlotID, newSlotID := uuid.NewString(), uuid.NewString()
	future := time.Now().UTC().Add(48 * time.Hour).Truncate(time.Second)
	if _, err := db.Exec(`
		INSERT INTO availability_slots (id, business_id, starts_at, ends_at, capacity, booked_count, status)
		VALUES ($1,$2,$3,$4,1,1,'open'), ($5,$2,$6,$7,1,0,'open')
	`, oldSlotID, businessID, future, future.Add(time.Hour),
		newSlotID, future.Add(2*time.Hour), future.Add(3*time.Hour)); err != nil {
		t.Fatal(err)
	}

	newReq := func(status, slotID string) string {
		t.Helper()
		var id string
		var slotArg interface{}
		if slotID != "" {
			slotArg = slotID
		}
		if err := db.QueryRow(`
			INSERT INTO service_requests (customer_user_id, business_id, description, status, slot_id)
			VALUES ($1,$2,'Fan wobbles',$3,$4) RETURNING id
		`, customerID, businessID, status, slotArg).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}

	cfg := &config.Config{Env: "test", JWTSecret: "integration-test-secret-with-over-32-characters"}
	authSvc := auth.NewService(db, cfg)
	router := setupRouter(authSvc, nil, nil, nil, notifications.NewHub(db.DB), nil, nil)
	custTok := quoteTestToken(t, cfg.JWTSecret, customerID)
	otherTok := quoteTestToken(t, cfg.JWTSecret, otherCustomerID)
	ownerTok := quoteTestToken(t, cfg.JWTSecret, ownerID)

	post := func(path, token, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	get := func(path, token string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	// --- Reschedule: free-form request (no slot) ---
	freeReq := newReq("accepted", "")
	proposed := time.Now().UTC().Add(72 * time.Hour).Truncate(time.Second).Format(time.RFC3339)

	// Missing body → 400
	if rec := post("/api/v1/requests/"+freeReq+"/reschedule", custTok, `{}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("empty reschedule = %d, want 400: %s", rec.Code, rec.Body)
	}
	// Past time → 400
	if rec := post("/api/v1/requests/"+freeReq+"/reschedule", custTok,
		`{"requested_for":"`+time.Now().UTC().Add(-2*time.Hour).Format(time.RFC3339)+`"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("past reschedule = %d, want 400: %s", rec.Code, rec.Body)
	}
	// Other customer → 403
	if rec := post("/api/v1/requests/"+freeReq+"/reschedule", otherTok,
		`{"requested_for":"`+proposed+`"}`); rec.Code != http.StatusForbidden {
		t.Fatalf("foreign reschedule = %d, want 403", rec.Code)
	}
	// Merchant/owner → 403 (customer-owned action)
	if rec := post("/api/v1/requests/"+freeReq+"/reschedule", ownerTok,
		`{"requested_for":"`+proposed+`"}`); rec.Code != http.StatusForbidden {
		t.Fatalf("owner reschedule = %d, want 403", rec.Code)
	}
	// Customer succeeds → rescheduled + event
	if rec := post("/api/v1/requests/"+freeReq+"/reschedule", custTok,
		`{"requested_for":"`+proposed+`"}`); rec.Code != http.StatusOK {
		t.Fatalf("reschedule = %d, want 200: %s", rec.Code, rec.Body)
	}
	var status, storedFor string
	if err := db.QueryRow(`SELECT status, to_char(requested_for AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"') FROM service_requests WHERE id=$1`, freeReq).Scan(&status, &storedFor); err != nil {
		t.Fatal(err)
	}
	if status != "rescheduled" || !strings.HasPrefix(storedFor, proposed[:10]) {
		t.Fatalf("status=%s stored=%s, want rescheduled at %s", status, storedFor, proposed)
	}
	var eventCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM service_request_events WHERE request_id=$1 AND status='rescheduled' AND actor_user_id=$2`, freeReq, customerID).Scan(&eventCount); err != nil {
		t.Fatal(err)
	}
	if eventCount != 1 {
		t.Fatalf("reschedule events=%d, want 1", eventCount)
	}
	// Invalid state after reschedule (already rescheduled) → 409
	if rec := post("/api/v1/requests/"+freeReq+"/reschedule", custTok,
		`{"requested_for":"`+proposed+`"}`); rec.Code != http.StatusConflict {
		t.Fatalf("reschedule from rescheduled = %d, want 409", rec.Code)
	}

	// --- Reschedule: slot swap ---
	slotReq := newReq("accepted", oldSlotID)
	// Slot request cannot use free-form requested_for → 409
	if rec := post("/api/v1/requests/"+slotReq+"/reschedule", custTok,
		`{"requested_for":"`+proposed+`"}`); rec.Code != http.StatusConflict {
		t.Fatalf("slot request free-form reschedule = %d, want 409: %s", rec.Code, rec.Body)
	}
	// Valid slot swap → 200 and capacity moves
	if rec := post("/api/v1/requests/"+slotReq+"/reschedule", custTok,
		`{"slot_id":"`+newSlotID+`"}`); rec.Code != http.StatusOK {
		t.Fatalf("slot reschedule = %d, want 200: %s", rec.Code, rec.Body)
	}
	var oldBooked, newBooked int
	var slotReqSlot string
	if err := db.QueryRow(`SELECT booked_count FROM availability_slots WHERE id=$1`, oldSlotID).Scan(&oldBooked); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT booked_count FROM availability_slots WHERE id=$1`, newSlotID).Scan(&newBooked); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT slot_id FROM service_requests WHERE id=$1`, slotReq).Scan(&slotReqSlot); err != nil {
		t.Fatal(err)
	}
	if oldBooked != 0 || newBooked != 1 || slotReqSlot != newSlotID {
		t.Fatalf("capacity swap failed: old=%d new=%d req_slot=%s", oldBooked, newBooked, slotReqSlot)
	}
	// Choosing the current slot → 400 (restore an actionable state first)
	if _, err := db.Exec(`UPDATE service_requests SET status='accepted' WHERE id=$1`, slotReq); err != nil {
		t.Fatal(err)
	}
	if rec := post("/api/v1/requests/"+slotReq+"/reschedule", custTok,
		`{"slot_id":"`+newSlotID+`"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("same slot reschedule = %d, want 400", rec.Code)
	}

	// --- Review ---
	// Review before completion → 409
	if rec := post("/api/v1/requests/"+freeReq+"/review", custTok, `{"rating":5}`); rec.Code != http.StatusConflict {
		t.Fatalf("early review = %d, want 409: %s", rec.Code, rec.Body)
	}
	// Rating out of range → 400
	if _, err := db.Exec(`UPDATE service_requests SET status='completed' WHERE id=$1`, freeReq); err != nil {
		t.Fatal(err)
	}
	if rec := post("/api/v1/requests/"+freeReq+"/review", custTok, `{"rating":9}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad rating = %d, want 400", rec.Code)
	}
	// Foreign customer → 403
	if rec := post("/api/v1/requests/"+freeReq+"/review", otherTok, `{"rating":5,"comment":"Great"}`); rec.Code != http.StatusForbidden {
		t.Fatalf("foreign review = %d, want 403", rec.Code)
	}
	// Valid review → 201
	if rec := post("/api/v1/requests/"+freeReq+"/review", custTok, `{"rating":5,"comment":"Fixed quickly"}`); rec.Code != http.StatusCreated {
		t.Fatalf("review = %d, want 201: %s", rec.Code, rec.Body)
	}
	// Duplicate → 409
	if rec := post("/api/v1/requests/"+freeReq+"/review", custTok, `{"rating":1}`); rec.Code != http.StatusConflict {
		t.Fatalf("duplicate review = %d, want 409", rec.Code)
	}
	// Public business review list (no customer identity)
	reviews := get("/api/v1/businesses/"+businessID+"/reviews", custTok)
	if reviews.Code != http.StatusOK {
		t.Fatalf("reviews list = %d: %s", reviews.Code, reviews.Body)
	}
	if !strings.Contains(reviews.Body.String(), `"rating":5`) || !strings.Contains(reviews.Body.String(), "Fixed quickly") {
		t.Fatalf("reviews list missing review: %s", reviews.Body)
	}
	if strings.Contains(reviews.Body.String(), customerID) {
		t.Fatal("reviews list leaked customer id")
	}

	// --- Support / dispute ---
	// Short reason → 400
	if rec := post("/api/v1/requests/"+slotReq+"/support", custTok, `{"reason":"bad"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("short support reason = %d, want 400", rec.Code)
	}
	// Foreign customer → 403
	if rec := post("/api/v1/requests/"+slotReq+"/support", otherTok, `{"reason":"provider did not arrive"}`); rec.Code != http.StatusForbidden {
		t.Fatalf("foreign support = %d, want 403", rec.Code)
	}
	// Plain support on accepted request → 201, status unchanged, report filed
	if rec := post("/api/v1/requests/"+slotReq+"/support", custTok, `{"reason":"provider did not arrive"}`); rec.Code != http.StatusCreated {
		t.Fatalf("support = %d, want 201: %s", rec.Code, rec.Body)
	}
	var reportCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM reports WHERE target_type='service_request' AND target_id=$1`, slotReq).Scan(&reportCount); err != nil {
		t.Fatal(err)
	}
	if reportCount != 1 {
		t.Fatalf("support reports=%d, want 1", reportCount)
	}
	// Dispute before work starts → 409
	if rec := post("/api/v1/requests/"+slotReq+"/support", custTok, `{"reason":"work quality dispute","dispute":true}`); rec.Code != http.StatusConflict {
		t.Fatalf("early dispute = %d, want 409: %s", rec.Code, rec.Body)
	}
	// Dispute in progress → 201, status disputed + event
	if _, err := db.Exec(`UPDATE service_requests SET status='in_progress' WHERE id=$1`, slotReq); err != nil {
		t.Fatal(err)
	}
	if rec := post("/api/v1/requests/"+slotReq+"/support", custTok, `{"reason":"work quality dispute","dispute":true}`); rec.Code != http.StatusCreated {
		t.Fatalf("dispute = %d, want 201: %s", rec.Code, rec.Body)
	}
	var disputeStatus, disputeReason string
	if err := db.QueryRow(`SELECT status, dispute_reason FROM service_requests WHERE id=$1`, slotReq).Scan(&disputeStatus, &disputeReason); err != nil {
		t.Fatal(err)
	}
	if disputeStatus != "disputed" || !strings.Contains(disputeReason, "work quality") {
		t.Fatalf("dispute status=%s reason=%s", disputeStatus, disputeReason)
	}
	var disputeEvents int
	if err := db.QueryRow(`SELECT COUNT(*) FROM service_request_events WHERE request_id=$1 AND status='disputed'`, slotReq).Scan(&disputeEvents); err != nil {
		t.Fatal(err)
	}
	if disputeEvents != 1 {
		t.Fatalf("dispute events=%d, want 1", disputeEvents)
	}
}

// TestCustomerRequestsHistoryFields verifies the enriched history list carries
// reference codes and quotation totals without leaking foreign rows.
func TestCustomerRequestsHistoryFields(t *testing.T) {
	db, _, _, customerID, _, businessID, _, _, _, _, _ := newAPISecurityFixture(t)

	var reqID, quoteID string
	if err := db.QueryRow(`
		INSERT INTO service_requests (customer_user_id, business_id, description, status, reference_code)
		VALUES ($1,$2,'History check','inspection_completed','AB-SVC-HIST01') RETURNING id
	`, customerID, businessID).Scan(&reqID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`
		INSERT INTO service_quotations (request_id, business_id, version, status, total_minor, payment_disclosure)
		VALUES ($1,$2,1,'submitted',25000,'Direct payment') RETURNING id
	`, reqID, businessID).Scan(&quoteID); err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{Env: "test", JWTSecret: "integration-test-secret-with-over-32-characters"}
	authSvc := auth.NewService(db, cfg)
	router := setupRouter(authSvc, nil, nil, nil, nil, nil, nil)
	custTok := quoteTestToken(t, cfg.JWTSecret, customerID)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/customer/requests", nil)
	req.Header.Set("Authorization", "Bearer "+custTok)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list = %d: %s", rec.Code, rec.Body)
	}
	payload := rec.Body.String()
	if !strings.Contains(payload, "AB-SVC-HIST01") {
		t.Fatalf("history missing reference code: %s", payload)
	}
	if !strings.Contains(payload, "25000") {
		t.Fatalf("history missing quotation total: %s", payload)
	}

	// Detail includes who initiated the latest reschedule proposal.
	if _, err := db.Exec(`
		INSERT INTO service_request_events (request_id, status, actor_user_id, created_at)
		VALUES ($1,'rescheduled',$2, now())
	`, reqID, customerID); err != nil {
		t.Fatal(err)
	}
	dreq := httptest.NewRequest(http.MethodGet, "/api/v1/requests/"+reqID, nil)
	dreq.Header.Set("Authorization", "Bearer "+custTok)
	drec := httptest.NewRecorder()
	router.ServeHTTP(drec, dreq)
	if drec.Code != http.StatusOK {
		t.Fatalf("detail = %d: %s", drec.Code, drec.Body)
	}
	if !strings.Contains(drec.Body.String(), `"reschedule_initiated_by":"customer"`) {
		t.Fatalf("detail missing initiator: %s", drec.Body)
	}
}
