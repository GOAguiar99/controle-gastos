package db

import "time"

// Asset is something the wallet owns besides cash and crypto (an apartment, a
// car...), valued by hand on a date and appreciated by an annual rate.
type Asset struct {
	ID              int64
	Name            string
	Value           int64 // cents, on ValueDate
	ValueDate       time.Time
	AppreciationPct float64 // % ao ano (negative = loses value)
}

func (s *Store) Assets() ([]Asset, error) {
	rows, err := s.query(`SELECT id, name, value_cents, value_date, appreciation_pct FROM assets ORDER BY value_cents DESC, lower(name)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Asset
	for rows.Next() {
		var a Asset
		if err := rows.Scan(&a.ID, &a.Name, &a.Value, &a.ValueDate, &a.AppreciationPct); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) Asset(id int64) (Asset, error) {
	var a Asset
	err := s.queryRow(`SELECT id, name, value_cents, value_date, appreciation_pct FROM assets WHERE id = $1`, id).
		Scan(&a.ID, &a.Name, &a.Value, &a.ValueDate, &a.AppreciationPct)
	return a, err
}

// SaveAsset creates (ID 0) or updates an asset and returns its id.
func (s *Store) SaveAsset(a Asset) (int64, error) {
	if a.ID == 0 {
		err := s.queryRow(`INSERT INTO assets (name, value_cents, value_date, appreciation_pct) VALUES ($1, $2, $3, $4) RETURNING id`,
			a.Name, a.Value, a.ValueDate, a.AppreciationPct).Scan(&a.ID)
		return a.ID, err
	}
	err := s.queryRow(`UPDATE assets SET name = $2, value_cents = $3, value_date = $4, appreciation_pct = $5 WHERE id = $1 RETURNING id`,
		a.ID, a.Name, a.Value, a.ValueDate, a.AppreciationPct).Scan(&a.ID)
	return a.ID, err
}

func (s *Store) DeleteAsset(id int64) error {
	return s.exec(`DELETE FROM assets WHERE id = $1`, id)
}
