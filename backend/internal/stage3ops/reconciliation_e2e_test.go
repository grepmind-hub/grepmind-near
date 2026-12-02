package stage3ops

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"grepmind-near/backend/pkg/database"
)

func TestStage3RE2EPoliciesPANConcurrencyAndXLSXPostGIS(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN is not set; skipping Stage 3R E2E DB tests")
	}
	db, err := database.Open(dsn, 10, 5, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	ctx := context.Background()
	var rootID string
	if err := db.Get(&rootID, `SELECT id::text FROM users WHERE phone_e164='+910000000000' AND status='active'`); err != nil {
		t.Fatal(err)
	}
	makerID := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO users(id,phone_e164,status) VALUES($1,$2,'active')`, makerID, "+9197"+uuid.NewString()[:8]); err != nil {
		t.Fatal(err)
	}

	// Two distinct merchant businesses sharing the SAME PAN
	sharedPAN := "ABCDE1234F"
	biz1 := uuid.NewString()
	biz2 := uuid.NewString()
	for _, b := range []string{biz1, biz2} {
		if _, err := db.Exec(`INSERT INTO businesses(id,owner_user_id,name,slug,category_slug,address_text,locality,city,postal_code,location,status,verification_status)
			VALUES($1,$2,'PAN Biz',$3,'grocery','Addr','Loc','Cuttack','753001',ST_SetSRID(ST_MakePoint(85.9,20.5),4326)::geography,'approved','verified')`, b, rootID, "pan-"+b[:8]); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO merchant_tax_profiles(business_id,legal_business_name,trade_name,entity_type,pan,gstin,gst_classification,is_restaurant,state_code,interstate_allowed,status,created_by,reviewed_by,reviewed_at)
			VALUES($1,'PAN Legal','PAN Trade','proprietorship',$2,'21ABCDE1234F1Z5','regular_gst',false,'21',true,'approved',$3,$4,now())`,
			b, sharedPAN, makerID, rootID); err != nil {
			t.Fatal(err)
		}
	}

	// 1. Commercial policy precedence (merchant override > category > global)
	cat := "s3r-cat-" + uuid.NewString()[:6]
	if _, err := db.Exec(`INSERT INTO commercial_policies(policy_name,policy_type,category_slug,business_id,flat_amount_minor,rate_bps,gst_rate_bps,status,created_by,approved_by,approved_at)
		VALUES('Cat Comm','commission_merchant_override',$1,NULL,0,500,1800,'approved',$3,$4,now()),
		      ('Biz Override','commission_merchant_override',$1,$2,0,300,1800,'approved',$3,$4,now())`,
		cat, biz1, makerID, rootID); err != nil {
		t.Fatal(err)
	}
	txP, err := db.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := ResolveCommercialPolicyTx(ctx, txP, "commission_merchant_override", cat, biz1, time.Now().UTC())
	_ = txP.Rollback()
	if err != nil || resolved == nil || resolved.RateBps != 300 {
		t.Fatalf("expected merchant override 300 bps, got %+v err=%v", resolved, err)
	}

	// 2. Subscription activation idempotency
	var subPolicyID string
	if err := db.QueryRowx(`INSERT INTO commercial_policies(policy_name,policy_type,flat_amount_minor,rate_bps,gst_rate_bps,status,created_by,approved_by,approved_at)
		VALUES('Monthly Plan','subscription_monthly',100000,0,1800,'approved',$1,$2,now()) RETURNING id::text`, makerID, rootID).Scan(&subPolicyID); err != nil {
		t.Fatal(err)
	}
	var subID string
	if err := db.QueryRowx(`INSERT INTO merchant_subscriptions(business_id,policy_id,plan_type,base_amount_minor,gst_amount_minor,total_amount_minor,status,created_by)
		VALUES($1,$2,'subscription_monthly',100000,18000,118000,'pending_payment',$3) RETURNING id::text`, biz1, subPolicyID, makerID).Scan(&subID); err != nil {
		t.Fatal(err)
	}
	txS, err := db.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := ActivateSubscriptionTx(ctx, txS, subID, time.Now().UTC()); err != nil {
		_ = txS.Rollback()
		t.Fatalf("ActivateSubscriptionTx failed: %v", err)
	}
	if err := ActivateSubscriptionTx(ctx, txS, subID, time.Now().UTC()); err != nil {
		_ = txS.Rollback()
		t.Fatalf("idempotent ActivateSubscriptionTx replay failed: %v", err)
	}
	_ = txS.Commit()

	// 3. Approved TCS & TDS rules + Concurrent PAN-level threshold crossing across biz1 and biz2
	if _, err := db.Exec(`INSERT INTO gst_tcs_rules(rule_name,supplier_classification,rate_bps,status,created_by,approved_by,approved_at)
		VALUES('S3R TCS 1%','regular_gst',100,'approved',$1,$2,now())`, makerID, rootID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO income_tax_tds_rules(rule_name,statutory_section,applies_to,entity_type,rate_bps,no_pan_rate_bps,annual_threshold_minor,status,created_by,approved_by,approved_at)
		VALUES('S3R TDS 1%','393(1)_Table_8(v)','merchant','all',100,500,50000,'approved',$1,$2,now())`, makerID, rootID); err != nil {
		t.Fatal(err)
	}

	o1 := uuid.NewString()
	o2 := uuid.NewString()
	for _, pair := range []struct{ oid, bid string }{{o1, biz1}, {o2, biz2}} {
		sid := uuid.NewString()
		if _, err := db.Exec(`INSERT INTO order_tax_snapshots(id,order_id,order_source,customer_user_id,seller_business_id,place_of_supply_state,pricing_method,item_gross_minor,taxable_total_minor,grand_total_minor,is_synthetic_qa)
			VALUES($1,$2,'merchant',$3,$4,'21','inclusive',40000,40000,40000,true)`, sid, pair.oid, rootID, pair.bid); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO order_line_tax_components(order_snapshot_id,line_index,description,quantity,unit_price_minor,gross_amount_minor,taxable_value_minor,gst_rate_bps,liability_owner,is_section_9_5)
			VALUES($1,0,'Goods',1,40000,40000,40000,0,'merchant',false)`, sid); err != nil {
			t.Fatal(err)
		}
	}

	var wg sync.WaitGroup
	for _, pair := range []struct{ oid, bid string }{{o1, biz1}, {o2, biz2}} {
		p := pair
		wg.Add(1)
		go func() {
			defer wg.Done()
			txW, err := db.BeginTxx(ctx, nil)
			if err != nil {
				return
			}
			if err := RecordOrderWithholdingsTx(ctx, txW, p.oid, p.bid, time.Now().UTC(), true); err != nil {
				_ = txW.Rollback()
				return
			}
			_ = txW.Commit()
		}()
	}
	wg.Wait()

	var tcsCount, tdsAccumCount, tdsDeductedCount int
	var totalTCSMinor, totalTDSMinor int64
	_ = db.Get(&tcsCount, `SELECT count(*) FROM gst_tcs_entries WHERE order_id IN ($1,$2)`, o1, o2)
	_ = db.Get(&totalTCSMinor, `SELECT COALESCE(SUM(total_tcs_minor),0) FROM gst_tcs_entries WHERE order_id IN ($1,$2)`, o1, o2)
	_ = db.Get(&tdsAccumCount, `SELECT count(*) FROM income_tax_tds_entries WHERE pan=$1`, sharedPAN)
	_ = db.Get(&tdsDeductedCount, `SELECT count(*) FROM income_tax_tds_entries WHERE pan=$1 AND tds_amount_minor > 0`, sharedPAN)
	_ = db.Get(&totalTDSMinor, `SELECT COALESCE(SUM(tds_amount_minor),0) FROM income_tax_tds_entries WHERE pan=$1`, sharedPAN)
	if tcsCount != 2 || totalTCSMinor != 800 {
		t.Fatalf("expected 2 TCS entries totaling 800 minor (1%% of 40000 x 2), got count=%d total=%d", tcsCount, totalTCSMinor)
	}
	// First 40000 <= 50000 threshold (0 TDS, still accumulated), second 40000 crosses 50000 -> 80000 > 50000 (1 positive TDS deduction = 400 minor)
	if tdsAccumCount != 2 || tdsDeductedCount != 1 || totalTDSMinor != 400 {
		t.Fatalf("expected 2 PAN accumulation entries, 1 positive TDS deduction, and exact 400 minor TDS, got accum=%d deducted=%d total=%d", tdsAccumCount, tdsDeductedCount, totalTDSMinor)
	}

	// 4. XLSX & CSV export content parity across all 5 supported report types + invalid type rejection
	svc := NewService(db)
	expectedHeaders := map[string]struct {
		sheet  string
		header string
	}{
		"gst_summary":      {"GST Summary", "place_of_supply_state"},
		"tcs_register":     {"TCS Register", "total_tcs_minor"},
		"tds_register":     {"TDS Register", "tds_amount_minor"},
		"invoice_register": {"Invoice Register", "document_number"},
		"trial_balance":    {"Trial Balance", "account_code"},
	}
	for rpt, exp := range expectedHeaders {
		recCSV := httptest.NewRecorder()
		svc.ExportCAReportCSV(recCSV, httptest.NewRequest(http.MethodGet, "/?type="+rpt+"&include_synthetic=true", nil), rootID)
		if recCSV.Code != http.StatusOK || !strings.Contains(recCSV.Body.String(), exp.header) {
			t.Fatalf("CSV %s missing header %s (code=%d)", rpt, exp.header, recCSV.Code)
		}
		recX := httptest.NewRecorder()
		svc.ExportCAReportXLSX(recX, httptest.NewRequest(http.MethodGet, "/?type="+rpt+"&include_synthetic=true", nil), rootID)
		if recX.Code != http.StatusOK || !bytes.HasPrefix(recX.Body.Bytes(), []byte("PK")) {
			t.Fatalf("expected 200 XLSX ZIP payload for %s, got %d", rpt, recX.Code)
		}
		zr, err := zip.NewReader(bytes.NewReader(recX.Body.Bytes()), int64(recX.Body.Len()))
		if err != nil {
			t.Fatalf("invalid XLSX zip for %s: %v", rpt, err)
		}
		readZipFile := func(name string) string {
			for _, f := range zr.File {
				if f.Name == name {
					rc, _ := f.Open()
					defer rc.Close()
					b, _ := io.ReadAll(rc)
					return string(b)
				}
			}
			return ""
		}
		wbXML := readZipFile("xl/workbook.xml")
		shXML := readZipFile("xl/worksheets/sheet1.xml")
		if !strings.Contains(wbXML, `name="`+exp.sheet+`"`) {
			t.Fatalf("XLSX %s missing worksheet name %s", rpt, exp.sheet)
		}
		if !strings.Contains(shXML, exp.header) {
			t.Fatalf("XLSX %s missing header %s in sheet1.xml", rpt, exp.header)
		}
	}
	recBad := httptest.NewRecorder()
	svc.ExportCAReportXLSX(recBad, httptest.NewRequest(http.MethodGet, "/?type=unknown_bad", nil), rootID)
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid report type, got %d", recBad.Code)
	}
	// Default scope=non_synthetic must exclude synthetic TCS/TDS rows
	recNonSynth := httptest.NewRecorder()
	svc.ExportCAReportCSV(recNonSynth, httptest.NewRequest(http.MethodGet, "/?type=tcs_register", nil), rootID)
	if recNonSynth.Code != http.StatusOK || strings.Contains(recNonSynth.Body.String(), o1) {
		t.Fatalf("default non_synthetic scope leaked synthetic order %s", o1)
	}
	recSynthOnly := httptest.NewRecorder()
	svc.ExportCAReportCSV(recSynthOnly, httptest.NewRequest(http.MethodGet, "/?type=tcs_register&scope=synthetic_only", nil), rootID)
	if recSynthOnly.Code != http.StatusOK || !strings.Contains(recSynthOnly.Body.String(), o1) {
		t.Fatalf("synthetic_only scope missing synthetic order %s", o1)
	}
}
