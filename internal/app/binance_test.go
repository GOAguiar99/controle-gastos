package app

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"controle-gastos/internal/db"
	"controle-gastos/internal/db/dbtest"
)

type fakeBinance struct {
	perms     map[string]bool
	bals      []CryptoBalance
	prices    map[string]float64
	err       error
	key       string
	flows     []FiatFlow
	flowsErr  error
	flowsN    int // how many times the history was read
	balN      int // how many times the balances were read
	pricesN   int // how many times the prices were read
	pricesErr error
}

func (f *fakeBinance) Permissions(context.Context) (map[string]bool, error) { return f.perms, f.err }
func (f *fakeBinance) Balances(context.Context) ([]CryptoBalance, error) {
	f.balN++
	return f.bals, nil
}
func (f *fakeBinance) Prices(context.Context) (map[string]float64, error) {
	f.pricesN++
	return f.prices, f.pricesErr
}
func (f *fakeBinance) FiatFlows(context.Context, time.Time) ([]FiatFlow, error) {
	f.flowsN++
	return f.flows, f.flowsErr
}

const (
	testBNKey    = "AbCdEfGh1234567890abcdWXYZ"
	testBNSecret = "s3cr3tS3CR3Ts3cr3tS3CR3T00"
)

func readOnlyPerms() map[string]bool {
	return map[string]bool{"enableReading": true, "enableWithdrawals": false, "enableSpotAndMarginTrading": false,
		"enableInternalTransfer": false, "permitsUniversalTransfer": false, "enableFutures": false, "ipRestrict": true}
}

func binanceService(t *testing.T, f *fakeBinance) *Service {
	t.Helper()
	svc := New(dbtest.Ledger(t), time.UTC)
	svc.SetClock(func() time.Time { return time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC) })
	sealer, err := NewSealer(strings.Repeat("ab", 32))
	if err != nil {
		t.Fatal(err)
	}
	svc.SetBinanceAccess(func(k, _ string) Binance { f.key = k; return f }, sealer)
	if err := svc.SetInvestmentsEnabled(true); err != nil {
		t.Fatal(err)
	}
	return svc
}

func TestBinanceSaveRefusesWriteKeys(t *testing.T) {
	f := &fakeBinance{perms: readOnlyPerms()}
	svc := binanceService(t, f)

	f.perms["enableWithdrawals"] = true
	f.perms["enableSpotAndMarginTrading"] = true
	_, err := svc.SaveBinanceKey(testBNKey, testBNSecret)
	if !IsValidation(err) || !strings.Contains(err.Error(), "só de leitura") || !strings.Contains(err.Error(), "sacar") || !strings.Contains(err.Error(), "negociar") {
		t.Fatalf("write key accepted: %v", err)
	}
	// unknown future write flags are refused too
	f.perms = readOnlyPerms()
	f.perms["enableSomethingNew"] = true
	if _, err := svc.SaveBinanceKey(testBNKey, testBNSecret); !IsValidation(err) || !strings.Contains(err.Error(), "enableSomethingNew") {
		t.Fatalf("unknown flag: %v", err)
	}
	f.perms = readOnlyPerms()
	f.perms["enableReading"] = false
	if _, err := svc.SaveBinanceKey(testBNKey, testBNSecret); !IsValidation(err) || !strings.Contains(err.Error(), "leitura") {
		t.Fatalf("no reading: %v", err)
	}
	f.perms, f.err = nil, &binanceError{status: 401, code: -2015, msg: "Invalid API-key"}
	if _, err := svc.SaveBinanceKey(testBNKey, testBNSecret); !IsValidation(err) || !strings.Contains(err.Error(), "recusou a chave") {
		t.Fatalf("bad key: %v", err)
	}
	f.err = &binanceError{status: 400, code: -2008, msg: "Invalid Api-Key ID."}
	if _, err := svc.SaveBinanceKey(testBNKey, testBNSecret); !IsValidation(err) || !strings.Contains(err.Error(), "recusou a chave") {
		t.Fatalf("unknown key id: %v", err)
	}
	f.err = &binanceError{status: 451, msg: "restricted location"}
	if _, err := svc.SaveBinanceKey(testBNKey, testBNSecret); !IsValidation(err) || !strings.Contains(err.Error(), "região") {
		t.Fatalf("geo-blocked: %v", err)
	}
	if _, err := svc.SaveBinanceKey("short", testBNSecret); !IsValidation(err) {
		t.Fatalf("short key: %v", err)
	}
	if info, err := svc.Binance(); err != nil || info.Configured {
		t.Fatalf("nothing should be saved: %+v %v", info, err)
	}
}

func TestBinanceSaveAndRefresh(t *testing.T) {
	f := &fakeBinance{perms: readOnlyPerms(),
		bals: []CryptoBalance{
			{"BTC", "spot", 0.01}, {"BTC", "spot", 0.005}, {"ETH", "funding", 1},
			{"LDBTC", "spot", 0.2}, {"BTC", "earn", 0.2}, // earn receipt: counted once, under earn
			{"USDT", "spot", 100}, {"SOL", "spot", 2}, {"BRL", "funding", 50}, {"XYZ", "spot", 3},
		},
		prices: map[string]float64{"BTCBRL": 500000, "ETHBRL": 20000, "USDTBRL": 5.5, "SOLUSDT": 200},
	}
	svc := binanceService(t, f)
	info, err := svc.SaveBinanceKey("  "+testBNKey+" ", testBNSecret)
	if err != nil {
		t.Fatal(err)
	}
	if f.key != testBNKey || !info.Configured || info.KeyHint != "WXYZ" || info.SyncError != "" || info.SyncedAt.IsZero() {
		t.Fatalf("info: %+v", info)
	}
	// earn BTC 100000, ETH 20000, spot BTC 7500, SOL 2200, USDT 550, BRL 50, XYZ 0 (no price)
	want := []struct {
		asset, wallet string
		cents         int64
	}{{"BTC", "earn", 10000000}, {"ETH", "funding", 2000000}, {"BTC", "spot", 750000}, {"SOL", "spot", 220000},
		{"USDT", "spot", 55000}, {"BRL", "funding", 5000}, {"XYZ", "spot", 0}}
	if len(info.Holdings) != len(want) {
		t.Fatalf("holdings: %+v", info.Holdings)
	}
	for i, w := range want {
		h := info.Holdings[i]
		if h.Asset != w.asset || h.Wallet != w.wallet || h.ValueCents != w.cents {
			t.Fatalf("holding %d: %+v, want %+v", i, h, w)
		}
	}
	if info.TotalCents != 13030000 {
		t.Fatalf("total: %d", info.TotalCents)
	}
	// the snapshot is stored
	got, err := svc.Binance()
	if err != nil || got.TotalCents != info.TotalCents || len(got.Holdings) != len(want) {
		t.Fatalf("stored: %+v %v", got, err)
	}

	// the key gains trading rights later: refresh refuses and drops the data
	f.perms["enableSpotAndMarginTrading"] = true
	if _, err := svc.RefreshBinance(); !IsValidation(err) {
		t.Fatalf("refresh with write key: %v", err)
	}
	got, _ = svc.Binance()
	if got.TotalCents != 0 || len(got.Holdings) != 0 || !strings.Contains(got.SyncError, "só de leitura") {
		t.Fatalf("after write key: %+v", got)
	}

	// a transient failure keeps the old snapshot
	f.perms = readOnlyPerms()
	if _, err := svc.RefreshBinance(); err != nil {
		t.Fatal(err)
	}
	f.err = &binanceError{status: 500, code: -1000, msg: "oops"}
	if _, err := svc.RefreshBinance(); err == nil {
		t.Fatal("want error")
	}
	got, _ = svc.Binance()
	if got.TotalCents != 13030000 || got.SyncError == "" {
		t.Fatalf("snapshot kept: %+v", got)
	}

	if err := svc.DeleteBinanceKey(); err != nil {
		t.Fatal(err)
	}
	if got, _ := svc.Binance(); got.Configured {
		t.Fatal("still configured")
	}
	if _, err := svc.RefreshBinance(); !IsValidation(err) {
		t.Fatalf("refresh without key: %v", err)
	}
}

func TestBinanceNeedsDataKey(t *testing.T) {
	svc := New(dbtest.Ledger(t), time.UTC)
	svc.SetInvestmentsEnabled(true)
	if svc.BinanceEnabled() {
		t.Fatal("enabled without sealer")
	}
	if _, err := svc.SaveBinanceKey(testBNKey, testBNSecret); !IsValidation(err) || !strings.Contains(err.Error(), "APP_DATA_KEY") {
		t.Fatalf("got %v", err)
	}
}

// The real client signs every private request with HMAC-SHA256 of its query
// string and sends the key in X-MBX-APIKEY; prices need no key.
func TestBinanceHTTPClient(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v3/ticker/price" {
			q := r.URL.RawQuery
			i := strings.LastIndex(q, "&signature=")
			mac := hmac.New(sha256.New, []byte(testBNSecret))
			mac.Write([]byte(q[:i]))
			if i < 0 || q[i+len("&signature="):] != hex.EncodeToString(mac.Sum(nil)) || r.Header.Get("X-MBX-APIKEY") != testBNKey {
				w.WriteHeader(401)
				w.Write([]byte(`{"code":-2015,"msg":"Invalid API-key"}`))
				return
			}
		} else if r.Header.Get("X-MBX-APIKEY") != "" {
			t.Error("key sent to a public endpoint")
		}
		switch r.URL.Path {
		case "/sapi/v1/account/apiRestrictions":
			w.Write([]byte(`{"ipRestrict":false,"createTime":1,"enableReading":true,"enableWithdrawals":false}`))
		case "/api/v3/account":
			w.Write([]byte(`{"balances":[{"asset":"BTC","free":"0.5","locked":"0.1"},{"asset":"ETH","free":"0","locked":"0"}]}`))
		case "/sapi/v1/asset/get-funding-asset":
			if r.Method != http.MethodPost {
				t.Errorf("funding method %s", r.Method)
			}
			w.Write([]byte(`[{"asset":"USDT","free":"10","locked":"0","freeze":"1","withdrawing":"0"}]`))
		case "/sapi/v1/simple-earn/flexible/position":
			w.Write([]byte(`{"rows":[{"asset":"BNB","totalAmount":"2"}],"total":1}`))
		case "/sapi/v1/simple-earn/locked/position":
			w.Write([]byte(`{"rows":[{"asset":"DOT","amount":"30"}],"total":1}`))
		case "/api/v3/ticker/price":
			w.Write([]byte(`[{"symbol":"BTCBRL","price":"500000.00"}]`))
		case "/sapi/v1/fiat/orders":
			if r.URL.Query().Get("beginTime") == "" {
				t.Error("history without beginTime (Binance would return only 30 days)")
			}
			if r.URL.Query().Get("transactionType") == "0" {
				w.Write([]byte(`{"code":"000000","data":[
					{"fiatCurrency":"BRL","indicatedAmount":"1000.00","amount":"999.00","status":"Successful","createTime":1700000000000},
					{"fiatCurrency":"BRL","indicatedAmount":"500.00","amount":"500.00","status":"Failed","createTime":1700000000000}]}`))
			} else {
				w.Write([]byte(`{"code":"000000","data":[{"fiatCurrency":"BRL","indicatedAmount":"200.00","amount":"198.00","status":"Finished","createTime":1700000000000}]}`))
			}
		case "/sapi/v1/fiat/payments":
			w.Write([]byte(`{"code":"000000","data":[
				{"fiatCurrency":"BRL","sourceAmount":"300.00","status":"Completed","paymentMethod":"Credit Card","createTime":1700000000000},
				{"fiatCurrency":"BRL","sourceAmount":"700.00","status":"Completed","paymentMethod":"Cash Balance","createTime":1700000000000}]}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	old := binanceURL
	binanceURL = srv.URL
	defer func() { binanceURL = old }()

	ctx := context.Background()
	c := NewBinance(testBNKey, testBNSecret)
	perms, err := c.Permissions(ctx)
	if err != nil || !perms["enableReading"] || perms["enableWithdrawals"] || checkReadOnly(perms) != nil {
		t.Fatalf("perms: %v %v", perms, err)
	}
	bals, err := c.Balances(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]float64{}
	for _, b := range bals {
		got[b.Asset+"/"+b.Wallet] += b.Amount
	}
	if len(bals) != 4 || got["BTC/spot"] < 0.599 || got["USDT/funding"] != 11 || got["BNB/earn"] != 2 || got["DOT/earn"] != 30 {
		t.Fatalf("balances: %+v", bals)
	}
	if p, err := c.Prices(ctx); err != nil || p["BTCBRL"] != 500000 {
		t.Fatalf("prices: %v %v", p, err)
	}
	flows, err := c.FiatFlows(ctx, binanceSince)
	if err != nil {
		t.Fatal(err)
	}
	got = map[string]float64{}
	for _, f := range flows {
		got[f.Kind] += f.Amount
	}
	// the failed deposit and the buy paid from the balance are left out;
	// deposits count what left the bank, withdrawals what came back
	if len(flows) != 3 || got["deposit"] != 1000 || got["withdraw"] != 198 || got["buy"] != 300 {
		t.Fatalf("flows: %+v", flows)
	}
	_, err = NewBinance(testBNKey, "wrong-secret").Permissions(ctx)
	if e := binanceErr(err); !IsValidation(e) {
		t.Fatalf("wrong secret: %v", err)
	}
}

func TestBinanceCostBasis(t *testing.T) {
	f := &fakeBinance{perms: readOnlyPerms(),
		bals:   []CryptoBalance{{"BTC", "spot", 0.01}},
		prices: map[string]float64{"BTCBRL": 500000}, // R$ 5.000
		flows: []FiatFlow{
			{"deposit", "BRL", 3000, time.Date(2025, 3, 10, 12, 0, 0, 0, time.UTC)},
			{"buy", "BRL", 1500, time.Date(2025, 4, 10, 12, 0, 0, 0, time.UTC)},
			{"withdraw", "BRL", 500, time.Date(2025, 5, 10, 12, 0, 0, 0, time.UTC)},
			{"deposit", "USD", 100, time.Date(2025, 6, 10, 12, 0, 0, 0, time.UTC)}, // × 5,00 = R$ 500
		},
	}
	svc := binanceService(t, f)
	if err := svc.Store().SaveFXRates([]db.FXQuote{{Currency: "USD", Date: time.Date(2025, 6, 10, 0, 0, 0, 0, time.UTC), Rate: 5}}); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	svc.SetClock(func() time.Time { return now })
	info, err := svc.SaveBinanceKey(testBNKey, testBNSecret)
	if err != nil {
		t.Fatal(err)
	}
	// 3000 + 1500 − 500 + 500 = 4500 invested; worth 5000: +500 (+11,1%)
	if !info.HasBasis() || info.InvestedCents != 450000 || info.BasisCents() != 450000 || info.GainCents() != 50000 || math.Abs(info.GainPct()-11.111) > 0.01 {
		t.Fatalf("basis: %+v gain %d %.3f", info, info.GainCents(), info.GainPct())
	}
	// the history is heavy: not read again within the hour
	now = now.Add(30 * time.Minute)
	if _, err := svc.RefreshBinance(); err != nil || f.flowsN != 1 {
		t.Fatalf("history read %d times: %v", f.flowsN, err)
	}
	now = now.Add(time.Hour)
	f.flows = append(f.flows, FiatFlow{"deposit", "BRL", 1000, now})
	if info, err = svc.RefreshBinance(); err != nil || f.flowsN != 2 || info.InvestedCents != 550000 {
		t.Fatalf("history after an hour: %d %+v %v", f.flowsN, info, err)
	}
	// a failing history keeps the balances and the last basis
	now = now.Add(2 * time.Hour)
	f.flowsErr = &binanceError{status: 429, code: -1003, msg: "Too many requests"}
	if info, err = svc.RefreshBinance(); err != nil || info.InvestedCents != 550000 || info.InvestedError == "" || info.SyncError != "" {
		t.Fatalf("history error: %+v %v", info, err)
	}
	// and it is retried on the next refresh, even within the hour
	f.flowsErr = nil
	if info, err = svc.RefreshBinance(); err != nil || info.InvestedError != "" || f.flowsN != 4 {
		t.Fatalf("retry: %d %+v %v", f.flowsN, info, err)
	}

	// crypto that came from another exchange: the manual adjustment adds to it
	if info, err = svc.SetCryptoAdjustment(-50000); err != nil || info.BasisCents() != 500000 || info.GainCents() != 0 {
		t.Fatalf("adjust: %+v %v", info, err)
	}
	if got, _ := svc.Binance(); got.AdjustCents != -50000 {
		t.Fatalf("adjust stored: %+v", got)
	}
}
