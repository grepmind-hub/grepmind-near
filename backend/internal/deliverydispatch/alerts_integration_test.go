package deliverydispatch

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"grepmind-near/backend/internal/riders"
	"grepmind-near/backend/pkg/config"
	"grepmind-near/backend/pkg/database"
)

func TestAdminReadsRiderAvailabilityAndLeaseAlertsPostgres(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN is not set")
	}
	name := databaseNameFromDSN(dsn)
	if !strings.HasSuffix(name, "_qa") && !strings.HasSuffix(name, "_test") {
		t.Fatal("this test requires a disposable database")
	}
	db, err := database.Open(dsn, 2, 2, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := t.Context()
	testRiders := []struct {
		userID  string
		online  bool
		expires int
	}{
		{uuid.NewString(), true, 45},
		{uuid.NewString(), true, 120},
		{uuid.NewString(), true, -1},
		{uuid.NewString(), false, 45},
	}
	for i, rider := range testRiders {
		if _, err := db.ExecContext(ctx, `INSERT INTO users(id,phone_e164) VALUES($1,$2)`, rider.userID, fmt.Sprintf("+9199990051%02d", i)); err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(ctx, `INSERT INTO rider_profiles(user_id,display_name,vehicle_type,status) VALUES($1,'QA Lease Rider','bicycle','approved')`, rider.userID); err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(ctx, `INSERT INTO rider_availability_sessions(rider_user_id,is_online,lease_expires_at,last_heartbeat_at)
			VALUES($1,$2,now()+($3 * interval '1 second'),now())`, rider.userID, rider.online, rider.expires); err != nil {
			t.Fatal(err)
		}
	}

	cfg := &config.Config{RiderDispatchEnabled: true, S3PrivateBucket: "qa-private", S3Endpoint: "127.0.0.1:9000"}
	request := httptest.NewRequest(http.MethodGet, "/admin/delivery-operations/alerts", nil)
	records := httptest.NewRecorder()
	NewService(db, nil, cfg).AdminOperationsAlerts(records, request, "qa")
	var alerts struct {
		Data []struct {
			ID         string `json:"id"`
			JobID      string `json:"job_id"`
			AlertType  string `json:"alert_type"`
			RiderCode  string `json:"reference_code"`
			OccurredAt string `json:"occurred_at"`
		}
	}
	if err := json.Unmarshal(records.Body.Bytes(), &alerts); err != nil || records.Code != http.StatusOK {
		t.Fatalf("alerts: HTTP %d %s", records.Code, records.Body.String())
	}
	for i, rider := range testRiders {
		found := false
		for _, alert := range alerts.Data {
			if alert.ID == "expiring-lease:"+rider.userID {
				found = true
				if alert.JobID != "" || alert.AlertType != "availability_lease_expiring" || !strings.HasPrefix(alert.RiderCode, "AR-") || alert.OccurredAt == "" {
					t.Fatalf("unexpected lease warning: %+v", alert)
				}
			}
		}
		if found != (i == 0) {
			t.Fatalf("lease warning for rider %d = %v", i, found)
		}
	}

	riderService, err := riders.NewService(db, cfg)
	if err != nil {
		t.Fatal(err)
	}
	records = httptest.NewRecorder()
	riderService.AdminList(records, httptest.NewRequest(http.MethodGet, "/admin/rider-applications?online=true", nil), "qa")
	var list struct {
		Data []struct {
			UserID        string     `json:"user_id"`
			LastHeartbeat *time.Time `json:"last_heartbeat_at"`
		}
	}
	if err := json.Unmarshal(records.Body.Bytes(), &list); err != nil || records.Code != http.StatusOK {
		t.Fatalf("online list: HTTP %d %s", records.Code, records.Body.String())
	}
	for i, rider := range testRiders {
		found := false
		for _, row := range list.Data {
			if row.UserID == rider.userID {
				found = true
				if row.LastHeartbeat == nil {
					t.Fatal("online rider row omitted persisted heartbeat")
				}
			}
		}
		if found != (i < 2) {
			t.Fatalf("online list included rider %d = %v", i, found)
		}
	}
}
