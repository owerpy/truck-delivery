DROP INDEX IF EXISTS idx_users_invite_code;
ALTER TABLE users DROP COLUMN IF EXISTS  fcm_token;
ALTER TABLE users DROP COLUMN IF EXISTS  invite_code;
