-- Binance (read-only): each wallet may save one Binance API key to see its
-- crypto balances. The key must be read-only (checked against Binance's own
-- apiRestrictions on save and on every refresh); the secret is sealed with
-- APP_DATA_KEY like the Pluggy one. The last balances fetched are kept as a
-- snapshot so the screen and the assistant don't call Binance on every read.
CREATE TABLE binance_accounts (
  ledger_id    bigint PRIMARY KEY DEFAULT current_ledger() REFERENCES ledgers (id) ON DELETE CASCADE,
  api_key      text NOT NULL,
  secret_enc   bytea NOT NULL,                -- nonce || AES-GCM(secret)
  created_by   bigint REFERENCES users (id) ON DELETE SET NULL,
  updated_at   timestamptz NOT NULL DEFAULT now(),
  holdings     jsonb NOT NULL DEFAULT '[]',   -- last snapshot: [{asset, wallet, amount, price_brl, value_cents}]
  total_cents  bigint NOT NULL DEFAULT 0,     -- sum of holdings in BRL cents
  synced_at    timestamptz,                   -- last successful refresh
  sync_error   text NOT NULL DEFAULT ''       -- last refresh error ('' = ok)
);
ALTER TABLE binance_accounts ENABLE ROW LEVEL SECURITY;
ALTER TABLE binance_accounts FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON binance_accounts USING (ledger_id = current_ledger()) WITH CHECK (ledger_id = current_ledger());
