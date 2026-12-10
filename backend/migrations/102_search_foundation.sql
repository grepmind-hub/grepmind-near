-- Migration 102: Phase 8C.2 Search Foundation (Additive Only)
-- pg_trgm typo tolerance + GIN indexes for universal search/autocomplete.
-- Index creation is CONCURRENTLY-free for dev-scale tables; all IF NOT EXISTS
-- so re-runs are safe. No FTS config changes: trigram + ILIKE-prefix ranking
-- carries v1 (Odia aliases arrive in 8C.3 via the alias table).

BEGIN;

CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE INDEX IF NOT EXISTS businesses_name_trgm_idx
    ON businesses USING gin (name gin_trgm_ops);
CREATE INDEX IF NOT EXISTS businesses_desc_trgm_idx
    ON businesses USING gin (description gin_trgm_ops);

CREATE INDEX IF NOT EXISTS products_name_trgm_idx
    ON products USING gin (name gin_trgm_ops);

CREATE INDEX IF NOT EXISTS services_name_trgm_idx
    ON services USING gin (name gin_trgm_ops);

CREATE INDEX IF NOT EXISTS doctor_profiles_name_trgm_idx
    ON doctor_profiles USING gin (full_name gin_trgm_ops);

CREATE INDEX IF NOT EXISTS categories_name_trgm_idx
    ON categories USING gin (name gin_trgm_ops);

CREATE INDEX IF NOT EXISTS service_categories_name_trgm_idx
    ON service_categories USING gin (name gin_trgm_ops);

COMMIT;
