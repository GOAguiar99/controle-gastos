package app

import (
	"testing"

	"controle-gastos/internal/finance"
)

// A card benefit gives the IOF of an international purchase back a fatura
// or two later: the refund deletes that IOF, retroactively, once.
func TestOpenFinanceIOFRefund(t *testing.T) {
	s := newSvc(t) // today 2026-11-16
	f := newFakeOF()
	s.SetOpenFinance(f)
	f.addItem(s, "item-00000001")
	f.accounts["item-00000001"] = []OFAccount{{ID: "acc-card", Type: "CREDIT", Currency: "BRL"}}
	if _, err := s.SaveCard(CardIn{Name: "Nubank", ClosingDay: 2, DueDay: 9, Active: true}); err != nil {
		t.Fatal(err)
	}
	add := func(date string, cents int64, desc string) int64 {
		id, err := s.AddTx(TxIn{Kind: finance.Expense, Date: d(date), Amount: cents, Category: CategoryRef{Name: "Impostos/Taxas", Create: true},
			Description: desc, Payment: finance.Credit})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	julyIOF := add("2026-07-19", 386, "IOF de compra internacional")
	augIOF := add("2026-08-19", 383, "IOF de compra internacional")
	other := add("2026-10-01", 398, "Spotify") // same value as the refund below, not an IOF
	novIOF := add("2026-11-09", 398, "IOF de compra internacional")

	it, err := s.LinkOpenFinance("item-00000001", d("2026-07-01"))
	if err != nil {
		t.Fatal(err)
	}
	f.txs["acc-card"] = []OFTransaction{
		ofTx("r1", "2026-08-10", "CREDIT", -3.86, "Estorno de IOF de compra internacional"),
		ofTx("r3", "2026-11-08", "CREDIT", -3.98, "IOF de volta de Anthropic* Claude Sub"), // a day before its IOF
		ofTx("r9", "2026-11-13", "CREDIT", -7.77, "Estorno de IOF"),                        // no IOF of that value
		ofTx("pay", "2026-11-09", "CREDIT", -1200, "Pagamento recebido"),
	}
	p, err := s.PreviewOpenFinance(it.ID)
	if err != nil {
		t.Fatal(err)
	}
	notes := map[string]string{}
	for _, r := range p.Rows {
		notes[r.ID] = r.Note
	}
	if notes["pluggy:r1"] != "estorno do IOF de 19/07/2026 (R$ 3,86): o IOF sai do cartão" || notes["pluggy:r9"] != "estorno de IOF sem IOF de mesmo valor lançado antes" {
		t.Fatalf("preview: %+v", notes)
	}
	res, err := s.ImportOpenFinance(it.ID, nil)
	if err != nil || res.IOFRefunded != 2 || res.Imported != 0 {
		t.Fatalf("sync: %+v %v", res, err)
	}
	left := map[int64]bool{}
	txs, _ := s.st.Transactions(d("2026-07-01"), d("2026-12-31"))
	for _, x := range txs {
		left[x.ID] = true
	}
	if left[julyIOF] || left[novIOF] || !left[augIOF] || !left[other] {
		t.Fatalf("left: %v (july %d aug %d other %d nov %d)", left, julyIOF, augIOF, other, novIOF)
	}

	// applied once: another IOF of the same value later is not taken by the
	// same refund; the unmatched refund applies when its IOF shows up
	add("2026-11-10", 398, "IOF de compra internacional")
	if _, err := s.AddTx(TxIn{Kind: finance.Expense, Date: d("2026-11-30"), Amount: 386, Category: CategoryRef{Name: "Impostos/Taxas"},
		Description: "IOF de compra internacional", Payment: finance.Credit}); err != nil { // too long after any refund
		t.Fatal(err)
	}
	lateIOF := add("2026-11-11", 777, "IOF compra exterior")
	all, err := s.SyncOpenFinance()
	if err != nil || all.Items[0].IOFRefunded != 1 {
		t.Fatalf("again: %+v %v", all, err)
	}
	txs, _ = s.st.Transactions(d("2026-11-01"), d("2026-12-31"))
	n398 := 0
	for _, x := range txs {
		if x.ID == lateIOF {
			t.Fatal("late IOF not refunded")
		}
		if x.Amount == 398 && isIOF(x.Description) {
			n398++
		}
	}
	if n398 != 1 {
		t.Fatalf("a refund applied twice: %d IOFs of 3,98 left", n398)
	}
	if res, _ := s.SyncOpenFinance(); res.Items[0].IOFRefunded != 0 {
		t.Fatal("refund applied again")
	}
}

func TestIsIOF(t *testing.T) {
	for d, want := range map[string]bool{"IOF de compra internacional": true, "Estorno - IOF": true, "iof.": true, "Iofinance": false, "Spotify": false} {
		if isIOF(d) != want {
			t.Errorf("isIOF(%q) = %v", d, !want)
		}
	}
}
