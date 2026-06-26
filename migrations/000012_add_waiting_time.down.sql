ALTER TABLE orders
  DROP COLUMN IF EXISTS waiting_started_at,
  DROP COLUMN IF EXISTS waiting_minutes,
  DROP COLUMN IF EXISTS waiting_surcharge_uzs;
