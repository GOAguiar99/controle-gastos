package app

import "controle-gastos/internal/finance"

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
	var baseline int64
	if fb, ok := finance.Baselines(es, today, ForecastWindow); ok {
		baseline = fb.Average
	}
	return BudgetView{Budget: finance.ComputeBudget(es, target, today, baseline), Set: true}, nil
}
