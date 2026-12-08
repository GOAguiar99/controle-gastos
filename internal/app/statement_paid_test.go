package app

import (
	"testing"
	"time"

	"controle-gastos/internal/finance"
)

// A fatura paid early leaves the cash on the day it was paid, not again on
// the due date.
func TestStatementPaidEarly(t *testing.T) {
	s := newSvc(t)
	s.SetClock(func() time.Time { return d("2026-12-08") })
	id := nubank(t, s) // closes on the 3rd, due on the 10th: statement 2026-12 is due 10/12
	day := func(tm time.Time) string { return tm.Format(time.DateOnly) }
	buy := func(date string, cents int64, st finance.Month) int64 {
		t.Helper()
		tx, err := s.AddTx(TxIn{Kind: finance.Expense, Date: d(date), Amount: cents,
			Category: CategoryRef{Name: "Mercado", Create: true}, CardID: id, Statement: st})
		if err != nil {
			t.Fatal(err)
		}
		return tx
	}
	cashDay := func(tx int64) string {
		t.Helper()
		e, err := s.st.Tx(tx)
		if err != nil {
			t.Fatal(err)
		}
		return day(e.CashDay())
	}
	a := buy("2026-11-20", 10_000, 0)
	if got := cashDay(a); got != "2026-12-10" {
		t.Fatalf("before: cash on %s", got)
	}

	mustInvalid(t, viewErr(s.SetStatementPaid(id, dec, d("2026-12-09"))), "futura")
	mustInvalid(t, viewErr(s.SetStatementPaid(id, dec, d("2026-09-30"))), "antes da fatura")
	mustInvalid(t, viewErr(s.SetStatementPaid(id, 0, d("2026-12-08"))), "mês")

	v, err := s.SetStatementPaid(id, dec, d("2026-12-08"))
	if err != nil || day(v.PaidOn) != "2026-12-08" || day(v.PayDay()) != "2026-12-08" || day(v.Due) != "2026-12-10" {
		t.Fatalf("paid: %+v %v", v.Statement, err)
	}
	if got := cashDay(a); got != "2026-12-08" {
		t.Fatalf("paid: cash on %s", got)
	}
	// a purchase found later on the same fatura follows its payment day
	if got := cashDay(buy("2026-12-01", 2_000, dec)); got != "2026-12-08" {
		t.Fatalf("late item: cash on %s", got)
	}
	// so does an edit
	if _, err := s.UpdateTx(a, TxIn{Date: d("2026-11-21"), Amount: 10_000, Category: CategoryRef{Name: "Mercado"}, CardID: id}); err != nil {
		t.Fatal(err)
	}
	if got := cashDay(a); got != "2026-12-08" {
		t.Fatalf("edited: cash on %s", got)
	}

	// the balance informed after paying holds it: nothing leaves again on the 10th
	if _, err := s.SetCash(d("2026-12-08"), 5_000_000, ""); err != nil {
		t.Fatal(err)
	}
	cf, err := s.CashProjection(1, "desligado")
	if err != nil || cf.Current != 5_000_000 || cf.Low != 5_000_000 {
		t.Fatalf("projection: %+v %v", cf, err)
	}
	// nor does it hold the card's limit once the day passed
	s.SetClock(func() time.Time { return d("2026-12-09") })
	if u, err := s.CardLimitUse(id); err != nil || u.Used != 0 {
		t.Fatalf("limit after paying: %+v %v", u, err)
	}

	// a declared total: its undetailed part is paid the same day; clearing the
	// total keeps the payment day
	if _, err := s.SetStatementTotal(id, dec, 20_000); err != nil {
		t.Fatal(err)
	}
	es, _, err := s.st.Entries(dec, dec)
	if err != nil {
		t.Fatal(err)
	}
	rest := false
	for _, e := range es {
		if e.StatementRest {
			rest = true
			if day(e.CashDay()) != "2026-12-08" || e.Amount != 8_000 {
				t.Fatalf("undetailed: %+v", e)
			}
		}
	}
	if !rest {
		t.Fatal("no undetailed part")
	}
	if v, err := s.SetStatementTotal(id, dec, 0); err != nil || v.HasTotal || day(v.PaidOn) != "2026-12-08" {
		t.Fatalf("total cleared: %+v %v", v.Statement, err)
	}

	// moving the due day keeps a paid fatura on its payment day
	if _, err := s.SaveCard(CardIn{ID: id, Name: "Nubank", ClosingDay: 3, DueDay: 12, Active: true}); err != nil {
		t.Fatal(err)
	}
	if got := cashDay(a); got != "2026-12-08" {
		t.Fatalf("due day moved: cash on %s", got)
	}

	// clearing: back to the due date
	v, err = s.SetStatementPaid(id, dec, time.Time{})
	if err != nil || !v.PaidOn.IsZero() || v.HasTotal {
		t.Fatalf("cleared: %+v %v", v.Statement, err)
	}
	if got := cashDay(a); got != "2026-12-12" {
		t.Fatalf("cleared: cash on %s", got)
	}
}

func viewErr(_ StatementView, err error) error { return err }
