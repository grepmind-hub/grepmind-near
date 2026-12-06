package stage3ops

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/xml"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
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
			VALUES($1,$2,'PAN Biz',$3,'grocery','Addr ' || $3,'Loc','Cuttack','753001',ST_SetSRID(ST_MakePoint(85.9,20.5),4326)::geography,'approved','verified')`, b, rootID, "pan-"+b[:8]); err != nil {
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
		attemptID := uuid.NewString()
		wg.Add(1)
		go func() {
			defer wg.Done()
			txW, err := db.BeginTxx(ctx, nil)
			if err != nil {
				return
			}
			defer txW.Rollback()
			for replay := 0; replay < 2; replay++ {
				if err := RecordOrderWithholdingsTx(ctx, txW, p.oid, p.bid, attemptID, time.Now().UTC(), true); err != nil {
					t.Errorf("record withholding for %s: %v", p.oid, err)
					return
				}
			}
			if err := txW.Commit(); err != nil {
				t.Errorf("commit withholding for %s: %v", p.oid, err)
			}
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
	var linkedOrders int
	if err := db.Get(&linkedOrders, `SELECT count(DISTINCT order_id) FROM income_tax_tds_entries
		WHERE order_id IN ($1,$2) AND source_event_type='verified_payment_capture' AND source_event_id IS NOT NULL`, o1, o2); err != nil || linkedOrders != 2 {
		t.Fatalf("expected both orders to have exact capture links: count=%d err=%v", linkedOrders, err)
	}
	// Clean up the TCS & TDS rules inserted at the start of this test so they don't pollute other test packages.
	// The rules have ON DELETE RESTRICT from gst_tcs_entries, so we update their status instead.
	t.Cleanup(func() {
		_, _ = db.Exec(`UPDATE gst_tcs_rules SET status='expired' WHERE rule_name='S3R TCS 1%'`)
		_, _ = db.Exec(`UPDATE income_tax_tds_rules SET status='expired' WHERE rule_name='S3R TDS 1%'`)
	})

	// A second order for the same merchant on the same day must have its own
	// deduction and must not alter the first order's attributable amount.
	var firstOrderTDS int64
	if err := db.Get(&firstOrderTDS, `SELECT tds_amount_minor FROM income_tax_tds_entries WHERE order_id=$1`, o1); err != nil {
		t.Fatal(err)
	}
	sameMerchantOrder := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO order_tax_snapshots(order_id,order_source,customer_user_id,seller_business_id,place_of_supply_state,pricing_method,item_gross_minor,taxable_total_minor,grand_total_minor,is_synthetic_qa)
		VALUES($1,'merchant',$2,$3,'21','inclusive',40000,40000,40000,true)`, sameMerchantOrder, rootID, biz1); err != nil {
		t.Fatal(err)
	}
	if err := db.Transaction(ctx, func(tx *sqlx.Tx) error {
		return RecordOrderWithholdingsTx(ctx, tx, sameMerchantOrder, biz1, uuid.NewString(), time.Now().UTC(), true)
	}); err != nil {
		t.Fatal(err)
	}
	var firstAfter, secondAmount int64
	if err := db.QueryRow(`SELECT
		COALESCE(SUM(tds_amount_minor) FILTER (WHERE order_id=$1),0),
		COALESCE(SUM(tds_amount_minor) FILTER (WHERE order_id=$2),0)
		FROM income_tax_tds_entries WHERE business_id=$3 AND order_id IN ($1,$2)`,
		o1, sameMerchantOrder, biz1).Scan(&firstAfter, &secondAmount); err != nil {
		t.Fatal(err)
	}
	if firstAfter != firstOrderTDS || secondAmount != 400 {
		t.Fatalf("same-day withholding attribution first=%d want=%d second=%d want=400", firstAfter, firstOrderTDS, secondAmount)
	}

	// 4. XLSX & CSV export content parity across all 5 supported report types + invalid type rejection
	if _, err := db.Exec(`INSERT INTO income_tax_tds_entries(rule_id,business_id,financial_year,period_month,entry_type,gross_base_minor,tds_rate_bps,tds_amount_minor,remittance_reference,is_synthetic_qa)
		SELECT rule_id,business_id,financial_year,period_month,'deduction',1700,100,17,'qa-unlinked-remittance',true
		FROM income_tax_tds_entries WHERE order_id=$1`, o1); err != nil {
		t.Fatal(err)
	}
	svc := NewService(db)
	expectedHeaders := map[string]struct {
		sheet  string
		header string
	}{
		"gst_summary":       {"GST Summary", "place_of_supply_state"},
		"tcs_register":      {"TCS Register", "total_tcs_minor"},
		"tds_register":      {"TDS Register", "tds_amount_minor"},
		"invoice_register":  {"Invoice Register", "document_number"},
		"trial_balance":     {"Trial Balance", "account_code"},
		"chart_of_accounts": {"Chart of Accounts", "normal_side"},
		"journal_register":  {"Journal Register", "journal_id"},
		"general_ledger":    {"General Ledger", "posted_at_ist"},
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
		if rpt == "tds_register" {
			for _, expected := range []string{"historical_unlinked", "qa-unlinked-remittance", "event_linked", sameMerchantOrder} {
				if !strings.Contains(recCSV.Body.String(), expected) || !strings.Contains(shXML, expected) {
					t.Fatalf("TDS exports missing attribution evidence %q", expected)
				}
			}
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
	if _, err := db.Exec(`INSERT INTO income_tax_tds_entries(rule_id,business_id,financial_year,period_month,entry_type,gross_base_minor,tds_rate_bps,tds_amount_minor,remittance_reference,is_synthetic_qa,created_at)
		SELECT e.rule_id,e.business_id,'2024-25','2024-04','deduction',1700,100,17,'qa-bulk-tds',true,'2024-04-02 00:00:00+05:30'::timestamptz
		FROM income_tax_tds_entries e CROSS JOIN generate_series(1,1001) WHERE e.order_id=$1`, o1); err != nil {
		t.Fatal(err)
	}
	request := "/?type=tds_register&scope=synthetic_only&financial_year=2024-25&date_from=2024-04-02&date_to=2024-04-02"
	largeCSV := httptest.NewRecorder()
	svc.ExportCAReportCSV(largeCSV, httptest.NewRequest(http.MethodGet, request, nil), rootID)
	if got := strings.Count(largeCSV.Body.String(), "qa-bulk-tds"); largeCSV.Code != http.StatusOK || got != 1001 {
		t.Fatalf("large period CSV status=%d rows=%d", largeCSV.Code, got)
	}
	largeXLSX := httptest.NewRecorder()
	svc.ExportCAReportXLSX(largeXLSX, httptest.NewRequest(http.MethodGet, request, nil), rootID)
	workbook, err := zip.NewReader(bytes.NewReader(largeXLSX.Body.Bytes()), int64(largeXLSX.Body.Len()))
	if err != nil || largeXLSX.Code != http.StatusOK {
		t.Fatalf("large period XLSX status=%d err=%v", largeXLSX.Code, err)
	}
	sheet, err := workbook.Open("xl/worksheets/sheet1.xml")
	if err != nil {
		t.Fatal(err)
	}
	defer sheet.Close()
	sheetData, err := io.ReadAll(sheet)
	if got := bytes.Count(sheetData, []byte("qa-bulk-tds")); err != nil || got != 1001 {
		t.Fatalf("large period XLSX rows=%d err=%v", got, err)
	}
	csvRows, err := csv.NewReader(bytes.NewReader(largeCSV.Body.Bytes())).ReadAll()
	if err != nil || len(csvRows) != 1002 {
		t.Fatalf("large period CSV parsed rows=%d: %v", len(csvRows), err)
	}
	var worksheet struct {
		Rows []struct {
			Cells []struct {
				Type  string `xml:"t,attr"`
				Value string `xml:"v"`
			} `xml:"c"`
		} `xml:"sheetData>row"`
	}
	if err := xml.Unmarshal(sheetData, &worksheet); err != nil || len(worksheet.Rows) != len(csvRows) {
		t.Fatalf("large period XLSX parsed rows=%d: %v", len(worksheet.Rows), err)
	}
	var exportedTDS int64
	for i, row := range csvRows[1:] {
		cells := worksheet.Rows[i+1].Cells
		if len(cells) != len(row) {
			t.Fatalf("export row %d has different CSV and XLSX column counts", i+1)
		}
		for _, col := range []int{6, 7, 8} {
			if cells[col].Type != "n" || cells[col].Value != row[col] {
				t.Fatalf("export row %d column %d differs or is not an XLSX numeric cell", i+1, col+1)
			}
		}
		tds, err := strconv.ParseInt(row[8], 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		exportedTDS += tds
	}
	if exportedTDS != 17017 {
		t.Fatalf("expected 17017 paise total TDS across both formats, got %d", exportedTDS)
	}

	var exportBusiness string
	if err := db.Get(&exportBusiness, `SELECT business_id::text FROM gst_tcs_entries WHERE order_id=$1 LIMIT 1`, o1); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO gst_tcs_entries(rule_id,business_id,order_id,period_month,entry_type,
		taxable_base_minor,tcs_rate_bps,igst_tcs_minor,total_tcs_minor,remittance_reference,is_synthetic_qa,created_at)
		SELECT e.rule_id,e.business_id,gen_random_uuid(),v.month,'deduction',
			2000,50,10,10,concat('qa-bulk-tcs-',n),v.synthetic,v.created_at
		FROM (SELECT rule_id,business_id FROM gst_tcs_entries WHERE order_id=$1 LIMIT 1) e
		CROSS JOIN (VALUES ('2024-04',true,'2024-04-02 00:00:00+05:30'::timestamptz,1001),
			('2024-04',true,'2024-04-03 00:00:00+05:30'::timestamptz,1),
			('2024-04',false,'2024-04-02 00:00:00+05:30'::timestamptz,1),
			('2023-04',true,'2024-04-02 00:00:00+05:30'::timestamptz,1)) v(month,synthetic,created_at,entries)
		CROSS JOIN LATERAL generate_series(1,v.entries) n`, o1); err != nil {
		t.Fatal(err)
	}
	request = "/?type=tcs_register&scope=synthetic_only&financial_year=2024-25&date_from=2024-04-02&date_to=2024-04-02&business_id=" + exportBusiness
	largeCSV, largeXLSX = httptest.NewRecorder(), httptest.NewRecorder()
	svc.ExportCAReportCSV(largeCSV, httptest.NewRequest(http.MethodGet, request, nil), rootID)
	svc.ExportCAReportXLSX(largeXLSX, httptest.NewRequest(http.MethodGet, request, nil), rootID)
	if largeCSV.Code != http.StatusOK || largeXLSX.Code != http.StatusOK {
		t.Fatalf("TCS export status CSV=%d XLSX=%d", largeCSV.Code, largeXLSX.Code)
	}
	csvRows, err = csv.NewReader(bytes.NewReader(largeCSV.Body.Bytes())).ReadAll()
	if err != nil || len(csvRows) != 1002 {
		t.Fatalf("TCS CSV rows=%d: %v", len(csvRows), err)
	}
	workbook, err = zip.NewReader(bytes.NewReader(largeXLSX.Body.Bytes()), int64(largeXLSX.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	tcsSheet, err := workbook.Open("xl/worksheets/sheet1.xml")
	if err != nil {
		t.Fatal(err)
	}
	defer tcsSheet.Close()
	worksheet.Rows = nil
	if err := xml.NewDecoder(tcsSheet).Decode(&worksheet); err != nil || len(worksheet.Rows) != len(csvRows) {
		t.Fatalf("TCS XLSX rows=%d: %v", len(worksheet.Rows), err)
	}
	var exportedTCS int64
	for i, row := range csvRows[1:] {
		cells := worksheet.Rows[i+1].Cells
		if len(cells) != len(row) || row[0] != "2024-04" || row[1] != exportBusiness {
			t.Fatalf("incorrect TCS export row %d: %v", i+1, row)
		}
		for col := 4; col <= 9; col++ {
			if cells[col].Type != "n" || cells[col].Value != row[col] {
				t.Fatalf("TCS export row %d column %d differs or is not numeric", i+1, col+1)
			}
		}
		amount, err := strconv.ParseInt(row[9], 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		exportedTCS += amount
	}
	if exportedTCS != 10010 {
		t.Fatalf("TCS export total=%d, expected 10010 paise", exportedTCS)
	}
	priorDate := httptest.NewRecorder()
	svc.ExportCAReportCSV(priorDate, httptest.NewRequest(http.MethodGet,
		"/?type=tds_register&scope=synthetic_only&financial_year=2024-25&date_to=2024-04-01", nil), rootID)
	if priorDate.Code != http.StatusOK || strings.Contains(priorDate.Body.String(), "qa-bulk-tds") {
		t.Fatalf("IST period cutoff mismatch: HTTP %d", priorDate.Code)
	}
}
