package stage3ops

import (
	"context"
	"net/http"

	"grepmind-near/backend/internal/financialledger"

	"github.com/jmoiron/sqlx"
)

// SystemHealthSummary represents global financial readiness, worker state,
// trial balance, and live gate status for Admin Finance Overview.
type SystemHealthSummary struct {
	AccountingWorkerStatus string   `json:"accounting_worker_status"`
	PendingEvents          int      `json:"pending_events"`
	FailedEvents           int      `json:"failed_events"`
	DraftSettlements       int      `json:"draft_settlements"`
	LiveGatesEnabled       int      `json:"live_gates_enabled"`
	LiveGatesTotal         int      `json:"live_gates_total"`
	RequiredAccountsReady  bool     `json:"required_accounts_ready"`
	MissingAccounts        []string `json:"missing_accounts"`
	TrialBalanceBalanced   bool     `json:"trial_balance_balanced"`
	TotalDebitsMinor       int64    `json:"total_debits_minor"`
	TotalCreditsMinor      int64    `json:"total_credits_minor"`
	LastFailureOrderID     string   `json:"last_failure_order_id,omitempty"`
	LastFailureCode        string   `json:"last_failure_code,omitempty"`
}

var requiredFinancialAccountCodes = []string{
	"rider_fulfillment_cost",
	"rider_payable_liability",
	"merchant_fulfillment_cost",
	"merchant_payable_liability",
	"qa_customer_receipts",
	"cod_collection_clearing",
	"platform_commission_revenue",
	"platform_output_gst_liability",
	"gst_tcs_payable_liability",
	"income_tax_tds_payable_liability",
}

// EvaluateSystemHealthTx inspects global financial readiness without mutating state.
func EvaluateSystemHealthTx(ctx context.Context, tx *sqlx.Tx) (SystemHealthSummary, error) {
	out := SystemHealthSummary{
		LiveGatesTotal:        7,
		RequiredAccountsReady: true,
		MissingAccounts:       []string{},
	}

	var presentCodes []string
	if err := tx.SelectContext(ctx, &presentCodes, `
		SELECT account_code FROM financial_accounts WHERE is_enabled = true
	`); err != nil {
		return out, err
	}
	present := make(map[string]bool, len(presentCodes))
	for _, code := range presentCodes {
		present[code] = true
	}
	for _, req := range requiredFinancialAccountCodes {
		if !present[req] {
			out.RequiredAccountsReady = false
			out.MissingAccounts = append(out.MissingAccounts, req)
		}
	}

	var gates [7]bool
	if err := tx.QueryRowContext(ctx, `
		SELECT upi_enabled, cod_enabled, merchant_settlement_enabled, payout_enabled,
		       real_money_enabled, statutory_tax_enabled, statutory_billing_enabled
		FROM financial_feature_config WHERE singleton
	`).Scan(&gates[0], &gates[1], &gates[2], &gates[3], &gates[4], &gates[5], &gates[6]); err == nil {
		for _, g := range gates {
			if g {
				out.LiveGatesEnabled++
			}
		}
	}

	_ = tx.QueryRowContext(ctx, `
		SELECT COUNT(*) FILTER (WHERE processing_state IN ('pending', 'merchant_posted')),
		       COUNT(*) FILTER (WHERE processing_state = 'failed')
		FROM qa_fulfillment_accounting_events
	`).Scan(&out.PendingEvents, &out.FailedEvents)

	_ = tx.QueryRowContext(ctx, `
		SELECT order_id::text, COALESCE(last_failure_code, '')
		FROM qa_fulfillment_accounting_events
		WHERE processing_state = 'failed'
		ORDER BY created_at DESC LIMIT 1
	`).Scan(&out.LastFailureOrderID, &out.LastFailureCode)

	_ = tx.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM merchant_settlement_batches WHERE status = 'draft'
	`).Scan(&out.DraftSettlements)

	_ = tx.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(CASE WHEN p.side='debit' THEN p.amount_minor ELSE 0 END), 0),
		       COALESCE(SUM(CASE WHEN p.side='credit' THEN p.amount_minor ELSE 0 END), 0)
		FROM financial_postings p
		JOIN financial_journals j ON j.id = p.journal_id
		WHERE j.status = 'posted'
	`).Scan(&out.TotalDebitsMinor, &out.TotalCreditsMinor)
	out.TrialBalanceBalanced = out.TotalDebitsMinor == out.TotalCreditsMinor

	if !out.RequiredAccountsReady || out.FailedEvents > 0 || !out.TrialBalanceBalanced {
		out.AccountingWorkerStatus = "Degraded"
	} else {
		out.AccountingWorkerStatus = "Healthy"
	}
	return out, nil
}

// GetSystemHealth handles GET /api/v1/admin/finance/system-health.
func (s *Service) GetSystemHealth(w http.ResponseWriter, r *http.Request, actor string) {
	var summary SystemHealthSummary
	err := s.db.Transaction(r.Context(), func(tx *sqlx.Tx) error {
		if err := financialledger.AuthorizeReadTx(r.Context(), tx, actor); err != nil {
			return err
		}
		var err error
		summary, err = EvaluateSystemHealthTx(r.Context(), tx)
		return err
	})
	if err != nil {
		writeError(w, 500, "SYSTEM_HEALTH_ERROR", "Failed to evaluate financial system health.")
		return
	}
	writeJSON(w, 200, summary)
}
