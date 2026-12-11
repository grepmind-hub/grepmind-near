\set ON_ERROR_STOP on
BEGIN;
DO $$ BEGIN
  IF (SELECT count(*) FROM public.qa_worker_receipt_allocation_policies) <> 0 OR
     (SELECT count(*) FROM public.qa_cod_accounting_policies) <> 0 THEN
    RAISE EXCEPTION 'QA policy tables must remain unprovisioned by migration';
  END IF;
  IF EXISTS (SELECT 1 FROM public.financial_feature_config WHERE singleton AND
    (upi_enabled OR cod_enabled OR merchant_settlement_enabled OR payout_enabled OR real_money_enabled OR statutory_tax_enabled OR statutory_billing_enabled)) THEN
    RAISE EXCEPTION 'A live financial or statutory flag is enabled';
  END IF;
  IF (SELECT count(*) FROM pg_trigger t JOIN pg_proc p ON p.oid=t.tgfoid
      WHERE t.tgname IN ('merchant_settlement_requires_complete_accounting','payment_refund_requires_complete_accounting')
        AND NOT t.tgisinternal AND t.tgenabled <> 'D' AND p.oid='public.require_complete_automatic_accounting()'::regprocedure) <> 2 THEN
    RAISE EXCEPTION 'Expected accounting guard triggers are not enabled';
  END IF;
END $$;
INSERT INTO public.users(id,phone_e164,display_name,status)
VALUES ('b01a0000-0000-4000-8000-000000000010','+919999000091','Disposable QA 091','active');
INSERT INTO public.commercial_policies(id,policy_name,policy_type,created_by)
VALUES ('b01a0000-0000-4000-8000-000000000012','Disposable QA 091 policy','commission_category','b01a0000-0000-4000-8000-000000000010');
DO $$ DECLARE col text; BEGIN
  BEGIN
    INSERT INTO public.qa_worker_receipt_allocation_policies(commercial_policy_id) VALUES ('b01a0000-0000-4000-8000-000000000012');
    RAISE EXCEPTION 'Missing approval reference was accepted';
  EXCEPTION WHEN not_null_violation THEN
    GET STACKED DIAGNOSTICS col = COLUMN_NAME;
    IF col <> 'approval_reference' THEN RAISE; END IF;
  END;
  BEGIN
    INSERT INTO public.qa_cod_accounting_policies(commercial_policy_id) VALUES ('b01a0000-0000-4000-8000-000000000012');
    RAISE EXCEPTION 'Missing COD approval reference was accepted';
  EXCEPTION WHEN not_null_violation THEN
    GET STACKED DIAGNOSTICS col = COLUMN_NAME;
    IF col <> 'approval_reference' THEN RAISE; END IF;
  END;
END $$;
INSERT INTO public.qa_worker_receipt_allocation_policies(commercial_policy_id,approval_reference) VALUES ('b01a0000-0000-4000-8000-000000000012','Disposable QA 091 approval');
INSERT INTO public.qa_cod_accounting_policies(commercial_policy_id,approval_reference) VALUES ('b01a0000-0000-4000-8000-000000000012','Disposable QA 091 approval');
INSERT INTO public.businesses(id,owner_user_id,name,slug,category_slug,address_text,locality,city,postal_code,location,is_synthetic)
VALUES ('b01a0000-0000-4000-8000-000000000011','b01a0000-0000-4000-8000-000000000010','QA 091 Business','qa-m091-guard','grocery','QA Lane','Chhatia','Jajpur','754023',ST_SetSRID(ST_MakePoint(86.1,20.6),4326)::geography,true);
INSERT INTO public.customer_orders(id,customer_user_id,business_id,order_type,reference_code)
VALUES ('b01a0000-0000-4000-8000-000000000001','b01a0000-0000-4000-8000-000000000010','b01a0000-0000-4000-8000-000000000011','table_reservation','qa-m091-guard');
INSERT INTO public.delivery_jobs(id,order_id,business_id,locality_id)
SELECT 'b01a0000-0000-4000-8000-000000000002','b01a0000-0000-4000-8000-000000000001','b01a0000-0000-4000-8000-000000000011',id
FROM public.platform_delivery_localities LIMIT 1;
INSERT INTO public.delivery_execution_events(id,job_id,actor_type,event_type,to_state)
VALUES ('b01a0000-0000-4000-8000-000000000003','b01a0000-0000-4000-8000-000000000002','system','qa_guard_test','delivered');
SET LOCAL ROLE abashyaka_accounting_writer;
INSERT INTO public.qa_fulfillment_accounting_events(order_id,fulfillment_event_id)
VALUES ('b01a0000-0000-4000-8000-000000000001','b01a0000-0000-4000-8000-000000000003');
RESET ROLE;
CREATE TEMP TABLE payment_refunds(order_id uuid);
CREATE TRIGGER qa_091_guard BEFORE INSERT ON payment_refunds FOR EACH ROW EXECUTE FUNCTION public.require_complete_automatic_accounting();
DO $$ BEGIN
  BEGIN
    INSERT INTO payment_refunds VALUES ('b01a0000-0000-4000-8000-000000000001');
    RAISE EXCEPTION 'Pending accounting was not blocked';
  EXCEPTION WHEN raise_exception THEN
    IF SQLERRM <> 'automatic order accounting is incomplete' THEN RAISE; END IF;
  END;
END $$;
SET LOCAL ROLE abashyaka_accounting_writer;
UPDATE public.qa_fulfillment_accounting_events SET processing_state='failed',last_failure_code='qa-test' WHERE order_id='b01a0000-0000-4000-8000-000000000001';
RESET ROLE;
DO $$ BEGIN
  BEGIN
    INSERT INTO payment_refunds VALUES ('b01a0000-0000-4000-8000-000000000001');
    RAISE EXCEPTION 'Failed accounting was not blocked';
  EXCEPTION WHEN raise_exception THEN
    IF SQLERRM <> 'automatic order accounting is incomplete' THEN RAISE; END IF;
  END;
  INSERT INTO payment_refunds VALUES ('b01a0000-0000-4000-8000-000000000099');
END $$;
ROLLBACK;
\echo PASS: policy defaults, required approval references, explicit QA provisioning, financial flags, trigger wiring, pending/failed guard and no-event control
