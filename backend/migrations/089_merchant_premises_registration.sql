BEGIN;

CREATE FUNCTION public.merchant_premises_key(business_name text, address text, city_name text, postal text)
RETURNS text LANGUAGE sql IMMUTABLE PARALLEL SAFE SET search_path=pg_catalog,pg_temp AS $$
    SELECT regexp_replace(lower(coalesce(business_name,'')), '[^[:alnum:]]+', '', 'g') || '|' ||
           regexp_replace(lower(coalesce(address,'')), '[^[:alnum:]]+', '', 'g') || '|' ||
           regexp_replace(lower(coalesce(city_name,'')), '[^[:alnum:]]+', '', 'g') || '|' || coalesce(postal,'');
$$;

CREATE INDEX businesses_merchant_premises_idx
    ON public.businesses (public.merchant_premises_key(name,address_text,city,postal_code))
    WHERE status IN ('pending','pending_review','draft','approved','rejected');

CREATE FUNCTION public.guard_merchant_premises()
RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $$
DECLARE premises text;
DECLARE blocked_states text[];
BEGIN
    IF NEW.status NOT IN ('pending','pending_review','draft','approved') THEN RETURN NEW; END IF;
    IF NEW.postal_code IS NULL OR NEW.postal_code !~ '^[0-9]{6}$' THEN RETURN NEW; END IF;
    premises := public.merchant_premises_key(NEW.name,NEW.address_text,NEW.city,NEW.postal_code);
    IF TG_OP='UPDATE' THEN
        IF NEW.status=OLD.status AND premises=public.merchant_premises_key(OLD.name,OLD.address_text,OLD.city,OLD.postal_code) THEN
            RETURN NEW;
        END IF;
        IF NEW.status IN ('pending','pending_review','draft') AND OLD.status IN ('pending','pending_review','draft')
            AND premises=public.merchant_premises_key(OLD.name,OLD.address_text,OLD.city,OLD.postal_code) THEN
            RETURN NEW;
        END IF;
    END IF;
    PERFORM pg_advisory_xact_lock(hashtextextended('merchant-premises:'||premises,0));
    blocked_states := CASE WHEN TG_OP='UPDATE' AND NEW.status='approved' THEN ARRAY['approved']
        ELSE ARRAY['pending','pending_review','draft','approved'] END;
    IF EXISTS (SELECT 1 FROM public.businesses b WHERE b.id<>NEW.id
        AND b.status IN ('pending','pending_review','draft','approved') AND b.status=ANY(blocked_states)
        AND public.merchant_premises_key(b.name,b.address_text,b.city,b.postal_code)=premises) THEN
        RAISE EXCEPTION 'existing registration for these premises' USING ERRCODE='23505', CONSTRAINT='merchant_premises_registration';
    END IF;
    RETURN NEW;
END $$;

CREATE TRIGGER guard_merchant_premises_trigger
BEFORE INSERT OR UPDATE OF name,address_text,city,postal_code,status ON public.businesses
FOR EACH ROW EXECUTE FUNCTION public.guard_merchant_premises();

COMMIT;

