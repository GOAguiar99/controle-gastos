-- Open Finance balances: each sync keeps the balances of the connection's
-- bank accounts and investments (CDB, caixinhas, funds...), and a cash
-- account linked to some of them takes their sum as its balance by itself.

ALTER TABLE open_finance_items
  ADD COLUMN balances    jsonb NOT NULL DEFAULT '[]', -- [{id, kind, name, subtype, balance_cents}]
  ADD COLUMN balances_at timestamptz;                  -- last successful balance read (NULL = never)

-- Pluggy ids (accounts or investments) whose balances make this account's.
ALTER TABLE cash_accounts ADD COLUMN of_sources text[] NOT NULL DEFAULT '{}';
