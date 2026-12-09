package textfmt

import "unicode/utf8"

// Truncate shortens value to at most limit characters, counted as Unicode
// code points. When value is longer than limit, it keeps the leading
// characters and appends marker so the result is exactly limit characters.
// The cut always falls on a character boundary, so valid UTF-8 input stays
// valid UTF-8. Go's fmt width verbs also count code points, so a padded
// column that holds the result stays aligned.
func Truncate(value string, limit int, marker string) string {
	if utf8.RuneCountInString(value) <= limit {
		return value
	}
	keep := limit - utf8.RuneCountInString(marker)
	if keep < 0 {
		keep = 0
	}
	for i := range value {
		if keep == 0 {
			return value[:i] + marker
		}
		keep--
	}
	return value + marker
}
