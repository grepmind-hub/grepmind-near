BEGIN;

-- Only explicitly provisioned synthetic full-refund policies are supported.
-- The trusted migration/QA owner provisions approvals; the API cannot edit them.
CREATE TABLE public.qa_full_refund_policies (
    commercial_policy_id UUID PRIMARY KEY REFERENCES public.commercial_policies(id) ON DELETE RESTRICT,
    approval_reference TEXT NOT NULL CHECK (length(btrim(approval_reference)) >= 10)
);
CREATE TRIGGER qa_full_refund_policy_immutable BEFORE UPDATE OR DELETE ON public.qa_full_refund_policies
    FOR EACH ROW EXECUTE FUNCTION public.prevent_payment_refund_audit_mutation();

CREATE TABLE public.qa_full_merchant_refund_links (
    refund_id UUID PRIMARY KEY REFERENCES public.payment_refunds(id) ON DELETE RESTRICT,
    provider_event_id UUID NOT NULL UNIQUE REFERENCES public.payment_provider_events(id) ON DELETE RESTRICT,
    payable_id UUID NOT NULL UNIQUE REFERENCES public.merchant_payable_snapshots(id) ON DELETE RESTRICT,
    original_journal_id UUID NOT NULL UNIQUE REFERENCES public.financial_journals(id) ON DELETE RESTRICT,
    reversal_journal_id UUID NOT NULL UNIQUE REFERENCES public.financial_journals(id) ON DELETE RESTRICT,
    credit_note_id UUID NOT NULL UNIQUE REFERENCES public.billing_documents(id) ON DELETE RESTRICT
);
CREATE TRIGGER qa_full_merchant_refund_link_immutable BEFORE UPDATE OR DELETE ON public.qa_full_merchant_refund_links
    FOR EACH ROW EXECUTE FUNCTION public.prevent_payment_refund_audit_mutation();
CREATE FUNCTION public.guard_qa_full_merchant_refund_link()
RETURNS trigger LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$
BEGIN
    IF current_user <> 'abashyaka_accounting_writer' THEN
        RAISE EXCEPTION 'full merchant refund links require the restricted accounting writer';
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER qa_full_merchant_refund_link_writer BEFORE INSERT ON public.qa_full_merchant_refund_links
    FOR EACH ROW EXECUTE FUNCTION public.guard_qa_full_merchant_refund_link();

CREATE FUNCTION public.require_qa_full_merchant_refund_completion()
RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM public.payment_refunds r
        JOIN public.payment_provider_events e ON e.id=NEW.provider_event_id AND e.refund_id=r.id
        JOIN public.financial_journals j ON j.id=r.financial_journal_id AND j.id=e.financial_journal_id
        WHERE r.id=NEW.refund_id AND r.status='succeeded' AND e.processing_state='processed'
          AND j.status='posted' AND j.source_type='sandbox_payment_refund' AND j.source_id=r.id::text
          AND EXISTS (
            SELECT 1 FROM public.financial_postings p
            JOIN public.payment_ledger_account_mappings m ON m.account_id=p.account_id
            WHERE p.journal_id=j.id AND p.side='credit' AND p.amount_minor=r.amount_minor AND m.purpose='provider_clearing'
          )
    ) THEN
        RAISE EXCEPTION 'merchant refund reversal requires completed provider refund accounting';
    END IF;
    RETURN NULL;
END;
$$;
REVOKE EXECUTE ON FUNCTION public.require_qa_full_merchant_refund_completion() FROM PUBLIC;
ALTER FUNCTION public.require_qa_full_merchant_refund_completion() OWNER TO abashyaka_accounting_writer;
CREATE CONSTRAINT TRIGGER qa_full_merchant_refund_atomic_completion
    AFTER INSERT ON public.qa_full_merchant_refund_links DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION public.require_qa_full_merchant_refund_completion();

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
            IF NEW.system_actor IS NOT NULL AND NEW.source_type='merchant_full_refund_reversal' THEN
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

CREATE FUNCTION public.qa_full_merchant_refund_document(refund UUID, evidence UUID)
RETURNS TABLE (invoice_id UUID, invoice_minor BIGINT)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
    SELECT d.id,d.grand_total_minor
    FROM public.payment_refunds r
    JOIN public.payment_provider_events e ON e.id=evidence AND e.provider=r.provider
        AND e.provider_reference=r.provider_reference AND e.event_type='refund.succeeded'
        AND e.amount_minor=r.amount_minor AND e.currency=r.currency AND e.processing_state='received'
    JOIN public.payment_intents i ON i.id=r.payment_intent_id AND i.order_id=r.order_id AND i.customer_user_id=r.customer_user_id
    JOIN public.payment_attempts a ON a.id=r.payment_attempt_id AND a.payment_intent_id=i.id
        AND a.provider='grepmind_sandbox' AND a.status='succeeded' AND a.currency='INR' AND a.amount_minor=r.amount_minor
    JOIN public.customer_orders o ON o.id=i.order_id AND o.customer_user_id=i.customer_user_id
    JOIN public.businesses b ON b.id=o.business_id AND b.is_synthetic
    JOIN public.financial_journals capture ON capture.source_type='sandbox_payment_capture'
        AND capture.source_id=a.id::text AND capture.source_event='verified_capture' AND capture.status='posted'
    JOIN public.merchant_payable_snapshots p ON p.order_id=o.id AND p.business_id=b.id AND p.calculation_version=2
        AND p.customer_gross_minor=r.amount_minor AND p.income_tax_tds_minor=0
    JOIN public.financial_journals accrual ON accrual.id=p.financial_journal_id AND accrual.status='posted'
        AND accrual.source_type='merchant_payable_accrual' AND accrual.source_id=o.id::text
    JOIN public.order_tax_snapshots s ON s.order_id=o.id AND s.is_synthetic_qa AND s.seller_business_id=b.id
        AND s.grand_total_minor=r.amount_minor AND s.delivery_tax_minor=0 AND s.platform_fee_tax_minor=0
        AND s.merchant_discount_minor=0 AND s.platform_discount_minor=0 AND s.rounding_adjustment_minor=0
    JOIN public.checkout_commercial_terms c ON c.checkout_tax_snapshot_id=s.quote_snapshot_id
    JOIN public.qa_full_refund_policies policy ON policy.commercial_policy_id=c.commercial_commission_policy_id
    JOIN public.billing_documents d ON d.order_id=o.id AND d.seller_business_id=b.id AND d.is_synthetic_qa
        AND d.issuer_type='merchant' AND d.document_type='tax_invoice' AND d.status='issued'
        AND d.grand_total_minor=p.partner_gross_minor AND d.currency='INR'
    WHERE r.id=refund AND r.status IN ('processing','failed','reconciliation_required') AND r.approved_by IS NOT NULL
        AND r.currency='INR' AND o.payment_method='upi'
        AND EXISTS (SELECT 1 FROM public.financial_postings p JOIN public.payment_ledger_account_mappings m ON m.account_id=p.account_id
            WHERE p.journal_id=capture.id AND p.side='credit' AND m.purpose='customer_receipts_unapplied' AND p.amount_minor=r.amount_minor)
        AND EXISTS (SELECT 1 FROM public.financial_postings p JOIN public.payment_ledger_account_mappings m ON m.account_id=p.account_id
            WHERE p.journal_id=capture.id AND p.side='debit' AND m.purpose='provider_clearing' AND p.amount_minor=r.amount_minor)
        AND EXISTS (SELECT 1 FROM public.financial_feature_config f WHERE f.singleton AND f.financial_posting_enabled
            AND f.sandbox_payment_enabled AND NOT (f.upi_enabled OR f.cod_enabled OR f.merchant_settlement_enabled
                OR f.payout_enabled OR f.real_money_enabled OR f.statutory_tax_enabled OR f.statutory_billing_enabled))
        AND NOT EXISTS (SELECT 1 FROM public.financial_journals x WHERE x.source_type='order_receipt_allocation'
            AND x.source_id=o.id::text AND x.status='posted')
        AND NOT EXISTS (SELECT 1 FROM public.merchant_settlement_active_allocations x WHERE x.payable_id=p.id)
        AND NOT EXISTS (SELECT 1 FROM public.merchant_payable_adjustments x WHERE x.payable_id=p.id AND x.status='approved')
        AND NOT EXISTS (SELECT 1 FROM public.payment_refunds x WHERE x.order_id=o.id AND x.id<>r.id AND x.status<>'rejected')
        AND NOT EXISTS (SELECT 1 FROM public.billing_documents x WHERE x.order_id=o.id AND x.id<>d.id AND x.status='issued'
            AND (x.document_type<>'credit_note' OR x.idempotency_key<>'refund:'||r.id||':merchant'))
        AND NOT EXISTS (SELECT 1 FROM public.income_tax_tds_entries x WHERE x.order_id=o.id)
        AND NOT EXISTS (SELECT 1 FROM public.gst_tcs_entries x WHERE x.order_id=o.id AND x.entry_type<>'deduction')
        AND p.gst_tcs_minor=(SELECT COALESCE(sum(x.total_tcs_minor),0) FROM public.gst_tcs_entries x
            WHERE x.order_id=o.id AND x.business_id=b.id AND x.is_synthetic_qa AND x.entry_type='deduction');
$$;

CREATE FUNCTION public.post_qa_full_merchant_refund(refund UUID, evidence UUID)
RETURNS UUID LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE target_order UUID; original_invoice UUID; amount BIGINT; note UUID; original UUID; payable UUID; journal UUID;
BEGIN
    SELECT order_id INTO STRICT target_order FROM public.payment_refunds WHERE id=refund;
    PERFORM 1 FROM public.customer_orders WHERE id=target_order FOR UPDATE;
    SELECT reversal_journal_id INTO journal FROM public.qa_full_merchant_refund_links WHERE refund_id=refund;
    IF FOUND THEN RETURN journal; END IF;
    SELECT invoice_id,invoice_minor INTO STRICT original_invoice,amount FROM public.qa_full_merchant_refund_document(refund,evidence);
    SELECT id INTO STRICT note FROM public.billing_documents WHERE original_document_id=original_invoice
        AND idempotency_key='refund:'||refund||':merchant' AND document_type='credit_note' AND status='issued'
        AND is_synthetic_qa AND grand_total_minor=amount;
    SELECT id,financial_journal_id INTO STRICT payable,original FROM public.merchant_payable_snapshots
    WHERE order_id=target_order AND calculation_version=2;
    INSERT INTO public.financial_journals(currency,source_type,source_id,source_event,idempotency_key,
        request_fingerprint,description,reason,reverses_journal_id,system_actor)
    VALUES('INR','merchant_full_refund_reversal',refund::text,'verified_full_unallocated_refund','merchant-full-refund:'||refund,
        sha256(convert_to('qa_accounting:merchant-full-refund:'||refund,'UTF8')),
        'Reverse synthetic merchant recognition','Approved full refund before receipt allocation',original,'qa_accounting')
    RETURNING id INTO journal;
    INSERT INTO public.financial_postings(journal_id,account_id,currency,side,amount_minor)
    SELECT journal,account_id,currency,CASE side WHEN 'debit' THEN 'credit' ELSE 'debit' END,amount_minor
    FROM public.financial_postings WHERE journal_id=original;
    UPDATE public.financial_journals SET status='posted',posted_at=now() WHERE id=journal;
    INSERT INTO public.gst_tcs_entries(rule_id,business_id,order_id,period_month,entry_type,taxable_base_minor,tcs_rate_bps,
        cgst_tcs_minor,sgst_tcs_minor,igst_tcs_minor,total_tcs_minor,is_synthetic_qa)
    SELECT rule_id,business_id,order_id,to_char(now() AT TIME ZONE 'Asia/Kolkata','YYYY-MM'),'refund_reversal',
        taxable_base_minor,tcs_rate_bps,cgst_tcs_minor,sgst_tcs_minor,igst_tcs_minor,total_tcs_minor,true
    FROM public.gst_tcs_entries WHERE order_id=target_order AND is_synthetic_qa AND entry_type='deduction'
        AND business_id=(SELECT business_id FROM public.merchant_payable_snapshots WHERE id=payable);
    INSERT INTO public.qa_full_merchant_refund_links(refund_id,provider_event_id,payable_id,original_journal_id,reversal_journal_id,credit_note_id)
    VALUES(refund,evidence,payable,original,journal,note);
    UPDATE public.qa_fulfillment_accounting_events SET processing_state='failed',last_failure_code='full_refund_before_allocation'
    WHERE order_id=target_order AND processing_state IN ('pending','merchant_posted');
    RETURN journal;
END;
$$;

CREATE FUNCTION public.guard_fully_refunded_merchant_payable()
RETURNS trigger LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$
DECLARE target_order UUID;
BEGIN
    SELECT order_id INTO target_order FROM public.merchant_payable_snapshots WHERE id=NEW.payable_id AND calculation_version=2;
    IF target_order IS NULL THEN RETURN NEW; END IF;
    PERFORM 1 FROM public.customer_orders WHERE id=target_order FOR UPDATE;
    IF EXISTS (SELECT 1 FROM public.qa_full_merchant_refund_links WHERE payable_id=NEW.payable_id) THEN
        RAISE EXCEPTION 'fully reversed payable is not eligible for settlement' USING ERRCODE='23514',
            CONSTRAINT='merchant_verified_refund_accounting_required';
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER merchant_batch_item_full_refund_guard BEFORE INSERT ON public.merchant_settlement_batch_items
    FOR EACH ROW EXECUTE FUNCTION public.guard_fully_refunded_merchant_payable();

GRANT SELECT ON public.qa_full_refund_policies, public.qa_full_merchant_refund_links, public.billing_documents
    TO abashyaka_accounting_writer;
GRANT INSERT ON public.qa_full_merchant_refund_links, public.gst_tcs_entries TO abashyaka_accounting_writer;
GRANT SELECT ON public.qa_full_merchant_refund_links TO abashyaka_api;
REVOKE EXECUTE ON FUNCTION public.qa_full_merchant_refund_document(UUID,UUID),public.post_qa_full_merchant_refund(UUID,UUID) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.qa_full_merchant_refund_document(UUID,UUID),public.post_qa_full_merchant_refund(UUID,UUID) TO abashyaka_api;
ALTER FUNCTION public.qa_full_merchant_refund_document(UUID,UUID) OWNER TO abashyaka_accounting_writer;
ALTER FUNCTION public.post_qa_full_merchant_refund(UUID,UUID) OWNER TO abashyaka_accounting_writer;

COMMIT;
