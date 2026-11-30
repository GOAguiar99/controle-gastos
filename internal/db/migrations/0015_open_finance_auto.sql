-- Open Finance imports on its own from the moment a bank is connected: there
-- is no first-import approval any more.
ALTER TABLE open_finance_items DROP COLUMN confirmed_at;
