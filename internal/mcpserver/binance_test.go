package mcpserver

import (
	"context"
	"strings"
	"testing"

	"controle-gastos/internal/app"
)

type fakeBinance struct{ perms map[string]bool }

func (f *fakeBinance) Permissions(context.Context) (map[string]bool, error) { return f.perms, nil }
func (f *fakeBinance) Balances(context.Context) ([]app.CryptoBalance, error) {
	return []app.CryptoBalance{{Asset: "BTC", Wallet: "spot", Amount: 0.01}, {Asset: "USDT", Wallet: "funding", Amount: 100}}, nil
}
func (f *fakeBinance) Prices(context.Context) (map[string]float64, error) {
	return map[string]float64{"BTCBRL": 500000, "USDTBRL": 5.5}, nil
}

func TestBinanceTools(t *testing.T) {
	cs, svc := connect(t)
	var out cryptoOut
	call(t, cs, "get_crypto_balances", nil, &out, false)
	if out.Configured || len(out.Holdings) != 0 {
		t.Fatalf("empty: %+v", out)
	}
	if msg := call(t, cs, "refresh_binance", nil, nil, true); !strings.Contains(msg, "Perfil → Binance") {
		t.Fatalf("refresh without key: %s", msg)
	}

	f := &fakeBinance{perms: map[string]bool{"enableReading": true}}
	sealer, _ := app.NewSealer(strings.Repeat("ab", 32))
	svc.SetBinanceAccess(func(string, string) app.Binance { return f }, sealer)
	if _, err := svc.SaveBinanceKey("AbCdEfGh1234567890abcdWXYZ", "s3cr3tS3CR3Ts3cr3tS3CR3T00"); err != nil {
		t.Fatal(err)
	}
	call(t, cs, "get_crypto_balances", nil, &out, false)
	if !out.Configured || out.TotalCents != 555000 || out.TotalBRL != "R$ 5.550,00" || len(out.Holdings) != 2 ||
		out.Holdings[0].Asset != "BTC" || out.Holdings[0].AmountCents != 500000 || out.Holdings[1].Wallet != "funding" || out.SyncedAt == "" {
		t.Fatalf("balances: %+v", out)
	}

	// the key gains trading rights: refresh refuses and drops the balances
	f.perms["enableSpotAndMarginTrading"] = true
	if msg := call(t, cs, "refresh_binance", nil, nil, true); !strings.Contains(msg, "só de leitura") {
		t.Fatalf("write key: %s", msg)
	}
	call(t, cs, "get_crypto_balances", nil, &out, false)
	if out.TotalCents != 0 || len(out.Holdings) != 0 || !strings.Contains(out.Error, "só de leitura") {
		t.Fatalf("after write key: %+v", out)
	}
	f.perms["enableSpotAndMarginTrading"] = false
	out = cryptoOut{}
	call(t, cs, "refresh_binance", nil, &out, false)
	if out.TotalCents != 555000 || out.Error != "" {
		t.Fatalf("refresh: %+v", out)
	}
}
