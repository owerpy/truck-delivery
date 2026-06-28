ALTER TABLE users
    ADD COLUMN IF NOT EXISTS invite_code  VARCHAR(6),
    ADD COLUMN IF NOT EXISTS fcm_token    TEXT NOT NULL DEFAULT '';

-- Инвайт-код уникален среди заданных значений (NULL допускает множество).
CREATE UNIQUE INDEX IF NOT EXISTS idx_users_invite_code
    ON users(invite_code) WHERE invite_code IS NOT NULL;
