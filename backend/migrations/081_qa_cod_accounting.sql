BEGIN;

-- Unprovisioned by default. Only the pinned QA commission policy can opt in.
CREATE TABLE public.qa_cod_accounting_policies (
    commercial_policy_id UUID PRIMARY KEY REFERENCES public.commercial_policies(id),
    approval_reference TEXT NOT NULL CHECK (length(btrim(approval_reference))>=10)
);
CREATE TRIGGER qa_cod_accounting_policy_immutable BEFORE UPDATE OR DELETE ON public.qa_cod_accounting_policies
    FOR EACH ROW EXECUTE FUNCTION public.prevent_payment_refund_audit_mutation();
GRANT SELECT ON public.qa_cod_accounting_policies TO abashyaka_accounting_writer, abashyaka_api;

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
            IF NEW.system_actor IS NOT NULL AND NEW.source_type='merchant_component_refund' THEN
                IF current_user <> 'abashyaka_accounting_writer' OR NEW.currency <> 'INR'
                   OR NEW.source_event <> 'verified_component_refund' OR NEW.reverses_journal_id IS NOT NULL
                   OR NEW.idempotency_key <> 'merchant-component-refund:'||NEW.source_id
                   OR NOT COALESCE(posting_enabled AND sandbox_payment,false) THEN
                    RAISE EXCEPTION 'invalid component refund posting authority';
                END IF;
            ELSIF NEW.system_actor IS NOT NULL AND NEW.source_type='merchant_full_refund_reversal' THEN
                IF current_user <> 'abashyaka_accounting_writer' OR NEW.currency <> 'INR'
                   OR NEW.source_event <> 'verified_full_unallocated_refund'
                   OR NEW.idempotency_key <> 'merchant-full-refund:'||NEW.source_id
                   OR NEW.reverses_journal_id IS NULL OR NOT COALESCE(posting_enabled AND sandbox_payment,false) THEN
                    RAISE EXCEPTION 'invalid full merchant refund authority';
                END IF;
            ELSIF NEW.system_actor IS NOT NULL AND NEW.source_type='merchant_payable_accrual' THEN
                IF current_user <> 'abashyaka_accounting_writer' OR NEW.currency <> 'INR'
                   OR NEW.source_event <> 'delivered_payment_verified' OR NEW.reverses_journal_id IS NOT NULL
                   OR NEW.idempotency_key <> 'merchant-payable:'||NEW.source_id
                   OR NOT COALESCE(posting_enabled,false)
                   OR NOT EXISTS (SELECT 1 FROM public.financial_feature_config f WHERE f.singleton
                       AND f.sandbox_merchant_settlement_enabled
                       AND NOT (f.payout_enabled OR f.statutory_tax_enabled OR f.statutory_billing_enabled))
                   OR NOT EXISTS (SELECT 1 FROM public.qa_fulfillment_accounting_events e
                       JOIN public.customer_orders o ON o.id=e.order_id
                       WHERE e.order_id=NEW.source_id::uuid AND e.processing_state='pending'
                         AND ((o.payment_method='upi' AND sandbox_payment)
                           OR (o.payment_method='cash_on_delivery' AND sandbox_cod AND EXISTS (
                               SELECT 1 FROM public.qa_verified_cod_receipt(o.id,e.fulfillment_event_id))))) THEN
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

CREATE OR REPLACE FUNCTION public.process_qa_merchant_accounting()
RETURNS text LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
    work public.qa_fulfillment_accounting_events%ROWTYPE;
    terms RECORD;
    evidence_id UUID;
    evidence_type TEXT;
    payment_source TEXT;
    journal UUID;
    commission BIGINT;
    commission_gst BIGINT;
    tcs BIGINT;
    tds BIGINT;
    payable BIGINT;
    product_gst BIGINT;
    refund_parts BIGINT[];
    refunded_supply BIGINT;
    failure TEXT;
BEGIN
    IF NOT EXISTS (SELECT 1 FROM public.financial_feature_config f WHERE f.singleton AND f.financial_posting_enabled
        AND (f.sandbox_payment_enabled OR f.sandbox_cod_enabled) AND f.sandbox_merchant_settlement_enabled
        AND NOT (f.upi_enabled OR f.cod_enabled OR f.merchant_settlement_enabled OR f.payout_enabled
                 OR f.real_money_enabled OR f.statutory_tax_enabled OR f.statutory_billing_enabled)) THEN
        RETURN 'disabled';
    END IF;
    -- Refund confirmation takes the order lock before it can update the event.
    -- Claim in the same order and skip orders with an in-flight transaction.
    SELECT e.* INTO work FROM public.qa_fulfillment_accounting_events e
    JOIN public.customer_orders o ON o.id=e.order_id
    WHERE e.processing_state='pending' AND e.next_attempt_at<=clock_timestamp()
      AND EXISTS (SELECT 1 FROM public.financial_feature_config f WHERE f.singleton AND ((o.payment_method='upi' AND f.sandbox_payment_enabled) OR
                (o.payment_method='cash_on_delivery' AND f.sandbox_cod_enabled)))
      AND (o.payment_method<>'cash_on_delivery' OR EXISTS (
          SELECT 1 FROM public.order_tax_snapshots s
          JOIN public.checkout_commercial_terms c ON c.checkout_tax_snapshot_id=s.quote_snapshot_id
          JOIN public.qa_cod_accounting_policies p ON p.commercial_policy_id=c.commercial_commission_policy_id
          WHERE s.order_id=o.id))
    ORDER BY e.next_attempt_at,e.order_id LIMIT 1 FOR UPDATE OF o SKIP LOCKED;
    IF NOT FOUND THEN RETURN 'idle'; END IF;

    SELECT e.* INTO work FROM public.qa_fulfillment_accounting_events e
    WHERE e.order_id=work.order_id AND e.processing_state='pending'
      AND e.next_attempt_at<=clock_timestamp()
    FOR UPDATE;
    IF NOT FOUND THEN RETURN 'idle'; END IF;

    BEGIN
        SELECT o.business_id,o.payment_method,s.id AS snapshot_id,s.grand_total_minor,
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
          AND o.order_source IN ('merchant','merchant_catalog') AND o.payment_method IN ('upi','cash_on_delivery')
          AND c.commission_policy_id IS NOT NULL AND c.commercial_commission_policy_id IS NOT NULL
          AND EXISTS (SELECT 1 FROM public.delivery_verification_codes v WHERE v.job_id=j.id
              AND v.purpose='delivery' AND v.consumed_at IS NOT NULL)
          AND EXISTS (SELECT 1 FROM public.delivery_assignments a WHERE a.job_id=j.id
              AND a.rider_user_id=e.actor_user_id AND a.state='released');

        IF NOT FOUND THEN
            failure := 'unsupported_order_or_missing_pinned_terms';
        ELSIF EXISTS (SELECT 1 FROM public.merchant_payable_snapshots p WHERE p.order_id=work.order_id) THEN
            failure := 'existing_merchant_recognition';
        ELSIF EXISTS (
            SELECT 1 FROM public.payment_refunds r WHERE r.order_id=work.order_id AND r.status<>'rejected'
              AND (r.status<>'succeeded' OR NOT EXISTS (
                  SELECT 1 FROM public.payment_provider_events e
                  WHERE e.refund_id=r.id AND e.event_type='refund.succeeded' AND e.processing_state='processed'
                    AND e.financial_journal_id=r.financial_journal_id AND e.amount_minor=r.amount_minor AND e.currency=r.currency
              ))
        ) THEN
            failure := 'refund_requires_review';
        ELSE
            IF EXISTS (SELECT 1 FROM public.payment_refunds r WHERE r.order_id=work.order_id AND r.status='succeeded') THEN
                refund_parts := public.qa_pre_recognition_refund_components(work.order_id,NULL);
                IF refund_parts IS NULL THEN
                    failure := 'refund_requires_review';
                ELSE
                    refunded_supply := refund_parts[1]+refund_parts[2]+refund_parts[3]+refund_parts[4];
                    IF refunded_supply>=terms.supply OR
                        (SELECT sum(x) FROM unnest(refund_parts) x) <>
                            (SELECT sum(r.amount_minor) FROM public.payment_refunds r WHERE r.order_id=work.order_id AND r.status='succeeded')
                        OR refunded_supply <> (SELECT COALESCE(sum(d.grand_total_minor),0) FROM public.billing_documents d
                             WHERE d.order_id=work.order_id AND d.document_type='credit_note' AND d.status='issued')
                        OR refund_parts[4] <> (SELECT COALESCE(sum(t.total_tcs_minor),0) FROM public.gst_tcs_entries t
                             WHERE t.order_id=work.order_id AND t.entry_type='refund_reversal') THEN
                        failure := 'refund_requires_review';
                    END IF;
                END IF;
            END IF;
            IF failure IS NOT NULL THEN
                UPDATE public.qa_fulfillment_accounting_events
                SET processing_state='failed',attempts=attempts+1,last_failure_code=failure
                WHERE order_id=work.order_id;
                RETURN 'deferred';
            END IF;
            IF terms.payment_method='cash_on_delivery' THEN
                evidence_type := 'verified_cod_collection';
                payment_source := 'synthetic_cod_collection';
                SELECT c.collection_id INTO evidence_id
                FROM public.qa_verified_cod_receipt(work.order_id,work.fulfillment_event_id) c
                WHERE c.amount_minor=terms.grand_total_minor;
            ELSE
                evidence_type := 'verified_payment_capture';
                payment_source := 'sandbox_upi_capture';
                SELECT a.id INTO evidence_id
            FROM public.payment_intents i JOIN public.payment_attempts a ON a.payment_intent_id=i.id
            JOIN public.financial_journals j ON j.source_type='sandbox_payment_capture' AND j.source_id=a.id::text
                AND j.source_event='verified_capture' AND j.status='posted'
            JOIN public.customer_orders o ON o.id=i.order_id AND o.customer_user_id=i.customer_user_id AND o.payment_status='paid'
            WHERE i.order_id=work.order_id AND i.currency='INR' AND i.amount_minor=terms.grand_total_minor
              AND a.status='succeeded' AND a.provider='grepmind_sandbox'
              AND a.currency=i.currency AND a.amount_minor=i.amount_minor
              AND NOT EXISTS (SELECT 1 FROM public.payment_attempts x JOIN public.payment_intents y ON y.id=x.payment_intent_id
                              WHERE y.order_id=i.order_id AND x.status='succeeded' AND x.id<>a.id);
            END IF;
            IF evidence_id IS NULL THEN
                failure := CASE WHEN terms.payment_method='cash_on_delivery' THEN 'verified_cod_collection_pending'
                                ELSE 'verified_capture_pending' END;
            ELSE
                -- Same half-up commission and GST math as the manual version 2 accrual.
                commission := round(terms.supply::numeric * terms.commercial_rate_bps / 10000)::bigint + terms.commercial_flat_minor;
                commission_gst := round(commission::numeric * terms.commission_gst_bps / 10000)::bigint;
                SELECT COALESCE(sum(CASE WHEN entry_type='deduction' THEN total_tcs_minor ELSE -total_tcs_minor END),0) INTO tcs
                FROM public.gst_tcs_entries WHERE order_id=work.order_id AND business_id=terms.business_id AND is_synthetic_qa;
                SELECT COALESCE(sum(tds_amount_minor),0) INTO tds FROM public.income_tax_tds_entries
                WHERE order_id=work.order_id AND business_id=terms.business_id AND is_synthetic_qa
                    AND source_event_type=evidence_type AND source_event_id=evidence_id AND entry_type='deduction';
                SELECT COALESCE(sum(cgst_minor+sgst_minor+igst_minor+cess_minor),0) INTO product_gst
                FROM public.order_line_tax_components WHERE order_snapshot_id=terms.snapshot_id AND liability_owner='merchant';
                IF refund_parts IS NOT NULL THEN
                    terms.supply := terms.supply-refunded_supply;
                    terms.grand_total_minor := terms.grand_total_minor-(SELECT sum(x) FROM unnest(refund_parts) x);
                    commission := commission-refund_parts[2];
                    commission_gst := commission_gst-refund_parts[3];
                    product_gst := product_gst-(SELECT COALESCE(sum(d.total_tax_minor),0) FROM public.billing_documents d
                        WHERE d.order_id=work.order_id AND d.document_type='credit_note' AND d.status='issued');
                END IF;
                payable := terms.supply-commission-commission_gst-tcs-tds;

                IF terms.supply<=0 OR payable<0 OR tcs<0 OR tds<0 OR commission<0 OR commission_gst<0 OR product_gst<0 THEN
                    failure := 'invalid_pinned_payable';
                ELSE
                    INSERT INTO public.financial_journals(currency,source_type,source_id,source_event,idempotency_key,
                        request_fingerprint,description,reason,system_actor)
                    VALUES('INR','merchant_payable_accrual',work.order_id::text,'delivered_payment_verified','merchant-payable:'||work.order_id,
                        sha256(convert_to(concat_ws(':',work.fulfillment_event_id,evidence_id,terms.commercial_commission_policy_id,
                            terms.supply,commission,commission_gst,tcs,tds,payable),'UTF8')),
                        'Recognize synthetic merchant payable','Verified fulfillment and synthetic customer receipt','qa_accounting')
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
                        work.fulfillment_event_id::text,'delivered_payment_verified',payment_source,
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

CREATE OR REPLACE FUNCTION public.system_receipt_allocation_lines(target_order UUID)
RETURNS TABLE(account_id UUID, side TEXT, amount_minor BIGINT)
LANGUAGE sql STABLE SET search_path = pg_catalog, pg_temp AS $$
    WITH eligible AS (
        SELECT p.customer_gross_minor AS grand_total_minor,p.partner_gross_minor,
               s.delivery_fee_minor-COALESCE(net.parts[5],0) AS delivery_fee_minor,
               s.platform_fee_minor-COALESCE(net.parts[6],0) AS platform_fee_minor,s.delivery_tax_minor+s.platform_fee_tax_minor AS fee_tax,
               receipt.account_id AS receipt_account
        FROM public.customer_orders o
        JOIN public.businesses b ON b.id=o.business_id AND b.is_synthetic
        JOIN public.order_tax_snapshots s ON s.order_id=o.id AND s.seller_business_id=b.id AND s.is_synthetic_qa
        JOIN public.merchant_payable_snapshots p ON p.order_id=o.id AND p.business_id=b.id
        JOIN public.financial_journals accrual ON accrual.id=p.financial_journal_id AND accrual.status='posted'
             AND accrual.source_type='merchant_payable_accrual' AND accrual.source_id=o.id::text
        JOIN public.payment_intents i ON i.order_id=o.id AND i.amount_minor=s.grand_total_minor AND i.currency='INR'
        JOIN public.payment_attempts a ON a.payment_intent_id=i.id AND a.provider='grepmind_sandbox'
             AND a.status='succeeded' AND a.amount_minor=i.amount_minor AND a.currency=i.currency
        JOIN public.financial_journals capture ON capture.source_type='sandbox_payment_capture'
             AND capture.source_id=a.id::text AND capture.source_event='verified_capture' AND capture.status='posted'
        JOIN public.financial_postings receipt ON receipt.journal_id=capture.id AND receipt.side='credit'
             AND receipt.amount_minor=s.grand_total_minor
        JOIN public.payment_ledger_account_mappings mapping ON mapping.account_id=receipt.account_id
             AND mapping.purpose='customer_receipts_unapplied'
        LEFT JOIN LATERAL (
            SELECT public.qa_pre_recognition_refund_components(o.id,NULL) AS parts
            WHERE p.customer_gross_minor<s.grand_total_minor AND p.system_actor='qa_accounting'
              AND EXISTS (SELECT 1 FROM public.qa_fulfillment_accounting_events e
                  WHERE e.order_id=o.id AND e.processing_state='merchant_posted' AND e.merchant_journal_id=accrual.id)
              AND EXISTS (SELECT 1 FROM public.checkout_commercial_terms c
                  JOIN public.qa_worker_receipt_allocation_policies policy ON policy.commercial_policy_id=c.commercial_commission_policy_id
                  WHERE c.checkout_tax_snapshot_id=s.quote_snapshot_id)
              AND NOT EXISTS (
                SELECT 1 FROM public.payment_refunds r WHERE r.order_id=o.id AND r.status<>'rejected' AND (
                    r.status<>'succeeded' OR r.payment_attempt_id<>a.id OR NOT EXISTS (
                        SELECT 1 FROM public.financial_journals j
                        JOIN public.financial_postings l ON l.journal_id=j.id AND l.side='debit' AND l.account_id=receipt.account_id
                            AND l.amount_minor=r.amount_minor AND l.currency='INR'
                        JOIN public.payment_provider_events e ON e.refund_id=r.id AND e.financial_journal_id=j.id
                            AND e.event_type='refund.succeeded' AND e.processing_state='processed'
                            AND e.amount_minor=r.amount_minor AND e.currency=r.currency
                        WHERE j.id=r.financial_journal_id AND j.source_type='sandbox_payment_refund'
                            AND j.source_id=r.id::text AND j.status='posted'
                    )
                )
              )
        ) net ON true
        WHERE o.id=target_order AND o.status='delivered' AND o.payment_status='paid' AND o.payment_method='upi'
          AND s.currency='INR' AND p.currency='INR' AND p.partner_gross_minor>0
          AND (
              (p.customer_gross_minor=s.grand_total_minor AND p.partner_gross_minor=s.item_gross_minor
               AND NOT EXISTS (SELECT 1 FROM public.payment_refunds r WHERE r.order_id=o.id AND r.status<>'rejected'))
              OR
              (net.parts IS NOT NULL AND p.customer_gross_minor=s.grand_total_minor-(SELECT sum(x) FROM unnest(net.parts) x)
               AND p.partner_gross_minor=s.item_gross_minor-net.parts[1]-net.parts[2]-net.parts[3]-net.parts[4]
               AND net.parts[5]<=s.delivery_fee_minor AND net.parts[6]<=s.platform_fee_minor
               AND NOT EXISTS (SELECT 1 FROM public.qa_component_refunds x WHERE x.payable_id=p.id))
          )
          AND p.customer_gross_minor=p.partner_gross_minor+s.delivery_fee_minor-COALESCE(net.parts[5],0)
              +s.platform_fee_minor-COALESCE(net.parts[6],0)+s.delivery_tax_minor+s.platform_fee_tax_minor
          AND s.delivery_fee_minor>=0 AND s.platform_fee_minor>=0 AND s.delivery_tax_minor>=0 AND s.platform_fee_tax_minor>=0
          AND s.platform_discount_minor=0 AND s.merchant_discount_minor=0 AND s.rounding_adjustment_minor=0
          AND NOT EXISTS (SELECT 1 FROM public.order_line_tax_components l WHERE l.order_snapshot_id=s.id AND l.is_section_9_5)
          AND NOT EXISTS (SELECT 1 FROM public.merchant_payable_adjustments x WHERE x.payable_id=p.id AND x.status='approved')
          AND NOT EXISTS (SELECT 1 FROM public.merchant_settlement_active_allocations x WHERE x.payable_id=p.id)
          AND EXISTS (
              SELECT 1 FROM public.financial_postings l JOIN public.financial_accounts fa ON fa.id=l.account_id
              WHERE l.journal_id=accrual.id AND l.side='debit' AND fa.account_code='merchant_fulfillment_cost'
                AND l.amount_minor=p.partner_gross_minor
          )
          AND EXISTS (
              SELECT 1 FROM public.financial_feature_config f WHERE f.singleton AND f.financial_posting_enabled
                AND f.sandbox_payment_enabled AND f.sandbox_merchant_settlement_enabled
                AND NOT (f.upi_enabled OR f.cod_enabled OR f.merchant_settlement_enabled OR f.payout_enabled
                         OR f.real_money_enabled OR f.statutory_tax_enabled OR f.statutory_billing_enabled)
          )

        UNION ALL
        SELECT p.customer_gross_minor,p.partner_gross_minor,s.delivery_fee_minor,s.platform_fee_minor,
               s.delivery_tax_minor+s.platform_fee_tax_minor, clearing.id
        FROM public.qa_fulfillment_accounting_events e
        JOIN public.customer_orders o ON o.id=e.order_id AND o.payment_method='cash_on_delivery'
        JOIN public.order_tax_snapshots s ON s.order_id=o.id AND s.seller_business_id=o.business_id
             AND s.customer_user_id=o.customer_user_id AND s.is_synthetic_qa AND s.currency='INR'
        JOIN public.checkout_commercial_terms c ON c.checkout_tax_snapshot_id=s.quote_snapshot_id
        JOIN public.qa_cod_accounting_policies policy ON policy.commercial_policy_id=c.commercial_commission_policy_id
        JOIN public.merchant_payable_snapshots p ON p.order_id=o.id AND p.business_id=o.business_id
             AND p.currency='INR' AND p.payment_source='synthetic_cod_collection'
             AND p.system_actor='qa_accounting' AND p.financial_journal_id=e.merchant_journal_id
        JOIN public.financial_journals accrual ON accrual.id=p.financial_journal_id AND accrual.status='posted'
             AND accrual.source_type='merchant_payable_accrual' AND accrual.source_id=o.id::text
        JOIN LATERAL public.qa_verified_cod_receipt(o.id,e.fulfillment_event_id) receipt
             ON receipt.amount_minor=s.grand_total_minor
        JOIN public.financial_accounts clearing ON clearing.account_code='cod_collection_clearing'
             AND clearing.currency='INR' AND clearing.is_enabled
        WHERE o.id=target_order AND e.processing_state='merchant_posted'
          AND p.customer_gross_minor=receipt.amount_minor AND p.partner_gross_minor=s.item_gross_minor
          AND p.partner_gross_minor>0 AND s.platform_discount_minor=0 AND s.merchant_discount_minor=0
          AND s.rounding_adjustment_minor=0
          AND receipt.amount_minor=p.partner_gross_minor+s.delivery_fee_minor+s.platform_fee_minor
              +s.delivery_tax_minor+s.platform_fee_tax_minor
          AND NOT EXISTS (SELECT 1 FROM public.order_line_tax_components l WHERE l.order_snapshot_id=s.id AND l.is_section_9_5)
          AND NOT EXISTS (SELECT 1 FROM public.payment_refunds x WHERE x.order_id=o.id AND x.status<>'rejected')
          AND NOT EXISTS (SELECT 1 FROM public.merchant_payable_adjustments x WHERE x.payable_id=p.id AND x.status='approved')
          AND NOT EXISTS (SELECT 1 FROM public.merchant_settlement_active_allocations x WHERE x.payable_id=p.id)
          AND EXISTS (SELECT 1 FROM public.financial_postings l
              JOIN public.financial_accounts fa ON fa.id=l.account_id
              WHERE l.journal_id=accrual.id AND l.side='debit' AND fa.account_code='merchant_fulfillment_cost'
                AND l.amount_minor=p.partner_gross_minor)
    ), single_receipt AS (
        SELECT * FROM eligible WHERE (SELECT count(*) FROM eligible)=1
    )
    SELECT receipt_account,'debit',grand_total_minor FROM single_receipt
    UNION ALL
    SELECT a.id,'credit',v.amount
    FROM single_receipt e
    CROSS JOIN LATERAL (VALUES ('merchant_fulfillment_cost',e.partner_gross_minor),
        ('delivery_fee_revenue',e.delivery_fee_minor),('platform_fee_revenue',e.platform_fee_minor),
        ('platform_output_gst_liability',e.fee_tax)) v(code,amount)
    JOIN public.financial_accounts a ON a.account_code=v.code AND a.currency='INR' AND a.is_enabled
    WHERE v.amount>0;
$$;

CREATE OR REPLACE FUNCTION public.process_qa_receipt_allocation()
RETURNS TEXT LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE target UUID; journal UUID;
BEGIN
    IF NOT EXISTS (SELECT 1 FROM public.financial_feature_config f WHERE f.singleton AND f.financial_posting_enabled
        AND (f.sandbox_payment_enabled OR f.sandbox_cod_enabled) AND f.sandbox_merchant_settlement_enabled AND f.sandbox_rider_settlement_enabled
        AND NOT (f.upi_enabled OR f.cod_enabled OR f.merchant_settlement_enabled OR f.payout_enabled
                 OR f.real_money_enabled OR f.statutory_tax_enabled OR f.statutory_billing_enabled)) THEN
        RETURN 'idle';
    END IF;
    SELECT o.id INTO target
    FROM public.qa_fulfillment_accounting_events e JOIN public.customer_orders o ON o.id=e.order_id
    JOIN public.businesses b ON b.id=o.business_id AND b.is_synthetic
    JOIN public.order_tax_snapshots s ON s.order_id=o.id AND s.is_synthetic_qa AND s.customer_user_id=o.customer_user_id
    JOIN public.checkout_commercial_terms c ON c.checkout_tax_snapshot_id=s.quote_snapshot_id
    LEFT JOIN public.qa_worker_receipt_allocation_policies p ON p.commercial_policy_id=c.commercial_commission_policy_id
    LEFT JOIN public.qa_cod_accounting_policies cod ON cod.commercial_policy_id=c.commercial_commission_policy_id
    JOIN public.delivery_execution_events v ON v.id=e.fulfillment_event_id AND v.event_type='customer_otp_verified'
        AND v.actor_type='rider' AND v.from_state='en_route' AND v.to_state='delivered'
    JOIN public.delivery_jobs j ON j.id=v.job_id AND j.order_id=o.id AND j.business_id=b.id AND j.execution_state='delivered'
    WHERE ((o.payment_method='upi' AND p.commercial_policy_id IS NOT NULL)
        OR (o.payment_method='cash_on_delivery' AND cod.commercial_policy_id IS NOT NULL))
      AND e.processing_state='merchant_posted' AND e.next_attempt_at<=clock_timestamp()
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

COMMIT;
