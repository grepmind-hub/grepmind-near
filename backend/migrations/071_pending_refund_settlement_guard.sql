BEGIN;

-- Serialize settlement eligibility with verified refund handling's order lock.
-- Historical version 1 allocations and completed settlement rows are unaffected.
CREATE FUNCTION public.guard_pending_recognized_refund_settlement()
RETURNS trigger LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$
DECLARE orders UUID[];
BEGIN
    IF TG_TABLE_NAME='merchant_settlement_batch_items' THEN
        SELECT array_agg(p.order_id) INTO orders
        FROM public.merchant_payable_snapshots p WHERE p.id=NEW.payable_id AND p.calculation_version=2;
    ELSE
        IF NEW.status=OLD.status OR NEW.status NOT IN ('approved','simulated') THEN RETURN NEW; END IF;
        SELECT array_agg(p.order_id) INTO orders
        FROM public.merchant_settlement_batch_items i
        JOIN public.merchant_payable_snapshots p ON p.id=i.payable_id
        WHERE i.batch_id=NEW.id AND p.calculation_version=2;
    END IF;
    IF orders IS NULL THEN RETURN NEW; END IF;

    PERFORM 1 FROM public.customer_orders o WHERE o.id=ANY(orders) ORDER BY o.id FOR UPDATE;
    IF EXISTS (
        SELECT 1 FROM public.payment_refunds r JOIN public.payment_provider_events e ON e.refund_id=r.id
        WHERE r.order_id=ANY(orders) AND r.status<>'succeeded'
          AND e.event_type='refund.succeeded' AND e.processing_state='reconciliation_required'
          AND e.amount_minor=r.amount_minor AND e.currency=r.currency
    ) THEN
        RAISE EXCEPTION 'verified refund requires accounting before merchant settlement'
            USING ERRCODE='23514', CONSTRAINT='merchant_verified_refund_accounting_required';
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER merchant_batch_item_verified_refund_guard
    BEFORE INSERT ON public.merchant_settlement_batch_items FOR EACH ROW
    EXECUTE FUNCTION public.guard_pending_recognized_refund_settlement();
CREATE TRIGGER merchant_batch_transition_verified_refund_guard
    BEFORE UPDATE OF status ON public.merchant_settlement_batches FOR EACH ROW
    EXECUTE FUNCTION public.guard_pending_recognized_refund_settlement();

COMMIT;
