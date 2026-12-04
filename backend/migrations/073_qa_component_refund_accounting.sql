BEGIN;
CREATE TABLE public.qa_component_refund_policies (
    commercial_policy_id UUID PRIMARY KEY REFERENCES public.commercial_policies(id),
    approval_reference TEXT NOT NULL CHECK (length(btrim(approval_reference))>=10),
    allow_tds_reversal BOOLEAN NOT NULL DEFAULT false
);
CREATE TRIGGER qa_component_refund_policy_immutable BEFORE UPDATE OR DELETE ON public.qa_component_refund_policies
    FOR EACH ROW EXECUTE FUNCTION public.prevent_payment_refund_audit_mutation();

CREATE TABLE public.qa_component_refunds (
    refund_id UUID PRIMARY KEY REFERENCES public.payment_refunds(id),
    event_id UUID NOT NULL UNIQUE REFERENCES public.payment_provider_events(id),
    payable_id UUID NOT NULL REFERENCES public.merchant_payable_snapshots(id),
    capture_journal_id UUID NOT NULL REFERENCES public.financial_journals(id),
    original_journal_id UUID NOT NULL REFERENCES public.financial_journals(id),
    allocation_journal_id UUID REFERENCES public.financial_journals(id),
    journal_id UUID NOT NULL UNIQUE REFERENCES public.financial_journals(id),
    credit_note_id UUID UNIQUE REFERENCES public.billing_documents(id),
    components BIGINT[] NOT NULL CHECK (cardinality(components)=7)
);
CREATE INDEX qa_component_refunds_payable_idx ON public.qa_component_refunds(payable_id);
CREATE TRIGGER qa_component_refund_immutable BEFORE UPDATE OR DELETE ON public.qa_component_refunds
    FOR EACH ROW EXECUTE FUNCTION public.prevent_payment_refund_audit_mutation();
CREATE TRIGGER qa_component_refund_writer BEFORE INSERT ON public.qa_component_refunds
    FOR EACH ROW EXECUTE FUNCTION public.guard_qa_full_merchant_refund_link();

-- Approved synthetic policy: proportionally refund all original components.
-- Unsupported statutory treatments and settlement states remain in reconciliation.
CREATE FUNCTION public.qa_component_refund_plan(refund UUID, evidence UUID)
RETURNS TABLE (payable_id UUID,capture_id UUID,original_id UUID,allocation_id UUID,invoice_id UUID,
               receipt_account UUID,provider_account UUID,settled BOOLEAN,tcs_id UUID,tds_id UUID,parts BIGINT[])
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
WITH eligible AS (
    SELECT p.id AS pid,capture.id AS capture,original.id AS original,allocation.id AS allocation,d.id AS invoice,
           rec.account_id AS receipt,provider.account_id AS provider,r.amount_minor,
           CASE WHEN sb.id IS NULL THEN false ELSE true END AS settled,t.id AS tcs,deducted.id AS tds,
           ARRAY[p.net_payable_minor,p.commission_minor,p.commission_gst_minor,p.gst_tcs_minor,
                 s.delivery_fee_minor,s.platform_fee_minor,p.income_tax_tds_minor] AS buckets
    FROM public.payment_refunds r
    JOIN public.payment_provider_events e ON e.id=evidence AND e.provider=r.provider AND e.provider_reference=r.provider_reference
        AND e.event_type='refund.succeeded' AND e.processing_state='received' AND e.amount_minor=r.amount_minor AND e.currency=r.currency
    JOIN public.payment_attempts a ON a.id=r.payment_attempt_id AND a.payment_intent_id=r.payment_intent_id
        AND a.provider='grepmind_sandbox' AND a.status='succeeded' AND a.currency='INR'
    JOIN public.payment_intents i ON i.id=a.payment_intent_id AND i.order_id=r.order_id
        AND i.customer_user_id=r.customer_user_id AND i.amount_minor=a.amount_minor AND i.currency='INR'
    JOIN public.customer_orders o ON o.id=i.order_id AND o.customer_user_id=i.customer_user_id
    JOIN public.businesses b ON b.id=o.business_id AND b.is_synthetic
    JOIN public.merchant_payable_snapshots p ON p.order_id=o.id AND p.business_id=b.id AND p.calculation_version=2
        AND p.customer_gross_minor=a.amount_minor
    JOIN public.financial_journals original ON original.id=p.financial_journal_id AND original.status='posted'
        AND original.source_type='merchant_payable_accrual' AND original.source_id=o.id::text
    JOIN public.financial_journals capture ON capture.source_type='sandbox_payment_capture' AND capture.source_id=a.id::text
        AND capture.source_event='verified_capture' AND capture.status='posted'
    JOIN public.financial_postings rec ON rec.journal_id=capture.id AND rec.side='credit' AND rec.amount_minor=a.amount_minor
    JOIN public.payment_ledger_account_mappings rc ON rc.account_id=rec.account_id AND rc.purpose='customer_receipts_unapplied'
    JOIN public.financial_postings provider ON provider.journal_id=capture.id AND provider.side='debit' AND provider.amount_minor=a.amount_minor
    JOIN public.payment_ledger_account_mappings pc ON pc.account_id=provider.account_id AND pc.purpose='provider_clearing'
    JOIN public.order_tax_snapshots s ON s.order_id=o.id AND s.seller_business_id=b.id AND s.is_synthetic_qa
        AND s.customer_user_id=o.customer_user_id AND s.grand_total_minor=a.amount_minor
    JOIN public.checkout_commercial_terms c ON c.checkout_tax_snapshot_id=s.quote_snapshot_id
    JOIN public.qa_component_refund_policies policy ON policy.commercial_policy_id=c.commercial_commission_policy_id
    JOIN public.billing_documents d ON d.order_id=o.id AND d.seller_business_id=b.id AND d.customer_user_id=o.customer_user_id
        AND d.is_synthetic_qa AND d.issuer_type='merchant' AND d.document_type='tax_invoice'
        AND d.status='issued' AND d.grand_total_minor=p.partner_gross_minor
    LEFT JOIN public.financial_journals allocation ON allocation.source_type='order_receipt_allocation'
        AND allocation.source_id=o.id::text AND allocation.status='posted' AND allocation.system_actor='qa_accounting'
    LEFT JOIN public.merchant_settlement_active_allocations active ON active.payable_id=p.id
    LEFT JOIN public.merchant_settlement_batches sb ON sb.id=active.batch_id
    LEFT JOIN public.merchant_settlement_batch_items bi ON bi.batch_id=sb.id AND bi.payable_id=p.id
    LEFT JOIN public.gst_tcs_entries t ON t.order_id=o.id AND t.business_id=b.id AND t.is_synthetic_qa AND t.entry_type='deduction'
    LEFT JOIN public.income_tax_tds_entries deducted ON deducted.order_id=o.id AND deducted.business_id=b.id
        AND deducted.is_synthetic_qa AND deducted.entry_type='deduction'
        AND deducted.source_event_type='verified_payment_capture' AND deducted.source_event_id=a.id
    WHERE r.id=refund AND r.status IN ('processing','failed','reconciliation_required') AND r.approved_by IS NOT NULL
      AND r.currency='INR' AND o.payment_method='upi'
      AND s.delivery_tax_minor=0 AND s.platform_fee_tax_minor=0 AND s.merchant_discount_minor=0
      AND s.platform_discount_minor=0 AND s.rounding_adjustment_minor=0
      AND a.amount_minor=p.partner_gross_minor+s.delivery_fee_minor+s.platform_fee_minor
      AND COALESCE(t.total_tcs_minor,0)=p.gst_tcs_minor
      AND COALESCE(deducted.tds_amount_minor,0)=p.income_tax_tds_minor
      AND (deducted.id IS NULL OR (policy.allow_tds_reversal AND deducted.period_month=to_char(now() AT TIME ZONE 'Asia/Kolkata','YYYY-MM')))
      AND NOT EXISTS (
          SELECT 1 FROM (VALUES ('merchant_fulfillment_cost','debit',p.partner_gross_minor),
              ('merchant_payable_liability','credit',p.net_payable_minor),('platform_commission_revenue','credit',p.commission_minor),
              ('platform_output_gst_liability','credit',p.commission_gst_minor),('gst_tcs_payable_liability','credit',p.gst_tcs_minor),
              ('income_tax_tds_payable_liability','credit',p.income_tax_tds_minor))
          v(code,side,amount)
          WHERE v.amount<>COALESCE((SELECT sum(l.amount_minor) FROM public.financial_postings l
              JOIN public.financial_accounts fa ON fa.id=l.account_id
              WHERE l.journal_id=original.id AND l.side=v.side AND fa.account_code=v.code),0)
      )
      AND (allocation.id IS NULL OR NOT EXISTS (
          SELECT 1 FROM (VALUES ('merchant_fulfillment_cost',p.partner_gross_minor),
              ('delivery_fee_revenue',s.delivery_fee_minor),('platform_fee_revenue',s.platform_fee_minor)) v(code,amount)
          WHERE v.amount<>COALESCE((SELECT sum(l.amount_minor) FROM public.financial_postings l
              JOIN public.financial_accounts fa ON fa.id=l.account_id
              WHERE l.journal_id=allocation.id AND l.side='credit' AND fa.account_code=v.code),0)
      ))
      AND NOT EXISTS (SELECT 1 FROM public.income_tax_tds_entries x WHERE x.order_id=o.id
          AND x.id IS DISTINCT FROM deducted.id AND (x.entry_type<>'reversal' OR x.reverses_entry_id IS DISTINCT FROM deducted.id))
      AND (sb.id IS NULL OR (sb.status='reconciled' AND bi.amount_minor=p.net_payable_minor AND allocation.id IS NOT NULL
          AND EXISTS (SELECT 1 FROM public.financial_journals j WHERE j.id=sb.financial_journal_id AND j.status='posted'
              AND j.source_type='merchant_settlement_simulation' AND j.source_id=sb.id::text)))
      AND NOT EXISTS (SELECT 1 FROM public.merchant_payable_adjustments x WHERE x.payable_id=p.id AND x.status='approved')
      AND NOT EXISTS (SELECT 1 FROM public.payment_refunds x WHERE x.order_id=o.id AND x.status='succeeded'
          AND NOT EXISTS (SELECT 1 FROM public.qa_component_refunds done WHERE done.refund_id=x.id))
      AND NOT EXISTS (SELECT 1 FROM public.billing_documents x WHERE x.order_id=o.id AND x.id<>d.id AND x.status='issued'
          AND (x.document_type<>'credit_note' OR (x.idempotency_key<>'refund:'||r.id||':merchant'
              AND NOT EXISTS (SELECT 1 FROM public.qa_component_refunds done WHERE done.credit_note_id=x.id))))
      AND EXISTS (SELECT 1 FROM public.financial_feature_config f WHERE f.singleton AND f.financial_posting_enabled
          AND f.sandbox_payment_enabled AND NOT (f.upi_enabled OR f.cod_enabled OR f.merchant_settlement_enabled
              OR f.payout_enabled OR f.real_money_enabled OR f.statutory_tax_enabled OR f.statutory_billing_enabled))
), candidate AS (
    SELECT * FROM eligible WHERE (SELECT count(*) FROM eligible)=1
), remaining AS (
    SELECT e.pid,i,e.buckets[i]-COALESCE((SELECT sum(x.components[i]) FROM public.qa_component_refunds x WHERE x.payable_id=e.pid),0) AS amount
    FROM candidate e CROSS JOIN generate_series(1,7) i
), bounds AS (
    SELECT i,amount,sum(amount) OVER (ORDER BY i) AS upper_bound,sum(amount) OVER () AS total
    FROM remaining
), plan AS (
    SELECT array_agg((floor(b.upper_bound*e.amount_minor/b.total)
        -floor((b.upper_bound-b.amount)*e.amount_minor/b.total))::bigint ORDER BY b.i) AS parts
    FROM bounds b CROSS JOIN candidate e
    WHERE b.total>=e.amount_minor AND NOT EXISTS (SELECT 1 FROM remaining WHERE amount<0)
)
SELECT e.pid,e.capture,e.original,e.allocation,e.invoice,e.receipt,e.provider,e.settled,e.tcs,e.tds,p.parts
FROM candidate e CROSS JOIN plan p WHERE p.parts IS NOT NULL;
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

CREATE FUNCTION public.post_qa_component_refund(refund UUID,evidence UUID)
RETURNS UUID LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE target_order UUID; plan RECORD; note UUID; journal UUID; gross BIGINT; supply BIGINT;
        prior BIGINT; prior_supply BIGINT; t RECORD; withholding RECORD;
BEGIN
    SELECT order_id,amount_minor INTO STRICT target_order,gross FROM public.payment_refunds WHERE id=refund;
    PERFORM 1 FROM public.customer_orders WHERE id=target_order FOR UPDATE;
    SELECT journal_id INTO journal FROM public.qa_component_refunds WHERE refund_id=refund AND event_id=evidence;
    IF FOUND THEN RETURN journal; END IF;
    SELECT * INTO STRICT plan FROM public.qa_component_refund_plan(refund,evidence);
    supply := plan.parts[1]+plan.parts[2]+plan.parts[3]+plan.parts[4]+plan.parts[7];
    SELECT COALESCE(sum(x.components[4]),0),
           COALESCE(sum(x.components[1]+x.components[2]+x.components[3]+x.components[4]+x.components[7]),0)
        INTO prior,prior_supply FROM public.qa_component_refunds x WHERE x.payable_id=plan.payable_id;
    IF supply>0 THEN
        SELECT id INTO STRICT note FROM public.billing_documents WHERE original_document_id=plan.invoice_id
            AND idempotency_key='refund:'||refund||':merchant' AND document_type='credit_note'
            AND status='issued' AND is_synthetic_qa AND grand_total_minor=supply;
    END IF;

    INSERT INTO public.financial_journals(currency,source_type,source_id,source_event,idempotency_key,
        request_fingerprint,description,reason,system_actor)
    VALUES('INR','merchant_component_refund',refund::text,'verified_component_refund','merchant-component-refund:'||refund,
        sha256(convert_to('qa_accounting:merchant-component-refund:'||refund,'UTF8')),
        'Reverse synthetic merchant and receipt components','Verified provider success and approved synthetic refund policy','qa_accounting')
    RETURNING id INTO journal;
    INSERT INTO public.financial_postings(journal_id,account_id,currency,side,amount_minor)
    SELECT journal,a.id,'INR',v.side,v.amount
    FROM (VALUES
        (CASE WHEN plan.settled THEN 'merchant_refund_recoverable' ELSE 'merchant_payable_liability' END,'debit',plan.parts[1]),
        ('platform_commission_revenue','debit',plan.parts[2]),('platform_output_gst_liability','debit',plan.parts[3]),
        ('gst_tcs_payable_liability','debit',plan.parts[4]),
        ('income_tax_tds_payable_liability','debit',plan.parts[7]),
        ('delivery_fee_revenue','debit',CASE WHEN plan.allocation_id IS NOT NULL THEN plan.parts[5] ELSE 0 END),
        ('platform_fee_revenue','debit',CASE WHEN plan.allocation_id IS NOT NULL THEN plan.parts[6] ELSE 0 END),
        ('merchant_fulfillment_cost','credit',CASE WHEN plan.allocation_id IS NULL THEN supply ELSE 0 END)
    ) v(code,side,amount) JOIN public.financial_accounts a ON a.account_code=v.code AND a.currency='INR' AND a.is_enabled
    WHERE v.amount>0;
    INSERT INTO public.financial_postings(journal_id,account_id,currency,side,amount_minor)
    SELECT journal,plan.provider_account,'INR','credit',gross
    UNION ALL SELECT journal,plan.receipt_account,'INR','debit',gross WHERE plan.allocation_id IS NULL;
    IF NOT EXISTS (SELECT 1 FROM public.financial_postings p WHERE p.journal_id=journal
        HAVING sum(p.amount_minor) FILTER (WHERE p.side='debit')=gross+CASE WHEN plan.allocation_id IS NULL THEN supply ELSE 0 END
           AND sum(p.amount_minor) FILTER (WHERE p.side='credit')=gross+CASE WHEN plan.allocation_id IS NULL THEN supply ELSE 0 END) THEN
        RAISE EXCEPTION 'component refund ledger configuration cannot support the expected reversal';
    END IF;
    UPDATE public.financial_journals SET status='posted',posted_at=now() WHERE id=journal;

    IF plan.tcs_id IS NOT NULL THEN
        SELECT * INTO STRICT t FROM public.gst_tcs_entries WHERE id=plan.tcs_id;
        INSERT INTO public.gst_tcs_entries(rule_id,business_id,order_id,period_month,entry_type,taxable_base_minor,tcs_rate_bps,
            cgst_tcs_minor,sgst_tcs_minor,igst_tcs_minor,total_tcs_minor,is_synthetic_qa)
        SELECT t.rule_id,t.business_id,t.order_id,to_char(now() AT TIME ZONE 'Asia/Kolkata','YYYY-MM'),'refund_reversal',
            floor(t.taxable_base_minor::numeric*(prior_supply+supply)/p.partner_gross_minor)::bigint
                -floor(t.taxable_base_minor::numeric*prior_supply/p.partner_gross_minor)::bigint,t.tcs_rate_bps,
            CASE WHEN t.total_tcs_minor=0 THEN 0 ELSE
                floor(t.cgst_tcs_minor::numeric*(prior+plan.parts[4])/t.total_tcs_minor)::bigint
                -floor(t.cgst_tcs_minor::numeric*prior/t.total_tcs_minor)::bigint END,
            CASE WHEN t.igst_tcs_minor>0 THEN 0 WHEN t.total_tcs_minor=0 THEN 0 ELSE
                plan.parts[4]-(floor(t.cgst_tcs_minor::numeric*(prior+plan.parts[4])/t.total_tcs_minor)::bigint
                -floor(t.cgst_tcs_minor::numeric*prior/t.total_tcs_minor)::bigint) END,
            CASE WHEN t.igst_tcs_minor>0 THEN plan.parts[4] ELSE 0 END,plan.parts[4],true
        FROM public.merchant_payable_snapshots p WHERE p.id=plan.payable_id;
    END IF;
    IF plan.tds_id IS NOT NULL THEN
        SELECT * INTO STRICT withholding FROM public.income_tax_tds_entries WHERE id=plan.tds_id;
        PERFORM pg_advisory_xact_lock(hashtext(COALESCE(NULLIF(withholding.pan,''),'BIZ:'||withholding.business_id::text)
            ||'|'||withholding.financial_year));
        INSERT INTO public.income_tax_tds_entries(rule_id,business_id,pan,financial_year,period_month,entry_type,
            gross_base_minor,tds_rate_bps,tds_amount_minor,is_synthetic_qa,order_id,source_event_type,source_event_id,reverses_entry_id)
        SELECT withholding.rule_id,withholding.business_id,withholding.pan,withholding.financial_year,withholding.period_month,'reversal',
            floor(withholding.gross_base_minor::numeric*(prior_supply+supply)/p.partner_gross_minor)::bigint
                -floor(withholding.gross_base_minor::numeric*prior_supply/p.partner_gross_minor)::bigint,
            withholding.tds_rate_bps,plan.parts[7],true,target_order,'verified_component_refund',refund,plan.tds_id
        FROM public.merchant_payable_snapshots p WHERE p.id=plan.payable_id;
    END IF;
    INSERT INTO public.qa_component_refunds(refund_id,event_id,payable_id,capture_journal_id,original_journal_id,
        allocation_journal_id,journal_id,credit_note_id,components)
    VALUES(refund,evidence,plan.payable_id,plan.capture_id,plan.original_id,plan.allocation_id,journal,note,plan.parts);
    IF plan.allocation_id IS NULL THEN
        UPDATE public.qa_fulfillment_accounting_events SET processing_state='failed',last_failure_code='refund_before_allocation'
        WHERE order_id=target_order AND processing_state IN ('pending','merchant_posted');
    END IF;
    RETURN journal;
END;
$$;

-- A caller cannot commit a component journal as a standalone operation.
CREATE FUNCTION public.require_qa_component_refund_completion()
RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM public.payment_refunds r JOIN public.payment_provider_events e ON e.id=NEW.event_id AND e.refund_id=r.id
        WHERE r.id=NEW.refund_id AND r.status='succeeded' AND e.processing_state='processed'
          AND r.financial_journal_id=NEW.journal_id AND e.financial_journal_id=NEW.journal_id
    ) THEN RAISE EXCEPTION 'component refund requires committed provider accounting'; END IF;
    RETURN NULL;
END;
$$;
CREATE CONSTRAINT TRIGGER qa_component_refund_completion AFTER INSERT ON public.qa_component_refunds
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION public.require_qa_component_refund_completion();

-- Do not use the immutable original payable's gross figure for a new settlement
-- after a component debit. A net-balance settlement operation is a separate step.
CREATE FUNCTION public.guard_component_refund_payable()
RETURNS trigger LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$
BEGIN
    IF EXISTS (SELECT 1 FROM public.qa_component_refunds r WHERE r.payable_id=NEW.payable_id) THEN
        RAISE EXCEPTION 'refunded payable requires net-balance settlement review'
          USING ERRCODE='23514',CONSTRAINT='merchant_verified_refund_accounting_required';
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER merchant_batch_item_z_component_refund_guard BEFORE INSERT ON public.merchant_settlement_batch_items
    FOR EACH ROW EXECUTE FUNCTION public.guard_component_refund_payable();

GRANT SELECT ON public.qa_component_refund_policies, public.qa_component_refunds,
    public.merchant_settlement_batches, public.merchant_settlement_batch_items TO abashyaka_accounting_writer;
GRANT INSERT ON public.qa_component_refunds, public.income_tax_tds_entries TO abashyaka_accounting_writer;
GRANT SELECT ON public.qa_component_refunds TO abashyaka_api;
REVOKE EXECUTE ON FUNCTION public.qa_component_refund_plan(UUID,UUID),public.post_qa_component_refund(UUID,UUID),
    public.require_qa_component_refund_completion() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.qa_component_refund_plan(UUID,UUID),public.post_qa_component_refund(UUID,UUID) TO abashyaka_api;
ALTER FUNCTION public.qa_component_refund_plan(UUID,UUID) OWNER TO abashyaka_accounting_writer;
ALTER FUNCTION public.post_qa_component_refund(UUID,UUID) OWNER TO abashyaka_accounting_writer;
ALTER FUNCTION public.require_qa_component_refund_completion() OWNER TO abashyaka_accounting_writer;
COMMIT;
