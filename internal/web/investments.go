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
	if r.URL.Query().Get("ver") == "analise" {
		s.networthPage(w, r)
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

// networthPage is Investimentos → Analisar: the patrimônio over a period.
func (s *Server) networthPage(w http.ResponseWriter, r *http.Request) {
	h, err := svcOf(r).NetWorthHistory(r.URL.Query().Get("periodo"))
	if err != nil {
		s.fail(w, err)
		return
	}
	type series struct {
		Labels []string   `json:"labels"`
		Cash   []float64  `json:"cash"`
		Crypto []*float64 `json:"crypto"` // null: not recorded yet
		Assets []float64  `json:"assets"`
		Total  []float64  `json:"total"`
	}
	reais := func(c int64) float64 { return float64(c) / 100 }
	var ch series
	for _, p := range h.Points {
		ch.Labels = append(ch.Labels, p.Label)
		ch.Cash = append(ch.Cash, reais(p.Cash))
		ch.Assets = append(ch.Assets, reais(p.Assets))
		ch.Total = append(ch.Total, reais(p.Total))
		var c *float64
		if p.CryptoKnown {
			v := reais(p.Crypto)
			c = &v
		}
		ch.Crypto = append(ch.Crypto, c)
	}
	// the table: newest first, with the change from the point before
	type row struct {
		app.NetWorthPoint
		Delta    int64
		HasDelta bool
	}
	rows := make([]row, len(h.Points))
	for i, p := range h.Points {
		rw := row{NetWorthPoint: p}
		if i > 0 {
			rw.Delta, rw.HasDelta = p.Total-h.Points[i-1].Total, true
		}
		rows[len(h.Points)-1-i] = rw
	}
	periods := make([][2]string, 0, len(app.NetWorthPeriods))
	for _, p := range app.NetWorthPeriods {
		periods = append(periods, [2]string{p, map[string]string{"1m": "1 mês", "3m": "3 meses", "6m": "6 meses", "12m": "12 meses", "total": "Tudo"}[p]})
	}
	s.render(w, r, "networth", page{"Title": "Análise do patrimônio", "H": h, "Chart": ch, "Rows": rows, "Periods": periods,
		"First": h.Points[0], "Last": h.Points[len(h.Points)-1]})
}
