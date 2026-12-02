package financecompliance

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"grepmind-near/backend/pkg/database"
)

func TestComplianceAndTaxMasterIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN is not set; skipping Stage 1 compliance DB integration tests")
	}
	db, err := database.Open(dsn, 5, 2, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	svc := NewService(db)
	var rootID string
	if err := db.Get(&rootID, `SELECT id::text FROM users WHERE phone_e164='+910000000000' AND status='active'`); err != nil {
		t.Fatal(err)
	}

	makerID := uuid.NewString()
	checkerID := uuid.NewString()
	plainAdminID := uuid.NewString()
	for _, u := range []struct{ id, phone string }{
		{makerID, "+9191" + uuid.NewString()[:8]},
		{checkerID, "+9192" + uuid.NewString()[:8]},
		{plainAdminID, "+9193" + uuid.NewString()[:8]},
	} {
		if _, err := db.Exec(`INSERT INTO users(id,phone_e164,status) VALUES($1,$2,'active') ON CONFLICT(phone_e164) DO NOTHING`, u.id, u.phone); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO user_roles(user_id,role) VALUES($1,'admin') ON CONFLICT DO NOTHING`, u.id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO financial_access_grants(user_id,permission,granted_by,approved_by,reason) VALUES($1,'finance.configure',$3,$4,'Stage 1 test'),($2,'finance.configure',$3,$4,'Stage 1 test') ON CONFLICT DO NOTHING`, makerID, checkerID, plainAdminID, rootID); err != nil {
		t.Fatal(err)
	}

	// 1. Plain admin without finance.configure cannot create tax rule
	body, _ := json.Marshal(map[string]any{
		"rule_name": "Grocery 5% GST", "scope_type": "category", "category_slug": "grocery",
		"gst_rate_bps": 500, "is_tax_inclusive": true, "liability_owner": "merchant", "state_code": "21",
	})
	recDenied := httptest.NewRecorder()
	svc.CreateTaxRule(recDenied, httptest.NewRequest(http.MethodPost, "/api/v1/admin/finance/tax-master/rules", bytes.NewReader(body)), plainAdminID)
	if recDenied.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for plain admin CreateTaxRule, got %d", recDenied.Code)
	}

	// 2. Maker creates tax rule
	recCreate := httptest.NewRecorder()
	svc.CreateTaxRule(recCreate, httptest.NewRequest(http.MethodPost, "/api/v1/admin/finance/tax-master/rules", bytes.NewReader(body)), makerID)
	if recCreate.Code != http.StatusCreated {
		t.Fatalf("expected 201 for CreateTaxRule, got %d (%s)", recCreate.Code, recCreate.Body.String())
	}
	var created struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(recCreate.Body.Bytes(), &created)

	// 3. Maker cannot self-approve
	decideBody, _ := json.Marshal(map[string]string{"decision": "approved", "reason": "CA approved"})
	recSelf := httptest.NewRecorder()
	svc.DecideTaxRule(recSelf, httptest.NewRequest(http.MethodPost, "/api/v1/admin/finance/tax-master/rules/"+created.Data.ID+"/decision", bytes.NewReader(decideBody)), makerID, created.Data.ID)
	if recSelf.Code != http.StatusForbidden {
		t.Fatalf("expected 403 SELF_APPROVAL_FORBIDDEN, got %d", recSelf.Code)
	}

	// 4. Checker approves rule
	recApprove := httptest.NewRecorder()
	svc.DecideTaxRule(recApprove, httptest.NewRequest(http.MethodPost, "/api/v1/admin/finance/tax-master/rules/"+created.Data.ID+"/decision", bytes.NewReader(decideBody)), checkerID, created.Data.ID)
	if recApprove.Code != http.StatusOK {
		t.Fatalf("expected 200 for checker DecideTaxRule, got %d (%s)", recApprove.Code, recApprove.Body.String())
	}

	// 5. Overlapping second rule for exact same scope/state is rejected on approval
	recCreate2 := httptest.NewRecorder()
	svc.CreateTaxRule(recCreate2, httptest.NewRequest(http.MethodPost, "/api/v1/admin/finance/tax-master/rules", bytes.NewReader(body)), makerID)
	var created2 struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(recCreate2.Body.Bytes(), &created2)
	recOverlap := httptest.NewRecorder()
	svc.DecideTaxRule(recOverlap, httptest.NewRequest(http.MethodPost, "/api/v1/admin/finance/tax-master/rules/"+created2.Data.ID+"/decision", bytes.NewReader(decideBody)), checkerID, created2.Data.ID)
	if recOverlap.Code != http.StatusConflict {
		t.Fatalf("expected 409 CONFLICT on overlapping approved rule, got %d (%s)", recOverlap.Code, recOverlap.Body.String())
	}

	// 6. Compliance audit log is immutable
	if _, err := db.Exec(`DELETE FROM compliance_audit_events WHERE entity_id=$1::uuid`, created.Data.ID); err == nil {
		t.Fatal("expected immutable compliance_audit_events trigger to reject DELETE")
	}
}
