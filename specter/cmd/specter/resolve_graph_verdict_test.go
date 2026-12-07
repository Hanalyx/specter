// @spec spec-resolve
package main

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/Hanalyx/specter/internal/resolver"
)

func writeResolverNode(t *testing.T, dir, file, id, dependency, versionRange string) {
	t.Helper()
	spec := minimalValidSpec(id, 2, "AC-01")
	if dependency != "" {
		spec += "\n  depends_on:\n    - spec_id: " + dependency + "\n"
		if versionRange != "" {
			spec += "      version_range: '" + versionRange + "'\n"
		}
	}
	writeSpec(t, dir, file+".spec.yaml", spec)
}

type resolveExpectation struct {
	nodes      []string
	edges      [][2]string
	order      []string
	diagnostic resolver.Diagnostic
}

func checkResolverGraph(t *testing.T, dir string, want resolveExpectation) {
	t.Helper()
	if out, code := runCLI(t, dir, "parse"); code != 0 {
		t.Fatalf("fixture failed before graph construction: %s", out)
	}
	_, stderr, textCode := runCLISplit(t, dir, "resolve")
	stdout, _, jsonCode := runCLISplit(t, dir, "resolve", "--json")
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(stdout), &fields); err != nil {
		t.Fatalf("expected one complete graph on stdout: %v\n%s", err, stdout)
	}
	for _, field := range []string{"nodes", "edges", "topological_order", "diagnostics"} {
		if _, ok := fields[field]; !ok {
			t.Errorf("missing graph field %s", field)
		}
	}
	var graph resolver.SpecGraph
	if err := json.Unmarshal([]byte(stdout), &graph); err != nil {
		t.Fatal(err)
	}
	if ids := slices.Sorted(maps.Keys(graph.Nodes)); !slices.Equal(ids, want.nodes) {
		t.Errorf("node ids %v, want %v", ids, want.nodes)
	}
	var edges [][2]string
	for _, e := range graph.Edges {
		edges = append(edges, [2]string{e.From, e.To})
	}
	if len(edges) != len(want.edges) {
		t.Errorf("edges %v, want %v", edges, want.edges)
	}
	for _, e := range want.edges {
		if !slices.Contains(edges, e) {
			t.Errorf("missing edge %v", e)
		}
	}
	if want.order != nil && !slices.Equal(graph.TopologicalOrder, want.order) {
		t.Errorf("order %v, want %v", graph.TopologicalOrder, want.order)
	}
	wantCode := 0
	d := want.diagnostic
	if d.Kind == "" {
		if len(graph.Diagnostics) != 0 {
			t.Errorf("unexpected diagnostics %v", graph.Diagnostics)
		}
	} else {
		wantCode = 1
		if !strings.Contains(stderr, "error ["+d.Kind+"]") {
			t.Errorf("missing text diagnostic %s: %s", d.Kind, stderr)
		}
		if len(graph.Diagnostics) != 1 {
			t.Fatalf("want one diagnostic, got %v", graph.Diagnostics)
		}
		got := graph.Diagnostics[0]
		if got.Kind != d.Kind || got.Severity != "error" || got.SpecID != d.SpecID || got.MissingDep != d.MissingDep || got.RequiredRange != d.RequiredRange || got.ActualVersion != d.ActualVersion || !slices.Equal(got.CyclePath, d.CyclePath) {
			t.Errorf("unexpected JSON diagnostic %+v, want error %+v", got, d)
		}
	}
	if textCode != wantCode || jsonCode != wantCode {
		t.Errorf("text exit %d, JSON exit %d; want both %d", textCode, jsonCode, wantCode)
	}
}

// @ac AC-19
func TestResolveDuplicateVerdict(t *testing.T) {
	t.Run("spec-resolve/AC-19", func(t *testing.T) {
		dir := t.TempDir()
		for _, file := range []string{"first", "second"} {
			writeResolverNode(t, dir, file, "sample", "", "")
		}
		checkResolverGraph(t, dir, resolveExpectation{nodes: []string{"sample"}, diagnostic: resolver.Diagnostic{Kind: "duplicate_id", SpecID: "sample"}})
	})
}

// @ac AC-20
func TestResolveDanglingVerdict(t *testing.T) {
	t.Run("spec-resolve/AC-20", func(t *testing.T) {
		dir := t.TempDir()
		writeResolverNode(t, dir, "sample", "sample", "missing", "")
		checkResolverGraph(t, dir, resolveExpectation{nodes: []string{"sample"}, diagnostic: resolver.Diagnostic{Kind: "dangling_reference", SpecID: "sample", MissingDep: "missing"}})
	})
}

// @ac AC-21
func TestResolveVersionVerdict(t *testing.T) {
	t.Run("spec-resolve/AC-21", func(t *testing.T) {
		dir := t.TempDir()
		writeResolverNode(t, dir, "sample", "sample", "other", "^2.0.0")
		writeResolverNode(t, dir, "other", "other", "", "")
		checkResolverGraph(t, dir, resolveExpectation{nodes: []string{"other", "sample"}, edges: [][2]string{{"sample", "other"}}, diagnostic: resolver.Diagnostic{Kind: "version_mismatch", SpecID: "sample", RequiredRange: "^2.0.0", ActualVersion: "1.0.0"}})
	})
}

// @ac AC-22
func TestResolveCycleVerdict(t *testing.T) {
	t.Run("spec-resolve/AC-22", func(t *testing.T) {
		dir := t.TempDir()
		writeResolverNode(t, dir, "sample", "sample", "other", "")
		writeResolverNode(t, dir, "other", "other", "sample", "")
		checkResolverGraph(t, dir, resolveExpectation{nodes: []string{"other", "sample"}, edges: [][2]string{{"sample", "other"}, {"other", "sample"}}, diagnostic: resolver.Diagnostic{Kind: "circular_dependency", CyclePath: []string{"other", "sample", "other"}}})
	})
}

// @ac AC-23
func TestResolveCleanVerdict(t *testing.T) {
	t.Run("spec-resolve/AC-23", func(t *testing.T) {
		dir := t.TempDir()
		writeResolverNode(t, dir, "sample", "sample", "other", "")
		writeResolverNode(t, dir, "other", "other", "", "")
		checkResolverGraph(t, dir, resolveExpectation{nodes: []string{"other", "sample"}, edges: [][2]string{{"sample", "other"}}, order: []string{"other", "sample"}})
	})
}

// @ac AC-24
func TestResolveDependentsOwnVerdict(t *testing.T) {
	t.Run("spec-resolve/AC-24", func(t *testing.T) {
		dir := t.TempDir()
		writeResolverNode(t, dir, "client", "client", "base", "")
		writeResolverNode(t, dir, "base", "base", "", "")
		writeResolverNode(t, dir, "broken", "broken", "absent", "")
		if out, code := runCLI(t, dir, "resolve"); code != 1 || !strings.Contains(out, "error [dangling_reference]") {
			t.Fatalf("invalid graph control: exit %d %s", code, out)
		}
		for _, tc := range []struct {
			id   string
			deps []string
		}{{"base", []string{"client"}}, {"client", []string{}}} {
			args := []string{"resolve", "dependents", tc.id}
			text, _, code := runCLISplit(t, dir, args...)
			if code != 0 || !slices.Equal(strings.Fields(text), tc.deps) {
				t.Errorf("query %s: exit %d text %q", tc.id, code, text)
			}
			out, _, code := runCLISplit(t, dir, append(args, "--json")...)
			var doc struct {
				ID         string   `json:"spec_id"`
				Dependents []string `json:"dependents"`
			}
			if err := json.Unmarshal([]byte(out), &doc); err != nil || code != 0 || doc.ID != tc.id || doc.Dependents == nil || !slices.Equal(doc.Dependents, tc.deps) {
				t.Errorf("query %s: exit %d JSON %s", tc.id, code, out)
			}
		}
		for _, flags := range [][]string{nil, {"--json"}} {
			out, stderr, code := runCLISplit(t, dir, append([]string{"resolve", "dependents", "unknown"}, flags...)...)
			if code != 1 || out != "" || strings.TrimSpace(stderr) != `error: spec "unknown" not found in graph` {
				t.Errorf("unknown id: exit %d stdout %q stderr %q", code, out, stderr)
			}
		}
	})
}
