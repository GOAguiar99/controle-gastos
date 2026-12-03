package web

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"controle-gastos/internal/app"
)

// tabBinance is the profile tab with the read-only Binance key and balances.
const tabBinance = "binance"

// bnTimeout bounds a refresh started from the screen (a handful of Binance
// calls), detached from the request like the Open Finance sync.
const bnTimeout = time.Minute

func (s *Server) saveBinanceKey(w http.ResponseWriter, r *http.Request) {
	svc, cancel := svcOf(r).Detached(bnTimeout)
	defer cancel()
	info, err := svc.SaveBinanceKey(r.FormValue("api_key"), r.FormValue("secret_key"))
	if err != nil && !info.Configured {
		s.fail(w, err)
		return
	}
	msg := "Chave da Binance salva (só leitura)"
	if err != nil {
		msg += ", mas a leitura dos saldos falhou: " + app.ErrMessage(err)
	}
	profileDone(w, r, tabBinance, msg)
}

func (s *Server) refreshBinance(w http.ResponseWriter, r *http.Request) {
	svc, cancel := svcOf(r).Detached(bnTimeout)
	defer cancel()
	if _, err := svc.RefreshBinance(); err != nil {
		if app.IsValidation(err) {
			profileDone(w, r, tabBinance, "Não atualizou: "+app.ErrMessage(err))
			return
		}
		logErr(err)
		profileDone(w, r, tabBinance, "Não atualizou: não foi possível falar com a Binance agora")
		return
	}
	profileDone(w, r, tabBinance, "Saldos atualizados")
}

func (s *Server) deleteBinanceKey(w http.ResponseWriter, r *http.Request) {
	if err := svcOf(r).DeleteBinanceKey(); err != nil {
		s.fail(w, err)
		return
	}
	profileDone(w, r, tabBinance, "Chave da Binance removida")
}

// cryptoQty formats an asset amount the Brazilian way, up to 8 decimals
// without trailing zeros: 0.015 → "0,015", 1234.5 → "1.234,5".
func cryptoQty(v float64) string {
	s := strconv.FormatFloat(v, 'f', 8, 64)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	intPart, frac, _ := strings.Cut(s, ".")
	var b strings.Builder
	for i, c := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(c)
	}
	if frac != "" {
		b.WriteString("," + frac)
	}
	return b.String()
}

// walletName is how each Binance wallet reads on the screen.
func walletName(w string) string {
	switch w {
	case "spot":
		return "Spot"
	case "funding":
		return "Financiamento"
	case "earn":
		return "Earn"
	}
	return w
}
