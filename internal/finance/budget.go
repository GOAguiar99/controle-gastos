package finance

import "time"

// Budget is the wallet's day-to-day purchases against a monthly target, with
// a fixed quota for each full Monday–Sunday week.
//
// It looks at purchases, not cash: Entry.Variable() spending (fixed bills,
// recurrences, debt payments and renovation stay out) on the purchase date
// (Entry.Date), so a card purchase counts in the week it was made, not when
// its fatura is paid. A parcelled purchase counts its whole value on the
// purchase date (budgetAmount).
type Budget struct {
	Month     Month
	Target    int64 // meta do mês (compras do dia a dia)
	Spent     int64 // compras do mês até hoje
	Remaining int64 // Target - Spent (negativo = acima da meta)

	// The current week, Monday to Sunday, whole (it may span two months).
	WeekStart, WeekEnd time.Time
	WeekQuota          int64 // cota fixa: Target × 12 ÷ 52
	WeekSpent          int64 // compras da semana até hoje
	WeekRemaining      int64 // WeekQuota - WeekSpent (negativo = acima da cota)

	Projected int64 // fechamento estimado do mês no ritmo atual
	Over      bool  // a projeção passa da meta
	WeekOver  bool  // a semana passou da cota
	Closed    bool  // mês já encerrado: sem semana, Projected = Spent

	// Daily is the month's purchases per day, from day 1 through today (the
	// whole month when Closed): Daily[0] is day 1. The pace chart sums it.
	Daily []int64
	// WeekDaily is the week's purchases per weekday, Monday first.
	WeekDaily [7]int64
}

// WeekQuota is a month target spread over the weeks of a year.
func WeekQuota(target int64) int64 { return target * 12 / 52 }

// minPaceDays: before this many days of the month, the pace is too noisy and
// the projection leans on the usual monthly spending (baseline).
const minPaceDays = 3

// budgetAmount is what a purchase weighs in the budget: a parcelled purchase
// weighs its whole value on parcel 1 (the purchase date) and nothing on the
// other parcels, so the decision counts once, when it was made. Parcels of a
// purchase made before the app knew it (a group starting after parcel 1, from
// an imported fatura) do not count.
func budgetAmount(e Entry) int64 {
	switch {
	case e.InstallmentOf <= 1:
		return e.Amount
	case e.InstallmentN == 1:
		return e.Amount * int64(e.InstallmentOf)
	}
	return 0
}

// ComputeBudget computes the budget of today's month and week. baseline is
// the usual monthly day-to-day spending (0 = unknown), used early in the
// month for the projection.
func ComputeBudget(entries []Entry, target int64, today time.Time, baseline int64) Budget {
	today = DateOnly(today)
	m := MonthOf(today)
	first, last := m.First(), m.Last()
	b := Budget{Month: m, Target: target, WeekQuota: WeekQuota(target)}

	ws := today.AddDate(0, 0, -((int(today.Weekday()) + 6) % 7)) // Monday
	b.WeekStart, b.WeekEnd = ws, ws.AddDate(0, 0, 6)
	b.Daily = make([]int64, today.Day())

	for _, e := range entries {
		if !e.Variable() || e.Projected {
			continue
		}
		d := DateOnly(e.Date)
		if d.After(today) {
			continue
		}
		v := budgetAmount(e)
		if !d.Before(first) {
			b.Spent += v
			b.Daily[d.Day()-1] += v
		}
		if !d.Before(ws) {
			b.WeekSpent += v
			b.WeekDaily[(int(d.Weekday())+6)%7] += v
		}
	}
	b.Remaining = target - b.Spent
	b.WeekRemaining = b.WeekQuota - b.WeekSpent
	b.WeekOver = b.WeekRemaining < 0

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

// PastBudget is the budget of a closed month (or one not started): purchases
// over the whole month, no week.
func PastBudget(entries []Entry, target int64, m Month) Budget {
	var in []Entry
	for _, e := range entries { // only the month's purchases (no spill from the week before)
		if MonthOf(e.Date) == m {
			in = append(in, e)
		}
	}
	b := ComputeBudget(in, target, m.Last(), 0)
	b.Closed = true
	b.WeekStart, b.WeekEnd, b.WeekSpent, b.WeekRemaining, b.WeekOver, b.WeekDaily = time.Time{}, time.Time{}, 0, 0, false, [7]int64{}
	return b
}
