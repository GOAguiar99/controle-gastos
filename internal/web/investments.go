package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"controle-gastos/internal/app"
	"controle-gastos/internal/db"
	"controle-gastos/internal/finance"
)

// The Investimentos page is where "Caixa hoje" leads: the cash with daily
// liquidity, the crypto at Binance (with what went into it and the gain) and
// the other assets, adding up to the net worth.

func investDone(w http.ResponseWriter, r *http.Request, msg string) {
	http.Redirect(w, r, "/investimentos?msg="+url.QueryEscape(msg), http.StatusSeeOther)
}

func (s *Server) investmentsPage(w http.ResponseWriter, r *http.Request) {
	if !svcOf(r).InvestmentsEnabled() {
		http.NotFound(w, r)
		return
	}
	inv, err := svcOf(r).Investments()
	if err != nil {
		s.fail(w, err)
		return
	}
	s.render(w, r, "investments", page{"Title": "Investimentos", "Inv": inv, "BNEnabled": svcOf(r).BinanceEnabled(),
		"Today": inv.Today, "EditID": formID(r, "editar"), "Stale": svcOf(r).InvestmentsStale()})
}

// assetFromForm parses the asset form; ranges are validated by the service.
func assetFromForm(r *http.Request) (db.Asset, error) {
	var a db.Asset
	if r.PathValue("id") != "" {
		id, err := pathID(r)
		if err != nil {
			return a, err
		}
		a.ID = id
	}
	a.Name = r.FormValue("name")
	v, err := finance.ParseMoney(r.FormValue("value"))
	if err != nil {
		return a, fmt.Errorf("valor inválido")
	}
	a.Value = v
	if a.ValueDate, err = time.Parse("2006-01-02", r.FormValue("value_date")); err != nil {
		return a, fmt.Errorf("data inválida")
	}
	if p := strings.TrimSpace(r.FormValue("appreciation")); p != "" {
		if a.AppreciationPct, err = parseRate(p); err != nil {
			return a, fmt.Errorf("valorização inválida")
		}
	}
	return a, nil
}

func (s *Server) saveAsset(w http.ResponseWriter, r *http.Request) {
	a, err := assetFromForm(r)
	if err != nil {
		badRequest(w, err.Error())
		return
	}
	if _, err := svcOf(r).SaveAsset(a); err != nil {
		s.fail(w, err)
		return
	}
	investDone(w, r, strings.TrimSpace(a.Name)+" salvo")
}

func (s *Server) deleteAsset(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	a, err := svcOf(r).DeleteAsset(id)
	if err != nil {
		s.fail(w, err)
		return
	}
	investDone(w, r, a.Name+" excluído")
}

func (s *Server) saveCryptoAdjust(w http.ResponseWriter, r *http.Request) {
	var cents int64
	if v := strings.TrimSpace(r.FormValue("adjust")); v != "" {
		neg := strings.HasPrefix(v, "-")
		c, err := finance.ParseMoney(strings.TrimPrefix(v, "-"))
		if err != nil {
			badRequest(w, "ajuste inválido")
			return
		}
		if cents = c; neg {
			cents = -c
		}
	}
	if _, err := svcOf(r).SetCryptoAdjustment(cents); err != nil {
		s.fail(w, err)
		return
	}
	investDone(w, r, "Ajuste do valor investido salvo")
}

func (s *Server) refreshCrypto(w http.ResponseWriter, r *http.Request) {
	svc, cancel := svcOf(r).Detached(bnTimeout)
	defer cancel()
	if _, err := svc.RefreshBinance(); err != nil {
		if !app.IsValidation(err) {
			logErr(err)
		}
		investDone(w, r, "Não atualizou: "+app.ErrMessage(err))
		return
	}
	investDone(w, r, "Cripto atualizada")
}

// refreshInvestments brings what is stale up to date (the page calls it in
// the background after rendering the stored values; force=1 is the
// "Atualizar" button) and says what changed, so the page reloads its numbers.
func (s *Server) refreshInvestments(w http.ResponseWriter, r *http.Request) {
	svc, cancel := svcOf(r).Detached(bnTimeout)
	defer cancel()
	f, err := svc.RefreshStale(r.FormValue("force") == "1")
	if err != nil {
		if !app.IsValidation(err) {
			logErr(err)
		}
		http.Error(w, app.ErrMessage(err), http.StatusBadRequest)
		return
	}
	msg := ""
	switch {
	case f.CryptoError != "":
		msg = "Cripto não atualizou: " + f.CryptoError
	case f.OFError != "":
		msg = "Saldos do Open Finance não atualizaram: " + f.OFError
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(map[string]any{"changed": f.Changed, "crypto": f.Crypto, "of_read": f.OFRead,
		"cash_updated": f.CashUpdated, "error": msg})
}

// saveInvestmentsModule turns the Investimentos module on or off (Preferências).
func (s *Server) saveInvestmentsModule(w http.ResponseWriter, r *http.Request) {
	on := r.FormValue("enabled") == "on"
	if err := svcOf(r).SetInvestmentsEnabled(on); err != nil {
		s.fail(w, err)
		return
	}
	msg := "Módulo de investimentos desativado"
	if on {
		msg = "Módulo de investimentos ativado: veja em Investimentos"
	}
	profileDone(w, r, tabPrefs, msg)
}
