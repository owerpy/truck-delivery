DROP TABLE IF EXISTS account_deletion_requests;
DROP INDEX IF EXISTS idx_users_active;
ALTER TABLE users DROP COLUMN IF EXISTS deleted_at;
