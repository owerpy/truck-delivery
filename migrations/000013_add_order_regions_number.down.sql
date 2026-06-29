DROP INDEX IF EXISTS idx_orders_from_region;
DROP INDEX IF EXISTS idx_orders_number;
ALTER TABLE orders
    DROP COLUMN IF EXISTS to_region,
    DROP COLUMN IF EXISTS to_country,
    DROP COLUMN IF EXISTS from_region,
    DROP COLUMN IF EXISTS from_country,
    DROP COLUMN IF EXISTS order_number;
