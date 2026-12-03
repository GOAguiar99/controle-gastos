-- Investments: how much went into the crypto (cost basis) and the other
-- assets of the wallet (an apartment, a car...).

-- Crypto cost basis: the net reais that entered Binance (BRL deposits and
-- direct card/bank buys minus BRL withdrawals), read from Binance's history
-- at most every few hours (it is expensive in Binance's rate limit), plus a
-- manual adjustment for crypto that came from elsewhere.
ALTER TABLE binance_accounts
  ADD COLUMN invested_cents     bigint NOT NULL DEFAULT 0,
  ADD COLUMN invested_synced_at timestamptz,             -- last successful history read (NULL = never)
  ADD COLUMN invested_error     text NOT NULL DEFAULT '',
  ADD COLUMN adjust_cents       bigint NOT NULL DEFAULT 0; -- manual: + invested elsewhere, − moved out

-- Other assets, valued by hand on a date and appreciated by an annual rate.
CREATE TABLE assets (
  ledger_id        bigint NOT NULL DEFAULT current_ledger() REFERENCES ledgers (id) ON DELETE CASCADE,
  id               bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  name             text NOT NULL,
  value_cents      bigint NOT NULL CHECK (value_cents > 0),
  value_date       date NOT NULL,
  appreciation_pct double precision NOT NULL DEFAULT 0 CHECK (appreciation_pct >= -50 AND appreciation_pct <= 100), -- % ao ano
  UNIQUE (ledger_id, name),
  UNIQUE (ledger_id, id)
);
ALTER TABLE assets ENABLE ROW LEVEL SECURITY;
ALTER TABLE assets FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON assets USING (ledger_id = current_ledger()) WITH CHECK (ledger_id = current_ledger());
