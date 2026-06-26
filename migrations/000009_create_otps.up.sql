CREATE TYPE otp_channel AS ENUM ('sms', 'telegram');

CREATE TABLE otps (
    id         UUID        PRIMARY KEY DEFAULT uuid_generate_v4(),
    phone      VARCHAR(20) NOT NULL,
    code       VARCHAR(10) NOT NULL,
    channel    otp_channel NOT NULL DEFAULT 'sms',
    is_used    BOOLEAN     NOT NULL DEFAULT FALSE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_otps_phone ON otps(phone, created_at DESC);
-- Автоудаление устаревших OTP через pg cron или migration воркер
