package web

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// catIDOnPage finds a category's id on the Categorias tab.
func catIDOnPage(t *testing.T, page, name string) string {
	t.Helper()
	m := regexp.MustCompile(`(?s)<strong>` + regexp.QuoteMeta(name) + `</strong>.*?/config/categorias/(\d+)/`).FindStringSubmatch(page)
	if m == nil {
		t.Fatalf("category %q not on the page", name)
	}
	return m[1]
}

func post(t *testing.T, c *http.Client, u string, v url.Values, want int) *http.Response {
	t.Helper()
	res, err := c.PostForm(u, v)
	if err != nil || res.StatusCode != want {
		t.Fatalf("POST %s: %v %v (want %d)", u, res.StatusCode, err, want)
	}
	return res
}

// Categorias: create, rename, merge (delete moving the use) and choose which count in the budget.
func TestCategoriesWeb(t *testing.T) {
	ts, client, env := newTestServer(t)
	env.mustLogin(t, client, anaUser)
	cats := ts.URL + "/perfil/categorias"

	post(t, client, ts.URL+"/config/categorias", url.Values{"kind": {"expense"}, "name": {"Padaria"}}, http.StatusSeeOther)
	post(t, client, ts.URL+"/lancamentos", url.Values{"kind": {"expense"}, "date": {"2026-11-10"}, "amount": {"12,00"},
		"new_category": {"Padaria"}, "payment_method": {"pix"}, "description": {"Pão"}}, http.StatusSeeOther)

	page := string(mustGet(t, client, cats))
	for _, want := range []string{"Categorias de gasto", "Fontes de receita", "1 lançamento", "Mover e excluir", ">do app<"} {
		if !strings.Contains(page, want) {
			t.Errorf("categorias page misses %q", want)
		}
	}
	pid := catIDOnPage(t, page, "Padaria")

	res := post(t, client, ts.URL+"/config/categorias/"+pid+"/renomear", url.Values{"name": {"Padoca"}}, http.StatusSeeOther)
	if loc := res.Header.Get("Location"); !strings.HasPrefix(loc, "/perfil/categorias") {
		t.Errorf("rename goes back to %s", loc)
	}
	post(t, client, ts.URL+"/config/categorias/"+pid+"/renomear", url.Values{"name": {"Alimentação"}}, http.StatusBadRequest)
	// in use: deleting needs a destination
	post(t, client, ts.URL+"/config/categorias/"+pid+"/excluir", nil, http.StatusBadRequest)

	page = string(mustGet(t, client, cats))
	food := catIDOnPage(t, page, "Alimentação")
	post(t, client, ts.URL+"/config/categorias/"+pid+"/excluir", url.Values{"into": {food}}, http.StatusSeeOther)
	page = string(mustGet(t, client, cats))
	if strings.Contains(page, "<strong>Padoca</strong>") || !strings.Contains(page, "1 lançamento") {
		t.Fatal("Padoca should be merged into Alimentação")
	}

	// the budget: Como calculamos lists every expense category, checked by default
	post(t, client, ts.URL+"/config/orcamento", url.Values{"budget": {"1.000,00"}, "back": {"/"}}, http.StatusSeeOther)
	dash := string(mustGet(t, client, ts.URL+"/"))
	if !strings.Contains(dash, "Como calculamos") || !strings.Contains(dash, `name="in" value="`+food+`" checked`) {
		t.Fatal("home misses the budget categories")
	}
	if !strings.Contains(dash, "gasto "+string(brl(1200))) {
		t.Fatal("Alimentação counts")
	}
	// uncheck everything but Lazer: Alimentação leaves the budget
	lazer := catIDOnPage(t, page, "Lazer")
	post(t, client, ts.URL+"/orcamento/categorias", url.Values{"in": {lazer}}, http.StatusSeeOther)
	dash = string(mustGet(t, client, ts.URL+"/"))
	if !strings.Contains(dash, "gasto "+string(brl(0))) || strings.Contains(dash, `name="in" value="`+food+`" checked`) {
		t.Fatal("Alimentação should be out of the budget")
	}
	// and back from the Categorias tab
	post(t, client, ts.URL+"/config/categorias/"+food+"/orcamento", url.Values{"in_budget": {"1"}}, http.StatusSeeOther)
	if dash = string(mustGet(t, client, ts.URL+"/")); !strings.Contains(dash, "gasto "+string(brl(1200))) {
		t.Fatal("Alimentação counts again")
	}
	post(t, client, ts.URL+"/orcamento/categorias", url.Values{"in": {"abc"}}, http.StatusBadRequest)
}
