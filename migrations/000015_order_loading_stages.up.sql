-- Новые этапы рейса: приехал на погрузку, ожидает погрузку.
-- ALTER TYPE ... ADD VALUE нельзя откатить, поэтому down пустой.
ALTER TYPE order_status ADD VALUE IF NOT EXISTS 'arrived_pickup' AFTER 'driver_picked';
ALTER TYPE order_status ADD VALUE IF NOT EXISTS 'loading' AFTER 'arrived_pickup';
