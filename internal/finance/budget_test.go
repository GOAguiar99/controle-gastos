package finance

import (
	"testing"
	"time"
)

func spend(date string, cents int64) Entry {
	d, _ := time.Parse("2006-01-02", date)
	return Entry{Kind: Expense, Date: d, Amount: cents, Category: "Alimentação"}
}

func day(s string) time.Time { d, _ := time.Parse("2006-01-02", s); return d }

func TestComputeBudget(t *testing.T) {
	const target = 700000 // R$ 7.000
	// November 2026: Sunday the 1st, 30 days
	cases := []struct {
		name               string
		today              string
		entries            []Entry
		ws, we             string
		limit, spent, left int64
		projected          int64
	}{
		{name: "partial first week (Sunday 1st)", today: "2026-11-01",
			ws: "2026-11-01", we: "2026-11-01", limit: target * 1 / 30, left: target},
		{name: "full week, nothing spent", today: "2026-11-04",
			ws: "2026-11-02", we: "2026-11-08", limit: target * 7 / 29, left: target},
		{name: "leftover carries forward",
			today:   "2026-11-10",
			entries: []Entry{spend("2026-11-03", 100000)}, // R$ 1.000 in week 2
			ws:      "2026-11-09", we: "2026-11-15",
			limit: (target - 100000) * 7 / 22, spent: 100000, left: target - 100000,
			projected: 100000 * 30 / 10},
		{name: "this week's spending counts against this week",
			today:   "2026-11-11",
			entries: []Entry{spend("2026-11-09", 50000), spend("2026-11-11", 25000), spend("2026-11-12", 99999) /* future */},
			ws:      "2026-11-09", we: "2026-11-15",
			limit: target * 7 / 22, spent: 75000, left: target - 75000, projected: 75000 * 30 / 11},
		{name: "last week clipped to the month", today: "2026-11-30",
			entries: []Entry{spend("2026-11-05", 800000)}, // over the target
			ws:      "2026-11-30", we: "2026-11-30",
			limit: 0, spent: 800000, left: target - 800000, projected: 800000},
	}
	if b := ComputeBudget(nil, target, day("2026-11-30"), 0); b.Closed {
		t.Error("the last day of the current month is not closed: the week still shows")
	}
	for _, c := range cases {
		b := ComputeBudget(c.entries, target, day(c.today), 0)
		if !b.WeekStart.Equal(day(c.ws)) || !b.WeekEnd.Equal(day(c.we)) {
			t.Errorf("%s: week %s–%s", c.name, b.WeekStart.Format("02/01"), b.WeekEnd.Format("02/01"))
		}
		if b.WeekLimit != c.limit || b.Spent != c.spent || b.Remaining != c.left || b.Projected != c.projected {
			t.Errorf("%s: %+v", c.name, b)
		}
		if b.WeekRemaining != b.WeekLimit-b.WeekSpent {
			t.Errorf("%s: week remaining", c.name)
		}
	}
	// ~R$ 1.633 a week over a 30-day month with nothing spent
	if b := ComputeBudget(nil, target, day("2026-11-02"), 0); b.WeekLimit != 168965 {
		t.Errorf("first full week: %d", b.WeekLimit)
	}
}

func TestBudgetOnlyDayToDay(t *testing.T) {
	es := []Entry{
		spend("2026-11-03", 10000),
		{Kind: Expense, Date: day("2026-11-03"), Amount: 200000, Fixed: true},                         // rent
		{Kind: Expense, Date: day("2026-11-03"), Amount: 50000, RecurrenceID: 1},                      // recurrence
		{Kind: Expense, Date: day("2026-11-03"), Amount: 30000, DebtID: 2},                            // debt payment
		{Kind: Expense, Date: day("2026-11-03"), Amount: 90000, Category: "Reforma"},                  // renovation
		{Kind: Income, Date: day("2026-11-03"), Amount: 900000},                                       // income
		{Kind: Expense, Date: day("2026-11-03"), Amount: 5000, Projected: true},                       // not real
		{Kind: Expense, Date: day("2026-10-31"), Amount: 7000, Statement: MonthOf(day("2026-11-01"))}, // October purchase on November's fatura
	}
	if b := ComputeBudget(es, 700000, day("2026-11-05"), 0); b.Spent != 10000 {
		t.Fatalf("only day-to-day, by purchase date: %d", b.Spent)
	}
}

func TestBudgetProjection(t *testing.T) {
	// early in the month the usual spending fills the rest
	b := ComputeBudget([]Entry{spend("2026-11-01", 30000)}, 700000, day("2026-11-02"), 600000)
	if b.Projected != 30000+600000*28/30 {
		t.Fatalf("early projection: %d", b.Projected)
	}
	b = ComputeBudget([]Entry{spend("2026-11-01", 300000)}, 700000, day("2026-11-10"), 600000)
	if b.Projected != 900000 || !b.Over {
		t.Fatalf("pace projection: %+v", b)
	}
	p := PastBudget([]Entry{spend("2026-10-05", 100000)}, 700000, MonthOf(day("2026-10-01")))
	if !p.Closed || p.Projected != 100000 || p.Spent != 100000 || !p.WeekStart.IsZero() {
		t.Fatalf("past month: %+v", p)
	}
}
