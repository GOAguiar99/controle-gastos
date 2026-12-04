package mcpserver

import (
	"context"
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
	return []app.CryptoBalance{{Asset: "BTC", Wallet: "spot", Amount: 0.01}, {Asset: "USDT", Wallet: "funding", Amount: 100}}, nil
}
func (f *fakeBinance) Prices(context.Context) (map[string]float64, error) {
	return map[string]float64{"BTCBRL": 500000, "USDTBRL": 5.5}, nil
}

func TestBinanceTools(t *testing.T) {
	cs, svc := connect(t)
	if msg := call(t, cs, "get_crypto_balances", nil, nil, true); !strings.Contains(msg, "desativado") {
		t.Fatalf("module off: %s", msg)
	}
	var m msgOut
	call(t, cs, "set_investments_module", map[string]any{"enabled": true}, &m, false)
	if !svc.InvestmentsEnabled() || !strings.Contains(m.Message, "ligado") {
		t.Fatalf("turn on: %+v", m)
	}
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
	if !out.HasBasis || out.BasisCents != 400000 || out.GainCents != 155000 || out.GainPct != 38.75 {
		t.Fatalf("gain: %+v", out)
	}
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

	// get_investments refreshes what is stale first: two minutes later, the
	// prices (stored_only skips it)
	var inv investmentsOut
	call(t, cs, "get_investments", nil, &inv, false)
	if inv.Refreshed.Crypto != "" || inv.Crypto.PricedAt == "" {
		t.Fatalf("fresh: %+v", inv.Refreshed)
	}
	svc.SetClock(func() time.Time { return time.Date(2026, 11, 16, 12, 2, 0, 0, time.UTC) })
	call(t, cs, "get_investments", map[string]any{"stored_only": true}, &inv, false)
	if inv.Refreshed.Crypto != "" {
		t.Fatalf("stored_only refreshed: %+v", inv.Refreshed)
	}
	call(t, cs, "get_investments", nil, &inv, false)
	if inv.Refreshed.Crypto != "prices" || inv.Refreshed.Error != "" || inv.Crypto.PricedAt != "2026-11-16T12:02:00Z" || inv.Crypto.TotalCents != 555000 {
		t.Fatalf("stale: %+v %+v", inv.Refreshed, inv.Crypto)
	}
}

func TestInvestmentTools(t *testing.T) {
	cs, svc := connect(t)
	if msg := call(t, cs, "get_investments", nil, nil, true); !strings.Contains(msg, "set_investments_module") {
		t.Fatalf("module off: %s", msg)
	}
	svc.SetInvestmentsEnabled(true)
	var inv investmentsOut
	call(t, cs, "get_investments", nil, &inv, false)
	if inv.TotalCents != 0 || len(inv.Assets) != 0 || inv.Crypto.Configured {
		t.Fatalf("empty: %+v", inv)
	}
	if msg := call(t, cs, "set_crypto_adjustment", map[string]any{"amount": 100}, nil, true); !strings.Contains(msg, "Perfil → Binance") {
		t.Fatalf("adjust without key: %s", msg)
	}
	var id idOut
	call(t, cs, "save_asset", map[string]any{"name": "Apartamento", "value": 500000, "value_date": "2025-11-16", "appreciation_pct": 10}, &id, false)
	if msg := call(t, cs, "save_asset", map[string]any{"name": "Carro", "value": 1, "value_date": "2030-01-01"}, nil, true); !strings.Contains(msg, "futuro") {
		t.Fatalf("future: %s", msg)
	}
	call(t, cs, "get_investments", nil, &inv, false)
	// one year at 10%: R$ 550 mil
	if len(inv.Assets) != 1 || inv.Assets[0].AmountCents != 55000000 || inv.AssetsCents != 55000000 || inv.TotalCents != 55000000 {
		t.Fatalf("assets: %+v", inv)
	}

	f := &fakeBinance{perms: map[string]bool{"enableReading": true}}
	sealer, _ := app.NewSealer(strings.Repeat("ab", 32))
	svc.SetBinanceAccess(func(string, string) app.Binance { return f }, sealer)
	if _, err := svc.SaveBinanceKey("AbCdEfGh1234567890abcdWXYZ", "s3cr3tS3CR3Ts3cr3tS3CR3T00"); err != nil {
		t.Fatal(err)
	}
	var c cryptoOut
	call(t, cs, "set_crypto_adjustment", map[string]any{"amount": 1550}, &c, false)
	if c.BasisCents != 555000 || c.GainCents != 0 || c.AdjustCents != 155000 {
		t.Fatalf("adjust: %+v", c)
	}
	call(t, cs, "get_investments", nil, &inv, false)
	if inv.Crypto.TotalCents != 555000 || inv.TotalCents != 55555000 {
		t.Fatalf("with crypto: %+v", inv)
	}
	var m msgOut
	call(t, cs, "delete_asset", map[string]any{"id": id.ID}, &m, false)
	if m.Message != "Apartamento excluído" {
		t.Fatalf("delete: %+v", m)
	}
}

func TestNetWorthTool(t *testing.T) {
	cs, svc := connect(t)
	if msg := call(t, cs, "get_networth_history", nil, nil, true); !strings.Contains(msg, "desativado") {
		t.Fatalf("module off: %s", msg)
	}
	svc.SetInvestmentsEnabled(true)
	if _, err := svc.SetCash(svc.Today().AddDate(0, -2, 0), 100000, ""); err != nil {
		t.Fatal(err)
	}
	var out networthOut
	call(t, cs, "get_networth_history", map[string]any{"period": "6m"}, &out, false)
	n := len(out.Points)
	if out.Period != "6m" || n < 2 || out.Points[n-1].Label != "hoje" || out.Points[n-1].Total.Cents != 100000 || out.Points[0].CryptoKnown {
		t.Fatalf("history: %+v", out)
	}
	call(t, cs, "get_networth_history", map[string]any{"period": "5y"}, nil, true)
}
