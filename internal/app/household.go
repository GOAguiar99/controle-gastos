package app

import (
	"strings"
)

// householdSetting lists the people of the house (one per line: a name or a
// CPF/CNPJ) whose transfers with the account never count: in a wallet managed
// together, a Pix between partners only moves money that is already counted
// (her salary is an income, the bills are expenses).
const householdSetting = "of_household"

// maxHousehold bounds the list.
const maxHousehold = 20

// OpenFinanceHousehold is the list the person typed (the wallet's members are
// added on their own, see householdNames).
func (s *Service) OpenFinanceHousehold() []string {
	var out []string
	for _, l := range strings.Split(s.st.Setting(householdSetting), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

// SetOpenFinanceHousehold replaces the list of people of the house.
func (s *Service) SetOpenFinanceHousehold(names []string) error {
	var clean []string
	seen := map[string]bool{}
	for _, n := range names {
		n = strings.Join(strings.Fields(n), " ")
		if n == "" || seen[fold(n)] {
			continue
		}
		if len(n) > 100 {
			return invalid("nome longo demais: %q", n[:40]+"…")
		}
		if !householdUsable(n) {
			return invalid("%q: use o nome completo (nome e sobrenome) ou o CPF/CNPJ", n)
		}
		seen[fold(n)] = true
		clean = append(clean, n)
	}
	if len(clean) > maxHousehold {
		return invalid("no máximo %d pessoas", maxHousehold)
	}
	return s.st.SetSetting(householdSetting, strings.Join(clean, "\n"))
}

// householdNames is the typed list plus the names of the wallet's members.
func (s *Service) householdNames() ([]string, error) {
	names := s.OpenFinanceHousehold()
	if s.members != nil {
		ms, err := s.members()
		if err != nil {
			return nil, err
		}
		for _, m := range ms {
			if householdUsable(m) {
				names = append(names, m)
			}
		}
	}
	return names, nil
}

// householdUsable: a full name (two words or more) or a document number. A
// first name alone ("Ana") would match strangers.
func householdUsable(n string) bool {
	if d := digits(n); len(d) == 11 || len(d) == 14 {
		return true
	}
	return len(strings.Fields(descKey(n))) >= 2
}

func digits(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
}

// isHouseholdTransfer: a transfer, in or out, whose other side is one of the
// people of the house (by full name in the description or the payer/receiver,
// or by CPF/CNPJ).
func isHouseholdTransfer(t OFTransaction, desc string, out bool, people []string) bool {
	if len(people) == 0 {
		return false
	}
	var other *OFParty
	if p := t.PaymentData; p != nil {
		if out {
			other = p.Receiver
		} else {
			other = p.Payer
		}
	}
	text := " " + descKey(ofMerchant(desc)) + " "
	if other != nil {
		text += " " + descKey(other.Name) + " "
	}
	doc := other.doc()
	for _, p := range people {
		if d := digits(p); (len(d) == 11 || len(d) == 14) && d == doc {
			return true
		}
		if k := descKey(p); len(strings.Fields(k)) >= 2 && strings.Contains(text, " "+k+" ") {
			return true
		}
	}
	return false
}
