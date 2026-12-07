// Package textfmt formats values for human-readable reports.
package textfmt

import "strconv"

// SingleLine returns the contents of a Go double-quoted string literal.
func SingleLine(value string) string {
	quoted := strconv.Quote(value)
	return quoted[1 : len(quoted)-1]
}
