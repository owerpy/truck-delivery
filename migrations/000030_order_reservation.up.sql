-- Бронь с подтверждением: водитель берёт заявку (можно со своей ценой), заказчик
-- подтверждает или выбирает другого. Статус остаётся driver_picked — старые
-- версии приложения видят «Водитель назначен» и не ломаются; а пока
-- confirm_state = 'pending', этапы рейса сервер не пускает.
ALTER TABLE orders
    ADD COLUMN IF NOT EXISTS confirm_state  VARCHAR(16) NOT NULL DEFAULT 'confirmed',
    ADD COLUMN IF NOT EXISTS offered_price  NUMERIC(15,2),
    ADD COLUMN IF NOT EXISTS reserved_until TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS idx_orders_pending_reserve ON orders (reserved_until) WHERE confirm_state = 'pending';

-- Кого заказчик уже отклонил по этой заявке — повторно взять её они не могут.
CREATE TABLE IF NOT EXISTS order_declined_drivers (
    order_id   UUID NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    driver_id  UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (order_id, driver_id)
);
