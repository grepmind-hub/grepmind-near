BEGIN;

INSERT INTO public.financial_accounts(account_code,display_name,account_class,currency,normal_side)
VALUES ('merchant_refund_recoverable','Merchant refund recoverable','asset','INR','debit');

CREATE TABLE public.allocated_refund_journals (
    refund_id UUID PRIMARY KEY REFERENCES public.payment_refunds(id) ON DELETE RESTRICT,
    provider_event_id UUID NOT NULL UNIQUE REFERENCES public.payment_provider_events(id) ON DELETE RESTRICT,
    allocation_journal_id UUID NOT NULL REFERENCES public.financial_journals(id) ON DELETE RESTRICT,
    refund_journal_id UUID NOT NULL UNIQUE REFERENCES public.financial_journals(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX allocated_refund_original_idx ON public.allocated_refund_journals(allocation_journal_id);
CREATE TRIGGER allocated_refund_journal_immutable
    BEFORE UPDATE OR DELETE ON public.allocated_refund_journals FOR EACH ROW
    EXECUTE FUNCTION public.prevent_payment_refund_audit_mutation();
CREATE FUNCTION public.guard_allocated_refund_journal_insert()
RETURNS trigger LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$
BEGIN
    IF current_user <> 'abashyaka_accounting_writer' THEN
        RAISE EXCEPTION 'allocated refund links require the restricted accounting writer';
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER allocated_refund_journal_writer_guard
    BEFORE INSERT ON public.allocated_refund_journals FOR EACH ROW
    EXECUTE FUNCTION public.guard_allocated_refund_journal_insert();

CREATE FUNCTION public.allocated_refund_lines(target_refund UUID, verified_event UUID)
RETURNS TABLE(account_id UUID, side TEXT, amount_minor BIGINT)
LANGUAGE sql STABLE SET search_path = pg_catalog, pg_temp AS $$
    WITH source AS (
        SELECT r.amount_minor, allocation.id AS allocation_id, capture.id AS capture_id
        FROM public.payment_refunds r
        JOIN public.payment_provider_events e ON e.id=verified_event AND e.provider=r.provider
             AND e.provider_reference=r.provider_reference AND e.event_type='refund.succeeded'
             AND e.amount_minor=r.amount_minor AND e.currency=r.currency AND e.processing_state='received'
        JOIN public.payment_attempts a ON a.id=r.payment_attempt_id AND a.payment_intent_id=r.payment_intent_id
             AND a.provider=r.provider AND a.status='succeeded' AND a.currency=r.currency
        JOIN public.payment_intents i ON i.id=a.payment_intent_id AND i.order_id=r.order_id
             AND i.customer_user_id=r.customer_user_id AND i.amount_minor=a.amount_minor AND i.currency=a.currency
        JOIN public.customer_orders o ON o.id=i.order_id AND o.customer_user_id=i.customer_user_id
        JOIN public.businesses b ON b.id=o.business_id AND b.is_synthetic
        JOIN public.financial_journals allocation ON allocation.source_type='order_receipt_allocation'
             AND allocation.source_id=o.id::text AND allocation.source_event='verified_receipt_allocated'
             AND allocation.status='posted' AND allocation.system_actor='qa_accounting'
        JOIN public.financial_journals capture ON capture.source_type='sandbox_payment_capture'
             AND capture.source_id=a.id::text AND capture.source_event='verified_capture' AND capture.status='posted'
        WHERE r.id=target_refund AND r.status IN ('processing','reconciliation_required','failed') AND r.approved_by IS NOT NULL
          AND r.currency='INR' AND r.amount_minor<=a.amount_minor
          AND EXISTS (SELECT 1 FROM public.financial_feature_config f WHERE f.singleton AND f.financial_posting_enabled
              AND f.sandbox_payment_enabled AND NOT (f.upi_enabled OR f.cod_enabled OR f.merchant_settlement_enabled
                    OR f.payout_enabled OR f.real_money_enabled OR f.statutory_tax_enabled OR f.statutory_billing_enabled))
          AND NOT EXISTS (SELECT 1 FROM public.payment_refunds legacy WHERE legacy.payment_attempt_id=a.id
              AND legacy.status='succeeded' AND NOT EXISTS (
                  SELECT 1 FROM public.allocated_refund_journals m WHERE m.refund_id=legacy.id))
    ), original_buckets AS (
        SELECT CASE WHEN a.account_code='merchant_fulfillment_cost' THEN recoverable.id ELSE a.id END AS account_id,
               p.amount_minor
        FROM source s JOIN public.financial_postings p ON p.journal_id=s.allocation_id AND p.side='credit'
        JOIN public.financial_accounts a ON a.id=p.account_id
        CROSS JOIN public.financial_accounts recoverable
        WHERE recoverable.currency='INR' AND recoverable.account_code='merchant_refund_recoverable'
          AND a.account_code IN ('merchant_fulfillment_cost','delivery_fee_revenue','platform_fee_revenue','platform_output_gst_liability')
    ), used AS (
        SELECT p.account_id,SUM(p.amount_minor) AS amount
        FROM source s JOIN public.allocated_refund_journals m ON m.allocation_journal_id=s.allocation_id
             AND m.refund_id<>target_refund
        JOIN public.financial_postings p ON p.journal_id=m.refund_journal_id AND p.side='debit'
        GROUP BY p.account_id
    ), remaining AS (
        SELECT b.account_id,b.amount_minor-COALESCE(u.amount,0) AS amount
        FROM original_buckets b LEFT JOIN used u USING(account_id)
    ), ranked AS (
        SELECT r.*,SUM(r.amount) OVER (ORDER BY r.account_id) AS upper_bound,
               SUM(r.amount) OVER () AS total
        FROM remaining r
    ), debits AS (
        SELECT r.account_id, (floor(r.upper_bound*s.amount_minor/r.total)
               -floor((r.upper_bound-r.amount)*s.amount_minor/r.total))::bigint AS amount
        FROM ranked r CROSS JOIN source s
        WHERE r.total>=s.amount_minor AND NOT EXISTS (SELECT 1 FROM remaining WHERE amount<0)
    )
    SELECT d.account_id,'debit',d.amount FROM debits d WHERE d.amount>0
    UNION ALL
    SELECT p.account_id,'credit',s.amount_minor
    FROM source s JOIN public.financial_postings p ON p.journal_id=s.capture_id AND p.side='debit'
    JOIN public.payment_ledger_account_mappings m ON m.account_id=p.account_id AND m.purpose='provider_clearing'
    WHERE EXISTS (SELECT 1 FROM debits WHERE amount>0);
$$;

CREATE FUNCTION public.valid_allocated_refund_journal(journal UUID, target_refund UUID)
RETURNS BOOLEAN LANGUAGE sql STABLE SET search_path = pg_catalog, pg_temp AS $$
    WITH expected AS (
        SELECT l.* FROM public.allocated_refund_journals m
        CROSS JOIN LATERAL public.allocated_refund_lines(target_refund,m.provider_event_id) l
        WHERE m.refund_id=target_refund AND m.refund_journal_id=journal
    ), actual AS (SELECT account_id,side,amount_minor FROM public.financial_postings WHERE journal_id=journal)
    SELECT EXISTS (SELECT 1 FROM expected)
        AND NOT EXISTS (SELECT * FROM expected EXCEPT ALL SELECT * FROM actual)
        AND NOT EXISTS (SELECT * FROM actual EXCEPT ALL SELECT * FROM expected);
$$;

CREATE OR REPLACE FUNCTION prevent_posted_financial_journal_mutation()
RETURNS trigger LANGUAGE plpgsql SET search_path = pg_catalog, public, pg_temp AS $$
DECLARE journal_status TEXT; posting_enabled BOOLEAN; sandbox_payment BOOLEAN; sandbox_cod BOOLEAN;
BEGIN
    IF TG_TABLE_NAME='financial_journals' THEN
        IF TG_OP='INSERT' THEN
            IF NEW.system_actor IS NOT NULL AND current_user <> 'abashyaka_accounting_writer' THEN
                RAISE EXCEPTION 'system journals require the restricted accounting writer';
            END IF;
            IF NEW.status<>'draft' OR NEW.posted_at IS NOT NULL THEN RAISE EXCEPTION 'financial journals must be created as drafts'; END IF;
            RETURN NEW;
        END IF;
        IF OLD.status='posted' THEN RAISE EXCEPTION 'posted financial journals are immutable; create a reversal'; END IF;
        IF TG_OP='UPDATE' AND (NEW.id,NEW.currency,NEW.source_type,NEW.source_id,NEW.source_event,NEW.idempotency_key,NEW.request_fingerprint,NEW.description,NEW.reason,NEW.reverses_journal_id,NEW.actor_user_id,NEW.system_actor,NEW.created_at)
           IS DISTINCT FROM (OLD.id,OLD.currency,OLD.source_type,OLD.source_id,OLD.source_event,OLD.idempotency_key,OLD.request_fingerprint,OLD.description,OLD.reason,OLD.reverses_journal_id,OLD.actor_user_id,OLD.system_actor,OLD.created_at) THEN RAISE EXCEPTION 'financial journal identity is immutable'; END IF;
        IF TG_OP='UPDATE' AND NOT (OLD.status='draft' AND NEW.status='posted') THEN RAISE EXCEPTION 'only draft to posted journal transition is allowed'; END IF;
        IF TG_OP='UPDATE' AND NEW.status='posted' THEN
            SELECT financial_posting_enabled,sandbox_payment_enabled AND NOT upi_enabled AND NOT cod_enabled AND NOT merchant_settlement_enabled AND NOT real_money_enabled,
                   sandbox_cod_enabled AND NOT upi_enabled AND NOT cod_enabled AND NOT merchant_settlement_enabled AND NOT real_money_enabled
              INTO posting_enabled,sandbox_payment,sandbox_cod FROM financial_feature_config WHERE singleton=true;
            IF NEW.system_actor IS NOT NULL AND NEW.source_type='allocated_receipt_refund' THEN
                IF current_user <> 'abashyaka_accounting_writer' OR NEW.currency <> 'INR'
                   OR NEW.source_event <> 'verified_allocated_refund' OR NEW.reverses_journal_id IS NOT NULL
                   OR NEW.idempotency_key <> 'allocated-refund:'||NEW.source_id
                   OR NOT public.valid_allocated_refund_journal(NEW.id, NEW.source_id::uuid) THEN
                    RAISE EXCEPTION 'invalid system allocated refund journal';
                END IF;
            ELSIF NEW.system_actor IS NOT NULL AND NEW.source_type='order_receipt_allocation' THEN
                IF current_user <> 'abashyaka_accounting_writer'
                   OR NEW.source_event <> 'verified_receipt_allocated'
                   OR NEW.currency <> 'INR' OR NEW.reverses_journal_id IS NOT NULL
                   OR NEW.idempotency_key <> 'receipt-allocation:'||NEW.source_id
                   OR NOT public.valid_system_receipt_allocation(NEW.id, NEW.source_id::uuid) THEN
                    RAISE EXCEPTION 'invalid system receipt allocation journal';
                END IF;
            ELSIF NEW.system_actor IS NOT NULL THEN
                IF current_user <> 'abashyaka_accounting_writer'
                   OR NEW.source_type <> 'rider_earning_accrual' OR NEW.source_event <> 'earning_recognized'
                   OR NEW.currency <> 'INR' OR NEW.reverses_journal_id IS NOT NULL
                   OR NEW.idempotency_key <> 'rider-accrual:'||NEW.source_id
                   OR NOT valid_system_rider_earning_journal(NEW.id, NEW.source_id) THEN
                    RAISE EXCEPTION 'invalid system rider earning journal';
                END IF;
            ELSIF NEW.actor_user_id IS NULL AND NEW.source_type IN ('sandbox_payment_capture','sandbox_payment_refund') THEN
                IF NOT COALESCE(posting_enabled AND sandbox_payment,false) OR NEW.reverses_journal_id IS NOT NULL THEN RAISE EXCEPTION 'sandbox payment journal posting is disabled'; END IF;
            ELSIF NEW.actor_user_id IS NULL AND NEW.source_type IN ('sandbox_cod_collection','sandbox_cod_remittance') THEN
                IF NOT COALESCE(posting_enabled AND sandbox_cod,false) OR NEW.reverses_journal_id IS NOT NULL THEN RAISE EXCEPTION 'sandbox COD journal posting is disabled'; END IF;
            ELSE
                IF NOT financial_actor_has_permission(NEW.actor_user_id,CASE WHEN NEW.reverses_journal_id IS NULL THEN 'finance.post' ELSE 'finance.reverse' END) THEN RAISE EXCEPTION 'financial journal post requires an active authorized actor'; END IF;
                IF NOT COALESCE(posting_enabled,false) THEN RAISE EXCEPTION 'financial journal posting is disabled'; END IF;
            END IF;
        END IF;
        IF TG_OP='DELETE' THEN RAISE EXCEPTION 'financial journals cannot be deleted'; END IF;
        RETURN NEW;
    END IF;
    IF TG_OP='INSERT' AND NOT EXISTS(SELECT 1 FROM financial_accounts WHERE id=NEW.account_id AND currency=NEW.currency AND is_enabled) THEN RAISE EXCEPTION 'financial posting account must be enabled and match journal currency'; END IF;
    SELECT status INTO journal_status FROM financial_journals WHERE id=COALESCE(NEW.journal_id,OLD.journal_id) FOR UPDATE;
    IF journal_status='posted' THEN RAISE EXCEPTION 'postings for a posted financial journal are immutable'; END IF;
    IF TG_OP='DELETE' THEN RETURN OLD; END IF;
    RETURN NEW;
END;
$$;

CREATE FUNCTION public.post_system_allocated_refund(target_refund UUID, verified_event UUID)
RETURNS UUID LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE target_order UUID; original UUID; journal UUID;
BEGIN
    SELECT order_id INTO STRICT target_order FROM public.payment_refunds WHERE id=target_refund;
    PERFORM 1 FROM public.customer_orders WHERE id=target_order FOR UPDATE;
    SELECT refund_journal_id INTO journal FROM public.allocated_refund_journals WHERE refund_id=target_refund;
    IF FOUND THEN
        IF NOT EXISTS (SELECT 1 FROM public.allocated_refund_journals m
            JOIN public.payment_provider_events seen ON seen.id=m.provider_event_id
            JOIN public.payment_provider_events replay ON replay.id=verified_event
            WHERE m.refund_id=target_refund AND replay.provider=seen.provider
              AND replay.provider_reference=seen.provider_reference AND replay.event_type=seen.event_type
              AND replay.currency=seen.currency AND replay.amount_minor=seen.amount_minor) THEN
            RAISE EXCEPTION 'allocated refund event conflict';
        END IF;
        RETURN journal;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM public.allocated_refund_lines(target_refund,verified_event)) THEN
        RAISE EXCEPTION 'system allocated refund is ineligible';
    END IF;
    SELECT id INTO STRICT original FROM public.financial_journals
    WHERE source_type='order_receipt_allocation' AND source_id=target_order::text
      AND source_event='verified_receipt_allocated' AND status='posted' AND system_actor='qa_accounting';
    INSERT INTO public.financial_journals(currency,source_type,source_id,source_event,idempotency_key,
        request_fingerprint,description,reason,system_actor)
    VALUES ('INR','allocated_receipt_refund',target_refund::text,'verified_allocated_refund','allocated-refund:'||target_refund,
        sha256(convert_to('qa_accounting:allocated-refund:'||target_refund,'UTF8')),
        'Reverse allocated synthetic receipt','Verified synthetic provider refund','qa_accounting')
    RETURNING id INTO journal;
    INSERT INTO public.allocated_refund_journals(refund_id,provider_event_id,allocation_journal_id,refund_journal_id)
    VALUES(target_refund,verified_event,original,journal);
    INSERT INTO public.financial_postings(journal_id,account_id,currency,side,amount_minor)
    SELECT journal,account_id,'INR',side,amount_minor FROM public.allocated_refund_lines(target_refund,verified_event);
    UPDATE public.financial_journals SET status='posted',posted_at=now() WHERE id=journal;
    RETURN journal;
END;
$$;

GRANT SELECT ON public.payment_provider_events, public.allocated_refund_journals TO abashyaka_accounting_writer;
GRANT INSERT ON public.allocated_refund_journals TO abashyaka_accounting_writer;
REVOKE EXECUTE ON FUNCTION public.allocated_refund_lines(UUID,UUID), public.valid_allocated_refund_journal(UUID,UUID),
    public.post_system_allocated_refund(UUID,UUID) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.allocated_refund_lines(UUID,UUID), public.valid_allocated_refund_journal(UUID,UUID)
    TO abashyaka_accounting_writer;
ALTER FUNCTION public.post_system_allocated_refund(UUID,UUID) OWNER TO abashyaka_accounting_writer;

-- Runtime release requires integrated credit-note, statutory and role acceptance.
COMMIT;
