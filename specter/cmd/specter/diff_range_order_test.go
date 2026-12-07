// @spec spec-diff
package main

import "testing"

// @ac AC-21
func TestDiffCLIRangeOrder(t *testing.T) {
	t.Run("spec-diff/AC-21/dependency change report", func(t *testing.T) {
		dir := t.TempDir()
		base := minimalValidSpec("example", 2, "AC-01")
		writeRawFile(t, dir, "old.spec.yaml", base+`  depends_on:
    - {spec_id: h, version_range: "^1.0.8"}
    - {spec_id: b, version_range: "^1.0.2"}
    - {spec_id: steady, version_range: "^1.0.0"}
    - {spec_id: g, version_range: "^1.0.7"}
    - {spec_id: retired, version_range: "^1.0.0"}
    - {spec_id: c, version_range: "^1.0.3"}
    - {spec_id: a, version_range: "^1.0.1"}
    - {spec_id: i, version_range: "^1.0.9"}
    - {spec_id: d, version_range: "^1.0.4"}
    - {spec_id: f, version_range: "^1.0.6"}
    - {spec_id: e, version_range: "^1.0.5"}
`)
		writeRawFile(t, dir, "new.spec.yaml", base+`  depends_on:
    - {spec_id: c, version_range: "^2.0.3"}
    - {spec_id: i, version_range: "^2.0.9"}
    - {spec_id: f, version_range: "^2.0.6"}
    - {spec_id: added, version_range: "^1.0.0"}
    - {spec_id: e, version_range: "^2.0.5"}
    - {spec_id: a, version_range: "^2.0.1"}
    - {spec_id: h, version_range: "^2.0.8"}
    - {spec_id: steady, version_range: "^1.0.0"}
    - {spec_id: d, version_range: "^2.0.4"}
    - {spec_id: b, version_range: "^2.0.2"}
    - {spec_id: g, version_range: "^2.0.7"}
`)
		const want = `spec example 1.0.0 → 1.0.0 [patch]

  ~depends_on a: ^1.0.1 → ^2.0.1
  ~depends_on b: ^1.0.2 → ^2.0.2
  ~depends_on c: ^1.0.3 → ^2.0.3
  ~depends_on d: ^1.0.4 → ^2.0.4
  ~depends_on e: ^1.0.5 → ^2.0.5
  ~depends_on f: ^1.0.6 → ^2.0.6
  ~depends_on g: ^1.0.7 → ^2.0.7
  ~depends_on h: ^1.0.8 → ^2.0.8
  ~depends_on i: ^1.0.9 → ^2.0.9
`
		for run := 1; run <= 20; run++ {
			stdout, stderr, code := runCLISplit(t, dir, "diff", "old.spec.yaml", "new.spec.yaml")
			if code != 0 {
				t.Errorf("run %d: exit %d, want 0; stderr: %s", run, code, stderr)
			}
			if stdout != want {
				t.Errorf("run %d: stdout:\n%s\nwant:\n%s", run, stdout, want)
			}
		}
	})
}
