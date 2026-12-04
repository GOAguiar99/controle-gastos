-- The app transaction a bank transaction was judged a duplicate of. A later
-- sync must not judge a second bank transaction a duplicate of the same one
-- (a R$ 28 parking twice a week would lose one).
ALTER TABLE open_finance_seen ADD COLUMN entry_id bigint;
