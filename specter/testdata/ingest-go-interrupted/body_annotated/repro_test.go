package repro

import (
	"testing"
	"time"
)

// @spec demo-spec
// @ac AC-01
func TestCases(t *testing.T) {
	t.Run("demo-spec/AC-01/pass", func(t *testing.T) {})
	t.Run("problem", func(t *testing.T) { t.Log("// @spec demo-spec"); t.Log("// @ac AC-02"); time.Sleep(time.Second) })
}
