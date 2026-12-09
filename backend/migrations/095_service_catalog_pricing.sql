-- Migration 095: Phase 8B Service Catalog Pricing Models (Additive Only)
-- Keeps legacy indicative_price_min/max NUMERIC for compatibility; adds integer
-- minor-unit price and pricing/service-mode metadata required by Task 3.

BEGIN;

ALTER TABLE services
    ADD COLUMN IF NOT EXISTS pricing_model TEXT NOT NULL DEFAULT 'fixed'
        CHECK (pricing_model IN ('fixed', 'visit_charge', 'hourly', 'unit', 'quotation', 'appointment')),
    ADD COLUMN IF NOT EXISTS price_minor BIGINT
        CHECK (price_minor IS NULL OR price_minor >= 0),
    ADD COLUMN IF NOT EXISTS price_type TEXT NOT NULL DEFAULT 'exact'
        CHECK (price_type IN ('exact', 'starting_from', 'estimate', 'after_inspection')),
    ADD COLUMN IF NOT EXISTS service_mode TEXT NOT NULL DEFAULT 'doorstep'
        CHECK (service_mode IN ('doorstep', 'workshop', 'business_location', 'urgent')),
    ADD COLUMN IF NOT EXISTS duration_mins INTEGER
        CHECK (duration_mins IS NULL OR duration_mins BETWEEN 1 AND 1440),
    ADD COLUMN IF NOT EXISTS exclusions TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS is_urgent_available BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS service_category_slug TEXT
        REFERENCES service_categories(slug) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now();

-- Dual-read consistency: when both units are present they must describe the same amount
-- (legacy rupees NUMERIC == price_minor / 100). Enforced only when both are set.
ALTER TABLE services
    DROP CONSTRAINT IF EXISTS services_price_units_consistent_check;
ALTER TABLE services
    ADD CONSTRAINT services_price_units_consistent_check
    CHECK (
        price_minor IS NULL
        OR indicative_price_min IS NULL
        OR abs(indicative_price_min - (price_minor::numeric / 100.0)) < 0.005
    );

CREATE INDEX IF NOT EXISTS services_category_slug_idx
    ON services (service_category_slug)
    WHERE service_category_slug IS NOT NULL;

CREATE INDEX IF NOT EXISTS services_pricing_model_idx
    ON services (pricing_model, is_active);

-- Least-privilege grants
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'abashyaka_api') THEN
        GRANT SELECT, INSERT, UPDATE ON services TO abashyaka_api;
    END IF;
END $$;

COMMIT;
