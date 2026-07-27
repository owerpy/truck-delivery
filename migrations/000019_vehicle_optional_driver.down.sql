DROP INDEX IF EXISTS idx_vehicles_plate;
-- Осторожно: вернуть NOT NULL можно только если нет машин без водителя.
ALTER TABLE vehicles ALTER COLUMN driver_id SET NOT NULL;
