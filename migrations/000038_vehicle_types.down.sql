-- Назад к enum можно вернуться, только если новых машин ещё не добавляли.
ALTER TABLE vehicles ALTER COLUMN type TYPE vehicle_type USING type::vehicle_type;
ALTER TABLE orders   ALTER COLUMN vehicle_type_req TYPE vehicle_type USING vehicle_type_req::vehicle_type;
ALTER TABLE tariffs  ALTER COLUMN vehicle_type TYPE vehicle_type USING vehicle_type::vehicle_type;
DROP TABLE IF EXISTS vehicle_types;
