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

func TestBudgetWeekQuota(t *testing.T) {
	const target = 800000 // R$ 8.000
	if q := WeekQuota(target); q != 184615 {
		t.Fatalf("quota: %d", q)
	}
	// Monday 30/11: the whole week 30/11–06/12, even across the month end
	b := ComputeBudget([]Entry{spend("2026-11-29", 50000) /* last week */, spend("2026-11-30", 20000)}, target, day("2026-11-30"), 0)
	if !b.WeekStart.Equal(day("2026-11-30")) || !b.WeekEnd.Equal(day("2026-12-06")) {
		t.Fatalf("week %v–%v", b.WeekStart, b.WeekEnd)
	}
	if b.WeekQuota != 184615 || b.WeekSpent != 20000 || b.WeekRemaining != 164615 || b.WeekOver {
		t.Fatalf("week: %+v", b)
	}
	// a week spanning two months counts purchases on both sides
	b = ComputeBudget([]Entry{spend("2026-11-30", 20000), spend("2026-12-02", 30000)}, target, day("2026-12-03"), 0)
	if b.WeekSpent != 50000 || b.Spent != 30000 || b.Month.String() != "2026-12" {
		t.Fatalf("week across months: %+v", b)
	}
}

func TestBudgetQuotaNotZeroedByMonth(t *testing.T) {
	// the month is far over the target; the new week still has its full quota
	es := []Entry{spend("2026-11-10", 1296697)}
	b := ComputeBudget(es, 800000, day("2026-11-30"), 0)
	if b.Remaining != 800000-1296697 || b.WeekQuota != 184615 || b.WeekRemaining != 184615 {
		t.Fatalf("over month, fresh week: %+v", b)
	}
	// and a week over its quota says so
	b = ComputeBudget([]Entry{spend("2026-11-24", 200000)}, 800000, day("2026-11-26"), 0)
	if !b.WeekOver || b.WeekRemaining != 184615-200000 {
		t.Fatalf("week over: %+v", b)
	}
}

func TestBudgetInstallments(t *testing.T) {
	es := []Entry{
		{Kind: Expense, Date: day("2026-11-05"), Amount: 10000, InstallmentN: 1, InstallmentOf: 10, Category: "Compras"}, // R$ 1.000 in 10x, bought now
		{Kind: Expense, Date: day("2026-11-07"), Amount: 15000, InstallmentN: 3, InstallmentOf: 10, Category: "Compras"}, // parcel of an older purchase
		{Kind: Expense, Date: day("2026-11-08"), Amount: 5000, InstallmentN: 2, InstallmentOf: 5, Category: "Compras"},   // later parcel
	}
	if b := ComputeBudget(es, 800000, day("2026-11-10"), 0); b.Spent != 100000 {
		t.Fatalf("whole purchase on its date, old parcels out: %d", b.Spent)
	}
}

func TestBudgetOnlyDayToDay(t *testing.T) {
	es := []Entry{
		spend("2026-11-03", 10000),
		{Kind: Expense, Date: day("2026-11-03"), Amount: 200000, Fixed: true},
		{Kind: Expense, Date: day("2026-11-03"), Amount: 50000, RecurrenceID: 1},
		{Kind: Expense, Date: day("2026-11-03"), Amount: 30000, DebtID: 2},
		{Kind: Expense, Date: day("2026-11-03"), Amount: 90000, Category: "Reforma", OffBudget: true},
		{Kind: Income, Date: day("2026-11-03"), Amount: 900000},
		{Kind: Expense, Date: day("2026-11-03"), Amount: 5000, Projected: true},
		{Kind: Expense, Date: day("2026-10-31"), Amount: 7000, Statement: MonthOf(day("2026-11-01"))}, // October purchase on November's fatura
		spend("2026-11-20", 99999), // future
	}
	if b := ComputeBudget(es, 700000, day("2026-11-05"), 0); b.Spent != 10000 {
		t.Fatalf("only day-to-day purchases of the month up to today: %d", b.Spent)
	}
}

func TestBudgetBreakdown(t *testing.T) {
	es := []Entry{
		{Kind: Expense, Date: day("2026-11-03"), Amount: 10000, Category: "Mercado"},
		{Kind: Expense, Date: day("2026-11-04"), Amount: 2000, Category: "Mercado"},
		{Kind: Expense, Date: day("2026-11-03"), Amount: 200000, Fixed: true, Category: "Aluguel"},
		{Kind: Expense, Date: day("2026-11-03"), Amount: 50000, RecurrenceID: 1},
		{Kind: Expense, Date: day("2026-11-03"), Amount: 30000, DebtID: 2},
		{Kind: Expense, Date: day("2026-11-03"), Amount: 90000, Category: "Reforma", OffBudget: true},
		{Kind: Expense, Date: day("2026-11-03"), Amount: 1000, Category: "Lazer", InstallmentN: 1, InstallmentOf: 3},
		{Kind: Expense, Date: day("2026-11-20"), Amount: 99999, Category: "Mercado"}, // future
		{Kind: Expense, Date: day("2026-10-30"), Amount: 99999, Category: "Mercado"}, // last month
	}
	today := day("2026-11-05")
	bd := ComputeBudgetBreakdown(es, MonthOf(today), today)
	if bd.Fixed != 250000 || bd.Debt != 30000 || bd.Left() != 90000 {
		t.Fatalf("out: %+v", bd)
	}
	if len(bd.Parts) != 3 || bd.Parts[0].Category != "Reforma" || bd.Parts[0].Counts || bd.Parts[1].Amount != 12000 || bd.Parts[2].Amount != 3000 {
		t.Fatalf("parts: %+v", bd.Parts)
	}
	if b := ComputeBudget(es, 700000, today, 0); b.Spent != bd.Counted() {
		t.Fatalf("counted %d != spent %d", bd.Counted(), b.Spent)
	}
}

func TestBudgetProjection(t *testing.T) {
	b := ComputeBudget([]Entry{spend("2026-11-01", 30000)}, 700000, day("2026-11-02"), 600000)
	if b.Projected != 30000+600000*28/30 {
		t.Fatalf("early projection: %d", b.Projected)
	}
	b = ComputeBudget([]Entry{spend("2026-11-01", 300000)}, 700000, day("2026-11-10"), 600000)
	if b.Projected != 900000 || !b.Over {
		t.Fatalf("pace projection: %+v", b)
	}
	if b := ComputeBudget(nil, 700000, day("2026-11-30"), 0); b.Closed {
		t.Error("the last day of the current month is not closed")
	}
	p := PastBudget([]Entry{spend("2026-10-05", 100000), spend("2026-09-30", 50000)}, 700000, MonthOf(day("2026-10-01")))
	if !p.Closed || p.Projected != 100000 || p.Spent != 100000 || !p.WeekStart.IsZero() {
		t.Fatalf("past month: %+v", p)
	}
}

func TestBudgetDailySeries(t *testing.T) {
	es := []Entry{
		spend("2026-10-31", 99999), // last month: out of Daily, but in the week (Saturday)
		spend("2026-11-01", 10000),
		spend("2026-11-01", 5000),
		spend("2026-11-03", 20000), // Tuesday
		spend("2026-11-05", 7000),  // after today: out
	}
	b := ComputeBudget(es, 800000, day("2026-11-04"), 0) // Wednesday; week 02/11–08/11
	if len(b.Daily) != 4 || b.Daily[0] != 15000 || b.Daily[1] != 0 || b.Daily[2] != 20000 || b.Daily[3] != 0 {
		t.Fatalf("daily: %v", b.Daily)
	}
	if b.WeekDaily != [7]int64{0, 20000, 0, 0, 0, 0, 0} {
		t.Fatalf("week daily: %v", b.WeekDaily)
	}
	p := PastBudget(es, 800000, MonthOf(day("2026-11-01")))
	if len(p.Daily) != 30 || p.Daily[4] != 7000 || p.WeekDaily != [7]int64{} {
		t.Fatalf("past: %v %v", p.Daily, p.WeekDaily)
	}
}

func TestBudgetWeeksGoesBack(t *testing.T) {
	const target = 800000
	es := []Entry{
		spend("2026-11-16", 10000),  // two weeks before
		spend("2026-11-29", 200000), // Sunday of last week: over the quota
		spend("2026-11-30", 20000),  // this week
		spend("2026-12-02", 5000),   // after today: not yet
		{Kind: Expense, Date: day("2026-11-24"), Amount: 99999, Fixed: true},                       // fixed bill: out
		{Kind: Expense, Date: day("2026-11-25"), Amount: 30000, InstallmentN: 1, InstallmentOf: 3}, // parcelled: whole
	}
	ws := BudgetWeeks(es, target, day("2026-12-25"), day("2026-12-01"), 3) // a future week clamps to today's
	if len(ws) != 3 || !ws[0].Start.Equal(day("2026-11-30")) || !ws[2].Start.Equal(day("2026-11-16")) {
		t.Fatalf("weeks: %+v", ws)
	}
	if w := ws[0]; !w.Current || w.Days != 2 || w.Spent != 20000 || w.Daily[0] != 20000 || w.Over {
		t.Fatalf("this week: %+v", w)
	}
	if w := ws[1]; w.Current || w.Days != 7 || w.Spent != 290000 || w.Daily[6] != 200000 || w.Daily[2] != 90000 || !w.Over || w.Remaining != 184615-290000 {
		t.Fatalf("last week: %+v", w)
	}
	if w := ws[2]; w.Spent != 10000 || !w.End.Equal(day("2026-11-22")) {
		t.Fatalf("two weeks before: %+v", w)
	}
	if !WeekStartOf(day("2026-12-06")).Equal(day("2026-11-30")) {
		t.Fatal("Sunday belongs to the week that started on Monday")
	}
}
