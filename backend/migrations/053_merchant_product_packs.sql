ALTER TABLE products
    ADD COLUMN pack_parent_id uuid,
    ADD COLUMN pack_position integer,
    ADD COLUMN has_packs boolean NOT NULL DEFAULT false,
    ADD COLUMN pack_archived boolean NOT NULL DEFAULT false,
    ADD CONSTRAINT products_id_business_unique UNIQUE (id, business_id),
    ADD CONSTRAINT products_pack_parent_fk FOREIGN KEY (pack_parent_id, business_id)
        REFERENCES products(id, business_id) ON DELETE CASCADE,
    ADD CONSTRAINT products_pack_shape CHECK (
        (pack_parent_id IS NULL AND pack_position IS NULL) OR
        (pack_parent_id IS NOT NULL AND pack_parent_id <> id AND pack_position IS NOT NULL AND pack_position >= 0 AND
         pack_position < 12 AND NOT has_packs AND unit_label IS NOT NULL AND price IS NOT NULL)
    );

CREATE INDEX products_active_packs_idx
    ON products(pack_parent_id, pack_position) WHERE is_published AND pack_parent_id IS NOT NULL;
