CREATE TABLE IF NOT EXISTS mpesa_deposits (
  id                    SERIAL PRIMARY KEY,
  user_id               INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  checkout_request_id   TEXT NOT NULL UNIQUE,
  merchant_request_id   TEXT,
  phone                 TEXT NOT NULL,
  amount                NUMERIC(14, 2) NOT NULL CHECK (amount > 0),
  status                TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'completed', 'failed', 'cancelled')),
  mpesa_receipt         TEXT,
  result_code           INTEGER,
  result_desc           TEXT,
  created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at            TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_mpesa_deposits_user ON mpesa_deposits(user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_mpesa_deposits_checkout ON mpesa_deposits(checkout_request_id);
