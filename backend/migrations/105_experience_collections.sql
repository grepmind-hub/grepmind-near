-- Migration 105: Phase 8C.6 Explore Collections (Additive Only)
-- Admin-curated collections surfaced on Explore. Each collection points at a
-- top-level category filter slug; items are resolved at read time against
-- currently eligible businesses only (approved, non-synthetic, city-scoped),
-- so a collection can never leak stale or ineligible listings. Admin CRUD
-- arrives with Stage 8C.9; rows here are seed content.

BEGIN;

CREATE TABLE IF NOT EXISTS experience_collections (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    title TEXT NOT NULL CHECK (char_length(title) BETWEEN 1 AND 80),
    subtitle TEXT NOT NULL DEFAULT '' CHECK (char_length(subtitle) <= 160),
    category_slug TEXT NOT NULL CHECK (char_length(category_slug) BETWEEN 1 AND 60),
    city TEXT,
    sort_order INTEGER NOT NULL DEFAULT 0,
    image_url TEXT NOT NULL DEFAULT '',
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS experience_collections_active_idx
    ON experience_collections (is_active, sort_order);

INSERT INTO experience_collections (title, subtitle, category_slug, sort_order) VALUES
    ('Food & Dining', 'Restaurants, cafes and bakeries near you', 'food', 10),
    ('Daily Grocery', 'Kirana stores and supermarkets', 'grocery', 20),
    ('Home Services', 'Tradespeople for repairs and care at home', 'services', 30),
    ('Health & Care', 'Clinics, hospitals and pharmacies', 'doctors', 40)
ON CONFLICT DO NOTHING;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'abashyaka_api') THEN
        GRANT SELECT, INSERT, UPDATE, DELETE ON experience_collections TO abashyaka_api;
    END IF;
END $$;

COMMIT;
