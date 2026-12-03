package mcpserver

import (
	"strings"
	"testing"
)

func TestCategoryTools(t *testing.T) {
	cs, _ := connect(t)
	tl, err := cs.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	ann := map[string]bool{}
	for _, tool := range tl.Tools {
		if a := tool.Annotations; a != nil && a.DestructiveHint != nil {
			ann[tool.Name] = *a.DestructiveHint
		}
	}
	if !ann["delete_category"] || ann["rename_category"] || ann["set_category_budget"] {
		t.Fatalf("annotations: delete %v rename %v budget %v", ann["delete_category"], ann["rename_category"], ann["set_category_budget"])
	}

	call(t, cs, "add_transactions", map[string]any{"items": []any{
		map[string]any{"kind": "expense", "date": "2026-11-10", "amount": 20, "category": "Padaria", "create_category": true, "payment_method": "pix"},
	}}, nil, false)
	call(t, cs, "remember_category", map[string]any{"merchant": "Padaria do Zé", "category": "Padaria"}, nil, false)

	var list categoriesOut
	call(t, cs, "list_categories", map[string]any{"kind": "expense"}, &list, false)
	byName := map[string]categoryOut{}
	for _, c := range list.Categories {
		byName[c.Name] = c
	}
	pad := byName["Padaria"]
	if pad.Transactions != 1 || pad.Rules != 1 || pad.InBudget == nil || !*pad.InBudget || !byName["Fatura cartão"].System {
		t.Fatalf("list: %+v / %+v", pad, byName["Fatura cartão"])
	}

	var ren categoryResult
	call(t, cs, "rename_category", map[string]any{"id": pad.ID, "name": "Padoca"}, &ren, false)
	if ren.Category.Name != "Padoca" || ren.Category.Transactions != 1 {
		t.Fatalf("rename: %+v", ren)
	}
	if msg := call(t, cs, "rename_category", map[string]any{"id": pad.ID, "name": "Lazer"}, nil, true); !strings.Contains(msg, "já existe") {
		t.Fatalf("rename to existing: %s", msg)
	}

	var bud categoryResult
	call(t, cs, "set_category_budget", map[string]any{"id": pad.ID, "in_budget": false}, &bud, false)
	if bud.Category.InBudget == nil || *bud.Category.InBudget {
		t.Fatalf("budget: %+v", bud)
	}

	if msg := call(t, cs, "delete_category", map[string]any{"id": pad.ID}, nil, true); !strings.Contains(msg, "escolha para qual categoria") {
		t.Fatalf("delete in use: %s", msg)
	}
	var del deleteCategoryOut
	call(t, cs, "delete_category", map[string]any{"id": pad.ID, "move_to": "Alimentação"}, &del, false)
	if del.Deleted != "Padoca" || del.MovedTo != "Alimentação" || del.Transactions != 1 || del.Rules != 1 {
		t.Fatalf("delete: %+v", del)
	}
	var del2 deleteCategoryOut
	call(t, cs, "delete_category", map[string]any{"id": byName["Lazer"].ID}, &del2, false)
	if del2.Deleted != "Lazer" || del2.MovedTo != "" {
		t.Fatalf("delete unused: %+v", del2)
	}
}
