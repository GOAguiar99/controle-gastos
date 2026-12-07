package app

import (
	"slices"
	"strings"
	"time"

	"controle-gastos/internal/db"
	"controle-gastos/internal/finance"
)

// Open Finance balances: every sync keeps the balances of the connection's
// bank accounts and investments, and each cash account linked to some of
// them (CashAccount.OFSources) takes their sum as its balance. The balance is
// dated the day it refers to, not the day it was read: an aggregator can lag
// a day behind the bank, and dating its balance today would take today's
// entries as already inside it. Dated the day before, they still move the
// cash until the next balance confirms them. Credit cards are left out (a
// card balance is a debt, not cash).

// ofBalances reads the item's account and investment balances (BRL only).
func (s *Service) ofBalances(itemID string) ([]db.OFBalance, error) {
	ctx := s.st.Context()
	accs, err := s.of.Accounts(ctx, itemID)
	if err != nil {
		return nil, err
	}
	var out []db.OFBalance
	for _, a := range accs {
		if strings.EqualFold(a.Type, "CREDIT") || !brl(a.Currency) {
			continue
		}
		name := a.Name
		if a.Number != "" && !strings.Contains(name, a.Number) {
			name += " " + a.Number
		}
		out = append(out, db.OFBalance{ID: a.ID, Kind: "account", Name: name, Subtype: a.Subtype, Balance: finance.FromReais(a.Balance)})
	}
	invs, err := s.of.Investments(ctx, itemID)
	if err != nil {
		return out, err
	}
	for _, v := range invs {
		if !brl(v.Currency) || strings.EqualFold(v.Status, "TOTAL_WITHDRAWAL") {
			continue
		}
		out = append(out, db.OFBalance{ID: v.ID, Kind: "investment", Name: v.Name, Subtype: cmpOr(v.Subtype, v.Type), Balance: finance.FromReais(v.Balance), AsOf: quotaDay(v.Date)})
	}
	return out, nil
}

func brl(cur string) bool { return cur == "" || strings.EqualFold(cur, "BRL") }

// quotaDay is the calendar day of Pluggy's quota date ("2026-12-06T00:00:00.000Z"
// → "2026-12-06"), or "" when it is missing or malformed. The day is taken as
// written, not converted to a time zone: it names a business day, not a moment.
func quotaDay(s string) string {
	if len(s) < len(time.DateOnly) {
		return ""
	}
	day := s[:len(time.DateOnly)]
	if _, err := time.Parse(time.DateOnly, day); err != nil {
		return ""
	}
	return day
}

// readOFBalances refreshes the stored balances of an item; an error keeps the
// last ones (accounts and investments are saved together or not at all, so a
// stale half never passes for today's).
func (s *Service) readOFBalances(it db.OpenFinanceItem) error {
	b, err := s.ofBalances(it.ItemID)
	if err != nil {
		return err
	}
	return s.st.SaveOpenFinanceBalances(it.ID, b, s.now())
}

// OFBalanceSource is an Open Finance balance a cash account can follow.
type OFBalanceSource struct {
	db.OFBalance
	Connector string
}

// OpenFinanceBalances lists the balances read from every connection.
func (s *Service) OpenFinanceBalances() ([]OFBalanceSource, error) {
	items, err := s.st.OpenFinanceItems()
	if err != nil {
		return nil, err
	}
	var out []OFBalanceSource
	for _, it := range items {
		for _, b := range it.Balances {
			out = append(out, OFBalanceSource{OFBalance: b, Connector: it.Connector})
		}
	}
	return out, nil
}

// SetCashAccountSources links a cash account to Open Finance balances (none:
// the balance is informed by hand again) and applies them at once.
func (s *Service) SetCashAccountSources(id int64, sources []string) error {
	accs, err := s.st.CashAccounts()
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(accs, func(a db.CashAccount) bool { return a.ID == id }) {
		return invalid("conta não encontrada")
	}
	known, err := s.OpenFinanceBalances()
	if err != nil {
		return err
	}
	var clean []string
	for _, src := range sources {
		if src = strings.TrimSpace(src); src == "" || slices.Contains(clean, src) {
			continue
		}
		if !slices.ContainsFunc(known, func(b OFBalanceSource) bool { return b.ID == src }) {
			return invalid("saldo do Open Finance não encontrado; sincronize de novo")
		}
		for _, a := range accs {
			if a.ID != id && slices.Contains(a.OFSources, src) {
				return invalid("esse saldo já atualiza a conta %s", a.Name)
			}
		}
		clean = append(clean, src)
	}
	if err := s.st.SetCashAccountSources(id, clean); err != nil {
		return err
	}
	_, err = s.applyOFBalances()
	return err
}

// applyOFBalances sets the balance of every linked cash account to the sum
// of its sources and the cash to the accounts' sum, dated the day the
// balances refer to (ofBalanceDate). It writes only when something changed
// (a new value or a new date); a source no longer read leaves its account as
// it was.
func (s *Service) applyOFBalances() (bool, error) {
	accs, err := s.st.CashAccounts()
	if err != nil {
		return false, err
	}
	known, err := s.OpenFinanceBalances()
	if err != nil {
		return false, err
	}
	bal := map[string]db.OFBalance{}
	for _, b := range known {
		bal[b.ID] = b.OFBalance
	}
	snap, err := s.st.LatestSnapshot()
	if err != nil {
		return false, err
	}
	today := s.Today()
	upd := map[int64]int64{}
	var asOf []string
	for _, a := range accs {
		if len(a.OFSources) == 0 {
			continue
		}
		var sum int64
		ok := true
		for _, src := range a.OFSources {
			b, found := bal[src]
			if !found {
				ok = false
				break
			}
			sum += b.Balance
			asOf = append(asOf, b.AsOf)
		}
		if ok {
			upd[a.ID] = sum
		}
	}
	if len(upd) == 0 {
		return false, nil
	}
	date := ofBalanceDate(asOf, snap, today)
	changed := false
	for _, a := range accs {
		if v, ok := upd[a.ID]; ok && (v != a.Balance || !finance.DateOnly(a.BalanceDate).Equal(date)) {
			changed = true
		}
	}
	if !changed {
		return false, nil
	}
	_, err = s.SetCashBalances(date, upd, "Open Finance")
	return err == nil, err
}

// ofBalanceDate is the day the linked balances refer to: the latest quota
// date among them, or today when none has one (bank accounts carry no date).
// The latest wins because one snapshot holds every account, and an older
// day would count entries already inside the newer balances twice. It is
// never after today, nor before the last informed cash: a snapshot older than
// the latest one would be ignored while the accounts moved.
func ofBalanceDate(asOf []string, snap finance.Snapshot, today time.Time) time.Time {
	today = finance.DateOnly(today)
	var date time.Time
	for _, a := range asOf {
		if t, err := time.Parse(time.DateOnly, a); err == nil && t.After(date) {
			date = t
		}
	}
	if date.IsZero() || date.After(today) {
		return today
	}
	if snap.Set && snap.Date.After(date) {
		return finance.DateOnly(snap.Date)
	}
	return date
}
