// Package domain holds the money rules of the wallet and settlement slice. It is pure Go: no I/O, no AWS,
// no clock. Amounts are int64 minor units; odds are exact decimals with four places.
package domain

import (
	"errors"
	"fmt"
	"math"
	"math/bits"
	"strconv"
	"strings"
)

// OddsScale is the fixed-point scale of decimal odds: "2.35" is stored as 23500.
const OddsScale = 10_000

// Odds are decimal odds in ten-thousandths.
type Odds int64

// ParseOdds parses decimal odds such as "2.35" exactly. Odds must be greater than 1.
func ParseOdds(s string) (Odds, error) {
	whole, frac, _ := strings.Cut(s, ".")
	if whole == "" || len(frac) > 4 || strings.ContainsAny(whole+frac, "+-") {
		return 0, fmt.Errorf("%w: odds %q", ErrInvalid, s)
	}
	frac += strings.Repeat("0", 4-len(frac))
	w, err1 := strconv.ParseInt(whole, 10, 64)
	f, err2 := strconv.ParseInt(frac, 10, 64)
	if err1 != nil || err2 != nil || w > math.MaxInt64/OddsScale-1 {
		return 0, fmt.Errorf("%w: odds %q", ErrInvalid, s)
	}
	o := Odds(w*OddsScale + f)
	if o <= OddsScale {
		return 0, fmt.Errorf("%w: odds must exceed 1.0, got %q", ErrInvalid, s)
	}
	return o, nil
}

// Payout returns floor(stake × odds) in minor units. The remainder stays with the house.
func Payout(stake int64, odds Odds) (int64, error) {
	if stake <= 0 || odds <= OddsScale {
		return 0, fmt.Errorf("%w: stake %d, odds %d", ErrInvalid, stake, odds)
	}
	hi, lo := bits.Mul64(uint64(stake), uint64(odds))
	if hi >= OddsScale { // quotient would not fit in 64 bits
		return 0, ErrOverflow
	}
	q, _ := bits.Div64(hi, lo, OddsScale)
	if q > math.MaxInt64 {
		return 0, ErrOverflow
	}
	return int64(q), nil
}

// AddChecked adds two amounts and reports overflow instead of wrapping.
func AddChecked(a, b int64) (int64, error) {
	s := a + b
	if (b > 0 && s < a) || (b < 0 && s > a) {
		return 0, ErrOverflow
	}
	return s, nil
}

// Typed errors. Adapters map storage failures onto these; callers decide with errors.Is.
var (
	ErrInvalid           = errors.New("invalid input")
	ErrOverflow          = errors.New("amount overflow")
	ErrInsufficientFunds = errors.New("insufficient funds")
	ErrAccountBlocked    = errors.New("account blocked")
	ErrStakeLimits       = errors.New("stake outside limits")
	ErrUnbalanced        = errors.New("ledger transaction does not sum to zero")
)
