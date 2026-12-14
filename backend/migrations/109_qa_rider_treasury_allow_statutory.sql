-- Allow QA rider treasury simulation alongside statutory tax and billing flags.
-- Live/real-money gates remain strictly forbidden in QA treasury mode.
CREATE OR REPLACE FUNCTION public.qa_rider_treasury_enabled()
 RETURNS boolean
 LANGUAGE sql
 STABLE
 SET search_path TO 'pg_catalog', 'public', 'pg_temp'
AS $function$
    SELECT EXISTS (
        SELECT 1 FROM public.financial_feature_config f
        WHERE f.singleton
          AND f.financial_posting_enabled
          AND f.sandbox_rider_settlement_enabled
          AND NOT (
              f.upi_enabled
              OR f.cod_enabled
              OR f.merchant_settlement_enabled
              OR f.payout_enabled
              OR f.real_money_enabled
          )
    );
$function$;
