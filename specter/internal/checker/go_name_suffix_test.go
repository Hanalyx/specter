// @spec spec-check
package checker_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/Hanalyx/specter/internal/checker"
	"github.com/Hanalyx/specter/internal/ingest"
)

// Each independently compiled Test function has its own runner-record ownership.
// Batching the functions changes neither the requested literal nor the callback.
func suffixRunner(t *testing.T, functions []string) (map[string][]byte, map[string]bool) {
	t.Helper()
	source := "package fixture\nimport \"testing\"\n" + strings.Join(functions, "\n")
	path := filepath.Join(t.TempDir(), "suffix_test.go")
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "test", "-json", "-count=1", path)
	cmd.Env = append(os.Environ(), "GOWORK=off")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	data, err := cmd.Output()
	if err != nil {
		t.Fatalf("real Go fixture: %v\nstdout:\n%s\nstderr:\n%s", err, data, stderr.String())
	}
	events, passed := map[string][]byte{}, map[string]bool{}
	for _, line := range bytes.Split(data, []byte("\n")) {
		var e struct{ Action, Test string }
		if json.Unmarshal(line, &e) != nil || e.Test == "" {
			continue
		}
		events[e.Test] = append(events[e.Test], append(append([]byte{}, line...), '\n')...)
		if e.Action == "pass" {
			passed[e.Test] = true
		}
	}
	events[""] = data
	return events, passed
}
func suffixCallback(target, body string) string {
	parts := strings.Split(target, "/")
	return "func(t *testing.T){\n// @spec " + parts[0] + "\n// @ac " + parts[1] + "\n" + body + "\n}"
}
func suffixFunction(top, name, target, body string) string {
	return "func " + top + "(t *testing.T){t.Run(" + strconv.Quote(name) + "," + suffixCallback(target, body) + ")}\n"
}
func suffixCheck(t *testing.T, source string, unreachable, unknown int) {
	t.Helper()
	ds := checker.CheckUnreachableAnnotations(map[string]string{"suffix_test.go": "package fixture\nimport \"testing\"\n" + source}, "threshold")
	gotUnreachable, gotUnknown := 0, 0
	for _, d := range ds {
		switch d.Kind {
		case "unreachable_annotation":
			gotUnreachable++
		case "unreachable_annotation_unknown":
			gotUnknown++
		default:
			t.Errorf("unexpected diagnostic %+v", d)
		}
		if d.Severity != "warning" {
			t.Errorf("threshold severity: %+v", d)
		}
	}
	if gotUnreachable != unreachable || gotUnknown != unknown {
		t.Errorf("reachability counts got (%d,%d), want (%d,%d): %+v", gotUnreachable, gotUnknown, unreachable, unknown, ds)
	}
}
func suffixSelected(t *testing.T, events []byte, expected string) {
	t.Helper()
	results, err := ingest.ParseGoTest(events)
	if err != nil {
		t.Fatal(err)
	}
	pairs := []string{}
	for _, r := range results {
		pairs = append(pairs, r.SpecID+"/"+r.ACID)
	}
	want := []string{}
	if expected != "" {
		want = append(want, expected)
	}
	if !reflect.DeepEqual(pairs, want) {
		t.Errorf("real ingest pairs %v, independently recorded expectation %v", pairs, want)
	}
}

// @ac AC-59
func TestGoNameSuffixStaticLiteralOwnership(t *testing.T) {
	t.Run("spec-check/AC-59/thirteen independent literals", func(t *testing.T) {
		names := []string{"user-create/AC-03", "user-create/AC-03#01", "user-create#01/AC-03", "user-create/AC-03#01#01", "user-create/AC-03/row#01", "user-create/AC-03#100", "user-create/AC-03#001", "user-create/AC-03#00", "user-create/AC-03#1", "user-create/AC-3#01", "user-create/AC-03x#01", "User-create/AC-03#01", "user-create/AC-03#01x"}
		functions := []string{}
		for i, name := range names {
			functions = append(functions, suffixFunction(fmt.Sprintf("TestLiteral%02d", i), name, "user-create/AC-03", ""))
		}
		events, passed := suffixRunner(t, functions)
		for i, name := range names {
			t.Run(fmt.Sprintf("literal-%02d", i), func(t *testing.T) {
				full := fmt.Sprintf("TestLiteral%02d/", i) + name
				if !passed[full] {
					t.Fatalf("requested literal did not reach runner unchanged: %q", full)
				}
				want, count := "", 1
				if i < 6 {
					want, count = "user-create/AC-03", 0
				}
				suffixSelected(t, events[full], want)
				suffixCheck(t, functions[i], count, 0)
			})
		}
	})
}

// @ac AC-61
func TestGoNameSuffixCorpusIndependentTargets(t *testing.T) {
	t.Run("spec-check/AC-61/31 literals times five independent targets", func(t *testing.T) {
		var corpus struct{ Cases []s5ParityCase }
		s5ParityLoad(t, "contract.json", &corpus)
		cases := []s5ParityCase{}
		seen := map[string]bool{}
		for _, c := range corpus.Cases {
			if strings.HasPrefix(c.ID, "go-name-ac13-") || strings.HasPrefix(c.ID, "go-name-ac14-") {
				if c.Context != "go-name" || seen[c.ID] {
					t.Fatalf("unexpected corpus case %+v", c)
				}
				seen[c.ID] = true
				cases = append(cases, c)
			}
		}
		expectedIDs := []string{}
		for i := 1; i <= 8; i++ {
			expectedIDs = append(expectedIDs, fmt.Sprintf("go-name-ac13-%02d", i))
		}
		for i := 1; i <= 19; i++ {
			expectedIDs = append(expectedIDs, fmt.Sprintf("go-name-ac14-rejected-%02d", i))
		}
		for i := 1; i <= 4; i++ {
			expectedIDs = append(expectedIDs, fmt.Sprintf("go-name-ac14-control-%02d", i))
		}
		if len(cases) != 31 {
			t.Fatalf("go-name inventory %d, want 31", len(cases))
		}
		for _, id := range expectedIDs {
			if !seen[id] {
				t.Fatalf("missing corpus input %s", id)
			}
		}
		targets := []string{"a/AC-01", "a/AC-03", "b/AC-02", "user-create/AC-03", "absent/AC-99"}
		functions := []string{}
		for i, c := range cases {
			functions = append(functions, suffixFunction(fmt.Sprintf("TestCorpus%02d", i), c.Text, targets[0], ""))
		}
		events, passed := suffixRunner(t, functions)
		checks := 0
		for i, c := range cases {
			t.Run(c.ID, func(t *testing.T) {
				requested := c.Text
				// Only the explicit space-bearing AC-14 negative input is rewritten.
				if c.ID == "go-name-ac14-rejected-17" {
					if c.Text != "a/AC-03#01 more" {
						t.Fatal("space control changed")
					}
					requested = "a/AC-03#01_more"
				}
				full := fmt.Sprintf("TestCorpus%02d/", i) + requested
				if !passed[full] {
					t.Fatalf("literal transport differs: requested %q, expected emitted %q", c.Text, full)
				}
				want := ""
				if len(c.Expected.Pairs) > 0 {
					if len(c.Expected.Pairs[0]) != 2 {
						t.Fatal("invalid pair")
					}
					want = strings.Join(c.Expected.Pairs[0], "/")
				}
				suffixSelected(t, events[full], want)
				for _, target := range targets {
					t.Run(target, func(t *testing.T) {
						count := 1
						if target == want {
							count = 0
						}
						suffixCheck(t, suffixFunction("TestQuery", c.Text, target, ""), count, 0)
						checks++
					})
				}
			})
		}
		if checks != 155 {
			t.Fatalf("target checks %d", checks)
		}
	})
}

// @ac AC-60
func TestGoNameSuffixPriorityAndRecordIsolation(t *testing.T) {
	t.Run("spec-check/AC-60/priority isolation duplicate and dynamic controls", func(t *testing.T) {
		target := "user-create/AC-03"
		nested := "func TestNested(t *testing.T){\n"
		for i := 0; i < 2; i++ {
			nested += "t.Run(\"user-create\",func(t *testing.T){t.Run(\"AC-03\"," + suffixCallback(target, "") + ")})\n"
		}
		nested += "}\n"
		split := "func TestSplit(t *testing.T){t.Run(\"plain\"," + suffixCallback(target, `t.Log("// @spec user-create")`) + ");t.Run(\"plain\"," + suffixCallback(target, `t.Log("// @ac AC-03")`) + ")}\n"
		rows := []struct {
			top, source          string
			names, wants         []string
			unreachable, unknown int
		}{
			{"TestPriority", suffixFunction("TestPriority", "user-create/AC-03#01", target, `t.Log("// @spec other\n// @ac AC-09")`), []string{"user-create/AC-03#01"}, []string{target}, 0, 0},
			{"TestDisplaced", suffixFunction("TestDisplaced", "other/AC-09#01/user-create/AC-03#01", target, `t.Log("// @spec user-create\n// @ac AC-03")`), []string{"other/AC-09#01/user-create/AC-03#01"}, []string{"other/AC-09"}, 1, 0},
			{"TestNested", nested, []string{"user-create/AC-03", "user-create#01/AC-03"}, []string{target, target}, 0, 0},
			{"TestSplit", split, []string{"plain", "plain#01"}, []string{"", ""}, 2, 0},
			{"TestDynamic", "func TestDynamic(t *testing.T){name:=\"user-create/AC-03#01\";t.Run(name," + suffixCallback(target, "") + ")}\n", []string{"user-create/AC-03#01"}, []string{target}, 0, 1},
		}
		functions := []string{}
		for _, r := range rows {
			functions = append(functions, r.source)
		}
		events, passed := suffixRunner(t, functions)
		// Parse the complete stream as well: isolating inputs per child would
		// conceal an ingest bug joining source markers from sibling records.
		allSelected, err := ingest.ParseGoTest(events[""])
		if err != nil {
			t.Fatal(err)
		}
		byName := map[string][]string{}
		for _, result := range allSelected {
			byName[result.Name] = append(byName[result.Name], result.SpecID+"/"+result.ACID)
		}
		for _, r := range rows {
			t.Run(r.top, func(t *testing.T) {
				for i, name := range r.names {
					full := r.top + "/" + name
					if !passed[full] {
						t.Fatalf("requested/duplicate name absent %q", full)
					}
					suffixSelected(t, events[full], r.wants[i])
					want := []string(nil)
					if r.wants[i] != "" {
						want = []string{r.wants[i]}
					}
					if !reflect.DeepEqual(byName[full], want) {
						t.Errorf("complete stream record %q pairs %v, want %v", full, byName[full], want)
					}
				}
				suffixCheck(t, r.source, r.unreachable, r.unknown)
			})
		}
	})
}
