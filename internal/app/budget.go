package app

import (
	"time"

	"controle-gastos/internal/finance"
)

// budgetSetting is the wallet's monthly target for day-to-day spending, in
// cents (0 = no budget). Shared by everyone in the wallet.
const budgetSetting = "budget_monthly_cents"

// maxBudget bounds a typed target to catch typos (R$ 10 milhões).
const maxBudget = 1_000_000_000

// BudgetView is the budget of a month; Set is false without a target.
type BudgetView struct {
	finance.Budget
	Set bool
}

func (s *Service) BudgetTarget() int64 { return s.st.SettingInt(budgetSetting) }

// SetBudget sets the monthly target (cents); 0 turns the budget off.
func (s *Service) SetBudget(cents int64) error {
	if cents < 0 || cents > maxBudget {
		return invalid("meta inválida")
	}
	return s.st.SetSettingInt(budgetSetting, cents)
}

// Budget is month m's budget (0 = the current month): the current month has
// the week and the projection; another month is shown closed.
func (s *Service) Budget(m finance.Month) (BudgetView, error) {
	target := s.BudgetTarget()
	if target <= 0 {
		return BudgetView{}, nil
	}
	today := s.Today()
	cur := finance.MonthOf(today)
	if m == 0 {
		m = cur
	}
	if m != cur {
		es, _, err := s.st.Entries(m, m)
		if err != nil {
			return BudgetView{}, err
		}
		return BudgetView{Budget: finance.PastBudget(es, target, m), Set: true}, nil
	}
	// the closed months too, for the usual spending early in the month
	es, _, err := s.st.Entries(cur.Add(-ForecastWindow-1), cur)
	if err != nil {
		return BudgetView{}, err
	}
	return BudgetView{Budget: currentBudget(es, target, today), Set: true}, nil
}

// currentBudget is the budget of today's month; es must reach back
// ForecastWindow+1 months, for the usual spending early in the month.
func currentBudget(es []finance.Entry, target int64, today time.Time) finance.Budget {
	var baseline int64
	if fb, ok := finance.Baselines(es, today, ForecastWindow); ok {
		baseline = fb.Average
	}
	return finance.ComputeBudget(es, target, today, baseline)
}

// maxBudgetMonths bounds how many months one history read returns.
const maxBudgetMonths = 36

// BudgetMonthsView is the budget month by month, going back from a chosen month.
type BudgetMonthsView struct {
	Set    bool
	Months []finance.Budget // newest first; Months[0] is the chosen month
	// Prev and Next are the months around the chosen one; Next is zero on
	// today's month, Prev is zero before the first transaction.
	Prev, Next finance.Month
}

// Month is the chosen month.
func (v BudgetMonthsView) Month() finance.Budget { return v.Months[0] }

// Closed is how many of the months listed are over and have purchases (a month
// without any says nothing about the target).
func (v BudgetMonthsView) Closed() (n int) {
	for _, b := range v.Months {
		if b.Closed && b.Spent != 0 {
			n++
		}
	}
	return n
}

// Met is how many of the Closed months kept to the target.
func (v BudgetMonthsView) Met() (n int) {
	for _, b := range v.Months {
		if b.Closed && b.Spent != 0 && b.Remaining >= 0 {
			n++
		}
	}
	return n
}

// BudgetMonths is up to n months of the budget (1–36), newest first, ending
// with month m (0 = this month); months before the first transaction are left
// out. Like BudgetWeeks, every month uses today's target: its history is not
// kept.
func (s *Service) BudgetMonths(m finance.Month, n int) (BudgetMonthsView, error) {
	if n < 1 || n > maxBudgetMonths {
		return BudgetMonthsView{}, invalid("número de meses inválido (1 a 36)")
	}
	target := s.BudgetTarget()
	if target <= 0 {
		return BudgetMonthsView{}, nil
	}
	today := s.Today()
	cur := finance.MonthOf(today)
	if m == 0 {
		m = cur
	}
	if m > cur {
		return BudgetMonthsView{}, invalid("mês futuro: o orçamento só tem meses até hoje")
	}
	first, ok, err := s.st.FirstTxDate()
	if err != nil {
		return BudgetMonthsView{}, err
	}
	// months before the first transaction say nothing: list only the chosen one
	if fm := finance.MonthOf(first); !ok || fm >= m {
		n = 1
	} else {
		n = min(n, int(m-fm)+1)
	}
	from := m.Add(1 - n)
	if m == cur {
		from = min(from, cur.Add(-ForecastWindow-1))
	}
	es, _, err := s.st.Entries(from, m)
	if err != nil {
		return BudgetMonthsView{}, err
	}
	v := BudgetMonthsView{Set: true}
	for i := range n {
		if mm := m.Add(-i); mm == cur {
			v.Months = append(v.Months, currentBudget(es, target, today))
		} else {
			v.Months = append(v.Months, finance.PastBudget(es, target, mm))
		}
	}
	if m < cur {
		v.Next = m.Add(1)
	}
	if ok && finance.MonthOf(first) < m {
		v.Prev = m.Add(-1)
	}
	return v, nil
}

// maxBudgetWeeks bounds how many weeks one history read returns.
const maxBudgetWeeks = 52

// BudgetWeeksView is the budget week by week, going back from a chosen week.
type BudgetWeeksView struct {
	Set   bool
	Weeks []finance.BudgetWeek // newest first; Weeks[0] is the chosen week
	// Prev and Next are the Mondays of the weeks around the chosen one; Next is
	// zero on today's week, Prev is zero before the first transaction.
	Prev, Next time.Time
}

// Week is the chosen week.
func (v BudgetWeeksView) Week() finance.BudgetWeek { return v.Weeks[0] }

// BudgetWeeks is up to n weeks of the budget (1–52), newest first, ending
// with the week of `week` (zero = this week); weeks before the first
// transaction are left out. Every week uses today's monthly target:
// the app does not keep the target's history.
func (s *Service) BudgetWeeks(week time.Time, n int) (BudgetWeeksView, error) {
	if n < 1 || n > maxBudgetWeeks {
		return BudgetWeeksView{}, invalid("número de semanas inválido (1 a 52)")
	}
	target := s.BudgetTarget()
	if target <= 0 {
		return BudgetWeeksView{}, nil
	}
	today := s.Today()
	cur := finance.WeekStartOf(today)
	if week.IsZero() {
		week = today
	}
	ws := finance.WeekStartOf(week)
	if ws.After(cur) {
		return BudgetWeeksView{}, invalid("semana futura: o orçamento só tem semanas até hoje")
	}
	from := ws.AddDate(0, 0, -7*(n-1))
	es, _, err := s.st.Entries(finance.MonthOf(from), finance.MonthOf(ws.AddDate(0, 0, 6)))
	if err != nil {
		return BudgetWeeksView{}, err
	}
	v := BudgetWeeksView{Set: true, Weeks: finance.BudgetWeeks(es, target, ws, today, n)}
	if ws.Before(cur) {
		v.Next = ws.AddDate(0, 0, 7)
	}
	first, ok, err := s.st.FirstTxDate()
	if err != nil {
		return BudgetWeeksView{}, err
	}
	if ok && finance.WeekStartOf(first).Before(ws) {
		v.Prev = ws.AddDate(0, 0, -7)
	}
	// weeks before the first transaction say nothing: list only the chosen one
	fw := finance.WeekStartOf(first)
	for len(v.Weeks) > 1 && (!ok || v.Weeks[len(v.Weeks)-1].Start.Before(fw)) {
		v.Weeks = v.Weeks[:len(v.Weeks)-1]
	}
	return v, nil
}
