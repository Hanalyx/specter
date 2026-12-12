package repro

import (
	"testing"
	"time"
)

// @spec demo-spec
// @ac AC-01
func TestCases(t *testing.T) {
	t.Run("demo-spec/AC-01/pass", func(t *testing.T) {})
	t.Run("demo-spec/AC-01/problem", func(t *testing.T) { go func() { panic("background boom") }(); time.Sleep(time.Second) })
}
