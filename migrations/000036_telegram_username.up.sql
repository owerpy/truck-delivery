-- Ник в Telegram: чтобы из панели можно было написать человеку.
-- username_at — когда ник последний раз сверяли с Telegram: его меняют и убирают.
ALTER TABLE telegram_contacts ADD COLUMN IF NOT EXISTS username TEXT NOT NULL DEFAULT '';
ALTER TABLE telegram_contacts ADD COLUMN IF NOT EXISTS username_at TIMESTAMPTZ;
CREATE INDEX IF NOT EXISTS idx_telegram_contacts_phone ON telegram_contacts (phone);
