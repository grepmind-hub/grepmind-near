-- Migration 097: Phase 8B Service Quotation Engine (Additive Only)
-- Net-new tables. Approval never creates payment intents or settlement
-- obligations (Phase 8B Task 11 / Phase 7C remains on hold).

BEGIN;

-- 1. Quotation header (versioned per service request)
CREATE TABLE IF NOT EXISTS service_quotations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    request_id UUID NOT NULL REFERENCES service_requests(id) ON DELETE CASCADE,
    business_id UUID NOT NULL REFERENCES businesses(id) ON DELETE CASCADE,
    version INTEGER NOT NULL DEFAULT 1
        CHECK (version >= 1),
    status TEXT NOT NULL DEFAULT 'draft'
        CHECK (status IN ('draft', 'submitted', 'approved', 'rejected', 'expired', 'superseded')),
    validity_expires_at TIMESTAMPTZ,
    estimated_duration_mins INTEGER
        CHECK (estimated_duration_mins IS NULL OR estimated_duration_mins BETWEEN 1 AND 10080),
    tax_disclosure_text TEXT NOT NULL DEFAULT '',
    total_minor BIGINT NOT NULL DEFAULT 0
        CHECK (total_minor >= 0),
    currency CHAR(3) NOT NULL DEFAULT 'INR',
    payment_disclosure TEXT NOT NULL DEFAULT 'Pay directly to the professional',
    notes TEXT NOT NULL DEFAULT '',
    created_by UUID REFERENCES users(id),
    submitted_at TIMESTAMPTZ,
    approved_by UUID REFERENCES users(id),
    approved_at TIMESTAMPTZ,
    rejected_by UUID REFERENCES users(id),
    rejected_at TIMESTAMPTZ,
    rejection_reason TEXT
        CHECK (rejection_reason IS NULL OR char_length(rejection_reason) <= 500),
    -- Immutable snapshot of approved line items for dispute/completion comparison
    approved_snapshot JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (char_length(notes) <= 2000),
    CHECK (char_length(tax_disclosure_text) <= 1000),
    CHECK (approved_by IS NULL OR approved_at IS NOT NULL),
    CHECK (status <> 'approved' OR approved_snapshot IS NOT NULL)
);

-- At most one live (non-terminal) quotation version per request
CREATE UNIQUE INDEX IF NOT EXISTS service_quotations_active_uidx
    ON service_quotations (request_id)
    WHERE status IN ('draft', 'submitted', 'approved');

-- Latest version lookup
CREATE INDEX IF NOT EXISTS service_quotations_request_version_idx
    ON service_quotations (request_id, version DESC);

CREATE INDEX IF NOT EXISTS service_quotations_business_status_idx
    ON service_quotations (business_id, status, created_at DESC);

-- 2. Itemized quotation lines
CREATE TABLE IF NOT EXISTS service_quotation_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    quotation_id UUID NOT NULL REFERENCES service_quotations(id) ON DELETE CASCADE,
    line_type TEXT NOT NULL
        CHECK (line_type IN (
            'visit_charge', 'labour', 'material', 'spare_part',
            'optional_service', 'other', 'tax'
        )),
    description TEXT NOT NULL,
    quantity NUMERIC(10,2) NOT NULL DEFAULT 1
        CHECK (quantity > 0 AND quantity <= 10000),
    unit_amount_minor BIGINT NOT NULL
        CHECK (unit_amount_minor >= 0),
    amount_minor BIGINT NOT NULL
        CHECK (amount_minor >= 0),
    is_optional BOOLEAN NOT NULL DEFAULT false,
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (char_length(description) BETWEEN 1 AND 500),
    -- amount = round(quantity * unit) enforced at application layer; DB keeps non-negative
    CHECK (amount_minor = ROUND(quantity * unit_amount_minor))
);

CREATE INDEX IF NOT EXISTS service_quotation_items_quotation_idx
    ON service_quotation_items (quotation_id, sort_order, id);

-- 3. Recompute header total when items change (application also sets total_minor;
--    trigger keeps header consistent for admin/read paths)
CREATE OR REPLACE FUNCTION sync_service_quotation_total() RETURNS trigger AS $$
BEGIN
    UPDATE service_quotations q
    SET total_minor = COALESCE((
        SELECT SUM(i.amount_minor) FROM service_quotation_items i
        WHERE i.quotation_id = COALESCE(NEW.quotation_id, OLD.quotation_id)
    ), 0),
    updated_at = now()
    WHERE q.id = COALESCE(NEW.quotation_id, OLD.quotation_id);
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS service_quotation_items_sync_total ON service_quotation_items;
CREATE TRIGGER service_quotation_items_sync_total
    AFTER INSERT OR UPDATE OR DELETE ON service_quotation_items
    FOR EACH ROW EXECUTE FUNCTION sync_service_quotation_total();

-- 4. Least-privilege grants
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'abashyaka_api') THEN
        GRANT SELECT, INSERT, UPDATE ON service_quotations TO abashyaka_api;
        GRANT SELECT, INSERT, UPDATE, DELETE ON service_quotation_items TO abashyaka_api;
    END IF;
END $$;

COMMIT;
