-- Migration 101: Phase 8C.1 Customer Preferences + Engagement Events (Additive Only)
-- Preferences live beside users.preferred_language/notification_preferences
-- (which stay the source for language + transactional prefs). Engagement
-- events are validated server-side; healthcare activity is recorded only as
-- neutral discovery and is never eligible for advertising targeting.

BEGIN;

CREATE TABLE IF NOT EXISTS customer_preferences (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    favorite_categories TEXT[] NOT NULL DEFAULT ARRAY[]::TEXT[],
    personalization_opt_out BOOLEAN NOT NULL DEFAULT false,
    marketing_opt_in BOOLEAN NOT NULL DEFAULT false,
    quiet_hours JSONB NOT NULL DEFAULT '{}'::jsonb
        CHECK (jsonb_typeof(quiet_hours) = 'object'),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (cardinality(favorite_categories) <= 32)
);

CREATE TABLE IF NOT EXISTS customer_engagement_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    event_type TEXT NOT NULL CHECK (event_type IN (
        'search_submitted', 'listing_viewed', 'product_viewed', 'service_viewed',
        'category_selected', 'favorite_added', 'favorite_removed',
        'recommendation_selected', 'order_completed', 'booking_completed'
    )),
    entity_type TEXT NOT NULL DEFAULT ''
        CHECK (entity_type IN ('', 'business', 'product', 'service', 'doctor', 'consultation_location', 'category')),
    entity_id TEXT NOT NULL DEFAULT '' CHECK (char_length(entity_id) <= 80),
    locality_id UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS customer_engagement_events_user_idx
    ON customer_engagement_events (user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS customer_engagement_events_retention_idx
    ON customer_engagement_events (created_at);

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'abashyaka_api') THEN
        GRANT SELECT, INSERT, UPDATE, DELETE ON customer_preferences TO abashyaka_api;
        GRANT SELECT, INSERT, DELETE ON customer_engagement_events TO abashyaka_api;
    END IF;
END $$;

COMMIT;
