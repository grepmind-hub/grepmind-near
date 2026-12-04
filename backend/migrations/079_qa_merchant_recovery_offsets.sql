BEGIN;

ALTER TABLE public.merchant_payable_adjustments
    ADD COLUMN recovery_refund_id UUID REFERENCES public.qa_component_refunds(refund_id) ON DELETE RESTRICT,
    ADD CONSTRAINT merchant_recovery_offset_is_debit CHECK
        (recovery_refund_id IS NULL OR (adjustment_type='debit' AND reason_code='refund_review'));
CREATE INDEX merchant_recovery_offset_source_idx
    ON public.merchant_payable_adjustments(recovery_refund_id) WHERE recovery_refund_id IS NOT NULL;

CREATE FUNCTION public.qa_merchant_recovery_offset_available(source UUID,target UUID)
RETURNS BIGINT LANGUAGE sql STABLE SET search_path = pg_catalog, pg_temp AS $$
    SELECT (COALESCE((
        SELECT sum(f.amount_minor) FROM public.financial_postings f JOIN public.financial_accounts a ON a.id=f.account_id
        WHERE f.journal_id=j.id AND f.side='debit' AND f.currency='INR' AND a.account_code='merchant_refund_recoverable'
    ),0)-COALESCE((
        SELECT sum(a.amount_minor) FROM public.merchant_payable_adjustments a
        JOIN public.financial_journals offset_journal ON offset_journal.id=a.financial_journal_id
            AND offset_journal.status='posted' AND offset_journal.source_type='merchant_payable_adjustment'
            AND offset_journal.source_id=a.id::text
        WHERE a.recovery_refund_id=source AND a.status='approved'
    ),0))::bigint
    FROM public.qa_component_refunds l
    JOIN public.payment_refunds r ON r.id=l.refund_id AND r.status='succeeded' AND r.financial_journal_id=l.journal_id
    JOIN public.financial_journals j ON j.id=l.journal_id AND j.status='posted' AND j.source_type='merchant_component_refund'
    JOIN public.merchant_payable_snapshots origin ON origin.id=l.payable_id AND origin.order_id=r.order_id
    JOIN public.merchant_payable_snapshots destination ON destination.id=target AND destination.id<>origin.id
        AND destination.business_id=origin.business_id AND destination.currency=origin.currency AND destination.created_at>j.posted_at
    JOIN public.businesses b ON b.id=origin.business_id AND b.is_synthetic
    JOIN public.order_tax_snapshots os ON os.order_id=origin.order_id AND os.seller_business_id=b.id AND os.is_synthetic_qa
    JOIN public.order_tax_snapshots ds ON ds.order_id=destination.order_id AND ds.seller_business_id=b.id AND ds.is_synthetic_qa
       AND ds.merchant_tax_profile_id=os.merchant_tax_profile_id AND ds.supplier_gstin IS NOT DISTINCT FROM os.supplier_gstin
    WHERE l.refund_id=source AND EXISTS (
        SELECT 1 FROM public.financial_feature_config f WHERE f.singleton AND f.financial_posting_enabled
          AND f.sandbox_payment_enabled AND f.sandbox_merchant_settlement_enabled
          AND NOT (f.upi_enabled OR f.cod_enabled OR f.merchant_settlement_enabled OR f.payout_enabled
            OR f.real_money_enabled OR f.statutory_tax_enabled OR f.statutory_billing_enabled)
    );
$$;
REVOKE EXECUTE ON FUNCTION public.qa_merchant_recovery_offset_available(UUID,UUID) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.qa_merchant_recovery_offset_available(UUID,UUID) TO abashyaka_api;

CREATE FUNCTION public.guard_merchant_recovery_offset()
RETURNS trigger LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$
DECLARE available BIGINT;
BEGIN
    IF NEW.recovery_refund_id IS DISTINCT FROM OLD.recovery_refund_id THEN
        RAISE EXCEPTION 'recovery offset source is immutable';
    END IF;
    IF NEW.recovery_refund_id IS NULL OR NEW.status<>'approved' THEN RETURN NEW; END IF;
    PERFORM pg_advisory_xact_lock(hashtextextended(NEW.recovery_refund_id::text,7951));
    available := public.qa_merchant_recovery_offset_available(NEW.recovery_refund_id,NEW.payable_id);
    IF available IS NULL OR available<NEW.amount_minor OR NOT EXISTS (
        SELECT 1 FROM public.financial_journals j JOIN public.financial_postings p ON p.journal_id=j.id
        JOIN public.financial_accounts a ON a.id=p.account_id
        WHERE j.id=NEW.financial_journal_id AND j.status='posted' AND j.source_type='merchant_payable_adjustment'
          AND j.source_id=NEW.id::text AND j.actor_user_id=NEW.reviewed_by
        GROUP BY j.id HAVING count(*)=2
          AND count(*) FILTER (WHERE a.account_code='merchant_payable_liability' AND p.side='debit' AND p.amount_minor=NEW.amount_minor)=1
          AND count(*) FILTER (WHERE a.account_code='merchant_refund_recoverable' AND p.side='credit' AND p.amount_minor=NEW.amount_minor)=1
    ) THEN RAISE EXCEPTION 'invalid or excessive merchant recovery offset'; END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER merchant_recovery_offset_guard BEFORE UPDATE ON public.merchant_payable_adjustments
    FOR EACH ROW EXECUTE FUNCTION public.guard_merchant_recovery_offset();

COMMIT;
