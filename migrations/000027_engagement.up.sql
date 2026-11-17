-- Удержание: ради чего человек открывает приложение каждый день.
--
-- route_subscriptions — «мои маршруты» водителя и автопарка. По ним новые
--   заявки сразу уходят push-уведомлением и сообщением бота в Telegram.
--   Пустое поле = «любой» (любая область страны, любая страна, любой кузов).
-- favorite_drivers — постоянные водители заказчика: им заявка приходит первой.
-- user_engagement — цель заработка на неделю и утренняя сводка.

CREATE TABLE IF NOT EXISTS route_subscriptions (
    id           UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    from_country VARCHAR(4)  NOT NULL DEFAULT '',
    from_region  TEXT        NOT NULL DEFAULT '',
    to_country   VARCHAR(4)  NOT NULL DEFAULT '',
    to_region    TEXT        NOT NULL DEFAULT '',
    vehicle_type TEXT        NOT NULL DEFAULT '',
    is_active    BOOLEAN     NOT NULL DEFAULT TRUE,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_route_subs_user ON route_subscriptions (user_id);
CREATE INDEX IF NOT EXISTS idx_route_subs_match
    ON route_subscriptions (from_country, from_region) WHERE is_active;

CREATE TABLE IF NOT EXISTS favorite_drivers (
    customer_id UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    driver_id   UUID        NOT NULL REFERENCES driver_profiles(id) ON DELETE CASCADE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (customer_id, driver_id)
);
CREATE INDEX IF NOT EXISTS idx_favorite_drivers_driver ON favorite_drivers (driver_id);

CREATE TABLE IF NOT EXISTS user_engagement (
    user_id         UUID          PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    weekly_goal_uzs NUMERIC(15,2) NOT NULL DEFAULT 0,
    digest_enabled  BOOLEAN       NOT NULL DEFAULT TRUE,
    digest_sent_on  DATE,
    updated_at      TIMESTAMPTZ   NOT NULL DEFAULT NOW()
);

-- Быстрый поиск времени завершения рейса для подсчёта заработка.
CREATE INDEX IF NOT EXISTS idx_order_status_log_completed
    ON order_status_log (order_id, changed_at DESC) WHERE to_status = 'completed';
