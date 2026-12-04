-- Near real-time crypto: the prices (public, no key, cheap) are read more often
-- than the balances (signed calls). priced_at is the last time the snapshot was
-- revalued with fresh prices; synced_at stays the last read of the balances.
ALTER TABLE binance_accounts ADD COLUMN priced_at timestamptz;
