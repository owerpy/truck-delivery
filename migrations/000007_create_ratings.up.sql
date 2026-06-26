-- 007: ratings
CREATE TABLE ratings (
    id          UUID    PRIMARY KEY DEFAULT uuid_generate_v4(),
    order_id    UUID    NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    driver_id   UUID    NOT NULL REFERENCES driver_profiles(id) ON DELETE CASCADE,
    customer_id UUID    NOT NULL REFERENCES users(id),
    score       SMALLINT NOT NULL CHECK (score BETWEEN 1 AND 5),
    comment     TEXT    NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(order_id) -- одна оценка на заказ
);

CREATE INDEX idx_ratings_driver_id ON ratings(driver_id);
