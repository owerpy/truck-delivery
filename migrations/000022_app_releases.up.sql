-- Версии приложения: показываем пользователю, что вышло обновление.
-- Для сборок из магазинов ведём в Play/App Store, для прямой раздачи —
-- даём ссылку на файл (такие сборки в магазины не публикуются).
CREATE TABLE IF NOT EXISTS app_releases (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    platform     TEXT NOT NULL,              -- 'android' | 'ios'
    version      TEXT NOT NULL,              -- 1.4.0
    build_number INTEGER NOT NULL DEFAULT 1, -- растёт с каждой сборкой
    min_version  TEXT,                       -- ниже этой — обновление обязательно
    store_url    TEXT,                       -- ссылка в Play / App Store
    file_url     TEXT,                       -- прямая ссылка на apk (только android)
    notes        TEXT,                       -- что нового
    is_published BOOLEAN NOT NULL DEFAULT TRUE,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_app_releases_platform
    ON app_releases(platform, build_number DESC);
