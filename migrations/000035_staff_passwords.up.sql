-- Личный пароль сотрудника панели: хранится только bcrypt-хеш.
-- Пустая строка — пароль ещё не задан; тогда владелец входит с паролем
-- сервера, а остальных не пускаем, пока владелец не задаст им пароль.
ALTER TABLE admin_staff ADD COLUMN IF NOT EXISTS password_hash TEXT NOT NULL DEFAULT '';
