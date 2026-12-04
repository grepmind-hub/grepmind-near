BEGIN;

-- QA agent presentation: clear the existing merchant fulfillment debit against
-- collected consideration and recognize only the platform's fees and fee GST.
INSERT INTO public.financial_accounts(account_code,display_name,account_class,currency,normal_side)
VALUES ('delivery_fee_revenue','Delivery fee revenue','revenue','INR','credit');

CREATE FUNCTION public.system_receipt_allocation_lines(target_order UUID)
RETURNS TABLE(account_id UUID, side TEXT, amount_minor BIGINT)
LANGUAGE sql STABLE SET search_path = pg_catalog, pg_temp AS $$
    WITH eligible AS (
        SELECT s.grand_total_minor, p.partner_gross_minor, s.delivery_fee_minor,
               s.platform_fee_minor, s.delivery_tax_minor+s.platform_fee_tax_minor AS fee_tax,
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
        WHERE o.id=target_order AND o.status='delivered' AND o.payment_status='paid' AND o.payment_method='upi'
          AND s.currency='INR' AND p.currency='INR' AND p.customer_gross_minor=s.grand_total_minor
          AND p.partner_gross_minor=s.item_gross_minor AND p.partner_gross_minor>0
          AND s.grand_total_minor=p.partner_gross_minor+s.delivery_fee_minor+s.platform_fee_minor+s.delivery_tax_minor+s.platform_fee_tax_minor
          AND s.delivery_fee_minor>=0 AND s.platform_fee_minor>=0 AND s.delivery_tax_minor>=0 AND s.platform_fee_tax_minor>=0
          AND s.platform_discount_minor=0 AND s.merchant_discount_minor=0 AND s.rounding_adjustment_minor=0
          AND NOT EXISTS (SELECT 1 FROM public.order_line_tax_components l WHERE l.order_snapshot_id=s.id AND l.is_section_9_5)
          AND NOT EXISTS (SELECT 1 FROM public.payment_refunds r WHERE r.order_id=o.id AND r.status<>'rejected')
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

CREATE FUNCTION public.valid_system_receipt_allocation(journal UUID, target_order UUID)
RETURNS BOOLEAN LANGUAGE sql STABLE SET search_path = pg_catalog, pg_temp AS $$
    WITH expected AS (SELECT * FROM public.system_receipt_allocation_lines(target_order)),
         actual AS (SELECT account_id,side,amount_minor FROM public.financial_postings WHERE journal_id=journal)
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
            IF NEW.system_actor IS NOT NULL AND NEW.source_type='order_receipt_allocation' THEN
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

CREATE FUNCTION public.post_system_receipt_allocation(target_order UUID)
RETURNS UUID LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE journal UUID;
BEGIN
    PERFORM 1 FROM public.customer_orders WHERE id=target_order FOR UPDATE;
    SELECT id INTO journal FROM public.financial_journals
    WHERE source_type='order_receipt_allocation' AND source_id=target_order::text
      AND source_event='verified_receipt_allocated' AND status='posted' AND system_actor='qa_accounting';
    IF FOUND THEN RETURN journal; END IF;
    IF NOT EXISTS (SELECT 1 FROM public.system_receipt_allocation_lines(target_order)) THEN
        RAISE EXCEPTION 'system receipt allocation is ineligible';
    END IF;

    INSERT INTO public.financial_journals(currency,source_type,source_id,source_event,idempotency_key,
        request_fingerprint,description,reason,system_actor)
    VALUES ('INR','order_receipt_allocation',target_order::text,'verified_receipt_allocated','receipt-allocation:'||target_order,
        sha256(convert_to('qa_accounting:receipt-allocation:'||target_order,'UTF8')),
        'Allocate verified synthetic customer receipt','Synthetic agent receipt allocation after merchant accrual','qa_accounting')
    RETURNING id INTO journal;

    INSERT INTO public.financial_postings(journal_id,account_id,currency,side,amount_minor)
    SELECT journal,account_id,'INR',side,amount_minor FROM public.system_receipt_allocation_lines(target_order);
    UPDATE public.financial_journals SET status='posted',posted_at=now() WHERE id=journal;
    RETURN journal;
END;
$$;

GRANT SELECT ON public.order_tax_snapshots, public.order_line_tax_components, public.merchant_payable_snapshots,
    public.merchant_payable_adjustments, public.merchant_settlement_active_allocations, public.payment_intents,
    public.payment_attempts, public.payment_refunds, public.payment_ledger_account_mappings TO abashyaka_accounting_writer;
GRANT UPDATE (id) ON public.customer_orders TO abashyaka_accounting_writer;

REVOKE EXECUTE ON FUNCTION public.system_receipt_allocation_lines(UUID), public.valid_system_receipt_allocation(UUID, UUID), public.post_system_receipt_allocation(UUID) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.system_receipt_allocation_lines(UUID), public.valid_system_receipt_allocation(UUID, UUID) TO abashyaka_accounting_writer;
ALTER FUNCTION public.post_system_receipt_allocation(UUID) OWNER TO abashyaka_accounting_writer;

-- API execution stays disabled until allocated refunds have a matching reversal path.
COMMIT;
