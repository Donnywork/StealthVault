package signer

import (
	"math/big"
	"strings"
)

// FormatUnits renders a non-negative v / 10^decimals exactly, without
// trailing zeros.
func FormatUnits(v *big.Int, decimals int) string {
	s := v.String()
	if len(s) <= decimals {
		s = strings.Repeat("0", decimals-len(s)+1) + s
	}
	intPart, frac := s[:len(s)-decimals], strings.TrimRight(s[len(s)-decimals:], "0")
	if frac == "" {
		return intPart
	}
	return intPart + "." + frac
}
