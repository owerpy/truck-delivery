-- Доска объявлений: внешние объявления из TG-каналов, собранные userbot'ом
-- и структурированные через ИИ. Это НЕ заказы — отдельная сущность.

-- Каналы, которые слушает userbot (управляются через админку без пересборки).
CREATE TABLE IF NOT EXISTS board_channels (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    channel     TEXT NOT NULL UNIQUE,          -- @username или числовой id канала
    title       TEXT,                          -- название для админки
    is_active   BOOLEAN NOT NULL DEFAULT TRUE,
    added_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Объявления, распознанные из постов каналов.
CREATE TABLE IF NOT EXISTS board_ads (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    kind           TEXT NOT NULL,              -- 'cargo' (ищут машину) | 'truck' (свободная машина)
    from_region    TEXT,                       -- откуда (распознанный регион/город)
    to_region      TEXT,                       -- куда
    from_country   TEXT,                       -- страна отправления (если межгород)
    to_country     TEXT,
    cargo_desc     TEXT,                       -- что за груз
    weight_kg      DOUBLE PRECISION,           -- вес, если распознан (иначе NULL)
    vehicle_type   TEXT,                       -- тип кузова: open/closed/refrigerator/tank/flatbed
    price_text     TEXT,                       -- цена как в объявлении ("договорная", "5 млн")
    date_text      TEXT,                       -- когда ("завтра", "15 марта")
    contact_phone  TEXT,                       -- телефон из текста
    contact_username TEXT,                     -- @username из текста
    lang           TEXT,                       -- язык оригинала: uz/ru/kz/other
    original_text  TEXT NOT NULL,              -- исходный текст поста (как было)
    source_channel TEXT NOT NULL,              -- @канал, откуда пришло
    source_msg_id  BIGINT,                     -- id сообщения в канале
    source_link    TEXT,                       -- ссылка на оригинальный пост (t.me/...)
    posted_at      TIMESTAMPTZ,                -- когда опубликовано в канале
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Быстрый список последних объявлений + фильтр по типу.
CREATE INDEX IF NOT EXISTS idx_board_ads_created ON board_ads(created_at DESC);
CREATE INDEX IF NOT EXISTS idx_board_ads_kind    ON board_ads(kind);

-- Защита от дублей: один и тот же пост из канала не заводим дважды.
CREATE UNIQUE INDEX IF NOT EXISTS uq_board_ads_source
    ON board_ads(source_channel, source_msg_id)
    WHERE source_msg_id IS NOT NULL;
