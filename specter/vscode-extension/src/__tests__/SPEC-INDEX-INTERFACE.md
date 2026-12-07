# Spec index test interface

This note is for whoever implements spec-vscode C-37. You will not see the
test source. This note says what the tests stub, what they send, and how they
read results. It does not say how to build the index.

The tests are in `specIndexContract.test.ts`. The stand-ins are in
`specIndexHarness.ts`. There is no other test file.

## What runs for real

- `activate()` and everything it calls in `extension.ts`.
- `SpecterClient`: its arguments, its queue, its JSON reading and its key
  conversion.
- Manifest discovery through `resolveManifestPath`.

`planBinaryResolution` is replaced, as in `activationFlow.test.ts`. The CLI
resolves to `/opt/specter/bin/specter`. Each test loads a fresh copy of the
extension module.

## The CLI seam

The tests replace `child_process.execFile`, the one call `SpecterClient`
makes. The stand-in reads the binary path, the argument list and
`options.cwd`. It answers on a later turn of the event loop.

| Request | Answer |
| --- | --- |
| `coverage` with `--json` | The report scripted for `cwd`. Other flags are ignored. |
| `parse` with `--json` and one file | The answer scripted for that file. |
| `check` with `--json` | An empty diagnostics document, exit 0. |
| `diff ...` | No output, exit 1, as outside a git repository. |

A relative `parse` operand is resolved against `cwd`, as the real CLI does.
A report names spec files relative to the manifest directory. The client's
`parse()` resolves a relative path against the workspace folder. In the
two-folder tests those directories differ, so give `parse()` an absolute
path.

The stand-in does not care how often `parse` is called, or in what order.

### Documents

Each document has the shape the real CLI writes.

| Case | Document |
| --- | --- |
| Completed coverage | `entries`, `summary`, `spec_candidates_count`. No `stop_reason`. |
| Coverage entry | `spec_id`, `tier`, `total_acs`, `covered_acs`, `uncovered_acs`, `no_test_acs`, `coverage_pct`, `threshold`, `passes_threshold`, `test_files`, `spec_file`. One AC-93 entry has no `spec_file`. |
| Refused coverage | `entries: []`, a zero `summary`, and `stop_reason` with `kind` and `message`. |
| Parse, valid | `errors: null`, `file`, `ok: true`, `value`. |
| Parse, schema error | `errors` with one item, `file`, `ok: false`, `value: null`. Exit 1. |
| Parse, unreadable file | Empty stdout, a message on stderr, exit 1. The client rejects. |
| Failed coverage run | The spawn fails with `EACCES`. The client rejects. |

`value` holds `id`, `version`, `status`, `tier`, `context`, `objective`,
`constraints[]` (`id`, `description`) and `acceptance_criteria[]` (`id`,
`description`, `references_constraints`). Arrays are in file order.

### Unrecognized requests

These fail as a spawn error with code `ESTANDIN`. Each one is also recorded,
and the test then fails with the request text:

- any binary other than `/opt/specter/bin/specter`
- any `execFileSync` call
- a request with no `cwd`
- `coverage` in a directory with no scripted report
- `parse` of a file with no scripted answer
- any other command

Every spec file in a test workspace has a scripted parse answer. That
includes the files no report lists. So a build that reads such a file gets
content, and fails on an assertion.

### Overlap rule (C-04)

A process is live from the `execFile` call until its callback runs. That
holds whether the stand-in will answer on the next turn or the test is
holding the answer. A process the client killed is not live.

The stand-in records every call that starts in a working directory where
another process is live. A test with one such record fails. So while a test
holds a `parse` or `coverage` answer, no other CLI call may start in that
directory. Calls queued inside `SpecterClient` are fine: they have not
started.

The AC-97 mid-refresh test also checks the stand-in itself. While the parse
is held, and after the old hover text has been read, it runs four controls on
fresh stand-in instances. Two prove that a call started beside a held or an
unanswered process is recorded. Two prove that a killed process and calls in
sequence are not. The extension takes no part in them. A product that fails
the mid-refresh hovers never reaches them.

### Held requests

A test can hold the next `parse` of one file, or the next `coverage` in one
directory. The answer is fixed when the request arrives, from the scripts in
force then. It is delivered when the test releases it. If the client killed
the process first, the release delivers the output with an error that has
`killed: true` and no exit code.

### The canceled run in AC-92

The client makes its `aborted` error only inside `dispose()`. The product
calls `dispose()` only on deactivation and on folder removal. AC-92 needs a
canceled run on a folder that stays active. So the stand-in fails the spawn
with an error whose message is `aborted`. The client passes it on unchanged.
This tests that the index is kept. It does not test a cancellation the host
started. It is the one answer the real CLI could not give.

## The file seam

An in-memory tree is laid over `fs`. Paths under `/work`, `/A`, `/B`,
`/anchor` and `/elsewhere` are served from it by `accessSync`, `existsSync`,
`statSync`, `readFileSync`, `readFile` and `promises.readFile`. Every other
`fs` function sees the real disk, where those paths do not exist. Read spec
content through `parse --json`, as C-37 requires. `HOVER-INTERFACE.md` lists
the read entry points in full, with the read counter and the unreadable file
that the C-38 tests use.

## The host seam

The `vscode` stand-in sends a request to every registered provider whose
selector matches the document. A selector may use `language`, `scheme` and a
glob string in `pattern`. Any other selector shape throws. A request for a
document that no provider matches also throws.

- Spec files have language `yaml`. Test files are `*.test.ts`.
- `getWorkspaceFolder` returns the open folder that contains the file.
- `findFiles` returns files inside open folders only.
- `window.visibleTextEditors` is empty. `window.activeTextEditor` is what the
  test set.
- Save handlers and workspace-folder handlers are called directly. Their
  promises are awaited.
- A folder change updates `workspace.workspaceFolders` first. Then the event
  goes to the handlers registered at that moment. With no handler the event
  is lost, as in the editor. Some tests change the folders while
  `activate()` is still running.
- The first workspace folder never changes after activation starts. The
  editor fires no event for such a change: it restarts the extension. The
  stand-in throws if a test tries it.

After each action the tests wait for the handler's promise. Then they wait
until no answer is on its way and no new request has come for ten turns of
the event loop. A build started from a timer is not waited for.

## Workspaces

### One folder

The open folder is `/work/project`. The CLI runs there.

| File | Content |
| --- | --- |
| `specter.yaml` | Manifest, `specs_dir: specs`. |
| `specs/<id>.spec.yaml` | One per spec. Reports name it `specs/<id>.spec.yaml`. |
| `src/parser.test.ts` | A `// @spec <id>` line, then a `// @ac <AC>` line. Some tests have two such pairs. |
| `drafts/consumer.spec.yaml` | AC-91 only. Depends on `test-simple`. No report lists it. |
| `specs/unlisted.spec.yaml` | AC-93 only. Valid spec `unlisted`. No report lists it. |
| `specs/alpha.spec.yaml`, `specs/billing.spec.yaml` | The "file name is not the ID" tests. See below. |

### The unlisted spec in AC-93

`specs/unlisted.spec.yaml` is a valid spec file inside the open folder. The
real CLI would list it on its next run. Its absence from the report is
scripted. The tests make no claim that a manifest setting caused it.

The extension can still meet this state. A report is a record of one past
run. A spec file added after that run is on disk, and the report the
extension holds does not name it. The extension must index what the report
names and nothing more.

### A spec file whose name is not its ID

`specs/billing.spec.yaml` declares spec `invoice`. `specs/alpha.spec.yaml`
declares `alpha`. The report lists `alpha` first, then `invoice` with
`spec_file` `specs/billing.spec.yaml`. Their verdicts are opposite: `alpha`
covers AC-01 and not AC-02, `invoice` covers AC-02 and not AC-01. The report
entry that names a file says which spec that file is.

`src/parser.test.ts` annotates `invoice` AC-02 and then `alpha` AC-01. With
these bytes the real CLI returned exactly the scripted report: `alpha`
covers `[AC-01]`, `invoice` covers `[AC-02]`, both at 50% against a threshold
of 80.

### Two folders

The open folders are `/A/service` and `/B/service`. The manifests are
`/A/specter.yaml` and `/B/specter.yaml`. Each CLI runs in `/A` or `/B`.

| File under `/A` or `/B` | Content |
| --- | --- |
| `specter.yaml` | `specs_dir: service/specs`, `tests_glob: "service/checks/**/*.test.ts"`. |
| `service/specs/shared.spec.yaml` | Spec `shared` with AC-01 and AC-02. Reports name it `service/specs/shared.spec.yaml`. |
| `service/drafts/consumer.spec.yaml` | Depends on `shared`. Outside `specs_dir`, so no report lists it. |
| `service/checks/covering.test.ts` | Annotates AC-01. The CLI measures it. |
| `service/src/shared.test.ts` | `// @spec shared`, then `// @ac AC-02`. Outside `tests_glob`. Hovers happen here. |

`/elsewhere/outside.test.ts` holds the same two annotation lines. No folder
owns it.

These bytes were written to a real directory and measured with the real CLI.
For the literal AC-96 folder it returned one entry: `shared`, tier 1,
`covered_acs` `[AC-01]`, `uncovered_acs` `[AC-02]`, `coverage_pct` 50,
`threshold` 100, `passes_threshold` false, `test_files`
`[service/checks/covering.test.ts]`, `spec_file`
`service/specs/shared.spec.yaml`. The scripted report equals that output.
The same check passed for the tier 2 variant and the two-spec variant below.

## What each test does

Completed reports reach the product through `specter.runSync`, unless a row
says "save". A save calls the registered save handlers with the named file.

| AC | Actions | Observed |
| --- | --- | --- |
| 91 | Activate. | `@ac` completion, `@ac` hover, hover on `id: C-01` and `id: C-02`, definition on `C-01` inside `references_constraints`, definition on `test-simple` in the consumer file, Copy Spec Context with the spec file active. |
| 91 control | Activate with a parse error document for the spec. | Completion is empty, hover is none, the clipboard lacks the criterion text. |
| 92 | Save the edited spec file. Or Run Sync with: one entry fewer, no entries, a refusal, a failed spawn, the injected `aborted` error. | `@spec` completion IDs and the `@ac` hover. |
| 93 | Run Sync with: a parse error document, an unreadable file, an entry with no `spec_file`. | `@spec` IDs, `@ac` labels, `@ac` hover. `unlisted` is never offered. Run Sync resolves. |
| 94 | Activate with spec `constructor`. | `@ac` completion and hover. |
| 95 | Activate. Run Sync with the verdicts exchanged. The parse answer does not change. | CodeLens on the `id: AC-01` and `id: AC-02` lines. Hover on `// @ac AC-02`. |
| 96 | Activate both folders. | Hovers in A and in B. Definition of `shared` from A's consumer file. Insights with a file of A active, then a file of B. |
| 96 pairing | As above, but B declares and measures `shared` at tier 2. | Each Insights card pairs its own summary with its own description. |
| 96 | Save B's spec file with an empty report scripted for `/B`. Remove folder B. | A's hover stays. B's hover is none. The outside file gets no hover and no completion. |
| 91 file name | Activate with the billing workspace. Copy Spec Context with `billing.spec.yaml` active. | One clipboard write. It holds both `invoice` criteria and no `alpha` text. |
| 93 copy | Copy Spec Context with the neighbor's file active. Make its parse write no document. Run Sync with the same report. Copy again. | First copy holds the neighbor's own criterion. Second run writes nothing to the clipboard and shows one warning. |
| 95 failed parse | Two specs, one covered and one not. Make the uncovered spec's parse fail (no document, then `ok: false`). Run Sync with the same report. | CodeLens on `id: AC-01` of each spec file, before and after. Both verdicts stay. |
| 95 file name | Activate with the billing workspace. | CodeLens in `billing.spec.yaml`: AC-01 uncovered, AC-02 covered. In `alpha.spec.yaml`: the opposite. |
| 96 verdicts | See "Opposite verdicts in two folders". | CodeLens and `@ac` hover in each folder. |
| 96 startup | See "Folder changes during startup". | Coverage requests, hovers, Insights. |
| 92 refusal by file | Copy Spec Context and the constraint hover on `test-simple`'s file. Run Sync with a refusal. Ask again. | The `@ac` hover keeps its text. The copy writes the same text as before and shows no warning. The constraint hover still answers. |
| 96 empty start | See "A workspace that starts with no project". | Walkthrough request, registered commands, coverage requests, provider counts, hover, completion, Copy Spec Context. |
| 96 early add | See "Folder changes during startup". | Coverage requests in `/B`, both hovers. |
| 97 spec dropped | See "A spec dropped by a build that is not published yet". | `@spec` completion, Copy Spec Context and the constraint hover on the dropped spec's file. |
| 97 mixed event | See "Folder events that overlap a build". | Hovers in A and B, Insights. |
| 97 delivered answer | See "Folder replaced, answer already delivered". | Insights cards. |
| 97 queued coverage | See "Folder replaced, queued coverage". | B's hover, A's hover, the overlap record. |
| 97 mid refresh | Run Sync. The parse of `spec-two` is held. | Both hovers show the old text while it is held, the new text after release. No CLI call starts meanwhile. |
| 97 two refreshes | See below. | The folder ends empty. |
| 97 replaced | Save B's consumer file. The parse of B's `shared` is held. Remove B. Add B again. Release. | B's hover shows the new B's text. A's hover is unchanged. |
| 97 replaced, two specs | The same with two specs in B. Both parses are armed. | Both of B's hovers show the new B's text. |

### Two refreshes of one open folder

One folder stays open. Its index holds two specs.

1. The test holds the next `coverage` answer. Its report lists both specs.
2. The test runs `specter.runSync`. That call waits on the held answer.
3. The test scripts an empty report and runs `specter.runSync` again.
4. The test releases the held answer and awaits both commands.

The client then runs the second `coverage` call. A build of the first report
may still be waiting on its `parse` calls behind it. The second report is the
newer one, and it is empty. The test asserts that `@spec` completion returns
nothing and the `@ac` hover is none. A design that finishes one whole build
before it starts the next measurement also passes.

### Folder replaced, two specs

`dispose()` cancels the call in flight and no other. If the old build goes on
to another `parse` after the removal, that call runs on the old client. The
stand-in holds it until the new B has finished its build. Then it delivers
the old answer. B must still show the new text. An old build that stops at
the removal never makes that call, and the test passes.

### Folder replaced, queued coverage

1. The test scripts an empty report for `/B` and holds the next two
   `coverage` calls there.
2. It saves B's consumer file twice without waiting. The first `coverage`
   call arrives and is held. The second waits in the old client's queue.
3. It removes B. The first call must be killed.
4. If the old client now starts its queued call, the stand-in holds it. If
   no call came, the test drops that hold.
5. It scripts a one-entry report and new spec text, `Replacement B`. It adds
   B again and waits. B's hover must show `Replacement B`.
6. It releases every held call and awaits both saves.

B's hover must still show `Replacement B`, and A's hover is unchanged. The
overlap record must be empty. A queued call of the removed folder that starts
after the removal is a live process in `/B`. It is still live when the new B's
client starts there, and that is recorded. So the test passes only when the
removed folder's queued work does not start a CLI call. Dropping its answer
is not enough.

### Opposite verdicts in two folders

Both folders declare `shared`. In one folder the report covers AC-02 and
leaves AC-01 uncovered, and `test_files` names that folder's
`service/checks/covering.test.ts`. The other folder keeps the literal report:
AC-01 covered, AC-02 uncovered. The test runs both ways round.

- CodeLens on `id: AC-02` says covered in the first folder's spec file and
  uncovered in the other's.
- The `@ac AC-02` hover in the covering folder holds the path of its own
  `covering.test.ts`, lacks the word `uncovered`, and names no path under the
  other folder's manifest directory.
- The hover in the other folder holds `uncovered` and names no path under the
  covering folder's manifest directory.

Nothing else about the hover text is asserted.

### Folder changes during startup

Added folder. Only `/A/service` is open. The test holds the first `parse` of
A's spec file and calls `activate()` without waiting. When that parse is
held, the host adds `/B/service`. The test releases the parse and awaits
activation. Then `/B` must have received a `coverage` request, B's hover must
show `From folder B`, and A's hover `From folder A`.

Removed folder. Both folders are open. The same parse is held. No `coverage`
request has reached `/B` yet. The host removes `/B/service`. After
activation, A's hover is intact, Insights shows one `shared` card with
`From folder A`, and B's test file gets no hover.

Added before any handler. Only `/A/service` is open. The test calls
`activate()`. That call returns as soon as activation reaches its first wait,
the search for YAML files. The host adds `/B/service` at once. Whatever
handler exists at that moment gets the event. With none, the event is lost
and only `workspace.workspaceFolders` shows B. After activation `/B` must
have received a `coverage` request, and both hovers must answer.

The folder list read at the top of `activate()` can be stale by the time
the folders are set up. A design may listen from the first line of
`activate()`. Or it may compare its folders with
`workspace.workspaceFolders` after it starts to listen. Both pass.

### A workspace that starts with no project

Only `/anchor/notes` is open when `activate()` starts. It has no spec file
and no manifest. The files and CLI answers of A and B exist but nothing is
open there yet.

Control, which passes today. `activate()` finishes. The extension has asked
for `workbench.action.openWalkthrough` once, with an argument that ends in
`#specter.gettingStarted`. The commands `specter.runReverse`,
`specter.runSync`, `specter.openInsights` and `specter.copySpecContext` are
registered. No CLI call was made.

Added during the file search. The test calls `activate()` and the host adds
`/B/service` at once, while the first `findFiles` call is pending. That
search may or may not return B's files. After activation:

- `/B` has received a `coverage` request
- exactly one hover provider matches B's test file
- the `@ac` hover there holds `From folder B`

Added after activation. `activate()` finishes in the empty workspace. Then
the host adds `/B/service` and fires the change event. Nothing is reloaded.
The same three checks must hold. In addition one completion provider matches
B's test file, `@ac` completion returns `[AC-01, AC-02]`, and Copy Spec
Context on B's spec file writes text that holds `From folder B`.

Registered once. After B has joined that way, the test records how many
providers of each kind are registered and which commands exist. Then the
host adds `/A/service`. A must be served like B. The provider counts and the
command list must be the same as before A joined, and exactly one hover
provider still matches B's test file. A second `registerCommand` for an
existing ID throws in the stand-in, as in the editor.

Two older test files constrain how this may be done. Neither may be edited.

- `commands.test.ts` reads the source of `extension.ts`. It needs the text
  `await resolveBinary(ctx)` and `shouldShowWalkthrough(` to appear before
  the text of the early return, `if (!hasSpecOrManifest) return`.
- `activationFlow.test.ts` runs `activate()` in an empty workspace against
  its own small `vscode` stand-in. That stand-in has `workspace.findFiles`,
  `workspace.getConfiguration`, `workspace.workspaceFolders` and, since this
  round, `workspace.onDidChangeWorkspaceFolders`. It has no
  `window.onDidChangeActiveTextEditor`, no `languages` and no
  `createFileSystemWatcher`, and it asserts that no status bar item is
  created. So in a workspace with no project, activation may listen for
  folder changes and may search for files, and nothing more.

### One index for both ways of asking

A spec's content can be asked for by annotation (`@spec` completion, the
`@ac` hover) or by the spec file that is open (Copy Spec Context, the
constraint hover). Both must answer from the folder's published index. The
latest coverage report says nothing about content. It still decides
verdicts: the CodeLens tests for a failed parse and for
`billing.spec.yaml` are unchanged.

After a refusal the stored report has no entries. The index is kept (C-37).
So Copy Spec Context on the spec file must write what it wrote before, with
no warning, and the constraint hover must still answer.

### A spec dropped by a build that is not published yet

Two specs are indexed, `test-simple` and `other-spec`.

1. The test copies from `other-spec`'s file and hovers its constraint. Both
   answer.
2. It scripts a completed report that lists `test-simple` alone, holds the
   next `parse` of `test-simple`'s file, and runs `specter.runSync`.
3. While the parse is held: `@spec` completion offers both IDs. Copy Spec
   Context on `other-spec`'s file writes the same text as in step 1 and
   shows no warning. Its constraint hover answers.
4. The test releases the parse and awaits the command.
5. Now `@spec` completion offers `test-simple` alone. Copy Spec Context on
   `other-spec`'s file writes nothing and shows one warning. Its constraint
   hover is none. `test-simple`'s constraint hover answers.

### Folder events that overlap a build

Both tests keep a third folder, `/anchor/notes`, first in the workspace. It
holds one text file and has no `specter.yaml` at or above it. So it gets no
client, no coverage request, no index and no Insights card. It is there
because every change below removes or replaces A or B, and the first folder
must stay.

Replace, then add again. The open folders are the anchor and `/B/service`.
B is indexed.

1. One event removes B and adds A. The test holds the `parse` of A's spec
   file, so A's build does not finish.
2. The test writes new spec text for B, `Replacement B`, and a second event
   adds B again. Nothing in `/B` is held.
3. The test releases A's parse and awaits both events.

A's hover must show `From folder A`. B's hover must show `Replacement B`. The
B of step 2 is a new folder instance. The handler of step 1 must not treat it
as the B it was told to remove.

Batch, then remove. The open folders are the anchor, A and B.

1. One event removes A and B.
2. One event adds A and B. A's parse is held.
3. The test counts the `coverage` requests `/B` has received so far. Then a
   second event removes B.
4. The test releases the parse and awaits both events.

Afterwards A's hover answers, Insights shows one `shared` card with
`From folder A`, and B's test file gets no hover. The count for `/B` must be
the same as in step 3: no measurement of B starts after B has left. A
request made while B was open, before step 3, is allowed. So a design may
set up the folders of one event one after the other, or side by side.

### Folder replaced, answer already delivered

Both folders are open. Insights shows two `shared` cards.

1. The test holds the next `coverage` call in `/B` and saves B's consumer
   file.
2. In one turn of the event loop, with no wait between the steps: it
   releases that call, so the callback runs and the client's promise is
   resolved; it removes B; it holds the next `coverage` call in `/B`; it
   adds B again.
3. The new B asks for its first measurement, which is held.
4. Insights must show one card, `From folder A`. The new B has no report
   yet, and the old B's report is not its report.
5. The test releases the call. Insights must show two cards again.

The old call was complete before B was removed. Nothing can cancel it or
stop it from starting. The result has to be dropped by the code that was
waiting for it.

## How results are read

- Completion labels are compared in the order the provider returns them.
  The tests claim nothing about how a live editor sorts them.
- Hover text is the joined `value` of the hover contents.
- A definition is read from `uri.fsPath` or `targetUri.fsPath`.
- A CodeLens verdict is read from the title: `uncovered` or `circle-slash`
  means uncovered, `covered` or `$(check)` means covered.
- Copy Spec Context is read from `vscode.env.clipboard.writeText`. A miss is
  read from `window.showWarningMessage`.
- Insights is read from `webview.html`, as follows.

A card for `shared` starts at an `<h2>` that holds `shared`. It ends at the
next such `<h2>`, or at the end of the page. Inside one card the tests read:

- the summary, by the text `Tier N requires P%`
- each uncovered criterion, as one
  `<li><strong>AC-NN</strong> - description</li>` item, with either dash

In the pairing test the card with `Tier 1 requires 100%` must hold
`From folder A` and nothing else. The card with `Tier 2 requires 80%` must
hold `From folder B` and nothing else. That must hold with either editor
active.
