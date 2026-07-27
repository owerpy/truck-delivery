-- Машина может существовать без водителя (владелец добавил по номеру,
-- водитель ещё не зарегистрировался). Связка идёт по plate_number (UNIQUE).
ALTER TABLE vehicles ALTER COLUMN driver_id DROP NOT NULL;

-- Индекс по номеру для быстрого поиска при добавлении/связывании.
CREATE INDEX IF NOT EXISTS idx_vehicles_plate ON vehicles(plate_number);
