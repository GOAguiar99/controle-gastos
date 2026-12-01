-- Each card has its own credit limit (what the bank grants, e.g. R$ 31.000),
-- used by every statement not paid yet. It replaces the old ledger-wide
-- "limite mensal do cartão" and "sobra mínima" settings, which were really a
-- spending target: that job is the budget's (budget_monthly_cents).
ALTER TABLE cards ADD COLUMN limit_cents bigint NOT NULL DEFAULT 0 CHECK (limit_cents >= 0);
