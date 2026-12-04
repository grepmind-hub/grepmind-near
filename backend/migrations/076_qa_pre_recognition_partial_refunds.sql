BEGIN;

-- Cumulative refunded components use the same adjacent integer-paise
-- boundaries as the recognized component refund plan in migration 073.
-- Inputs identify stored records. This function grants no posting authority.
CREATE FUNCTION public.qa_pre_recognition_refund_components(target UUID, excluded_refund UUID)
RETURNS BIGINT[] LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
WITH pinned AS (
    SELECT s.item_gross_minor AS supply,s.delivery_fee_minor AS delivery,s.platform_fee_minor AS platform,
           s.grand_total_minor AS gross, t.total_tcs_minor AS tcs,
           (round(s.item_gross_minor::numeric*c.commercial_rate_bps/10000)+c.commercial_flat_minor)::bigint AS commission,
           c.commission_gst_bps
    FROM public.order_tax_snapshots s
    JOIN public.customer_orders o ON o.id=s.order_id AND o.payment_method='upi'
        AND o.order_source IN ('merchant','merchant_catalog') AND o.payment_status='paid'
    JOIN public.businesses b ON b.id=o.business_id AND b.id=s.seller_business_id AND b.is_synthetic
    JOIN public.checkout_commercial_terms c ON c.checkout_tax_snapshot_id=s.quote_snapshot_id
    JOIN public.qa_component_refund_policies policy ON policy.commercial_policy_id=c.commercial_commission_policy_id
    JOIN public.billing_documents d ON d.order_tax_snapshot_id=s.id AND d.order_id=target AND d.is_synthetic_qa
        AND d.status='issued' AND d.issuer_type='merchant' AND d.document_type='tax_invoice'
        AND d.grand_total_minor=s.item_gross_minor
    JOIN public.gst_tcs_entries t ON t.order_id=target AND t.business_id=b.id AND t.entry_type='deduction'
        AND t.is_synthetic_qa AND t.remittance_reference IS NULL
        AND t.period_month=to_char(now() AT TIME ZONE 'Asia/Kolkata','YYYY-MM')
    WHERE s.order_id=target AND s.is_synthetic_qa AND s.currency='INR' AND s.item_gross_minor>0
      AND s.grand_total_minor=s.item_gross_minor+s.delivery_fee_minor+s.platform_fee_minor
      AND s.delivery_tax_minor=0 AND s.platform_fee_tax_minor=0 AND s.merchant_discount_minor=0
      AND s.platform_discount_minor=0 AND s.rounding_adjustment_minor=0
      AND NOT EXISTS (SELECT 1 FROM public.billing_documents x
          WHERE x.order_id=target AND x.id<>d.id AND x.status='issued'
            AND (x.document_type<>'credit_note' OR x.original_document_id IS DISTINCT FROM d.id))
      AND NOT EXISTS (SELECT 1 FROM public.income_tax_tds_entries x WHERE x.order_id=target AND x.tds_amount_minor<>0)
      AND NOT EXISTS (SELECT 1 FROM public.merchant_payable_snapshots x WHERE x.order_id=target)
), refunds AS (
    SELECT COALESCE(sum(r.amount_minor),0) AS total
    FROM public.payment_refunds r
    JOIN public.financial_journals j ON j.id=r.financial_journal_id AND j.status='posted'
        AND j.source_type='sandbox_payment_refund' AND j.source_id=r.id::text
    WHERE r.order_id=target AND r.status='succeeded' AND r.id IS DISTINCT FROM excluded_refund
), original AS (
    SELECT p.*,round(p.commission::numeric*p.commission_gst_bps/10000)::bigint AS commission_gst
    FROM pinned p WHERE (SELECT count(*) FROM pinned)=1
), buckets AS (
    SELECT c.* FROM original p CROSS JOIN LATERAL unnest(ARRAY[
        p.supply-p.commission-p.commission_gst-p.tcs,p.commission,p.commission_gst,p.tcs,p.delivery,p.platform,0
    ]::bigint[]) WITH ORDINALITY AS c(amount,part)
), boundaries AS (
    SELECT *,sum(amount) OVER (ORDER BY part) AS upper,sum(amount) OVER () AS gross FROM buckets
)
SELECT array_agg((floor(b.upper*r.total/b.gross)-floor((b.upper-b.amount)*r.total/b.gross))::bigint ORDER BY b.part)
FROM boundaries b CROSS JOIN refunds r
WHERE b.gross>0 AND r.total BETWEEN 0 AND b.gross AND NOT EXISTS (SELECT 1 FROM buckets x WHERE x.amount<0);
$$;

REVOKE EXECUTE ON FUNCTION public.qa_pre_recognition_refund_components(UUID,UUID) FROM PUBLIC;
ALTER FUNCTION public.qa_pre_recognition_refund_components(UUID,UUID) OWNER TO abashyaka_accounting_writer;
GRANT EXECUTE ON FUNCTION public.qa_pre_recognition_refund_components(UUID,UUID) TO abashyaka_api,abashyaka_accounting_writer;

CREATE OR REPLACE FUNCTION public.process_qa_merchant_accounting()
RETURNS text LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
    work public.qa_fulfillment_accounting_events%ROWTYPE;
    terms RECORD;
    attempt_id UUID;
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
        AND f.sandbox_payment_enabled AND f.sandbox_merchant_settlement_enabled
        AND NOT (f.upi_enabled OR f.cod_enabled OR f.merchant_settlement_enabled OR f.payout_enabled
                 OR f.real_money_enabled OR f.statutory_tax_enabled OR f.statutory_billing_enabled)) THEN
        RETURN 'disabled';
    END IF;
    -- Refund confirmation takes the order lock before it can update the event.
    -- Claim in the same order and skip orders with an in-flight transaction.
    SELECT e.* INTO work FROM public.qa_fulfillment_accounting_events e
    JOIN public.customer_orders o ON o.id=e.order_id
    WHERE e.processing_state='pending' AND e.next_attempt_at<=clock_timestamp()
    ORDER BY e.next_attempt_at,e.order_id LIMIT 1 FOR UPDATE OF o SKIP LOCKED;
    IF NOT FOUND THEN RETURN 'idle'; END IF;

    SELECT e.* INTO work FROM public.qa_fulfillment_accounting_events e
    WHERE e.order_id=work.order_id AND e.processing_state='pending'
      AND e.next_attempt_at<=clock_timestamp()
    FOR UPDATE;
    IF NOT FOUND THEN RETURN 'idle'; END IF;

    BEGIN
        SELECT o.business_id,s.id AS snapshot_id,s.grand_total_minor,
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
          AND o.order_source IN ('merchant','merchant_catalog') AND o.payment_method='upi'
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
            SELECT a.id INTO attempt_id
            FROM public.payment_intents i JOIN public.payment_attempts a ON a.payment_intent_id=i.id
            JOIN public.financial_journals j ON j.source_type='sandbox_payment_capture' AND j.source_id=a.id::text
                AND j.source_event='verified_capture' AND j.status='posted'
            JOIN public.customer_orders o ON o.id=i.order_id AND o.customer_user_id=i.customer_user_id AND o.payment_status='paid'
            WHERE i.order_id=work.order_id AND i.currency='INR' AND i.amount_minor=terms.grand_total_minor
              AND a.status='succeeded' AND a.provider='grepmind_sandbox'
              AND a.currency=i.currency AND a.amount_minor=i.amount_minor
              AND NOT EXISTS (SELECT 1 FROM public.payment_attempts x JOIN public.payment_intents y ON y.id=x.payment_intent_id
                              WHERE y.order_id=i.order_id AND x.status='succeeded' AND x.id<>a.id);
            IF NOT FOUND THEN
                failure := 'verified_capture_pending';
            ELSE
                -- Same half-up commission and GST math as the manual version 2 accrual.
                commission := round(terms.supply::numeric * terms.commercial_rate_bps / 10000)::bigint + terms.commercial_flat_minor;
                commission_gst := round(commission::numeric * terms.commission_gst_bps / 10000)::bigint;
                SELECT COALESCE(sum(CASE WHEN entry_type='deduction' THEN total_tcs_minor ELSE -total_tcs_minor END),0) INTO tcs
                FROM public.gst_tcs_entries WHERE order_id=work.order_id AND business_id=terms.business_id AND is_synthetic_qa;
                SELECT COALESCE(sum(tds_amount_minor),0) INTO tds FROM public.income_tax_tds_entries
                WHERE order_id=work.order_id AND business_id=terms.business_id AND is_synthetic_qa
                    AND source_event_type='verified_payment_capture' AND source_event_id=attempt_id AND entry_type='deduction';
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
                        sha256(convert_to(concat_ws(':',work.fulfillment_event_id,attempt_id,terms.commercial_commission_policy_id,
                            terms.supply,commission,commission_gst,tcs,tds,payable),'UTF8')),
                        'Recognize synthetic merchant payable','Verified fulfillment and sandbox capture','qa_accounting')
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
                        work.fulfillment_event_id::text,'delivered_payment_verified','sandbox_upi_capture',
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

COMMIT;
