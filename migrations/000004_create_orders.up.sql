CREATE TYPE order_status AS ENUM (
    'created', 'searching', 'driver_picked', 'in_progress', 'completed', 'cancelled'
);
CREATE TYPE delivery_type AS ENUM ('local', 'international');

CREATE TABLE orders (
    id                 UUID          PRIMARY KEY DEFAULT uuid_generate_v4(),
    customer_id        UUID          NOT NULL REFERENCES users(id),
    assigned_driver_id UUID          REFERENCES driver_profiles(id) ON DELETE SET NULL,
    load_address       TEXT          NOT NULL,
    unload_address     TEXT          NOT NULL,
    cargo_description  TEXT          NOT NULL DEFAULT '',
    weight_kg          NUMERIC(10,2) NOT NULL,
    volume_m3          NUMERIC(10,2) NOT NULL,
    vehicle_type_req   vehicle_type  NOT NULL,
    delivery_type      delivery_type NOT NULL DEFAULT 'local',
    scheduled_at       TIMESTAMPTZ,  -- NULL для международных без даты
    status             order_status  NOT NULL DEFAULT 'created',
    total_cost         NUMERIC(15,2),
    created_at         TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ   NOT NULL DEFAULT NOW()
);

CREATE TABLE order_status_log (
    id         UUID        PRIMARY KEY DEFAULT uuid_generate_v4(),
    order_id   UUID        NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    from_status order_status,
    to_status  order_status NOT NULL,
    changed_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_orders_customer_id ON orders(customer_id);
CREATE INDEX idx_orders_status      ON orders(status);
CREATE INDEX idx_orders_driver_id   ON orders(assigned_driver_id);
CREATE INDEX idx_orders_created_at  ON orders(created_at DESC);
CREATE INDEX idx_order_status_log   ON order_status_log(order_id);
