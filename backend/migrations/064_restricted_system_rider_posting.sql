BEGIN;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname='abashyaka_accounting_writer') THEN
        CREATE ROLE abashyaka_accounting_writer NOLOGIN NOINHERIT;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname='abashyaka_accounting_writer'
               AND (rolcanlogin OR rolsuper OR rolcreaterole OR rolcreatedb OR rolreplication OR rolbypassrls))
       OR pg_has_role('abashyaka_api','abashyaka_accounting_writer','MEMBER')
       OR has_schema_privilege('abashyaka_api','public','CREATE') THEN
        RAISE EXCEPTION 'unsafe accounting writer role configuration';
    END IF;
END;
$$;

ALTER TABLE financial_journals
    ADD COLUMN system_actor TEXT,
    ADD CONSTRAINT financial_journal_system_actor_check CHECK (
        system_actor IS NULL OR (system_actor = 'qa_accounting' AND actor_user_id IS NULL)
    );
ALTER TABLE financial_audit_events ADD COLUMN system_actor TEXT;

CREATE FUNCTION eligible_system_rider_earning(earning_id UUID)
RETURNS TABLE (rider_id UUID, amount BIGINT)
LANGUAGE sql STABLE SET search_path = pg_catalog, public AS $$
    SELECT e.rider_user_id, e.amount_minor
    FROM rider_earning_entries e
    JOIN delivery_jobs j ON j.id=e.delivery_job_id AND j.order_id=e.order_id
    JOIN customer_orders o ON o.id=e.order_id
    JOIN businesses b ON b.id=o.business_id
    JOIN rider_compensation_policies p ON p.id=e.policy_id AND p.version=e.policy_version
    JOIN delivery_assignments a ON a.id=e.assignment_id AND a.job_id=j.id AND a.rider_user_id=e.rider_user_id
    WHERE e.id=earning_id AND e.entry_type='delivery_earning' AND e.source_event='customer_otp_verified'
      AND e.currency='INR' AND e.amount_minor>0 AND e.amount_minor=e.rate_snapshot_minor
      AND b.is_synthetic AND p.is_synthetic AND o.status='delivered' AND j.execution_state='delivered'
      AND EXISTS (SELECT 1 FROM delivery_execution_events v WHERE v.job_id=j.id
                  AND v.event_type='customer_otp_verified' AND v.to_state='delivered')
      AND EXISTS (SELECT 1 FROM financial_feature_config f WHERE f.singleton
                  AND f.financial_posting_enabled AND f.sandbox_rider_settlement_enabled
                  AND NOT (f.upi_enabled OR f.cod_enabled OR f.merchant_settlement_enabled OR f.payout_enabled
                           OR f.real_money_enabled OR f.statutory_tax_enabled OR f.statutory_billing_enabled));
$$;

CREATE FUNCTION valid_system_rider_earning_journal(journal UUID, source TEXT)
RETURNS BOOLEAN LANGUAGE sql STABLE SET search_path = pg_catalog, public AS $$
    SELECT EXISTS (
        SELECT 1 FROM eligible_system_rider_earning(source::uuid) e
        JOIN financial_postings p ON p.journal_id=journal
        JOIN financial_accounts a ON a.id=p.account_id
        GROUP BY e.amount
        HAVING count(*)=2
           AND count(*) FILTER (WHERE a.account_code='rider_fulfillment_cost' AND p.side='debit' AND p.amount_minor=e.amount)=1
           AND count(*) FILTER (WHERE a.account_code='rider_payable_liability' AND p.side='credit' AND p.amount_minor=e.amount)=1
    );
$$;

CREATE OR REPLACE FUNCTION prevent_posted_financial_journal_mutation()
RETURNS trigger LANGUAGE plpgsql SET search_path = pg_catalog, public, pg_temp AS $$
DECLARE journal_status TEXT; posting_enabled BOOLEAN; sandbox_payment BOOLEAN; sandbox_cod BOOLEAN;
BEGIN
    IF TG_TABLE_NAME='financial_journals' THEN
        IF TG_OP='INSERT' THEN
            IF NEW.system_actor IS NOT NULL AND current_user <> 'abashyaka_accounting_writer' THEN
                RAISE EXCEPTION 'system journals require the restricted accounting writer';
            END IF;
            IF NEW.status<>'draft' OR NEW.posted_at IS NOT NULL THEN RAISE EXCEPTION 'financial journals must be created as drafts'; END IF;
            RETURN NEW;
        END IF;
        IF OLD.status='posted' THEN RAISE EXCEPTION 'posted financial journals are immutable; create a reversal'; END IF;
        IF TG_OP='UPDATE' AND (NEW.id,NEW.currency,NEW.source_type,NEW.source_id,NEW.source_event,NEW.idempotency_key,NEW.request_fingerprint,NEW.description,NEW.reason,NEW.reverses_journal_id,NEW.actor_user_id,NEW.system_actor,NEW.created_at)
           IS DISTINCT FROM (OLD.id,OLD.currency,OLD.source_type,OLD.source_id,OLD.source_event,OLD.idempotency_key,OLD.request_fingerprint,OLD.description,OLD.reason,OLD.reverses_journal_id,OLD.actor_user_id,OLD.system_actor,OLD.created_at) THEN RAISE EXCEPTION 'financial journal identity is immutable'; END IF;
        IF TG_OP='UPDATE' AND NOT (OLD.status='draft' AND NEW.status='posted') THEN RAISE EXCEPTION 'only draft to posted journal transition is allowed'; END IF;
        IF TG_OP='UPDATE' AND NEW.status='posted' THEN
            SELECT financial_posting_enabled,sandbox_payment_enabled AND NOT upi_enabled AND NOT cod_enabled AND NOT merchant_settlement_enabled AND NOT real_money_enabled,
                   sandbox_cod_enabled AND NOT upi_enabled AND NOT cod_enabled AND NOT merchant_settlement_enabled AND NOT real_money_enabled
              INTO posting_enabled,sandbox_payment,sandbox_cod FROM financial_feature_config WHERE singleton=true;
            IF NEW.system_actor IS NOT NULL THEN
                IF current_user <> 'abashyaka_accounting_writer'
                   OR NEW.source_type <> 'rider_earning_accrual' OR NEW.source_event <> 'earning_recognized'
                   OR NEW.currency <> 'INR' OR NEW.reverses_journal_id IS NOT NULL
                   OR NEW.idempotency_key <> 'rider-accrual:'||NEW.source_id
                   OR NOT valid_system_rider_earning_journal(NEW.id, NEW.source_id) THEN
                    RAISE EXCEPTION 'invalid system rider earning journal';
                END IF;
            ELSIF NEW.actor_user_id IS NULL AND NEW.source_type IN ('sandbox_payment_capture','sandbox_payment_refund') THEN
                IF NOT COALESCE(posting_enabled AND sandbox_payment,false) OR NEW.reverses_journal_id IS NOT NULL THEN RAISE EXCEPTION 'sandbox payment journal posting is disabled'; END IF;
            ELSIF NEW.actor_user_id IS NULL AND NEW.source_type IN ('sandbox_cod_collection','sandbox_cod_remittance') THEN
                IF NOT COALESCE(posting_enabled AND sandbox_cod,false) OR NEW.reverses_journal_id IS NOT NULL THEN RAISE EXCEPTION 'sandbox COD journal posting is disabled'; END IF;
            ELSE
                IF NOT financial_actor_has_permission(NEW.actor_user_id,CASE WHEN NEW.reverses_journal_id IS NULL THEN 'finance.post' ELSE 'finance.reverse' END) THEN RAISE EXCEPTION 'financial journal post requires an active authorized actor'; END IF;
                IF NOT COALESCE(posting_enabled,false) THEN RAISE EXCEPTION 'financial journal posting is disabled'; END IF;
            END IF;
        END IF;
        IF TG_OP='DELETE' THEN RAISE EXCEPTION 'financial journals cannot be deleted'; END IF;
        RETURN NEW;
    END IF;
    IF TG_OP='INSERT' AND NOT EXISTS(SELECT 1 FROM financial_accounts WHERE id=NEW.account_id AND currency=NEW.currency AND is_enabled) THEN RAISE EXCEPTION 'financial posting account must be enabled and match journal currency'; END IF;
    SELECT status INTO journal_status FROM financial_journals WHERE id=COALESCE(NEW.journal_id,OLD.journal_id) FOR UPDATE;
    IF journal_status='posted' THEN RAISE EXCEPTION 'postings for a posted financial journal are immutable'; END IF;
    IF TG_OP='DELETE' THEN RETURN OLD; END IF;
    RETURN NEW;
END;
$$;

CREATE OR REPLACE FUNCTION audit_financial_journal_posting()
RETURNS trigger LANGUAGE plpgsql SET search_path = pg_catalog, public, pg_temp AS $$
BEGIN
    INSERT INTO financial_audit_events(actor_user_id,system_actor,event_type,journal_id,reason,metadata)
    VALUES(NEW.actor_user_id,NEW.system_actor,
           CASE WHEN NEW.reverses_journal_id IS NULL THEN 'journal_posted' ELSE 'journal_reversed' END,
           NEW.id,NEW.reason,jsonb_build_object('source_type',NEW.source_type,'source_event',NEW.source_event,'source_id',NEW.source_id));
    RETURN NEW;
END;
$$;

CREATE FUNCTION guard_system_financial_audit_actor()
RETURNS trigger LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$
BEGIN
    IF NEW.system_actor IS NOT NULL AND current_user <> 'abashyaka_accounting_writer' THEN
        RAISE EXCEPTION 'system financial audit events require the restricted accounting writer';
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER financial_audit_system_actor_guard
    BEFORE INSERT ON financial_audit_events FOR EACH ROW
    EXECUTE FUNCTION guard_system_financial_audit_actor();

-- This internal operation accepts only the earning ID and derives both lines.
CREATE FUNCTION post_system_rider_earning(earning_id UUID)
RETURNS UUID LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
    earning RECORD;
    journal UUID;
BEGIN
    PERFORM 1 FROM public.rider_earning_entries WHERE id=earning_id FOR UPDATE;
    SELECT financial_journal_id INTO journal FROM public.rider_earning_financial_mappings WHERE earning_entry_id=earning_id;
    IF FOUND THEN RETURN journal; END IF;

    SELECT * INTO earning FROM public.eligible_system_rider_earning(earning_id);
    IF NOT FOUND THEN RAISE EXCEPTION 'system rider earning is ineligible'; END IF;

    INSERT INTO public.financial_journals(currency,source_type,source_id,source_event,idempotency_key,
                                   request_fingerprint,description,reason,system_actor)
    VALUES ('INR','rider_earning_accrual',earning_id::text,'earning_recognized','rider-accrual:'||earning_id,
            sha256(convert_to('qa_accounting:rider-accrual:'||earning_id||':'||earning.amount,'UTF8')),
            'Recognize verified synthetic rider earning','Synthetic delivery completion','qa_accounting')
    RETURNING id INTO journal;

    INSERT INTO public.financial_postings(journal_id,account_id,currency,side,amount_minor)
    SELECT journal,id,'INR',CASE account_code WHEN 'rider_fulfillment_cost' THEN 'debit' ELSE 'credit' END,earning.amount
    FROM public.financial_accounts WHERE currency='INR' AND account_code IN ('rider_fulfillment_cost','rider_payable_liability');

    UPDATE public.financial_journals SET status='posted',posted_at=now() WHERE id=journal;
    INSERT INTO public.rider_earning_financial_mappings(earning_entry_id,financial_journal_id,rider_user_id,amount_minor)
    VALUES (earning_id,journal,earning.rider_id,earning.amount);
    RETURN journal;
END;
$$;

REVOKE EXECUTE ON FUNCTION post_system_rider_earning(UUID) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION post_system_rider_earning(UUID) TO abashyaka_api;
GRANT USAGE ON SCHEMA public TO abashyaka_accounting_writer;
GRANT SELECT ON rider_earning_entries, rider_earning_financial_mappings, delivery_jobs, customer_orders,
    businesses, rider_compensation_policies, delivery_assignments, delivery_execution_events,
    financial_feature_config, financial_accounts, financial_journals, financial_postings
    TO abashyaka_accounting_writer;
GRANT UPDATE (id) ON rider_earning_entries TO abashyaka_accounting_writer;
GRANT UPDATE (status,posted_at) ON financial_journals TO abashyaka_accounting_writer;
GRANT INSERT ON financial_journals, financial_postings, financial_audit_events, rider_earning_financial_mappings
    TO abashyaka_accounting_writer;
ALTER FUNCTION post_system_rider_earning(UUID) OWNER TO abashyaka_accounting_writer;

COMMIT;
