DROP TABLE IF EXISTS order_declined_drivers;
DROP INDEX IF EXISTS idx_orders_pending_reserve;
ALTER TABLE orders DROP COLUMN IF EXISTS reserved_until, DROP COLUMN IF EXISTS offered_price, DROP COLUMN IF EXISTS confirm_state;
