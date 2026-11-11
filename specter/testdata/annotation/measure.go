// S0 measurement driver; run through measure.py from the repository root.
package main

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"github.com/Hanalyx/specter/internal/checker"
	"github.com/Hanalyx/specter/internal/coverage"
	"github.com/Hanalyx/specter/internal/ingest"
	"github.com/Hanalyx/specter/internal/manifest"
	"github.com/Hanalyx/specter/internal/schema"
	"go/parser"
	"go/token"
	"os"
	"sort"
	"strings"
)

type Case struct{ ID, Source, Name, Classname, Body, Go, TS, Py, Title string }

func main() {
	var input struct {
		Cases []Case
		Files []string
	}
	if err := json.NewDecoder(os.Stdin).Decode(&input); err != nil {
		panic(err)
	}
	files := map[string]string{}
	for _, p := range input.Files {
		b, e := os.ReadFile(p)
		if e != nil {
			panic(e)
		}
		if len(b) <= checker.MaxTestFileBytes {
			files[p] = string(b)
		}
	}
	out := map[string]any{"dogfood": checker.CheckUnreachableAnnotations(files, "threshold"), "files": input.Files}
	cases := []any{}
	for _, c := range input.Cases {
		cov := coverage.ExtractAnnotations(c.Source, "case.test.ts")
		sort.Slice(cov, func(i, j int) bool { return cov[i].SpecID < cov[j].SpecID })
		for i := range cov {
			sort.Strings(cov[i].ACIDs)
		}
		esc := func(s string) string { var b bytes.Buffer; _ = xml.EscapeText(&b, []byte(s)); return b.String() }
		data := `<testsuite><testcase name="` + esc(c.Name) + `" classname="` + esc(c.Classname) + `"><system-out>` + esc(c.Body) + `</system-out></testcase></testsuite>`
		ing, err := ingest.ParseJUnit([]byte(data))
		if err != nil {
			panic(err)
		}
		reach := map[string]any{}
		controls := map[string]any{}
		syntax := map[string]any{}
		title := c.Title
		if title == "" {
			title = "plain"
		}
		for _, lang := range []string{"go", "ts", "py"} {
			var src string
			switch lang {
			case "go":
				src = "package baseline\nimport \"testing\"\n" + c.Source + "\nfunc TestBaseline(t *testing.T) {\n" + c.Go + "\n}\n"
			case "ts":
				src = c.Source + "\nit(\"" + title + "\", () => {\n" + c.TS + "\n});\n"
			case "py":
				src = c.Source + "\ndef test_plain():\n" + c.Py + "\n"
			}
			if lang == "go" {
				_, err := parser.ParseFile(token.NewFileSet(), "case.test.go", src, 0)
				if err != nil {
					syntax[lang] = err.Error()
				} else {
					syntax[lang] = "valid syntax"
				}
			}
			ctrl := src
			switch lang {
			case "go":
				if c.Go != "" {
					ctrl = strings.Replace(src, c.Go, "", 1)
				}
			case "ts":
				if c.TS != "" {
					ctrl = strings.Replace(src, c.TS, "", 1)
				}
				ctrl = strings.Replace(ctrl, "it(\""+title+"\"", "it(\"plain\"", 1)
			case "py":
				if c.Py != "" {
					ctrl = strings.Replace(src, c.Py, "    pass", 1)
				}
			}
			controls[lang] = checker.CheckUnreachableAnnotations(map[string]string{"case.test." + lang: ctrl}, "threshold")
			reach[lang] = checker.CheckUnreachableAnnotations(map[string]string{"case.test." + lang: src}, "threshold")
		}
		known := []schema.SpecAST{}
		for _, m := range cov {
			known = append(known, schema.SpecAST{ID: m.SpecID})
		}
		cases = append(cases, map[string]any{"checker_known_spec_empty_acs": checker.CheckTestAnnotations(map[string]string{"case.test.ts": c.Source}, known), "id": c.ID, "coverage": cov, "checker_xref": checker.CheckTestAnnotations(map[string]string{"case.test.ts": c.Source}, nil), "reachability": reach, "wrapper_syntax": syntax, "reachability_without_runtime_control": controls, "ingest": ing, "prepush": manifest.HasAnnotationDelta("+" + strings.ReplaceAll(c.Source, "\n", "\n+"))})
	}
	out["cases"] = cases
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(out); err != nil {
		panic(err)
	}
}
