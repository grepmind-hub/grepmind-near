package auth

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"
	"grepmind-near/backend/internal/billing"
	"grepmind-near/backend/internal/codcash"
	"grepmind-near/backend/internal/deliverydispatch"
	"grepmind-near/backend/internal/merchantfinance"
	"grepmind-near/backend/internal/operations"
	"grepmind-near/backend/internal/payments"
	"grepmind-near/backend/internal/payouts"
	"grepmind-near/backend/internal/platformfulfillment"
	"grepmind-near/backend/internal/riderearnings"
	"grepmind-near/backend/internal/stage3ops"
	"grepmind-near/backend/pkg/config"
	"grepmind-near/backend/pkg/database"
)

func openQARefundRuntimeDB(t *testing.T, db *database.DB, dsn string) *database.DB {
	t.Helper()
	// Reproduce only the pre-existing deployment privileges used by the
	// webhook, billing and ledger. Migration-owned tables keep their
	// actual ACLs and get no extra grants here.
	if _, err := db.Exec(`GRANT SELECT ON customer_orders,payment_refunds,payment_provider_events,payment_attempts,
		payment_intents,financial_journals,financial_postings,financial_accounts,financial_feature_config,
		payment_ledger_account_mappings,merchant_payable_snapshots,billing_documents,billing_invoice_series TO abashyaka_api;
		GRANT UPDATE (id) ON customer_orders,billing_documents TO abashyaka_api;
		GRANT UPDATE ON payment_refunds,payment_provider_events,financial_journals,billing_invoice_series TO abashyaka_api;
		GRANT INSERT ON payment_provider_events,payment_refund_audit_events,financial_journals,financial_postings,
		financial_audit_events,billing_documents,billing_document_lines,billing_document_audit_events,billing_invoice_series TO abashyaka_api`); err != nil {
		t.Fatal(err)
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.RuntimeParams["role"] = "abashyaka_api"
	runtimeDB := &database.DB{DB: sqlx.NewDb(stdlib.OpenDB(*cfg), "pgx")}
	t.Cleanup(func() { _ = runtimeDB.Close() })
	var role string
	var canWriteLinks, canApprovePolicy bool
	if err := runtimeDB.QueryRow(`SELECT current_user,
		has_table_privilege(current_user,'qa_full_merchant_refund_links','INSERT'),
		has_table_privilege(current_user,'qa_full_refund_policies','INSERT')`).Scan(&role, &canWriteLinks, &canApprovePolicy); err != nil || role != "abashyaka_api" || canWriteLinks || canApprovePolicy {
		t.Fatalf("unexpected runtime refund authority role=%q direct links=%t policy approval=%t err=%v", role, canWriteLinks, canApprovePolicy, err)
	}
	return runtimeDB
}

// Wait for an actual PostgreSQL lock dependency before releasing a test barrier.
func waitForAccountingBlock(t *testing.T, ctx context.Context, db *database.DB, blocker int) int {
	t.Helper()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		var pid int
		if err := db.GetContext(ctx, &pid, `SELECT COALESCE(min(pid),0) FROM pg_stat_activity
			WHERE datname=current_database() AND $1=ANY(pg_blocking_pids(pid))`, blocker); err != nil {
			t.Fatalf("observe accounting transaction blocked by %d: %v", blocker, err)
		}
		if pid != 0 {
			return pid
		}
		select {
		case <-ctx.Done():
			t.Fatalf("no accounting transaction blocked by %d: %v", blocker, ctx.Err())
		case <-ticker.C:
		}
	}
}

func verifyRecoveryOffset(t *testing.T, db *database.DB, dsn string, ops *operations.Service, pay *payments.Service,
	quoteBody []byte, business, address, customer, root, p2, p3, p4, refund, originalBatch string) {
	t.Helper()
	if _, err := db.Exec(`UPDATE customer_addresses SET delivery_locality_id='02200000-0000-4000-8000-000000000201' WHERE id=$1`, address); err != nil {
		t.Fatal(err)
	}
	call := func(handler func(http.ResponseWriter, *http.Request, string), id, body string, status int) []byte {
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		req.SetPathValue("id", id)
		req.Header.Set("Idempotency-Key", uuid.NewString())
		rec := httptest.NewRecorder()
		handler(rec, req, customer)
		if rec.Code != status {
			t.Fatalf("recovery offset order step: %d %s", rec.Code, rec.Body.String())
		}
		return rec.Body.Bytes()
	}
	var quote struct {
		Data struct {
			ID string `json:"quote_id"`
		}
	}
	if err := json.Unmarshal(call(ops.CreateCheckoutQuote, business, string(quoteBody), http.StatusCreated), &quote); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]string{"order_type": "food_delivery", "fulfillment_type": "delivery",
		"checkout_quote_id": quote.Data.ID, "payment_method": "upi"})
	var order struct{ Data struct{ ID string } }
	if err := json.Unmarshal(call(ops.CreateOrder, business, string(body), http.StatusCreated), &order); err != nil {
		t.Fatal(err)
	}
	// Verify capture by the provider and complete the actual delivery services.
	for _, handler := range []func(http.ResponseWriter, *http.Request, string){pay.CreateIntent, pay.CreateSandboxSession} {
		req := httptest.NewRequest(http.MethodPost, "/", nil)
		req.SetPathValue("id", order.Data.ID)
		req.Header.Set("Idempotency-Key", uuid.NewString())
		rec := httptest.NewRecorder()
		handler(rec, req, customer)
		if rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
			t.Fatalf("second order payment: %d %s", rec.Code, rec.Body.String())
		}
	}
	call(pay.SimulatePaymentOutcome, order.Data.ID, `{"status":"succeeded"}`, http.StatusOK)
	deliverReferenceOrder(t, db, order.Data.ID, business, customer, root)
	if _, err := db.Exec(`INSERT INTO qa_worker_receipt_allocation_policies(commercial_policy_id,approval_reference)
		SELECT c.commercial_commission_policy_id,'Disposable subsequent recovery offset order'
		FROM checkout_commercial_terms c JOIN order_tax_snapshots s ON s.quote_snapshot_id=c.checkout_tax_snapshot_id
		WHERE s.order_id=$1 ON CONFLICT DO NOTHING`, order.Data.ID); err != nil {
		t.Fatal(err)
	}
	runtime := openQARefundRuntimeDB(t, db, dsn)
	for _, want := range []string{"merchant_posted", "posted"} {
		if got, err := merchantfinance.ProcessAccountingEvent(context.Background(), runtime); err != nil || got != want {
			t.Fatalf("second order worker=%s want=%s: %v", got, want, err)
		}
	}
	var target string
	var amount int64
	if err := db.QueryRow(`SELECT id::text,net_payable_minor FROM merchant_payable_snapshots WHERE order_id=$1`, order.Data.ID).Scan(&target, &amount); err != nil || amount != 16852 {
		t.Fatalf("subsequent payable=%d: %v", amount, err)
	}
	mf := merchantfinance.NewService(db, "qa")
	request := func(amount int64, actor string, want int) string {
		body, _ := json.Marshal(map[string]any{"payable_id": target, "amount_minor": amount, "adjustment_type": "debit",
			"reason_code": "refund_review", "reason": "Disposable recovery offset acceptance", "idempotency_key": uuid.NewString(), "recovery_refund_id": refund})
		rec := httptest.NewRecorder()
		mf.RequestAdjustment(rec, httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body)), actor)
		if rec.Code != want {
			t.Fatalf("recovery offset request status=%d want=%d: %s", rec.Code, want, rec.Body.String())
		}
		var response struct{ Data struct{ ID string } }
		_ = json.Unmarshal(rec.Body.Bytes(), &response)
		return response.Data.ID
	}
	approve := func(id, actor string) int {
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"decision":"approve","reason":"Independent recovery approval"}`))
		req.SetPathValue("adjustmentId", id)
		rec := httptest.NewRecorder()
		mf.ReviewAdjustment(rec, req, actor)
		return rec.Code
	}
	request(1, customer, http.StatusForbidden)
	first := request(1000, root, http.StatusCreated)
	if approve(first, root) != http.StatusForbidden || approve(first, p2) != http.StatusOK || approve(first, p2) != http.StatusOK {
		t.Fatal("partial offset authorization or replay failed")
	}
	var remaining int64
	if err := db.Get(&remaining, "SELECT public.qa_merchant_recovery_offset_available($1,$2)", refund, target); err != nil || remaining != 1739 {
		t.Fatalf("partial recovery balance=%d: %v", remaining, err)
	}
	if excessive := request(20000, root, http.StatusCreated); approve(excessive, p2) != http.StatusConflict {
		t.Fatal("offset exceeding payable should fail")
	}
	a, b := request(1739, root, http.StatusCreated), request(1739, root, http.StatusCreated)
	results := make(chan int, 2)
	go func() { results <- approve(a, p2) }()
	go func() { results <- approve(b, p3) }()
	x, y := <-results, <-results
	if !((x == 200 && y == 409) || (x == 409 && y == 200)) {
		t.Fatalf("concurrent recovery approval codes %d,%d", x, y)
	}
	body, _ = json.Marshal(map[string]any{"order_id": order.Data.ID, "amount_minor": 14113, "funding_reference": "QA-RECOVERY-" + order.Data.ID[:8], "reason": "Disposable recovery settlement"})
	rec := httptest.NewRecorder()
	mf.CreateQAFundingPool(rec, httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body)), root, "qa")
	if rec.Code != http.StatusCreated {
		t.Fatalf("recovery settlement funding: %d %s", rec.Code, rec.Body.String())
	}
	today := time.Now().UTC().Format(time.DateOnly)
	body, _ = json.Marshal(map[string]any{"payable_ids": []string{target}, "period_start": today, "period_end": today, "idempotency_key": uuid.NewString()})
	rec = httptest.NewRecorder()
	mf.CreateSettlement(rec, httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body)), root)
	var batch struct{ Data struct{ ID string } }
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &batch) != nil || batch.Data.ID == "" {
		t.Fatalf("recovery settlement draft: %d %s", rec.Code, rec.Body.String())
	}
	for _, step := range []struct{ action, actor string }{{"review", p2}, {"approve", p3}, {"simulate", p4}, {"reconcile", p2}} {
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"reason":"Disposable recovery offset settlement"}`))
		req.SetPathValue("batchId", batch.Data.ID)
		rec := httptest.NewRecorder()
		mf.TransitionSettlement(rec, req, step.actor, step.action)
		if rec.Code != http.StatusOK {
			t.Fatalf("recovery settlement %s: %d %s", step.action, rec.Code, rec.Body.String())
		}
	}
	var state, originalState string
	var settled, actualRecovery, open, costRevenue int64
	if err := db.QueryRow(`SELECT b.status,b.simulated_net_minor,orig.status,
		(SELECT public.qa_merchant_recovery_offset_available($3,$4)),
		(SELECT sum(CASE WHEN f.side='credit' THEN f.amount_minor ELSE -f.amount_minor END)
		 FROM financial_postings f JOIN financial_accounts a ON a.id=f.account_id
		 WHERE a.account_code='merchant_payable_liability' AND f.journal_id IN
		 (p.financial_journal_id,b.financial_journal_id,(SELECT a.financial_journal_id FROM merchant_payable_adjustments a
			WHERE a.payable_id=p.id AND a.status='approved' ORDER BY a.amount_minor LIMIT 1),
		  (SELECT a.financial_journal_id FROM merchant_payable_adjustments a WHERE a.payable_id=p.id AND a.status='approved' ORDER BY a.amount_minor DESC LIMIT 1))),
		(SELECT count(*) FROM merchant_payable_adjustments a JOIN financial_postings f ON f.journal_id=a.financial_journal_id
		 JOIN financial_accounts fa ON fa.id=f.account_id WHERE a.recovery_refund_id=$3 AND fa.account_class IN ('revenue','expense'))
		FROM merchant_settlement_batches b CROSS JOIN merchant_settlement_batches orig CROSS JOIN merchant_payable_snapshots p
		WHERE b.id=$1 AND orig.id=$2 AND p.id=$4`, batch.Data.ID, originalBatch, refund, target).
		Scan(&state, &settled, &originalState, &actualRecovery, &open, &costRevenue); err != nil || state != "reconciled" || settled != 14113 ||
		originalState != "reconciled" || actualRecovery != 0 || open != 0 || costRevenue != 0 {
		t.Fatalf("recovery settlement=%s amount=%d original=%s recovery=%d payable=%d P&L postings=%d: %v", state, settled, originalState, actualRecovery, open, costRevenue, err)
	}
	t.Logf("recovery offset: collected=2739 settlement=%d outstanding recovery=%d payable=%d", settled, actualRecovery, open)
	if os.Getenv("TEST_QA_TASK_D_REPORTS") == "1" {
		verifyUPITaskDRegister(t, stage3ops.NewService(db), root, order.Data.ID, "merchant_recovery_offsets", "amount_minor", 2739)
	}
}

// qaFixturePhone returns a unique synthetic E.164 identity for disposable QA
// fixtures. Several mixed-order deliveries share one rider but need distinct
// merchant principals, so the sequence guard prevents same-nanosecond reuse.
var qaFixturePhoneSeq atomic.Int64

func qaFixturePhone(prefix string) string {
	return fmt.Sprintf("+91%s%08d%02d", prefix, time.Now().UnixNano()%100000000, qaFixturePhoneSeq.Add(1)%100)
}

// provisionReferenceRider creates one approved courier identity that several
// orders in the same acceptance run can share. Rider profile, documents,
// locality coverage and the synthetic compensation policy are rider-scoped.
func provisionReferenceRider(t *testing.T, db *database.DB, admin string) string {
	t.Helper()
	ctx := context.Background()
	const locality = "02200000-0000-4000-8000-000000000201"
	rider := uuid.NewString()
	for _, fixture := range []struct {
		query string
		args  []any
	}{
		{`INSERT INTO users(id,phone_e164,display_name,status) VALUES($1,$2,'QA Reference Rider','active')`, []any{rider, qaFixturePhone("991201")}},
		{`INSERT INTO user_roles(user_id,role) VALUES($1,'rider')`, []any{rider}},
		{`INSERT INTO rider_profiles(user_id,display_name,vehicle_type,status) VALUES($1,'QA Reference Rider','bicycle','approved')`, []any{rider}},
		{`INSERT INTO rider_profile_localities(rider_profile_id,locality_id,status) SELECT id,$2,'approved' FROM rider_profiles WHERE user_id=$1`, []any{rider, locality}},
		{`INSERT INTO rider_documents(rider_profile_id,requirement_id,bucket,object_key,content_type,size_bytes,sha256,review_status,reviewed_by,reviewed_at)
			SELECT p.id,q.id,'qa-fixture',p.id::text||'/'||q.id::text,'image/png',1,sha256(convert_to(p.id::text||q.id::text,'UTF8')),'accepted',$2,now()
			FROM rider_profiles p JOIN rider_document_requirements q ON q.is_active AND q.is_required AND q.vehicle_type IN ('any',p.vehicle_type)
			WHERE p.user_id=$1`, []any{rider, admin}},
		{`INSERT INTO rider_compensation_policies(policy_key,version,locality_id,currency,fixed_amount_minor,effective_from,status,is_synthetic)
			VALUES($1,1,$2,'INR',4000,now()-interval '1 day','active',true)`, []any{"qa-reference-" + rider, locality}},
		{`UPDATE financial_feature_config SET sandbox_rider_settlement_enabled=true,updated_by=$1,
			change_reason='Disposable reference rider posting' WHERE singleton`, []any{admin}},
	} {
		if _, err := db.ExecContext(ctx, fixture.query, fixture.args...); err != nil {
			t.Fatal(err)
		}
	}
	return rider
}

// deliverOrderWithRider drives one order through acceptance, dispatch, pickup
// verification and OTP handover using an already provisioned courier.
func deliverOrderWithRider(t *testing.T, db *database.DB, order, business, customer, admin, rider string) {
	t.Helper()
	ctx := context.Background()
	merchant := uuid.NewString()
	for _, fixture := range []struct {
		query string
		args  []any
	}{
		{`INSERT INTO users(id,phone_e164,display_name,status) VALUES($1,$2,'QA Reference Merchant','active')`, []any{merchant, qaFixturePhone("991202")}},
		{`INSERT INTO user_roles(user_id,role) VALUES($1,'merchant')`, []any{merchant}},
		{`INSERT INTO business_members(business_id,user_id,role,status) VALUES($1,$2,'manager','active')`, []any{business, merchant}},
	} {
		if _, err := db.ExecContext(ctx, fixture.query, fixture.args...); err != nil {
			t.Fatal(err)
		}
	}
	earnings := riderearnings.NewService(db, &config.Config{Env: "qa", RiderEarningsPostingEnabled: true, RiderEarningsAllowSynthetic: true})
	dispatch := deliverydispatch.NewService(db, nil, &config.Config{Env: "qa", RiderDispatchEnabled: true,
		RiderOfferTimeout: 30 * time.Second, RiderAvailabilityLease: 2 * time.Minute, JWTSecret: "disposable-reference-order"}, earnings.RecordCompletionTx)
	var isCOD bool
	if err := db.Get(&isCOD, `SELECT payment_method='cash_on_delivery' FROM customer_orders WHERE id=$1`, order); err != nil {
		t.Fatal(err)
	}
	if isCOD {
		dispatch.SetCODCollectionRecorder(codcash.NewService(db, true).RecordCollectionTx)
	}
	partner := platformfulfillment.NewService(db)
	var job, offer string
	call := func(label, actor, body string, handler func(http.ResponseWriter, *http.Request, string)) []byte {
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		req.SetPathValue("orderId", order)
		req.SetPathValue("id", order)
		req.SetPathValue("businessId", business)
		req.SetPathValue("jobId", job)
		req.SetPathValue("offerId", offer)
		rec := httptest.NewRecorder()
		handler(rec, req, actor)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: HTTP %d %s", label, rec.Code, rec.Body.String())
		}
		return rec.Body.Bytes()
	}
	call("rider availability", rider, `{"online":true}`, dispatch.SetAvailability)
	call("merchant accept", merchant, "", partner.Accept)
	call("merchant prepare", merchant, "", partner.Prepare)
	if err := dispatch.Process(ctx); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `SELECT j.id::text,o.id::text FROM delivery_jobs j JOIN delivery_offers o ON o.job_id=j.id
		WHERE j.order_id=$1 AND o.rider_user_id=$2 AND o.state='offered'`, order, rider).Scan(&job, &offer); err != nil {
		t.Fatal(err)
	}
	call("rider accept", rider, "{}", func(w http.ResponseWriter, r *http.Request, actor string) {
		dispatch.RespondOffer(w, r, actor, "accept")
	})
	call("merchant ready", merchant, "", partner.Ready)
	call("rider arriving", rider, `{"state":"arriving_at_pickup"}`, dispatch.RiderTransition)
	call("rider at pickup", rider, `{"state":"at_pickup"}`, dispatch.RiderTransition)
	var pickup struct {
		Data struct {
			Code string `json:"pickup_code"`
		}
	}
	if err := json.Unmarshal(call("issue pickup verification", merchant, "", dispatch.IssuePickupCode), &pickup); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]string{"code": pickup.Data.Code})
	call("verify pickup", rider, string(body), dispatch.VerifyPickup)
	call("rider en route", rider, `{"state":"en_route"}`, dispatch.RiderTransition)
	var delivery struct {
		Data struct {
			Code string `json:"delivery_code"`
		}
	}
	if err := json.Unmarshal(call("issue delivery verification", customer, "", dispatch.IssueDeliveryCode), &delivery); err != nil {
		t.Fatal(err)
	}
	body, _ = json.Marshal(map[string]any{"code": delivery.Data.Code, "confirm_cod_collection": isCOD})
	call("verify delivery", rider, string(body), dispatch.ConfirmDelivery)
}

// deliverReferenceOrder keeps the original single-order helper behaviour: a
// fresh courier is provisioned for the order and then handed the delivery.
func deliverReferenceOrder(t *testing.T, db *database.DB, order, business, customer, admin string) string {
	t.Helper()
	rider := provisionReferenceRider(t, db, admin)
	deliverOrderWithRider(t, db, order, business, customer, admin, rider)
	return rider
}

func verifyRefundAfterRuntimeAllocation(t *testing.T, db, runtime *database.DB, provider *payments.SandboxProvider, order, customer, admin, mode, key string) {
	t.Helper()
	if _, err := db.Exec(`GRANT SELECT ON users,user_roles,financial_access_grants,businesses TO abashyaka_api;
		GRANT UPDATE (id) ON users,payment_intents,payment_attempts TO abashyaka_api;
		GRANT INSERT ON payment_refunds TO abashyaka_api`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO qa_component_refund_policies(commercial_policy_id,approval_reference)
		SELECT c.commercial_commission_policy_id,'Disposable post-accounting refund acceptance'
		FROM checkout_commercial_terms c JOIN order_tax_snapshots s ON s.quote_snapshot_id=c.checkout_tax_snapshot_id
		WHERE s.order_id=$1 ON CONFLICT DO NOTHING`, order); err != nil {
		t.Fatal(err)
	}
	amount, wantDebit, wantNote, wantTCS := int64(3333), int64(2739), int64(2926), int64(14)
	if mode == "full" {
		amount, wantDebit, wantNote, wantTCS = 20500, 16852, 18000, 86
	}
	if mode == "net_full" {
		amount, wantDebit, wantNote, wantTCS = 17167, 14113, 15074, 72
	}
	if mode == "net_partial" {
		amount, wantDebit, wantNote, wantTCS = 3333, 2740, 2927, 14
	}
	svc := payments.NewServiceWithProvider(runtime, provider)
	if key == "" {
		request := httptest.NewRequest(http.MethodPost, "/refunds", strings.NewReader(fmt.Sprintf(`{"amount_minor":%d,"reason_code":"other"}`, amount)))
		request.SetPathValue("id", order)
		key = uuid.NewString()
		request.Header.Set("Idempotency-Key", key)
		result := httptest.NewRecorder()
		svc.RequestRefund(result, request, customer)
		if result.Code != http.StatusCreated {
			t.Fatalf("post-accounting refund request: %d %s", result.Code, result.Body.String())
		}
	}
	var refund, ref string
	if err := db.Get(&refund, "SELECT id::text FROM payment_refunds WHERE order_id=$1 AND idempotency_key=$2", order, key); err != nil {
		t.Fatal(err)
	}
	review := httptest.NewRequest(http.MethodPost, "/refunds/review", strings.NewReader(`{"decision":"approve","reason":"Disposable runtime refund approval"}`))
	review.SetPathValue("id", refund)
	result := httptest.NewRecorder()
	svc.ReviewRefund(result, review, admin)
	if result.Code != http.StatusOK {
		t.Fatalf("post-accounting refund approval: %d %s", result.Code, result.Body.String())
	}
	if err := db.Get(&ref, "SELECT provider_reference FROM payment_refunds WHERE id=$1", refund); err != nil {
		t.Fatal(err)
	}
	at := time.Now().UTC()
	raw, _ := json.Marshal(payments.VerifiedProviderEvent{ObjectType: "refund", Provider: "grepmind_sandbox",
		EventID: uuid.NewString(), ProviderReference: ref, Status: "succeeded", AmountMinor: amount, Currency: "INR", EventAt: at})
	for range 2 {
		req := httptest.NewRequest(http.MethodPost, "/webhooks/grepmind_sandbox", bytes.NewReader(raw))
		req.SetPathValue("provider", "grepmind_sandbox")
		req.Header.Set("X-Grepmind-Sandbox-Signature", provider.Sign(raw, at))
		result = httptest.NewRecorder()
		svc.ReceiveSandboxWebhook(result, req)
		if result.Code != http.StatusOK {
			t.Fatalf("post-accounting callback: %d %s", result.Code, result.Body.String())
		}
	}
	provider.SetRefund(payments.ProviderRefund{Reference: ref, Status: "succeeded", Currency: "INR", AmountMinor: amount})
	reconcile := httptest.NewRequest(http.MethodPost, "/refunds/reconcile", nil)
	reconcile.SetPathValue("id", refund)
	result = httptest.NewRecorder()
	svc.ReconcileSandboxRefund(result, reconcile, admin)
	if result.Code != http.StatusOK {
		t.Fatalf("post-accounting reconciliation replay: %d %s", result.Code, result.Body.String())
	}
	var reversal, note, tcs, clearing, imbalance, payableDebit int64
	if err := db.QueryRow(`SELECT count(DISTINCT j.id),max(d.grand_total_minor),max(l.components[4]),
		COALESCE(sum(p.amount_minor) FILTER (WHERE a.account_code='qa_provider_clearing' AND p.side='credit'),0),
		sum(CASE WHEN p.side='debit' THEN p.amount_minor ELSE -p.amount_minor END),
		COALESCE(sum(p.amount_minor) FILTER (WHERE a.account_code='merchant_payable_liability' AND p.side='debit'),0)
		FROM qa_component_refunds l JOIN qa_fulfillment_accounting_events e ON e.order_id=$2
			AND e.processing_state='posted' AND e.allocation_journal_id=l.allocation_journal_id
		JOIN financial_journals j ON j.id=l.journal_id AND j.status='posted'
		JOIN billing_documents d ON d.id=l.credit_note_id
		JOIN financial_postings p ON p.journal_id=j.id JOIN financial_accounts a ON a.id=p.account_id
		WHERE l.refund_id=$1`, refund, order).Scan(&reversal, &note, &tcs, &clearing, &imbalance, &payableDebit); err != nil ||
		reversal != 1 || note != wantNote || tcs != wantTCS || clearing != amount || imbalance != 0 || payableDebit != wantDebit {
		t.Fatalf("post-accounting reversal=%d note=%d TCS=%d provider=%d imbalance=%d payable debit=%d: %v",
			reversal, note, tcs, clearing, imbalance, payableDebit, err)
	}
	t.Logf("post-accounting %s refund=%d merchant credit=%d payable reversal=%d TCS=%d", mode, amount, note, payableDebit, tcs)
	if mode == "net_full" {
		var refunds, notes, withholding int64
		if err := db.QueryRow(`SELECT
			(SELECT sum(amount_minor) FROM payment_refunds WHERE order_id=$1 AND status='succeeded'),
			(SELECT sum(grand_total_minor) FROM billing_documents WHERE order_id=$1 AND document_type='credit_note'),
			(SELECT sum(CASE WHEN entry_type='deduction' THEN total_tcs_minor ELSE -total_tcs_minor END)
			 FROM gst_tcs_entries WHERE order_id=$1)`, order).Scan(&refunds, &notes, &withholding); err != nil ||
			refunds != 20500 || notes != 18000 || withholding != 0 {
			t.Fatalf("full net refund: provider=%d notes=%d net TCS=%d: %v", refunds, notes, withholding, err)
		}
	}
}

// orderJournalScopeSQL resolves every posted journal that belongs to one
// order's accounting lifecycle. The scope is built from authoritative foreign
// keys (payable, refund, provider event, COD, settlement, payout, rider earning
// and recovery records derived from the order) plus the order-keyed source_id
// references, so journals posted by unrelated test scenarios never enter this
// order's closing-balance or journal-inventory assertions.
//
// Every comparison is performed on text so PostgreSQL deduces a single type for
// the $1 parameter.
const orderJournalScopeSQL = `
SELECT j.id FROM financial_journals j
 WHERE j.status='posted'
   AND j.source_type IN ('merchant_payable_accrual','order_receipt_allocation')
   AND j.source_id=$1::text
UNION
SELECT DISTINCT v.jid FROM (
	SELECT p.financial_journal_id AS jid FROM merchant_payable_snapshots p
	 WHERE p.order_id::text=$1::text AND p.financial_journal_id IS NOT NULL
	UNION
	SELECT r.financial_journal_id FROM payment_refunds r
	 WHERE r.order_id::text=$1::text AND r.financial_journal_id IS NOT NULL
	UNION
	SELECT x.allocation_journal_id FROM allocated_refund_journals x
	 JOIN payment_refunds r ON r.id=x.refund_id
	 WHERE r.order_id::text=$1::text
	UNION
	SELECT x.refund_journal_id FROM allocated_refund_journals x
	 JOIN payment_refunds r ON r.id=x.refund_id
	 WHERE r.order_id::text=$1::text
	UNION
	SELECT e.financial_journal_id FROM payment_provider_events e
	 JOIN payment_attempts a ON a.id=e.payment_attempt_id
	 JOIN payment_intents i ON i.id=a.payment_intent_id
	 WHERE i.order_id::text=$1::text AND e.financial_journal_id IS NOT NULL
	UNION
	SELECT e.financial_journal_id FROM payment_provider_events e
	 JOIN payment_refunds r ON r.id=e.refund_id
	 WHERE r.order_id::text=$1::text AND e.financial_journal_id IS NOT NULL
	UNION
	SELECT c.financial_journal_id FROM cod_collections c
	 WHERE c.order_id::text=$1::text AND c.financial_journal_id IS NOT NULL
	UNION
	SELECT rm.financial_journal_id FROM cod_remittances rm
	 WHERE rm.financial_journal_id IS NOT NULL
	   AND rm.rider_user_id::text = (
		SELECT c.rider_user_id::text FROM cod_collections c
		 WHERE c.order_id::text=$1::text LIMIT 1)
	UNION
	SELECT rm.financial_journal_id FROM cod_remittances rm
	 JOIN qa_cod_remittance_attributions at ON at.remittance_id=rm.id
	 JOIN cod_collections c ON c.id=at.collection_id
	 WHERE c.order_id::text=$1::text AND rm.financial_journal_id IS NOT NULL
	UNION
	SELECT sb.financial_journal_id FROM merchant_settlement_batches sb
	 JOIN merchant_settlement_batch_items bi ON bi.batch_id=sb.id
	 JOIN merchant_payable_snapshots p ON p.id=bi.payable_id
	 WHERE p.order_id::text=$1::text AND sb.financial_journal_id IS NOT NULL
	UNION
	SELECT se.financial_journal_id FROM merchant_settlement_events se
	 JOIN merchant_settlement_batches sb ON sb.id=se.batch_id
	 JOIN merchant_settlement_batch_items bi ON bi.batch_id=sb.id
	 JOIN merchant_payable_snapshots p ON p.id=bi.payable_id
	 WHERE p.order_id::text=$1::text AND se.financial_journal_id IS NOT NULL
	UNION
	SELECT ma.financial_journal_id FROM merchant_payable_adjustments ma
	 JOIN merchant_payable_snapshots p ON p.id=ma.payable_id
	 WHERE p.order_id::text=$1::text AND ma.financial_journal_id IS NOT NULL
	UNION
	SELECT q.journal_id FROM qa_component_refunds q
	 JOIN merchant_payable_snapshots p ON p.id=q.payable_id
	 WHERE p.order_id::text=$1::text
	UNION
	SELECT q.allocation_journal_id FROM qa_component_refunds q
	 JOIN merchant_payable_snapshots p ON p.id=q.payable_id
	 WHERE p.order_id::text=$1::text
	UNION
	SELECT q.capture_journal_id FROM qa_component_refunds q
	 JOIN merchant_payable_snapshots p ON p.id=q.payable_id
	 WHERE p.order_id::text=$1::text
	UNION
	SELECT q.original_journal_id FROM qa_component_refunds q
	 JOIN merchant_payable_snapshots p ON p.id=q.payable_id
	 WHERE p.order_id::text=$1::text
	UNION
	SELECT pt.allocation_journal_id FROM payout_transfers pt
	 JOIN rider_settlement_batch_items ri ON ri.batch_id=pt.rider_batch_id
	 JOIN rider_earning_entries e ON e.id=ri.earning_entry_id
	 WHERE e.order_id::text=$1::text AND pt.allocation_journal_id IS NOT NULL
	UNION
	SELECT pt.disbursement_journal_id FROM payout_transfers pt
	 JOIN rider_settlement_batch_items ri ON ri.batch_id=pt.rider_batch_id
	 JOIN rider_earning_entries e ON e.id=ri.earning_entry_id
	 WHERE e.order_id::text=$1::text AND pt.disbursement_journal_id IS NOT NULL
	UNION
	SELECT pt.reversal_journal_id FROM payout_transfers pt
	 JOIN rider_settlement_batch_items ri ON ri.batch_id=pt.rider_batch_id
	 JOIN rider_earning_entries e ON e.id=ri.earning_entry_id
	 WHERE e.order_id::text=$1::text AND pt.reversal_journal_id IS NOT NULL
	UNION
	SELECT m.financial_journal_id FROM rider_earning_financial_mappings m
	 JOIN rider_earning_entries e ON e.id=m.earning_entry_id
	 WHERE e.order_id::text=$1::text AND m.financial_journal_id IS NOT NULL
	UNION
	SELECT f.merchant_journal_id FROM qa_fulfillment_accounting_events f
	 WHERE f.order_id::text=$1::text
	UNION
	SELECT f.allocation_journal_id FROM qa_fulfillment_accounting_events f
	 WHERE f.order_id::text=$1::text
) v WHERE v.jid IS NOT NULL
`

func reconcileReferenceSettlements(t *testing.T, db *database.DB, order, rider, creator, reviewer, approver, simulator string) {
	t.Helper()
	ctx := context.Background()
	finance := merchantfinance.NewService(db, "qa")
	var payable string
	if err := db.Get(&payable, "SELECT id::text FROM merchant_payable_snapshots WHERE order_id=$1", order); err != nil {
		t.Fatal(err)
	}
	today := time.Now().UTC().Format(time.DateOnly)
	draft := func() *httptest.ResponseRecorder {
		body, _ := json.Marshal(map[string]any{"payable_ids": []string{payable}, "period_start": today,
			"period_end": today, "idempotency_key": uuid.NewString()})
		rec := httptest.NewRecorder()
		finance.CreateSettlement(rec, httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body)), creator)
		return rec
	}
	var isCOD bool
	if err := db.Get(&isCOD, `SELECT payment_method='cash_on_delivery' FROM customer_orders WHERE id=$1`, order); err != nil {
		t.Fatal(err)
	}
	if isCOD {
		if rec := draft(); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "COD_REMITTANCE_REQUIRED") {
			t.Fatalf("merchant COD settlement before remittance: %d %s", rec.Code, rec.Body.String())
		}
		var collected int64
		if err := db.Get(&collected, `SELECT amount_minor FROM cod_collections WHERE order_id=$1 AND rider_user_id=$2`, order, rider); err != nil {
			t.Fatal(err)
		}
		cash := codcash.NewService(db, true)
		for _, amount := range []int64{1000, collected - 1000} {
			body, _ := json.Marshal(map[string]any{"amount_minor": amount, "submission_reference": uuid.NewString()})
			req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
			req.Header.Set("Idempotency-Key", uuid.NewString())
			rec := httptest.NewRecorder()
			cash.SubmitRemittance(rec, req, rider)
			var remittance struct{ Data struct{ ID string } }
			if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &remittance) != nil || remittance.Data.ID == "" {
				t.Fatalf("submit COD remittance: %d %s", rec.Code, rec.Body.String())
			}
			req = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"decision":"verify","reason":"Verify isolated COD reference remittance"}`))
			req.SetPathValue("remittanceId", remittance.Data.ID)
			rec = httptest.NewRecorder()
			cash.ReviewRemittance(rec, req, reviewer)
			if rec.Code != http.StatusOK {
				t.Fatalf("verify COD remittance: %d %s", rec.Code, rec.Body.String())
			}
		}
	} else {
		body, _ := json.Marshal(map[string]any{"order_id": order, "amount_minor": 16852,
			"funding_reference": "QA-CLEAN-" + order[:8], "reason": "Disposable clean reference settlement"})
		rec := httptest.NewRecorder()
		finance.CreateQAFundingPool(rec, httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body)), creator, "qa")
		if rec.Code != http.StatusCreated {
			t.Fatalf("merchant funding pool: %d %s", rec.Code, rec.Body.String())
		}
	}
	rec := draft()
	var batch struct{ Data struct{ ID string } }
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &batch) != nil || batch.Data.ID == "" {
		t.Fatalf("merchant reference draft: %d %s", rec.Code, rec.Body.String())
	}
	for _, step := range []struct{ action, actor string }{{"review", reviewer}, {"approve", approver}, {"simulate", simulator}, {"reconcile", reviewer}} {
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"reason":"Disposable reference settlement acceptance"}`))
		req.SetPathValue("batchId", batch.Data.ID)
		rec := httptest.NewRecorder()
		finance.TransitionSettlement(rec, req, step.actor, step.action)
		if rec.Code != http.StatusOK {
			t.Fatalf("merchant reference %s: %d %s", step.action, rec.Code, rec.Body.String())
		}
	}
	sandbox := payouts.NewIsolatedQAPayoutProvider(nil)
	payout := payouts.NewService(db, sandbox, "qa")
	rec = httptest.NewRecorder()
	payout.RegisterRiderBeneficiary(rec, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(
		`{"account_holder_name":"QA Reference Rider","account_number":"100000009999","ifsc":"SBIN0001234","bank_name":"QA Bank"}`)), rider)
	if rec.Code != http.StatusCreated {
		t.Fatalf("register synthetic rider beneficiary: %d", rec.Code)
	}
	var beneficiary string
	if err := db.Get(&beneficiary, "SELECT id::text FROM bank_beneficiaries WHERE rider_user_id=$1", rider); err != nil {
		t.Fatal(err)
	}
	rec = httptest.NewRecorder()
	payout.VerifyBeneficiary(rec, httptest.NewRequest(http.MethodPost, "/", nil), reviewer, beneficiary)
	if rec.Code != http.StatusOK {
		t.Fatalf("verify synthetic rider beneficiary: %d", rec.Code)
	}
	var treasuryInstalled bool
	if err := db.Get(&treasuryInstalled, "SELECT to_regclass('public.qa_rider_treasury_sources') IS NOT NULL"); err != nil {
		t.Fatal(err)
	}
	if treasuryInstalled {
		if _, err := db.Exec(`INSERT INTO financial_access_grants(user_id,permission,granted_by,approved_by,reason)
			VALUES($1,'finance.configure',$2,$3,'Disposable rider treasury verification')
			ON CONFLICT (user_id,permission) WHERE revoked_at IS NULL DO NOTHING`, reviewer, creator, approver); err != nil {
			t.Fatal(err)
		}
		source := riderTreasuryAction(t, payout, "source", creator, "", "QA-BANK-REFERENCE", 0, http.StatusOK)
		fund := riderTreasuryAction(t, payout, "register", creator, source, "QA-FUND-REFERENCE", 4000, http.StatusOK)
		riderTreasuryAction(t, payout, "verify", reviewer, fund, "", 0, http.StatusOK)
	}
	riderBatch, err := payout.CreateRiderSettlementBatch(ctx, rider, today, today, creator)
	if err != nil || riderBatch.NetPayoutMinor != 4000 {
		t.Fatalf("rider batch: %+v %v", riderBatch, err)
	}
	if err := payout.ApproveRiderSettlementBatch(ctx, riderBatch.ID, reviewer, "Approve disposable rider settlement"); err != nil {
		t.Fatal(err)
	}
	transfer, err := payout.CreatePayoutTransfer(ctx, "rider_earnings", riderBatch.ID, creator)
	if err != nil {
		t.Fatal(err)
	}
	if err := payout.ApprovePayoutTransfer(ctx, transfer, approver, "Approve synthetic QA transfer"); err != nil {
		t.Fatal(err)
	}
	if _, err := payout.ExecutePayoutTransfer(ctx, transfer, simulator); !errors.Is(err, payouts.ErrProviderTimeout) {
		t.Fatalf("expected isolated QA timeout before authoritative reconciliation: %v", err)
	}
	for range 2 {
		if result, err := payout.ReconcileTransfer(ctx, transfer, simulator); err != nil || result.Status != "succeeded" ||
			!strings.HasPrefix(result.UTR, "QA_RECON_") {
			t.Fatalf("isolated rider provider reconciliation: %v", err)
		}
	}
	var merchantState, riderState string
	var merchantAmount, riderAmount, merchantClearing, riderClearing, unsettled int64
	if err := db.QueryRow(`SELECT mb.status,rb.status,mb.simulated_net_minor,rb.net_payout_minor,
		(SELECT sum(f.amount_minor) FROM financial_postings f JOIN financial_accounts a ON a.id=f.account_id
		 WHERE f.journal_id=mb.financial_journal_id AND a.account_code='simulated_merchant_settlement_clearing' AND f.side='credit'),
		(SELECT sum(f.amount_minor) FROM financial_postings f JOIN financial_accounts a ON a.id=f.account_id
		 WHERE f.journal_id=tr.disbursement_journal_id AND a.account_code='simulated_payout_disbursement_clearing' AND f.side='credit'),
		(SELECT count(*) FROM payout_transfer_attempts WHERE transfer_id=tr.id AND status<>'succeeded')
		FROM merchant_settlement_batches mb CROSS JOIN rider_settlement_batches rb
		JOIN payout_transfers tr ON tr.rider_batch_id=rb.id AND tr.status='succeeded'
		WHERE mb.id=$1 AND rb.id=$2 AND tr.id=$3`, batch.Data.ID, riderBatch.ID, transfer).
		Scan(&merchantState, &riderState, &merchantAmount, &riderAmount, &merchantClearing, &riderClearing, &unsettled); err != nil ||
		merchantState != "reconciled" || riderState != "reconciled" || merchantAmount != 16852 || riderAmount != 4000 ||
		merchantClearing != 16852 || riderClearing != 4000 || unsettled != 0 {
		t.Fatalf("merchant=%s/%d/%d rider=%s/%d/%d unsettled=%d: %v",
			merchantState, merchantAmount, merchantClearing, riderState, riderAmount, riderClearing, unsettled, err)
	}
	type balance struct {
		Code string `db:"code"`
		Net  int64  `db:"net"`
	}
	var balances []balance
	if err := db.Select(&balances, `SELECT a.account_code AS code,
		sum(CASE WHEN f.side='credit' THEN f.amount_minor ELSE -f.amount_minor END)::bigint AS net
		FROM financial_postings f JOIN financial_accounts a ON a.id=f.account_id JOIN financial_journals j ON j.id=f.journal_id
		WHERE j.status='posted' AND j.id IN (`+orderJournalScopeSQL+`)
		  AND a.account_code IN ('qa_customer_receipts','platform_commission_clearing',
			'merchant_payable_liability','rider_payable_liability','payout_clearing_liability',
			'cod_collection_clearing','rider_cash_receivable')
		GROUP BY a.account_code`, order); err != nil {
		t.Fatal(err)
	}
	for _, account := range balances {
		if account.Net != 0 {
			t.Fatalf("order-scoped closing %s=%d", account.Code, account.Net)
		}
	}
	// Database-wide trial balance verification, kept independent of the
	// order-scoped assertion above: every posted journal must balance and the
	// whole ledger must sum to zero regardless of which scenario posted it.
	var imbalance int
	if err := db.Get(&imbalance, `SELECT count(*) FROM (
		SELECT f.journal_id FROM financial_postings f JOIN financial_journals j ON j.id=f.journal_id WHERE j.status='posted'
		GROUP BY f.journal_id HAVING sum(CASE WHEN f.side='credit' THEN f.amount_minor ELSE -f.amount_minor END)<>0
		) x`); err != nil || imbalance != 0 {
		t.Fatalf("database-wide journal imbalance count=%d: %v", imbalance, err)
	}
	var trialBalance int64
	if err := db.Get(&trialBalance, `SELECT COALESCE(sum(CASE WHEN f.side='credit' THEN f.amount_minor ELSE -f.amount_minor END),0)
		FROM financial_postings f JOIN financial_journals j ON j.id=f.journal_id WHERE j.status='posted'`); err != nil || trialBalance != 0 {
		t.Fatalf("database-wide trial balance=%d: %v", trialBalance, err)
	}
	var journalTypes []string
	expected := "merchant_payable_accrual,merchant_settlement_simulation,order_receipt_allocation,payout_allocation,payout_disbursement,rider_earning_accrual,sandbox_payment_capture"
	if isCOD {
		expected = "merchant_payable_accrual,merchant_settlement_simulation,order_receipt_allocation,payout_allocation,payout_disbursement,rider_earning_accrual,sandbox_cod_collection,sandbox_cod_remittance,sandbox_cod_remittance"
		var reportIdentity struct {
			Reference string `db:"reference_code"`
			Business  string `db:"business_id"`
			Date      string `db:"obligation_date"`
		}
		if err := db.Get(&reportIdentity, `SELECT o.reference_code,o.business_id::text,
			to_char(ob.created_at AT TIME ZONE 'Asia/Kolkata','YYYY-MM-DD') AS obligation_date
			FROM customer_orders o JOIN cod_obligations ob ON ob.order_id=o.id WHERE o.id=$1`, order); err != nil {
			t.Fatal(err)
		}
		reportURL := "/?type=cod_obligations&scope=synthetic_only&business_id=" + reportIdentity.Business +
			"&date_from=" + reportIdentity.Date + "&date_to=" + reportIdentity.Date
		report := httptest.NewRecorder()
		stage3ops.NewService(db).ExportCAReportCSV(report, httptest.NewRequest(http.MethodGet, reportURL, nil), creator)
		expectedLine := strings.Join([]string{reportIdentity.Reference, order, reportIdentity.Business, reportIdentity.Date,
			"collected", "20500", "0", "20500", "20500"}, ",")
		if report.Code != http.StatusOK || !strings.Contains(report.Body.String(), expectedLine) {
			t.Fatalf("COD operational and ledger report status=%d: %s", report.Code, report.Body.String())
		}
		for _, register := range []string{"journal_register", "general_ledger"} {
			rec := httptest.NewRecorder()
			stage3ops.NewService(db).ExportCAReportCSV(rec, httptest.NewRequest(http.MethodGet,
				"/?type="+register+"&scope=combined&date_from="+reportIdentity.Date+"&date_to="+reportIdentity.Date, nil), creator)
			if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "order_receipt_allocation,"+order+",") ||
				!strings.Contains(rec.Body.String(), "cod_collection_clearing,Synthetic COD collection clearing,INR,debit,20500") {
				t.Fatalf("COD %s did not expose committed allocation entries: %d %s", register, rec.Code, rec.Body.String())
			}
		}
		var remittances, funded, riderLinks, intents, commission, gst, tcs, tdsLinks, openObligation int64
		if err := db.QueryRow(`SELECT
			(SELECT count(*) FROM cod_remittances r WHERE r.rider_user_id=c.rider_user_id AND r.state='verified'),
			(SELECT sum(a.amount_minor) FROM merchant_settlement_funding_allocations a JOIN cod_remittances r
				ON r.id=a.funding_source_id AND r.rider_user_id=c.rider_user_id AND r.state='verified'
				WHERE a.batch_id=$2 AND a.funding_type='verified_cod_remittance'),
			(SELECT count(*) FROM rider_settlement_batch_items i JOIN rider_earning_entries e ON e.id=i.earning_entry_id
				WHERE i.batch_id=$3 AND e.order_id=c.order_id AND e.rider_user_id=c.rider_user_id),
			(SELECT count(*) FROM payment_intents WHERE order_id=c.order_id),
			p.commission_minor,p.commission_gst_minor,p.gst_tcs_minor,
			(SELECT count(*) FROM income_tax_tds_entries WHERE order_id=c.order_id AND source_event_type='verified_cod_collection' AND source_event_id=c.id),
			(SELECT COALESCE(sum(amount_minor),0) FROM cod_obligations WHERE order_id=c.order_id AND state='due')
			FROM cod_collections c JOIN merchant_payable_snapshots p ON p.order_id=c.order_id WHERE c.order_id=$1`,
			order, batch.Data.ID, riderBatch.ID).Scan(&remittances, &funded, &riderLinks, &intents, &commission, &gst, &tcs, &tdsLinks, &openObligation); err != nil ||
			remittances != 2 || funded != 16852 || riderLinks != 1 || intents != 0 || commission != 900 || gst != 162 ||
			tcs != 86 || tdsLinks != 1 || openObligation != 0 {
			t.Fatalf("COD evidence: remittances=%d funding=%d rider links=%d intents=%d commission=%d GST=%d TCS=%d TDS links=%d due=%d: %v",
				remittances, funded, riderLinks, intents, commission, gst, tcs, tdsLinks, openObligation, err)
		}
		var inventory []string
		if err := db.Select(&inventory, `SELECT j.source_type||' '||j.id||' '||a.account_code||' '||f.side||' '||f.amount_minor
			FROM financial_journals j JOIN financial_postings f ON f.journal_id=j.id JOIN financial_accounts a ON a.id=f.account_id
			WHERE j.status='posted' AND j.id IN (`+orderJournalScopeSQL+`) ORDER BY j.posted_at,j.id,f.side,a.account_code`, order); err != nil {
			t.Fatal(err)
		}
		t.Logf("COD merchant batch=%s rider batch=%s transfer=%s\n%s", batch.Data.ID, riderBatch.ID, transfer, strings.Join(inventory, "\n"))
	}
	if err := db.Select(&journalTypes, `SELECT source_type FROM financial_journals
		WHERE status='posted' AND id IN (`+orderJournalScopeSQL+`) ORDER BY source_type`, order); err != nil ||
		strings.Join(journalTypes, ",") != expected {
		t.Fatalf("clean reference journal inventory=%v: %v", journalTypes, err)
	}
	t.Logf("clean order %s reconciled merchant=%d rider=%d; settled liability and journal imbalance=0", order, merchantAmount, riderAmount)
}

func verifyFundingReuse(t *testing.T, owner, runtime *database.DB, original, payable, creator, reviewer, approver string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	if _, err := owner.ExecContext(ctx, `GRANT SELECT ON users,user_roles,financial_access_grants,
		merchant_payable_adjustments,merchant_settlement_qa_funding_pools,merchant_settlement_funding_allocations TO abashyaka_api;
		GRANT SELECT,INSERT ON merchant_settlement_batches,merchant_settlement_batch_items TO abashyaka_api;
		GRANT UPDATE (status,reviewed_by,reviewed_at,review_reason,approved_by,approved_at,approval_reason)
			ON merchant_settlement_batches TO abashyaka_api;
		GRANT UPDATE (amount_minor) ON merchant_settlement_batch_items TO abashyaka_api;
		GRANT UPDATE (id) ON merchant_payable_snapshots,merchant_settlement_qa_funding_pools TO abashyaka_api;
		GRANT INSERT ON merchant_finance_audit_events,merchant_settlement_events,merchant_settlement_funding_allocations TO abashyaka_api;
		CREATE FUNCTION public.qa_pause_reusable_funding() RETURNS trigger LANGUAGE plpgsql AS $body$
		BEGIN PERFORM pg_advisory_xact_lock(731205); RETURN NEW; END;
		$body$;
		CREATE TRIGGER qa_pause_reusable_funding AFTER INSERT ON qa_settlement_funding_releases
		FOR EACH ROW EXECUTE FUNCTION public.qa_pause_reusable_funding()`); err != nil {
		t.Fatal(err)
	}
	service := merchantfinance.NewService(runtime, "qa")
	transition := func(id, actor, action string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/settlements/"+id+"/"+action,
			strings.NewReader(`{"reason":"Disposable funding reuse verification"}`))
		req.SetPathValue("batchId", id)
		rec := httptest.NewRecorder()
		service.TransitionSettlement(rec, req, actor, action)
		return rec
	}
	if rec := transition(original, reviewer, "request-funding-release"); rec.Code != http.StatusOK {
		t.Fatalf("request funding release: %d %s", rec.Code, rec.Body.String())
	}
	hold, err := owner.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer hold.Rollback()
	var pid int
	if err := hold.GetContext(ctx, &pid, "SELECT pg_backend_pid()"); err != nil {
		t.Fatal(err)
	}
	if _, err := hold.ExecContext(ctx, "SELECT pg_advisory_xact_lock(731205)"); err != nil {
		t.Fatal(err)
	}
	released := make(chan *httptest.ResponseRecorder, 1)
	go func() { released <- transition(original, approver, "approve-funding-release") }()
	releasePID := waitForAccountingBlock(t, ctx, owner, pid)
	created := make(chan *httptest.ResponseRecorder, 2)
	create := func() {
		today := time.Now().UTC().Format(time.DateOnly)
		body, _ := json.Marshal(map[string]any{"payable_ids": []string{payable},
			"period_start": today, "period_end": today, "idempotency_key": uuid.NewString()})
		rec := httptest.NewRecorder()
		service.CreateSettlement(rec, httptest.NewRequestWithContext(ctx, http.MethodPost, "/settlements", bytes.NewReader(body)), creator)
		created <- rec
	}
	go create()
	waitForAccountingBlock(t, ctx, owner, releasePID)
	go create()
	if err := hold.Commit(); err != nil {
		t.Fatal(err)
	}
	if rec := <-released; rec.Code != http.StatusOK {
		t.Fatalf("approve funding release: %d %s", rec.Code, rec.Body.String())
	}
	var replacement string
	conflicts := 0
	for range 2 {
		rec := <-created
		switch {
		case rec.Code == http.StatusCreated:
			var result struct {
				Data struct{ ID string } `json:"data"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			replacement = result.Data.ID
		case rec.Code == http.StatusConflict && strings.Contains(rec.Body.String(), "PAYABLE_ALREADY_ALLOCATED"):
			conflicts++
		default:
			t.Fatalf("funding reuse draft: %d %s", rec.Code, rec.Body.String())
		}
	}
	if replacement == "" || conflicts != 1 {
		t.Fatalf("expected one replacement and one conflict, replacement=%q conflicts=%d", replacement, conflicts)
	}
	if rec := transition(replacement, reviewer, "review"); rec.Code != http.StatusOK {
		t.Fatalf("review reused funding: %d %s", rec.Code, rec.Body.String())
	}
	approvals := make(chan int, 2)
	for range 2 {
		go func() { approvals <- transition(replacement, approver, "approve").Code }()
	}
	a, b := <-approvals, <-approvals
	if !((a == http.StatusOK && b == http.StatusConflict) || (b == http.StatusOK && a == http.StatusConflict)) {
		t.Fatalf("competing reservation approvals returned %d and %d", a, b)
	}
	var originalAmount, reserved, available int64
	var releases, allocations, journals int
	if err := owner.QueryRowContext(ctx, `SELECT f.amount_minor,
		(SELECT sum(r.amount_minor) FROM merchant_settlement_reserved_funding r WHERE r.funding_source_id=q.id),
		q.amount_minor-(SELECT sum(r.amount_minor) FROM merchant_settlement_reserved_funding r WHERE r.funding_source_id=q.id),
		(SELECT count(*) FROM qa_settlement_funding_releases WHERE allocation_id=f.id),
		(SELECT count(*) FROM merchant_settlement_active_allocations WHERE payable_id=$2 AND batch_id=$3),
		(SELECT count(*) FROM financial_journals WHERE source_type='merchant_settlement_simulation' AND source_id IN ($1::uuid::text,$3::uuid::text))
		FROM merchant_settlement_funding_allocations f JOIN merchant_settlement_qa_funding_pools q ON q.id=f.funding_source_id WHERE f.batch_id=$1`,
		original, payable, replacement).Scan(&originalAmount, &reserved, &available, &releases, &allocations, &journals); err != nil ||
		originalAmount != 16852 || reserved != 16852 || available != 0 || releases != 1 || allocations != 1 || journals != 0 {
		t.Fatalf("reuse original=%d reserved=%d available=%d releases=%d active=%d simulation journals=%d: %v",
			originalAmount, reserved, available, releases, allocations, journals, err)
	}
	t.Logf("funding reuse: preserved=%d reserved=%d available=%d releases=%d active=%d", originalAmount, reserved, available, releases, allocations)
}

func verifyWorkerRefundRace(t *testing.T, owner, runtime *database.DB, provider *payments.SandboxProvider, order, customer, admin, mode string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if _, err := owner.ExecContext(ctx, `GRANT SELECT ON users,user_roles,financial_access_grants,businesses,order_tax_snapshots,
		gst_tcs_entries,income_tax_tds_entries TO abashyaka_api;
		GRANT INSERT ON gst_tcs_entries TO abashyaka_api;
		GRANT UPDATE (id) ON users,payment_intents,payment_attempts TO abashyaka_api;
		GRANT INSERT ON payment_refunds TO abashyaka_api`); err != nil {
		t.Fatal(err)
	}
	svc := payments.NewServiceWithProvider(runtime, provider)
	amount := int64(20500)
	partial := mode == "partial_before_worker" || mode == "cumulative_before_worker" || mode == "remaining_full_before_worker"
	if partial {
		amount = 3333
		if _, err := owner.ExecContext(ctx, `INSERT INTO qa_component_refund_policies(commercial_policy_id,approval_reference)
			SELECT c.commercial_commission_policy_id,'Disposable pre-recognition partial refund plan'
			FROM checkout_commercial_terms c JOIN order_tax_snapshots s ON s.quote_snapshot_id=c.checkout_tax_snapshot_id
			WHERE s.order_id=$1`, order); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/refunds",
		strings.NewReader(fmt.Sprintf(`{"amount_minor":%d,"reason_code":"other"}`, amount)))
	req.SetPathValue("id", order)
	req.Header.Set("Idempotency-Key", uuid.NewString())
	requested := httptest.NewRecorder()
	if mode == "recognition_before_request" {
		tx, err := runtime.BeginTxx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		var pid int
		if err := tx.GetContext(ctx, &pid, "SELECT pg_backend_pid()"); err != nil {
			t.Fatal(err)
		}
		if state, err := merchantfinance.ProcessAccountingEvent(ctx, tx); err != nil || state != "merchant_posted" {
			t.Fatalf("recognition before customer request: %q %v", state, err)
		}
		done := make(chan struct{})
		go func() {
			defer close(done)
			svc.RequestRefund(requested, req, customer)
		}()
		waitForAccountingBlock(t, ctx, owner, pid)
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		<-done
		if requested.Code != http.StatusConflict || !strings.Contains(requested.Body.String(), "ORDER_ACCOUNTING_INCOMPLETE") {
			t.Fatalf("refund request after recognition: %d %s", requested.Code, requested.Body.String())
		}
		var state string
		var payables, refunds, allocations int
		var amount int64
		if err := owner.QueryRowContext(ctx, `SELECT e.processing_state,
			(SELECT count(*) FROM merchant_payable_snapshots WHERE order_id=e.order_id),
			(SELECT sum(net_payable_minor) FROM merchant_payable_snapshots WHERE order_id=e.order_id),
			(SELECT count(*) FROM payment_refunds WHERE order_id=e.order_id),
			(SELECT count(*) FROM financial_journals WHERE source_type='order_receipt_allocation' AND source_id=e.order_id::text)
			FROM qa_fulfillment_accounting_events e WHERE e.order_id=$1`, order).
			Scan(&state, &payables, &amount, &refunds, &allocations); err != nil ||
			state != "merchant_posted" || payables != 1 || amount != 16852 || refunds != 0 || allocations != 0 {
			t.Fatalf("recognition first state=%s payables=%d amount=%d refunds=%d allocations=%d: %v",
				state, payables, amount, refunds, allocations, err)
		}
		return
	}
	svc.RequestRefund(requested, req, customer)
	if requested.Code != http.StatusCreated {
		t.Fatalf("worker race refund request: %d %s", requested.Code, requested.Body.String())
	}
	var refund, reference string
	if err := owner.GetContext(ctx, &refund, "SELECT id::text FROM payment_refunds WHERE order_id=$1", order); err != nil {
		t.Fatal(err)
	}
	review := httptest.NewRequestWithContext(ctx, http.MethodPost, "/refunds/review",
		strings.NewReader(`{"decision":"approve","reason":"Disposable verified worker race refund"}`))
	review.SetPathValue("id", refund)
	approved := httptest.NewRecorder()
	svc.ReviewRefund(approved, review, admin)
	if approved.Code != http.StatusOK {
		t.Fatalf("worker race refund approval: %d %s", approved.Code, approved.Body.String())
	}
	if err := owner.GetContext(ctx, &reference, "SELECT provider_reference FROM payment_refunds WHERE id=$1", refund); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	raw, _ := json.Marshal(payments.VerifiedProviderEvent{ObjectType: "refund", Provider: "grepmind_sandbox",
		EventID: uuid.NewString(), ProviderReference: reference, Status: "succeeded", AmountMinor: amount, Currency: "INR", EventAt: now})
	webhook := func() *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/webhooks/grepmind_sandbox", bytes.NewReader(raw))
		req.SetPathValue("provider", "grepmind_sandbox")
		req.Header.Set("X-Grepmind-Sandbox-Signature", provider.Sign(raw, now))
		rec := httptest.NewRecorder()
		svc.ReceiveSandboxWebhook(rec, req)
		return rec
	}
	reconcile := func() *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/refunds/"+refund+"/reconcile", nil)
		req.SetPathValue("id", refund)
		rec := httptest.NewRecorder()
		svc.ReconcileSandboxRefund(rec, req, admin)
		return rec
	}
	if partial {
		if _, err := owner.ExecContext(ctx, `CREATE FUNCTION public.qa_pause_partial_refund()
			RETURNS trigger LANGUAGE plpgsql AS $body$
			BEGIN PERFORM pg_advisory_xact_lock(731205); RETURN NEW; END;
			$body$;
			CREATE TRIGGER qa_pause_partial_refund AFTER UPDATE OF status ON payment_refunds
			FOR EACH ROW WHEN (NEW.status='succeeded') EXECUTE FUNCTION public.qa_pause_partial_refund()`); err != nil {
			t.Fatal(err)
		}
		barrier, err := owner.BeginTxx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer barrier.Rollback()
		var pid int
		if err := barrier.GetContext(ctx, &pid, "SELECT pg_backend_pid()"); err != nil {
			t.Fatal(err)
		}
		if _, err := barrier.ExecContext(ctx, "SELECT pg_advisory_xact_lock(731205)"); err != nil {
			t.Fatal(err)
		}
		first := make(chan *httptest.ResponseRecorder, 1)
		go func() { first <- webhook() }()
		waitForAccountingBlock(t, ctx, owner, pid)
		if state, err := merchantfinance.ProcessAccountingEvent(ctx, runtime); err != nil || state != "idle" {
			t.Fatalf("worker must skip the order held by the signed partial refund: %q %v", state, err)
		}
		if err := barrier.Commit(); err != nil {
			t.Fatal(err)
		}
		if rec := <-first; rec.Code != http.StatusOK {
			t.Fatalf("verified partial refund before recognition: %d %s", rec.Code, rec.Body.String())
		}
		if rec := webhook(); rec.Code != http.StatusOK {
			t.Fatalf("duplicate partial provider callback: %d %s", rec.Code, rec.Body.String())
		}
		wantPayable, wantCredit, wantTCS, wantReceipts := int64(14113), int64(2926), int64(72), int64(17167)
		wantCommission, wantGST := int64(753), int64(136)
		wantRefunds := 1
		wantOutcome, wantState := "merchant_posted", "merchant_posted"
		if mode != "partial_before_worker" {
			secondAmount := int64(1111)
			wantPayable, wantCredit, wantTCS, wantReceipts = 13199, 3902, 67, 16056
			wantCommission, wantGST = 705, 127
			wantRefunds = 2
			if mode == "remaining_full_before_worker" {
				secondAmount = 17167
				wantPayable, wantCredit, wantTCS, wantReceipts = 0, 18000, 0, 0
				wantOutcome, wantState = "deferred", "failed"
			}
			key := uuid.NewString()
			request := httptest.NewRequestWithContext(ctx, http.MethodPost, "/refunds",
				strings.NewReader(fmt.Sprintf(`{"amount_minor":%d,"reason_code":"other"}`, secondAmount)))
			request.SetPathValue("id", order)
			request.Header.Set("Idempotency-Key", key)
			rec := httptest.NewRecorder()
			svc.RequestRefund(rec, request, customer)
			if rec.Code != http.StatusCreated {
				t.Fatalf("second refund request: %d %s", rec.Code, rec.Body.String())
			}
			var secondID, secondRef string
			if err := owner.GetContext(ctx, &secondID, "SELECT id::text FROM payment_refunds WHERE order_id=$1 AND idempotency_key=$2", order, key); err != nil {
				t.Fatal(err)
			}
			review := httptest.NewRequestWithContext(ctx, http.MethodPost, "/refunds/review", strings.NewReader(`{"decision":"approve","reason":"Disposable cumulative refund"}`))
			review.SetPathValue("id", secondID)
			rec = httptest.NewRecorder()
			svc.ReviewRefund(rec, review, admin)
			if rec.Code != http.StatusOK {
				t.Fatalf("second refund review: %d %s", rec.Code, rec.Body.String())
			}
			if err := owner.GetContext(ctx, &secondRef, "SELECT provider_reference FROM payment_refunds WHERE id=$1", secondID); err != nil {
				t.Fatal(err)
			}
			at := time.Now().UTC()
			body, _ := json.Marshal(payments.VerifiedProviderEvent{ObjectType: "refund", Provider: "grepmind_sandbox",
				EventID: uuid.NewString(), ProviderReference: secondRef, Status: "succeeded", AmountMinor: secondAmount, Currency: "INR", EventAt: at})
			for range 2 {
				req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/webhooks/grepmind_sandbox", bytes.NewReader(body))
				req.SetPathValue("provider", "grepmind_sandbox")
				req.Header.Set("X-Grepmind-Sandbox-Signature", provider.Sign(body, at))
				rec := httptest.NewRecorder()
				svc.ReceiveSandboxWebhook(rec, req)
				if rec.Code != http.StatusOK {
					t.Fatalf("second partial confirmation or replay: %d %s", rec.Code, rec.Body.String())
				}
			}
		}
		if mode == "partial_before_worker" {
			var delivery, platform int64
			if err := runtime.QueryRowContext(ctx, `SELECT s.delivery_fee_minor-c.parts[5],s.platform_fee_minor-c.parts[6]
				FROM order_tax_snapshots s CROSS JOIN LATERAL
				(SELECT public.qa_pre_recognition_refund_components(s.order_id,NULL) AS parts) c
				WHERE s.order_id=$1`, order).Scan(&delivery, &platform); err != nil || delivery != 1675 || platform != 418 {
				t.Fatalf("remaining immutable fee components: delivery=%d platform=%d: %v", delivery, platform, err)
			}
		}
		tx, err := runtime.BeginTxx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if got, err := merchantfinance.ProcessAccountingEvent(ctx, tx); err != nil || got != wantOutcome {
			t.Fatalf("pre-rollback worker outcome=%s: %v", got, err)
		}
		if err := tx.Rollback(); err != nil {
			t.Fatal(err)
		}
		type claim struct {
			state string
			err   error
		}
		claims := make(chan claim, 2)
		for range 2 {
			go func() {
				state, err := merchantfinance.ProcessAccountingEvent(ctx, runtime)
				claims <- claim{state, err}
			}()
		}
		outcomes := map[string]int{}
		for range 2 {
			got := <-claims
			if got.err != nil {
				t.Fatal(got.err)
			}
			outcomes[got.state]++
		}
		var state, reason string
		var payable, credit, tcs, receipts, imbalance int64
		var refunds int
		if err := owner.QueryRowContext(ctx, `SELECT e.processing_state,COALESCE(e.last_failure_code,''),
			(SELECT COALESCE(sum(net_payable_minor),0) FROM merchant_payable_snapshots WHERE order_id=e.order_id),
			(SELECT COALESCE(sum(grand_total_minor),0) FROM billing_documents WHERE order_id=e.order_id AND document_type='credit_note'),
			(SELECT COALESCE(sum(CASE WHEN entry_type='deduction' THEN total_tcs_minor ELSE -total_tcs_minor END),0) FROM gst_tcs_entries WHERE order_id=e.order_id),
			(SELECT COALESCE(sum(CASE WHEN p.side='credit' THEN p.amount_minor ELSE -p.amount_minor END),0)
			 FROM financial_postings p JOIN financial_accounts a ON a.id=p.account_id JOIN financial_journals j ON j.id=p.journal_id
			 WHERE a.account_code='qa_customer_receipts' AND j.status='posted' AND j.id IN
			 (SELECT x.financial_journal_id FROM payment_refunds x WHERE x.order_id=e.order_id AND x.status='succeeded'
			  UNION ALL SELECT j.id FROM financial_journals j WHERE j.source_type='sandbox_payment_capture' AND j.source_id=r.payment_attempt_id::text)),
			(SELECT COALESCE(sum(CASE WHEN p.side='debit' THEN p.amount_minor ELSE -p.amount_minor END),0)
			 FROM financial_postings p WHERE p.journal_id=r.financial_journal_id),
			(SELECT count(*) FROM financial_journals WHERE source_type='sandbox_payment_refund' AND status='posted'
			 AND source_id IN (SELECT x.id::text FROM payment_refunds x WHERE x.order_id=e.order_id))
			FROM qa_fulfillment_accounting_events e JOIN payment_refunds r ON r.order_id=e.order_id
			WHERE r.id=$1 AND r.status='succeeded'`, refund).Scan(&state, &reason, &payable, &credit, &tcs, &receipts, &imbalance, &refunds); err != nil {
			t.Fatal(err)
		}
		if outcomes[wantOutcome] != 1 || outcomes["idle"] != 1 || state != wantState || payable != wantPayable || credit != wantCredit ||
			tcs != wantTCS || receipts != wantReceipts || imbalance != 0 || refunds != wantRefunds {
			t.Fatalf("partial refund before recognition: worker=%v event=%s reason=%s payable=%d credit note=%d TCS=%d unapplied=%d imbalance=%d refund journals=%d",
				outcomes, state, reason, payable, credit, tcs, receipts, imbalance, refunds)
		}
		if wantState == "merchant_posted" {
			var supply, customerGross, commission, gst, snapshotTCS, tds int64
			if err := owner.QueryRowContext(ctx, `SELECT partner_gross_minor,customer_gross_minor,commission_minor,
				commission_gst_minor,gst_tcs_minor,income_tax_tds_minor FROM merchant_payable_snapshots WHERE order_id=$1`, order).
				Scan(&supply, &customerGross, &commission, &gst, &snapshotTCS, &tds); err != nil ||
				supply != 18000-wantCredit || customerGross != wantReceipts || commission != wantCommission || gst != wantGST ||
				snapshotTCS != wantTCS || tds != 0 {
				t.Fatalf("net recognition supply=%d customer=%d commission=%d GST=%d TCS=%d TDS=%d: %v",
					supply, customerGross, commission, gst, snapshotTCS, tds, err)
			}
		}
		if _, err := owner.ExecContext(ctx, "SELECT public.post_system_receipt_allocation($1)", order); err == nil ||
			!strings.Contains(err.Error(), "system receipt allocation is ineligible") {
			t.Fatalf("existing allocation must refuse the refunded order until net allocation is supported: %v", err)
		}
		t.Logf("%s: merchant payable=%d credit notes=%d TCS=%d unapplied=%d refund journals=%d", mode, payable, credit, tcs, receipts, refunds)
		return
	}
	if mode != "signed_refund_before_worker" {
		if _, err := owner.ExecContext(ctx, `UPDATE financial_feature_config SET financial_posting_enabled=false,updated_by=$1,
			change_reason='Disposable retry gate' WHERE singleton`, admin); err != nil {
			t.Fatal(err)
		}
		if rec := webhook(); rec.Code != http.StatusAccepted {
			t.Fatalf("verified evidence while posting is disabled: %d %s", rec.Code, rec.Body.String())
		}
		if _, err := owner.ExecContext(ctx, `UPDATE financial_feature_config SET financial_posting_enabled=true,updated_by=$1,
			change_reason='Disposable retry gate restored' WHERE singleton`, admin); err != nil {
			t.Fatal(err)
		}
		provider.SetRefund(payments.ProviderRefund{Reference: reference, Status: "succeeded", Currency: "INR", AmountMinor: 20500})
	}
	done := make(chan *httptest.ResponseRecorder, 1)
	if mode == "worker_before_refund_retry" {
		tx, err := runtime.BeginTxx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		var pid int
		if err := tx.GetContext(ctx, &pid, "SELECT pg_backend_pid()"); err != nil {
			t.Fatal(err)
		}
		if state, err := merchantfinance.ProcessAccountingEvent(ctx, tx); err != nil || state != "deferred" {
			t.Fatalf("worker with open refund: %q %v", state, err)
		}
		go func() { done <- reconcile() }()
		waitForAccountingBlock(t, ctx, owner, pid)
		if err := tx.Rollback(); err != nil {
			t.Fatal(err)
		}
	} else {
		if _, err := owner.ExecContext(ctx, `CREATE FUNCTION public.qa_pause_worker_refund()
			RETURNS trigger LANGUAGE plpgsql AS $body$
			BEGIN PERFORM pg_advisory_xact_lock(731205); RETURN NEW; END;
			$body$;
			CREATE TRIGGER qa_pause_worker_refund AFTER UPDATE OF status ON payment_refunds
			FOR EACH ROW WHEN (NEW.status='succeeded') EXECUTE FUNCTION public.qa_pause_worker_refund()`); err != nil {
			t.Fatal(err)
		}
		lock, err := owner.BeginTxx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer lock.Rollback()
		var pid int
		if err := lock.GetContext(ctx, &pid, "SELECT pg_backend_pid()"); err != nil {
			t.Fatal(err)
		}
		if _, err := lock.ExecContext(ctx, "SELECT pg_advisory_xact_lock(731205)"); err != nil {
			t.Fatal(err)
		}
		if mode == "signed_refund_before_worker" {
			go func() { done <- webhook() }()
		} else {
			go func() { done <- reconcile() }()
		}
		waitForAccountingBlock(t, ctx, owner, pid)
		if state, err := merchantfinance.ProcessAccountingEvent(ctx, runtime); err != nil || state != "idle" {
			t.Fatalf("worker while refund owns order: %q %v", state, err)
		}
		if err := lock.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	if rec := <-done; rec.Code != http.StatusOK {
		t.Fatalf("worker-race refund confirmation: %d %s", rec.Code, rec.Body.String())
	}
	// Replay through the same external service. No second journal may commit.
	var replay *httptest.ResponseRecorder
	if mode == "signed_refund_before_worker" {
		replay = webhook()
	} else {
		replay = reconcile()
	}
	if replay.Code != http.StatusOK {
		t.Fatalf("worker-race refund replay: %d %s", replay.Code, replay.Body.String())
	}
	if state, err := merchantfinance.ProcessAccountingEvent(ctx, runtime); err != nil || state != "deferred" {
		t.Fatalf("worker after full refund: %q %v", state, err)
	}
	var state, reason string
	var payables, journals, evidence, attempts int
	var credit, receipts, imbalance int64
	if err := owner.QueryRowContext(ctx, `SELECT e.processing_state,e.last_failure_code,e.attempts,
		(SELECT count(*) FROM merchant_payable_snapshots WHERE order_id=e.order_id),
		(SELECT count(*) FROM financial_journals WHERE source_type='sandbox_payment_refund' AND source_id=r.id::text AND status='posted'),
		(SELECT count(*) FROM payment_provider_events pe WHERE pe.refund_id=r.id AND pe.event_type='refund.succeeded'
		 AND pe.processing_state='processed' AND pe.financial_journal_id=r.financial_journal_id),
		(SELECT sum(p.amount_minor) FROM financial_postings p JOIN financial_accounts a ON a.id=p.account_id
		 WHERE p.journal_id=r.financial_journal_id AND a.account_code='qa_provider_clearing' AND p.side='credit'),
		(SELECT sum(p.amount_minor) FROM financial_postings p JOIN financial_accounts a ON a.id=p.account_id
		 WHERE p.journal_id=r.financial_journal_id AND a.account_code='qa_customer_receipts' AND p.side='debit'),
		(SELECT sum(CASE WHEN p.side='credit' THEN p.amount_minor ELSE -p.amount_minor END)
		 FROM financial_postings p WHERE p.journal_id=r.financial_journal_id)
		FROM qa_fulfillment_accounting_events e JOIN payment_refunds r ON r.order_id=e.order_id
		WHERE e.order_id=$1 AND r.id=$2 AND r.status='succeeded'`, order, refund).
		Scan(&state, &reason, &attempts, &payables, &journals, &evidence, &credit, &receipts, &imbalance); err != nil ||
		state != "failed" || reason != "refund_requires_review" || attempts != 1 || payables != 0 || journals != 1 ||
		evidence < 1 || credit != 20500 || receipts != 20500 || imbalance != 0 {
		t.Fatalf("worker refund state=%s reason=%s attempts=%d payables=%d journals=%d evidence=%d provider=%d receipts=%d imbalance=%d: %v",
			state, reason, attempts, payables, journals, evidence, credit, receipts, imbalance, err)
	}
	var notes, reversals int
	var noteAmount, tcsBalance, tdsBalance int64
	if err := owner.QueryRowContext(ctx, `SELECT
		(SELECT count(*) FROM billing_documents d JOIN billing_documents orig ON orig.id=d.original_document_id
		 WHERE d.order_id=$1 AND d.document_type='credit_note' AND orig.issuer_type='merchant'),
		(SELECT COALESCE(sum(grand_total_minor),0) FROM billing_documents WHERE order_id=$1 AND document_type='credit_note'),
		(SELECT count(*) FROM gst_tcs_entries WHERE order_id=$1 AND entry_type='refund_reversal' AND total_tcs_minor=86),
		(SELECT COALESCE(sum(CASE WHEN entry_type='deduction' THEN total_tcs_minor ELSE -total_tcs_minor END),0) FROM gst_tcs_entries WHERE order_id=$1),
		(SELECT COALESCE(sum(tds_amount_minor),0) FROM income_tax_tds_entries WHERE order_id=$1)`, order).
		Scan(&notes, &noteAmount, &reversals, &tcsBalance, &tdsBalance); err != nil || notes != 1 || noteAmount != 18000 || reversals != 1 || tcsBalance != 0 || tdsBalance != 0 {
		t.Fatalf("before-recognition credit notes=%d amount=%d reversals=%d TCS=%d TDS=%d: %v", notes, noteAmount, reversals, tcsBalance, tdsBalance, err)
	}
	t.Logf("%s: worker=%s reason=%s journals=%d provider=%d receipts=%d", mode, state, reason, journals, credit, receipts)
}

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
			VALUES($1,$2,$3,$4,$5,$6,'Chhatia','Jajpur','754023',ST_SetSRID(ST_MakePoint(86.1,20.6),4326)::geography,'approved','verified',true,20.00,50.00,25,true)`,
			bID, rootID, "QA "+gstClass, "qa-"+bID[:8], catSlug, "QA Lane "+bID); err != nil {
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
		var qResp struct {
			Data struct {
				QuoteID string `json:"quote_id"`
			} `json:"data"`
		}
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
		var oResp struct {
			Data struct {
				ID string `json:"id"`
			} `json:"data"`
		}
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
	var refResp struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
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
	merchantAccounting := os.Getenv("TEST_QA_MERCHANT_ACCOUNTING") == "1"
	recoveryOffset := os.Getenv("TEST_QA_COMPONENT_REFUND") == "recovery_offset"
	accountingWorker := merchantAccounting && os.Getenv("TEST_QA_ACCOUNTING_WORKER") == "1"
	var expectedTDS int64
	if merchantAccounting && os.Getenv("TEST_QA_NONZERO_TDS") == "1" {
		expectedTDS = 171
		if _, err := db.Exec(`INSERT INTO income_tax_tds_rules(rule_name,statutory_section,applies_to,entity_type,rate_bps,no_pan_rate_bps,annual_threshold_minor,status,created_by,approved_by,approved_at)
			VALUES('QA merchant accounting TDS','393(1)_Table_8(v)','merchant','all',100,500,0,'approved',$1,$2,now())`, qaCust, rootID); err != nil {
			t.Fatal(err)
		}
	}
	if merchantAccounting {
		if _, err := db.Exec(`INSERT INTO commercial_policies(policy_name,policy_type,business_id,flat_amount_minor,rate_bps,gst_rate_bps,effective_from,status,created_by,approved_by,approved_at)
			VALUES ('QA commission','commission_merchant_override',$1,0,500,1800,now()-interval '1 day','approved',$2,$3,now()),
			('QA platform fee','platform_fee',$1,500,0,0,now()-interval '1 day','approved',$2,$3,now())`, bizID, qaCust, rootID); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO gst_tcs_rules(rule_name,supplier_classification,rate_bps,status,created_by,approved_by,approved_at)
			VALUES('QA merchant accounting TCS','regular_gst',50,'approved',$1,$2,now())`, qaCust, rootID); err != nil {
			t.Fatal(err)
		}
	}

	opsSvc := operations.NewService(db)
	prov, _ := payments.NewSandboxProvider([]byte("sandbox-qa-webhook-secret-minimum-32-chars-2026"), "sandbox-qa-key-1", 5*time.Minute)
	paySvc := payments.NewServiceWithProvider(db, prov)
	mfSvc := merchantfinance.NewService(db, "qa")
	runtimeMode := os.Getenv("TEST_QA_RUNTIME_ALLOCATION")
	isCOD := runtimeMode == "cod"
	if runtimeMode != "" {
		if _, err := db.Exec(`UPDATE customer_addresses SET delivery_locality_id='02200000-0000-4000-8000-000000000201' WHERE id=$1`, addrID); err != nil {
			t.Fatal(err)
		}
	}

	qb, _ := json.Marshal(map[string]any{"fulfillment_type": "delivery", "address_id": addrID, "items": []map[string]any{{"product_id": prodID, "quantity": 1}}})
	rq := httptest.NewRequest(http.MethodPost, "/api/v1/businesses/"+bizID+"/orders/quote", bytes.NewReader(qb))
	rq.SetPathValue("id", bizID)
	rcq := httptest.NewRecorder()
	opsSvc.CreateCheckoutQuote(rcq, rq, qaCust)
	if rcq.Code != 201 {
		t.Fatalf("quote failed: %d %s", rcq.Code, rcq.Body.String())
	}
	var qResp struct {
		Data struct {
			QuoteID string `json:"quote_id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rcq.Body.Bytes(), &qResp)

	if merchantAccounting && !recoveryOffset {
		if _, err := db.Exec(`INSERT INTO commercial_policies(policy_name,policy_type,business_id,flat_amount_minor,rate_bps,gst_rate_bps,effective_from,status,created_by,approved_by,approved_at)
			VALUES ('QA replacement commission','commission_merchant_override',$1,0,700,1800,now()-interval '1 hour','approved',$2,$3,now())`, bizID, qaCust, rootID); err != nil {
			t.Fatal(err)
		}
		newRequest := httptest.NewRequest(http.MethodPost, "/api/v1/businesses/"+bizID+"/orders/quote", bytes.NewReader(qb))
		newRequest.SetPathValue("id", bizID)
		next := httptest.NewRecorder()
		opsSvc.CreateCheckoutQuote(next, newRequest, qaCust)
		var nextQuote struct {
			Data struct {
				QuoteID string `json:"quote_id"`
			} `json:"data"`
		}
		if next.Code != http.StatusCreated || json.Unmarshal(next.Body.Bytes(), &nextQuote) != nil {
			t.Fatalf("new quote after commercial policy change: %d %s", next.Code, next.Body.String())
		}
		var oldRate, newRate int
		if err := db.QueryRow(`SELECT max(c.commercial_rate_bps) FILTER(WHERE s.quote_id=$1),
			max(c.commercial_rate_bps) FILTER(WHERE s.quote_id=$2) FROM checkout_commercial_terms c
			JOIN checkout_tax_snapshots s ON s.id=c.checkout_tax_snapshot_id WHERE s.quote_id IN ($1,$2)`,
			qResp.Data.QuoteID, nextQuote.Data.QuoteID).Scan(&oldRate, &newRate); err != nil || oldRate != 500 || newRate != 700 {
			t.Fatalf("old quote rate=%d new quote rate=%d err=%v", oldRate, newRate, err)
		}
	}
	method := "upi"
	if isCOD {
		method = "cash_on_delivery"
		if _, err := db.Exec(`INSERT INTO income_tax_tds_rules(rule_name,statutory_section,applies_to,entity_type,rate_bps,no_pan_rate_bps,annual_threshold_minor,status,created_by,approved_by,approved_at)
			VALUES('QA COD below-threshold TDS','393(1)_Table_8(v)','merchant','all',100,500,1000000,'approved',$1,$2,now())`, qaCust, rootID); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`UPDATE financial_feature_config SET sandbox_cod_enabled=true,updated_by=$1,
			change_reason='Disposable COD reference order' WHERE singleton`, rootID); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO qa_cod_accounting_policies(commercial_policy_id,approval_reference)
			SELECT c.commercial_commission_policy_id,'Disposable COD reference order'
			FROM checkout_tax_snapshots s JOIN checkout_commercial_terms c ON c.checkout_tax_snapshot_id=s.id
			WHERE s.quote_id=$1`, qResp.Data.QuoteID); err != nil {
			t.Fatal(err)
		}
	}
	ob, _ := json.Marshal(map[string]any{"order_type": "food_delivery", "fulfillment_type": "delivery", "checkout_quote_id": qResp.Data.QuoteID, "payment_method": method})
	ro := httptest.NewRequest(http.MethodPost, "/api/v1/businesses/"+bizID+"/orders", bytes.NewReader(ob))
	ro.SetPathValue("id", bizID)
	ro.Header.Set("Idempotency-Key", uuid.NewString())
	rco := httptest.NewRecorder()
	opsSvc.CreateOrder(rco, ro, qaCust)
	var oResp struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rco.Body.Bytes(), &oResp)
	ordID := oResp.Data.ID
	if rco.Code != http.StatusCreated || ordID == "" {
		t.Fatalf("reference order creation: %d %s", rco.Code, rco.Body.String())
	}

	if !isCOD {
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
	}
	if runtimeMode != "" {
		rider := deliverReferenceOrder(t, db, ordID, bizID, qaCust, rootID)
		runtime := openQARefundRuntimeDB(t, db, dsn)
		ctx := context.Background()
		net := strings.HasPrefix(runtimeMode, "net")
		wantReceipt, wantPayable, wantDelivery, wantPlatform := int64(20500), int64(16852), int64(2000), int64(500)
		if net {
			mode := "partial_before_worker"
			wantReceipt, wantPayable, wantDelivery, wantPlatform = 17167, 14113, 1675, 418
			if runtimeMode == "net_cumulative" {
				mode = "cumulative_before_worker"
				wantReceipt, wantPayable, wantDelivery, wantPlatform = 16056, 13199, 1567, 391
			}
			verifyWorkerRefundRace(t, db, runtime, prov, ordID, qaCust, rootID, mode)
		} else if state, err := merchantfinance.ProcessAccountingEvent(ctx, runtime); err != nil || state != "merchant_posted" {
			t.Fatalf("runtime merchant recognition %q: %v", state, err)
		}
		if !isCOD {
			if state, err := merchantfinance.ProcessAccountingEvent(ctx, runtime); err != nil || state != "idle" {
				t.Fatalf("unprovisioned worker allocation %q: %v", state, err)
			}
			if _, err := db.Exec(`INSERT INTO qa_worker_receipt_allocation_policies(commercial_policy_id,approval_reference)
			SELECT c.commercial_commission_policy_id,'Disposable reference worker acceptance'
			FROM checkout_commercial_terms c JOIN order_tax_snapshots s ON s.quote_snapshot_id=c.checkout_tax_snapshot_id
			WHERE s.order_id=$1`, ordID); err != nil {
				t.Fatal(err)
			}
		}
		tx, err := runtime.BeginTxx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if state, err := merchantfinance.ProcessAccountingEvent(ctx, tx); err != nil || state != "posted" {
			t.Fatalf("runtime allocation before rollback %q: %v", state, err)
		}
		if err := tx.Rollback(); err != nil {
			t.Fatal(err)
		}
		results := make(chan string, 2)
		refundKey := ""
		if runtimeMode == "net_partial" {
			raceCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			defer cancel()
			allocation, err := runtime.BeginTxx(raceCtx, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer allocation.Rollback()
			var pid int
			if err := allocation.GetContext(raceCtx, &pid, "SELECT pg_backend_pid()"); err != nil {
				t.Fatal(err)
			}
			if state, err := merchantfinance.ProcessAccountingEvent(raceCtx, allocation); err != nil || state != "posted" {
				t.Fatalf("residual allocation lock holder %q: %v", state, err)
			}
			refundKey = uuid.NewString()
			req := httptest.NewRequestWithContext(raceCtx, http.MethodPost, "/refunds", strings.NewReader(`{"amount_minor":3333,"reason_code":"other"}`))
			req.SetPathValue("id", ordID)
			req.Header.Set("Idempotency-Key", refundKey)
			reply := make(chan *httptest.ResponseRecorder, 1)
			go func() {
				rec := httptest.NewRecorder()
				payments.NewServiceWithProvider(runtime, prov).RequestRefund(rec, req, qaCust)
				reply <- rec
			}()
			waitForAccountingBlock(t, raceCtx, db, pid)
			if err := allocation.Commit(); err != nil {
				t.Fatal(err)
			}
			if rec := <-reply; rec.Code != http.StatusCreated {
				t.Fatalf("refund request resumed after residual allocation: %d %s", rec.Code, rec.Body.String())
			}
		} else {
			for range 2 {
				go func() {
					state, err := merchantfinance.ProcessAccountingEvent(ctx, runtime)
					if err != nil {
						t.Errorf("runtime allocation after rollback: %v", err)
					}
					results <- state
				}()
			}
			first, second := <-results, <-results
			if !((first == "posted" && second == "idle") || (first == "idle" && second == "posted")) {
				t.Fatalf("concurrent allocation outcomes %q and %q", first, second)
			}
		}
		if state, err := merchantfinance.ProcessAccountingEvent(ctx, runtime); err != nil || state != "idle" {
			t.Fatalf("runtime allocation replay %q: %v", state, err)
		}
		var state string
		var journals int
		var receipt, payable, riderCost, deliveryFee, platformFee int64
		if err := db.QueryRow(`SELECT e.processing_state,p.net_payable_minor,
			(SELECT count(*) FROM financial_journals WHERE source_type='order_receipt_allocation' AND source_id=e.order_id::text),
			(SELECT sum(f.amount_minor) FROM financial_postings f JOIN financial_accounts a ON a.id=f.account_id
			 WHERE f.journal_id=e.allocation_journal_id AND a.account_code=CASE WHEN $2 THEN 'cod_collection_clearing' ELSE 'qa_customer_receipts' END AND f.side='debit'),
			(SELECT sum(x.amount_minor) FROM rider_earning_entries x JOIN rider_earning_financial_mappings m ON m.earning_entry_id=x.id
			 WHERE x.order_id=e.order_id AND x.entry_type='delivery_earning'),
			(SELECT sum(f.amount_minor) FROM financial_postings f JOIN financial_accounts a ON a.id=f.account_id
			 WHERE f.journal_id=e.allocation_journal_id AND a.account_code='delivery_fee_revenue' AND f.side='credit'),
			(SELECT sum(f.amount_minor) FROM financial_postings f JOIN financial_accounts a ON a.id=f.account_id
			 WHERE f.journal_id=e.allocation_journal_id AND a.account_code='platform_fee_revenue' AND f.side='credit')
			FROM qa_fulfillment_accounting_events e JOIN merchant_payable_snapshots p ON p.order_id=e.order_id WHERE e.order_id=$1`, ordID, isCOD).
			Scan(&state, &payable, &journals, &receipt, &riderCost, &deliveryFee, &platformFee); err != nil ||
			state != "posted" || payable != wantPayable || journals != 1 || receipt != wantReceipt || riderCost != 4000 || deliveryFee != wantDelivery || platformFee != wantPlatform {
			t.Fatalf("runtime state=%s payable=%d allocation journals=%d receipts=%d rider=%d delivery=%d platform=%d: %v",
				state, payable, journals, receipt, riderCost, deliveryFee, platformFee, err)
		}
		var denied *pgconn.PgError
		if _, err := runtime.Exec("SELECT public.post_system_receipt_allocation($1)", ordID); !errors.As(err, &denied) || denied.Code != "42501" {
			t.Fatalf("direct allocation access: %v", err)
		}
		var unapplied int64
		if err := db.Get(&unapplied, `SELECT COALESCE(sum(CASE WHEN p.side='credit' THEN p.amount_minor ELSE -p.amount_minor END),0)
			FROM financial_postings p JOIN financial_journals j ON j.id=p.journal_id
			JOIN financial_accounts a ON a.id=p.account_id WHERE a.account_code='qa_customer_receipts' AND j.status='posted'
			  AND ((j.source_type='order_receipt_allocation' AND j.source_id=$1::uuid::text)
			  OR (j.source_type='sandbox_payment_capture' AND j.source_id IN
				  (SELECT a.id::text FROM payment_attempts a JOIN payment_intents i ON i.id=a.payment_intent_id WHERE i.order_id=$1))
			  OR (j.source_type='sandbox_payment_refund' AND j.source_id IN
				  (SELECT r.id::text FROM payment_refunds r WHERE r.order_id=$1)))`, ordID); err != nil || unapplied != 0 {
			t.Fatalf("runtime unapplied receipts=%d: %v", unapplied, err)
		}
		t.Logf("runtime receipt allocation: order=%s receipt=%d payable=%d rider=%d", ordID, receipt, payable, riderCost)
		if (runtimeMode == "net_partial" || runtimeMode == "net_full") && os.Getenv("TEST_QA_TASK_D_REPORTS") == "1" {
			verifyUPITaskDRegister(t, stage3ops.NewService(db), rootID, ordID, "payment_attempts", "captured_minor", 20500)
			verifyUPITaskDRegister(t, stage3ops.NewService(db), rootID, ordID, "order_contribution", "rider_compensation_minor", 4000)
			verifyUPITaskDRegister(t, stage3ops.NewService(db), rootID, ordID, "refunds", "verified_refund_minor", 3333)
		}
		if runtimeMode == "partial" || runtimeMode == "full" || runtimeMode == "net_partial" || runtimeMode == "net_full" {
			verifyRefundAfterRuntimeAllocation(t, db, runtime, prov, ordID, qaCust, rootID, runtimeMode, refundKey)
			if runtimeMode == "net_partial" && os.Getenv("TEST_QA_TASK_D_REPORTS") == "1" {
				verifyUPITaskDRegister(t, stage3ops.NewService(db), rootID, ordID, "refunds", "verified_refund_minor", 6666)
			}
			if runtimeMode == "net_full" && os.Getenv("TEST_QA_TASK_D_REPORTS") == "1" {
				verifyUPITaskDRegister(t, stage3ops.NewService(db), rootID, ordID, "refunds", "verified_refund_minor", 20500)
			}
		} else if !net {
			reconcileReferenceSettlements(t, db, ordID, rider, rootID, p2, p3, p4)
		}
		return
	}
	_, _ = db.Exec(`UPDATE customer_orders SET status='delivered' WHERE id=$1::uuid`, ordID)

	if accountingWorker {
		var job string
		if err := db.Get(&job, `INSERT INTO delivery_jobs(order_id,business_id,locality_id,state,execution_state)
			VALUES($1,$2,'02200000-0000-4000-8000-000000000201','assigned','delivered') RETURNING id::text`, ordID, bizID); err != nil {
			t.Fatal(err)
		}
		for _, q := range []string{
			`INSERT INTO delivery_assignments(job_id,rider_user_id,state,ended_at) VALUES($1,$2,'released',now())`,
			`INSERT INTO delivery_execution_events(job_id,actor_user_id,actor_type,event_type,from_state,to_state)
				VALUES($1,$2,'rider','customer_otp_verified','en_route','delivered')`,
			`INSERT INTO delivery_verification_codes(job_id,issued_by,purpose,code_hmac,expires_at,consumed_at)
				VALUES($1,$2,'delivery',sha256(convert_to('fixture','UTF8')),now()+interval '1 minute',now())`,
		} {
			if _, err := db.Exec(q, job, rootID); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := db.Exec(`SELECT public.record_qa_fulfillment_accounting($1)`, job); err != nil {
			t.Fatal(err)
		}
		if mode := os.Getenv("TEST_QA_WORKER_REFUND_RACE"); mode != "" {
			verifyWorkerRefundRace(t, db, openQARefundRuntimeDB(t, db, dsn), prov, ordID, qaCust, rootID, mode)
			return
		}
		// The disposable bootstrap lacks the deployment's existing ledger read
		// grants. Deferred balance triggers run as the outer role at commit.
		if _, err := db.Exec(`GRANT SELECT ON financial_journals, financial_postings TO abashyaka_api`); err != nil {
			t.Fatal(err)
		}
		process := func(commit bool) (string, error) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			tx, err := db.BeginTxx(ctx, nil)
			if err != nil {
				return "", err
			}
			defer tx.Rollback()
			if _, err := tx.Exec(`SET LOCAL ROLE abashyaka_api`); err != nil {
				return "", err
			}
			outcome, err := merchantfinance.ProcessAccountingEvent(ctx, tx)
			if err == nil && commit {
				err = tx.Commit()
			}
			return outcome, err
		}
		setPosting := func(enabled bool) {
			t.Helper()
			if _, err := db.Exec(`UPDATE financial_feature_config SET financial_posting_enabled=$1,updated_by=$2,
				change_reason='Disposable accounting worker gate check' WHERE singleton`, enabled, rootID); err != nil {
				t.Fatal(err)
			}
		}
		setPosting(false)
		if state, err := process(true); err != nil || state != "disabled" {
			t.Fatalf("disabled worker returned %q: %v", state, err)
		}
		setPosting(true)
		// A refund holds the order lock before writing evidence or touching the
		// accounting event. The worker must skip that order without locking its event.
		orderTx, err := db.Beginx()
		if err != nil {
			t.Fatal(err)
		}
		defer orderTx.Rollback()
		if _, err := orderTx.Exec(`SELECT id FROM customer_orders WHERE id=$1 FOR UPDATE`, ordID); err != nil {
			t.Fatal(err)
		}
		if state, err := process(true); err != nil || state != "idle" {
			t.Fatalf("worker should skip locked order, got %q: %v", state, err)
		}
		if _, err := orderTx.Exec(`SELECT order_id FROM qa_fulfillment_accounting_events WHERE order_id=$1 FOR UPDATE NOWAIT`, ordID); err != nil {
			t.Fatalf("worker must leave accounting event available to order lock holder: %v", err)
		}
		if err := orderTx.Rollback(); err != nil {
			t.Fatal(err)
		}
		if state, err := process(false); err != nil || state != "merchant_posted" {
			if err != nil {
				t.Fatal(err)
			}
			t.Fatalf("worker before interruption returned %q", state)
		}
		var claims sync.WaitGroup
		outcomes := make(chan string, 4)
		for i := 0; i < 4; i++ {
			claims.Add(1)
			go func() {
				defer claims.Done()
				state, err := process(true)
				if err != nil {
					t.Errorf("worker claim: %v", err)
				}
				outcomes <- state
			}()
		}
		claims.Wait()
		close(outcomes)
		var successes int
		for outcome := range outcomes {
			if outcome == "merchant_posted" {
				successes++
			}
		}
		if successes != 1 {
			t.Fatalf("concurrent workers committed %d merchant journals", successes)
		}
		var state, actor string
		if err := db.QueryRow(`SELECT e.processing_state,j.system_actor FROM qa_fulfillment_accounting_events e
			JOIN financial_journals j ON j.id=e.merchant_journal_id WHERE e.order_id=$1`, ordID).Scan(&state, &actor); err != nil ||
			state != "merchant_posted" || actor != "qa_accounting" {
			t.Fatalf("worker event state=%q actor=%q err=%v", state, actor, err)
		}
		if _, err := db.Exec(`INSERT INTO payment_refunds(payment_intent_id,payment_attempt_id,order_id,customer_user_id,
			amount_minor,currency,reason_code,idempotency_key,request_fingerprint,requested_by)
			SELECT i.id,a.id,i.order_id,i.customer_user_id,100,'INR','other',gen_random_uuid(),
				sha256(convert_to('incomplete accounting test','UTF8')),i.customer_user_id
			FROM payment_intents i JOIN payment_attempts a ON a.payment_intent_id=i.id
			WHERE i.order_id=$1 AND a.status='succeeded'`, ordID); err == nil || !strings.Contains(err.Error(), "automatic order accounting is incomplete") {
			t.Fatalf("refund must be held while allocation and reversal are incomplete: %v", err)
		}
	} else {
		racc := httptest.NewRequest(http.MethodPost, "/api/v1/admin/merchant-payables/orders/"+ordID+"/accrue", nil)
		racc.SetPathValue("orderId", ordID)
		accrual := httptest.NewRecorder()
		mfSvc.Accrue(accrual, racc, rootID)
		if accrual.Code != http.StatusOK && accrual.Code != http.StatusCreated {
			t.Fatalf("merchant accrual: %d %s", accrual.Code, accrual.Body.String())
		}
	}
	var payableID string
	if err := db.Get(&payableID, `SELECT id::text FROM merchant_payable_snapshots WHERE order_id=$1::uuid`, ordID); err != nil {
		t.Fatal(err)
	}
	if merchantAccounting {
		var customer, supply, commission, gst, tcs, tds, net int64
		if err := db.QueryRow(`SELECT customer_gross_minor,partner_gross_minor,commission_minor,commission_gst_minor,gst_tcs_minor,income_tax_tds_minor,net_payable_minor
			FROM merchant_payable_snapshots WHERE id=$1`, payableID).Scan(&customer, &supply, &commission, &gst, &tcs, &tds, &net); err != nil {
			t.Fatal(err)
		}
		if customer != 20500 || supply != 18000 || commission != 900 || gst != 162 || tcs != 86 || tds != expectedTDS || net != 16852-expectedTDS {
			t.Fatalf("merchant recognition: customer=%d supply=%d commission=%d gst=%d tcs=%d tds=%d payable=%d", customer, supply, commission, gst, tcs, tds, net)
		}
		var credits int
		expectedCredits := 4
		if expectedTDS != 0 {
			expectedCredits++
		}
		if err := db.Get(&credits, `SELECT count(*) FROM merchant_payable_snapshots s
			JOIN financial_postings p ON p.journal_id=s.financial_journal_id JOIN financial_accounts a ON a.id=p.account_id
			WHERE s.id=$1 AND p.side='credit' AND (a.account_code,p.amount_minor) IN
			(('platform_commission_revenue',900),('platform_output_gst_liability',162),
			 ('gst_tcs_payable_liability',86),('merchant_payable_liability',$2::bigint),('income_tax_tds_payable_liability',$3::bigint))`,
			payableID, 16852-expectedTDS, expectedTDS); err != nil || credits != expectedCredits {
			t.Fatalf("merchant journal credits=%d err=%v", credits, err)
		}
		var workers sync.WaitGroup
		for i := 0; i < 4; i++ {
			workers.Add(1)
			go func() {
				defer workers.Done()
				retry := httptest.NewRequest(http.MethodPost, "/api/v1/admin/merchant-payables/orders/"+ordID+"/accrue", nil)
				retry.SetPathValue("orderId", ordID)
				w := httptest.NewRecorder()
				mfSvc.Accrue(w, retry, rootID)
				if (w.Code != http.StatusOK && w.Code != http.StatusCreated) || !strings.Contains(w.Body.String(), payableID) {
					t.Errorf("accrual replay: %d %s", w.Code, w.Body.String())
				}
			}()
		}
		workers.Wait()
		if expectedTDS != 0 {
			var attributed int64
			if err := db.Get(&attributed, `SELECT COALESCE(SUM(e.tds_amount_minor),0) FROM income_tax_tds_entries e
				JOIN payment_attempts a ON a.id=e.source_event_id
				JOIN payment_intents i ON i.id=a.payment_intent_id AND i.order_id=e.order_id
				WHERE e.order_id=$1 AND e.source_event_type='verified_payment_capture'`, ordID); err != nil || attributed != expectedTDS {
				t.Fatalf("exact withholding register attribution=%d expected=%d err=%v", attributed, expectedTDS, err)
			}
		}
		t.Logf("merchant accounting: receipt=%d commission=%d GST=%d TCS=%d TDS=%d payable=%d", customer, commission, gst, tcs, tds, net)
		tomorrow := time.Now().In(time.FixedZone("IST", 19800)).AddDate(0, 0, 1).Format(time.DateOnly)
		trial := httptest.NewRecorder()
		stage3ops.NewService(db).ExportCAReportCSV(trial,
			httptest.NewRequest(http.MethodGet, "/?type=trial_balance&scope=combined&date_from="+tomorrow+"&date_to="+tomorrow, nil), rootID)
		if trial.Code != http.StatusOK || !strings.Contains(trial.Body.String(), "merchant_fulfillment_cost,Merchant fulfillment cost (unclassified),expense,0,0,0,18000,18000") {
			t.Fatalf("opening and closing trial balance: %d %s", trial.Code, trial.Body.String())
		}
	}
	if os.Getenv("TEST_QA_RECEIPT_ALLOCATION") == "1" && !accountingWorker {
		tx, err := db.Beginx()
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		var apiCanAllocate bool
		if err := tx.Get(&apiCanAllocate, `SELECT has_function_privilege('abashyaka_api','public.post_system_receipt_allocation(uuid)','EXECUTE')`); err != nil || apiCanAllocate {
			t.Fatalf("application role must not be able to allocate before refund reversals: allowed=%t err=%v", apiCanAllocate, err)
		}
		var first, replay string
		if err := tx.Get(&first, `SELECT public.post_system_receipt_allocation($1)::text`, ordID); err != nil {
			t.Fatalf("allocate verified receipt: %v", err)
		}
		if err := tx.Get(&replay, `SELECT public.post_system_receipt_allocation($1)::text`, ordID); err != nil || replay != first {
			t.Fatalf("allocation replay=%q journal=%q err=%v", replay, first, err)
		}
		var debits, credits, expected int64
		if err := tx.Get(&expected, `SELECT grand_total_minor FROM order_tax_snapshots WHERE order_id=$1`, ordID); err != nil {
			t.Fatal(err)
		}
		if err := tx.QueryRow(`SELECT SUM(amount_minor) FILTER (WHERE side='debit'), SUM(amount_minor) FILTER (WHERE side='credit')
			FROM financial_postings WHERE journal_id=$1`, first).Scan(&debits, &credits); err != nil {
			t.Fatal(err)
		}
		if debits != expected || credits != expected {
			t.Fatalf("allocation debits=%d credits=%d expected=%d", debits, credits, expected)
		}
		var receiptDebit int64
		if err := tx.Get(&receiptDebit, `SELECT COALESCE(SUM(p.amount_minor),0) FROM financial_postings p
			JOIN payment_ledger_account_mappings m ON m.account_id=p.account_id
			WHERE p.journal_id=$1 AND p.side='debit' AND m.purpose='customer_receipts_unapplied'`, first); err != nil || receiptDebit != expected {
			t.Fatalf("expected allocation to clear the full receipt: debit=%d expected=%d err=%v", receiptDebit, expected, err)
		}
		t.Logf("allocated %d paise from unapplied receipts, journal debits=%d credits=%d", receiptDebit, debits, credits)
		if os.Getenv("TEST_QA_ALLOCATED_REFUND") == "1" {
			var allowed bool
			if err := tx.Get(&allowed, `SELECT has_function_privilege('abashyaka_api','public.post_system_allocated_refund(uuid,uuid)','EXECUTE')`); err != nil || allowed {
				t.Fatalf("allocated refund must remain unavailable to the application role: allowed=%t err=%v", allowed, err)
			}
			for _, amount := range []int64{3333, expected - 3333} {
				refund, provider := uuid.NewString(), uuid.NewString()
				exec := func(query string, args ...any) {
					t.Helper()
					if _, err := tx.Exec(query, args...); err != nil {
						t.Fatal(err)
					}
				}
				exec(`INSERT INTO payment_refunds(id,payment_intent_id,payment_attempt_id,order_id,customer_user_id,amount_minor,currency,reason_code,idempotency_key,request_fingerprint,requested_by)
					SELECT $1::uuid,i.id,a.id,i.order_id,i.customer_user_id,$2,'INR','other',gen_random_uuid(),sha256(convert_to($1::uuid::text,'UTF8')),i.customer_user_id
					FROM payment_intents i JOIN payment_attempts a ON a.payment_intent_id=i.id
					WHERE i.order_id=$3 AND a.status='succeeded'`, refund, amount, ordID)
				exec(`UPDATE payment_refunds SET status='approved',approved_by=$2 WHERE id=$1`, refund, rootID)
				exec(`UPDATE payment_refunds SET status='processing',provider_reference=$2 WHERE id=$1`, refund, provider)
				var evidence string
				if err := tx.Get(&evidence, `INSERT INTO payment_provider_events(provider,provider_event_id,provider_reference,event_type,amount_minor,currency,event_at,payload_sha256,signature_key_id)
					VALUES('grepmind_sandbox',$1::text,$1::text,'refund.succeeded',$2,'INR',now(),sha256(convert_to($1::text,'UTF8')),'qa-evidence') RETURNING id::text`, provider, amount); err != nil {
					t.Fatal(err)
				}
				var journal, retry string
				if err := tx.Get(&journal, `SELECT public.post_system_allocated_refund($1,$2)::text`, refund, evidence); err != nil {
					t.Fatal(err)
				}
				exec(`UPDATE payment_refunds SET status='succeeded',provider_event_id=$2,financial_journal_id=$3 WHERE id=$1`, refund, provider, journal)
				if err := tx.Get(&retry, `SELECT public.post_system_allocated_refund($1,$2)::text`, refund, evidence); err != nil || retry != journal {
					t.Fatalf("allocated refund replay journal=%q retry=%q err=%v", journal, retry, err)
				}
			}
			var refundedDebit, providerCredit, receiptRefund, recoverable int64
			if err := tx.QueryRow(`SELECT COALESCE(SUM(p.amount_minor) FILTER (WHERE p.side='debit'),0),
				COALESCE(SUM(p.amount_minor) FILTER (WHERE p.side='credit' AND m.purpose='provider_clearing'),0),
				COALESCE(SUM(p.amount_minor) FILTER (WHERE m.purpose='customer_receipts_unapplied'),0),
				COALESCE(SUM(p.amount_minor) FILTER (WHERE a.account_code='merchant_refund_recoverable'),0)
				FROM allocated_refund_journals r JOIN financial_postings p ON p.journal_id=r.refund_journal_id
				JOIN financial_accounts a ON a.id=p.account_id
				LEFT JOIN payment_ledger_account_mappings m ON m.account_id=p.account_id
				WHERE r.allocation_journal_id=$1`, first).Scan(&refundedDebit, &providerCredit, &receiptRefund, &recoverable); err != nil {
				t.Fatal(err)
			}
			if refundedDebit != expected || providerCredit != expected || receiptRefund != 0 || recoverable != 18000 {
				t.Fatalf("refund reversal totals: debit=%d provider=%d receipts=%d recoverable=%d", refundedDebit, providerCredit, receiptRefund, recoverable)
			}
			t.Logf("two allocated refunds reversed %d paise with %d paise merchant recoverable", providerCredit, recoverable)
		}
		if _, err := tx.Exec(`SET CONSTRAINTS ALL IMMEDIATE`); err != nil {
			t.Fatal(err)
		}
		if err := tx.Rollback(); err != nil {
			t.Fatal(err)
		}
	}
	if merchantAccounting {
		fullRefund := os.Getenv("TEST_QA_FULL_RECOGNIZED_REFUND") == "1"
		if mode := os.Getenv("TEST_QA_COMPONENT_REFUND"); mode != "" {
			runtimeDB := openQARefundRuntimeDB(t, db, dsn)
			var denied *pgconn.PgError
			if _, err := runtimeDB.Exec("SELECT public.post_system_receipt_allocation($1)", ordID); !errors.As(err, &denied) || denied.Code != "42501" {
				t.Fatalf("API role direct allocation must fail with insufficient privilege: %v", err)
			}
			var direct bool
			if err := runtimeDB.Get(&direct, `SELECT has_table_privilege(current_user,'qa_component_refunds','INSERT')
				OR has_table_privilege(current_user,'qa_component_refund_policies','INSERT')`); err != nil || direct {
				t.Fatalf("component refund direct write allowed=%t err=%v", direct, err)
			}
			componentSvc := payments.NewServiceWithProvider(runtimeDB, prov)
			if _, err := db.Exec(`INSERT INTO qa_component_refund_policies(commercial_policy_id,approval_reference,allow_tds_reversal)
				SELECT c.commercial_commission_policy_id,'Disposable approved proportional refund',$2
				FROM checkout_commercial_terms c JOIN order_tax_snapshots s ON s.quote_snapshot_id=c.checkout_tax_snapshot_id
				WHERE s.order_id=$1`, ordID, expectedTDS != 0); err != nil {
				t.Fatal(err)
			}
			requestFirst := mode == "request_before_allocation"
			allocationFirst := mode == "allocation_before_request"
			unallocated := mode == "unallocated" || mode == "refund_before_allocation" || requestFirst
			if !unallocated && !allocationFirst {
				if _, err := db.Exec(`SELECT public.post_system_receipt_allocation($1)`, ordID); err != nil {
					t.Fatalf("commit restricted QA allocation: %v", err)
				}
			}
			var batchID string
			fundingReuse := mode == "funding_reuse"
			simulationFirst := mode == "simulation_before_refund" || recoveryOffset
			simulationSecond := mode == "refund_before_simulation"
			approvalSecond := mode == "refund_before_approval"
			approvalFirst := mode == "approval_before_refund" || simulationFirst || simulationSecond
			settlementFirst := mode == "settlement_before_refund" || mode == "approval_before_refund" || simulationFirst
			transitionSecond := simulationSecond || approvalSecond
			settlementRace := mode == "refund_before_settlement" || settlementFirst || transitionSecond
			if mode == "settled" || mode == "pending" || settlementRace || fundingReuse {
				poolBody, _ := json.Marshal(map[string]any{"order_id": ordID, "amount_minor": 16852,
					"funding_reference": "QA-COMPONENT-" + ordID[:8], "reason": "Disposable merchant recovery fixture"})
				pool := httptest.NewRecorder()
				mfSvc.CreateQAFundingPool(pool, httptest.NewRequest(http.MethodPost, "/merchant/settlements/qa-funding-pools", bytes.NewReader(poolBody)), rootID, "qa")
				if pool.Code != http.StatusCreated {
					t.Fatalf("recovery fixture QA funding: %d %s", pool.Code, pool.Body.String())
				}
			}
			if mode == "settled" || mode == "pending" || approvalFirst || approvalSecond || fundingReuse {
				today := time.Now().UTC().Format(time.DateOnly)
				batchBody, _ := json.Marshal(map[string]any{"payable_ids": []string{payableID}, "period_start": today,
					"period_end": today, "idempotency_key": uuid.NewString()})
				batch := httptest.NewRecorder()
				mfSvc.CreateSettlement(batch, httptest.NewRequest(http.MethodPost, "/merchant/settlements", bytes.NewReader(batchBody)), rootID)
				var response struct {
					Data struct {
						ID string `json:"id"`
					} `json:"data"`
				}
				if batch.Code != http.StatusCreated || json.Unmarshal(batch.Body.Bytes(), &response) != nil || response.Data.ID == "" {
					t.Fatalf("recovery fixture settlement: %d %s", batch.Code, batch.Body.String())
				}
				batchID = response.Data.ID
				steps := []struct{ action, actor string }{{"review", p2}, {"approve", p3}, {"simulate", p4}, {"reconcile", p2}}
				if mode == "pending" || approvalFirst || approvalSecond {
					steps = steps[:1]
				}
				if simulationFirst || simulationSecond || fundingReuse {
					steps = steps[:2]
				}
				for _, step := range steps {
					req := httptest.NewRequest(http.MethodPost, "/merchant/settlements/"+response.Data.ID+"/"+step.action,
						strings.NewReader(`{"reason":"Disposable component recovery fixture"}`))
					req.SetPathValue("batchId", response.Data.ID)
					rec := httptest.NewRecorder()
					mfSvc.TransitionSettlement(rec, req, step.actor, step.action)
					if rec.Code != http.StatusOK {
						t.Fatalf("recovery fixture %s: %d %s", step.action, rec.Code, rec.Body.String())
					}
					if step.action == "approve" || step.action == "simulate" || step.action == "reconcile" {
						cancel := httptest.NewRequest(http.MethodPost, "/settlements/"+batchID+"/cancel",
							strings.NewReader(`{"reason":"Must preserve committed settlement"}`))
						cancel.SetPathValue("batchId", batchID)
						result := httptest.NewRecorder()
						mfSvc.TransitionSettlement(result, cancel, rootID, "cancel")
						if result.Code != http.StatusConflict || !strings.Contains(result.Body.String(), "INVALID_STATE") {
							t.Fatalf("cancellation after %s: %d %s", step.action, result.Code, result.Body.String())
						}
					}
				}
			}
			if fundingReuse {
				verifyFundingReuse(t, db, runtimeDB, batchID, payableID, rootID, p2, p3)
				return
			}
			type signedRefund struct {
				body          []byte
				at            time.Time
				id, reference string
			}
			var signedRefunds []signedRefund
			requestThroughService := requestFirst || allocationFirst || simulationFirst || transitionSecond
			if requestThroughService {
				if _, err := db.Exec(`GRANT SELECT ON users,user_roles,financial_access_grants,businesses TO abashyaka_api;
					GRANT UPDATE (id) ON users,payment_intents,payment_attempts TO abashyaka_api;
					GRANT INSERT ON payment_refunds TO abashyaka_api`); err != nil {
					t.Fatal(err)
				}
			}
			refundAmounts := []int64{3333, 17167}
			if settlementFirst || transitionSecond {
				refundAmounts = refundAmounts[:1]
			}
			for _, amount := range refundAmounts {
				refundID, reference := uuid.NewString(), uuid.NewString()
				if requestThroughService {
					ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
					defer cancel()
					key := uuid.NewString()
					request := httptest.NewRequestWithContext(ctx, http.MethodPost, "/refunds",
						strings.NewReader(fmt.Sprintf(`{"amount_minor":%d,"reason_code":"other"}`, amount)))
					request.SetPathValue("id", ordID)
					request.Header.Set("Idempotency-Key", key)
					result := httptest.NewRecorder()
					if allocationFirst && amount == 3333 {
						tx, err := db.BeginTxx(ctx, nil)
						if err != nil {
							t.Fatal(err)
						}
						defer tx.Rollback()
						var pid int
						if err := tx.GetContext(ctx, &pid, "SELECT pg_backend_pid()"); err != nil {
							t.Fatal(err)
						}
						var journal string
						if err := tx.GetContext(ctx, &journal, "SELECT public.post_system_receipt_allocation($1)::text", ordID); err != nil {
							t.Fatal(err)
						}
						done := make(chan struct{})
						go func() {
							defer close(done)
							componentSvc.RequestRefund(result, request, qaCust)
						}()
						waitForAccountingBlock(t, ctx, db, pid)
						if err := tx.Commit(); err != nil {
							t.Fatal(err)
						}
						<-done
					} else {
						componentSvc.RequestRefund(result, request, qaCust)
					}
					if result.Code != http.StatusCreated {
						t.Fatalf("customer refund request: %d %s", result.Code, result.Body.String())
					}
					if requestFirst && amount == 3333 {
						if _, err := db.ExecContext(ctx, "SELECT public.post_system_receipt_allocation($1)", ordID); err == nil ||
							!strings.Contains(err.Error(), "system receipt allocation is ineligible") {
							t.Fatalf("allocation must reject committed refund request: %v", err)
						}
					}
					if err := db.GetContext(ctx, &refundID, "SELECT id::text FROM payment_refunds WHERE order_id=$1 AND idempotency_key=$2", ordID, key); err != nil {
						t.Fatal(err)
					}
					review := httptest.NewRequestWithContext(ctx, http.MethodPost, "/refunds/review",
						strings.NewReader(`{"decision":"approve","reason":"Disposable refund ordering test"}`))
					review.SetPathValue("id", refundID)
					approved := httptest.NewRecorder()
					componentSvc.ReviewRefund(approved, review, rootID)
					if approved.Code != http.StatusOK {
						t.Fatalf("finance refund approval: %d %s", approved.Code, approved.Body.String())
					}
					if err := db.GetContext(ctx, &reference, "SELECT provider_reference FROM payment_refunds WHERE id=$1", refundID); err != nil {
						t.Fatal(err)
					}
				} else {
					if _, err := db.Exec(`INSERT INTO payment_refunds(id,payment_intent_id,payment_attempt_id,order_id,customer_user_id,
					amount_minor,currency,reason_code,idempotency_key,request_fingerprint,requested_by)
					SELECT $1::uuid,i.id,a.id,i.order_id,i.customer_user_id,$2,'INR','other',gen_random_uuid(),
						sha256(convert_to($1::uuid::text,'UTF8')),i.customer_user_id
					FROM payment_intents i JOIN payment_attempts a ON a.payment_intent_id=i.id
					WHERE i.order_id=$3 AND a.status='succeeded'`, refundID, amount, ordID); err != nil {
						t.Fatal(err)
					}
					if _, err := db.Exec(`UPDATE payment_refunds SET status='approved',approved_by=$2 WHERE id=$1`, refundID, rootID); err != nil {
						t.Fatal(err)
					}
					if _, err := db.Exec(`UPDATE payment_refunds SET status='processing',provider_reference=$2 WHERE id=$1`, refundID, reference); err != nil {
						t.Fatal(err)
					}
				}
				now := time.Now().UTC()
				raw, _ := json.Marshal(payments.VerifiedProviderEvent{ObjectType: "refund", Provider: "grepmind_sandbox",
					EventID: uuid.NewString(), ProviderReference: reference, Status: "succeeded", AmountMinor: amount, Currency: "INR", EventAt: now})
				signedRefunds = append(signedRefunds, signedRefund{raw, now, refundID, reference})
			}
			send := func(ctx context.Context, event signedRefund) {
				for i := 0; i < 2; i++ {
					req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/webhooks/grepmind_sandbox", bytes.NewReader(event.body))
					req.SetPathValue("provider", "grepmind_sandbox")
					req.Header.Set("X-Grepmind-Sandbox-Signature", prov.Sign(event.body, event.at))
					rec := httptest.NewRecorder()
					componentSvc.ReceiveSandboxWebhook(rec, req)
					if rec.Code != http.StatusOK {
						t.Errorf("component refund mode=%s replay=%d: %d %s", mode, i, rec.Code, rec.Body.String())
						return
					}
				}
			}
			if mode == "refund_before_allocation" || settlementRace {
				ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
				defer cancel()
				if settlementRace {
					// Mirror the deployment's settlement service privileges in
					// this disposable schema, without changing migration ACLs.
					if _, err := db.ExecContext(ctx, `GRANT SELECT ON users,user_roles,financial_access_grants,
						merchant_payable_adjustments,merchant_settlement_qa_funding_pools,
						merchant_settlement_funding_allocations TO abashyaka_api;
						GRANT SELECT,INSERT ON merchant_settlement_batches,merchant_settlement_batch_items TO abashyaka_api;
						GRANT UPDATE (id) ON merchant_payable_snapshots,merchant_settlement_batches TO abashyaka_api;
						GRANT INSERT ON merchant_finance_audit_events,merchant_settlement_events TO abashyaka_api`); err != nil {
						t.Fatal(err)
					}
				}
				if approvalFirst || approvalSecond {
					if _, err := db.ExecContext(ctx, `GRANT UPDATE (status,approved_by,approved_at,approval_reason,simulated_by,simulated_at,simulation_reason,financial_journal_id,reconciled_at)
						ON merchant_settlement_batches TO abashyaka_api;
						GRANT UPDATE (id) ON merchant_settlement_qa_funding_pools TO abashyaka_api;
						GRANT UPDATE (amount_minor) ON merchant_settlement_batch_items TO abashyaka_api;
						GRANT INSERT ON merchant_settlement_funding_allocations TO abashyaka_api`); err != nil {
						t.Fatal(err)
					}
				}
				// Pause the real callback after it has acquired the order lock
				// and reached the successful refund update. This trigger exists
				// only in the disposable database and never changes a row.
				if _, err := db.ExecContext(ctx, `CREATE FUNCTION public.qa_pause_refund_race()
					RETURNS trigger LANGUAGE plpgsql AS $body$
					BEGIN
						PERFORM pg_advisory_xact_lock(731205);
						RETURN NEW;
					END;
					$body$`); err != nil {
					t.Fatal(err)
				}
				trigger := `CREATE TRIGGER qa_pause_refund_race BEFORE UPDATE OF status ON payment_refunds
					FOR EACH ROW WHEN (NEW.status='succeeded') EXECUTE FUNCTION public.qa_pause_refund_race()`
				if settlementFirst {
					trigger = `CREATE TRIGGER qa_pause_settlement_race AFTER INSERT ON merchant_settlement_batch_items
						FOR EACH ROW EXECUTE FUNCTION public.qa_pause_refund_race()`
				}
				if approvalFirst {
					trigger = `CREATE TRIGGER qa_pause_approval_race AFTER UPDATE OF status ON merchant_settlement_batches
						FOR EACH ROW WHEN (NEW.status='approved') EXECUTE FUNCTION public.qa_pause_refund_race()`
				}
				if simulationFirst {
					trigger = `CREATE TRIGGER qa_pause_simulation_race AFTER UPDATE OF status ON merchant_settlement_batches
						FOR EACH ROW WHEN (NEW.status='simulated') EXECUTE FUNCTION public.qa_pause_refund_race()`
				}
				if transitionSecond {
					trigger = `CREATE TRIGGER qa_pause_pending_refund BEFORE UPDATE OF status ON payment_refunds
						FOR EACH ROW WHEN (NEW.status='reconciliation_required') EXECUTE FUNCTION public.qa_pause_refund_race()`
				}
				if _, err := db.ExecContext(ctx, trigger); err != nil {
					t.Fatal(err)
				}
				barrier, err := db.BeginTxx(ctx, nil)
				if err != nil {
					t.Fatal(err)
				}
				defer barrier.Rollback()
				var barrierPID int
				if err := barrier.GetContext(ctx, &barrierPID, "SELECT pg_backend_pid()"); err != nil {
					t.Fatal(err)
				}
				if _, err := barrier.ExecContext(ctx, "SELECT pg_advisory_xact_lock(731205)"); err != nil {
					t.Fatal(err)
				}
				refundDone := make(chan struct{})
				runRefund := func() {
					defer close(refundDone)
					if settlementFirst || transitionSecond {
						event := signedRefunds[0]
						req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/webhooks/grepmind_sandbox", bytes.NewReader(event.body))
						req.SetPathValue("provider", "grepmind_sandbox")
						req.Header.Set("X-Grepmind-Sandbox-Signature", prov.Sign(event.body, event.at))
						result := httptest.NewRecorder()
						componentSvc.ReceiveSandboxWebhook(result, req)
						if result.Code != http.StatusAccepted {
							t.Errorf("refund after committed draft: %d %s", result.Code, result.Body.String())
						}
						return
					}
					send(ctx, signedRefunds[0])
				}
				competingDone := make(chan error, 1)
				settlement := httptest.NewRecorder()
				settlementKey := uuid.NewString()
				if approvalFirst || approvalSecond {
					if err := db.GetContext(ctx, &settlementKey, "SELECT idempotency_key::text FROM merchant_settlement_batches WHERE id=$1", batchID); err != nil {
						t.Fatal(err)
					}
				}
				runCompetitor := func() {
					if approvalFirst || approvalSecond {
						action, actor := "approve", p3
						if simulationFirst || simulationSecond {
							action, actor = "simulate", p4
						}
						req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/settlements/"+batchID+"/"+action,
							strings.NewReader(`{"reason":"Disposable settlement and refund race"}`))
						req.SetPathValue("batchId", batchID)
						merchantfinance.NewService(runtimeDB, "qa").TransitionSettlement(settlement, req, actor, action)
						competingDone <- nil
						return
					}
					if settlementRace {
						today := time.Now().UTC().Format(time.DateOnly)
						body, err := json.Marshal(map[string]any{"payable_ids": []string{payableID},
							"period_start": today, "period_end": today, "idempotency_key": settlementKey})
						if err == nil {
							request := httptest.NewRequestWithContext(ctx, http.MethodPost, "/merchant/settlements", bytes.NewReader(body))
							merchantfinance.NewService(runtimeDB, "qa").CreateSettlement(settlement, request, rootID)
						}
						competingDone <- err
						return
					}
					// Invoke the existing restricted function as the disposable
					// migration owner. The API role still has no EXECUTE grant.
					_, err := db.ExecContext(ctx, "SELECT public.post_system_receipt_allocation($1)", ordID)
					competingDone <- err
				}
				if settlementFirst {
					go runCompetitor()
					settlementPID := waitForAccountingBlock(t, ctx, db, barrierPID)
					go runRefund()
					waitForAccountingBlock(t, ctx, db, settlementPID)
				} else {
					go runRefund()
					refundPID := waitForAccountingBlock(t, ctx, db, barrierPID)
					go runCompetitor()
					waitForAccountingBlock(t, ctx, db, refundPID)
				}
				if err := barrier.Commit(); err != nil {
					t.Fatal(err)
				}
				competingErr := <-competingDone
				<-refundDone
				if settlementFirst || transitionSecond {
					expectedStatus, expectedState := http.StatusCreated, "draft"
					if approvalFirst {
						expectedStatus, expectedState = http.StatusOK, "approved"
					}
					if simulationFirst {
						expectedState = "simulated"
					}
					if simulationSecond {
						expectedStatus = http.StatusConflict
					}
					if approvalSecond {
						expectedStatus, expectedState = http.StatusConflict, "reviewed"
					}
					if competingErr != nil || settlement.Code != expectedStatus {
						t.Fatalf("settlement must commit before refund: %d %s %v", settlement.Code, settlement.Body.String(), competingErr)
					}
					if transitionSecond && !strings.Contains(settlement.Body.String(), "REFUND_ACCOUNTING_REQUIRED") {
						t.Fatalf("verified refund must block competing settlement transition: %s", settlement.Body.String())
					}
					var drafts, verified, reversals int
					if err := db.QueryRow(`SELECT
						(SELECT count(*) FROM merchant_settlement_batches b JOIN merchant_settlement_batch_items i ON i.batch_id=b.id
						 WHERE b.idempotency_key=$1 AND b.status=$4 AND i.payable_id=$2 AND i.amount_minor=16852),
						(SELECT count(*) FROM payment_provider_events e JOIN payment_refunds r ON r.id=e.refund_id
						 WHERE r.order_id=$3 AND e.event_type='refund.succeeded' AND r.financial_journal_id IS NULL
						   AND e.processing_state='reconciliation_required' AND e.amount_minor=3333),
						(SELECT count(*) FROM qa_component_refunds WHERE payable_id=$2)`,
						settlementKey, payableID, ordID, expectedState).Scan(&drafts, &verified, &reversals); err != nil ||
						drafts != 1 || verified != 1 || reversals != 0 {
						t.Fatalf("settlement first draft=%d verified evidence=%d reversals=%d: %v", drafts, verified, reversals, err)
					}
					if _, err := db.ExecContext(ctx, `GRANT UPDATE (status,reviewed_by,reviewed_at,review_reason,
						approved_by,approved_at,approval_reason) ON merchant_settlement_batches TO abashyaka_api;
						GRANT UPDATE (id) ON merchant_settlement_qa_funding_pools TO abashyaka_api;
						GRANT UPDATE (amount_minor) ON merchant_settlement_batch_items TO abashyaka_api;
						GRANT INSERT ON merchant_settlement_funding_allocations TO abashyaka_api`); err != nil {
						t.Fatal(err)
					}
					var id string
					if err := db.GetContext(ctx, &id, "SELECT id::text FROM merchant_settlement_batches WHERE idempotency_key=$1", settlementKey); err != nil {
						t.Fatal(err)
					}
					service := merchantfinance.NewService(runtimeDB, "qa")
					steps := []struct {
						action, actor, code string
						status              int
					}{
						{"review", p2, "", http.StatusOK},
						{"approve", p3, "REFUND_ACCOUNTING_REQUIRED", http.StatusConflict},
						{"simulate", p4, "INVALID_STATE", http.StatusConflict},
					}
					if approvalFirst {
						steps = steps[2:]
						steps[0].code = "REFUND_ACCOUNTING_REQUIRED"
					}
					if simulationFirst || transitionSecond {
						steps = steps[:0]
					}
					for _, step := range steps {
						req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/settlements/"+id+"/"+step.action,
							strings.NewReader(`{"reason":"Disposable pending refund transition check"}`))
						req.SetPathValue("batchId", id)
						rec := httptest.NewRecorder()
						service.TransitionSettlement(rec, req, step.actor, step.action)
						if rec.Code != step.status || !strings.Contains(rec.Body.String(), step.code) {
							t.Fatalf("pending refund %s: %d %s", step.action, rec.Code, rec.Body.String())
						}
					}
					var funding, journals int
					expectedFunding := 0
					if approvalFirst {
						expectedFunding = 1
					}
					expectedSimulationJournals := 0
					if simulationFirst {
						expectedSimulationJournals = 1
					}
					if err := db.QueryRow(`SELECT
						(SELECT count(*) FROM merchant_settlement_funding_allocations WHERE batch_id=$1),
						(SELECT count(*) FROM financial_journals WHERE source_type='merchant_settlement_simulation' AND source_id=$1::uuid::text)`,
						id).Scan(&funding, &journals); err != nil || funding != expectedFunding || journals != expectedSimulationJournals {
						t.Fatalf("blocked settlement funding=%d simulation journals=%d: %v", funding, journals, err)
					}
					if _, err := db.ExecContext(ctx, "GRANT SELECT ON payout_transfers,merchant_settlement_events,businesses TO abashyaka_api"); err != nil {
						t.Fatal(err)
					}
					applyTransition := func(actor, reason, action string) *httptest.ResponseRecorder {
						body, _ := json.Marshal(map[string]string{"reason": reason})
						req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/settlements/"+id+"/"+action, bytes.NewReader(body))
						req.SetPathValue("batchId", id)
						rec := httptest.NewRecorder()
						service.TransitionSettlement(rec, req, actor, action)
						return rec
					}
					previousState := "reviewed"
					if simulationFirst {
						for _, action := range []string{"cancel", "request-funding-release", "approve-funding-release"} {
							if rec := applyTransition(p3, "Preserve executed settlement", action); rec.Code != http.StatusConflict {
								t.Fatalf("executed settlement %s: %d %s", action, rec.Code, rec.Body.String())
							}
						}
						if rec := applyTransition(p2, "Reconcile existing simulated settlement", "reconcile"); rec.Code != http.StatusOK {
							t.Fatalf("reconcile executed settlement: %d %s", rec.Code, rec.Body.String())
						}
					} else {
						action := "cancel"
						if approvalFirst {
							action = "request-funding-release"
						}
						if rec := applyTransition(qaCust, "Cancel before refund reconciliation", action); rec.Code != http.StatusForbidden {
							t.Fatalf("customer cancellation: %d %s", rec.Code, rec.Body.String())
						}
						if rec := applyTransition(p3, "", action); rec.Code != http.StatusBadRequest {
							t.Fatalf("cancellation without reason: %d %s", rec.Code, rec.Body.String())
						}
						if approvalFirst {
							if rec := applyTransition(p2, "Request release before refund reconciliation", action); rec.Code != http.StatusOK {
								t.Fatalf("request release: %d %s", rec.Code, rec.Body.String())
							}
							action = "approve-funding-release"
							if rec := applyTransition(p2, "Reject self approval", action); rec.Code != http.StatusForbidden {
								t.Fatalf("self-approved release: %d %s", rec.Code, rec.Body.String())
							}
						}
						results := make(chan *httptest.ResponseRecorder, 2)
						release := func() { results <- applyTransition(p3, "Cancel before refund reconciliation", action) }
						if approvalFirst {
							if _, err := db.ExecContext(ctx, `CREATE TRIGGER qa_pause_funding_release AFTER INSERT ON qa_settlement_funding_releases
							FOR EACH ROW EXECUTE FUNCTION public.qa_pause_refund_race()`); err != nil {
								t.Fatal(err)
							}
							lock, err := db.BeginTxx(ctx, nil)
							if err != nil {
								t.Fatal(err)
							}
							defer lock.Rollback()
							var lockPID int
							if err := lock.GetContext(ctx, &lockPID, "SELECT pg_backend_pid()"); err != nil {
								t.Fatal(err)
							}
							if _, err := lock.ExecContext(ctx, "SELECT pg_advisory_xact_lock(731205)"); err != nil {
								t.Fatal(err)
							}
							go release()
							releasePID := waitForAccountingBlock(t, ctx, db, lockPID)
							simulation := make(chan *httptest.ResponseRecorder, 1)
							go func() { simulation <- applyTransition(p4, "Race funding release against simulation", "simulate") }()
							waitForAccountingBlock(t, ctx, db, releasePID)
							go release()
							if err := lock.Commit(); err != nil {
								t.Fatal(err)
							}
							if rec := <-simulation; rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "INVALID_STATE") {
								t.Fatalf("simulation after committed funding release: %d %s", rec.Code, rec.Body.String())
							}
						} else {
							go release()
							go release()
						}
						for range 2 {
							if rec := <-results; rec.Code != http.StatusOK {
								t.Fatalf("authorized cancellation or retry: %d %s", rec.Code, rec.Body.String())
							}
						}
						if approvalFirst {
							previousState = "approved"
							for _, query := range []string{
								"DELETE FROM merchant_settlement_active_allocations WHERE false",
								"INSERT INTO qa_settlement_funding_releases SELECT * FROM qa_settlement_funding_releases WHERE false",
							} {
								var denied *pgconn.PgError
								if _, err := runtimeDB.ExecContext(ctx, query); !errors.As(err, &denied) || denied.Code != "42501" {
									t.Fatalf("direct settlement funding mutation should be denied: %v", err)
								}
							}
							var original, released, reserved int64
							if err := db.QueryRow(`SELECT
							(SELECT COALESCE(sum(amount_minor),0) FROM merchant_settlement_funding_allocations WHERE batch_id=$1),
							(SELECT COALESCE(sum(f.amount_minor),0) FROM qa_settlement_funding_releases x
							 JOIN merchant_settlement_funding_allocations f ON f.id=x.allocation_id WHERE x.batch_id=$1),
							(SELECT COALESCE(sum(amount_minor),0) FROM merchant_settlement_reserved_funding WHERE batch_id=$1)`,
								id).Scan(&original, &released, &reserved); err != nil || original != 16852 || released != original || reserved != 0 {
								t.Fatalf("released funding original=%d released=%d reserved=%d: %v", original, released, reserved, err)
							}
							t.Logf("approved release: preserved=%d released=%d reserved=%d", original, released, reserved)
						}
						var active, items, events int
						if err := db.QueryRow(`SELECT
						(SELECT count(*) FROM merchant_settlement_active_allocations WHERE payable_id=$2),
						(SELECT count(*) FROM merchant_settlement_batch_items i JOIN merchant_settlement_batches b ON b.id=i.batch_id
						 WHERE b.id=$1 AND b.status='cancelled' AND i.payable_id=$2 AND i.amount_minor=16852),
						(SELECT count(*) FROM merchant_settlement_events WHERE batch_id=$1 AND event_type='cancelled' AND actor_user_id=$3
						 AND reason='Cancel before refund reconciliation' AND metadata->>'previous_status'=$4)`,
							id, payableID, p3, previousState).Scan(&active, &items, &events); err != nil ||
							active != 0 || items != 1 || events != 1 {
							t.Fatalf("cancellation active=%d items=%d audit events=%d: %v", active, items, events, err)
						}
					}
					event := signedRefunds[0]
					prov.SetRefund(payments.ProviderRefund{Reference: event.reference, Status: "succeeded", Currency: "INR", AmountMinor: 3333})
					for range 2 {
						req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/refunds/"+event.id+"/reconcile", nil)
						req.SetPathValue("id", event.id)
						rec := httptest.NewRecorder()
						componentSvc.ReconcileSandboxRefund(rec, req, p3)
						if rec.Code != http.StatusOK {
							t.Fatalf("refund reconciliation or retry: %d %s", rec.Code, rec.Body.String())
						}
					}
					var count int
					var payable, commission, gst, tcs, tds, credit, provider, imbalance int64
					if err := db.QueryRow(`SELECT count(DISTINCT r.id),
						max(l.components[1]),max(l.components[2]),max(l.components[3]),max(l.components[4]),max(l.components[7]),
						max(d.grand_total_minor),
						sum(p.amount_minor) FILTER(WHERE a.account_code='qa_provider_clearing' AND p.side='credit'),
						sum(CASE WHEN p.side='debit' THEN p.amount_minor ELSE -p.amount_minor END)
						FROM payment_refunds r JOIN qa_component_refunds l ON l.refund_id=r.id AND l.journal_id=r.financial_journal_id
						JOIN billing_documents d ON d.id=l.credit_note_id
						JOIN financial_postings p ON p.journal_id=l.journal_id JOIN financial_accounts a ON a.id=p.account_id
						WHERE r.id=$1 AND r.status='succeeded'`, event.id).
						Scan(&count, &payable, &commission, &gst, &tcs, &tds, &credit, &provider, &imbalance); err != nil ||
						count != 1 || payable != 2739 || commission != 147 || gst != 26 || tcs != 14 || tds != 0 ||
						credit != 2926 || provider != 3333 || imbalance != 0 {
						t.Fatalf("reconciliation count=%d payable=%d commission=%d GST=%d TCS=%d TDS=%d credit=%d provider=%d imbalance=%d: %v",
							count, payable, commission, gst, tcs, tds, credit, provider, imbalance, err)
					}
					if simulationFirst {
						var recovery, liabilityDebit, clearing, released int64
						var state string
						if err := db.QueryRow(`SELECT b.status,
							(SELECT COALESCE(sum(p.amount_minor),0) FROM qa_component_refunds l JOIN financial_postings p ON p.journal_id=l.journal_id
							 JOIN financial_accounts a ON a.id=p.account_id WHERE l.refund_id=$2 AND a.account_code='merchant_refund_recoverable' AND p.side='debit'),
							(SELECT COALESCE(sum(p.amount_minor),0) FROM qa_component_refunds l JOIN financial_postings p ON p.journal_id=l.journal_id
							 JOIN financial_accounts a ON a.id=p.account_id WHERE l.refund_id=$2 AND a.account_code='merchant_payable_liability' AND p.side='debit'),
							(SELECT COALESCE(sum(p.amount_minor),0) FROM financial_postings p JOIN financial_accounts a ON a.id=p.account_id
							 WHERE p.journal_id=b.financial_journal_id AND a.account_code='simulated_merchant_settlement_clearing' AND p.side='credit'),
							(SELECT count(*) FROM qa_settlement_funding_releases WHERE batch_id=b.id)
							FROM merchant_settlement_batches b WHERE b.id=$1`, id, event.id).
							Scan(&state, &recovery, &liabilityDebit, &clearing, &released); err != nil ||
							state != "reconciled" || recovery != 2739 || liabilityDebit != 0 || clearing != 16852 || released != 0 {
							t.Fatalf("executed settlement state=%s recovery=%d liability debit=%d clearing=%d releases=%d: %v",
								state, recovery, liabilityDebit, clearing, released, err)
						}
						t.Logf("simulation-first refund reconciled: merchant recovery=%d original clearing=%d", recovery, clearing)
						if recoveryOffset {
							verifyRecoveryOffset(t, db, dsn, opsSvc, paySvc, qb, bizID, addrID, qaCust, rootID, p2, p3, p4, event.id, id)
						}
						return
					}
					t.Logf("cancelled %s batch once; released allocation and reconciled 3333 paise; outstanding payable=%d", previousState, 16852-payable)
					today := time.Now().UTC().Format(time.DateOnly)
					createReplacement := func(key string) *httptest.ResponseRecorder {
						body, _ := json.Marshal(map[string]any{"payable_ids": []string{payableID},
							"period_start": today, "period_end": today, "idempotency_key": key})
						rec := httptest.NewRecorder()
						service.CreateSettlement(rec, httptest.NewRequestWithContext(ctx, http.MethodPost, "/settlements", bytes.NewReader(body)), rootID)
						return rec
					}
					type attempt struct {
						key    string
						result *httptest.ResponseRecorder
					}
					attempts := make(chan attempt, 2)
					for range 2 {
						go func() {
							key := uuid.NewString()
							attempts <- attempt{key, createReplacement(key)}
						}()
					}
					var replacementKey string
					var conflicts int
					for range 2 {
						a := <-attempts
						switch {
						case a.result.Code == http.StatusCreated:
							replacementKey = a.key
						case a.result.Code == http.StatusConflict && strings.Contains(a.result.Body.String(), "PAYABLE_ALREADY_ALLOCATED"):
							conflicts++
						default:
							t.Fatalf("corrected replacement: %d %s", a.result.Code, a.result.Body.String())
						}
					}
					if replacementKey == "" || conflicts != 1 {
						t.Fatalf("expected one replacement and one allocation conflict, got key=%q conflicts=%d", replacementKey, conflicts)
					}
					if replay := createReplacement(replacementKey); replay.Code != http.StatusCreated ||
						!strings.Contains(replay.Body.String(), `"idempotent_replay":true`) {
						t.Fatalf("corrected replacement replay: %d %s", replay.Code, replay.Body.String())
					}
					var replacementID string
					if err := db.GetContext(ctx, &replacementID, "SELECT id::text FROM merchant_settlement_batches WHERE idempotency_key=$1", replacementKey); err != nil {
						t.Fatal(err)
					}
					if _, err := db.ExecContext(ctx, `GRANT UPDATE (simulated_by,simulated_at,simulation_reason,financial_journal_id,reconciled_at)
						ON merchant_settlement_batches TO abashyaka_api`); err != nil {
						t.Fatal(err)
					}
					for _, step := range []struct{ action, actor string }{{"review", p2}, {"approve", p3}, {"simulate", p4}, {"reconcile", p2}} {
						req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/settlements/"+replacementID+"/"+step.action,
							strings.NewReader(`{"reason":"Disposable corrected replacement settlement"}`))
						req.SetPathValue("batchId", replacementID)
						rec := httptest.NewRecorder()
						service.TransitionSettlement(rec, req, step.actor, step.action)
						if rec.Code != http.StatusOK {
							t.Fatalf("replacement %s: %d %s", step.action, rec.Code, rec.Body.String())
						}
					}
					var corrected, funded, clearing, outstanding, journalImbalance int64
					var state string
					if err := db.QueryRow(`SELECT b.status,i.amount_minor,
						(SELECT sum(f.amount_minor) FROM merchant_settlement_funding_allocations f WHERE f.batch_id=b.id),
						(SELECT sum(p.amount_minor) FROM financial_postings p JOIN financial_accounts a ON a.id=p.account_id
						 WHERE p.journal_id=b.financial_journal_id AND p.side='credit' AND a.account_code='simulated_merchant_settlement_clearing'),
						(SELECT sum(CASE WHEN p.side='credit' THEN p.amount_minor ELSE -p.amount_minor END)
						 FROM financial_postings p JOIN financial_accounts a ON a.id=p.account_id
						 WHERE a.account_code='merchant_payable_liability' AND p.journal_id IN
						   (s.financial_journal_id,b.financial_journal_id,(SELECT journal_id FROM qa_component_refunds WHERE refund_id=$2))),
						(SELECT sum(CASE WHEN p.side='credit' THEN p.amount_minor ELSE -p.amount_minor END)
						 FROM financial_postings p WHERE p.journal_id=b.financial_journal_id)
						FROM merchant_settlement_batches b JOIN merchant_settlement_batch_items i ON i.batch_id=b.id
						JOIN merchant_payable_snapshots s ON s.id=i.payable_id WHERE b.id=$1`, replacementID, event.id).
						Scan(&state, &corrected, &funded, &clearing, &outstanding, &journalImbalance); err != nil ||
						state != "reconciled" || corrected != 14113 || funded != corrected || clearing != corrected ||
						outstanding != 0 || journalImbalance != 0 {
						t.Fatalf("replacement state=%s item=%d funding=%d clearing=%d outstanding=%d imbalance=%d: %v",
							state, corrected, funded, clearing, outstanding, journalImbalance, err)
					}
					t.Logf("replacement reconciled: amount=%d funding=%d clearing=%d outstanding=%d", corrected, funded, clearing, outstanding)
					if approvalFirst {
						var available int64
						if err := db.GetContext(ctx, &available, `SELECT q.amount_minor-COALESCE((
							SELECT sum(f.amount_minor) FROM merchant_settlement_reserved_funding f
							WHERE f.funding_type='synthetic_qa_pool' AND f.funding_source_id=q.id),0)
							FROM merchant_settlement_qa_funding_pools q WHERE q.order_id=$1`, ordID); err != nil || available != 2739 {
							t.Fatalf("QA pool after corrected replacement available=%d: %v", available, err)
						}
					}
					return
				}
				var allocations int
				if settlementRace {
					if competingErr != nil || settlement.Code != http.StatusConflict ||
						!strings.Contains(settlement.Body.String(), "REFUND_ACCOUNTING_REQUIRED") {
						t.Fatalf("settlement after verified refund: %d %s %v", settlement.Code, settlement.Body.String(), competingErr)
					}
					if err := db.Get(&allocations, `SELECT count(*) FROM merchant_settlement_batches
						WHERE idempotency_key=$1`, settlementKey); err != nil || allocations != 0 {
						t.Fatalf("refund won the race but settlement batches=%d: %v", allocations, err)
					}
				} else if competingErr == nil || !strings.Contains(competingErr.Error(), "system receipt allocation is ineligible") {
					t.Fatalf("allocation after verified refund: %v", competingErr)
				} else if err := db.Get(&allocations, `SELECT count(*) FROM financial_journals
					WHERE source_type='order_receipt_allocation' AND source_id=$1`, ordID); err != nil || allocations != 0 {
					t.Fatalf("refund won the order lock but allocation journals=%d: %v", allocations, err)
				}
			}
			if mode == "pending" {
				event := signedRefunds[0]
				req := httptest.NewRequest(http.MethodPost, "/webhooks/grepmind_sandbox", bytes.NewReader(event.body))
				req.SetPathValue("provider", "grepmind_sandbox")
				req.Header.Set("X-Grepmind-Sandbox-Signature", prov.Sign(event.body, event.at))
				rec := httptest.NewRecorder()
				componentSvc.ReceiveSandboxWebhook(rec, req)
				if rec.Code != http.StatusAccepted {
					t.Fatalf("pending settlement refund: %d %s", rec.Code, rec.Body.String())
				}
				var count int
				if err := db.Get(&count, "SELECT count(*) FROM qa_component_refunds WHERE payable_id=$1", payableID); err != nil || count != 0 {
					t.Fatalf("pending settlement posted %d component refunds: %v", count, err)
				}
				approval := httptest.NewRequest(http.MethodPost, "/merchant/settlements/"+batchID+"/approve",
					strings.NewReader(`{"reason":"Disposable pending refund acceptance"}`))
				approval.SetPathValue("batchId", batchID)
				result := httptest.NewRecorder()
				mfSvc.TransitionSettlement(result, approval, p3, "approve")
				if result.Code != http.StatusConflict || !strings.Contains(result.Body.String(), "REFUND_ACCOUNTING_REQUIRED") {
					t.Fatalf("pending refund settlement approval: %d %s", result.Code, result.Body.String())
				}
				return
			}
			var callbacks sync.WaitGroup
			for _, event := range signedRefunds {
				if mode == "concurrent" {
					callbacks.Add(1)
					go func(event signedRefund) {
						defer callbacks.Done()
						send(context.Background(), event)
					}(event)
					continue
				}
				send(context.Background(), event)
			}
			callbacks.Wait()
			if requestFirst || allocationFirst {
				var count int
				want := 0
				if allocationFirst {
					want = 1
				}
				if err := db.Get(&count, `SELECT count(*) FROM financial_journals
					WHERE source_type='order_receipt_allocation' AND source_id=$1 AND status='posted'`, ordID); err != nil || count != want {
					t.Fatalf("committed receipt allocations=%d, want %d: %v", count, want, err)
				}
			}
			var credits, payableDebit, recoverable, receiptDebit, notes int64
			if err := db.QueryRow(`SELECT
				COALESCE(sum(p.amount_minor) FILTER(WHERE p.side='credit' AND a.account_code='qa_provider_clearing'),0),
				COALESCE(sum(p.amount_minor) FILTER(WHERE p.side='debit' AND a.account_code='merchant_payable_liability'),0),
				COALESCE(sum(p.amount_minor) FILTER(WHERE p.side='debit' AND a.account_code='merchant_refund_recoverable'),0),
				COALESCE(sum(p.amount_minor) FILTER(WHERE p.side='debit' AND a.account_code='qa_customer_receipts'),0),
				(SELECT sum(d.grand_total_minor) FROM qa_component_refunds l JOIN billing_documents d ON d.id=l.credit_note_id WHERE l.payable_id=$1)
				FROM qa_component_refunds r JOIN financial_postings p ON p.journal_id=r.journal_id
				JOIN financial_accounts a ON a.id=p.account_id WHERE r.payable_id=$1`, payableID).
				Scan(&credits, &payableDebit, &recoverable, &receiptDebit, &notes); err != nil {
				t.Fatal(err)
			}
			expectedPayable, expectedRecovery, expectedReceipt := 16852-expectedTDS, int64(0), int64(0)
			if unallocated {
				expectedReceipt = 20500
			}
			if mode == "settled" {
				expectedPayable, expectedRecovery = 0, 16852-expectedTDS
			}
			if credits != 20500 || notes != 18000 || payableDebit != expectedPayable || recoverable != expectedRecovery || receiptDebit != expectedReceipt {
				t.Fatalf("component totals provider=%d notes=%d payable=%d recovery=%d receipt=%d", credits, notes, payableDebit, recoverable, receiptDebit)
			}
			var verified, imbalanced int
			if err := db.QueryRow(`SELECT
				(SELECT count(*) FROM qa_component_refunds l
				 JOIN payment_provider_events e ON e.id=l.event_id AND e.refund_id=l.refund_id
				 JOIN payment_refunds r ON r.id=l.refund_id AND r.financial_journal_id=l.journal_id
				 WHERE l.payable_id=$1 AND r.status='succeeded' AND e.event_type='refund.succeeded'
				   AND e.processing_state='processed' AND e.amount_minor=r.amount_minor),
				(SELECT count(*) FROM (
				   SELECT p.journal_id FROM qa_component_refunds l JOIN financial_postings p ON p.journal_id=l.journal_id
				   WHERE l.payable_id=$1 GROUP BY p.journal_id
				   HAVING sum(CASE WHEN p.side='debit' THEN p.amount_minor ELSE -p.amount_minor END)<>0
				 ) imbalance)`, payableID).Scan(&verified, &imbalanced); err != nil || verified != 2 || imbalanced != 0 {
				t.Fatalf("component evidence=%d imbalanced journals=%d: %v", verified, imbalanced, err)
			}
			var tcsReversed, tdsReversed int64
			if err := db.QueryRow(`SELECT
				(SELECT COALESCE(sum(total_tcs_minor),0) FROM gst_tcs_entries WHERE order_id=$1 AND entry_type='refund_reversal'),
				(SELECT COALESCE(sum(tds_amount_minor),0) FROM income_tax_tds_entries
				 WHERE order_id=$1 AND entry_type='reversal' AND reverses_entry_id IS NOT NULL)`,
				ordID).Scan(&tcsReversed, &tdsReversed); err != nil || tcsReversed != 86 || tdsReversed != expectedTDS {
				t.Fatalf("component register reversal TCS=%d TDS=%d err=%v", tcsReversed, tdsReversed, err)
			}
			t.Logf("%s: provider=%d notes=%d payable=%d recovery=%d receipt=%d", mode, credits, notes, payableDebit, recoverable, receiptDebit)
			return
		}
		if os.Getenv("TEST_QA_RECOGNIZED_REFUND_HOLD") == "1" || fullRefund {
			today := time.Now().UTC().Format(time.DateOnly)
			poolBody, _ := json.Marshal(map[string]any{"order_id": ordID, "amount_minor": 18000,
				"funding_reference": "QA-REFUND-HOLD-" + ordID[:8], "reason": "Disposable refund hold funding"})
			pool := httptest.NewRecorder()
			mfSvc.CreateQAFundingPool(pool, httptest.NewRequest(http.MethodPost, "/merchant/settlements/qa-funding-pools", bytes.NewReader(poolBody)), rootID, "qa")
			if pool.Code != http.StatusCreated {
				t.Fatalf("refund fixture QA funding: %d %s", pool.Code, pool.Body.String())
			}
			draft := func() *httptest.ResponseRecorder {
				body, _ := json.Marshal(map[string]any{"payable_ids": []string{payableID},
					"period_start": today, "period_end": today, "idempotency_key": uuid.NewString()})
				rec := httptest.NewRecorder()
				mfSvc.CreateSettlement(rec, httptest.NewRequest(http.MethodPost, "/merchant/settlements", bytes.NewReader(body)), rootID)
				return rec
			}
			var batch struct {
				Data struct {
					ID string `json:"id"`
				} `json:"data"`
			}
			refundAmount := int64(3333)
			if fullRefund {
				refundAmount = 20500
				if _, err := db.Exec(`INSERT INTO qa_full_refund_policies(commercial_policy_id,approval_reference)
					SELECT c.commercial_commission_policy_id,'Isolated QA full refund policy'
					FROM checkout_commercial_terms c JOIN order_tax_snapshots s ON s.quote_snapshot_id=c.checkout_tax_snapshot_id
					WHERE s.order_id=$1`, ordID); err != nil {
					t.Fatal(err)
				}
			} else {
				first := draft()
				if first.Code != http.StatusCreated || json.Unmarshal(first.Body.Bytes(), &batch) != nil || batch.Data.ID == "" {
					t.Fatalf("draft before verified refund: %d %s", first.Code, first.Body.String())
				}
			}
			refundID, ref := uuid.NewString(), uuid.NewString()
			if _, err := db.Exec(`INSERT INTO payment_refunds(id,payment_intent_id,payment_attempt_id,order_id,customer_user_id,
				amount_minor,currency,reason_code,idempotency_key,request_fingerprint,requested_by)
				SELECT $1::uuid,i.id,a.id,i.order_id,i.customer_user_id,$3,'INR','other',gen_random_uuid(),
					sha256(convert_to($1::uuid::text,'UTF8')),i.customer_user_id
				FROM payment_intents i JOIN payment_attempts a ON a.payment_intent_id=i.id
				WHERE i.order_id=$2 AND a.status='succeeded'`, refundID, ordID, refundAmount); err != nil {
				t.Fatal(err)
			}
			for _, statement := range []struct{ query, value string }{
				{`UPDATE payment_refunds SET status='approved',approved_by=$2 WHERE id=$1`, rootID},
				{`UPDATE payment_refunds SET status='processing',provider_reference=$2 WHERE id=$1`, ref},
			} {
				if _, err := db.Exec(statement.query, refundID, statement.value); err != nil {
					t.Fatal(err)
				}
			}
			now := time.Now().UTC()
			providerEvent := payments.VerifiedProviderEvent{ObjectType: "refund", Provider: "grepmind_sandbox",
				EventID: uuid.NewString(), ProviderReference: ref, Status: "succeeded", AmountMinor: refundAmount, Currency: "INR", EventAt: now}
			raw, _ := json.Marshal(providerEvent)
			req := httptest.NewRequest(http.MethodPost, "/webhooks/grepmind_sandbox", bytes.NewReader(raw))
			req.SetPathValue("provider", "grepmind_sandbox")
			req.Header.Set("X-Grepmind-Sandbox-Signature", prov.Sign(raw, now))
			webhook := httptest.NewRecorder()
			refundSvc := paySvc
			if fullRefund {
				refundSvc = payments.NewServiceWithProvider(openQARefundRuntimeDB(t, db, dsn), prov)
			}
			refundSvc.ReceiveSandboxWebhook(webhook, req)
			if fullRefund {
				if webhook.Code != http.StatusOK {
					t.Fatalf("full refund webhook: %d %s", webhook.Code, webhook.Body.String())
				}
				var note, provider, payableDebit, tcsReversal int64
				if err := db.QueryRow(`SELECT d.grand_total_minor,
					(SELECT sum(p.amount_minor) FROM financial_postings p JOIN financial_accounts a ON a.id=p.account_id
					 WHERE p.journal_id=r.financial_journal_id AND p.side='credit' AND a.account_code='qa_provider_clearing'),
					(SELECT sum(p.amount_minor) FROM financial_postings p JOIN financial_accounts a ON a.id=p.account_id
					 WHERE p.journal_id=l.reversal_journal_id AND p.side='debit' AND a.account_code='merchant_payable_liability'),
					(SELECT sum(total_tcs_minor) FROM gst_tcs_entries WHERE order_id=r.order_id AND entry_type='refund_reversal')
					FROM qa_full_merchant_refund_links l JOIN payment_refunds r ON r.id=l.refund_id AND r.status='succeeded'
					JOIN billing_documents d ON d.id=l.credit_note_id AND d.original_document_id IS NOT NULL AND d.is_synthetic_qa
					WHERE l.refund_id=$1`, refundID).Scan(&note, &provider, &payableDebit, &tcsReversal); err != nil ||
					note != 18000 || provider != 20500 || payableDebit != 16852 || tcsReversal != 86 {
					t.Fatalf("full refund note=%d provider=%d payable reversal=%d TCS=%d err=%v", note, provider, payableDebit, tcsReversal, err)
				}
				if got := draft(); got.Code != http.StatusConflict || !strings.Contains(got.Body.String(), "REFUND_ACCOUNTING_REQUIRED") {
					t.Fatalf("fully refunded payable accepted for settlement: %d %s", got.Code, got.Body.String())
				}
				replay := httptest.NewRequest(http.MethodPost, "/webhooks/grepmind_sandbox", bytes.NewReader(raw))
				replay.SetPathValue("provider", "grepmind_sandbox")
				replay.Header.Set("X-Grepmind-Sandbox-Signature", prov.Sign(raw, now))
				replayResponse := httptest.NewRecorder()
				refundSvc.ReceiveSandboxWebhook(replayResponse, replay)
				if replayResponse.Code != http.StatusOK || !strings.Contains(replayResponse.Body.String(), "duplicate") {
					t.Fatalf("full refund replay: %d %s", replayResponse.Code, replayResponse.Body.String())
				}
				var unbalancedAccounts int
				if err := db.Get(&unbalancedAccounts, `SELECT count(*) FROM (
					SELECT p.account_id FROM qa_full_merchant_refund_links l JOIN financial_postings p
					ON p.journal_id IN (l.original_journal_id,l.reversal_journal_id) WHERE l.refund_id=$1
					GROUP BY p.account_id HAVING sum(CASE WHEN p.side='debit' THEN p.amount_minor ELSE -p.amount_minor END) <> 0
				) accounts`, refundID); err != nil || unbalancedAccounts != 0 {
					t.Fatalf("original merchant journal failed to net to zero: accounts=%d err=%v", unbalancedAccounts, err)
				}
				var noteID string
				if err := db.Get(&noteID, `SELECT credit_note_id::text FROM qa_full_merchant_refund_links WHERE refund_id=$1`, refundID); err != nil {
					t.Fatal(err)
				}
				t.Setenv("APP_ENV", "test")
				brokenStorage := filepath.Join(t.TempDir(), "not-a-directory")
				if err := os.WriteFile(brokenStorage, []byte("fixture"), 0600); err != nil {
					t.Fatal(err)
				}
				t.Setenv("BILLING_PRIVATE_STORAGE_DIR", brokenStorage)
				billingSvc := billing.NewService(db)
				download := func(actor, scope, id string) *httptest.ResponseRecorder {
					w := httptest.NewRecorder()
					billingSvc.DownloadDocumentPDF(w, httptest.NewRequest(http.MethodGet, "/", nil), actor, noteID, scope, id)
					return w
				}
				if got := download(qaCust, "customer", qaCust); got.Code != http.StatusInternalServerError {
					t.Fatalf("PDF failure status=%d", got.Code)
				}
				t.Setenv("BILLING_PRIVATE_STORAGE_DIR", t.TempDir())
				for _, request := range []struct{ actor, scope, id string }{
					{qaCust, "customer", qaCust}, {rootID, "merchant", bizID},
				} {
					got := download(request.actor, request.scope, request.id)
					if got.Code != http.StatusOK || !bytes.HasPrefix(got.Body.Bytes(), []byte("%PDF-")) ||
						!bytes.Contains(got.Body.Bytes(), []byte("SYNTHETIC QA DOCUMENT")) || got.Header().Get("Cache-Control") != "no-store" {
						t.Fatalf("unusable private credit-note download for %s: status=%d", request.scope, got.Code)
					}
				}
				if denied := download(p2, "customer", p2); denied.Code != http.StatusForbidden {
					t.Fatalf("cross-customer credit-note PDF was not denied: %d", denied.Code)
				}
				if denied := download(rootID, "merchant", uuid.NewString()); denied.Code != http.StatusForbidden {
					t.Fatalf("cross-business credit-note PDF was not denied: %d", denied.Code)
				}
				t.Logf("full refund credited provider %d with linked credit note %d and payable reversal %d", provider, note, payableDebit)
				return
			}
			if webhook.Code != http.StatusAccepted || !strings.Contains(webhook.Body.String(), "reconciliation_required") {
				t.Fatalf("recognized refund webhook: %d %s", webhook.Code, webhook.Body.String())
			}
			var saved bool
			if err := db.Get(&saved, `SELECT r.financial_journal_id IS NULL AND r.failure_code='recognized_refund_pending'
				AND e.processing_state='reconciliation_required' FROM payment_refunds r JOIN payment_provider_events e ON e.refund_id=r.id
				WHERE r.id=$1 AND e.provider_event_id=$2`, refundID, providerEvent.EventID); err != nil || !saved {
				t.Fatalf("recognized refund evidence retained=%t err=%v", saved, err)
			}
			if _, err := db.Exec(`UPDATE merchant_settlement_batches SET status='cancelled' WHERE id=$1`, batch.Data.ID); err != nil {
				t.Fatal(err)
			}
			if got := draft(); got.Code != http.StatusConflict || !strings.Contains(got.Body.String(), "REFUND_ACCOUNTING_REQUIRED") {
				t.Fatalf("settlement held without a replacement allocation: %d %s", got.Code, got.Body.String())
			}
		}
		return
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
	var b1 struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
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
	var aResp struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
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
				var br struct {
					Data struct {
						ID string `json:"id"`
					} `json:"data"`
				}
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

func verifyUPITaskDRegister(t *testing.T, service *stage3ops.Service, actor, order, kind, metric string, expected int64) {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/?scope=synthetic_only&type="+kind+"&order_id="+order, nil)
	service.ExportCAReportCSV(rec, req, actor)
	if rec.Code != 200 {
		t.Fatalf("%s export: %d %s", kind, rec.Code, rec.Body.String())
	}
	rows, err := csv.NewReader(rec.Body).ReadAll()
	if err != nil || len(rows) < 2 {
		t.Fatalf("%s export rows: %v %v", kind, rows, err)
	}
	for i, column := range rows[0] {
		if column != metric {
			continue
		}
		var actual int64
		for _, row := range rows[1:] {
			n, err := strconv.ParseInt(row[i], 10, 64)
			if err != nil {
				t.Fatal(err)
			}
			actual += n
		}
		if actual != expected {
			t.Fatalf("%s %s=%d, want %d", kind, metric, actual, expected)
		}
		t.Logf("Task D %s %s=%d", kind, metric, actual)
		return
	}
	t.Fatalf("metric %s missing from %s", metric, kind)
}
