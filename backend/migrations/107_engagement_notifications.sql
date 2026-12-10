-- Migration 107: Phase 8C.10 Engagement Notification Dedup + Price Alerts (Additive Only)
-- notifications.dedup_key gives durable (restart-safe) dedup for engagement
-- fanout/reminders on top of the hub's in-memory event-ID dedup.
-- price_alerts stores user-requested price-drop watches with the price at
-- subscription time as the baseline.

BEGIN;

ALTER TABLE notifications ADD COLUMN IF NOT EXISTS dedup_key TEXT;

CREATE UNIQUE INDEX IF NOT EXISTS notifications_dedup_idx
    ON notifications (user_id, dedup_key)
    WHERE dedup_key IS NOT NULL;

CREATE TABLE IF NOT EXISTS price_alerts (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    product_id UUID NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    baseline_price DOUBLE PRECISION NOT NULL CHECK (baseline_price > 0),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, product_id)
);

CREATE INDEX IF NOT EXISTS price_alerts_product_idx
    ON price_alerts (product_id, is_active);

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'abashyaka_api') THEN
        GRANT SELECT, INSERT, UPDATE, DELETE ON price_alerts TO abashyaka_api;
        GRANT UPDATE ON notifications TO abashyaka_api;
    END IF;
END $$;

COMMIT;
