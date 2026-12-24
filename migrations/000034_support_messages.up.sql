-- Переписка в обращении: раньше хранился один ответ поддержки, и следующий его затирал.
CREATE TABLE IF NOT EXISTS support_messages (
    id         UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    ticket_id  UUID NOT NULL REFERENCES support_tickets(id) ON DELETE CASCADE,
    from_admin BOOLEAN NOT NULL,
    body       TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_support_messages_ticket ON support_messages (ticket_id, created_at);

-- Уже данные ответы переносим в переписку, чтобы они не пропали с экрана.
INSERT INTO support_messages (ticket_id, from_admin, body, created_at)
SELECT t.id, TRUE, t.admin_reply, t.updated_at
FROM support_tickets t
WHERE COALESCE(t.admin_reply, '') <> ''
  AND NOT EXISTS (SELECT 1 FROM support_messages m WHERE m.ticket_id = t.id);
