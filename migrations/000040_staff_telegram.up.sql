-- Вход в панель из Telegram: кому из аккаунтов бот открывает админку и от чьего имени.
-- Привязка к id аккаунта: ник можно сменить, и его займёт другой человек.
CREATE TABLE IF NOT EXISTS staff_telegram (
    telegram_id   BIGINT PRIMARY KEY,
    user_id       UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    -- отпечаток пароля, с которым вошли последний раз; пароль сменили – спросим снова
    pass_mark     TEXT        NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_login_at TIMESTAMPTZ
);

-- Оба аккаунта владельца панели входят как он сам.
INSERT INTO staff_telegram (telegram_id, user_id)
SELECT c.telegram_id, o.user_id
FROM telegram_contacts c
CROSS JOIN (
    SELECT s.user_id
    FROM admin_staff s
    JOIN users u ON u.id = s.user_id AND u.role = 'admin' AND u.deleted_at IS NULL
    JOIN telegram_contacts t ON t.phone = u.phone AND lower(t.username) = 'owerpy'
    WHERE s.staff_role = 'owner'
    LIMIT 1
) o
WHERE lower(c.username) IN ('owerpy', 'oweerpy')
ON CONFLICT DO NOTHING;
