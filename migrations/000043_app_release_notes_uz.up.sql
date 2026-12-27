-- Окно "Вышла новая версия" в приложении: список нового на двух языках,
-- одна запись на сборку.
ALTER TABLE app_releases ADD COLUMN IF NOT EXISTS notes_uz TEXT;
CREATE UNIQUE INDEX IF NOT EXISTS uq_app_releases_build ON app_releases(platform, build_number);
