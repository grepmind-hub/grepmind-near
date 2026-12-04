BEGIN;

-- First claims and the next successful processing step have no delay.
-- Wall-clock time can step backward between an event commit and a worker scan.
-- A fixed past timestamp avoids deferring ready work in that case, while
-- preserving explicitly scheduled retries and administratively scheduled work.
CREATE FUNCTION public.set_qa_accounting_ready_timestamp()
RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $$
BEGIN
    IF TG_OP='INSERT' THEN
        NEW.next_attempt_at := '1970-01-01 00:00:00+00'::timestamptz;
    ELSIF OLD.processing_state='pending' AND NEW.processing_state='merchant_posted' THEN
        NEW.next_attempt_at := '1970-01-01 00:00:00+00'::timestamptz;
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER qa_set_accounting_ready_timestamp
    BEFORE INSERT OR UPDATE OF processing_state ON public.qa_fulfillment_accounting_events
    FOR EACH ROW EXECUTE FUNCTION public.set_qa_accounting_ready_timestamp();
REVOKE ALL ON FUNCTION public.set_qa_accounting_ready_timestamp() FROM PUBLIC;

COMMIT;
