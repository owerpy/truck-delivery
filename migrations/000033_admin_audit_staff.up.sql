-- Журнал действий сотрудников в панели: кто, что и когда сделал.
CREATE TABLE IF NOT EXISTS admin_audit_log (
    id        BIGSERIAL PRIMARY KEY,
    at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    actor_id  UUID,
    action    TEXT NOT NULL,
    target_id TEXT NOT NULL DEFAULT '',
    details   JSONB NOT NULL DEFAULT '{}'::jsonb
);
CREATE INDEX IF NOT EXISTS idx_admin_audit_log_at ON admin_audit_log (at DESC);

-- Команда панели: роль каждого сотрудника. Пока таблица пуста, действует
-- прежний порядок: любой вошедший администратор может всё.
CREATE TABLE IF NOT EXISTS admin_staff (
    user_id    UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    staff_role TEXT NOT NULL CHECK (staff_role IN ('owner', 'admin', 'operator', 'viewer')),
    added_by   UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
