-- С какой версией приложения человек заходил последний раз.
-- NULL – версия не известна: 1.0.2 и старше её не сообщают.
ALTER TABLE users
    ADD COLUMN IF NOT EXISTS app_platform   TEXT,
    ADD COLUMN IF NOT EXISTS app_version    TEXT,
    ADD COLUMN IF NOT EXISTS app_build      INT,
    ADD COLUMN IF NOT EXISTS app_version_at TIMESTAMPTZ;
