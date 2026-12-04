package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// Gastos lists the month by category (count, amount, share, 6-month average)
// and a click on a category narrows the list to it.
func TestGastosByCategory(t *testing.T) {
	ts, client, env := newTestServer(t)
	env.mustLogin(t, client, anaUser)
	add := func(date, amount, cat, desc string) {
		t.Helper()
		res, err := client.PostForm(ts.URL+"/lancamentos", url.Values{"kind": {"expense"}, "date": {date}, "amount": {amount},
			"new_category": {cat}, "payment_method": {"pix"}, "description": {desc}})
		if err != nil || res.StatusCode != http.StatusSeeOther {
			t.Fatalf("POST %s: %v %v", desc, res.StatusCode, err)
		}
	}
	add("2026-09-10", "100,00", "Mercado", "Feira setembro")
	add("2026-10-10", "300,00", "Mercado", "Feira outubro")
	add("2026-11-05", "120,00", "Mercado", "Feira novembro")
	add("2026-11-06", "80,00", "Lazer", "Cinema")

	page := string(mustGet(t, client, ts.URL+"/gastos?mes=2026-11"))
	for _, want := range []string{
		`class="bars cat-share"`,
		`Mercado <small class="muted">(1)</small>`,
		`<small class="muted">60,0%</small>`, `<small class="muted">40,0%</small>`,
		`média 6m <span class="money"><span>R$ 200,00</span></span>`, // (100 + 300) / 2 months with data
		`class="avg-tick"`,
		`média mensal de mai/2026 a out/2026 (2 meses com lançamentos)`,
		`/gastos?mes=2026-11&cat=Mercado#lancamentos`,
		"Feira novembro", "Cinema",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("Gastos misses %q", want)
		}
	}
	if strings.Count(page, "média 6m <") != 1 { // Lazer has no history
		t.Errorf("only Mercado has an average")
	}

	// the click: only Lazer, the month arrows keep the category, a link clears it
	only := string(mustGet(t, client, ts.URL+"/gastos?mes=2026-11&cat=Lazer"))
	if !strings.Contains(only, "Cinema") || strings.Contains(only, "Feira novembro") {
		t.Error("filter by category")
	}
	for _, want := range []string{`bar-filter on" href="/gastos?mes=2026-11&cat=Lazer`, `1 de 2`, `/gastos?cat=Lazer&amp;mes=2026-10`, `href="/gastos?mes=2026-11#lancamentos">limpar`} {
		if !strings.Contains(only, want) {
			t.Errorf("filtered page misses %q", want)
		}
	}
	// the home page marks the same average (one rule for every screen)
	home := string(mustGet(t, client, ts.URL+"/?mes=2026-11"))
	for _, want := range []string{`title="Média de mai/2026 a out/2026: `, `média 6m: média mensal de mai/2026 a out/2026 (2 meses com lançamentos)`} {
		if !strings.Contains(home, want) {
			t.Errorf("Início misses %q", want)
		}
	}
	if i := strings.Index(home, `title="Média de mai/2026 a out/2026: `); i >= 0 && !strings.Contains(home[i:i+120], "200,00") {
		t.Errorf("Início average: %s", home[i:i+120])
	}
	// the Análise tab shows the same bars
	if an := string(mustGet(t, client, ts.URL+"/gastos?mes=2026-11&ver=analise")); !strings.Contains(an, `média 6m <span class="money"><span>R$ 200,00`) {
		t.Error("análise misses the average")
	}
}
