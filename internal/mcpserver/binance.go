package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"controle-gastos/internal/app"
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
	SyncedAt   string             `json:"synced_at,omitempty" jsonschema:"quando os saldos foram lidos da Binance (RFC 3339)"`
	Error      string             `json:"error,omitempty" jsonschema:"erro da última atualização (os saldos mostrados são os da última leitura bem-sucedida)"`
	TotalCents int64              `json:"total_cents"`
	TotalBRL   string             `json:"total_brl"`
	Holdings   []cryptoHoldingOut `json:"holdings" jsonschema:"do maior valor para o menor"`
}

func cryptoResult(info app.BinanceInfo) cryptoOut {
	out := cryptoOut{Configured: info.Configured, Error: info.SyncError, TotalCents: info.TotalCents,
		TotalBRL: finance.BRL(info.TotalCents), Holdings: []cryptoHoldingOut{}}
	if !info.SyncedAt.IsZero() {
		out.SyncedAt = info.SyncedAt.UTC().Format("2006-01-02T15:04:05Z")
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
