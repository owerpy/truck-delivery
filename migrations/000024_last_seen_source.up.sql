-- Откуда человек заходил последний раз: мини-апп или мобильное приложение.
-- Telegram такой информации не отдаёт, поэтому отмечаем у себя по запросам.
ALTER TABLE users ADD COLUMN IF NOT EXISTS last_seen_source TEXT;
