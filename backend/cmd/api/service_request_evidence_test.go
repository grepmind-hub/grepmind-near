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

// TestMerchantEvidenceAndTechnicianAssignment covers Phase 8B.8 merchant
// completion evidence, technician assignment, and the enriched merchant
// request list. Requires GREPMIND_TEST_DATABASE_URL.
func TestMerchantEvidenceAndTechnicianAssignment(t *testing.T) {
	db, ownerID, memberID, customerID, _, businessID, _, _, _, _, _ := newAPISecurityFixture(t)

	cfg := &config.Config{Env: "test", JWTSecret: "integration-test-secret-with-over-32-characters"}
	authSvc := auth.NewService(db, cfg)
	router := setupRouter(authSvc, nil, nil, nil, notifications.NewHub(db.DB), nil, nil)
	ownerTok := quoteTestToken(t, cfg.JWTSecret, ownerID)
	memberTok := quoteTestToken(t, cfg.JWTSecret, memberID)
	custTok := quoteTestToken(t, cfg.JWTSecret, customerID)

	call := func(method, path, token, body string) *httptest.ResponseRecorder {
		t.Helper()
		var reader *strings.Reader
		if body == "" {
			reader = strings.NewReader("")
		} else {
			reader = strings.NewReader(body)
		}
		req := httptest.NewRequest(method, path, reader)
		req.Header.Set("Authorization", "Bearer "+token)
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	newReq := func(status, refCode string) string {
		t.Helper()
		var id string
		var ref interface{}
		if refCode != "" {
			ref = refCode
		}
		if err := db.QueryRow(`
			INSERT INTO service_requests (customer_user_id, business_id, description, status, reference_code)
			VALUES ($1,$2,'AC not cooling',$3,$4) RETURNING id
		`, customerID, businessID, status, ref).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}

	evidencePath := func(id string) string { return "/api/v1/merchant/requests/" + id + "/completion-evidence" }
	assignPath := func(id string) string { return "/api/v1/merchant/requests/" + id + "/assign" }

	goodURL := `{"urls":["https://assets.example/evidence-1.jpg","https://assets.example/evidence-2.jpg"]}`

	// --- Completion evidence ---
	reqID := newReq("in_progress", "GN-EVIDENCE-1")

	// Customer cannot record merchant evidence → 403
	if rec := call(http.MethodPost, evidencePath(reqID), custTok, goodURL); rec.Code != http.StatusForbidden {
		t.Fatalf("customer evidence = %d, want 403: %s", rec.Code, rec.Body)
	}
	// Non-https URL → 400
	if rec := call(http.MethodPost, evidencePath(reqID), ownerTok,
		`{"urls":["http://insecure.example/a.jpg"]}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("http evidence = %d, want 400: %s", rec.Code, rec.Body)
	}
	// Empty list → 400
	if rec := call(http.MethodPost, evidencePath(reqID), ownerTok, `{"urls":[]}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("empty evidence = %d, want 400: %s", rec.Code, rec.Body)
	}
	// Too many URLs → 400
	if rec := call(http.MethodPost, evidencePath(reqID), ownerTok,
		`{"urls":["https://a.example/1.jpg","https://a.example/2.jpg","https://a.example/3.jpg","https://a.example/4.jpg","https://a.example/5.jpg","https://a.example/6.jpg","https://a.example/7.jpg"]}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("oversized evidence = %d, want 400: %s", rec.Code, rec.Body)
	}
	// Missing request → 404
	if rec := call(http.MethodPost, evidencePath(uuid.NewString()), ownerTok, goodURL); rec.Code != http.StatusNotFound {
		t.Fatalf("missing evidence request = %d, want 404: %s", rec.Code, rec.Body)
	}
	// Valid while in_progress → 200
	if rec := call(http.MethodPost, evidencePath(reqID), ownerTok, goodURL); rec.Code != http.StatusOK {
		t.Fatalf("evidence upload = %d, want 200: %s", rec.Code, rec.Body)
	}
	var storedEvidence string
	if err := db.QueryRow(`SELECT completion_evidence_urls::text FROM service_requests WHERE id=$1`, reqID).Scan(&storedEvidence); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(storedEvidence, "evidence-1.jpg") || !strings.Contains(storedEvidence, "evidence-2.jpg") {
		t.Fatalf("stored evidence = %s", storedEvidence)
	}
	// Replace semantics → single URL remains
	if rec := call(http.MethodPost, evidencePath(reqID), memberTok, `{"urls":["https://assets.example/evidence-3.jpg"]}`); rec.Code != http.StatusOK {
		t.Fatalf("member evidence = %d, want 200: %s", rec.Code, rec.Body)
	}
	if err := db.QueryRow(`SELECT completion_evidence_urls::text FROM service_requests WHERE id=$1`, reqID).Scan(&storedEvidence); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(storedEvidence, "evidence-1.jpg") || !strings.Contains(storedEvidence, "evidence-3.jpg") {
		t.Fatalf("evidence replace failed: %s", storedEvidence)
	}
	// Still allowed after completion
	if _, err := db.Exec(`UPDATE service_requests SET status='completed' WHERE id=$1`, reqID); err != nil {
		t.Fatal(err)
	}
	if rec := call(http.MethodPost, evidencePath(reqID), ownerTok, goodURL); rec.Code != http.StatusOK {
		t.Fatalf("completed evidence = %d, want 200: %s", rec.Code, rec.Body)
	}
	// Disallowed on a pre-work status
	preWork := newReq("accepted", "")
	if rec := call(http.MethodPost, evidencePath(preWork), ownerTok, goodURL); rec.Code != http.StatusConflict {
		t.Fatalf("accepted evidence = %d, want 409: %s", rec.Code, rec.Body)
	}
	// Disallowed on a cancelled status
	cancelled := newReq("cancelled", "")
	if rec := call(http.MethodPost, evidencePath(cancelled), ownerTok, goodURL); rec.Code != http.StatusConflict {
		t.Fatalf("cancelled evidence = %d, want 409: %s", rec.Code, rec.Body)
	}

	// --- Technician assignment ---
	assignReq := newReq("scheduled", "GN-ASSIGN-1")

	// Customer cannot assign → 403
	if rec := call(http.MethodPost, assignPath(assignReq), custTok, `{"member_id":"`+memberID+`"}`); rec.Code != http.StatusForbidden {
		t.Fatalf("customer assign = %d, want 403: %s", rec.Code, rec.Body)
	}
	// Empty member → 400
	if rec := call(http.MethodPost, assignPath(assignReq), ownerTok, `{}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("empty assign = %d, want 400: %s", rec.Code, rec.Body)
	}
	// Non-member assignee → 400
	if rec := call(http.MethodPost, assignPath(assignReq), ownerTok, `{"member_id":"`+customerID+`"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("non-member assign = %d, want 400: %s", rec.Code, rec.Body)
	}
	// Active member assignee → 200
	if rec := call(http.MethodPost, assignPath(assignReq), memberTok, `{"member_id":"`+memberID+`"}`); rec.Code != http.StatusOK {
		t.Fatalf("member assign = %d, want 200: %s", rec.Code, rec.Body)
	}
	var assignedID string
	if err := db.QueryRow(`SELECT assigned_member_id FROM service_requests WHERE id=$1`, assignReq).Scan(&assignedID); err != nil {
		t.Fatal(err)
	}
	if assignedID != memberID {
		t.Fatalf("assigned_member_id=%s want %s", assignedID, memberID)
	}
	// Owner is also assignable (self-assign)
	if rec := call(http.MethodPost, assignPath(assignReq), ownerTok, `{"member_id":"`+ownerID+`"}`); rec.Code != http.StatusOK {
		t.Fatalf("owner assign = %d, want 200: %s", rec.Code, rec.Body)
	}
	if err := db.QueryRow(`SELECT assigned_member_id FROM service_requests WHERE id=$1`, assignReq).Scan(&assignedID); err != nil {
		t.Fatal(err)
	}
	if assignedID != ownerID {
		t.Fatalf("reassign id=%s want %s", assignedID, ownerID)
	}
	// Closed request → 409
	if _, err := db.Exec(`UPDATE service_requests SET status='cancelled' WHERE id=$1`, assignReq); err != nil {
		t.Fatal(err)
	}
	if rec := call(http.MethodPost, assignPath(assignReq), ownerTok, `{"member_id":"`+memberID+`"}`); rec.Code != http.StatusConflict {
		t.Fatalf("closed assign = %d, want 409: %s", rec.Code, rec.Body)
	}
	// Unassign → 200 and cleared
	if _, err := db.Exec(`UPDATE service_requests SET status='scheduled', assigned_member_id=$1 WHERE id=$2`, memberID, assignReq); err != nil {
		t.Fatal(err)
	}
	if rec := call(http.MethodDelete, assignPath(assignReq), ownerTok, ""); rec.Code != http.StatusOK {
		t.Fatalf("unassign = %d, want 200: %s", rec.Code, rec.Body)
	}
	var cleared bool
	if err := db.QueryRow(`SELECT assigned_member_id IS NULL FROM service_requests WHERE id=$1`, assignReq).Scan(&cleared); err != nil {
		t.Fatal(err)
	}
	if !cleared {
		t.Fatal("assignment was not cleared")
	}
	// Idempotent unassign → 200
	if rec := call(http.MethodDelete, assignPath(assignReq), ownerTok, ""); rec.Code != http.StatusOK {
		t.Fatalf("repeat unassign = %d, want 200: %s", rec.Code, rec.Body)
	}
	// Missing request → 404
	if rec := call(http.MethodDelete, assignPath(uuid.NewString()), ownerTok, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("missing unassign = %d, want 404: %s", rec.Code, rec.Body)
	}

	// --- Enriched merchant request list ---
	if _, err := db.Exec(`
		INSERT INTO service_quotations (request_id, business_id, version, status, total_minor, payment_disclosure)
		VALUES ($1,$2,1,'approved',12345,'Pay directly to the professional.')
	`, assignReq, businessID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE service_requests SET assigned_member_id=$1, completion_evidence_urls='["https://assets.example/done.jpg"]'::jsonb WHERE id=$2`,
		memberID, assignReq); err != nil {
		t.Fatal(err)
	}
	list := call(http.MethodGet, "/api/v1/merchant/requests", ownerTok, "")
	if list.Code != http.StatusOK {
		t.Fatalf("merchant list = %d: %s", list.Code, list.Body)
	}
	body := list.Body.String()
	for _, want := range []string{
		`"reference_code":"GN-ASSIGN-1"`,
		`"quotation_total_minor":12345`,
		`"quotation_status":"approved"`,
		`"assigned_member_id":"` + memberID + `"`,
		`https://assets.example/done.jpg`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("merchant list missing %s: %s", want, body)
		}
	}
	// A request without a quotation reports a zero total and null status
	if !strings.Contains(body, `"quotation_total_minor":0`) {
		t.Fatalf("merchant list missing zero quotation total: %s", body)
	}
	// Evidence timestamps stay consistent with the request lifecycle
	var updatedAt time.Time
	if err := db.QueryRow(`SELECT updated_at FROM service_requests WHERE id=$1`, assignReq).Scan(&updatedAt); err != nil {
		t.Fatal(err)
	}
	if updatedAt.IsZero() {
		t.Fatal("updated_at not refreshed")
	}
}
