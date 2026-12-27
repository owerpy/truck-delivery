-- Рассылка водителям: "68 новых грузов". Каждый адресат записан отдельно,
-- чтобы после перезапуска никто не получил сообщение дважды.
CREATE TABLE IF NOT EXISTS broadcasts (
    id          UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    text_uz     TEXT        NOT NULL,
    text_ru     TEXT        NOT NULL,
    send_at     TIMESTAMPTZ NOT NULL,
    -- scheduled → sending → done; cancelled – отменили; missed – не вышло вовремя
    status      TEXT        NOT NULL DEFAULT 'scheduled',
    loads       INT         NOT NULL DEFAULT 0,
    started_at  TIMESTAMPTZ,
    finished_at TIMESTAMPTZ,
    created_by  UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
-- Две рассылки сразу не ставим и не шлём.
CREATE UNIQUE INDEX IF NOT EXISTS broadcasts_one_active ON broadcasts ((TRUE)) WHERE status IN ('scheduled', 'sending');

CREATE TABLE IF NOT EXISTS broadcast_recipients (
    broadcast_id UUID NOT NULL REFERENCES broadcasts(id) ON DELETE CASCADE,
    user_id      UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    channel      TEXT NOT NULL, -- push | tg
    -- queued → trying → sent | gone (приложение удалено, бот закрыт) | failed
    status       TEXT NOT NULL DEFAULT 'queued',
    sent_at      TIMESTAMPTZ,
    PRIMARY KEY (broadcast_id, user_id, channel)
);

-- Первая рассылка: всем водителям, в понедельник в 10:00 по Ташкенту.
INSERT INTO broadcasts (text_uz, text_ru, send_at)
SELECT '{города} va boshqa yo‘nalishlar. Yo‘lingizga mosini tanlang va egasiga qo‘ng‘iroq qiling.',
       '{города} и другие направления. Выберите груз по пути и позвоните хозяину.',
       TIMESTAMPTZ '2026-12-28 10:00:00+05'
WHERE NOT EXISTS (SELECT 1 FROM broadcasts) AND NOW() < TIMESTAMPTZ '2026-12-28 10:00:00+05';
