-- Allow isolated synthetic QA merchant/merchant_catalog orders to use sandbox refunds
-- while keeping non-synthetic direct merchant orders strictly blocked.

CREATE OR REPLACE FUNCTION protect_payment_refund()
RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE refunded BIGINT; captured BIGINT; allowed BOOLEAN;
BEGIN
    IF TG_OP='DELETE' THEN RAISE EXCEPTION 'refund records cannot be deleted'; END IF;
    IF TG_OP='INSERT' THEN
        IF NEW.status <> 'requested' OR NEW.approved_by IS NOT NULL OR NEW.provider_reference IS NOT NULL OR NEW.financial_journal_id IS NOT NULL THEN
            RAISE EXCEPTION 'refund requests must start in requested state';
        END IF;
        SELECT a.amount_minor INTO captured FROM payment_attempts a JOIN payment_intents i ON i.id=a.payment_intent_id
          JOIN customer_orders o ON o.id=i.order_id
          WHERE a.id=NEW.payment_attempt_id AND a.payment_intent_id=NEW.payment_intent_id AND i.order_id=NEW.order_id
            AND i.customer_user_id=NEW.customer_user_id AND o.customer_user_id=NEW.customer_user_id
            AND (
              o.order_source='platform_catalog'
              OR (
                o.order_source IN ('merchant','merchant_catalog')
                AND EXISTS (SELECT 1 FROM businesses b WHERE b.id=o.business_id AND b.is_synthetic=true)
              )
            )
            AND o.payment_status='paid' AND a.status='succeeded' AND a.provider='grepmind_sandbox';
        IF NOT FOUND OR NEW.amount_minor > captured THEN RAISE EXCEPTION 'refund request exceeds a verified sandbox capture'; END IF;
        SELECT sandbox_payment_enabled AND financial_posting_enabled AND NOT upi_enabled AND NOT cod_enabled AND NOT merchant_settlement_enabled AND NOT real_money_enabled
          INTO allowed FROM financial_feature_config WHERE singleton=true;
        IF NOT COALESCE(allowed,false) THEN RAISE EXCEPTION 'sandbox refund requests are disabled'; END IF;
        RETURN NEW;
    END IF;
    IF (NEW.id,NEW.payment_intent_id,NEW.payment_attempt_id,NEW.order_id,NEW.customer_user_id,NEW.amount_minor,NEW.currency,NEW.reason_code,NEW.idempotency_key,NEW.request_fingerprint,NEW.requested_by,NEW.created_at)
       IS DISTINCT FROM (OLD.id,OLD.payment_intent_id,OLD.payment_attempt_id,OLD.order_id,OLD.customer_user_id,OLD.amount_minor,OLD.currency,OLD.reason_code,OLD.idempotency_key,OLD.request_fingerprint,OLD.requested_by,OLD.created_at) THEN
        RAISE EXCEPTION 'refund request identity is immutable';
    END IF;
    IF OLD.approved_by IS NOT NULL AND NEW.approved_by IS DISTINCT FROM OLD.approved_by THEN RAISE EXCEPTION 'refund approver is immutable'; END IF;
    IF OLD.provider_reference IS NOT NULL AND NEW.provider_reference IS DISTINCT FROM OLD.provider_reference THEN RAISE EXCEPTION 'provider refund reference is immutable'; END IF;
    IF OLD.financial_journal_id IS NOT NULL AND NEW.financial_journal_id IS DISTINCT FROM OLD.financial_journal_id THEN RAISE EXCEPTION 'refund journal reference is immutable'; END IF;
    IF NOT ((OLD.status='requested' AND NEW.status IN ('approved','rejected')) OR
            (OLD.status='approved' AND NEW.status IN ('processing','reconciliation_required')) OR
            (OLD.status='processing' AND NEW.status IN ('succeeded','failed','reconciliation_required')) OR
            (OLD.status='failed' AND NEW.status='succeeded') OR
            (OLD.status='reconciliation_required' AND NEW.status IN ('processing','succeeded','failed')))
       THEN RAISE EXCEPTION 'invalid refund state transition'; END IF;
    IF NEW.status='approved' AND (NEW.approved_by IS NULL OR NEW.approved_by=NEW.requested_by) THEN RAISE EXCEPTION 'refund approval requires a different finance principal'; END IF;
    IF NEW.status='succeeded' AND (NEW.provider_event_id IS NULL OR NEW.financial_journal_id IS NULL) THEN RAISE EXCEPTION 'verified refund success requires provider event and journal'; END IF;
    RETURN NEW;
END;
$$;
