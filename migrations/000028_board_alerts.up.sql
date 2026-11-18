-- Уведомления о грузах с доски объявлений по «Моим маршрутам» (вкл/выкл).
ALTER TABLE user_engagement ADD COLUMN IF NOT EXISTS board_alerts BOOLEAN NOT NULL DEFAULT TRUE;
-- Свежие грузы доски выбираются по времени добавления.
CREATE INDEX IF NOT EXISTS idx_board_ads_kind_created ON board_ads (kind, created_at);
