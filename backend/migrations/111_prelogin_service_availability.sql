-- 111_prelogin_service_availability.sql
-- Pre-login customer service availability: launch_status, customer_registration_enabled, state_name,
-- and deduplicated consent-based launch notification interest leads.

ALTER TABLE platform_delivery_localities
    ADD COLUMN IF NOT EXISTS launch_status TEXT NOT NULL DEFAULT 'active'
        CHECK (launch_status IN ('active', 'coming_soon', 'inactive')),
    ADD COLUMN IF NOT EXISTS customer_registration_enabled BOOLEAN NOT NULL DEFAULT true,
    ADD COLUMN IF NOT EXISTS state_name TEXT NOT NULL DEFAULT 'Odisha';

-- Sync existing rows: inactive localities default to 'inactive' launch_status.
UPDATE platform_delivery_localities
SET launch_status = CASE WHEN is_active THEN 'active' ELSE 'inactive' END
WHERE launch_status = 'active' AND NOT is_active;

ALTER TABLE location_interest_leads
    ADD COLUMN IF NOT EXISTS district_name TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS fcm_token TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS consent_given BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS consent_timestamp TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS dedup_key TEXT,
    ADD COLUMN IF NOT EXISTS notified_at TIMESTAMPTZ;

CREATE UNIQUE INDEX IF NOT EXISTS location_interest_leads_dedup_idx
    ON location_interest_leads (dedup_key)
    WHERE dedup_key IS NOT NULL;
