-- "Заявка ещё актуальна?": когда спросили и когда человек ответил, что да.
ALTER TABLE orders ADD COLUMN IF NOT EXISTS still_asked_at TIMESTAMPTZ;
ALTER TABLE orders ADD COLUMN IF NOT EXISTS still_at       TIMESTAMPTZ;

-- Правило включаем на 14 дней; если в панели его уже настроили, не трогаем.
INSERT INTO admin_settings (key, value, updated_at) VALUES ('stale_rule', '{"days": 14}', NOW())
ON CONFLICT (key) DO NOTHING;
