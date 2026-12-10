-- Migration 103: Phase 8C.3 Search Aliases (Additive Only)
-- Admin-managed synonym/acronym expansion for universal search:
-- English, Odia script, Romanized Odia, and common acronyms.
-- Terms are stored NFC-normalized lowercase; matching is case-insensitive.

BEGIN;

CREATE TABLE IF NOT EXISTS search_aliases (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    term TEXT NOT NULL CHECK (char_length(term) BETWEEN 1 AND 80),
    locale TEXT NOT NULL DEFAULT 'en' CHECK (locale IN ('en', 'or', 'romanized')),
    canonical TEXT NOT NULL CHECK (char_length(canonical) BETWEEN 1 AND 80),
    weight SMALLINT NOT NULL DEFAULT 100 CHECK (weight BETWEEN 1 AND 200),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS search_aliases_term_canonical_uidx
    ON search_aliases (lower(term), canonical);

CREATE INDEX IF NOT EXISTS search_aliases_term_idx
    ON search_aliases (lower(term)) WHERE is_active;

INSERT INTO search_aliases (term, locale, canonical, weight) VALUES
    -- Acronyms / abbreviations
    ('ac', 'en', 'air conditioner', 120),
    ('ac', 'en', 'conditioner', 100),
    ('tv', 'en', 'television', 100),
    ('fridge', 'en', 'refrigerator', 100),
    ('fridge', 'en', 'refrigerator repair', 90),
    ('wm', 'en', 'washing machine', 100),
    -- Healthcare: doctor / pharmacy (EN + Odia script + Romanized)
    ('doctor', 'en', 'doctor', 100),
    ('ଡାକ୍ତର', 'or', 'doctor', 120),
    ('daktar', 'romanized', 'doctor', 120),
    ('daktara', 'romanized', 'doctor', 100),
    ('pharmacy', 'en', 'pharmacy', 100),
    ('chemist', 'en', 'pharmacy', 110),
    ('chemist', 'en', 'medicines', 90),
    ('ଔଷଧ', 'or', 'pharmacy', 120),
    ('ଔଷଧ', 'or', 'medicines', 100),
    ('aushadha', 'romanized', 'pharmacy', 120),
    ('aushadha', 'romanized', 'medicines', 100),
    -- Trades (EN + Odia script + Romanized)
    ('electrician', 'en', 'electrician', 100),
    ('ବିଦ୍ୟୁତ୍ ମିସ୍ତ୍ରୀ', 'or', 'electrician', 110),
    ('bijuli mistri', 'romanized', 'electrician', 110),
    ('plumber', 'en', 'plumber', 100),
    ('ନଳ ମିସ୍ତ୍ରୀ', 'or', 'plumber', 110),
    ('nala mistri', 'romanized', 'plumber', 110),
    ('carpenter', 'en', 'carpenter', 100),
    ('କାଠ ମିସ୍ତ୍ରୀ', 'or', 'carpenter', 110),
    ('katha mistri', 'romanized', 'carpenter', 110),
    ('painter', 'en', 'painting', 100),
    ('ronga mistri', 'romanized', 'painting', 100),
    ('salon', 'en', 'beauty salon', 100),
    ('haircut', 'en', 'beauty salon', 80),
    -- Grocery / daily needs
    ('grocery', 'en', 'grocery', 100),
    ('kirana', 'en', 'grocery', 110),
    ('kirana', 'romanized', 'grocery', 110),
    ('sabji', 'romanized', 'grocery', 80),
    ('ଶାଗ', 'or', 'grocery', 80),
    -- Packing & moving / transport
    ('movers', 'en', 'packers movers', 100),
    ('packers', 'en', 'packers movers', 100),
    ('tempo', 'en', 'packers movers', 60)
ON CONFLICT (lower(term), canonical) DO NOTHING;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'abashyaka_api') THEN
        GRANT SELECT ON search_aliases TO abashyaka_api;
        GRANT SELECT, INSERT, UPDATE, DELETE ON search_aliases TO abashyaka_api;
    END IF;
END $$;

COMMIT;
