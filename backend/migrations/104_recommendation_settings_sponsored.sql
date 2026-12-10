-- Migration 104: Phase 8C.5 Recommendation Settings + Sponsored Placements (Additive Only)
-- Ranking weights are admin-tunable without deploys. Sponsored placements
-- are maker-checker controlled (creator cannot approve own placement) and
-- are always returned in a separate array from organic recommendations.

BEGIN;

CREATE TABLE IF NOT EXISTS recommendation_settings (
    singleton BOOLEAN PRIMARY KEY DEFAULT true CHECK (singleton),
    weights JSONB NOT NULL DEFAULT '{"preference":30,"distance":20,"popularity":20,"affinity":20,"review":10}'::jsonb
        CHECK (jsonb_typeof(weights) = 'object'),
    enabled BOOLEAN NOT NULL DEFAULT true,
    updated_by UUID REFERENCES users(id),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO recommendation_settings (singleton) VALUES (true)
ON CONFLICT (singleton) DO NOTHING;

CREATE TABLE IF NOT EXISTS sponsored_placements (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    entity_type TEXT NOT NULL CHECK (entity_type IN ('business','product','service')),
    entity_id TEXT NOT NULL CHECK (char_length(entity_id) BETWEEN 1 AND 80),
    business_id UUID REFERENCES businesses(id) ON DELETE CASCADE,
    starts_at TIMESTAMPTZ NOT NULL,
    ends_at TIMESTAMPTZ NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT false,
    created_by UUID NOT NULL REFERENCES users(id),
    approved_by UUID REFERENCES users(id),
    approved_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (ends_at > starts_at),
    CHECK (approved_by IS NULL OR approved_by <> created_by),
    CHECK (NOT is_active OR approved_by IS NOT NULL)
);

CREATE INDEX IF NOT EXISTS sponsored_placements_window_idx
    ON sponsored_placements (is_active, starts_at, ends_at);

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'abashyaka_api') THEN
        GRANT SELECT, INSERT, UPDATE ON recommendation_settings TO abashyaka_api;
        GRANT SELECT, INSERT, UPDATE, DELETE ON sponsored_placements TO abashyaka_api;
    END IF;
END $$;

COMMIT;
