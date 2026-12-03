package app

import (
	"strings"
	"testing"
	"time"

	"controle-gastos/internal/db"
	"controle-gastos/internal/db/dbtest"
)

func TestAssetsAndInvestments(t *testing.T) {
	f := &fakeBinance{perms: readOnlyPerms(), bals: []CryptoBalance{{"BTC", "spot", 0.01}},
		prices: map[string]float64{"BTCBRL": 500000}}
	s := binanceService(t, f)
	day := func(v string) time.Time { d, _ := time.Parse("2006-01-02", v); return d }

	bad := []db.Asset{
		{Name: "", Value: 100, ValueDate: day("2025-12-03")},
		{Name: "Casa", Value: 0, ValueDate: day("2025-12-03")},
		{Name: "Casa", Value: 100, ValueDate: day("2027-01-01")}, // future
		{Name: "Casa", Value: 100, ValueDate: day("2025-12-03"), AppreciationPct: 150},
		{ID: 999, Name: "Casa", Value: 100, ValueDate: day("2025-12-03")}, // unknown id
	}
	for _, a := range bad {
		if _, err := s.SaveAsset(a); !IsValidation(err) {
			t.Fatalf("%+v accepted: %v", a, err)
		}
	}
	// one year ago at 10% a year; a car losing 20% a year
	apt, err := s.SaveAsset(db.Asset{Name: " Apartamento ", Value: 50000000, ValueDate: day("2025-12-03"), AppreciationPct: 10})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveAsset(db.Asset{Name: "Carro", Value: 10000000, ValueDate: day("2025-12-03"), AppreciationPct: -20}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveAsset(db.Asset{Name: "apartamento", Value: 1, ValueDate: day("2025-12-03")}); err == nil || !strings.Contains(err.Error(), "já existe") {
		t.Fatalf("duplicate name: %v", err)
	}
	if _, err := s.SetCash(day("2026-12-03"), 2000000, ""); err != nil { // R$ 20 mil
		t.Fatal(err)
	}
	if _, err := s.SaveBinanceKey(testBNKey, testBNSecret); err != nil { // R$ 5 mil
		t.Fatal(err)
	}

	inv, err := s.Investments()
	if err != nil {
		t.Fatal(err)
	}
	if len(inv.Assets) != 2 || inv.Assets[0].Name != "Apartamento" || inv.Assets[0].Estimated != 55000000 || inv.Assets[1].Estimated != 8000000 {
		t.Fatalf("assets: %+v", inv.Assets)
	}
	if inv.Cash != 2000000 || inv.Crypto.TotalCents != 500000 || inv.AssetsTotal != 63000000 || inv.Total != 65500000 {
		t.Fatalf("totals: cash %d crypto %d assets %d total %d", inv.Cash, inv.Crypto.TotalCents, inv.AssetsTotal, inv.Total)
	}
	if nc, err := s.NonCashTotal(); err != nil || nc != 63500000 {
		t.Fatalf("non-cash: %d %v", nc, err)
	}
	// the assets never touch the cash projection
	cf, _ := s.CashProjection(12, "")
	if cf.Current != 2000000 {
		t.Fatalf("cash changed: %d", cf.Current)
	}

	// update in place, then delete
	if _, err := s.SaveAsset(db.Asset{ID: apt, Name: "Apartamento", Value: 60000000, ValueDate: day("2026-12-03")}); err != nil {
		t.Fatal(err)
	}
	if inv, _ = s.Investments(); inv.Assets[0].Estimated != 60000000 {
		t.Fatalf("updated: %+v", inv.Assets[0])
	}
	if a, err := s.DeleteAsset(apt); err != nil || a.Name != "Apartamento" {
		t.Fatalf("delete: %+v %v", a, err)
	}
	if _, err := s.DeleteAsset(apt); !IsValidation(err) {
		t.Fatalf("delete twice: %v", err)
	}
}

// The module comes off: the app stays simple (just the cash), every
// investment operation says so, and turning it off keeps what was saved.
func TestInvestmentsModuleOff(t *testing.T) {
	f := &fakeBinance{perms: readOnlyPerms(), bals: []CryptoBalance{{"BTC", "spot", 0.01}}, prices: map[string]float64{"BTCBRL": 500000}}
	s := binanceService(t, f)
	if _, err := s.SaveAsset(db.Asset{Name: "Casa", Value: 100, ValueDate: s.Today()}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveBinanceKey(testBNKey, testBNSecret); err != nil {
		t.Fatal(err)
	}
	if err := s.SetInvestmentsEnabled(false); err != nil {
		t.Fatal(err)
	}
	if s.InvestmentsEnabled() {
		t.Fatal("still on")
	}
	calls := map[string]func() error{
		"Investments": func() error { _, err := s.Investments(); return err },
		"SaveAsset": func() error {
			_, err := s.SaveAsset(db.Asset{Name: "Carro", Value: 1, ValueDate: s.Today()})
			return err
		},
		"DeleteAsset":         func() error { _, err := s.DeleteAsset(1); return err },
		"Binance":             func() error { _, err := s.Binance(); return err },
		"SaveBinanceKey":      func() error { _, err := s.SaveBinanceKey(testBNKey, testBNSecret); return err },
		"RefreshBinance":      func() error { _, err := s.RefreshBinance(); return err },
		"SetCryptoAdjustment": func() error { _, err := s.SetCryptoAdjustment(1); return err },
	}
	for name, call := range calls {
		if err := call(); !IsValidation(err) || !strings.Contains(err.Error(), "desativado") {
			t.Errorf("%s with the module off: %v", name, err)
		}
	}
	if nc, err := s.NonCashTotal(); err != nil || nc != 0 {
		t.Fatalf("non-cash off: %d %v", nc, err)
	}
	// a stored secret can always be removed
	if err := s.DeleteBinanceKey(); err != nil {
		t.Fatal(err)
	}
	// on again: the asset is still there
	s.SetInvestmentsEnabled(true)
	if inv, err := s.Investments(); err != nil || len(inv.Assets) != 1 || inv.Crypto.Configured {
		t.Fatalf("back on: %+v %v", inv, err)
	}
}

func TestInvestmentsModuleDefaultOff(t *testing.T) {
	if s := New(dbtest.Ledger(t), time.UTC); s.InvestmentsEnabled() {
		t.Fatal("module on by default")
	}
}
