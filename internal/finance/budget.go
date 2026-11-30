package finance

import "time"

// Budget is the wallet's day-to-day spending against a monthly target, with a
// Monday–Sunday weekly limit in which what is left over carries forward.
//
// Day-to-day spending is Entry.Variable() (fixed bills, recurrences, debt
// payments and renovation stay out), counted on the purchase date (Entry.Date),
// not on the fatura due date: the budget follows how the money is spent.
type Budget struct {
	Month     Month
	Target    int64 // meta do mês
	Spent     int64 // gasto do dia a dia no mês até hoje
	Remaining int64 // Target - Spent (negativo = estourou)

	// The current week, clipped to the month (the first and last weeks of a
	// month can be shorter).
	WeekStart, WeekEnd time.Time
	WeekLimit          int64 // o que sobrava da meta no início da semana, dividido pelos dias restantes
	WeekSpent          int64
	WeekRemaining      int64

	Projected int64 // fechamento estimado do mês no ritmo atual
	Over      bool  // a projeção passa da meta
	Closed    bool  // mês já encerrado: Projected = Spent
}

// minPaceDays: before this many days of the month, the pace is too noisy and
// the projection leans on the usual monthly spending (baseline).
const minPaceDays = 3

// ComputeBudget computes the budget of today's month. baseline is the usual
// monthly day-to-day spending (0 = unknown), used early in the month.
//
// Weekly limit: (Target − spent before the week) × days of the week in the
// month ÷ days left in the month from the week's start. Spending less one
// week makes the next ones larger; spending more makes them smaller.
func ComputeBudget(entries []Entry, target int64, today time.Time, baseline int64) Budget {
	today = DateOnly(today)
	m := MonthOf(today)
	first, last := m.First(), m.Last()
	b := Budget{Month: m, Target: target}

	// Monday of today's week, clipped to the month
	ws := today.AddDate(0, 0, -((int(today.Weekday()) + 6) % 7))
	we := ws.AddDate(0, 0, 6)
	if ws.Before(first) {
		ws = first
	}
	if we.After(last) {
		we = last
	}
	b.WeekStart, b.WeekEnd = ws, we

	var before int64 // spent in the month before the week
	for _, e := range entries {
		if !e.Variable() || e.Projected {
			continue
		}
		d := DateOnly(e.Date)
		if d.Before(first) || d.After(today) {
			continue
		}
		b.Spent += e.Amount
		if d.Before(ws) {
			before += e.Amount
		} else {
			b.WeekSpent += e.Amount
		}
	}
	b.Remaining = target - b.Spent

	daysLeft := int64(last.Sub(ws).Hours()/24) + 1
	weekDays := int64(we.Sub(ws).Hours()/24) + 1
	if left := target - before; left > 0 && daysLeft > 0 {
		b.WeekLimit = left * weekDays / daysLeft
	}
	b.WeekRemaining = b.WeekLimit - b.WeekSpent

	days := int64(last.Day())
	elapsed := int64(today.Day())
	switch {
	case elapsed >= days: // the last day: the month is what was spent
		b.Projected = b.Spent
	case elapsed >= minPaceDays || baseline <= 0:
		b.Projected = b.Spent * days / elapsed
	default:
		// too early to trust the pace: what is spent plus the usual for the rest
		b.Projected = b.Spent + baseline*(days-elapsed)/days
	}
	b.Over = target > 0 && b.Projected > target
	return b
}

// PastBudget is the budget of a closed month (or one not started): spending
// over the whole month, no week.
func PastBudget(entries []Entry, target int64, m Month) Budget {
	b := ComputeBudget(entries, target, m.Last(), 0)
	b.Closed = true
	b.WeekStart, b.WeekEnd, b.WeekLimit, b.WeekSpent, b.WeekRemaining = time.Time{}, time.Time{}, 0, 0, 0
	return b
}
