// @spec spec-check
package checker_test

import (
	"fmt"
	"github.com/Hanalyx/specter/internal/checker"
	"strings"
	"testing"
)

// @ac AC-50
// @ac AC-51
// @ac AC-52
func TestAnnotationReachabilitySelectedRecords(t *testing.T) {
	type row struct {
		name, body, title, want string
		ac                      string
	}
	rows := []row{
		{"only-ac", "// @ac AC-01", "", "unreachable_annotation", "AC-01"},
		{"only-spec", "// @spec ma-spec", "", "unreachable_annotation", "AC-01"},
		{"bare", "ma-spec/AC-01", "", "unreachable_annotation", "AC-01"},
		{"both", "// @spec ma-spec\n// @ac AC-01", "", "", "AC-01"},
		{"reverse", "* @ac AC-01\n# @spec ma-spec", "", "", "AC-01"},
		{"invalid-spec", "// @spec MA\n// @ac AC-01", "", "unreachable_annotation", "AC-01"},
		{"invalid-ac", "// @spec ma-spec\n// @ac AC-1", "", "unreachable_annotation", "AC-01"},
		{"first-spec", "// @spec other-spec\n// @spec ma-spec\n// @ac AC-01", "", "unreachable_annotation", "AC-01"},
		{"first-ac", "// @spec ma-spec\n// @ac AC-02\n// @ac AC-01", "", "unreachable_annotation", "AC-01"},
		{"skip-invalid", "// @spec MA\n// @spec ma-spec\n// @ac AC-1\n// @ac AC-01", "", "", "AC-01"},
		{"multi", "// @spec ma-spec\n// @ac AC-02,AC-01;AC-01 AC-1 prose", "", "", "AC-01"},
	}
	titleRows := []row{
		{"title-ma-spec/AC-01", "", "ma-spec/AC-01", "", "AC-01"},
		{"title-ma-spec:AC-01", "", "ma-spec:AC-01", "", "AC-01"},
		{"title-ma-spec/AC-010", "", "ma-spec/AC-010", "unreachable_annotation", "AC-01"},
		{"title-ma-spec/AC-01x", "", "ma-spec/AC-01x", "unreachable_annotation", "AC-01"},
		{"title-ma-spec/AC-02/ma-spec/AC-01", "// @spec ma-spec\n// @ac AC-01", "ma-spec/AC-02/ma-spec/AC-01", "unreachable_annotation", "AC-01"},
	}
	groups := []struct {
		languages []string
		cases     []row
	}{
		{[]string{"go", "ts", "py"}, rows},
		{[]string{"go", "ts"}, titleRows},
	}
	for _, group := range groups {
		for _, lang := range group.languages {
			for _, r := range group.cases {
				ac := "AC-51"
				switch r.name {
				case "only-ac", "only-spec", "bare", "both", "reverse", "invalid-spec", "invalid-ac":
					ac = "AC-50"
				}
				t.Run("spec-check/"+ac+"/"+lang+"/"+r.name, func(t *testing.T) {
					want := r.want
					if lang == "ts" && r.name == "title-ma-spec/AC-01x" {
						want = "unreachable_annotation_unknown"
					}
					if lang != "go" && r.title == "" {
						want = "unreachable_annotation_unknown"
					}
					s5ReachAssert(t, lang, r.title, fmt.Sprintf("%q", r.body), r.ac, want)
				})
			}
		}
	}
}
func s5ReachAssert(t *testing.T, lang, title, literal, ac, want string) {
	t.Helper()
	body := ""
	file := ""
	source := ""
	switch lang {
	case "go":
		file = "fixture_test.go"
		body = "fmt.Println(" + literal + ")"
		if title != "" {
			body = fmt.Sprintf("t.Run(%q,func(t *testing.T){%s})", title, body)
		}
		source = "package fixture\n// @spec ma-spec\n// @ac " + ac + "\nfunc TestFixture(t *testing.T){" + body + "}\n"
	case "ts":
		file = "fixture.test.ts"
		source = fmt.Sprintf("// @spec ma-spec\n// @ac %s\nit(%q, () => {\nconsole.log(%s);\n});\n", ac, title, literal)
	case "py":
		if title != "" {
			t.Fatal("Python function records have no literal title route")
		}
		file = "test_fixture.py"
		source = "# @spec ma-spec\n# @ac " + ac + "\ndef test_fixture():\n    print(" + literal + ")\n"
	}
	s5ReachSource(t, file, source, want)
}
func s5ReachSource(t *testing.T, file, source, want string) {
	t.Helper()
	diags := checker.CheckUnreachableAnnotations(map[string]string{file: source}, "zero-tolerance")
	if want == "" {
		if len(diags) != 0 {
			t.Errorf("reachable: %+v", diags)
		}
		return
	}
	if len(diags) != 1 || diags[0].Kind != want {
		t.Errorf("want %s, got %+v source=%q", want, diags, source)
		return
	}
	d := diags[0]
	if !strings.Contains(d.Message, file) || !strings.Contains(d.Message, "AC-01") {
		t.Errorf("missing source/target: %+v", d)
	}
	if want == "unreachable_annotation_unknown" && d.Severity != "warning" {
		t.Errorf("unknown severity: %+v", d)
	}
}

// @ac AC-52
// @ac AC-53
func TestAnnotationReachabilityGoRoutes(t *testing.T) {
	rows := []struct{ name, body, want string }{
		{"plain", "", "unreachable_annotation"},
		{"complete", `fmt.Println("// @spec ma-spec\n// @ac AC-01")`, ""},
		{"raw", "fmt.Print(`// @spec ma-spec\n// @ac AC-01\n`)", ""},
		{"hex", `fmt.Println("// @spec ma-\x73pec\n// @ac AC-\u00301")`, ""},
		{"print-join", `fmt.Print("// @spec ma-");fmt.Println("spec");fmt.Println("// @ac AC-01")`, ""},
		{"println-split", `fmt.Println("// @spec ma-");fmt.Println("spec");fmt.Println("// @ac AC-01")`, "unreachable_annotation"},
		{"discarded", `fmt.Sprintf("// @spec ma-spec\n// @ac AC-01")`, "unreachable_annotation"},
		{"ordinary", `assert(true)`, "unreachable_annotation"},
		{"helper", `helper("ma-spec/AC-01")`, "unreachable_annotation_unknown"},
		{"computed", `fmt.Println(fmt.Sprintf("// @spec ma-spec\n// @ac AC-01"))`, "unreachable_annotation_unknown"},
		{"formatted", `fmt.Printf("// @spec %s\n// @ac AC-01",value)`, "unreachable_annotation_unknown"},
		{"conditional", `if true {fmt.Println("// @spec ma-spec\n// @ac AC-01")}`, "unreachable_annotation_unknown"},
		{"dynamic-condition", `if enabled {fmt.Println("// @spec ma-spec\n// @ac AC-01")}`, "unreachable_annotation_unknown"},
		{"loop", `for i:=0;i<1;i++ {fmt.Println("// @spec ma-spec\n// @ac AC-01")}`, "unreachable_annotation_unknown"},
		{"dynamic-registration", `t.Run(name,func(t *testing.T){})`, "unreachable_annotation_unknown"},
		{"conditional-registration", `if true {t.Run("ma-spec/AC-01",func(t *testing.T){})}`, "unreachable_annotation_unknown"},
		{"name-over-unknown", `t.Run("ma-spec/AC-01",func(t *testing.T){fmt.Println(value)})`, ""},
		{"other-name-over-unknown", `t.Run("ma-spec/AC-02",func(t *testing.T){fmt.Println(value)})`, "unreachable_annotation"},
		{"space-name", `t.Run("ma-spec/AC-01 prose",func(t *testing.T){})`, "unreachable_annotation"},
		{"slash-name", `t.Run("ma-spec/AC-01/prose",func(t *testing.T){})`, ""},
		{"parent-child-split", `fmt.Println("// @spec ma-spec");t.Run("neutral",func(t *testing.T){fmt.Println("// @ac AC-01")})`, "unreachable_annotation"},
		{"siblings-split", `t.Run("a",func(t *testing.T){fmt.Println("// @spec ma-spec")});t.Run("b",func(t *testing.T){fmt.Println("// @ac AC-01")})`, "unreachable_annotation"},
		{"child-complete", `t.Run("neutral",func(t *testing.T){fmt.Println("// @spec ma-spec\n// @ac AC-01")})`, ""},
		{"inherited-name", `t.Run("ma-spec/AC-02",func(t *testing.T){t.Run("ma-spec/AC-01",func(t *testing.T){})})`, "unreachable_annotation"},
	}
	for _, r := range rows {
		t.Run("spec-check/AC-52/"+r.name, func(t *testing.T) {
			s5ReachSource(t, "fixture_test.go", "package fixture\n// @spec ma-spec\n// @ac AC-01\nfunc TestFixture(t *testing.T){"+r.body+"}\n", r.want)
		})
	}
}

// @ac AC-57
func TestAnnotationReachabilityInheritedTitles(t *testing.T) {
	for _, target := range []string{"AC-01", "AC-02", "AC-03"} {
		t.Run("spec-check/AC-57/"+target, func(t *testing.T) {
			want := "unreachable_annotation"
			if target == "AC-02" {
				want = ""
			}
			source := "// @spec ma-spec\ndescribe('ma-spec/AC-02', () => {\ndescribe('ma-spec/AC-03', () => {\n// @ac " + target + "\nit('ma-spec/AC-01', () => {});\n});\n});\n"
			diags := checker.CheckUnreachableAnnotations(map[string]string{"ma-spec-AC-01.test.ts": source}, "zero-tolerance")
			if want == "" && len(diags) != 0 || want != "" && (len(diags) != 1 || diags[0].Kind != want) {
				t.Errorf("target %s: %+v", target, diags)
			}
		})
	}
	for _, modifier := range []string{"skip", "only", "each"} {
		t.Run("spec-check/AC-57/"+modifier, func(t *testing.T) {
			s5ReachSource(t, "fixture.test.ts", "// @spec ma-spec\n// @ac AC-01\nit."+modifier+"('ma-spec/AC-01', () => {});\n", "unreachable_annotation_unknown")
		})
	}
	t.Run("spec-check/AC-57/neutral-describes", func(t *testing.T) {
		s5ReachSource(t, "fixture.test.ts", "// @spec ma-spec\ndescribe('neutral', () => {\n// @ac AC-01\nit('ma-spec/AC-01', () => {});\n});\n", "")
	})
}

// @ac AC-51
// @ac AC-53
// @ac AC-57
func TestAnnotationReachabilityAttribution(t *testing.T) {
	rows := []struct{ name, file, source, want string }{
		{"independent-tests", "fixture_test.go", `package fixture
// @spec ma-spec
// @ac AC-01
func TestFirst(t *testing.T){fmt.Println("// @spec ma-spec")}
func TestSecond(t *testing.T){fmt.Println("// @ac AC-01")}
`, "unreachable_annotation"},
		{"parent-cannot-satisfy-child", "fixture_test.go", `package fixture
// @spec ma-spec
func TestFixture(t *testing.T){
fmt.Println("// @spec ma-spec\n// @ac AC-01")
t.Run("child",func(t *testing.T){
// @ac AC-01
assert(true)
})
}
`, "unreachable_annotation"},
		{"child-local-positive", "fixture_test.go", `package fixture
// @spec ma-spec
func TestFixture(t *testing.T){
t.Run("child",func(t *testing.T){
// @ac AC-01
fmt.Println("// @spec ma-spec\n// @ac AC-01")
})
}
`, ""},
		{"sibling-cannot-satisfy-sibling", "fixture_test.go", `package fixture
// @spec ma-spec
func TestFixture(t *testing.T){
t.Run("first",func(t *testing.T){fmt.Println("// @spec ma-spec\n// @ac AC-01")})
t.Run("second",func(t *testing.T){
// @ac AC-01
assert(true)
})
}
`, "unreachable_annotation"},
		{"bare-block", "fixture_test.go", "package fixture\n/*\n@spec ma-spec\n@ac AC-01\n*/\nfunc TestFixture(t *testing.T){}\n", ""},
		{"star-block", "fixture_test.go", "package fixture\n/*\n* @spec ma-spec\n* @ac AC-01\n*/\nfunc TestFixture(t *testing.T){}\n", "unreachable_annotation"},
		{"filename-no-classname", "ma-spec/AC-01.test.ts", "// @spec ma-spec\n// @ac AC-01\nit('neutral', () => {});\n", "unreachable_annotation"},
		{"filename-body-positive", "ma-spec/AC-01.test.ts", "// @spec ma-spec\n// @ac AC-01\nit('neutral', () => {\nconsole.log('// @spec ma-spec\\n// @ac AC-01');\n});\n", "unreachable_annotation_unknown"},
	}
	for _, r := range rows {
		t.Run("spec-check/AC-53/"+r.name, func(t *testing.T) { s5ReachSource(t, r.file, r.source, r.want) })
	}
	for _, spec := range []string{"MA", ""} {
		t.Run("spec-check/AC-51/cleared-"+spec, func(t *testing.T) {
			s5ReachSource(t, "fixture_test.go", "package fixture\n// @spec ma-spec\n// @spec "+spec+"\n// @ac AC-01\nfunc TestFixture(t *testing.T){t.Run(\"ma-spec/AC-01\",func(t *testing.T){})}\n", "unreachable_annotation_unknown")
		})
	}
	t.Run("spec-check/AC-51/multiple-and-duplicate-targets", func(t *testing.T) {
		source := "package fixture\n// @spec ma-spec\n// @ac AC-01,AC-02,AC-03,AC-03\nfunc TestFixture(t *testing.T){fmt.Println(\"// @spec ma-spec\\n// @ac AC-02,AC-01;AC-01 AC-1 prose\")}\n"
		ds := checker.CheckUnreachableAnnotations(map[string]string{"fixture_test.go": source}, "zero-tolerance")
		if len(ds) != 2 {
			t.Fatalf("want two duplicate AC-03 diagnostics: %+v", ds)
		}
		for _, d := range ds {
			if d.Kind != "unreachable_annotation" || !strings.Contains(d.Message, "fixture_test.go:3") || !strings.Contains(d.Message, "ma-spec/AC-03") {
				t.Errorf("duplicate target: %+v", d)
			}
		}
	})
}

// @ac AC-52
func TestAnnotationReachabilityScriptDynamicRoutes(t *testing.T) {
	for _, lang := range []string{"ts", "py"} {
		rows := []struct{ name, body, want string }{
			{"complete", "console.log('// @spec ma-spec\\n// @ac AC-01');", "unreachable_annotation_unknown"},
			{"ordinary", "expect(true).toBe(true);", "unreachable_annotation"},
			{"helper", "helper('ma-spec/AC-01');", "unreachable_annotation_unknown"},
			{"computed", "console.log(value);", "unreachable_annotation_unknown"},
			{"conditional", "if (true) {console.log('// @spec ma-spec\\n// @ac AC-01');}", "unreachable_annotation_unknown"},
			{"loop", "for (const v of values) {console.log('// @spec ma-spec\\n// @ac AC-01');}", "unreachable_annotation_unknown"},
		}
		if lang == "py" {
			rows = []struct{ name, body, want string }{
				{"complete", "print('// @spec ma-spec\\n// @ac AC-01')", "unreachable_annotation_unknown"},
				{"raw", "print(r'// @spec ma-spec\\n// @ac AC-01')", "unreachable_annotation_unknown"},
				{"ordinary", "assert True", "unreachable_annotation"},
				{"helper", "helper('ma-spec/AC-01')", "unreachable_annotation_unknown"},
				{"computed", "print(value)", "unreachable_annotation_unknown"},
				{"f-string", "print(f'// @spec ma-spec\\n// @ac {value}')", "unreachable_annotation_unknown"},
				{"conditional", "if True:\n        print('// @spec ma-spec\\n// @ac AC-01')", "unreachable_annotation_unknown"},
				{"loop", "for v in values:\n        print('// @spec ma-spec\\n// @ac AC-01')", "unreachable_annotation_unknown"},
			}
		}
		for _, r := range rows {
			t.Run("spec-check/AC-52/"+lang+"/"+r.name, func(t *testing.T) {
				file := "fixture.test.ts"
				source := "// @spec ma-spec\n// @ac AC-01\nit('neutral', () => {\n" + r.body + "\n});\n"
				if lang == "py" {
					file = "test_fixture.py"
					source = "# @spec ma-spec\n# @ac AC-01\ndef test_fixture():\n    " + r.body + "\n"
				}
				s5ReachSource(t, file, source, r.want)
			})
		}
	}
}

// @ac AC-51
// @ac AC-57
func TestAnnotationReachabilityMarkedSourceCoordinates(t *testing.T) {
	for _, lang := range []string{"go", "ts", "py"} {
		for _, marker := range []string{"canonical", "invalid-ac"} {
			t.Run("spec-check/AC-51/"+lang+"/"+marker, func(t *testing.T) {
				file := "fixture_test.go"
				source := "package fixture\n/*\n* @spec ma-spec\n* @ac AC-01,AC-02,AC-03,AC-03\n*/\nfunc TestFixture(t *testing.T){fmt.Println(\"// @spec ma-spec\\n// @ac AC-02,AC-01\")}\n"
				line := 4
				if lang == "ts" {
					file = "fixture.test.ts"
					source = "/*\n* @spec ma-spec\n* @ac AC-01,AC-02,AC-03,AC-03\n*/\nit('neutral', () => {\nconsole.log('// @spec ma-spec\\n// @ac AC-02,AC-01');\n});\n"
					line = 3
				}
				if lang == "py" {
					file = "test_fixture.py"
					source = "# @spec ma-spec\n# @ac AC-01,AC-02,AC-03,AC-03\ndef test_fixture():\n    print('// @spec ma-spec\\n// @ac AC-02,AC-01')\n"
					line = 2
				}
				if marker == "invalid-ac" {
					source = strings.Replace(source, "AC-01,AC-02,AC-03,AC-03", "AC-1,AC-01x prose", 1)
				}
				ds := checker.CheckUnreachableAnnotations(map[string]string{file: source}, "zero-tolerance")
				if marker == "invalid-ac" {
					if len(ds) != 0 {
						t.Errorf("invalid source candidates must not add reachability: %+v", ds)
					}
					return
				}
				if lang != "go" {
					if len(ds) != 4 {
						t.Fatalf("four uncertain source occurrences: %+v", ds)
					}
					for _, d := range ds {
						if d.Kind != "unreachable_annotation_unknown" || d.Severity != "warning" || !strings.Contains(d.Message, fmt.Sprintf("%s:%d", file, line)) {
							t.Errorf("uncertain original source occurrence: %+v", d)
						}
					}
					return
				}
				if len(ds) != 2 {
					t.Fatalf("two duplicate absent targets: %+v", ds)
				}
				for _, d := range ds {
					if d.Kind != "unreachable_annotation" || !strings.Contains(d.Message, fmt.Sprintf("%s:%d", file, line)) || !strings.Contains(d.Message, "ma-spec/AC-03") {
						t.Errorf("original source coordinate/target: %+v", d)
					}
				}
			})
		}
	}
}

// @ac AC-52
// @ac AC-57
func TestAnnotationReachabilityNamePrecedenceAndRegistration(t *testing.T) {
	for _, title := range []string{"ma-spec/AC-01", "ma-spec/AC-02"} {
		t.Run("spec-check/AC-52/ts-known-name-"+title, func(t *testing.T) {
			want := ""
			if title == "ma-spec/AC-02" {
				want = "unreachable_annotation"
			}
			s5ReachSource(t, "fixture.test.ts", "// @spec ma-spec\n// @ac AC-01\nit('"+title+"', () => {\nconsole.log(value);\n});\n", want)
		})
	}
	rows := []struct{ name, source string }{
		{"conditional", "if (true) {\nit('ma-spec/AC-01', () => {});\n}\n"},
		{"dynamic-conditional", "if (enabled) {\nit('ma-spec/AC-01', () => {});\n}\n"},
		{"loop", "for (const value of values) {\nit('ma-spec/AC-01', () => {});\n}\n"},
		{"interpolation", "it(`ma-spec/AC-${value}`, () => {});\n"},
	}
	for _, r := range rows {
		t.Run("spec-check/AC-52/ts-registration-"+r.name, func(t *testing.T) {
			s5ReachSource(t, "fixture.test.ts", "// @spec ma-spec\n// @ac AC-01\n"+r.source, "unreachable_annotation_unknown")
		})
	}
	t.Run("spec-check/AC-52/ts-unconditional-registration-control", func(t *testing.T) {
		s5ReachSource(t, "fixture.test.ts", "// @spec ma-spec\n// @ac AC-01\nit('ma-spec/AC-01', () => {});\n", "")
	})
}

// @ac AC-53
func TestAnnotationReachabilityOuterAndCallbackScopes(t *testing.T) {
	rows := []struct{ name, source, want string }{
		{"outer-body-own-output", `package fixture
// @spec ma-spec
func TestFixture(t *testing.T){
// @ac AC-01
fmt.Println("// @spec ma-spec\n// @ac AC-01")
t.Run("neutral",func(t *testing.T){})
}
`, ""},
		{"outer-declaration-descendant-name", `package fixture
// @spec ma-spec
// @ac AC-01
func TestFixture(t *testing.T){
t.Run("ma-spec/AC-01",func(t *testing.T){})
}
`, ""},
		{"outer-body-before-run-descendant-name", `package fixture
// @spec ma-spec
func TestFixture(t *testing.T){
// @ac AC-01
t.Run("ma-spec/AC-01",func(t *testing.T){})
}
`, ""},
		{"inside-neutral-sibling", `package fixture
// @spec ma-spec
func TestFixture(t *testing.T){
t.Run("ma-spec/AC-01",func(t *testing.T){})
t.Run("neutral",func(t *testing.T){
// @ac AC-01
assert(true)
})
}
`, "unreachable_annotation"},
		{"callback-cannot-use-grandchild-name", `package fixture
// @spec ma-spec
func TestFixture(t *testing.T){
t.Run("neutral",func(t *testing.T){
// @ac AC-01
t.Run("ma-spec/AC-01",func(t *testing.T){})
})
}
`, "unreachable_annotation"},
		{"callback-cannot-use-grandchild-output", `package fixture
// @spec ma-spec
func TestFixture(t *testing.T){
t.Run("neutral",func(t *testing.T){
// @ac AC-01
t.Run("grandchild",func(t *testing.T){fmt.Println("// @spec ma-spec\n// @ac AC-01")})
})
}
`, "unreachable_annotation"},
		{"callback-local-output-control", `package fixture
// @spec ma-spec
func TestFixture(t *testing.T){
t.Run("neutral",func(t *testing.T){
// @ac AC-01
fmt.Println("// @spec ma-spec\n// @ac AC-01")
t.Run("grandchild",func(t *testing.T){})
})
}
`, ""},
	}
	for _, r := range rows {
		t.Run("spec-check/AC-53/"+r.name, func(t *testing.T) { s5ReachSource(t, "fixture_test.go", r.source, r.want) })
	}
}
