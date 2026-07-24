-- Telegram Mini App: привязка аккаунтов и контакты из бота
ALTER TABLE users ADD COLUMN IF NOT EXISTS telegram_id BIGINT;
CREATE INDEX IF NOT EXISTS idx_users_telegram_id ON users (telegram_id) WHERE telegram_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS telegram_contacts (
    telegram_id BIGINT PRIMARY KEY,
    phone       TEXT NOT NULL,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
