-- Run once when PostgreSQL container starts
-- Creates extensions needed by the app

CREATE EXTENSION IF NOT EXISTS "uuid-ossp";
CREATE EXTENSION IF NOT EXISTS "pg_trgm";  -- for text search

-- Timezone
SET timezone = 'Asia/Tashkent';
