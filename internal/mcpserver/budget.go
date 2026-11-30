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
	Set           bool     `json:"set" jsonschema:"a carteira tem meta; false = orçamento desligado (set_budget)"`
	Month         string   `json:"month,omitempty"`
	Target        moneyOut `json:"target" jsonschema:"meta mensal do gasto do dia a dia"`
	Spent         moneyOut `json:"spent" jsonschema:"gasto do dia a dia no mês até hoje (pela data da compra)"`
	Remaining     moneyOut `json:"remaining" jsonschema:"meta menos gasto (negativo = estourou)"`
	WeekStart     string   `json:"week_start,omitempty" jsonschema:"segunda-feira da semana atual (recortada no mês)"`
	WeekEnd       string   `json:"week_end,omitempty"`
	WeekLimit     moneyOut `json:"week_limit" jsonschema:"limite da semana: o que sobrava da meta no início dela, dividido pelos dias restantes do mês"`
	WeekSpent     moneyOut `json:"week_spent"`
	WeekRemaining moneyOut `json:"week_remaining"`
	Projected     moneyOut `json:"projected" jsonschema:"fechamento estimado do mês no ritmo atual"`
	Over          bool     `json:"over" jsonschema:"a projeção passa da meta"`
	Closed        bool     `json:"closed" jsonschema:"mês encerrado"`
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
	out.WeekLimit, out.WeekSpent, out.WeekRemaining = money(b.WeekLimit), money(b.WeekSpent), money(b.WeekRemaining)
	out.Projected, out.Over, out.Closed = money(b.Projected), b.Over, b.Closed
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
