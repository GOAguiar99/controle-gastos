package web

import (
	"testing"
	"time"

	"controle-gastos/internal/app"
	"controle-gastos/internal/finance"
)

func exp(date, cat string, cents int64) finance.Entry {
	d, _ := time.Parse("2006-01-02", date)
	return finance.Entry{Kind: finance.Expense, Date: d, Amount: cents, Category: cat}
}

func TestCategoryHistory(t *testing.T) {
	nov, _ := finance.ParseMonth("2026-11")
	es := []finance.Entry{
		exp("2026-11-05", "Mercado", 80000),
		exp("2026-11-06", "Viagem", 10000),
		exp("2026-11-20", "Mercado", 40000),
	}
	// the averages come from app.MonthCategories (the same as Gastos)
	cm := app.CategoryMonth{Cats: []app.MonthCategory{{Name: "Mercado", Avg: 75000}, {Name: "Viagem"}}}
	cats := byCategory(es)

	// the current month: usual value, no delta (a partial month is always "below")
	withHistory(cats, cm, nov, nov)
	if cats[0].Name != "Mercado" || cats[0].Avg != 75000 || cats[0].Delta != 0 || cats[0].Notable() {
		t.Fatalf("current: %+v", cats[0])
	}
	if cats[1].Avg != 0 {
		t.Fatalf("no history: %+v", cats[1])
	}
	// a closed month: R$ 1.200 against R$ 750 is 60% above
	cats = byCategory(es)
	withHistory(cats, cm, nov, nov.Add(1))
	if !cats[0].Notable() || cats[0].Delta < .59 || cats[0].Delta > .61 {
		t.Fatalf("closed: %+v", cats[0])
	}
}

func TestTopCategories(t *testing.T) {
	cats := []catTotal{{Name: "a", Total: 5}, {Name: "b", Total: 4}, {Name: "c", Total: 3}, {Name: "d", Total: 2}}
	if got := topCategories(cats, 3); len(got) != 4 { // one extra row is shown, not folded
		t.Fatalf("no fold: %+v", got)
	}
	got := topCategories(cats, 2)
	if len(got) != 3 || got[2].Name != "Outras (2)" || got[2].Total != 5 || cats[2].Name != "c" {
		t.Fatalf("fold: %+v", got)
	}
}
