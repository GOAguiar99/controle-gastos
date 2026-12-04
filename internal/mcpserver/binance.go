package mcpserver

import (
	"context"
	"math"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"controle-gastos/internal/app"
	"controle-gastos/internal/db"
	"controle-gastos/internal/finance"
)

// Saving the Binance key is web-only on purpose: a secret must not travel
// through an LLM conversation. The assistant reads the balances and can ask
// for a fresh read.

type cryptoHoldingOut struct {
	Asset       string  `json:"asset" jsonschema:"ativo (BTC, ETH, USDT...)"`
	Wallet      string  `json:"wallet" jsonschema:"carteira na Binance: spot, funding (Financiamento) ou earn (Simple Earn flexível e bloqueado)"`
	Amount      float64 `json:"amount" jsonschema:"quantidade do ativo"`
	PriceBRL    float64 `json:"price_brl" jsonschema:"preço de uma unidade em reais pelos pares da Binance; 0 = sem cotação"`
	AmountCents int64   `json:"amount_cents" jsonschema:"valor em centavos de real"`
	AmountBRL   string  `json:"amount_brl"`
}

type cryptoOut struct {
	Configured bool               `json:"configured" jsonschema:"a carteira tem uma chave da Binance (só leitura); cadastrar é só no app, em Perfil → Binance"`
	SyncedAt   string             `json:"synced_at,omitempty" jsonschema:"quando os saldos (quantidades) foram lidos da Binance (RFC 3339)"`
	PricedAt   string             `json:"priced_at,omitempty" jsonschema:"quando os valores foram recalculados com os preços da Binance (RFC 3339); pode ser mais novo que synced_at"`
	Error      string             `json:"error,omitempty" jsonschema:"erro da última atualização (os saldos mostrados são os da última leitura bem-sucedida)"`
	TotalCents int64              `json:"total_cents" jsonschema:"quanto a cripto vale hoje (última leitura)"`
	TotalBRL   string             `json:"total_brl"`
	Holdings   []cryptoHoldingOut `json:"holdings" jsonschema:"do maior valor para o menor"`
	// cost basis and gain
	HasBasis      bool    `json:"has_basis" jsonschema:"há valor investido para comparar (lido da Binance ou ajuste manual)"`
	InvestedCents int64   `json:"invested_cents" jsonschema:"reais líquidos que entraram na Binance pelo histórico: depósitos em reais e compras direto no cartão/banco, menos saques em reais"`
	AdjustCents   int64   `json:"adjust_cents" jsonschema:"ajuste manual do investido (set_crypto_adjustment)"`
	BasisCents    int64   `json:"basis_cents" jsonschema:"investido total = invested + adjust"`
	BasisBRL      string  `json:"basis_brl"`
	GainCents     int64   `json:"gain_cents" jsonschema:"total_cents − basis_cents"`
	GainBRL       string  `json:"gain_brl"`
	GainPct       float64 `json:"gain_pct" jsonschema:"ganho sobre o investido, em %"`
	InvestedError string  `json:"invested_error,omitempty" jsonschema:"erro da última leitura do histórico (o investido mostrado é o último lido)"`
}

func cryptoResult(info app.BinanceInfo) cryptoOut {
	out := cryptoOut{Configured: info.Configured, Error: info.SyncError, TotalCents: info.TotalCents,
		TotalBRL: finance.BRL(info.TotalCents), Holdings: []cryptoHoldingOut{}}
	if !info.SyncedAt.IsZero() {
		out.SyncedAt = info.SyncedAt.UTC().Format("2006-01-02T15:04:05Z")
	}
	if !info.PricedAt.IsZero() {
		out.PricedAt = info.PricedAt.UTC().Format("2006-01-02T15:04:05Z")
	}
	if info.Configured {
		out.HasBasis, out.InvestedCents, out.AdjustCents, out.InvestedError = info.HasBasis(), info.InvestedCents, info.AdjustCents, info.InvestedError
		out.BasisCents, out.GainCents, out.GainPct = info.BasisCents(), info.GainCents(), math.Round(info.GainPct()*100)/100
		out.BasisBRL, out.GainBRL = finance.BRL(out.BasisCents), finance.BRL(out.GainCents)
	}
	for _, h := range info.Holdings {
		out.Holdings = append(out.Holdings, cryptoHoldingOut{Asset: h.Asset, Wallet: h.Wallet, Amount: h.Amount,
			PriceBRL: h.PriceBRL, AmountCents: h.ValueCents, AmountBRL: finance.BRL(h.ValueCents)})
	}
	return out
}

func (t *tools) getCryptoBalances(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, cryptoOut, error) {
	info, err := t.svcFor(ctx).Binance()
	if err != nil {
		return nil, cryptoOut{Holdings: []cryptoHoldingOut{}}, toolErr(err)
	}
	return nil, cryptoResult(info), nil
}

func (t *tools) refreshBinance(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, cryptoOut, error) {
	info, err := t.svcFor(ctx).RefreshBinance()
	if err != nil {
		return nil, cryptoResult(info), toolErr(err)
	}
	return nil, cryptoResult(info), nil
}

type cryptoAdjustIn struct {
	Amount float64 `json:"amount" jsonschema:"ajuste em reais: positivo para o que foi investido fora da Binance (cripto que veio de outra corretora ou carteira, pelo custo), negativo para cripto que saiu da Binance; 0 remove o ajuste"`
}

func (t *tools) setCryptoAdjustment(ctx context.Context, _ *mcp.CallToolRequest, in cryptoAdjustIn) (*mcp.CallToolResult, cryptoOut, error) {
	info, err := t.svcFor(ctx).SetCryptoAdjustment(finance.FromReais(in.Amount))
	if err != nil {
		return nil, cryptoOut{Holdings: []cryptoHoldingOut{}}, toolErr(err)
	}
	return nil, cryptoResult(info), nil
}

type assetOut struct {
	ID              int64   `json:"id"`
	Name            string  `json:"name"`
	ValueCents      int64   `json:"value_cents" jsonschema:"valor informado, na data value_date"`
	ValueDate       string  `json:"value_date"`
	AppreciationPct float64 `json:"appreciation_pct" jsonschema:"valorização % ao ano (negativo = perde valor)"`
	AmountCents     int64   `json:"amount_cents" jsonschema:"valor estimado hoje pela valorização"`
	AmountBRL       string  `json:"amount_brl"`
}

type cashYieldOut struct {
	InformedCents int64   `json:"informed_cents" jsonschema:"último caixa informado (set_cash)"`
	InformedDate  string  `json:"informed_date,omitempty"`
	AccruedCents  int64   `json:"accrued_cents" jsonschema:"rendimento estimado pelo CDI desde informed_date até hoje; já está dentro de cash_cents"`
	AccruedBRL    string  `json:"accrued_brl"`
	PctOfCDI      float64 `json:"pct_of_cdi" jsonschema:"% do CDI do caixa (média das contas pelo saldo)"`
	CDIPctYear    float64 `json:"cdi_pct_year"`
	MonthlyCents  int64   `json:"monthly_cents" jsonschema:"rendimento bruto estimado em 30 dias"`
	MonthlyBRL    string  `json:"monthly_brl"`
}

type investmentsOut struct {
	Today       string       `json:"today"`
	CashCents   int64        `json:"cash_cents" jsonschema:"caixa estimado hoje (liquidez diária), o mesmo de get_overview"`
	CashBRL     string       `json:"cash_brl"`
	CashYield   cashYieldOut `json:"cash_yield" jsonschema:"rendimento do caixa pelo CDI (contas do caixa)"`
	Crypto      cryptoOut    `json:"crypto"`
	AssetsCents int64        `json:"assets_cents"`
	Assets      []assetOut   `json:"assets"`
	TotalCents  int64        `json:"total_cents" jsonschema:"patrimônio = caixa + cripto + bens"`
	TotalBRL    string       `json:"total_brl"`
	Refreshed   refreshedOut `json:"refreshed" jsonschema:"o que foi atualizado antes de responder (só o que estava velho)"`
}

type refreshedOut struct {
	Crypto   string `json:"crypto,omitempty" jsonschema:"prices (preços públicos da Binance), balances (saldos lidos com a chave) ou vazio (já estava atualizado)"`
	OFRead   int    `json:"open_finance_read" jsonschema:"conexões do Open Finance cujos saldos foram relidos"`
	CashSync bool   `json:"cash_updated" jsonschema:"uma conta do caixa ligada ao Open Finance mudou de saldo"`
	Error    string `json:"error,omitempty" jsonschema:"o que não atualizou (os valores são os últimos guardados)"`
}

type investmentsIn struct {
	StoredOnly bool `json:"stored_only,omitempty" jsonschema:"true: responde só com o que está guardado, sem atualizar nada antes"`
}

func (t *tools) getInvestments(ctx context.Context, _ *mcp.CallToolRequest, in investmentsIn) (*mcp.CallToolResult, investmentsOut, error) {
	svc := t.svcFor(ctx)
	var fresh app.Freshness
	if !in.StoredOnly && svc.InvestmentsEnabled() {
		var err error
		if fresh, err = svc.RefreshStale(false); err != nil {
			return nil, investmentsOut{Assets: []assetOut{}, Crypto: cryptoOut{Holdings: []cryptoHoldingOut{}}}, toolErr(err)
		}
	}
	inv, err := svc.Investments()
	if err != nil {
		return nil, investmentsOut{Assets: []assetOut{}, Crypto: cryptoOut{Holdings: []cryptoHoldingOut{}}}, toolErr(err)
	}
	out := investmentsOut{Today: iso(inv.Today), CashCents: inv.Cash, CashBRL: finance.BRL(inv.Cash), Crypto: cryptoResult(inv.Crypto),
		AssetsCents: inv.AssetsTotal, Assets: []assetOut{}, TotalCents: inv.Total, TotalBRL: finance.BRL(inv.Total),
		Refreshed: refreshedOut{Crypto: fresh.Crypto, OFRead: fresh.OFRead, CashSync: fresh.CashUpdated}}
	var errs []string
	if fresh.CryptoError != "" {
		errs = append(errs, "cripto: "+fresh.CryptoError)
	}
	if fresh.OFError != "" {
		errs = append(errs, "Open Finance: "+fresh.OFError)
	}
	out.Refreshed.Error = strings.Join(errs, "; ")
	y := inv.CashYield
	out.CashYield = cashYieldOut{InformedCents: inv.CashSnap.Amount, AccruedCents: inv.CashAccrued, AccruedBRL: finance.BRL(inv.CashAccrued),
		PctOfCDI: math.Round(y.PctOfCDI*100) / 100, CDIPctYear: y.CDI, MonthlyCents: y.Monthly, MonthlyBRL: finance.BRL(y.Monthly)}
	if inv.CashSnap.Set {
		out.CashYield.InformedDate = iso(inv.CashSnap.Date)
	}
	for _, a := range inv.Assets {
		out.Assets = append(out.Assets, assetOut{ID: a.ID, Name: a.Name, ValueCents: a.Value, ValueDate: iso(a.ValueDate),
			AppreciationPct: a.AppreciationPct, AmountCents: a.Estimated, AmountBRL: finance.BRL(a.Estimated)})
	}
	return nil, out, nil
}

type assetIn struct {
	ID              int64   `json:"id,omitempty" jsonschema:"para alterar um bem existente (envie todos os campos)"`
	Name            string  `json:"name"`
	Value           float64 `json:"value" jsonschema:"valor em reais na data value_date"`
	ValueDate       string  `json:"value_date,omitempty" jsonschema:"AAAA-MM-DD; padrão hoje"`
	AppreciationPct float64 `json:"appreciation_pct,omitempty" jsonschema:"valorização % ao ano (ex. 5; negativo para o que perde valor, como um carro: -10)"`
}

func (t *tools) saveAsset(ctx context.Context, _ *mcp.CallToolRequest, in assetIn) (*mcp.CallToolResult, idOut, error) {
	svc := t.svcFor(ctx)
	d, err := date(in.ValueDate)
	if err != nil {
		return nil, idOut{}, toolErr(err)
	}
	if d.IsZero() {
		d = svc.Today()
	}
	id, err := svc.SaveAsset(db.Asset{ID: in.ID, Name: in.Name, Value: finance.FromReais(in.Value), ValueDate: d, AppreciationPct: in.AppreciationPct})
	if err != nil {
		return nil, idOut{}, toolErr(err)
	}
	return nil, idOut{ID: id, Message: "bem salvo"}, nil
}

func (t *tools) deleteAsset(ctx context.Context, _ *mcp.CallToolRequest, in idIn) (*mcp.CallToolResult, msgOut, error) {
	a, err := t.svcFor(ctx).DeleteAsset(in.ID)
	if err != nil {
		return nil, msgOut{}, toolErr(err)
	}
	return nil, msgOut{Message: a.Name + " excluído"}, nil
}

type investmentsModuleIn struct {
	Enabled bool `json:"enabled" jsonschema:"true liga, false desliga"`
}

func (t *tools) setInvestmentsModule(ctx context.Context, _ *mcp.CallToolRequest, in investmentsModuleIn) (*mcp.CallToolResult, msgOut, error) {
	if err := t.svcFor(ctx).SetInvestmentsEnabled(in.Enabled); err != nil {
		return nil, msgOut{}, toolErr(err)
	}
	if in.Enabled {
		return nil, msgOut{Message: "módulo de investimentos ligado"}, nil
	}
	return nil, msgOut{Message: "módulo de investimentos desligado (o que foi cadastrado fica guardado)"}, nil
}

type networthIn struct {
	Period string `json:"period,omitempty" jsonschema:"1m, 3m, 6m, 12m (padrão) ou total"`
}

type networthPointOut struct {
	Date        string   `json:"date"`
	Label       string   `json:"label"`
	Cash        moneyOut `json:"cash"`
	Crypto      moneyOut `json:"crypto"`
	CryptoKnown bool     `json:"crypto_known" jsonschema:"false: a cripto ainda não tinha valor guardado nesse dia (fica de fora do total)"`
	CryptoBasis moneyOut `json:"crypto_invested"`
	Assets      moneyOut `json:"assets"`
	Total       moneyOut `json:"total"`
}

type networthOut struct {
	Period       string             `json:"period"`
	CryptoSince  string             `json:"crypto_since,omitempty" jsonschema:"primeiro dia com valor da cripto guardado"`
	Change       moneyOut           `json:"change"`
	ChangePct    float64            `json:"change_pct" jsonschema:"variação sobre o patrimônio do primeiro ponto, %"`
	CashChange   moneyOut           `json:"cash_change"`
	CryptoChange moneyOut           `json:"crypto_change"`
	AssetsChange moneyOut           `json:"assets_change"`
	Points       []networthPointOut `json:"points" jsonschema:"do mais antigo para hoje"`
}

func (t *tools) getNetWorthHistory(ctx context.Context, _ *mcp.CallToolRequest, in networthIn) (*mcp.CallToolResult, networthOut, error) {
	h, err := t.svcFor(ctx).NetWorthHistory(in.Period)
	if err != nil {
		return nil, networthOut{Points: []networthPointOut{}}, toolErr(err)
	}
	out := networthOut{Period: h.Period, Change: money(h.Change), ChangePct: math.Round(h.ChangePct*100) / 100,
		CashChange: money(h.CashChange), CryptoChange: money(h.CryptoChange), AssetsChange: money(h.AssetsChange), Points: []networthPointOut{}}
	if !h.CryptoSince.IsZero() {
		out.CryptoSince = iso(h.CryptoSince)
	}
	for _, p := range h.Points {
		out.Points = append(out.Points, networthPointOut{Date: iso(p.Date), Label: p.Label, Cash: money(p.Cash), Crypto: money(p.Crypto),
			CryptoKnown: p.CryptoKnown, CryptoBasis: money(p.CryptoBasis), Assets: money(p.Assets), Total: money(p.Total)})
	}
	return nil, out, nil
}
