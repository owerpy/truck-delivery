-- Настройки панели, которые задаёт администратор. Первая из них — цели на
-- месяц (ключ goals): сколько заявок, рейсов и новых водителей хотим получить.
CREATE TABLE IF NOT EXISTS admin_settings (
    key        TEXT PRIMARY KEY,
    value      JSONB NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
