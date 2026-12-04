BEGIN;

ALTER TABLE public.merchant_settlement_funding_allocations
    ADD COLUMN cod_collection_id UUID,
    ADD CONSTRAINT merchant_funding_cod_attribution_fk
        FOREIGN KEY (funding_source_id,cod_collection_id)
        REFERENCES public.qa_cod_remittance_attributions(remittance_id,collection_id),
    ADD CONSTRAINT merchant_funding_cod_attribution_type
        CHECK (cod_collection_id IS NULL OR funding_type='verified_cod_remittance');

CREATE OR REPLACE VIEW public.merchant_settlement_reserved_funding AS
SELECT f.* FROM public.merchant_settlement_funding_allocations f
WHERE NOT EXISTS (SELECT 1 FROM public.qa_settlement_funding_releases x WHERE x.allocation_id=f.id);

CREATE FUNCTION public.guard_qa_cod_settlement_funding()
RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $$
DECLARE attributable BIGINT;
DECLARE remaining BIGINT;
BEGIN
    IF NEW.funding_type<>'verified_cod_remittance' THEN RETURN NEW; END IF;
    -- Once remittance cash has order-level attribution it cannot also enter
    -- the legacy rider-wide pool.
    IF NEW.cod_collection_id IS NULL THEN
        IF EXISTS (SELECT 1 FROM public.qa_cod_remittance_attributions a WHERE a.remittance_id=NEW.funding_source_id) THEN
            RAISE EXCEPTION 'COD remittance has restricted order-level attribution';
        END IF;
        RETURN NEW;
    END IF;
    SELECT a.amount_minor INTO attributable
    FROM public.qa_cod_remittance_attributions a
    JOIN public.cod_remittances r ON r.id=a.remittance_id AND r.state='verified'
    JOIN public.cod_collections c ON c.id=a.collection_id AND c.rider_user_id=r.rider_user_id
    JOIN public.customer_orders o ON o.id=c.order_id
    JOIN public.businesses b ON b.id=o.business_id AND b.is_synthetic
    WHERE a.remittance_id=NEW.funding_source_id AND a.collection_id=NEW.cod_collection_id
      AND EXISTS (SELECT 1 FROM public.merchant_settlement_batch_items i
          JOIN public.merchant_payable_snapshots p ON p.id=i.payable_id
          WHERE i.batch_id=NEW.batch_id AND p.order_id=c.order_id AND p.business_id=b.id
            AND p.payment_source='synthetic_cod_collection')
      AND (SELECT count(*) FROM public.merchant_settlement_batch_items i WHERE i.batch_id=NEW.batch_id)=1
      AND c.amount_minor=(SELECT sum(x.amount_minor) FROM public.qa_cod_remittance_attributions x WHERE x.collection_id=c.id)
      AND EXISTS (SELECT 1 FROM public.financial_feature_config f WHERE f.singleton AND f.financial_posting_enabled
          AND f.sandbox_cod_enabled AND f.sandbox_merchant_settlement_enabled
          AND NOT (f.upi_enabled OR f.cod_enabled OR f.merchant_settlement_enabled OR f.payout_enabled
          OR f.real_money_enabled OR f.statutory_tax_enabled OR f.statutory_billing_enabled))
    FOR UPDATE OF r;
    IF NOT FOUND THEN RAISE EXCEPTION 'COD funding requires full verified attribution for this order'; END IF;
    SELECT attributable-COALESCE(sum(f.amount_minor),0) INTO remaining
    FROM public.merchant_settlement_reserved_funding f
    WHERE f.funding_type='verified_cod_remittance' AND f.funding_source_id=NEW.funding_source_id
      AND (f.cod_collection_id IS NULL OR f.cod_collection_id=NEW.cod_collection_id);
    IF NEW.amount_minor>remaining THEN RAISE EXCEPTION 'COD attribution funding exceeds eligible balance'; END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER qa_cod_settlement_funding_guard BEFORE INSERT ON public.merchant_settlement_funding_allocations
    FOR EACH ROW EXECUTE FUNCTION public.guard_qa_cod_settlement_funding();
GRANT SELECT ON public.qa_cod_remittance_policies TO abashyaka_api;

GRANT UPDATE (id) ON public.cod_remittances TO abashyaka_accounting_writer;

CREATE OR REPLACE FUNCTION public.qa_release_approved_merchant_funding(batch UUID, actor UUID, explanation TEXT, confirm_release BOOLEAN)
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
        AND f.financial_posting_enabled AND f.sandbox_merchant_settlement_enabled AND (f.sandbox_payment_enabled OR f.sandbox_cod_enabled)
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
    IF settlement.status<>'approved' OR settlement.funding_mode NOT IN ('synthetic_qa_pool','verified_cod_remittance')
        OR NOT EXISTS (SELECT 1 FROM public.financial_feature_config f WHERE f.singleton
            AND ((settlement.funding_mode='synthetic_qa_pool' AND f.sandbox_payment_enabled)
              OR (settlement.funding_mode='verified_cod_remittance' AND f.sandbox_cod_enabled))) OR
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
    IF settlement.funding_mode='verified_cod_remittance' THEN
        PERFORM r.id FROM public.cod_remittances r WHERE EXISTS (
            SELECT 1 FROM public.merchant_settlement_funding_allocations f
            WHERE f.batch_id=batch AND f.funding_source_id=r.id
        ) ORDER BY r.reviewed_at,r.id FOR UPDATE;
        SELECT COALESCE(sum(f.amount_minor),0) INTO reserved
        FROM public.merchant_settlement_funding_allocations f
        JOIN public.qa_cod_remittance_attributions a
            ON a.remittance_id=f.funding_source_id AND a.collection_id=f.cod_collection_id
        JOIN public.cod_remittances r ON r.id=a.remittance_id AND r.state='verified'
        JOIN public.cod_collections c ON c.id=a.collection_id AND c.rider_user_id=r.rider_user_id
        WHERE f.batch_id=batch AND f.funding_type='verified_cod_remittance' AND f.currency=settlement.currency
            AND f.amount_minor<=a.amount_minor AND EXISTS (
                SELECT 1 FROM public.merchant_settlement_batch_items i JOIN public.merchant_payable_snapshots p ON p.id=i.payable_id
                WHERE i.batch_id=batch AND p.order_id=c.order_id AND p.business_id=settlement.business_id
            );
        IF reserved<>settlement.simulated_net_minor OR reserved<>(
            SELECT COALESCE(sum(f.amount_minor),0) FROM public.merchant_settlement_funding_allocations f WHERE f.batch_id=batch
        ) THEN RETURN 'funding_requires_reconciliation'; END IF;
    ELSE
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
    END IF;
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

COMMIT;
