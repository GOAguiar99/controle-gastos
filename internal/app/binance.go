package app

import (
	"errors"
	"math"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"controle-gastos/internal/db"
	"controle-gastos/internal/finance"
)

// Binance (read-only): a wallet saves one Binance API key to see its crypto
// balances valued in reais. The app only ever reads, and it refuses — on save
// and on every refresh — a key that Binance says can do anything else
// (trade, withdraw, transfer, margin, futures...). Balances are only shown:
// they don't enter the cash, the income or the spending.

// binanceReadFlags are the apiRestrictions flags a read-only key may have on.
var binanceReadFlags = map[string]bool{"enableReading": true, "enableFixReadOnly": true}

// binanceFlagNames names the write permissions in the refusal message.
var binanceFlagNames = map[string]string{
	"enableSpotAndMarginTrading":   "negociar (spot/margem)",
	"enableWithdrawals":            "sacar",
	"enableInternalTransfer":       "transferir entre contas",
	"permitsUniversalTransfer":     "transferir entre carteiras",
	"enableMargin":                 "margem",
	"enableFutures":                "futuros",
	"enableVanillaOptions":         "opções",
	"enableFixApiTrade":            "negociar via FIX",
	"enablePortfolioMarginTrading": "margem de portfólio",
}

// ErrBinanceNotReadOnly is the message of a key with any write permission.
const binanceNotReadOnlyMsg = "a chave da Binance precisa ser só de leitura; desligue na Binance (Gerenciamento de API → Editar restrições): "

// checkReadOnly refuses a key that can do anything besides reading.
func checkReadOnly(perms map[string]bool) error {
	var bad []string
	for k, on := range perms {
		if !on || binanceReadFlags[k] || !(strings.HasPrefix(k, "enable") || strings.HasPrefix(k, "permits")) {
			continue
		}
		name := binanceFlagNames[k]
		if name == "" {
			name = k
		}
		bad = append(bad, name)
	}
	if len(bad) > 0 {
		sort.Strings(bad)
		return invalid("%s%s", binanceNotReadOnlyMsg, strings.Join(bad, ", "))
	}
	if !perms["enableReading"] {
		return invalid("a chave da Binance não tem permissão de leitura: ative \"Enable Reading\" na Binance")
	}
	return nil
}

// binanceErr turns a Binance refusal into a message the person can act on.
func binanceErr(err error) error {
	var be *binanceError
	if errors.As(err, &be) {
		switch {
		case be.code == -2015 || be.code == -2014 || be.code == -2008 || be.code == -1022 || be.status == http.StatusUnauthorized:
			return invalid("a Binance recusou a chave: confira a API key e o secret (e, se a chave tiver restrição de IP, libere o IP do servidor)")
		case be.status == http.StatusUnavailableForLegalReasons:
			return invalid("a Binance não atende o servidor do app a partir da região onde ele está")
		case be.code == -1021:
			return invalid("a Binance recusou o horário do pedido: tente de novo")
		}
	}
	return err
}

// BinanceInfo is what the screen and the assistant see: never the secret.
type BinanceInfo struct {
	Configured bool
	KeyHint    string // last 4 characters of the API key
	UpdatedAt  time.Time
	Holdings   []db.CryptoHolding // biggest first
	TotalCents int64
	SyncedAt   time.Time // last read of the balances (zero = never refreshed)
	PricedAt   time.Time // last revaluation with fresh prices
	SyncError  string
	// Cost basis: InvestedCents is read from Binance's fiat history (zero
	// InvestedAt = not read yet); AdjustCents is the manual adjustment.
	InvestedCents int64
	InvestedAt    time.Time
	InvestedError string
	AdjustCents   int64
}

// FreshAt is when the values were last brought up to date (balances or
// prices, whichever is newer).
func (b BinanceInfo) FreshAt() time.Time { return latest(b.SyncedAt, b.PricedAt) }

// HasBasis reports whether there is a cost basis to compare with.
func (b BinanceInfo) HasBasis() bool { return !b.InvestedAt.IsZero() || b.AdjustCents != 0 }

// BasisCents is how much went into the crypto, in reais.
func (b BinanceInfo) BasisCents() int64 { return b.InvestedCents + b.AdjustCents }

// GainCents is what the crypto is worth now minus what went into it.
func (b BinanceInfo) GainCents() int64 { return b.TotalCents - b.BasisCents() }

// GainPct is the gain over the basis, in percent (0 without a positive basis).
func (b BinanceInfo) GainPct() float64 {
	if b.BasisCents() <= 0 {
		return 0
	}
	return float64(b.GainCents()) / float64(b.BasisCents()) * 100
}

func binanceInfo(a db.BinanceAccount) BinanceInfo {
	hint := a.APIKey
	if len(hint) > 4 {
		hint = hint[len(hint)-4:]
	}
	return BinanceInfo{Configured: true, KeyHint: hint, UpdatedAt: a.UpdatedAt, Holdings: a.Holdings,
		TotalCents: a.TotalCents, SyncedAt: a.SyncedAt, PricedAt: a.PricedAt, SyncError: a.SyncError,
		InvestedCents: a.InvestedCents, InvestedAt: a.InvestedSyncedAt, InvestedError: a.InvestedError, AdjustCents: a.AdjustCents}
}

// BinanceEnabled reports whether the server can keep a Binance secret
// (APP_DATA_KEY set).
func (s *Service) BinanceEnabled() bool { return s.sealer != nil && s.bnFactory != nil }

// Binance returns the wallet's Binance key info and its last snapshot.
func (s *Service) Binance() (BinanceInfo, error) {
	if err := s.requireInvestments(); err != nil {
		return BinanceInfo{}, err
	}
	a, ok, err := s.st.BinanceAccount()
	if err != nil || !ok {
		return BinanceInfo{}, err
	}
	return binanceInfo(a), nil
}

var reBinanceKey = regexp.MustCompile(`^[A-Za-z0-9]{16,128}$`)

// SaveBinanceKey stores the wallet's Binance API key after Binance confirms
// it is read-only, then fetches the balances. The secret is sealed with the
// server key and never shown again.
func (s *Service) SaveBinanceKey(apiKey, secret string) (BinanceInfo, error) {
	if err := s.requireInvestments(); err != nil {
		return BinanceInfo{}, err
	}
	if !s.BinanceEnabled() {
		return BinanceInfo{}, invalid("o servidor ainda não tem a chave para guardar credenciais (APP_DATA_KEY): avise o administrador")
	}
	apiKey, secret = strings.TrimSpace(apiKey), strings.TrimSpace(secret)
	if !reBinanceKey.MatchString(apiKey) {
		return BinanceInfo{}, invalid("API key inválida: copie a da Binance (Gerenciamento de API)")
	}
	if !reBinanceKey.MatchString(secret) {
		return BinanceInfo{}, invalid("secret key inválida: copie a da Binance (ela só aparece quando a chave é criada)")
	}
	perms, err := s.bnFactory(apiKey, secret).Permissions(s.st.Context())
	if err != nil {
		return BinanceInfo{}, binanceErr(err)
	}
	if err := checkReadOnly(perms); err != nil {
		Audit("binance_key_refused", "ledger_id", s.st.LedgerID(), "reason", "not_read_only")
		return BinanceInfo{}, err
	}
	if err := s.st.SaveBinanceKey(apiKey, s.sealer.Seal(secret)); err != nil {
		return BinanceInfo{}, err
	}
	Audit("binance_key_saved", "ledger_id", s.st.LedgerID())
	return s.RefreshBinance()
}

// DeleteBinanceKey removes the wallet's Binance key and its snapshot. It works
// with the Investimentos module off too: a stored secret can always be removed.
func (s *Service) DeleteBinanceKey() error {
	if err := s.st.DeleteBinanceAccount(); err != nil {
		return err
	}
	Audit("binance_key_deleted", "ledger_id", s.st.LedgerID())
	return nil
}

// RefreshBinance fetches the balances now and saves them as the snapshot. A
// failure is recorded on the account (the old snapshot stays) and returned;
// a key that stopped being read-only also loses its snapshot.
func (s *Service) RefreshBinance() (BinanceInfo, error) {
	if err := s.requireInvestments(); err != nil {
		return BinanceInfo{}, err
	}
	a, ok, err := s.st.BinanceAccount()
	if err != nil {
		return BinanceInfo{}, err
	}
	if !ok {
		return BinanceInfo{}, invalid("cadastre a sua chave da Binance (só leitura) em Perfil → Binance")
	}
	if !s.BinanceEnabled() {
		return binanceInfo(a), invalid("o servidor ainda não tem a chave para ler credenciais (APP_DATA_KEY): avise o administrador")
	}
	secret, err := s.sealer.Open(a.SecretEnc)
	if err != nil {
		Audit("binance_secret_unreadable", "ledger_id", s.st.LedgerID())
		return binanceInfo(a), s.binanceFail(invalid("não foi possível ler a chave guardada: cadastre-a de novo"), false)
	}
	c := s.bnFactory(a.APIKey, secret)
	ctx := s.st.Context()
	perms, err := c.Permissions(ctx)
	if err != nil {
		return binanceInfo(a), s.binanceFail(binanceErr(err), false)
	}
	if err := checkReadOnly(perms); err != nil {
		Audit("binance_key_refused", "ledger_id", s.st.LedgerID(), "reason", "not_read_only")
		return binanceInfo(a), s.binanceFail(err, true)
	}
	bals, err := c.Balances(ctx)
	if err != nil {
		return binanceInfo(a), s.binanceFail(binanceErr(err), false)
	}
	prices, err := c.Prices(ctx)
	if err != nil {
		return binanceInfo(a), s.binanceFail(binanceErr(err), false)
	}
	h, total := valueCrypto(bals, prices)
	now := s.now()
	if err := s.st.SaveBinanceSnapshot(h, total, now); err != nil {
		return binanceInfo(a), err
	}
	a.Holdings, a.TotalCents, a.SyncedAt, a.PricedAt, a.SyncError = h, total, now, now, ""
	if err := s.refreshInvested(c, &a); err != nil {
		return binanceInfo(a), err
	}
	return binanceInfo(a), s.st.RecordCryptoDay(s.Today())
}

// binanceHistoryEvery is how often the fiat history is read again: it is
// heavy in Binance's rate limit (45000 of the account's weight per call).
const binanceHistoryEvery = time.Hour

// binanceSince is when the history starts (Binance opened in July 2017).
var binanceSince = time.Date(2017, 7, 1, 0, 0, 0, 0, time.UTC)

// refreshInvested reads the cost basis from Binance's fiat history, at most
// every binanceHistoryEvery. A failure is recorded on the account and the last
// basis stays: the balances are still good.
func (s *Service) refreshInvested(c Binance, a *db.BinanceAccount) error {
	now := s.now()
	if !a.InvestedSyncedAt.IsZero() && now.Sub(a.InvestedSyncedAt) < binanceHistoryEvery && a.InvestedError == "" {
		return nil
	}
	flows, err := c.FiatFlows(s.st.Context(), binanceSince)
	if err == nil {
		var cents int64
		if cents, err = s.investedCents(flows); err == nil {
			a.InvestedCents, a.InvestedSyncedAt, a.InvestedError = cents, now, ""
			return s.st.SaveBinanceInvested(cents, now)
		}
	}
	a.InvestedError = "não foi possível ler o histórico de depósitos: " + ErrMessage(binanceErr(err))
	return s.st.MarkBinanceInvestedError(a.InvestedError)
}

// investedCents is the net money that entered Binance, in reais: deposits
// and direct buys minus withdrawals, each converted by the PTAX of its day
// when not in reais.
func (s *Service) investedCents(flows []FiatFlow) (int64, error) {
	var sum float64
	for _, f := range flows {
		amt := f.Amount
		if f.Currency != "" && f.Currency != finance.BRLCode {
			q, err := s.Rate(f.Currency, finance.DateOnly(f.At))
			if err != nil {
				return 0, err
			}
			amt *= q.Rate
		}
		if f.Kind == "withdraw" {
			amt = -amt
		}
		sum += amt
	}
	return int64(math.Round(sum * 100)), nil
}

// SetCryptoAdjustment sets the manual part of the crypto cost basis, in
// cents: positive for money invested elsewhere (crypto that arrived from
// another exchange or wallet), negative for crypto moved out of Binance.
func (s *Service) SetCryptoAdjustment(cents int64) (BinanceInfo, error) {
	if err := s.requireInvestments(); err != nil {
		return BinanceInfo{}, err
	}
	a, ok, err := s.st.BinanceAccount()
	if err != nil {
		return BinanceInfo{}, err
	}
	if !ok {
		return BinanceInfo{}, invalid("cadastre a sua chave da Binance (só leitura) em Perfil → Binance")
	}
	if cents > 1e13 || cents < -1e13 {
		return BinanceInfo{}, invalid("ajuste fora do limite")
	}
	if err := s.st.SetBinanceAdjust(cents); err != nil {
		return BinanceInfo{}, err
	}
	a.AdjustCents = cents
	if a.SyncedAt.IsZero() {
		return binanceInfo(a), nil
	}
	return binanceInfo(a), s.st.RecordCryptoDay(s.Today())
}

// binanceFail records the error of a refresh and returns it.
func (s *Service) binanceFail(err error, clear bool) error {
	if merr := s.st.MarkBinanceError(ErrMessage(err), clear); merr != nil {
		return merr
	}
	return err
}

// assetBRL is the price of one unit of asset in reais from Binance's own
// pairs: direct (XBRL), or through USDT/USDC (× USDTBRL) or BTC (× BTCBRL).
// 0 = no route found.
func assetBRL(asset string, p map[string]float64) float64 {
	if asset == "BRL" {
		return 1
	}
	if v := p[asset+"BRL"]; v > 0 {
		return v
	}
	usdt := p["USDTBRL"]
	if usdt > 0 {
		switch asset {
		case "USDT":
			return usdt
		case "USDC", "FDUSD":
			if v := p[asset+"USDT"]; v > 0 {
				return v * usdt
			}
			return usdt
		}
		for _, q := range []string{"USDT", "USDC", "FDUSD"} {
			if v := p[asset+q]; v > 0 {
				return v * usdt
			}
		}
	}
	btc := p["BTCBRL"]
	if btc == 0 && usdt > 0 {
		btc = p["BTCUSDT"] * usdt
	}
	if v := p[asset+"BTC"]; v > 0 && btc > 0 {
		return v * btc
	}
	return 0
}

// valueCrypto merges the balances per asset and wallet and values them in
// reais, biggest first. Spot "LD…" tokens are Simple Earn receipts already
// listed under earn, so they are left out when that asset is in earn.
func valueCrypto(bals []CryptoBalance, prices map[string]float64) ([]db.CryptoHolding, int64) {
	inEarn := map[string]bool{}
	for _, b := range bals {
		if b.Wallet == "earn" {
			inEarn[b.Asset] = true
		}
	}
	type key struct{ asset, wallet string }
	sum := map[key]float64{}
	var order []key
	for _, b := range bals {
		if b.Amount <= 0 {
			continue
		}
		if b.Wallet == "spot" && strings.HasPrefix(b.Asset, "LD") && inEarn[strings.TrimPrefix(b.Asset, "LD")] {
			continue
		}
		k := key{b.Asset, b.Wallet}
		if _, ok := sum[k]; !ok {
			order = append(order, k)
		}
		sum[k] += b.Amount
	}
	out := make([]db.CryptoHolding, 0, len(order))
	var total int64
	for _, k := range order {
		price := assetBRL(k.asset, prices)
		cents := int64(math.Round(sum[k] * price * 100))
		out = append(out, db.CryptoHolding{Asset: k.asset, Wallet: k.wallet, Amount: sum[k], PriceBRL: price, ValueCents: cents})
		total += cents
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].ValueCents != out[j].ValueCents {
			return out[i].ValueCents > out[j].ValueCents
		}
		return out[i].Asset < out[j].Asset
	})
	return out, total
}
