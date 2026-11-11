# Annotation grammar baseline (annotation grammar)

This run measures a working-tree snapshot. HEAD is
`3c5a41db59253f741c7d6b545ac0590a52a06071`. That commit names the history;
it does not prove that the measured bytes match the commit.
This evidence freezes current behavior. It does not choose the S1 grammar,
add acceptance criteria, or change a consumer.

Run from the Specter project root:

```sh
make build
python3 testdata/annotation/measure.py
```

The script needs Go, Python 3, Node, and the extension's installed TypeScript
package. It writes `baseline.json` and `dogfood.json`. It calls production Go
functions and the real extension helper. Node runs three regexes read from
`extension.ts`. These results measure matching. They do not test the VS Code
provider UI, which needs the editor host. `measure.go` is a run-only driver.
The testdata directory keeps it out of normal package discovery.

## Corpus and results

`inputs.json` has 31 named cases. Each has source text, a runner name, classname,
output body, and body code for each language. A pair in a test name has a
separate meaning from the same pair in body output. Cases cover all markers,
ID edges, several ACs, tabs, prose, strings, blocks, missing markers, both title
separators, and the runtime reachability false negatives. This is a measured sample. It does
not define a complete grammar.

`baseline.json` records six sites:

- `coverage`: real `ExtractAnnotations` matches. These give spec IDs, accepted
  AC IDs, and first source lines. A spec with no ACs still counts as a match.
  Empty/null means no spec match.
- `checker_xref`: real `CheckTestAnnotations` with no known specs. The
  `unknown_spec_ref` messages give the spec IDs it read. Malformed AC messages
  give the near-attempts it rejected. `checker_known_spec_empty_acs` runs again
  with the specs found by coverage, each with no ACs. Its `unknown_ac_ref`
  messages expose valid AC tokens that an unknown parent spec would hide.
  These calls probe what the scanner reads. They do not claim that the mock
  specs pass schema checks.
- `reachability`: real `CheckUnreachableAnnotations` on Go, TS, and Python
  wrappers. Messages retain the raw IDs. `wrapper_syntax` gives the Go,
  TypeScript, and Python parser results. `reachability_without_runtime_control`
  removes runtime output and the title pair. A warning in that control, but
  none in the case, means the scanner accepts the runtime channel. No warning
  in either can mean ignored source; it does not prove reachability. Unknown
  and unreachable results stay distinct.
- `ingest`: real `ParseJUnit` output. Each result gives an accepted pair. Null
  means the testcase was dropped. A partial match inside ingest does not yield
  a pair. Name and classname take priority over body output.
- `prepush`: real `HasAnnotationDelta`. Each source line gets a `+` prefix.
  The result says whether the added diff has an annotation delta. The hook
  does not extract or validate IDs.
- `extension`: real `findNearestSpecAnnotation`, plus hover and drift regex
  results. The report includes the exact regexes. Arrays retain full matches
  and capture groups. Null/empty means no match.

Each scanner gets the same source. Some wrappers are invalid in that language.
For example, `#` is invalid Go syntax and yields fallback unknown warnings.
Likewise, `//` comments are invalid Python syntax even if its scanner reports
reachability. Those rows measure scanner input with invalid syntax. They do
not prove valid runtime behavior. The three `python-runtime-*` cases use valid
`#` comments. They cover each lone marker and both markers.

Go uses its AST and comment map. TS and Python use their current text scanners.
Go block comments can differ from the line scanners. The run keeps current
string suppression, marker rules, test ownership, and title handling. It records
these gaps as they are. Source lines refer to each wrapper, not `inputs.json`.

## Specter's own annotations

`dogfood.json` lists 150 test files, sorted warnings, and unique `path:line`
locations. The current manifest has no custom exclude or tests glob. It uses
`threshold` strictness by default and permissive annotations. The script mirrors
`discoverTestFiles("")` suffixes and directory skips. It keeps the 4 MiB cap and
`@reachable manual` override.

The count models **runtime reachability reachability tightening only**. Both marker substrings
must occur among literal arguments that the scanner reads in print-family
calls. Go's broad pair match in the first or second argument of any call is
removed. Go `.Run` titles stay. A temporary Go source overlay applies this
model. It does not edit production files.

Other rules stay as they are: source ownership, substring matching, text scan
limits, unknown results for dynamic tests, and manual overrides. The model does
not add future ID checks or choose how to handle several ACs. The removed broad
call branch also covers names passed to helpers. How to resolve those helpers
remains a later choice.

| Measurement | Current | runtime reachability model | Added |
|---|---:|---:|---:|
| Diagnostics | 76 | 76 | 0 |
| Unique source annotations flagged | 76 | 76 | 0 |
| `unreachable_annotation` | 45 | 45 | 0 |
| `unreachable_annotation_unknown` | 31 | 31 | 0 |

Zero added warnings is a delta. It does not mean all source annotations are
reachable. This direct call passes `threshold` to the scanner. It does not apply
the manifest's permissive setting, so the existing warnings stay visible.

The input hashes identify the original measured files. Published copies use descriptive fixture labels. The measurements were not rerun when these labels changed.

The script checks that four Go controls gain an unreachable warning: either
lone marker, a bare log pair, and a helper pair. It also checks both lone-marker
TS controls and both valid Python controls. Valid Go, TS, and Python cases that
emit both markers must stay reachable. Parser checks confirm that these asserted
controls use valid syntax. `reachability_counterfactual_cases` stores all model results,
so reviewers can check that the model takes effect despite the zero dogfood delta.

S1 and S5 still own the open choices: several IDs, the final grammar, helper
handling, and exact runner-output rules. This count makes no claim about those
future changes.

## Snapshot provenance

Both reports have the same `provenance` object. It gives SHA256 hashes for:

- All discovered test files, the input fixture, and both measurement scripts.
- Go source and embedded files from this driver's `go list -deps` output.
- The five existing governing specs and two measured extension sources.
- CLI discovery reference sources, the manifest, and dependency manifests.
- The installed TypeScript code used by the run.

The input hashes identify the original measured files. Published copies use descriptive fixture labels. The measurements were not rerun when these labels changed.

The script checks that these bytes stay fixed through the run. It also scans
the test paths again and rejects added or deleted test files. Only the generated
JSON reports are left out of the hash set, so no output hashes itself.

`head_reference_commit` names HEAD. `measurement_context` names the working-tree
snapshot as the source of evidence. The scoped Git status lists changed tracked
files, plus untracked and ignored measured files. `measured_paths_dirty` covers
all three. It is true here: the input fixture is new, and installed TypeScript
is ignored. `tracked_measured_paths_dirty` is false: tracked measured files match
HEAD. The hashes identify the measured bytes beyond that tracked-file check.
