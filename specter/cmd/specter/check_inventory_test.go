// @spec spec-check
package main

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/token"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Hanalyx/specter/internal/checker"
)

// Inspector covers direct diagnostic constructors and the two dynamic sources
// in checkCmd: refuse calls and resolver errors copied into the early report.
func emittedCheckKinds(t *testing.T) map[string]bool {
	t.Helper()
	kinds := map[string]bool{}
	fs := token.NewFileSet()
	record := func(expr ast.Expr) {
		lit, ok := expr.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			t.Fatalf("unrecognized kind producer at %v", fs.Position(expr.Pos()))
		}
		kind, err := strconv.Unquote(lit.Value)
		if err != nil {
			t.Fatal(err)
		}
		kinds[kind] = true
	}
	for _, dir := range []string{".", "../../internal/manifest", "../../internal/checker", "../../internal/resolver"} {
		for _, file := range parseProductionFiles(t, fs, dir) {
			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				inCheck := ok && dir == "." && fn.Name.Name == "checkCmd"
				ast.Inspect(decl, func(node ast.Node) bool {
					switch n := node.(type) {
					case *ast.CallExpr:
						if name, ok := n.Fun.(*ast.Ident); inCheck && ok && name.Name == "refuse" {
							record(n.Args[0])
						}
					case *ast.CompositeLit:
						var typ string
						switch id := n.Type.(type) {
						case *ast.Ident:
							typ = id.Name
						case *ast.SelectorExpr:
							typ = id.Sel.Name
						}
						if typ != "CheckDiagnostic" && !(dir == "../../internal/resolver" && typ == "Diagnostic") {
							return true
						}
						for _, el := range n.Elts {
							kv, ok := el.(*ast.KeyValueExpr)
							if !ok {
								continue
							}
							key, ok := kv.Key.(*ast.Ident)
							if !ok || key.Name != "Kind" {
								continue
							}
							if inCheck {
								if id, ok := kv.Value.(*ast.Ident); ok && id.Name == "kind" {
									continue
								}
								if sel, ok := kv.Value.(*ast.SelectorExpr); ok && sel.Sel.Name == "Kind" {
									continue
								}
							}
							record(kv.Value)
						}
					}
					return true
				})
			}
		}
	}
	return kinds
}

func checkInventoryRun(t *testing.T, missing map[string]bool, dir, refusal string, flags ...string) {
	t.Helper()
	text, stderr, code := runCLISplit(t, dir, checkOrderArgs("text", flags...)...)
	out, _, jcode := runCLISplit(t, dir, checkOrderArgs("json", flags...)...)
	var result checker.CheckResult
	if err := json.Unmarshal([]byte(out), &result); err != nil || code != jcode || len(result.Diagnostics) == 0 {
		t.Fatalf("exits %d/%d: %v, text=%q stderr=%q json=%q", code, jcode, err, text, stderr, out)
	}
	if refusal != "" {
		wantExit := 1
		if refusal == "discovery_error" {
			wantExit = 78
		}
		if len(result.Diagnostics) != 1 || result.Diagnostics[0].Kind != refusal || result.Diagnostics[0].Severity != "error" || result.Summary != (checker.CheckSummary{Errors: 1}) || code != wantExit || !strings.Contains(stderr, "error") {
			t.Fatalf("refusal %s: %s %s", refusal, stderr, out)
		}
		d := result.Diagnostics[0]
		if refusal != "parse_error" && !strings.Contains(stderr, d.Message) {
			t.Fatalf("missing %q in %s", d.Message, stderr)
		}
		delete(missing, d.Kind)
		return
	}
	body, summary, ok := strings.Cut(strings.TrimSpace(text), "\n\n")
	lines := strings.Split(body, "\n")
	if !ok || len(lines) != len(result.Diagnostics) {
		t.Fatalf("diagnostic count mismatch: %s vs %s", text, out)
	}
	var counts checker.CheckSummary
	for i, d := range result.Diagnostics {
		label := d.Severity
		switch label {
		case "error":
			counts.Errors++
		case "warning":
			counts.Warnings++
			label = "warn"
		case "info":
			counts.Info++
		default:
			t.Fatalf("unexpected severity: %q", label)
		}
		if !strings.HasPrefix(lines[i], label+" ["+d.Kind+"] ") {
			t.Errorf("diagnostic mismatch: %s vs %+v", lines[i], d)
		}
		delete(missing, d.Kind)
	}
	expected := fmt.Sprintf("%d error(s), %d warning(s), %d info", counts.Errors, counts.Warnings, counts.Info)
	if counts != result.Summary || summary != expected {
		t.Errorf("summary mismatch: %s vs %+v, expected %s", summary, result.Summary, expected)
	}
}

// @ac AC-96
func TestCheckDiagnosticInventory(t *testing.T) {
	t.Run("spec-check/AC-96/all emitted kinds reach both formats", func(t *testing.T) {
		missing := emittedCheckKinds(t)
		if len(missing) == 0 {
			t.Fatal("empty diagnostic inventory")
		}
		t.Log("production kinds", slices.Sorted(maps.Keys(missing)))
		checkInventoryRun(t, missing, writeCheckParityWorkspace(t, "demo", boundsSpec("maximum: 20", "expected_output: {y: 22}")), "")
		checkInventoryRun(t, missing, strictWorkspace(t), "")
		dir := diagnosticOrderWorkspace(t)
		writeRawFile(t, dir, "known_test.go", "package sample\n// @spec alpha\n// @ac AC-01\nfunc TestQuiet(t *testing.T) {}\n")
		writeRawFile(t, dir, "other_test.go", "// @spec alpha\n// @ac AC-99 AC-3\npackage sample\n")
		writeRawFile(t, dir, "missing_test.go", "// @spec missing\npackage sample\n")
		checkInventoryRun(t, missing, dir, "", "--test", "--concrete")
		checkInventoryRun(t, missing, dir, "", "--test", "--concrete", "--strict")
		checkInventoryRun(t, missing, writeCheckParityWorkspace(t, "dup", minimalValidSpec("dup", 1, "AC-01", "AC-01")), "")
		conflict := writeCheckParityWorkspace(t, "up", strings.Replace(validSpec, "MUST hold", "The audit record MUST be written", 1))
		down := strings.NewReplacer("no-such-spec", "ok-spec", "It holds", "Deletion completes without an audit record").Replace(danglingSpec)
		writeSpec(t, conflict, "down.spec.yaml", down)
		checkInventoryRun(t, missing, conflict, "")
		checkInventoryRun(t, missing, earlyReturnWorkspace(t, "manifest"), "manifest_error")
		checkInventoryRun(t, missing, earlyReturnWorkspace(t, "parse"), "parse_error")
		checkInventoryRun(t, missing, earlyReturnWorkspace(t, "control"), "unknown_scope", "missing")
		checkInventoryRun(t, missing, earlyReturnWorkspace(t, "resolver"), "dangling_reference")
		for _, tc := range []struct{ kind, second, dep, reverse, version string }{
			{"duplicate_id", "a", "", "", ""},
			{"version_mismatch", "b", "b", "", "^2.0.0"},
			{"circular_dependency", "b", "b", "a", ""},
		} {
			graph := t.TempDir()
			writeResolverNode(t, graph, "first", "a", tc.dep, tc.version)
			writeResolverNode(t, graph, "second", tc.second, tc.reverse, "")
			checkInventoryRun(t, missing, graph, tc.kind)
		}
		// A regular file in the path also fails for users who can read chmod 000 directories.
		broken := t.TempDir()
		writeRawFile(t, broken, "broken", "file")
		writeManifest(t, broken, "system: {name: demo}\nsettings: {specs_dir: broken/specs}\n")
		checkInventoryRun(t, missing, broken, "discovery_error")
		if len(missing) > 0 {
			t.Fatalf("missing check fixtures: %v", slices.Sorted(maps.Keys(missing)))
		}
	})
}
