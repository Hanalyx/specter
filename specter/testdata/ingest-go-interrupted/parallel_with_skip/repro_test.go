package repro

import (
	"testing"
	"time"
)

// @spec demo-spec
// @ac AC-01
func TestCases(t *testing.T) {
	t.Run("demo-spec/AC-01/fast", func(t *testing.T) { t.Parallel() })
	t.Run("demo-spec/AC-02/slow", func(t *testing.T) { t.Parallel(); time.Sleep(time.Second) })
	t.Run("demo-spec/AC-03/skip", func(t *testing.T) { t.Skip("not today") })
}
