// @spec spec-manifest
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/Hanalyx/specter/internal/manifest"
)

// @ac AC-80
func TestGoInstructionExamples(t *testing.T) {
	t.Run("spec-manifest/AC-80/rendered examples survive real Go output and ingest", func(t *testing.T) {
		// Match the string literal, not a hand-maintained copy of its name.
		namesFrom := func(body string) []string {
			t.Helper()
			matches := regexp.MustCompile(`t\.Run\s*\(\s*("(?:[^"\\]|\\.)*")`).FindAllStringSubmatch(body, -1)
			var names []string
			for _, match := range matches {
				name, err := strconv.Unquote(match[1])
				if err != nil {
					t.Fatal(err)
				}
				names = append(names, name)
			}
			return names
		}
		pairPattern := regexp.MustCompile(`^([a-z][a-z0-9-]*)/(AC-[0-9]+)`)
		checkNames := func(t *testing.T, names []string, wantPairs []string) {
			t.Helper()
			seen := make(map[string]int)
			for i, name := range names {
				pair := pairPattern.FindStringSubmatch(name)
				if len(pair) != 3 {
					t.Errorf("example %q has no valid spec/AC prefix", name)
					continue
				}
				seen[pair[1]+"/"+pair[2]]++
				if !strings.HasPrefix(name, pair[0]+"/") || len(name) == len(pair[0])+1 {
					t.Errorf("example %q needs a slash between AC ID and descriptive suffix", name)
				}
				// A separator assertion must not hide the real ingestion failure.
				t.Run(fmt.Sprintf("example-%d", i), func(t *testing.T) {
					instructionExampleRoundTrip(t, name, pair[1], pair[2], false)
				})
			}
			for _, pair := range wantPairs {
				if seen[pair] == 0 {
					t.Errorf("missing example pair %s; extracted %q", pair, names)
				}
			}
		}
		for _, tool := range []string{"claude", "codex", "cursor", "copilot", "gemini"} {
			t.Run(tool, func(t *testing.T) {
				body, err := manifest.RenderAIInstructions(tool, false)
				if err != nil {
					t.Fatal(err)
				}
				names := namesFrom(body)
				if len(names) == 0 {
					t.Error("inline body must contain at least one Go t.Run example")
				}
				pair := "spec-coverage/AC-19"
				if tool == "copilot" {
					pair = "spec-x/AC-01"
				}
				checkNames(t, names, []string{pair})
			})
		}
		t.Run("getting-started", func(t *testing.T) {
			body, err := os.ReadFile(filepath.Join("..", "..", "docs", "GETTING_STARTED.md"))
			if err != nil {
				t.Fatal(err)
			}
			names := namesFrom(string(body))
			if len(names) != 3 {
				t.Errorf("want schematic prompt and both concrete examples (3), got %d: %q", len(names), names)
			}
			for i, name := range names {
				if strings.HasPrefix(name, "spec-id/AC-NN") {
					// Materialize only these two IDs; retain separator and suffix.
					name = strings.Replace(name, "spec-id", "example-spec", 1)
					name = strings.Replace(name, "AC-NN", "AC-01", 1)
					names[i] = name
				}
			}
			checkNames(t, names, []string{"example-spec/AC-01", "user-create/AC-01", "user-create/AC-02"})
		})
		t.Run("space controls", func(t *testing.T) {
			for i, name := range []string{"spec-coverage/AC-19 failed result demotes all tiers", "spec-x/AC-01 ..."} {
				t.Run(fmt.Sprintf("control-%d", i), func(t *testing.T) {
					instructionExampleRoundTrip(t, name, "", "", true)
				})
			}
		})
		t.Run("claude import exemption", func(t *testing.T) {
			body, err := manifest.RenderAIInstructions("claude", true)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(body, "@AGENTS.md") || len(namesFrom(body)) != 0 {
				t.Errorf("want @AGENTS.md import with no Go example, got %s", body)
			}
		})
	})
}

// instructionExampleRoundTrip uses independent modules and complete runner
// streams for each outcome. No runtime annotations can rescue an invalid name.
func instructionExampleRoundTrip(t *testing.T, name, specID, acID string, empty bool) {
	t.Helper()
	for _, failing := range []bool{false, true} {
		t.Run(fmt.Sprintf("failure=%t", failing), func(t *testing.T) {
			dir := t.TempDir()
			body := ""
			wantExit, wantStatus := 0, "passed"
			if failing {
				body = `t.Fatal("control")`
				wantExit, wantStatus = 1, "failed"
			}
			files := map[string]string{
				"go.mod":          "module example.test/instruction\n\ngo 1.27.3\n",
				"example_test.go": fmt.Sprintf("package fixture\nimport \"testing\"\nfunc TestExample(t *testing.T) { t.Run(%q, func(t *testing.T) { %s }) }\n", name, body),
			}
			for path, content := range files {
				if err := os.WriteFile(filepath.Join(dir, path), []byte(content), 0600); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.Command("go", "test", "-count=1", "-json", "./...")
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "GOWORK=off")
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			stream, err := cmd.Output()
			if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != wantExit {
				t.Fatalf("go test want exit %d; err=%v stderr=%s stream=%s", wantExit, err, stderr.String(), stream)
			}
			// Also prove that the selected child actually ran to completion.
			wantAction := "pass"
			if failing {
				wantAction = "fail"
			}
			wantRuntimeName := "TestExample/" + strings.ReplaceAll(name, " ", "_")
			terminalCount := 0
			for _, line := range bytes.Split(bytes.TrimSpace(stream), []byte("\n")) {
				var event struct{ Action, Test string }
				if err := json.Unmarshal(line, &event); err != nil {
					t.Fatalf("invalid runner JSON: %v", err)
				}
				if event.Test == wantRuntimeName && event.Action == wantAction {
					terminalCount++
				}
			}
			if terminalCount != 1 {
				t.Errorf("want exactly one %s event for %q; got %d", wantAction, wantRuntimeName, terminalCount)
			}
			streamPath, resultsPath := filepath.Join(dir, "go-test.json"), filepath.Join(dir, "results.json")
			if err := os.WriteFile(streamPath, stream, 0600); err != nil {
				t.Fatal(err)
			}
			out, code := runCLI(t, dir, "ingest", "--go-test", streamPath, "--output", resultsPath)
			if code != 0 {
				t.Fatalf("ingest want exit 0, got %d: %s", code, out)
			}
			data, err := os.ReadFile(resultsPath)
			if err != nil {
				t.Fatal(err)
			}
			var parsed struct {
				Results []struct {
					SpecID string `json:"spec_id"`
					ACID   string `json:"ac_id"`
					Status string `json:"status"`
					Passed *bool  `json:"passed"`
				} `json:"results"`
			}
			if err := json.Unmarshal(data, &parsed); err != nil {
				t.Fatal(err)
			}
			wantCount := 1
			if empty {
				wantCount = 0
			}
			if len(parsed.Results) != wantCount {
				t.Fatalf("ingest %q (%s): want %d result entries for %s/%s, got %d: %s", name, wantStatus, wantCount, specID, acID, len(parsed.Results), data)
			}
			if !empty {
				got := parsed.Results[0]
				if got.SpecID != specID || got.ACID != acID || got.Status != wantStatus || got.Passed == nil || *got.Passed != !failing {
					t.Errorf("want %s/%s status=%s passed=%t; got %s", specID, acID, wantStatus, !failing, data)
				}
			}
		})
	}
}
