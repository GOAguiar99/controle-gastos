-- Open Finance (Pluggy): bank connections ("items") of a ledger, synced into
-- transactions. An item is created in the Pluggy Connect widget and belongs
-- to exactly one ledger.
CREATE TABLE open_finance_items (
  ledger_id    bigint NOT NULL DEFAULT current_ledger() REFERENCES ledgers (id) ON DELETE CASCADE,
  id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  item_id      text NOT NULL UNIQUE,          -- Pluggy item id
  connector    text NOT NULL DEFAULT '',      -- bank name, for display
  status       text NOT NULL DEFAULT '',      -- Pluggy item status (UPDATED, LOGIN_ERROR...)
  import_from  date,                          -- transactions before this date are never imported (NULL = all history)
  confirmed_at timestamptz,                   -- first import reviewed and approved; until then nothing is imported
  bank_enabled boolean NOT NULL DEFAULT false, -- also import the bank accounts (pix, débito, boletos); default: cards only
  created_at   timestamptz NOT NULL DEFAULT now(),
  synced_at    timestamptz,
  sync_error   text NOT NULL DEFAULT '',
  retry_from   date,                          -- oldest transaction left out by a conflict: the next sync looks back to it
  UNIQUE (ledger_id, id)
);
ALTER TABLE open_finance_items ENABLE ROW LEVEL SECURITY;
ALTER TABLE open_finance_items FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON open_finance_items USING (ledger_id = current_ledger()) WITH CHECK (ledger_id = current_ledger());

-- Every Pluggy transaction already handled (imported or deliberately
-- skipped), so a later sync neither repeats it nor brings back one the user
-- deleted.
CREATE TABLE open_finance_seen (
  ledger_id   bigint NOT NULL DEFAULT current_ledger() REFERENCES ledgers (id) ON DELETE CASCADE,
  external_id text NOT NULL,
  seen_at     timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (ledger_id, external_id)
);
ALTER TABLE open_finance_seen ENABLE ROW LEVEL SECURITY;
ALTER TABLE open_finance_seen FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON open_finance_seen USING (ledger_id = current_ledger()) WITH CHECK (ledger_id = current_ledger());

-- Which ledgers have connections, for the daily background sync (which runs
-- without a ledger and so cannot read the RLS tables above). Ledger ids only.
CREATE TABLE open_finance_ledgers (
  ledger_id bigint PRIMARY KEY REFERENCES ledgers (id) ON DELETE CASCADE
);

CREATE UNIQUE INDEX transactions_external_id ON transactions (ledger_id, external_id) WHERE external_id IS NOT NULL;
