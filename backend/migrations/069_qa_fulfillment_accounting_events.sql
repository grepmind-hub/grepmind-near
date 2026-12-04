BEGIN;

CREATE TABLE public.qa_fulfillment_accounting_events (
    order_id UUID PRIMARY KEY REFERENCES public.customer_orders(id) ON DELETE RESTRICT,
    fulfillment_event_id UUID NOT NULL UNIQUE REFERENCES public.delivery_execution_events(id) ON DELETE RESTRICT,
    processing_state TEXT NOT NULL DEFAULT 'pending' CHECK (processing_state IN ('pending','failed','posted')),
    attempts INTEGER NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    last_failure_code TEXT,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    merchant_journal_id UUID REFERENCES public.financial_journals(id) ON DELETE RESTRICT,
    allocation_journal_id UUID REFERENCES public.financial_journals(id) ON DELETE RESTRICT,
    CHECK ((processing_state='posted') = (merchant_journal_id IS NOT NULL AND allocation_journal_id IS NOT NULL)),
    CHECK (processing_state <> 'failed' OR last_failure_code IS NOT NULL)
);

CREATE FUNCTION public.protect_qa_fulfillment_accounting_event()
RETURNS trigger LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$
BEGIN
    IF current_user <> 'abashyaka_accounting_writer' THEN
        RAISE EXCEPTION 'fulfillment accounting events require the restricted accounting writer';
    END IF;
    IF TG_OP='DELETE' THEN RAISE EXCEPTION 'fulfillment accounting event history cannot be deleted'; END IF;
    IF TG_OP='UPDATE' AND (OLD.processing_state='posted'
        OR (NEW.order_id,NEW.fulfillment_event_id,NEW.created_at)
            IS DISTINCT FROM (OLD.order_id,OLD.fulfillment_event_id,OLD.created_at)) THEN
        RAISE EXCEPTION 'fulfillment accounting source and posted events are immutable';
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER qa_fulfillment_accounting_event_guard
    BEFORE INSERT OR UPDATE OR DELETE ON public.qa_fulfillment_accounting_events
    FOR EACH ROW EXECUTE FUNCTION public.protect_qa_fulfillment_accounting_event();

CREATE FUNCTION public.record_qa_fulfillment_accounting(target_job UUID)
RETURNS void LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
    INSERT INTO public.qa_fulfillment_accounting_events(order_id,fulfillment_event_id)
    SELECT o.id,e.id
    FROM public.delivery_jobs j
    JOIN public.customer_orders o ON o.id=j.order_id AND o.status='delivered'
    JOIN public.businesses b ON b.id=o.business_id AND b.is_synthetic
    JOIN public.delivery_execution_events e ON e.job_id=j.id AND e.event_type='customer_otp_verified'
        AND e.actor_type='rider' AND e.from_state='en_route' AND e.to_state='delivered'
    WHERE j.id=target_job AND j.execution_state='delivered'
        AND EXISTS (SELECT 1 FROM public.delivery_assignments a WHERE a.job_id=j.id
                    AND a.rider_user_id=e.actor_user_id AND a.state='released')
        AND EXISTS (SELECT 1 FROM public.delivery_verification_codes v WHERE v.job_id=j.id
                    AND v.purpose='delivery' AND v.consumed_at IS NOT NULL)
        AND EXISTS (SELECT 1 FROM public.financial_feature_config f WHERE f.singleton
                    AND f.financial_posting_enabled
                    AND (f.sandbox_payment_enabled OR f.sandbox_cod_enabled)
                    AND NOT (f.upi_enabled OR f.cod_enabled OR f.merchant_settlement_enabled
                    OR f.payout_enabled OR f.real_money_enabled OR f.statutory_tax_enabled OR f.statutory_billing_enabled))
    ORDER BY e.created_at,e.id
    LIMIT 1
    ON CONFLICT DO NOTHING;
$$;

GRANT INSERT ON public.qa_fulfillment_accounting_events TO abashyaka_accounting_writer;
GRANT SELECT ON public.delivery_verification_codes TO abashyaka_accounting_writer;
GRANT SELECT ON public.qa_fulfillment_accounting_events TO abashyaka_api;
REVOKE EXECUTE ON FUNCTION public.record_qa_fulfillment_accounting(UUID) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.record_qa_fulfillment_accounting(UUID) TO abashyaka_api;
ALTER FUNCTION public.record_qa_fulfillment_accounting(UUID) OWNER TO abashyaka_accounting_writer;

COMMIT;
