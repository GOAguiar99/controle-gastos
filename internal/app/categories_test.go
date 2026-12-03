package app

import (
	"testing"

	"controle-gastos/internal/finance"
)

func catID(t *testing.T, s *Service, name string, kind finance.Kind) int64 {
	t.Helper()
	c, ok, err := s.findCategory(kind, name)
	if err != nil || !ok {
		t.Fatalf("category %q: %v %v", name, ok, err)
	}
	return c.ID
}

func useOf(t *testing.T, s *Service, id int64) CategoryInfo {
	t.Helper()
	cats, err := s.CategoryList("")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cats {
		if c.ID == id {
			return c
		}
	}
	t.Fatalf("category %d not listed", id)
	return CategoryInfo{}
}

func TestCategoryRename(t *testing.T) {
	s := newSvc(t)
	id, err := s.AddTx(TxIn{Kind: finance.Expense, Date: d("2026-11-10"), Amount: 5000, Category: CategoryRef{Name: "Mercadinho", Create: true}, Description: "Feira"})
	if err != nil {
		t.Fatal(err)
	}
	cid := catID(t, s, "Mercadinho", finance.Expense)
	c, err := s.RenameCategory(cid, "  Mercado   do bairro ")
	if err != nil || c.Name != "Mercado do bairro" {
		t.Fatalf("rename: %+v %v", c, err)
	}
	if e, _ := s.Tx(id); e.Category != "Mercado do bairro" {
		t.Fatalf("transaction follows: %q", e.Category)
	}
	// a name another category already has: merge instead
	_, err = s.RenameCategory(cid, "alimentacao")
	mustInvalid(t, err, "já existe a categoria \"Alimentação\"")
	_, err = s.RenameCategory(cid, " ")
	mustInvalid(t, err, "novo nome")
	// same name, other case: fine (same category)
	if c, err := s.RenameCategory(cid, "MERCADO DO BAIRRO"); err != nil || c.Name != "MERCADO DO BAIRRO" {
		t.Fatalf("case change: %+v %v", c, err)
	}
	// the app finds these by name
	_, err = s.RenameCategory(catID(t, s, "Fatura cartão", finance.Expense), "Cartão")
	mustInvalid(t, err, "não pode ser renomeada")
	_, err = s.RenameCategory(999999, "X")
	mustInvalid(t, err, "não encontrada")
}

func TestCategoryDeleteMoves(t *testing.T) {
	s := newSvc(t)
	old := CategoryRef{Name: "Padaria", Create: true}
	ids, err := s.AddTxs([]TxIn{
		{Kind: finance.Expense, Date: d("2026-11-10"), Amount: 1000, Category: old, Description: "Pão"},
		{Kind: finance.Expense, Date: d("2026-11-11"), Amount: 2000, Category: old, Description: "Bolo"},
	})
	if err != nil {
		t.Fatal(err)
	}
	rec, err := s.SaveRecurrence(RecIn{Kind: finance.Expense, Category: old, Amount: 3000, Day: 5, Interval: 1, Start: nov, EndMode: "never", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.RememberCategory("Padaria do Zé", old); err != nil {
		t.Fatal(err)
	}
	pid := catID(t, s, "Padaria", finance.Expense)
	if u := useOf(t, s, pid); u.Transactions != 2 || u.Recurrences != 1 || u.Rules != 1 {
		t.Fatalf("use: %+v", u)
	}

	// in use: never silently
	_, err = s.DeleteCategory(pid, CategoryRef{})
	mustInvalid(t, err, "tem 2 lançamentos, 1 recorrência e 1 memória de estabelecimento")
	_, err = s.DeleteCategory(pid, CategoryRef{ID: pid})
	mustInvalid(t, err, "outra categoria")
	_, err = s.DeleteCategory(pid, CategoryRef{ID: catID(t, s, "Salário", finance.Income)})
	mustInvalid(t, err, "categoria inválida")

	res, err := s.DeleteCategory(pid, CategoryRef{Name: "alimentação"})
	if err != nil || res.Into.Name != "Alimentação" || res.Moved.Transactions != 2 || res.Moved.Recurrences != 1 || res.Moved.Rules != 1 {
		t.Fatalf("delete: %+v %v", res, err)
	}
	for _, id := range ids {
		if e, _ := s.Tx(id); e.Category != "Alimentação" {
			t.Fatalf("moved tx: %q", e.Category)
		}
	}
	r, err := s.Store().Recurrence(rec)
	if err != nil || r.Category != "Alimentação" {
		t.Fatalf("moved recurrence: %+v %v", r, err)
	}
	if rs, _ := s.CategoryRules(); len(rs) != 1 || rs[0].Category != "Alimentação" {
		t.Fatalf("moved rule: %+v", rs)
	}
	if _, ok, _ := s.findCategory(finance.Expense, "Padaria"); ok {
		t.Fatal("category still there")
	}

	// unused: deleted without a destination
	if _, err := s.DeleteCategory(catID(t, s, "Lazer", finance.Expense), CategoryRef{}); err != nil {
		t.Fatal(err)
	}
	// a system category in use stays; unused it can go
	fat := catID(t, s, "Fatura cartão", finance.Expense)
	if _, err := s.AddTx(TxIn{Kind: finance.Expense, Date: d("2026-11-10"), Amount: 1000, Category: CategoryRef{ID: fat}}); err != nil {
		t.Fatal(err)
	}
	_, err = s.DeleteCategory(fat, CategoryRef{Name: "Outros"})
	mustInvalid(t, err, "só pode ser excluída sem uso")
	if _, err := s.DeleteCategory(catID(t, s, "Financiamento", finance.Expense), CategoryRef{}); err != nil {
		t.Fatalf("unused system category: %v", err)
	}
}

func TestBudgetCategories(t *testing.T) {
	s := newSvc(t)
	if err := s.SetBudget(500000); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddTxs([]TxIn{
		{Kind: finance.Expense, Date: d("2026-11-10"), Amount: 10000, Category: CategoryRef{Name: "Alimentação"}, Payment: finance.Pix},
		{Kind: finance.Expense, Date: d("2026-11-11"), Amount: 40000, Category: CategoryRef{Name: "Reforma", Create: true}, Payment: finance.Pix},
		{Kind: finance.Expense, Date: d("2026-11-12"), Amount: 7000, Category: CategoryRef{Name: "Lazer"}, Payment: finance.Pix},
	}); err != nil {
		t.Fatal(err)
	}
	// Reforma starts out, everything else counts
	reforma, lazer := catID(t, s, "Reforma", finance.Expense), catID(t, s, "Lazer", finance.Expense)
	if useOf(t, s, reforma).InBudget || !useOf(t, s, lazer).InBudget {
		t.Fatal("defaults")
	}
	spent := func() int64 {
		b, err := s.Budget(0)
		if err != nil {
			t.Fatal(err)
		}
		return b.Spent
	}
	if got := spent(); got != 17000 {
		t.Fatalf("spent: %d", got)
	}
	if _, err := s.SetCategoryInBudget(lazer, false); err != nil {
		t.Fatal(err)
	}
	if got := spent(); got != 10000 {
		t.Fatalf("without Lazer: %d", got)
	}
	bd, err := s.BudgetBreakdown(0)
	if err != nil || bd.Counted() != 10000 || bd.Left() != 47000 {
		t.Fatalf("breakdown: %+v %v", bd, err)
	}
	_, err = s.SetCategoryInBudget(catID(t, s, "Salário", finance.Income), false)
	mustInvalid(t, err, "só categorias de gasto")

	// the home form sends the checked ones
	if err := s.SetBudgetCategories([]int64{reforma, lazer}); err != nil {
		t.Fatal(err)
	}
	if got := spent(); got != 47000 {
		t.Fatalf("only Reforma and Lazer: %d", got)
	}
	mustInvalid(t, s.SetBudgetCategories([]int64{catID(t, s, "Salário", finance.Income)}), "categoria inválida")
}
