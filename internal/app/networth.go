package app

import (
	"time"

	"controle-gastos/internal/db"
	"controle-gastos/internal/finance"
)

// Net-worth history (Investimentos → Analisar): the patrimônio at the end of
// each month and today, by part.
//   - Caixa is rebuilt from the cash snapshots and the transactions: each date
//     is anchored on the last snapshot informed up to it (the first one, for
//     dates before any), as the cash flow does, plus the CDI yield after the
//     latest snapshot, so "today" matches "Caixa hoje".
//   - Cripto has no past of its own: every Binance refresh records the day's
//     value (crypto_history), so it starts on the first refresh; before that
//     it is unknown, not zero.
//   - Bens are each asset's value appreciated from its informed date
//     (finance.AppreciatedValue: before that date, the informed value).

// NetWorthPeriods are the periods of the history: the last month (a point a
// day), 3 months (a point a week), 6 and 12 months and everything (a point
// at each month's end), always ending today.
var NetWorthPeriods = []string{"1m", "3m", "6m", "12m", "total"}

// netWorthTotalMax bounds "total" (months).
const netWorthTotalMax = 120

func netWorthPeriodLabel(p string) string {
	switch p {
	case "1m":
		return "último mês"
	case "3m":
		return "3 meses"
	case "6m":
		return "6 meses"
	case "12m":
		return "12 meses"
	}
	return "tudo"
}

type NetWorthPoint struct {
	Date        time.Time
	Label       string // "03/12" or "dez/26"; "hoje" for the last one
	Cash        int64
	Crypto      int64
	CryptoKnown bool  // a crypto value was recorded on or before Date
	CryptoBasis int64 // invested in crypto on that day (with CryptoKnown)
	Assets      int64
	Total       int64
}

type NetWorthHistory struct {
	Period      string // one of NetWorthPeriods
	PeriodLabel string
	Points      []NetWorthPoint // oldest first; the last one is today
	HasCrypto   bool            // a Binance key is set
	CryptoSince time.Time       // first recorded crypto day (zero = none)
	// Change over the period: last − first point.
	Change, CashChange, CryptoChange, AssetsChange int64
	ChangePct                                      float64 // Change over the first total, % (0 when it was ≤ 0)
}

// NetWorthHistory returns the patrimônio over period ("" = 12m).
func (s *Service) NetWorthHistory(period string) (NetWorthHistory, error) {
	if period == "" {
		period = "12m"
	}
	h := NetWorthHistory{Period: period, PeriodLabel: netWorthPeriodLabel(period)}
	if err := s.requireInvestments(); err != nil {
		return h, err
	}
	today := s.Today()
	cur := finance.MonthOf(today)

	snaps, err := s.cashAnchors()
	if err != nil {
		return h, err
	}
	// the data begins at the first snapshot or real transaction
	all, _, err := s.st.Entries(cur.Add(-netWorthTotalMax-cardLag), cur.Add(1))
	if err != nil {
		return h, err
	}
	begin := today
	for _, e := range all {
		if d := e.CashDay(); !e.Projected && d.Before(begin) {
			begin = d
		}
	}
	if len(snaps) > 0 && snaps[0].Date.Before(begin) {
		begin = snaps[0].Date
	}
	crypto, err := s.st.CryptoHistory()
	if err != nil {
		return h, err
	}
	if len(crypto) > 0 {
		h.CryptoSince = finance.DateOnly(crypto[0].Date)
		if h.CryptoSince.Before(begin) {
			begin = h.CryptoSince
		}
	}

	var dates []time.Time
	day := func(t time.Time) string { return t.Format("02/01") }
	label := day
	switch period {
	case "1m":
		for d := today.AddDate(0, -1, 0); d.Before(today); d = d.AddDate(0, 0, 1) {
			dates = append(dates, d)
		}
	case "3m":
		for d := today.AddDate(0, 0, -91); d.Before(today); d = d.AddDate(0, 0, 7) {
			dates = append(dates, d)
		}
	case "6m", "12m", "total":
		n := map[string]int{"6m": 6, "12m": 12, "total": netWorthTotalMax}[period]
		for m := cur.Add(-n); m < cur; m++ {
			dates = append(dates, m.Last())
		}
		label = func(t time.Time) string { return finance.MonthOf(t).Label() }
	default:
		return h, invalid("período inválido (use 1m, 3m, 6m, 12m ou total)")
	}
	// nothing before the data begins, but one point just before it, so the
	// period shows where it started (the day before, or the month before)
	kept := dates[:0]
	for _, d := range dates {
		monthly := period != "1m" && period != "3m"
		if (monthly && finance.MonthOf(d) >= finance.MonthOf(begin).Add(-1)) || (!monthly && !d.Before(begin.AddDate(0, 0, -1))) {
			kept = append(kept, d)
		}
	}
	dates = append(kept, today)

	latest := finance.Snapshot{}
	if len(snaps) > 0 {
		latest = snaps[len(snaps)-1]
	}
	c, err := s.Cash()
	if err != nil {
		return h, err
	}
	es := s.addYield(all, latest, c, today)
	if _, ok, err := s.st.BinanceAccount(); err != nil {
		return h, err
	} else {
		h.HasCrypto = ok
	}
	assets, err := s.st.Assets()
	if err != nil {
		return h, err
	}
	for i, d := range dates {
		p := NetWorthPoint{Date: d, Label: label(d)}
		if i == len(dates)-1 {
			p.Label = "hoje"
		}
		p.Cash = finance.BalanceAt(es, anchorFor(snaps, d), d)
		if cd, ok := cryptoOn(crypto, d); ok {
			p.Crypto, p.CryptoBasis, p.CryptoKnown = cd.Value, cd.Basis, true
		}
		p.Assets = assetsOn(assets, d)
		p.Total = p.Cash + p.Crypto + p.Assets
		h.Points = append(h.Points, p)
	}
	// today's crypto is the live snapshot, even if not recorded yet
	if b, err := s.Binance(); err == nil && b.Configured && !b.SyncedAt.IsZero() {
		last := &h.Points[len(h.Points)-1]
		last.Crypto, last.CryptoBasis, last.CryptoKnown = b.TotalCents, b.BasisCents(), true
		last.Total = last.Cash + last.Crypto + last.Assets
	}
	f, l := h.Points[0], h.Points[len(h.Points)-1]
	h.Change, h.CashChange, h.AssetsChange, h.CryptoChange = l.Total-f.Total, l.Cash-f.Cash, l.Assets-f.Assets, l.Crypto-f.Crypto
	if f.Total > 0 {
		h.ChangePct = float64(h.Change) / float64(f.Total) * 100
	}
	return h, nil
}

// cashAnchors lists the informed cash balances, one per date (the last one
// of a day wins), oldest first.
func (s *Service) cashAnchors() ([]finance.Snapshot, error) {
	rows, err := s.st.Snapshots()
	if err != nil {
		return nil, err
	}
	var out []finance.Snapshot
	for _, r := range rows {
		sn := finance.Snapshot{Date: finance.DateOnly(r.Date), Amount: r.Amount, Set: true}
		if n := len(out); n > 0 && out[n-1].Date.Equal(sn.Date) {
			out[n-1] = sn
			continue
		}
		out = append(out, sn)
	}
	return out, nil
}

// anchorFor is the snapshot a balance on d is computed from: the last one
// on or before d, else the first one (zero: none, the balance counts from 0).
func anchorFor(snaps []finance.Snapshot, d time.Time) finance.Snapshot {
	if len(snaps) == 0 {
		return finance.Snapshot{Date: d, Set: true}
	}
	a := snaps[0]
	for _, sn := range snaps {
		if sn.Date.After(d) {
			break
		}
		a = sn
	}
	return a
}

func cryptoOn(days []db.CryptoDay, d time.Time) (db.CryptoDay, bool) {
	var out db.CryptoDay
	ok := false
	for _, c := range days {
		if finance.DateOnly(c.Date).After(d) {
			break
		}
		out, ok = c, true
	}
	return out, ok
}

func assetsOn(assets []db.Asset, d time.Time) int64 {
	var sum int64
	for _, a := range assets {
		sum += finance.AppreciatedValue(a.Value, a.ValueDate, a.AppreciationPct, d)
	}
	return sum
}
