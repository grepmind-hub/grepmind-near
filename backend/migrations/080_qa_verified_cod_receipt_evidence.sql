BEGIN;

-- Resolve the receipt from committed COD records. This function neither posts
-- a journal nor treats a rider's remittance as an electronic payment capture.
CREATE FUNCTION public.qa_verified_cod_receipt(target_order UUID, fulfillment_event UUID)
RETURNS TABLE(collection_id UUID, journal_id UUID, amount_minor BIGINT)
LANGUAGE sql STABLE SET search_path = pg_catalog, pg_temp AS $$
    SELECT c.id, j.id, c.amount_minor
    FROM public.customer_orders o
    JOIN public.businesses b ON b.id=o.business_id AND b.is_synthetic
    JOIN public.cod_obligations ob ON ob.order_id=o.id AND ob.customer_user_id=o.customer_user_id
         AND ob.state='collected' AND ob.currency='INR'
    JOIN public.cod_collections c ON c.obligation_id=ob.id AND c.order_id=o.id
         AND c.currency=ob.currency AND c.amount_minor=ob.amount_minor AND c.environment='synthetic_qa'
    JOIN public.delivery_jobs d ON d.id=c.job_id AND d.order_id=o.id
         AND d.business_id=b.id AND d.execution_state='delivered'
    JOIN public.delivery_execution_events e ON e.id=fulfillment_event AND e.job_id=d.id
         AND e.event_type='customer_otp_verified' AND e.actor_type='rider'
         AND e.actor_user_id=c.rider_user_id AND e.from_state='en_route' AND e.to_state='delivered'
    JOIN public.delivery_assignments a ON a.id=c.assignment_id AND a.job_id=d.id
         AND a.rider_user_id=c.rider_user_id AND a.state='released'
    JOIN public.financial_journals j ON j.id=c.financial_journal_id AND j.currency=c.currency
         AND j.source_type='sandbox_cod_collection' AND j.source_id=ob.id::text
         AND j.source_event='collected' AND j.status='posted'
    WHERE o.id=target_order AND o.status='delivered' AND o.payment_method='cash_on_delivery'
      AND o.currency=ob.currency AND ob.amount_minor=round(o.grand_total*100)
      AND EXISTS (SELECT 1 FROM public.delivery_verification_codes v WHERE v.job_id=d.id
          AND v.purpose='delivery' AND v.issued_by=o.customer_user_id AND v.consumed_at IS NOT NULL)
      AND EXISTS (SELECT 1 FROM public.financial_postings p
          JOIN public.financial_accounts fa ON fa.id=p.account_id
          WHERE p.journal_id=j.id
          HAVING count(*)=2
              AND count(*) FILTER (WHERE fa.account_code='rider_cash_receivable' AND p.side='debit'
                  AND p.currency=c.currency AND p.amount_minor=c.amount_minor)=1
              AND count(*) FILTER (WHERE fa.account_code='cod_collection_clearing' AND p.side='credit'
                  AND p.currency=c.currency AND p.amount_minor=c.amount_minor)=1)
      AND EXISTS (SELECT 1 FROM public.financial_feature_config f WHERE f.singleton
          AND f.financial_posting_enabled AND f.sandbox_cod_enabled
          AND NOT (f.upi_enabled OR f.cod_enabled OR f.merchant_settlement_enabled OR f.payout_enabled
              OR f.real_money_enabled OR f.statutory_tax_enabled OR f.statutory_billing_enabled));
$$;

GRANT SELECT ON public.cod_obligations, public.cod_collections TO abashyaka_accounting_writer;
REVOKE EXECUTE ON FUNCTION public.qa_verified_cod_receipt(UUID,UUID) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.qa_verified_cod_receipt(UUID,UUID) TO abashyaka_accounting_writer;

CREATE OR REPLACE FUNCTION public.record_qa_fulfillment_accounting(target_job UUID)
RETURNS void LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
    INSERT INTO public.qa_fulfillment_accounting_events(order_id,fulfillment_event_id)
    SELECT o.id,e.id
    FROM public.delivery_jobs j
    JOIN public.customer_orders o ON o.id=j.order_id AND o.status='delivered'
    JOIN public.businesses b ON b.id=o.business_id AND b.is_synthetic
    JOIN public.delivery_execution_events e ON e.job_id=j.id AND e.event_type='customer_otp_verified'
        AND e.actor_type='rider' AND e.from_state='en_route' AND e.to_state='delivered'
    WHERE j.id=target_job AND j.execution_state='delivered'
        AND EXISTS (SELECT 1 FROM public.delivery_assignments a WHERE a.job_id=j.id
                    AND a.rider_user_id=e.actor_user_id AND a.state='released')
        AND EXISTS (SELECT 1 FROM public.delivery_verification_codes v WHERE v.job_id=j.id
                    AND v.purpose='delivery' AND v.consumed_at IS NOT NULL)
        AND EXISTS (SELECT 1 FROM public.financial_feature_config f WHERE f.singleton
                    AND f.financial_posting_enabled
                    AND (f.sandbox_payment_enabled OR f.sandbox_cod_enabled)
                    AND NOT (f.upi_enabled OR f.cod_enabled OR f.merchant_settlement_enabled
                    OR f.payout_enabled OR f.real_money_enabled OR f.statutory_tax_enabled OR f.statutory_billing_enabled))
        AND (o.payment_method IS DISTINCT FROM 'cash_on_delivery'
            OR EXISTS (SELECT 1 FROM public.qa_verified_cod_receipt(o.id,e.id)))
    ORDER BY e.created_at,e.id
    LIMIT 1
    ON CONFLICT DO NOTHING;
$$;

COMMIT;
