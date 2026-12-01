CREATE TABLE IF NOT EXISTS users (
  id            SERIAL PRIMARY KEY,
  email         TEXT NOT NULL UNIQUE,
  username      TEXT NOT NULL UNIQUE,
  phone         TEXT,
  password_hash TEXT NOT NULL,
  balance       NUMERIC(14, 2) NOT NULL DEFAULT 0 CHECK (balance >= 0),
  is_admin      BOOLEAN NOT NULL DEFAULT FALSE,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  last_login_at TIMESTAMPTZ,
  session_invalid_before TIMESTAMPTZ NOT NULL DEFAULT '1970-01-01T00:00:00Z'
);

ALTER TABLE users ADD COLUMN IF NOT EXISTS session_invalid_before TIMESTAMPTZ NOT NULL DEFAULT '1970-01-01T00:00:00Z';

CREATE TABLE IF NOT EXISTS transactions (
  id            SERIAL PRIMARY KEY,
  user_id       INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  type          TEXT NOT NULL CHECK (type IN ('deposit', 'withdrawal', 'bet', 'win', 'bonus', 'refund')),
  amount        NUMERIC(14, 2) NOT NULL,
  balance_after NUMERIC(14, 2) NOT NULL,
  status        TEXT NOT NULL DEFAULT 'completed' CHECK (status IN ('pending', 'completed', 'failed')),
  reference     TEXT NOT NULL UNIQUE,
  description   TEXT,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_transactions_user_created ON transactions(user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS game_rounds (
  id               TEXT PRIMARY KEY,
  crash_multiplier NUMERIC(8, 2) NOT NULL,
  started_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  ended_at         TIMESTAMPTZ,
  total_bets       NUMERIC(14, 2) NOT NULL DEFAULT 0,
  total_winnings   NUMERIC(14, 2) NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS bets (
  id                 SERIAL PRIMARY KEY,
  user_id            INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  round_id           TEXT NOT NULL REFERENCES game_rounds(id) ON DELETE CASCADE,
  amount             NUMERIC(14, 2) NOT NULL,
  auto_cashout       NUMERIC(8, 2),
  cashout_multiplier NUMERIC(8, 2),
  status             TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'won', 'lost', 'cashed_out', 'refunded')),
  placed_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  settled_at         TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_bets_user_placed ON bets(user_id, placed_at DESC);
CREATE INDEX IF NOT EXISTS idx_bets_round ON bets(round_id);

CREATE TABLE IF NOT EXISTS sessions_blacklist (
  token_hash TEXT PRIMARY KEY,
  expires_at TIMESTAMPTZ NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
