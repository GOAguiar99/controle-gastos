package web

import (
	"testing"
	"time"

	"controle-gastos/internal/finance"
)

func exp(date, cat string, cents int64) finance.Entry {
	d, _ := time.Parse("2006-01-02", date)
	return finance.Entry{Kind: finance.Expense, Date: d, Amount: cents, Category: cat}
}

func TestCategoryHistory(t *testing.T) {
	nov, _ := finance.ParseMonth("2026-11")
	es := []finance.Entry{
		exp("2026-07-10", "Mercado", 90000), // 4 months before: out of the window
		exp("2026-09-10", "Mercado", 60000),
		exp("2026-10-10", "Mercado", 90000),
		exp("2026-10-12", "Viagem", 300000), // one month only: not a habit
		exp("2026-11-05", "Mercado", 80000),
		exp("2026-11-06", "Viagem", 10000),
	}
	cats := byCategory(filter(es, func(e finance.Entry) bool { return e.Month() == nov }))

	// the current month: usual value, no delta (a partial month is always "below")
	withHistory(cats, es, nov, nov)
	if cats[0].Name != "Mercado" || cats[0].Avg != 75000 || cats[0].Delta != 0 || cats[0].Notable() {
		t.Fatalf("current: %+v", cats[0])
	}
	if cats[1].Avg != 0 {
		t.Fatalf("one-off: %+v", cats[1])
	}
	// a single month of history is not a usual value
	single := byCategory(filter(es, func(e finance.Entry) bool { return e.Month() == nov }))
	withHistory(single, es[:2], nov, nov) // July (out of the window) and September
	if single[0].Avg != 0 {
		t.Fatalf("one month of history: %+v", single[0])
	}

	// the average counts only months with spending: nothing in August,
	// before the wallet had data, so Mercado's usual is (600 + 900) / 2

	// a closed month: Mercado is 6.7% above its usual, not worth flagging
	cats = byCategory(filter(es, func(e finance.Entry) bool { return e.Month() == nov }))
	withHistory(cats, es, nov, nov.Add(1))
	if cats[0].Notable() || cats[0].Delta < .06 || cats[0].Delta > .07 {
		t.Fatalf("closed, usual: %+v", cats[0])
	}
	es = append(es, exp("2026-11-20", "Mercado", 40000)) // R$ 1.200: 60% above
	cats = byCategory(filter(es, func(e finance.Entry) bool { return e.Month() == nov }))
	withHistory(cats, es, nov, nov.Add(1))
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
