package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// tabBanks is the profile tab with the Open Finance (Pluggy) connections.
const tabBanks = "open-finance"

// pluggyConnectJS is the Pluggy Connect widget, pinned with its SRI hash
// (cdn.pluggy.ai/pluggy-connect/v2.8.2). The page loads it only when the user
// clicks "Conectar banco"; it opens connect.pluggy.ai in an iframe.
const (
	pluggyConnectJS  = "https://cdn.pluggy.ai/pluggy-connect/v2.8.2/pluggy-connect.js"
	pluggyConnectSRI = "sha384-TiENJGtPLgAoIa1MVo8Euy1JSwDECMBKmbxMFz5b+nMo/A6DdIwvMk1JnYnkM2pv"
)

// openFinanceCSP widens the default policy just for the Open Finance tab:
// the widget script from cdn.pluggy.ai and its iframe on connect.pluggy.ai.
const openFinanceCSP = "default-src 'self'; img-src 'self' data: https://*.googleusercontent.com https://*.pluggy.ai; " +
	"style-src 'self' 'unsafe-inline'; script-src 'self' https://cdn.pluggy.ai; frame-src https://connect.pluggy.ai; " +
	"connect-src 'self' https://*.pluggy.ai; frame-ancestors 'none'; form-action 'self'; base-uri 'none'; object-src 'none'"

func (s *Server) openFinancePage(w http.ResponseWriter, r *http.Request) {
	if !svcOf(r).OpenFinanceEnabled() {
		http.NotFound(w, r)
		return
	}
	data, err := s.profileData(r, tabBanks)
	if err != nil {
		s.fail(w, err)
		return
	}
	w.Header().Set("Content-Security-Policy", openFinanceCSP)
	s.render(w, r, "profile", data)
}

// openFinanceToken answers {"token": "..."} for the widget. id (optional)
// reopens an existing connection to renew it.
func (s *Server) openFinanceToken(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.FormValue("id"), 10, 64)
	tok, err := svcOf(r).OpenFinanceConnectToken(id)
	if err != nil {
		s.fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"token": tok})
}

// linkOpenFinance saves the connection the widget created (item_id from its
// onSuccess) and opens the review of its first import.
func (s *Server) linkOpenFinance(w http.ResponseWriter, r *http.Request) {
	var from time.Time
	if v := strings.TrimSpace(r.FormValue("import_from")); v != "" {
		t, err := time.Parse("2006-01-02", v)
		if err != nil {
			badRequest(w, "data inicial inválida")
			return
		}
		from = t
	}
	it, err := svcOf(r).LinkOpenFinance(r.FormValue("item_id"), from)
	if err != nil {
		s.fail(w, err)
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/perfil/open-finance/%d/revisar", it.ID), http.StatusSeeOther)
}

// reviewOpenFinance shows what importing a connection would do, before
// anything is saved.
func (s *Server) reviewOpenFinance(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || !svcOf(r).OpenFinanceEnabled() {
		http.NotFound(w, r)
		return
	}
	p, err := svcOf(r).PreviewOpenFinance(id)
	if err != nil {
		s.fail(w, err)
		return
	}
	data, err := s.profileData(r, tabBanks)
	if err != nil {
		s.fail(w, err)
		return
	}
	data["OFPreview"] = p
	s.render(w, r, "profile", data)
}

func (s *Server) importOpenFinance(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	r.ParseForm()
	res, err := svcOf(r).ImportOpenFinance(id, r.PostForm["exclude"])
	if err != nil {
		s.fail(w, err)
		return
	}
	msg := "Importado" + syncSummary(res.Imported)
	if res.Recurrence > 0 {
		msg += fmt.Sprintf(" (%d confirmando recorrências)", res.Recurrence)
	}
	if res.Discarded > 0 {
		msg += fmt.Sprintf("; %d desconsiderado(s)", res.Discarded)
	}
	profileDone(w, r, tabBanks, msg)
}

func (s *Server) syncOpenFinance(w http.ResponseWriter, r *http.Request) {
	res, err := svcOf(r).SyncOpenFinance()
	if err != nil {
		s.fail(w, err)
		return
	}
	msg := "Sincronizado" + syncSummary(res.Imported)
	for _, it := range res.Items {
		switch {
		case it.Waiting:
			msg += ". " + it.Connector + ": revise a primeira importação"
		case it.Error != "":
			msg += ". " + it.Connector + ": " + it.Error
		}
	}
	profileDone(w, r, tabBanks, msg)
}

func syncSummary(n int) string {
	switch n {
	case 0:
		return ": nenhum lançamento novo"
	case 1:
		return ": 1 lançamento novo"
	}
	return fmt.Sprintf(": %d lançamentos novos", n)
}

func (s *Server) unlinkOpenFinance(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err := svcOf(r).UnlinkOpenFinance(id); err != nil {
		s.fail(w, err)
		return
	}
	profileDone(w, r, tabBanks, "Conexão removida (os lançamentos importados ficam)")
}

// setOpenFinanceBank turns importing the bank account on (then asks for a
// review) or off.
func (s *Server) setOpenFinanceBank(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	on := r.FormValue("on") == "1"
	if err := svcOf(r).SetOpenFinanceBank(id, on); err != nil {
		s.fail(w, err)
		return
	}
	if on {
		http.Redirect(w, r, fmt.Sprintf("/perfil/open-finance/%d/revisar", id), http.StatusSeeOther)
		return
	}
	profileDone(w, r, tabBanks, "Conta desligada: só o cartão entra")
}
