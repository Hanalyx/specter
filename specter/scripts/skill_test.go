// @spec spec-skill
package scripts_test

import (
	"os/exec"
	"path/filepath"
	"testing"
)

// @ac AC-01
// @ac AC-02
// @ac AC-03
func TestSkill(t *testing.T) {
	cli := filepath.Join(t.TempDir(), "specter")
	if out, err := exec.Command("go", "build", "-o", cli, "../cmd/specter").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	run := func(t *testing.T, name string) {
		t.Helper()
		if out, err := exec.Command("python3", "-I", "-B", "skill_contract.py", cli, name).CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
	}
	t.Run("spec-skill/AC-01/package", func(t *testing.T) { run(t, "Skill.test_package") })
	t.Run("spec-skill/AC-02/drift", func(t *testing.T) { run(t, "Skill.test_drift") })
	t.Run("spec-skill/AC-03/applications", func(t *testing.T) { run(t, "Skill.test_apps") })
}
