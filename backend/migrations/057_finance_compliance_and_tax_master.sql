-- Stage 1: Business Compliance Center & GST Tax Master
-- Additive migration only. Preserves all historic migrations (001-056) and live checkout behavior.

BEGIN;

-- 1. Platform Legal Profile (Versioned)
CREATE TABLE platform_legal_profiles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    legal_name TEXT NOT NULL CHECK (char_length(btrim(legal_name)) BETWEEN 2 AND 200),
    trade_name TEXT NOT NULL CHECK (char_length(btrim(trade_name)) BETWEEN 2 AND 200),
    entity_type TEXT NOT NULL CHECK (entity_type IN ('proprietorship','partnership','llp','private_limited','public_limited','opc','trust','other')),
    registered_address TEXT NOT NULL CHECK (char_length(btrim(registered_address)) BETWEEN 5 AND 500),
    state_code TEXT NOT NULL CHECK (state_code ~ '^[0-9]{2}$'),
    pan TEXT CHECK (pan IS NULL OR pan ~ '^[A-Z]{5}[0-9]{4}[A-Z]$'),
    tan TEXT CHECK (tan IS NULL OR tan ~ '^[A-Z]{4}[0-9]{5}[A-Z]$'),
    cin_or_llpin TEXT,
    ca_reference TEXT,
    effective_from TIMESTAMPTZ NOT NULL DEFAULT now(),
    effective_to TIMESTAMPTZ,
    status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','pending_approval','approved','superseded','rejected')),
    rejection_reason TEXT,
    created_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    approved_by UUID REFERENCES users(id) ON DELETE RESTRICT,
    approved_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (effective_to IS NULL OR effective_to > effective_from),
    CHECK (approved_by IS NULL OR approved_by <> created_by)
);

-- 2. Platform Registrations & Central/State Licences
CREATE TABLE platform_registrations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    legal_profile_id UUID REFERENCES platform_legal_profiles(id) ON DELETE RESTRICT,
    registration_type TEXT NOT NULL CHECK (registration_type IN ('gst_regular','gst_tcs','fssai_central','trademark','trade_licence','company_incorporation','other')),
    registration_number TEXT NOT NULL CHECK (char_length(btrim(registration_number)) BETWEEN 3 AND 100),
    issuing_authority TEXT NOT NULL CHECK (char_length(btrim(issuing_authority)) BETWEEN 2 AND 150),
    state_code TEXT CHECK (state_code IS NULL OR state_code ~ '^[0-9]{2}$'),
    issued_at DATE,
    expires_at DATE,
    document_object_key TEXT,
    status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','pending_verification','approved','expired','suspended','rejected')),
    rejection_reason TEXT,
    created_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    approved_by UUID REFERENCES users(id) ON DELETE RESTRICT,
    approved_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (expires_at IS NULL OR issued_at IS NULL OR expires_at >= issued_at),
    CHECK (approved_by IS NULL OR approved_by <> created_by)
);
CREATE INDEX platform_registrations_type_status_idx ON platform_registrations(registration_type, status);

-- 3. Merchant Tax Profiles (Versioned, Restaurant classification separate from GST status)
CREATE TABLE merchant_tax_profiles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    business_id UUID NOT NULL REFERENCES businesses(id) ON DELETE RESTRICT,
    legal_business_name TEXT NOT NULL CHECK (char_length(btrim(legal_business_name)) BETWEEN 2 AND 200),
    trade_name TEXT NOT NULL CHECK (char_length(btrim(trade_name)) BETWEEN 2 AND 200),
    entity_type TEXT NOT NULL CHECK (entity_type IN ('proprietorship','partnership','llp','private_limited','huf','other')),
    pan TEXT CHECK (pan IS NULL OR pan ~ '^[A-Z]{5}[0-9]{4}[A-Z]$'),
    gstin TEXT CHECK (gstin IS NULL OR gstin ~ '^[0-9]{2}[A-Z]{5}[0-9]{4}[A-Z][1-9A-Z]Z[0-9A-Z]$'),
    gst_classification TEXT NOT NULL CHECK (gst_classification IN ('regular_gst','composition','unregistered_eligible','exempt','other_service')),
    is_restaurant BOOLEAN NOT NULL DEFAULT false,
    enrolment_number TEXT,
    turnover_declaration_minor BIGINT CHECK (turnover_declaration_minor IS NULL OR turnover_declaration_minor >= 0),
    state_code TEXT NOT NULL CHECK (state_code ~ '^[0-9]{2}$'),
    interstate_allowed BOOLEAN NOT NULL DEFAULT false,
    agreement_version TEXT,
    effective_from TIMESTAMPTZ NOT NULL DEFAULT now(),
    effective_to TIMESTAMPTZ,
    status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','pending_verification','approved','rejected','expired','suspended')),
    rejection_reason TEXT,
    created_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    reviewed_by UUID REFERENCES users(id) ON DELETE RESTRICT,
    reviewed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (effective_to IS NULL OR effective_to > effective_from),
    CHECK (reviewed_by IS NULL OR reviewed_by <> created_by),
    CHECK (gst_classification <> 'regular_gst' OR gstin IS NOT NULL),
    CHECK (gst_classification <> 'composition' OR gstin IS NOT NULL)
);
CREATE UNIQUE INDEX merchant_tax_profiles_active_approved_idx
    ON merchant_tax_profiles(business_id) WHERE status = 'approved' AND effective_to IS NULL;
CREATE INDEX merchant_tax_profiles_business_idx ON merchant_tax_profiles(business_id, created_at DESC);

-- 4. Compliance Licences (Platform & Merchant FSSAI, Trade, Category-Specific Licences)
CREATE TABLE compliance_licences (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_type TEXT NOT NULL CHECK (owner_type IN ('platform','merchant')),
    business_id UUID REFERENCES businesses(id) ON DELETE RESTRICT,
    licence_type TEXT NOT NULL CHECK (licence_type IN ('fssai_registration','fssai_state','fssai_central','trade_licence','drug_licence','trademark','other')),
    licence_number TEXT NOT NULL CHECK (char_length(btrim(licence_number)) BETWEEN 3 AND 100),
    issuing_authority TEXT NOT NULL CHECK (char_length(btrim(issuing_authority)) BETWEEN 2 AND 150),
    category_scope TEXT,
    issued_at DATE,
    expires_at DATE,
    document_object_key TEXT,
    status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','pending_verification','approved','rejected','expired','suspended')),
    rejection_reason TEXT,
    created_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    reviewed_by UUID REFERENCES users(id) ON DELETE RESTRICT,
    reviewed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK ((owner_type = 'platform' AND business_id IS NULL) OR (owner_type = 'merchant' AND business_id IS NOT NULL)),
    CHECK (expires_at IS NULL OR issued_at IS NULL OR expires_at >= issued_at),
    CHECK (reviewed_by IS NULL OR reviewed_by <> created_by)
);
CREATE INDEX compliance_licences_owner_status_idx ON compliance_licences(owner_type, status, expires_at);
CREATE INDEX compliance_licences_business_idx ON compliance_licences(business_id, status) WHERE business_id IS NOT NULL;

-- 5. HSN / SAC Master
CREATE TABLE tax_hsn_sac_master (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code TEXT NOT NULL CHECK (code ~ '^[0-9]{4,8}$'),
    code_type TEXT NOT NULL CHECK (code_type IN ('HSN','SAC')),
    description TEXT NOT NULL CHECK (char_length(btrim(description)) BETWEEN 3 AND 300),
    default_gst_bps INTEGER NOT NULL CHECK (default_gst_bps BETWEEN 0 AND 4000),
    cess_bps INTEGER NOT NULL DEFAULT 0 CHECK (cess_bps BETWEEN 0 AND 4000),
    is_exempt BOOLEAN NOT NULL DEFAULT false,
    is_nil_rated BOOLEAN NOT NULL DEFAULT false,
    ca_reference TEXT,
    status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','pending_approval','approved','expired','rejected')),
    effective_from TIMESTAMPTZ NOT NULL DEFAULT now(),
    effective_to TIMESTAMPTZ,
    created_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    approved_by UUID REFERENCES users(id) ON DELETE RESTRICT,
    approved_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (effective_to IS NULL OR effective_to > effective_from),
    CHECK (approved_by IS NULL OR approved_by <> created_by)
);
CREATE UNIQUE INDEX tax_hsn_sac_active_code_idx
    ON tax_hsn_sac_master(code, code_type) WHERE status = 'approved' AND effective_to IS NULL;

-- 6. GST Tax Master Rules (Versioned, Maker-Checker Approved)
CREATE TABLE tax_rules (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    rule_name TEXT NOT NULL CHECK (char_length(btrim(rule_name)) BETWEEN 3 AND 160),
    scope_type TEXT NOT NULL CHECK (scope_type IN ('global','category','product','service')),
    category_slug TEXT,
    product_id UUID,
    service_id UUID,
    hsn_sac_code TEXT CHECK (hsn_sac_code IS NULL OR hsn_sac_code ~ '^[0-9]{4,8}$'),
    gst_rate_bps INTEGER NOT NULL CHECK (gst_rate_bps BETWEEN 0 AND 4000),
    cess_bps INTEGER NOT NULL DEFAULT 0 CHECK (cess_bps BETWEEN 0 AND 4000),
    is_tax_inclusive BOOLEAN NOT NULL DEFAULT true,
    is_exempt BOOLEAN NOT NULL DEFAULT false,
    is_nil_rated BOOLEAN NOT NULL DEFAULT false,
    is_section_9_5 BOOLEAN NOT NULL DEFAULT false,
    tcs_applicable BOOLEAN NOT NULL DEFAULT true,
    tds_applicable BOOLEAN NOT NULL DEFAULT true,
    liability_owner TEXT NOT NULL DEFAULT 'merchant' CHECK (liability_owner IN ('merchant','platform_eco')),
    state_code TEXT CHECK (state_code IS NULL OR state_code ~ '^[0-9]{2}$'),
    effective_from TIMESTAMPTZ NOT NULL DEFAULT now(),
    effective_to TIMESTAMPTZ,
    status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','pending_approval','approved','expired','rejected')),
    rejection_reason TEXT,
    ca_reference TEXT,
    created_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    approved_by UUID REFERENCES users(id) ON DELETE RESTRICT,
    approved_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (effective_to IS NULL OR effective_to > effective_from),
    CHECK (approved_by IS NULL OR approved_by <> created_by),
    CHECK (NOT is_section_9_5 OR (liability_owner = 'platform_eco' AND NOT tcs_applicable))
);
CREATE INDEX tax_rules_lookup_idx ON tax_rules(status, scope_type, category_slug, product_id, effective_from);

-- 7. Compliance & Tax Master Immutable Audit Log
CREATE TABLE compliance_audit_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    entity_type TEXT NOT NULL,
    entity_id UUID NOT NULL,
    action TEXT NOT NULL,
    actor_user_id UUID REFERENCES users(id) ON DELETE SET NULL,
    reason TEXT,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX compliance_audit_entity_idx ON compliance_audit_events(entity_type, entity_id, created_at DESC);

CREATE OR REPLACE FUNCTION protect_compliance_audit_events() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'compliance audit events are immutable';
END;
$$;

DROP TRIGGER IF EXISTS compliance_audit_events_immutable ON compliance_audit_events;
CREATE TRIGGER compliance_audit_events_immutable
    BEFORE UPDATE OR DELETE ON compliance_audit_events
    FOR EACH ROW EXECUTE FUNCTION protect_compliance_audit_events();

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'abashyaka_api') THEN
        GRANT SELECT, INSERT, UPDATE ON
            platform_legal_profiles,
            platform_registrations,
            merchant_tax_profiles,
            compliance_licences,
            tax_hsn_sac_master,
            tax_rules
        TO abashyaka_api;
        GRANT SELECT, INSERT ON compliance_audit_events TO abashyaka_api;
    END IF;
END
$$;

COMMIT;
