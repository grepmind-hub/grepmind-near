BEGIN;

CREATE TABLE public.qa_rider_treasury_sources (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    bank_reference TEXT NOT NULL UNIQUE CHECK (bank_reference ~ '^QA-BANK-[A-Za-z0-9_-]{3,64}$'),
    label TEXT NOT NULL CHECK (length(btrim(label)) BETWEEN 3 AND 100),
    created_by UUID NOT NULL REFERENCES public.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
CREATE TABLE public.qa_rider_treasury_funds (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    source_id UUID NOT NULL REFERENCES public.qa_rider_treasury_sources(id),
    evidence_reference TEXT NOT NULL UNIQUE CHECK (evidence_reference ~ '^QA-FUND-[A-Za-z0-9_-]{3,64}$'),
    amount_minor BIGINT NOT NULL CHECK (amount_minor BETWEEN 1 AND 1000000000000),
    reason TEXT NOT NULL CHECK (length(btrim(reason)) BETWEEN 5 AND 100),
    created_by UUID NOT NULL REFERENCES public.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
CREATE TABLE public.qa_rider_treasury_verifications (
    fund_id UUID PRIMARY KEY REFERENCES public.qa_rider_treasury_funds(id),
    actor_id UUID NOT NULL REFERENCES public.users(id),
    reason TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
CREATE TABLE public.qa_rider_treasury_reservations (
    batch_id UUID NOT NULL REFERENCES public.rider_settlement_batches(id),
    fund_id UUID NOT NULL REFERENCES public.qa_rider_treasury_verifications(fund_id),
    amount_minor BIGINT NOT NULL CHECK (amount_minor>0),
    actor_id UUID NOT NULL REFERENCES public.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY(batch_id,fund_id)
);
CREATE INDEX qa_rider_treasury_reservations_fund_idx ON public.qa_rider_treasury_reservations(fund_id);
CREATE TABLE public.qa_rider_treasury_release_requests (
    batch_id UUID PRIMARY KEY REFERENCES public.rider_settlement_batches(id),
    actor_id UUID NOT NULL REFERENCES public.users(id),
    reason TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
CREATE TABLE public.qa_rider_treasury_releases (
    batch_id UUID PRIMARY KEY REFERENCES public.qa_rider_treasury_release_requests(batch_id),
    actor_id UUID NOT NULL REFERENCES public.users(id),
    reason TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);

DO $$
DECLARE table_name TEXT;
BEGIN
    FOREACH table_name IN ARRAY ARRAY['sources','funds','verifications','reservations','release_requests','releases'] LOOP
        EXECUTE format('REVOKE ALL ON public.%I FROM PUBLIC, abashyaka_api', 'qa_rider_treasury_'||table_name);
        EXECUTE format('CREATE TRIGGER immutable_treasury_history BEFORE UPDATE OR DELETE ON public.%I
           FOR EACH ROW EXECUTE FUNCTION public.prevent_payment_refund_audit_mutation()', 'qa_rider_treasury_'||table_name);
    END LOOP;
END;
$$;

CREATE FUNCTION public.qa_rider_treasury_enabled()
RETURNS BOOLEAN LANGUAGE sql STABLE SET search_path=pg_catalog,pg_temp AS $$
    SELECT EXISTS (SELECT 1 FROM public.financial_feature_config f WHERE f.singleton
        AND f.financial_posting_enabled AND f.sandbox_rider_settlement_enabled
        AND NOT (f.upi_enabled OR f.cod_enabled OR f.merchant_settlement_enabled OR f.payout_enabled
            OR f.real_money_enabled OR f.statutory_tax_enabled OR f.statutory_billing_enabled));
$$;

CREATE VIEW public.qa_rider_treasury_reservation_status AS
SELECT r.*, b.status AS settlement_status, p.id AS transfer_id,
    CASE WHEN x.batch_id IS NOT NULL THEN 'released'
         WHEN p.status='succeeded' AND EXISTS (
             SELECT 1 FROM public.financial_journals j
             JOIN public.financial_postings l ON l.journal_id=j.id AND l.side='credit'
             JOIN public.financial_accounts a ON a.id=l.account_id AND a.account_code='simulated_payout_disbursement_clearing'
             WHERE j.id=p.disbursement_journal_id AND j.status='posted'
                AND j.source_type='payout_disbursement' AND l.amount_minor=p.amount_minor
         ) THEN 'executed' ELSE 'reserved' END AS funding_status,
    q.actor_id AS release_requested_by,q.reason AS release_request_reason,q.created_at AS release_requested_at,
    x.actor_id AS released_by,x.reason AS release_reason,x.created_at AS released_at
FROM public.qa_rider_treasury_reservations r
JOIN public.rider_settlement_batches b ON b.id=r.batch_id
LEFT JOIN public.payout_transfers p ON p.rider_batch_id=b.id
LEFT JOIN public.qa_rider_treasury_release_requests q ON q.batch_id=r.batch_id
LEFT JOIN public.qa_rider_treasury_releases x ON x.batch_id=r.batch_id;

CREATE VIEW public.qa_rider_treasury_balances AS
SELECT f.id,f.source_id,f.evidence_reference,f.amount_minor,f.created_by,f.reason,
    v.actor_id AS verified_by,v.reason AS verification_reason,v.created_at AS verified_at,
    CASE WHEN v.fund_id IS NULL THEN 0 ELSE f.amount_minor END AS verified_minor,
    COALESCE(sum(r.amount_minor) FILTER (WHERE r.funding_status='reserved'),0)::bigint AS reserved_minor,
    COALESCE(sum(r.amount_minor) FILTER (WHERE r.funding_status='executed'),0)::bigint AS executed_minor,
    (CASE WHEN v.fund_id IS NULL THEN 0 ELSE f.amount_minor END
        -COALESCE(sum(r.amount_minor) FILTER (WHERE r.funding_status<>'released'),0))::bigint AS available_minor
FROM public.qa_rider_treasury_funds f
LEFT JOIN public.qa_rider_treasury_verifications v ON v.fund_id=f.id
LEFT JOIN public.qa_rider_treasury_reservation_status r ON r.fund_id=f.id
GROUP BY f.id,v.fund_id,v.actor_id,v.reason,v.created_at;

CREATE VIEW public.qa_rider_treasury_pending_batches AS
SELECT id,net_payout_minor,status,created_at
FROM public.rider_settlement_batches WHERE status IN ('draft','reviewed');

CREATE FUNCTION public.guard_qa_rider_treasury_transfer()
RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $$
BEGIN
    IF NEW.rider_batch_id IS NOT NULL AND (
        NOT public.qa_rider_treasury_enabled() OR NEW.amount_minor<>(
            SELECT COALESCE(sum(amount_minor),0) FROM public.qa_rider_treasury_reservation_status
            WHERE batch_id=NEW.rider_batch_id AND settlement_status='approved' AND funding_status='reserved'
                AND release_requested_by IS NULL
        )
    ) THEN RAISE EXCEPTION 'rider transfer requires verified treasury reservation'; END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER qa_rider_treasury_transfer_guard BEFORE INSERT ON public.payout_transfers
    FOR EACH ROW EXECUTE FUNCTION public.guard_qa_rider_treasury_transfer();

CREATE FUNCTION public.reserve_qa_rider_treasury()
RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,public,pg_temp AS $$
DECLARE remaining BIGINT:=NEW.net_payout_minor;
DECLARE fund RECORD;
DECLARE reserved BIGINT;
BEGIN
    IF NEW.status<>'approved' OR OLD.status='approved' THEN RETURN NEW; END IF;
    IF OLD.status NOT IN ('draft','reviewed') OR NOT public.qa_rider_treasury_enabled() OR
       NOT public.financial_actor_has_permission(NEW.approved_by,'finance.post') THEN
        RAISE EXCEPTION 'QA rider treasury approval forbidden';
    END IF;
    IF NEW.net_payout_minor<>(SELECT COALESCE(sum(i.amount_minor),0)
        FROM public.rider_settlement_batch_items i
        JOIN public.rider_earning_entries e ON e.id=i.earning_entry_id AND e.rider_user_id=NEW.rider_user_id
        JOIN public.rider_compensation_policies p ON p.id=e.policy_id AND p.is_synthetic
        JOIN public.rider_earning_financial_mappings m ON m.earning_entry_id=e.id AND m.amount_minor=i.amount_minor
        JOIN public.financial_journals j ON j.id=m.financial_journal_id AND j.status='posted'
        WHERE i.batch_id=NEW.id AND i.rider_user_id=NEW.rider_user_id AND i.status='allocated'
          AND e.amount_minor=i.amount_minor) THEN
        RAISE EXCEPTION 'treasury reservation requires posted synthetic rider earnings';
    END IF;
    PERFORM pg_advisory_xact_lock(84000001);
    FOR fund IN SELECT id,available_minor FROM public.qa_rider_treasury_balances
                WHERE available_minor>0 ORDER BY id LOOP
        reserved:=least(fund.available_minor,remaining);
        INSERT INTO public.qa_rider_treasury_reservations(batch_id,fund_id,amount_minor,actor_id)
        VALUES(NEW.id,fund.id,reserved,NEW.approved_by);
        remaining:=remaining-reserved;
        EXIT WHEN remaining=0;
    END LOOP;
    IF remaining<>0 THEN RAISE EXCEPTION 'INSUFFICIENT_TREASURY_FUNDING'; END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER qa_rider_treasury_reserve BEFORE UPDATE OF status ON public.rider_settlement_batches
    FOR EACH ROW EXECUTE FUNCTION public.reserve_qa_rider_treasury();

CREATE FUNCTION public.qa_rider_treasury_action(operation TEXT, actor UUID, target UUID, reference TEXT, amount BIGINT, explanation TEXT)
RETURNS TEXT LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,public,pg_temp AS $$
DECLARE result UUID;
DECLARE maker UUID;
DECLARE existing RECORD;
DECLARE state TEXT;
BEGIN
    IF NOT public.financial_actor_has_permission(actor,CASE WHEN operation IN ('source','register','verify')
        THEN 'finance.configure' ELSE 'finance.post' END) THEN RETURN 'forbidden'; END IF;
    IF NOT public.qa_rider_treasury_enabled() THEN RETURN 'disabled'; END IF;
    IF explanation IS NULL OR length(btrim(explanation)) NOT BETWEEN 5 AND 100 THEN RETURN 'invalid'; END IF;
    IF operation='source' THEN
        IF reference IS NULL OR reference !~ '^QA-BANK-[A-Za-z0-9_-]{3,64}$' THEN RETURN 'invalid'; END IF;
        INSERT INTO public.qa_rider_treasury_sources(bank_reference,label,created_by)
        VALUES(reference,btrim(explanation),actor) ON CONFLICT(bank_reference) DO NOTHING RETURNING id INTO result;
        IF result IS NULL THEN
            SELECT id,label,created_by INTO existing FROM public.qa_rider_treasury_sources WHERE bank_reference=reference;
            IF existing.label<>btrim(explanation) OR existing.created_by<>actor THEN RETURN 'conflict'; END IF;
            result:=existing.id;
        END IF;
    ELSIF operation='register' THEN
        IF reference IS NULL OR reference !~ '^QA-FUND-[A-Za-z0-9_-]{3,64}$'
           OR amount IS NULL OR amount NOT BETWEEN 1 AND 1000000000000
           OR NOT EXISTS (SELECT 1 FROM public.qa_rider_treasury_sources WHERE id=target) THEN RETURN 'invalid'; END IF;
        INSERT INTO public.qa_rider_treasury_funds(source_id,evidence_reference,amount_minor,created_by,reason)
        VALUES(target,reference,amount,actor,btrim(explanation)) ON CONFLICT(evidence_reference) DO NOTHING RETURNING id INTO result;
        IF result IS NULL THEN
            SELECT id,source_id,amount_minor,created_by,reason INTO existing FROM public.qa_rider_treasury_funds WHERE evidence_reference=reference;
            IF existing.source_id<>target OR existing.amount_minor<>amount OR existing.created_by<>actor
                OR existing.reason<>btrim(explanation) THEN RETURN 'conflict'; END IF;
            result:=existing.id;
        END IF;
    ELSIF operation='verify' THEN
        SELECT created_by INTO maker FROM public.qa_rider_treasury_funds WHERE id=target;
        IF NOT FOUND THEN RETURN 'not_found'; END IF;
        IF maker=actor THEN RETURN 'forbidden'; END IF;
        INSERT INTO public.qa_rider_treasury_verifications(fund_id,actor_id,reason)
        VALUES(target,actor,btrim(explanation)) ON CONFLICT(fund_id) DO NOTHING;
        result:=target;
    ELSIF operation IN ('request-release','approve-release') THEN
        SELECT status INTO state FROM public.rider_settlement_batches WHERE id=target FOR UPDATE;
        IF NOT FOUND THEN RETURN 'not_found'; END IF;
        SELECT actor_id INTO maker FROM public.qa_rider_treasury_release_requests WHERE batch_id=target;
        IF operation='approve-release' AND maker=actor THEN RETURN 'forbidden'; END IF;
        IF operation='approve-release' AND EXISTS (SELECT 1 FROM public.qa_rider_treasury_releases WHERE batch_id=target) THEN
            RETURN target::text;
        END IF;
        IF state<>'approved' OR EXISTS (SELECT 1 FROM public.payout_transfers WHERE rider_batch_id=target)
           OR NOT EXISTS (SELECT 1 FROM public.qa_rider_treasury_reservations WHERE batch_id=target) THEN RETURN 'conflict'; END IF;
        IF operation='request-release' THEN
            IF maker IS NOT NULL AND maker<>actor THEN RETURN 'conflict'; END IF;
            INSERT INTO public.qa_rider_treasury_release_requests(batch_id,actor_id,reason)
            VALUES(target,actor,btrim(explanation)) ON CONFLICT(batch_id) DO NOTHING;
        ELSE
            IF maker IS NULL THEN RETURN 'conflict'; END IF;
            PERFORM pg_advisory_xact_lock(84000001);
            INSERT INTO public.qa_rider_treasury_releases(batch_id,actor_id,reason) VALUES(target,actor,btrim(explanation));
            UPDATE public.rider_settlement_batch_items SET status='released' WHERE batch_id=target AND status='allocated';
            UPDATE public.rider_settlement_batches SET status='cancelled' WHERE id=target;
        END IF;
        result:=target;
    ELSE RETURN 'invalid';
    END IF;
    RETURN result::text;
END;
$$;

REVOKE ALL ON FUNCTION public.qa_rider_treasury_action(TEXT,UUID,UUID,TEXT,BIGINT,TEXT),
    public.reserve_qa_rider_treasury() FROM PUBLIC;
GRANT SELECT ON public.qa_rider_treasury_sources,public.qa_rider_treasury_funds,
    public.qa_rider_treasury_verifications,public.qa_rider_treasury_reservations,public.qa_rider_treasury_release_requests,
    public.qa_rider_treasury_releases,public.qa_rider_treasury_balances,public.rider_settlement_batches,
    public.rider_settlement_batch_items,public.rider_compensation_policies TO abashyaka_accounting_writer;
GRANT INSERT ON public.qa_rider_treasury_sources,public.qa_rider_treasury_funds,
    public.qa_rider_treasury_verifications,public.qa_rider_treasury_reservations,
    public.qa_rider_treasury_release_requests,public.qa_rider_treasury_releases TO abashyaka_accounting_writer;
GRANT UPDATE (status) ON public.rider_settlement_batches,public.rider_settlement_batch_items TO abashyaka_accounting_writer;
ALTER FUNCTION public.qa_rider_treasury_action(TEXT,UUID,UUID,TEXT,BIGINT,TEXT) OWNER TO abashyaka_accounting_writer;
ALTER FUNCTION public.reserve_qa_rider_treasury() OWNER TO abashyaka_accounting_writer;
GRANT EXECUTE ON FUNCTION public.qa_rider_treasury_action(TEXT,UUID,UUID,TEXT,BIGINT,TEXT) TO abashyaka_api;
GRANT SELECT ON public.qa_rider_treasury_sources,public.qa_rider_treasury_balances,
    public.qa_rider_treasury_reservation_status,public.qa_rider_treasury_pending_batches TO abashyaka_api;

COMMIT;
