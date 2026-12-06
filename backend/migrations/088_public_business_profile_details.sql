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

CREATE OR REPLACE VIEW public.ca_report_order_tax_basis AS
SELECT order_id,grand_total_minor,platform_discount_minor,is_synthetic_qa,order_source,delivery_tax_minor,platform_fee_tax_minor
FROM public.order_tax_snapshots;

CREATE VIEW public.ca_report_withholding_movements AS
SELECT 'gst_tcs'::text AS component,entry_type='deduction' AS recognized,total_tcs_minor AS amount_minor,created_at
FROM public.gst_tcs_entries
UNION ALL
SELECT 'income_tax_tds',entry_type='deduction',tds_amount_minor,created_at FROM public.income_tax_tds_entries;
REVOKE ALL ON public.ca_report_withholding_movements FROM PUBLIC;
GRANT SELECT ON public.ca_report_withholding_movements TO abashyaka_api;
COMMIT;

