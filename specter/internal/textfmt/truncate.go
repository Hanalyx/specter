package textfmt

import "unicode/utf8"

// Truncate shortens value to at most limit characters, counted as Unicode
// code points. When value is longer than limit, it keeps the leading
// characters and appends marker so the result is exactly limit characters.
// When marker alone has limit characters or more, the result is the first
// limit characters of marker, and a limit of zero or less gives "". The
// result never has more than limit characters. The cut always falls on a
// character boundary, so valid UTF-8 input stays valid UTF-8. Go's fmt width
// verbs also count code points, so a padded column that holds the result
// stays aligned.
func Truncate(value string, limit int, marker string) string {
	if utf8.RuneCountInString(value) <= limit {
		return value
	}
	if limit <= 0 {
		return ""
	}
	keep := limit - utf8.RuneCountInString(marker)
	if keep <= 0 {
		return prefix(marker, limit)
	}
	return prefix(value, keep) + marker
}

// prefix returns the first n characters of s, cut on a character boundary.
// It returns s when s has n characters or fewer.
func prefix(s string, n int) string {
	for i := range s {
		if n == 0 {
			return s[:i]
		}
		n--
	}
	return s
}
