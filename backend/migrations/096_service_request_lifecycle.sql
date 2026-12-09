-- Migration 096: Phase 8B Service Request Lifecycle Expansion (Additive Only)
-- Expands status vocabulary toward the Phase 8B 16-state model while preserving
-- all existing healthcare and legacy statuses. Adds human-readable references,
-- problem media, and structured service address columns.

BEGIN;

-- 1. Expanded status CHECK (supersedes 092 list; keeps healthcare statuses)
ALTER TABLE service_requests DROP CONSTRAINT IF EXISTS service_requests_status_check;
ALTER TABLE service_requests ADD CONSTRAINT service_requests_status_check
    CHECK (status IN (
        -- core / legacy
        'requested', 'accepted', 'declined', 'rejected', 'rescheduled', 'cancelled',
        'in_progress', 'completed', 'no_show',
        -- Phase 8B lifecycle
        'scheduled', 'professional_travelling', 'arrived', 'inspection_completed',
        'quotation_submitted', 'quotation_approved', 'quotation_rejected',
        'disputed',
        -- healthcare (092)
        'checked_in', 'doctor_unavailable'
    ));

-- 2. Human-readable reference (UUID PK preserved)
ALTER TABLE service_requests
    ADD COLUMN IF NOT EXISTS reference_code TEXT;

CREATE UNIQUE INDEX IF NOT EXISTS service_requests_reference_code_uidx
    ON service_requests (reference_code)
    WHERE reference_code IS NOT NULL;

-- 3. Customer problem photo attachments (media object keys or public URLs)
ALTER TABLE service_requests
    ADD COLUMN IF NOT EXISTS problem_media_urls JSONB NOT NULL DEFAULT '[]'::jsonb
        CHECK (jsonb_typeof(problem_media_urls) = 'array');

-- 4. Structured service address (optional; free-text description remains)
ALTER TABLE service_requests
    ADD COLUMN IF NOT EXISTS service_address JSONB
        CHECK (service_address IS NULL OR jsonb_typeof(service_address) = 'object');

-- 5. Optional cancel reason persisted from customer action
ALTER TABLE service_requests
    ADD COLUMN IF NOT EXISTS cancel_reason TEXT NOT NULL DEFAULT ''
        CHECK (char_length(cancel_reason) <= 240);

-- 6. Dispute metadata
ALTER TABLE service_requests
    ADD COLUMN IF NOT EXISTS disputed_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS dispute_reason TEXT
        CHECK (dispute_reason IS NULL OR char_length(dispute_reason) <= 500);

CREATE INDEX IF NOT EXISTS service_requests_status_updated_idx
    ON service_requests (business_id, status, updated_at DESC);

-- 7. Least-privilege grants (idempotent; events table comes from migration 011)
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'abashyaka_api') THEN
        GRANT SELECT, UPDATE ON service_requests TO abashyaka_api;
        IF EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = 'public' AND table_name = 'service_request_events'
        ) THEN
            GRANT SELECT, INSERT ON service_request_events TO abashyaka_api;
        END IF;
    END IF;
END $$;

COMMIT;
