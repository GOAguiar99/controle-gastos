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
// them (CashAccount.OFSources) takes their sum as its balance, dated today.
// Credit cards are left out (a card balance is a debt, not cash).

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
		out = append(out, db.OFBalance{ID: v.ID, Kind: "investment", Name: v.Name, Subtype: cmpOr(v.Subtype, v.Type), Balance: finance.FromReais(v.Balance)})
	}
	return out, nil
}

func brl(cur string) bool { return cur == "" || strings.EqualFold(cur, "BRL") }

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
// of its sources, dated today, and the cash to the accounts' sum. It writes
// only when something changed (a new value, or the last one is not today's);
// a source no longer read leaves its account as it was.
func (s *Service) applyOFBalances() (bool, error) {
	accs, err := s.st.CashAccounts()
	if err != nil {
		return false, err
	}
	known, err := s.OpenFinanceBalances()
	if err != nil {
		return false, err
	}
	bal := map[string]int64{}
	for _, b := range known {
		bal[b.ID] = b.Balance
	}
	today := s.Today()
	upd := map[int64]int64{}
	changed := false
	for _, a := range accs {
		if len(a.OFSources) == 0 {
			continue
		}
		var sum int64
		ok := true
		for _, src := range a.OFSources {
			v, found := bal[src]
			if !found {
				ok = false
				break
			}
			sum += v
		}
		if !ok {
			continue
		}
		upd[a.ID] = sum
		if sum != a.Balance || a.BalanceDate.Format(time.DateOnly) != today.Format(time.DateOnly) {
			changed = true
		}
	}
	if !changed {
		return false, nil
	}
	_, err = s.SetCashBalances(today, upd, "Open Finance")
	return err == nil, err
}
