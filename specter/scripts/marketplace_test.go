package scripts_test

import (
	"os/exec"
	"testing"
)

// Exercise the actual release helper with isolated GitHub and Marketplace adapters.
func marketplaceCase(t *testing.T, name string) {
	t.Helper()
	cmd := exec.Command("python3", "-B", "-m", "unittest", "marketplace_test.Marketplace."+name)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

// @spec spec-release-gate
// @ac AC-24
func TestMarketplaceChannel(t *testing.T) {
	t.Run("spec-release-gate/AC-24/version and channel", func(t *testing.T) {
		marketplaceCase(t, "test_channel")
	})
}

// @spec spec-release-gate
// @ac AC-25
func TestMarketplaceApproval(t *testing.T) {
	t.Run("spec-release-gate/AC-25/approved package only", func(t *testing.T) {
		marketplaceCase(t, "test_approval")
	})
}

// @spec spec-release-gate
// @ac AC-26
func TestMarketplaceVerification(t *testing.T) {
	t.Run("spec-release-gate/AC-26/verify without uploading", func(t *testing.T) {
		marketplaceCase(t, "test_verification")
	})
}
