-- The day a fatura was actually paid, when it was not on the due date (paid
-- early): its purchases leave the cash that day instead. A statement row may
-- now hold only this, without a declared total.
ALTER TABLE card_statements ALTER COLUMN total_cents DROP NOT NULL;
ALTER TABLE card_statements ADD COLUMN paid_on date;
ALTER TABLE card_statements ADD CHECK (total_cents IS NOT NULL OR paid_on IS NOT NULL);
