package mcpserver

import (
	"context"
	"strings"
	"testing"
	"time"

	"controle-gastos/internal/app"
	"controle-gastos/internal/finance"
)

type fakeOF struct{}

func (fakeOF) ClientUserID(int64) string                                    { return "cg-test" }
func (fakeOF) Verify(context.Context) error                                 { return nil }
func (fakeOF) ConnectToken(context.Context, string, string) (string, error) { return "tok", nil }
func (fakeOF) Item(_ context.Context, id string) (app.OFItem, error) {
	it := app.OFItem{ID: id, Status: "UPDATED", ClientUserID: "cg-test"}
	it.Connector.Name = "Inter"
	return it, nil
}
func (fakeOF) Accounts(context.Context, string) ([]app.OFAccount, error) {
	return []app.OFAccount{{ID: "acc", Type: "BANK", Name: "Conta Inter", Balance: 250}}, nil
}
func (fakeOF) Investments(context.Context, string) ([]app.OFInvestment, error) {
	return []app.OFInvestment{{ID: "inv", Name: "CDB Inter", Type: "FIXED_INCOME", Subtype: "CDB", Balance: 10000}}, nil
}
func (fakeOF) Transactions(context.Context, string, time.Time) ([]app.OFTransaction, error) {
	return []app.OFTransaction{
		{ID: "1", Date: "2026-11-10T12:00:00Z", Type: "DEBIT", Amount: -25, Description: "Padaria", Status: "POSTED"},
		{ID: "2", Date: "2026-11-11T12:00:00Z", Type: "DEBIT", Amount: -900, Description: "Pagamento fatura cartão", Status: "POSTED"},
	}, nil
}
func (fakeOF) DeleteItem(context.Context, string) error { return nil }

func TestOpenFinanceTools(t *testing.T) {
	cs, svc := connect(t)
	var list ofItemsOut
	call(t, cs, "list_open_finance", nil, &list, false)
	if list.Enabled || len(list.Items) != 0 {
		t.Fatalf("off: %+v", list)
	}
	if msg := call(t, cs, "sync_open_finance", nil, nil, true); !strings.Contains(msg, "não está liberado") {
		t.Fatalf("off sync: %s", msg)
	}

	svc.SetOpenFinance(fakeOF{})
	it, err := svc.LinkOpenFinance("item-0000001", time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	var ok okOut
	call(t, cs, "set_open_finance_bank", map[string]any{"id": it.ID, "enabled": true}, &ok, false)
	var res ofSyncOut
	var p ofPreviewOut
	call(t, cs, "preview_open_finance", map[string]any{"id": it.ID}, &p, false)
	if p.New != 1 || p.Skipped != 1 || len(p.Rows) != 2 || p.Bank != "Inter" || p.Rows[0].ID == "" || p.Rows[0].Account != "conta" {
		t.Fatalf("preview: %+v", p)
	}
	var imp ofSyncItemOut
	call(t, cs, "import_open_finance", map[string]any{"id": it.ID, "exclude": []string{"pluggy:none"}}, &imp, false)
	if imp.Imported != 1 || imp.Skipped != 1 {
		t.Fatalf("import: %+v", imp)
	}
	call(t, cs, "sync_open_finance", nil, &res, false)
	if res.Imported != 0 {
		t.Fatalf("again: %+v", res)
	}
	call(t, cs, "list_open_finance", nil, &list, false)
	if !list.Enabled || len(list.Items) != 1 || list.Items[0].SyncedAt == "" || list.Items[0].ImportFrom != "2026-11-01" || !list.Items[0].BankAccount {
		t.Fatalf("list: %+v", list)
	}

	// a cash account follows the balances read by the sync
	var acc idOut
	call(t, cs, "save_cash_account", map[string]any{"name": "Inter", "cdi_pct": 100}, &acc, false)
	var cash cashAccountsOut
	call(t, cs, "list_cash_accounts", nil, &cash, false)
	if len(cash.OFBalances) != 2 || cash.OFBalances[1].ID != "inv" || cash.OFBalances[1].Kind != "investment" || cash.OFBalances[1].Balance.Cents != 1_000_000 || cash.OFBalances[1].Bank != "Inter" {
		t.Fatalf("balances: %+v", cash.OFBalances)
	}
	var m msgOut
	call(t, cs, "link_cash_account_open_finance", map[string]any{"id": acc.ID, "sources": []string{"acc", "inv"}}, &m, false)
	cash = cashAccountsOut{}
	call(t, cs, "list_cash_accounts", nil, &cash, false)
	if a := cash.Accounts[0]; a.Balance.Cents != 1_025_000 || len(a.OFSources) != 2 || a.BalanceDate != "2026-11-16" {
		t.Fatalf("linked: %+v", a)
	}
	call(t, cs, "link_cash_account_open_finance", map[string]any{"id": acc.ID, "sources": []string{"nope"}}, nil, true)
}

func TestBudgetTools(t *testing.T) {
	cs, _ := connect(t)
	var b budgetOut
	call(t, cs, "get_budget", nil, &b, false)
	if b.Set {
		t.Fatalf("no target yet: %+v", b)
	}
	call(t, cs, "set_budget", map[string]any{"monthly_amount": 7000}, &b, false)
	if !b.Set || b.Target.Cents != 700000 || b.WeekStart != "2026-11-16" || b.WeekEnd != "2026-11-22" || b.WeekLimit.Cents != 700000*12/52 || b.WeekOver || len(b.Daily) < 16 || len(b.Daily) > 22 {
		t.Fatalf("budget: %+v", b)
	}
	call(t, cs, "set_budget", map[string]any{"monthly_amount": -1}, nil, true)

	// week by week, going back
	cs, svc := connect(t)
	if _, err := svc.AddTx(app.TxIn{Kind: finance.Expense, Date: time.Date(2026, 11, 11, 0, 0, 0, 0, time.UTC), Amount: 200000,
		Category: app.CategoryRef{Name: "Alimentação"}, Payment: finance.Pix}); err != nil {
		t.Fatal(err)
	}
	var w budgetWeeksOut
	call(t, cs, "get_budget_weeks", nil, &w, false)
	if w.Set || len(w.Weeks) != 0 {
		t.Fatalf("no target yet: %+v", w)
	}
	call(t, cs, "set_budget", map[string]any{"monthly_amount": 5200}, nil, false)
	call(t, cs, "get_budget_weeks", map[string]any{"weeks": 3}, &w, false)
	if len(w.Weeks) != 2 /* nothing before 09/11 */ || !w.Weeks[0].Current || w.Weeks[0].WeekStart != "2026-11-16" || len(w.Weeks[0].Daily) != 1 {
		t.Fatalf("weeks: %+v", w)
	}
	if p := w.Weeks[1]; p.WeekStart != "2026-11-09" || p.Spent.Cents != 200000 || !p.Over || p.Remaining.Cents != 120000-200000 || len(p.Daily) != 7 || p.Daily[2] != 2000 {
		t.Fatalf("last week: %+v", p)
	}
	call(t, cs, "get_budget_weeks", map[string]any{"week": "2026-11-30"}, nil, true)
	call(t, cs, "get_budget_weeks", map[string]any{"weeks": 60}, nil, true)

	// month by month
	if _, err := svc.AddTx(app.TxIn{Kind: finance.Expense, Date: time.Date(2026, 9, 11, 0, 0, 0, 0, time.UTC), Amount: 600000,
		Category: app.CategoryRef{Name: "Alimentação"}, Payment: finance.Pix}); err != nil {
		t.Fatal(err)
	}
	var m budgetMonthsOut
	call(t, cs, "get_budget_months", nil, &m, false)
	if len(m.Months) != 3 /* nothing before September */ || !m.Months[0].Current || m.Months[0].Month != "2026-11" || m.Months[0].Spent.Cents != 200000 || m.Months[0].Over {
		t.Fatalf("months: %+v", m)
	}
	if p := m.Months[2]; p.Month != "2026-09" || p.Current || !p.Over || p.Target.Cents != 520000 || p.Remaining.Cents != -80000 {
		t.Fatalf("september: %+v", p)
	}
	call(t, cs, "get_budget_months", map[string]any{"month": "2026-12"}, nil, true)
	call(t, cs, "get_budget_months", map[string]any{"months": 60}, nil, true)
}
