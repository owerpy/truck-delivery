-- Нажатия "Позвонить": кто, кому, по какой заявке или объявлению и когда.
-- Сам разговор телефон не показывает: ответили ли и сколько говорили, здесь нет.
-- Направление и груз копируем: объявления доски через время удаляются.
CREATE TABLE IF NOT EXISTS call_taps (
    id             BIGSERIAL PRIMARY KEY,
    caller_id      UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    target_user_id UUID REFERENCES users(id) ON DELETE SET NULL,
    target_phone   TEXT NOT NULL,
    order_id       UUID REFERENCES orders(id) ON DELETE CASCADE,
    ad_id          UUID REFERENCES board_ads(id) ON DELETE SET NULL,
    from_region    TEXT NOT NULL DEFAULT '',
    to_region      TEXT NOT NULL DEFAULT '',
    cargo          TEXT NOT NULL DEFAULT '',
    source_channel TEXT NOT NULL DEFAULT '',
    source_link    TEXT NOT NULL DEFAULT '',
    client         TEXT NOT NULL DEFAULT '',   -- app | tma
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_call_taps_created ON call_taps (created_at DESC);
CREATE INDEX IF NOT EXISTS idx_call_taps_caller ON call_taps (caller_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_call_taps_target ON call_taps (target_user_id, created_at DESC) WHERE target_user_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_call_taps_order ON call_taps (order_id) WHERE order_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_call_taps_ad ON call_taps (ad_id) WHERE ad_id IS NOT NULL;
