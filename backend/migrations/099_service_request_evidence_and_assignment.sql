-- Phase 8B.8: Merchant completion evidence and technician assignment.
-- Additive only. Not applied to shared development/production databases.

ALTER TABLE service_requests
    ADD COLUMN IF NOT EXISTS completion_evidence_urls JSONB NOT NULL DEFAULT '[]'::jsonb;

ALTER TABLE service_requests
    ADD COLUMN IF NOT EXISTS assigned_member_id UUID REFERENCES users(id) ON DELETE SET NULL;

DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM pg_roles WHERE rolname = 'abashyaka_api'
    ) THEN
        GRANT SELECT, UPDATE ON service_requests TO abashyaka_api;
    END IF;
END $$;
