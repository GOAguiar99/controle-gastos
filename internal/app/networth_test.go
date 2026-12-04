package app

import (
	"testing"
	"time"

	"controle-gastos/internal/db"
	"controle-gastos/internal/finance"
)

func TestNetWorthHistory(t *testing.T) {
	f := &fakeBinance{perms: readOnlyPerms(), bals: []CryptoBalance{{"BTC", "spot", 0.01}},
		prices: map[string]float64{"BTCBRL": 500000}}
	s := binanceService(t, f) // today 2026-12-03
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	s.SetClock(func() time.Time { return now })

	if _, err := s.NetWorthHistory("2y"); !IsValidation(err) {
		t.Fatalf("bad period: %v", err)
	}
	// cash: informed in October and again in November; money moved in between
	if _, err := s.SetCash(d("2026-10-15"), 1_000_000, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddTx(TxIn{Kind: finance.Income, Date: d("2026-11-05"), Amount: 500_000, Category: CategoryRef{Name: "Salário", Create: true}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetCash(d("2026-11-20"), 2_000_000, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddTx(TxIn{Kind: finance.Expense, Date: d("2026-12-01"), Amount: 100_000, Category: CategoryRef{Name: "Mercado", Create: true}, Payment: finance.Pix}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveAsset(db.Asset{Name: "Apartamento", Value: 50_000_000, ValueDate: d("2026-11-30"), AppreciationPct: 10}); err != nil {
		t.Fatal(err)
	}
	// crypto starts on the first refresh (15/11), R$ 5 mil
	now = time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC)
	if _, err := s.SaveBinanceKey(testBNKey, testBNSecret); err != nil {
		t.Fatal(err)
	}
	now = time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)

	// 12 months: the data begins in October, so the first point is the end of
	// September (before any cash: 0), then October, November and today
	h, err := s.NetWorthHistory("")
	if err != nil {
		t.Fatal(err)
	}
	if h.Period != "12m" || len(h.Points) != 4 || h.Points[0].Label != finance.MonthOf(d("2026-09-01")).Label() || h.Points[3].Label != "hoje" || !h.HasCrypto {
		t.Fatalf("points: %+v", h.Points)
	}
	sep, oct, nov, today := h.Points[0], h.Points[1], h.Points[2], h.Points[3]
	if sep.Cash != 1_000_000 { // anchored on the first snapshot, nothing moved before it
		t.Fatalf("september: %+v", sep)
	}
	if oct.Cash != 1_000_000 || nov.Cash != 2_000_000 || today.Cash != 1_900_000 {
		t.Fatalf("cash: %d %d %d", oct.Cash, nov.Cash, today.Cash)
	}
	if oct.CryptoKnown || !nov.CryptoKnown || nov.Crypto != 500_000 || today.Crypto != 500_000 || h.CryptoSince.Format(time.DateOnly) != "2026-11-15" {
		t.Fatalf("crypto: %+v %+v %+v", oct, nov, today)
	}
	if want := finance.AppreciatedValue(50_000_000, d("2026-11-30"), 10, d("2026-12-03")); today.Assets != want || oct.Assets != 50_000_000 {
		t.Fatalf("assets: %d %d", oct.Assets, today.Assets)
	}
	if today.Total != today.Cash+today.Crypto+today.Assets || h.Change != today.Total-sep.Total || h.CryptoChange != 500_000 || h.CashChange != 900_000 || h.ChangePct <= 0 {
		t.Fatalf("totals: %+v", h)
	}

	// a new refresh records today's value
	f.prices["BTCBRL"] = 600000
	if _, err := s.RefreshBinance(); err != nil {
		t.Fatal(err)
	}
	days, _ := s.st.CryptoHistory()
	if len(days) != 2 || days[1].Value != 600_000 {
		t.Fatalf("crypto days: %+v", days)
	}
	// last month: a point a day from 03/11 to today; 3 months: a point a week
	m1, err := s.NetWorthHistory("1m")
	if err != nil || len(m1.Points) != 31 || m1.Points[0].Label != "03/11" || m1.Points[30].Crypto != 600_000 {
		t.Fatalf("1m: %d %+v %v", len(m1.Points), m1.Points[0], err)
	}
	if m1.Points[11].Label != "14/11" || m1.Points[11].CryptoKnown || !m1.Points[12].CryptoKnown {
		t.Fatalf("1m crypto start: %+v %+v", m1.Points[11], m1.Points[12])
	}
	m3, err := s.NetWorthHistory("3m")
	if err != nil || m3.Points[0].Date.Before(d("2026-10-14")) || m3.Points[len(m3.Points)-1].Label != "hoje" {
		t.Fatalf("3m: %+v %v", m3.Points, err)
	}
	if tot, err := s.NetWorthHistory("total"); err != nil || len(tot.Points) != 4 {
		t.Fatalf("total: %+v %v", tot.Points, err)
	}

	// the module off: no history
	if err := s.SetInvestmentsEnabled(false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.NetWorthHistory("12m"); !IsValidation(err) {
		t.Fatalf("module off: %v", err)
	}
}
