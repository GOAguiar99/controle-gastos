package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"controle-gastos/internal/app"
)

// Connecting a bank is web-only on purpose: it happens in the Pluggy widget
// and in the bank's own app, where the user gives consent. The assistant can
// list the connections and bring new transactions.

type ofItemOut struct {
	ID          int64  `json:"id"`
	Bank        string `json:"bank"`
	Status      string `json:"status" jsonschema:"situação na Pluggy: UPDATED (ok), LOGIN_ERROR ou OUTDATED (renovar o acesso no app, em Perfil → Open Finance)"`
	ImportFrom  string `json:"import_from,omitempty" jsonschema:"lançamentos anteriores a esta data não são importados; vazio = todo o histórico"`
	BankAccount bool   `json:"bank_account" jsonschema:"importa também a conta (pix, débito, boletos, receitas); false = só o cartão"`
	SyncedAt    string `json:"synced_at,omitempty" jsonschema:"última sincronização bem-sucedida (RFC 3339)"`
	Error       string `json:"error,omitempty" jsonschema:"erro da última tentativa"`
}

type ofItemsOut struct {
	Allowed   bool        `json:"allowed" jsonschema:"o administrador liberou o Open Finance para esta conta"`
	Account   bool        `json:"account" jsonschema:"a conta Pluggy (Meu Pluggy) da carteira está cadastrada; cadastrar é só no app, em Perfil → Open Finance"`
	Household []string    `json:"household" jsonschema:"pessoas da casa: transferências com elas não contam (além dos membros da carteira)"`
	Enabled   bool        `json:"enabled" jsonschema:"liberado e com conta cadastrada: pode conectar bancos e sincronizar"`
	Items     []ofItemOut `json:"items"`
}

func (t *tools) listOpenFinance(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, ofItemsOut, error) {
	svc := t.svcFor(ctx)
	out := ofItemsOut{Allowed: svc.OpenFinanceAllowed(), Enabled: svc.OpenFinanceEnabled(), Items: []ofItemOut{}, Household: svc.OpenFinanceHousehold()}
	if out.Household == nil {
		out.Household = []string{}
	}
	if acc, err := svc.OpenFinanceAccount(); err == nil {
		out.Account = acc.Configured
	}
	items, err := svc.OpenFinanceItems()
	if err != nil {
		return nil, out, toolErr(err)
	}
	for _, it := range items {
		o := ofItemOut{ID: it.ID, Bank: it.Connector, Status: it.Status, BankAccount: it.BankEnabled, Error: it.SyncError}
		if !it.ImportFrom.IsZero() {
			o.ImportFrom = it.ImportFrom.Format("2006-01-02")
		}
		if !it.SyncedAt.IsZero() {
			o.SyncedAt = it.SyncedAt.UTC().Format("2006-01-02T15:04:05Z")
		}
		out.Items = append(out.Items, o)
	}
	return nil, out, nil
}

type ofSyncItemOut struct {
	ID           int64  `json:"id"`
	Bank         string `json:"bank"`
	Status       string `json:"status"`
	Imported     int    `json:"imported"`
	Recurrence   int    `json:"recurrence" jsonschema:"dos importados, quantos confirmaram uma ocorrência prevista de recorrência"`
	Discarded    int    `json:"discarded,omitempty" jsonschema:"desconsiderados pelo usuário"`
	Skipped      int    `json:"skipped" jsonschema:"ignorados de propósito: pagamento da fatura pela conta, transferências entre contas próprias, estornos e pagamentos do cartão"`
	Duplicates   int    `json:"duplicates" jsonschema:"já estavam no app (lançados à mão ou por fatura)"`
	Error        string `json:"error,omitempty"`
	IOFRefunded  int    `json:"iof_refunded,omitempty" jsonschema:"IOFs apagados porque o cartão os estornou depois (benefício)"`
	BalanceError string `json:"balance_error,omitempty" jsonschema:"os saldos das contas e investimentos não foram lidos (as transações entraram)"`
}

type ofSyncOut struct {
	Imported    int             `json:"imported"`
	Items       []ofSyncItemOut `json:"items"`
	CashUpdated bool            `json:"cash_updated" jsonschema:"contas do caixa ligadas ao Open Finance receberam saldo novo"`
}

func (t *tools) syncOpenFinance(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, ofSyncOut, error) {
	out := ofSyncOut{Items: []ofSyncItemOut{}}
	res, err := t.svcFor(ctx).SyncOpenFinance()
	if err != nil {
		return nil, out, toolErr(err)
	}
	out.Imported, out.CashUpdated = res.Imported, res.CashUpdated
	for _, it := range res.Items {
		out.Items = append(out.Items, syncItemOut(it))
	}
	return nil, out, nil
}

func syncItemOut(it app.OFItemSync) ofSyncItemOut {
	return ofSyncItemOut{ID: it.ID, Bank: it.Connector, Status: it.Status, Imported: it.Imported, Recurrence: it.Recurrence,
		Discarded: it.Discarded, Skipped: it.Skipped, Duplicates: it.Duplicates, Error: it.Error, BalanceError: it.BalanceError, IOFRefunded: it.IOFRefunded}
}

type ofIDIn struct {
	ID int64 `json:"id" jsonschema:"conexão (list_open_finance)"`
}

type ofRowOut struct {
	ID          string   `json:"id" jsonschema:"identificador da transação no banco; passe em exclude de import_open_finance para desconsiderá-la"`
	Account     string   `json:"account" jsonschema:"cartao ou conta"`
	Date        string   `json:"date"`
	Kind        string   `json:"kind"`
	Description string   `json:"description"`
	Amount      moneyOut `json:"amount"`
	Payment     string   `json:"payment_method,omitempty"`
	Category    string   `json:"category,omitempty"`
	Status      string   `json:"status" jsonschema:"novo | confirma recorrência | já lançado | não entra"`
	Note        string   `json:"note,omitempty"`
}

type ofPreviewOut struct {
	ID         int64      `json:"id"`
	Bank       string     `json:"bank"`
	New        int        `json:"new"`
	Recurrence int        `json:"recurrence"`
	Duplicates int        `json:"duplicates"`
	Skipped    int        `json:"skipped"`
	Rows       []ofRowOut `json:"rows"`
}

func (t *tools) previewOpenFinance(ctx context.Context, _ *mcp.CallToolRequest, in ofIDIn) (*mcp.CallToolResult, ofPreviewOut, error) {
	out := ofPreviewOut{ID: in.ID, Rows: []ofRowOut{}}
	p, err := t.svcFor(ctx).PreviewOpenFinance(in.ID)
	if err != nil {
		return nil, out, toolErr(err)
	}
	out.Bank, out.New, out.Recurrence, out.Duplicates, out.Skipped = p.Item.Connector, p.New, p.Recurrence, p.Duplicates, p.Skipped
	for _, r := range p.Rows {
		acc := "conta"
		if r.Card {
			acc = "cartao"
		}
		out.Rows = append(out.Rows, ofRowOut{ID: r.ID, Account: acc, Date: r.Date.Format("2006-01-02"), Kind: string(r.Kind), Description: r.Description,
			Amount: money(r.Amount), Payment: string(r.Payment), Category: r.Category, Status: r.Status, Note: r.Note})
	}
	return nil, out, nil
}

type ofImportIn struct {
	ID      int64    `json:"id" jsonschema:"conexão (list_open_finance)"`
	Exclude []string `json:"exclude,omitempty" jsonschema:"ids das linhas do preview que o usuário quer desconsiderar (nunca entram)"`
}

func (t *tools) importOpenFinance(ctx context.Context, _ *mcp.CallToolRequest, in ofImportIn) (*mcp.CallToolResult, ofSyncItemOut, error) {
	r, err := t.svcFor(ctx).ImportOpenFinance(in.ID, in.Exclude)
	if err != nil {
		return nil, ofSyncItemOut{}, toolErr(err)
	}
	return nil, syncItemOut(r), nil
}

type ofBankIn struct {
	ID      int64 `json:"id" jsonschema:"conexão (list_open_finance)"`
	Enabled bool  `json:"enabled" jsonschema:"true importa também a conta; false volta a só o cartão"`
}

type okOut struct {
	OK bool `json:"ok"`
}

func (t *tools) setOpenFinanceBank(ctx context.Context, _ *mcp.CallToolRequest, in ofBankIn) (*mcp.CallToolResult, okOut, error) {
	if err := t.svcFor(ctx).SetOpenFinanceBank(in.ID, in.Enabled); err != nil {
		return nil, okOut{}, toolErr(err)
	}
	return nil, okOut{OK: true}, nil
}

type householdIn struct {
	People []string `json:"people" jsonschema:"nomes completos ou CPF/CNPJ; substitui a lista (vazia apaga)"`
}

func (t *tools) setOpenFinanceHousehold(ctx context.Context, req *mcp.CallToolRequest, in householdIn) (*mcp.CallToolResult, ofItemsOut, error) {
	if err := t.svcFor(ctx).SetOpenFinanceHousehold(in.People); err != nil {
		return nil, ofItemsOut{}, toolErr(err)
	}
	return t.listOpenFinance(ctx, req, struct{}{})
}
