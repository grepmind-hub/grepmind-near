BEGIN;

CREATE TABLE merchant_web_credentials (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    username TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    version UUID NOT NULL,
    temporary_until TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ
);

ALTER TABLE sessions ADD COLUMN merchant_web_version UUID;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'abashyaka_api') THEN
        GRANT SELECT, INSERT, UPDATE ON merchant_web_credentials TO abashyaka_api;
    END IF;
END
$$;

COMMIT;
