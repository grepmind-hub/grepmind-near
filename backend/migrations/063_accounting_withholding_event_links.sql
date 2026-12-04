BEGIN;

-- Order identifiers follow the same cross-source convention as order_tax_snapshots.
ALTER TABLE income_tax_tds_entries
    ADD COLUMN order_id UUID,
    ADD COLUMN source_event_type TEXT,
    ADD COLUMN source_event_id UUID,
    ADD COLUMN reverses_entry_id UUID REFERENCES income_tax_tds_entries(id) ON DELETE RESTRICT,
    ADD CONSTRAINT income_tax_tds_event_link_check CHECK (
        (source_event_type IS NULL AND source_event_id IS NULL AND order_id IS NULL AND reverses_entry_id IS NULL)
        OR (
            source_event_type IS NOT NULL AND length(btrim(source_event_type)) > 0
            AND source_event_id IS NOT NULL
            AND ((entry_type = 'reversal') = (reverses_entry_id IS NOT NULL))
        )
    );

CREATE UNIQUE INDEX income_tax_tds_source_event_idx
    ON income_tax_tds_entries(source_event_type, source_event_id)
    WHERE source_event_id IS NOT NULL;

CREATE INDEX income_tax_tds_order_idx ON income_tax_tds_entries(order_id)
    WHERE order_id IS NOT NULL;

COMMIT;
