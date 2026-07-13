-- Разрешаем один номер под несколькими ролями (заказчик + водитель + владелец).
-- Уникальность переносим с phone на пару (phone, role).
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_phone_key;
ALTER TABLE users ADD CONSTRAINT users_phone_role_key UNIQUE (phone, role);
