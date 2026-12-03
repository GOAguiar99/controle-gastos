package app

import (
	"errors"
	"strings"
	"time"

	"controle-gastos/internal/db"
	"controle-gastos/internal/finance"
)

// Investments is the wallet's net worth (patrimônio): the cash with daily
// liquidity (what "Caixa hoje" shows), the crypto at Binance and the other
// assets valued by hand. Only the cash enters the cash flow and its
// projection; the rest is shown, not spent.

// AssetView is an asset with its estimated value today.
type AssetView struct {
	db.Asset
	Estimated int64 // value today by the annual appreciation
	Change    int64 // Estimated − Value
}

type Investments struct {
	Today        time.Time
	Cash         int64 // caixa estimado hoje (liquidez diária)
	CashAccounts []db.CashAccount
	Crypto       BinanceInfo
	Assets       []AssetView
	AssetsTotal  int64
	Total        int64 // Cash + Crypto.TotalCents + AssetsTotal
}

// Investments gathers the net worth. It reads only stored data: the crypto
// is the last Binance snapshot (RefreshBinance reads it again).
func (s *Service) Investments() (Investments, error) {
	inv := Investments{Today: s.Today()}
	flow, err := s.CashProjection(1, "")
	if err != nil {
		return inv, err
	}
	inv.Cash = flow.Current
	if inv.CashAccounts, err = s.st.CashAccounts(); err != nil {
		return inv, err
	}
	if inv.Crypto, err = s.Binance(); err != nil {
		return inv, err
	}
	if inv.Assets, inv.AssetsTotal, err = s.assetViews(); err != nil {
		return inv, err
	}
	inv.Total = inv.Cash + inv.Crypto.TotalCents + inv.AssetsTotal
	return inv, nil
}

// NonCashTotal is the crypto snapshot plus the assets today: added to the
// cash it is the net worth (the home page shows it under "Caixa hoje").
func (s *Service) NonCashTotal() (int64, error) {
	c, err := s.Binance()
	if err != nil {
		return 0, err
	}
	_, assets, err := s.assetViews()
	return c.TotalCents + assets, err
}

func (s *Service) assetViews() ([]AssetView, int64, error) {
	as, err := s.st.Assets()
	if err != nil {
		return nil, 0, err
	}
	today := s.Today()
	out := make([]AssetView, 0, len(as))
	var total int64
	for _, a := range as {
		est := finance.AppreciatedValue(a.Value, a.ValueDate, a.AppreciationPct, today)
		out = append(out, AssetView{Asset: a, Estimated: est, Change: est - a.Value})
		total += est
	}
	return out, total, nil
}

// SaveAsset creates (ID 0) or updates an asset: a name, its value on a date
// (not in the future) and how much it appreciates per year, in percent
// (negative for what loses value, like a car).
func (s *Service) SaveAsset(a db.Asset) (int64, error) {
	a.Name = strings.TrimSpace(a.Name)
	switch {
	case a.Name == "" || len(a.Name) > 80:
		return 0, invalid("dê um nome ao bem (até 80 caracteres)")
	case a.Value <= 0:
		return 0, invalid("o valor do bem precisa ser maior que zero")
	case a.ValueDate.IsZero():
		return 0, invalid("informe a data do valor")
	case a.ValueDate.After(s.Today()):
		return 0, invalid("a data do valor não pode ser no futuro")
	case a.AppreciationPct < -50 || a.AppreciationPct > 100:
		return 0, invalid("valorização deve estar entre -50%% e 100%% ao ano")
	}
	a.ValueDate = finance.DateOnly(a.ValueDate)
	all, err := s.st.Assets()
	if err != nil {
		return 0, err
	}
	found := a.ID == 0
	for _, o := range all {
		if o.ID != a.ID && strings.EqualFold(o.Name, a.Name) {
			return 0, invalid("já existe um bem chamado %s", o.Name)
		}
		found = found || o.ID == a.ID
	}
	if !found {
		return 0, invalid("bem não encontrado")
	}
	return s.st.SaveAsset(a)
}

func (s *Service) DeleteAsset(id int64) (db.Asset, error) {
	a, err := s.st.Asset(id)
	if errors.Is(err, db.ErrNoRows) {
		return a, invalid("bem não encontrado")
	}
	if err != nil {
		return a, err
	}
	return a, s.st.DeleteAsset(id)
}
