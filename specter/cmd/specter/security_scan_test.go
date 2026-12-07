// @spec spec-security
package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func coveredExactly(t *testing.T, out scanOutput, want ...string) {
	t.Helper()
	var doc struct {
		Entries []struct {
			ID      string   `json:"spec_id"`
			Covered []string `json:"covered_acs"`
			Total   int      `json:"total_acs"`
		}
	}
	if err := json.Unmarshal([]byte(out.stdout), &doc); err != nil {
		t.Fatalf("coverage output: %v: %s", err, out.stdout)
	}
	if len(doc.Entries) != 1 || doc.Entries[0].ID != "sample" || doc.Entries[0].Total != 2 || !slices.Equal(doc.Entries[0].Covered, want) {
		t.Fatalf("want coverage for %v of two sample criteria, got %+v", want, doc.Entries)
	}
}

// @ac AC-01
func TestSecurityAnnotationScans(t *testing.T) {
	t.Run("spec-security/AC-01", func(t *testing.T) {
		for _, cmd := range []string{"check", "coverage", "sync", "explain"} {
			t.Run(cmd, func(t *testing.T) {
				s := regularPair(t, "80")
				var out scanOutput
				switch cmd {
				case "check":
					out = s.run(t, 10*time.Second, "check", "--test")
				case "coverage":
					out = s.run(t, 10*time.Second, "coverage", "--strictness", "annotation", "--json")
				case "sync":
					out = s.run(t, 10*time.Second, "sync", "--strictness", "annotation")
				case "explain":
					out = s.run(t, 10*time.Second, "explain", "sample")
				}
				s.boundary(t, 0)
				t.Run("warning", func(t *testing.T) {
					if skipWarnings(out.stderr, overCapName, true) != 1 {
						t.Errorf("expected oversized file warning, got %s", out.stderr)
					}
				})
				t.Run("contribution", func(t *testing.T) {
					switch cmd {
					case "coverage":
						coveredExactly(t, out, "AC-01")
					case "check":
						all := out.stdout + out.stderr
						if !strings.Contains(all, atCapName+":2 declares @ac AC-01") || strings.Contains(all, "declares @ac AC-02") {
							t.Fatal(all)
						}
					case "explain":
						if !strings.Contains(out.stdout, "50% (1/2 ACs)") || !strings.Contains(out.stdout, "COVERED  AC-01") || !strings.Contains(out.stdout, "UNCOVERED AC-02") {
							t.Fatal(out.stdout)
						}
					case "sync":
						// Failing at 80 and passing at 50 isolates one contribution out of two.
						if out.code == 0 || !strings.Contains(out.stdout, "FAIL coverage:") {
							t.Fatal(out)
						}
						control := regularPair(t, "50").run(t, 10*time.Second, "sync", "--strictness", "annotation")
						if control.code != 0 || !strings.Contains(control.stdout, "PASS coverage:") {
							t.Fatal(control)
						}
					}
				})
			})
		}
		t.Run("doctor-count", func(t *testing.T) { doctorScan(t, 0) })
		t.Run("doctor-coverage", func(t *testing.T) { doctorScan(t, 1) })
		t.Run("watch", func(t *testing.T) { watchScan(t, 1) })
		t.Run("growth", func(t *testing.T) {
			s := newScanFixture(t, "80")
			s.file(t, "control_test.go", "AC-01", 128)
			const path = "growing_test.go"
			s.file(t, path, "AC-02", fixtureCap)
			out := s.run(t, 2*time.Second, "coverage", "--json", "--strictness", "annotation")
			t.Run("contribution", func(t *testing.T) { coveredExactly(t, out, "AC-01") })
			t.Run("warning", func(t *testing.T) {
				if skipWarnings(out.stderr, path, true) != 1 {
					t.Fatal("missing growth warning:", out.stderr)
				}
			})
			v := s.visits(t, path)
			if len(v) != 1 {
				t.Fatalf("expected one recorded handle, got %d", len(v))
			}
			requireStat(t, v[0], fixtureCap)
			var total int64
			if len(v[0]) < 2 || v[0][1].Op != "grow" {
				t.Fatalf("no growth after stat: %v", v[0])
			}
			for _, e := range v[0] {
				if e.Op == "read" {
					total += e.N
				}
			}
			if total != fixtureCap+1 {
				t.Fatalf("got %d bytes, want %d", total, fixtureCap+1)
			}
		})
		t.Run("regular-link", func(t *testing.T) {
			s := newScanFixture(t, "80")
			s.file(t, "control_test.go", "AC-01", 128)
			s.file(t, "target.data", "AC-02", fixtureCap)
			if err := os.Symlink(filepath.Join(s.dir, "target.data"), filepath.Join(s.dir, "link_test.go")); err != nil {
				t.Skipf("symlinks unavailable: %v", err)
			}
			out := s.run(t, 2*time.Second, "coverage", "--json", "--strictness", "annotation")
			coveredExactly(t, out, "AC-01", "AC-02")
			if strings.Contains(out.stderr, "link_test.go") {
				t.Fatal(out.stderr)
			}
		})
	})
}
