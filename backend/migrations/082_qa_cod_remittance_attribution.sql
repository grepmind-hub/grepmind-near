BEGIN;

-- Deliberately empty. A disposable QA operator can opt a rider into FIFO.
CREATE TABLE public.qa_cod_remittance_policies (
    rider_user_id UUID PRIMARY KEY REFERENCES public.users(id),
    method TEXT NOT NULL CHECK (method='fifo'),
    approval_reference TEXT NOT NULL CHECK (length(btrim(approval_reference))>=10)
);
CREATE TRIGGER qa_cod_remittance_policy_immutable BEFORE UPDATE OR DELETE ON public.qa_cod_remittance_policies
    FOR EACH ROW EXECUTE FUNCTION public.prevent_payment_refund_audit_mutation();

CREATE TABLE public.qa_cod_remittance_attributions (
    remittance_id UUID NOT NULL REFERENCES public.cod_remittances(id),
    collection_id UUID NOT NULL REFERENCES public.cod_collections(id),
    amount_minor BIGINT NOT NULL CHECK (amount_minor>0),
    PRIMARY KEY (remittance_id,collection_id)
);
CREATE INDEX qa_cod_remittance_attribution_collection_idx
    ON public.qa_cod_remittance_attributions(collection_id);
CREATE TRIGGER qa_cod_attribution_immutable BEFORE UPDATE OR DELETE ON public.qa_cod_remittance_attributions
    FOR EACH ROW EXECUTE FUNCTION public.prevent_payment_refund_audit_mutation();

CREATE FUNCTION public.attribute_verified_qa_cod_remittance()
RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
DECLARE allocated BIGINT;
BEGIN
    IF NEW.state<>'verified' OR OLD.state='verified' OR NOT EXISTS (
        SELECT 1 FROM public.qa_cod_remittance_policies p WHERE p.rider_user_id=NEW.rider_user_id AND p.method='fifo'
    ) THEN
        RETURN NEW;
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM public.financial_feature_config f WHERE f.singleton AND f.sandbox_cod_enabled
          AND f.financial_posting_enabled AND NOT (f.upi_enabled OR f.cod_enabled OR f.merchant_settlement_enabled
          OR f.payout_enabled OR f.real_money_enabled OR f.statutory_tax_enabled OR f.statutory_billing_enabled)
    ) OR NOT EXISTS (
        SELECT 1 FROM public.financial_journals j WHERE j.id=NEW.financial_journal_id
          AND j.status='posted' AND j.source_type='sandbox_cod_remittance' AND j.source_id=NEW.id::text
          AND j.source_event='verified' AND j.currency=NEW.currency
          AND EXISTS (
              SELECT 1 FROM public.financial_postings p JOIN public.financial_accounts a ON a.id=p.account_id
              WHERE p.journal_id=j.id
              HAVING count(*)=2 AND count(*) FILTER (WHERE p.currency=NEW.currency AND p.amount_minor=NEW.amount_minor
                  AND ((p.side='debit' AND a.account_code='synthetic_cash_remittance_clearing')
                    OR (p.side='credit' AND a.account_code='rider_cash_receivable')))=2
          )
    ) THEN
        RAISE EXCEPTION 'verified synthetic COD remittance evidence is required';
    END IF;
    -- Verification holds the rider row before posting. Also serialize here
    -- so alternate authorized writes cannot allocate the same cash twice.
    PERFORM pg_advisory_xact_lock(hashtextextended(NEW.rider_user_id::text,8201));
    IF EXISTS (
        SELECT 1 FROM public.cod_remittances r
        WHERE r.rider_user_id=NEW.rider_user_id AND r.state='verified' AND r.id<>NEW.id
          AND r.amount_minor <> (SELECT COALESCE(sum(a.amount_minor),0)
              FROM public.qa_cod_remittance_attributions a WHERE a.remittance_id=r.id)
    ) THEN
        RAISE EXCEPTION 'prior verified COD remittances require attribution review';
    END IF;
    WITH eligible AS (
        SELECT c.id,c.collected_at,c.amount_minor-COALESCE((
            SELECT sum(a.amount_minor) FROM public.qa_cod_remittance_attributions a WHERE a.collection_id=c.id
        ),0) AS available
        FROM public.cod_collections c
        JOIN public.customer_orders o ON o.id=c.order_id AND o.payment_method='cash_on_delivery'
        JOIN public.businesses b ON b.id=o.business_id AND b.is_synthetic
        JOIN public.cod_obligations ob ON ob.id=c.obligation_id AND ob.order_id=o.id
             AND ob.customer_user_id=o.customer_user_id AND ob.state='collected'
             AND ob.amount_minor=c.amount_minor AND ob.currency=c.currency
        JOIN public.financial_journals j ON j.id=c.financial_journal_id AND j.status='posted'
             AND j.source_type='sandbox_cod_collection' AND j.source_id=ob.id::text AND j.source_event='collected'
        WHERE c.rider_user_id=NEW.rider_user_id AND c.currency=NEW.currency
          AND c.environment='synthetic_qa' AND c.collected_at<=NEW.reviewed_at
    ), ordered AS (
        SELECT id,available,COALESCE(sum(available) OVER (ORDER BY collected_at,id
            ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING),0) AS prior
        FROM eligible WHERE available>0
    ), inserted AS (
        INSERT INTO public.qa_cod_remittance_attributions(remittance_id,collection_id,amount_minor)
        SELECT NEW.id,id,least(available,NEW.amount_minor-prior)
        FROM ordered WHERE prior<NEW.amount_minor
        RETURNING amount_minor
    )
    SELECT COALESCE(sum(amount_minor),0) INTO allocated FROM inserted;
    IF allocated<>NEW.amount_minor THEN
        RAISE EXCEPTION 'verified COD remittance exceeds eligible unattributed collections';
    END IF;
    RETURN NEW;
END;
$$;

REVOKE ALL ON FUNCTION public.attribute_verified_qa_cod_remittance() FROM PUBLIC;
GRANT SELECT ON public.cod_remittances, public.qa_cod_remittance_policies, public.qa_cod_remittance_attributions
    TO abashyaka_accounting_writer;
GRANT INSERT ON public.qa_cod_remittance_attributions TO abashyaka_accounting_writer;
ALTER FUNCTION public.attribute_verified_qa_cod_remittance() OWNER TO abashyaka_accounting_writer;
CREATE TRIGGER qa_cod_remittance_attribution AFTER UPDATE OF state ON public.cod_remittances
    FOR EACH ROW EXECUTE FUNCTION public.attribute_verified_qa_cod_remittance();
REVOKE ALL ON public.qa_cod_remittance_policies, public.qa_cod_remittance_attributions FROM PUBLIC, abashyaka_api;
GRANT SELECT ON public.qa_cod_remittance_attributions TO abashyaka_api;

COMMIT;
