package app

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// Binance is the exchange reached with a wallet's own API key. The app only
// ever calls read endpoints; Permissions lets it refuse a key that could do
// anything else.
type Binance interface {
	// Permissions is the key's apiRestrictions: every enable*/permits* flag.
	Permissions(ctx context.Context) (map[string]bool, error)
	// Balances lists what the account holds: spot, funding and Simple Earn
	// (flexible and locked), amounts > 0 only.
	Balances(ctx context.Context) ([]CryptoBalance, error)
	// Prices is the last price of every symbol ("BTCBRL" → 350000.0).
	Prices(ctx context.Context) (map[string]float64, error)
	// FiatFlows is the money that entered or left the account in fiat since
	// `from`: completed deposits, withdrawals and direct buys (card, bank).
	FiatFlows(ctx context.Context, from time.Time) ([]FiatFlow, error)
}

// FiatFlow is fiat that entered (deposit, buy) or left (withdraw) Binance.
type FiatFlow struct {
	Kind     string // deposit | withdraw | buy
	Currency string // BRL, USD...
	Amount   float64
	At       time.Time
}

// CryptoBalance is an amount of one asset in one wallet.
type CryptoBalance struct {
	Asset  string
	Wallet string // spot | funding | earn
	Amount float64
}

// binanceURL is the Binance API (tests point it to a fake server).
var binanceURL = "https://api.binance.com"

// BinanceHTTP is the Binance of api.binance.com, signing requests with
// HMAC-SHA256 as Binance asks.
type BinanceHTTP struct {
	APIKey, Secret string
	Client         *http.Client
}

func NewBinance(apiKey, secret string) *BinanceHTTP {
	return &BinanceHTTP{APIKey: apiKey, Secret: secret, Client: &http.Client{Timeout: 20 * time.Second}}
}

// binanceError is an error answered by Binance ({"code": -2015, "msg": ...}).
type binanceError struct {
	status int
	code   int
	msg    string
}

func (e *binanceError) Error() string {
	return fmt.Sprintf("Binance: HTTP %d (código %d) %s", e.status, e.code, e.msg)
}

// signed calls an endpoint that needs the key: timestamp + signature.
func (b *BinanceHTTP) signed(ctx context.Context, method, path string, q url.Values, out any) error {
	if q == nil {
		q = url.Values{}
	}
	q.Set("timestamp", strconv.FormatInt(time.Now().UnixMilli(), 10))
	q.Set("recvWindow", "10000")
	payload := q.Encode()
	mac := hmac.New(sha256.New, []byte(b.Secret))
	mac.Write([]byte(payload))
	return b.do(ctx, method, path+"?"+payload+"&signature="+hex.EncodeToString(mac.Sum(nil)), true, out)
}

func (b *BinanceHTTP) do(ctx context.Context, method, pathQuery string, withKey bool, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, binanceURL+pathQuery, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if withKey {
		req.Header.Set("X-MBX-APIKEY", b.APIKey)
	}
	res, err := b.Client.Do(req)
	if err != nil {
		return fmt.Errorf("Binance: %w", err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 16<<20))
	if err != nil {
		return err
	}
	if res.StatusCode >= 300 {
		var e struct {
			Code int    `json:"code"`
			Msg  string `json:"msg"`
		}
		json.Unmarshal(data, &e)
		return &binanceError{res.StatusCode, e.Code, e.Msg}
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("Binance: resposta inválida: %v", err)
	}
	return nil
}

func (b *BinanceHTTP) Permissions(ctx context.Context) (map[string]bool, error) {
	var raw map[string]any
	if err := b.signed(ctx, http.MethodGet, "/sapi/v1/account/apiRestrictions", nil, &raw); err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for k, v := range raw {
		if on, ok := v.(bool); ok {
			out[k] = on
		}
	}
	return out, nil
}

// num reads Binance's decimal strings ("0.00120000").
func num(s string) float64 {
	f, _ := strconv.ParseFloat(s, 64)
	return f
}

// earnPageSize and earnMaxPages bound the Simple Earn listings.
const (
	earnPageSize = 100
	earnMaxPages = 20
)

func (b *BinanceHTTP) Balances(ctx context.Context) ([]CryptoBalance, error) {
	var out []CryptoBalance
	add := func(asset, wallet string, amount float64) {
		if amount > 0 {
			out = append(out, CryptoBalance{Asset: asset, Wallet: wallet, Amount: amount})
		}
	}

	var spot struct {
		Balances []struct {
			Asset  string `json:"asset"`
			Free   string `json:"free"`
			Locked string `json:"locked"`
		} `json:"balances"`
	}
	q := url.Values{}
	q.Set("omitZeroBalances", "true")
	if err := b.signed(ctx, http.MethodGet, "/api/v3/account", q, &spot); err != nil {
		return nil, err
	}
	for _, x := range spot.Balances {
		add(x.Asset, "spot", num(x.Free)+num(x.Locked))
	}

	// funding: a read despite the POST (Binance's own choice for this endpoint)
	var funding []struct {
		Asset    string `json:"asset"`
		Free     string `json:"free"`
		Locked   string `json:"locked"`
		Freeze   string `json:"freeze"`
		Withdraw string `json:"withdrawing"`
	}
	if err := b.signed(ctx, http.MethodPost, "/sapi/v1/asset/get-funding-asset", nil, &funding); err != nil {
		return nil, err
	}
	for _, x := range funding {
		add(x.Asset, "funding", num(x.Free)+num(x.Locked)+num(x.Freeze)+num(x.Withdraw))
	}

	for _, kind := range []string{"flexible", "locked"} {
		for page := 1; page <= earnMaxPages; page++ {
			var res struct {
				Rows []struct {
					Asset       string `json:"asset"`
					TotalAmount string `json:"totalAmount"` // flexible
					Amount      string `json:"amount"`      // locked
				} `json:"rows"`
				Total int `json:"total"`
			}
			q := url.Values{}
			q.Set("current", strconv.Itoa(page))
			q.Set("size", strconv.Itoa(earnPageSize))
			if err := b.signed(ctx, http.MethodGet, "/sapi/v1/simple-earn/"+kind+"/position", q, &res); err != nil {
				return nil, err
			}
			for _, x := range res.Rows {
				add(x.Asset, "earn", num(x.TotalAmount)+num(x.Amount))
			}
			if len(res.Rows) < earnPageSize || page*earnPageSize >= res.Total {
				break
			}
		}
	}
	return out, nil
}

func (b *BinanceHTTP) Prices(ctx context.Context) (map[string]float64, error) {
	var res []struct {
		Symbol string `json:"symbol"`
		Price  string `json:"price"`
	}
	if err := b.do(ctx, http.MethodGet, "/api/v3/ticker/price", false, &res); err != nil {
		return nil, err
	}
	out := make(map[string]float64, len(res))
	for _, x := range res {
		out[x.Symbol] = num(x.Price)
	}
	return out, nil
}

// fiatMaxPages bounds the fiat history listings (500 rows per page).
const fiatMaxPages = 20

// fiatOK are the statuses of fiat orders and payments that moved money.
var fiatOK = map[string]bool{"Successful": true, "Finished": true, "Completed": true}

// FiatFlows reads, from `from` to now: BRL/fiat deposits and withdrawals
// (/sapi/v1/fiat/orders, heavy in Binance's rate limit: one call per type
// covering the whole period) and buys paid straight from a card or bank
// (/sapi/v1/fiat/payments). Buys paid with the "Cash Balance" spend a deposit
// already counted, so they are left out.
func (b *BinanceHTTP) FiatFlows(ctx context.Context, from time.Time) ([]FiatFlow, error) {
	var out []FiatFlow
	list := func(path, txType string, each func(row map[string]any)) error {
		for page := 1; page <= fiatMaxPages; page++ {
			var res struct {
				Data []map[string]any `json:"data"`
			}
			q := url.Values{}
			q.Set("transactionType", txType)
			q.Set("beginTime", strconv.FormatInt(from.UnixMilli(), 10))
			q.Set("endTime", strconv.FormatInt(time.Now().UnixMilli(), 10))
			q.Set("page", strconv.Itoa(page))
			q.Set("rows", "500")
			if err := b.signed(ctx, http.MethodGet, path, q, &res); err != nil {
				return err
			}
			for _, row := range res.Data {
				if st, _ := row["status"].(string); fiatOK[st] {
					each(row)
				}
			}
			if len(res.Data) < 500 {
				return nil
			}
		}
		return nil
	}
	str := func(row map[string]any, k string) string { v, _ := row[k].(string); return v }
	at := func(row map[string]any) time.Time {
		ms, _ := row["createTime"].(float64)
		return time.UnixMilli(int64(ms)).UTC()
	}
	if err := list("/sapi/v1/fiat/orders", "0", func(r map[string]any) {
		// indicatedAmount: what left the bank (the fee is part of the cost)
		amt := num(str(r, "indicatedAmount"))
		if amt == 0 {
			amt = num(str(r, "amount"))
		}
		out = append(out, FiatFlow{"deposit", str(r, "fiatCurrency"), amt, at(r)})
	}); err != nil {
		return nil, err
	}
	if err := list("/sapi/v1/fiat/orders", "1", func(r map[string]any) {
		// amount: what came back to the bank, after the fee
		out = append(out, FiatFlow{"withdraw", str(r, "fiatCurrency"), num(str(r, "amount")), at(r)})
	}); err != nil {
		return nil, err
	}
	if err := list("/sapi/v1/fiat/payments", "0", func(r map[string]any) {
		if str(r, "paymentMethod") == "Cash Balance" {
			return
		}
		out = append(out, FiatFlow{"buy", str(r, "fiatCurrency"), num(str(r, "sourceAmount")), at(r)})
	}); err != nil {
		return nil, err
	}
	return out, nil
}
