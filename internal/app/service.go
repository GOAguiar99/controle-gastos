// Package app is the application's API: every business rule and validation
// lives here. The web handlers and the MCP tools are thin adapters on top of
// it, so the UI and Claude always behave the same way.
package app

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"controle-gastos/internal/db"
	"controle-gastos/internal/finance"
)

// ValidationError is a user-facing message (pt-BR) about invalid input.
type ValidationError struct{ Msg string }

func (e *ValidationError) Error() string { return e.Msg }

func invalid(format string, args ...any) error {
	return &ValidationError{Msg: fmt.Sprintf(format, args...)}
}

// IsValidation reports whether err is a ValidationError (bad input, not a bug).
func IsValidation(err error) bool {
	var v *ValidationError
	return errors.As(err, &v)
}

func notFound(err error, what string) error {
	if errors.Is(err, db.ErrNoRows) {
		return invalid("%s não encontrada", what)
	}
	return err
}

// Sources recorded on transactions.
const (
	SourceManual = "manual"
	SourceMCP    = "mcp"
)

type Service struct {
	st  *db.Store
	loc *time.Location
	now func() time.Time
	fx  FXSource    // nil: only rates already stored
	of  OpenFinance // nil: not loaded (or no credentials)
	// Open Finance per person: allowed by an admin for the acting user; the
	// client comes from the wallet's own credentials (ofFactory, sealer).
	ofAllowed bool
	members   func() ([]string, error) // names of the wallet's members (household transfers)
	ofTried   bool
	ofFactory func(clientID, secret string) OpenFinance
	sealer    *Sealer
	// Binance: builds a client from the wallet's read-only key (nil: the
	// server has no APP_DATA_KEY to keep the secret).
	bnFactory func(apiKey, secret string) Binance
	// gate keeps one background refresh per wallet at a time (shared by
	// every request through the App).
	gate *refreshGate
}

// SetFX sets where missing exchange rates are fetched from (tests).
func (s *Service) SetFX(f FXSource) { s.fx = f }

func New(st *db.Store, loc *time.Location) *Service {
	if loc == nil {
		loc = time.UTC
	}
	return &Service{st: st, loc: loc, now: time.Now, gate: newRefreshGate()}
}

// SetClock overrides the current time (tests).
func (s *Service) SetClock(now func() time.Time) { s.now = now }

func (s *Service) withFX(f FXSource) *Service { s.fx = f; return s }

// SetOpenFinance sets the bank-data aggregator and allows the module (tests).
func (s *Service) SetOpenFinance(o OpenFinance) { s.of, s.ofAllowed, s.ofTried = o, true, true }

// SetOpenFinanceAccess sets what App.For sets: whether the module is allowed,
// how to build a client from credentials and the key that seals them (tests).
func (s *Service) SetOpenFinanceAccess(allowed bool, factory func(clientID, secret string) OpenFinance, sealer *Sealer) {
	s.ofAllowed, s.ofFactory, s.sealer, s.of, s.ofTried = allowed, factory, sealer, nil, false
}

// SetBinanceAccess sets what App.For sets for Binance: how to build a
// client from a key and the key that seals the secret (tests).
func (s *Service) SetBinanceAccess(factory func(apiKey, secret string) Binance, sealer *Sealer) {
	s.bnFactory, s.sealer = factory, sealer
}

func (s *Service) withBinance(factory func(apiKey, secret string) Binance, sealer *Sealer) *Service {
	if sealer == nil {
		factory = nil
	}
	s.bnFactory = factory
	return s
}

// SetMembers sets how to read the wallet's members' names (tests).
func (s *Service) SetMembers(f func() ([]string, error)) { s.members = f }

func (s *Service) withMembers(f func() ([]string, error)) *Service { s.members = f; return s }

func (s *Service) withOF(allowed bool, factory func(clientID, secret string) OpenFinance, sealer *Sealer) *Service {
	s.SetOpenFinanceAccess(allowed, factory, sealer)
	return s
}

func (s *Service) withClock(now func() time.Time) *Service { s.now = now; return s }

func (s *Service) withGate(g *refreshGate) *Service {
	if g != nil {
		s.gate = g
	}
	return s
}

// Store gives read access for views that only render data. Writes must go
// through the Service methods.
func (s *Service) Store() *db.Store { return s.st }

// Today is the current calendar date in the configured timezone, as UTC midnight.
func (s *Service) Today() time.Time { return finance.DateOnly(s.now().In(s.loc)) }

func ParseKind(v string) (finance.Kind, error) {
	switch finance.Kind(v) {
	case finance.Income, finance.Expense:
		return finance.Kind(v), nil
	}
	return "", invalid("tipo inválido (use income ou expense)")
}

// ParsePaymentMethod is strict; "" stays "" (meaning: use the default).
func ParsePaymentMethod(v string) (finance.PaymentMethod, error) {
	if v == "" {
		return "", nil
	}
	for _, p := range finance.PaymentMethods {
		if string(p) == v {
			return p, nil
		}
	}
	return "", invalid("forma de pagamento inválida (use credito, debito, pix, dinheiro, boleto ou outro)")
}

// ---------- categories ----------

func (s *Service) Categories(kind finance.Kind) ([]db.Category, error) { return s.st.Categories(kind) }

// AddCategory creates a category. Categories say only what was bought; how it
// was paid (and so the Cartão/Fixos/Outros group) is on each transaction.
func (s *Service) AddCategory(name string, kind finance.Kind) (int64, error) {
	name = strings.TrimSpace(name)
	if name == "" || (kind != finance.Income && kind != finance.Expense) {
		return 0, invalid("nome e tipo são obrigatórios")
	}
	if c, ok, err := s.findCategory(kind, name); err != nil || ok {
		return c.ID, err
	}
	return s.createCategory(name, kind)
}

// fold lowercases and strips Portuguese accents so "Saúde" matches "saude".
// Fold lowercases and strips accents, for accent-insensitive matching.
func Fold(s string) string { return fold(s) }

func fold(s string) string {
	r := strings.NewReplacer(
		"á", "a", "à", "a", "â", "a", "ã", "a", "ä", "a",
		"é", "e", "ê", "e", "è", "e", "ë", "e",
		"í", "i", "î", "i", "ì", "i", "ï", "i",
		"ó", "o", "ô", "o", "õ", "o", "ò", "o", "ö", "o",
		"ú", "u", "û", "u", "ù", "u", "ü", "u", "ç", "c",
	)
	return r.Replace(strings.ToLower(strings.Join(strings.Fields(s), " ")))
}

func (s *Service) findCategory(kind finance.Kind, name string) (db.Category, bool, error) {
	cats, err := s.st.Categories(kind)
	if err != nil {
		return db.Category{}, false, err
	}
	want := fold(name)
	for _, c := range cats {
		if fold(c.Name) == want {
			return c, true, nil
		}
	}
	return db.Category{}, false, nil
}

// CategoryRef picks a category by id or by name. A name that matches no
// existing category is only created when Create is set, so a typo doesn't
// silently spawn a near-duplicate.
type CategoryRef struct {
	ID     int64
	Name   string
	Create bool
}

func (s *Service) resolveCategory(kind finance.Kind, ref CategoryRef) (db.Category, error) {
	if name := strings.TrimSpace(ref.Name); name != "" && ref.ID == 0 {
		c, ok, err := s.findCategory(kind, name)
		if err != nil || ok {
			return c, err
		}
		if !ref.Create {
			cats, _ := s.st.Categories(kind)
			names := make([]string, len(cats))
			for i, c := range cats {
				names[i] = c.Name
			}
			return c, invalid("categoria %q não existe para %s; use uma existente (%s) ou peça para criá-la", name, kind, strings.Join(names, ", "))
		}
		id, err := s.createCategory(name, kind)
		if err != nil {
			return c, err
		}
		return s.st.Category(id)
	}
	if ref.ID == 0 {
		return db.Category{}, invalid("escolha uma categoria")
	}
	c, err := s.st.Category(ref.ID)
	if err != nil || c.Kind != kind {
		return c, invalid("categoria inválida")
	}
	return c, nil
}
