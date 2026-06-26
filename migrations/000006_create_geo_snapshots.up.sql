-- 006: geo_snapshots
CREATE TABLE geo_snapshots (
    id         UUID          PRIMARY KEY DEFAULT uuid_generate_v4(),
    driver_id  UUID          NOT NULL REFERENCES driver_profiles(id) ON DELETE CASCADE,
    order_id   UUID          REFERENCES orders(id) ON DELETE SET NULL,
    lat        NUMERIC(10,7) NOT NULL,
    lng        NUMERIC(10,7) NOT NULL,
    accuracy   NUMERIC(8,2)  NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ   NOT NULL DEFAULT NOW()
);

-- Берём последнюю точку водителя
CREATE INDEX idx_geo_driver_time ON geo_snapshots(driver_id, created_at DESC);
CREATE INDEX idx_geo_order_time  ON geo_snapshots(order_id, created_at DESC);
