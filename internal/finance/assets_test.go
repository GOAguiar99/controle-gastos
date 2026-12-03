package finance

import (
	"testing"
	"time"
)

func TestAppreciatedValue(t *testing.T) {
	d := func(y, m, day int) time.Time { return time.Date(y, time.Month(m), day, 0, 0, 0, 0, time.UTC) }
	cases := []struct {
		since, at time.Time
		pct       float64
		want      int64
	}{
		{d(2025, 1, 1), d(2026, 1, 1), 10, 110000000},   // one year at 10%
		{d(2024, 1, 1), d(2025, 12, 31), 10, 121000000}, // 730 days: two years
		{d(2026, 1, 1), d(2025, 1, 1), 10, 100000000},   // date before the value
		{d(2025, 1, 1), d(2026, 1, 1), 0, 100000000},
		{d(2025, 1, 1), d(2026, 1, 1), -20, 80000000}, // a car loses value
	}
	for _, c := range cases {
		if got := AppreciatedValue(100000000, c.since, c.pct, c.at); got != c.want {
			t.Errorf("%v→%v %v%%: %d, want %d", c.since, c.at, c.pct, got, c.want)
		}
	}
}
