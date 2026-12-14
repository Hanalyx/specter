// @spec spec-sync
package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const selectedGoFixture = `package parcel
import ("os"; "testing")
// @spec spec-coverage
func TestShipping(t *testing.T) {
 if os.Getenv("SCOPED_SYNC_FIXTURE") == "nomatch" {return}
 // @ac AC-83
 t.Run("spec-coverage/AC-83/regulated [label]", func(t *testing.T) {
  switch os.Getenv("SCOPED_SYNC_FIXTURE") {
  case "fail": t.Fatal("deliberate failure")
  case "stop": os.Exit(12)
  case "skip": t.Skip("deliberate skip")
  }
 })
 // @ac AC-84
 t.Run("spec-coverage/AC-84/other", func(t *testing.T) {})
}
`

func selectedSyncWorkspace(t *testing.T) string {
	t.Helper()
	body := strings.Replace(bareCriterionSpec("spec-coverage", 1), "AC-01", "AC-83", 1) + "    - id: AC-84\n      description: A sibling.\n      references_constraints: [C-01]\n"
	dir := concreteWorkspace(t, body)
	writeRawFile(t, dir, "go.mod", "module example.invalid/parcel\n\ngo 1.22\n")
	writeRawFile(t, dir, "shipping_test.go", selectedGoFixture)
	writeRawFile(t, dir, "nested/placeholder", "")
	writeRawFile(t, dir, ".specter-results.json", `{"results":[{"spec_id":"spec-coverage","ac_id":"AC-83","passed":true},{"spec_id":"unrelated","ac_id":"AC-47","passed":true}]}`)
	return dir
}

type selectedSyncDocument struct {
	Scope  string
	Passed bool
	Target *struct {
		Description string
		Source      struct {
			File string
			Line int
		}
		References []string `json:"references_constraints"`
	}
	Phases    []struct{ Phase, Status, Message string }
	Execution struct {
		Revision string `json:"tested_revision"`
		Count    *int   `json:"tests_run"`
		Tests    []struct {
			Name, Outcome string
			Target        bool
		}
	} `json:"test_execution"`
}

func selectedSyncProbe(t *testing.T, dir string, exit int, args ...string) (selectedSyncDocument, string) {
	t.Helper()
	cmd := append([]string{"sync"}, args...)
	out, se, c := runCLISplit(t, dir, cmd...)
	if (c == 0) != (exit == 0) {
		t.Errorf("text exit %d, stdout %s stderr %s", c, out, se)
	}
	body, je, jc := runCLISplit(t, dir, append(cmd, "--json")...)
	var doc selectedSyncDocument
	if err := json.Unmarshal([]byte(body), &doc); err != nil {
		t.Fatalf("invalid report %v: %v; output %q stderr %q", args, err, body, je)
	}
	if jc != c || doc.Passed != (jc == 0) || doc.Execution.Count == nil || len(doc.Phases) != 4 || !strings.Contains(out, doc.Scope) {
		t.Fatalf("verdict/report mismatch %v: %s (exit %d vs %d), text %s", args, body, jc, c, out)
	}
	for _, p := range doc.Phases {
		if !strings.Contains(out, p.Status) || !strings.Contains(out, p.Phase) {
			t.Errorf("phase missing from text: %+v %s", p, out)
		}
	}
	return doc, out
}

// @ac AC-31
func TestSelectedSyncRecorded(t *testing.T) {
	t.Run("spec-sync/AC-31/recorded target and blocked dependency", func(t *testing.T) {
		dir := selectedSyncWorkspace(t)
		doc, out := selectedSyncProbe(t, filepath.Join(dir, "nested"), 0, "spec-coverage:AC-83")
		if *doc.Execution.Count != 0 || doc.Target == nil || doc.Target.Source.File != "s.spec.yaml" || doc.Target.Source.Line == 0 || len(doc.Target.References) != 1 || !strings.Contains(out, "recorded") {
			t.Fatal(doc, out)
		}
		_, out = selectedSyncProbe(t, dir, 1, "spec-coverage")
		if !strings.Contains(out, "concreteness fixture.") {
			t.Fatal(out)
		}
		p := filepath.Join(dir, "s.spec.yaml")
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		writeRawFile(t, dir, "s.spec.yaml", string(raw)+"  depends_on: [{spec_id: absent, relationship: requires}]\n")
		for _, flags := range [][]string{{"spec-coverage:AC-83"}, {"spec-coverage:AC-83", "--run"}} {
			doc, out = selectedSyncProbe(t, dir, 1, flags...)
			if doc.Phases[1].Status != "failed" || doc.Phases[2].Status != "not_run" || doc.Phases[3].Status != "not_run" || *doc.Execution.Count != 0 || !strings.Contains(out, "absent") {
				t.Fatal(doc, out)
			}
		}
		doc, _ = selectedSyncProbe(t, dir, 1, "absent")
		if doc.Target != nil {
			t.Fatal(doc)
		}
	})
}

// @ac AC-32
func TestSelectedSyncRuns(t *testing.T) {
	t.Run("spec-sync/AC-32/exact Go subtest or whole spec", func(t *testing.T) {
		dir := selectedSyncWorkspace(t)
		for _, scope := range []string{"spec-coverage:AC-83", "spec-coverage"} {
			doc, out := selectedSyncProbe(t, filepath.Join(dir, "nested"), 0, scope, "--run")
			if doc.Scope != scope || len(doc.Execution.Tests) != *doc.Execution.Count {
				t.Fatal(doc)
			}
			names := map[string]bool{}
			for _, event := range doc.Execution.Tests {
				if event.Outcome != "passed" || !strings.Contains(out, event.Name) {
					t.Fatal(doc, out)
				}
				if event.Target {
					names[event.Name] = true
				}
			}
			if !names["TestShipping/spec-coverage/AC-83/regulated_[label]"] || names["TestShipping/spec-coverage/AC-84/other"] != (scope == "spec-coverage") || *doc.Execution.Count <= len(names) {
				t.Fatal(doc)
			}
		}
	})
}

// @ac AC-33
func TestSelectedSyncFreshFailures(t *testing.T) {
	t.Run("spec-sync/AC-33/old pass cannot hide unmatched failed or interrupted execution", func(t *testing.T) {
		dir := selectedSyncWorkspace(t)
		file := filepath.Join(dir, ".specter-results.json")
		before, _ := os.ReadFile(file)
		for _, state := range []string{"fail", "nomatch", "stop", "skip", "unsupported", "nolink"} {
			t.Setenv("SCOPED_SYNC_FIXTURE", state)
			if state == "unsupported" {
				writeRawFile(t, dir, "shipping_test.go", "package parcel\n")
				writeRawFile(t, dir, "shipping.test.ts", "// @spec spec-coverage\n// @ac AC-83\n")
			}
			if state == "nolink" {
				writeRawFile(t, dir, "shipping.test.ts", "")
			}
			doc, out := selectedSyncProbe(t, dir, 1, "spec-coverage:AC-83", "--run")
			if doc.Phases[3].Status != "failed" || len(doc.Phases[3].Message) == 0 || !strings.Contains(out, doc.Phases[3].Message) {
				t.Fatal(state, doc, out)
			}
			after, _ := os.ReadFile(file)
			if string(after) != string(before) {
				t.Fatal("changed results", state)
			}
		}
	})
}

// @ac AC-34
func TestSelectedSyncArguments(t *testing.T) {
	t.Run("spec-sync/AC-34/invalid selection and workspace control", func(t *testing.T) {
		dir := selectedSyncWorkspace(t)
		for _, args := range [][]string{{"--run"}, {"spec-coverage:AC-83", "--only", "parse"}, {"spec-coverage:AC-8"}} {
			doc, _ := selectedSyncProbe(t, dir, 1, args...)
			if *doc.Execution.Count != 0 || doc.Target != nil {
				t.Fatal(doc)
			}
		}
		out, _, code := runCLISplit(t, dir, "sync", "--only", "parse", "--json")
		if code != 0 || strings.Contains(out, `"test_execution"`) {
			t.Fatal(out, code)
		}
	})
}

// @ac AC-32
func TestSelectedSyncTestedRevision(t *testing.T) {
	t.Run("spec-sync/AC-32/only a clean checkout supplies a tested revision", func(t *testing.T) {
		dir := selectedSyncWorkspace(t)
		t.Setenv("GOWORK", "off")
		t.Setenv("GOFLAGS", "")
		t.Setenv("GOENV", "off")
		env := hermeticGitEnv(t)
		mustGit(t, dir, env, "init", "-q")
		writeRawFile(t, dir, ".gitignore", "extra_test.go\n")
		mustGit(t, dir, env, "add", "-f", ".")
		mustGit(t, dir, env, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "fixture")
		head := strings.TrimSpace(mustGit(t, dir, env, "rev-parse", "HEAD"))
		doc, _ := selectedSyncProbe(t, dir, 0, "spec-coverage:AC-83", "--run")
		if doc.Execution.Revision != head {
			t.Fatalf("clean tested revision %q, want %q", doc.Execution.Revision, head)
		}
		writeRawFile(t, dir, "extra_test.go", "package parcel\nconst TestInput = 42\n")
		doc, _ = selectedSyncProbe(t, dir, 0, "spec-coverage:AC-83", "--run")
		if doc.Execution.Revision != "" {
			t.Fatalf("ignored Go test input absent from commit %s", doc.Execution.Revision)
		}
	})
}
