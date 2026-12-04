BEGIN;

CREATE OR REPLACE FUNCTION public.guard_qa_cod_settlement_funding()
RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $$
DECLARE attributable BIGINT;
DECLARE remaining BIGINT;
BEGIN
    IF NEW.funding_type<>'verified_cod_remittance' THEN RETURN NEW; END IF;
    -- Once remittance cash has order-level attribution it cannot also enter
    -- the legacy rider-wide pool.
    IF NEW.cod_collection_id IS NULL THEN
        IF EXISTS (SELECT 1 FROM public.qa_cod_remittance_attributions a WHERE a.remittance_id=NEW.funding_source_id)
           OR EXISTS (
               SELECT 1 FROM public.merchant_settlement_batch_items i
               JOIN public.merchant_payable_snapshots p ON p.id=i.payable_id
               JOIN public.cod_collections c ON c.order_id=p.order_id
               JOIN public.qa_cod_remittance_policies q ON q.rider_user_id=c.rider_user_id
               WHERE i.batch_id=NEW.batch_id AND p.payment_source='synthetic_cod_collection'
           ) THEN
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

COMMIT;
