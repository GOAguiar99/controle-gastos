package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"controle-gastos/internal/app"
)

type fakeBinance struct{ perms map[string]bool }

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
	p := string(mustGet(t, client, ts.URL+"/perfil/binance"))
	for _, want := range []string{"só leitura · …WXYZ", "0,015", "1.234,5", "Earn", "R$ 7.500,00", "R$ 19.845,00"} {
		if !strings.Contains(p, want) {
			t.Fatalf("page lacks %q", want)
		}
	}
	if strings.Contains(p, "s3cr3t") {
		t.Fatal("secret on the page")
	}
	if res, _ := client.PostForm(ts.URL+"/config/binance/atualizar", nil); res.StatusCode != http.StatusSeeOther ||
		!strings.Contains(res.Header.Get("Location"), url.QueryEscape("Saldos atualizados")) {
		t.Fatalf("refresh: %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	if res, _ := client.PostForm(ts.URL+"/config/binance/remover", nil); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("remove: %d", res.StatusCode)
	}
	if p := string(mustGet(t, client, ts.URL+"/perfil/binance")); !strings.Contains(p, "Conecte sua Binance") {
		t.Fatal("still configured")
	}
}

func TestCryptoQty(t *testing.T) {
	for in, want := range map[float64]string{0.015: "0,015", 1234.5: "1.234,5", 1000000: "1.000.000", 0.00000001: "0,00000001", 12: "12"} {
		if got := cryptoQty(in); got != want {
			t.Errorf("cryptoQty(%v) = %q, want %q", in, got, want)
		}
	}
}
