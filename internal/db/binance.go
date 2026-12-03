package db

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// CryptoHolding is one asset of the last Binance snapshot, valued in reais.
type CryptoHolding struct {
	Asset      string  `json:"asset"`
	Wallet     string  `json:"wallet"` // spot | funding | earn
	Amount     float64 `json:"amount"`
	PriceBRL   float64 `json:"price_brl"`   // 0 = no BRL price found
	ValueCents int64   `json:"value_cents"` // Amount × PriceBRL, in cents
}

// BinanceAccount is the ledger's read-only Binance API key and the last
// balances fetched with it.
type BinanceAccount struct {
	APIKey     string
	SecretEnc  []byte
	CreatedBy  int64
	UpdatedAt  time.Time
	Holdings   []CryptoHolding
	TotalCents int64
	SyncedAt   time.Time // zero = never refreshed
	SyncError  string
}

// BinanceAccount returns the ledger's Binance key (ok=false: none).
func (s *Store) BinanceAccount() (BinanceAccount, bool, error) {
	var a BinanceAccount
	var by *int64
	var synced *time.Time
	var holdings []byte
	err := s.queryRow(`SELECT api_key, secret_enc, created_by, updated_at, holdings, total_cents, synced_at, sync_error FROM binance_accounts`).
		Scan(&a.APIKey, &a.SecretEnc, &by, &a.UpdatedAt, &holdings, &a.TotalCents, &synced, &a.SyncError)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, false, nil
	}
	if err != nil {
		return a, false, err
	}
	if by != nil {
		a.CreatedBy = *by
	}
	if synced != nil {
		a.SyncedAt = *synced
	}
	if err := json.Unmarshal(holdings, &a.Holdings); err != nil {
		return a, false, err
	}
	return a, true, nil
}

// SaveBinanceKey stores (or replaces) the ledger's Binance key; replacing it
// clears the previous snapshot. The author is the store's acting user.
func (s *Store) SaveBinanceKey(apiKey string, secretEnc []byte) error {
	return s.exec(`INSERT INTO binance_accounts (api_key, secret_enc, created_by) VALUES ($1, $2, $3)
		ON CONFLICT (ledger_id) DO UPDATE SET api_key = EXCLUDED.api_key, secret_enc = EXCLUDED.secret_enc,
		  created_by = EXCLUDED.created_by, updated_at = now(), holdings = '[]', total_cents = 0, synced_at = NULL, sync_error = ''`,
		apiKey, secretEnc, nz(s.userID))
}

// SaveBinanceSnapshot records the balances of a successful refresh.
func (s *Store) SaveBinanceSnapshot(h []CryptoHolding, totalCents int64, at time.Time) error {
	if h == nil {
		h = []CryptoHolding{}
	}
	b, err := json.Marshal(h)
	if err != nil {
		return err
	}
	return s.exec(`UPDATE binance_accounts SET holdings = $1, total_cents = $2, synced_at = $3, sync_error = ''`, b, totalCents, at)
}

// MarkBinanceError records why the last refresh failed; the snapshot stays,
// unless clear is set (the key is no longer read-only: its data is dropped).
func (s *Store) MarkBinanceError(msg string, clear bool) error {
	if clear {
		return s.exec(`UPDATE binance_accounts SET sync_error = $1, holdings = '[]', total_cents = 0`, msg)
	}
	return s.exec(`UPDATE binance_accounts SET sync_error = $1`, msg)
}

func (s *Store) DeleteBinanceAccount() error {
	return s.exec(`DELETE FROM binance_accounts`)
}
