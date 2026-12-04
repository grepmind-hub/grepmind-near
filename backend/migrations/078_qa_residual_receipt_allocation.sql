BEGIN;

CREATE OR REPLACE FUNCTION public.qa_pre_recognition_refund_components(target UUID, excluded_refund UUID)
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

CREATE OR REPLACE FUNCTION public.system_receipt_allocation_lines(target_order UUID)
RETURNS TABLE(account_id UUID, side TEXT, amount_minor BIGINT)
LANGUAGE sql STABLE SET search_path = pg_catalog, pg_temp AS $$
    WITH eligible AS (
        SELECT p.customer_gross_minor AS grand_total_minor,p.partner_gross_minor,
               s.delivery_fee_minor-COALESCE(net.parts[5],0) AS delivery_fee_minor,
               s.platform_fee_minor-COALESCE(net.parts[6],0) AS platform_fee_minor,s.delivery_tax_minor+s.platform_fee_tax_minor AS fee_tax,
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
        LEFT JOIN LATERAL (
            SELECT public.qa_pre_recognition_refund_components(o.id,NULL) AS parts
            WHERE p.customer_gross_minor<s.grand_total_minor AND p.system_actor='qa_accounting'
              AND EXISTS (SELECT 1 FROM public.qa_fulfillment_accounting_events e
                  WHERE e.order_id=o.id AND e.processing_state='merchant_posted' AND e.merchant_journal_id=accrual.id)
              AND EXISTS (SELECT 1 FROM public.checkout_commercial_terms c
                  JOIN public.qa_worker_receipt_allocation_policies policy ON policy.commercial_policy_id=c.commercial_commission_policy_id
                  WHERE c.checkout_tax_snapshot_id=s.quote_snapshot_id)
              AND NOT EXISTS (
                SELECT 1 FROM public.payment_refunds r WHERE r.order_id=o.id AND r.status<>'rejected' AND (
                    r.status<>'succeeded' OR r.payment_attempt_id<>a.id OR NOT EXISTS (
                        SELECT 1 FROM public.financial_journals j
                        JOIN public.financial_postings l ON l.journal_id=j.id AND l.side='debit' AND l.account_id=receipt.account_id
                            AND l.amount_minor=r.amount_minor AND l.currency='INR'
                        JOIN public.payment_provider_events e ON e.refund_id=r.id AND e.financial_journal_id=j.id
                            AND e.event_type='refund.succeeded' AND e.processing_state='processed'
                            AND e.amount_minor=r.amount_minor AND e.currency=r.currency
                        WHERE j.id=r.financial_journal_id AND j.source_type='sandbox_payment_refund'
                            AND j.source_id=r.id::text AND j.status='posted'
                    )
                )
              )
        ) net ON true
        WHERE o.id=target_order AND o.status='delivered' AND o.payment_status='paid' AND o.payment_method='upi'
          AND s.currency='INR' AND p.currency='INR' AND p.partner_gross_minor>0
          AND (
              (p.customer_gross_minor=s.grand_total_minor AND p.partner_gross_minor=s.item_gross_minor
               AND NOT EXISTS (SELECT 1 FROM public.payment_refunds r WHERE r.order_id=o.id AND r.status<>'rejected'))
              OR
              (net.parts IS NOT NULL AND p.customer_gross_minor=s.grand_total_minor-(SELECT sum(x) FROM unnest(net.parts) x)
               AND p.partner_gross_minor=s.item_gross_minor-net.parts[1]-net.parts[2]-net.parts[3]-net.parts[4]
               AND net.parts[5]<=s.delivery_fee_minor AND net.parts[6]<=s.platform_fee_minor
               AND NOT EXISTS (SELECT 1 FROM public.qa_component_refunds x WHERE x.payable_id=p.id))
          )
          AND p.customer_gross_minor=p.partner_gross_minor+s.delivery_fee_minor-COALESCE(net.parts[5],0)
              +s.platform_fee_minor-COALESCE(net.parts[6],0)+s.delivery_tax_minor+s.platform_fee_tax_minor
          AND s.delivery_fee_minor>=0 AND s.platform_fee_minor>=0 AND s.delivery_tax_minor>=0 AND s.platform_fee_tax_minor>=0
          AND s.platform_discount_minor=0 AND s.merchant_discount_minor=0 AND s.rounding_adjustment_minor=0
          AND NOT EXISTS (SELECT 1 FROM public.order_line_tax_components l WHERE l.order_snapshot_id=s.id AND l.is_section_9_5)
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

CREATE OR REPLACE FUNCTION public.qa_component_refund_plan(refund UUID, evidence UUID)
RETURNS TABLE (payable_id UUID,capture_id UUID,original_id UUID,allocation_id UUID,invoice_id UUID,
               receipt_account UUID,provider_account UUID,settled BOOLEAN,tcs_id UUID,tds_id UUID,parts BIGINT[])
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
WITH eligible AS (
    SELECT p.id AS pid,capture.id AS capture,original.id AS original,allocation.id AS allocation,d.id AS invoice,
           rec.account_id AS receipt,provider.account_id AS provider,r.amount_minor,
           CASE WHEN sb.id IS NULL THEN false ELSE true END AS settled,t.id AS tcs,deducted.id AS tds,net.parts AS pre_refunded,
           ARRAY[p.net_payable_minor,p.commission_minor,p.commission_gst_minor,p.gst_tcs_minor,
                 s.delivery_fee_minor-COALESCE(net.parts[5],0),s.platform_fee_minor-COALESCE(net.parts[6],0),p.income_tax_tds_minor] AS buckets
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
        AND d.status='issued' AND d.grand_total_minor=s.item_gross_minor
    LEFT JOIN public.financial_journals allocation ON allocation.source_type='order_receipt_allocation'
        AND allocation.source_id=o.id::text AND allocation.status='posted' AND allocation.system_actor='qa_accounting'
    LEFT JOIN LATERAL (
       SELECT public.qa_pre_recognition_refund_components(o.id,NULL) AS parts
       WHERE p.customer_gross_minor<a.amount_minor AND p.system_actor='qa_accounting' AND allocation.id IS NOT NULL
         AND EXISTS (SELECT 1 FROM public.qa_fulfillment_accounting_events f WHERE f.order_id=o.id
           AND f.processing_state='posted' AND f.merchant_journal_id=original.id AND f.allocation_journal_id=allocation.id)
    ) net ON true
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
      AND p.customer_gross_minor=a.amount_minor-COALESCE((SELECT sum(x) FROM unnest(net.parts) x),0)
      AND p.customer_gross_minor=p.partner_gross_minor+s.delivery_fee_minor+s.platform_fee_minor-COALESCE(net.parts[5],0)-COALESCE(net.parts[6],0)
      AND COALESCE(t.total_tcs_minor,0)-COALESCE(net.parts[4],0)=p.gst_tcs_minor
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
              ('delivery_fee_revenue',s.delivery_fee_minor-COALESCE(net.parts[5],0)),('platform_fee_revenue',s.platform_fee_minor-COALESCE(net.parts[6],0))) v(code,amount)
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
          AND NOT EXISTS (SELECT 1 FROM public.qa_component_refunds done WHERE done.refund_id=x.id)
          AND NOT (net.parts IS NOT NULL AND EXISTS (SELECT 1 FROM public.financial_journals j
              WHERE j.id=x.financial_journal_id AND j.source_type='sandbox_payment_refund' AND j.status='posted')))
      AND NOT EXISTS (SELECT 1 FROM public.billing_documents x WHERE x.order_id=o.id AND x.id<>d.id AND x.status='issued'
          AND (x.document_type<>'credit_note' OR (x.idempotency_key<>'refund:'||r.id||':merchant'
              AND NOT EXISTS (SELECT 1 FROM public.qa_component_refunds done WHERE done.credit_note_id=x.id)
              AND NOT (net.parts IS NOT NULL AND x.original_document_id=d.id AND EXISTS (
                SELECT 1 FROM public.payment_refunds old JOIN public.financial_journals j ON j.id=old.financial_journal_id
                WHERE old.order_id=o.id AND old.status='succeeded' AND x.idempotency_key='refund:'||old.id
                  AND j.source_type='sandbox_payment_refund' AND j.status='posted')))))
      AND EXISTS (SELECT 1 FROM public.financial_feature_config f WHERE f.singleton AND f.financial_posting_enabled
          AND f.sandbox_payment_enabled AND NOT (f.upi_enabled OR f.cod_enabled OR f.merchant_settlement_enabled
              OR f.payout_enabled OR f.real_money_enabled OR f.statutory_tax_enabled OR f.statutory_billing_enabled))
), candidate AS (
    SELECT * FROM eligible WHERE (SELECT count(*) FROM eligible)=1
), remaining AS (
    SELECT e.pid,i,e.buckets[i]-COALESCE((SELECT sum(x.components[i]) FROM public.qa_component_refunds x WHERE x.payable_id=e.pid),0) AS amount,
        e.buckets[i]+COALESCE(e.pre_refunded[i],0) AS original_amount
    FROM candidate e CROSS JOIN generate_series(1,7) i
), bounds AS (
    SELECT i,amount,original_amount,sum(amount) OVER (ORDER BY i) AS upper_bound,sum(amount) OVER () AS total,
        sum(original_amount) OVER (ORDER BY i) AS original_upper,sum(original_amount) OVER () AS original_total
    FROM remaining
), deltas AS (
    SELECT b.i,b.amount,CASE WHEN e.pre_refunded IS NULL THEN
        floor(b.upper_bound*e.amount_minor/NULLIF(b.total,0))-floor((b.upper_bound-b.amount)*e.amount_minor/NULLIF(b.total,0))
    ELSE
        floor(b.original_upper*(b.original_total-b.total+e.amount_minor)/NULLIF(b.original_total,0))
        -floor((b.original_upper-b.original_amount)*(b.original_total-b.total+e.amount_minor)/NULLIF(b.original_total,0))
        -(b.original_amount-b.amount) END::bigint AS delta
    FROM bounds b CROSS JOIN candidate e
    WHERE b.total>=e.amount_minor AND NOT EXISTS (SELECT 1 FROM remaining WHERE amount<0)
), plan AS (
    SELECT array_agg(delta ORDER BY i) AS parts FROM deltas
    HAVING count(*)=7 AND bool_and(delta>=0 AND delta<=amount)
)
SELECT e.pid,e.capture,e.original,e.allocation,e.invoice,e.receipt,e.provider,e.settled,e.tcs,e.tds,p.parts
FROM candidate e CROSS JOIN plan p WHERE p.parts IS NOT NULL;
$$;

CREATE OR REPLACE FUNCTION public.post_qa_component_refund(refund UUID,evidence UUID)
RETURNS UUID LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE target_order UUID; plan RECORD; note UUID; journal UUID; gross BIGINT; supply BIGINT;
        prior BIGINT; prior_supply BIGINT; original_supply BIGINT; baseline BIGINT[]; t RECORD; withholding RECORD;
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
    SELECT p.partner_gross_minor INTO STRICT original_supply FROM public.merchant_payable_snapshots p WHERE p.id=plan.payable_id;
    IF EXISTS (SELECT 1 FROM public.merchant_payable_snapshots p JOIN public.order_tax_snapshots s ON s.order_id=p.order_id
        WHERE p.id=plan.payable_id AND p.customer_gross_minor<s.grand_total_minor) THEN
        baseline := public.qa_pre_recognition_refund_components(target_order,NULL);
        IF baseline IS NULL THEN RAISE EXCEPTION 'missing verified original refund components'; END IF;
        prior := prior+baseline[4];
        prior_supply := prior_supply+baseline[1]+baseline[2]+baseline[3]+baseline[4];
        original_supply := original_supply+baseline[1]+baseline[2]+baseline[3]+baseline[4];
    END IF;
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
            floor(t.taxable_base_minor::numeric*(prior_supply+supply)/original_supply)::bigint
                -floor(t.taxable_base_minor::numeric*prior_supply/original_supply)::bigint,t.tcs_rate_bps,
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
            floor(withholding.gross_base_minor::numeric*(prior_supply+supply)/original_supply)::bigint
                -floor(withholding.gross_base_minor::numeric*prior_supply/original_supply)::bigint,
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

COMMIT;
