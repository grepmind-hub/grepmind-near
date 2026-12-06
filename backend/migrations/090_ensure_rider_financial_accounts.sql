-- Migration 090: Ensure rider_fulfillment_cost and rider_payable_liability exist in financial_accounts
-- Idempotent additive migration for environments upgraded from pre-040/062 baselines.

DO $$
DECLARE
    v_class TEXT;
    v_currency TEXT;
    v_side TEXT;
BEGIN
    SELECT account_class, currency, normal_side
    INTO v_class, v_currency, v_side
    FROM public.financial_accounts
    WHERE account_code = 'rider_fulfillment_cost';

    IF FOUND THEN
        IF v_class <> 'expense' OR v_currency <> 'INR' OR v_side <> 'debit' THEN
            RAISE EXCEPTION 'incompatible existing financial_account rider_fulfillment_cost: class=%, currency=%, side=%', v_class, v_currency, v_side;
        END IF;
    ELSE
        INSERT INTO public.financial_accounts (account_code, display_name, account_class, currency, normal_side, is_enabled)
        VALUES ('rider_fulfillment_cost', 'Rider delivery fulfillment expense', 'expense', 'INR', 'debit', true)
        ON CONFLICT (account_code) DO NOTHING;
    END IF;

    SELECT account_class, currency, normal_side
    INTO v_class, v_currency, v_side
    FROM public.financial_accounts
    WHERE account_code = 'rider_payable_liability';

    IF FOUND THEN
        IF v_class <> 'liability' OR v_currency <> 'INR' OR v_side <> 'credit' THEN
            RAISE EXCEPTION 'incompatible existing financial_account rider_payable_liability: class=%, currency=%, side=%', v_class, v_currency, v_side;
        END IF;
    ELSE
        INSERT INTO public.financial_accounts (account_code, display_name, account_class, currency, normal_side, is_enabled)
        VALUES ('rider_payable_liability', 'Rider delivery earnings payable liability', 'liability', 'INR', 'credit', true)
        ON CONFLICT (account_code) DO NOTHING;
    END IF;
END $$;
