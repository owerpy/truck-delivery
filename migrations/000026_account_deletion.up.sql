-- Удаление аккаунта по требованию пользователя (Google Play: приложения
-- с регистрацией обязаны давать такую возможность).
--
-- Строку users не удаляем физически: на неё ссылаются orders.customer_id и
-- ratings.customer_id без ON DELETE, и удаление оборвало бы историю заказов
-- у второй стороны сделки. Вместо этого стираем персональные данные, а строку
-- помечаем удалённой — вход по ней становится невозможен.

ALTER TABLE users ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;

-- Частичный индекс: живых пользователей ищем часто, удалённых почти никогда.
CREATE INDEX IF NOT EXISTS idx_users_active
    ON users (phone, role) WHERE deleted_at IS NULL;

-- Заявки на удаление с сайта — от людей, у которых приложение уже удалено.
-- Google требует, чтобы удаление можно было запросить, не устанавливая его.
CREATE TABLE IF NOT EXISTS account_deletion_requests (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    phone        VARCHAR(20) NOT NULL,
    note         TEXT NOT NULL DEFAULT '',
    status       TEXT NOT NULL DEFAULT 'new',  -- new | done | rejected
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    processed_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_deletion_requests_new
    ON account_deletion_requests (created_at DESC) WHERE status = 'new';
