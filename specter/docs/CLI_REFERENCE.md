# Specter CLI Reference

Specter is a spec compiler toolchain, "a type system for specs." It validates, links, and type-checks `.spec.yaml` files the way `tsc` validates `.ts` files.

---

## Installation

Install the VS Code extension for the smoothest path: it uses a supported CLI already on PATH, or downloads its own copy, and can set PATH for you. For CLI-only installs (tar.gz, `.deb`, `.rpm`, Windows zip, or build from source), see the [Install section in the Specter README](../README.md#install). Asset naming pattern: `specter_<version>_<os>_<arch>.<ext>` with lowercase `linux`/`darwin`/`windows` and `amd64`/`arm64`.

---

## Global Options

```
specter --version             Print the Specter version
specter --help                Show top-level help
specter <command> --help      Show help for a specific command
```

---

## Commands

### `specter parse`

Parse and validate `.spec.yaml` files against the canonical JSON Schema.

**Synopsis:**

```
specter parse [files...] [--json]
```

**Arguments:**

| Argument | Description |
|----------|-------------|
| `files...` | One or more `.spec.yaml` file paths. If omitted, discovers all `*.spec.yaml` files recursively from the current directory (or `specs_dir` from `specter.yaml`), skipping `testdata/` and configured excludes. |

**Options:**

| Option | Description |
|--------|-------------|
| `--json` | Output results as JSON instead of human-readable text. |

**Examples:**

```
$ specter parse
PASS specs/auth.spec.yaml — spec-auth@1.0.0
PASS specs/payments.spec.yaml — spec-payments@2.1.0

$ specter parse specs/auth.spec.yaml --json
{
  "file": "specs/auth.spec.yaml",
  "ok": true,
  "value": { "id": "spec-auth", "version": "1.0.0", ... }
}

$ specter parse broken.spec.yaml
FAIL broken.spec.yaml
  error [required] spec.id: must have required property 'id'
  error [pattern] spec.constraints[0].id: must match pattern "^C-\d{2,}$"
```

**Exit codes:** `0` = all files valid. `1` = one or more errors, or no files found.

---

### `specter resolve`

Build and validate the spec dependency graph. Constructs a directed acyclic graph from `depends_on` declarations and detects structural graph issues.

**Synopsis:**

```
specter resolve [--json] [--dot] [--mermaid]
```

**Options:**

| Option | Description |
|--------|-------------|
| `--json` | Output the graph and diagnostics as JSON. |
| `--dot` | Output the dependency graph in DOT format (for Graphviz). |
| `--mermaid` | Output the dependency graph in Mermaid format (renders natively in GitHub PRs). |

**Diagnostics:**

| Diagnostic | Description |
|------------|-------------|
| `circular_dependency` | Two or more specs form a cycle. Reports the full cycle path. |
| `dangling_reference` | A `depends_on.spec_id` does not match any discovered spec. Suggests similar IDs and a fix path. |
| `version_mismatch` | A `depends_on.version_range` is not satisfied by the target spec's actual version. |
| `duplicate_id` | Two spec files declare the same `id`. |

**Example:**

```
$ specter resolve
Spec Graph: 4 specs, 4 dependencies

Resolution order:
  spec-parse@1.0.0
  spec-resolve@1.0.0 -> spec-parse
  spec-check@1.0.0 -> spec-parse, spec-resolve
  spec-coverage@1.0.0 -> spec-parse

No dependency issues found.

$ specter resolve --mermaid
graph BT
    spec-parse["spec-parse@1.0.0"]
    spec-resolve["spec-resolve@1.0.0"]
    spec-resolve -->|"^1.0.0"| spec-parse
```

**Exit codes:** `0` = no issues. `1` = one or more errors.

#### `specter resolve dependents <spec-id>`

Reverse traversal of the dependency graph: returns all specs whose `depends_on` includes the given spec id (direct dependents only). Bare `specter resolve` keeps its build-and-validate behavior; this sub-subcommand switches to query mode.

Exit code 0 even when no dependents exist (an empty set is a valid result); non-zero only when the spec id does not exist in the resolved graph.

**Synopsis:**

```
specter resolve dependents <spec-id> [--json]
```

**Options:**

| Option | Description |
|--------|-------------|
| `--json` | Output as JSON: `{"spec_id": "<id>", "dependents": ["<id1>", ...]}` |

**Example:**

```
$ specter resolve dependents spec-parse
spec-check
spec-coverage
spec-doctor
spec-explain
spec-manifest
spec-resolve
spec-reverse
spec-sync
spec-vscode

$ specter resolve dependents leaf-spec     # no dependents → empty, exit 0
$ echo $?
0

$ specter resolve dependents unknown-spec  # not in graph → error, exit 1
error: spec "unknown-spec" not found in graph
```

Future operations (`dependencies` for forward traversal, `cycles` for cycle enumeration, etc.) follow the same `specter resolve <op>` pattern.

---

### `specter check`

Run structural type-checking rules across the spec dependency graph. Detects semantic consistency issues between connected specs.

**Synopsis:**

```
specter check [<spec-id>[:<ac-id>]] [--json] [--tier <n>] [--strict] [--test] [--concrete]
```

Select a spec or one criterion, such as `specter check spec-coverage:AC-83`.
When a criterion has a unique definition, the report shows its description, its location,
and the constraint IDs it cites. The structural verdict tells you whether the
checker found errors for that target. A spec selector includes all its criteria.
An AC selector includes findings for that criterion and applicable spec-wide
settings. A dependency error can prevent the structural check from running.

The test count is always zero for this command. The optional
`--test` flag scans source annotations. To verify the implemented behavior,
run the linked test with its test runner.

In JSON, `scope` holds the selector. For a known, unambiguous target,
`target.source` gives the file and line. A criterion's
`target.references_constraints` lists its cited IDs. Read
`structural_check.status` for the verdict (`pass`, `fail`, or `not_run`) and
`test_execution.tests_run` for the execution count. A check that stops before
it can evaluate the target reports `not_run` and exits nonzero. Omit the
selector to check the whole workspace.

**Options:**

| Option | Description |
|--------|-------------|
| `--json` | Output diagnostics as JSON. |
| `--tier <n>` | Override the tier enforcement level for all specs (1, 2, or 3). |
| `--strict` | Promote warnings and info diagnostics to errors. The same rule applies to `settings.strict`. `structural_conflict` and satisfied or inapplicable comparisons stay informational. `unreachable_annotation_unknown` stays a warning. Use `--test` to scan annotations. Under `annotation` strictness the scan suppresses `unreachable_annotation` before promotion. |
| `--test`, `-t` | Cross-reference test-file `@spec` / `@ac` annotations and forecast reachability. Default discovery includes `*.test.tsx` and `test_*.py`. Explicit test globs replace the defaults. |
| `--concrete` | Report acceptance criteria carrying neither `inputs` nor `expected_output`. Opt-in: both fields are optional in the schema, so a criterion without them is valid and the rule does not run unless asked. `--strict` does not enable it. |

**Diagnostics:**

| Diagnostic | Severity by tier | Description |
|------------|-----------------|-------------|
| `example_comparison` | info or error at every tier | Compare a cited example with [integer bounds](SPEC_SCHEMA_REFERENCE.md#integer-comparisons). |
| `orphan_constraint` | T1=error, T2=warning, T3=info | A constraint is not referenced by any acceptance criterion. Individual constraints may override severity via `constraint.enforcement`. |
| `structural_conflict` | info, always | An upstream constraint requires something a downstream AC handles as absent. **Advisory since v0.15**: it never fails a build, `--strict` does not raise it, and `constraint.enforcement` does not override it. Detection binds the absence expression to the required subject rather than testing whether both appear in the same sentence. It still cannot separate a contradiction from a criterion testing the constraint being enforced, because those differ only in the outcome verb, which is why it is advisory. |
| `draft_spec` | warning | A spec has `status: draft`. Emitted only when `settings.warn_on_draft` is set. |
| `malformed_ac_id` | error (under `--test`) | A test annotation names an AC id that does not match `^AC-\d{2,}$`, for example `AC-1` or `ac-01`. Emitted only under `--test`. |
| `duplicate_ac_id` | error, all tiers | Two or more acceptance criteria in one spec share an id. Names the id, the count, and the positions. Severity does not vary by tier: a repeated id makes coverage overstate itself, because one annotation satisfies every entry sharing the id. |
| `vague_criterion` | T1=error, T2=warning, T3=info | An acceptance criterion carries neither `inputs` nor `expected_output`, so nothing states what it asserts. Emitted only under `--concrete`. |
| `tier_conflict` | warning, error under `--strict` | A spec's declared `tier:` disagrees with the entry for it in the deprecated `settings.tier_overrides`. The declared tier governs and the override is not applied. Appears in `--json` as well as text. |
| `domain_tier_conflict` | warning, error under `--strict` | A spec's declared `tier:` disagrees with the `tier` its `domains.<name>` entry asserts. The declared tier governs and the domain tier resolves nothing. Appears in `--json` as well as text. |
| `unknown_spec_ref` | error (under `--test`) | A test annotates `@spec <id>` but no spec with that ID was parsed. Emitted only under `--test`. |
| `unknown_ac_ref` | error (under `--test`) | A test annotates `@ac AC-NN` but the spec has no AC with that ID. Emitted only under `--test`. |
| `unreachable_annotation` | by `settings.strictness`: annotation→suppressed, threshold→warning, zero-tolerance→error. `--strict` promotes the threshold warning to error | No supported static route selects the exact source spec/AC pair for the enclosing test. The message names file:line, the source AC and that pair; it does not claim a test ran or promise that adding script output resolves it. Per-file off-switch: `// @reachable manual` (`# @reachable manual` for Python). Added in v0.13.0. |
| `annotation_conflict` | warning | The manifest declares both `settings.strictness` and a `settings.annotation` block. The block takes precedence and the strictness value is ignored. Emitted by `check`, `coverage` and `sync`. The exit code is unchanged by it. |
| `dependency_coverage` | warning | Reported by `coverage` and `sync` about a spec whose dependency is itself below threshold. |
| `unreachable_annotation_unknown` | warning (regardless of strictness) | Static reachability cannot be determined. Names, output routes or test registration may exceed the supported forecast. The message retains file:line and the source AC without assigning an exact cause. This can persist after actual ingest selects the pair; never fails a gate. Same off-switch suppresses it. Added in v0.13.0. |

When a constraint has a `type` (e.g. `security`, `performance`), it appears in parentheses after the constraint ID so diagnostics can be grouped by category.

**Example:**

```
$ specter check
warn: settings.tier_overrides is deprecated and resolves no tier. Its value is still compared: one that disagrees with a spec's declared tier warns, and --strict makes that an error. Set tier: in each .spec.yaml file. It is removed at v1.0.0.
error [orphan_constraint] spec-auth C-04 (security): Constraint C-04 in "spec-auth" is not referenced by any acceptance criterion
warn [tier_conflict] spec-payments: spec "spec-payments" declares tier: 2 but specter.yaml tier_overrides assigns tier: 1. The declared tier governs; tier_overrides is not applied.

1 error(s), 1 warning(s), 0 info

$ specter check --strict
# This example exits 1. Strict mode promotes the warning.
```

**Exit codes.** A run without errors exits 0. A run with errors exits 1.
Strict mode promotes warnings and info to errors except for
`structural_conflict`, `unreachable_annotation_unknown` and
`example_comparison`. Those kinds retain their severity.

**Example checks.** Run `specter check page-size:AC-01 --json` on the
[page size example](SPEC_SCHEMA_REFERENCE.md#integer-comparisons). The
`example_comparison` diagnostic reports the target, bounds, observed value
and status. Both `satisfied` and `inapplicable` are informational. A
`violated` or `unevaluable` example fails the check. An omitted required
outcome is unevaluable.

Workspace and spec checks also report `no_applicable_examples` as an error
when nobody cites a comparison or every citation has a different outcome.
A single-criterion check omits this aggregate result. The same findings
appear in `sync`. Errors stop normal sync at the check phase with exit 1.
A satisfied comparison still needs separate test evidence. In VS Code, use
the related location in Problems to open the constraint in the resolved spec.

---

### `specter coverage`

Generate a spec-to-test traceability matrix. Scans test files for `@spec` and `@ac` annotations and maps them to spec acceptance criteria. Enforces tier-based coverage thresholds.

**Synopsis:**

```
specter coverage [<spec-id>[:<ac-id>]] [--json] [--constraints] [--failing] [--strict] [--scope <domain>] [--tests <glob>] [--strictness <level>] [--quiet]
```

**Options:**

| Option | Default | Description |
|--------|---------|-------------|
| `--json` | none | Output the coverage report as JSON. Each measured entry includes a `criteria` array in declaration order. Each row names the criterion (`ac_id`), its coverage `status`, the worst recorded `result_status` across streams (null if absent), and its annotating `files`. |
| `--constraints` | off | List each constraint and the criteria that cite it. Show annotation paths and lines, recorded run statuses and streams, and criterion approvals. Each row shows its evidence policy and, for a waiver, the reason. The text row ends with a `Missing:` line listing citation, run result or dated approval gaps, or `none`. With `--json`, the same document includes a `constraints` array. A refused measurement returns an empty array. The flag preserves the coverage verdict and exit code. |
| `--failing` | none | Show only specs below 100% coverage in the table. Summary header still reflects the full report. When all specs are at 100%, emits a single-line confirmation instead of an empty table. Added in v0.9.2. |
| `--strict` | none | Require `.specter-results.json` and treat any annotated AC whose status is not `passed` as uncovered, across **all tiers**. Missing file is a hard failure; empty file emits a warning and proceeds. Pairs with `specter ingest`. Added in v0.10. |
| `--scope <domain>` | none | Narrow `--strict`'s demand to ACs of specs in the named `specter.yaml` domain. Specs outside the domain fall back to v0.9 boolean-passed logic. Enables staged adoption. Requires `--strict`; unknown domain fails fast. Added in v0.10. |
| `--strictness <level>` | manifest setting | Override `settings.strictness`. Values: `annotation`, `threshold`, `zero-tolerance`. `threshold` and `zero-tolerance` route through the same strict path as `--strict`: `.specter-results.json` is required (the error names the active mode and offers both remedies) and non-passed annotated ACs demote across all tiers. Because the manifest default is `threshold`, plain `specter coverage` behaves strictly unless `settings.strictness: annotation` is set. `annotation` keeps structural annotation counting. `--strict` enables the same strict path and is equivalent to `--strictness threshold` under the default manifest strictness; it does not override a manifest-set level (a `zero-tolerance` manifest keeps its zero-tolerance gates under `--strict`, and `--strict` with `strictness: annotation` is an error). |
| `--tests <glob>` | auto-discover | Glob pattern for test files. Default discovers `*.test.ts`, `*.test.js`, `*.test.py`, `*_test.go`, `*_test.py`. |
| `--quiet` | none | Suppress per-AC source-only hints under `--strict`. JSON output still includes `diagnostic_hints`. |

**Inspect one requirement**

```bash
specter coverage spec-coverage:AC-83
specter coverage spec-coverage --json
```

A selector limits the coverage policy to the named criterion or every
criterion in the named spec. The report shows each criterion's definition,
cited constraints, and linked test locations. For each matching result in
`.specter-results.json`, it shows the recorded outcome, stream, evidence
source, and the entry's optional `tested_revision`. An absent revision reads
as unknown. The command reads existing evidence and executes zero tests.

Under annotation policy, a source link can count toward coverage while the
recorded result is still missing. Under threshold policy, a missing artifact
produces `NOT MEASURED` and leaves source links visible. A valid artifact
with no matching result produces a measured verdict under the selected
policy. An unknown or ambiguous selector exits nonzero and identifies the
selection error.

The selected JSON document includes `scope`, `target`, `criteria`,
`policy`, and `test_execution.tests_run`. Each criterion groups its definition,
`linked_tests`, `recorded_results`, `policy_status`, and `missing` evidence.
A refusal includes `stop_reason`. Without an operand the command emits the
workspace matrix.

For a measured Tier 1 spec, `coverage` and `sync` also show how many selected
critical criteria have a linked test and how many have a recorded pass. For
example, annotation mode can report 100% when two critical criteria have
linked tests and neither has a result. The evidence counts are then 2/2
linked and 0/2 passed. If recorded outcomes disagree across streams, the
worst outcome determines whether the criterion counts as passed.

In JSON, each `tier1_evidence` row identifies the spec, the effective
threshold and its source, and both counts. A threshold below 100% triggers a
warning that names the setting. To see which revision a recorded result
names, inspect the `tested_revision` on its `recorded_results` entry. To run a
supported linked Go test now, use
`specter sync <spec-id>:<ac-id> --run`.

**Annotation format:**

Specter reads annotations from two places.

1. **Source comments** above the test function: `// @spec <id>` and `// @ac AC-NN`. `specter coverage --strictness annotation` counts these structurally.
2. **Test title or runtime log** carrying `<spec-id>/AC-NN`. `specter ingest` reads this. The strict path (`--strict`, or the default `threshold`/`zero-tolerance` strictness) requires it.

Source comments alone: `--strictness annotation` counts it; the strict path demotes it, and that includes plain `specter coverage` under the manifest default `threshold`. Write both forms.

For the full rules (regex contract, zero-padding, one-AC-per-test, per-runner examples, parameterized tests, Python limitation, migration recipe, troubleshooting), see [`TEST_ANNOTATION_REFERENCE.md`](TEST_ANNOTATION_REFERENCE.md).

```typescript
// @spec user-registration
// @ac AC-01
test('[user-registration/AC-01] valid registration returns 201', () => { ... });
```

```python
# @spec user-registration
# @ac AC-01
def test_user_registration_AC_01_valid_returns_201():
    ...
```

```go
// @spec user-registration
// @ac AC-01
func TestUserRegistration(t *testing.T) {
    t.Run("user-registration/AC-01/valid returns 201", func(t *testing.T) {
        // ...
    })
}
```

**Rules for runner-visible annotations:**

- Spec id is kebab-case, lowercase: `[a-z][a-z0-9-]*[a-z0-9]`.
- AC id is zero-padded: `AC-01`, not `AC-1`. Must match the spec's AC id exactly.
- Separator between spec id and AC id is `/` or `:`.
- One test (or subtest) covers one `(spec-id, AC-NN)` pair. Do not put two ACs in one test.

**Alternate form, runtime log.** When you can't rename titles (shared naming, snapshot tests, external contracts), emit the pair from inside the test body:

```typescript
test('rejects zero amount', () => {
  console.log('// @spec payment-charge');
  console.log('// @ac AC-03');
  // assertions
});
```

```go
func TestCharge_ZeroAmount(t *testing.T) {
    t.Log("// @spec payment-charge")
    t.Log("// @ac AC-03")
    // assertions
}
```

Pick one form per file. Do not mix title-based and runtime-log forms in the same file.

**Coverage thresholds by tier:**

| Tier | Required Coverage |
|------|-------------------|
| 1 (Security / Money) | 100% |
| 2 (Core Business Logic) | 80% |
| 3 (Utility / Internal) | 50% |

**Example (table output, v0.9.2+):**

```
$ specter coverage

Spec Coverage Report — 2 specs · 83% avg coverage
  Tier 1: 0/1 passing (0%)
  Tier 2: 1/1 passing (100%)

Spec ID                                   Tier   ACs      Covered   Coverage   Status
----------------------------------------------------------------------------------
spec-auth                                 T1     6        4         67%        FAIL
  uncovered: AC-01, AC-03
spec-payments                             T2     5        5         100%       PASS

2 specs: 1 passing, 1 failing
```

**Table output shape (since v0.9.2):**

- A **summary header** precedes the table: total-specs count, arithmetic-mean coverage, and per-tier breakdown (`Tier K: X/Y passing (Z%)`). Tiers with zero specs in the workspace are omitted.
- Entries are **sorted worst-first**: failing (below threshold) → partial (below 100% but passing threshold) → 100% covered. Within each bucket, tier descending (T1 before T2 before T3) so higher-risk specs surface first.
- Spec IDs longer than 40 characters are **truncated** in the table with a trailing ellipsis (`…`). This keeps column alignment on workspaces with long path-derived IDs. The `--json` output is unaffected. It emits the full spec_id.

**Example (`--failing`, v0.9.2+):**

```
$ specter coverage --failing

Spec Coverage Report — 2 specs · 83% avg coverage
  Tier 1: 0/1 passing (0%)
  Tier 2: 1/1 passing (100%)

Spec ID                                   Tier   ACs      Covered   Coverage   Status
----------------------------------------------------------------------------------
spec-auth                                 T1     6        4         67%        FAIL
  uncovered: AC-01, AC-03

2 specs: 1 passing, 1 failing
```

When every spec is at 100%, `--failing` emits a single-line confirmation in place of the empty table:

```
$ specter coverage --failing

Spec Coverage Report — 2 specs · 100% avg coverage
  Tier 1: 1/1 passing (100%)
  Tier 2: 1/1 passing (100%)

All 2 specs at 100% coverage.
```

**Example (`--json`):**

Since v0.9.0, `--json` **always emits a CoverageReport JSON document to stdout**, including when one or more spec files fail to parse. The process exit code signals pass/fail; the presence of JSON does not.

As of v0.15.0 "always" covers every return the command can take, not only the parse case. A run that stops before measuring anything, a rejected manifest, an invalid flag value, an unknown `--scope` domain, or an unmet results precondition, still writes a document. It carries `stop_reason`, an object with `kind` and `message`, where `kind` is one of `manifest_error`, `invalid_flag`, `unknown_scope` or `unmet_precondition`.

**Read `stop_reason` before `entries` or `summary`.** On a refusal those two are present and empty, as placeholders rather than measurements, so a report with `stop_reason` set is indistinguishable from a clean empty workspace on every other field.

```json
{
  "entries": [
    {
      "spec_id": "spec-auth",
      "tier": 1,
      "total_acs": 6,
      "covered_acs": ["AC-01", "AC-02", "AC-03", "AC-04"],
      "uncovered_acs": ["AC-05", "AC-06"],
      "coverage_pct": 66.7,
      "threshold": 100,
      "passes_threshold": false,
      "test_files": ["tests/auth/login.test.ts"],
      "spec_file": "specs/spec-auth.spec.yaml"
    }
  ],
  "summary": {
    "total_specs": 1,
    "fully_covered": 0,
    "partially_covered": 1,
    "uncovered": 0,
    "passing": 0,
    "failing": 1
  },
  "spec_candidates_count": 1
}
```

When specs fail to parse, the report carries a `parse_errors` array and a grouped `parse_error_patterns` summary:

```json
{
  "entries": [],
  "summary": { "total_specs": 0, "passing": 0, "failing": 0, ... },
  "parse_errors": [
    {
      "file": "specs/broken.spec.yaml",
      "path": "spec",
      "type": "required",
      "message": "Missing required field 'objective'. Add an objective block with a summary"
    }
  ],
  "parse_error_patterns": [
    {
      "type": "required",
      "path": "spec.objective",
      "count": 20,
      "example_file": "specs/auth.spec.yaml",
      "files": ["specs/auth.spec.yaml", "specs/payments.spec.yaml", ...]
    }
  ],
  "spec_candidates_count": 22
}
```

**Report field reference:**

| Top-level field | Since | Description |
|---|---|---|
| `entries[]` | v1.0 | One per parseable spec. Always present; may be empty. |
| `summary` | v1.0 | Roll-up counts. |
| `parse_errors` | v0.9.0 | Per-file schema violations. Absent or `null` when every spec parsed cleanly. |
| `parse_error_patterns` | v0.9.0 | `parse_errors` grouped by `(type, path)` sorted by count desc. Useful for naming schema drift ("20 specs missing `objective`"). |
| `spec_candidates_count` | v0.9.0 | Number of `.spec.yaml` files discovered on disk before parsing. Distinguishes "no specs exist" (count 0) from "specs exist but failed to parse" (count > 0, entries empty). |

| Entry field | Since | Description |
|---|---|---|
| `spec_file` | v0.9.0 | Path to the source `.spec.yaml` for this entry. Lets downstream consumers open the file. |

**Exit codes:**
- `0`: all specs parsed AND all meet their coverage thresholds
- `1`: one or more specs failed to parse, OR one or more specs are below threshold, OR `.specter-results.json` is missing under a strict mode (`--strict`, or effective strictness `threshold`/`zero-tolerance`)
- `2`: under `zero-tolerance` strictness, an annotated AC has a results-file status other than `passed`. **Under a declared `settings.annotation` block, code 2 means something narrower**: an acceptance criterion has no test at all. The two triggers do not overlap, because a criterion with no test has no results-file status to be wrong
- `3`: an AC carries `approval_gate: true` with an unset `approval_date`, under `zero-tolerance` strictness or a declared `settings.annotation` block. Not under the default strictness alone

**Codes 1 and 2 answer different questions under `settings.annotation`.** Code 2
is the annotation rule: a criterion has no test, and the tier threshold does not
excuse it. Code 1 is the pass rate: among criteria that do have tests, the share
passing is below the tier threshold. The strictness ladder had one code for
both. `docs/ssrb/SSRB-104.md` section 7.5 records the split.

Criteria with no test are listed on a `no test:` line, distinct from the
`uncovered:` line, and appear in `coverage --json` as `no_test_acs`. A criterion
can be uncovered without being on the `no test:` line: it has an annotation that
produced no passing result, which is a rate failure rather than a missing test.

**Consuming the JSON programmatically:**

Since v0.9.0 emits JSON in every state, the pattern for scripting is:

```bash
specter coverage --json > /tmp/cov.json
rc=$?
if [ "$(jq '.parse_errors | length' /tmp/cov.json)" -gt 0 ]; then
  echo "Parse errors — fix spec files first"
  exit 2
elif [ $rc -ne 0 ]; then
  echo "Coverage below threshold"
  exit 1
fi
```

---

### `specter sync`

Run the full validation pipeline: parse → resolve → check → coverage. Exits non-zero on any failure. This is the CI gate command.

**Synopsis:**

```
specter sync [<spec-id>[:<ac-id>]] [--run] [--json] [--tests <glob>] [--only <phase>] [--strict] [--strictness <level>]
```

`specter sync spec-coverage:AC-83` follows the selected requirement through
parse, resolve, check and coverage. Each phase reports its status. The report
shows the requirement, its source location and its citations. Coverage identifies
the recorded results used. The test count is zero for this invocation.

Add `--run` to obtain fresh Go evidence. Specter selects literal named
subtests in active `_test.go` files whose source annotations and runner names
link to the selected criterion. For a whole spec, each criterion needs a
supported link. Each selected subtest runs through `go test -json -count=1`
in its package. The package's normal startup, test parent and any selected
descendants can also run. The report labels observed test names and outcomes
as target or wider, gives the count of observed starts, and identifies an
incomplete event stream. The tested Git revision is available when the
worktree stays at the same clean revision, including ignored files. Go build
flags, an active Go workspace or a local module replacement leave the revision
unknown.

A missing link, unsupported runner or registration, absent test event, skip,
failure or interrupted runner prevents fresh verification. The fresh run
uses in-memory results. Both modes preserve `.specter-results.json`.
Scoped validation runs all four phases and stops at a blocker.

**Options:**

| Option | Description |
|--------|-------------|
| `--run` | With a spec or AC selector, run its linked Go subtests. |
| `--json` | Output the pipeline result as JSON. |
| `--tests <glob>` | Glob pattern for test files. |
| `--only <phase>` | Run only one phase: `parse`, `resolve`, `check`, or `coverage`. Prerequisites run without halting on failure. |
| `--strict` | Three things at once, and they are separable: promote warning and info check diagnostics to errors, run the test-annotation cross-reference and reachability forecast in the check phase, and act as `--strictness zero-tolerance` for the coverage phase when `--strictness` is not set. **`settings.strict: true` is not equivalent to this flag.** The manifest key does the first only. It does not run the scan and does not affect coverage strictness, because a severity setting cannot decide which defects are discovered or how coverage is counted. See `spec-check` C-07 for what the key governs and C-09 for what enables the scan. |
| `--strictness <level>` | Override `settings.strictness` for the coverage phase. Values: `annotation`, `threshold`, `zero-tolerance`. Matches `coverage --strictness` semantics exactly. Sync's coverage phase delegates to the strict path so demotions match. When both `--strict` and `--strictness` are passed, `--strictness` wins. |

With `--strict`, sync checks reachability using the same policy as
`check --test --strict`. The coverage flag `--strictness` does not change
that forecast. Workspace JSON includes a `diagnostics` array for reachability
findings when present. A selected report includes findings for its target.

**Example:**

```
$ specter sync

Specter Sync

  PASS parse: 5 spec(s) parsed — no schema violations
  PASS resolve: 5 specs, 8 dependencies — no cycles or broken refs
  PASS check: 0 errors, 0 orphan constraints
  PASS coverage: 5 spec(s) meet coverage thresholds

All checks passed.
```

**CI integration (GitHub Actions):**

```yaml
- name: Validate specs
  run: specter sync
```

**Exit codes:** `0` = all phases pass. `1` = any phase fails. Under an effective `zero-tolerance` strictness (the `--strictness` flag, the `--strict` alias, or the manifest setting) **or a declared `settings.annotation` block**, the coverage phase refines the failure exit to match `coverage`: `2` = an annotated AC has no test or did not pass, `3` = `approval_gate: true` with unset `approval_date`. A results file whose `streams` block is inconsistent exits `20`. See [EXIT_CODES.md](EXIT_CODES.md) for the full set and its precedence.

---

### `specter reverse`

Extract draft `.spec.yaml` files from existing source code. Analyzes source and test files using language-specific adapters to extract constraints from validation schemas and acceptance criteria from test assertions.

**Synopsis:**

```
specter reverse [path] [--adapter <lang>] [--output <dir>] [--group-by <strategy>]
                [--dry-run] [--overwrite] [--exclude <pattern>] [--json]
```

**Arguments:**

| Argument | Description |
|----------|-------------|
| `path` | Directory to analyze (default: `.`). |

**Options:**

| Option | Default | Description |
|--------|---------|-------------|
| `--adapter <lang>` | auto | Language adapter: `typescript`, `python`, `go`. Auto-detects from file extensions if omitted. |
| `--output <dir>` / `-o` | `specs` | Output directory for generated `.spec.yaml` files. |
| `--group-by <strategy>` | `file` | Grouping strategy: `file` (one spec per source file) or `directory` (one spec per directory). |
| `--dry-run` | false | Preview generated YAML to stdout without writing files. This is the only flag that stops files being written. |
| `--overwrite` | false | Overwrite existing spec files. Default skips files that already exist. |
| `--exclude <pattern>` | none | Exclude paths matching pattern. Can be repeated. |
| `--json` | false | Report the run as JSON on stdout. Selects the output format only: files are still written to `--output`. Combine with `--dry-run` for a report without writes. Under `--json`, stdout carries exactly one JSON document and the per-spec `GENERATED` and `SKIPPED` lines go to stderr. |

**Example:**

```
$ specter reverse src/auth --output specs/auth
GENERATED specs/auth/auth-service.spec.yaml — auth-service@1.0.0 (3 constraints, 5 ACs)
  warning: AC-03 description is a gap — review and complete manually

Summary: 1 spec(s) generated, 3 constraint(s), 4 assertion(s), 1 gap(s)

DRAFT: 1 AC(s) require manual review — specter reverse can extract structure but not intent.
       Review each gap and fill in description, inputs, and expected_output.

$ specter reverse --dry-run  # Preview without writing
```

**Supported languages:** TypeScript, Python, Go. Extracts constraints from Zod/Yup schemas (TypeScript), Pydantic models (Python), and validation logic (Go).

**Exit codes:** `0` = one or more specs generated. `1` = no specs generated.

---

### `specter init`

Initialize a `specter.yaml` project manifest, or scaffold a draft `.spec.yaml` from a template.

**Synopsis:**

```
specter init [--name <name>] [--force] [--template <type>]
specter init --refresh [--dry-run]
specter init --install-hook
specter init --ai <tool>
```

**Options:**

| Option | Description |
|--------|-------------|
| `--name <name>` | System name for the manifest. Defaults to the current directory name. |
| `--force` | Overwrite an existing `specter.yaml`. Mutually exclusive with `--refresh`. |
| `--template <type>` | Create a draft `.spec.yaml` from a template instead of a manifest. Types: `api-endpoint`, `service`, `auth`, `data-model`. |
| `--refresh` | Update only `domains.default.specs` in an existing `specter.yaml`. Preserves every other field: `settings`, `registry`, tier overrides, custom domains. Added in v0.9.2. |
| `--dry-run` | Used with `--refresh`: print the proposed diff to stdout without writing the file. Added in v0.9.2. |
| `--install-hook` | Install a git pre-push hook that blocks implementation-only pushes with no `@spec` / `@ac` annotation delta. A modified Go file whose pushed base and head are equal after canonical formatting, such as a `goimports` regrouping, does not count as an implementation change. TypeScript, JavaScript, Python, Rust, Java, C, and C++ files always count, and so does any file the hook cannot read, or any Go file it cannot parse. |
| `--ai <tool>` | Write an AI assistant instruction file. Values: `claude`, `codex`, `cursor`, `copilot`, `gemini`. |

**Behavior (v0.9.0+):**

`specter init` scans the workspace's `specs/` directory and populates the manifest's default domain based on what it finds. It registers only specs under the directory that the new manifest names in `settings.specs_dir`. Every later command reads specs from that directory, so the manifest and discovery count the same specs.

A `.spec.yaml` file elsewhere under the current directory is not registered or parsed. This includes a sibling directory whose name starts with the same letters, such as `specs-old/`. For each such file, init writes one line to stderr, sorted by the bytes of the path:

```text
warn: "pay.spec.yaml" is outside specs/ and was not registered; move it into specs/ to include it
```

The path is a quoted Go string, so a newline or an escape sequence in a file name prints as `\n` or `\x1b` and stays on one line.

Move the file into `specs/` and run `specter init --refresh` to register it. Init never moves or copies a file, and these warnings do not change the exit code. The search skips the same directories as spec discovery: the default `settings.exclude` list, `testdata`, and `tests/fixtures`.

- **Greenfield workspace (no spec files):** emits a manifest with an empty `domains.default` entry whose description invites you to add spec IDs as you author them.
- **Workspace with parseable specs:** reads each one, extracts its `spec.id`, and populates `domains.default.specs: [...]`.
- **Workspace with specs that fail to parse:** still writes the manifest (with an explanatory placeholder default domain) and prints a warning that includes a **Pattern analysis** block naming the shape of the failure. If every discovered spec hit the same error, init calls out schema version drift and points at `specter doctor` for deeper diagnosis.

**Important (v0.9.0+):** init always emits a `domains:` section, even in the greenfield case. Previous versions omitted `domains:` entirely when no spec IDs were discovered, which caused later `specter sync` runs to silently skip every spec the user added afterward, a silent-exclusion footgun now eliminated.

**Example (greenfield):**

```
$ specter init
Created specter.yaml with 0 spec(s) in system "my-project"
Created specs/ for your .spec.yaml files
```

`init` creates the directory `settings.specs_dir` names when it does not exist. The scaffold declares no `system.tier` and no domain `tier`; each spec declares its own.

**Example (existing parseable specs):**

```
$ specter init
Created specter.yaml with 14 spec(s) in system "specter"
```

**Example (existing specs with schema drift):**

```
$ specter init
Created specter.yaml with 0 spec(s) in system "my-project"

Warning: 22 spec file(s) were discovered but could not be parsed:
  Every failing spec hit the same error: [additionalProperties] at "spec".
  This is the signature of schema version drift — the specs may
  have been written against an older Specter schema. Run `specter
  doctor` for a full report, then fix the specs and re-run
  `specter init --force` to populate the manifest.

The manifest was still written with an empty default domain as a
placeholder. Add your spec IDs under `domains.default.specs` once
the parse errors are resolved.
```

**Refresh mode (v0.9.2+):**

`specter init --refresh` is the non-destructive counterpart to `--force`. It reads the existing `specter.yaml`, rescans `settings.specs_dir` (or default `specs/`), and updates **only** `domains.default.specs` with the current on-disk spec set. Every other field is preserved: `settings`, `registry`, system metadata, and any custom domains declared under `domains.<name>` (anything that isn't `default`).

Refresh edits the file as written and replaces only the value of `domains.default.specs`. A declared key keeps its value, even a zero such as `settings.coverage.tier2: 0`. A key the file does not declare is not added, so a default such as `settings.strictness: threshold` is never written back. Comments and key order outside that list are kept. Refresh writes with the four-space indentation that `init` uses, so a file with other indentation is reindented. It keeps one space before each trailing comment, and a trailing comment after a one-line `specs: [...]` list is dropped.

Refresh refuses a file where `domains`, `domains.default` or `domains.default.specs` carries a YAML anchor or is an alias, because editing a shared node would also change every domain that aliases it. Anchors elsewhere in the file are fine. The refusal applies with or without `--dry-run`: refresh exits 1, writes nothing to stdout, leaves `specter.yaml` unchanged, and writes one line to stderr. For example:

```text
error: specter.yaml uses a YAML anchor or alias at domains.default; refresh cannot edit it safely, so edit domains.default.specs by hand
```

Specs claimed by a custom domain (listed under a non-default `domains.<name>.specs`) stay in that domain and are **not** migrated into `default`. A spec belongs to exactly one domain.

Specs that were previously listed in `domains.default.specs` but are no longer discoverable on disk (deleted, renamed, or now failing to parse) are removed from the list. The summary line reports the change counts.

**Example (`--refresh`):**

```
$ specter init --refresh
updated specter.yaml: +1 added, -0 removed
```

**Example (`--refresh --dry-run`):**

Prints the proposed diff without writing. The file on disk is byte-identical before and after. Useful for review before committing.

```
$ specter init --refresh --dry-run
Dry run — no changes will be written.

Proposed changes to domains.default.specs:
  + spec-payments
  - spec-legacy-auth

Run `specter init --refresh` (without --dry-run) to apply.
```

**Flag conflict:** `--refresh` and `--force` are mutually exclusive. `--force` rewrites the entire manifest; `--refresh` is surgical. Combining them exits non-zero with a clear error.

**Pre-push hook (`--install-hook`):**

The hook runs `specter pre-push-check -- "$@"` and exits 1 when the check blocks the push. The `--` makes git's remote name and URL reach the check as arguments, so a push to a remote named like a flag, such as `--help`, is still checked. Lines you keep after the `# specter:end` marker run only when the check passes.

When `specter` is not on the PATH that git uses, the hook blocks the push. It exits 1, writes nothing to stdout, and writes these lines to stderr:

```text
specter pre-push hook: 'specter' was not found on PATH; push blocked.
  Install Specter, or add the directory that holds it to the PATH that git uses, then push again.
  To skip this check on purpose, run: git push --no-verify
```

This often happens with version managers and GUI git clients, whose PATH can differ from your shell's. Run `specter init --install-hook` again to update an installed hook. It replaces only the region between the `# specter:begin v1` and `# specter:end` markers and keeps your own lines outside it.

**Example (template):**

```
$ specter init --template api-endpoint
Created specs/api-endpoint.spec.yaml (template: api-endpoint)
Edit the file to replace placeholder values, then run: specter check --concrete
```

The template goes into the specs directory: `settings.specs_dir` of the nearest `specter.yaml`, resolved against that manifest's directory, or `specs/` when there is no manifest. If the nearest `specter.yaml` is rejected, `init --template` exits non-zero and writes nothing. Every template passes `specter check` and `specter check --concrete` as written.

---

### `specter doctor`

Run pre-flight project health checks before the full pipeline. Reports `PASS`, `WARN`, or `FAIL` for each check.

**Synopsis:**

```
specter doctor [--json] [--diff <baseline.json>]
specter doctor --fix [--dry-run] [--yes]
```

**Options:**

| Option | Description |
|--------|-------------|
| `--json` | Emit health checks and findings in a versioned JSON report. |
| `--diff <baseline.json>` | Compare current findings with a saved `doctor --json` report. |
| `--fix` | Apply known-safe schema-drift rewrites in place. Currently beta-gated. |
| `--dry-run` | With `--fix`, print what would change without writing files. Skips the beta prompt. |
| `--yes`, `-y` | Skip the `--fix` beta confirmation prompt for non-interactive use. |

If the prompt receives no bytes before EOF, as with `specter doctor --fix </dev/null`, the command exits 1 and leaves all files unchanged. Use `--yes` to apply repairs in CI.

Save the initial report before editing specs, then run the comparison:

```sh
specter doctor --json > before.json
specter doctor --diff before.json
```

Text lists new and fixed findings and counts unchanged ones. Add `--json`
to get all three lists. Parse findings match by workspace-relative file,
rule, field path and message. Moving a finding to another line preserves the
match. The drift summary adds no extra finding. Both modes exit 1 if any
current health check fails, even when all findings are unchanged. Use
`--fix` in a separate invocation.

**Checks performed:**

| Check | PASS | WARN | FAIL |
|-------|------|------|------|
| `manifest` | `specter.yaml` found | No `specter.yaml` (optional) | n/a |
| `spec-files` | ≥1 `.spec.yaml` found | n/a | No spec files found |
| `parse` | All specs parse cleanly | n/a | Parse errors in ≥1 spec |
| `annotations` | `@spec`/`@ac` annotations found in tests | No annotations found | n/a |
| `coverage` | All specs meet tier thresholds | No specs or a parse error | A spec falls below its threshold or required results are missing |

The coverage check prints the covered and total criterion counts when it can measure coverage. A failed check makes plain `doctor` exit 1. If required results are missing, run `specter ingest`. For structural coverage, a workspace without a declared `settings.annotation` block can set `settings.strictness: annotation` in `specter.yaml`.

**Example (happy path):**

```
$ specter doctor

specter doctor

  manifest     [PASS]  specter.yaml found at specter.yaml
  spec-files   [PASS]  5 spec file(s) discovered
  parse        [PASS]  All specs parse cleanly
  annotations  [PASS]  5 annotation(s) found across 5 test file(s)
  coverage     [PASS]  All 5 spec(s) meet coverage thresholds (33/33 ACs covered)

Result: OK — project is ready for `specter sync`
```

**Pattern analysis on parse failure (v0.9.0+):**

When the parse check fails, `specter doctor` prints a **Pattern analysis** block that groups errors by `(type, path)`. If every discovered spec hit the same pattern, doctor names it explicitly as the signature of schema version drift, a common shape for projects whose specs predate the current schema.

```
$ specter doctor

  manifest     [PASS]  specter.yaml found at specter.yaml
  spec-files   [PASS]  22 spec file(s) discovered
    specs/auth.spec.yaml: Unknown field 'trust_level'. Remove it or check for a typo in the field name.
    specs/payments.spec.yaml: Unknown field 'trust_level'. Remove it or check for a typo in the field name.
    ...
  parse        [FAIL]  22 spec file(s) have parse errors (see above)

  Pattern analysis:
    Every 22 discovered spec hit the same failure: [additionalProperties] at "spec".
    This pattern is the signature of schema version drift —
    your specs may have been written against an older Specter
    schema. Check the spec-parse changelog and migrate each file.

  annotations  [PASS]  8 annotation(s) found across 45 test file(s)
  coverage     [WARN]  Skipping coverage check — specs have parse errors

Result: FAIL — fix the issues above before running `specter sync`
```

When errors are heterogeneous (multiple distinct failure shapes), doctor lists the top patterns with counts instead of claiming drift:

```
  Pattern analysis:
    [required] at "spec.objective" — 12 occurrence(s) across 12 file(s)
    [enum] at "spec.status" — 3 occurrence(s) across 3 file(s)
    [additionalProperties] at "spec" — 2 occurrence(s) across 2 file(s)
```

**Exit codes:** `0` = all checks PASS or WARN. `1` = any check FAIL.

---

### `specter explain`

Show coverage status and annotation examples for a spec's acceptance criteria.

**Synopsis:**

```
specter explain <spec-id>[:<ac-id>] [--json]
```

| Flag | Description |
|------|-------------|
| `--json` | Write one JSON document for a spec or criterion lookup. A successful lookup returns `spec_id` and `criteria`. With required results missing, rows read `no_results` and the `hint` field gives the remedy. An unknown spec or criterion exits 1 with `stop_reason.kind` set to `unknown_scope`. |

**Arguments:**

| Argument | Description |
|----------|-------------|
| `<spec-id>` | The spec ID to explain. Lists each criterion, its status and its annotating test files. |
| `<spec-id>:<ac-id>` | Show one criterion and its annotating files, or an annotation example when it has none. |

For a single criterion, the report shows its description, definition file and
line, and the constraints it cites. A source location requires a matching
`@spec` and `@ac` in the implementation file named by
`generated_from.source_file`. The report lists each matching location. A
criterion without that evidence has no implementation link. The test
execution count is zero.

The card and detail use the same coverage verdict. An annotated criterion with a failed result reads `UNCOVERED` in threshold mode and keeps its test paths. A declared annotation policy labels a criterion without a test `NO TEST`. If required results are missing, every criterion reads `NO RESULTS`, its known paths remain visible, and a successful explanation exits 0. Run `specter ingest`, or select structural coverage in the manifest when there is no declared annotation block.

**Example:**

```
$ specter explain user-registration

specter explain user-registration

  Status   AC        Description
  ------------------------------------------------------------
  COVERED  AC-01     Valid email and password creates user and...
  UNCOVERED AC-02    Invalid email format returns 400...
  UNCOVERED AC-03    Weak password returns 400...

  Scanned 12 test file(s)
  Run `specter explain user-registration:<ac-id>` for annotation examples

$ specter explain user-registration:AC-02

specter explain user-registration:AC-02

  Spec:   user-registration (v1.0.0, tier 1)
  AC-02:  Invalid email format returns 400 with field-level error
  Status: UNCOVERED

  To cover this AC, add annotations in your test file:

  TypeScript / JavaScript:
    // @spec user-registration
    // @ac AC-02
    it('AC-02: Invalid email format returns 400 with field-level error', () => {
      // test implementation
    });
```

---

### `specter watch`

Re-run the full sync pipeline whenever spec or test files change. Uses `fsnotify` with a 150ms debounce to coalesce rapid saves.

**Synopsis:**

```
specter watch
```

Watch reads the manifest at the start of each cycle and reads the results file when the cycle reaches coverage. The first cycle runs at startup. After editing the manifest or ingesting results, save a spec or test file to trigger the next cycle. If required results are missing, the cycle prints `FAIL  coverage` with the remedy and watch keeps running. Press `Ctrl+C` to stop.

**Example:**

```
$ specter watch

specter watch

  Watching: specs, test files
  Press Ctrl+C to stop

[14:32:01] PASS  5 spec(s)  33/33 ACs covered  (5 passing, 0 failing)
[14:32:15] FAIL  parse
[14:32:22] PASS  5 spec(s)  33/33 ACs covered  (5 passing, 0 failing)
```

---

### `specter diff`

Polymorphic diff verb. The single command for diffing any Specter artifact. Dispatches on an optional first `<kind>` argument; defaults to the `spec` kind for backward compat with v1.x.

**Synopsis:**

```
specter diff <path>[@<ref>] <path>[@<ref>]              # spec kind (implicit; backward compat)
specter diff spec <path>[@<ref>] <path>[@<ref>]         # spec kind (explicit)
specter diff coverage <baseline.json> <current.json>    # coverage kind
```

**Kinds:**

| Kind | Purpose |
|------|---------|
| `spec` | Semantic diff between two spec versions (v1.x behavior; default when no kind argument is present). Classifies as `breaking`, `additive`, `patch`, or `unchanged`. |
| `coverage` | Per-spec AC delta between two `coverage --json` snapshots. Useful for tracking coverage drift across CI runs. |

Future cycles add more kinds (e.g., `ingest`, `check`) under the same `specter diff <kind>` grammar. New diffable artifacts MUST NOT introduce a per-subcommand `--diff` flag. They land as kinds here.

**Options:**

| Option | Default | Description |
|--------|---------|-------------|
| `--exit-code` | false | **Spec diff only**; `diff coverage` does not register the flag and rejects it. Exit with code 10 when the change is breaking. Without it `diff` always exits 0, because it is a diagnostic surface rather than a gate. Code 10 is in the orchestration band; see [EXIT_CODES.md](EXIT_CODES.md). |

**spec kind, change classes:**

| Class | Meaning |
|-------|---------|
| `breaking` | Removing an AC or constraint, changing the spec tier or effective constraint enforcement, or changing an AC's `inputs`, `expected_output`, `error_cases`, `references_constraints`, `priority` or `approval_gate` requires a MAJOR version bump. |
| `additive` | Adding an AC or constraint requires a MINOR version bump. |
| `patch` | Description edits and changes between an omitted default and the same explicit severity count as a PATCH. |
| `unchanged` | No changes detected. |

Breaking changes take precedence. Stricter and weaker policies both trigger
exit 10 with `--exit-code`. Without the flag, a successful comparison exits 0.

When a constraint omits `enforcement`, tiers 1, 2 and 3 default to `error`,
`warning` and `info`, respectively. At tier 2, setting an omitted value to
`warning` alone is a patch. Setting it to `error` or `info` is breaking.

**A criterion changes in two ways and the report says which.** When the
description changed, the line shows the transition. When only the contract
changed, the description is identical on both sides, so the line names the
fields that differ instead:

```
  ~AC-01: expected_output changed (description unchanged)
  ~AC-02: old wording → new wording (also priority, approval_gate)
```

**Example, spec kind:**

```
$ specter diff specs/auth.spec.yaml@HEAD~3 specs/auth.spec.yaml

spec spec-auth 1.0.0 → 1.1.0 [additive]

  +AC-05: Returns 401 when token is expired
  ~C-02: MUST require 8-character passwords → MUST require 12-character passwords

$ specter diff specs/auth.spec.yaml specs/auth.spec.yaml
spec spec-auth 1.1.0 → 1.1.0: no changes
```

**Example, coverage kind:**

```
$ specter coverage --json > baseline.json   # later, after changes:
$ specter coverage --json > current.json
$ specter diff coverage baseline.json current.json

+spec spec-new-feature
+spec-auth/AC-05
-spec-auth/AC-03
~spec-auth coverage_pct: 80.0 → 90.0 (passes_threshold: true → true)
```

Without `--exit-code`, exit is 0 for both kinds: `diff` is a diagnostic surface by default. With the flag, a breaking spec change exits 10. See [EXIT_CODES.md](EXIT_CODES.md).

---

### `specter classify`

Use `specter classify BASE..HEAD` to list the files a push changes or to keep
implementation changes out of a test-only phase. Pass exactly one range with
two explicit ends. Each end must resolve to a commit. Specter compares the two
committed trees directly, even when their histories diverge. Staged and
unstaged edits have no effect. A deletion uses the old path. A rename counts
as a deletion at the old path and an addition at the new path, so the two
paths can land in different buckets.

| Option | Default | Description |
|--------|---------|-------------|
| `--forbid <buckets>` | none | Select a comma-separated list from `test`, `spec`, `doc`, `implementation` and `other`. A nonempty selected bucket triggers exit 11 when all file comparisons succeed. |
| `--json` | off | Write the report as JSON. |

#### Reading the report

Text lists `test`, `spec`, `doc`, `implementation` and `other` in that order.
The first four use the pre-push hook's rules. For example,
`calc_test.go` is a test, `calc.spec.yaml` is a spec, and `README.md` is a
doc. A new or deleted `calc.go` counts as implementation. A path outside the
four categories, such as `go.mod`, goes in `other`. For a modified Go
implementation file, Specter compares the committed versions after canonical
formatting. If they match, the path goes in the separate `formatting_only`
list. A whitespace edit to Python implementation code stays in `implementation`.

JSON stdout holds one document. Read each bucket by name. Clients can ignore
new fields on report rows.

| Field | Contents |
|-------|----------|
| `buckets` | An object with all five keys. Each value has a `files` array of repository-relative paths in ascending byte order and a `count` equal to its length. An empty bucket has `count: 0` and `files: []`. |
| `formatting_only` | Paths in ascending byte order. Every changed path occurs exactly once across the five file lists and this array. |
| `forbidden_buckets` | Nonempty buckets selected by `--forbid`, in text bucket order. Read their paths from `buckets`. Repeated names count once. |
| `compare_failures` | One row per failed file comparison, with `path` and `reason`, sorted by path in ascending byte order. The path also appears in `buckets.implementation.files`. |

All three top-level arrays are present even when empty. Repeating a run with
the same range, flags and repository state produces byte-identical stdout in
the chosen format. Selecting buckets leaves their counts and paths intact.
The hook ignores `other` and `formatting_only` when deciding whether to block
a push. An annotation change can let a push through the hook. It does not
clear a forbidden bucket in `classify`.

#### Checking a build phase

In a Git repository whose current commit has a parent, compare that commit
with its first parent. Resolve the tip once so both commands use the same pair.

```sh
head=$(git rev-parse --verify 'HEAD^{commit}') &&
base=$(git rev-parse --verify "${head}^1^{commit}") &&
specter classify "$base..$head"
```

To enforce a phase rule, pass the forbidden buckets and keep the JSON report
even when the command exits nonzero. For example, if the only change is
`var X = 1` to `var X = 2` in `example.go`, this prints the report and then
`classify exit 11`.

```sh
(
    status=0
    specter classify "$base..$head" --json --forbid implementation,other || status=$?
    printf 'classify exit %s\n' "$status" >&2
    exit "$status"
)
```

For that change, `buckets.implementation` has `count: 1` and
`files: ["example.go"]`. The `forbidden_buckets` array contains
`"implementation"`. If Specter cannot read or parse the modified file, it
finishes the other paths, reports the failure and exits 12 even if a forbidden
bucket contains a file. With all comparisons complete and no forbidden hits,
it exits 0. Both formats return the same codes.

For an existing remote ref, use the old remote commit as the base and the
pushed commit as the head. For a new branch, the hook uses the merge base of
the pushed commit and `origin/HEAD`. A driver reads the local commit ID from
the pre-push input line for that ref. For example, when pushing a new branch
named `topic`, use its tip even if a different branch is checked out.

```sh
if head=$(git rev-parse --verify 'refs/heads/topic^{commit}') &&
    base=$(git merge-base "$head" origin/HEAD); then
    specter classify "$base..$head"
fi
```

Skip the call when there is no merge base or the push deletes a branch. These
hook cases supply no pair of trees. A zero SHA cannot serve as an endpoint.

#### Refusals before classification

Bad range or selector syntax exits 1 with stop kind `invalid_flag`. Examples
include `HEAD...HEAD`, an omitted end, multiple ranges, an empty or unknown
selector, and `--forbid formatting_only`. Only buckets can be forbidden.

An unresolved commit, a range Git cannot list, or a listed path with invalid
UTF-8 exits 1 with stop kind `unmet_precondition`. One invalid path refuses
the whole range. Stderr and the decoded JSON `stop_reason.message` name
every invalid path in escaped ASCII. Names that differ by a raw byte such as
`0xfe` or `0xff` remain distinct. This rule applies only to `classify`. The
hook still permits a push that changes only files in `other`.

On these refusals stderr names the cause and text stdout is empty. With
`--json`, stdout holds one stop document with `entries: []`, a zeroed
`summary`, `spec_candidates_count: 0` and `stop_reason` with `kind` and
`message`. It omits the four report fields. To see a measured empty range,
run `specter classify HEAD..HEAD --json` in a repository with a commit. It
exits 0 and returns all five empty buckets.

---

### `specter ingest`

Convert CI-native test output (Jest JSON, JUnit XML, `go test -json`) into `.specter-results.json`, the file `specter coverage --strict` reads to demote annotated-but-failing ACs. Added in v0.10.

**Synopsis:**

```
specter ingest [--junit <path>] [--jest-json <path>] [--go-test <path>] [--stream <name>] [--output <path>] [--verbose] [--json]
specter ingest --merge <path> [--merge <path>...] [--output <path>] [--json]
```

Pass one or more runner files with `--junit`, `--jest-json` or `--go-test`, or pass results files with `--merge`. All four flags accept repeated paths and glob patterns. Quote each glob to let Specter expand it.

**Options:**

| Option | Default | Description |
|--------|---------|-------------|
| `--junit <path>` | none | JUnit XML file (vitest, jest, pytest, playwright). Accepts glob patterns; may be repeated. |
| `--jest-json <path>` | none | Native Jest 30 JSON up to 16 MiB per report. Accepts repeated paths and globs. |
| `--go-test <path>` | none | Newline-delimited JSON from `go test -json`. Accepts glob patterns; may be repeated. |
| `--json` | off | Write the contribution report to stdout as JSON. |
| `--output <path>` | `.specter-results.json` | Where to write the merged results. |
| `--verbose` | none | Emit one stderr line per dropped testcase (testcases without a recognizable `(spec_id, ac_id)` annotation). Successful runner ingestion prints the summary even without this flag. |
| `--stream <name>` | none | Label every entry this run produces with a stream name, and record what the run observed in a top-level `streams` block. Any non-empty name is valid; an empty one is refused. Omit the flag for an unlabeled file, which reads as the `default` stream and is byte-identical to what earlier versions wrote. |
| `--merge <path>` | none | Build the output from the named results files alone. May be repeated. Cannot be combined with `--junit`, `--jest-json`, `--go-test` or `--stream`. |

**Native Jest input.** Use Jest 30 (tested with 30.5.2). This Bash example
assumes the project runs Jest through npm test and uses the default results
path in a clean CI workspace. A failed test still counts as evidence. Keep
the runner exit even when ingest succeeds.

```bash
set -eu
out=$(mktemp -d)
runner=0
npm test -- --json --outputFile="$out/jest.json" || runner=$?
ingest=0
specter ingest --jest-json "$out/jest.json" --json || ingest=$?
if [ "$runner" -ne 0 ]; then exit "$runner"; fi
if [ "$ingest" -ne 0 ]; then exit "$ingest"; fi
specter coverage --strict
```

Jest writes the input file. Specter's `--json` prints the contribution report.
An assertion title takes precedence over its enclosing suite names. Pending,
skipped, disabled and todo assertions count as skipped. A failed assertion
wins over a pass for the same pair in the same stream. A runtime suite error
or interrupted report stops ingestion. Never use an old results file after
an error. The report alone cannot identify the tested revision.

Existing JUnit users can keep `--junit`. Specter's own release gate still
requires a fresh `vscode-extension/junit.xml` from its Jest reporter. It
checks that report independently before accepting evidence. Keep the reporter
for that workflow.

**`--stream` and `--merge` are how a project splits evidence across jobs.** One
invocation writes one stream, because a CI job knows its own name and nothing
about its siblings, and `--merge` combines the files those jobs produced.

`--merge` does not read the existing output first, and that is the whole
difference from repeating `--junit`. Repeating a runner flag accumulates, which
is right when one run assembles one stream from several files. Accumulating
across runs is wrong: a criterion that passed in the previous run and produced
no entry in this one would keep its stale passing entry. So a stream re-run
replaces that stream rather than layering on top of it.

In runner mode, `--stream NAME` writes a `streams` row in the results file
even when extraction finds nothing. Merge carries forward the rows its inputs
declare. With
`--json`, every runner input reports `zero_test_event_packages` on stdout,
even in an unlabeled run. This counts Go packages for which the runner
reported a terminal package event and no test events. JUnit and Jest inputs report
zero. A nonzero count can mean a build failed, all tests were filtered out,
or the package had no tests.

**JSON output**

After writing the results file, `--json` replaces the `Wrote N result entries`
line on stdout with one document. A successful run exits 0. Its report has
`ok: true`, the producer `mode`, the `output_file` path and `entries_written`.
The last field counts entries in the written file. Adding `--json` preserves
the results-file bytes and stderr, including warnings and `--verbose` lines.
Clients should allow additional fields on rows.

If writing the text line or JSON report to stdout returns an error, ingest
prints the write error on stderr and exits 1. The selected results file has
already been written and keeps its contents.

In **runner** mode, `inputs` has one row per file occurrence. It keeps
argument order and expands each glob in place. Each row gives the expanded
`file`, its `kind` (`junit`, `jest-json` or `go-test`) and these counts:

| Field | What it counts |
|-------|----------------|
| `scanned` | Jest assertions, JUnit test cases or completed Go tests in this input. |
| `extracted` | Distinct `(spec_id, ac_id)` pairs selected from this input. |
| `dropped` | Scanned cases that supplied no pair. |

The `extracted_tests` and `dropped_tests` arrays give the original names in
parser order. A case supplying two pairs has one name. Two cases with the same
name appear twice. An empty list is `[]`. The top-level `totals` holds the
same three counts as the stderr summary. Its `extracted` counts distinct
pairs across all inputs, so adding the per-file counts can give a larger
number. With `--stream NAME`, `streams` contains one row with that name, the
run's counts, both name lists in input order, and the sum of the zero-event
package counts. Without a stream name, the report has `streams: []`.

In **merge** mode, `input_files` lists every results-file occurrence, including
repeated paths and files with no entries. The `streams` rows are sorted by
`name`. Each row gives its surviving `entries_written` and its `sources`
in input order. A file is a source if it declares that stream or supplies an
entry for it. Unlabeled entries belong to `default`. A stream that ran and
declared zero results still has a row.

Each source gives its `file`. Its `counts_recorded` is true when that file
declares a row for the stream. The stream's `recorded_counts` sums
`scanned`, `extracted` and `zero_test_event_packages` from those rows.
A missing count contributes zero. A repeated file counts each time.
If no source declares a row for the stream, `recorded_counts` is `null`. Merge inputs do not store dropped counts or
runner names, so `dropped`, `extracted_tests` and `dropped_tests` are
`null` on each stream row. The top-level `totals` object has `null` for all
three counts because merge did not scan runner files.

For example, run these commands in an empty directory:

```sh
printf '%s\n' '<testsuite><testcase name="parcel/AC-01"/></testsuite>' > unit.xml
specter ingest --junit unit.xml --stream ci --output ci.json --json
specter ingest --merge ci.json --merge ci.json --output merged.json --json
```

The runner reports one scanned case and one extracted pair. The merge lists
`ci.json` twice. Its `ci` row has `recorded_counts.extracted` equal to 2 and
`entries_written` equal to 1 because both inputs supplied the same pair.

**Refusals.** After flag parsing, a refused run exits 1 and writes the diagnostic
to stderr. With `--json`, stdout carries the shared stop document: `entries: []`,
a zeroed coverage `summary`, `spec_candidates_count: 0` and `stop_reason`.
Read `stop_reason.kind` for the category and `stop_reason.message` for the cause.
Missing input flags, conflicting flags, an empty stream name or a malformed
glob give `invalid_flag`. An unmatched glob, a missing or unreadable input,
invalid Jest JSON, malformed JUnit XML or merge JSON, or an oversized merge input gives
`unmet_precondition`. A refused merge or a failed results-file write also gives
`unmet_precondition`. The Go reader skips malformed JSON lines. For example,
`specter ingest --json` exits 1 with `invalid_flag`. If validation refuses
a prospective merge, an existing output file keeps its original bytes.

**Diagnostics.** Successful runner ingestion writes this line to stderr:

```
Scanned N test cases; extracted M (spec_id, ac_id) pairs; dropped K with no runner-visible annotation.
```

Merge instead reports how many files it read, how many result entries it
wrote and how many streams the merged block declares.

When a run reads two or more runner files without `--stream`, it prints one
warning after the summary for each file that supplied zero results. Warnings
follow flag order, with each glob expanded in place. For example:

```text
warn: input "unit.jsonl" scanned 2 test cases; extracted 0 results
```

A count of zero means the file supplied no test cases. A positive count means
ingest found test cases but extracted no criterion pairs from them.

A Go test is interrupted when the runner reports that it started but never
reports pass, fail or skip before the end of its input file. This happens when
the package times out, a goroutine panics outside the test, the test calls
`os.Exit`, or the file is cut short. Ingest records each interrupted test as
`errored` for the criteria its name and output select, so a passing sibling
for the same criterion cannot leave that criterion passed. An interrupted test
counts once as scanned, and as dropped when it selects no pair. For each one,
ingest writes a warning after the summary and any per-input warnings:

```text
warn: test "TestCases/demo-spec/AC-01/problem" in package "example.com/repro" started but did not finish; counted as errored
```

The warnings and the errored results do not change the exit code. JUnit input
is unaffected.

If tests use annotations only in source comments, ingest needs the runner to emit them in its output. See the explainer's Conventions A (test title) and B (runtime `t.Log`) for migrating.

**Annotation extraction:**

Each test needs a discoverable `(spec_id, ac_id)` pair to contribute a result. Sources in order of preference:

1. **Test name.** `spec-id/AC-NN` or `spec-id:AC-NN` embedded in the test case name.
2. **Classname.** same pattern, parsed from the JUnit `classname` attribute.
3. **Test body.** `// @spec <id>` and `// @ac <AC-id>` comments surfaced via `system-out` (JUnit) or `output`-action lines (go test -json).

**Status mapping:**

| Source | Maps to |
|--------|---------|
| JUnit `<testcase>` with no children | `passed` |
| JUnit `<failure>` child | `failed` |
| JUnit `<skipped>` child | `skipped` |
| JUnit `<error>` child | `errored` |
| go test `{"Action":"pass"}` | `passed` |
| go test `{"Action":"fail"}` | `failed` |
| go test `{"Action":"skip"}` | `skipped` |

**Worst-status rule:** when the same `(spec_id, ac_id)` is hit by multiple tests, the emitted entry uses the worst observed status: `errored > failed > skipped > passed`. One failing test is sufficient to demote an AC.

**Example (CI):**

```yaml
# run tests, emit JUnit
- run: pytest --junitxml=test-results/pytest.xml
- run: vitest run --reporter=junit > test-results/vitest.xml

# ingest, then gate
- run: specter ingest --junit 'test-results/*.xml' --output .specter-results.json
- run: specter coverage --strict
```

**Example (local):**

```bash
$ go test -json ./... > /tmp/go-test.json
$ specter ingest --go-test /tmp/go-test.json
Wrote 34 result entries to .specter-results.json

$ specter coverage --strict
Spec Coverage Report — 15 specs · 99% avg coverage
  Tier 1: 4/4 passing (100%)
  Tier 2: 9/9 passing (100%)
  Tier 3: 2/2 passing (100%)
...
```

Pairs with `specter coverage --strict`. Without `ingest`, `--strict` fails with `strictness "threshold" requires .specter-results.json — run 'specter ingest' first, or use --strictness annotation for structural coverage`.

---

## The `specter.yaml` Manifest

An optional `specter.yaml` file at the project root configures discovery, thresholds, and settings. Specter searches upward from the current directory to find it.

```yaml
schema_version: 1
system:
  name: my-project

domains:
  default:
    description: Default domain for my-project specs
    specs:
      - user-create

settings:
  specs_dir: specs
  strict: false
  warn_on_draft: false
  # Declare ONE of these two. A manifest carrying both warns on every run,
  # because settings.annotation takes precedence and settings.strictness is
  # then ignored. See the note below the example.
  annotation:
    permissive: false
  tests_glob:
    - "**/*_test.go"
    - "**/*.test.ts"
  coverage:
    tier1: 100
    tier2: 80
    tier3: 50
  exclude:
    - node_modules
    - dist
    - .git
    - vendor
```

### `settings.annotation`

Added in v0.15.0. A block carrying one sub-key.

| Key | Type | Default | Meaning |
|---|---|---|---|
| `permissive` | bool | `false` | Warns where the same configuration would otherwise fail |

Declaring the block is what matters, not its contents. `annotation: {}` and a
bare `annotation:` both count as declared and both set `permissive` to `false`.
A manifest carrying no `annotation` key behaves exactly as it did in v0.14.

**`settings.annotation` and `settings.strictness` cannot both govern.** When a
manifest declares both, the `annotation` block takes precedence and `check`,
`coverage` and `sync` each write a warning to stderr naming the ignored
`settings.strictness`. The exit code is not changed by the warning.

**`settings.annotation.scope` is not accepted.** `docs/ssrb/SSRB-104.md` names
`scope: test | all` in its target shape, and only test scope is implemented, so
the key is rejected with a message that says so rather than reading as a typo.
Annotation scope is test-only.

### Tier: what governs, and what is deprecated

**The tier declared in the `.spec.yaml` file governs.** It sets the coverage
threshold the spec is held to, the severity of its orphan constraints, and the
tier reported by `coverage --json`. Nothing resolves or overrides it.

| Field | State |
|---|---|
| `spec.tier` | **Authoritative.** Required, one of 1, 2, 3 |
| `domains.<name>.tier` | A **checked assertion**. It declares the risk level the domain asserts, and a spec listed in that domain whose tier disagrees produces a `domain_tier_conflict` warning. It does not change the spec's tier |
| `system.tier` | **Deprecated.** Warns on every run, has no effect, removed at v1.0.0 |
| `settings.tier_overrides` | **Deprecated.** Warns on every run, resolves no tier, removed at v1.0.0. Its value is still compared: one that disagrees with a spec's declared `tier:` produces a `tier_conflict`, which `--strict` promotes to an error. A matching value produces only the deprecation line and exits 0. The `tier_conflict` warning it produces now states that the declared tier governs |
| `registry` | **Retired.** The key is still accepted so an existing manifest parses, and its value is discarded. Removed at v1.0.0 |

A manifest declaring a deprecated key gets one stderr line per key. The warning
changes no exit code.

Both `tier_conflict` and `domain_tier_conflict` appear in `specter check --json`
as well as in the text output, with the same warning count in both.

**What changed in v0.15.0.** `system.tier`, `domains.<name>.tier` and
`settings.tier_overrides` were previously validated, range-checked, and read by
nothing, so an operator who set one got silence. `settings.tier_overrides` was
worse than silent: its warning ended `using override (N)` while nothing applied
the override. Decisions in `docs/ssrb/SSRB-105.md` and `docs/ssrb/SSRB-106.md`.

---

## `.specterignore` File

An optional `.specterignore` file in the project root controls which paths are skipped during spec discovery. Follows `.gitignore` conventions.

```
# Ignore test fixtures
testdata/

# Ignore generated specs
specs/generated/
```

---

## Exit Codes

**[EXIT_CODES.md](EXIT_CODES.md) is the allocation authority.** It lists every
code, which command emits it, the condition, and its stability. No command may
emit a code that is not allocated there.

The command sections above explain how to interpret each verdict.
