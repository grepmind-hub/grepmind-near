-- Phase 8B.7: Customer service-request reviews (one review per completed request).
-- Additive only. Not applied to shared development/production databases.

CREATE TABLE IF NOT EXISTS service_request_reviews (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    request_id UUID NOT NULL UNIQUE REFERENCES service_requests(id) ON DELETE CASCADE,
    business_id UUID NOT NULL REFERENCES businesses(id) ON DELETE CASCADE,
    customer_user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    rating SMALLINT NOT NULL CHECK (rating BETWEEN 1 AND 5),
    comment TEXT NOT NULL DEFAULT '' CHECK (char_length(comment) <= 1000),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS service_request_reviews_business_idx
    ON service_request_reviews (business_id, created_at DESC);

DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM pg_roles WHERE rolname = 'abashyaka_api'
    ) THEN
        GRANT SELECT, INSERT, UPDATE ON service_request_reviews TO abashyaka_api;
    END IF;
END $$;
