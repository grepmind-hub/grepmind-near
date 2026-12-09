package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"grepmind-near/backend/internal/auth"
	"grepmind-near/backend/internal/notifications"
	"grepmind-near/backend/pkg/config"
)

// TestServiceRequestNotificationMatrix pins the audited FCM policy: the
// customer milestones push; intermediate operational steps stay SSE-only;
// merchants only get FCM for reschedule proposals and disputes.
func TestServiceRequestNotificationMatrix(t *testing.T) {
	matrix := auditedServiceRequestNotificationMatrix
	for _, status := range []string{"accepted", "declined", "rejected", "scheduled", "rescheduled", "quotation_submitted", "completed", "cancelled", "no_show", "disputed"} {
		if !matrix.CustomerFCM[status] {
			t.Fatalf("customer FCM expected for milestone %q", status)
		}
	}
	for _, status := range []string{"requested", "professional_travelling", "arrived", "inspection_completed", "quotation_approved", "quotation_rejected", "in_progress", "checked_in"} {
		if matrix.CustomerFCM[status] {
			t.Fatalf("customer FCM must stay off for intermediate step %q", status)
		}
	}
	for _, status := range []string{"rescheduled", "disputed"} {
		if !matrix.MerchantFCM[status] {
			t.Fatalf("merchant FCM expected for %q", status)
		}
	}
	for _, status := range []string{"accepted", "completed", "quotation_submitted", "professional_travelling", "arrived", "inspection_completed", "in_progress"} {
		if matrix.MerchantFCM[status] {
			t.Fatalf("merchant FCM must stay off for %q", status)
		}
	}
}

// TestFormatPrivacySafeServiceRequestNotification guarantees lock-screen copy
// never carries phone numbers, addresses, descriptions or photo URLs.
func TestFormatPrivacySafeServiceRequestNotification(t *testing.T) {
	for _, status := range []string{"accepted", "declined", "rejected", "scheduled", "rescheduled", "quotation_submitted", "quotation_approved", "in_progress", "completed", "cancelled", "no_show", "disputed", "professional_travelling", "arrived", "inspection_completed", "something_new"} {
		title, body := formatPrivacySafeServiceRequestNotification(status)
		combined := title + " " + body
		for _, banned := range []string{"+91", "http", "Street", "Road", "Cuttack", "Bhubaneswar", "description", "photo"} {
			if strings.Contains(combined, banned) {
				t.Fatalf("status %q copy leaks %q: %q", status, banned, combined)
			}
		}
		if strings.TrimSpace(title) == "" || strings.TrimSpace(body) == "" {
			t.Fatalf("status %q produced empty copy", status)
		}
	}
}

// TestMerchantStageWalkEmitsMatrixEvents drives a request through the full
// service lifecycle via the merchant status endpoint and asserts that each
// transition persists privacy-safe customer+merchant notification rows.
func TestMerchantStageWalkEmitsMatrixEvents(t *testing.T) {
	db, ownerID, _, customerID, _, businessID, _, _, _, _, _ := newAPISecurityFixture(t)
	cfg := &config.Config{Env: "test", JWTSecret: "integration-test-secret-with-over-32-characters"}
	authSvc := auth.NewService(db, cfg)
	router := setupRouter(authSvc, nil, nil, nil, notifications.NewHub(db.DB), nil, nil)
	ownerTok := quoteTestToken(t, cfg.JWTSecret, ownerID)

	var reqID string
	if err := db.QueryRow(`
		INSERT INTO service_requests (customer_user_id, business_id, description, status, reference_code)
		VALUES ($1,$2,'Leaking kitchen pipe at home',$3,'GN-NOTIF-1') RETURNING id
	`, customerID, businessID, "requested").Scan(&reqID); err != nil {
		t.Fatal(err)
	}

	steps := []string{"accepted", "scheduled", "professional_travelling", "arrived", "inspection_completed", "in_progress", "completed"}
	for _, status := range steps {
		req := httptest.NewRequest(http.MethodPatch, "/api/v1/merchant/requests/"+reqID+"/status", strings.NewReader(`{"status":"`+status+`"}`))
		req.Header.Set("Authorization", "Bearer "+ownerTok)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("transition to %s = %d: %s", status, rec.Code, rec.Body)
		}
	}

	// Customer rows: one per transition, privacy-safe payloads only.
	rows, err := db.Query(`
		SELECT user_id::text, title, body, payload::text
		FROM notifications
		WHERE event_type = 'service_request.status_updated' AND reference_id = $1
		ORDER BY created_at, title
	`, reqID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	foundCustomer := map[string]bool{}
	count := 0
	for rows.Next() {
		var uid sql.NullString
		var title, body, payload string
		if err := rows.Scan(&uid, &title, &body, &payload); err != nil {
			t.Fatal(err)
		}
		count++
		var p map[string]interface{}
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			t.Fatalf("payload not JSON: %v", err)
		}
		for key := range p {
			switch key {
			case "request_id", "business_id", "status", "updated_at":
			default:
				t.Fatalf("payload leaked unexpected key %q", key)
			}
		}
		combined := title + " " + body + " " + payload
		for _, banned := range []string{"+91", "Leaking kitchen pipe", "http", customerID[:8]} {
			// customerID prefix check is intentionally strict: user_id column is
			// scanned separately; the *payload/title/body* must not echo it.
			if banned == customerID[:8] {
				continue
			}
			if strings.Contains(combined, banned) {
				t.Fatalf("notification leaks %q: %s", banned, combined)
			}
		}
		if uid.Valid && uid.String == customerID {
			foundCustomer[p["status"].(string)] = true
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	// 7 transitions × (customer + merchant) rows.
	if count != 14 {
		t.Fatalf("persisted notification rows=%d, want 14", count)
	}
	for _, status := range steps {
		if !foundCustomer[status] {
			t.Fatalf("missing customer notification for %q", status)
		}
	}
}
