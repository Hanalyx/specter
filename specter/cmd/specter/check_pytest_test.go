// @spec spec-check
package main

import (
	"strings"
	"testing"
)

// @ac AC-97
func TestPytestRegistration(t *testing.T) {
	t.Run("spec-check/AC-97/runner names", func(t *testing.T) {
		for _, tc := range []struct {
			name, src string
			definite  bool
		}{
			{"parametrize", "@pytest.mark.parametrize('x', [1], ids=['demo/AC-01'])\ndef test_demo(x): pass", false},
			{"indirect", "@pytest.mark.parametrize(\n 'x', [1], indirect=True\n)\n@pytest.mark.usefixtures('x')\ndef test_demo(): pass", false},
			{"fixture", "def test_demo(client): pass", false},
			{"match", "match mode:\n    case _:\n        def test_demo(): pass", false},
			{"while", "while enabled:\n    def test_demo(): pass\n    break", false},
			{"try", "try:\n    def test_demo(): pass\nexcept Exception: pass", false},
			{"with", "with context():\n    def test_demo(): pass", false},
			{"plain", "match mode:\n    case _: pass\n# @pytest.mark.parametrize\ndef test_demo(): pass", true},
			{"plain multiline", "def test_demo(\n    # no arguments\n): pass", true},
			{"fixture multiline", "def test_demo(\n    client,\n): pass", false},
			{"nested receiver", "class TestSuite:\n    class Nested: pass\n    def test_demo(self,): pass", true},
			{"method", "class TestSuite:\n    def test_demo(self): pass", true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				dir := t.TempDir()
				writeManifestWithStrictness(t, dir, "zero-tolerance")
				writeDefectSpec(t, dir, defectSpec{id: "demo", tier: 3, acIDs: []string{"AC-01"}})
				writeRawFile(t, dir, "test_demo.py", "# @spec demo\n# @ac AC-01\nimport pytest\n"+tc.src+"\n")
				if tc.name == "fixture" {
					writeRawFile(t, dir, "conftest.py", "import pytest\n@pytest.fixture(params=[1], ids=['demo/AC-01'])\ndef client(request): return request.param\n")
				}
				key, exit := "unreachable_annotation_unknown/warning", 0
				if tc.definite {
					key, exit = "unreachable_annotation/error", 1
				}
				ds := referenceGrammarCLI(t, dir, false, map[string]int{key: 1}, exit)
				if len(ds) != 1 || !strings.Contains(ds[0].Message, "test_demo.py:2") {
					t.Errorf("wrong annotation location: %+v", ds)
				}
			})
		}
	})
}
