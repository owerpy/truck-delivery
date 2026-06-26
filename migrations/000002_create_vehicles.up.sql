CREATE TYPE vehicle_type AS ENUM ('open', 'closed', 'refrigerator', 'tank', 'flatbed');
CREATE TYPE driver_status AS ENUM ('offline', 'available', 'busy');

CREATE TABLE driver_profiles (
    id          UUID         PRIMARY KEY DEFAULT uuid_generate_v4(),
    user_id     UUID         NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    license_no  VARCHAR(50)  NOT NULL,
    status      driver_status NOT NULL DEFAULT 'offline',
    fleet_id    UUID,        -- заполняется после создания таблицы fleets
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    UNIQUE (user_id)
);

CREATE INDEX idx_driver_profiles_user_id ON driver_profiles(user_id);
CREATE INDEX idx_driver_profiles_status  ON driver_profiles(status);

CREATE TABLE vehicles (
    id           UUID         PRIMARY KEY DEFAULT uuid_generate_v4(),
    driver_id    UUID         NOT NULL REFERENCES driver_profiles(id) ON DELETE CASCADE,
    fleet_id     UUID,
    plate_number VARCHAR(20)  NOT NULL UNIQUE,
    model        VARCHAR(100) NOT NULL DEFAULT '',
    type         vehicle_type NOT NULL,
    capacity_kg  NUMERIC(10,2) NOT NULL,
    volume_m3    NUMERIC(10,2) NOT NULL,
    is_available BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_vehicles_driver_id    ON vehicles(driver_id);
CREATE INDEX idx_vehicles_type_avail   ON vehicles(type, is_available);
