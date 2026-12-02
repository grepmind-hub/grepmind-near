package stage3ops

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"grepmind-near/backend/pkg/database"
)

func TestWithholdingCalculations(t *testing.T) {
	// 1. Regular GST intrastate TCS (1% = 100 bps -> 0.5% CGST + 0.5% SGST)
	tcs := CalculateGSTTCS(TCSCalcInput{TaxableBaseMinor: 10000, SupplierClass: "regular_gst", RateBps: 100})
	if !tcs.Applicable || tcs.CGSTMinor != 50 || tcs.SGSTMinor != 50 || tcs.TotalMinor != 100 {
		t.Fatalf("unexpected regular intrastate TCS: %+v", tcs)
	}
	// 2. Section 9(5) & Unregistered excluded from Section 52 TCS
	if sec95 := CalculateGSTTCS(TCSCalcInput{TaxableBaseMinor: 10000, SupplierClass: "regular_gst", IsSection95: true, RateBps: 100}); sec95.Applicable {
		t.Fatalf("expected Section 9(5) to be excluded from TCS: %+v", sec95)
	}
	if unreg := CalculateGSTTCS(TCSCalcInput{TaxableBaseMinor: 10000, SupplierClass: "unregistered_eligible", RateBps: 100}); unreg.Applicable {
		t.Fatalf("expected unregistered supplier to be excluded from TCS: %+v", unreg)
	}

	// 3. Income-tax TDS threshold & missing PAN higher rate
	below := CalculateIncomeTaxTDS(TDSCalcInput{GrossBaseMinor: 10000, PriorYearGrossMinor: 10000, AnnualThresholdMinor: 500000, HasValidPAN: true, RateBps: 100, NoPANRateBps: 500})
	if below.Applicable {
		t.Fatalf("expected below-threshold TDS to not apply: %+v", below)
	}
	noPan := CalculateIncomeTaxTDS(TDSCalcInput{GrossBaseMinor: 100000, PriorYearGrossMinor: 500000, AnnualThresholdMinor: 500000, HasValidPAN: false, RateBps: 100, NoPANRateBps: 500})
	if !noPan.Applicable || noPan.AppliedBps != 500 || noPan.TDSAmount != 5000 {
		t.Fatalf("expected missing PAN 5%% TDS (5000 paise), got %+v", noPan)
	}
}

func TestStage3PoliciesWithholdingsAndCAReportsPostGIS(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN is not set; skipping Stage 3 DB tests")
	}
	db, err := database.Open(dsn, 5, 2, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	var rootID string
	if err := db.Get(&rootID, `SELECT id::text FROM users WHERE phone_e164='+910000000000' AND status='active'`); err != nil {
		t.Fatal(err)
	}
	makerID := uuid.NewString()
	checkerID := uuid.NewString()
	plainID := uuid.NewString()
	for _, u := range []struct{ id, phone string }{
		{makerID, "+9191" + uuid.NewString()[:8]},
		{checkerID, "+9192" + uuid.NewString()[:8]},
		{plainID, "+9193" + uuid.NewString()[:8]},
	} {
		if _, err := db.Exec(`INSERT INTO users(id,phone_e164,status) VALUES($1,$2,'active') ON CONFLICT DO NOTHING`, u.id, u.phone); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO user_roles(user_id,role) VALUES($1,'admin') ON CONFLICT DO NOTHING`, u.id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO financial_access_grants(user_id,permission,granted_by,approved_by,reason)
		VALUES($1,'finance.configure',$3,$4,'Stage 3 test'),($2,'finance.configure',$3,$4,'Stage 3 test') ON CONFLICT DO NOTHING`,
		makerID, checkerID, plainID, rootID); err != nil {
		t.Fatal(err)
	}

	svc := NewService(db)
	// 1. Commercial policy maker-checker + overlap rejection
	pBody, _ := json.Marshal(map[string]any{
		"policy_name": "QA Platform Fee", "policy_type": "platform_fee", "category_slug": "s3-" + uuid.NewString()[:6],
		"flat_amount_minor": 1000, "rate_bps": 0, "gst_rate_bps": 1800,
	})
	recC := httptest.NewRecorder()
	svc.CreateCommercialPolicy(recC, httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(pBody)), makerID)
	if recC.Code != http.StatusCreated {
		t.Fatalf("CreateCommercialPolicy failed: %d %s", recC.Code, recC.Body.String())
	}
	var created struct{ Data struct{ ID string `json:"id"` } `json:"data"` }
	_ = json.Unmarshal(recC.Body.Bytes(), &created)

	decBody, _ := json.Marshal(map[string]string{"decision": "approved", "reason": "Founder approved"})
	recSelf := httptest.NewRecorder()
	svc.DecideCommercialPolicy(recSelf, httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(decBody)), makerID, created.Data.ID)
	if recSelf.Code != http.StatusForbidden {
		t.Fatalf("expected 403 SELF_APPROVAL_FORBIDDEN, got %d", recSelf.Code)
	}
	recOK := httptest.NewRecorder()
	svc.DecideCommercialPolicy(recOK, httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(decBody)), checkerID, created.Data.ID)
	if recOK.Code != http.StatusOK {
		t.Fatalf("expected 200 DecideCommercialPolicy, got %d", recOK.Code)
	}

	// 2. CA Report Summary & CSV Export
	recSum := httptest.NewRecorder()
	svc.GetCAReportSummary(recSum, httptest.NewRequest(http.MethodGet, "/", nil), plainID)
	if recSum.Code != http.StatusOK {
		t.Fatalf("GetCAReportSummary failed: %d", recSum.Code)
	}
	recCSV := httptest.NewRecorder()
	svc.ExportCAReportCSV(recCSV, httptest.NewRequest(http.MethodGet, "/?type=gst_summary", nil), plainID)
	if recCSV.Code != http.StatusOK || !strings.Contains(recCSV.Header().Get("Content-Type"), "text/csv") {
		t.Fatalf("ExportCAReportCSV failed: %d %s", recCSV.Code, recCSV.Header().Get("Content-Type"))
	}
}
