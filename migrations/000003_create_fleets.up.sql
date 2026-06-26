CREATE TABLE fleets (
    id          UUID         PRIMARY KEY DEFAULT uuid_generate_v4(),
    owner_id    UUID         NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name        VARCHAR(255) NOT NULL,
    description TEXT         NOT NULL DEFAULT '',
    is_active   BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE TABLE fleet_members (
    id         UUID        PRIMARY KEY DEFAULT uuid_generate_v4(),
    fleet_id   UUID        NOT NULL REFERENCES fleets(id) ON DELETE CASCADE,
    driver_id  UUID        REFERENCES driver_profiles(id) ON DELETE SET NULL,
    vehicle_id UUID        REFERENCES vehicles(id) ON DELETE SET NULL,
    joined_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_member_type CHECK (
        (driver_id IS NOT NULL AND vehicle_id IS NULL) OR
        (driver_id IS NULL AND vehicle_id IS NOT NULL)
    )
);

-- Добавляем fleet_id в driver_profiles и vehicles после создания fleets
ALTER TABLE driver_profiles ADD CONSTRAINT fk_driver_fleet
    FOREIGN KEY (fleet_id) REFERENCES fleets(id) ON DELETE SET NULL;

ALTER TABLE vehicles ADD CONSTRAINT fk_vehicle_fleet
    FOREIGN KEY (fleet_id) REFERENCES fleets(id) ON DELETE SET NULL;

CREATE INDEX idx_fleets_owner_id      ON fleets(owner_id);
CREATE INDEX idx_fleet_members_fleet  ON fleet_members(fleet_id);
CREATE INDEX idx_fleet_members_driver ON fleet_members(driver_id);
