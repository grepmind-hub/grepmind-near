-- Stage 3: Commercial Policies, Subscriptions, GST TCS, Income-tax TDS & Component Settlements
-- Additive migration only. Preserves all historic migrations (001-058).

BEGIN;

-- 1. Commercial Policies Engine (Maker-Checker Approved, Effective-Dated)
CREATE TABLE commercial_policies (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    policy_name TEXT NOT NULL CHECK (char_length(btrim(policy_name)) BETWEEN 3 AND 160),
    policy_type TEXT NOT NULL CHECK (policy_type IN (
        'merchant_registration_fee','subscription_monthly','subscription_annual',
        'commission_category','commission_merchant_override','delivery_pricing',
        'platform_fee','handling_fee','advertisement_fee','featured_listing_fee',
        'promo_discount','merchant_discount','platform_discount'
    )),
    category_slug TEXT,
    business_id UUID REFERENCES businesses(id) ON DELETE RESTRICT,
    flat_amount_minor BIGINT NOT NULL DEFAULT 0 CHECK (flat_amount_minor >= 0),
    rate_bps INTEGER NOT NULL DEFAULT 0 CHECK (rate_bps BETWEEN 0 AND 10000),
    gst_rate_bps INTEGER NOT NULL DEFAULT 1800 CHECK (gst_rate_bps BETWEEN 0 AND 4000),
    effective_from TIMESTAMPTZ NOT NULL DEFAULT now(),
    effective_to TIMESTAMPTZ,
    status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','pending_approval','approved','expired','rejected')),
    rejection_reason TEXT,
    approval_reference TEXT,
    created_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    approved_by UUID REFERENCES users(id) ON DELETE RESTRICT,
    approved_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (effective_to IS NULL OR effective_to > effective_from),
    CHECK (approved_by IS NULL OR approved_by <> created_by)
);
CREATE INDEX commercial_policies_lookup_idx ON commercial_policies(policy_type, status, category_slug, business_id);

-- 2. Merchant Registration & Subscription Lifecycle
CREATE TABLE merchant_subscriptions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    business_id UUID NOT NULL REFERENCES businesses(id) ON DELETE RESTRICT,
    policy_id UUID NOT NULL REFERENCES commercial_policies(id) ON DELETE RESTRICT,
    plan_type TEXT NOT NULL CHECK (plan_type IN ('registration_fee','subscription_monthly','subscription_annual')),
    base_amount_minor BIGINT NOT NULL CHECK (base_amount_minor >= 0),
    gst_amount_minor BIGINT NOT NULL DEFAULT 0 CHECK (gst_amount_minor >= 0),
    total_amount_minor BIGINT NOT NULL CHECK (total_amount_minor >= 0),
    currency CHAR(3) NOT NULL DEFAULT 'INR',
    status TEXT NOT NULL DEFAULT 'pending_payment' CHECK (status IN ('pending_payment','active','grace','expired','failed','cancelled')),
    starts_at TIMESTAMPTZ,
    expires_at TIMESTAMPTZ,
    grace_until TIMESTAMPTZ,
    billing_document_id UUID REFERENCES billing_documents(id) ON DELETE RESTRICT,
    created_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX merchant_subscriptions_biz_idx ON merchant_subscriptions(business_id, created_at DESC);

-- 3. GST TCS Rules & Monthly Register (Distinct from Product GST, Output GST, Commission, TDS)
CREATE TABLE gst_tcs_rules (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    rule_name TEXT NOT NULL CHECK (char_length(btrim(rule_name)) BETWEEN 3 AND 160),
    supplier_classification TEXT NOT NULL CHECK (supplier_classification IN ('regular_gst','composition','all_eligible')),
    rate_bps INTEGER NOT NULL CHECK (rate_bps BETWEEN 0 AND 500),
    cgst_bps INTEGER NOT NULL DEFAULT 0 CHECK (cgst_bps BETWEEN 0 AND 500),
    sgst_bps INTEGER NOT NULL DEFAULT 0 CHECK (sgst_bps BETWEEN 0 AND 500),
    igst_bps INTEGER NOT NULL DEFAULT 0 CHECK (igst_bps BETWEEN 0 AND 500),
    ca_reference TEXT,
    effective_from TIMESTAMPTZ NOT NULL DEFAULT now(),
    effective_to TIMESTAMPTZ,
    status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','pending_approval','approved','expired','rejected')),
    created_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    approved_by UUID REFERENCES users(id) ON DELETE RESTRICT,
    approved_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (approved_by IS NULL OR approved_by <> created_by)
);

CREATE TABLE gst_tcs_entries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    rule_id UUID NOT NULL REFERENCES gst_tcs_rules(id) ON DELETE RESTRICT,
    business_id UUID NOT NULL REFERENCES businesses(id) ON DELETE RESTRICT,
    order_id UUID NOT NULL,
    period_month TEXT NOT NULL CHECK (period_month ~ '^[0-9]{4}-[0-9]{2}$'),
    entry_type TEXT NOT NULL CHECK (entry_type IN ('deduction','refund_reversal')),
    taxable_base_minor BIGINT NOT NULL CHECK (taxable_base_minor >= 0),
    tcs_rate_bps INTEGER NOT NULL CHECK (tcs_rate_bps >= 0),
    cgst_tcs_minor BIGINT NOT NULL DEFAULT 0 CHECK (cgst_tcs_minor >= 0),
    sgst_tcs_minor BIGINT NOT NULL DEFAULT 0 CHECK (sgst_tcs_minor >= 0),
    igst_tcs_minor BIGINT NOT NULL DEFAULT 0 CHECK (igst_tcs_minor >= 0),
    total_tcs_minor BIGINT NOT NULL CHECK (total_tcs_minor >= 0),
    remittance_reference TEXT,
    is_synthetic_qa BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX gst_tcs_entries_period_idx ON gst_tcs_entries(period_month, business_id);

-- 4. Income-Tax TDS Rules & Register (PAN-level accumulation, Section 393 / 194-O / Contractor)
CREATE TABLE income_tax_tds_rules (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    rule_name TEXT NOT NULL CHECK (char_length(btrim(rule_name)) BETWEEN 3 AND 160),
    statutory_section TEXT NOT NULL,
    applies_to TEXT NOT NULL CHECK (applies_to IN ('merchant','rider_contractor')),
    entity_type TEXT NOT NULL CHECK (entity_type IN ('individual_huf','other_entity','all')),
    rate_bps INTEGER NOT NULL CHECK (rate_bps BETWEEN 0 AND 2000),
    no_pan_rate_bps INTEGER NOT NULL DEFAULT 500 CHECK (no_pan_rate_bps BETWEEN 0 AND 3000),
    annual_threshold_minor BIGINT NOT NULL DEFAULT 0 CHECK (annual_threshold_minor >= 0),
    ca_reference TEXT,
    effective_from TIMESTAMPTZ NOT NULL DEFAULT now(),
    effective_to TIMESTAMPTZ,
    status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','pending_approval','approved','expired','rejected')),
    created_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    approved_by UUID REFERENCES users(id) ON DELETE RESTRICT,
    approved_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (approved_by IS NULL OR approved_by <> created_by)
);

CREATE TABLE income_tax_tds_entries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    rule_id UUID NOT NULL REFERENCES income_tax_tds_rules(id) ON DELETE RESTRICT,
    business_id UUID REFERENCES businesses(id) ON DELETE RESTRICT,
    rider_user_id UUID REFERENCES users(id) ON DELETE RESTRICT,
    pan TEXT,
    financial_year TEXT NOT NULL CHECK (financial_year ~ '^[0-9]{4}-[0-9]{2}$'),
    period_month TEXT NOT NULL CHECK (period_month ~ '^[0-9]{4}-[0-9]{2}$'),
    entry_type TEXT NOT NULL CHECK (entry_type IN ('deduction','reversal')),
    gross_base_minor BIGINT NOT NULL CHECK (gross_base_minor >= 0),
    tds_rate_bps INTEGER NOT NULL CHECK (tds_rate_bps >= 0),
    tds_amount_minor BIGINT NOT NULL CHECK (tds_amount_minor >= 0),
    remittance_reference TEXT,
    is_synthetic_qa BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX income_tax_tds_entries_pan_fy_idx ON income_tax_tds_entries(pan, financial_year);

-- 5. Additive Component-Based Extensions to Merchant Payable Snapshots
ALTER TABLE merchant_payable_snapshots
    ADD COLUMN IF NOT EXISTS product_gst_collected_minor BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS commission_gst_minor BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS gst_tcs_minor BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS income_tax_tds_minor BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS merchant_discount_minor BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS platform_discount_minor BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS credit_note_adjustment_minor BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS chargeback_minor BIGINT NOT NULL DEFAULT 0;

-- 6. Statutory Withholding Ledger Accounts
INSERT INTO financial_accounts (account_code, display_name, account_class, currency, normal_side, is_enabled) VALUES
    ('gst_tcs_payable_liability', 'GST Section 52 TCS payable to government', 'liability', 'INR', 'credit', true),
    ('income_tax_tds_payable_liability', 'Income-tax TDS payable to government', 'liability', 'INR', 'credit', true),
    ('subscription_and_registration_revenue', 'Merchant registration and subscription revenue', 'revenue', 'INR', 'credit', true)
ON CONFLICT (account_code) DO NOTHING;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'abashyaka_api') THEN
        GRANT SELECT, INSERT, UPDATE ON
            commercial_policies,
            merchant_subscriptions,
            gst_tcs_rules,
            gst_tcs_entries,
            income_tax_tds_rules,
            income_tax_tds_entries
        TO abashyaka_api;
    END IF;
END
$$;

COMMIT;
