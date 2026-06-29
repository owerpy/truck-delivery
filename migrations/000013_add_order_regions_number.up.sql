ALTER TABLE orders
    ADD COLUMN IF NOT EXISTS order_number VARCHAR(8),
    ADD COLUMN IF NOT EXISTS from_country VARCHAR(8)  NOT NULL DEFAULT 'UZ',
    ADD COLUMN IF NOT EXISTS from_region  VARCHAR(64) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS to_country   VARCHAR(8)  NOT NULL DEFAULT 'UZ',
    ADD COLUMN IF NOT EXISTS to_region    VARCHAR(64) NOT NULL DEFAULT '';

CREATE UNIQUE INDEX IF NOT EXISTS idx_orders_number
    ON orders(order_number) WHERE order_number IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_orders_from_region ON orders(from_region);
