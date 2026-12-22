package domain

import (
	"database/sql/driver"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Money is an amount in minor units (cents). Sums and comparisons are exact, which they are not
// in float64. It reads and writes as a plain decimal number in JSON and as NUMERIC in PostgreSQL.
type Money int64

// Unit is one whole currency unit, so 25 * Unit is 25.00.
const Unit Money = 100

// ErrInvalidMoney is returned for anything that is not a decimal with at most two decimal places.
var ErrInvalidMoney = errors.New("amount must be a decimal number with at most 2 decimal places")

// ParseMoney reads a decimal such as "12", "12.5" or "-0.05". It refuses to round.
func ParseMoney(s string) (Money, error) {
	digits, negative := strings.CutPrefix(s, "-")
	whole, frac, hasPoint := strings.Cut(digits, ".")
	frac = strings.TrimRight(frac, "0")
	if whole == "" || !allDigits(whole) || !allDigits(frac) || len(frac) > 2 || (hasPoint && strings.HasSuffix(digits, ".")) {
		return 0, ErrInvalidMoney
	}
	frac += strings.Repeat("0", 2-len(frac))

	n, err := strconv.ParseInt(whole+frac, 10, 64)
	if err != nil {
		return 0, ErrInvalidMoney
	}
	if negative {
		n = -n
	}
	return Money(n), nil
}

func allDigits(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// String formats the amount with two decimal places.
func (m Money) String() string {
	sign, n := "", uint64(m)
	if m < 0 {
		sign, n = "-", -n
	}
	return fmt.Sprintf("%s%d.%02d", sign, n/100, n%100)
}

// Float64 is for metrics and traces only. Never do arithmetic on money with it.
func (m Money) Float64() float64 { return float64(m) / 100 }

// Add returns m + n, or an error if the result does not fit.
func (m Money) Add(n Money) (Money, error) {
	if (n > 0 && m > math.MaxInt64-n) || (n < 0 && m < math.MinInt64-n) {
		return 0, errors.New("amount out of range")
	}
	return m + n, nil
}

// MarshalJSON writes a JSON number.
func (m Money) MarshalJSON() ([]byte, error) { return []byte(m.String()), nil }

// UnmarshalJSON reads a JSON number from its text, so it never passes through a float.
func (m *Money) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		return nil
	}
	v, err := ParseMoney(string(b))
	if err != nil {
		return err
	}
	*m = v
	return nil
}

// Value implements driver.Valuer.
func (m Money) Value() (driver.Value, error) { return m.String(), nil }

// Scan implements sql.Scanner for NUMERIC columns.
func (m *Money) Scan(src any) error {
	s, ok := src.(string)
	if !ok {
		return fmt.Errorf("cannot scan %T into Money", src)
	}
	v, err := ParseMoney(s)
	if err != nil {
		return fmt.Errorf("scan %q: %w", s, err)
	}
	*m = v
	return nil
}
