BEGIN;

-- A NULL result means there is no component refund on this payable.
-- Recovery postings are a separate asset and must never reduce this balance.
CREATE FUNCTION public.qa_refund_adjusted_payable(target UUID)
RETURNS BIGINT LANGUAGE sql STABLE SET search_path = pg_catalog, pg_temp AS $$
    SELECT (p.net_payable_minor + COALESCE((
        SELECT sum(CASE WHEN a.adjustment_type='credit' THEN a.amount_minor ELSE -a.amount_minor END)
        FROM public.merchant_payable_adjustments a
        JOIN public.financial_journals j ON j.id=a.financial_journal_id
            AND j.status='posted' AND j.source_type='merchant_payable_adjustment' AND j.source_id=a.id::text
        WHERE a.payable_id=p.id AND a.status='approved'
    ),0) - COALESCE((
        SELECT sum(f.amount_minor)
        FROM public.qa_component_refunds l
        JOIN public.payment_refunds r ON r.id=l.refund_id AND r.status='succeeded' AND r.financial_journal_id=l.journal_id
        JOIN public.financial_journals j ON j.id=l.journal_id AND j.status='posted' AND j.source_type='merchant_component_refund'
        JOIN public.financial_postings f ON f.journal_id=j.id AND f.side='debit' AND f.currency=p.currency
        JOIN public.financial_accounts a ON a.id=f.account_id AND a.account_code='merchant_payable_liability'
        WHERE l.payable_id=p.id
    ),0))::bigint
    FROM public.merchant_payable_snapshots p
    WHERE p.id=target AND EXISTS (SELECT 1 FROM public.qa_component_refunds l WHERE l.payable_id=p.id);
$$;

REVOKE EXECUTE ON FUNCTION public.qa_refund_adjusted_payable(UUID) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.qa_refund_adjusted_payable(UUID) TO abashyaka_api;

CREATE OR REPLACE FUNCTION public.guard_component_refund_payable()
RETURNS trigger LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$
DECLARE eligible BIGINT;
BEGIN
    -- The preceding verified-refund guard locks this version 2 order row.
    eligible := public.qa_refund_adjusted_payable(NEW.payable_id);
    IF eligible IS NOT NULL AND (eligible <= 0 OR NEW.amount_minor <> eligible OR EXISTS (
        SELECT 1 FROM public.payment_refunds r JOIN public.merchant_payable_snapshots p ON p.order_id=r.order_id
        WHERE p.id=NEW.payable_id AND r.status NOT IN ('succeeded','rejected')
    )) THEN
        RAISE EXCEPTION 'settlement item must equal the refund-adjusted payable with no unfinished refund'
          USING ERRCODE='23514',CONSTRAINT='merchant_verified_refund_accounting_required';
    END IF;
    RETURN NEW;
END;
$$;

COMMIT;
