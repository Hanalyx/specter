package fixture

import "testing"

// @spec user-create
// @ac AC-03
func TestDup(t *testing.T) {
	t.Run("user-create/AC-03", func(t *testing.T) {})
	t.Run("user-create/AC-03", func(t *testing.T) { t.Fail() })
}
