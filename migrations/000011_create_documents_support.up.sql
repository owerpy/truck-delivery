-- Документы водителя
CREATE TABLE IF NOT EXISTS  driver_documents (
    id          UUID PRIMARY KEY,
    driver_id   UUID NOT NULL REFERENCES driver_profiles(id) ON DELETE CASCADE,
    doc_type    VARCHAR(32)  NOT NULL,           -- license | tech_passport | insurance | other
    doc_number  VARCHAR(64)  NOT NULL DEFAULT '',
    expiry_date DATE,
    file_url    TEXT,
    status      VARCHAR(16)  NOT NULL DEFAULT 'pending', -- pending | verified | rejected
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_driver_documents_driver ON driver_documents(driver_id);

-- Обращения в поддержку
CREATE TABLE IF NOT EXISTS  support_tickets (
    id          UUID PRIMARY KEY,
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    subject     VARCHAR(160) NOT NULL,
    message     TEXT NOT NULL,
    status      VARCHAR(16)  NOT NULL DEFAULT 'open', -- open | in_progress | closed
    admin_reply TEXT,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_support_tickets_user ON support_tickets(user_id);
