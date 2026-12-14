package stage3ops

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"abashyaka/backend/internal/financialledger"
)

func (s *Service) GetCAReportSummary(w http.ResponseWriter, r *http.Request, actorID string) {
	if err := s.db.Transaction(r.Context(), func(tx *sqlx.Tx) error {
		return financialledger.AuthorizeReadTx(r.Context(), tx, actorID)
	}); err != nil {
		handleErr(w, err)
		return
	}

	scope, err := resolveReportScope(r)
	if err != nil {
		writeError(w, 403, "SYNTHETIC_REPORT_FORBIDDEN", err.Error())
		return
	}
	docScope := scopePredicate(scope, "is_synthetic_qa")
	bizScope := scopePredicate(scope, "p.synthetic_scope")
	if scope == "combined" {
		bizScope = "TRUE"
	}

	var summary struct {
		TotalOrdersMinor       int64  `db:"total_orders_minor" json:"gmv_minor"`
		MerchantGSTMinor       int64  `db:"merchant_gst_minor" json:"merchant_gst_collected_minor"`
		PlatformGSTMinor       int64  `db:"platform_gst_minor" json:"platform_output_gst_minor"`
		CreditNoteMinor        int64  `db:"credit_note_minor" json:"credit_notes_minor"`
		TCSMinor               int64  `db:"tcs_minor" json:"gst_tcs_minor"`
		TDSMinor               int64  `db:"tds_minor" json:"income_tax_tds_minor"`
		MerchantPayableMinor   *int64 `db:"merchant_payable_minor" json:"merchant_payable_minor,omitempty"`
		CommissionRevenueMinor *int64 `db:"commission_revenue_minor" json:"commission_revenue_minor,omitempty"`
		PendingAccounting      *int64 `json:"pending_fulfillment_accounting,omitempty"`
		FailedAccounting       *int64 `json:"failed_fulfillment_accounting,omitempty"`
		MerchantPosted         *int64 `json:"merchant_posted_fulfillment_accounting,omitempty"`
		VerifiedRefundsPending *int64 `json:"verified_refunds_pending_accounting,omitempty"`
	}
	if err := s.db.GetContext(r.Context(), &summary.TotalOrdersMinor, `SELECT COALESCE(SUM(grand_total_minor),0) FROM billing_documents WHERE document_type IN ('tax_invoice','bill_of_supply','commercial_bill') AND issuer_type IN ('merchant','platform_eco') AND status='issued' AND `+docScope); err != nil {
		handleErr(w, err)
		return
	}
	if err := s.db.GetContext(r.Context(), &summary.MerchantGSTMinor, `SELECT COALESCE(SUM(total_tax_minor),0) FROM billing_documents WHERE issuer_type='merchant' AND document_type <> 'credit_note' AND status='issued' AND `+docScope); err != nil {
		handleErr(w, err)
		return
	}
	if err := s.db.GetContext(r.Context(), &summary.PlatformGSTMinor, `SELECT COALESCE(SUM(total_tax_minor),0) FROM billing_documents WHERE issuer_type IN ('platform','platform_eco') AND document_type <> 'credit_note' AND status='issued' AND `+docScope); err != nil {
		handleErr(w, err)
		return
	}
	if err := s.db.GetContext(r.Context(), &summary.CreditNoteMinor, `SELECT COALESCE(SUM(grand_total_minor),0) FROM billing_documents WHERE document_type='credit_note' AND status='issued' AND `+docScope); err != nil {
		handleErr(w, err)
		return
	}
	if err := s.db.GetContext(r.Context(), &summary.TCSMinor, `SELECT COALESCE(SUM(CASE WHEN entry_type='deduction' THEN total_tcs_minor ELSE -total_tcs_minor END),0) FROM gst_tcs_entries WHERE `+docScope); err != nil {
		handleErr(w, err)
		return
	}
	if err := s.db.GetContext(r.Context(), &summary.TDSMinor, `SELECT COALESCE(SUM(CASE WHEN entry_type='deduction' THEN tds_amount_minor ELSE -tds_amount_minor END),0) FROM income_tax_tds_entries WHERE `+docScope); err != nil {
		handleErr(w, err)
		return
	}
	var unclassified bool
	if scope != "combined" {
		if err := s.db.GetContext(r.Context(), &unclassified, `SELECT EXISTS (
			SELECT 1 FROM ca_report_merchant_payables p WHERE p.synthetic_scope IS NULL)`); err != nil {
			handleErr(w, err)
			return
		}
	}
	if !unclassified {
		var payable, commission int64
		if err := s.db.QueryRowxContext(r.Context(), `SELECT COALESCE(SUM(net_payable_minor),0),COALESCE(SUM(commission_minor),0)
			FROM ca_report_merchant_payables p WHERE `+bizScope).Scan(&payable, &commission); err != nil {
			handleErr(w, err)
			return
		}
		summary.MerchantPayableMinor, summary.CommissionRevenueMinor = &payable, &commission
	}
	if scope != "non_synthetic" {
		var verifiedRefundsPending int64
		if err := s.db.GetContext(r.Context(), &verifiedRefundsPending, `SELECT count(*)
			FROM payment_refunds r JOIN customer_orders o ON o.id=r.order_id
			JOIN businesses b ON b.id=o.business_id AND b.is_synthetic
			WHERE r.status<>'succeeded' AND EXISTS (
				SELECT 1 FROM payment_provider_events e WHERE e.refund_id=r.id
				AND e.event_type='refund.succeeded' AND e.processing_state='reconciliation_required'
				AND e.amount_minor=r.amount_minor AND e.currency=r.currency)`); err != nil {
			handleErr(w, err)
			return
		}
		summary.VerifiedRefundsPending = &verifiedRefundsPending
		var intakeAvailable bool
		if err := s.db.GetContext(r.Context(), &intakeAvailable, `SELECT to_regclass('public.qa_fulfillment_accounting_events') IS NOT NULL`); err != nil {
			handleErr(w, err)
			return
		}
		if intakeAvailable {
			var pending, failed, merchantPosted int64
			if err := s.db.QueryRowxContext(r.Context(), `SELECT count(*) FILTER (WHERE processing_state='pending'),
				count(*) FILTER (WHERE processing_state='failed'),
				count(*) FILTER (WHERE processing_state='merchant_posted') FROM public.qa_fulfillment_accounting_events`).Scan(&pending, &failed, &merchantPosted); err != nil {
				handleErr(w, err)
				return
			}
			summary.PendingAccounting, summary.FailedAccounting = &pending, &failed
			summary.MerchantPosted = &merchantPosted
		}
	}

	trialBalance := []map[string]any{}
	trialBalanceStatus := "unavailable_for_scope"
	if scope == "combined" {
		trialBalance, err = s.trialBalance(r.Context(), nil, nil)
		if err != nil {
			handleErr(w, err)
			return
		}
		trialBalanceStatus = "available"
	}

	writeJSON(w, 200, map[string]any{
		"summary":                               summary,
		"trial_balance":                         trialBalance,
		"trial_balance_status":                  trialBalanceStatus,
		"historical_payables_scope_unavailable": unclassified,
	})
}

type caReportTable struct {
	SheetName   string
	Headers     []string
	NumericCols map[int]bool
	Rows        [][]string
}

func resolveReportScope(r *http.Request) (string, error) {
	scope := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("scope")))
	if scope == "" {
		if strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("include_synthetic")), "true") {
			scope = "combined"
		} else {
			scope = "non_synthetic"
		}
	}
	switch scope {
	case "non_synthetic":
		return scope, nil
	case "synthetic_only", "combined":
		env := strings.ToLower(strings.TrimSpace(os.Getenv("APP_ENV")))
		if !testing.Testing() && env != "qa" && env != "test" {
			return "", fmt.Errorf("SYNTHETIC_REPORT_FORBIDDEN: synthetic report scope %q is unavailable outside isolated QA", scope)
		}
		return scope, nil
	default:
		return "", fmt.Errorf("INVALID_REPORT_SCOPE: unsupported scope %q", scope)
	}
}

func scopePredicate(scope, col string) string {
	switch scope {
	case "synthetic_only":
		return col + " = true"
	case "combined":
		return "TRUE"
	default:
		return "NOT " + col
	}
}

func (s *Service) buildCAReportData(ctx context.Context, r *http.Request, reportType string) (*caReportTable, error) {
	fy := strings.TrimSpace(r.URL.Query().Get("financial_year"))
	bizID := strings.TrimSpace(r.URL.Query().Get("business_id"))
	if bizID != "" {
		if _, err := uuid.Parse(bizID); err != nil {
			return nil, fmt.Errorf("%w: business_id must be a UUID", errInvalidReportPeriod)
		}
	}
	scope, err := resolveReportScope(r)
	if err != nil {
		return nil, err
	}
	var fyStart int
	if fy != "" {
		if len(fy) != 7 || fy[4] != '-' {
			return nil, errInvalidReportPeriod
		}
		fyStart, err = strconv.Atoi(fy[:4])
		if err != nil || fyStart < 1900 || fyStart > 9998 || fy != fmt.Sprintf("%04d-%02d", fyStart, (fyStart+1)%100) {
			return nil, errInvalidReportPeriod
		}
	}
	// The date range is inclusive in the accounting timezone.
	india := time.FixedZone("IST", 5*3600+30*60)
	var from, to time.Time
	if value := r.URL.Query().Get("date_from"); value != "" {
		from, err = time.ParseInLocation(time.DateOnly, value, india)
		if err != nil {
			return nil, errInvalidReportPeriod
		}
	}
	if value := r.URL.Query().Get("date_to"); value != "" {
		to, err = time.ParseInLocation(time.DateOnly, value, india)
		if err != nil || (!from.IsZero() && to.Before(from)) {
			return nil, errInvalidReportPeriod
		}
		to = to.AddDate(0, 0, 1)
	}
	addDates := func(q string, args []any, column string) (string, []any) {
		if !from.IsZero() {
			args = append(args, from)
			q += fmt.Sprintf(" AND %s >= $%d", column, len(args))
		}
		if !to.IsZero() {
			args = append(args, to)
			q += fmt.Sprintf(" AND %s < $%d", column, len(args))
		}
		return q, args
	}

	if _, exists := operationalCARegisters[reportType]; exists {
		if fy != "" {
			start := time.Date(fyStart, time.April, 1, 0, 0, 0, 0, india)
			end := start.AddDate(1, 0, 0)
			if from.IsZero() || from.Before(start) {
				from = start
			}
			if to.IsZero() || to.After(end) {
				to = end
			}
			if !from.Before(to) {
				return nil, errInvalidReportPeriod
			}
		}
		return s.buildOperationalCARegister(ctx, r, reportType, scope, from, to)
	}

	switch reportType {
	case "gstr1_hsn_summary":
		q := `SELECT COALESCE(NULLIF(l.hsn_sac_code,''),'UNSPECIFIED') AS hsn_sac_code,
			l.gst_rate_bps,
			COALESCE(SUM(l.quantity),0) AS total_quantity,
			COALESCE(SUM(l.taxable_value_minor),0) AS taxable_value_minor,
			COALESCE(SUM(l.igst_minor),0) AS igst_minor,
			COALESCE(SUM(l.cgst_minor),0) AS cgst_minor,
			COALESCE(SUM(l.sgst_minor),0) AS sgst_minor,
			COALESCE(SUM(l.cess_minor),0) AS cess_minor,
			COALESCE(SUM(l.line_gross_minor),0) AS total_value_minor
			FROM order_line_tax_components l
			JOIN order_tax_snapshots s ON s.id=l.order_snapshot_id
			WHERE ` + scopePredicate(scope, "s.is_synthetic_qa")
		var args []any
		if bizID != "" {
			args = append(args, bizID)
			q += fmt.Sprintf(" AND s.seller_business_id=$%d::uuid", len(args))
		}
		q, args = addDates(q, args, "s.created_at")
		q += ` GROUP BY COALESCE(NULLIF(l.hsn_sac_code,''),'UNSPECIFIED'), l.gst_rate_bps ORDER BY hsn_sac_code, l.gst_rate_bps`
		rows, err := scanRows(ctx, s.db, q, args...)
		if err != nil {
			return nil, err
		}
		out := &caReportTable{
			SheetName:   "GSTR-1 HSN Summary",
			Headers:     []string{"hsn_sac_code", "gst_rate_bps", "total_quantity", "taxable_value_minor", "igst_minor", "cgst_minor", "sgst_minor", "cess_minor", "total_value_minor"},
			NumericCols: map[int]bool{1: true, 2: true, 3: true, 4: true, 5: true, 6: true, 7: true, 8: true},
		}
		for _, row := range rows {
			out.Rows = append(out.Rows, []string{
				fmt.Sprint(row["hsn_sac_code"]), fmt.Sprint(row["gst_rate_bps"]), fmt.Sprint(row["total_quantity"]),
				fmt.Sprint(row["taxable_value_minor"]), fmt.Sprint(row["igst_minor"]), fmt.Sprint(row["cgst_minor"]),
				fmt.Sprint(row["sgst_minor"]), fmt.Sprint(row["cess_minor"]), fmt.Sprint(row["total_value_minor"]),
			})
		}
		return out, nil

	case "gst_summary":
		q := `SELECT financial_year, issuer_type, document_type, place_of_supply_state,
			COUNT(*) AS doc_count,
			COALESCE(SUM(taxable_total_minor),0) AS taxable_total_minor,
			COALESCE(SUM(cgst_minor),0) AS cgst_minor,
			COALESCE(SUM(sgst_minor),0) AS sgst_minor,
			COALESCE(SUM(igst_minor),0) AS igst_minor,
			COALESCE(SUM(cess_minor),0) AS cess_minor,
			COALESCE(SUM(total_tax_minor),0) AS total_tax_minor,
			COALESCE(SUM(grand_total_minor),0) AS grand_total_minor
			FROM billing_documents WHERE status='issued' AND ` + scopePredicate(scope, "is_synthetic_qa")
		var args []any
		if fy != "" {
			args = append(args, fy)
			q += fmt.Sprintf(" AND financial_year=$%d", len(args))
		}
		if bizID != "" {
			args = append(args, bizID)
			q += fmt.Sprintf(" AND seller_business_id=$%d::uuid", len(args))
		}
		q, args = addDates(q, args, "issued_at")
		q += ` GROUP BY financial_year, issuer_type, document_type, place_of_supply_state ORDER BY financial_year DESC, issuer_type, document_type`
		rows, err := scanRows(ctx, s.db, q, args...)
		if err != nil {
			return nil, err
		}
		out := &caReportTable{
			SheetName:   "GST Summary",
			Headers:     []string{"financial_year", "issuer_type", "document_type", "place_of_supply_state", "doc_count", "taxable_total_minor", "cgst_minor", "sgst_minor", "igst_minor", "cess_minor", "total_tax_minor", "grand_total_minor"},
			NumericCols: map[int]bool{4: true, 5: true, 6: true, 7: true, 8: true, 9: true, 10: true, 11: true},
		}
		for _, row := range rows {
			out.Rows = append(out.Rows, []string{
				fmt.Sprint(row["financial_year"]), fmt.Sprint(row["issuer_type"]), fmt.Sprint(row["document_type"]), fmt.Sprint(row["place_of_supply_state"]),
				fmt.Sprint(row["doc_count"]), fmt.Sprint(row["taxable_total_minor"]), fmt.Sprint(row["cgst_minor"]), fmt.Sprint(row["sgst_minor"]),
				fmt.Sprint(row["igst_minor"]), fmt.Sprint(row["cess_minor"]), fmt.Sprint(row["total_tax_minor"]), fmt.Sprint(row["grand_total_minor"]),
			})
		}
		return out, nil

	case "tcs_register":
		q := `SELECT period_month, business_id::text, order_id::text, entry_type, taxable_base_minor, tcs_rate_bps, cgst_tcs_minor, sgst_tcs_minor, igst_tcs_minor, total_tcs_minor, COALESCE(remittance_reference,'') AS remittance_reference FROM gst_tcs_entries WHERE ` + scopePredicate(scope, "is_synthetic_qa")
		var args []any
		if fy != "" {
			args = append(args, fmt.Sprintf("%04d-04", fyStart), fmt.Sprintf("%04d-04", fyStart+1))
			q += " AND period_month >= $1 AND period_month < $2"
		}
		if bizID != "" {
			args = append(args, bizID)
			q += fmt.Sprintf(" AND business_id=$%d::uuid", len(args))
		}
		q, args = addDates(q, args, "created_at")
		rows, err := s.scanCARegister(ctx, q+` ORDER BY created_at DESC, id`, args...)
		if err != nil {
			return nil, err
		}
		out := &caReportTable{
			SheetName:   "TCS Register",
			Headers:     []string{"period_month", "business_id", "order_id", "entry_type", "taxable_base_minor", "tcs_rate_bps", "cgst_tcs_minor", "sgst_tcs_minor", "igst_tcs_minor", "total_tcs_minor", "remittance_reference"},
			NumericCols: map[int]bool{4: true, 5: true, 6: true, 7: true, 8: true, 9: true},
		}
		for _, row := range rows {
			out.Rows = append(out.Rows, []string{
				fmt.Sprint(row["period_month"]), fmt.Sprint(row["business_id"]), fmt.Sprint(row["order_id"]), fmt.Sprint(row["entry_type"]),
				fmt.Sprint(row["taxable_base_minor"]), fmt.Sprint(row["tcs_rate_bps"]), fmt.Sprint(row["cgst_tcs_minor"]), fmt.Sprint(row["sgst_tcs_minor"]),
				fmt.Sprint(row["igst_tcs_minor"]), fmt.Sprint(row["total_tcs_minor"]), fmt.Sprint(row["remittance_reference"]),
			})
		}
		return out, nil

	case "tds_register":
		q := `SELECT financial_year, period_month, COALESCE(pan,'') AS pan, COALESCE(business_id::text,'') AS business_id, COALESCE(rider_user_id::text,'') AS rider_user_id, entry_type, gross_base_minor, tds_rate_bps, tds_amount_minor, COALESCE(remittance_reference,'') AS remittance_reference,
			COALESCE(order_id::text,'') AS order_id, COALESCE(source_event_type,'') AS source_event_type, COALESCE(source_event_id::text,'') AS source_event_id,
			COALESCE(reverses_entry_id::text,'') AS reverses_entry_id,
			CASE WHEN source_event_id IS NULL THEN 'historical_unlinked' ELSE 'event_linked' END AS attribution_status
			FROM income_tax_tds_entries WHERE ` + scopePredicate(scope, "is_synthetic_qa")
		var args []any
		if fy != "" {
			args = append(args, fy)
			q += fmt.Sprintf(" AND financial_year=$%d", len(args))
		}
		if bizID != "" {
			args = append(args, bizID)
			q += fmt.Sprintf(" AND business_id=$%d::uuid", len(args))
		}
		q, args = addDates(q, args, "created_at")
		rows, err := s.scanCARegister(ctx, q+` ORDER BY created_at DESC, id`, args...)
		if err != nil {
			return nil, err
		}
		out := &caReportTable{
			SheetName:   "TDS Register",
			Headers:     []string{"financial_year", "period_month", "pan", "business_id", "rider_user_id", "entry_type", "gross_base_minor", "tds_rate_bps", "tds_amount_minor", "remittance_reference", "order_id", "source_event_type", "source_event_id", "reverses_entry_id", "attribution_status"},
			NumericCols: map[int]bool{6: true, 7: true, 8: true},
		}
		for _, row := range rows {
			out.Rows = append(out.Rows, []string{
				fmt.Sprint(row["financial_year"]), fmt.Sprint(row["period_month"]), fmt.Sprint(row["pan"]), fmt.Sprint(row["business_id"]),
				fmt.Sprint(row["rider_user_id"]), fmt.Sprint(row["entry_type"]), fmt.Sprint(row["gross_base_minor"]), fmt.Sprint(row["tds_rate_bps"]),
				fmt.Sprint(row["tds_amount_minor"]), fmt.Sprint(row["remittance_reference"]),
				fmt.Sprint(row["order_id"]), fmt.Sprint(row["source_event_type"]), fmt.Sprint(row["source_event_id"]),
				fmt.Sprint(row["reverses_entry_id"]), fmt.Sprint(row["attribution_status"]),
			})
		}
		return out, nil

	case "invoice_register":
		q := `SELECT document_number, financial_year, document_type, issuer_type, COALESCE(supplier_gstin,'') AS supplier_gstin, place_of_supply_state, taxable_total_minor, cgst_minor, sgst_minor, igst_minor, cess_minor, grand_total_minor, status FROM billing_documents WHERE ` + scopePredicate(scope, "is_synthetic_qa")
		var args []any
		if fy != "" {
			args = append(args, fy)
			q += fmt.Sprintf(" AND financial_year=$%d", len(args))
		}
		if bizID != "" {
			args = append(args, bizID)
			q += fmt.Sprintf(" AND seller_business_id=$%d::uuid", len(args))
		}
		q, args = addDates(q, args, "issued_at")
		rows, err := s.scanCARegister(ctx, q+` ORDER BY issued_at DESC, id`, args...)
		if err != nil {
			return nil, err
		}
		out := &caReportTable{
			SheetName:   "Invoice Register",
			Headers:     []string{"document_number", "financial_year", "document_type", "issuer_type", "supplier_gstin", "place_of_supply_state", "taxable_total_minor", "cgst_minor", "sgst_minor", "igst_minor", "cess_minor", "grand_total_minor", "status"},
			NumericCols: map[int]bool{6: true, 7: true, 8: true, 9: true, 10: true, 11: true},
		}
		for _, row := range rows {
			out.Rows = append(out.Rows, []string{
				fmt.Sprint(row["document_number"]), fmt.Sprint(row["financial_year"]), fmt.Sprint(row["document_type"]), fmt.Sprint(row["issuer_type"]),
				fmt.Sprint(row["supplier_gstin"]), fmt.Sprint(row["place_of_supply_state"]), fmt.Sprint(row["taxable_total_minor"]), fmt.Sprint(row["cgst_minor"]),
				fmt.Sprint(row["sgst_minor"]), fmt.Sprint(row["igst_minor"]), fmt.Sprint(row["cess_minor"]), fmt.Sprint(row["grand_total_minor"]), fmt.Sprint(row["status"]),
			})
		}
		return out, nil

	case "chart_of_accounts":
		rows, err := s.scanCARegister(ctx, `SELECT account_code,display_name,account_class,currency,normal_side,is_enabled
			FROM financial_accounts ORDER BY account_code`)
		if err != nil {
			return nil, err
		}
		return caRegister("Chart of Accounts", rows, nil,
			"account_code", "display_name", "account_class", "currency", "normal_side", "is_enabled"), nil

	case "journal_register", "general_ledger":
		// Historical postings lack a reliable tenant and synthetic-scope key.
		// Expose complete journals under the same diagnostic scope as trial balance.
		if scope != "combined" || bizID != "" {
			return nil, errTrialBalanceScope
		}
		q := `SELECT j.id::text AS journal_id,j.source_type,j.source_id,j.source_event,
			to_char(j.posted_at AT TIME ZONE 'Asia/Kolkata','YYYY-MM-DD HH24:MI:SS') AS posted_at_ist,
			a.account_code,a.display_name,p.currency,p.side,p.amount_minor
			FROM financial_journals j JOIN financial_postings p ON p.journal_id=j.id
			JOIN financial_accounts a ON a.id=p.account_id WHERE j.status='posted'`
		var args []any
		if fy != "" {
			start := time.Date(fyStart, time.April, 1, 0, 0, 0, 0, india)
			args = append(args, start, start.AddDate(1, 0, 0))
			q += " AND j.posted_at >= $1 AND j.posted_at < $2"
		}
		q, args = addDates(q, args, "j.posted_at")
		if sourceEvent := strings.TrimSpace(r.URL.Query().Get("source_event")); sourceEvent != "" {
			args = append(args, sourceEvent)
			q += fmt.Sprintf(" AND j.source_event=$%d", len(args))
		}
		sheet, sort := "Journal Register", "j.posted_at,j.id,p.id"
		if reportType == "general_ledger" {
			sheet, sort = "General Ledger", "a.account_code,j.posted_at,j.id,p.id"
		}
		rows, err := s.scanCARegister(ctx, q+" ORDER BY "+sort, args...)
		if err != nil {
			return nil, err
		}
		return caRegister(sheet, rows, map[int]bool{9: true}, "journal_id", "source_type", "source_id",
			"source_event", "posted_at_ist", "account_code", "display_name", "currency", "side", "amount_minor"), nil

	case "cod_remittance_attribution":
		q := `SELECT c.order_id::text,o.business_id::text,c.id::text AS collection_id,
			r.id::text AS remittance_id,to_char(r.reviewed_at AT TIME ZONE 'Asia/Kolkata','YYYY-MM-DD') AS verified_date,
			f.amount_minor AS attributed_minor
			FROM qa_cod_remittance_attributions f JOIN cod_collections c ON c.id=f.collection_id
			JOIN cod_remittances r ON r.id=f.remittance_id AND r.state='verified' AND r.rider_user_id=c.rider_user_id
			JOIN customer_orders o ON o.id=c.order_id WHERE ` + scopePredicate(scope, "TRUE")
		var args []any
		if fy != "" {
			start := time.Date(fyStart, time.April, 1, 0, 0, 0, 0, india)
			args = append(args, start, start.AddDate(1, 0, 0))
			q += " AND r.reviewed_at >= $1 AND r.reviewed_at < $2"
		}
		if bizID != "" {
			args = append(args, bizID)
			q += fmt.Sprintf(" AND o.business_id=$%d::uuid", len(args))
		}
		q, args = addDates(q, args, "r.reviewed_at")
		rows, err := s.scanCARegister(ctx, q+` ORDER BY r.reviewed_at,r.id,c.collected_at,c.id`, args...)
		if err != nil {
			return nil, err
		}
		return caRegister("COD Remittance Attribution", rows, map[int]bool{5: true},
			"order_id", "business_id", "collection_id", "remittance_id", "verified_date", "attributed_minor"), nil

	case "cod_obligations":
		// COD obligations track operational cash due. Collection and allocation
		// balances are derived independently from the linked posted journals.
		q := `SELECT o.reference_code,ob.order_id::text,o.business_id::text,
			to_char(ob.created_at AT TIME ZONE 'Asia/Kolkata','YYYY-MM-DD') AS obligation_date,
			ob.state,ob.amount_minor,
			CASE WHEN ob.state='due' AND o.status NOT IN ('cancelled','rejected','returned')
				THEN ob.amount_minor ELSE 0 END AS operational_due_minor,
			COALESCE((SELECT sum(p.amount_minor) FROM financial_postings p
				JOIN financial_accounts a ON a.id=p.account_id AND a.account_code='cod_collection_clearing'
				WHERE p.journal_id=capture.id AND p.side='credit'),0) AS posted_collection_minor,
			COALESCE((SELECT sum(p.amount_minor) FROM financial_postings p
				JOIN financial_accounts a ON a.id=p.account_id AND a.account_code='cod_collection_clearing'
				WHERE p.journal_id=allocation.id AND p.side='debit'),0) AS posted_allocation_minor
			FROM cod_obligations ob JOIN customer_orders o ON o.id=ob.order_id
			LEFT JOIN cod_collections c ON c.obligation_id=ob.id
			LEFT JOIN financial_journals capture ON capture.id=c.financial_journal_id AND capture.status='posted'
				AND capture.source_type='sandbox_cod_collection' AND capture.source_id=ob.id::text
			LEFT JOIN qa_fulfillment_accounting_events e ON e.order_id=o.id AND e.processing_state='posted'
			LEFT JOIN financial_journals allocation ON allocation.id=e.allocation_journal_id AND allocation.status='posted'
				AND allocation.source_type='order_receipt_allocation' AND allocation.source_id=o.id::text
			WHERE ` + scopePredicate(scope, "TRUE")
		var args []any
		if fy != "" {
			start := time.Date(fyStart, time.April, 1, 0, 0, 0, 0, india)
			args = append(args, start, start.AddDate(1, 0, 0))
			q += " AND ob.created_at >= $1 AND ob.created_at < $2"
		}
		if bizID != "" {
			args = append(args, bizID)
			q += fmt.Sprintf(" AND o.business_id=$%d::uuid", len(args))
		}
		q, args = addDates(q, args, "ob.created_at")
		rows, err := s.scanCARegister(ctx, q+` ORDER BY ob.created_at DESC, ob.id`, args...)
		if err != nil {
			return nil, err
		}
		return caRegister("COD Obligations", rows, map[int]bool{5: true, 6: true, 7: true, 8: true},
			"reference_code", "order_id", "business_id", "obligation_date", "state",
			"amount_minor", "operational_due_minor", "posted_collection_minor", "posted_allocation_minor"), nil

	case "trial_balance", "reconciliation_balances", "statutory_reconciliation":
		if scope != "combined" || bizID != "" {
			return nil, errTrialBalanceScope
		}
		if fy != "" {
			start := time.Date(fyStart, time.April, 1, 0, 0, 0, 0, india)
			end := start.AddDate(1, 0, 0)
			if from.IsZero() || from.Before(start) {
				from = start
			}
			if to.IsZero() || to.After(end) {
				to = end
			}
		}
		var lower, upper *time.Time
		if !from.IsZero() {
			lower = &from
		}
		if !to.IsZero() {
			upper = &to
		}
		if lower != nil && upper != nil && !lower.Before(*upper) {
			return nil, errInvalidReportPeriod
		}
		if reportType == "statutory_reconciliation" {
			return s.statutoryReconciliation(ctx, lower, upper)
		}
		rows, err := s.trialBalance(ctx, lower, upper)
		if err != nil {
			return nil, err
		}
		out := &caReportTable{
			SheetName:   "Trial Balance",
			Headers:     []string{"account_code", "display_name", "account_class", "debit_minor", "credit_minor", "net_minor", "opening_minor", "closing_minor"},
			NumericCols: map[int]bool{3: true, 4: true, 5: true, 6: true, 7: true},
		}
		reconciliation := map[string]bool{}
		if reportType == "reconciliation_balances" {
			out.SheetName = "Reconciliation Balances"
			var accounts []string
			if err := s.db.SelectContext(ctx, &accounts, `SELECT account_code FROM ca_report_reconciliation_accounts`); err != nil {
				return nil, err
			}
			for _, code := range accounts {
				reconciliation[code] = true
			}
		}
		for _, row := range rows {
			if reportType == "reconciliation_balances" && !reconciliation[fmt.Sprint(row["account_code"])] {
				continue
			}
			out.Rows = append(out.Rows, []string{
				fmt.Sprint(row["account_code"]), fmt.Sprint(row["display_name"]), fmt.Sprint(row["account_class"]),
				fmt.Sprint(row["debit_minor"]), fmt.Sprint(row["credit_minor"]), fmt.Sprint(row["net_minor"]),
				fmt.Sprint(row["opening_minor"]), fmt.Sprint(row["closing_minor"]),
			})
		}
		return out, nil

	default:
		return nil, fmt.Errorf("%w: %q", errInvalidReportType, reportType)
	}
}

func caRegister(sheet string, rows []map[string]any, numericCols map[int]bool, headers ...string) *caReportTable {
	out := &caReportTable{SheetName: sheet, Headers: headers, NumericCols: numericCols}
	for _, row := range rows {
		values := make([]string, len(headers))
		for i, name := range headers {
			if row[name] != nil {
				values[i] = fmt.Sprint(row[name])
			}
		}
		out.Rows = append(out.Rows, values)
	}
	return out
}

var (
	errInvalidReportPeriod = errors.New("use financial_year YYYY-YY and an ordered YYYY-MM-DD date range")
	errTrialBalanceScope   = errors.New("posted ledger scope is unavailable: historical journals lack authoritative scope and tenant attribution; use combined QA without a business filter")
	errInvalidReportType   = errors.New("unsupported report type")
	errCARegisterTooLarge  = errors.New("report exceeds 50000 rows; narrow the date range or business filter")
)

func (s *Service) trialBalance(ctx context.Context, from, to *time.Time) ([]map[string]any, error) {
	return scanRows(ctx, s.db, `WITH movements AS (
		SELECT p.account_id, p.side, p.amount_minor, j.posted_at,
		       CASE WHEN p.side='debit' THEN p.amount_minor ELSE -p.amount_minor END AS signed_minor
		FROM financial_journals j JOIN financial_postings p ON p.journal_id=j.id
		WHERE j.status='posted' AND j.posted_at IS NOT NULL
		  AND ($2::timestamptz IS NULL OR j.posted_at<$2)
	), balances AS (
		SELECT a.account_code,a.display_name,a.account_class,
		       COALESCE(SUM(m.amount_minor) FILTER (WHERE m.side='debit' AND ($1::timestamptz IS NULL OR m.posted_at >= $1)),0) AS debit_minor,
		       COALESCE(SUM(m.amount_minor) FILTER (WHERE m.side='credit' AND ($1::timestamptz IS NULL OR m.posted_at >= $1)),0) AS credit_minor,
		       COALESCE(SUM(m.signed_minor) FILTER (WHERE m.posted_at<$1),0) AS opening_minor
		FROM financial_accounts a LEFT JOIN movements m ON m.account_id=a.id
		GROUP BY a.id
	) SELECT *,debit_minor-credit_minor AS net_minor,
	         opening_minor+debit_minor-credit_minor AS closing_minor
	FROM balances ORDER BY account_code`, from, to)
}

func (s *Service) scanCARegister(ctx context.Context, query string, args ...any) ([]map[string]any, error) {
	rows, err := scanRows(ctx, s.db, query+" LIMIT 50001", args...)
	if err != nil {
		return nil, err
	}
	if len(rows) > 50000 {
		return nil, errCARegisterTooLarge
	}
	return rows, nil
}

func writeCAExportError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errInvalidReportPeriod), errors.Is(err, errTrialBalanceScope), errors.Is(err, errInvalidReportType):
		writeError(w, http.StatusBadRequest, "INVALID_REPORT_FILTER", err.Error())
	case errors.Is(err, errCARegisterTooLarge):
		writeError(w, http.StatusUnprocessableEntity, "REPORT_TOO_LARGE", err.Error())
	case strings.Contains(err.Error(), "SYNTHETIC_REPORT_FORBIDDEN"), strings.Contains(err.Error(), "INVALID_REPORT_SCOPE"):
		writeError(w, http.StatusBadRequest, "INVALID_REPORT_SCOPE", err.Error())
	default:
		handleErr(w, err)
	}
}

func reportExportName(w http.ResponseWriter, r *http.Request, kind, ext string) string {
	scope, _ := resolveReportScope(r)
	if scope != "non_synthetic" {
		w.Header().Set("X-Report-Disclosure", "TEST DATA - NOT FOR STATUTORY FILING")
		return "abashyaka-" + kind + "-TEST-DATA-NOT-FOR-STATUTORY-FILING." + ext
	}
	return "abashyaka-" + kind + "." + ext
}

func safeCSVText(value string) string {
	first := strings.TrimLeft(value, " \t\r\n\uFEFF")
	if strings.HasPrefix(value, "\t") || strings.HasPrefix(value, "\r") || strings.HasPrefix(value, "\n") ||
		(first != "" && strings.ContainsRune("=+-@", rune(first[0]))) {
		return "'" + value
	}
	return value
}

func (s *Service) ExportCAReportCSV(w http.ResponseWriter, r *http.Request, actorID string) {
	if err := s.db.Transaction(r.Context(), func(tx *sqlx.Tx) error {
		return financialledger.AuthorizeReadTx(r.Context(), tx, actorID)
	}); err != nil {
		handleErr(w, err)
		return
	}

	reportType := strings.TrimSpace(r.URL.Query().Get("type"))
	if reportType == "" {
		reportType = "gst_summary"
	}
	table, err := s.buildCAReportData(r.Context(), r, reportType)
	if err != nil {
		writeCAExportError(w, err)
		return
	}

	writeCAReportCSV(w, r, reportType, table)
}

func writeCAReportCSV(w http.ResponseWriter, r *http.Request, reportType string, table *caReportTable) {
	var buf bytes.Buffer
	cw := csv.NewWriter(&buf)
	_ = cw.Write(table.Headers)
	for _, row := range table.Rows {
		safe := append([]string(nil), row...)
		for i, value := range safe {
			if !table.NumericCols[i] {
				safe[i] = safeCSVText(value)
			}
		}
		_ = cw.Write(safe)
	}
	cw.Flush()

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, reportExportName(w, r, reportType, "csv")))
	w.WriteHeader(200)
	_, _ = w.Write(buf.Bytes())
}

// ExportCAReportXLSX exports CA-reviewable GST/TCS/TDS/Invoice/TrialBalance data as a valid OOXML .xlsx workbook.
func (s *Service) ExportCAReportXLSX(w http.ResponseWriter, r *http.Request, actorID string) {
	if err := s.db.Transaction(r.Context(), func(tx *sqlx.Tx) error {
		return financialledger.AuthorizeReadTx(r.Context(), tx, actorID)
	}); err != nil {
		handleErr(w, err)
		return
	}
	reportType := strings.TrimSpace(r.URL.Query().Get("type"))
	if reportType == "" {
		reportType = "gst_summary"
	}
	table, err := s.buildCAReportData(r.Context(), r, reportType)
	if err != nil {
		writeCAExportError(w, err)
		return
	}

	writeCAReportXLSX(w, r, reportType, table)
}

func writeCAReportXLSX(w http.ResponseWriter, r *http.Request, reportType string, table *caReportTable) {
	var sheetXML bytes.Buffer
	sheetXML.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`)
	writeRow := func(vals []string, isHeader bool) {
		sheetXML.WriteString(`<row>`)
		for i, v := range vals {
			if !isHeader && table.NumericCols[i] {
				if _, nErr := strconv.ParseInt(v, 10, 64); nErr == nil {
					sheetXML.WriteString(`<c t="n"><v>` + v + `</v></c>`)
					continue
				}
			}
			esc := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(v)
			sheetXML.WriteString(`<c t="inlineStr"><is><t>` + esc + `</t></is></c>`)
		}
		sheetXML.WriteString(`</row>`)
	}
	writeRow(table.Headers, true)
	for _, row := range table.Rows {
		writeRow(row, false)
	}
	sheetXML.WriteString(`</sheetData>`)
	scope, _ := resolveReportScope(r)
	if scope != "non_synthetic" {
		sheetXML.WriteString(`<headerFooter><oddHeader>TEST DATA — NOT FOR STATUTORY FILING</oddHeader></headerFooter>`)
	}
	sheetXML.WriteString(`</worksheet>`)

	sheetEsc := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(table.SheetName)
	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	files := map[string]string{
		"[Content_Types].xml":        `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/><Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/></Types>`,
		"_rels/.rels":                `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`,
		"xl/workbook.xml":            `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="` + sheetEsc + `" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/></Relationships>`,
		"xl/worksheets/sheet1.xml":   sheetXML.String(),
	}
	for name, content := range files {
		fw, _ := zw.Create(name)
		_, _ = fw.Write([]byte(content))
	}
	_ = zw.Close()

	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, reportExportName(w, r, reportType, "xlsx")))
	w.WriteHeader(200)
	_, _ = w.Write(zipBuf.Bytes())
}
