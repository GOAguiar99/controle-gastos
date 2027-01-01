package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"controle-gastos/internal/finance"
)

type budgetIn struct {
	Month string `json:"month,omitempty" jsonschema:"mês AAAA-MM; padrão: mês atual (com a semana e a projeção)"`
}

type budgetOut struct {
	Set           bool      `json:"set" jsonschema:"a carteira tem meta; false = orçamento desligado (set_budget)"`
	Month         string    `json:"month,omitempty"`
	Target        moneyOut  `json:"target" jsonschema:"meta mensal das compras do dia a dia"`
	Spent         moneyOut  `json:"spent" jsonschema:"compras do dia a dia no mês até hoje (pela data da compra; parcelada pelo total no dia da compra)"`
	Remaining     moneyOut  `json:"remaining" jsonschema:"meta menos compras (negativo = acima da meta)"`
	WeekStart     string    `json:"week_start,omitempty" jsonschema:"segunda-feira da semana atual (a semana é sempre inteira, mesmo cruzando o mês)"`
	WeekEnd       string    `json:"week_end,omitempty"`
	WeekLimit     moneyOut  `json:"week_limit" jsonschema:"cota fixa da semana: meta × 12 ÷ 52"`
	WeekSpent     moneyOut  `json:"week_spent"`
	WeekRemaining moneyOut  `json:"week_remaining" jsonschema:"cota menos compras da semana (negativo = acima da cota)"`
	WeekOver      bool      `json:"week_over" jsonschema:"a semana passou da cota"`
	Projected     moneyOut  `json:"projected" jsonschema:"fechamento estimado do mês no ritmo atual"`
	Over          bool      `json:"over" jsonschema:"a projeção passa da meta"`
	Closed        bool      `json:"closed" jsonschema:"mês encerrado"`
	Daily         []float64 `json:"daily_brl,omitempty" jsonschema:"compras do dia a dia por dia do mês, em reais, do dia 1 até hoje (o mês todo se encerrado)"`
}

func (t *tools) getBudget(ctx context.Context, _ *mcp.CallToolRequest, in budgetIn) (*mcp.CallToolResult, budgetOut, error) {
	m, err := month(in.Month)
	if err != nil {
		return nil, budgetOut{}, err
	}
	b, err := t.svcFor(ctx).Budget(m)
	if err != nil {
		return nil, budgetOut{}, toolErr(err)
	}
	out := budgetOut{Set: b.Set}
	if !b.Set {
		return nil, out, nil
	}
	out.Month = b.Month.String()
	out.Target, out.Spent, out.Remaining = money(b.Target), money(b.Spent), money(b.Remaining)
	out.WeekLimit, out.WeekSpent, out.WeekRemaining, out.WeekOver = money(b.WeekQuota), money(b.WeekSpent), money(b.WeekRemaining), b.WeekOver
	out.Projected, out.Over, out.Closed = money(b.Projected), b.Over, b.Closed
	for _, c := range b.Daily {
		out.Daily = append(out.Daily, float64(c)/100)
	}
	if !b.WeekStart.IsZero() {
		out.WeekStart, out.WeekEnd = b.WeekStart.Format("2006-01-02"), b.WeekEnd.Format("2006-01-02")
	}
	return nil, out, nil
}

type setBudgetIn struct {
	MonthlyAmount float64 `json:"monthly_amount" jsonschema:"meta mensal do gasto do dia a dia em reais, ex. 7000; 0 desliga o orçamento"`
}

func (t *tools) setBudget(ctx context.Context, req *mcp.CallToolRequest, in setBudgetIn) (*mcp.CallToolResult, budgetOut, error) {
	if err := t.svcFor(ctx).SetBudget(finance.FromReais(in.MonthlyAmount)); err != nil {
		return nil, budgetOut{}, toolErr(err)
	}
	return t.getBudget(ctx, req, budgetIn{})
}

type budgetMonthsIn struct {
	Month  string `json:"month,omitempty" jsonschema:"mês mais recente a mostrar, AAAA-MM; padrão: mês atual"`
	Months int    `json:"months,omitempty" jsonschema:"quantos meses voltar, 1 a 36; padrão 12"`
}

type budgetMonthOut struct {
	Month     string   `json:"month"`
	Target    moneyOut `json:"target" jsonschema:"a meta atual (o app não guarda as metas antigas)"`
	Spent     moneyOut `json:"spent" jsonschema:"compras do dia a dia do mês (até hoje no mês atual)"`
	Remaining moneyOut `json:"remaining" jsonschema:"meta menos compras (negativo = acima da meta)"`
	Over      bool     `json:"over" jsonschema:"as compras passaram da meta"`
	Current   bool     `json:"current" jsonschema:"o mês de hoje (ainda em andamento)"`
}

type budgetMonthsOut struct {
	Set    bool             `json:"set" jsonschema:"a carteira tem meta; false = orçamento desligado (set_budget)"`
	Months []budgetMonthOut `json:"months,omitempty" jsonschema:"do mais recente para o mais antigo"`
}

func (t *tools) getBudgetMonths(ctx context.Context, _ *mcp.CallToolRequest, in budgetMonthsIn) (*mcp.CallToolResult, budgetMonthsOut, error) {
	m, err := month(in.Month)
	if err != nil {
		return nil, budgetMonthsOut{}, err
	}
	n := in.Months
	if n == 0 {
		n = 12
	}
	v, err := t.svcFor(ctx).BudgetMonths(m, n)
	if err != nil {
		return nil, budgetMonthsOut{}, toolErr(err)
	}
	out := budgetMonthsOut{Set: v.Set}
	for _, b := range v.Months {
		out.Months = append(out.Months, budgetMonthOut{Month: b.Month.String(), Target: money(b.Target),
			Spent: money(b.Spent), Remaining: money(b.Remaining), Over: b.Remaining < 0, Current: !b.Closed})
	}
	return nil, out, nil
}

type budgetWeeksIn struct {
	Week  string `json:"week,omitempty" jsonschema:"qualquer dia da semana mais recente a mostrar, AAAA-MM-DD; padrão: esta semana"`
	Weeks int    `json:"weeks,omitempty" jsonschema:"quantas semanas voltar, 1 a 52; padrão 8"`
}

type budgetWeekOut struct {
	WeekStart string    `json:"week_start" jsonschema:"segunda-feira"`
	WeekEnd   string    `json:"week_end" jsonschema:"domingo"`
	Limit     moneyOut  `json:"limit" jsonschema:"cota fixa da semana: meta × 12 ÷ 52 (pela meta atual)"`
	Spent     moneyOut  `json:"spent"`
	Remaining moneyOut  `json:"remaining" jsonschema:"cota menos compras (negativo = acima da cota)"`
	Over      bool      `json:"over"`
	Current   bool      `json:"current" jsonschema:"a semana de hoje (ainda em andamento)"`
	Daily     []float64 `json:"daily_brl" jsonschema:"compras por dia, em reais, de segunda até domingo (ou até hoje na semana atual)"`
}

type budgetWeeksOut struct {
	Set   bool            `json:"set" jsonschema:"a carteira tem meta; false = orçamento desligado (set_budget)"`
	Weeks []budgetWeekOut `json:"weeks,omitempty" jsonschema:"da mais recente para a mais antiga"`
}

func (t *tools) getBudgetWeeks(ctx context.Context, _ *mcp.CallToolRequest, in budgetWeeksIn) (*mcp.CallToolResult, budgetWeeksOut, error) {
	wk, err := date(in.Week)
	if err != nil {
		return nil, budgetWeeksOut{}, err
	}
	n := in.Weeks
	if n == 0 {
		n = 8
	}
	v, err := t.svcFor(ctx).BudgetWeeks(wk, n)
	if err != nil {
		return nil, budgetWeeksOut{}, toolErr(err)
	}
	out := budgetWeeksOut{Set: v.Set}
	for _, w := range v.Weeks {
		o := budgetWeekOut{WeekStart: w.Start.Format("2006-01-02"), WeekEnd: w.End.Format("2006-01-02"),
			Limit: money(w.Quota), Spent: money(w.Spent), Remaining: money(w.Remaining), Over: w.Over, Current: w.Current}
		for _, c := range w.Daily[:w.Days] {
			o.Daily = append(o.Daily, float64(c)/100)
		}
		out.Weeks = append(out.Weeks, o)
	}
	return nil, out, nil
}
