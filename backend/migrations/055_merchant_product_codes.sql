ALTER TABLE products ADD COLUMN product_code text;

CREATE TABLE merchant_product_code_counters (
    business_id uuid PRIMARY KEY REFERENCES businesses(id) ON DELETE CASCADE,
    last_number bigint NOT NULL CHECK (last_number > 0)
);

WITH numbered AS (
    SELECT p.id, p.business_id, b.merchant_code,
           row_number() OVER (PARTITION BY p.business_id ORDER BY p.updated_at, p.id) AS number
    FROM products p JOIN businesses b ON b.id = p.business_id
    WHERE p.pack_parent_id IS NULL
), coded AS (
    UPDATE products p
    SET product_code = numbered.merchant_code || '-' || numbered.number
    FROM numbered WHERE p.id = numbered.id
    RETURNING p.business_id, numbered.number
)
INSERT INTO merchant_product_code_counters (business_id, last_number)
SELECT business_id, max(number) FROM coded GROUP BY business_id;

ALTER TABLE products
    ADD CONSTRAINT products_product_code_unique UNIQUE (product_code),
    ADD CONSTRAINT products_product_code_for_listing
        CHECK ((pack_parent_id IS NULL) = (product_code IS NOT NULL));

CREATE FUNCTION assign_merchant_product_code()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
    allocated_number bigint;
    code_prefix text;
BEGIN
    IF NEW.pack_parent_id IS NOT NULL THEN
        RETURN NEW;
    END IF;

    SELECT merchant_code INTO STRICT code_prefix FROM businesses WHERE id = NEW.business_id;

    INSERT INTO merchant_product_code_counters AS counter (business_id, last_number)
    VALUES (NEW.business_id, 1)
    ON CONFLICT (business_id) DO UPDATE SET last_number = counter.last_number + 1
    RETURNING last_number INTO allocated_number;

    NEW.product_code := code_prefix || '-' || allocated_number;
    RETURN NEW;
END;
$$;

CREATE TRIGGER products_assign_merchant_code
BEFORE INSERT ON products
FOR EACH ROW EXECUTE FUNCTION assign_merchant_product_code();

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'abashyaka_api') THEN
        GRANT SELECT, INSERT, UPDATE ON merchant_product_code_counters TO abashyaka_api;
    END IF;
END;
$$;
