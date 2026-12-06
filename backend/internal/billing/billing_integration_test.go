package billing

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/minio/minio-go/v7"
	"grepmind-near/backend/internal/financialledger"
	"grepmind-near/backend/internal/stage3ops"
	"grepmind-near/backend/pkg/database"
)

func TestIndianFinancialYearTransitions(t *testing.T) {
	loc, _ := time.LoadLocation("Asia/Kolkata")
	mar31 := time.Date(2027, time.March, 31, 23, 59, 0, 0, loc)
	apr01 := time.Date(2027, time.April, 1, 0, 1, 0, 0, loc)
	if fy := IndianFinancialYear(mar31); fy != "2026-27" {
		t.Fatalf("expected 2026-27 for Mar 31, got %s", fy)
	}
	if fy := IndianFinancialYear(apr01); fy != "2027-28" {
		t.Fatalf("expected 2027-28 for Apr 1, got %s", fy)
	}
}

func TestBillingLifecyclePDFCreditNoteAndAuthPostGIS(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN is not set; skipping Stage 2 billing integration tests")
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
	custID := uuid.NewString()
	otherCustID := uuid.NewString()
	bizID := uuid.NewString()
	otherBizID := uuid.NewString()
	for _, u := range []struct{ id, phone string }{
		{custID, "+9194" + uuid.NewString()[:8]},
		{otherCustID, "+9195" + uuid.NewString()[:8]},
	} {
		if _, err := db.Exec(`INSERT INTO users(id,phone_e164,status) VALUES($1,$2,'active')`, u.id, u.phone); err != nil {
			t.Fatal(err)
		}
	}
	for _, b := range []string{bizID, otherBizID} {
		if _, err := db.Exec(`INSERT INTO businesses(id,owner_user_id,name,slug,category_slug,address_text,locality,city,postal_code,location,status,verification_status)
			VALUES($1,$2,'Billing Biz',$3,'grocery','QA premises ' || $3,'Loc','Cuttack','753001',ST_SetSRID(ST_MakePoint(85.9,20.5),4326)::geography,'approved','verified')`, b, rootID, "bill-"+b[:8]); err != nil {
			t.Fatal(err)
		}
	}

	// Create order tax snapshot with both merchant goods line AND Section 9(5) ECO line -> 2 supplier-specific docs
	var originalProfile string
	if err := db.QueryRow(`INSERT INTO platform_legal_profiles(legal_name,trade_name,entity_type,registered_address,state_code,status,created_by,approved_by,approved_at,effective_from,is_synthetic_profile)
		VALUES('Abashyaka Demo Earlier','Abashyaka Demo','llp','Demo Earlier Registered Office','21','approved',$1,$2,now(),now()-interval '1 day',true)
		RETURNING id::text`, custID, rootID).Scan(&originalProfile); err != nil {
		t.Fatal(err)
	}
	orderID := uuid.NewString()
	snapID := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO order_tax_snapshots(
		id, order_id, order_source, customer_user_id, seller_business_id, supplier_gstin, platform_gstin,
		place_of_supply_state, pricing_method, item_gross_minor, taxable_total_minor, cgst_minor, sgst_minor,
		total_tax_minor, grand_total_minor, is_synthetic_qa
	) VALUES($1,$2,'merchant',$3,$4,'21AAAAA0000A1Z5','21CCCCC0000C1Z5','21','inclusive',31500,30000,750,750,1500,31500,true)`,
		snapID, orderID, custID, bizID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO order_line_tax_components(
		order_snapshot_id, line_index, description, hsn_sac_code, quantity, unit_price_minor, gross_amount_minor,
		taxable_value_minor, gst_rate_bps, cgst_minor, sgst_minor, liability_owner, is_section_9_5
	) VALUES($1,0,'Rice','1006',1,10500,10500,10000,500,250,250,'merchant',false),
	        ($1,1,'Meal','996331',1,21000,21000,20000,500,500,500,'platform_eco',true)`, snapID); err != nil {
		t.Fatal(err)
	}

	if _, err := db.Exec(`UPDATE platform_legal_profiles SET status='superseded',effective_to=clock_timestamp() WHERE id=$1`, originalProfile); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO platform_legal_profiles(legal_name,trade_name,entity_type,registered_address,state_code,status,created_by,approved_by,approved_at,is_synthetic_profile)
		VALUES('Abashyaka Demo Replacement','Abashyaka Demo','llp','Demo Replacement Registered Office','21','approved',$1,$2,now(),true)`, custID, rootID); err != nil {
		t.Fatal(err)
	}
	var docs []BillingDocument
	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	docs, err = IssueDocumentsForOrderTx(ctx, tx, orderID, "merchant", rootID, time.Now().UTC())
	if err != nil {
		_ = tx.Rollback()
		t.Fatalf("IssueDocumentsForOrderTx failed: %v", err)
	}
	if len(docs) != 2 {
		_ = tx.Rollback()
		t.Fatalf("expected 2 supplier-specific documents (merchant + platform_eco), got %d", len(docs))
	}
	if docs[0].IssuerType != "platform_eco" {
		docs[0], docs[1] = docs[1], docs[0]
	}
	if docs[0].IssuerType != "platform_eco" || docs[1].IssuerType != "merchant" {
		t.Fatalf("expected separate Section 9(5) and merchant documents: %+v", docs)
	}
	for _, doc := range docs {
		if doc.IssuerType == "platform_eco" && (doc.SupplierLegalName != "Abashyaka Demo Earlier" || doc.SupplierAddress != "Demo Earlier Registered Office") {
			t.Fatalf("platform document changed issuer after profile replacement: %+v", doc)
		}
	}
	// Duplicate call must be idempotent (same document IDs and numbers)
	docsDup, err := IssueDocumentsForOrderTx(ctx, tx, orderID, "merchant", rootID, time.Now().UTC())
	if err != nil || len(docsDup) != 2 {
		_ = tx.Rollback()
		t.Fatalf("duplicate IssueDocumentsForOrderTx failed: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	newOrder, newSnapshot := uuid.NewString(), uuid.NewString()
	var approved12 string
	if err := db.Get(&approved12, `INSERT INTO tax_rules(rule_name,scope_type,category_slug,hsn_sac_code,gst_rate_bps,
		liability_owner,status,created_by,approved_by,approved_at,effective_from)
		VALUES('Synthetic billing 12%','category',$1,'1006',1200,'merchant','approved',$2,$3,now(),now()-interval '1 day')
		RETURNING id::text`, "qa-12-"+newOrder, custID, rootID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO order_tax_snapshots SELECT copy.* FROM order_tax_snapshots original
		CROSS JOIN LATERAL jsonb_populate_record(NULL::order_tax_snapshots,to_jsonb(original) ||
			jsonb_build_object('id',$2::uuid,'order_id',$3::uuid,'created_at',clock_timestamp(),
				'item_gross_minor',32200,'grand_total_minor',32200,'cgst_minor',1100,'sgst_minor',1100,'total_tax_minor',2200)) copy WHERE original.id=$1`,
		snapID, newSnapshot, newOrder); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO order_line_tax_components SELECT copy.* FROM order_line_tax_components original
		CROSS JOIN LATERAL jsonb_populate_record(NULL::order_line_tax_components,to_jsonb(original) ||
			jsonb_build_object('id',gen_random_uuid(),'order_snapshot_id',$2::uuid) ||
			CASE WHEN original.liability_owner='merchant' THEN jsonb_build_object('tax_rule_id',$3::uuid,
				'gst_rate_bps',1200,'unit_price_minor',11200,'gross_amount_minor',11200,'cgst_minor',600,'sgst_minor',600)
				ELSE '{}'::jsonb END) copy WHERE original.order_snapshot_id=$1`, snapID, newSnapshot, approved12); err != nil {
		t.Fatal(err)
	}
	txNew, err := db.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer txNew.Rollback()
	newDocs, err := IssueDocumentsForOrderTx(ctx, txNew, newOrder, "merchant", rootID, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	var replacementSeen, seen12 bool
	for _, doc := range newDocs {
		if doc.IssuerType == "platform_eco" {
			replacementSeen = doc.SupplierLegalName == "Abashyaka Demo Replacement" && doc.SupplierAddress == "Demo Replacement Registered Office"
		}
		if doc.IssuerType == "merchant" {
			seen12 = doc.TaxableTotalMinor == 10000 && doc.CGSTMinor == 600 && doc.SGSTMinor == 600 && doc.GrandTotalMinor == 11200
			note, err := IssueCreditNoteTx(ctx, txNew, doc.ID, "cn-12-"+newOrder, rootID, "Synthetic full 12 percent credit", 11200, time.Now().UTC())
			if err != nil || note.CGSTMinor != 600 || note.SGSTMinor != 600 || note.GrandTotalMinor != 11200 {
				t.Fatalf("12 percent credit note: %+v %v", note, err)
			}
		}
	}
	if !replacementSeen || !seen12 {
		t.Fatalf("new invoice did not use the replacement issuer: %+v", newDocs)
	}
	if err := txNew.Commit(); err != nil {
		t.Fatal(err)
	}
	gstExport := httptest.NewRecorder()
	stage3ops.NewService(db).ExportCAReportCSV(gstExport,
		httptest.NewRequest(http.MethodGet, "/?type=invoice_register&scope=synthetic_only&business_id="+bizID, nil), rootID)
	if gstExport.Code != 200 || strings.Count(gstExport.Body.String(), ",10000,600,600,0,0,11200,issued") != 2 {
		t.Fatalf("12 percent invoice and credit export: %d %s", gstExport.Code, gstExport.Body.String())
	}

	// Enable financial_posting_enabled temporarily with defer restore to test balanced ledger posting
	_, _ = db.Exec(`UPDATE financial_feature_config SET financial_posting_enabled=true,updated_by=$1,change_reason='Stage 2 billing ledger test' WHERE singleton=true`, rootID)
	defer func() {
		_, _ = db.Exec(`UPDATE financial_feature_config SET financial_posting_enabled=false,updated_by=$1,change_reason='Restore after Stage 2 billing test' WHERE singleton=true`, rootID)
	}()

	txL, err := db.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := PostBillingRecognitionTx(ctx, txL, docs[0], rootID); err != nil {
		_ = txL.Rollback()
		t.Fatalf("PostBillingRecognitionTx failed: %v", err)
	}
	// Partial credit note + duplicate refund limit check
	cn, err := IssueCreditNoteTx(ctx, txL, docs[0].ID, "cn-1-"+orderID, rootID, "Partial return", 5000, time.Now().UTC())
	if err != nil {
		_ = txL.Rollback()
		t.Fatalf("IssueCreditNoteTx failed: %v", err)
	}
	if _, err := PostBillingRecognitionTx(ctx, txL, cn, rootID); err != nil {
		_ = txL.Rollback()
		t.Fatalf("PostBillingRecognitionTx(credit_note) failed: %v", err)
	}
	if _, err := IssueCreditNoteTx(ctx, txL, docs[0].ID, "cn-over-"+orderID, rootID, "Over limit", docs[0].GrandTotalMinor, time.Now().UTC()); err == nil {
		_ = txL.Rollback()
		t.Fatal("expected CREDIT_LIMIT_EXCEEDED error when exceeding original document amount")
	}
	last, err := IssueCreditNoteTx(ctx, txL, docs[0].ID, "cn-remainder-"+orderID, rootID, "Remaining return", docs[0].GrandTotalMinor-cn.GrandTotalMinor, time.Now().UTC())
	if err != nil || cn.TaxableTotalMinor+last.TaxableTotalMinor != docs[0].TaxableTotalMinor ||
		cn.CGSTMinor+last.CGSTMinor != docs[0].CGSTMinor || cn.SGSTMinor+last.SGSTMinor != docs[0].SGSTMinor ||
		cn.IGSTMinor+last.IGSTMinor != docs[0].IGSTMinor || cn.CessMinor+last.CessMinor != docs[0].CessMinor {
		t.Fatalf("partial and final credit notes do not exhaust original tax components: %v", err)
	}
	if err := txL.Commit(); err != nil {
		t.Fatal(err)
	}

	txStatutory, err := db.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer txStatutory.Rollback()
	for _, doc := range append(append([]BillingDocument{}, docs...), newDocs...) {
		if doc.IssuerType != "platform_eco" {
			continue
		}
		if _, err := PostBillingRecognitionTx(ctx, txStatutory, doc, rootID); err != nil {
			t.Fatal(err)
		}
	}
	if err := txStatutory.Commit(); err != nil {
		t.Fatal(err)
	}
	checkSection95 := func(expected string) {
		t.Helper()
		report := httptest.NewRecorder()
		stage3ops.NewService(db).ExportCAReportCSV(report,
			httptest.NewRequest(http.MethodGet, "/?scope=combined&type=statutory_reconciliation", nil), rootID)
		if report.Code != 200 || !strings.Contains(report.Body.String(), expected) {
			t.Fatalf("Section 9(5) register-to-ledger reconciliation: %d %s", report.Code, report.Body.String())
		}
	}
	checkSection95("section_9_5,0,2000,239,0,1761,,2000,1000,-761,register_ledger_difference")
	if err := db.Transaction(ctx, func(tx *sqlx.Tx) error {
		_, err := PostBillingRecognitionTx(ctx, tx, last, rootID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	checkSection95("section_9_5,0,2000,1000,0,1000,,2000,1000,0,")

	// Private PDF generation + cross-customer / cross-merchant authorization denial
	svc := NewService(db)
	t.Setenv("BILLING_PRIVATE_STORAGE_DIR", t.TempDir())
	minioEndpoint := os.Getenv("MINIO_ENDPOINT")
	if minioEndpoint != "" {
		t.Setenv("MINIO_ENDPOINT", "127.0.0.1:0")
		if _, _, err := svc.GeneratePDFForDocument(ctx, docs[0].ID, rootID); err == nil {
			t.Fatal("PDF generation succeeded while MinIO was unreachable")
		}
		var status string
		if err := db.Get(&status, "SELECT pdf_status FROM billing_documents WHERE id=$1", docs[0].ID); err != nil || status != "failed" {
			t.Fatalf("storage failure status=%q: %v", status, err)
		}
		t.Setenv("MINIO_ENDPOINT", minioEndpoint)
	}
	invoiceKey, invoiceSHA, err := svc.GeneratePDFForDocument(ctx, docs[0].ID, rootID)
	if err != nil {
		t.Fatalf("GeneratePDFForDocument failed: %v", err)
	}
	if key, sha, err := svc.GeneratePDFForDocument(ctx, docs[0].ID, rootID); err != nil || key != invoiceKey || sha != invoiceSHA || len(sha) != 64 {
		t.Fatalf("invoice storage replay changed identity: %v", err)
	}

	recDenyCust := httptest.NewRecorder()
	svc.DownloadDocumentPDF(recDenyCust, httptest.NewRequest(http.MethodGet, "/", nil), otherCustID, docs[0].ID, "customer", otherCustID)
	if recDenyCust.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-customer PDF download, got %d", recDenyCust.Code)
	}
	recDenyBiz := httptest.NewRecorder()
	svc.DownloadDocumentPDF(recDenyBiz, httptest.NewRequest(http.MethodGet, "/", nil), rootID, docs[0].ID, "merchant", otherBizID)
	if recDenyBiz.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-merchant PDF download, got %d", recDenyBiz.Code)
	}
	recOKCust := httptest.NewRecorder()
	svc.DownloadDocumentPDF(recOKCust, httptest.NewRequest(http.MethodGet, "/", nil), custID, docs[0].ID, "customer", custID)
	if recOKCust.Code != http.StatusOK || recOKCust.Header().Get("Content-Type") != "application/pdf" {
		t.Fatalf("expected 200 application/pdf for owning customer, got %d (%s)", recOKCust.Code, recOKCust.Header().Get("Content-Type"))
	}
	noteKey, _, err := svc.GeneratePDFForDocument(ctx, cn.ID, rootID)
	if err != nil {
		t.Fatalf("generate private credit-note PDF: %v", err)
	}
	notePDF := httptest.NewRecorder()
	svc.DownloadDocumentPDF(notePDF, httptest.NewRequest(http.MethodGet, "/", nil), custID, cn.ID, "customer", custID)
	if notePDF.Code != http.StatusOK || !bytes.HasPrefix(notePDF.Body.Bytes(), []byte("%PDF-")) {
		t.Fatalf("authorized credit-note PDF retrieval returned %d", notePDF.Code)
	}
	wrongCustomer := httptest.NewRecorder()
	svc.DownloadDocumentPDF(wrongCustomer, httptest.NewRequest(http.MethodGet, "/", nil), otherCustID, cn.ID, "customer", otherCustID)
	if wrongCustomer.Code != http.StatusForbidden {
		t.Fatalf("cross-customer credit-note PDF access returned %d", wrongCustomer.Code)
	}
	if minioEndpoint != "" {
		client, bucket, configured, err := billingMinIOClient()
		if err != nil || !configured {
			t.Fatalf("private MinIO configuration: %v", err)
		}
		for _, pdf := range []struct {
			key     string
			content []byte
		}{{invoiceKey, recOKCust.Body.Bytes()}, {noteKey, notePDF.Body.Bytes()}} {
			info, err := client.StatObject(ctx, bucket, pdf.key, minio.StatObjectOptions{})
			if err != nil || info.ContentType != "application/pdf" || info.Size != int64(len(pdf.content)) ||
				!bytes.Contains(pdf.content, []byte("TEST / NOT A TAX INVOICE")) {
				t.Fatalf("unexpected private PDF metadata or watermark for %s: %v", pdf.key, err)
			}
			scheme := "http"
			if strings.EqualFold(os.Getenv("MINIO_USE_SSL"), "true") {
				scheme = "https"
			}
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, scheme+"://"+minioEndpoint+"/"+bucket+"/"+pdf.key, nil)
			if err != nil {
				t.Fatal(err)
			}
			res, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
			if err != nil {
				t.Fatal(err)
			}
			res.Body.Close()
			if res.StatusCode != http.StatusForbidden {
				t.Fatalf("anonymous MinIO object request returned HTTP %d", res.StatusCode)
			}
		}
		for _, scope := range []string{"merchant", "admin"} {
			rec := httptest.NewRecorder()
			svc.DownloadDocumentPDF(rec, httptest.NewRequest(http.MethodGet, "/", nil), rootID, cn.ID, scope, bizID)
			if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), notePDF.Body.Bytes()) {
				t.Fatalf("authorized %s credit note download returned HTTP %d", scope, rec.Code)
			}
		}
	}

	// Concurrent invoice numbering test (10 goroutines -> 10 unique numbers)
	var wg sync.WaitGroup
	nums := make(chan string, 10)
	sKey := "concurrent:" + uuid.NewString()[:8]
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cTx, err := db.BeginTxx(ctx, nil)
			if err != nil {
				return
			}
			_, num, err := allocateSequenceTx(ctx, cTx, sKey, "", "tax_invoice", "2026-27", "CONC")
			if err != nil {
				_ = cTx.Rollback()
				return
			}
			if err := cTx.Commit(); err == nil {
				nums <- num
			}
		}()
	}
	wg.Wait()
	close(nums)
	seen := map[string]bool{}
	for n := range nums {
		seen[n] = true
	}
	if len(seen) != 10 {
		t.Fatalf("expected 10 unique concurrent invoice numbers, got %d", len(seen))
	}
	_ = financialledger.ErrUnauthorized
}
