// @spec spec-check
package main

import (
	"fmt"
	"strings"
	"testing"
)

// @ac AC-67
func TestCheckScriptTransportCLI(t *testing.T) {
	t.Run("spec-check/AC-67/transport uncertainty CLI matrix", func(t *testing.T) {
		for _, lang := range []string{"ts", "py"} {
			for _, mode := range []string{"threshold", "zero-tolerance", "annotation"} {
				for _, strict := range []bool{false, true} {
					t.Run(fmt.Sprintf("%s/%s/strict=%t", lang, mode, strict), func(t *testing.T) {
						dir := t.TempDir()
						writeManifestWithStrictness(t, dir, mode)
						writeDefectSpec(t, dir, defectSpec{id: "transport-spec", tier: 3, acIDs: []string{"AC-01"}})
						file := "transport.test.ts"
						mark := "//"
						bodies := []string{"console.log('// @spec transport-spec');\nconsole.log('// @ac AC-01');", "", "const inert = '// @spec transport-spec\\n// @ac AC-01';", "ordinary('plain');"}
						if lang == "py" {
							file = "transport_test.py"
							mark = "#"
							bodies = []string{"print('// @spec transport-spec')\n    print('// @ac AC-01')", "pass", "inert = '// @spec transport-spec\\n// @ac AC-01'", "ordinary('plain')", "custom.warn('plain')", "custom.warn('// @spec transport-spec\\n// @ac AC-01')"}
						}
						for i, body := range bodies {
							source := mark + " @spec transport-spec\n" + mark + " @ac AC-01 AC-01\n"
							if lang == "ts" {
								source += "test('neutral', () => {\n" + body + "\n});\n"
							} else {
								source += "def test_neutral():\n    " + body + "\n"
							}
							writeRawFile(t, dir, file, source)
							want := map[string]int{}
							exit := 0
							if i == 0 || i >= 4 {
								want["unreachable_annotation_unknown/warning"] = 2
							} else if mode != "annotation" {
								severity := "warning"
								if mode == "zero-tolerance" || strict {
									severity = "error"
									exit = 1
								}
								want["unreachable_annotation/"+severity] = 2
							}
							ds := referenceGrammarCLI(t, dir, strict, want, exit)
							for _, d := range ds {
								if !strings.Contains(d.Message, file+":2") {
									t.Errorf("original duplicate coordinate missing: %+v", d)
								}
							}
							writeRawFile(t, dir, file, mark+" @reachable manual\n"+source)
							referenceGrammarCLI(t, dir, strict, map[string]int{}, 0)
						}
						writeRawFile(t, dir, "reference.test.ts", "// @reachable manual\n// @spec absent\n")
						referenceGrammarCLI(t, dir, strict, map[string]int{"unknown_spec_ref/error": 1}, 1)
					})
				}
			}
		}
	})
}
