CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

CREATE TYPE user_role AS ENUM ('customer', 'driver', 'fleet_owner', 'admin', 'dispatcher');
CREATE TYPE user_type AS ENUM ('individual', 'legal');
CREATE TYPE user_status AS ENUM ('pending', 'active', 'blocked');

CREATE TABLE users (
    id           UUID        PRIMARY KEY DEFAULT uuid_generate_v4(),
    phone        VARCHAR(20) NOT NULL UNIQUE,
    full_name    VARCHAR(255) NOT NULL,
    company_name VARCHAR(255),
    role         user_role   NOT NULL,
    user_type    user_type   NOT NULL DEFAULT 'individual',
    region       VARCHAR(100) NOT NULL DEFAULT '',
    status       user_status NOT NULL DEFAULT 'pending',
    is_verified  BOOLEAN     NOT NULL DEFAULT FALSE,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_users_phone  ON users(phone);
CREATE INDEX idx_users_role   ON users(role);
CREATE INDEX idx_users_status ON users(status);
