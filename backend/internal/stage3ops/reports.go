package stage3ops

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	"grepmind-near/backend/internal/financialledger"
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
	bizScope := "EXISTS (SELECT 1 FROM businesses b WHERE b.id = business_id AND " + scopePredicate(scope, "b.is_synthetic") + ")"

	var summary struct {
		TotalOrdersMinor       int64 `db:"total_orders_minor" json:"gmv_minor"`
		MerchantGSTMinor       int64 `db:"merchant_gst_minor" json:"merchant_gst_collected_minor"`
		PlatformGSTMinor       int64 `db:"platform_gst_minor" json:"platform_output_gst_minor"`
		CreditNoteMinor        int64 `db:"credit_note_minor" json:"credit_notes_minor"`
		TCSMinor               int64 `db:"tcs_minor" json:"gst_tcs_minor"`
		TDSMinor               int64 `db:"tds_minor" json:"income_tax_tds_minor"`
		MerchantPayableMinor   int64 `db:"merchant_payable_minor" json:"merchant_payable_minor"`
		CommissionRevenueMinor int64 `db:"commission_revenue_minor" json:"commission_revenue_minor"`
	}
	_ = s.db.GetContext(r.Context(), &summary.TotalOrdersMinor, `SELECT COALESCE(SUM(grand_total_minor),0) FROM billing_documents WHERE document_type <> 'credit_note' AND status='issued' AND `+docScope)
	_ = s.db.GetContext(r.Context(), &summary.MerchantGSTMinor, `SELECT COALESCE(SUM(total_tax_minor),0) FROM billing_documents WHERE issuer_type='merchant' AND document_type <> 'credit_note' AND status='issued' AND `+docScope)
	_ = s.db.GetContext(r.Context(), &summary.PlatformGSTMinor, `SELECT COALESCE(SUM(total_tax_minor),0) FROM billing_documents WHERE issuer_type IN ('platform','platform_eco') AND document_type <> 'credit_note' AND status='issued' AND `+docScope)
	_ = s.db.GetContext(r.Context(), &summary.CreditNoteMinor, `SELECT COALESCE(SUM(grand_total_minor),0) FROM billing_documents WHERE document_type='credit_note' AND status='issued' AND `+docScope)
	_ = s.db.GetContext(r.Context(), &summary.TCSMinor, `SELECT COALESCE(SUM(CASE WHEN entry_type='deduction' THEN total_tcs_minor ELSE -total_tcs_minor END),0) FROM gst_tcs_entries WHERE `+docScope)
	_ = s.db.GetContext(r.Context(), &summary.TDSMinor, `SELECT COALESCE(SUM(CASE WHEN entry_type='deduction' THEN tds_amount_minor ELSE -tds_amount_minor END),0) FROM income_tax_tds_entries WHERE `+docScope)
	_ = s.db.GetContext(r.Context(), &summary.MerchantPayableMinor, `SELECT COALESCE(SUM(net_payable_minor),0) FROM merchant_payable_snapshots WHERE `+bizScope)
	_ = s.db.GetContext(r.Context(), &summary.CommissionRevenueMinor, `SELECT COALESCE(SUM(commission_minor),0) FROM merchant_payable_snapshots WHERE `+bizScope)

	trialBalance, _ := scanRows(r.Context(), s.db, `SELECT fa.account_code, fa.display_name, fa.account_class,
		COALESCE(SUM(CASE WHEN fp.side='debit' THEN fp.amount_minor ELSE 0 END),0) AS debit_minor,
		COALESCE(SUM(CASE WHEN fp.side='credit' THEN fp.amount_minor ELSE 0 END),0) AS credit_minor
		FROM financial_accounts fa
		LEFT JOIN financial_postings fp ON fp.account_id = fa.id
		GROUP BY fa.account_code, fa.display_name, fa.account_class
		ORDER BY fa.account_code`)

	writeJSON(w, 200, map[string]any{
		"summary":       summary,
		"trial_balance": trialBalance,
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
	scope, err := resolveReportScope(r)
	if err != nil {
		return nil, err
	}

	switch reportType {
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
		if bizID != "" {
			args = append(args, bizID)
			q += fmt.Sprintf(" AND business_id=$%d::uuid", len(args))
		}
		q += ` ORDER BY created_at DESC LIMIT 1000`
		rows, err := scanRows(ctx, s.db, q, args...)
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
		q := `SELECT financial_year, period_month, COALESCE(pan,'') AS pan, COALESCE(business_id::text,'') AS business_id, COALESCE(rider_user_id::text,'') AS rider_user_id, entry_type, gross_base_minor, tds_rate_bps, tds_amount_minor, COALESCE(remittance_reference,'') AS remittance_reference FROM income_tax_tds_entries WHERE ` + scopePredicate(scope, "is_synthetic_qa")
		var args []any
		if fy != "" {
			args = append(args, fy)
			q += fmt.Sprintf(" AND financial_year=$%d", len(args))
		}
		if bizID != "" {
			args = append(args, bizID)
			q += fmt.Sprintf(" AND business_id=$%d::uuid", len(args))
		}
		q += ` ORDER BY created_at DESC LIMIT 1000`
		rows, err := scanRows(ctx, s.db, q, args...)
		if err != nil {
			return nil, err
		}
		out := &caReportTable{
			SheetName:   "TDS Register",
			Headers:     []string{"financial_year", "period_month", "pan", "business_id", "rider_user_id", "entry_type", "gross_base_minor", "tds_rate_bps", "tds_amount_minor", "remittance_reference"},
			NumericCols: map[int]bool{6: true, 7: true, 8: true},
		}
		for _, row := range rows {
			out.Rows = append(out.Rows, []string{
				fmt.Sprint(row["financial_year"]), fmt.Sprint(row["period_month"]), fmt.Sprint(row["pan"]), fmt.Sprint(row["business_id"]),
				fmt.Sprint(row["rider_user_id"]), fmt.Sprint(row["entry_type"]), fmt.Sprint(row["gross_base_minor"]), fmt.Sprint(row["tds_rate_bps"]),
				fmt.Sprint(row["tds_amount_minor"]), fmt.Sprint(row["remittance_reference"]),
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
		q += ` ORDER BY issued_at DESC LIMIT 1000`
		rows, err := scanRows(ctx, s.db, q, args...)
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

	case "trial_balance":
		rows, err := scanRows(ctx, s.db, `SELECT fa.account_code, fa.display_name, fa.account_class,
			COALESCE(SUM(CASE WHEN fp.side='debit' THEN fp.amount_minor ELSE 0 END),0) AS debit_minor,
			COALESCE(SUM(CASE WHEN fp.side='credit' THEN fp.amount_minor ELSE 0 END),0) AS credit_minor,
			COALESCE(SUM(CASE WHEN fp.side='debit' THEN fp.amount_minor ELSE -fp.amount_minor END),0) AS net_minor
			FROM financial_accounts fa
			LEFT JOIN financial_postings fp ON fp.account_id = fa.id
			GROUP BY fa.account_code, fa.display_name, fa.account_class
			ORDER BY fa.account_code`)
		if err != nil {
			return nil, err
		}
		out := &caReportTable{
			SheetName:   "Trial Balance",
			Headers:     []string{"account_code", "display_name", "account_class", "debit_minor", "credit_minor", "net_minor"},
			NumericCols: map[int]bool{3: true, 4: true, 5: true},
		}
		for _, row := range rows {
			out.Rows = append(out.Rows, []string{
				fmt.Sprint(row["account_code"]), fmt.Sprint(row["display_name"]), fmt.Sprint(row["account_class"]),
				fmt.Sprint(row["debit_minor"]), fmt.Sprint(row["credit_minor"]), fmt.Sprint(row["net_minor"]),
			})
		}
		return out, nil

	default:
		return nil, fmt.Errorf("INVALID_REPORT_TYPE: unsupported report type %q", reportType)
	}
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
		writeError(w, 400, "INVALID_REPORT_TYPE", err.Error())
		return
	}

	var buf bytes.Buffer
	cw := csv.NewWriter(&buf)
	_ = cw.Write(table.Headers)
	for _, row := range table.Rows {
		_ = cw.Write(row)
	}
	cw.Flush()

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="abashyaka-%s.csv"`, reportType))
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
		writeError(w, 400, "INVALID_REPORT_TYPE", err.Error())
		return
	}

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
	sheetXML.WriteString(`</sheetData></worksheet>`)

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
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="abashyaka-%s.xlsx"`, reportType))
	w.WriteHeader(200)
	_, _ = w.Write(zipBuf.Bytes())
}
