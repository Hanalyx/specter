package transportfixture

import "testing"

func TestComplete(t *testing.T) {
	// @spec transport-spec
	// @ac AC-01
	t.Log("// @spec transport-spec")
	t.Log("// @ac AC-01")
}
func TestSplit(t *testing.T) {
	// @spec transport-spec
	// @ac AC-01
	t.Log("// @spec transport-spec")
	t.Run("child", func(t *testing.T) {
		// @spec transport-spec
		// @ac AC-01
		t.Log("// @ac AC-01")
	})
}
func TestName(t *testing.T) {
	t.Run("transport-spec/AC-01", func(t *testing.T) {
		// @spec transport-spec
		// @ac AC-01
		t.Log("// @spec other-spec")
		t.Log("// @ac AC-02")
	})
}
