-- Когда пользователь последний раз пользовался приложением. Нужно админке:
-- по дате регистрации не видно, живой аккаунт или заброшенный.
ALTER TABLE users ADD COLUMN IF NOT EXISTS last_seen_at TIMESTAMPTZ;
CREATE INDEX IF NOT EXISTS idx_users_last_seen ON users(last_seen_at DESC NULLS LAST);
