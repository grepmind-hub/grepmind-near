BEGIN;

-- Approved synthetic merchant recognition credits earned commission directly.
-- Legacy balances in platform_commission_clearing remain unchanged.
INSERT INTO public.financial_accounts(account_code,display_name,account_class,currency,normal_side)
VALUES ('platform_commission_revenue','Platform commission revenue','revenue','INR','credit');

-- Keep the original net-payable equation and allow statutory deductions only
-- for the version that records and posts those components.
ALTER TABLE public.merchant_payable_snapshots
    DROP CONSTRAINT merchant_payable_snapshots_authorized_deductions_minor_check,
    DROP CONSTRAINT merchant_payable_snapshots_calculation_version_check,
    ADD CONSTRAINT merchant_payable_statutory_deductions_check CHECK (
        (calculation_version = 1 AND authorized_deductions_minor = 0)
        OR (
            calculation_version = 2
            AND commission_gst_minor >= 0 AND gst_tcs_minor >= 0 AND income_tax_tds_minor >= 0
            AND authorized_deductions_minor = commission_gst_minor + gst_tcs_minor + income_tax_tds_minor
        )
    );

COMMIT;
