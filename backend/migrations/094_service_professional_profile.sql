-- Migration 094: Phase 8B Service Professional Profile Extensions (Additive Only)
-- Extends professional_profiles for the four provider types without new auth roles.

BEGIN;

-- 1. Provider type & profile enrichment
ALTER TABLE professional_profiles
    ADD COLUMN IF NOT EXISTS provider_type TEXT NOT NULL DEFAULT 'independent'
        CHECK (provider_type IN ('independent', 'shop', 'agency', 'appointment_based')),
    ADD COLUMN IF NOT EXISTS skills TEXT[] NOT NULL DEFAULT ARRAY[]::TEXT[],
    ADD COLUMN IF NOT EXISTS languages TEXT[] NOT NULL DEFAULT ARRAY['English', 'Odia']::TEXT[],
    ADD COLUMN IF NOT EXISTS photo_url TEXT,
    ADD COLUMN IF NOT EXISTS display_name TEXT,
    ADD COLUMN IF NOT EXISTS updated_by UUID REFERENCES users(id);

-- Capabilities matrix (merchant workspace feature flags; defaults match independent pro)
ALTER TABLE professional_profiles
    ADD COLUMN IF NOT EXISTS capabilities JSONB NOT NULL DEFAULT '{
        "service_catalog": true,
        "service_pricing": true,
        "working_hours": true,
        "service_radius": true,
        "accept_reject_requests": true,
        "quotation_creation": true,
        "appointment_management": true,
        "assign_technicians": false,
        "staff_access_management": false,
        "job_completion_evidence": true,
        "customer_reviews": true,
        "service_history": true
    }'::jsonb
    CHECK (jsonb_typeof(capabilities) = 'object');

CREATE INDEX IF NOT EXISTS professional_profiles_provider_type_idx
    ON professional_profiles (provider_type)
    WHERE provider_type IS NOT NULL;

-- 2. Private KYC / licence documents for service professionals
-- Separate from doctor_credentials (healthcare) per Phase 8B separation rule.
CREATE TABLE IF NOT EXISTS service_professional_documents (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    business_id UUID NOT NULL REFERENCES businesses(id) ON DELETE CASCADE,
    document_type TEXT NOT NULL
        CHECK (document_type IN (
            'identity_proof', 'address_proof', 'trade_licence', 'electricity_licence',
            'pesticide_licence', 'solar_licence', 'vehicle_repair_licence',
            'skill_certificate', 'other'
        )),
    storage_object_key TEXT NOT NULL,
    sha256_hash TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'verified', 'rejected')),
    reviewed_by UUID REFERENCES users(id),
    reviewed_at TIMESTAMPTZ,
    rejection_reason TEXT,
    uploaded_by UUID REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (reviewed_by IS NULL OR uploaded_by IS NULL OR reviewed_by <> uploaded_by)
);

CREATE INDEX IF NOT EXISTS service_professional_documents_business_idx
    ON service_professional_documents (business_id, status, created_at DESC);

-- 3. Multi-technician support for agencies (assignment lives on requests/slots later in 098 if needed;
--    base technician registry lands here so agencies can register staff skills)
CREATE TABLE IF NOT EXISTS business_technicians (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    business_id UUID NOT NULL REFERENCES businesses(id) ON DELETE CASCADE,
    display_name TEXT NOT NULL,
    skills TEXT[] NOT NULL DEFAULT ARRAY[]::TEXT[],
    languages TEXT[] NOT NULL DEFAULT ARRAY['English', 'Odia']::TEXT[],
    photo_url TEXT,
    is_active BOOLEAN NOT NULL DEFAULT true,
    daily_capacity INTEGER NOT NULL DEFAULT 4
        CHECK (daily_capacity BETWEEN 1 AND 20),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (char_length(display_name) > 0)
);

CREATE INDEX IF NOT EXISTS business_technicians_business_active_idx
    ON business_technicians (business_id, is_active, display_name ASC);

-- 4. Least-privilege grants
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'abashyaka_api') THEN
        GRANT SELECT, INSERT, UPDATE, DELETE ON
            service_professional_documents, business_technicians
        TO abashyaka_api;
        GRANT SELECT, UPDATE ON professional_profiles TO abashyaka_api;
    END IF;
END $$;

COMMIT;
