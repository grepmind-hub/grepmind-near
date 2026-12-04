BEGIN;
ALTER TABLE public.platform_legal_profiles
    ADD COLUMN public_details JSONB NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(public_details)='object'),
    ADD COLUMN is_synthetic_profile BOOLEAN NOT NULL DEFAULT false;

CREATE VIEW public.approved_public_platform_registrations AS
SELECT legal_profile_id,registration_type,registration_number
FROM public.platform_registrations
WHERE status='approved' AND legal_profile_id IS NOT NULL
    AND registration_type IN ('gst_regular','gst_tcs','fssai_central')
    AND (issued_at IS NULL OR issued_at <= (now() AT TIME ZONE 'Asia/Kolkata')::date)
    AND (expires_at IS NULL OR expires_at >= (now() AT TIME ZONE 'Asia/Kolkata')::date)
    AND (CASE WHEN registration_type='fssai_central' THEN registration_number ~ '^[0-9]{14}$'
         ELSE registration_number ~ '^[0-9]{2}[A-Z]{5}[0-9]{4}[A-Z][1-9A-Z]Z[0-9A-Z]$' END);
REVOKE ALL ON public.approved_public_platform_registrations FROM PUBLIC;
GRANT SELECT ON public.approved_public_platform_registrations TO abashyaka_api;
COMMIT;

