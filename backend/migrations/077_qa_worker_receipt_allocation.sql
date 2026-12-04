BEGIN;

-- Provisioned only in disposable QA. Existing environments have no entries.
CREATE TABLE public.qa_worker_receipt_allocation_policies (
    commercial_policy_id UUID PRIMARY KEY REFERENCES public.commercial_policies(id),
    approval_reference TEXT NOT NULL CHECK (length(btrim(approval_reference))>=10)
);
CREATE TRIGGER qa_worker_receipt_allocation_policy_immutable
    BEFORE UPDATE OR DELETE ON public.qa_worker_receipt_allocation_policies
    FOR EACH ROW EXECUTE FUNCTION public.prevent_payment_refund_audit_mutation();
GRANT SELECT ON public.qa_worker_receipt_allocation_policies TO abashyaka_accounting_writer;
GRANT UPDATE (allocation_journal_id) ON public.qa_fulfillment_accounting_events TO abashyaka_accounting_writer;

CREATE FUNCTION public.process_qa_receipt_allocation()
RETURNS TEXT LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE target UUID; journal UUID;
BEGIN
    IF NOT EXISTS (SELECT 1 FROM public.financial_feature_config f WHERE f.singleton AND f.financial_posting_enabled
        AND f.sandbox_payment_enabled AND f.sandbox_merchant_settlement_enabled AND f.sandbox_rider_settlement_enabled
        AND NOT (f.upi_enabled OR f.cod_enabled OR f.merchant_settlement_enabled OR f.payout_enabled
                 OR f.real_money_enabled OR f.statutory_tax_enabled OR f.statutory_billing_enabled)) THEN
        RETURN 'idle';
    END IF;
    SELECT o.id INTO target
    FROM public.qa_fulfillment_accounting_events e JOIN public.customer_orders o ON o.id=e.order_id
    JOIN public.businesses b ON b.id=o.business_id AND b.is_synthetic
    JOIN public.order_tax_snapshots s ON s.order_id=o.id AND s.is_synthetic_qa AND s.customer_user_id=o.customer_user_id
    JOIN public.checkout_commercial_terms c ON c.checkout_tax_snapshot_id=s.quote_snapshot_id
    JOIN public.qa_worker_receipt_allocation_policies p ON p.commercial_policy_id=c.commercial_commission_policy_id
    JOIN public.delivery_execution_events v ON v.id=e.fulfillment_event_id AND v.event_type='customer_otp_verified'
        AND v.actor_type='rider' AND v.from_state='en_route' AND v.to_state='delivered'
    JOIN public.delivery_jobs j ON j.id=v.job_id AND j.order_id=o.id AND j.business_id=b.id AND j.execution_state='delivered'
    WHERE e.processing_state='merchant_posted' AND e.next_attempt_at<=clock_timestamp()
      AND EXISTS (SELECT 1 FROM public.delivery_verification_codes otp WHERE otp.job_id=j.id
          AND otp.purpose='delivery' AND otp.consumed_at IS NOT NULL)
      AND EXISTS (SELECT 1 FROM public.rider_earning_entries x
          JOIN public.rider_earning_financial_mappings m ON m.earning_entry_id=x.id AND m.amount_minor=x.amount_minor
          JOIN public.financial_journals f ON f.id=m.financial_journal_id AND f.status='posted'
             AND f.source_type='rider_earning_accrual' AND f.source_id=x.id::text AND f.system_actor='qa_accounting'
          WHERE x.delivery_job_id=j.id AND x.order_id=o.id AND x.rider_user_id=v.actor_user_id
            AND x.entry_type='delivery_earning' AND x.source_event='customer_otp_verified')
      AND EXISTS (SELECT 1 FROM public.billing_documents d WHERE d.order_id=o.id AND d.order_tax_snapshot_id=s.id
          AND d.seller_business_id=b.id AND d.customer_user_id=o.customer_user_id AND d.is_synthetic_qa
          AND d.issuer_type='merchant' AND d.document_type='tax_invoice' AND d.status='issued')
      AND EXISTS (SELECT 1 FROM public.system_receipt_allocation_lines(o.id))
    ORDER BY e.next_attempt_at,o.id LIMIT 1 FOR UPDATE OF o SKIP LOCKED;
    IF NOT FOUND THEN RETURN 'idle'; END IF;

    PERFORM 1 FROM public.qa_fulfillment_accounting_events e WHERE e.order_id=target
      AND e.processing_state='merchant_posted' FOR UPDATE;
    IF NOT FOUND OR NOT EXISTS (SELECT 1 FROM public.system_receipt_allocation_lines(target)) THEN RETURN 'idle'; END IF;
    BEGIN
        journal := public.post_system_receipt_allocation(target);
        UPDATE public.qa_fulfillment_accounting_events
        SET processing_state='posted', allocation_journal_id=journal, attempts=attempts+1, last_failure_code=NULL
        WHERE order_id=target;
        RETURN 'posted';
    EXCEPTION WHEN OTHERS THEN
        UPDATE public.qa_fulfillment_accounting_events SET attempts=attempts+1,
            last_failure_code='allocation_'||SQLSTATE, next_attempt_at=clock_timestamp()+interval '15 seconds'
        WHERE order_id=target;
        RETURN 'deferred';
    END;
END;
$$;

ALTER FUNCTION public.process_qa_receipt_allocation() OWNER TO abashyaka_accounting_writer;
REVOKE EXECUTE ON FUNCTION public.process_qa_receipt_allocation() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.process_qa_receipt_allocation() TO abashyaka_api;

COMMIT;
