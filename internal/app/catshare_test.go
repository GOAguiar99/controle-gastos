package app

import (
	"testing"

	"controle-gastos/internal/finance"
)

func TestCategoryMonth(t *testing.T) {
	ex := func(date, cat string, cents int64) finance.Entry {
		return finance.Entry{Kind: finance.Expense, Date: d(date), Amount: cents, Category: cat}
	}
	nov, _ := finance.ParseMonth("2026-11")
	es := []finance.Entry{
		ex("2026-04-10", "Mercado", 999999), // 7 months before: out of the window
		ex("2026-08-10", "Mercado", 60000),
		ex("2026-09-10", "Mercado", 90000),
		ex("2026-10-10", "Mercado", 60000),
		ex("2026-10-12", "Viagem", 300000),
		{Kind: finance.Expense, Date: d("2026-10-20"), Amount: 50000, Category: "Luz", Projected: true}, // never confirmed
		{Kind: finance.Income, Date: d("2026-10-05"), Amount: 900000, Category: "Salário"},
		ex("2026-11-05", "Mercado", 80000),
		ex("2026-11-06", "Mercado", 40000),
		ex("2026-11-07", "Viagem", 30000),
		{Kind: finance.Expense, Date: d("2026-11-08"), Amount: 50000, Category: "Luz", Projected: true},
	}

	// the current month: the 6 closed months before (May–Oct), 3 with data
	c := categoryMonth(es, finance.Expense, nov, nov)
	if c.Total != 200000 || c.AvgFrom.String() != "2026-05" || c.AvgTo.String() != "2026-10" || c.AvgMonths != 3 {
		t.Fatalf("month: %+v", c)
	}
	if len(c.Cats) != 3 || c.Cats[0].Name != "Mercado" || c.Cats[0].Count != 2 || c.Cats[0].Total != 120000 || c.Cats[0].Pct != .6 {
		t.Fatalf("mercado: %+v", c.Cats)
	}
	// (600 + 900 + 600) / 3; months with no spending before the wallet had data don't count as zero
	if c.Cats[0].Avg != 70000 || !c.Cats[0].Above() {
		t.Fatalf("mercado avg: %+v", c.Cats[0])
	}
	if c.Cats[1].Name != "Luz" || c.Cats[1].Avg != 0 || c.Cats[1].Pct != .25 { // the unconfirmed October one is not history
		t.Fatalf("luz: %+v", c.Cats[1])
	}
	if c.Cats[2].Name != "Viagem" || c.Cats[2].Avg != 100000 || c.Cats[2].Above() {
		t.Fatalf("viagem: %+v", c.Cats[2])
	}
	if c.Max() != 120000 {
		t.Fatalf("max: %d", c.Max())
	}

	// a future month averages the closed months before the current one
	if f := categoryMonth(es, finance.Expense, nov.Add(2), nov); f.AvgTo != nov.Add(-1) || f.Total != 0 || len(f.Cats) != 0 {
		t.Fatalf("future: %+v", f)
	}
	// one month of history is not a usual value
	if one := categoryMonth(es[3:], finance.Expense, nov, nov); one.AvgMonths != 0 || one.Cats[0].Avg != 0 {
		t.Fatalf("one month: %+v", one)
	}
	// income only looks at income
	if in := categoryMonth(es, finance.Income, nov.Add(-1), nov); in.Total != 900000 || len(in.Cats) != 1 || in.Cats[0].Pct != 1 {
		t.Fatalf("income: %+v", in)
	}
}

// A card purchase counts in the month its fatura is due, as on the Gastos page.
func TestMonthCategoriesCard(t *testing.T) {
	s := newSvc(t) // today 2026-11-16
	cardID, err := s.SaveCard(CardIn{Name: "Nubank", ClosingDay: 3, DueDay: 10, Active: true})
	if err != nil {
		t.Fatal(err)
	}
	add := func(date string, cents int64, cat string, card int64) {
		t.Helper()
		in := TxIn{Kind: finance.Expense, Date: d(date), Amount: cents, Category: CategoryRef{Name: cat, Create: true}, Payment: finance.Pix}
		if card != 0 {
			in.Payment, in.CardID = finance.Credit, card
		}
		if _, err := s.AddTx(in); err != nil {
			t.Fatal(err)
		}
	}
	add("2026-09-10", 30000, "Mercado", 0)
	add("2026-10-10", 50000, "Mercado", 0)
	add("2026-11-02", 20000, "Mercado", cardID) // closes Nov 3, due Nov 10: November
	add("2026-11-05", 99000, "Mercado", cardID) // next fatura, due in December
	add("2026-11-06", 20000, "Lazer", 0)

	c, err := s.MonthCategories(finance.Expense, 0)
	if err != nil {
		t.Fatal(err)
	}
	if c.Month.String() != "2026-11" || c.Total != 40000 || len(c.Cats) != 2 {
		t.Fatalf("month: %+v", c)
	}
	m := c.Cats[0]
	if m.Name != "Lazer" && m.Name != "Mercado" || m.Total != 20000 || m.Pct != .5 {
		t.Fatalf("cats: %+v", c.Cats)
	}
	for _, x := range c.Cats {
		if x.Name == "Mercado" && (x.Avg != 40000 || x.Bucket != finance.Card) {
			t.Fatalf("mercado: %+v", x)
		}
	}
	dec, err := s.MonthCategories(finance.Expense, c.Month.Add(1))
	if err != nil || dec.Total != 99000 || dec.AvgTo.String() != "2026-10" {
		t.Fatalf("december: %+v %v", dec, err)
	}
	if _, err := s.MonthCategories("x", 0); !IsValidation(err) {
		t.Fatalf("kind: %v", err)
	}
}
