# Go duplicate suffix exports

`junit.xml` and `go.json` are saved exports from gotestsum
v1.13.0 with Go 1.27.3 on linux/amd64. `dup_test.go` is the source.
The module name is normalized consistently in the source and the exports.
The second duplicate subtest fails. The exporter exits 1, as saved in
`export.exit`. Tests read these files without running gotestsum.

## Regenerate the exports

Copy `go.mod` and `dup_test.go` into a fresh directory. With Go 1.27.3
and gotestsum v1.13.0 on PATH, run:

```sh
go version
gotestsum --version
gotestsum --junitfile junit.xml --jsonfile go.json -- -count=1 ./...
```

The command exits 1. Time fields and durations can differ on regeneration.
Install the exporter with `go install gotest.tools/gotestsum@v1.13.0`
if needed.

## Baseline bytes

The labeled `.json`, `.stdout`, `.stderr`, and `.exit` files are raw CLI
observations from pre-warning production at commit `71961d3`, with
spec-ingest 7.0.0. The test compares ingest stdout and result bytes with
these files. It runs the same coverage executable on the saved results and
on the freshly generated results, then compares stdout, stderr and exit.
Both runs use the same manifest, spec and annotated test file.

For the corresponding published commit on the public history, see
[docs/MEASUREMENT_COMMITS.md](../../docs/MEASUREMENT_COMMITS.md).

`commands.txt` records portable CLI commands in run order. Run them in a
fresh directory containing the source, config, spec, and two exports.
Use a freshly built baseline `specter` on PATH. Before each coverage command,
copy the named result file to `.specter-results.json`.
The test compares the new warning block separately from these baseline bytes.
