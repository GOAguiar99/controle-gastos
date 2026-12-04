package app

import (
	"strconv"
	"sync"
	"time"

	"controle-gastos/internal/db"
)

// Near real-time balances: opening Investimentos (or get_investments) brings
// what is stale up to date in the background, each part at its own cadence,
// as cheap as each source allows:
//   - crypto prices: Binance's public ticker (no key, weight 4), every
//     binancePricesEvery, revaluing the quantities of the last snapshot;
//   - crypto balances: the signed reads (permissions, spot, funding, Simple
//     Earn; ~300 of weight), every binanceBalancesEvery. The fiat history keeps
//     its own cadence (binanceHistoryEvery, it weighs 45000);
//   - Open Finance balances: the accounts and investments Pluggy already has
//     for each connection (no transactions, no new bank consent call), every
//     ofBalancesEvery, applied to the linked cash accounts. Pluggy only has
//     new data after it updates the item at the bank (on its own, daily); the
//     app doesn't ask for that update (PATCH /items) here: each one is a new
//     call to the bank, limited by the Open Finance rules and billed by Pluggy.
const (
	binancePricesEvery   = time.Minute
	binanceBalancesEvery = 10 * time.Minute
	ofBalancesEvery      = 20 * time.Minute
)

// refreshGate keeps one refresh of a kind per wallet at a time (whoever
// arrives meanwhile waits for it instead of calling the source again) and
// remembers when each was last tried, so a failing source is not called on
// every page view either. It lives in the App: shared by every request.
type refreshGate struct {
	mu      sync.Mutex
	running map[string]chan struct{}
	last    map[string]time.Time
}

func newRefreshGate() *refreshGate {
	return &refreshGate{running: map[string]chan struct{}{}, last: map[string]time.Time{}}
}

// run calls fn unless a run of key is under way, in which case it waits for
// that one and returns false. at is recorded as the key's last try.
func (g *refreshGate) run(key string, at time.Time, fn func()) bool {
	g.mu.Lock()
	if ch, ok := g.running[key]; ok {
		g.mu.Unlock()
		<-ch
		return false
	}
	ch := make(chan struct{})
	g.running[key] = ch
	g.last[key] = at
	g.mu.Unlock()
	defer func() {
		g.mu.Lock()
		delete(g.running, key)
		g.mu.Unlock()
		close(ch)
	}()
	fn()
	return true
}

func (g *refreshGate) tried(key string) time.Time {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.last[key]
}

func latest(ts ...time.Time) time.Time {
	var t time.Time
	for _, x := range ts {
		if x.After(t) {
			t = x
		}
	}
	return t
}

// Freshness says what a RefreshStale call read and what failed.
type Freshness struct {
	Crypto        string // "" (nothing was stale), "prices" or "balances"
	CryptoError   string
	OFRead        int // connections whose balances were read
	OFError       string
	CashUpdated   bool // a cash account linked to Open Finance changed
	Changed       bool // something the page shows may have changed
	CryptoAt      time.Time
	OFBalancesAt  time.Time // oldest balance read among the connections
	StaleAfterNow bool      // something is still stale (a failure): try later
}

// staleness is what is due now.
type staleness struct {
	acc        db.BinanceAccount
	bnBal      bool
	bnPrices   bool
	ofDue      []db.OpenFinanceItem
	ofOldest   time.Time
	hasBinance bool
}

func (s *Service) gateKey(kind string) string {
	return kind + ":" + strconv.FormatInt(s.st.LedgerID(), 10)
}

func (s *Service) stale(force bool) (staleness, error) {
	var st staleness
	now := s.now()
	a, ok, err := s.st.BinanceAccount()
	if err != nil {
		return st, err
	}
	if ok && s.BinanceEnabled() {
		st.acc, st.hasBinance = a, true
		bal := latest(a.SyncedAt, s.gate.tried(s.gateKey("bn-balances")))
		st.bnBal = force || now.Sub(bal) >= binanceBalancesEvery
		px := latest(bal, a.PricedAt, s.gate.tried(s.gateKey("bn-prices")))
		st.bnPrices = !st.bnBal && len(a.Holdings) > 0 && now.Sub(px) >= binancePricesEvery
	}
	if s.client() != nil {
		items, err := s.st.OpenFinanceItems()
		if err != nil {
			return st, err
		}
		tried := s.gate.tried(s.gateKey("of-balances"))
		for _, it := range items {
			if st.ofOldest.IsZero() || it.BalancesAt.Before(st.ofOldest) {
				st.ofOldest = it.BalancesAt
			}
			if force || now.Sub(latest(it.BalancesAt, tried)) >= ofBalancesEvery {
				st.ofDue = append(st.ofDue, it)
			}
		}
	}
	return st, nil
}

// InvestmentsStale reports whether opening Investimentos should refresh
// something (RefreshStale would call a source).
func (s *Service) InvestmentsStale() bool {
	if !s.InvestmentsEnabled() {
		return false
	}
	st, err := s.stale(false)
	return err == nil && (st.bnBal && st.hasBinance || st.bnPrices || len(st.ofDue) > 0)
}

// RefreshStale brings up to date what is stale: the crypto prices or
// balances and the Open Finance balances (see the cadences above); force
// reads everything now. Failures are reported in Freshness, not returned:
// the stored data stays and the page keeps working.
func (s *Service) RefreshStale(force bool) (Freshness, error) {
	var f Freshness
	if err := s.requireInvestments(); err != nil {
		return f, err
	}
	st, err := s.stale(force)
	if err != nil {
		return f, err
	}
	now := s.now()
	switch {
	case st.hasBinance && st.bnBal:
		f.Crypto = "balances"
		s.gate.run(s.gateKey("bn-balances"), now, func() {
			if _, err := s.RefreshBinance(); err != nil {
				f.CryptoError = ErrMessage(binanceErr(err))
			}
		})
	case st.bnPrices:
		f.Crypto = "prices"
		s.gate.run(s.gateKey("bn-prices"), now, func() {
			if _, err := s.RepriceBinance(); err != nil {
				f.CryptoError = ErrMessage(binanceErr(err))
			}
		})
	}
	if len(st.ofDue) > 0 {
		s.gate.run(s.gateKey("of-balances"), now, func() {
			for _, it := range st.ofDue {
				if err := s.readOFBalances(it); err != nil {
					f.OFError = it.Connector + ": " + ErrMessage(err)
					continue
				}
				f.OFRead++
			}
			if f.OFRead > 0 {
				up, err := s.applyOFBalances()
				f.CashUpdated = up
				if err != nil && f.OFError == "" {
					f.OFError = ErrMessage(err)
				}
			}
		})
	}
	f.Changed = (f.Crypto != "" && f.CryptoError == "") || f.OFRead > 0
	after, err := s.stale(false)
	if err != nil {
		return f, err
	}
	f.CryptoAt = latest(after.acc.SyncedAt, after.acc.PricedAt)
	f.OFBalancesAt = after.ofOldest
	f.StaleAfterNow = f.CryptoError != "" || f.OFError != ""
	return f, nil
}

// RepriceBinance revalues the last snapshot's quantities with Binance's
// public prices (no signed call). The balances are read by RefreshBinance.
func (s *Service) RepriceBinance() (BinanceInfo, error) {
	if err := s.requireInvestments(); err != nil {
		return BinanceInfo{}, err
	}
	a, ok, err := s.st.BinanceAccount()
	if err != nil || !ok {
		return BinanceInfo{}, err
	}
	if !s.BinanceEnabled() || len(a.Holdings) == 0 {
		return binanceInfo(a), nil
	}
	// the price list is public: the client needs no secret for it
	prices, err := s.bnFactory(a.APIKey, "").Prices(s.st.Context())
	if err != nil {
		return binanceInfo(a), err
	}
	bals := make([]CryptoBalance, 0, len(a.Holdings))
	for _, h := range a.Holdings {
		bals = append(bals, CryptoBalance{Asset: h.Asset, Wallet: h.Wallet, Amount: h.Amount})
	}
	h, total := valueCrypto(bals, prices)
	now := s.now()
	if err := s.st.SaveBinancePrices(h, total, now); err != nil {
		return binanceInfo(a), err
	}
	a.Holdings, a.TotalCents, a.PricedAt = h, total, now
	return binanceInfo(a), s.st.RecordCryptoDay(s.Today())
}
