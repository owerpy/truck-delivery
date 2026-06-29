-- Мультиточечный маршрут заявки: несколько остановок по порядку.
-- from_*/to_* в orders остаются = первая/последняя точка (совместимость).
CREATE TABLE IF NOT EXISTS order_waypoints (
    id         UUID PRIMARY KEY,
    order_id   UUID NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    seq        INT  NOT NULL,
    country    VARCHAR(8)  NOT NULL DEFAULT 'UZ',
    region     VARCHAR(64) NOT NULL DEFAULT '',
    comment    TEXT        NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_order_waypoints_order
    ON order_waypoints(order_id, seq);
