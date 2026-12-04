BEGIN;

CREATE VIEW public.ca_report_merchant_payables AS
SELECT p.id AS payable_id,p.order_id,p.business_id,o.reference_code,o.payment_method,
       p.customer_gross_minor,p.partner_gross_minor,p.commission_minor,p.net_payable_minor,
       a.adjustment_minor,
       CASE WHEN EXISTS (
           SELECT 1 FROM public.merchant_settlement_batch_items i
           JOIN public.merchant_settlement_batches b ON b.id=i.batch_id
           WHERE i.payable_id=p.id AND b.status IN ('simulated','reconciled')
       ) THEN 0 ELSE p.net_payable_minor+a.adjustment_minor END AS outstanding_minor,
       p.created_at AS activity_at,ts.is_synthetic_qa AS synthetic_scope
FROM public.merchant_payable_snapshots p
JOIN public.customer_orders o ON o.id=p.order_id
LEFT JOIN public.order_tax_snapshots ts ON ts.order_id=p.order_id
CROSS JOIN LATERAL (
    SELECT COALESCE(sum(CASE WHEN adjustment_type='credit' THEN amount_minor ELSE -amount_minor END),0) AS adjustment_minor
    FROM public.merchant_payable_adjustments WHERE payable_id=p.id AND status='approved'
) a;

CREATE VIEW public.ca_report_merchant_settlements AS
SELECT id AS batch_id,business_id,status AS settlement_status,funding_mode,
       period_start,period_end,payable_minor,adjustment_minor,simulated_net_minor,
       approved_at,created_at AS activity_at
FROM public.merchant_settlement_batches;

CREATE VIEW public.ca_report_rider_earning_orders AS
SELECT id AS earning_id,order_id FROM public.rider_earning_entries;

CREATE VIEW public.ca_report_order_tax_basis AS
SELECT order_id,grand_total_minor,platform_discount_minor,is_synthetic_qa
FROM public.order_tax_snapshots;

CREATE VIEW public.ca_report_rider_settlement_parties AS
SELECT b.id AS batch_id,b.rider_user_id,b.status AS settlement_status,b.net_payout_minor,b.created_at AS activity_at
FROM public.rider_settlement_batches b
WHERE EXISTS (SELECT 1 FROM public.qa_rider_treasury_reservation_status r WHERE r.batch_id=b.id);

CREATE VIEW public.ca_report_merchant_recovery_offsets AS
SELECT a.id AS adjustment_id,a.recovery_refund_id,p.business_id,p.order_id,a.amount_minor,j.posted_at AS activity_at
FROM public.merchant_payable_adjustments a JOIN public.merchant_payable_snapshots p ON p.id=a.payable_id
JOIN public.financial_journals j ON j.id=a.financial_journal_id AND j.status='posted'
    AND j.source_type='merchant_payable_adjustment' AND j.source_id=a.id::text
WHERE a.status='approved' AND a.recovery_refund_id IS NOT NULL;

CREATE VIEW public.ca_report_reconciliation_accounts AS
SELECT a.account_code
FROM public.financial_accounts a
WHERE a.account_code IN ('rider_cash_receivable','cod_collection_clearing','merchant_refund_recoverable',
    'merchant_payable_liability','rider_payable_liability','payout_clearing_liability')
OR EXISTS (SELECT 1 FROM public.payment_ledger_account_mappings m
    WHERE m.account_id=a.id AND m.purpose='customer_receipts_unapplied');

CREATE VIEW public.ca_report_cod_collection_evidence AS
SELECT id,order_id,rider_user_id,financial_journal_id
FROM public.cod_collections WHERE environment='synthetic_qa';

CREATE VIEW public.ca_report_verified_remittance_evidence AS
SELECT rider_user_id,financial_journal_id
FROM public.cod_remittances WHERE state='verified';

REVOKE ALL ON public.ca_report_merchant_payables,public.ca_report_merchant_settlements,
    public.ca_report_rider_earning_orders,public.ca_report_order_tax_basis,public.ca_report_rider_settlement_parties,
    public.ca_report_merchant_recovery_offsets,public.ca_report_reconciliation_accounts,
    public.ca_report_cod_collection_evidence,public.ca_report_verified_remittance_evidence FROM PUBLIC;
GRANT SELECT ON public.ca_report_merchant_payables,public.ca_report_merchant_settlements,
    public.ca_report_rider_earning_orders,public.ca_report_order_tax_basis,public.ca_report_rider_settlement_parties,
    public.ca_report_merchant_recovery_offsets,public.ca_report_reconciliation_accounts,
    public.ca_report_cod_collection_evidence,public.ca_report_verified_remittance_evidence TO abashyaka_api;

CREATE FUNCTION public.can_read_merchant_ca_report(business UUID, actor UUID)
RETURNS BOOLEAN LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
    SELECT EXISTS (SELECT 1 FROM public.businesses WHERE id=business AND owner_user_id=actor)
        OR EXISTS (SELECT 1 FROM public.business_members WHERE business_id=business AND user_id=actor
            AND status='active' AND role IN ('owner','manager'));
$$;
REVOKE ALL ON FUNCTION public.can_read_merchant_ca_report(UUID,UUID) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.can_read_merchant_ca_report(UUID,UUID) TO abashyaka_api;

COMMIT;

