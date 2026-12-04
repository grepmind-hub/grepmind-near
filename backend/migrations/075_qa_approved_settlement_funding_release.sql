BEGIN;

CREATE TABLE public.qa_settlement_funding_release_requests (
    batch_id UUID PRIMARY KEY REFERENCES public.merchant_settlement_batches(id),
    requested_by UUID NOT NULL REFERENCES public.users(id),
    reason TEXT NOT NULL CHECK (length(btrim(reason)) BETWEEN 5 AND 500),
    requested_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE public.qa_settlement_funding_releases (
    allocation_id UUID PRIMARY KEY REFERENCES public.merchant_settlement_funding_allocations(id),
    batch_id UUID NOT NULL REFERENCES public.qa_settlement_funding_release_requests(batch_id),
    approved_by UUID NOT NULL REFERENCES public.users(id),
    reason TEXT NOT NULL CHECK (length(btrim(reason)) BETWEEN 5 AND 500),
    released_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TRIGGER qa_settlement_funding_release_requests_immutable
    BEFORE UPDATE OR DELETE ON public.qa_settlement_funding_release_requests
    FOR EACH ROW EXECUTE FUNCTION public.prevent_payment_refund_audit_mutation();
CREATE TRIGGER qa_settlement_funding_releases_immutable
    BEFORE UPDATE OR DELETE ON public.qa_settlement_funding_releases
    FOR EACH ROW EXECUTE FUNCTION public.prevent_payment_refund_audit_mutation();

CREATE VIEW public.merchant_settlement_reserved_funding AS
SELECT f.* FROM public.merchant_settlement_funding_allocations f
WHERE NOT EXISTS (SELECT 1 FROM public.qa_settlement_funding_releases x WHERE x.allocation_id=f.id);
GRANT SELECT ON public.merchant_settlement_reserved_funding, public.qa_settlement_funding_release_requests,
    public.qa_settlement_funding_releases TO abashyaka_api;

CREATE OR REPLACE FUNCTION public.protect_merchant_settlement_batch() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP='DELETE' THEN RAISE EXCEPTION 'settlement batches cannot be deleted'; END IF;
    IF (NEW.id,NEW.business_id,NEW.currency,NEW.period_start,NEW.period_end,NEW.payable_minor,NEW.adjustment_minor,
        NEW.simulated_net_minor,NEW.funding_mode,NEW.idempotency_key,NEW.request_fingerprint,NEW.created_by,NEW.created_at)
       IS DISTINCT FROM
       (OLD.id,OLD.business_id,OLD.currency,OLD.period_start,OLD.period_end,OLD.payable_minor,OLD.adjustment_minor,
        OLD.simulated_net_minor,OLD.funding_mode,OLD.idempotency_key,OLD.request_fingerprint,OLD.created_by,OLD.created_at)
       OR NOT ((OLD.status='draft' AND NEW.status IN ('reviewed','cancelled'))
            OR (OLD.status='reviewed' AND NEW.status IN ('approved','rejected','cancelled'))
            OR (OLD.status='approved' AND NEW.status='simulated')
            OR (OLD.status='approved' AND NEW.status='cancelled'
                AND EXISTS (SELECT 1 FROM public.qa_settlement_funding_release_requests q WHERE q.batch_id=OLD.id)
                AND EXISTS (SELECT 1 FROM public.merchant_settlement_funding_allocations f WHERE f.batch_id=OLD.id)
                AND NOT EXISTS (SELECT 1 FROM public.merchant_settlement_funding_allocations f WHERE f.batch_id=OLD.id
                    AND NOT EXISTS (SELECT 1 FROM public.qa_settlement_funding_releases r WHERE r.allocation_id=f.id)))
            OR (OLD.status='simulated' AND NEW.status='reconciled')) THEN
        RAISE EXCEPTION 'invalid or immutable settlement batch transition';
    END IF;
    IF NEW.status='reviewed' AND (NEW.reviewed_by IS NULL OR NEW.reviewed_by=NEW.created_by OR NEW.review_reason IS NULL OR NEW.reviewed_at IS NULL) THEN
        RAISE EXCEPTION 'settlement review requires an independent finance principal and reason';
    END IF;
    IF NEW.status='approved' AND (NEW.approved_by IS NULL OR NEW.approved_by IN (NEW.created_by,NEW.reviewed_by) OR NEW.approval_reason IS NULL OR NEW.approved_at IS NULL) THEN
        RAISE EXCEPTION 'settlement approval requires an independent finance principal and reason';
    END IF;
    IF NEW.status='simulated' AND (NEW.simulated_by IS NULL OR NEW.simulated_by IN (NEW.created_by,NEW.reviewed_by,NEW.approved_by) OR NEW.simulation_reason IS NULL OR NEW.simulated_at IS NULL OR NEW.financial_journal_id IS NULL) THEN
        RAISE EXCEPTION 'settlement simulation requires an independent actor, journal and reason';
    END IF;
    IF NEW.status='reconciled' AND (NEW.reconciled_at IS NULL OR OLD.status<>'simulated') THEN
        RAISE EXCEPTION 'only a simulated settlement can be reconciled';
    END IF;
    IF NEW.financial_journal_id IS DISTINCT FROM OLD.financial_journal_id AND NEW.status<>'simulated' THEN
        RAISE EXCEPTION 'settlement journal may only be attached during simulation';
    END IF;
    RETURN NEW;
END; $$;

-- Only the intended API role can invoke this function. Evidence tables are
-- read-only for that role and funding reservations remain immutable.
CREATE FUNCTION public.qa_release_approved_merchant_funding(batch UUID, actor UUID, explanation TEXT, confirm_release BOOLEAN)
RETURNS TEXT LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
    settlement public.merchant_settlement_batches%ROWTYPE;
    request public.qa_settlement_funding_release_requests%ROWTYPE;
    reserved BIGINT;
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM public.users u WHERE u.id=actor AND u.status='active'
          AND (u.phone_e164='+910000000000' OR (
            EXISTS (SELECT 1 FROM public.user_roles r WHERE r.user_id=actor AND r.role='admin')
            AND EXISTS (SELECT 1 FROM public.financial_access_grants g
                WHERE g.user_id=actor AND g.permission='finance.post' AND g.revoked_at IS NULL)))
    ) THEN RETURN 'forbidden'; END IF;
    IF explanation IS NULL OR length(btrim(explanation)) NOT BETWEEN 5 AND 500 THEN RETURN 'invalid_reason'; END IF;
    IF NOT EXISTS (SELECT 1 FROM public.financial_feature_config f WHERE f.singleton
        AND f.financial_posting_enabled AND f.sandbox_merchant_settlement_enabled AND f.sandbox_payment_enabled
        AND NOT (f.upi_enabled OR f.cod_enabled OR f.merchant_settlement_enabled OR f.payout_enabled
              OR f.real_money_enabled OR f.statutory_tax_enabled OR f.statutory_billing_enabled)
    ) THEN RETURN 'disabled'; END IF;

    SELECT * INTO settlement FROM public.merchant_settlement_batches WHERE id=batch FOR UPDATE;
    IF NOT FOUND THEN RETURN 'not_found'; END IF;
    SELECT * INTO request FROM public.qa_settlement_funding_release_requests WHERE batch_id=batch;
    IF confirm_release AND request.requested_by=actor THEN RETURN 'self_approval'; END IF;
    IF settlement.status='cancelled' AND EXISTS (
        SELECT 1 FROM public.qa_settlement_funding_releases x WHERE x.batch_id=batch
    ) THEN RETURN 'released'; END IF;
    IF settlement.status<>'approved' OR settlement.funding_mode<>'synthetic_qa_pool' OR
        NOT EXISTS (SELECT 1 FROM public.businesses b WHERE b.id=settlement.business_id AND b.is_synthetic)
    THEN RETURN 'invalid_state'; END IF;
    IF settlement.financial_journal_id IS NOT NULL OR settlement.simulated_at IS NOT NULL OR EXISTS (
        SELECT 1 FROM public.payout_transfers p WHERE p.merchant_batch_id=batch
    ) OR EXISTS (
        SELECT 1 FROM public.financial_journals j
        WHERE j.source_type='merchant_settlement_simulation' AND j.source_id=batch::text
    ) THEN RETURN 'execution_requires_reconciliation'; END IF;

    PERFORM o.id FROM public.customer_orders o WHERE EXISTS (
        SELECT 1 FROM public.merchant_settlement_batch_items i JOIN public.merchant_payable_snapshots p ON p.id=i.payable_id
        WHERE i.batch_id=batch AND p.order_id=o.id
    ) ORDER BY o.id FOR UPDATE;
    PERFORM q.id FROM public.merchant_settlement_qa_funding_pools q WHERE EXISTS (
        SELECT 1 FROM public.merchant_settlement_funding_allocations f
        WHERE f.batch_id=batch AND f.funding_type='synthetic_qa_pool' AND f.funding_source_id=q.id
    ) ORDER BY q.id FOR UPDATE;
    SELECT COALESCE(sum(f.amount_minor),0) INTO reserved
    FROM public.merchant_settlement_funding_allocations f
    JOIN public.merchant_settlement_qa_funding_pools q ON q.id=f.funding_source_id AND q.business_id=settlement.business_id
    WHERE f.batch_id=batch AND f.funding_type='synthetic_qa_pool' AND f.currency=settlement.currency;
    IF reserved <> settlement.simulated_net_minor OR EXISTS (
        SELECT 1 FROM public.merchant_settlement_funding_allocations f
        LEFT JOIN public.merchant_settlement_qa_funding_pools q ON q.id=f.funding_source_id
        WHERE f.batch_id=batch AND (f.funding_type<>'synthetic_qa_pool' OR f.currency<>settlement.currency
            OR q.id IS NULL OR q.business_id<>settlement.business_id OR f.amount_minor>q.amount_minor
            OR NOT EXISTS (SELECT 1 FROM public.merchant_settlement_batch_items i
                JOIN public.merchant_payable_snapshots p ON p.id=i.payable_id WHERE i.batch_id=batch AND p.order_id=q.order_id))
    ) THEN RETURN 'funding_requires_reconciliation'; END IF;
    IF NOT confirm_release THEN
        IF request.batch_id IS NOT NULL AND request.requested_by<>actor THEN RETURN 'request_exists'; END IF;
        INSERT INTO public.qa_settlement_funding_release_requests(batch_id,requested_by,reason)
        VALUES(batch,actor,btrim(explanation)) ON CONFLICT (batch_id) DO NOTHING;
        RETURN 'requested';
    END IF;
    IF request.batch_id IS NULL THEN RETURN 'request_missing'; END IF;

    INSERT INTO public.qa_settlement_funding_releases(allocation_id,batch_id,approved_by,reason)
    SELECT f.id,batch,actor,btrim(explanation) FROM public.merchant_settlement_funding_allocations f WHERE f.batch_id=batch;
    UPDATE public.merchant_settlement_batches SET status='cancelled' WHERE id=batch;
    INSERT INTO public.merchant_settlement_events(batch_id,actor_user_id,event_type,reason,metadata)
    VALUES(batch,actor,'cancelled',btrim(explanation),jsonb_build_object('previous_status','approved',
        'funding_released_minor',reserved,'release_requested_by',request.requested_by));
    RETURN 'released';
END;
$$;

GRANT SELECT ON public.users,public.user_roles,public.financial_access_grants,public.businesses,
    public.payout_transfers,public.merchant_settlement_qa_funding_pools,public.merchant_settlement_funding_allocations,
    public.qa_settlement_funding_release_requests,public.qa_settlement_funding_releases TO abashyaka_accounting_writer;
GRANT UPDATE (id) ON public.merchant_settlement_qa_funding_pools TO abashyaka_accounting_writer;
GRANT UPDATE (status) ON public.merchant_settlement_batches TO abashyaka_accounting_writer;
GRANT SELECT,DELETE ON public.merchant_settlement_active_allocations TO abashyaka_accounting_writer;
-- Both ordinary cancellation and this definer path use the same lifecycle
-- trigger. Qualify the relation and keep deletion inside the trigger.
CREATE OR REPLACE FUNCTION public.release_merchant_settlement_allocation_on_cancel()
RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
    IF NEW.status='cancelled' AND OLD.status<>'cancelled' THEN
        IF OLD.status IN ('simulated','reconciled') THEN
            RAISE EXCEPTION 'cannot cancel a simulated or reconciled settlement batch';
        END IF;
        DELETE FROM public.merchant_settlement_active_allocations WHERE batch_id=NEW.id;
    END IF;
    RETURN NEW;
END;
$$;
ALTER FUNCTION public.release_merchant_settlement_allocation_on_cancel() OWNER TO abashyaka_accounting_writer;
REVOKE EXECUTE ON FUNCTION public.release_merchant_settlement_allocation_on_cancel() FROM PUBLIC;
REVOKE DELETE ON public.merchant_settlement_active_allocations FROM abashyaka_api;
GRANT INSERT ON public.qa_settlement_funding_release_requests,public.qa_settlement_funding_releases,
    public.merchant_settlement_events TO abashyaka_accounting_writer;
ALTER FUNCTION public.qa_release_approved_merchant_funding(UUID,UUID,TEXT,BOOLEAN) OWNER TO abashyaka_accounting_writer;
REVOKE EXECUTE ON FUNCTION public.qa_release_approved_merchant_funding(UUID,UUID,TEXT,BOOLEAN) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.qa_release_approved_merchant_funding(UUID,UUID,TEXT,BOOLEAN) TO abashyaka_api;
COMMIT;
