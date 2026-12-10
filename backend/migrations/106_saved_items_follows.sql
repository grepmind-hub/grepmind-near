-- Migration 106: Phase 8C.7 Typed Saved Items + Follows (Additive Only)
-- Generalizes favorites beyond businesses without touching the legacy
-- favorites table (kept in sync by dual-write in the Go handlers):
--   customer_saved_items — typed saves (business/product/service/doctor)
--   customer_follows     — followed businesses (distinct from favoriting)
-- Legacy favorites are backfilled as business saves.

BEGIN;

CREATE TABLE IF NOT EXISTS customer_saved_items (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    entity_type TEXT NOT NULL CHECK (entity_type IN ('business','product','service','doctor')),
    entity_id TEXT NOT NULL CHECK (char_length(entity_id) BETWEEN 1 AND 80),
    business_id UUID REFERENCES businesses(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, entity_type, entity_id)
);

CREATE INDEX IF NOT EXISTS customer_saved_items_user_idx
    ON customer_saved_items (user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS customer_follows (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    business_id UUID NOT NULL REFERENCES businesses(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, business_id)
);

INSERT INTO customer_saved_items (user_id, entity_type, entity_id, business_id, created_at)
SELECT user_id, 'business', business_id::text, business_id, created_at
FROM favorites
ON CONFLICT (user_id, entity_type, entity_id) DO NOTHING;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'abashyaka_api') THEN
        GRANT SELECT, INSERT, UPDATE, DELETE ON customer_saved_items TO abashyaka_api;
        GRANT SELECT, INSERT, UPDATE, DELETE ON customer_follows TO abashyaka_api;
    END IF;
END $$;

COMMIT;
