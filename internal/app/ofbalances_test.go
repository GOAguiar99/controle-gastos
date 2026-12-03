package app

import (
	"errors"
	"testing"
	"time"
)

func TestOpenFinanceBalances(t *testing.T) {
	s := newSvc(t)
	f := newFakeOF()
	s.SetOpenFinance(f)
	f.addItem(s, "item-00000001")
	f.accounts["item-00000001"] = []OFAccount{
		{ID: "acc-bank", Type: "BANK", Subtype: "CHECKING_ACCOUNT", Name: "Conta", Number: "123", Currency: "BRL", Balance: 1000.10},
		{ID: "acc-card", Type: "CREDIT", Currency: "BRL", Balance: 5000}, // a debt: left out
	}
	f.invs["item-00000001"] = []OFInvestment{
		{ID: "inv-cdb", Name: "Caixinha", Type: "FIXED_INCOME", Subtype: "CDB", Currency: "BRL", Balance: 80000},
		{ID: "inv-old", Name: "Resgatado", Type: "FIXED_INCOME", Status: "TOTAL_WITHDRAWAL", Balance: 1},
		{ID: "inv-usd", Name: "Fundo US", Type: "MUTUAL_FUND", Currency: "USD", Balance: 10},
	}
	it, err := s.LinkOpenFinance("item-00000001", d("2026-11-01"))
	if err != nil {
		t.Fatal(err)
	}
	cdb, _ := s.SaveCashAccount(CashAccountIn{Name: "CDB", CDIPct: 100})
	manual, _ := s.SaveCashAccount(CashAccountIn{Name: "Dinheiro"})
	if _, err := s.SetCashBalances(d("2026-11-10"), map[int64]int64{cdb: 7_000_000, manual: 50_000}, ""); err != nil {
		t.Fatal(err)
	}

	// no balances read yet: nothing to link
	mustInvalid(t, s.SetCashAccountSources(cdb, []string{"inv-cdb"}), "não encontrado")

	res, err := s.SyncOpenFinance()
	if err != nil || res.Items[0].BalanceError != "" || res.CashUpdated {
		t.Fatalf("sync: %+v %v", res, err)
	}
	srcs, err := s.OpenFinanceBalances()
	if err != nil || len(srcs) != 2 || srcs[0].ID != "acc-bank" || srcs[0].Name != "Conta 123" || srcs[0].Balance != 100_010 ||
		srcs[1].ID != "inv-cdb" || srcs[1].Balance != 8_000_000 || srcs[1].Connector != "Nubank" {
		t.Fatalf("balances: %+v %v", srcs, err)
	}

	// linking applies at once: the account takes the sum, dated today
	mustInvalid(t, s.SetCashAccountSources(999, nil), "conta não encontrada")
	if err := s.SetCashAccountSources(cdb, []string{"inv-cdb", "acc-bank", "inv-cdb"}); err != nil {
		t.Fatal(err)
	}
	mustInvalid(t, s.SetCashAccountSources(manual, []string{"acc-bank"}), "já atualiza a conta CDB")
	c, _ := s.Cash()
	acc := c.Accounts[0]
	if acc.Name != "CDB" || acc.Balance != 8_100_010 || acc.BalanceDate.Format(time.DateOnly) != "2026-11-16" || len(acc.OFSources) != 2 {
		t.Fatalf("linked: %+v", acc)
	}
	snap, _ := s.st.LatestSnapshot()
	if snap.Amount != 8_150_010 || snap.Date.Format(time.DateOnly) != "2026-11-16" {
		t.Fatalf("snapshot: %+v", snap)
	}

	// nothing changed: no new write
	if res, _ := s.SyncOpenFinance(); res.CashUpdated {
		t.Fatal("rewrote an unchanged balance")
	}
	// a new balance comes in with the next sync
	f.invs["item-00000001"][0].Balance = 80500
	if res, _ := s.SyncOpenFinance(); !res.CashUpdated {
		t.Fatal("new balance not applied")
	}
	if c, _ := s.Cash(); c.Accounts[0].Balance != 8_150_010 {
		t.Fatalf("after sync: %+v", c.Accounts[0])
	}

	// investments fail: the balances stay as they were (never half of them)
	f.invErr = errors.New("Pluggy: HTTP 500")
	f.invs["item-00000001"][0].Balance = 1
	res, err = s.SyncOpenFinance()
	if err != nil || res.Items[0].BalanceError == "" || res.Items[0].Error != "" || res.CashUpdated {
		t.Fatalf("investments down: %+v %v", res, err)
	}
	items, _ := s.OpenFinanceItems()
	if len(items[0].Balances) != 2 || items[0].ID != it.ID {
		t.Fatalf("kept balances: %+v", items[0].Balances)
	}

	// unlinking: informed by hand again, the balance stays
	if err := s.SetCashAccountSources(cdb, nil); err != nil {
		t.Fatal(err)
	}
	if c, _ := s.Cash(); len(c.Accounts[0].OFSources) != 0 || c.Accounts[0].Balance != 8_150_010 {
		t.Fatalf("unlinked: %+v", c.Accounts[0])
	}
}
