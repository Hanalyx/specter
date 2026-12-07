// @spec spec-diff
package diff

import (
	"slices"
	"testing"

	"github.com/Hanalyx/specter/internal/schema"
)

// @ac AC-21
func TestDiffDepsRangeOrder(t *testing.T) {
	t.Run("spec-diff/AC-21/dependency change slice", func(t *testing.T) {
		old := []schema.DependencyRef{
			{SpecID: "h", VersionRange: "^1.0.8"},
			{SpecID: "b", VersionRange: "^1.0.2"},
			{SpecID: "steady", VersionRange: "^1.0.0"},
			{SpecID: "g", VersionRange: "^1.0.7"},
			{SpecID: "retired", VersionRange: "^1.0.0"},
			{SpecID: "c", VersionRange: "^1.0.3"},
			{SpecID: "a", VersionRange: "^1.0.1"},
			{SpecID: "i", VersionRange: "^1.0.9"},
			{SpecID: "d", VersionRange: "^1.0.4"},
			{SpecID: "f", VersionRange: "^1.0.6"},
			{SpecID: "e", VersionRange: "^1.0.5"},
		}
		newDeps := []schema.DependencyRef{
			{SpecID: "c", VersionRange: "^2.0.3"},
			{SpecID: "i", VersionRange: "^2.0.9"},
			{SpecID: "f", VersionRange: "^2.0.6"},
			{SpecID: "added", VersionRange: "^1.0.0"},
			{SpecID: "e", VersionRange: "^2.0.5"},
			{SpecID: "a", VersionRange: "^2.0.1"},
			{SpecID: "h", VersionRange: "^2.0.8"},
			{SpecID: "steady", VersionRange: "^1.0.0"},
			{SpecID: "d", VersionRange: "^2.0.4"},
			{SpecID: "b", VersionRange: "^2.0.2"},
			{SpecID: "g", VersionRange: "^2.0.7"},
		}
		want := []DepChange{
			{"a", "^1.0.1", "^2.0.1"},
			{"b", "^1.0.2", "^2.0.2"},
			{"c", "^1.0.3", "^2.0.3"},
			{"d", "^1.0.4", "^2.0.4"},
			{"e", "^1.0.5", "^2.0.5"},
			{"f", "^1.0.6", "^2.0.6"},
			{"g", "^1.0.7", "^2.0.7"},
			{"h", "^1.0.8", "^2.0.8"},
			{"i", "^1.0.9", "^2.0.9"},
		}
		for call := 1; call <= 20; call++ {
			if got := diffDeps(old, newDeps); !slices.Equal(got, want) {
				t.Errorf("call %d: dependency changes:\n got %v\nwant %v", call, got, want)
			}
		}
	})
}
