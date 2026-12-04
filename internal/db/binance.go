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
	SyncedAt   time.Time // last read of the balances (zero = never refreshed)
	PricedAt   time.Time // last revaluation with fresh prices (zero = only at SyncedAt)
	SyncError  string
	// Cost basis: net reais that entered Binance, read from its history.
	InvestedCents    int64
	InvestedSyncedAt time.Time // zero = never read
	InvestedError    string
	AdjustCents      int64 // manual adjustment to the cost basis
}

// BinanceAccount returns the ledger's Binance key (ok=false: none).
func (s *Store) BinanceAccount() (BinanceAccount, bool, error) {
	var a BinanceAccount
	var by *int64
	var synced, priced, invSynced *time.Time
	var holdings []byte
	err := s.queryRow(`SELECT api_key, secret_enc, created_by, updated_at, holdings, total_cents, synced_at, priced_at, sync_error,
		invested_cents, invested_synced_at, invested_error, adjust_cents FROM binance_accounts`).
		Scan(&a.APIKey, &a.SecretEnc, &by, &a.UpdatedAt, &holdings, &a.TotalCents, &synced, &priced, &a.SyncError,
			&a.InvestedCents, &invSynced, &a.InvestedError, &a.AdjustCents)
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
	if priced != nil {
		a.PricedAt = *priced
	}
	if invSynced != nil {
		a.InvestedSyncedAt = *invSynced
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
		  created_by = EXCLUDED.created_by, updated_at = now(), holdings = '[]', total_cents = 0, synced_at = NULL, priced_at = NULL, sync_error = '',
		  invested_cents = 0, invested_synced_at = NULL, invested_error = ''`,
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
	return s.exec(`UPDATE binance_accounts SET holdings = $1, total_cents = $2, synced_at = $3, priced_at = $3, sync_error = ''`, b, totalCents, at)
}

// SaveBinancePrices revalues the snapshot with fresh prices (same quantities):
// synced_at, the last read of the balances, stays.
func (s *Store) SaveBinancePrices(h []CryptoHolding, totalCents int64, at time.Time) error {
	if h == nil {
		h = []CryptoHolding{}
	}
	b, err := json.Marshal(h)
	if err != nil {
		return err
	}
	return s.exec(`UPDATE binance_accounts SET holdings = $1, total_cents = $2, priced_at = $3`, b, totalCents, at)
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

// SaveBinanceInvested records the cost basis read from Binance's history.
func (s *Store) SaveBinanceInvested(cents int64, at time.Time) error {
	return s.exec(`UPDATE binance_accounts SET invested_cents = $1, invested_synced_at = $2, invested_error = ''`, cents, at)
}

// MarkBinanceInvestedError records why the history read failed; the last
// basis stays.
func (s *Store) MarkBinanceInvestedError(msg string) error {
	return s.exec(`UPDATE binance_accounts SET invested_error = $1`, msg)
}

// SetBinanceAdjust sets the manual adjustment of the cost basis.
func (s *Store) SetBinanceAdjust(cents int64) error {
	return s.exec(`UPDATE binance_accounts SET adjust_cents = $1`, cents)
}

// CryptoDay is the crypto's value on one day.
type CryptoDay struct {
	Date  time.Time
	Value int64
	Basis int64
}

// RecordCryptoDay stores the current snapshot (value and invested) as the
// value of day d, replacing an earlier record of the same day.
func (s *Store) RecordCryptoDay(d time.Time) error {
	return s.exec(`INSERT INTO crypto_history (date, value_cents, basis_cents)
		SELECT $1, total_cents, invested_cents + adjust_cents FROM binance_accounts
		ON CONFLICT (ledger_id, date) DO UPDATE SET value_cents = EXCLUDED.value_cents, basis_cents = EXCLUDED.basis_cents`, d)
}

// CryptoHistory lists the recorded days, oldest first.
func (s *Store) CryptoHistory() ([]CryptoDay, error) {
	rows, err := s.query(`SELECT date, value_cents, basis_cents FROM crypto_history ORDER BY date`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (CryptoDay, error) {
		var c CryptoDay
		err := r.Scan(&c.Date, &c.Value, &c.Basis)
		return c, err
	})
}
