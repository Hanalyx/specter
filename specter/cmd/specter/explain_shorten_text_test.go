// explain_shorten_text_test.go -- the spec card shortens long criterion
// descriptions on a character boundary.
//
// @spec spec-explain
package main

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// dotbarSpec is the AC-22 workspace spec. AC-01 has 65 characters and its
// 47th is the two-byte middle dot. AC-02 is 41 copies of the two-byte e-acute
// (41 characters, 82 bytes). AC-03 has 48 ASCII characters and AC-04 has 51.
const dotbarSpec = `spec:
  id: dotbar
  version: "1.0.0"
  status: approved
  tier: 3
  context:
    system: Fixture
  objective:
    summary: Fixture for shortened explain text.
  constraints:
    - id: C-01
      description: The status bar MUST show counts.
  acceptance_criteria:
    - id: AC-01
      description: "Status bar shows the count of declared specs a·b coverage percent"
      references_constraints: ["C-01"]
    - id: AC-02
      description: "ééééééééééééééééééééééééééééééééééééééééé"
      references_constraints: ["C-01"]
    - id: AC-03
      description: "Status bar shows the count of declared specs abc"
      references_constraints: ["C-01"]
    - id: AC-04
      description: "Status bar shows the count of declared specs abcdef"
      references_constraints: ["C-01"]
`

// cardDescription returns the description cell of the spec-card row for acID:
// the text after the AC column with trailing spaces removed. The fixture has
// no test files, so the files column is empty and the cell is the row's tail.
func cardDescription(t *testing.T, out, acID string) string {
	t.Helper()
	marker := " " + acID + " "
	found := ""
	count := 0
	for _, line := range strings.Split(out, "\n") {
		if !strings.HasPrefix(line, "  ") {
			continue
		}
		idx := strings.Index(line, marker)
		if idx < 0 {
			continue
		}
		count++
		found = strings.TrimSpace(line[idx+len(marker):])
	}
	if count != 1 {
		t.Fatalf("want exactly one card row for %s, got %d in:\n%q", acID, count, out)
	}
	return found
}

// @ac AC-22
func TestExplainCardShortensOnCharacterBoundary(t *testing.T) {
	t.Run("spec-explain/AC-22/spec card cuts on a character boundary", func(t *testing.T) {
		dir := t.TempDir()
		writeSpec(t, dir, "dotbar.spec.yaml", dotbarSpec)

		out, errOut, code := runCLISplit(t, dir, "explain", "dotbar")
		if code != 0 {
			t.Fatalf("explain dotbar exit %d, want 0\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
		}

		t.Run("stdout is valid UTF-8", func(t *testing.T) {
			if !utf8.ValidString(out) {
				t.Errorf("stdout is not valid UTF-8:\n%q", out)
			}
		})

		for _, tc := range []struct {
			ac, name, want string
		}{
			{"AC-01", "65 characters cut to 47 keeps the middle dot whole", "Status bar shows the count of declared specs a·..."},
			{"AC-02", "41 two-byte characters print whole", "ééééééééééééééééééééééééééééééééééééééééé"},
			{"AC-03", "48 ASCII characters print whole", "Status bar shows the count of declared specs abc"},
			{"AC-04", "51 ASCII characters cut to 47 plus dots", "Status bar shows the count of declared specs ab..."},
		} {
			t.Run(tc.ac+"/"+tc.name, func(t *testing.T) {
				got := cardDescription(t, out, tc.ac)
				if got != tc.want {
					t.Errorf("%s description cell = %q, want %q", tc.ac, got, tc.want)
				}
			})
		}
	})
}
