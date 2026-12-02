-- Migration 002: relax username uniqueness, enforce phone uniqueness
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_username_key;

UPDATE users SET phone = NULL WHERE phone = '';

DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM pg_constraint WHERE conname = 'users_phone_key'
  ) THEN
    ALTER TABLE users ADD CONSTRAINT users_phone_key UNIQUE (phone);
  END IF;
END $$;
