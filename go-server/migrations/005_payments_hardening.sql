CREATE TABLE IF NOT EXISTS mpesa_withdrawals (
  id                    SERIAL PRIMARY KEY,
  user_id               INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  conversation_id       TEXT,
  originator_conversation_id TEXT,
  phone                 TEXT NOT NULL,
  amount                NUMERIC(14, 2) NOT NULL CHECK (amount > 0),
  status                TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'completed', 'failed', 'cancelled')),
  mpesa_receipt         TEXT,
  result_code           INTEGER,
  result_desc           TEXT,
  created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at            TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_mpesa_withdrawals_user ON mpesa_withdrawals(user_id, created_at DESC);

ALTER TABLE mpesa_deposits ADD COLUMN IF NOT EXISTS processed_at TIMESTAMPTZ;
