ALTER TABLE vehicles DROP CONSTRAINT IF EXISTS fk_vehicle_fleet;
ALTER TABLE driver_profiles DROP CONSTRAINT IF EXISTS fk_driver_fleet;
DROP TABLE IF EXISTS fleet_members;
DROP TABLE IF EXISTS fleets;
