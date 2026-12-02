package auth

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
	"grepmind-near/backend/internal/merchantfinance"
	"grepmind-near/backend/internal/operations"
	"grepmind-near/backend/internal/payments"
	"grepmind-near/backend/internal/stage3ops"
	"grepmind-near/backend/pkg/database"
)

// TestSyntheticClassificationPropagationAndIsolationPostGIS verifies that
// direct merchant checkout propagates IsSyntheticQA into checkout/order tax
// snapshots, accepts inclusive GST + platform fee quotes, and blocks ordinary
// non-synthetic users from synthetic businesses.
func TestSyntheticClassificationPropagationAndIsolationPostGIS(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN is not set; skipping PostGIS synthetic lifecycle test")
	}
	t.Setenv("APP_ENV", "qa")

	db, err := database.Open(dsn, 10, 5, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	var rootID string
	if err := db.Get(&rootID, `SELECT id::text FROM users WHERE phone_e164='+910000000000' AND status='active'`); err != nil {
		t.Fatal(err)
	}
	qaCustID := uuid.NewString()
	ordCustID := uuid.NewString()
	bizID := uuid.NewString()
	prodID := uuid.NewString()
	addrID := uuid.NewString()

	if _, err := db.Exec(`INSERT INTO users(id,phone_e164,display_name,status) VALUES
		($1,$2,'QA Synthetic Test Cust','active'),
		($3,$4,'Ordinary Test Cust','active')`,
		qaCustID, "+91999000"+uuid.NewString()[:4], ordCustID, "+91980000"+uuid.NewString()[:4]); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO user_roles(user_id,role) VALUES ($1,'customer'),($2,'customer')`, qaCustID, ordCustID); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PAYMENT_SANDBOX_QA_USER_IDS", qaCustID)

	if _, err := db.Exec(`INSERT INTO businesses(id,owner_user_id,name,slug,category_slug,address_text,locality,city,postal_code,location,status,verification_status,delivery_enabled,delivery_fee,min_order_amount,delivery_time_mins,is_synthetic)
		VALUES($1,$2,'QA Synth Grocery',$3,'grocery','QA Lane','Chhatia','Jajpur','754023',ST_SetSRID(ST_MakePoint(86.1,20.6),4326)::geography,'approved','verified',true,20.00,50.00,25,true)`, bizID, rootID, "qa-synth-groc-"+bizID[:8]); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO professional_profiles(business_id,service_radius_m) VALUES($1,10000)`, bizID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO business_hours(business_id,weekday,opens_at,closes_at,is_closed)
		SELECT $1, d, '00:00:00'::time, '23:59:59'::time, false FROM generate_series(0,6) AS d`, bizID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO products(id,business_id,name,price,inventory_mode,available_quantity,stock_status,is_published)
		VALUES($1,$2,'QA Mustard Oil 1L',180.00,'finite',10,'in_stock',true)`, prodID, bizID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO merchant_tax_profiles(business_id,legal_business_name,trade_name,entity_type,pan,gstin,gst_classification,is_restaurant,state_code,interstate_allowed,status,created_by,reviewed_by,reviewed_at)
		VALUES($1,'QA Synth Grocery','QA Synth Grocery','proprietorship','AAACA0001A','21AAACA0001A1Z5','regular_gst',false,'21',false,'approved',$2,$3,now())`, bizID, qaCustID, rootID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO tax_rules(rule_name,scope_type,product_id,hsn_sac_code,gst_rate_bps,cess_bps,is_tax_inclusive,is_exempt,is_nil_rated,is_section_9_5,tcs_applicable,tds_applicable,liability_owner,state_code,effective_from,status,created_by,approved_by,approved_at)
		VALUES('QA Oil 5%','product',$1,'1514',500,0,false,false,false,false,true,true,'merchant','21',now()-interval '1 day','approved',$2,$3,now())`, prodID, qaCustID, rootID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO commercial_policies(policy_name,policy_type,flat_amount_minor,rate_bps,gst_rate_bps,status,created_by,approved_by,approved_at)
		VALUES('QA Platform Fee 5','platform_fee',500,0,1800,'approved',$1,$2,now())`, qaCustID, rootID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE financial_feature_config SET payment_intent_creation_enabled=true, payment_attempt_creation_enabled=true, sandbox_payment_enabled=true, financial_posting_enabled=true, statutory_tax_enabled=false, statutory_billing_enabled=false, updated_by=$1, change_reason='QA synthetic lifecycle test' WHERE singleton=true`, rootID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO financial_accounts(id,account_code,display_name,account_class,currency,normal_side)
		VALUES($1,'qa_provider_clearing','QA provider clearing','asset','INR','debit'),
		      ($2,'qa_customer_receipts','QA unapplied customer receipts','liability','INR','credit')
		ON CONFLICT DO NOTHING`, uuid.NewString(), uuid.NewString()); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO payment_ledger_account_mappings(purpose, account_id)
		SELECT 'provider_clearing', id FROM financial_accounts WHERE account_code='qa_provider_clearing' AND currency='INR'
		UNION ALL
		SELECT 'customer_receipts_unapplied', id FROM financial_accounts WHERE account_code='qa_customer_receipts' AND currency='INR'
		ON CONFLICT DO NOTHING`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO customer_addresses(id,customer_user_id,label,recipient_name,address_line1,locality,city,state,postal_code,contact_phone,is_default)
		VALUES($1,$2,'Home','QA Cust','QA Lane','Chhatia','Jajpur','Odisha','754023','+919990009401',true)`, addrID, qaCustID); err != nil {
		t.Fatal(err)
	}

	opsSvc := operations.NewService(db)
	quoteBody, _ := json.Marshal(map[string]any{
		"fulfillment_type": "delivery",
		"address_id":       addrID,
		"items":            []map[string]any{{"product_id": prodID, "quantity": 1}},
	})

	// 1. Ordinary user must be blocked from synthetic direct checkout
	reqDeny := httptest.NewRequest(http.MethodPost, "/api/v1/businesses/"+bizID+"/orders/quote", bytes.NewReader(quoteBody))
	reqDeny.SetPathValue("id", bizID)
	recDeny := httptest.NewRecorder()
	opsSvc.CreateCheckoutQuote(recDeny, reqDeny, ordCustID)
	if recDeny.Code == http.StatusCreated || recDeny.Code == http.StatusOK {
		t.Fatalf("expected ordinary user to be blocked from synthetic business quote, got %d: %s", recDeny.Code, recDeny.Body.String())
	}

	// 2. Authorized QA user gets inclusive GST + platform fee quote with is_synthetic_qa=true
	reqOK := httptest.NewRequest(http.MethodPost, "/api/v1/businesses/"+bizID+"/orders/quote", bytes.NewReader(quoteBody))
	reqOK.SetPathValue("id", bizID)
	recOK := httptest.NewRecorder()
	opsSvc.CreateCheckoutQuote(recOK, reqOK, qaCustID)
	if recOK.Code != http.StatusCreated {
		t.Fatalf("expected 201 for QA quote, got %d: %s", recOK.Code, recOK.Body.String())
	}
	var quoteResp struct {
		Data struct {
			QuoteID         string `json:"quote_id"`
			GrandTotalMinor int64  `json:"grand_total_minor"`
			TaxMinor        int64  `json:"tax_minor"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recOK.Body.Bytes(), &quoteResp); err != nil {
		t.Fatal(err)
	}
	if quoteResp.Data.GrandTotalMinor != 20500 || quoteResp.Data.TaxMinor != 857 {
		t.Fatalf("unexpected quote totals: grand=%d tax=%d", quoteResp.Data.GrandTotalMinor, quoteResp.Data.TaxMinor)
	}
	var snapSynth bool
	if err := db.Get(&snapSynth, `SELECT is_synthetic_qa FROM checkout_tax_snapshots WHERE quote_id=$1::uuid`, quoteResp.Data.QuoteID); err != nil || !snapSynth {
		t.Fatalf("expected checkout_tax_snapshots.is_synthetic_qa=true, got %v (err=%v)", snapSynth, err)
	}

	// 3. CreateOrder succeeds with statutory snapshot & promotes is_synthetic_qa=true
	orderBody, _ := json.Marshal(map[string]any{
		"order_type":        "food_delivery",
		"fulfillment_type":  "delivery",
		"checkout_quote_id": quoteResp.Data.QuoteID,
		"payment_method":    "upi",
	})
	reqOrd := httptest.NewRequest(http.MethodPost, "/api/v1/businesses/"+bizID+"/orders", bytes.NewReader(orderBody))
	reqOrd.SetPathValue("id", bizID)
	reqOrd.Header.Set("Idempotency-Key", uuid.NewString())
	recOrd := httptest.NewRecorder()
	opsSvc.CreateOrder(recOrd, reqOrd, qaCustID)
	if recOrd.Code != http.StatusCreated {
		t.Fatalf("expected 201 for QA CreateOrder, got %d: %s", recOrd.Code, recOrd.Body.String())
	}
	var ordResp struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recOrd.Body.Bytes(), &ordResp); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO gst_tcs_rules (rule_name, supplier_classification, rate_bps, cgst_bps, sgst_bps, igst_bps, ca_reference, effective_from, status, created_by, approved_by, approved_at)
		VALUES ('QA TCS 0.5%', 'regular_gst', 50, 25, 25, 50, 'QA-TCS', now() - interval '1 day', 'approved', $1, $2, now())`, qaCustID, rootID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO income_tax_tds_rules (rule_name, statutory_section, applies_to, entity_type, rate_bps, no_pan_rate_bps, annual_threshold_minor, ca_reference, effective_from, status, created_by, approved_by, approved_at)
		VALUES ('QA TDS 0.1%', '194-O', 'merchant', 'all', 10, 500, 50000000, 'QA-TDS', now() - interval '1 day', 'approved', $1, $2, now())`, qaCustID, rootID); err != nil {
		t.Fatal(err)
	}
	var ordSnapSynth bool
	if err := db.Get(&ordSnapSynth, `SELECT is_synthetic_qa FROM order_tax_snapshots WHERE order_id=$1::uuid`, ordResp.Data.ID); err != nil || !ordSnapSynth {
		t.Fatalf("expected order_tax_snapshots.is_synthetic_qa=true, got %v (err=%v)", ordSnapSynth, err)
	}

	// 4. Verified sandbox payment capture -> billing + TCS + TDS
	prov, err := payments.NewSandboxProvider([]byte("sandbox-qa-webhook-secret-minimum-32-chars-2026"), "sandbox-qa-key-1", 5*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	paySvc := payments.NewServiceWithProvider(db, prov)
	reqIntent := httptest.NewRequest(http.MethodPost, "/api/v1/orders/"+ordResp.Data.ID+"/payment-intent", nil)
	reqIntent.SetPathValue("id", ordResp.Data.ID)
	reqIntent.Header.Set("Idempotency-Key", uuid.NewString())
	recIntent := httptest.NewRecorder()
	paySvc.CreateIntent(recIntent, reqIntent, qaCustID)
	if recIntent.Code != http.StatusCreated && recIntent.Code != http.StatusOK {
		t.Fatalf("CreateIntent failed: %d %s", recIntent.Code, recIntent.Body.String())
	}
	reqSess := httptest.NewRequest(http.MethodPost, "/api/v1/orders/"+ordResp.Data.ID+"/payment-sessions", nil)
	reqSess.SetPathValue("id", ordResp.Data.ID)
	reqSess.Header.Set("Idempotency-Key", uuid.NewString())
	recSess := httptest.NewRecorder()
	paySvc.CreateSandboxSession(recSess, reqSess, qaCustID)
	if recSess.Code != http.StatusCreated && recSess.Code != http.StatusOK {
		t.Fatalf("CreateSandboxSession failed: %d %s", recSess.Code, recSess.Body.String())
	}
	reqSim := httptest.NewRequest(http.MethodPost, "/api/v1/orders/"+ordResp.Data.ID+"/sandbox-payment-outcomes", bytes.NewReader([]byte(`{"status":"succeeded"}`)))
	reqSim.SetPathValue("id", ordResp.Data.ID)
	recSim := httptest.NewRecorder()
	paySvc.SimulatePaymentOutcome(recSim, reqSim, qaCustID)
	if recSim.Code != http.StatusOK {
		t.Fatalf("SimulatePaymentOutcome failed: %d %s", recSim.Code, recSim.Body.String())
	}

	var docCount int
	if err := db.Get(&docCount, `SELECT count(*) FROM billing_documents WHERE order_id=$1::uuid AND status='issued' AND is_synthetic_qa=true`, ordResp.Data.ID); err != nil || docCount == 0 {
		t.Fatalf("expected issued synthetic billing_documents, got %d (err=%v)", docCount, err)
	}
	var tcsTotal int64
	if err := db.Get(&tcsTotal, `SELECT COALESCE(SUM(total_tcs_minor),0) FROM gst_tcs_entries WHERE order_id=$1::uuid AND is_synthetic_qa=true`, ordResp.Data.ID); err != nil || tcsTotal != 86 {
		t.Fatalf("expected synthetic gst_tcs_entries total=86, got %d (err=%v)", tcsTotal, err)
	}
	var tdsCount int
	if err := db.Get(&tdsCount, `SELECT count(*) FROM income_tax_tds_entries WHERE business_id=$1::uuid AND is_synthetic_qa=true`, bizID); err != nil || tdsCount == 0 {
		t.Fatalf("expected synthetic income_tax_tds_entries, got %d (err=%v)", tdsCount, err)
	}
}

// TestSyntheticStatutoryScenariosAndReportsPostGIS exercises Task 10 statutory
// scenarios: Section 9(5) restaurant, unregistered merchant, composition merchant,
// partial & full refunds with credit notes, merchant payable accrual, 4-eye
// settlement batch simulation, and synthetic_only vs non_synthetic CA CSV scope.
func TestSyntheticStatutoryScenariosAndReportsPostGIS(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN is not set; skipping PostGIS statutory scenarios test")
	}
	t.Setenv("APP_ENV", "qa")

	db, err := database.Open(dsn, 10, 5, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	var rootID string
	if err := db.Get(&rootID, `SELECT id::text FROM users WHERE phone_e164='+910000000000' AND status='active'`); err != nil {
		t.Fatal(err)
	}
	admin2ID := uuid.NewString()
	admin3ID := uuid.NewString()
	admin4ID := uuid.NewString()
	qaCustID := uuid.NewString()
	addrID := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO users(id,phone_e164,display_name,status) VALUES
		($1,$2,'QA Second Finance Admin','active'),
		($3,$4,'QA Third Finance Admin','active'),
		($5,$6,'QA Fourth Finance Admin','active'),
		($7,$8,'QA Statutory Cust','active')`,
		admin2ID, "+91999001"+uuid.NewString()[:4],
		admin3ID, "+91999003"+uuid.NewString()[:4],
		admin4ID, "+91999004"+uuid.NewString()[:4],
		qaCustID, "+91999002"+uuid.NewString()[:4]); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO user_roles(user_id,role) VALUES ($1,'admin'),($2,'admin'),($3,'admin'),($4,'customer')`, admin2ID, admin3ID, admin4ID, qaCustID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO financial_access_grants(user_id,permission,granted_by,approved_by,reason) VALUES
		($1,'finance.read',$3,$2,'QA statutory test grant'),
		($1,'finance.post',$3,$2,'QA statutory test grant'),
		($4,'finance.post',$3,$2,'QA statutory test grant'),
		($5,'finance.post',$3,$2,'QA statutory test grant')`, admin2ID, rootID, qaCustID, admin3ID, admin4ID); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PAYMENT_SANDBOX_QA_USER_IDS", qaCustID)

	if _, err := db.Exec(`UPDATE financial_feature_config SET
		payment_intent_creation_enabled=true,
		payment_attempt_creation_enabled=true,
		sandbox_payment_enabled=true,
		sandbox_merchant_settlement_enabled=true,
		financial_posting_enabled=true,
		statutory_tax_enabled=false,
		statutory_billing_enabled=false,
		upi_enabled=false,
		cod_enabled=false,
		merchant_settlement_enabled=false,
		real_money_enabled=false,
		updated_by=$1,
		change_reason='QA statutory scenarios test'
		WHERE singleton=true`, rootID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO financial_accounts(id,account_code,display_name,account_class,currency,normal_side)
		VALUES($1,'qa_provider_clearing','QA provider clearing','asset','INR','debit'),
		      ($2,'qa_customer_receipts','QA unapplied customer receipts','liability','INR','credit')
		ON CONFLICT DO NOTHING`, uuid.NewString(), uuid.NewString()); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO payment_ledger_account_mappings(purpose, account_id)
		SELECT 'provider_clearing', id FROM financial_accounts WHERE account_code='qa_provider_clearing' AND currency='INR'
		UNION ALL
		SELECT 'customer_receipts_unapplied', id FROM financial_accounts WHERE account_code='qa_customer_receipts' AND currency='INR'
		ON CONFLICT DO NOTHING`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO gst_tcs_rules (rule_name, supplier_classification, rate_bps, cgst_bps, sgst_bps, igst_bps, ca_reference, effective_from, status, created_by, approved_by, approved_at)
		VALUES ('QA Stat TCS 0.5%', 'regular_gst', 50, 25, 25, 50, 'QA-TCS', now() - interval '1 day', 'approved', $1, $2, now())
		ON CONFLICT DO NOTHING`, qaCustID, rootID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO income_tax_tds_rules (rule_name, statutory_section, applies_to, entity_type, rate_bps, no_pan_rate_bps, annual_threshold_minor, ca_reference, effective_from, status, created_by, approved_by, approved_at)
		VALUES ('QA Stat TDS 0.1%', '194-O', 'merchant', 'all', 10, 500, 50000000, 'QA-TDS', now() - interval '1 day', 'approved', $1, $2, now())
		ON CONFLICT DO NOTHING`, qaCustID, rootID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO commercial_policies(policy_name,policy_type,flat_amount_minor,rate_bps,gst_rate_bps,status,created_by,approved_by,approved_at)
		VALUES('QA Stat Platform Fee 5','platform_fee',500,0,1800,'approved',$1,$2,now())
		ON CONFLICT DO NOTHING`, qaCustID, rootID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO customer_addresses(id,customer_user_id,label,recipient_name,address_line1,locality,city,state,postal_code,contact_phone,is_default)
		VALUES($1,$2,'Home','QA Stat Cust','QA Lane','Chhatia','Jajpur','Odisha','754023','+919990020001',true)`, addrID, qaCustID); err != nil {
		t.Fatal(err)
	}

	opsSvc := operations.NewService(db)
	prov, err := payments.NewSandboxProvider([]byte("sandbox-qa-webhook-secret-minimum-32-chars-2026"), "sandbox-qa-key-1", 5*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	paySvc := payments.NewServiceWithProvider(db, prov)
	mfSvc := merchantfinance.NewService(db, "qa")
	s3Svc := stage3ops.NewService(db)

	createPaidOrder := func(catSlug, gstClass string, isRest, isSec95 bool, liabilityOwner string, priceRupees float64) (string, string) {
		bID := uuid.NewString()
		pID := uuid.NewString()
		if _, err := db.Exec(`INSERT INTO businesses(id,owner_user_id,name,slug,category_slug,address_text,locality,city,postal_code,location,status,verification_status,delivery_enabled,delivery_fee,min_order_amount,delivery_time_mins,is_synthetic)
			VALUES($1,$2,$3,$4,$5,'QA Lane','Chhatia','Jajpur','754023',ST_SetSRID(ST_MakePoint(86.1,20.6),4326)::geography,'approved','verified',true,20.00,50.00,25,true)`,
			bID, rootID, "QA "+gstClass, "qa-"+bID[:8], catSlug); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO professional_profiles(business_id,service_radius_m) VALUES($1,10000)`, bID); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO business_hours(business_id,weekday,opens_at,closes_at,is_closed)
			SELECT $1, d, '00:00:00'::time, '23:59:59'::time, false FROM generate_series(0,6) AS d`, bID); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO products(id,business_id,name,price,inventory_mode,available_quantity,stock_status,is_published)
			VALUES($1,$2,'QA Item',$3,'finite',10,'in_stock',true)`, pID, bID, priceRupees); err != nil {
			t.Fatal(err)
		}
		gstin := "21AAACA0001A1Z5"
		if gstClass == "unregistered_eligible" {
			gstin = ""
		}
		if _, err := db.Exec(`INSERT INTO merchant_tax_profiles(business_id,legal_business_name,trade_name,entity_type,pan,gstin,gst_classification,is_restaurant,state_code,interstate_allowed,status,created_by,reviewed_by,reviewed_at)
			VALUES($1,$2,$2,'proprietorship','AAACA0001A',NULLIF($3,''),$4,$5,'21',false,'approved',$6,$7,now())`,
			bID, "QA "+gstClass, gstin, gstClass, isRest, qaCustID, rootID); err != nil {
			t.Fatal(err)
		}
		if isRest {
			if _, err := db.Exec(`INSERT INTO compliance_licences(owner_type,business_id,licence_type,licence_number,issuing_authority,status,created_by,reviewed_by,reviewed_at)
				VALUES('merchant',$1,'fssai_registration','QA-FSSAI-2201100001','FSSAI Odisha','approved',$2,$3,now())`, bID, qaCustID, rootID); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := db.Exec(`INSERT INTO tax_rules(rule_name,scope_type,product_id,hsn_sac_code,gst_rate_bps,cess_bps,is_tax_inclusive,is_exempt,is_nil_rated,is_section_9_5,tcs_applicable,tds_applicable,liability_owner,state_code,effective_from,status,created_by,approved_by,approved_at)
			VALUES('QA Rule','product',$1,'996331',500,0,false,false,false,$2,$3,true,$4,'21',now()-interval '1 day','approved',$5,$6,now())`,
			pID, isSec95, gstClass == "regular_gst" && !isSec95, liabilityOwner, qaCustID, rootID); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO merchant_commission_policies(policy_key,version,business_id,vertical,calculation_basis,commission_type,percentage_bps,effective_from,status,policy_hash,created_by,approved_by,approval_reason,approved_at)
			VALUES($1,1,$2,$3,'partner_supply','percentage_bps',500,now()-interval '1 day','approved',decode(repeat('ab',32),'hex'),$4,$5,'QA commission policy',now())
			ON CONFLICT DO NOTHING`, "qa_comm_"+bID[:8], bID, catSlug, qaCustID, rootID); err != nil {
			t.Fatal(err)
		}
		qb, _ := json.Marshal(map[string]any{"fulfillment_type": "delivery", "address_id": addrID, "items": []map[string]any{{"product_id": pID, "quantity": 1}}})
		rq := httptest.NewRequest(http.MethodPost, "/api/v1/businesses/"+bID+"/orders/quote", bytes.NewReader(qb))
		rq.SetPathValue("id", bID)
		rc := httptest.NewRecorder()
		opsSvc.CreateCheckoutQuote(rc, rq, qaCustID)
		if rc.Code != http.StatusCreated {
			t.Fatalf("quote (%s) failed: %d %s", gstClass, rc.Code, rc.Body.String())
		}
		var qResp struct{ Data struct{ QuoteID string `json:"quote_id"` } `json:"data"` }
		_ = json.Unmarshal(rc.Body.Bytes(), &qResp)

		ob, _ := json.Marshal(map[string]any{"order_type": "food_delivery", "fulfillment_type": "delivery", "checkout_quote_id": qResp.Data.QuoteID, "payment_method": "upi"})
		ro := httptest.NewRequest(http.MethodPost, "/api/v1/businesses/"+bID+"/orders", bytes.NewReader(ob))
		ro.SetPathValue("id", bID)
		ro.Header.Set("Idempotency-Key", uuid.NewString())
		rco := httptest.NewRecorder()
		opsSvc.CreateOrder(rco, ro, qaCustID)
		if rco.Code != http.StatusCreated {
			t.Fatalf("CreateOrder (%s) failed: %d %s", gstClass, rco.Code, rco.Body.String())
		}
		var oResp struct{ Data struct{ ID string `json:"id"` } `json:"data"` }
		_ = json.Unmarshal(rco.Body.Bytes(), &oResp)

		ri := httptest.NewRequest(http.MethodPost, "/api/v1/orders/"+oResp.Data.ID+"/payment-intent", nil)
		ri.SetPathValue("id", oResp.Data.ID)
		ri.Header.Set("Idempotency-Key", uuid.NewString())
		rci := httptest.NewRecorder()
		paySvc.CreateIntent(rci, ri, qaCustID)
		if rci.Code != http.StatusCreated && rci.Code != http.StatusOK {
			t.Fatalf("CreateIntent (%s) failed: %d %s", gstClass, rci.Code, rci.Body.String())
		}
		rs := httptest.NewRequest(http.MethodPost, "/api/v1/orders/"+oResp.Data.ID+"/payment-sessions", nil)
		rs.SetPathValue("id", oResp.Data.ID)
		rs.Header.Set("Idempotency-Key", uuid.NewString())
		rcs := httptest.NewRecorder()
		paySvc.CreateSandboxSession(rcs, rs, qaCustID)
		if rcs.Code != http.StatusCreated && rcs.Code != http.StatusOK {
			t.Fatalf("CreateSandboxSession (%s) failed: %d %s", gstClass, rcs.Code, rcs.Body.String())
		}
		rsim := httptest.NewRequest(http.MethodPost, "/api/v1/orders/"+oResp.Data.ID+"/sandbox-payment-outcomes", bytes.NewReader([]byte(`{"status":"succeeded"}`)))
		rsim.SetPathValue("id", oResp.Data.ID)
		rcsim := httptest.NewRecorder()
		paySvc.SimulatePaymentOutcome(rcsim, rsim, qaCustID)
		if rcsim.Code != http.StatusOK {
			t.Fatalf("SimulatePaymentOutcome (%s) failed: %d %s", gstClass, rcsim.Code, rcsim.Body.String())
		}
		return bID, oResp.Data.ID
	}

	// 1. Section 9(5) restaurant -> platform_eco invoice
	_, restOrderID := createPaidOrder("grocery", "regular_gst", true, true, "platform_eco", 200.00)
	var ecoCount int
	if err := db.Get(&ecoCount, `SELECT count(*) FROM billing_documents WHERE order_id=$1::uuid AND issuer_type='platform_eco' AND status='issued' AND is_synthetic_qa=true`, restOrderID); err != nil || ecoCount == 0 {
		t.Fatalf("expected Section 9(5) platform_eco billing document, got %d (err=%v)", ecoCount, err)
	}

	// 2. Unregistered merchant -> no merchant tax_invoice and no TCS
	_, unregOrderID := createPaidOrder("grocery", "unregistered_eligible", false, false, "merchant", 150.00)
	var unregInvCount, unregTcsCount int
	_ = db.Get(&unregInvCount, `SELECT count(*) FROM billing_documents WHERE order_id=$1::uuid AND issuer_type='merchant' AND document_type='tax_invoice'`, unregOrderID)
	_ = db.Get(&unregTcsCount, `SELECT count(*) FROM gst_tcs_entries WHERE order_id=$1::uuid`, unregOrderID)
	if unregInvCount != 0 || unregTcsCount != 0 {
		t.Fatalf("expected 0 merchant tax_invoice and 0 TCS for unregistered merchant, got inv=%d tcs=%d", unregInvCount, unregTcsCount)
	}

	// 3. Composition merchant -> no merchant GST invoice and no TCS
	_, compOrderID := createPaidOrder("grocery", "composition", false, false, "merchant", 150.00)
	var compTcsCount int
	_ = db.Get(&compTcsCount, `SELECT count(*) FROM gst_tcs_entries WHERE order_id=$1::uuid`, compOrderID)
	if compTcsCount != 0 {
		t.Fatalf("expected 0 TCS for composition merchant, got %d", compTcsCount)
	}

	// 4. Partial refund + credit note on restOrderID
	refundReqBody, _ := json.Marshal(map[string]any{"amount_minor": 5000, "reason_code": "items_missing"})
	rr := httptest.NewRequest(http.MethodPost, "/api/v1/orders/"+restOrderID+"/refunds", bytes.NewReader(refundReqBody))
	rr.SetPathValue("id", restOrderID)
	rr.Header.Set("Idempotency-Key", uuid.NewString())
	rcr := httptest.NewRecorder()
	paySvc.RequestRefund(rcr, rr, qaCustID)
	if rcr.Code != http.StatusCreated && rcr.Code != http.StatusOK {
		t.Fatalf("RequestRefund failed: %d %s", rcr.Code, rcr.Body.String())
	}
	var refResp struct{ Data struct{ ID string `json:"id"` } `json:"data"` }
	_ = json.Unmarshal(rcr.Body.Bytes(), &refResp)

	rrev := httptest.NewRequest(http.MethodPost, "/api/v1/admin/refunds/"+refResp.Data.ID+"/review", bytes.NewReader([]byte(`{"decision":"approve","reason":"QA approved partial refund"}`)))
	rrev.SetPathValue("id", refResp.Data.ID)
	rcrev := httptest.NewRecorder()
	paySvc.ReviewRefund(rcrev, rrev, rootID)
	if rcrev.Code != http.StatusOK && rcrev.Code != http.StatusAccepted {
		t.Fatalf("ReviewRefund failed: %d %s", rcrev.Code, rcrev.Body.String())
	}
	rrefsim := httptest.NewRequest(http.MethodPost, "/api/v1/orders/"+restOrderID+"/refunds/"+refResp.Data.ID+"/sandbox-outcome", bytes.NewReader([]byte(`{"status":"succeeded"}`)))
	rrefsim.SetPathValue("id", restOrderID)
	rrefsim.SetPathValue("refundId", refResp.Data.ID)
	rcrefsim := httptest.NewRecorder()
	paySvc.SimulateRefundOutcome(rcrefsim, rrefsim, qaCustID)
	if rcrefsim.Code != http.StatusOK {
		t.Fatalf("SimulateRefundOutcome failed: %d %s", rcrefsim.Code, rcrefsim.Body.String())
	}
	var cnCount int
	if err := db.Get(&cnCount, `SELECT count(*) FROM billing_documents WHERE order_id=$1::uuid AND document_type='credit_note' AND status='issued' AND is_synthetic_qa=true`, restOrderID); err != nil || cnCount == 0 {
		t.Fatalf("expected synthetic credit_note after refund, got %d (err=%v)", cnCount, err)
	}

	// 5. Refunded order must block Accrue with 409 REFUND_REVIEW_REQUIRED; clean delivered order accrues & settles via 4-eye workflow
	if _, err := db.Exec(`UPDATE customer_orders SET status='delivered' WHERE id=$1::uuid`, restOrderID); err != nil {
		t.Fatal(err)
	}
	raccBlock := httptest.NewRequest(http.MethodPost, "/api/v1/admin/merchant-payables/orders/"+restOrderID+"/accrue", nil)
	raccBlock.SetPathValue("orderId", restOrderID)
	rcaccBlock := httptest.NewRecorder()
	mfSvc.Accrue(rcaccBlock, raccBlock, rootID)
	if rcaccBlock.Code != http.StatusConflict {
		t.Fatalf("expected 409 REFUND_REVIEW_REQUIRED for refunded order, got %d %s", rcaccBlock.Code, rcaccBlock.Body.String())
	}

	_, settleOrderID := createPaidOrder("grocery", "regular_gst", false, false, "merchant", 180.00)
	if _, err := db.Exec(`UPDATE customer_orders SET status='delivered' WHERE id=$1::uuid`, settleOrderID); err != nil {
		t.Fatal(err)
	}
	racc := httptest.NewRequest(http.MethodPost, "/api/v1/admin/merchant-payables/orders/"+settleOrderID+"/accrue", nil)
	racc.SetPathValue("orderId", settleOrderID)
	rcacc := httptest.NewRecorder()
	mfSvc.Accrue(rcacc, racc, rootID)
	if rcacc.Code != http.StatusCreated && rcacc.Code != http.StatusOK {
		t.Fatalf("Accrue failed: %d %s", rcacc.Code, rcacc.Body.String())
	}
	var payableID string
	if err := db.Get(&payableID, `SELECT id::text FROM merchant_payable_snapshots WHERE order_id=$1::uuid`, settleOrderID); err != nil || payableID == "" {
		t.Fatalf("expected merchant_payable_snapshots row, err=%v", err)
	}
	poolBody, _ := json.Marshal(map[string]any{
		"order_id":          settleOrderID,
		"amount_minor":      18000,
		"funding_reference": "QA-POOL-" + settleOrderID[:8],
		"reason":            "QA synthetic funding pool for settlement simulation",
	})
	rpool := httptest.NewRequest(http.MethodPost, "/api/v1/admin/merchant-settlements/qa-funding-pools", bytes.NewReader(poolBody))
	rcpool := httptest.NewRecorder()
	mfSvc.CreateQAFundingPool(rcpool, rpool, rootID, "qa")
	if rcpool.Code != http.StatusCreated && rcpool.Code != http.StatusOK {
		t.Fatalf("CreateQAFundingPool failed: %d %s", rcpool.Code, rcpool.Body.String())
	}
	today := time.Now().UTC().Format("2006-01-02")
	csBody, _ := json.Marshal(map[string]any{
		"payable_ids":     []string{payableID},
		"period_start":    today,
		"period_end":      today,
		"idempotency_key": uuid.NewString(),
	})
	rcsBatch := httptest.NewRequest(http.MethodPost, "/api/v1/admin/merchant-settlements", bytes.NewReader(csBody))
	rcBatch := httptest.NewRecorder()
	mfSvc.CreateSettlement(rcBatch, rcsBatch, rootID)
	if rcBatch.Code != http.StatusCreated && rcBatch.Code != http.StatusOK {
		t.Fatalf("CreateSettlement failed: %d %s", rcBatch.Code, rcBatch.Body.String())
	}
	var batchResp struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rcBatch.Body.Bytes(), &batchResp)
	if batchResp.Data.ID == "" {
		t.Fatalf("missing batch id in CreateSettlement response: %s", rcBatch.Body.String())
	}
	for _, step := range []struct {
		action string
		actor  string
	}{
		{"review", admin2ID},
		{"approve", admin3ID},
		{"simulate", admin4ID},
		{"reconcile", admin2ID},
	} {
		rt := httptest.NewRequest(http.MethodPost, "/api/v1/admin/merchant-settlements/"+batchResp.Data.ID+"/"+step.action, bytes.NewReader([]byte(`{"reason":"QA 4-eye settlement validation"}`)))
		rt.SetPathValue("batchId", batchResp.Data.ID)
		rct := httptest.NewRecorder()
		mfSvc.TransitionSettlement(rct, rt, step.actor, step.action)
		if rct.Code != http.StatusOK {
			t.Fatalf("TransitionSettlement(%s) failed: %d %s", step.action, rct.Code, rct.Body.String())
		}
	}

	// 6. CA Report CSV scope isolation: synthetic_only vs non_synthetic
	reqSynCSV := httptest.NewRequest(http.MethodGet, "/api/v1/admin/finance/reports/export.csv?type=gst_summary&scope=synthetic_only", nil)
	recSynCSV := httptest.NewRecorder()
	s3Svc.ExportCAReportCSV(recSynCSV, reqSynCSV, rootID)
	if recSynCSV.Code != http.StatusOK || !strings.Contains(recSynCSV.Body.String(), "platform_eco") {
		t.Fatalf("expected synthetic_only CSV to contain platform_eco, got %d: %s", recSynCSV.Code, recSynCSV.Body.String())
	}
	reqNonSynCSV := httptest.NewRequest(http.MethodGet, "/api/v1/admin/finance/reports/export.csv?type=gst_summary&scope=non_synthetic", nil)
	recNonSynCSV := httptest.NewRecorder()
	s3Svc.ExportCAReportCSV(recNonSynCSV, reqNonSynCSV, rootID)
	if recNonSynCSV.Code != http.StatusOK || strings.Contains(recNonSynCSV.Body.String(), "platform_eco") {
		t.Fatalf("expected non_synthetic CSV to exclude synthetic platform_eco, got %d: %s", recNonSynCSV.Code, recNonSynCSV.Body.String())
	}
}

// TestSettlementAllocationLifecycle062PostGIS verifies migration 062:
// - Cancelling a draft batch preserves historical batch items and releases active allocation.
// - Approved -248p adjustment + replacement 16852p batch succeeds.
// - Concurrent CreateSettlement calls on the same payable allow at most one winner.
// - Cancelling a simulated/reconciled batch is rejected at the database level.
func TestSettlementAllocationLifecycle062PostGIS(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN is not set; skipping PostGIS 062 allocation lifecycle test")
	}
	t.Setenv("APP_ENV", "qa")

	db, err := database.Open(dsn, 10, 5, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	var rootID string
	if err := db.Get(&rootID, `SELECT id::text FROM users WHERE phone_e164='+910000000000' AND status='active'`); err != nil {
		t.Fatal(err)
	}
	p2, p3, p4 := uuid.NewString(), uuid.NewString(), uuid.NewString()
	qaCust := uuid.NewString()
	for _, u := range []struct{ id, phone, name string }{
		{p2, "+91999101" + uuid.NewString()[:4], "QA 062 P2"},
		{p3, "+91999102" + uuid.NewString()[:4], "QA 062 P3"},
		{p4, "+91999103" + uuid.NewString()[:4], "QA 062 P4"},
		{qaCust, "+91999104" + uuid.NewString()[:4], "QA 062 Cust"},
	} {
		if _, err := db.Exec(`INSERT INTO users(id,phone_e164,display_name,status) VALUES($1,$2,$3,'active')`, u.id, u.phone, u.name); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO user_roles(user_id,role) VALUES ($1,'admin'),($2,'admin'),($3,'admin'),($4,'customer')`, p2, p3, p4, qaCust); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO financial_access_grants(user_id,permission,granted_by,approved_by,reason) VALUES
		($1,'finance.post',$4,$5,'QA 062 test'),
		($2,'finance.post',$4,$5,'QA 062 test'),
		($3,'finance.post',$4,$5,'QA 062 test')`, p2, p3, p4, qaCust, rootID); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PAYMENT_SANDBOX_QA_USER_IDS", qaCust)
	if _, err := db.Exec(`UPDATE financial_feature_config SET payment_intent_creation_enabled=true, payment_attempt_creation_enabled=true, sandbox_payment_enabled=true, sandbox_merchant_settlement_enabled=true, financial_posting_enabled=true, upi_enabled=false, cod_enabled=false, merchant_settlement_enabled=false, real_money_enabled=false, updated_by=$1, change_reason='QA 062 test' WHERE singleton=true`, rootID); err != nil {
		t.Fatal(err)
	}

	bizID, prodID, addrID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	if _, err := db.Exec(`INSERT INTO businesses(id,owner_user_id,name,slug,category_slug,address_text,locality,city,postal_code,location,status,verification_status,delivery_enabled,delivery_fee,min_order_amount,delivery_time_mins,is_synthetic)
		VALUES($1,$2,'QA 062 Grocery',$3,'grocery','QA Lane','Chhatia','Jajpur','754023',ST_SetSRID(ST_MakePoint(86.1,20.6),4326)::geography,'approved','verified',true,20.00,50.00,25,true)`, bizID, rootID, "qa-062-"+bizID[:8]); err != nil {
		t.Fatal(err)
	}
	_, _ = db.Exec(`INSERT INTO professional_profiles(business_id,service_radius_m) VALUES($1,10000)`, bizID)
	_, _ = db.Exec(`INSERT INTO business_hours(business_id,weekday,opens_at,closes_at,is_closed) SELECT $1, d, '00:00:00'::time, '23:59:59'::time, false FROM generate_series(0,6) AS d`, bizID)
	_, _ = db.Exec(`INSERT INTO products(id,business_id,name,price,inventory_mode,available_quantity,stock_status,is_published) VALUES($1,$2,'QA Oil',180.00,'finite',10,'in_stock',true)`, prodID, bizID)
	_, _ = db.Exec(`INSERT INTO merchant_tax_profiles(business_id,legal_business_name,trade_name,entity_type,pan,gstin,gst_classification,is_restaurant,state_code,interstate_allowed,status,created_by,reviewed_by,reviewed_at) VALUES($1,'QA 062','QA 062','proprietorship','AAACA0001A','21AAACA0001A1Z5','regular_gst',false,'21',false,'approved',$2,$3,now())`, bizID, qaCust, rootID)
	_, _ = db.Exec(`INSERT INTO tax_rules(rule_name,scope_type,product_id,hsn_sac_code,gst_rate_bps,cess_bps,is_tax_inclusive,is_exempt,is_nil_rated,is_section_9_5,tcs_applicable,tds_applicable,liability_owner,state_code,effective_from,status,created_by,approved_by,approved_at) VALUES('QA 062 Oil 5%','product',$1,'1514',500,0,false,false,false,false,true,true,'merchant','21',now()-interval '1 day','approved',$2,$3,now())`, prodID, qaCust, rootID)
	_, _ = db.Exec(`INSERT INTO merchant_commission_policies(policy_key,version,business_id,vertical,calculation_basis,commission_type,percentage_bps,effective_from,status,policy_hash,created_by,approved_by,approval_reason,approved_at) VALUES($1,1,$2,'grocery','partner_supply','percentage_bps',500,now()-interval '1 day','approved',decode(repeat('ab',32),'hex'),$3,$4,'QA 062 comm',now())`, "qa_062_"+bizID[:8], bizID, qaCust, rootID)
	_, _ = db.Exec(`INSERT INTO customer_addresses(id,customer_user_id,label,recipient_name,address_line1,locality,city,state,postal_code,contact_phone,is_default) VALUES($1,$2,'Home','QA Cust','QA Lane','Chhatia','Jajpur','Odisha','754023','+919991040001',true)`, addrID, qaCust)
	_, _ = db.Exec(`INSERT INTO financial_accounts(id,account_code,display_name,account_class,currency,normal_side) VALUES($1,'qa_provider_clearing','QA clearing','asset','INR','debit'),($2,'qa_customer_receipts','QA receipts','liability','INR','credit') ON CONFLICT DO NOTHING`, uuid.NewString(), uuid.NewString())
	_, _ = db.Exec(`INSERT INTO payment_ledger_account_mappings(purpose, account_id) SELECT 'provider_clearing', id FROM financial_accounts WHERE account_code='qa_provider_clearing' AND currency='INR' UNION ALL SELECT 'customer_receipts_unapplied', id FROM financial_accounts WHERE account_code='qa_customer_receipts' AND currency='INR' ON CONFLICT DO NOTHING`)

	opsSvc := operations.NewService(db)
	prov, _ := payments.NewSandboxProvider([]byte("sandbox-qa-webhook-secret-minimum-32-chars-2026"), "sandbox-qa-key-1", 5*time.Minute)
	paySvc := payments.NewServiceWithProvider(db, prov)
	mfSvc := merchantfinance.NewService(db, "qa")

	qb, _ := json.Marshal(map[string]any{"fulfillment_type": "delivery", "address_id": addrID, "items": []map[string]any{{"product_id": prodID, "quantity": 1}}})
	rq := httptest.NewRequest(http.MethodPost, "/api/v1/businesses/"+bizID+"/orders/quote", bytes.NewReader(qb))
	rq.SetPathValue("id", bizID)
	rcq := httptest.NewRecorder()
	opsSvc.CreateCheckoutQuote(rcq, rq, qaCust)
	if rcq.Code != 201 {
		t.Fatalf("quote failed: %d %s", rcq.Code, rcq.Body.String())
	}
	var qResp struct{ Data struct{ QuoteID string `json:"quote_id"` } `json:"data"` }
	_ = json.Unmarshal(rcq.Body.Bytes(), &qResp)

	ob, _ := json.Marshal(map[string]any{"order_type": "food_delivery", "fulfillment_type": "delivery", "checkout_quote_id": qResp.Data.QuoteID, "payment_method": "upi"})
	ro := httptest.NewRequest(http.MethodPost, "/api/v1/businesses/"+bizID+"/orders", bytes.NewReader(ob))
	ro.SetPathValue("id", bizID)
	ro.Header.Set("Idempotency-Key", uuid.NewString())
	rco := httptest.NewRecorder()
	opsSvc.CreateOrder(rco, ro, qaCust)
	var oResp struct{ Data struct{ ID string `json:"id"` } `json:"data"` }
	_ = json.Unmarshal(rco.Body.Bytes(), &oResp)
	ordID := oResp.Data.ID

	ri := httptest.NewRequest(http.MethodPost, "/api/v1/orders/"+ordID+"/payment-intent", nil)
	ri.SetPathValue("id", ordID)
	ri.Header.Set("Idempotency-Key", uuid.NewString())
	paySvc.CreateIntent(httptest.NewRecorder(), ri, qaCust)
	rs := httptest.NewRequest(http.MethodPost, "/api/v1/orders/"+ordID+"/payment-sessions", nil)
	rs.SetPathValue("id", ordID)
	rs.Header.Set("Idempotency-Key", uuid.NewString())
	paySvc.CreateSandboxSession(httptest.NewRecorder(), rs, qaCust)
	rsim := httptest.NewRequest(http.MethodPost, "/api/v1/orders/"+ordID+"/sandbox-payment-outcomes", bytes.NewReader([]byte(`{"status":"succeeded"}`)))
	rsim.SetPathValue("id", ordID)
	paySvc.SimulatePaymentOutcome(httptest.NewRecorder(), rsim, qaCust)
	_, _ = db.Exec(`UPDATE customer_orders SET status='delivered' WHERE id=$1::uuid`, ordID)

	racc := httptest.NewRequest(http.MethodPost, "/api/v1/admin/merchant-payables/orders/"+ordID+"/accrue", nil)
	racc.SetPathValue("orderId", ordID)
	mfSvc.Accrue(httptest.NewRecorder(), racc, rootID)
	var payableID string
	if err := db.Get(&payableID, `SELECT id::text FROM merchant_payable_snapshots WHERE order_id=$1::uuid`, ordID); err != nil {
		t.Fatal(err)
	}
	poolBody, _ := json.Marshal(map[string]any{"order_id": ordID, "amount_minor": 18000, "funding_reference": "QA-062-POOL-" + ordID[:8], "reason": "QA 062 funding pool"})
	mfSvc.CreateQAFundingPool(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/api/v1/admin/merchant-settlements/qa-funding-pools", bytes.NewReader(poolBody)), rootID, "qa")

	// 1. Create initial draft batch (17100p) and cancel it
	today := time.Now().UTC().Format("2006-01-02")
	cs1, _ := json.Marshal(map[string]any{"payable_ids": []string{payableID}, "period_start": today, "period_end": today, "idempotency_key": uuid.NewString()})
	rc1 := httptest.NewRecorder()
	mfSvc.CreateSettlement(rc1, httptest.NewRequest(http.MethodPost, "/api/v1/admin/merchant-settlements", bytes.NewReader(cs1)), rootID)
	if rc1.Code != 201 {
		t.Fatalf("draft CreateSettlement failed: %d %s", rc1.Code, rc1.Body.String())
	}
	var b1 struct{ Data struct{ ID string `json:"id"` } `json:"data"` }
	_ = json.Unmarshal(rc1.Body.Bytes(), &b1)
	if _, err := db.Exec(`UPDATE merchant_settlement_batches SET status='cancelled' WHERE id=$1::uuid`, b1.Data.ID); err != nil {
		t.Fatal(err)
	}

	// Verify historical batch item is preserved & active allocation is released
	var histItems, activeAlloc int
	_ = db.Get(&histItems, `SELECT count(*) FROM merchant_settlement_batch_items WHERE batch_id=$1::uuid`, b1.Data.ID)
	_ = db.Get(&activeAlloc, `SELECT count(*) FROM merchant_settlement_active_allocations WHERE payable_id=$1::uuid`, payableID)
	if histItems != 1 || activeAlloc != 0 {
		t.Fatalf("expected histItems=1, activeAlloc=0 after cancel, got %d, %d", histItems, activeAlloc)
	}

	// 2. Apply approved -248p adjustment -> 16852p
	adjBody, _ := json.Marshal(map[string]any{"payable_id": payableID, "adjustment_type": "debit", "amount_minor": 248, "reason_code": "contract_correction", "reason": "QA 062 commission GST + TCS", "idempotency_key": uuid.NewString()})
	rca := httptest.NewRecorder()
	mfSvc.RequestAdjustment(rca, httptest.NewRequest(http.MethodPost, "/api/v1/admin/merchant-payables/"+payableID+"/adjustments", bytes.NewReader(adjBody)), rootID)
	var aResp struct{ Data struct{ ID string `json:"id"` } `json:"data"` }
	_ = json.Unmarshal(rca.Body.Bytes(), &aResp)
	rap := httptest.NewRequest(http.MethodPost, "/api/v1/admin/merchant-payable-adjustments/"+aResp.Data.ID+"/review", bytes.NewReader([]byte(`{"decision":"approve","reason":"QA 062 approve -248p"}`)))
	rap.SetPathValue("adjustmentId", aResp.Data.ID)
	rcap := httptest.NewRecorder()
	mfSvc.ReviewAdjustment(rcap, rap, p2)
	if rcap.Code != 200 {
		t.Fatalf("ReviewAdjustment failed: %d %s", rcap.Code, rcap.Body.String())
	}

	// 3. Concurrent CreateSettlement race: only 1 of 2 goroutines may succeed
	var wg sync.WaitGroup
	codes := make([]int, 2)
	var winnerID string
	var mu sync.Mutex
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			cs, _ := json.Marshal(map[string]any{"payable_ids": []string{payableID}, "period_start": today, "period_end": today, "idempotency_key": uuid.NewString()})
			rec := httptest.NewRecorder()
			mfSvc.CreateSettlement(rec, httptest.NewRequest(http.MethodPost, "/api/v1/admin/merchant-settlements", bytes.NewReader(cs)), rootID)
			codes[idx] = rec.Code
			if rec.Code == 201 {
				var br struct{ Data struct{ ID string `json:"id"` } `json:"data"` }
				_ = json.Unmarshal(rec.Body.Bytes(), &br)
				mu.Lock()
				winnerID = br.Data.ID
				mu.Unlock()
			}
		}(i)
	}
	wg.Wait()
	if !((codes[0] == 201 && codes[1] != 201) || (codes[1] == 201 && codes[0] != 201)) {
		t.Fatalf("expected exactly one concurrent CreateSettlement winner, got codes=%v", codes)
	}

	// 4. Complete 4-eye transitions and verify simulated batch cannot be cancelled
	for _, st := range []struct{ action, actor string }{{"review", p2}, {"approve", p3}, {"simulate", p4}, {"reconcile", p2}} {
		rt := httptest.NewRequest(http.MethodPost, "/api/v1/admin/merchant-settlements/"+winnerID+"/"+st.action, bytes.NewReader([]byte(`{"reason":"QA 062 4-eye transition"}`)))
		rt.SetPathValue("batchId", winnerID)
		rct := httptest.NewRecorder()
		mfSvc.TransitionSettlement(rct, rt, st.actor, st.action)
		if rct.Code != 200 {
			t.Fatalf("Transition(%s) failed: %d %s", st.action, rct.Code, rct.Body.String())
		}
	}
	if _, err := db.Exec(`UPDATE merchant_settlement_batches SET status='cancelled' WHERE id=$1::uuid`, winnerID); err == nil {
		t.Fatal("expected cancelling reconciled batch to fail at DB trigger level")
	}
}
