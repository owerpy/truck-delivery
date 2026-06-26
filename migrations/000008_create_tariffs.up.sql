CREATE TABLE tariffs (
    id               UUID         PRIMARY KEY DEFAULT uuid_generate_v4(),
    from_region      VARCHAR(100) NOT NULL,
    to_region        VARCHAR(100) NOT NULL,
    vehicle_type     vehicle_type NOT NULL,
    base_price_uzs   NUMERIC(15,2) NOT NULL,
    price_per_km_uzs NUMERIC(10,2) NOT NULL DEFAULT 0,
    is_active        BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    UNIQUE (from_region, to_region, vehicle_type)
);

CREATE INDEX idx_tariffs_route ON tariffs(from_region, to_region);
CREATE INDEX idx_tariffs_active ON tariffs(is_active);
