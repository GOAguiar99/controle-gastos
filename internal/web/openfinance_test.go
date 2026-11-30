package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"controle-gastos/internal/app"
)

type fakeOF struct{ tokens []string }

func (f *fakeOF) ClientUserID(int64) string { return "cg-test" }
func (f *fakeOF) ConnectToken(_ context.Context, cu, item string) (string, error) {
	f.tokens = append(f.tokens, cu+"|"+item)
	return "tok-123", nil
}
func (f *fakeOF) Item(_ context.Context, id string) (app.OFItem, error) {
	it := app.OFItem{ID: id, Status: "UPDATED", ClientUserID: "cg-test"}
	it.Connector.Name = "Itaú"
	return it, nil
}
func (f *fakeOF) Accounts(context.Context, string) ([]app.OFAccount, error) {
	return []app.OFAccount{{ID: "acc", Type: "BANK"}}, nil
}
func (f *fakeOF) Transactions(context.Context, string, time.Time) ([]app.OFTransaction, error) {
	return []app.OFTransaction{{ID: "9", Date: "2026-11-12T12:00:00Z", Type: "DEBIT", Amount: -12.5, Description: "Café", Status: "POSTED"}}, nil
}
func (f *fakeOF) DeleteItem(context.Context, string) error { return nil }

func TestOpenFinanceWeb(t *testing.T) {
	ts, client, env := newTestServer(t)
	env.mustLogin(t, client, anaUser)

	// off: no tab, no page
	if p := string(mustGet(t, client, ts.URL+"/perfil")); strings.Contains(p, "/perfil/open-finance") {
		t.Fatal("tab shown without Pluggy configured")
	}
	if res, _ := client.Get(ts.URL + "/perfil/open-finance"); res.StatusCode != http.StatusNotFound {
		t.Fatalf("page when off: %d", res.StatusCode)
	}

	f := &fakeOF{}
	env.app.OpenFinance = f
	res, err := client.Get(ts.URL + "/perfil/open-finance")
	if err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("page: %v %v", res.StatusCode, err)
	}
	csp := res.Header.Get("Content-Security-Policy")
	if !strings.Contains(csp, "script-src 'self' https://cdn.pluggy.ai") || !strings.Contains(csp, "frame-src https://connect.pluggy.ai") || !strings.Contains(csp, "frame-ancestors 'none'") {
		t.Fatalf("csp: %s", csp)
	}
	// other pages keep the strict policy
	if r2, _ := client.Get(ts.URL + "/perfil"); strings.Contains(r2.Header.Get("Content-Security-Policy"), "pluggy") {
		t.Fatal("Pluggy allowed outside the Open Finance tab")
	}

	res, err = client.PostForm(ts.URL+"/config/open-finance/token", nil)
	if err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("token: %v %v", res.StatusCode, err)
	}
	var tok map[string]string
	json.NewDecoder(res.Body).Decode(&tok)
	if tok["token"] != "tok-123" || f.tokens[0] != "cg-test|" {
		t.Fatalf("token: %v %v", tok, f.tokens)
	}

	// no date: all history; connecting leads to the review, nothing imported yet
	res, _ = client.PostForm(ts.URL+"/config/open-finance", url.Values{"item_id": {"item-0000001"}, "import_from": {""}})
	if res.StatusCode != http.StatusSeeOther || res.Header.Get("Location") != "/perfil/open-finance/1/revisar" {
		t.Fatalf("link: %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	p := string(mustGet(t, client, ts.URL+"/perfil/open-finance"))
	if !strings.Contains(p, "Itaú") || !strings.Contains(p, "todo o histórico") || !strings.Contains(p, "Revisar e importar") ||
		!strings.Contains(p, `data-of-item="item-0000001"`) || !strings.Contains(p, "só cartão") || !strings.Contains(p, "Incluir conta") {
		t.Fatal("connection not listed as waiting for review, cards only")
	}
	// cards only by default: the account's café is not even offered
	if rv := string(mustGet(t, client, ts.URL+"/perfil/open-finance/1/revisar")); strings.Contains(rv, "Café") {
		t.Fatal("account row offered with the account off")
	}
	res, _ = client.PostForm(ts.URL+"/config/open-finance/1/conta", url.Values{"on": {"1"}})
	if res.StatusCode != http.StatusSeeOther || res.Header.Get("Location") != "/perfil/open-finance/1/revisar" {
		t.Fatalf("include account: %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	if g := string(mustGet(t, client, ts.URL+"/gastos?m=2026-11")); strings.Contains(g, "Café") {
		t.Fatal("imported before the review")
	}
	rv := string(mustGet(t, client, ts.URL+"/perfil/open-finance/1/revisar"))
	if !strings.Contains(rv, "Revisar importação") || !strings.Contains(rv, "Café") || !strings.Contains(rv, "Importar 1 novo") ||
		!strings.Contains(rv, `name="exclude" value="pluggy:9"`) {
		t.Fatal("review page")
	}
	res, _ = client.PostForm(ts.URL+"/config/open-finance/1/importar", nil)
	if res.StatusCode != http.StatusSeeOther || !strings.Contains(res.Header.Get("Location"), url.QueryEscape("1 lançamento novo")) {
		t.Fatalf("import: %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	if g := string(mustGet(t, client, ts.URL+"/gastos?m=2026-11")); !strings.Contains(g, "Café") {
		t.Fatal("imported transaction missing from Gastos")
	}
	res, _ = client.PostForm(ts.URL+"/config/open-finance/sincronizar", nil)
	if !strings.Contains(res.Header.Get("Location"), url.QueryEscape("nenhum lançamento novo")) {
		t.Fatalf("resync: %s", res.Header.Get("Location"))
	}
	if res, _ = client.PostForm(ts.URL+"/config/open-finance", url.Values{"item_id": {"x"}}); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad item: %d", res.StatusCode)
	}
	res, _ = client.PostForm(ts.URL+"/config/open-finance/1/remover", nil)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("unlink: %d", res.StatusCode)
	}
	if p := string(mustGet(t, client, ts.URL+"/perfil/open-finance")); strings.Contains(p, "Sincronizar agora") {
		t.Fatal("still listed after unlink")
	}
}
