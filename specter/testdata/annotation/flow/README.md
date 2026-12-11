# Control flow and registration evidence

This corpus freezes the portable source and real runner evidence for spec-check
8.2.0 C-23, AC-69 through AC-74. AC-75 derives its duplicate/manual variants from
these sources in the Go tests. The 75 cases include the second named false-if
layout and the independent AC-71 TS control. The optional empty Testé neighbor
case is excluded. There are 38 independent Go modules and 37 script sources.
The manifest records the source line for each annotation.

`manifest.json` holds the approved expected values. These include pairs, source
file and line, runner exits, scanned and dropped counts, and Go test names. The `diagnostics` list describes threshold mode without `--strict`.
Expected values come from the approved AC recipes. They also use readings 1
through 8 in the measurement brief, which the owner approved. Real runner
evidence was used to check them.
Baseline checker output never supplies an expectation. The AC-69 channel fields
state whether the suite contains both markers; testcase channels must be absent.
Each script report has `expected_xml_cases` and `expected_xml_suites` fields.
They freeze raw names and output fields, in order, from the saved real report. Missing
output elements are JSON null. These fields contain no checker-derived values.

`sources/` contains runner fixtures; each Go directory has its own
`go.mod` selecting Go 1.27.3. Go source is stored as `fixture_test.go.txt`
to keep planned invalid code outside normal Go tooling. Tests and manual replay
copy the exact bytes to `fixture_test.go` in temporary modules. `reports/` holds
the measured JUnit or Go JSON streams. The reports, manifest and command captures use descriptive temporary directory names
and show the workstation checkout as `/workspace/spec-dd`. Other path components,
locations, hostnames, timestamps and durations remain as evidence of the run.
They do not define what a portable replay must produce.
The direct Go registration fixture now waits for the subtest runner to return.
Its saved report and provenance describe the original capture. The live check
uses the updated source and expects the same parent and child test names.

`provenance.json` bundles the published command files and stdout/stderr as base64,
with byte lengths and SHA-256. Decode base64 to recover the bytes covered by each published checksum.
Absolute paths identify the measurement directories under their published labels. Replay does not
need those directories. Both phase-one script captures and corrected
phase-two captures are saved where present. This includes default-vet rejection.
Checker streams in that bundle are baseline observations, never test oracles.
This corpus does not claim that its script runners were run again during
assembly. The version evidence marks bootstrap Go 1.22.2 separately. These Go
fixture captures used Go 1.27.3.

## Manual replay

Ordinary Go tests read saved script reports. They do not run this script, install
dependencies or require Node/Python. Manual replay needs the exact versions in
`versions.json`. First install the pinned Python requirements and a Jest
dependency tree that matches `jest-package.json`. The full measured
dependency inventory is copied unchanged from the transport corpus. It records
measured versions. It is not a newly resolved lock and does not claim a fresh
install. The operator must install those tools. Replay never installs or
fetches dependencies. Go replay disables workspace inheritance, toolchain
fetching, proxy access and checksum lookups.

From the project root, after building the desired Specter binary:

```sh
python3 testdata/annotation/flow/replay.py \
  --specter "$PWD/bin/specter" \
  --node-modules "$PWD/vscode-extension/node_modules" \
  --output /tmp/flow-replay-new
```

The output directory must not exist. Replay fails closed on version mismatch,
runner/ingest exit mismatch, missing report, parse failure, wrong Go test names
or ordered script testcase names/classnames and suite names,
selected pairs, counts or AC-69 output channels. It writes fresh commands and
raw streams, leaving the saved corpus untouched. It compares record
names, pairs, counts and channel presence. Only those checks ignore changes in
paths and times. It does not rewrite or normalize either report. Run the
Go checker/CLI tests separately for static diagnostics and the AC-75 matrix.

Runner evidence covers only the recorded Linux/amd64 tools and settings.
It does not establish other reporter behavior, operating systems, Go versions,
assertion execution, or assertion success.
