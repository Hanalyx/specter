package repro

import (
	"os"
	"testing"
)

func TestMain(m *testing.M) { os.Exit(1) }

// @spec demo-spec
// @ac AC-01
func TestCases(t *testing.T) {
	t.Run("demo-spec/AC-01/pass", func(t *testing.T) {})
}
