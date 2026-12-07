// @spec spec-resolve
package main

import (
	"slices"
	"strings"
	"testing"
)

const dotNodeLines = `digraph specs {
  rankdir=BT;
  "alpha";
  "beta";
  "zulu";
`

const mermaidNodeLines = `graph BT
    alpha["alpha@1.0.0"]
    beta["beta@1.0.0"]
    zulu["zulu@1.0.0"]
`

// Compare each distinct document from the 20 processes. Keep the edge check
// independent so a node-order failure cannot mask a change to the edge lines.
func checkGraphRenders(t *testing.T, dir, flag, wantNodes, wantEdges string, wantExit int) {
	t.Helper()
	outputs := make(map[string]int)
	for run := 1; run <= 20; run++ {
		out, stderr, code := runCLISplit(t, dir, "resolve", flag)
		outputs[out]++
		if code != wantExit {
			t.Errorf("run %d: exit %d, want %d", run, code, wantExit)
		}
		if wantExit == 1 && !strings.HasPrefix(stderr, "error [circular_dependency] ") {
			t.Errorf("run %d: missing cycle diagnostic on stderr: %q", run, stderr)
		}
	}
	for out, count := range outputs {
		lines := strings.SplitAfter(out, "\n")
		firstEdge := slices.IndexFunc(lines, func(line string) bool {
			return strings.Contains(line, "->")
		})
		if firstEdge < 0 {
			t.Errorf("%d renders have no edge lines:\n%s", count, out)
			continue
		}
		if got := strings.Join(lines[:firstEdge], ""); got != wantNodes {
			t.Errorf("%d renders have incorrect node lines:\n%swant:\n%s", count, got, wantNodes)
		}
		if got := strings.Join(lines[firstEdge:], ""); got != wantEdges {
			t.Errorf("%d renders have incorrect edge lines:\n%swant:\n%s", count, got, wantEdges)
		}
	}
	if len(outputs) != 1 {
		t.Errorf("20 runs produced %d distinct stdout documents, want 1", len(outputs))
	}
}

// @ac AC-25
func TestResolveGraphOrderAcyclic(t *testing.T) {
	t.Run("spec-resolve/AC-25", func(t *testing.T) {
		dir := t.TempDir()
		writeResolverNode(t, dir, "a", "zulu", "", "")
		writeResolverNode(t, dir, "b", "beta", "zulu", "^1.0.0")
		writeSpec(t, dir, "c.spec.yaml", minimalValidSpec("alpha", 2, "AC-01")+`
  depends_on:
    - {spec_id: zulu, version_range: "^1.0.0"}
    - {spec_id: beta, version_range: "^1.0.0"}
`)
		t.Run("dot", func(t *testing.T) {
			checkGraphRenders(t, dir, "--dot", dotNodeLines, `  "alpha" -> "zulu" [label="^1.0.0"];
  "alpha" -> "beta" [label="^1.0.0"];
  "beta" -> "zulu" [label="^1.0.0"];
}
`, 0)
		})
		t.Run("mermaid", func(t *testing.T) {
			checkGraphRenders(t, dir, "--mermaid", mermaidNodeLines, `    alpha -->|"^1.0.0"| zulu
    alpha -->|"^1.0.0"| beta
    beta -->|"^1.0.0"| zulu
`, 0)
		})
	})
}

// @ac AC-26
func TestResolveGraphOrderCycle(t *testing.T) {
	t.Run("spec-resolve/AC-26", func(t *testing.T) {
		dir := t.TempDir()
		writeResolverNode(t, dir, "a", "zulu", "alpha", "^1.0.0")
		writeResolverNode(t, dir, "b", "beta", "", "")
		writeResolverNode(t, dir, "c", "alpha", "zulu", "^1.0.0")
		t.Run("dot", func(t *testing.T) {
			checkGraphRenders(t, dir, "--dot", dotNodeLines, `  "alpha" -> "zulu" [label="^1.0.0"];
  "zulu" -> "alpha" [label="^1.0.0"];
}
`, 1)
		})
		t.Run("mermaid", func(t *testing.T) {
			checkGraphRenders(t, dir, "--mermaid", mermaidNodeLines, `    alpha -->|"^1.0.0"| zulu
    zulu -->|"^1.0.0"| alpha
`, 1)
		})
	})
}
