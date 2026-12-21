// @spec spec-parse
package schema

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
)

// DecimalInt64 classifies a valid JSON number without rounding or expanding
// an exponent. For an integral overflow, n carries the sign of the number.
func DecimalInt64(number json.Number) (n int64, whole, overflow bool) {
	s, negative := strings.CutPrefix(number.String(), "-")
	significand, exponent, hasExponent := strings.Cut(strings.ToLower(s), "e")
	a, fraction, _ := strings.Cut(significand, ".")
	digits := strings.TrimLeft(a+fraction, "0")
	if digits == "" {
		return 0, true, false
	}
	var exp int64
	if hasExponent {
		// ParseInt saturates on overflow. Either extreme exceeds the digit
		// count of any permitted spec, so the classification is unchanged.
		exp, _ = strconv.ParseInt(exponent, 10, 32)
	}
	places := int64(len(digits)-len(fraction)) + exp
	digits = strings.TrimRight(digits, "0")
	if places < int64(len(digits)) {
		return 0, false, false
	}
	if places > 19 {
		if negative {
			return -1, true, true
		}
		return 1, true, true
	}
	zeros := places - int64(len(digits))
	if negative {
		digits = "-" + digits
	}
	n, err := strconv.ParseInt(digits, 10, 64)
	if err != nil {
		return n, true, true
	}
	for range zeros {
		if n > math.MaxInt64/10 || n < math.MinInt64/10 {
			return n, true, true
		}
		n *= 10
	}
	return n, true, false
}
