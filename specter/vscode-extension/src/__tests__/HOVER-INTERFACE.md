# Hover verdict test interface

This note is for whoever implements spec-vscode C-38. You will not see the
test source. This note says what the tests stub, what they send, and how they
read results. It does not say how to build the fix.

## Scope

| Tests | File | Criteria |
| --- | --- | --- |
| Contract tests | `hoverVerdictContract.test.ts` | AC-98 to AC-103 |
| Helper tests | `annotationHoverIndex.test.ts` | AC-88, AC-89, AC-90 |
| Helper tests | `annotations.test.ts` | AC-09 |
| Helper tests | `navigation.test.ts` | AC-06 |
| Helper tests | `coverage.test.ts` | AC-32 |

The contract tests use the stand-ins of `specIndexHarness.ts`.
`SPEC-INDEX-INTERFACE.md` describes those stand-ins. Read it first. This note
repeats the rules C-38 depends on and lists what was added. The workspaces
and reports are in `hoverFixtures.ts`.

The contract is spec-vscode 10.0.2. The 46 tests of
`specIndexContract.test.ts` are unchanged and must still pass.

## Terms

- Verdict: one of the strings `covered`, `uncovered` and `not measured`.
- Peer: a test file, other than the hovered file, that the hover cites.
- Evidence: what the extension knows about which listed test file references
  which spec and criterion.
- Open folder: a workspace folder. Manifest directory: the directory of the
  manifest, where that folder's CLI runs. In the one-folder tests they are the
  same directory. In a service folder the manifest directory is one level
  above the open folder.

## Helper inputs

The helper tests call three exported helpers. Each call goes through a cast
to the signature below. A helper with another signature still compiles, and
fails on its results.

### `buildAnnotationHover`

```ts
buildAnnotationHover(
  index: SpecIndex,
  specID: string,
  acID: string,
  ctx: { verdict: 'covered' | 'uncovered' | 'not measured'; coveredByFiles: string[] },
): HoverResult
```

`verdict` is new. `coveredByFiles` keeps its name and now holds the peer
files, in the order to list them. The tests never leave `verdict` out.

Expected contents. `HEAD` stands for the first line the helper writes
today: `**AC-01**`, a space, the character U+2014, a space, and the criterion
description.

| `verdict` | `coveredByFiles` | `contents` |
| --- | --- | --- |
| `uncovered` | `[]` | `HEAD`, blank line, `Status: **uncovered**` |
| `covered` | two paths | `HEAD`, blank line, `Status: **covered**`, blank line, `Also covered by:`, and one `  - <path>` line per path |
| `covered` | `[]` | `HEAD`, blank line, `Status: **covered**` |
| `not measured` | `[]` | `HEAD`, blank line, `Status: **not measured**` |

Lines are joined with `\n`. There is no trailing newline. An absent own spec entry or an absent
criterion gives exactly `{contents: ''}` for every verdict.

### `buildConstraintHover`

```ts
buildConstraintHover(
  index: SpecIndex,
  specID: string,
  constraintID: string,
  ctx: { coveredACIDs: string[]; uncoveredACIDs: string[] },
): HoverResult
```

`uncoveredACIDs` is new. The helper tests pass `['AC-01']` and `['AC-02']`
and expect the lines `  - AC-01 (covered)` and `  - AC-02 (uncovered)`. No
helper test passes a criterion that is in neither list. The contract tests
require `  - AC-01 (not measured)` for that case, through the registered
provider.

### `resolveCoveringFiles`

```ts
resolveCoveringFiles(
  report: CoverageReport | null,
  evidence: Array<{ file: string; specID: string; acIDs: string[] }>,
  specID: string,
  acID: string,
  currentFile: string,
  normalize?: (p: string) => string,
): string[]
```

`evidence` is new, second, and required. `normalize` stays optional and
last. This is the order in which AC-90 names the inputs. No test calls the
old form, which had `specID` second.

One evidence record says that `file` holds annotations that the CLI's
coverage would attribute to `specID`, with the criterion IDs in `acIDs`. A
file that selects a spec and annotates no criterion has a record with an
empty `acIDs`. A file has one record per spec it selects.

The helper tests expect the files of the report entry's `testFiles`, in that
order, that meet both of these: the file is not `currentFile`; and a record
names the file, `specID` and `acID`. There is no unfiltered result. With an
empty `evidence` the result is `[]`. With a null report, or a report that
has no entry for the spec, the result is `[]`.

The helper tests do not fix what the helper returns for a criterion that
the entry does not list in `coveredACs` and that a record does name. No
helper test makes that call. Wherever a helper test expects a file, the
criterion is in `coveredACs`. The one call for an uncovered criterion is
hover_b of AC-32, and no record names that criterion. No helper test passes
`uncovered` or `not measured` to `buildAnnotationHover` with a file in
`coveredByFiles`.

The rule for that case is fixed at the hover, by the contract tests:

- The hover shows no peer list unless the owning folder's current report
  reads the criterion covered. C-38 says: "An uncovered or unmeasured
  criterion shows no peer list." The refusal step of AC-101 and the first
  hover of "AC-103, a verdict that turns covered" check this while the
  published evidence holds a peer.
- While a refresh is unpublished, the listed files and their references
  come from the published evidence. That holds even when the report
  published with that evidence read the criterion uncovered. The held hover
  of "AC-103, a verdict that turns covered" checks this. It must read
  covered and cite `b.test.ts`.

So a peer list that is left out because an earlier report read the
criterion uncovered fails the contract tests. The tests do not fix which
report the provider hands the helper, or whether the covered check sits in
the helper or in the provider. They fix the hover.

The helper does not decide the verdict. The tests read the verdict from the
report entry and pass it to `buildAnnotationHover` on its own.

AC-90 passes this evidence:

```ts
[
  { file: '/tests/other.test.ts', specID: 'constructor', acIDs: ['AC-01'] },
  { file: '/tests/current.test.ts', specID: 'alpha', acIDs: [] },
  { file: '/tests/current.test.ts', specID: 'constructor', acIDs: ['AC-01'] },
]
```

With the `constructor` entry of AC-90, `currentFile`
`/tests/current.test.ts` and `path.resolve`, the result must be
`['/tests/other.test.ts']`.

### AC-32

The AC-32 tests use spec `payment-create-intent`, with `coveredACs`
`['AC-01', 'AC-03']`, `uncoveredACs` `['AC-02']` and three `testFiles`, in
the order of the table below. The entry is tier 1 with threshold 100. The
tests pass no `normalize`.

| File | Evidence record for the spec |
| --- | --- |
| `src/payments/create_test.ts` | `acIDs: ['AC-01']` |
| `src/integration/payment_test.ts` | `acIDs: ['AC-01']` |
| `src/payments/refund_test.ts` | `acIDs: ['AC-03']` |

Each test calls `resolveCoveringFiles`, reads the verdict from the entry,
and passes both to `buildAnnotationHover` with an index that holds the three
criteria.

| Case | `acID`, `currentFile` | Files | Hover lines |
| --- | --- | --- | --- |
| hover_a | AC-01, `create_test.ts` | `[src/integration/payment_test.ts]` | `Status: **covered**` and `  - src/integration/payment_test.ts`. No line for `refund_test.ts`. |
| hover_b | AC-02, `create_test.ts` | `[]` | `Status: **uncovered**`. No `Also covered by:` line. |
| hover_c | AC-03, `refund_test.ts` | `[]` | `Status: **covered**`. No `Also covered by:` line. |
| Empty evidence | AC-01, `create_test.ts`, evidence `[]` | `[]` | `Status: **covered**`. No `Also covered by:` line. |

No evidence record names AC-02. So the empty list of hover_b follows from
the evidence, whatever the helper does with `coveredACs`.

Two controls remain. With a null report the result is `[]`, while the same
call with the report and `currentFile` `anything` gives both AC-01 files, in
`testFiles` order: `create_test.ts`, then `payment_test.ts`. For
a spec the report lacks the result is `[]`, even with a record for that spec.

### Other helper test inputs

- AC-88 calls `buildAnnotationHover` with the spec IDs `constructor`,
  `toString`, `__proto__` and `missing` on an empty index, and with
  `constructor` and `missing` on an index whose entry is inherited. Each call
  passes `{verdict: 'uncovered', coveredByFiles: []}`. No call may throw, and
  each must return exactly `{contents: ''}`.
- AC-90's report entry for `constructor` is tier 1 with threshold 100,
  `coveredACs` `['AC-01']`, `uncoveredACs` `[]` and `testFiles`
  `['/tests/current.test.ts', '/tests/other.test.ts']`. The verdict read
  from it is `covered`. With an index that lacks `constructor` the hover is
  exactly `{contents: ''}`. With an own `constructor` entry the contents are
  `HEAD`, blank line, `Status: **covered**`, blank line, `Also covered by:`,
  `  - /tests/other.test.ts`.
- AC-09 passes the peer paths `src/payments/create_test.go` and
  `src/integration/payment_test.go` and expects each in the contents. It
  expects the whole lines `Status: **covered**` and `Status: **uncovered**`.
- AC-06 still expects the constraint description, the text
  `No AC references this constraint.` for an unreferenced constraint, and
  empty contents for an unknown spec or constraint.

Only the three helpers above are called through a cast. The same files call
`buildACCompletions` and `findNearestSpecAnnotation` directly. The helper
tests also build `SpecEntry`, `SpecIndex`, `SpecCoverageEntry` and
`CoverageReport` values directly. So a new required parameter on those
functions, or a new required field on those types, stops those files from
compiling.

## What runs for real

- `activate()` and everything it calls in `extension.ts`.
- `SpecterClient`: its arguments, its queue, its JSON reading and its key
  conversion.
- Manifest discovery through `resolveManifestPath`.

`planBinaryResolution` is replaced. The CLI resolves to
`/opt/specter/bin/specter`. Each test loads a fresh copy of the extension.

## The CLI seam

The tests replace `child_process.execFile`. The stand-in answers on a later
turn of the event loop.

| Request | Answer |
| --- | --- |
| `coverage` with `--json` | The report scripted for `cwd`. Other flags are ignored. |
| `parse` with `--json` and one file | The answer scripted for that file. |
| `check` with `--json` | `diagnostics: null` and a zero `summary`, exit 0. |
| `diff ...` | Empty stdout, one line on stderr, exit 1, as outside a git repository. |

A report with a failing threshold, and a refusal, exit 1 with the document on
stdout, as the real CLI does. That applies to AC-98, to the start of AC-101
and AC-102, to each uncovered report of AC-100, and to every report that
lists `other` or `extra`. It also applies to the first report of "AC-103, a
verdict that turns covered".

### Unrecognized requests

Each of these is recorded, and the test then fails with the request text. An
`execFile` request fails as a spawn error with code `ESTANDIN`. An
`execFileSync` call throws a plain error.

- any binary other than `/opt/specter/bin/specter`
- any `execFileSync` call
- a request with no `cwd`
- `coverage` in a directory with no scripted report
- `parse` of a file with no scripted answer
- any other command

No test file has a `parse` answer. Only spec files do. So a `parse` of a test
file is unrecognized.

### Overlap rule

Two CLI processes must never be live in one directory at once (C-04). The
stand-in records each such start, and a test with one record fails. A held
request counts as live.

### Reports

A scripted report has the shape the real CLI writes for
`coverage --json --strictness annotation`. Each entry holds `spec_id`,
`tier`, `total_acs`, `covered_acs`, `uncovered_acs`, `no_test_acs`,
`coverage_pct`, `threshold`, `passes_threshold`, `test_files` and
`spec_file`. The tables below give `covered_acs`, `uncovered_acs` and
`test_files`. The rest follows from them:

- `total_acs` is the count of both lists.
- `no_test_acs` equals `uncovered_acs`.
- `coverage_pct` is the rounded share of covered criteria, or 0 with none.
- `threshold` is 80. Every spec here is tier 2.
- An entry with no covering file has `test_files: []`.
- `passes_threshold` is `coverage_pct >= threshold`.

`test_files` and `spec_file` are relative to the manifest directory. The document
also holds `summary` and `spec_candidates_count`, and no `stop_reason`.

Two reports differ from these rules, as the real CLI does:

- The two reports of "AC-103, a verdict that turns covered" are for a tier 1
  spec. `threshold` is 100. In the first one AC-01 is in `uncovered_acs` and
  `no_test_acs` is `[]`, because the criterion has annotations and a failing
  recorded result.
- The empty report of "Superseded by an empty measurement" has
  `entries: null`, not `entries: []`. Its `summary` is all zeros and
  `spec_candidates_count` is 0. It has no `stop_reason`, so it is a completed
  measurement.

The refusal of AC-101 is `entries: []`, a zero `summary`, and `stop_reason`
with `kind` `manifest_error`. The failed run of AC-101 is a spawn failure
with `EACCES`, so the client rejects.

### Check against the real CLI

Each workspace was written to a real directory once and measured with the
CLI built from this repository, version 0.15.3. The scripted document was
compared with the output as JSON text.

| Workspace | Exit | Result |
| --- | --- | --- |
| AC-98 | 1 | Identical. |
| AC-99, both entries | 0 | Identical. `f.test.ts` was readable in that run. |
| AC-100, A first: evidence file annotated | 0 | Identical. |
| AC-100, B first: evidence file plain | 1 | Identical. |
| AC-100, A second: evidence file plain | 1 | Identical. |
| AC-100, B second: evidence file annotated | 0 | Identical. |
| AC-101 and AC-102, start | 1 | Identical. |
| AC-102, after the refresh | 0 | Identical. |
| AC-103, start and after the change | 0 | Identical. |
| Superseded build, older and newer | 1, 0 | Identical. |
| Replaced folder B, old and new, with and without `extra` | 1 with `extra`, 0 without | Identical. |
| A verdict that turns covered, recorded result failing | 1 | Identical. |
| A verdict that turns covered, recorded result passing | 0 | Identical. |
| Superseded by an empty measurement, `specs_dir: moved` | 0 | Identical. `entries` is `null`. |

Exit 1 is the threshold miss. The report is on stdout and has no
`stop_reason`.

The `parse --json` documents were compared the same way and were identical.
That includes the tier 1 spec file, and the `payments` spec file of AC-101
parsed by its absolute path while the manifest names `moved`.

`coverageDocument([])` writes `entries: []`. For the workspace with
`specs_dir: moved` that text is not what the CLI writes, so the tests here
do not use it for the empty measurement.

The AC-99 files were also measured one test file at a time. The CLI
attributed them as the expected peer lists assume:

| File alone | `payments` covered | `refunds` covered |
| --- | --- | --- |
| `a`, `b`, `f` | `[AC-01]` | `[]` |
| `c` | `[AC-03]` | `[]` |
| `d` | `[AC-03]` | `[AC-01]` |
| `e` | `[AC-02]` | `[]` |
| `g` | `[AC-011]` | `[]` |
| `h` | `[AC-01, AC-02]` | `[]`, and `refunds` lists no test file |
| `i` | `[]`, and `payments` lists `i.test.ts` | `[]` |

## The file seam

An in-memory tree is laid over `fs`. A path is served from it when its first
segment is the first segment of a file the tree holds at that moment. In
these tests that means paths under `/work`, `/A`, `/B` and `/anchor`. Only a
string path is served. A `Buffer` or `URL` path goes to the real disk.

| Entry point | Behavior for a path of the tree |
| --- | --- |
| `fs.existsSync`, `fs.statSync`, `fs.accessSync` | Served. |
| `fs.readFileSync` | Served and counted. |
| `fs.readFile` with a callback | Served and counted. |
| `fs.promises.readFile` | Served and counted. |
| `vscode.workspace.fs.readFile` | Served and counted. |
| `fs.openSync`, `fs.open`, `fs.promises.open`, `fs.createReadStream` | Counted, then passed to the real disk, where the path does not exist. |

No other `fs` function is laid over the tree: not `readdirSync`, `lstatSync`,
`realpathSync`, the callback `stat` and `access`, or any other member of
`fs.promises`. `statSync` returns `isFile`, `isDirectory`, `isSymbolicLink`
and `size` only, with no modification time. `vscode.workspace.fs` has
`readFile` only, and it returns a `Buffer`.

Reach these through the `fs` module. The stand-in does not replace the
`fs/promises` module or `node:fs`. A read through those sees the real disk
and finds nothing. The host stand-in has no `workspace.openTextDocument`.

Read test files through one of the four served entry points. Read spec
content through `parse --json`, as C-37 requires.

### The unreadable file

`f.test.ts` in AC-99 is on the in-memory disk with real content. Every read
of it fails:

- `fs.readFileSync`, `fs.readFile` and `fs.promises.readFile` fail with an
  error whose `code` is `EACCES`.
- `vscode.workspace.fs.readFile` rejects with a plain error whose message
  starts with `NoPermissions`. It has no `code`.
- `fs.existsSync` returns true and `fs.statSync` reports a file.
- `fs.accessSync` succeeds without a mode and fails with `EACCES` for
  `R_OK`.

### Held reads

A test can hold the next read of one file. The rule:

- Only an asynchronous read can be held: `fs.readFile`,
  `fs.promises.readFile` or `vscode.workspace.fs.readFile`.
  `fs.readFileSync` returns at once and does not use up the hold.
- The outcome is fixed when the product asks: the text the file held then,
  or the failure. It reaches the product when the test releases the read.
- A hold that no read arrived for can be dropped. A later read of the file
  is then answered as usual.
- A hold matches the exact path string. It takes the next asynchronous read
  of that path by any code, not only by the old folder instance.
- A held read is counted when it arrives. "Wait for quiet" looks at CLI
  requests only, so a held read does not delay it.

In the two folder tests the held file is
`/B/service/checks/old-peer.test.ts`. The new
B's reports do not list that file, and the hold is dropped before the new B's
measurement completes if no read arrived. So a new instance that reads only
the files its report lists never meets the hold. A new instance that reads
that file asynchronously anyway, before its first report, would wait until
the last step of the test.

A callback `fs.readFile` answers one turn of the event loop after the read
is let through. A missing file gives `ENOENT` from `fs` and a plain error
that starts with `EntryNotFound` from `vscode.workspace.fs.readFile`.

Two stale evidence tests use this. See "AC-103, stale evidence". Two of the
"Superseded by an empty measurement" tests hold a read of
`/work/project/b.test.ts` the same way.

### Counting

The stand-in keeps a list of every read the product attempts through a
counted entry point. A failed read is listed too. Paths are compared as
exact strings, and the tests count the absolute paths
`/work/project/a.test.ts` and `/work/project/b.test.ts`. The test reads
documents for its hovers another way, and those reads are not listed. One
AC-99 test reads `f.test.ts` once through `fs.readFileSync` to show that the
read fails. Nothing is counted in that test.

AC-102 counts around each hover request. It notes the number of CLI
requests and the number of reads of `a.test.ts` and `b.test.ts`. It awaits
the hover. It then waits until no new CLI request has come for ten turns of
the event loop. Both numbers must be unchanged. So a read or a CLI call that
a hover puts off to a later turn is counted against that hover.

Every CLI request counts, whatever its command.

The same test requires at least one read of `b.test.ts` before the first
hover, and at least one more by the end of the Run Sync. That shows the
counter sees the product's reads.

## The host seam

The `vscode` stand-in sends a hover request to every registered hover
provider whose selector matches the document. A request for a document that
no provider matches throws.

- Spec files have language `yaml` and end in `.spec.yaml`. Test files end in
  `.test.ts`.
- `getWorkspaceFolder` returns the open folder that contains the file.
- Run Sync is the registered `specter.runSync` command.
- A save calls every handler registered with `onDidSaveTextDocument`, with a
  document read from the in-memory disk.

Every contract test checks three things right after activation: no error
message was shown, at least one hover provider is registered, and every
directory with a scripted report has received a `coverage` request. In
AC-100 that holds with the manifest-less `/anchor/notes` open first.

After each test, `deactivate()` is called. It must not throw. Then the
unrecognized requests and the overlap records must both be empty.

After each action the tests wait for the handler's promise. Then they wait
until no answer is on its way and no new CLI request has come for ten turns
of the event loop.

## How results are read

A hover is read from its contents. Each part is a string or an object with
a string `value`. Empty parts are dropped, the rest are joined with a blank
line, and the text is split on `\n`.

| Value | How it is read |
| --- | --- |
| Status line | The first line that starts with `Status: `. It must equal `Status: **covered**`, `Status: **uncovered**` or `Status: **not measured**`. |
| Peer list | The lines after the first line that is exactly `Also covered by:`, while each has the form two spaces, `-`, one space, path. The list ends at the first line of another form. |
| No peer list | The hover text does not contain `Also covered by:`. |
| Constraint line | A whole line: `  - AC-01 (covered)`, `  - AC-01 (uncovered)` or `  - AC-01 (not measured)`. |
| No hover | Every matching provider returned nothing, or empty contents. |

A listed peer path names a file by the rule of AC-100: relative to the
manifest directory of the folder that owns the hovered file. Each listed
path is resolved against that directory, as `path.resolve` does. A relative
path and an absolute path that name the same file are equal. The resolved
files are compared as a set, so a file listed twice counts once.

For a hover in folder A, with `/A` as its manifest directory:

| Listed path | Resolves to | Result |
| --- | --- | --- |
| `service/checks/evidence.test.ts` | `/A/service/checks/evidence.test.ts` | Passes. |
| `/A/service/checks/evidence.test.ts` | `/A/service/checks/evidence.test.ts` | Passes. |
| `/B/service/checks/evidence.test.ts` | `/B/service/checks/evidence.test.ts` | Fails. |

The same rule is used in every test, in one folder or two.

One existing C-37 test is stricter about spelling. Run for two cases, it
hovers AC-02 in both folders. In
the folder that covers it, the hover must hold the absolute path of that
folder's `service/checks/covering.test.ts`, must not contain the text
`uncovered`, and must not contain the other folder's `/A/` or `/B/` prefix.
In the other folder the hover must contain `uncovered` and no path under the
covering folder's prefix.

The `@ac` hover is requested on the criterion ID of a `// @ac <ID>` line, one
character into the ID. The constraint hover is requested inside `C-01` on
the `id: C-01` line of the spec file.

Each "no peer list" and "no hover" check sits beside a check that must find
something, such as the description or another hover.

## Workspaces

### Spec files

Each spec is tier 2 with status `approved`. It declares one constraint,
`C-01`. Every criterion references `C-01`. The spec file is at
`specs/<id>.spec.yaml`.

In the file, the constraint is the line `    - id: C-01` under
`  constraints:`. Each criterion is a line `    - id: AC-01` under
`  acceptance_criteria:`, followed by its `description` line and the line
`      references_constraints: [C-01]`.

| Spec | Criterion | Description |
| --- | --- | --- |
| `payments` | AC-01 | Payment intent is created |
| `payments` | AC-02 | Payment intent is rejected |
| `payments` | AC-03 | Payment intent is captured |
| `payments` | AC-011 | Payment intent is logged |
| `refunds` | AC-01 | Refund is issued once |

Each test names the criteria its `payments` spec declares.

### Test files

Each test file holds the lines given, then the line
`test('fixture', () => {});`, and ends with a newline.

### One folder

The open folder and the manifest directory are `/work/project`. The manifest is
`/work/project/specter.yaml`. It holds `schema_version: 1`, a `system` name,
and `specs_dir: specs` under `settings:`.

## AC-98

`payments` declares AC-01 and AC-02.

| File | Lines |
| --- | --- |
| `tests/create.test.ts` | `// @spec payments`, `// @ac AC-01` |

Report: `payments`, covered `[AC-01]`, uncovered `[AC-02]`, test files
`[tests/create.test.ts]`.

After activation:

| Hover | Expected |
| --- | --- |
| `// @ac AC-01` in `tests/create.test.ts` | Holds the description. Status covered. No peer list. |
| `C-01` in the spec file | Lines `  - AC-01 (covered)` and `  - AC-02 (uncovered)`. |

## AC-99

`payments` declares AC-01, AC-02, AC-03 and AC-011. `refunds` declares AC-01.
The test files are in the folder root.

| File | Lines |
| --- | --- |
| `a.test.ts` | `// @spec payments`, `// @ac AC-01` |
| `b.test.ts` | `// @spec payments`, `// @ac AC-01` |
| `c.test.ts` | `// @spec payments`, `// @ac AC-03` |
| `d.test.ts` | `// @spec refunds`, `// @ac AC-01`, `// @spec payments`, `// @ac AC-03` |
| `e.test.ts` | `// @spec payments`, `// @ac AC-02`, `// see AC-01 in the spec`, `const note = '// @ac AC-01';` |
| `f.test.ts` | `// @spec payments`, `// @ac AC-01`. Listed in the report. Every read fails. |
| `g.test.ts` | `// @spec payments`, `// @ac AC-011` |
| `h.test.ts` | See below. |
| `i.test.ts` | `// @spec payments`, `// @spec Not_Valid`, `// @ac AC-01` |

`h.test.ts`, line by line:

```ts
// @spec payments
const example = `
// @spec refunds
`;
// @ac AC-02; AC-01
test('fixture', () => {});
```

Report:

| Spec | Covered | Uncovered | Test files |
| --- | --- | --- | --- |
| `payments` | `[AC-01, AC-02, AC-03, AC-011]` | `[]` | `a.test.ts` to `i.test.ts`, in that order |
| `refunds` | `[AC-01]` | `[]` | `[d.test.ts]` |

This is what the real CLI returns for these files, with `f.test.ts`
readable. The description of `refunds` AC-01 is `Refund is issued once`.

After activation:

| Hover | Expected |
| --- | --- |
| `// @ac AC-01` in `a.test.ts` | Holds the description. Status covered. Peers exactly `b.test.ts` and `h.test.ts`. |
| `// @ac AC-03` in `c.test.ts` | Holds the description. Status covered. Peers exactly `d.test.ts`. |
| The first `// @ac AC-01` in `d.test.ts`, under `// @spec refunds` | Holds `Refund is issued once`. Status covered. No peer list. |

Separate tests name each file that must be left out of the first list: `c`,
`d`, `e`, `f`, `g` and `i`. Each also requires `b.test.ts` in the list. The
test for `f` requires status covered too. One test requires `h` in the list.
`f.test.ts` is made unreadable before activation.

## Service folders

AC-100 and two of the stale evidence tests use this layout. For folder A the
manifest directory is `/A` and the open folder is `/A/service`. Folder B is
the same under `/B`.

| File | Content |
| --- | --- |
| `/A/specter.yaml` | Under `settings:`, `specs_dir: service/specs` and `tests_glob: "service/checks/**/*.test.ts"` |
| `/A/service/specs/shared.spec.yaml` | Spec `shared`: `C-01`, referenced by AC-01. |
| `/A/service/src/shared.test.ts` | `// @spec shared`, `// @ac AC-01`. Outside the test glob. The tests hover here. It never changes and no report lists it. |
| `/A/service/checks/<name>.test.ts` | Annotated: `// @spec shared`, `// @ac AC-01`. Plain: the one line of test code. |

Reports name `service/specs/shared.spec.yaml` and
`service/checks/<name>.test.ts`. `shared` AC-01 is covered when a file under
`service/checks` is annotated, and the entry lists exactly the annotated
files. With none, the entry is covered `[]`, uncovered `[AC-01]`, test files
`[]`.

## AC-100

Three folders are open, in this order: `/anchor/notes`, `/A/service` and
`/B/service`. The first has one text file and no manifest at or above it. It
never changes.

Each service folder has one file under `service/checks`:
`evidence.test.ts`. The description of AC-01 is `From folder A` in A and
`From folder B` in B.

| Measurement | A's `evidence.test.ts` | A's report | B's `evidence.test.ts` | B's report |
| --- | --- | --- | --- | --- |
| First | Annotated | Covered `[AC-01]`, test files `[service/checks/evidence.test.ts]` | Plain | Covered `[]`, uncovered `[AC-01]`, test files `[]` |
| Second | Plain | As B's first | Annotated | As A's first |

Steps:

1. Activate with the first measurement.
2. Rewrite both evidence files on the in-memory disk to the second state,
   and script the second reports. The spec files and the hovered files keep
   their bytes. Run Sync. Each manifest directory must then have received two
   `coverage` requests.

There are four tests, each with its own activation. Two stop after step 1
and hover in A or in B. Two run step 2 first, make no hover before it, and
then hover in A or in B. Each test hovers `// @ac AC-01` in
`service/src/shared.test.ts` and `C-01` in the spec file of its one folder.

| Folder and measurement | `@ac` hover | Constraint hover |
| --- | --- | --- |
| A first, B second | Holds the folder's description. Status covered. Peers exactly `service/checks/evidence.test.ts`. | `  - AC-01 (covered)` |
| B first, A second | Holds the folder's description. Status uncovered. No peer list. | `  - AC-01 (uncovered)` |

The cited paths, resolved against the hovering folder's manifest directory,
must be exactly that folder's own file: `/A/service/checks/evidence.test.ts`
in A and `/B/service/checks/evidence.test.ts` in B. A path under the other
folder's manifest directory fails. See "How results are read".

## AC-101

`payments` declares AC-01 and AC-02. `a.test.ts` and `b.test.ts` are in the
folder root. Each holds `// @spec payments`, then `// @ac AC-01`.

Start report: `payments`, covered `[AC-01]`, uncovered `[AC-02]`, test files
`[a.test.ts, b.test.ts]`.

The hovers are `// @ac AC-01` in `a.test.ts` and `C-01` in the spec file.

| Step | Action | Expected |
| --- | --- | --- |
| Start | Activate. | Status covered. Peers `b.test.ts`. |
| Failed run | Script a spawn failure. Run Sync. | Status covered. Peers `b.test.ts`. Line `  - AC-02 (uncovered)`. |
| Refusal | Script the refusal. Run Sync. | The `@ac` hover holds the description. Status not measured. No peer list. Lines `  - AC-01 (not measured)` and `  - AC-02 (not measured)`. |
| Recovery | Script the start report. Run Sync. | Status covered. Peers `b.test.ts`. Line `  - AC-02 (uncovered)`. |

Each later step runs the earlier ones first. Each Run Sync must add one
`coverage` request.

## AC-102

The start is the workspace and report of AC-101.

| Step | Action | Expected for `// @ac AC-01` in `a.test.ts` |
| --- | --- | --- |
| Start | Activate. | Status covered. Peers `b.test.ts`. |
| Edit | `b.test.ts` is rewritten on the in-memory disk to `// @spec payments`, `// @ac AC-02`. No save event, no Run Sync. | Status covered. Peers `b.test.ts`. |
| Refresh | Script covered `[AC-01, AC-02]`, uncovered `[]`, the same two test files. Run Sync. | Holds the description. Status covered. No peer list. |

After the refresh, `/work/project` must have received exactly two `coverage`
requests in all: one at activation and one from Run Sync.

The counting test makes the three hovers in that order. Each must add zero
CLI requests and zero reads of `a.test.ts` and `b.test.ts`. See "Counting".

## AC-103

`payments` declares AC-01 and AC-02 at the start. The test files are in the
folder root.

| File | Lines |
| --- | --- |
| `a.test.ts` | `// @spec payments`, `// @ac AC-01` |
| `b.test.ts` | `// @spec payments`, `// @ac AC-02` |
| `c.test.ts` | `// @spec payments`, `// @ac AC-02` |

Start report: covered `[AC-01, AC-02]`, uncovered `[]`, test files
`[a.test.ts, b.test.ts, c.test.ts]`.

### The held request

The stand-in can hold one `parse` request. The rule for this test:

- The hold is set before the save.
- It takes the first `parse --json` of the spec file that starts after a
  `coverage` answer was delivered in the same directory, where that
  `coverage` request started after the hold was set.
- A `parse` that starts earlier is answered as usual. That includes the one
  the save handler runs for its own diagnostics.
- The answer is fixed when the request arrives. It reaches the client when
  the test releases it.

### Steps

1. Activate with the start state.
2. On the in-memory disk, rename `c.test.ts` to `d.test.ts`. `a.test.ts` and
   `b.test.ts` are untouched.
3. Rewrite the spec file without AC-01 and script its new `parse` answer.
4. Script the new report: covered `[AC-02]`, uncovered `[]`, test files
   `[a.test.ts, b.test.ts, d.test.ts]`.
5. Set the hold. Save the spec file through the save handlers. Do not wait
   for the save.
6. Wait until the held request has arrived. The test then requires: two
   `coverage` requests in the directory, the second one answered; the held
   request arrived; and exactly one CLI request not answered.
7. Make the held hovers.
8. Release the request. Await the save. Wait for quiet.
9. Make the released hovers.

While the request is held, no other CLI request may start in the directory.

| Hover | Held | Released |
| --- | --- | --- |
| `// @ac AC-01` in `a.test.ts` | Holds the description. Status not measured. No peer list. | No hover. |
| `// @ac AC-02` in `b.test.ts` | Status covered. Peers `c.test.ts`. | Holds the description. Status covered. Peers `d.test.ts`. |
| `C-01` in the spec file | Lines `  - AC-01 (not measured)` and `  - AC-02 (covered)`. | Line `  - AC-02 (covered)`. No line holds `AC-01` as a whole token. `AC-011` would not count. |

In the held state `c.test.ts` is no longer on disk, and the hover still
cites it. A read of it at that point fails with `ENOENT`.

The spec file on disk has no AC-01 line in the held state. The index still
holds AC-01, and the constraint hover must still name it.

## AC-103, a verdict that turns covered

One more test of the held state. The verdict of a criterion changes between
two measurements and the listed files do not. The peer list while the
refresh is held comes from the published evidence, which already holds the
peer.

`payments` is tier 1 here and declares AC-01 only. The files are in the
folder root.

| File | Content |
| --- | --- |
| `a.test.ts` | `// @spec payments`, `// @ac AC-01` |
| `b.test.ts` | `// @spec payments`, `// @ac AC-01` |
| `.specter-results.json` | One recorded result for `payments` AC-01. Its `status` is `failed`, then `passed`. |

The results file is one line: `{"results":[{"spec_id":"payments","ac_id":"AC-01","status":"failed"}]}`
and a newline. The stand-in never reads it. It is on the in-memory disk
because it is what makes the real CLI write the two reports.

| Recorded result | Report |
| --- | --- |
| `failed` | Covered `[]`, uncovered `[AC-01]`, `no_test_acs` `[]`, test files `[a.test.ts, b.test.ts]`. Exit 1. |
| `passed` | Covered `[AC-01]`, uncovered `[]`, test files `[a.test.ts, b.test.ts]`. Exit 0. |

Under tier 1 the CLI counts an annotated criterion as covered only when its
recorded result passes. It lists both annotated files either way.

Steps:

1. Activate with the `failed` state.
2. Write the `passed` results file to the in-memory disk and script the
   second report. The spec file, `a.test.ts` and `b.test.ts` keep their
   bytes, and the test checks that.
3. Set the hold of "The held request". Here it is set before Run Sync, and
   Run Sync starts no `parse` of its own, so the held request is the first
   `parse --json` of the spec file after the `coverage` answer. Run Sync
   without waiting.
4. Wait until the held request has arrived. The test then requires: two
   `coverage` requests in the directory, the second one answered; the held
   request arrived; and exactly one CLI request not answered.
5. Make the held hover.
6. Release the request. Await Run Sync. Wait for quiet.
7. Make the published hover.

The hover is `// @ac AC-01` in `a.test.ts`.

| State | Expected |
| --- | --- |
| After activation | Holds the description. Status uncovered. No peer list. |
| Held | Holds the description. Status covered. Peers exactly `b.test.ts`. |
| Published | Holds the description. Status covered. Peers exactly `b.test.ts`. |

In the held state the verdict is the second report's. The evidence is still
the first measurement's: its listed files are `a.test.ts` and `b.test.ts`,
and it records that `b.test.ts` references `payments` AC-01. The first
report read uncovered, and that does not remove the peer. A hover that reads
covered and shows no peer list in the held state fails.

## AC-103, stale evidence

Six more tests are bound to AC-103. They cover the Timing paragraph of
C-38: peer evidence is published with the index, never from an older
measurement over a newer one, and never into a folder added again at the
same path. The sequences are those of three AC-97 tests in
`specIndexContract.test.ts`. Here the older and the newer measurement name
different peer files, and the tests assert the peer names.

### Superseded build

One folder, `/work/project`. The test files are in the folder root.

| State | Spec files | `old.test.ts` | `new.test.ts` | Report |
| --- | --- | --- | --- | --- |
| Older | `specs/other.spec.yaml` and `specs/payments.spec.yaml` | Annotated | Plain | `other`: covered `[]`, uncovered `[AC-01]`, test files `[]`. `payments`: covered `[AC-01]`, test files `[a.test.ts, old.test.ts]`. |
| Newer | `specs/payments.spec.yaml` | Plain | Annotated | `payments`: covered `[AC-01]`, test files `[a.test.ts, new.test.ts]`. |

`payments` declares AC-01 only. `other` declares `C-01` and AC-01, `Other
criterion`. `a.test.ts` holds `// @spec payments`, `// @ac AC-01` in both
states. Annotated means the same two lines. Plain means the one line of test
code.

Steps:

1. Activate with the older state. The hover on `// @ac AC-01` in `a.test.ts`
   must cite exactly `old.test.ts`.
2. Hold the next `coverage` answer. Run Sync without waiting. The held
   answer is the older report.
3. Write the newer state to the in-memory disk, delete
   `specs/other.spec.yaml`, and script the newer report. The `parse` answer
   for the deleted file stays scripted, so a `parse` of it still returns the
   old document. Run Sync again without waiting, then wait for quiet. Two
   `coverage` requests have started in all, activation and the held one: the
   second Run Sync waits in the client's queue.
4. Release the held answer. Await both commands. Three `coverage` requests
   have run.

The hover must then hold the description, read covered, and cite exactly
`new.test.ts`. No listed path may contain `old.test.ts`.

The older report lists two specs and the newer one lists one. So an older
build that reads every spec file ends after the newer build.

### Folder replaced, two specs

Folders `/A/service` and `/B/service` are open, A first. A is the AC-100
folder with an annotated `evidence.test.ts`, and it never changes. B has two
files under `service/checks`, a second measured spec, and a draft spec file:

| State of B | AC-01 description | `old-peer.test.ts` | `new-peer.test.ts` | `shared` entry |
| --- | --- | --- | --- | --- |
| Old | `B old` | Annotated | Plain | Covered `[AC-01]`, test files `[service/checks/old-peer.test.ts]` |
| New | `B new` | Plain | Annotated | Covered `[AC-01]`, test files `[service/checks/new-peer.test.ts]` |

Both reports list `extra` first: `service/specs/extra.spec.yaml`, covered
`[]`, uncovered `[AC-01]`, test files `[]`. Spec `extra` declares `C-01` and
AC-01, `Extra criterion`. `/B/service/drafts/consumer.spec.yaml` is outside
`specs_dir`. It declares spec `consumer`, tier 3, which depends on `shared`
and has `C-01` and AC-01, `Consumer uses the shared spec`. It has a `parse`
answer and no report lists it.
Saving it measures B and no other folder.

Steps:

1. Activate with B in its old state. B's hover must hold `B old` and cite
   exactly `service/checks/old-peer.test.ts`.
2. Hold the next `parse` of each of B's two measured spec files. Hold the
   next asynchronous read of `/B/service/checks/old-peer.test.ts`. Save B's
   draft file without waiting. Wait until one of the three holds has a
   request.
3. Remove folder B and wait for quiet. Drop every hold that nothing arrived
   for.
4. Write every file of B's new state to the in-memory disk and script its
   `parse` and `coverage` answers. Add folder B again and wait for quiet. B's
   hover must hold `B new`, read covered, and cite exactly
   `service/checks/new-peer.test.ts`. No listed path may contain `old-peer`.
5. Release every hold that has a request. A release must not throw. Await
   the save. Wait for quiet.

B's hover must be as in step 4, and no listed path may contain `old-peer`.
A's hover must cite exactly `service/checks/evidence.test.ts`.

A removed folder's client starts no CLI call. So a read of a peer file is
the one piece of the old instance's work that can still be in flight when the
new instance publishes. The held read carries the annotation
`old-peer.test.ts` held when the read was asked for.

### Folder replaced, answer already delivered

The same two folders. B has no `extra` spec here.

1. Activate with B in its old state. B's hover must hold `B old` and cite
   exactly `service/checks/old-peer.test.ts`.
2. Hold the next `coverage` answer in `/B`. Save B's draft file without
   waiting. Wait until the request is held. Its answer is the old report.
3. Script B's new answers: the new report and the new `parse` answer of the
   `shared` spec file. The disk still holds the old state. So an old instance
   that parses after the release gets `B new` beside the old report.
4. Hold the next asynchronous read of `/B/service/checks/old-peer.test.ts`.
5. In one turn of the event loop, with no wait between the steps: release
   the held `coverage` answer; remove B; hold the next `coverage` answer in
   `/B`; add B again.
6. Wait until the new B's `coverage` request is held, then for quiet. The
   new B has no report and an empty index, so the `@ac` hover in B must be
   no hover at all. The old description under `Status: **not measured**`
   fails here. A's hover must cite exactly
   `service/checks/evidence.test.ts`.
7. Drop the read hold if no read arrived. Write B's new state to the
   in-memory disk. Release the new B's `coverage` answer. Await both folder
   events and wait for quiet. B's hover must hold `B new`, read covered, and
   cite exactly `service/checks/new-peer.test.ts`.
8. Release the read if one arrived. Await the save. Wait for quiet.

B's hover must be as in step 7, and no listed path may contain `old-peer`.

Folder changes in these tests go to the handlers registered with
`onDidChangeWorkspaceFolders`. The first folder never changes.

### Superseded by an empty measurement

Three tests, one per schedule. Each starts two Run Sync commands, the newer
one before the older one has ended. A product may run the two commands
overlapped, or one after the other. Both orders are allowed. Where the
commands overlap, each schedule lets an older build end after a newer
measurement of the same folder was taken in. The newer measurement is
empty. Once both runs have ended the folder has no hover. Anything the
older build publishes over the newer measurement shows as a hover that
comes back.

The contract is the stale-build rule of C-37, which C-38 applies to peer
evidence:

- C-37, Refresh: "A build that started from an older report MUST NOT
  replace or add to the result of a newer one". The same paragraph says
  that "a completed report with no entries empties the folder's index".
- C-38, Timing: peer evidence is "published together with that
  measurement's index under the rules of C-37: whole, never from an older
  measurement over a newer one".

C-04 keeps the CLI calls of one workspace serial. No constraint says that a
newer Run Sync must start before an older one has ended.

One folder, `/work/project`, with the workspace and the report of AC-101.
The hover is `// @ac AC-01` in `a.test.ts`. The peer file is `b.test.ts`.

| Measurement | Manifest | Report |
| --- | --- | --- |
| Older | `specs_dir: specs` | The start report of AC-101. |
| Newer | `specs_dir: moved` | The empty report: `entries: null`, no `stop_reason`. |

For the newer measurement the test rewrites `/work/project/specter.yaml` on
the in-memory disk with `specs_dir: moved`. No directory `moved` exists. The
spec file stays at `specs/payments.spec.yaml`, the test files stay, and the
`parse` answer of the spec file stays scripted. So the older build's `parse`
of the spec file still returns the document with AC-01, as the real CLI
would.

Every test starts and ends the same way:

1. Activate. The hover must hold the description, read covered and cite
   exactly `b.test.ts`.
2. Run the schedule. It starts the older Run Sync, then the newer one
   without waiting for the older one, and returns when the CLI is quiet.
3. Release what the older build still waits for: the held read if the
   schedule left one, then the held `parse` if one arrived. Drop a hold
   that nothing arrived for. Await both Run Sync commands. Wait for quiet.
4. Three `coverage` requests have run in all, and the third is answered.
   This holds for either order of the two commands.
5. The hover must be no hover at all. The old description under
   `Status: **not measured**` fails here.
6. Write the start state again, script the start report and Run Sync. Four
   `coverage` requests have run. The hover must be as in step 1.

The test makes no hover between step 2 and the end of step 3, and requires
nothing of the hover in that time. Until the newer report arrives, the
hover is the one of step 1. From the point the newer report arrives it is
the current report, and its build may be published or not:

- Published: the index is empty and there is no hover.
- Not yet published: the previous index stays whole (C-37). The hover then
  holds the old description, reads `not measured` from the current report,
  and shows no peer list (C-38).

Both are allowed. So a product may publish the newer build at once, or make
it wait until the older build has ended. What is required comes after both
Run Sync commands have ended: no hover at all.

Step 6 shows that the folder still answers, so step 5 saw an emptied index
and not a hover that failed.

Each schedule sets the hold of "The held request" on the spec file before
the newer `coverage` request starts. So the first `parse --json` of the spec
file that starts after the newer `coverage` answer is held. The newer build
needs no `parse`, so a held `parse` belongs to the older build.

Schedule 1, the peer read is released after the newer measurement:

1. Hold the next asynchronous read of `/work/project/b.test.ts`. Run Sync
   without waiting. Wait until the read is held, or for quiet. Two
   `coverage` requests have run and the second is answered.
2. Set the `parse` hold. Write the newer state. Run Sync again without
   waiting. Wait for quiet.

Where the commands overlap, the newer `coverage` request has run and is
answered by then, with the read still held. Where they run one after the
other, it has not started. In both cases the read is released in step 3
above.

Schedule 2, the older parse waits behind the newer coverage call:

1. As step 1 of schedule 1.
2. Set the `parse` hold. Hold the next `coverage` answer. Write the newer
   state. Run Sync again without waiting. Wait until the `coverage` request
   is held, or for quiet.
3. If the `coverage` request is held, the commands overlap. Release the
   read if it arrived, or drop the hold. Wait for quiet. The test then
   requires: the `parse` hold has no request, and exactly one CLI request
   is not answered. A `parse` the older build asks for now waits in the
   client's queue behind the held `coverage` call. Release the `coverage`
   answer. Wait for quiet.
4. If no `coverage` request is held, the product has not started the newer
   command. Drop the `coverage` hold. Release the read if it arrived, or
   drop the hold. Wait for quiet. The older command ends, and the newer one
   then runs with nothing held. The test requires nothing in this step.

Schedule 3, the newer Run Sync waits behind the older coverage call:

1. Hold the next `coverage` answer. Run Sync without waiting. Wait until
   the request is held. The test requires that it is. Its answer is the
   start report.
2. Set the `parse` hold. Write the newer state. Run Sync again without
   waiting. Wait for quiet. Two `coverage` requests have started in all:
   the newer command waits, in the client's queue or before it.
3. Release the held answer. Wait for quiet.

No read is held in schedule 3. Where the commands overlap, a `parse` the
older build asks for after its `coverage` answer is queued behind the newer
`coverage` call. Where they run one after the other, the older build ends
first. Schedule 3 requires nothing between the release and the end of both
runs, so it is the same for both orders.

The tests cannot require the overlap, because a product that runs one
command at a time never has it. These facts show that it was staged, on a
product that overlaps the commands and reads test files asynchronously:

- Schedule 1: when the schedule returns, three `coverage` requests have run
  and the read hold still has its read.
- Schedule 2: at step 2 the read hold has a read and the `coverage` hold
  has a request, both at once.
- Schedule 3: when the schedule returns, the `parse` hold has a request.

The first build of the table below showed all three. The committed tests do
not check them.

Which schedule lets the older build end last depends on how and when the
product reads test files. That is not part of the contract, so no test
requires a read hold or a `parse` hold to have a request. The expected
hovers are the same in every case.

The schedules were run against three builds of a product. This is what each
schedule held:

| The build | Schedule 1 | Schedule 2 | Schedule 3 |
| --- | --- | --- | --- |
| Reads each listed file with `fs.promises.readFile`, before its `parse` calls | The read, past the newer answer. | The read, then the `parse` past the newer answer. | The `parse`, past the newer answer. |
| Reads the same way, after its `parse` calls | The read, past the newer answer. | The read. The older build ended before the newer answer. | The `parse`, past the newer answer. |
| Reads with `fs.readFileSync`, or reads no test file | Nothing. The older build ended first. | Nothing. The older build ended first. | The `parse`, past the newer answer. |

Where the older build ended first, the test is a refresh to an empty
measurement and back.

A fourth build read like the first and published a build only after the
build before it had ended. It passed the three schedules. Until both runs
ended, its hover held the old description under `Status: **not measured**`.

A fifth build read like the first and started a Run Sync command only after
the one before it had ended. It passed the three schedules. In schedules 1
and 2 the read was held, and no newer `coverage` request started until it
was released. In schedule 2 the `coverage` hold had no request. In schedule
3 the `parse` hold had no request.
