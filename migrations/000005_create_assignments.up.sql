CREATE TYPE assignment_status AS ENUM ('pending', 'accepted', 'rejected', 'expired');

CREATE TABLE assignments (
    id           UUID              PRIMARY KEY DEFAULT uuid_generate_v4(),
    order_id     UUID              NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    driver_id    UUID              NOT NULL REFERENCES driver_profiles(id),
    vehicle_id   UUID              NOT NULL REFERENCES vehicles(id),
    status       assignment_status NOT NULL DEFAULT 'pending',
    offered_at   TIMESTAMPTZ       NOT NULL DEFAULT NOW(),
    responded_at TIMESTAMPTZ,
    created_at   TIMESTAMPTZ       NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_assignments_order_id  ON assignments(order_id);
CREATE INDEX idx_assignments_driver_id ON assignments(driver_id);
CREATE INDEX idx_assignments_status    ON assignments(status);
-- Для поиска просроченных pending
CREATE INDEX idx_assignments_pending_offered
    ON assignments(status, offered_at)
    WHERE status = 'pending';
