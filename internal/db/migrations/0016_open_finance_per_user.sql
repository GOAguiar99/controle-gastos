-- Open Finance per person: an admin turns the module on for each user, and
-- each wallet uses its own Pluggy account (Meu Pluggy) — client id and a
-- secret sealed with the server's APP_DATA_KEY (AES-256-GCM). The instance's
-- own PLUGGY_* credentials are no longer used.
ALTER TABLE users ADD COLUMN open_finance boolean NOT NULL DEFAULT false;

CREATE TABLE open_finance_credentials (
  ledger_id   bigint PRIMARY KEY DEFAULT current_ledger() REFERENCES ledgers (id) ON DELETE CASCADE,
  client_id   text NOT NULL,
  secret_enc  bytea NOT NULL,          -- nonce || AES-GCM(secret)
  created_by  bigint REFERENCES users (id) ON DELETE SET NULL,
  updated_at  timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE open_finance_credentials ENABLE ROW LEVEL SECURITY;
ALTER TABLE open_finance_credentials FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON open_finance_credentials USING (ledger_id = current_ledger()) WITH CHECK (ledger_id = current_ledger());
