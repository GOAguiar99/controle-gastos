-- The exact moment of a purchase, when the bank tells it (Open Finance). Two
-- equal purchases at the same place minutes apart are two purchases; the same
-- moment is the same one.
ALTER TABLE transactions ADD COLUMN occurred_at timestamptz;
