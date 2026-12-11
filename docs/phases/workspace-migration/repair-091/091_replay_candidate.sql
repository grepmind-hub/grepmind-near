-- Isolated validation candidate only; policy provisioning remains explicit.
BEGIN;
CREATE OR REPLACE FUNCTION public.require_complete_automatic_accounting()
RETURNS trigger LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$
DECLARE target_order UUID;
BEGIN
    IF TG_TABLE_NAME = 'payment_refunds' THEN
        target_order := NEW.order_id;
        PERFORM 1 FROM public.customer_orders WHERE id = target_order FOR UPDATE;
    ELSE
        SELECT order_id INTO target_order FROM public.merchant_payable_snapshots WHERE id = NEW.payable_id;
    END IF;
    IF EXISTS (
        SELECT 1
        FROM public.qa_fulfillment_accounting_events e
        WHERE e.order_id = target_order
          AND e.processing_state <> 'posted'
    ) THEN
        RAISE EXCEPTION 'automatic order accounting is incomplete';
    END IF;
    RETURN NEW;
END;
$$;

COMMIT;
