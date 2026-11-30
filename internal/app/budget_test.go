package app

import (
	"testing"

	"controle-gastos/internal/finance"
)

func TestBudgetService(t *testing.T) {
	s := newSvc(t) // today: 2026-11-16 (Monday)
	if b, err := s.Budget(0); err != nil || b.Set {
		t.Fatalf("no target: %+v %v", b, err)
	}
	mustInvalid(t, s.SetBudget(-1), "meta inválida")
	if err := s.SetBudget(700000); err != nil {
		t.Fatal(err)
	}
	add := func(date string, cents int64, cat string, pay finance.PaymentMethod) {
		t.Helper()
		if _, err := s.AddTx(TxIn{Kind: finance.Expense, Date: d(date), Amount: cents, Category: CategoryRef{Name: cat}, Payment: pay}); err != nil {
			t.Fatal(err)
		}
	}
	add("2026-11-03", 100000, "Alimentação", finance.Pix)
	add("2026-11-16", 20000, "Transporte", finance.Credit) // card: counts on the purchase date
	add("2026-11-10", 300000, "Moradia", finance.Pix)
	if _, err := s.SaveRecurrence(RecIn{Kind: finance.Expense, Description: "Aluguel", Category: CategoryRef{Name: "Moradia"}, Amount: 250000,
		Day: 5, Interval: 1, Start: finance.MonthOf(d("2026-11-01")), EndMode: "never", Active: true}); err != nil {
		t.Fatal(err)
	}
	b, err := s.Budget(0)
	if err != nil || !b.Set {
		t.Fatal(err)
	}
	// the rent recurrence (projected) stays out; the rest is day-to-day
	if b.Spent != 420000 || b.WeekSpent != 20000 || !b.WeekStart.Equal(d("2026-11-16")) || !b.WeekEnd.Equal(d("2026-11-22")) {
		t.Fatalf("budget: %+v", b)
	}
	if b.WeekQuota != 700000*12/52 || b.WeekRemaining != 700000*12/52-20000 {
		t.Fatalf("week quota: %+v", b)
	}
	past, _ := s.Budget(finance.MonthOf(d("2026-10-01")))
	if !past.Closed || past.Spent != 0 {
		t.Fatalf("october: %+v", past)
	}
}
