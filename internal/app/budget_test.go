package app

import (
	"testing"
	"time"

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

func TestBudgetWeeksService(t *testing.T) {
	s := newSvc(t) // today: 2026-11-16 (Monday)
	if v, err := s.BudgetWeeks(time.Time{}, 8); err != nil || v.Set {
		t.Fatalf("no target: %+v %v", v, err)
	}
	if err := s.SetBudget(520000); err != nil { // R$ 1.200 a week
		t.Fatal(err)
	}
	for _, c := range []struct {
		date  string
		cents int64
	}{{"2026-11-02", 30000}, {"2026-11-12", 150000}, {"2026-11-16", 10000}} {
		if _, err := s.AddTx(TxIn{Kind: finance.Expense, Date: d(c.date), Amount: c.cents, Category: CategoryRef{Name: "Alimentação"}, Payment: finance.Pix}); err != nil {
			t.Fatal(err)
		}
	}
	v, err := s.BudgetWeeks(time.Time{}, 3)
	if err != nil || !v.Set || len(v.Weeks) != 3 {
		t.Fatalf("weeks: %+v %v", v, err)
	}
	if w := v.Week(); !w.Current || w.Spent != 10000 || !v.Next.IsZero() || !v.Prev.Equal(d("2026-11-09")) {
		t.Fatalf("this week: %+v %+v", w, v)
	}
	if w := v.Weeks[1]; w.Spent != 150000 || !w.Over || w.Quota != 120000 {
		t.Fatalf("last week: %+v", w)
	}
	// going back: a Thursday picks its whole week; the first week has no Prev
	v, err = s.BudgetWeeks(d("2026-11-05"), 1)
	if err != nil || v.Week().Spent != 30000 || !v.Week().Start.Equal(d("2026-11-02")) || !v.Prev.IsZero() || !v.Next.Equal(d("2026-11-09")) {
		t.Fatalf("first week: %+v %v", v, err)
	}
	if v, _ := s.BudgetWeeks(time.Time{}, 8); len(v.Weeks) != 3 { // nothing before 02/11
		t.Fatalf("weeks before the first purchase: %d", len(v.Weeks))
	}
	_, err = s.BudgetWeeks(d("2026-11-23"), 1)
	mustInvalid(t, err, "semana futura")
	_, err = s.BudgetWeeks(time.Time{}, 53)
	mustInvalid(t, err, "número de semanas")
}
