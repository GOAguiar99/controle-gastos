-- Crypto value per day, for the net-worth history (Investimentos → Analisar).
-- The cash and the assets are rebuilt from transactions, cash snapshots and
-- each asset's appreciation; the crypto has no past of its own, so every
-- Binance refresh records the day's value (the last one of the day wins).
CREATE TABLE crypto_history (
  ledger_id   bigint NOT NULL DEFAULT current_ledger() REFERENCES ledgers (id) ON DELETE CASCADE,
  date        date NOT NULL,
  value_cents bigint NOT NULL,
  basis_cents bigint NOT NULL, -- invested (Binance history + adjustment) that day
  PRIMARY KEY (ledger_id, date)
);
ALTER TABLE crypto_history ENABLE ROW LEVEL SECURITY;
ALTER TABLE crypto_history FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON crypto_history USING (ledger_id = current_ledger()) WITH CHECK (ledger_id = current_ledger());
