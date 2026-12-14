package repro

import (
	"os"
	"testing"
)

// @spec demo-spec
// @ac AC-01
func TestCases(t *testing.T) {
	t.Run("demo-spec/AC-01/pass", func(t *testing.T) {})
	t.Run("demo-spec/AC-01/problem", func(t *testing.T) { os.Exit(1) })
}
