-- Новый этап: водитель выехал за грузом (до приезда на погрузку).
ALTER TYPE order_status ADD VALUE IF NOT EXISTS 'to_pickup' AFTER 'driver_picked';
