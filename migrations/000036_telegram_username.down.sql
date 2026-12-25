DROP INDEX IF EXISTS idx_telegram_contacts_phone;
ALTER TABLE telegram_contacts DROP COLUMN IF EXISTS username_at;
ALTER TABLE telegram_contacts DROP COLUMN IF EXISTS username;
