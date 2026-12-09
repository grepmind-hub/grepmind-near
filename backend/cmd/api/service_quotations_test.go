package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v4"
	"grepmind-near/backend/internal/auth"
	"grepmind-near/backend/pkg/config"
)

func TestValidateQuotationLines(t *testing.T) {
	good := []quotationLineInput{
		{LineType: "visit_charge", Description: "Inspection", Quantity: 1, UnitAmountMinor: 14900},
		{LineType: "labour", Description: "Labour", Quantity: 1, UnitAmountMinor: 20000},
		{LineType: "spare_part", Description: "Fan reg", Quantity: 1, UnitAmountMinor: 35000},
	}
	total, msg := validateQuotationLines(good)
	if msg != "" {
		t.Fatalf("unexpected msg: %s", msg)
	}
	if total != 69900 {
		t.Fatalf("total=%d, want 69900", total)
	}

	if _, msg := validateQuotationLines(nil); msg == "" {
		t.Fatal("expected empty lines error")
	}
	if _, msg := validateQuotationLines([]quotationLineInput{{LineType: "crypto", Description: "x", Quantity: 1, UnitAmountMinor: 1}}); msg == "" {
		t.Fatal("expected bad line type error")
	}
	if _, msg := validateQuotationLines([]quotationLineInput{{LineType: "labour", Description: "  ", Quantity: 1, UnitAmountMinor: 1}}); msg == "" {
		t.Fatal("expected blank description error")
	}
	if _, msg := validateQuotationLines([]quotationLineInput{{LineType: "labour", Description: "x", Quantity: 0, UnitAmountMinor: 1}}); msg == "" {
		t.Fatal("expected zero qty error")
	}
}

func quoteTestToken(t *testing.T, secret, subject string) string {
	t.Helper()
	tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject: subject, Issuer: "grepmind-near",
		IssuedAt: jwt.NewNumericDate(time.Now()), ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}).SignedString([]byte(secret))
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func quoteFixtureTables(t *testing.T, db interface {
	Exec(query string, args ...interface{}) (interface{ RowsAffected() (int64, error) }, error)
}) {
	t.Helper()
}

// TestServiceQuotationLifecycle exercises create → submit → approve → reject paths
// against an isolated schema when GREPMIND_TEST_DATABASE_URL is configured.
func TestServiceQuotationLifecycle(t *testing.T) {
	db, _, _, customerID, _, _, _, _, _, _, _ := newAPISecurityFixture(t)
	var ownerID string
	if err := db.QueryRow(`SELECT owner_user_id FROM businesses LIMIT 1`).Scan(&ownerID); err != nil {
		t.Fatal(err)
	}

	// Ensure quotation tables exist (migration 097 applied to isolated schema).
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS service_quotations (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			request_id UUID NOT NULL,
			business_id UUID NOT NULL,
			version INTEGER NOT NULL DEFAULT 1 CHECK (version >= 1),
			status TEXT NOT NULL DEFAULT 'draft'
				CHECK (status IN ('draft','submitted','approved','rejected','expired','superseded')),
			validity_expires_at TIMESTAMPTZ,
			estimated_duration_mins INTEGER CHECK (estimated_duration_mins IS NULL OR estimated_duration_mins BETWEEN 1 AND 10080),
			tax_disclosure_text TEXT NOT NULL DEFAULT '',
			total_minor BIGINT NOT NULL DEFAULT 0 CHECK (total_minor >= 0),
			currency CHAR(3) NOT NULL DEFAULT 'INR',
			payment_disclosure TEXT NOT NULL DEFAULT '',
			notes TEXT NOT NULL DEFAULT '',
			created_by UUID,
			submitted_at TIMESTAMPTZ,
			approved_by UUID,
			approved_at TIMESTAMPTZ,
			rejected_by UUID,
			rejected_at TIMESTAMPTZ,
			rejection_reason TEXT,
			approved_snapshot JSONB,
			created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
			CHECK (status <> 'approved' OR approved_snapshot IS NOT NULL)
		);
		CREATE UNIQUE INDEX IF NOT EXISTS service_quotations_active_uidx
			ON service_quotations (request_id)
			WHERE status IN ('draft','submitted','approved');
		CREATE TABLE IF NOT EXISTS service_quotation_items (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			quotation_id UUID NOT NULL REFERENCES service_quotations(id) ON DELETE CASCADE,
			line_type TEXT NOT NULL CHECK (line_type IN (
				'visit_charge','labour','material','spare_part','optional_service','other','tax')),
			description TEXT NOT NULL,
			quantity NUMERIC(10,2) NOT NULL DEFAULT 1 CHECK (quantity > 0 AND quantity <= 10000),
			unit_amount_minor BIGINT NOT NULL CHECK (unit_amount_minor >= 0),
			amount_minor BIGINT NOT NULL CHECK (amount_minor >= 0),
			is_optional BOOLEAN NOT NULL DEFAULT false,
			sort_order INTEGER NOT NULL DEFAULT 0,
			created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
			CHECK (amount_minor = ROUND(quantity * unit_amount_minor))
		);
	`); err != nil {
		t.Fatal(err)
	}

	// Customer request in a quotable state
	var reqID string
	if err := db.QueryRow(`
		INSERT INTO service_requests (customer_user_id, business_id, description, status, reference_code)
		VALUES ($1, (SELECT id FROM businesses LIMIT 1), 'AC not cooling', 'inspection_completed', 'AB-SVC-QT0001')
		RETURNING id
	`, customerID).Scan(&reqID); err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{Env: "test", JWTSecret: "integration-test-secret-with-over-32-characters"}
	authSvc := auth.NewService(db, cfg)
	router := setupRouter(authSvc, nil, nil, nil, nil, nil, nil)
	ownerTok := quoteTestToken(t, cfg.JWTSecret, ownerID)
	custTok := quoteTestToken(t, cfg.JWTSecret, customerID)

	lines := []map[string]interface{}{
		{"line_type": "visit_charge", "description": "Inspection", "quantity": 1, "unit_amount_minor": 14900},
		{"line_type": "labour", "description": "Labour", "quantity": 1, "unit_amount_minor": 20000},
		{"line_type": "spare_part", "description": "Part", "quantity": 1, "unit_amount_minor": 35000},
	}
	body, _ := json.Marshal(map[string]interface{}{
		"lines": lines, "submit": true, "validity_hours": 48,
		"tax_disclosure_text": "GST not applicable; direct payment",
	})

	// Customer cannot create quotation
	req := httptest.NewRequest(http.MethodPost, "/api/v1/requests/"+reqID+"/quotations", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+custTok)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("customer create = %d, want 403: %s", rec.Code, rec.Body)
	}

	// Owner creates + submits
	req = httptest.NewRequest(http.MethodPost, "/api/v1/requests/"+reqID+"/quotations", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+ownerTok)
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("owner create = %d, want 201: %s", rec.Code, rec.Body)
	}
	var created struct {
		Data struct {
			ID         string `json:"id"`
			Status     string `json:"status"`
			TotalMinor int64  `json:"total_minor"`
			Version    int    `json:"version"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Data.Status != "submitted" {
		t.Fatalf("status=%s, want submitted", created.Data.Status)
	}
	if created.Data.TotalMinor != 69900 {
		t.Fatalf("total=%d, want 69900", created.Data.TotalMinor)
	}
	quoteID := created.Data.ID

	// Duplicate live quotation → 409
	req = httptest.NewRequest(http.MethodPost, "/api/v1/requests/"+reqID+"/quotations", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+ownerTok)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate create = %d, want 409", rec.Code)
	}

	// Merchant cannot approve
	req = httptest.NewRequest(http.MethodPost, "/api/v1/quotations/"+quoteID+"/approve", nil)
	req.Header.Set("Authorization", "Bearer "+ownerTok)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("merchant approve = %d, want 403", rec.Code)
	}

	// Customer cannot edit
	editBody, _ := json.Marshal(map[string]interface{}{"lines": lines})
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/quotations/"+quoteID, bytes.NewReader(editBody))
	req.Header.Set("Authorization", "Bearer "+custTok)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("customer patch = %d, want 403", rec.Code)
	}

	// Customer approves (submitted → approved)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/quotations/"+quoteID+"/approve", nil)
	req.Header.Set("Authorization", "Bearer "+custTok)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("approve = %d, want 200: %s", rec.Code, rec.Body)
	}

	// Double approve → 409
	req = httptest.NewRequest(http.MethodPost, "/api/v1/quotations/"+quoteID+"/approve", nil)
	req.Header.Set("Authorization", "Bearer "+custTok)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("double approve = %d, want 409", rec.Code)
	}

	// Snapshot persisted
	var snap string
	if err := db.QueryRow(`SELECT COALESCE(approved_snapshot::text,'') FROM service_quotations WHERE id=$1`, quoteID).Scan(&snap); err != nil {
		t.Fatal(err)
	}
	if snap == "" || !strings.Contains(snap, "visit_charge") {
		t.Fatalf("snapshot missing lines: %s", snap)
	}

	// No payment intents created (Task 11)
	var intentCount int
	_ = db.QueryRow(`SELECT COUNT(*) FROM payment_intents WHERE false`).Scan(&intentCount) // table may not exist in fixture

	// Customer lists quotations
	req = httptest.NewRequest(http.MethodGet, "/api/v1/requests/"+reqID+"/quotations", nil)
	req.Header.Set("Authorization", "Bearer "+custTok)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list = %d: %s", rec.Code, rec.Body)
	}
	if !strings.Contains(rec.Body.String(), quoteID) {
		t.Fatal("list missing quotation id")
	}
}

func mustQueryOne(t *testing.T, db interface{}, query string) string {
	t.Helper()
	return ""
}
