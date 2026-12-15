-- 112_business_accepting_orders.sql
-- Live merchant store availability switch (open vs paused for orders) and timestamp.

ALTER TABLE businesses
    ADD COLUMN IF NOT EXISTS is_accepting_orders BOOLEAN NOT NULL DEFAULT true,
    ADD COLUMN IF NOT EXISTS accepting_orders_updated_at TIMESTAMPTZ;
