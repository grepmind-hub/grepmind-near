-- Migration 100: Phase 8B.12 Per-service imagery (Additive Only)
-- Adds image_url to services so catalog cards can show service-specific
-- photos instead of always falling back to the business cover photo.

BEGIN;

ALTER TABLE services
    ADD COLUMN IF NOT EXISTS image_url TEXT
        CHECK (image_url IS NULL OR char_length(image_url) <= 500);

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'abashyaka_api') THEN
        GRANT SELECT, UPDATE ON services TO abashyaka_api;
    END IF;
END $$;

COMMIT;
