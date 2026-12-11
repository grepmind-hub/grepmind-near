BEGIN;

-- QA-only until separately approved for any shared environment.
DO $guard$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname='abashyaka_api')
     OR EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname='abashyaka_cod_projection_writer')
     OR pg_catalog.has_schema_privilege('abashyaka_api','public','CREATE') THEN
    RAISE EXCEPTION 'unsafe COD projection role configuration';
  END IF;
END $guard$;
CREATE ROLE abashyaka_cod_projection_writer NOLOGIN NOINHERIT NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS;
CREATE TABLE public.customer_cod_payment_projection (
  order_id uuid PRIMARY KEY REFERENCES public.customer_orders(id) ON DELETE RESTRICT,
  payment_method text NOT NULL DEFAULT 'cash_on_delivery' CHECK (payment_method='cash_on_delivery'),
  customer_status text NOT NULL CHECK (customer_status IN ('due_on_delivery','cash_collected','confirmation_pending','under_review')),
  amount_due_minor bigint NOT NULL CHECK (amount_due_minor>0),
  verified_collected_minor bigint,
  outstanding_minor bigint,
  currency char(3) NOT NULL CHECK (currency='INR'),
  source_collection_id uuid UNIQUE REFERENCES public.cod_collections(id) ON DELETE RESTRICT,
  projection_version integer NOT NULL DEFAULT 1 CHECK (projection_version=1),
  updated_at timestamptz NOT NULL DEFAULT pg_catalog.clock_timestamp(),
  CHECK ((customer_status='cash_collected' AND source_collection_id IS NOT NULL
      AND verified_collected_minor IS NOT NULL AND verified_collected_minor=amount_due_minor
      AND outstanding_minor IS NOT NULL AND outstanding_minor=0)
    OR (customer_status<>'cash_collected' AND source_collection_id IS NULL
      AND verified_collected_minor IS NULL AND outstanding_minor IS NULL))
);
ALTER TABLE public.customer_cod_payment_projection OWNER TO abashyaka_cod_projection_writer;
REVOKE ALL ON public.customer_cod_payment_projection FROM PUBLIC, abashyaka_api;
GRANT SELECT (order_id,payment_method,customer_status,amount_due_minor,verified_collected_minor,outstanding_minor,currency,projection_version,updated_at)
  ON public.customer_cod_payment_projection TO abashyaka_api;
GRANT USAGE ON SCHEMA public TO abashyaka_cod_projection_writer;
GRANT SELECT (id,customer_user_id,payment_method,status,currency,grand_total) ON public.customer_orders TO abashyaka_cod_projection_writer;
GRANT SELECT (id,order_id,customer_user_id,state,amount_minor,currency) ON public.cod_obligations TO abashyaka_cod_projection_writer;
GRANT SELECT (id,obligation_id,order_id,job_id,assignment_id,rider_user_id,amount_minor,currency,environment,financial_journal_id) ON public.cod_collections TO abashyaka_cod_projection_writer;
GRANT SELECT (id,order_id,execution_state) ON public.delivery_jobs TO abashyaka_cod_projection_writer;
GRANT SELECT (id,job_id,rider_user_id,state) ON public.delivery_assignments TO abashyaka_cod_projection_writer;
GRANT SELECT (job_id,purpose,issued_by,consumed_at,invalidated_at) ON public.delivery_verification_codes TO abashyaka_cod_projection_writer;
GRANT SELECT (job_id,event_type,actor_type,actor_user_id,from_state,to_state) ON public.delivery_execution_events TO abashyaka_cod_projection_writer;
GRANT SELECT (id,status,source_type,source_id,source_event,currency) ON public.financial_journals TO abashyaka_cod_projection_writer;

CREATE FUNCTION public.project_cod_obligation_108() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $fn$
BEGIN
  INSERT INTO public.customer_cod_payment_projection(order_id,customer_status,amount_due_minor,currency)
  SELECT o.id,'due_on_delivery',ob.amount_minor,ob.currency
    FROM public.cod_obligations ob JOIN public.customer_orders o ON o.id=ob.order_id
   WHERE ob.id=NEW.id AND ob.customer_user_id=o.customer_user_id AND o.payment_method='cash_on_delivery'
     AND ob.amount_minor=round(o.grand_total*100)::bigint AND ob.currency=o.currency
  ON CONFLICT (order_id) DO NOTHING;
  RETURN NULL;
END $fn$;
ALTER FUNCTION public.project_cod_obligation_108() OWNER TO abashyaka_cod_projection_writer;
REVOKE ALL ON FUNCTION public.project_cod_obligation_108() FROM PUBLIC, abashyaka_api;
CREATE CONSTRAINT TRIGGER cod_projection_obligation_108 AFTER INSERT ON public.cod_obligations
  DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION public.project_cod_obligation_108();

CREATE FUNCTION public.project_cod_collection_108() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $fn$
DECLARE valid_evidence boolean;
BEGIN
  SELECT EXISTS (
    SELECT 1 FROM public.cod_collections c
    JOIN public.cod_obligations ob ON ob.id=c.obligation_id AND ob.order_id=c.order_id AND ob.state='collected'
    JOIN public.customer_orders o ON o.id=ob.order_id AND o.customer_user_id=ob.customer_user_id
    JOIN public.financial_journals j ON j.id=c.financial_journal_id
    JOIN public.delivery_jobs dj ON dj.id=c.job_id AND dj.order_id=o.id AND dj.execution_state='delivered'
    JOIN public.delivery_assignments da ON da.id=c.assignment_id AND da.job_id=dj.id AND da.rider_user_id=c.rider_user_id AND da.state='released'
    WHERE c.id=NEW.id AND o.payment_method='cash_on_delivery' AND o.status='delivered'
      AND c.environment='synthetic_qa' AND ob.currency=o.currency AND c.currency=ob.currency
      AND ob.amount_minor=round(o.grand_total*100)::bigint AND c.amount_minor=ob.amount_minor
      AND j.status='posted' AND j.source_type='sandbox_cod_collection' AND j.source_id=ob.id::text AND j.source_event='collected' AND j.currency=c.currency
      AND EXISTS (SELECT 1 FROM public.delivery_verification_codes v WHERE v.job_id=dj.id AND v.purpose='delivery' AND v.issued_by=o.customer_user_id AND v.consumed_at IS NOT NULL AND v.invalidated_at IS NULL)
      AND EXISTS (SELECT 1 FROM public.delivery_execution_events e WHERE e.job_id=dj.id AND e.event_type='customer_otp_verified' AND e.actor_type='rider' AND e.actor_user_id=c.rider_user_id AND e.from_state='en_route' AND e.to_state='delivered')
  ) INTO valid_evidence;
  IF valid_evidence THEN
    INSERT INTO public.customer_cod_payment_projection(order_id,customer_status,amount_due_minor,verified_collected_minor,outstanding_minor,currency,source_collection_id)
    SELECT c.order_id,'cash_collected',c.amount_minor,c.amount_minor,0,c.currency,c.id FROM public.cod_collections c WHERE c.id=NEW.id
    ON CONFLICT (order_id) DO UPDATE SET customer_status=EXCLUDED.customer_status,amount_due_minor=EXCLUDED.amount_due_minor,
      verified_collected_minor=EXCLUDED.verified_collected_minor,outstanding_minor=0,currency=EXCLUDED.currency,
      source_collection_id=EXCLUDED.source_collection_id,updated_at=pg_catalog.clock_timestamp()
      WHERE public.customer_cod_payment_projection.source_collection_id IS NULL;
  ELSE
    UPDATE public.customer_cod_payment_projection SET customer_status='confirmation_pending',updated_at=pg_catalog.clock_timestamp()
      WHERE order_id=NEW.order_id AND source_collection_id IS NULL;
  END IF;
  RETURN NULL;
END $fn$;
ALTER FUNCTION public.project_cod_collection_108() OWNER TO abashyaka_cod_projection_writer;
REVOKE ALL ON FUNCTION public.project_cod_collection_108() FROM PUBLIC, abashyaka_api;
CREATE CONSTRAINT TRIGGER cod_projection_collection_108 AFTER INSERT ON public.cod_collections
  DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION public.project_cod_collection_108();

DO $verify$
BEGIN
  IF pg_catalog.pg_has_role('abashyaka_api','abashyaka_cod_projection_writer','MEMBER')
    OR pg_catalog.has_table_privilege('abashyaka_api','public.customer_cod_payment_projection','INSERT,UPDATE,DELETE,TRUNCATE')
    OR pg_catalog.has_column_privilege('abashyaka_api','public.customer_cod_payment_projection','source_collection_id','SELECT')
    OR EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname='abashyaka_cod_projection_writer' AND (rolcanlogin OR rolsuper OR rolcreatedb OR rolcreaterole OR rolreplication OR rolbypassrls)) THEN
    RAISE EXCEPTION 'unsafe COD projection privileges';
  END IF;
END $verify$;
COMMIT;
