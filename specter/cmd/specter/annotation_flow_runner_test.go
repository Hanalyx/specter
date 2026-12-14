// @spec spec-check
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// @ac AC-72 AC-73 AC-74
func flowRunGo(t *testing.T, goBinary, dir string, vetOff bool, wantExit int, setupFailure bool) []byte {
	t.Helper()
	args := []string{"test", "-buildvcs=false", "-json", "-count=1"}
	if vetOff {
		args = append(args, "-vet=off")
	}
	args = append(args, "./...")

	cmd := exec.Command(goBinary, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOTOOLCHAIN=local", "GOPROXY=off", "GOSUMDB=off")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	raw, err := cmd.Output()
	if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != wantExit {
		t.Fatalf("runner exit want %d: %v; stderr=%s stdout=%s", wantExit, err, stderr.String(), raw)
	}
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("go test exit=%d stderr=%s stdout=%s", cmd.ProcessState.ExitCode(), stderr.String(), raw)
		}
	})
	if setupFailure && !bytes.Contains(raw, []byte("[setup failed]")) {
		t.Errorf("expected declaration setup failure: %s stderr=%s", raw, stderr.String())
	}
	return raw
}

// @ac AC-72 AC-73 AC-74
func TestAnnotationFlowLiveGo(t *testing.T) {
	root, cases := flowCLICases(t)
	// go test places its installed toolchain bin directory first on PATH.
	goBinary, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		if c.Format != "go" {
			continue
		}
		t.Run(fmt.Sprintf("spec-check/AC-%d/%s", c.AC, c.Name), func(t *testing.T) {
			dir := t.TempDir()
			source, err := os.ReadFile(filepath.Join(root, c.Source))
			if err != nil {
				t.Fatal(err)
			}
			flowWrite(t, dir, c.File, string(source))
			module, err := os.ReadFile(filepath.Join(root, filepath.Dir(c.Source), "go.mod"))
			if err != nil {
				t.Fatal(err)
			}
			flowWrite(t, dir, "go.mod", string(module))
			raw := flowRunGo(t, goBinary, dir, c.VetOff, c.RunnerExit, c.RunnerExit == 1)
			names := []string{}
			for _, line := range bytes.Split(bytes.TrimSpace(raw), []byte("\n")) {
				if len(line) == 0 {
					continue
				}
				var event struct{ Action, Test string }
				if err = json.Unmarshal(line, &event); err != nil {
					t.Fatalf("runner event: %v: %s", err, line)
				}
				if event.Test != "" && (event.Action == "pass" || event.Action == "fail" || event.Action == "skip") {
					if event.Action != "pass" {
						t.Errorf("test %q action=%s want pass", event.Test, event.Action)
					}
					names = append(names, event.Test)
				}
			}
			sort.Strings(names)
			wantNames := append([]string{}, c.ExpectedNames...)
			sort.Strings(wantNames)
			if !reflect.DeepEqual(names, wantNames) {
				t.Errorf("runner names=%v want %v", names, wantNames)
			}
			flowWrite(t, dir, "runner.jsonl", string(raw))
			stdout, stderr, code := runCLISplit(t, dir, "ingest", "--go-test", filepath.Join(dir, "runner.jsonl"), "--output", filepath.Join(dir, "results.json"))
			if code != 0 {
				t.Fatalf("ingest exit=%d: %s %s", code, stdout, stderr)
			}
			matches := regexp.MustCompile(`^Scanned ([0-9]+) test cases; extracted ([0-9]+) \(spec_id, ac_id\) pairs; dropped ([0-9]+) with no runner-visible annotation\.`).FindStringSubmatch(stderr)
			if len(matches) != 4 {
				t.Errorf("missing ingest counts: %q", stderr)
			} else {
				values := []int{}
				for _, v := range matches[1:] {
					n, e := strconv.Atoi(v)
					if e != nil {
						t.Fatal(e)
					}
					values = append(values, n)
				}
				if !reflect.DeepEqual(values, []int{c.Scanned, len(c.Pairs), c.Dropped}) {
					t.Errorf("ingest scanned/extracted/dropped=%v want %d/%d/%d", values, c.Scanned, len(c.Pairs), c.Dropped)
				}
			}
			data, err := os.ReadFile(filepath.Join(dir, "results.json"))
			if err != nil {
				t.Fatal(err)
			}
			var doc struct {
				Results []struct {
					SpecID string `json:"spec_id"`
					ACID   string `json:"ac_id"`
					Status string `json:"status"`
					Passed *bool  `json:"passed"`
				} `json:"results"`
			}
			if err = json.Unmarshal(data, &doc); err != nil {
				t.Fatal(err)
			}
			pairs := [][]string{}
			for _, r := range doc.Results {
				pairs = append(pairs, []string{r.SpecID, r.ACID})
				if r.Status != "passed" || r.Passed == nil || !*r.Passed {
					t.Errorf("result loses passing status: %+v", r)
				}
			}
			if !reflect.DeepEqual(pairs, c.Pairs) {
				t.Errorf("public ingest pairs=%v want %v", pairs, c.Pairs)
			}
			if c.DefaultVetExit != nil {
				vetRaw := flowRunGo(t, goBinary, dir, false, *c.DefaultVetExit, false)
				if strings.Contains(string(vetRaw), `"Test":`) {
					t.Errorf("default vet produced a test record: %s", vetRaw)
				}
			}
		})
	}
}
