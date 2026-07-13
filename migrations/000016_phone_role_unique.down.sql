ALTER TABLE users DROP CONSTRAINT IF EXISTS users_phone_role_key;
ALTER TABLE users ADD CONSTRAINT users_phone_key UNIQUE (phone);
