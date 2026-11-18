-- Дни, в которые пользователь открывал приложение или мини-апп (по Ташкенту).
-- users.last_seen_at хранит только последний заход, а для DAU/WAU/MAU и
-- удержания нужна история. Одна строка на человека в день — таблица маленькая.
CREATE TABLE IF NOT EXISTS user_activity_days (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    day     DATE NOT NULL,
    source  TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (user_id, day)
);
CREATE INDEX IF NOT EXISTS idx_user_activity_day ON user_activity_days(day);
