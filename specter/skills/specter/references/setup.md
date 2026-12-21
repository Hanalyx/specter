# Set up one project

Use the selected root. If the CLI is missing, offer the matching OS and CPU
archive from [Specter releases](https://github.com/Hanalyx/specter/releases).
Use the project's approved version. Verify the release checksum, inspect the
archive and place the binary in an approved PATH directory. Confirm
`specter --version` there. The Hanalyx.specter-vscode extension is optional.
Check its CLI path and version separately.

Show a file plan before writing. Include the proposed spec directory,
domains, test globs, source links, result path and CI job. Save original bytes
outside the project. Apply the requested changes only. Check each diff and
stop on a concurrent edit. On interruption, restore only your unchanged
outputs from that snapshot. Preserve new user edits for a manual merge.

- For a new workspace, draft one real criterion with the authoring guide.
  Preview `specter init` in a copy. Run it once in the chosen root. Review
  the generated specter.yaml before using it.
- For an existing manifest, run `specter init --refresh --dry-run`. This
  previews default domain membership. Preserve custom domains, globs and
  thresholds. Skip a no-op. Use `specter init --refresh` only for an agreed
  delta. Never replace the whole manifest to fix discovery.
- A native skill and generated project instructions can coexist. Only if
  requested, preview `specter init --ai codex` or `specter init --ai claude`
  in a copy with the original instruction files. Review the managed fence.
  Claude may import AGENTS.md if that file already holds a Specter guide.
  Keep unrelated guidance intact. Skip generation on rerun if the guide
  matches. Check for duplicate fences and review Git status.

Use the runner guide to link one test and collect a real result. Verify that
same ID before adding CI. Here is a Bash step for a clean Go CI checkout
with a pinned CLI. Use only with the default evidence path and the matching
project command. A failed test must keep CI red even if ingestion succeeds.

```bash
set -eu
out=$(mktemp -d)
specter check --concrete --test
runner=0
go test -count=1 -json ./... > "$out/tests.json" || runner=$?
ingest=0
specter ingest --go-test "$out/tests.json" || ingest=$?
if [ "$runner" -ne 0 ]; then exit "$runner"; fi
if [ "$ingest" -ne 0 ]; then exit "$ingest"; fi
specter coverage --strict
specter sync
```

For JUnit, replace the runner line with the configured XML-producing command
plus `|| runner=$?`, and ingest that fresh XML with `--junit`. Retain reports
under the team's artifact policy. Never reuse results after an ingest failure.
