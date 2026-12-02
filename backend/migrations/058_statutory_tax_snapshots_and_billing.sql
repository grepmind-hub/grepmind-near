-- Stage 2: Statutory Tax Snapshots, Billing Engine, FY Invoice Series & Credit Notes
-- Additive migration only. Preserves all historic migrations (001-057) and legacy orders.

BEGIN;

-- 1. Feature gate for statutory checkout & billing (defaults OFF / fail-closed)
ALTER TABLE financial_feature_config
    ADD COLUMN IF NOT EXISTS statutory_tax_enabled BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS statutory_billing_enabled BOOLEAN NOT NULL DEFAULT false;

-- 2. Immutable Checkout Tax Snapshots
CREATE TABLE checkout_tax_snapshots (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    quote_id UUID NOT NULL,
    quote_source TEXT NOT NULL CHECK (quote_source IN ('merchant','platform')),
    customer_user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    seller_business_id UUID NOT NULL REFERENCES businesses(id) ON DELETE RESTRICT,
    merchant_tax_profile_id UUID REFERENCES merchant_tax_profiles(id) ON DELETE RESTRICT,
    supplier_gstin TEXT,
    platform_gstin TEXT,
    place_of_supply_state TEXT NOT NULL CHECK (place_of_supply_state ~ '^[0-9]{2}$'),
    pricing_method TEXT NOT NULL CHECK (pricing_method IN ('inclusive','exclusive')),
    item_gross_minor BIGINT NOT NULL CHECK (item_gross_minor >= 0),
    merchant_discount_minor BIGINT NOT NULL DEFAULT 0 CHECK (merchant_discount_minor >= 0),
    platform_discount_minor BIGINT NOT NULL DEFAULT 0 CHECK (platform_discount_minor >= 0),
    taxable_total_minor BIGINT NOT NULL CHECK (taxable_total_minor >= 0),
    delivery_fee_minor BIGINT NOT NULL DEFAULT 0 CHECK (delivery_fee_minor >= 0),
    delivery_tax_minor BIGINT NOT NULL DEFAULT 0 CHECK (delivery_tax_minor >= 0),
    platform_fee_minor BIGINT NOT NULL DEFAULT 0 CHECK (platform_fee_minor >= 0),
    platform_fee_tax_minor BIGINT NOT NULL DEFAULT 0 CHECK (platform_fee_tax_minor >= 0),
    cgst_minor BIGINT NOT NULL DEFAULT 0 CHECK (cgst_minor >= 0),
    sgst_minor BIGINT NOT NULL DEFAULT 0 CHECK (sgst_minor >= 0),
    igst_minor BIGINT NOT NULL DEFAULT 0 CHECK (igst_minor >= 0),
    cess_minor BIGINT NOT NULL DEFAULT 0 CHECK (cess_minor >= 0),
    total_tax_minor BIGINT NOT NULL DEFAULT 0 CHECK (total_tax_minor >= 0),
    rounding_adjustment_minor BIGINT NOT NULL DEFAULT 0,
    grand_total_minor BIGINT NOT NULL CHECK (grand_total_minor >= 0),
    currency CHAR(3) NOT NULL DEFAULT 'INR',
    is_synthetic_qa BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (quote_id, quote_source)
);

CREATE TABLE checkout_line_tax_components (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    snapshot_id UUID NOT NULL REFERENCES checkout_tax_snapshots(id) ON DELETE RESTRICT,
    line_index INTEGER NOT NULL CHECK (line_index >= 0),
    product_id UUID,
    variant_id UUID,
    description TEXT NOT NULL,
    hsn_sac_code TEXT,
    quantity INTEGER NOT NULL CHECK (quantity > 0),
    unit_price_minor BIGINT NOT NULL CHECK (unit_price_minor >= 0),
    gross_amount_minor BIGINT NOT NULL CHECK (gross_amount_minor >= 0),
    discount_minor BIGINT NOT NULL DEFAULT 0 CHECK (discount_minor >= 0),
    taxable_value_minor BIGINT NOT NULL CHECK (taxable_value_minor >= 0),
    gst_rate_bps INTEGER NOT NULL CHECK (gst_rate_bps >= 0),
    cess_bps INTEGER NOT NULL DEFAULT 0 CHECK (cess_bps >= 0),
    cgst_minor BIGINT NOT NULL DEFAULT 0 CHECK (cgst_minor >= 0),
    sgst_minor BIGINT NOT NULL DEFAULT 0 CHECK (sgst_minor >= 0),
    igst_minor BIGINT NOT NULL DEFAULT 0 CHECK (igst_minor >= 0),
    cess_minor BIGINT NOT NULL DEFAULT 0 CHECK (cess_minor >= 0),
    liability_owner TEXT NOT NULL CHECK (liability_owner IN ('merchant','platform_eco','platform')),
    tax_rule_id UUID REFERENCES tax_rules(id) ON DELETE RESTRICT,
    is_exempt BOOLEAN NOT NULL DEFAULT false,
    is_nil_rated BOOLEAN NOT NULL DEFAULT false,
    is_section_9_5 BOOLEAN NOT NULL DEFAULT false,
    UNIQUE (snapshot_id, line_index)
);

-- 3. Immutable Order Tax Snapshots
CREATE TABLE order_tax_snapshots (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id UUID NOT NULL,
    order_source TEXT NOT NULL CHECK (order_source IN ('merchant','platform')),
    quote_snapshot_id UUID REFERENCES checkout_tax_snapshots(id) ON DELETE RESTRICT,
    customer_user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    seller_business_id UUID NOT NULL REFERENCES businesses(id) ON DELETE RESTRICT,
    merchant_tax_profile_id UUID REFERENCES merchant_tax_profiles(id) ON DELETE RESTRICT,
    supplier_gstin TEXT,
    platform_gstin TEXT,
    place_of_supply_state TEXT NOT NULL CHECK (place_of_supply_state ~ '^[0-9]{2}$'),
    pricing_method TEXT NOT NULL CHECK (pricing_method IN ('inclusive','exclusive')),
    item_gross_minor BIGINT NOT NULL CHECK (item_gross_minor >= 0),
    merchant_discount_minor BIGINT NOT NULL DEFAULT 0 CHECK (merchant_discount_minor >= 0),
    platform_discount_minor BIGINT NOT NULL DEFAULT 0 CHECK (platform_discount_minor >= 0),
    taxable_total_minor BIGINT NOT NULL CHECK (taxable_total_minor >= 0),
    delivery_fee_minor BIGINT NOT NULL DEFAULT 0 CHECK (delivery_fee_minor >= 0),
    delivery_tax_minor BIGINT NOT NULL DEFAULT 0 CHECK (delivery_tax_minor >= 0),
    platform_fee_minor BIGINT NOT NULL DEFAULT 0 CHECK (platform_fee_minor >= 0),
    platform_fee_tax_minor BIGINT NOT NULL DEFAULT 0 CHECK (platform_fee_tax_minor >= 0),
    cgst_minor BIGINT NOT NULL DEFAULT 0 CHECK (cgst_minor >= 0),
    sgst_minor BIGINT NOT NULL DEFAULT 0 CHECK (sgst_minor >= 0),
    igst_minor BIGINT NOT NULL DEFAULT 0 CHECK (igst_minor >= 0),
    cess_minor BIGINT NOT NULL DEFAULT 0 CHECK (cess_minor >= 0),
    total_tax_minor BIGINT NOT NULL DEFAULT 0 CHECK (total_tax_minor >= 0),
    rounding_adjustment_minor BIGINT NOT NULL DEFAULT 0,
    grand_total_minor BIGINT NOT NULL CHECK (grand_total_minor >= 0),
    currency CHAR(3) NOT NULL DEFAULT 'INR',
    is_synthetic_qa BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (order_id, order_source)
);

CREATE TABLE order_line_tax_components (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_snapshot_id UUID NOT NULL REFERENCES order_tax_snapshots(id) ON DELETE RESTRICT,
    line_index INTEGER NOT NULL CHECK (line_index >= 0),
    product_id UUID,
    variant_id UUID,
    description TEXT NOT NULL,
    hsn_sac_code TEXT,
    quantity INTEGER NOT NULL CHECK (quantity > 0),
    unit_price_minor BIGINT NOT NULL CHECK (unit_price_minor >= 0),
    gross_amount_minor BIGINT NOT NULL CHECK (gross_amount_minor >= 0),
    discount_minor BIGINT NOT NULL DEFAULT 0 CHECK (discount_minor >= 0),
    taxable_value_minor BIGINT NOT NULL CHECK (taxable_value_minor >= 0),
    gst_rate_bps INTEGER NOT NULL CHECK (gst_rate_bps >= 0),
    cess_bps INTEGER NOT NULL DEFAULT 0 CHECK (cess_bps >= 0),
    cgst_minor BIGINT NOT NULL DEFAULT 0 CHECK (cgst_minor >= 0),
    sgst_minor BIGINT NOT NULL DEFAULT 0 CHECK (sgst_minor >= 0),
    igst_minor BIGINT NOT NULL DEFAULT 0 CHECK (igst_minor >= 0),
    cess_minor BIGINT NOT NULL DEFAULT 0 CHECK (cess_minor >= 0),
    liability_owner TEXT NOT NULL CHECK (liability_owner IN ('merchant','platform_eco','platform')),
    tax_rule_id UUID REFERENCES tax_rules(id) ON DELETE RESTRICT,
    is_exempt BOOLEAN NOT NULL DEFAULT false,
    is_nil_rated BOOLEAN NOT NULL DEFAULT false,
    is_section_9_5 BOOLEAN NOT NULL DEFAULT false,
    UNIQUE (order_snapshot_id, line_index)
);

CREATE OR REPLACE FUNCTION protect_immutable_tax_snapshot() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'statutory tax snapshots are immutable';
END;
$$;

DROP TRIGGER IF EXISTS order_tax_snapshots_immutable ON order_tax_snapshots;
CREATE TRIGGER order_tax_snapshots_immutable
    BEFORE UPDATE OR DELETE ON order_tax_snapshots
    FOR EACH ROW EXECUTE FUNCTION protect_immutable_tax_snapshot();

DROP TRIGGER IF EXISTS order_line_tax_components_immutable ON order_line_tax_components;
CREATE TRIGGER order_line_tax_components_immutable
    BEFORE UPDATE OR DELETE ON order_line_tax_components
    FOR EACH ROW EXECUTE FUNCTION protect_immutable_tax_snapshot();

-- 4. Financial-Year & Supplier-Specific Invoice Series
CREATE TABLE billing_invoice_series (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    supplier_key TEXT NOT NULL,
    business_id UUID REFERENCES businesses(id) ON DELETE RESTRICT,
    document_type TEXT NOT NULL CHECK (document_type IN ('tax_invoice','bill_of_supply','commercial_bill','credit_note','debit_note')),
    financial_year TEXT NOT NULL CHECK (financial_year ~ '^[0-9]{4}-[0-9]{2}$'),
    prefix TEXT NOT NULL CHECK (char_length(btrim(prefix)) BETWEEN 2 AND 24),
    next_sequence BIGINT NOT NULL DEFAULT 1 CHECK (next_sequence >= 1),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (supplier_key, document_type, financial_year)
);

-- 5. Billing Documents & Lines (Invoices, Bills of Supply, Commercial Bills, Credit/Debit Notes)
CREATE TABLE billing_documents (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id UUID NOT NULL,
    order_source TEXT NOT NULL CHECK (order_source IN ('merchant','platform')),
    order_tax_snapshot_id UUID REFERENCES order_tax_snapshots(id) ON DELETE RESTRICT,
    customer_user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    seller_business_id UUID NOT NULL REFERENCES businesses(id) ON DELETE RESTRICT,
    issuer_type TEXT NOT NULL CHECK (issuer_type IN ('merchant','platform_eco','platform')),
    document_type TEXT NOT NULL CHECK (document_type IN ('tax_invoice','bill_of_supply','commercial_bill','credit_note','debit_note')),
    original_document_id UUID REFERENCES billing_documents(id) ON DELETE RESTRICT,
    series_id UUID NOT NULL REFERENCES billing_invoice_series(id) ON DELETE RESTRICT,
    financial_year TEXT NOT NULL CHECK (financial_year ~ '^[0-9]{4}-[0-9]{2}$'),
    document_number TEXT NOT NULL UNIQUE,
    idempotency_key TEXT NOT NULL UNIQUE,
    supplier_legal_name TEXT NOT NULL,
    supplier_address TEXT NOT NULL,
    supplier_gstin TEXT,
    recipient_name TEXT NOT NULL,
    recipient_address TEXT NOT NULL,
    recipient_gstin TEXT,
    place_of_supply_state TEXT NOT NULL CHECK (place_of_supply_state ~ '^[0-9]{2}$'),
    taxable_total_minor BIGINT NOT NULL CHECK (taxable_total_minor >= 0),
    cgst_minor BIGINT NOT NULL DEFAULT 0 CHECK (cgst_minor >= 0),
    sgst_minor BIGINT NOT NULL DEFAULT 0 CHECK (sgst_minor >= 0),
    igst_minor BIGINT NOT NULL DEFAULT 0 CHECK (igst_minor >= 0),
    cess_minor BIGINT NOT NULL DEFAULT 0 CHECK (cess_minor >= 0),
    total_tax_minor BIGINT NOT NULL DEFAULT 0 CHECK (total_tax_minor >= 0),
    grand_total_minor BIGINT NOT NULL CHECK (grand_total_minor >= 0),
    currency CHAR(3) NOT NULL DEFAULT 'INR',
    is_reverse_charge BOOLEAN NOT NULL DEFAULT false,
    is_synthetic_qa BOOLEAN NOT NULL DEFAULT false,
    status TEXT NOT NULL DEFAULT 'issued' CHECK (status IN ('issued','cancelled')),
    cancellation_reason TEXT,
    pdf_status TEXT NOT NULL DEFAULT 'pending' CHECK (pdf_status IN ('pending','generated','failed')),
    pdf_object_key TEXT,
    pdf_sha256 TEXT,
    pdf_attempts INTEGER NOT NULL DEFAULT 0,
    pdf_last_error TEXT,
    issued_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (document_type <> 'credit_note' OR original_document_id IS NOT NULL)
);
CREATE INDEX billing_documents_order_idx ON billing_documents(order_id, order_source);
CREATE INDEX billing_documents_seller_idx ON billing_documents(seller_business_id, issued_at DESC);
CREATE INDEX billing_documents_customer_idx ON billing_documents(customer_user_id, issued_at DESC);

CREATE TABLE billing_document_lines (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    document_id UUID NOT NULL REFERENCES billing_documents(id) ON DELETE RESTRICT,
    line_index INTEGER NOT NULL CHECK (line_index >= 0),
    description TEXT NOT NULL,
    hsn_sac_code TEXT,
    quantity INTEGER NOT NULL CHECK (quantity > 0),
    unit_label TEXT NOT NULL DEFAULT 'unit',
    unit_price_minor BIGINT NOT NULL CHECK (unit_price_minor >= 0),
    discount_minor BIGINT NOT NULL DEFAULT 0 CHECK (discount_minor >= 0),
    taxable_value_minor BIGINT NOT NULL CHECK (taxable_value_minor >= 0),
    gst_rate_bps INTEGER NOT NULL CHECK (gst_rate_bps >= 0),
    cgst_minor BIGINT NOT NULL DEFAULT 0 CHECK (cgst_minor >= 0),
    sgst_minor BIGINT NOT NULL DEFAULT 0 CHECK (sgst_minor >= 0),
    igst_minor BIGINT NOT NULL DEFAULT 0 CHECK (igst_minor >= 0),
    cess_minor BIGINT NOT NULL DEFAULT 0 CHECK (cess_minor >= 0),
    line_total_minor BIGINT NOT NULL CHECK (line_total_minor >= 0),
    UNIQUE (document_id, line_index)
);

CREATE OR REPLACE FUNCTION protect_billing_document_immutability() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'issued billing documents cannot be deleted';
    END IF;
    IF NEW.document_number <> OLD.document_number
       OR NEW.grand_total_minor <> OLD.grand_total_minor
       OR NEW.taxable_total_minor <> OLD.taxable_total_minor
       OR NEW.document_type <> OLD.document_type
       OR NEW.issuer_type <> OLD.issuer_type THEN
        RAISE EXCEPTION 'issued billing document financial fields and number are immutable';
    END IF;
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS billing_documents_immutable ON billing_documents;
CREATE TRIGGER billing_documents_immutable
    BEFORE UPDATE OR DELETE ON billing_documents
    FOR EACH ROW EXECUTE FUNCTION protect_billing_document_immutability();

-- 6. Immutable Billing Audit Events (Issue, Cancel, PDF Generation, Authorized Download)
CREATE TABLE billing_document_audit_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    document_id UUID NOT NULL REFERENCES billing_documents(id) ON DELETE RESTRICT,
    event_type TEXT NOT NULL CHECK (event_type IN ('issued','cancelled','pdf_generated','pdf_failed','downloaded')),
    actor_user_id UUID REFERENCES users(id) ON DELETE SET NULL,
    reason TEXT,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX billing_document_audit_idx ON billing_document_audit_events(document_id, created_at DESC);

-- 7. Ledger Accounts for Stage 2 Tax & Billing
INSERT INTO financial_accounts (account_code, display_name, account_class, currency, normal_side, is_enabled) VALUES
    ('merchant_gst_collected_liability', 'Merchant output GST collected on behalf of merchant', 'liability', 'INR', 'credit', true),
    ('platform_output_gst_liability', 'Platform output GST liability (fees and Section 9(5))', 'liability', 'INR', 'credit', true),
    ('platform_fee_revenue', 'Platform fee revenue', 'revenue', 'INR', 'credit', true),
    ('platform_discount_expense', 'Platform-funded discount expense', 'expense', 'INR', 'debit', true)
ON CONFLICT (account_code) DO NOTHING;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'abashyaka_api') THEN
        GRANT SELECT, INSERT ON
            checkout_tax_snapshots,
            checkout_line_tax_components,
            order_tax_snapshots,
            order_line_tax_components,
            billing_document_lines,
            billing_document_audit_events
        TO abashyaka_api;
        GRANT SELECT, INSERT, UPDATE ON
            billing_invoice_series,
            billing_documents
        TO abashyaka_api;
    END IF;
END
$$;

COMMIT;
