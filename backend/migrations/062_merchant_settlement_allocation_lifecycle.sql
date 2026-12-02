-- Migration 062: Safe merchant settlement allocation lifecycle
-- Replaces the unconditional UNIQUE(payable_id) on merchant_settlement_batch_items
-- with a database-enforced active allocation registry so cancelled draft/reviewed/approved
-- batches release their payables while preserving immutable historical batch items.

CREATE TABLE IF NOT EXISTS merchant_settlement_active_allocations (
    payable_id UUID PRIMARY KEY REFERENCES merchant_payable_snapshots(id) ON DELETE RESTRICT,
    batch_id UUID NOT NULL REFERENCES merchant_settlement_batches(id) ON DELETE RESTRICT,
    allocated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Backfill active allocations for all non-cancelled batches.
INSERT INTO merchant_settlement_active_allocations (payable_id, batch_id, allocated_at)
SELECT bi.payable_id, bi.batch_id, b.created_at
FROM merchant_settlement_batch_items bi
JOIN merchant_settlement_batches b ON b.id = bi.batch_id
WHERE b.status <> 'cancelled'
ON CONFLICT (payable_id) DO NOTHING;

-- Drop unconditional unique constraints/indexes on historical batch items.
ALTER TABLE merchant_settlement_batch_items
    DROP CONSTRAINT IF EXISTS merchant_settlement_batch_items_payable_id_key;
DROP INDEX IF EXISTS merchant_payable_active_allocation_idx;

-- Trigger: inserting a batch item claims the active allocation (fails on concurrent duplicate).
CREATE OR REPLACE FUNCTION claim_merchant_settlement_allocation()
RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE batch_status TEXT;
BEGIN
    SELECT status INTO batch_status FROM merchant_settlement_batches WHERE id = NEW.batch_id;
    IF batch_status IS NULL OR batch_status = 'cancelled' THEN
        RAISE EXCEPTION 'cannot allocate payable to a missing or cancelled settlement batch';
    END IF;
    INSERT INTO merchant_settlement_active_allocations (payable_id, batch_id)
    VALUES (NEW.payable_id, NEW.batch_id);
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS merchant_settlement_batch_item_claim_alloc ON merchant_settlement_batch_items;
CREATE TRIGGER merchant_settlement_batch_item_claim_alloc
    BEFORE INSERT ON merchant_settlement_batch_items
    FOR EACH ROW EXECUTE FUNCTION claim_merchant_settlement_allocation();

-- Trigger: cancelling a pre-simulation batch atomically releases its active allocations;
-- simulated or reconciled batches cannot be cancelled.
CREATE OR REPLACE FUNCTION release_merchant_settlement_allocation_on_cancel()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.status = 'cancelled' AND OLD.status <> 'cancelled' THEN
        IF OLD.status IN ('simulated', 'reconciled') THEN
            RAISE EXCEPTION 'cannot cancel a simulated or reconciled settlement batch';
        END IF;
        DELETE FROM merchant_settlement_active_allocations WHERE batch_id = NEW.id;
    END IF;
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS merchant_settlement_batch_release_alloc ON merchant_settlement_batches;
CREATE TRIGGER merchant_settlement_batch_release_alloc
    AFTER UPDATE OF status ON merchant_settlement_batches
    FOR EACH ROW EXECUTE FUNCTION release_merchant_settlement_allocation_on_cancel();

GRANT SELECT, INSERT, DELETE ON merchant_settlement_active_allocations TO abashyaka_api;
