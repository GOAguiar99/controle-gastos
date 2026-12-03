-- Each category says whether it counts as day-to-day spending (the budget and
-- the spending forecast). Everything counts by default; "Reforma" kept out of
-- both before this setting existed, so it starts off.
ALTER TABLE categories ADD COLUMN in_budget boolean NOT NULL DEFAULT true;

ALTER TABLE categories NO FORCE ROW LEVEL SECURITY;
UPDATE categories SET in_budget = false WHERE kind = 'expense' AND lower(btrim(name)) = 'reforma';
ALTER TABLE categories FORCE ROW LEVEL SECURITY;
