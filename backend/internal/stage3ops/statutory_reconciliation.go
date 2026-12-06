package stage3ops

import (
	"context"
	"time"
)

func (s *Service) statutoryReconciliation(ctx context.Context, from, to *time.Time) (*caReportTable, error) {
	rows, err := s.scanCARegister(ctx, `
	WITH posting AS (
		SELECT CASE
			WHEN a.account_code='gst_tcs_payable_liability' THEN 'gst_tcs'
			WHEN a.account_code='income_tax_tds_payable_liability' THEN 'income_tax_tds'
			WHEN a.account_code='merchant_gst_collected_liability' THEN 'merchant_gst_information'
			WHEN a.account_code='platform_output_gst_liability' AND d.issuer_type='platform_eco' THEN 'section_9_5'
			WHEN a.account_code='platform_output_gst_liability' AND d.issuer_type='platform' THEN 'delivery_and_platform_fee_gst'
			WHEN a.account_code='platform_output_gst_liability' AND j.source_type IN
				('merchant_payable_accrual','merchant_component_refund','merchant_full_refund_reversal') THEN 'commission_gst'
			WHEN a.account_code='platform_output_gst_liability' AND j.source_type IN
				('order_receipt_allocation','allocated_receipt_refund') THEN 'delivery_and_platform_fee_gst'
			ELSE 'unclassified_platform_output_gst' END AS component,
			p.side,p.amount_minor,j.posted_at,
			(j.source_type IN ('merchant_component_refund','merchant_full_refund_reversal','allocated_receipt_refund')
				OR (j.source_type='billing_document' AND j.source_event='credit_note')) AS is_reversal
		FROM financial_postings p JOIN financial_journals j ON j.id=p.journal_id
		JOIN financial_accounts a ON a.id=p.account_id
		LEFT JOIN billing_documents d ON j.source_type='billing_document' AND d.id::text=j.source_id AND d.status='issued'
		WHERE j.status='posted' AND a.account_code IN
			('gst_tcs_payable_liability','income_tax_tds_payable_liability','platform_output_gst_liability','merchant_gst_collected_liability')
	), ledger AS (
		SELECT component, count(*) AS posting_count,
			COALESCE(sum(CASE side WHEN 'credit' THEN amount_minor ELSE -amount_minor END)
				FILTER (WHERE posted_at<$1),0) opening_minor,
			COALESCE(sum(amount_minor) FILTER (WHERE side='credit' AND ($1::timestamptz IS NULL OR posted_at >= $1)),0) recognized_minor,
			COALESCE(sum(amount_minor) FILTER (WHERE side='debit' AND is_reversal
				AND ($1::timestamptz IS NULL OR posted_at >= $1)),0) reversed_minor,
			COALESCE(sum(amount_minor) FILTER (WHERE side='debit' AND NOT is_reversal
				AND ($1::timestamptz IS NULL OR posted_at >= $1)),0) unclassified_debit_minor,
			sum(CASE side WHEN 'credit' THEN amount_minor ELSE -amount_minor END) closing_minor
		FROM (SELECT * FROM posting UNION ALL SELECT 'platform_output_gst',side,amount_minor,posted_at,is_reversal
			FROM posting WHERE component IN ('commission_gst','delivery_and_platform_fee_gst','section_9_5','unclassified_platform_output_gst')) x
		WHERE $2::timestamptz IS NULL OR posted_at < $2 GROUP BY component
	), evidence AS (
		SELECT component,recognized,amount_minor amount,created_at at FROM ca_report_withholding_movements
		UNION ALL SELECT 'commission_gst',true,p.commission_gst_minor,j.posted_at
		FROM merchant_payable_snapshots p JOIN financial_journals j ON j.id=p.financial_journal_id AND j.status='posted'
		WHERE j.source_type='merchant_payable_accrual' AND j.source_id=p.order_id::text
		UNION ALL SELECT 'delivery_and_platform_fee_gst',true,t.delivery_tax_minor+t.platform_fee_tax_minor,j.posted_at
		FROM financial_journals j JOIN ca_report_order_tax_basis t ON t.order_id::text=j.source_id
		JOIN customer_orders o ON o.id=t.order_id
		WHERE j.status='posted' AND j.source_type='order_receipt_allocation'
			AND t.order_source=CASE WHEN o.order_source='platform_catalog' THEN 'platform' ELSE 'merchant' END
		UNION ALL SELECT CASE issuer_type WHEN 'platform_eco' THEN 'section_9_5'
			WHEN 'platform' THEN 'delivery_and_platform_fee_gst' ELSE 'merchant_gst_information' END,
			document_type<>'credit_note',total_tax_minor,issued_at
		FROM billing_documents WHERE status='issued' AND issuer_type IN ('platform_eco','merchant','platform')
	), register AS (
		SELECT component,count(*) evidence_count,COALESCE(sum(amount) FILTER (WHERE recognized),0) register_recognized_minor,
			COALESCE(sum(amount) FILTER (WHERE NOT recognized),0) register_reversed_minor
		FROM evidence WHERE ($1::timestamptz IS NULL OR at >= $1) AND ($2::timestamptz IS NULL OR at < $2)
		GROUP BY component
	)
	SELECT k.component,l.opening_minor,l.recognized_minor,l.reversed_minor,l.unclassified_debit_minor,l.closing_minor,
		NULL::bigint AS verified_remittance_minor,r.register_recognized_minor,
		CASE WHEN k.component NOT IN ('commission_gst','delivery_and_platform_fee_gst') THEN r.register_reversed_minor END register_reversed_minor,
		CASE WHEN l.posting_count>0 AND r.evidence_count>0 AND l.unclassified_debit_minor=0 AND
			(k.component IN ('gst_tcs','income_tax_tds','section_9_5') OR
				(k.component IN ('commission_gst','delivery_and_platform_fee_gst') AND l.reversed_minor=0))
			THEN r.register_recognized_minor-r.register_reversed_minor-l.recognized_minor+l.reversed_minor END difference_minor,
		CASE WHEN k.component='merchant_gst_information' THEN 'merchant_information_only'
			WHEN l.posting_count IS NULL THEN 'posted_liability_unavailable'
			WHEN r.evidence_count IS NULL THEN 'independent_register_evidence_unavailable'
			WHEN l.unclassified_debit_minor<>0 THEN 'unclassified_debit_requires_review'
			WHEN k.component IN ('commission_gst','delivery_and_platform_fee_gst') AND l.reversed_minor<>0 THEN 'independent_gst_reversal_evidence_unavailable'
			WHEN r.register_recognized_minor-r.register_reversed_minor<>l.recognized_minor-l.reversed_minor THEN 'register_ledger_difference'
			ELSE 'compared_movement_remittance_evidence_unavailable' END AS reconciliation_status
	FROM (VALUES ('platform_output_gst'),('commission_gst'),('delivery_and_platform_fee_gst'),('section_9_5'),
		('gst_tcs'),('income_tax_tds'),('merchant_gst_information'),('unclassified_platform_output_gst')) k(component)
	LEFT JOIN ledger l USING(component) LEFT JOIN register r USING(component) ORDER BY k.component`, from, to)
	if err != nil {
		return nil, err
	}
	return caRegister("Statutory Reconciliation", rows, map[int]bool{1: true, 2: true, 3: true, 4: true, 5: true, 6: true, 7: true, 8: true, 9: true},
		"component", "opening_minor", "recognized_minor", "reversed_minor", "unclassified_debit_minor", "closing_minor",
		"verified_remittance_minor", "register_recognized_minor", "register_reversed_minor", "difference_minor", "reconciliation_status"), nil
}
