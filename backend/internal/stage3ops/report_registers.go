package stage3ops

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	"grepmind-near/backend/internal/financialledger"
)

type operationalCARegister struct {
	title, columns, query, timeColumn string
	qaOnly, current                   bool
}

type merchantReportActorKey struct{}

var operationalCARegisters = map[string]operationalCARegister{
	"rider_treasury": {
		title: "Rider Treasury Balances", qaOnly: true, current: true,
		columns: "fund_id source_id evidence_reference verified_minor reserved_minor executed_minor available_minor reconciliation_difference_minor",
		query: `SELECT id::text fund_id,source_id::text,evidence_reference,verified_minor,reserved_minor,executed_minor,
			available_minor,verified_minor-reserved_minor-executed_minor-available_minor reconciliation_difference_minor
			FROM qa_rider_treasury_balances`,
	},
	"rider_treasury_history": {
		title: "Rider Treasury History", qaOnly: true, timeColumn: "activity_at",
		columns: "batch_id fund_id rider_user_id settlement_status transfer_id funding_status amount_minor reserved_at released_at",
		query: `SELECT r.batch_id::text,r.fund_id::text,b.rider_user_id::text,r.settlement_status,
			COALESCE(r.transfer_id::text,'') transfer_id,r.funding_status,r.amount_minor,
			r.created_at::text reserved_at,COALESCE(r.released_at::text,'') released_at,r.created_at activity_at
			FROM qa_rider_treasury_reservation_status r JOIN ca_report_rider_settlement_parties b ON b.batch_id=r.batch_id`,
	},
	"accounting_exceptions": {
		title: "Accounting Exceptions", qaOnly: true, current: true,
		columns: "order_id business_id reference_code processing_state attempts failure_code next_attempt_at",
		query: `SELECT e.order_id::text,o.business_id::text,o.reference_code,e.processing_state,e.attempts,
			COALESCE(e.last_failure_code,'') failure_code,e.next_attempt_at::text
			FROM qa_fulfillment_accounting_events e JOIN customer_orders o ON o.id=e.order_id WHERE e.processing_state<>'posted'`,
	},
	"payment_attempts": {
		title: "Payment Attempts", timeColumn: "activity_at",
		columns: "attempt_id order_id business_id reference_code payment_method provider status amount_minor currency captured_minor",
		query: `SELECT p.id::text attempt_id,o.id::text order_id,o.business_id::text,o.reference_code,
			COALESCE(o.payment_method,'upi') payment_method,p.provider,p.status,p.amount_minor,p.currency,
			COALESCE(c.amount_minor,0)::bigint captured_minor,COALESCE(c.posted_at,p.created_at) activity_at,
			CASE WHEN p.provider='grepmind_sandbox' THEN true ELSE ts.is_synthetic_qa END synthetic_scope
			FROM payment_attempts p JOIN payment_intents i ON i.id=p.payment_intent_id JOIN customer_orders o ON o.id=i.order_id
			LEFT JOIN ca_report_order_tax_basis ts ON ts.order_id=o.id
			LEFT JOIN LATERAL (SELECT j.posted_at,sum(l.amount_minor)::bigint amount_minor
				FROM financial_journals j JOIN financial_postings l ON l.journal_id=j.id
				WHERE j.status='posted' AND j.source_type='sandbox_payment_capture' AND j.source_event='verified_capture'
					AND j.source_id=p.id::text AND l.side='credit'
				GROUP BY j.posted_at ORDER BY j.posted_at LIMIT 1) c ON true`,
	},
	"refunds": {
		title: "Refund Reconciliation", qaOnly: true, timeColumn: "activity_at",
		columns: "refund_id order_id business_id reference_code status amount_minor verified_refund_minor posted_journal_credit_minor failure_code",
		query: `SELECT r.id::text refund_id,o.id::text order_id,o.business_id::text,o.reference_code,
			r.status,r.amount_minor,
			CASE WHEN r.status='succeeded' AND EXISTS (SELECT 1 FROM financial_journals j
				WHERE j.id=r.financial_journal_id AND j.status='posted') THEN r.amount_minor ELSE 0 END verified_refund_minor,
			COALESCE((SELECT sum(p.amount_minor) FROM financial_postings p
				JOIN financial_journals j ON j.id=p.journal_id AND j.status='posted'
				WHERE p.journal_id=r.financial_journal_id AND p.side='credit'),0) posted_journal_credit_minor,
			COALESCE(r.failure_code,'') failure_code,r.updated_at activity_at
			FROM payment_refunds r JOIN customer_orders o ON o.id=r.order_id WHERE r.provider='grepmind_sandbox'`,
	},
	"cod_settlement_funding": {
		title: "COD Settlement Funding", qaOnly: true, timeColumn: "activity_at",
		columns: "batch_id order_id business_id rider_user_id reference_code settlement_status remittance_id collection_id amount_minor",
		query: `SELECT b.batch_id::text,c.order_id::text,b.business_id::text,c.rider_user_id::text,o.reference_code,
			b.settlement_status,f.funding_source_id::text remittance_id,c.id::text collection_id,
			f.amount_minor,COALESCE(b.approved_at,b.activity_at) activity_at
			FROM merchant_settlement_reserved_funding f JOIN ca_report_merchant_settlements b ON b.batch_id=f.batch_id
			JOIN ca_report_cod_collection_evidence c ON c.id=f.cod_collection_id JOIN customer_orders o ON o.id=c.order_id
			WHERE f.funding_type='verified_cod_remittance'`,
	},
	"merchant_payables": {
		title: "Merchant Payables", timeColumn: "activity_at",
		columns: "payable_id order_id business_id reference_code payment_method customer_gross_minor partner_gross_minor commission_minor net_payable_minor adjustment_minor outstanding_minor",
		query: `SELECT payable_id::text,order_id::text,business_id::text,reference_code,COALESCE(payment_method,'') payment_method,
			customer_gross_minor,partner_gross_minor,commission_minor,net_payable_minor,adjustment_minor,outstanding_minor,
			activity_at,synthetic_scope FROM ca_report_merchant_payables`,
	},
	"merchant_settlements": {
		title: "Merchant Settlement History", qaOnly: true, timeColumn: "activity_at",
		columns: "batch_id business_id settlement_status funding_mode period_start period_end payable_minor adjustment_minor simulated_net_minor",
		query: `SELECT batch_id::text,business_id::text,settlement_status,funding_mode,
			period_start::text,period_end::text,payable_minor,adjustment_minor,simulated_net_minor,activity_at
			FROM ca_report_merchant_settlements`,
	},
	"recognized_income_expense": {
		title: "Recognized Income and Expense", timeColumn: "activity_at",
		columns: "account_code account_class display_name source_type source_event journal_id currency debit_minor credit_minor recognized_minor",
		query: `SELECT a.account_code,a.account_class,a.display_name,j.source_type,j.source_event,j.id::text journal_id,
			p.currency,CASE WHEN p.side='debit' THEN p.amount_minor ELSE 0 END debit_minor,
			CASE WHEN p.side='credit' THEN p.amount_minor ELSE 0 END credit_minor,
			CASE WHEN p.side=a.normal_side THEN p.amount_minor ELSE -p.amount_minor END recognized_minor,
			j.posted_at activity_at FROM financial_journals j JOIN financial_postings p ON p.journal_id=j.id
			JOIN financial_accounts a ON a.id=p.account_id
			WHERE j.status='posted' AND a.account_class IN ('revenue','income','expense')`,
	},
	"statutory_ledger": {
		title: "Statutory Ledger Movements", timeColumn: "activity_at",
		columns: "account_code source_type source_event journal_id currency debit_minor credit_minor liability_movement_minor",
		query: `SELECT a.account_code,j.source_type,j.source_event,j.id::text journal_id,p.currency,
			CASE WHEN p.side='debit' THEN p.amount_minor ELSE 0 END debit_minor,
			CASE WHEN p.side='credit' THEN p.amount_minor ELSE 0 END credit_minor,
			CASE WHEN p.side='credit' THEN p.amount_minor ELSE -p.amount_minor END liability_movement_minor,j.posted_at activity_at
			FROM financial_journals j JOIN financial_postings p ON p.journal_id=j.id JOIN financial_accounts a ON a.id=p.account_id
			WHERE j.status='posted' AND a.account_class='liability' AND a.account_code ~ '(gst|tcs|tds)'`,
	},
	"order_contribution": {
		title: "Recorded Order Contribution", timeColumn: "activity_at",
		columns: "order_id business_id reference_code category payment_method order_value_minor checkout_platform_discount_minor revenue_minor refund_revenue_movement_minor direct_expense_minor rider_compensation_minor recorded_contribution_minor cost_coverage",
		query:   contributionQuery,
	},
	"category_contribution": {
		title: "Recorded Category Contribution", timeColumn: "activity_at",
		columns: "order_id business_id reference_code category payment_method order_value_minor checkout_platform_discount_minor revenue_minor refund_revenue_movement_minor direct_expense_minor rider_compensation_minor recorded_contribution_minor cost_coverage",
		query:   contributionQuery,
	},
	"cod_cash_movements": {
		title: "COD Cash Movements", qaOnly: true, timeColumn: "activity_at",
		columns: "rider_user_id source_type source_id collected_minor verified_remitted_minor rider_cash_movement_minor",
		query: `SELECT evidence.rider_user_id::text,j.source_type,j.source_id,
			CASE WHEN p.side='debit' THEN p.amount_minor ELSE 0 END collected_minor,
			CASE WHEN p.side='credit' THEN p.amount_minor ELSE 0 END verified_remitted_minor,
			CASE WHEN p.side='debit' THEN p.amount_minor ELSE -p.amount_minor END rider_cash_movement_minor,j.posted_at activity_at
			FROM (
				SELECT rider_user_id,financial_journal_id FROM ca_report_cod_collection_evidence
				UNION ALL SELECT rider_user_id,financial_journal_id FROM ca_report_verified_remittance_evidence
			) evidence JOIN financial_journals j ON j.id=evidence.financial_journal_id AND j.status='posted'
			JOIN financial_postings p ON p.journal_id=j.id JOIN financial_accounts a ON a.id=p.account_id
			WHERE a.account_code='rider_cash_receivable'`,
	},
	"rider_settlements": {
		title: "Rider Treasury Settlements", qaOnly: true, timeColumn: "activity_at",
		columns: "batch_id rider_user_id settlement_status net_payout_minor",
		query: `SELECT batch_id::text,rider_user_id::text,settlement_status,net_payout_minor,activity_at
			FROM ca_report_rider_settlement_parties`,
	},
	"merchant_recovery_offsets": {
		title: "Merchant Recovery Offsets", qaOnly: true, timeColumn: "activity_at",
		columns: "adjustment_id recovery_refund_id business_id order_id amount_minor",
		query: `SELECT adjustment_id::text,recovery_refund_id::text,business_id::text,order_id::text,amount_minor,activity_at
			FROM ca_report_merchant_recovery_offsets`,
	},
}

// Journal linkage determines recognized amounts. The order snapshot supplies
// the order basis and classification, independently of receipt balances.
const contributionQuery = `SELECT o.id::text order_id,o.business_id::text,o.reference_code,
	COALESCE(NULLIF(o.platform_vertical,''),'unclassified') category,COALESCE(o.payment_method,'') payment_method,
	ts.grand_total_minor order_value_minor,ts.platform_discount_minor checkout_platform_discount_minor,
	lines.revenue_minor,lines.refund_revenue_movement_minor,
	lines.direct_expense_minor,lines.rider_compensation_minor,
	lines.revenue_minor-COALESCE(lines.direct_expense_minor,0) recorded_contribution_minor,
	'Recorded components only; gateway charges without linked postings are unavailable; checkout discounts are shown separately' cost_coverage,
	o.created_at activity_at,ts.is_synthetic_qa synthetic_scope
	FROM customer_orders o JOIN ca_report_order_tax_basis ts ON ts.order_id=o.id
	CROSS JOIN LATERAL (
		SELECT sum(CASE p.side WHEN 'credit' THEN p.amount_minor ELSE -p.amount_minor END)
			FILTER (WHERE a.account_class='revenue') revenue_minor,
		sum(CASE p.side WHEN 'credit' THEN p.amount_minor ELSE -p.amount_minor END)
			FILTER (WHERE a.account_class='revenue' AND j.source_type IN
				('merchant_component_refund','merchant_full_refund_reversal','allocated_receipt_refund')) refund_revenue_movement_minor,
		sum(CASE p.side WHEN 'debit' THEN p.amount_minor ELSE -p.amount_minor END)
			FILTER (WHERE a.account_class='expense') direct_expense_minor,
		sum(CASE p.side WHEN 'debit' THEN p.amount_minor ELSE -p.amount_minor END)
			FILTER (WHERE a.account_code='rider_fulfillment_cost') rider_compensation_minor
		FROM financial_journals j JOIN financial_postings p ON p.journal_id=j.id JOIN financial_accounts a ON a.id=p.account_id
		WHERE j.status='posted' AND (
			(j.source_type IN ('merchant_payable_accrual','order_receipt_allocation') AND j.source_id=o.id::text)
			OR (j.source_type IN ('merchant_component_refund','merchant_full_refund_reversal','allocated_receipt_refund')
				AND EXISTS (SELECT 1 FROM payment_refunds r WHERE r.id::text=j.source_id AND r.order_id=o.id))
			OR (j.source_type='rider_earning_accrual' AND j.source_event='earning_recognized' AND EXISTS (
				SELECT 1 FROM ca_report_rider_earning_orders e WHERE e.earning_id::text=j.source_id AND e.order_id=o.id))
		)
	) lines WHERE lines.revenue_minor IS NOT NULL`

func (s *Service) buildOperationalCARegister(ctx context.Context, r *http.Request, kind, scope string, from, to time.Time) (*caReportTable, error) {
	def := operationalCARegisters[kind]
	if def.qaOnly && scope == "non_synthetic" {
		return nil, errTrialBalanceScope
	}
	ledger := kind == "recognized_income_expense" || kind == "statutory_ledger"
	if ledger && scope != "combined" {
		return nil, errTrialBalanceScope
	}
	if def.current && (!from.IsZero() || !to.IsZero()) {
		return nil, fmt.Errorf("%w: this register reports current balances only", errInvalidReportPeriod)
	}
	columns := strings.Fields(def.columns)
	args := []any{}
	query := "SELECT " + strings.Join(columns, ",") + " FROM (" + def.query + ") AS report WHERE true"
	add := func(condition string, value any) {
		args = append(args, value)
		query += fmt.Sprintf(" AND "+condition, len(args))
	}
	if kind == "payment_attempts" || kind == "merchant_payables" || kind == "order_contribution" || kind == "category_contribution" {
		query += " AND " + scopePredicate(scope, "synthetic_scope")
	}
	if actor, ok := r.Context().Value(merchantReportActorKey{}).(string); ok {
		add("public.can_read_merchant_ca_report(business_id::uuid,$%d::uuid)", actor)
	}
	if !from.IsZero() {
		add(def.timeColumn+" >= $%d", from)
	}
	if !to.IsZero() {
		add(def.timeColumn+" < $%d", to)
	}
	for _, name := range []string{"business_id", "rider_user_id", "order_id", "reference_code", "payment_method", "settlement_status", "category"} {
		value := strings.TrimSpace(r.URL.Query().Get(name))
		if value == "" {
			continue
		}
		if !strings.Contains(" "+def.columns+" ", " "+name+" ") || len(value) > 100 {
			return nil, fmt.Errorf("%w: %s is unavailable for this register", errInvalidReportPeriod, name)
		}
		add(name+" = $%d", value)
	}
	if kind == "category_contribution" {
		columns = strings.Fields("category order_count order_value_minor checkout_platform_discount_minor revenue_minor refund_revenue_movement_minor direct_expense_minor rider_compensation_minor recorded_contribution_minor cost_coverage")
		query = `SELECT category,count(*) order_count,sum(order_value_minor) order_value_minor,
			sum(checkout_platform_discount_minor) checkout_platform_discount_minor,sum(revenue_minor) revenue_minor,
			sum(refund_revenue_movement_minor) refund_revenue_movement_minor,sum(direct_expense_minor) direct_expense_minor,
			sum(rider_compensation_minor) rider_compensation_minor,sum(recorded_contribution_minor) recorded_contribution_minor,
			min(cost_coverage) cost_coverage FROM (` + query + `) orders GROUP BY category`
	}
	rows, err := s.scanCARegister(ctx, query+" ORDER BY "+strings.Join(columns, ", "), args...)
	if err != nil {
		return nil, err
	}
	numeric := map[int]bool{}
	for i, col := range columns {
		numeric[i] = strings.HasSuffix(col, "_minor") || col == "attempts" || col == "order_count"
	}
	return caRegister(def.title, rows, numeric, columns...), nil
}

func (s *Service) GetCAReportRows(w http.ResponseWriter, r *http.Request, actorID string) {
	if err := s.db.Transaction(r.Context(), func(tx *sqlx.Tx) error {
		return financialledger.AuthorizeReadTx(r.Context(), tx, actorID)
	}); err != nil {
		handleErr(w, err)
		return
	}
	s.writeCAReportPage(w, r)
}

func (s *Service) writeCAReportPage(w http.ResponseWriter, r *http.Request) {
	page := 1
	if value := r.URL.Query().Get("page"); value != "" {
		var err error
		page, err = strconv.Atoi(value)
		if err != nil || page < 1 || page > 1001 {
			writeCAExportError(w, errInvalidReportPeriod)
			return
		}
	}
	table, err := s.buildCAReportData(r.Context(), r, strings.TrimSpace(r.URL.Query().Get("type")))
	if err != nil {
		writeCAExportError(w, err)
		return
	}
	const pageSize = 50
	total := len(table.Rows)
	start := min((page-1)*pageSize, total)
	end := min(start+pageSize, total)
	writeJSON(w, 200, map[string]any{
		"title": table.SheetName, "headers": table.Headers, "rows": append([][]string{}, table.Rows[start:end]...),
		"total": total, "page": page, "page_size": pageSize,
	})
}

func (s *Service) MerchantCAReport(w http.ResponseWriter, r *http.Request, actorID, business, format string) {
	env := strings.ToLower(strings.TrimSpace(os.Getenv("APP_ENV")))
	if env != "qa" && env != "test" {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Merchant accounting reports are available in isolated QA.")
		return
	}
	var allowed bool
	if err := s.db.Transaction(r.Context(), func(tx *sqlx.Tx) error {
		return tx.GetContext(r.Context(), &allowed, `SELECT public.can_read_merchant_ca_report($1,$2)`, business, actorID)
	}); err != nil {
		handleErr(w, err)
		return
	}
	if !allowed {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Merchant accounting report was not found for this business.")
		return
	}
	kind := r.URL.Query().Get("type")
	if kind != "merchant_payables" && kind != "merchant_settlements" {
		writeCAExportError(w, errInvalidReportType)
		return
	}
	request := r.Clone(context.WithValue(r.Context(), merchantReportActorKey{}, actorID))
	query := request.URL.Query()
	query.Set("business_id", business)
	query.Set("scope", "synthetic_only")
	request.URL.RawQuery = query.Encode()
	if format == "rows" {
		s.writeCAReportPage(w, request)
		return
	}
	table, err := s.buildCAReportData(request.Context(), request, kind)
	if err != nil {
		writeCAExportError(w, err)
		return
	}
	if format == "csv" {
		writeCAReportCSV(w, request, kind, table)
		return
	}
	writeCAReportXLSX(w, request, kind, table)
}
