ALTER TABLE users
    DROP COLUMN IF EXISTS app_platform,
    DROP COLUMN IF EXISTS app_version,
    DROP COLUMN IF EXISTS app_build,
    DROP COLUMN IF EXISTS app_version_at;
