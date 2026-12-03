package finance

import (
	"math"
	"time"
)

// AppreciatedValue estimates what an asset is worth on day `at`, from its
// value on day `since` and an annual appreciation rate in percent (negative
// = depreciation), compounded by elapsed days. Before `since` it is the value
// itself.
func AppreciatedValue(value int64, since time.Time, annualPct float64, at time.Time) int64 {
	days := DateOnly(at).Sub(DateOnly(since)).Hours() / 24
	if days <= 0 || annualPct == 0 {
		return value
	}
	return int64(math.Round(float64(value) * math.Pow(1+annualPct/100, days/365)))
}
