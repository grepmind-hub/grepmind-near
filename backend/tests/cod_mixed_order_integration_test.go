package auth

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"grepmind-near/backend/internal/codcash"
	"grepmind-near/backend/internal/merchantfinance"
	"grepmind-near/backend/internal/operations"
	"grepmind-near/backend/internal/payments"
	"grepmind-near/backend/internal/payouts"
	"grepmind-near/backend/internal/stage3ops"
	"grepmind-near/backend/pkg/database"
)

// Phase 7A mixed-order COD acceptance.
//
// One courier collects three orders placed with three different merchants.
// The suggested fixture totals are 20500, 15000 and 9500 paise (45000 collected
// cash) settled through a consolidated 30000 paise remittance and a final
// 15000 paise remittance. The synthetic policy requires full order-level FIFO
// attribution before merchant funding can be reserved.

type mixedCODCase struct {
	name       string
	product    float64
	wantTotal  int64
	business   string
	productID  string
	order      string
	payable    string
	payableAmt int64
	batch      string
}

func TestMixedOrderCODLifecyclePostGIS(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN is not set; skipping mixed-order COD acceptance")
	}
	t.Setenv("APP_ENV", "qa")

	db, err := database.Open(dsn, 12, 6, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()

	var rootID string
	if err := db.Get(&rootID, `SELECT id::text FROM users WHERE phone_e164='+910000000000' AND status='active'`); err != nil {
		t.Fatal(err)
	}

	creator, reviewer, approver, simulator := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	customer := uuid.NewString()
	for _, u := range []struct{ id, phone, name string }{
		{creator, "+91991301" + uuid.NewString()[:4], "QA Mixed Creator"},
		{reviewer, "+91991302" + uuid.NewString()[:4], "QA Mixed Reviewer"},
		{approver, "+91991303" + uuid.NewString()[:4], "QA Mixed Approver"},
		{simulator, "+91991304" + uuid.NewString()[:4], "QA Mixed Simulator"},
		{customer, "+91991305" + uuid.NewString()[:4], "QA Mixed Customer"},
	} {
		if _, err := db.Exec(`INSERT INTO users(id,phone_e164,display_name,status) VALUES($1,$2,$3,'active')`, u.id, u.phone, u.name); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO user_roles(user_id,role) VALUES ($1,'admin'),($2,'admin'),($3,'admin'),($4,'admin'),($5,'customer')`,
		creator, reviewer, approver, simulator, customer); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO financial_access_grants(user_id,permission,granted_by,approved_by,reason) VALUES
		($1,'finance.post',$5,$6,'Mixed-order COD acceptance'),
		($2,'finance.post',$5,$6,'Mixed-order COD acceptance'),
		($3,'finance.post',$5,$6,'Mixed-order COD acceptance'),
		($4,'finance.post',$5,$6,'Mixed-order COD acceptance')`, creator, reviewer, approver, simulator, rootID, customer); err != nil {
		t.Fatal(err)
	}

	// Sandbox switches on, every live financial gate off.
	if _, err := db.Exec(`UPDATE financial_feature_config SET payment_intent_creation_enabled=true, payment_attempt_creation_enabled=true,
		sandbox_payment_enabled=true, sandbox_cod_enabled=true, sandbox_merchant_settlement_enabled=true, sandbox_rider_settlement_enabled=true,
		financial_posting_enabled=true, upi_enabled=false, cod_enabled=false, merchant_settlement_enabled=false, payout_enabled=false,
		real_money_enabled=false, statutory_tax_enabled=false, statutory_billing_enabled=false,
		updated_by=$1, change_reason='Mixed-order COD acceptance' WHERE singleton=true`, rootID); err != nil {
		t.Fatal(err)
	}
	for _, live := range []string{"upi_enabled", "cod_enabled", "merchant_settlement_enabled", "payout_enabled", "real_money_enabled", "statutory_tax_enabled", "statutory_billing_enabled"} {
		var on bool
		if err := db.Get(&on, `SELECT `+live+` FROM financial_feature_config WHERE singleton=true`); err != nil || on {
			t.Fatalf("live gate %s must stay disabled (on=%v): %v", live, on, err)
		}
	}

	// Statutory fixtures: below-threshold TDS keeps TDS at zero while exercising
	// the collection-linked withholding register; 50 bps TCS exercises TCS.
	if _, err := db.Exec(`INSERT INTO income_tax_tds_rules(rule_name,statutory_section,applies_to,entity_type,rate_bps,no_pan_rate_bps,annual_threshold_minor,status,created_by,approved_by,approved_at,effective_from)
		VALUES('QA mixed-order below-threshold TDS','393(1)_Table_8(v)','merchant','all',100,500,1000000,'approved',$1,$2,now(),now()-interval '1 day')`, customer, rootID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO gst_tcs_rules(rule_name,supplier_classification,rate_bps,status,created_by,approved_by,approved_at,effective_from)
		VALUES('QA mixed-order TCS','regular_gst',50,'approved',$1,$2,now(),now()-interval '1 day')`, customer, rootID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO financial_accounts(id,account_code,display_name,account_class,currency,normal_side) VALUES($1,'qa_provider_clearing','QA clearing','asset','INR','debit'),($2,'qa_customer_receipts','QA receipts','liability','INR','credit') ON CONFLICT DO NOTHING`, uuid.NewString(), uuid.NewString()); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO payment_ledger_account_mappings(purpose, account_id) SELECT 'provider_clearing', id FROM financial_accounts WHERE account_code='qa_provider_clearing' AND currency='INR' UNION ALL SELECT 'customer_receipts_unapplied', id FROM financial_accounts WHERE account_code='qa_customer_receipts' AND currency='INR' ON CONFLICT DO NOTHING`); err != nil {
		t.Fatal(err)
	}

	addrID := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO customer_addresses(id,customer_user_id,label,recipient_name,address_line1,locality,city,state,postal_code,contact_phone,is_default,delivery_locality_id)
		VALUES($1,$2,'Home','QA Mixed Cust','QA Lane','Chhatia','Jajpur','Odisha','754023','+919913050001',true,'02200000-0000-4000-8000-000000000201')`, addrID, customer); err != nil {
		t.Fatal(err)
	}

	cases := []mixedCODCase{
		{name: "order_a", product: 180.00, wantTotal: 20500},
		{name: "order_b", product: 125.00, wantTotal: 15000},
		{name: "order_c", product: 70.00, wantTotal: 9500},
	}
	for i := range cases {
		cases[i].business = uuid.NewString()
		cases[i].productID = uuid.NewString()
		pan := fmt.Sprintf("AAACA00%02dA", i+1)
		gstin := fmt.Sprintf("21AAACA00%02dA1Z5", i+1)
		slug := fmt.Sprintf("qa-mixed-%s-%s", cases[i].name, uuid.NewString()[:8])
		display := "QA Mixed " + strings.ToUpper(cases[i].name[:1]) + cases[i].name[1:]
		for _, fixture := range []struct {
			query string
			args  []any
		}{
			{`INSERT INTO businesses(id,owner_user_id,name,slug,category_slug,address_text,locality,city,postal_code,location,status,verification_status,delivery_enabled,delivery_fee,min_order_amount,delivery_time_mins,is_synthetic)
				VALUES($1,$2,$3,$4,'grocery','QA Mixed Lane','Chhatia','Jajpur','754023',ST_SetSRID(ST_MakePoint(86.1,20.6),4326)::geography,'approved','verified',true,20.00,50.00,25,true)`,
				[]any{cases[i].business, rootID, display, slug}},
			{`INSERT INTO professional_profiles(business_id,service_radius_m) VALUES($1,10000)`, []any{cases[i].business}},
			{`INSERT INTO business_hours(business_id,weekday,opens_at,closes_at,is_closed) SELECT $1, d, '00:00:00'::time, '23:59:59'::time, false FROM generate_series(0,6) AS d`, []any{cases[i].business}},
			{`INSERT INTO products(id,business_id,name,price,inventory_mode,available_quantity,stock_status,is_published) VALUES($1,$2,$3,$4,'finite',50,'in_stock',true)`,
				[]any{cases[i].productID, cases[i].business, "QA Mixed Item " + cases[i].name, cases[i].product}},
			{`INSERT INTO merchant_tax_profiles(business_id,legal_business_name,trade_name,entity_type,pan,gstin,gst_classification,is_restaurant,state_code,interstate_allowed,status,created_by,reviewed_by,reviewed_at)
				VALUES($1,$2,$2,'proprietorship',$3,$4,'regular_gst',false,'21',false,'approved',$5,$6,now())`,
				[]any{cases[i].business, display, pan, gstin, customer, rootID}},
			{`INSERT INTO tax_rules(rule_name,scope_type,product_id,hsn_sac_code,gst_rate_bps,cess_bps,is_tax_inclusive,is_exempt,is_nil_rated,is_section_9_5,tcs_applicable,tds_applicable,liability_owner,state_code,effective_from,status,created_by,approved_by,approved_at)
				VALUES($1,'product',$2,'1514',500,0,false,false,false,false,true,true,'merchant','21',now()-interval '1 day','approved',$3,$4,now())`,
				[]any{"QA mixed tax " + cases[i].name, cases[i].productID, customer, rootID}},
			{`INSERT INTO merchant_commission_policies(policy_key,version,business_id,vertical,calculation_basis,commission_type,percentage_bps,effective_from,status,policy_hash,created_by,approved_by,approval_reason,approved_at)
				VALUES($1,1,$2,'grocery','partner_supply','percentage_bps',500,now()-interval '1 day','approved',decode(repeat('ab',32),'hex'),$3,$4,'QA mixed commission',now())`,
				[]any{"qa_mixed_" + cases[i].name + "_" + uuid.NewString()[:8], cases[i].business, customer, rootID}},
			{`INSERT INTO commercial_policies(policy_name,policy_type,business_id,flat_amount_minor,rate_bps,gst_rate_bps,effective_from,status,created_by,approved_by,approved_at)
				VALUES ($1,'commission_merchant_override',$2,0,500,1800,now()-interval '1 day','approved',$3,$4,now()),
					   ($1||' platform fee','platform_fee',$2,500,0,0,now()-interval '1 day','approved',$3,$4,now())`,
				[]any{"QA mixed commission " + cases[i].name, cases[i].business, customer, rootID}},
		} {
			if _, err := db.Exec(fixture.query, fixture.args...); err != nil {
				t.Fatalf("%s fixture: %v", cases[i].name, err)
			}
		}
	}

	opsSvc := operations.NewService(db)
	paySvc := payments.NewServiceWithProvider(db, mustSandboxProvider(t))
	mfSvc := merchantfinance.NewService(db, "qa")
	cash := codcash.NewService(db, true)

	createCODOrder := func(c *mixedCODCase) {
		t.Helper()
		quoteBody, _ := json.Marshal(map[string]any{"fulfillment_type": "delivery", "address_id": addrID,
			"items": []map[string]any{{"product_id": c.productID, "quantity": 1}}})
		qrec := httptest.NewRecorder()
		qreq := httptest.NewRequest(http.MethodPost, "/api/v1/businesses/"+c.business+"/orders/quote", bytes.NewReader(quoteBody))
		qreq.SetPathValue("id", c.business)
		opsSvc.CreateCheckoutQuote(qrec, qreq, customer)
		if qrec.Code != http.StatusCreated {
			t.Fatalf("%s quote: %d %s", c.name, qrec.Code, qrec.Body.String())
		}
		var quote struct {
			Data struct {
				QuoteID         string `json:"quote_id"`
				GrandTotalMinor int64  `json:"grand_total_minor"`
			} `json:"data"`
		}
		_ = json.Unmarshal(qrec.Body.Bytes(), &quote)
		if quote.Data.GrandTotalMinor != c.wantTotal {
			t.Fatalf("%s quote grand=%d want %d", c.name, quote.Data.GrandTotalMinor, c.wantTotal)
		}
		if _, err := db.Exec(`INSERT INTO qa_cod_accounting_policies(commercial_policy_id,approval_reference)
			SELECT c.commercial_commission_policy_id,'Mixed-order COD acceptance'
			FROM checkout_tax_snapshots s JOIN checkout_commercial_terms c ON c.checkout_tax_snapshot_id=s.id
			WHERE s.quote_id=$1 ON CONFLICT DO NOTHING`, quote.Data.QuoteID); err != nil {
			t.Fatalf("%s cod policy: %v", c.name, err)
		}
		orderBody, _ := json.Marshal(map[string]any{"order_type": "food_delivery", "fulfillment_type": "delivery",
			"checkout_quote_id": quote.Data.QuoteID, "payment_method": "cash_on_delivery"})
		orec := httptest.NewRecorder()
		oreq := httptest.NewRequest(http.MethodPost, "/api/v1/businesses/"+c.business+"/orders", bytes.NewReader(orderBody))
		oreq.SetPathValue("id", c.business)
		oreq.Header.Set("Idempotency-Key", uuid.NewString())
		opsSvc.CreateOrder(orec, oreq, customer)
		var created struct {
			Data struct {
				ID string `json:"id"`
			} `json:"data"`
		}
		_ = json.Unmarshal(orec.Body.Bytes(), &created)
		if orec.Code != http.StatusCreated || created.Data.ID == "" {
			t.Fatalf("%s order: %d %s", c.name, orec.Code, orec.Body.String())
		}
		c.order = created.Data.ID
		var obligation int64
		if err := db.Get(&obligation, `SELECT amount_minor FROM cod_obligations WHERE order_id=$1`, c.order); err != nil {
			t.Fatalf("%s obligation: %v", c.name, err)
		}
		if obligation != c.wantTotal {
			t.Fatalf("%s COD obligation=%d want %d", c.name, obligation, c.wantTotal)
		}
	}

	// Cancelled COD order fixture: operational obligation never collected.
	cancelCase := mixedCODCase{name: "order_cancelled", product: 90.00, wantTotal: 11500,
		business: uuid.NewString(), productID: uuid.NewString()}
	for _, fixture := range []struct {
		query string
		args  []any
	}{
		{`INSERT INTO businesses(id,owner_user_id,name,slug,category_slug,address_text,locality,city,postal_code,location,status,verification_status,delivery_enabled,delivery_fee,min_order_amount,delivery_time_mins,is_synthetic)
			VALUES($1,$2,'QA Mixed Cancel','qa-mixed-cancel','grocery','QA Mixed Lane','Chhatia','Jajpur','754023',ST_SetSRID(ST_MakePoint(86.1,20.6),4326)::geography,'approved','verified',true,20.00,10.00,25,true)`,
			[]any{cancelCase.business, rootID}},
		{`INSERT INTO professional_profiles(business_id,service_radius_m) VALUES($1,10000)`, []any{cancelCase.business}},
		{`INSERT INTO business_hours(business_id,weekday,opens_at,closes_at,is_closed) SELECT $1, d, '00:00:00'::time, '23:59:59'::time, false FROM generate_series(0,6) AS d`, []any{cancelCase.business}},
		{`INSERT INTO products(id,business_id,name,price,inventory_mode,available_quantity,stock_status,is_published) VALUES($1,$2,'QA Mixed Cancel Item',$3,'finite',50,'in_stock',true)`,
			[]any{cancelCase.productID, cancelCase.business, cancelCase.product}},
		{`INSERT INTO merchant_tax_profiles(business_id,legal_business_name,trade_name,entity_type,pan,gstin,gst_classification,is_restaurant,state_code,interstate_allowed,status,created_by,reviewed_by,reviewed_at)
			VALUES($1,'QA Mixed Cancel','QA Mixed Cancel','proprietorship','AAACA0099A','21AAACA0099A1Z5','regular_gst',false,'21',false,'approved',$2,$3,now())`,
			[]any{cancelCase.business, customer, rootID}},
		{`INSERT INTO tax_rules(rule_name,scope_type,product_id,hsn_sac_code,gst_rate_bps,cess_bps,is_tax_inclusive,is_exempt,is_nil_rated,is_section_9_5,tcs_applicable,tds_applicable,liability_owner,state_code,effective_from,status,created_by,approved_by,approved_at)
			VALUES('QA mixed cancellation product tax','product',$1,'1514',500,0,false,false,false,false,true,true,'merchant','21',now()-interval '1 day','approved',$2,$3,now())`,
			[]any{cancelCase.productID, customer, rootID}},
		{`INSERT INTO merchant_commission_policies(policy_key,version,business_id,vertical,calculation_basis,commission_type,percentage_bps,effective_from,status,policy_hash,created_by,approved_by,approval_reason,approved_at)
			VALUES($1,1,$2,'grocery','partner_supply','percentage_bps',500,now()-interval '1 day','approved',decode(repeat('ab',32),'hex'),$3,$4,'QA mixed commission',now())`,
			[]any{"qa_mixed_cancel_" + uuid.NewString()[:8], cancelCase.business, customer, rootID}},
		{`INSERT INTO commercial_policies(policy_name,policy_type,business_id,flat_amount_minor,rate_bps,gst_rate_bps,effective_from,status,created_by,approved_by,approved_at)
			VALUES ('QA mixed cancel commission','commission_merchant_override',$1,0,500,1800,now()-interval '1 day','approved',$2,$3,now()),
				   ('QA mixed cancel platform fee','platform_fee',$1,500,0,0,now()-interval '1 day','approved',$2,$3,now())`,
			[]any{cancelCase.business, customer, rootID}},
	} {
		if _, err := db.Exec(fixture.query, fixture.args...); err != nil {
			t.Fatalf("cancel fixture: %v", err)
		}
	}

	for i := range cases {
		createCODOrder(&cases[i])
	}
	createCODOrder(&cancelCase)

	// Cancel while still pre-pickup; obligation stays operational 'due'.
	cancelReq := httptest.NewRequest(http.MethodPost, "/orders/"+cancelCase.order+"/cancel", strings.NewReader(`{"reason_code":"customer_changed_mind"}`))
	cancelReq.SetPathValue("id", cancelCase.order)
	cancelRec := httptest.NewRecorder()
	opsSvc.CancelOrder(cancelRec, cancelReq, customer)
	if cancelRec.Code != http.StatusOK && cancelRec.Code != http.StatusCreated {
		t.Fatalf("COD cancellation: %d %s", cancelRec.Code, cancelRec.Body.String())
	}
	var cancelState string
	if err := db.Get(&cancelState, `SELECT status FROM customer_orders WHERE id=$1`, cancelCase.order); err != nil || cancelState != "cancelled" {
		t.Fatalf("cancelled order state=%q: %v", cancelState, err)
	}
	var cancelObligation string
	if err := db.Get(&cancelObligation, `SELECT state FROM cod_obligations WHERE order_id=$1`, cancelCase.order); err != nil || cancelObligation != "due" {
		t.Fatalf("cancelled COD obligation state=%q: %v", cancelObligation, err)
	}

	rider := provisionReferenceRider(t, db, rootID)
	if _, err := db.Exec(`INSERT INTO qa_cod_remittance_policies(rider_user_id,method,approval_reference)
		VALUES($1,'fifo','Disposable mixed COD attribution')`, rider); err != nil {
		t.Fatal(err)
	}
	otherRider := provisionReferenceRider(t, db, rootID)

	// Keep this fixture's FIFO order stable when the disposable host clock
	// steps backward. Set timestamps at write time, before evidence is frozen.
	if _, err := db.Exec(`CREATE SEQUENCE qa_cod_fixture_chronology;
		CREATE FUNCTION qa_set_cod_fixture_chronology() RETURNS trigger
		LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
		BEGIN
			IF TG_TABLE_NAME='cod_collections' THEN
				NEW.collected_at := current_date + nextval('public.qa_cod_fixture_chronology') * interval '1 millisecond';
			ELSIF NEW.state='verified' AND OLD.state IS DISTINCT FROM NEW.state THEN
				NEW.reviewed_at := current_date + nextval('public.qa_cod_fixture_chronology') * interval '1 millisecond';
			END IF;
			RETURN NEW;
		END $$;
		CREATE TRIGGER qa_fixture_cod_collection_chronology BEFORE INSERT ON cod_collections
			FOR EACH ROW EXECUTE FUNCTION qa_set_cod_fixture_chronology();
		CREATE TRIGGER qa_fixture_cod_remittance_chronology BEFORE UPDATE ON cod_remittances
			FOR EACH ROW EXECUTE FUNCTION qa_set_cod_fixture_chronology();
		REVOKE ALL ON FUNCTION qa_set_cod_fixture_chronology() FROM PUBLIC`); err != nil {
		t.Fatal(err)
	}

	runtime := openQARefundRuntimeDB(t, db, dsn)
	orderIDs := []string{cases[0].order, cases[1].order, cases[2].order}
	verifyUncommittedCODIntake(t, db, runtime, func() {
		deliverOrderWithRider(t, db, cases[0].order, cases[0].business, customer, rootID, rider)
	}, orderIDs)
	for i := 1; i < len(cases); i++ {
		deliverOrderWithRider(t, db, cases[i].order, cases[i].business, customer, rootID, rider)
	}

	var cancelledCollections int64
	if err := db.Get(&cancelledCollections, `SELECT count(*) FROM cod_collections WHERE order_id=$1`, cancelCase.order); err != nil || cancelledCollections != 0 {
		t.Fatalf("cancelled order collections=%d: %v", cancelledCollections, err)
	}
	var foreignCollections int64
	if err := db.Get(&foreignCollections, `SELECT count(*) FROM cod_collections WHERE rider_user_id=$1`, otherRider); err != nil || foreignCollections != 0 {
		t.Fatalf("foreign rider collections=%d: %v", foreignCollections, err)
	}

	// Duplicate collection protection and amount-mismatch rejection.
	var dupErr error
	if _, err := db.Exec(`INSERT INTO cod_collections(id,obligation_id,order_id,job_id,assignment_id,rider_user_id,amount_minor,currency,idempotency_key)
		SELECT id,order_id,order_id,gen_random_uuid(),gen_random_uuid(),$1,amount_minor,currency,gen_random_uuid() FROM cod_obligations WHERE order_id=$2`,
		otherRider, cases[0].order); err == nil {
		t.Fatal("duplicate COD collection insert must be rejected")
	} else {
		dupErr = err
	}
	var pgErr *pgconn.PgError
	if !errors.As(dupErr, &pgErr) {
		t.Fatalf("duplicate collection error type %T: %v", dupErr, dupErr)
	}
	var wrongAmountErr error
	if _, err := db.Exec(`UPDATE cod_obligations SET amount_minor=amount_minor+1 WHERE order_id=$1`, cancelCase.order); err == nil {
		t.Fatal("mismatched COD obligation amount must be rejected")
	} else {
		wrongAmountErr = err
	}
	if !errors.As(wrongAmountErr, &pgErr) {
		t.Fatalf("mismatched obligation error type %T: %v", wrongAmountErr, wrongAmountErr)
	}

	// Re-record on a released assignment must fail closed.
	var releasedJob string
	if err := db.QueryRow(`SELECT j.id::text FROM delivery_jobs j JOIN cod_collections c ON c.job_id=j.id WHERE c.order_id=$1`, cases[0].order).Scan(&releasedJob); err != nil {
		t.Fatal(err)
	}
	{
		tx, err := db.BeginTxx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		recErr := cash.RecordCollectionTx(ctx, tx, releasedJob, rider)
		if recErr == nil {
			t.Fatal("second collection for a released assignment must fail")
		}
		if !strings.Contains(recErr.Error(), "no active COD obligation for the assigned rider") {
			t.Fatalf("second collection error: %v", recErr)
		}
	}

	// Worker accounting: recognition then allocation with rollback + concurrency.
	verifyCODWorkerScheduling(t, db, runtime, cases[0].order)
	// Reopen the worker's database session after rolled-back recognition.
	if err := runtime.Close(); err != nil {
		t.Fatal(err)
	}
	runtime = openQARefundRuntimeDB(t, db, dsn)
	recognitions, allocations := 0, 0
	if os.Getenv("TEST_QA_INJECT_WORKER_RETRY") == "1" {
		verifyCODWorkerRestart(t, db, runtime)
		recognitions++
	}
	drain := func(limit int) {
		t.Helper()
		for range limit {
			state, err := merchantfinance.ProcessAccountingEvent(ctx, runtime)
			if err != nil {
				t.Fatalf("worker: %v", err)
			}
			if state == "idle" {
				return
			}
			if state == "merchant_posted" {
				recognitions++
			} else if state == "posted" {
				allocations++
			} else {
				t.Fatalf("unexpected worker result %q: %v", state, committedCODWorkerEvidence(t, db))
			}
		}
	}
	// First recognition enables an allocation attempt on the next call.
	for recognitions < 1 {
		state, err := merchantfinance.ProcessAccountingEvent(ctx, runtime)
		if err != nil || state != "merchant_posted" {
			var evidence []string
			if evidenceErr := db.Select(&evidence, `SELECT jsonb_build_object('order',o.id,
				'state',e.processing_state,'retry_at',e.next_attempt_at,'db_clock',clock_timestamp(),
				'failure',e.last_failure_code,'attempts',e.attempts,'cod_policy',p.commercial_policy_id IS NOT NULL)::text
				FROM customer_orders o LEFT JOIN qa_fulfillment_accounting_events e ON e.order_id=o.id
				LEFT JOIN order_tax_snapshots s ON s.order_id=o.id
				LEFT JOIN checkout_commercial_terms c ON c.checkout_tax_snapshot_id=s.quote_snapshot_id
				LEFT JOIN qa_cod_accounting_policies p ON p.commercial_policy_id=c.commercial_commission_policy_id
				WHERE o.payment_method='cash_on_delivery' AND o.status='delivered' ORDER BY o.id`); evidenceErr != nil {
				t.Fatalf("first recognition %q: %v; could not inspect events: %v", state, err, evidenceErr)
			}
			t.Fatalf("first recognition %q: %v; committed evidence: %v", state, err, evidence)
		}
		recognitions++
	}
	rollbackTx, err := runtime.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if state, err := merchantfinance.ProcessAccountingEvent(ctx, rollbackTx); err != nil || state != "posted" {
		_ = rollbackTx.Rollback()
		t.Fatalf("allocation before rollback %q: %v; %v", state, err, committedCODWorkerEvidence(t, db))
	}
	if err := rollbackTx.Rollback(); err != nil {
		t.Fatal(err)
	}
	scheduleCODWorker(t, db, "", false)
	results := make(chan string, 2)
	for range 2 {
		go func() {
			state, err := merchantfinance.ProcessAccountingEvent(ctx, runtime)
			if err != nil {
				t.Errorf("concurrent allocation: %v", err)
			}
			results <- state
		}()
	}
	first, second := <-results, <-results
	if !((first == "posted" && (second == "idle" || second == "merchant_posted")) ||
		(second == "posted" && (first == "idle" || first == "merchant_posted"))) {
		t.Fatalf("concurrent outcomes %q and %q", first, second)
	}
	if first == "posted" {
		allocations++
	} else if second == "posted" {
		allocations++
	}
	if first == "merchant_posted" {
		recognitions++
	} else if second == "merchant_posted" {
		recognitions++
	}
	drain(20)
	if recognitions != len(cases) || allocations != len(cases) {
		t.Fatalf("recognitions=%d allocations=%d want %d/%d: %v", recognitions, allocations, len(cases), len(cases), committedCODWorkerEvidence(t, db))
	}
	if state, err := merchantfinance.ProcessAccountingEvent(ctx, runtime); err != nil || state != "idle" {
		t.Fatalf("worker replay %q: %v", state, err)
	}
	var denied *pgconn.PgError
	if _, err := runtime.Exec(`SELECT public.post_system_receipt_allocation($1)`, cases[0].order); !errors.As(err, &denied) || denied.Code != "42501" {
		t.Fatalf("direct allocator access must be denied: %v", err)
	}
	var posted int
	if err := db.Get(&posted, `SELECT count(*) FROM qa_fulfillment_accounting_events WHERE processing_state='posted'`); err != nil || posted != len(cases) {
		t.Fatalf("posted accounting events=%d want %d: %v", posted, len(cases), err)
	}

	// Operational and ledger state after automatic COD accounting.
	var collectedTotal, obligationDue, clearingBalance, cashReceivable, riderEarnings int64
	if err := db.QueryRow(`SELECT
		(SELECT COALESCE(sum(amount_minor),0) FROM cod_collections),
		(SELECT COALESCE(sum(amount_minor),0) FROM cod_obligations WHERE state='due' AND order_id IN ($1::uuid,$2::uuid,$3::uuid)),
		(SELECT COALESCE(sum(CASE WHEN p.side='credit' THEN p.amount_minor ELSE -p.amount_minor END),0)
		 FROM financial_postings p JOIN financial_accounts a ON a.id=p.account_id AND a.account_code='cod_collection_clearing'
		 JOIN financial_journals j ON j.id=p.journal_id AND j.status='posted'),
		(SELECT COALESCE(sum(CASE WHEN p.side='credit' THEN p.amount_minor ELSE -p.amount_minor END),0)
		 FROM financial_postings p JOIN financial_accounts a ON a.id=p.account_id AND a.account_code='rider_cash_receivable'
		 JOIN financial_journals j ON j.id=p.journal_id AND j.status='posted'),
		(SELECT COALESCE(sum(x.amount_minor),0) FROM rider_earning_entries x WHERE x.entry_type='delivery_earning' AND x.order_id IN ($1::uuid,$2::uuid,$3::uuid))`,
		cases[0].order, cases[1].order, cases[2].order).
		Scan(&collectedTotal, &obligationDue, &clearingBalance, &cashReceivable, &riderEarnings); err != nil {
		t.Fatal(err)
	}
	wantCollected := cases[0].wantTotal + cases[1].wantTotal + cases[2].wantTotal
	if collectedTotal != wantCollected || obligationDue != 0 || clearingBalance != 0 || cashReceivable != -wantCollected || riderEarnings != 12000 {
		t.Fatalf("collected=%d due=%d clearing=%d cash_receivable=%d earnings=%d want collected=%d earnings=12000",
			collectedTotal, obligationDue, clearingBalance, cashReceivable, riderEarnings, wantCollected)
	}
	var earningJournals int
	if err := db.Get(&earningJournals, `SELECT count(*) FROM financial_journals j
		JOIN financial_postings p ON p.journal_id=j.id JOIN financial_accounts a ON a.id=p.account_id
		WHERE j.source_type='rider_earning_accrual' AND a.account_code IN ('rider_cash_receivable','cod_collection_clearing') AND j.status='posted'`); err != nil || earningJournals != 0 {
		t.Fatalf("rider earnings must not touch COD cash accounts: %d: %v", earningJournals, err)
	}

	for i := range cases {
		if err := db.Get(&cases[i].payable, `SELECT id::text FROM merchant_payable_snapshots WHERE order_id=$1`, cases[i].order); err != nil {
			t.Fatalf("%s payable: %v", cases[i].name, err)
		}
		if err := db.Get(&cases[i].payableAmt, `SELECT net_payable_minor FROM merchant_payable_snapshots WHERE id=$1`, cases[i].payable); err != nil {
			t.Fatal(err)
		}
		if cases[i].payableAmt <= 0 || cases[i].payableAmt >= cases[i].wantTotal {
			t.Fatalf("%s payable=%d outside (0,%d)", cases[i].name, cases[i].payableAmt, cases[i].wantTotal)
		}
	}

	// Pre-remittance settlement draft is refused for every collected order.
	for i := range cases {
		rec := draftMixedSettlement(t, mfSvc, creator, cases[i].payable)
		if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "COD_REMITTANCE_REQUIRED") {
			t.Fatalf("%s pre-remittance settlement: %d %s", cases[i].name, rec.Code, rec.Body.String())
		}
	}

	// Unauthorized and self-review remittance review are refused.
	body, _ := json.Marshal(map[string]any{"amount_minor": 1000, "submission_reference": uuid.NewString()})
	probeReq := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	probeReq.Header.Set("Idempotency-Key", uuid.NewString())
	probeRec := httptest.NewRecorder()
	cash.SubmitRemittance(probeRec, probeReq, rider)
	if probeRec.Code != http.StatusCreated {
		t.Fatalf("probe remittance: %d %s", probeRec.Code, probeRec.Body.String())
	}
	var probe struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(probeRec.Body.Bytes(), &probe)
	probeID := probe.Data.ID
	if probeID == "" {
		t.Fatalf("probe remittance id missing: %s", probeRec.Body.String())
	}

	plainUser := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO users(id,phone_e164,display_name,status) VALUES($1,$2,'QA Mixed Plain','active')`, plainUser, "+91991306"+uuid.NewString()[:4]); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO user_roles(user_id,role) VALUES($1,'customer')`, plainUser); err != nil {
		t.Fatal(err)
	}
	unauthReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"decision":"verify","reason":"Unauthorized mixed review attempt"}`))
	unauthReq.SetPathValue("remittanceId", probeID)
	unauthRec := httptest.NewRecorder()
	cash.ReviewRemittance(unauthRec, unauthReq, plainUser)
	if unauthRec.Code != http.StatusForbidden {
		t.Fatalf("unauthorized remittance review: %d %s", unauthRec.Code, unauthRec.Body.String())
	}
	// Self-review path: temporarily grant admin+finance.post so AuthorizeTx
	// succeeds and the rider-own-remittance guard is what refuses the review.
	if _, err := db.Exec(`INSERT INTO user_roles(user_id,role) VALUES($1,'admin')
		ON CONFLICT DO NOTHING`, rider); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO financial_access_grants(user_id,permission,granted_by,approved_by,reason) VALUES($1,'finance.post',$2,$3,'Self-review isolation check')`, rider, rootID, customer); err != nil {
		t.Fatal(err)
	}
	selfReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"decision":"verify","reason":"Self review attempt must fail"}`))
	selfReq.SetPathValue("remittanceId", probeID)
	selfRec := httptest.NewRecorder()
	cash.ReviewRemittance(selfRec, selfReq, rider)
	if selfRec.Code != http.StatusForbidden || !strings.Contains(selfRec.Body.String(), "SELF_REVIEW_FORBIDDEN") {
		t.Fatalf("self review: %d %s", selfRec.Code, selfRec.Body.String())
	}
	if _, err := db.Exec(`UPDATE financial_access_grants SET revoked_at=now(),revoked_by=$2,
		revocation_reason='Self-review fixture completed' WHERE user_id=$1 AND permission='finance.post'`, rider, rootID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DELETE FROM user_roles WHERE user_id=$1 AND role='admin'`, rider); err != nil {
		t.Fatal(err)
	}

	// Excess and foreign remittance are refused while the probe is pending.
	excessReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(fmt.Sprintf(`{"amount_minor":%d,"submission_reference":"%s"}`, wantCollected, uuid.NewString())))
	excessReq.Header.Set("Idempotency-Key", uuid.NewString())
	excessRec := httptest.NewRecorder()
	cash.SubmitRemittance(excessRec, excessReq, rider)
	if excessRec.Code != http.StatusConflict || !strings.Contains(excessRec.Body.String(), "REMITTANCE_EXCEEDS_LIABILITY") {
		t.Fatalf("excessive remittance: %d %s", excessRec.Code, excessRec.Body.String())
	}
	foreignReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"amount_minor":1,"submission_reference":"foreign"}`))
	foreignReq.Header.Set("Idempotency-Key", uuid.NewString())
	foreignRec := httptest.NewRecorder()
	cash.SubmitRemittance(foreignRec, foreignReq, otherRider)
	if foreignRec.Code != http.StatusConflict || !strings.Contains(foreignRec.Body.String(), "REMITTANCE_EXCEEDS_LIABILITY") {
		t.Fatalf("foreign remittance: %d %s", foreignRec.Code, foreignRec.Body.String())
	}
	rejectReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"decision":"reject","reason":"Probe remittance withdrawn before verification"}`))
	rejectReq.SetPathValue("remittanceId", probeID)
	rejectRec := httptest.NewRecorder()
	cash.ReviewRemittance(rejectRec, rejectReq, reviewer)
	if rejectRec.Code != http.StatusOK {
		t.Fatalf("probe rejection: %d %s", rejectRec.Code, rejectRec.Body.String())
	}

	// Consolidated remittance then final remittance, each verified once.
	submit := func(amount int64) (string, time.Time) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(mustJSON(map[string]any{"amount_minor": amount, "submission_reference": uuid.NewString()})))
		req.Header.Set("Idempotency-Key", uuid.NewString())
		rec := httptest.NewRecorder()
		cash.SubmitRemittance(rec, req, rider)
		if rec.Code != http.StatusCreated {
			t.Fatalf("submit %d: %d %s", amount, rec.Code, rec.Body.String())
		}
		var out struct {
			Data struct {
				ID string `json:"id"`
			} `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		verify := func() int {
			vreq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"decision":"verify","reason":"Verify mixed-order COD remittance"}`))
			vreq.SetPathValue("remittanceId", out.Data.ID)
			vrec := httptest.NewRecorder()
			cash.ReviewRemittance(vrec, vreq, reviewer)
			return vrec.Code
		}
		var wg sync.WaitGroup
		codes := make([]int, 2)
		for i := range 2 {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				codes[idx] = verify()
			}(i)
		}
		wg.Wait()
		if !((codes[0] == http.StatusOK && codes[1] == http.StatusConflict) || (codes[1] == http.StatusOK && codes[0] == http.StatusConflict)) {
			t.Fatalf("concurrent verification codes %v for %d", codes, amount)
		}
		var reviewedAt time.Time
		if err := db.QueryRow(`SELECT reviewed_at FROM cod_remittances WHERE id=$1`, out.Data.ID).Scan(&reviewedAt); err != nil {
			t.Fatal(err)
		}
		var postedJournals int
		if err := db.Get(&postedJournals, `SELECT count(*) FROM financial_journals WHERE idempotency_key='cod-remittance:'||$1 AND status='posted'`, out.Data.ID); err != nil || postedJournals != 1 {
			t.Fatalf("remittance %d journal count=%d: %v", amount, postedJournals, err)
		}
		return out.Data.ID, reviewedAt
	}
	remA, reviewedA := submit(30000)
	transition := func(i int, action, actor string) *httptest.ResponseRecorder {
		sreq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"reason":"Mixed-order COD settlement acceptance"}`))
		sreq.SetPathValue("batchId", cases[i].batch)
		srec := httptest.NewRecorder()
		mfSvc.TransitionSettlement(srec, sreq, actor, action)
		return srec
	}

	for _, i := range []int{1, 2} {
		rec := draftMixedSettlement(t, mfSvc, creator, cases[i].payable)
		if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "COD_REMITTANCE_REQUIRED") {
			t.Fatalf("%s before full remittance: %d %s", cases[i].name, rec.Code, rec.Body.String())
		}
	}
	remB, reviewedB := submit(15000)
	if !reviewedB.After(reviewedA) {
		t.Fatalf("sequential remittances recorded out of order: %s then %s", reviewedA, reviewedB)
	}
	for _, entry := range []struct {
		remittance, order string
		amount            int64
	}{{remA, cases[0].order, 20500}, {remA, cases[1].order, 9500},
		{remB, cases[1].order, 5500}, {remB, cases[2].order, 9500}} {
		var amount int64
		if err := db.Get(&amount, `SELECT a.amount_minor FROM qa_cod_remittance_attributions a
			JOIN cod_collections c ON c.id=a.collection_id WHERE a.remittance_id=$1 AND c.order_id=$2`,
			entry.remittance, entry.order); err != nil || amount != entry.amount {
			t.Fatalf("FIFO attribution order=%s amount=%d want=%d: %v", entry.order, amount, entry.amount, err)
		}
	}
	if _, err := runtime.Exec(`INSERT INTO qa_cod_remittance_attributions(remittance_id,collection_id,amount_minor)
		SELECT remittance_id,collection_id,amount_minor FROM qa_cod_remittance_attributions LIMIT 1`); !errors.As(err, &denied) || denied.Code != "42501" {
		t.Fatalf("runtime role must not insert attribution: %v", err)
	}
	export := httptest.NewRecorder()
	attributionURL := "/?type=cod_remittance_attribution&scope=synthetic_only&business_id=" + cases[1].business
	reports := stage3ops.NewService(db)
	reports.ExportCAReportCSV(export, httptest.NewRequest(http.MethodGet, attributionURL, nil), reviewer)
	if export.Code != http.StatusOK || strings.Count(export.Body.String(), cases[1].order) != 2 ||
		strings.Contains(export.Body.String(), cases[0].order) || strings.Contains(export.Body.String(), cases[2].order) {
		t.Fatalf("scoped attribution CSV returned HTTP %d: %s", export.Code, export.Body.String())
	}
	multi := httptest.NewRecorder()
	mfSvc.CreateSettlement(multi, httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(mustJSON(map[string]any{
		"payable_ids": []string{cases[0].payable, cases[1].payable}, "period_start": time.Now().UTC().Format(time.DateOnly),
		"period_end": time.Now().UTC().Format(time.DateOnly), "idempotency_key": uuid.NewString(),
	}))), creator)
	if multi.Code != http.StatusConflict || !strings.Contains(multi.Body.String(), "COD_SINGLE_ORDER_REQUIRED") {
		t.Fatalf("opted-in COD multi-order batch: %d %s", multi.Code, multi.Body.String())
	}
	rows, err := csv.NewReader(bytes.NewReader(export.Body.Bytes())).ReadAll()
	if err != nil || len(rows) != 3 {
		t.Fatalf("attribution CSV rows=%d: %v", len(rows), err)
	}
	xlsx := httptest.NewRecorder()
	reports.ExportCAReportXLSX(xlsx, httptest.NewRequest(http.MethodGet, attributionURL, nil), reviewer)
	book, err := zip.NewReader(bytes.NewReader(xlsx.Body.Bytes()), int64(xlsx.Body.Len()))
	if err != nil || xlsx.Code != http.StatusOK {
		t.Fatalf("attribution XLSX status=%d: %v", xlsx.Code, err)
	}
	sheet, err := book.Open("xl/worksheets/sheet1.xml")
	if err != nil {
		t.Fatal(err)
	}
	defer sheet.Close()
	var worksheet struct {
		Rows []struct {
			Cells []struct {
				Type  string `xml:"t,attr"`
				Value string `xml:"v"`
			} `xml:"c"`
		} `xml:"sheetData>row"`
	}
	if err := xml.NewDecoder(sheet).Decode(&worksheet); err != nil || len(worksheet.Rows) != len(rows) {
		t.Fatalf("attribution XLSX rows=%d: %v", len(worksheet.Rows), err)
	}
	for i := 1; i < len(rows); i++ {
		cells := worksheet.Rows[i].Cells
		if len(cells) != 6 || cells[5].Type != "n" || cells[5].Value != rows[i][5] {
			t.Fatalf("attribution amount mismatch at export row %d", i)
		}
	}
	releaseDraft := draftMixedSettlement(t, mfSvc, creator, cases[0].payable)
	var cancelledBatch struct{ Data struct{ ID string } }
	if releaseDraft.Code != http.StatusCreated || json.Unmarshal(releaseDraft.Body.Bytes(), &cancelledBatch) != nil || cancelledBatch.Data.ID == "" {
		t.Fatalf("release fixture draft: %d %s", releaseDraft.Code, releaseDraft.Body.String())
	}
	cases[0].batch = cancelledBatch.Data.ID
	for _, step := range []struct {
		action, actor string
		status        int
	}{{"review", reviewer, 200}, {"approve", approver, 200}, {"request-funding-release", creator, 200},
		{"approve-funding-release", creator, 403}, {"approve-funding-release", reviewer, 200},
		{"approve-funding-release", reviewer, 200}} {
		if rec := transition(0, step.action, step.actor); rec.Code != step.status {
			t.Fatalf("COD release %s: %d %s", step.action, rec.Code, rec.Body.String())
		}
	}
	var prior, active int
	if err := db.QueryRow(`SELECT
		(SELECT count(*) FROM qa_settlement_funding_releases WHERE batch_id=$1),
		(SELECT count(*) FROM merchant_settlement_reserved_funding WHERE batch_id=$1)`, cases[0].batch).
		Scan(&prior, &active); err != nil || prior != 1 || active != 0 {
		t.Fatalf("released COD history=%d active=%d: %v", prior, active, err)
	}
	for i := range cases {
		rec := draftMixedSettlement(t, mfSvc, creator, cases[i].payable)
		var batch struct{ Data struct{ ID string } }
		if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &batch) != nil || batch.Data.ID == "" {
			t.Fatalf("%s draft: %d %s", cases[i].name, rec.Code, rec.Body.String())
		}
		cases[i].batch = batch.Data.ID
		if rec := transition(i, "review", reviewer); rec.Code != http.StatusOK {
			t.Fatalf("%s review: %d %s", cases[i].name, rec.Code, rec.Body.String())
		}
		if i == 1 {
			verifyAttributedApprovalRace(t, db, cases[i].batch, cases[i].order, cases[2].order, remB,
				func() *httptest.ResponseRecorder { return transition(i, "approve", approver) })
		} else if rec := transition(i, "approve", approver); rec.Code != http.StatusOK {
			t.Fatalf("%s approve: %d %s", cases[i].name, rec.Code, rec.Body.String())
		}
		for _, step := range []struct{ action, actor string }{{"simulate", simulator}, {"reconcile", reviewer}} {
			rec := transition(i, step.action, step.actor)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s %s: %d %s", cases[i].name, step.action, rec.Code, rec.Body.String())
			}
		}
	}
	for _, link := range []struct {
		index      int
		remittance string
		amount     int64
	}{{0, remA, 16852}, {1, remA, 9500}, {1, remB, 2202}, {2, remB, 6554}} {
		var got int64
		if err := db.Get(&got, `SELECT f.amount_minor FROM merchant_settlement_funding_allocations f
			JOIN cod_collections c ON c.id=f.cod_collection_id
			WHERE f.batch_id=$1 AND f.funding_source_id=$2 AND c.order_id=$3`,
			cases[link.index].batch, link.remittance, cases[link.index].order); err != nil || got != link.amount {
			t.Fatalf("funding link order=%d got=%d want=%d: %v", link.index, got, link.amount, err)
		}
	}
	var remAUsage, remBUsage int64
	if err := db.QueryRow(`SELECT COALESCE(sum(amount_minor) FILTER (WHERE funding_source_id=$1),0),
		COALESCE(sum(amount_minor) FILTER (WHERE funding_source_id=$2),0) FROM merchant_settlement_reserved_funding
		WHERE funding_type='verified_cod_remittance'`, remA, remB).Scan(&remAUsage, &remBUsage); err != nil {
		t.Fatal(err)
	}
	if remAUsage > 30000 || remBUsage > 15000 || remAUsage+remBUsage != cases[0].payableAmt+cases[1].payableAmt+cases[2].payableAmt {
		t.Fatalf("remittance usage A=%d B=%d payables=%d", remAUsage, remBUsage, cases[0].payableAmt+cases[1].payableAmt+cases[2].payableAmt)
	}
	var poolTotal, verifiedPool int64
	if err := db.QueryRow(`SELECT COALESCE(sum(f.amount_minor),0),
		COALESCE((SELECT sum(amount_minor) FROM cod_remittances WHERE state='verified'),0)
		FROM merchant_settlement_reserved_funding f WHERE f.funding_type='verified_cod_remittance'`).
		Scan(&poolTotal, &verifiedPool); err != nil {
		t.Fatal(err)
	}
	if poolTotal > verifiedPool || verifiedPool != 45000 {
		t.Fatalf("funded=%d pool=%d", poolTotal, verifiedPool)
	}
	var overAllocated int
	if err := db.Get(&overAllocated, `SELECT count(*) FROM (
		SELECT r.id, r.amount_minor, COALESCE(sum(f.amount_minor),0) used
		FROM cod_remittances r LEFT JOIN merchant_settlement_reserved_funding f
		 ON f.funding_type='verified_cod_remittance' AND f.funding_source_id=r.id
		GROUP BY r.id, r.amount_minor HAVING r.amount_minor < COALESCE(sum(f.amount_minor),0)) x`); err != nil || overAllocated != 0 {
		t.Fatalf("over-allocated remittances=%d: %v", overAllocated, err)
	}

	// Concurrent settlement funding: duplicate draft refused; re-approve refused.
	dupReq := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(mustJSON(map[string]any{
		"payable_ids": []string{cases[0].payable}, "period_start": time.Now().UTC().Format(time.DateOnly),
		"period_end": time.Now().UTC().Format(time.DateOnly), "idempotency_key": uuid.NewString()})))
	dupRec := httptest.NewRecorder()
	mfSvc.CreateSettlement(dupRec, dupReq, creator)
	if dupRec.Code != http.StatusConflict || !strings.Contains(dupRec.Body.String(), "PAYABLE_ALREADY_ALLOCATED") {
		t.Fatalf("duplicate payable draft: %d %s", dupRec.Code, dupRec.Body.String())
	}
	var concurrentCodes []int
	var codeMu sync.Mutex
	var cwg sync.WaitGroup
	for range 2 {
		cwg.Add(1)
		go func() {
			defer cwg.Done()
			areq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"reason":"Concurrent approval attempt"}`))
			areq.SetPathValue("batchId", cases[0].batch)
			arec := httptest.NewRecorder()
			mfSvc.TransitionSettlement(arec, areq, approver, "approve")
			codeMu.Lock()
			concurrentCodes = append(concurrentCodes, arec.Code)
			codeMu.Unlock()
		}()
	}
	cwg.Wait()
	// Batch is already reconciled: every concurrent approve must be refused.
	for _, code := range concurrentCodes {
		if code != http.StatusConflict {
			t.Fatalf("concurrent approve codes %v (all must conflict)", concurrentCodes)
		}
	}
	var approveEvents int
	if err := db.Get(&approveEvents, `SELECT count(*) FROM merchant_settlement_events WHERE batch_id=$1 AND event_type='approved'`, cases[0].batch); err != nil || approveEvents != 1 {
		t.Fatalf("approved events=%d: %v", approveEvents, err)
	}
	var createCodes []int
	var createwg sync.WaitGroup
	for range 2 {
		createwg.Add(1)
		go func() {
			defer createwg.Done()
			req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(mustJSON(map[string]any{
				"payable_ids": []string{cases[1].payable}, "period_start": time.Now().UTC().Format(time.DateOnly),
				"period_end": time.Now().UTC().Format(time.DateOnly), "idempotency_key": uuid.NewString()})))
			rec := httptest.NewRecorder()
			mfSvc.CreateSettlement(rec, req, creator)
			codeMu.Lock()
			createCodes = append(createCodes, rec.Code)
			codeMu.Unlock()
		}()
	}
	createwg.Wait()
	for _, code := range createCodes {
		if code != http.StatusConflict {
			t.Fatalf("concurrent duplicate payable create codes %v", createCodes)
		}
	}

	// Rider settlement only after every rupee of collected cash is remitted.
	payoutSvc := payouts.NewService(db, payouts.NewIsolatedQAPayoutProvider(nil), "qa")
	prec := httptest.NewRecorder()
	payoutSvc.RegisterRiderBeneficiary(prec, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(
		`{"account_holder_name":"QA Mixed Rider","account_number":"100000009999","ifsc":"SBIN0001234","bank_name":"QA Bank"}`)), rider)
	if prec.Code != http.StatusCreated {
		t.Fatalf("beneficiary: %d %s", prec.Code, prec.Body.String())
	}
	var beneficiary string
	if err := db.Get(&beneficiary, `SELECT id::text FROM bank_beneficiaries WHERE rider_user_id=$1`, rider); err != nil {
		t.Fatal(err)
	}
	vrec := httptest.NewRecorder()
	payoutSvc.VerifyBeneficiary(vrec, httptest.NewRequest(http.MethodPost, "/", nil), reviewer, beneficiary)
	if vrec.Code != http.StatusOK {
		t.Fatalf("verify beneficiary: %d %s", vrec.Code, vrec.Body.String())
	}
	today := time.Now().UTC().Format(time.DateOnly)
	riderBatch, err := payoutSvc.CreateRiderSettlementBatch(ctx, rider, today, today, creator)
	if err != nil || riderBatch.NetPayoutMinor != 12000 {
		t.Fatalf("rider batch: %+v %v", riderBatch, err)
	}
	if _, err := db.Exec(`INSERT INTO financial_access_grants(user_id,permission,granted_by,approved_by,reason)
		VALUES($1,'finance.configure',$3,$4,'Synthetic treasury QA'),($2,'finance.configure',$3,$4,'Synthetic treasury QA')`,
		creator, reviewer, rootID, customer); err != nil {
		t.Fatal(err)
	}
	treasuryRuntime := payouts.NewService(runtime, payouts.NewIsolatedQAPayoutProvider(nil), "qa")
	treasury := func(action, actor, target, reference string, amount int64, want int) string {
		return riderTreasuryAction(t, treasuryRuntime, action, actor, target, reference, amount, want)
	}
	assertTreasury := func(fund string, verified, available, reserved, executed int64) {
		t.Helper()
		var got [4]int64
		if err := db.QueryRow(`SELECT verified_minor,available_minor,reserved_minor,executed_minor
			FROM qa_rider_treasury_balances WHERE id=$1`, fund).Scan(&got[0], &got[1], &got[2], &got[3]); err != nil ||
			got != [4]int64{verified, available, reserved, executed} {
			t.Fatalf("verified/available/reserved/executed=%v: %v", got, err)
		}
		t.Logf("treasury verified=%d available=%d reserved=%d executed=%d", got[0], got[1], got[2], got[3])
	}
	source := treasury("source", creator, "", "QA-BANK-MIXED", 0, http.StatusOK)
	if err := payoutSvc.ApproveRiderSettlementBatch(ctx, riderBatch.ID, reviewer, "Bank reference is not funding"); err == nil || !strings.Contains(err.Error(), "INSUFFICIENT_TREASURY_FUNDING") {
		t.Fatalf("bank reference alone funded payout: %v", err)
	}
	fund := treasury("register", creator, source, "QA-FUND-MIXED", 100000, http.StatusOK)
	if replay := treasury("register", creator, source, "QA-FUND-MIXED", 100000, http.StatusOK); fund != replay {
		t.Fatal("duplicate treasury evidence created a second fund")
	}
	treasury("register", creator, source, "QA-FUND-MIXED", 100001, http.StatusConflict)
	assertTreasury(fund, 0, 0, 0, 0)
	if err := payoutSvc.ApproveRiderSettlementBatch(ctx, riderBatch.ID, reviewer, "Unverified funding is unavailable"); err == nil || !strings.Contains(err.Error(), "INSUFFICIENT_TREASURY_FUNDING") {
		t.Fatalf("unverified treasury funded payout: %v", err)
	}
	treasury("verify", creator, fund, "", 0, http.StatusForbidden)
	treasury("verify", plainUser, fund, "", 0, http.StatusForbidden)
	treasury("verify", reviewer, fund, "", 0, http.StatusOK)
	assertTreasury(fund, 100000, 100000, 0, 0)
	if err := payoutSvc.ApproveRiderSettlementBatch(ctx, riderBatch.ID, reviewer, "Reserve initial synthetic treasury"); err != nil {
		t.Fatal(err)
	}
	assertTreasury(fund, 100000, 88000, 12000, 0)
	treasury("request-release", plainUser, riderBatch.ID, "", 0, http.StatusForbidden)
	treasury("request-release", creator, riderBatch.ID, "", 0, http.StatusOK)
	treasury("approve-release", creator, riderBatch.ID, "", 0, http.StatusForbidden)
	treasury("approve-release", plainUser, riderBatch.ID, "", 0, http.StatusForbidden)
	treasury("approve-release", reviewer, riderBatch.ID, "", 0, http.StatusOK)
	treasury("approve-release", reviewer, riderBatch.ID, "", 0, http.StatusOK)
	assertTreasury(fund, 100000, 100000, 0, 0)
	riderBatch, err = payoutSvc.CreateRiderSettlementBatch(ctx, rider, today, today, creator)
	if err != nil || riderBatch.NetPayoutMinor != 12000 {
		t.Fatalf("replacement rider batch: %+v %v", riderBatch, err)
	}
	if err := payoutSvc.ApproveRiderSettlementBatch(ctx, riderBatch.ID, reviewer, "Approve mixed rider settlement"); err != nil {
		t.Fatal(err)
	}
	if err := payoutSvc.ApproveRiderSettlementBatch(ctx, riderBatch.ID, reviewer, "Replay approved rider settlement"); err != nil {
		t.Fatal(err)
	}
	assertTreasury(fund, 100000, 88000, 12000, 0)
	transfer, err := payoutSvc.CreatePayoutTransfer(ctx, "rider_earnings", riderBatch.ID, creator)
	if err != nil {
		t.Fatal(err)
	}
	if err := payoutSvc.ApprovePayoutTransfer(ctx, transfer, approver, "Approve mixed synthetic transfer"); err != nil {
		t.Fatal(err)
	}
	if _, err := payoutSvc.ExecutePayoutTransfer(ctx, transfer, simulator); !errors.Is(err, payouts.ErrProviderTimeout) {
		t.Fatalf("expected isolated QA timeout: %v", err)
	}
	for range 2 {
		result, err := payoutSvc.ReconcileTransfer(ctx, transfer, simulator)
		if err != nil || result.Status != "succeeded" || !strings.HasPrefix(result.UTR, "QA_RECON_") {
			t.Fatalf("rider reconciliation: %+v %v", result, err)
		}
	}
	assertTreasury(fund, 100000, 88000, 0, 12000)
	if _, err := db.Exec(`GRANT SELECT ON users,user_roles,financial_access_grants TO abashyaka_api`); err != nil {
		t.Fatal(err)
	}
	for _, access := range []struct {
		actor  string
		status int
	}{{reviewer, 200}, {plainUser, 403}} {
		rec := httptest.NewRecorder()
		treasuryRuntime.ListTreasury(rec, httptest.NewRequest(http.MethodGet, "/", nil), access.actor)
		if rec.Code != access.status || (rec.Code == 200 && !strings.Contains(rec.Body.String(), `"executed_minor":12000`)) {
			t.Fatalf("treasury read status=%d: %s", rec.Code, rec.Body.String())
		}
	}
	treasury("request-release", creator, riderBatch.ID, "", 0, http.StatusConflict)
	if _, err := runtime.Exec(`UPDATE qa_rider_treasury_funds SET amount_minor=1 WHERE id=$1`, fund); !errors.As(err, &denied) || denied.Code != "42501" {
		t.Fatalf("API role mutated treasury funding: %v", err)
	}
	var remittanceCash, merchantClearing, riderClearing int64
	if err := db.QueryRow(`SELECT
		(SELECT sum(p.amount_minor) FROM cod_remittances r JOIN financial_journals j
			ON j.id=r.financial_journal_id AND j.status='posted'
			JOIN financial_postings p ON p.journal_id=j.id AND p.side='debit'
			JOIN financial_accounts a ON a.id=p.account_id AND a.account_code='synthetic_cash_remittance_clearing'
			WHERE r.rider_user_id=$1 AND r.state='verified'),
		(SELECT sum(p.amount_minor) FROM merchant_settlement_batches b
			JOIN financial_journals j ON j.id=b.financial_journal_id AND j.status='posted'
			JOIN financial_postings p ON p.journal_id=j.id AND p.side='credit'
			JOIN financial_accounts a ON a.id=p.account_id AND a.account_code='simulated_merchant_settlement_clearing'
			WHERE b.id IN ($2,$3,$4) AND b.status='reconciled'),
		(SELECT sum(p.amount_minor) FROM payout_transfers pt
			JOIN financial_journals j ON j.id=pt.disbursement_journal_id AND j.status='posted'
			JOIN financial_postings p ON p.journal_id=j.id AND p.side='credit'
			JOIN financial_accounts a ON a.id=p.account_id AND a.account_code='simulated_payout_disbursement_clearing'
			WHERE pt.id=$5 AND pt.rider_batch_id=$6 AND pt.status='succeeded')`,
		rider, cases[0].batch, cases[1].batch, cases[2].batch, transfer, riderBatch.ID).
		Scan(&remittanceCash, &merchantClearing, &riderClearing); err != nil ||
		remittanceCash != verifiedPool || merchantClearing != poolTotal || riderClearing != riderBatch.NetPayoutMinor {
		t.Fatalf("funding reconciliation remittances=%d merchant=%d rider=%d: %v",
			remittanceCash, merchantClearing, riderClearing, err)
	}
	t.Logf("funding reconciliation: remittance debit=%d merchant clearing credit=%d rider simulated clearing credit=%d unreserved remittance=%d difference=%d",
		remittanceCash, merchantClearing, riderClearing, remittanceCash-merchantClearing, merchantClearing+riderClearing-remittanceCash)
	verifyMixedCODTaskDReports(t, stage3ops.NewService(runtime), reviewer, rootID, customer, cases[0].business, cases[1].business)

	// Final reconciliation: operational COD balances close; journals balance.
	type closing struct {
		Code string `db:"code"`
		Net  int64  `db:"net"`
	}
	var balances []closing
	if err := db.Select(&balances, `SELECT a.account_code AS code,
		sum(CASE WHEN p.side='credit' THEN p.amount_minor ELSE -p.amount_minor END)::bigint AS net
		FROM financial_postings p JOIN financial_accounts a ON a.id=p.account_id JOIN financial_journals j ON j.id=p.journal_id
		WHERE j.status='posted' AND a.account_code IN ('qa_customer_receipts','platform_commission_clearing',
			'merchant_payable_liability','rider_payable_liability','payout_clearing_liability',
			'cod_collection_clearing','rider_cash_receivable','merchant_fulfillment_cost')
		GROUP BY a.account_code`); err != nil {
		t.Fatal(err)
	}
	zeroAccounts := map[string]bool{"qa_customer_receipts": true, "platform_commission_clearing": true,
		"merchant_payable_liability": true, "rider_payable_liability": true, "payout_clearing_liability": true,
		"cod_collection_clearing": true, "rider_cash_receivable": true}
	for _, account := range balances {
		if zeroAccounts[account.Code] && account.Net != 0 {
			t.Fatalf("closing %s=%d must be zero", account.Code, account.Net)
		}
	}
	var imbalance int
	if err := db.Get(&imbalance, `SELECT count(*) FROM (
		SELECT p.journal_id FROM financial_postings p JOIN financial_journals j ON j.id=p.journal_id WHERE j.status='posted'
		GROUP BY p.journal_id HAVING sum(CASE WHEN p.side='credit' THEN p.amount_minor ELSE -p.amount_minor END)<>0) x`); err != nil || imbalance != 0 {
		t.Fatalf("journal imbalance=%d: %v", imbalance, err)
	}
	var summary struct {
		Collected, Verified, Outstanding int64
	}
	if err := db.QueryRow(`SELECT
		COALESCE((SELECT sum(amount_minor) FROM cod_collections WHERE rider_user_id=$1),0),
		COALESCE((SELECT sum(amount_minor) FROM cod_remittances WHERE rider_user_id=$1 AND state='verified'),0),
		COALESCE((SELECT sum(amount_minor) FROM cod_collections WHERE rider_user_id=$1),0)
		- COALESCE((SELECT sum(amount_minor) FROM cod_remittances WHERE rider_user_id=$1 AND state='verified'),0)`, rider).
		Scan(&summary.Collected, &summary.Verified, &summary.Outstanding); err != nil {
		t.Fatal(err)
	}
	if summary.Collected != 45000 || summary.Verified != 45000 || summary.Outstanding != 0 {
		t.Fatalf("rider cash collected=%d verified=%d outstanding=%d", summary.Collected, summary.Verified, summary.Outstanding)
	}

	// Unsupported COD refund behaviour stays fail-closed.
	refundReq := httptest.NewRequest(http.MethodPost, "/refunds", strings.NewReader(`{"amount_minor":1000,"reason_code":"other"}`))
	refundReq.SetPathValue("id", cases[0].order)
	refundReq.Header.Set("Idempotency-Key", uuid.NewString())
	refundRec := httptest.NewRecorder()
	paySvc.RequestRefund(refundRec, refundReq, customer)
	if refundRec.Code != http.StatusConflict || !strings.Contains(refundRec.Body.String(), "REFUND_NOT_ELIGIBLE") {
		t.Fatalf("COD refund must fail closed: %d %s", refundRec.Code, refundRec.Body.String())
	}

	// Operational obligation report.
	reportIdentity := struct {
		Reference string `db:"reference_code"`
		Business  string `db:"business_id"`
		Date      string `db:"obligation_date"`
	}{}
	if err := db.Get(&reportIdentity, `SELECT o.reference_code,o.business_id::text,
		to_char(ob.created_at AT TIME ZONE 'Asia/Kolkata','YYYY-MM-DD') AS obligation_date
		FROM customer_orders o JOIN cod_obligations ob ON ob.order_id=o.id WHERE o.id=$1`, cases[0].order); err != nil {
		t.Fatal(err)
	}
	report := httptest.NewRecorder()
	stage3ops.NewService(db).ExportCAReportCSV(report, httptest.NewRequest(http.MethodGet,
		"/?type=cod_obligations&scope=synthetic_only&business_id="+reportIdentity.Business+
			"&date_from="+reportIdentity.Date+"&date_to="+reportIdentity.Date, nil), creator)
	if report.Code != http.StatusOK {
		t.Fatalf("COD obligations export: %d %s", report.Code, report.Body.String())
	}
	wantLine := strings.Join([]string{reportIdentity.Reference, cases[0].order, reportIdentity.Business, reportIdentity.Date,
		"collected", fmt.Sprint(cases[0].wantTotal), "0", fmt.Sprint(cases[0].wantTotal), fmt.Sprint(cases[0].wantTotal)}, ",")
	if !strings.Contains(report.Body.String(), wantLine) {
		t.Fatalf("COD obligations row missing:\nwant %s\ngot %s", wantLine, report.Body.String())
	}
	cancelReport := httptest.NewRecorder()
	stage3ops.NewService(db).ExportCAReportCSV(cancelReport, httptest.NewRequest(http.MethodGet,
		"/?type=cod_obligations&scope=synthetic_only&business_id="+cancelCase.business, nil), creator)
	if cancelReport.Code != http.StatusOK || !strings.Contains(cancelReport.Body.String(), "due,") {
		t.Fatalf("cancelled obligation report: %d %s", cancelReport.Code, cancelReport.Body.String())
	}
	var cancelledRowOperational int64
	for _, line := range strings.Split(strings.TrimSpace(cancelReport.Body.String()), "\n")[1:] {
		fields := strings.Split(line, ",")
		if len(fields) >= 7 && fields[0] != "" {
			if value, err := parseMinor(fields[6]); err == nil {
				cancelledRowOperational = value
			}
		}
	}
	if cancelledRowOperational != 0 {
		t.Fatalf("cancelled operational due=%d must be zero", cancelledRowOperational)
	}

	// Disabled-gate behaviour: synthetic COD switch off stops cash entry points.
	if _, err := db.Exec(`UPDATE financial_feature_config SET sandbox_cod_enabled=false, updated_by=$1,
		change_reason='Mixed-order disabled-gate check' WHERE singleton=true`, rootID); err != nil {
		t.Fatal(err)
	}
	summaryRec := httptest.NewRecorder()
	cash.RiderSummary(summaryRec, httptest.NewRequest(http.MethodGet, "/", nil), rider)
	if summaryRec.Code != http.StatusServiceUnavailable {
		t.Fatalf("disabled rider summary: %d %s", summaryRec.Code, summaryRec.Body.String())
	}
	disabledSubmit := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(mustJSON(map[string]any{"amount_minor": 1, "submission_reference": "disabled"})))
	disabledSubmit.Header.Set("Idempotency-Key", uuid.NewString())
	disabledRec := httptest.NewRecorder()
	cash.SubmitRemittance(disabledRec, disabledSubmit, rider)
	if disabledRec.Code != http.StatusServiceUnavailable {
		t.Fatalf("disabled remittance submission: %d %s", disabledRec.Code, disabledRec.Body.String())
	}
	disabledReview := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"decision":"verify","reason":"Disabled gate review attempt"}`))
	disabledReview.SetPathValue("remittanceId", remA)
	disabledReviewRec := httptest.NewRecorder()
	cash.ReviewRemittance(disabledReviewRec, disabledReview, reviewer)
	if disabledReviewRec.Code != http.StatusServiceUnavailable {
		t.Fatalf("disabled remittance review: %d %s", disabledReviewRec.Code, disabledReviewRec.Body.String())
	}
	// Settlement draft remains available under the settlement sandbox switch;
	// an already-claimed payable is refused as allocated.
	disabledDraft := draftMixedSettlement(t, mfSvc, creator, cases[0].payable)
	if disabledDraft.Code != http.StatusConflict {
		t.Fatalf("disabled settlement draft: %d %s", disabledDraft.Code, disabledDraft.Body.String())
	}
	if _, err := db.Exec(`UPDATE financial_feature_config SET sandbox_cod_enabled=true, updated_by=$1,
		change_reason='Mixed-order disabled-gate restore' WHERE singleton=true`, rootID); err != nil {
		t.Fatal(err)
	}
	for _, live := range []string{"upi_enabled", "cod_enabled", "merchant_settlement_enabled", "payout_enabled", "real_money_enabled", "statutory_tax_enabled", "statutory_billing_enabled"} {
		var on bool
		if err := db.Get(&on, `SELECT `+live+` FROM financial_feature_config WHERE singleton=true`); err != nil || on {
			t.Fatalf("live gate %s re-enabled: on=%v %v", live, on, err)
		}
	}

	// Two independent settlement approvals compete for the remaining ₹880.
	// Each claimant needs ₹500, so the losing transaction must roll back any
	// reservation it makes for the residual ₹380.
	var contenders []string
	for range 2 {
		contender := provisionReferenceRider(t, db, rootID)
		var policy string
		if err := db.QueryRow(`INSERT INTO rider_compensation_policies(policy_key,version,fixed_amount_minor,effective_from,status,is_synthetic)
			VALUES($1,1,50000,now()-interval '1 hour','active',true) RETURNING id::text`, "qa-treasury-"+contender).Scan(&policy); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO rider_earning_entries(rider_user_id,policy_id,policy_version,amount_minor,
			entry_type,source_event,idempotency_key,effective_at)
			VALUES($1,$2,1,50000,'bonus','qa_treasury_concurrency',$3,now())`, contender, policy, uuid.NewString()); err != nil {
			t.Fatal(err)
		}
		batch, err := payoutSvc.CreateRiderSettlementBatch(ctx, contender, today, today, creator)
		if err != nil {
			t.Fatal(err)
		}
		contenders = append(contenders, batch.ID)
	}
	barrier, err := db.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer barrier.Rollback()
	var pid int
	if err := barrier.Get(&pid, "SELECT pg_backend_pid()"); err != nil {
		t.Fatal(err)
	}
	if _, err := barrier.Exec("SELECT pg_advisory_xact_lock(84000001)"); err != nil {
		t.Fatal(err)
	}
	type reservationResult struct {
		batch string
		err   error
	}
	outcomes := make(chan reservationResult, 2)
	for _, batch := range contenders {
		go func() {
			outcomes <- reservationResult{batch, payoutSvc.ApproveRiderSettlementBatch(ctx, batch, reviewer, "Concurrent treasury acceptance")}
		}()
	}
	waitCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	waitForAccountingBlock(t, waitCtx, db, pid)
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		var blocked int
		if err := db.GetContext(waitCtx, &blocked, `SELECT count(*) FROM pg_stat_activity
			WHERE datname=current_database() AND wait_event_type='Lock' AND wait_event='advisory'
				AND query LIKE 'UPDATE rider_settlement_batches%'`); err != nil {
			t.Fatal(err)
		}
		if blocked == 2 {
			break
		}
		select {
		case <-waitCtx.Done():
			t.Fatalf("expected both approvals waiting in PostgreSQL, observed %d", blocked)
		case <-tick.C:
		}
	}
	if err := barrier.Commit(); err != nil {
		t.Fatal(err)
	}
	winner, loser := "", ""
	for range 2 {
		outcome := <-outcomes
		if outcome.err == nil {
			winner = outcome.batch
		} else if strings.Contains(outcome.err.Error(), "INSUFFICIENT_TREASURY_FUNDING") {
			loser = outcome.batch
		} else {
			t.Fatalf("concurrent approval: %v", outcome.err)
		}
	}
	if winner == "" || loser == "" {
		t.Fatalf("expected one approval and one rejection, winner=%s loser=%s", winner, loser)
	}
	var failed int
	if err := db.Get(&failed, `SELECT count(*) FROM qa_rider_treasury_reservations WHERE batch_id=$1`, loser); err != nil || failed != 0 {
		t.Fatalf("losing approval retained %d treasury reservations: %v", failed, err)
	}
	assertTreasury(fund, 100000, 38000, 50000, 12000)
	treasury("request-release", creator, winner, "", 0, http.StatusOK)
	treasury("approve-release", reviewer, winner, "", 0, http.StatusOK)
	assertTreasury(fund, 100000, 88000, 0, 12000)
	production := payouts.NewService(db, payouts.NewIsolatedQAPayoutProvider(nil), "production")
	if _, err := production.ExecutePayoutTransfer(ctx, transfer, simulator); !errors.Is(err, payouts.ErrRealMoneyPayoutDisabled) {
		t.Fatalf("synthetic treasury did not fail closed in production: %v", err)
	}
	t.Logf("treasury concurrency: PostgreSQL lock observed; one 50000-paise reservation; failed contender left zero rows")

	t.Logf("mixed-order COD accepted: collected=45000 remittances=%s/30000 %s/15000 funded=%d A=%d B=%d C=%d rider_earnings=12000",
		remA, remB, poolTotal, cases[0].payableAmt, cases[1].payableAmt, cases[2].payableAmt)
}

func verifyMixedCODTaskDReports(t *testing.T, reports *stage3ops.Service, reviewer, owner, outsider, business, otherBusiness string) {
	t.Helper()
	t.Setenv("APP_ENV", "qa")
	type reportPage struct {
		Data struct {
			Headers []string   `json:"headers"`
			Rows    [][]string `json:"rows"`
		} `json:"data"`
	}
	read := func(rec *httptest.ResponseRecorder) reportPage {
		t.Helper()
		var page reportPage
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &page) != nil {
			t.Fatalf("report failed: %d %s", rec.Code, rec.Body.String())
		}
		return page
	}
	for _, check := range []struct {
		kind, col, scope string
		want             int64
	}{
		{"rider_treasury", "verified_minor", "synthetic_only", 100000},
		{"rider_treasury", "available_minor", "synthetic_only", 88000},
		{"rider_treasury", "reserved_minor", "synthetic_only", 0},
		{"rider_treasury", "executed_minor", "synthetic_only", 12000},
		{"cod_settlement_funding", "amount_minor", "synthetic_only", 35108},
		{"cod_cash_movements", "collected_minor", "synthetic_only", 45000},
		{"cod_cash_movements", "verified_remitted_minor", "synthetic_only", 45000},
		{"cod_cash_movements", "rider_cash_movement_minor", "synthetic_only", 0},
		{"merchant_payables", "outstanding_minor", "synthetic_only", 0},
		{"statutory_reconciliation", "difference_minor", "combined", 0},
	} {
		req := httptest.NewRequest(http.MethodGet, "/?type="+check.kind+"&scope="+check.scope, nil)
		rec := httptest.NewRecorder()
		reports.GetCAReportRows(rec, req, reviewer)
		page := read(rec)
		var sum int64
		found := false
		known := 0
		for index, column := range page.Data.Headers {
			if column != check.col {
				continue
			}
			found = true
			for _, row := range page.Data.Rows {
				if row[index] == "" {
					continue
				}
				n, err := strconv.ParseInt(row[index], 10, 64)
				if err != nil {
					t.Fatal(err)
				}
				known++
				if check.kind == "statutory_reconciliation" && n != 0 {
					t.Fatalf("statutory difference %s=%d", row[0], n)
				}
				sum += n
			}
		}
		if !found || known == 0 || sum != check.want {
			t.Fatalf("%s %s=%d, want %d (%d rows)", check.kind, check.col, sum, check.want, len(page.Data.Rows))
		}
	}
	for _, check := range []string{"order_contribution", "category_contribution", "recognized_income_expense", "statutory_ledger", "refunds", "payment_attempts", "rider_treasury_history", "rider_settlements", "accounting_exceptions", "merchant_recovery_offsets", "reconciliation_balances", "merchant_settlements"} {
		rec := httptest.NewRecorder()
		reports.GetCAReportRows(rec, httptest.NewRequest(http.MethodGet, "/?scope=combined&type="+check, nil), reviewer)
		read(rec)
	}
	for _, format := range []string{"rows", "csv", "xlsx"} {
		req := httptest.NewRequest(http.MethodGet, "/?type=merchant_payables&business_id="+otherBusiness, nil)
		denied := httptest.NewRecorder()
		reports.MerchantCAReport(denied, req, outsider, business, format)
		if denied.Code != 404 {
			t.Fatalf("outsider %s: %d", format, denied.Code)
		}
		rec := httptest.NewRecorder()
		reports.MerchantCAReport(rec, req, owner, business, format)
		if rec.Code != 200 {
			t.Fatalf("owner %s: %d %s", format, rec.Code, rec.Body.String())
		}
		if format == "rows" {
			page := read(rec)
			if len(page.Data.Rows) != 1 || page.Data.Rows[0][2] != business {
				t.Fatalf("merchant path failed to constrain scope: %v", page.Data.Rows)
			}
		}
	}
}

func committedCODWorkerEvidence(t *testing.T, db *database.DB) []string {
	t.Helper()
	var evidence []string
	if err := db.Select(&evidence, `SELECT jsonb_build_object('order',o.id,
		'state',e.processing_state,'retry_at',e.next_attempt_at,'db_clock',clock_timestamp(),
		'failure',e.last_failure_code,'attempts',e.attempts,'cod_policy',p.commercial_policy_id IS NOT NULL,
		'invoice',EXISTS(SELECT 1 FROM billing_documents d WHERE d.order_id=o.id AND d.issuer_type='merchant'
			AND d.document_type='tax_invoice' AND d.status='issued'),
		'rider_journal',EXISTS(SELECT 1 FROM rider_earning_entries x
			JOIN rider_earning_financial_mappings m ON m.earning_entry_id=x.id
			JOIN financial_journals j ON j.id=m.financial_journal_id AND j.status='posted'
			WHERE x.order_id=o.id),
		'allocation_lines',(SELECT count(*) FROM public.system_receipt_allocation_lines(o.id)))::text
		FROM customer_orders o LEFT JOIN qa_fulfillment_accounting_events e ON e.order_id=o.id
		LEFT JOIN order_tax_snapshots s ON s.order_id=o.id
		LEFT JOIN checkout_commercial_terms c ON c.checkout_tax_snapshot_id=s.quote_snapshot_id
		LEFT JOIN qa_cod_accounting_policies p ON p.commercial_policy_id=c.commercial_commission_policy_id
		WHERE o.payment_method='cash_on_delivery' AND o.status='delivered' ORDER BY o.id`); err != nil {
		t.Fatal(err)
	}
	return evidence
}

func verifyUncommittedCODIntake(t *testing.T, db, runtime *database.DB, deliver func(), orderIDs []string) {
	t.Helper()
	if _, err := db.Exec(`CREATE FUNCTION qa_inject_future_created_timestamp() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN NEW.next_attempt_at:=clock_timestamp()+interval '1 hour'; RETURN NEW; END $$;
		CREATE TRIGGER aa_qa_inject_future_created_timestamp BEFORE INSERT ON qa_fulfillment_accounting_events
		FOR EACH ROW EXECUTE FUNCTION qa_inject_future_created_timestamp();
		CREATE FUNCTION qa_pause_accounting_intake() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN PERFORM pg_advisory_xact_lock(85000002); RETURN NEW; END $$;
		CREATE TRIGGER qa_pause_accounting_intake AFTER INSERT ON qa_fulfillment_accounting_events
		FOR EACH ROW EXECUTE FUNCTION qa_pause_accounting_intake()`); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	barrier, err := db.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer barrier.Rollback()
	var pid int
	if err := barrier.Get(&pid, "SELECT pg_backend_pid()"); err != nil {
		t.Fatal(err)
	}
	if _, err := barrier.Exec("SELECT pg_advisory_xact_lock(85000002)"); err != nil {
		t.Fatal(err)
	}
	// Drain any pre-existing accounting events from earlier test packages
	// so the assertions below are not contaminated by residual events.
	var drainOutcome string
	for i := 0; i < 5; i++ {
		drainOutcome, err = merchantfinance.ProcessAccountingEvent(ctx, runtime)
		if err != nil || drainOutcome == "idle" {
			break
		}
	}
	done := make(chan struct{})
	go func() { defer close(done); deliver() }()
	waitForAccountingBlock(t, ctx, db, pid)
	var count int
	if err := db.GetContext(ctx, &count, "SELECT count(*) FROM qa_fulfillment_accounting_events WHERE order_id IN ($1,$2,$3)", orderIDs[0], orderIDs[1], orderIDs[2]); err != nil || count != 0 {
		t.Fatalf("uncommitted handover exposed %d worker events: %v", count, err)
	}
	if outcome, err := merchantfinance.ProcessAccountingEvent(ctx, runtime); err != nil || outcome != "idle" {
		t.Fatalf("worker processed uncommitted handover event: %s %v", outcome, err)
	}
	if err := barrier.Commit(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal("handover did not commit after releasing the test barrier")
	}
if err := db.GetContext(ctx, &count, `SELECT count(*) FROM qa_fulfillment_accounting_events
    WHERE processing_state='pending' AND next_attempt_at='1970-01-01 00:00:00+00' AND order_id IN ($1,$2,$3)`, orderIDs[0], orderIDs[1], orderIDs[2]); err != nil || count != 1 {
		state, workerErr := merchantfinance.ProcessAccountingEvent(ctx, runtime)
		t.Fatalf("handover commit exposed %d immediately ready worker events: %v; worker=%s %v", count, err, state, workerErr)
	}
	t.Log("worker could not see the handover event before commit; after commit the injected future timestamp did not postpone intake")
}

func verifyCODWorkerRestart(t *testing.T, db, runtime *database.DB) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	done := make(chan struct{})
	go func() {
		defer close(done)
		merchantfinance.RunAccountingWorker(ctx, runtime, "qa")
	}()
	defer func() {
		cancel()
		<-done
	}()
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	for {
		var recognized int
		if err := db.GetContext(ctx, &recognized, `SELECT count(*) FROM qa_fulfillment_accounting_events
			WHERE processing_state='merchant_posted'`); err != nil {
			t.Fatalf("observe restarted accounting worker: %v", err)
		}
		if recognized == 1 {
			t.Log("restarted accounting worker loop recognized committed work using a fresh connection pool")
			return
		}
		select {
		case <-ctx.Done():
			t.Fatal("restarted accounting worker did not recognize the pending event")
		case <-tick.C:
		}
	}
}

func scheduleCODWorker(t *testing.T, db *database.DB, order string, future bool) {
	t.Helper()
	tx, err := db.BeginTxx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec("SET LOCAL ROLE abashyaka_accounting_writer"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`UPDATE qa_fulfillment_accounting_events SET next_attempt_at=clock_timestamp()
		+ CASE WHEN $2 THEN interval '1 hour' ELSE interval '-1 hour' END
		WHERE processing_state='pending' AND ($1='' OR order_id=NULLIF($1,'')::uuid)`, order, future); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func verifyCODWorkerScheduling(t *testing.T, db, runtime *database.DB, order string) {
	t.Helper()
	ctx := context.Background()
	var pending int
	if err := db.Get(&pending, "SELECT count(*) FROM qa_fulfillment_accounting_events WHERE processing_state='pending'"); err != nil || pending != 3 {
		t.Fatalf("expected three committed COD events, observed %d: %v", pending, err)
	}
	scheduleCODWorker(t, db, "", true)
	if outcome, err := merchantfinance.ProcessAccountingEvent(ctx, runtime); err != nil || outcome != "idle" {
		t.Fatalf("worker processed future events: %s %v", outcome, err)
	}
	scheduling, err := db.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer scheduling.Rollback()
	if _, err := scheduling.Exec("SET LOCAL ROLE abashyaka_accounting_writer"); err != nil {
		t.Fatal(err)
	}
	if _, err := scheduling.Exec("UPDATE qa_fulfillment_accounting_events SET next_attempt_at=clock_timestamp()-interval '1 hour' WHERE order_id=$1", order); err != nil {
		t.Fatal(err)
	}
	if outcome, err := merchantfinance.ProcessAccountingEvent(ctx, runtime); err != nil || outcome != "idle" {
		t.Fatalf("worker saw uncommitted eligibility: %s %v", outcome, err)
	}
	if err := scheduling.Commit(); err != nil {
		t.Fatal(err)
	}
	expectedAttempts := 0
	if os.Getenv("TEST_QA_INJECT_WORKER_RETRY") == "1" {
		if _, err := db.Exec(`CREATE SEQUENCE qa_cod_recognition_retry_probe;
			GRANT USAGE ON SEQUENCE qa_cod_recognition_retry_probe TO abashyaka_accounting_writer;
			CREATE FUNCTION qa_abort_first_cod_snapshot() RETURNS trigger LANGUAGE plpgsql AS $$
			BEGIN
				IF nextval('public.qa_cod_recognition_retry_probe')=1 THEN
					RAISE EXCEPTION 'injected COD recognition error';
				END IF;
				RETURN NEW;
			END $$;
			CREATE TRIGGER qa_abort_cod_snapshot AFTER INSERT ON merchant_payable_snapshots
				FOR EACH ROW EXECUTE FUNCTION qa_abort_first_cod_snapshot()`); err != nil {
			t.Fatal(err)
		}
		if outcome, err := merchantfinance.ProcessAccountingEvent(ctx, runtime); err != nil || outcome != "deferred" {
			t.Fatalf("recognition retry was not scheduled: %s %v", outcome, err)
		}
		var retryDeferred bool
		if err := db.Get(&retryDeferred, `SELECT processing_state='pending' AND attempts=1 AND last_failure_code='database_P0001'
			AND next_attempt_at>clock_timestamp() FROM qa_fulfillment_accounting_events WHERE order_id=$1`, order); err != nil || !retryDeferred {
			t.Fatalf("missing durable future retry: %t %v", retryDeferred, err)
		}
		if outcome, err := merchantfinance.ProcessAccountingEvent(ctx, runtime); err != nil || outcome != "idle" {
			t.Fatalf("worker ignored the scheduled retry: %s %v", outcome, err)
		}
		scheduleCODWorker(t, db, order, false)
		expectedAttempts = 1
		t.Log("worker persisted a future retry after the injected recognition error and left it idle until eligible")
	}
	recognition, err := runtime.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer recognition.Rollback()
	if outcome, err := merchantfinance.ProcessAccountingEvent(ctx, recognition); err != nil || outcome != "merchant_posted" {
		t.Fatalf("eligible COD recognition: %s %v", outcome, err)
	}
	var ready bool
	if err := recognition.Get(&ready, `SELECT next_attempt_at='1970-01-01 00:00:00+00'
		FROM qa_fulfillment_accounting_events WHERE order_id=$1`, order); err != nil || !ready {
		t.Fatalf("recognition did not queue its next stage without clock delay: %t %v", ready, err)
	}
	if outcome, err := merchantfinance.ProcessAccountingEvent(ctx, runtime); err != nil || outcome != "idle" {
		t.Fatalf("competing worker ignored the order lock: %s %v", outcome, err)
	}
	if err := recognition.Rollback(); err != nil {
		t.Fatal(err)
	}
	var eligible bool
	var journals int
	if err := db.QueryRow(`SELECT processing_state='pending' AND attempts=$2 AND next_attempt_at<=clock_timestamp(),
		(SELECT count(*) FROM financial_journals WHERE source_type='merchant_payable_accrual' AND source_id=$1::uuid::text)
		FROM qa_fulfillment_accounting_events WHERE order_id=$1`, order, expectedAttempts).Scan(&eligible, &journals); err != nil || !eligible || journals != 0 {
		t.Fatalf("recognition rollback eligible=%t journals=%d: %v", eligible, journals, err)
	}
	t.Log("worker ignored future and uncommitted eligibility, skipped a locked order, and preserved the eligible event after recognition rollback")
}

func verifyAttributedApprovalRace(t *testing.T, db *database.DB, batch, order, unrelatedOrder, remittance string, approve func() *httptest.ResponseRecorder) {
	t.Helper()
	var unrelatedCollection string
	if err := db.Get(&unrelatedCollection, "SELECT id::text FROM cod_collections WHERE order_id=$1", unrelatedOrder); err != nil {
		t.Fatal(err)
	}
	for _, attempt := range []struct{ source, collection, errorText string }{
		{uuid.NewString(), "", "restricted order-level attribution"},
		{remittance, unrelatedCollection, "full verified attribution for this order"},
	} {
		if _, err := db.Exec(`INSERT INTO merchant_settlement_funding_allocations
			(batch_id,funding_type,funding_source_id,amount_minor,currency,cod_collection_id)
			VALUES($1,'verified_cod_remittance',$2,1,'INR',NULLIF($3,'')::uuid)`, batch, attempt.source, attempt.collection); err == nil || !strings.Contains(err.Error(), attempt.errorText) {
			t.Fatalf("invalid COD funding was not rejected by scope guard: %v", err)
		}
	}
	fundingSnapshot := func() (string, string) {
		t.Helper()
		var attribution, balance string
		if err := db.QueryRow(`SELECT
			md5(string_agg(row_to_json(a)::text,',' ORDER BY a.remittance_id)),
			COALESCE(sum(a.amount_minor-COALESCE((SELECT sum(f.amount_minor)
				FROM merchant_settlement_reserved_funding f
				WHERE f.cod_collection_id=a.collection_id AND f.funding_source_id=a.remittance_id),0)),0)::text
			FROM qa_cod_remittance_attributions a JOIN cod_collections c ON c.id=a.collection_id
			WHERE c.order_id=$1`, order).Scan(&attribution, &balance); err != nil {
			t.Fatal(err)
		}
		return attribution, balance
	}
	beforeHash, beforeAvailable := fundingSnapshot()
	if _, err := db.Exec(`CREATE SEQUENCE qa_cod_approval_fault_observed;
		GRANT USAGE ON SEQUENCE qa_cod_approval_fault_observed TO abashyaka_api;
		CREATE FUNCTION qa_abort_first_attributed_approval() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF NEW.status='approved' AND EXISTS (
				SELECT 1 FROM merchant_settlement_funding_allocations f WHERE f.batch_id=NEW.id AND f.cod_collection_id IS NOT NULL
			) AND nextval('qa_cod_approval_fault_observed')=1 THEN
				RAISE EXCEPTION 'injected failure after attributed funding reservation';
			END IF;
			RETURN NEW;
		END $$;
		CREATE TRIGGER qa_abort_attributed_approval AFTER UPDATE OF status ON merchant_settlement_batches
			FOR EACH ROW EXECUTE FUNCTION qa_abort_first_attributed_approval()`); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := db.Exec(`DROP TRIGGER IF EXISTS qa_abort_attributed_approval ON merchant_settlement_batches;
			DROP FUNCTION IF EXISTS qa_abort_first_attributed_approval();
			DROP SEQUENCE IF EXISTS qa_cod_approval_fault_observed`); err != nil {
			t.Errorf("clean up approval fault fixture: %v", err)
		}
	}()
	if rec := approve(); rec.Code != http.StatusInternalServerError {
		t.Fatalf("fault-injected approval: %d %s", rec.Code, rec.Body.String())
	}
	var observed bool
	var state string
	var reservations, journals, approvals int
	if err := db.QueryRow(`SELECT b.status,
		(SELECT is_called FROM qa_cod_approval_fault_observed),
		(SELECT count(*) FROM merchant_settlement_funding_allocations WHERE batch_id=b.id),
		(SELECT count(*) FROM financial_journals WHERE source_type='merchant_settlement_simulation' AND source_id=b.id::text),
		(SELECT count(*) FROM merchant_settlement_events WHERE batch_id=b.id AND event_type='approved')
		FROM merchant_settlement_batches b WHERE b.id=$1`, batch).
		Scan(&state, &observed, &reservations, &journals, &approvals); err != nil || !observed ||
		state != "reviewed" || reservations != 0 || journals != 0 || approvals != 0 {
		t.Fatalf("rollback state=%s observed=%t reservations=%d journals=%d approvals=%d: %v", state, observed, reservations, journals, approvals, err)
	}
	if hash, available := fundingSnapshot(); hash != beforeHash || available != beforeAvailable {
		t.Fatalf("rollback altered attribution checksum or available funding, before=%s after=%s", beforeAvailable, available)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	barrier, err := db.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer barrier.Rollback()
	var pid int
	if err := barrier.Get(&pid, "SELECT pg_backend_pid()"); err != nil {
		t.Fatal(err)
	}
	if _, err := barrier.Exec("SELECT id FROM merchant_settlement_batches WHERE id=$1 FOR UPDATE", batch); err != nil {
		t.Fatal(err)
	}
	results := make(chan int, 2)
	for range 2 {
		go func() { results <- approve().Code }()
	}
	waitForAccountingBlock(t, ctx, db, pid)
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		var blocked int
		if err := db.GetContext(ctx, &blocked, `SELECT count(*) FROM pg_stat_activity
			WHERE datname=current_database() AND wait_event_type='Lock'
			  AND query LIKE 'SELECT business_id::text,funding_mode,status,created_by::text,simulated_net_minor FROM merchant_settlement_batches%'`); err != nil {
			t.Fatal(err)
		}
		if blocked == 2 {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatalf("expected two PostgreSQL approvals blocked on batch, observed %d", blocked)
		case <-tick.C:
		}
	}
	if err := barrier.Commit(); err != nil {
		t.Fatal(err)
	}
	a, b := <-results, <-results
	if !((a == 200 && b == 409) || (a == 409 && b == 200)) {
		t.Fatalf("competing approval statuses %d %d", a, b)
	}
	var reserved int64
	if err := db.QueryRow(`SELECT count(*),sum(amount_minor) FROM merchant_settlement_funding_allocations WHERE batch_id=$1`, batch).
		Scan(&reservations, &reserved); err != nil || reservations != 2 || reserved != 11702 {
		t.Fatalf("winning approval rows=%d reserved=%d: %v", reservations, reserved, err)
	}
	if hash, available := fundingSnapshot(); hash != beforeHash || available != "3298" {
		t.Fatalf("approval changed attribution history or reserved wrong balance, remaining=%s", available)
	}
	t.Logf("attributed approval rollback: state=%s rows=%d journals=%d balance=%s; blocked approvals %d/%d, reserved=%d", state, 0, journals, beforeAvailable, a, b, reserved)
}

func riderTreasuryAction(t *testing.T, svc *payouts.Service, action, actor, target, reference string, amount int64, want int) string {
	t.Helper()
	data := map[string]any{"reference": reference, "amount_minor": amount, "reason": "Isolated synthetic treasury acceptance"}
	if target != "" {
		data["target_id"] = target
	}
	rec := httptest.NewRecorder()
	svc.TreasuryAction(rec, httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(mustJSON(data))), actor, action)
	if rec.Code != want {
		t.Fatalf("treasury action %s got %d want %d: %s", action, rec.Code, want, rec.Body.String())
	}
	var response struct{ Data struct{ ID string } }
	if want == http.StatusOK && (json.Unmarshal(rec.Body.Bytes(), &response) != nil || response.Data.ID == "") {
		t.Fatalf("missing treasury result for %s", action)
	}
	return response.Data.ID
}

func mustSandboxProvider(t *testing.T) *payments.SandboxProvider {
	t.Helper()
	provider, err := payments.NewSandboxProvider([]byte("sandbox-qa-webhook-secret-minimum-32-chars-2026"), "sandbox-qa-key-1", 5*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	return provider
}

func mustJSON(value any) []byte {
	raw, _ := json.Marshal(value)
	return raw
}

func parseMinor(value string) (int64, error) {
	var out int64
	_, err := fmt.Sscanf(strings.TrimSpace(value), "%d", &out)
	return out, err
}

func draftMixedSettlement(t *testing.T, svc *merchantfinance.Service, creator, payable string) *httptest.ResponseRecorder {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"payable_ids": []string{payable},
		"period_start": time.Now().UTC().Format(time.DateOnly), "period_end": time.Now().UTC().Format(time.DateOnly),
		"idempotency_key": uuid.NewString()})
	rec := httptest.NewRecorder()
	svc.CreateSettlement(rec, httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body)), creator)
	return rec
}
