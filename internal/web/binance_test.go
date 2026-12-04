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

type fakeBinance struct{ perms map[string]bool }

func (f *fakeBinance) FiatFlows(context.Context, time.Time) ([]app.FiatFlow, error) {
	return []app.FiatFlow{{Kind: "deposit", Currency: "BRL", Amount: 4000}}, nil
}

func (f *fakeBinance) Permissions(context.Context) (map[string]bool, error) { return f.perms, nil }
func (f *fakeBinance) Balances(context.Context) ([]app.CryptoBalance, error) {
	return []app.CryptoBalance{{Asset: "BTC", Wallet: "spot", Amount: 0.015}, {Asset: "ETH", Wallet: "earn", Amount: 1234.5}}, nil
}
func (f *fakeBinance) Prices(context.Context) (map[string]float64, error) {
	return map[string]float64{"BTCBRL": 500000, "ETHBRL": 10}, nil
}

func TestBinanceWeb(t *testing.T) {
	ts, client, env := newTestServer(t)
	env.mustLogin(t, client, anaUser)

	// the module comes off: no tab, no page
	if p := string(mustGet(t, client, ts.URL+"/perfil")); strings.Contains(p, "/perfil/binance") {
		t.Fatal("Binance tab with the module off")
	}
	if res, _ := client.Get(ts.URL + "/perfil/binance"); res.StatusCode != http.StatusNotFound {
		t.Fatalf("Binance page off: %d", res.StatusCode)
	}
	if res, _ := client.PostForm(ts.URL+"/config/investimentos", url.Values{"enabled": {"on"}}); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("turn on: %d", res.StatusCode)
	}
	// no APP_DATA_KEY: the tab explains, no form
	if p := string(mustGet(t, client, ts.URL+"/perfil/binance")); !strings.Contains(p, "APP_DATA_KEY") || strings.Contains(p, `name="secret_key"`) {
		t.Fatal("form shown without a data key")
	}

	f := &fakeBinance{perms: map[string]bool{"enableReading": true, "enableWithdrawals": true}}
	sealer, _ := app.NewSealer(strings.Repeat("ab", 32))
	env.app.Sealer = sealer
	env.app.BinanceFactory = func(string, string) app.Binance { return f }
	if p := string(mustGet(t, client, ts.URL+"/perfil")); !strings.Contains(p, "/perfil/binance") {
		t.Fatal("no Binance tab")
	}
	if p := string(mustGet(t, client, ts.URL+"/perfil/binance")); !strings.Contains(p, "Conecte sua Binance (só leitura)") {
		t.Fatal("no form")
	}
	form := url.Values{"api_key": {"AbCdEfGh1234567890abcdWXYZ"}, "secret_key": {"s3cr3tS3CR3Ts3cr3tS3CR3T00"}}
	// a key that can withdraw is refused
	if res, _ := client.PostForm(ts.URL+"/config/binance", form); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("write key: %d", res.StatusCode)
	}
	f.perms["enableWithdrawals"] = false
	res, _ := client.PostForm(ts.URL+"/config/binance", form)
	if res.StatusCode != http.StatusSeeOther || !strings.Contains(res.Header.Get("Location"), "/perfil/binance") {
		t.Fatalf("save: %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	if p := string(mustGet(t, client, ts.URL+"/perfil/binance")); !strings.Contains(p, "só leitura · …WXYZ") || !strings.Contains(p, "/investimentos#cripto") {
		t.Fatal("Perfil doesn't show the key and the link to the balances")
	}
	// worth 19.845, invested 4.000 (deposit): +15.845 (+396,1%)
	p := string(mustGet(t, client, ts.URL+"/investimentos"))
	for _, want := range []string{"0,015", "1.234,5", "Earn", "R$ 7.500,00", "R$ 19.845,00", "R$ 4.000,00", "+R$ 15.845,00", "+396,1%"} {
		if !strings.Contains(p, want) {
			t.Fatalf("page lacks %q", want)
		}
	}
	if strings.Contains(p, "s3cr3t") {
		t.Fatal("secret on the page")
	}
	if res, _ := client.PostForm(ts.URL+"/investimentos/cripto/atualizar", nil); res.StatusCode != http.StatusSeeOther ||
		!strings.Contains(res.Header.Get("Location"), url.QueryEscape("Cripto atualizada")) {
		t.Fatalf("refresh: %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	// a manual adjustment for crypto bought elsewhere
	if res, _ := client.PostForm(ts.URL+"/investimentos/cripto/ajuste", url.Values{"adjust": {"-1.000,00"}}); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("adjust: %d", res.StatusCode)
	}
	if p := string(mustGet(t, client, ts.URL+"/investimentos")); !strings.Contains(p, "R$ 3.000,00") || !strings.Contains(p, "+R$ 16.845,00") {
		t.Fatal("adjustment not applied")
	}
	// near real time: right after a refresh nothing is stale; a couple of
	// minutes later the page asks for a refresh and it reads the prices
	if p := string(mustGet(t, client, ts.URL+"/investimentos")); !strings.Contains(p, `data-stale=""`) || !strings.Contains(p, `data-live="cripto"`) {
		t.Fatal("fresh page marked stale")
	}
	if out := refreshJSON(t, client, ts.URL, ""); out["changed"] != false || out["crypto"] != "" {
		t.Fatalf("fresh refresh: %v", out)
	}
	now := time.Date(2026, 11, 16, 12, 2, 0, 0, time.UTC)
	env.app.SetClock(func() time.Time { return now })
	if p := string(mustGet(t, client, ts.URL+"/investimentos")); !strings.Contains(p, `data-stale="1"`) {
		t.Fatal("stale page not marked")
	}
	if out := refreshJSON(t, client, ts.URL, ""); out["changed"] != true || out["crypto"] != "prices" || out["error"] != "" {
		t.Fatalf("stale refresh: %v", out)
	}
	if out := refreshJSON(t, client, ts.URL, "1"); out["crypto"] != "balances" {
		t.Fatalf("forced refresh: %v", out)
	}
	if res, _ := client.PostForm(ts.URL+"/config/binance/remover", nil); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("remove: %d", res.StatusCode)
	}
	if p := string(mustGet(t, client, ts.URL+"/perfil/binance")); !strings.Contains(p, "Conecte sua Binance") {
		t.Fatal("still configured")
	}
}

func refreshJSON(t *testing.T, client *http.Client, base, force string) map[string]any {
	t.Helper()
	res, err := client.PostForm(base+"/investimentos/atualizar", url.Values{"force": {force}})
	if err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("refresh: %v %v", res, err)
	}
	defer res.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestCryptoQty(t *testing.T) {
	for in, want := range map[float64]string{0.015: "0,015", 1234.5: "1.234,5", 1000000: "1.000.000", 0.00000001: "0,00000001", 12: "12"} {
		if got := cryptoQty(in); got != want {
			t.Errorf("cryptoQty(%v) = %q, want %q", in, got, want)
		}
	}
}

func TestInvestmentsWeb(t *testing.T) {
	ts, client, env := newTestServer(t)
	env.mustLogin(t, client, anaUser)

	// off by default: the simple app, no menu, no link, no page
	if p := string(mustGet(t, client, ts.URL+"/")); strings.Contains(p, `href="/investimentos"`) || strings.Contains(p, "Patrimônio") {
		t.Fatal("Investimentos shown with the module off")
	}
	if res, _ := client.Get(ts.URL + "/investimentos"); res.StatusCode != http.StatusNotFound {
		t.Fatalf("page off: %d", res.StatusCode)
	}
	if p := string(mustGet(t, client, ts.URL+"/perfil/preferencias")); !strings.Contains(p, "Usar o módulo de investimentos") {
		t.Fatal("no toggle in Preferências")
	}
	if res, _ := client.PostForm(ts.URL+"/config/investimentos", url.Values{"enabled": {"on"}}); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("turn on: %d", res.StatusCode)
	}
	// on: "Caixa hoje" on the home page leads to Investimentos
	if p := string(mustGet(t, client, ts.URL+"/")); !strings.Contains(p, `href="/investimentos"`) {
		t.Fatal("home doesn't link to Investimentos")
	}
	p := string(mustGet(t, client, ts.URL+"/investimentos"))
	if !strings.Contains(p, "Nenhum bem cadastrado") || !strings.Contains(p, "APP_DATA_KEY") {
		t.Fatal("empty page")
	}
	res, _ := client.PostForm(ts.URL+"/investimentos/bens", url.Values{"name": {"Apartamento"}, "value": {"500.000,00"},
		"value_date": {env.app.Today().AddDate(-1, 0, 0).Format("2006-01-02")}, "appreciation": {"10"}})
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("save asset: %d", res.StatusCode)
	}
	p = string(mustGet(t, client, ts.URL+"/investimentos"))
	if !strings.Contains(p, "Apartamento") || !strings.Contains(p, "10% a.a.") || !strings.Contains(p, "R$ 550.0") {
		t.Fatal("asset not shown with its appreciation")
	}
	// the home page shows the net worth next to the cash
	if h := string(mustGet(t, client, ts.URL+"/")); !strings.Contains(h, "Patrimônio") || !strings.Contains(h, "R$ 550.0") {
		t.Fatal("net worth not on the home page")
	}
	if res, _ := client.PostForm(ts.URL+"/investimentos/bens", url.Values{"name": {"X"}, "value": {"abc"}, "value_date": {"2026-01-01"}}); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad value: %d", res.StatusCode)
	}
	if res, _ := client.PostForm(ts.URL+"/investimentos/bens/1/excluir", nil); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("delete: %d", res.StatusCode)
	}
	if p := string(mustGet(t, client, ts.URL+"/investimentos")); !strings.Contains(p, "Nenhum bem cadastrado") {
		t.Fatal("asset still listed")
	}
	// off again (unchecked box): back to the simple home
	if res, _ := client.PostForm(ts.URL+"/config/investimentos", url.Values{}); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("turn off: %d", res.StatusCode)
	}
	if p := string(mustGet(t, client, ts.URL+"/")); strings.Contains(p, `href="/investimentos"`) {
		t.Fatal("link after turning off")
	}
}

func TestNetWorthWeb(t *testing.T) {
	ts, client, env := newTestServer(t)
	env.mustLogin(t, client, anaUser)
	if res, _ := client.Get(ts.URL + "/investimentos?ver=analise"); res.StatusCode != http.StatusNotFound {
		t.Fatalf("module off: %d", res.StatusCode)
	}
	client.PostForm(ts.URL+"/config/investimentos", url.Values{"enabled": {"on"}})
	client.PostForm(ts.URL+"/investimentos/bens", url.Values{"name": {"Apartamento"}, "value": {"500.000,00"},
		"value_date": {env.app.Today().AddDate(-1, 0, 0).Format("2006-01-02")}, "appreciation": {"10"}})
	if p := string(mustGet(t, client, ts.URL+"/investimentos")); !strings.Contains(p, `href="/investimentos?ver=analise"`) {
		t.Fatal("no Analisar button")
	}
	p := string(mustGet(t, client, ts.URL+"/investimentos?ver=analise"))
	for _, want := range []string{"Análise do patrimônio", "Fechar análise", `periodo=12m" class="on"`, `id="nw-data"`, "Ponto a ponto", ">hoje<"} {
		if !strings.Contains(p, want) {
			t.Fatalf("analysis page lacks %q", want)
		}
	}
	for _, per := range []string{"1m", "3m", "6m", "total"} {
		if p := string(mustGet(t, client, ts.URL+"/investimentos?ver=analise&periodo="+per)); !strings.Contains(p, `periodo=`+per+`" class="on"`) {
			t.Fatalf("period %s not selected", per)
		}
	}
	if res, _ := client.Get(ts.URL + "/investimentos?ver=analise&periodo=2y"); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad period: %d", res.StatusCode)
	}
}
