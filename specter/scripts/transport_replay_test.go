// @spec spec-check
package scripts_test

import (
	"os/exec"
	"testing"
)

// @ac AC-64
func TestTransportReplayChecks(t *testing.T) {
	t.Run("spec-check/AC-64/replay inputs", func(t *testing.T) {
		cmd := exec.Command("python3", "-B", "-m", "unittest", "replay_checks_test")
		cmd.Dir = "../testdata/annotation/transport"
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
	})
}
