BEGIN;

ALTER TABLE public.qa_fulfillment_accounting_events
    DROP CONSTRAINT qa_fulfillment_accounting_events_processing_state_check,
    ADD CONSTRAINT qa_fulfillment_accounting_state_check CHECK (processing_state IN ('pending','failed','merchant_posted','posted')),
    ADD CONSTRAINT qa_fulfillment_merchant_step_check CHECK (
        processing_state <> 'merchant_posted' OR (merchant_journal_id IS NOT NULL AND allocation_journal_id IS NULL));
CREATE INDEX qa_fulfillment_accounting_ready_idx
    ON public.qa_fulfillment_accounting_events(next_attempt_at,order_id) WHERE processing_state='pending';

ALTER TABLE public.merchant_payable_snapshots ALTER COLUMN created_by DROP NOT NULL;
ALTER TABLE public.merchant_payable_snapshots ADD COLUMN system_actor TEXT;
ALTER TABLE public.merchant_payable_snapshots ADD CONSTRAINT merchant_payable_actor_check CHECK (
    (created_by IS NOT NULL AND system_actor IS NULL)
    OR (created_by IS NULL AND system_actor IS NOT DISTINCT FROM 'qa_accounting' AND calculation_version=2));

CREATE FUNCTION public.guard_system_merchant_payable()
RETURNS trigger LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$
BEGIN
    IF NEW.system_actor IS NOT NULL AND (current_user <> 'abashyaka_accounting_writer'
       OR NOT EXISTS (SELECT 1 FROM public.financial_journals j WHERE j.id=NEW.financial_journal_id
           AND j.status='posted' AND j.system_actor=NEW.system_actor AND j.source_type='merchant_payable_accrual'
           AND j.source_id=NEW.order_id::text)) THEN
        RAISE EXCEPTION 'invalid system merchant payable authority';
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER merchant_payable_system_actor_guard BEFORE INSERT ON public.merchant_payable_snapshots
    FOR EACH ROW EXECUTE FUNCTION public.guard_system_merchant_payable();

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
            IF NEW.system_actor IS NOT NULL AND NEW.source_type='merchant_payable_accrual' THEN
                IF current_user <> 'abashyaka_accounting_writer' OR NEW.currency <> 'INR'
                   OR NEW.source_event <> 'delivered_payment_verified' OR NEW.reverses_journal_id IS NOT NULL
                   OR NEW.idempotency_key <> 'merchant-payable:'||NEW.source_id
                   OR NOT COALESCE(posting_enabled AND sandbox_payment,false)
                   OR NOT EXISTS (SELECT 1 FROM public.financial_feature_config f WHERE f.singleton
                       AND f.sandbox_merchant_settlement_enabled
                       AND NOT (f.payout_enabled OR f.statutory_tax_enabled OR f.statutory_billing_enabled))
                   OR NOT EXISTS (SELECT 1 FROM public.qa_fulfillment_accounting_events e
                       WHERE e.order_id=NEW.source_id::uuid AND e.processing_state='pending') THEN
                    RAISE EXCEPTION 'invalid automatic merchant accrual authority';
                END IF;
            ELSIF NEW.system_actor IS NOT NULL AND NEW.source_type='allocated_receipt_refund' THEN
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

-- Incomplete automatic accounting is intentionally ineligible for settlement
-- and new refunds until allocation and its matching reversal are integrated.
CREATE FUNCTION public.require_complete_automatic_accounting()
RETURNS trigger LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$
DECLARE target_order UUID;
BEGIN
    IF TG_TABLE_NAME='payment_refunds' THEN
        target_order := NEW.order_id;
        PERFORM 1 FROM public.customer_orders WHERE id=target_order FOR UPDATE;
    ELSE
        SELECT order_id INTO target_order FROM public.merchant_payable_snapshots WHERE id=NEW.payable_id;
    END IF;
    IF EXISTS (SELECT 1 FROM public.qa_fulfillment_accounting_events e WHERE e.order_id=target_order
               AND e.processing_state='merchant_posted') THEN
        RAISE EXCEPTION 'automatic order accounting is incomplete';
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER merchant_settlement_requires_complete_accounting BEFORE INSERT ON public.merchant_settlement_batch_items
    FOR EACH ROW EXECUTE FUNCTION public.require_complete_automatic_accounting();
CREATE TRIGGER payment_refund_requires_complete_accounting BEFORE INSERT ON public.payment_refunds
    FOR EACH ROW EXECUTE FUNCTION public.require_complete_automatic_accounting();

CREATE FUNCTION public.process_qa_merchant_accounting()
RETURNS text LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
    work public.qa_fulfillment_accounting_events%ROWTYPE;
    terms RECORD;
    attempt_id UUID;
    journal UUID;
    commission BIGINT;
    commission_gst BIGINT;
    tcs BIGINT;
    tds BIGINT;
    payable BIGINT;
    product_gst BIGINT;
    failure TEXT;
BEGIN
    IF NOT EXISTS (SELECT 1 FROM public.financial_feature_config f WHERE f.singleton AND f.financial_posting_enabled
        AND f.sandbox_payment_enabled AND f.sandbox_merchant_settlement_enabled
        AND NOT (f.upi_enabled OR f.cod_enabled OR f.merchant_settlement_enabled OR f.payout_enabled
                 OR f.real_money_enabled OR f.statutory_tax_enabled OR f.statutory_billing_enabled)) THEN
        RETURN 'disabled';
    END IF;
    -- Refund confirmation takes the order lock before it can update the event.
    -- Claim in the same order and skip orders with an in-flight transaction.
    SELECT e.* INTO work FROM public.qa_fulfillment_accounting_events e
    JOIN public.customer_orders o ON o.id=e.order_id
    WHERE e.processing_state='pending' AND e.next_attempt_at<=clock_timestamp()
    ORDER BY e.next_attempt_at,e.order_id LIMIT 1 FOR UPDATE OF o SKIP LOCKED;
    IF NOT FOUND THEN RETURN 'idle'; END IF;

    SELECT e.* INTO work FROM public.qa_fulfillment_accounting_events e
    WHERE e.order_id=work.order_id AND e.processing_state='pending'
      AND e.next_attempt_at<=clock_timestamp()
    FOR UPDATE;
    IF NOT FOUND THEN RETURN 'idle'; END IF;

    BEGIN
        SELECT o.business_id,s.id AS snapshot_id,s.grand_total_minor,
               s.item_gross_minor-s.merchant_discount_minor AS supply,
               s.merchant_discount_minor,s.platform_discount_minor,
               c.commission_policy_id,c.commission_policy_version,c.commercial_commission_policy_id,
               c.commercial_rate_bps,c.commercial_flat_minor,c.commission_gst_bps
        INTO terms
        FROM public.customer_orders o JOIN public.businesses b ON b.id=o.business_id AND b.is_synthetic
        JOIN public.order_tax_snapshots s ON s.order_id=o.id AND s.seller_business_id=b.id
             AND s.customer_user_id=o.customer_user_id AND s.is_synthetic_qa AND s.currency='INR'
        JOIN public.checkout_tax_snapshots q ON q.id=s.quote_snapshot_id AND q.seller_business_id=b.id
             AND q.customer_user_id=o.customer_user_id AND q.is_synthetic_qa AND q.currency='INR'
        JOIN public.checkout_commercial_terms c ON c.checkout_tax_snapshot_id=q.id
        JOIN public.delivery_execution_events e ON e.id=work.fulfillment_event_id AND e.event_type='customer_otp_verified'
             AND e.actor_type='rider' AND e.from_state='en_route' AND e.to_state='delivered'
        JOIN public.delivery_jobs j ON j.id=e.job_id AND j.order_id=o.id AND j.business_id=b.id AND j.execution_state='delivered'
        WHERE o.id=work.order_id AND o.status='delivered' AND o.currency='INR'
          AND o.order_source IN ('merchant','merchant_catalog') AND o.payment_method='upi'
          AND c.commission_policy_id IS NOT NULL AND c.commercial_commission_policy_id IS NOT NULL
          AND EXISTS (SELECT 1 FROM public.delivery_verification_codes v WHERE v.job_id=j.id
              AND v.purpose='delivery' AND v.consumed_at IS NOT NULL)
          AND EXISTS (SELECT 1 FROM public.delivery_assignments a WHERE a.job_id=j.id
              AND a.rider_user_id=e.actor_user_id AND a.state='released');

        IF NOT FOUND THEN
            failure := 'unsupported_order_or_missing_pinned_terms';
        ELSIF EXISTS (SELECT 1 FROM public.merchant_payable_snapshots p WHERE p.order_id=work.order_id) THEN
            failure := 'existing_merchant_recognition';
        ELSIF EXISTS (SELECT 1 FROM public.payment_refunds r WHERE r.order_id=work.order_id AND r.status<>'rejected') THEN
            failure := 'refund_requires_review';
        ELSE
            SELECT a.id INTO attempt_id
            FROM public.payment_intents i JOIN public.payment_attempts a ON a.payment_intent_id=i.id
            JOIN public.financial_journals j ON j.source_type='sandbox_payment_capture' AND j.source_id=a.id::text
                AND j.source_event='verified_capture' AND j.status='posted'
            JOIN public.customer_orders o ON o.id=i.order_id AND o.customer_user_id=i.customer_user_id AND o.payment_status='paid'
            WHERE i.order_id=work.order_id AND i.currency='INR' AND i.amount_minor=terms.grand_total_minor
              AND a.status='succeeded' AND a.provider='grepmind_sandbox'
              AND a.currency=i.currency AND a.amount_minor=i.amount_minor
              AND NOT EXISTS (SELECT 1 FROM public.payment_attempts x JOIN public.payment_intents y ON y.id=x.payment_intent_id
                              WHERE y.order_id=i.order_id AND x.status='succeeded' AND x.id<>a.id);
            IF NOT FOUND THEN
                failure := 'verified_capture_pending';
            ELSE
                -- Same half-up commission and GST math as the manual version 2 accrual.
                commission := round(terms.supply::numeric * terms.commercial_rate_bps / 10000)::bigint + terms.commercial_flat_minor;
                commission_gst := round(commission::numeric * terms.commission_gst_bps / 10000)::bigint;
                SELECT COALESCE(sum(CASE WHEN entry_type='deduction' THEN total_tcs_minor ELSE -total_tcs_minor END),0) INTO tcs
                FROM public.gst_tcs_entries WHERE order_id=work.order_id AND business_id=terms.business_id AND is_synthetic_qa;
                SELECT COALESCE(sum(tds_amount_minor),0) INTO tds FROM public.income_tax_tds_entries
                WHERE order_id=work.order_id AND business_id=terms.business_id AND is_synthetic_qa
                    AND source_event_type='verified_payment_capture' AND source_event_id=attempt_id AND entry_type='deduction';
                SELECT COALESCE(sum(cgst_minor+sgst_minor+igst_minor+cess_minor),0) INTO product_gst
                FROM public.order_line_tax_components WHERE order_snapshot_id=terms.snapshot_id AND liability_owner='merchant';
                payable := terms.supply-commission-commission_gst-tcs-tds;

                IF terms.supply<=0 OR payable<0 OR tcs<0 OR tds<0 THEN
                    failure := 'invalid_pinned_payable';
                ELSE
                    INSERT INTO public.financial_journals(currency,source_type,source_id,source_event,idempotency_key,
                        request_fingerprint,description,reason,system_actor)
                    VALUES('INR','merchant_payable_accrual',work.order_id::text,'delivered_payment_verified','merchant-payable:'||work.order_id,
                        sha256(convert_to(concat_ws(':',work.fulfillment_event_id,attempt_id,terms.commercial_commission_policy_id,
                            terms.supply,commission,commission_gst,tcs,tds,payable),'UTF8')),
                        'Recognize synthetic merchant payable','Verified fulfillment and sandbox capture','qa_accounting')
                    RETURNING id INTO journal;
                    INSERT INTO public.financial_postings(journal_id,account_id,currency,side,amount_minor)
                    SELECT journal,a.id,'INR',v.side,v.amount
                    FROM (VALUES ('merchant_fulfillment_cost','debit',terms.supply),
                        ('merchant_payable_liability','credit',payable),('platform_commission_revenue','credit',commission),
                        ('platform_output_gst_liability','credit',commission_gst),('gst_tcs_payable_liability','credit',tcs),
                        ('income_tax_tds_payable_liability','credit',tds)) v(code,side,amount)
                    JOIN public.financial_accounts a ON a.account_code=v.code AND a.currency='INR' AND a.is_enabled
                    WHERE v.amount>0;
                    IF NOT EXISTS (SELECT 1 FROM public.financial_postings p WHERE p.journal_id=journal
                        HAVING sum(p.amount_minor) FILTER (WHERE p.side='debit')=terms.supply
                           AND sum(p.amount_minor) FILTER (WHERE p.side='credit')=terms.supply) THEN
                        RAISE EXCEPTION 'configured merchant ledger accounts do not balance';
                    END IF;
                    UPDATE public.financial_journals SET status='posted',posted_at=now() WHERE id=journal;
                    INSERT INTO public.merchant_payable_snapshots(order_id,business_id,policy_id,policy_version,currency,
                        customer_gross_minor,partner_gross_minor,commission_basis_minor,commission_minor,
                        authorized_deductions_minor,net_payable_minor,calculation_version,source_event_id,source_event,
                        payment_source,snapshot_hash,financial_journal_id,system_actor,product_gst_collected_minor,
                        commission_gst_minor,gst_tcs_minor,income_tax_tds_minor,merchant_discount_minor,platform_discount_minor)
                    SELECT work.order_id,terms.business_id,terms.commission_policy_id,terms.commission_policy_version,'INR',
                        terms.grand_total_minor,terms.supply,terms.supply,commission,commission_gst+tcs+tds,payable,2,
                        work.fulfillment_event_id::text,'delivered_payment_verified','sandbox_upi_capture',
                        j.request_fingerprint,j.id,'qa_accounting',product_gst,commission_gst,tcs,tds,
                        terms.merchant_discount_minor,terms.platform_discount_minor
                    FROM public.financial_journals j WHERE j.id=journal;
                    UPDATE public.qa_fulfillment_accounting_events SET processing_state='merchant_posted',attempts=attempts+1,
                        merchant_journal_id=journal,last_failure_code=NULL WHERE order_id=work.order_id;
                    RETURN 'merchant_posted';
                END IF;
            END IF;
        END IF;
    EXCEPTION WHEN OTHERS THEN
        failure := 'database_'||SQLSTATE;
    END;

    UPDATE public.qa_fulfillment_accounting_events
    SET attempts=attempts+1, last_failure_code=failure,
        processing_state=CASE WHEN attempts<4 AND (failure='verified_capture_pending' OR failure LIKE 'database_%')
                             THEN 'pending' ELSE 'failed' END,
        next_attempt_at=clock_timestamp()+make_interval(secs=>15*(1<<least(attempts,4)))
    WHERE order_id=work.order_id;
    RETURN 'deferred';
END;
$$;

GRANT SELECT ON public.qa_fulfillment_accounting_events, public.checkout_tax_snapshots, public.checkout_commercial_terms,
    public.gst_tcs_entries, public.income_tax_tds_entries TO abashyaka_accounting_writer;
GRANT UPDATE (processing_state,attempts,last_failure_code,next_attempt_at,merchant_journal_id)
    ON public.qa_fulfillment_accounting_events TO abashyaka_accounting_writer;
GRANT INSERT ON public.merchant_payable_snapshots TO abashyaka_accounting_writer;
REVOKE EXECUTE ON FUNCTION public.process_qa_merchant_accounting() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.process_qa_merchant_accounting() TO abashyaka_api;
ALTER FUNCTION public.process_qa_merchant_accounting() OWNER TO abashyaka_accounting_writer;

COMMIT;
