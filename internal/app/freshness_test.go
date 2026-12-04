package app

import (
	"errors"
	"sync"
	"testing"
	"time"
)

func TestRefreshStaleBinance(t *testing.T) {
	f := &fakeBinance{perms: readOnlyPerms(), bals: []CryptoBalance{{"BTC", "spot", 0.01}},
		prices: map[string]float64{"BTCBRL": 500000}}
	svc := binanceService(t, f)
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	svc.SetClock(func() time.Time { return now })

	// module off: nothing
	svc.SetInvestmentsEnabled(false)
	if _, err := svc.RefreshStale(false); !IsValidation(err) {
		t.Fatalf("module off: %v", err)
	}
	svc.SetInvestmentsEnabled(true)
	// no key: nothing to refresh
	if svc.InvestmentsStale() {
		t.Fatal("stale without a key")
	}
	if r, err := svc.RefreshStale(false); err != nil || r.Crypto != "" || r.Changed {
		t.Fatalf("no key: %+v %v", r, err)
	}

	if _, err := svc.SaveBinanceKey(testBNKey, testBNSecret); err != nil {
		t.Fatal(err)
	}
	if f.balN != 1 || f.pricesN != 1 || f.flowsN != 1 {
		t.Fatalf("save: %+v", f)
	}
	// fresh: nothing is called
	if svc.InvestmentsStale() {
		t.Fatal("stale right after the refresh")
	}
	if r, _ := svc.RefreshStale(false); r.Crypto != "" || f.pricesN != 1 {
		t.Fatalf("fresh: %+v", r)
	}

	// a minute and a half later: only the public prices are read again
	now = now.Add(90 * time.Second)
	f.prices["BTCBRL"] = 600000
	if !svc.InvestmentsStale() {
		t.Fatal("prices not stale")
	}
	r, err := svc.RefreshStale(false)
	if err != nil || r.Crypto != "prices" || !r.Changed || r.CryptoError != "" || !r.CryptoAt.Equal(now) {
		t.Fatalf("prices: %+v %v", r, err)
	}
	if f.balN != 1 || f.pricesN != 2 {
		t.Fatalf("prices refresh read balances: %+v", f)
	}
	info, _ := svc.Binance()
	if info.TotalCents != 600000 || info.Holdings[0].PriceBRL != 600000 || !info.PricedAt.Equal(now) ||
		!info.SyncedAt.Equal(now.Add(-90*time.Second)) || !info.FreshAt().Equal(now) {
		t.Fatalf("repriced: %+v", info)
	}

	// a failing price read is reported, keeps the values and is not retried at once
	now = now.Add(2 * time.Minute)
	f.pricesErr = errors.New("Binance: HTTP 502")
	if r, _ := svc.RefreshStale(false); r.CryptoError == "" || r.Changed || !r.StaleAfterNow {
		t.Fatalf("prices down: %+v", r)
	}
	if info, _ := svc.Binance(); info.TotalCents != 600000 {
		t.Fatalf("lost the values: %+v", info)
	}
	if r, _ := svc.RefreshStale(false); r.Crypto != "" || f.pricesN != 3 {
		t.Fatalf("retried at once: %+v %d", r, f.pricesN)
	}
	f.pricesErr = nil

	// past binanceBalancesEvery: the signed balances are read again (the fiat
	// history keeps its hourly cadence)
	now = now.Add(binanceBalancesEvery)
	f.bals[0].Amount = 0.02
	if r, _ := svc.RefreshStale(false); r.Crypto != "balances" || r.CryptoError != "" {
		t.Fatalf("balances: %+v", r)
	}
	if f.balN != 2 || f.flowsN != 1 {
		t.Fatalf("balances refresh: %+v", f)
	}
	if info, _ := svc.Binance(); info.TotalCents != 1200000 || !info.SyncedAt.Equal(now) {
		t.Fatalf("balances: %+v", info)
	}
	// force reads them now
	if r, _ := svc.RefreshStale(true); r.Crypto != "balances" || f.balN != 3 {
		t.Fatalf("force: %+v", r)
	}
}

func TestRefreshStaleOpenFinance(t *testing.T) {
	s := newSvc(t)
	now := d("2026-11-16").Add(10 * time.Hour)
	s.SetClock(func() time.Time { return now })
	f := newFakeOF()
	s.SetOpenFinance(f)
	if err := s.SetInvestmentsEnabled(true); err != nil {
		t.Fatal(err)
	}
	f.addItem(s, "item-00000001")
	f.invs["item-00000001"] = []OFInvestment{{ID: "inv-cdb", Name: "Caixinha", Type: "FIXED_INCOME", Currency: "BRL", Balance: 1000}}
	if _, err := s.LinkOpenFinance("item-00000001", d("2026-11-01")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SyncOpenFinance(); err != nil {
		t.Fatal(err)
	}
	cdb, _ := s.SaveCashAccount(CashAccountIn{Name: "CDB", CDIPct: 100})
	if err := s.SetCashAccountSources(cdb, []string{"inv-cdb"}); err != nil {
		t.Fatal(err)
	}
	txReads := len(f.froms)

	// just synced: nothing to read
	if s.InvestmentsStale() {
		t.Fatal("stale right after the sync")
	}
	if r, _ := s.RefreshStale(false); r.OFRead != 0 {
		t.Fatalf("fresh: %+v", r)
	}

	// past ofBalancesEvery: only the balances are read (no transactions) and
	// the linked cash account follows them
	now = now.Add(ofBalancesEvery + time.Minute)
	f.invs["item-00000001"][0].Balance = 1250
	if !s.InvestmentsStale() {
		t.Fatal("balances not stale")
	}
	r, err := s.RefreshStale(false)
	if err != nil || r.OFRead != 1 || !r.CashUpdated || !r.Changed || r.OFError != "" || !r.OFBalancesAt.Equal(now) {
		t.Fatalf("refresh: %+v %v", r, err)
	}
	if len(f.froms) != txReads {
		t.Fatal("read transactions")
	}
	if c, _ := s.Cash(); c.Accounts[0].Balance != 125_000 {
		t.Fatalf("cash account: %+v", c.Accounts[0])
	}
	if r, _ := s.RefreshStale(false); r.OFRead != 0 {
		t.Fatalf("read twice: %+v", r)
	}

	// a failure keeps the balances and is reported
	now = now.Add(ofBalancesEvery + time.Minute)
	f.invErr = errors.New("Pluggy: HTTP 500")
	r, _ = s.RefreshStale(false)
	if r.OFRead != 0 || r.OFError == "" || r.CashUpdated {
		t.Fatalf("down: %+v", r)
	}
	if c, _ := s.Cash(); c.Accounts[0].Balance != 125_000 {
		t.Fatalf("lost the balance: %+v", c.Accounts[0])
	}
}

func TestRefreshGateOneAtATime(t *testing.T) {
	g := newRefreshGate()
	at := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	release, started := make(chan struct{}), make(chan struct{})
	calls := 0
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		g.run("bn:1", at, func() { calls++; close(started); <-release })
	}()
	<-started
	done := make(chan bool)
	go func() { done <- g.run("bn:1", at, func() { calls++ }) }()
	// another wallet is not held back
	if !g.run("bn:2", at, func() {}) {
		t.Fatal("other wallet waited")
	}
	select {
	case <-done:
		t.Fatal("second run did not wait")
	case <-time.After(20 * time.Millisecond):
	}
	close(release)
	if ran := <-done; ran {
		t.Fatal("ran twice")
	}
	wg.Wait()
	if calls != 1 || !g.tried("bn:1").Equal(at) {
		t.Fatalf("calls %d", calls)
	}
}
