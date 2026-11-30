# Test save test interface

This note is for whoever implements spec-vscode C-39. You will not see the
test source. This note says what the tests drive, what they send, and how
they read results. It does not say how to build the change.

## Scope

| Tests | File | Criteria |
| --- | --- | --- |
| Contract tests, 35 | `testSaveCoverageContract.test.ts` | AC-104 to AC-111, and AC-18 |

The tests use the stand-ins of `specIndexHarness.ts`.
`SPEC-INDEX-INTERFACE.md` and `HOVER-INTERFACE.md` describe those stand-ins.
Read them first. This note lists what was added and repeats the rules C-39
depends on. The workspaces and reports are in `testSaveFixtures.ts`.

The contract is spec-vscode 10.2.0. The tests call `activate` and
`deactivate` and no other exported product symbol. Every other test file is
unchanged and must still pass.

Eight of the 35 tests pass before the change. See "Tests that pass before the
change".

## Terms

- Save: the stand-in calls every handler that activation registered with
  `vscode.workspace.onDidSaveTextDocument`, once each, with one document.
- Outside change: the test writes a file on the in-memory disk and calls no
  handler. No file watcher event is fired, in any test.
- Run: one `coverage --json` process, counted when the client calls
  `execFile`.
- Quiet: no CLI answer is on its way and no new CLI request has come for ten
  turns of the event loop. A request the test holds does not count as on its
  way, so the product can be quiet while one is held.
- Silent: for 5 seconds of simulated time the product did none of the
  things listed under "Silent" in "Time and waiting".

## What runs for real

- `activate()` and everything it calls in `extension.ts`.
- `SpecterClient`: its arguments, its queue, its JSON reading and its key
  conversion.
- Manifest discovery through `resolveManifestPath`.

`planBinaryResolution` is replaced. The CLI resolves to
`/opt/specter/bin/specter`. Each test loads a fresh copy of the extension.

## What the tests drive

| Action | How the test does it |
| --- | --- |
| Save a file | Every handler registered with `onDidSaveTextDocument`. |
| Run Sync | The registered `specter.runSync` command. The first three AC-111 tests, the fifth AC-110 test and the sixth AC-106 test. |
| Remove a folder | Every handler registered with `onDidChangeWorkspaceFolders`. AC-108 case_c only. |
| Read the stored report | The registered hover providers, on a spec file. |
| Read the Coverage tree | The tree data provider registered for the view `specterCoverage`, and its `onDidChangeTreeData` event. The sixth AC-104 test and the two schedule tests of AC-111. |

No test fires `onDidChangeTextDocument`, `onDidChangeActiveTextEditor` or a
file watcher event.

### A save

When a save changes a file, the test writes the new text to the in-memory
disk first. Some saves leave the text as it is. The document the handlers
get holds the text on that disk. So `document.getText()` and a read of the
file through `fs` give the same text.

The document has `uri`, `fileName`, `languageId`, `lineCount`, `getText`,
`lineAt`, `offsetAt`, `positionAt` and `getWordRangeAtPosition`. The
language is `typescript` for `.ts`, `python` for `.py`, `yaml` for `.yaml`
and `plaintext` for `.md`.

The test calls the handlers and does not wait for the promises they
return. It then waits in one of the three ways of "Time and waiting".
Unless the test holds a call, or has set a hold for a call of this save,
it waits until the product is silent. A handler may do
its work before it returns, or schedule it and return. A handler whose promise is rejected fails the test at the next
wait, or at the end of the test.

The same holds for everything else the tests start: `activate()`, the
Run Sync command and the folder change handlers. None of them is awaited.

Two kinds of call are awaited, with the clock standing still: a hover
request to a registered hover provider, and the first read of the Coverage
view, which calls `getChildren` and `getTreeItem` of the tree provider.
Each must answer without a timer. A read that a tree event started runs
while later waits move the clock. In the sixth AC-106 test the hover is
asked while a `parse` call of the folder is held, so it must also answer
without the CLI.

### After activation

Every test calls `activate()`, waits until the product is silent, and then
checks four things: no
error message was shown, at least one hover provider is registered, at
least one save handler is registered, and every directory with a scripted
report has received a `coverage` request.

## Time and waiting

Every test runs on a simulated clock. Jest fake timers replace `Date`,
`performance.now()`, `process.hrtime`, `setTimeout`, `clearTimeout`,
`setInterval` and `clearInterval`. `setImmediate`, `process.nextTick` and
promises stay real, because the stand-ins answer on real turns of the event
loop.

- The clock is installed before the extension module is loaded. It starts
  at 2026-01-01T00:00:00Z.
- It stands still except where the test moves it. All three clocks move
  together, and a timer fires when the simulated time reaches it.
- No test waits for wall-clock time.

So the product may request a refresh at once or from a timer. It may keep
the 60 second rule by reading a clock or by a timer.

### Timer functions from a module

The tests replace the modules `timers` and `timers/promises`, under those
names and under `node:timers` and `node:timers/promises`.

| Function | In the tests |
| --- | --- |
| `setTimeout`, `clearTimeout`, `setInterval`, `clearInterval` of `timers` | Each call goes to the global function, so it runs on the simulated clock. `util.promisify` of this `setTimeout` does too. |
| `promises` of `timers` | The replaced `timers/promises` of the next row. |
| `setTimeout` and `scheduler.wait` of `timers/promises` | Built on the global `setTimeout`, so they run on the simulated clock. Both honor the `signal` option. |
| `setImmediate` of either module, and `scheduler.yield` of `timers/promises` | Real, as the global `setImmediate`. |
| `setInterval` of `timers/promises` | Not replaced. It runs on the wall clock, which no test waits for. This is a limit of the tests. |
| `AbortSignal.timeout()` | Not replaced. It runs on the wall clock too. |

### Three ways to wait

C-39 sets no deadline for a refresh. The tests add none on purpose. What
they can see has limits, and "Silent" states them. They wait in three ways. In each, the test moves the clock in steps of 100 ms. After
each step it waits for quiet, so timers, promises and CLI answers all get
their turn.

| Wait | Ends | Used for |
| --- | --- | --- |
| For an event | When the expected thing has happened. | A held call that must arrive. A held run that the client must cancel. |
| Until silent | When the product has been silent for 5 seconds. | After activation, after every save for which the test holds no call and has set no hold, after a held answer is released, and after the Run Sync of the AC-111 control. |
| A fixed 5 seconds | After 5 seconds. | While the test holds a call and lets time pass. |

A wait for an event has a watchdog of 60 simulated seconds, so that a test
whose event never comes ends. The test then fails on the assertion that
names the event.

### Silent

The product is silent when, through 5 seconds of simulated time, all of
this holds:

- No CLI request started and none was answered.
- No CLI request was open or held.
- The product attempted no file read.
- No notification was shown and no Output line was written.
- No tree provider fired a change event.

So no coverage run and no index build is in flight. Every count of calls,
every list of notifications and every hover that belongs to a save is read
when the product is silent. There is one exception. The sixth AC-106 test
also reads a count and a hover while it holds a `parse` call.

The 5 seconds are how long the tests look before they say that nothing
more will happen. They are a limit of what the tests can see, not a time
the product has to meet:

- A refresh may start any time before the product has been silent for 5
  seconds. For a save with nothing else going on, a refresh started from a
  timer of 5000 ms is seen and one of 5001 ms is not.
- Once it has started, each thing it does that is in the list above puts
  the silence off. A pause of more than 5 seconds between two such things
  ends the wait, and what comes after the pause is not seen for that save.
- A refresh that starts only after 5 seconds of silence is not seen. A test
  that expects a run then finds none.
- The wait gives up 60 simulated seconds after it began, and the test
  fails. So the activity has to end within 55 seconds.

Where a test moves the clock to a stated time, it moves it in one jump and
then waits for quiet. Timers due on the way fire in order during the jump.
A CLI request started during such a jump is counted for no save. If the
product went silent later than the stated time, by up to 5 seconds, the
clock is not moved and the next step happens that much late. It never
happens early.

A wait for quiet fails after 2000 turns of the event loop without quiet. So
a product that keeps starting CLI requests fails the test.

## The CLI seam

The seam is the one of `HOVER-INTERFACE.md`: `child_process.execFile` is
replaced, a `coverage` request gets the report scripted for its `cwd`, a
`parse` request gets the answer scripted for its file, `check` gets
`diagnostics: null` with a zero `summary` and exit 0, and `diff` fails as
outside a git repository.

One answer is new:

| Script | Answer |
| --- | --- |
| Coverage with no document | Empty stdout, one line on stderr, exit 2. The client rejects, because there is nothing to read. |

Only spec files have a `parse` answer. A `parse` of a test file, of
`helper.ts`, of `notes.md` or of the manifest is an unrecognized request.
It is recorded, and the test fails after it ends. An `execFile` call for
any binary other than the Specter CLI, `git` included, is unrecognized in
the same way.

After each test the tests wait for quiet once more and require two things:
the product did not run away, and it did go quiet. See "A product that
does not stop". Then `deactivate()` is called. It must not throw. Then the
unrecognized requests and the overlap records must both be empty. The
overlap rule is the one of C-04: two CLI processes are never live in one
directory at once. A held request counts as live until the client cancels
it.

### A product that does not stop

C-39 owes one attempt for a qualifying save and no further run. A product
that keeps starting runs must fail a test. It must not keep the test run
from ending. Two things in the harness see to that.

The call cap. The CLI stand-in answers at most 200 requests in one test.
The busiest test of the extension suite starts 14 with the product as it
is. It starts 21 with a change that passes all 35 tests of this file,
counted on a full run of the suite with that change. Every request past
the
cap is held and never answered, so the product waits on it. From then on
each wait for quiet fails with an error that begins `CLI stand-in:
runaway.` and gives the number of requests by command and the first
request held. A rejected call would not stop such a product, because a
failed run can be retried just as fast.

When a test of this file ends, the product is first given the turns to go
quiet. If it ran into the cap, or was still starting calls after 2000
turns, the test fails and `deactivate()` is not called for it. Canceling
the outstanding call of a product that retries at once would make it loop
without ever calling the stand-in again.

The watchdog. Product code can also loop without calling the stand-in at
all, by awaiting in a loop a call that is rejected at once. A call on a
client that was disposed is such a call, and AC-108 case_c disposes one
during the test. Such a loop never returns to the event loop, so no
timeout of the test runner can fire. For that the tests of this file arm a
watchdog in a worker thread:

- The test thread runs a heartbeat: a real timer that fires every 250 ms.
  It is the real timer function, not the simulated one. It fires whenever
  the event loop of the test thread turns, whatever the test waits for, and
  it cannot fire while that loop does not turn.
- The watchdog thread reads the heartbeat once a second. When a test is
  running and the heartbeat has not moved for 20 seconds of wall-clock
  time, it writes a line to stderr and ends the process with SIGKILL. The
  start of each test counts as one beat, so time before the test does not
  count.
- The line starts `specter test watchdog:`. It says that the event loop
  did not turn for 20 seconds, and it names the test. It does not say why.
  The watchdog cannot know the cause.

A test that waits a long time is not ended by the watchdog, as long as its
event loop turns. With the watchdog armed, a wait of 25 real seconds with
no call to any stand-in is left alone. The timeout of the test runner for
one test is a separate limit and still applies. A debugger that pauses the
test thread for 20 seconds does trip the watchdog, because the heartbeat
stops too.

What a maintainer sees after the watchdog has ended a test depends on how
Jest runs:

| | In band: `--runInBand`, or a run of one test file | With two or more workers |
| --- | --- | --- |
| The run | Ends at once. Test files that had not started do not run. | Goes on. The other test files run to their end. |
| Exit code | 137, from SIGKILL. | 1. |
| Terminal | The lines of the files that finished, then the watchdog line. No summary. | The watchdog line, then `FAIL` for this file with `A jest worker process ... was terminated by another process: signal=SIGKILL`, then the summary. |
| Summary counts | None. | The tests of this file are not counted, not even those that had passed. |
| `junit.xml` | Not written. | Written, with no entry for this file and no failure. |

The name of the test that hung appears in one place only: the watchdog
line on stderr. It is not in the Jest summary and not in `junit.xml`. So
after such a run, `junit.xml` says nothing about the criteria of this
file, neither passed nor failed. Read the exit code and the terminal, not
`junit.xml` alone.

The other test files that use the harness get the call cap through the
wait for quiet. They do not arm the watchdog, and they still call
`deactivate()` after a test that ran away.

### Canceling a call

The stand-in sees a cancellation in two ways: the client calls `kill()` on
the process object, or it aborts the `AbortSignal` it gave to `execFile` as
the `signal` option. Either one marks the request as canceled. A request
canceled through the signal ends, when the test lets it end, with an
`AbortError` whose `code` is `ABORT_ERR`. A request canceled by `kill()`
ends as a killed child does.

### Counting calls

Before each save whose calls it counts, the test notes how many CLI
requests have started. "Calls for the save" are the requests that started
after that point and before the product is silent again. A call that was
requested earlier and started later is counted. Calls from activation are
never counted.

| Count | Requests counted |
| --- | --- |
| Coverage calls in a folder | `coverage` requests with that folder's manifest directory as `cwd`. |
| Coverage calls | `coverage` requests in any directory. AC-106 uses this. |
| Parse calls for a file | `parse` requests that name that file. |
| Check calls | `check` requests in any directory. |

Every count is read when the product is silent, but for the one count the
sixth AC-106 test reads while it holds a `parse` call.

## The host seam

These parts of the `vscode` stand-in are new. The tests of the other two
notes do not read them.

| Host call | What the stand-in records |
| --- | --- |
| `showInformationMessage`, `showWarningMessage`, `showErrorMessage` | The kind, the text, every argument after the text, and `Date.now()` at the call, which is the simulated time. |
| `createStatusBarItem` | The item. The test reads its `text`. |
| `createTreeView(id, { treeDataProvider })` and `registerTreeDataProvider(id, provider)` | The view ID and the provider. The stand-in also subscribes to the provider's `onDidChangeTreeData`, records each event, and reads the tree as "The Coverage view" describes. |
| `createTextEditorDecorationType` | The type object it returned. |
| `window.visibleTextEditors` | The editors a test opened. Each records its `setDecorations(type, options)` calls. |
| `OutputChannel.appendLine` | The line. This was already recorded. |

`window.visibleTextEditors` is empty in every test but the first five of
AC-104.
There it holds one editor, on `a.test.ts`, opened after activation. At a
save of `a.test.ts` the stand-in gives that editor the saved document
first. So `editor.document` and the document the handlers get are the same
object.

Three more facts about the host stand-in, in all 35 tests:

- `window.activeTextEditor` is undefined.
- `workspace.getConfiguration().get(key, fallback)` returns the fallback.
- Each `show...Message` call returns a promise of `undefined`.

## How results are read

| Value | How it is read |
| --- | --- |
| Constraint hover line | A whole line of the hover on `C-01` in the `id: C-01` line of a spec file: `  - AC-01 (covered)`, `  - AC-01 (uncovered)` or `  - AC-01 (not measured)`. |
| Notification | Every `show...Message` call since the point noted before the save, of any kind, in order. Each is read as the call name, the text, and whether an argument after the text is an object with `modal: true`. |
| Drop message | Exactly `showInformationMessage`, the text `Specter: <spec ID> dropped below threshold (T<tier>).`, and no `modal: true`. Other arguments after the text are not read. |
| No notification | The list of notifications since that point is empty. A warning or an error message counts. |
| Failure line | An Output line, written since that point, that contains `coverage failed for`. This is the line AC-59 defines. AC-108 case_c also requires that the line contains the path of the folder. |
| No failure line | No Output line written since that point contains both `coverage failed for` and the path of the removed folder. AC-108 case_c uses it. |
| Status bar | The `text` of the status bar items. AC-12 defines it. |
| Coverage tree | The rows a view shows. See "The Coverage view". A row names `a.test.ts` when its label is `a.test.ts`, its `resourceUri` is that file, or its tooltip contains `a.test.ts`. |
| Drift decorations | The `setDecorations` calls on the visible editor. |

Each "no notification" and "no failure line" check sits in a test that also
has a save where the message or the line appears. Each zero count of
coverage calls sits in a test where a count of coverage calls reads 1 for
another save. Two zero checks have a weaker pair. The parse count for
`a.test.ts` in AC-104 is paired with the parse count for the spec file. The
check that activation ran no coverage in `/work/plain` has no pair.

### The Coverage view

The tests read the tree the way a sidebar that is open reads it.

1. The view is shown once: the stand-in reads the whole tree, with
   `getChildren` from the root down and `getTreeItem` for each element.
2. After that it reads again only what the provider invalidates through
   `onDidChangeTreeData`, and it reads when the event arrives. The read
   starts when the synchronous code that fired the event has run to its
   end, and after any earlier read has finished. It gets what the provider
   answers at that moment.
3. The event may carry nothing, one element, or an array of elements:
   - `undefined` or `null`: the whole tree is read again.
   - One element: its item and everything below it are read again, with
     `getTreeItem` and `getChildren` called on that element.
   - An array: each element of it is handled in turn, as above. An empty
     array starts no read.
4. An element counts only if it is the same object the view got from
   `getChildren` in its last read. Any other object is ignored.
5. When the test asks for the rows, the stand-in finishes the reads that
   events have started and returns what the view holds. It makes no new
   read of its own.

So the view shows what the provider answered at the time of the last event
that covered a row, not what it would answer now. A provider that fires no
event leaves the view as it was first read. An event leaves the old rows
in the view when the product stores the new report only after an `await`
that follows the event, as it does when the event comes before the
coverage call. An event fired just before the report is stored, with no
`await` between the two, is read with the new report. Any number of events
is accepted. No test calls a refresh method of the product.

The `TreeView` object that `createTreeView` returns has `visible`, which is
always true, `onDidChangeVisibility`, which never fires, `reveal` and
`dispose`.

An event for one element helps only if the new read of that element no
longer gives the file row. The provider as it is today builds new element
objects at each read of the root and answers `getChildren` of an element
from the children built with it. With that provider an event for the whole
tree is the one that changes what the view shows.

### The spec save control

Eight tests end with a save of the `payments` spec file, at a point where
`payments` is below its threshold. They require what a spec file save does
today: exactly one coverage call in the folder, and notifications that are
exactly the `payments` drop message. This is the rule of AC-55 and AC-18,
which C-39 keeps. The eight are case_c and case_d of AC-105, the four
listed cases and the sixth test of AC-106, and case_b of AC-108.

Both AC-107 tests and the third AC-104 test also save a spec file and read
only counts of that save. See their sections.

## Workspaces

### Specs

| Spec | Tier | Threshold | Criteria | File |
| --- | --- | --- | --- | --- |
| `payments` | 2 | 80 | AC-01, AC-02 | `specs/payments.spec.yaml` |
| `auth` | 1 | 100 | AC-01 | `specs/auth.spec.yaml` |
| `notes` | 3 | 50 | AC-01 | `specs/notes.spec.yaml` |

Each spec has status `approved` and one constraint, `C-01`. Every criterion
references `C-01`.

### File text

Each test file ends with the line `test('fixture', () => {});`. The lines
before it are these:

| Name here | Lines |
| --- | --- |
| plain | none |
| plain, edited | `// an unrelated edit` |
| both | `// @spec payments`, `// @ac AC-01`, `// @ac AC-02` |
| both, edited | the three lines of "both", then `// an unrelated edit` |
| first | `// @spec payments`, `// @ac AC-01` |
| first, edited | the two lines of "first", then `// an unrelated edit` |
| second | `// @spec payments`, `// @ac AC-02` |
| spec only | `// @spec payments` |
| auth | `// @spec auth`, `// @ac AC-01` |
| notes | `// @spec notes`, `// @ac AC-01` |

Other files:

- `helper.ts`, plain: `export const helper = 1;`.
- `helper.ts`, annotated: `// @spec payments`, `// @ac AC-02`, then the plain
  line.
- `helper.ts`, strings: see AC-106.
- `checks/pay_check.py`, plain: `def test_fixture():` and an indented `pass`.
- `checks/pay_check.py`, annotated: `# @spec payments`, `# @ac AC-01`,
  `# @ac AC-02`, then the two plain lines.
- `notes.md`: a heading, and after its save one more paragraph.

### Manifests

- Default: `schema_version: 1`, `system.name: fixture` and
  `settings.specs_dir: specs`.
- Glob: the default with `settings.tests_glob: "checks/**/*.py"`.
- Commented: the default with `# @spec payments` as a new first line.
- Invalid: the default with `settings.bogus_key: 1`.

The stand-in never reads a manifest. The product finds it by walking up
from the folder.

### Reports

A scripted report has the shape the real CLI writes for
`coverage --json --strictness annotation`. `HOVER-INTERFACE.md` lists the
fields under "Reports". The tables below give `covered_acs` and
`test_files` for each entry. `uncovered_acs` holds the other criteria of the
spec, `no_test_acs` equals it, and `passes_threshold` is
`coverage_pct >= threshold`. Paths are relative to the manifest directory.
In a report with `auth`, the `auth` entry comes first.

The refusal is `entries: []`, a zero `summary`, `spec_candidates_count: 0`
and `stop_reason` with `kind` `manifest_error`. Its `message` is the text
the CLI writes for the invalid manifest. It names the manifest path and the
key `settings.bogus_key`.

A report with a failing threshold, and the refusal, exit 1 with the
document on stdout, as the real CLI does.

### One folder

Unless a section says otherwise, the open folder is `/work/project`, with
the default manifest in it. That directory is also where its CLI runs.

## AC-104

Six tests. The first five run the same steps.

| File | Start | After the save |
| --- | --- | --- |
| `a.test.ts` | both | plain |
| `payments` entry | covered `[AC-01, AC-02]`, files `[a.test.ts]` | covered `[]`, files `[]` |

1. Activate. Open `a.test.ts` in a visible editor. Read the hover.
2. Write `a.test.ts`, script the second report, save `a.test.ts` and wait
   until the product is silent.

| Test | Requires |
| --- | --- |
| One run | Coverage calls in the folder: exactly 1. |
| Hover | Before: `  - AC-01 (covered)`. After: `  - AC-01 (uncovered)` and `  - AC-02 (uncovered)`. |
| Parse and check | Parse calls for `a.test.ts`: 0. Check calls: 0. Parse calls for the spec file: exactly 1. Then a spec file save, which must make exactly 1 check call. |
| Message | The notifications are exactly one drop message, for `payments` and `T2`. |
| Drift | No `setDecorations` call on the editor before the save. At least one after it. The type of each call is one that `createTextEditorDecorationType` returned. |

The drift test does not read the options of the call. The saved text holds
no `@spec` line.

### The Coverage view test

The sixth test is the sidebar of C-39. It has no visible editor.

1. Activate. Show the Coverage view. Requires a row labeled `payments` and
   at least one row that names `a.test.ts`.
2. Write `a.test.ts` plain and script the second report. The next
   `coverage` request is held. Save `a.test.ts`. The test waits for the
   request to arrive and requires that it does.
3. While the request is held, 5 seconds pass. The view finishes every read
   that an event has started so far. What it shows at this point is not
   checked.
4. The held answer is released, and the test waits until the product is
   silent.

It then requires:

- From the read in step 1 to the end, the provider fired at least one
  `onDidChangeTreeData` event.
- The view has a row labeled `payments` and no row that names `a.test.ts`.

The view reads at the time of each event, as "The Coverage view" says. So
an event fired only before the coverage call makes the view read the old
report, and the file row stays: the test fails. An event after the new
report is stored is the one that removes the row. The test accepts an
event for the whole tree, for an element the view shows, or for an array of
such elements, and any number of events.

## AC-105

Four tests, one per case. Each case starts from its own activation.

Start of case_a, case_c and case_d:

| File | Text |
| --- | --- |
| `a.test.ts` | first |
| `b.test.ts` | plain |
| `helper.ts` | plain |
| `payments` entry | covered `[AC-01]`, files `[a.test.ts]` |

| Case | Saved file, new text | Report after the save |
| --- | --- | --- |
| case_a | `b.test.ts`, second | covered `[AC-01, AC-02]`, files `[a.test.ts, b.test.ts]` |
| case_c | `b.test.ts`, spec only | covered `[AC-01]`, files `[a.test.ts, b.test.ts]` |
| case_d | `helper.ts`, annotated | covered `[AC-01]`, files `[a.test.ts]`, as at the start |

case_b uses the glob manifest. `checks/pay_check.py` is the only file
beside the manifest and the spec file. At the start it is plain and the
entry has covered `[]` and files `[]`. It is saved annotated, and the report
is covered `[AC-01, AC-02]`, files `[checks/pay_check.py]`.

Each case requires exactly 1 coverage call in the folder and no
notification for the save.

| Case | Hover after the save | Then |
| --- | --- | --- |
| case_a | `  - AC-02 (covered)`. It read `(uncovered)` before. | `b.test.ts` is saved plain again, with the start report. The notifications of that save are exactly the `payments` drop message. |
| case_b | `  - AC-01 (covered)`. It read `(uncovered)` before. | `checks/pay_check.py` is saved plain again, with the start report. The same drop message. |
| case_c | Not read. | The spec save control. |
| case_d | `  - AC-02 (uncovered)` | The spec save control. |

## AC-106

Six tests. The workspace has two folders: `/work/project`, as at the start
of AC-104, and `/work/plain`, which has no manifest above it. Each of the
four listed cases first requires that activation ran no coverage request in
`/work/plain`.

Files beside the AC-104 start: `/work/project/notes.md`,
`/work/project/helper.ts` (plain) and `/work/plain/c.test.ts` (plain).

| Case | Saved file | New text |
| --- | --- | --- |
| case_a | `/work/project/notes.md` | One more paragraph. No annotation. |
| case_b | `/work/project/helper.ts` | The four lines below. |
| case_c | `/work/plain/c.test.ts` | first |
| case_d | `/work/project/specter.yaml` | The commented manifest. |

`helper.ts` of case_b:

```ts
export const one = '// @spec payments';
export const many = `
// @spec payments
`;
```

Each case is its own test with its own activation. After the save it
requires:

- Coverage calls in any directory: 0.
- No notification.
- The hover line `  - AC-01 (covered)`.

Then `a.test.ts` loses its annotations as an outside change, the report is
the 0 percent one of AC-104, and the spec save control runs.

The fifth test is not one of the listed cases. It applies the first
sentence of AC-106 to a file that an earlier measurement listed:

1. `a.test.ts` is saved plain, with the 0 percent report. Requires exactly 1
   coverage call in the folder and exactly the `payments` drop message.
2. `a.test.ts` is saved again as "plain, edited". The last completed
   measurement lists no test file, the text selects no spec, and no run is
   outstanding. Requires 0 coverage calls in any directory and no
   notification.

### The index build does not count as outstanding

The sixth test is not one of the listed cases either. C-39 says that a run
is outstanding "until its report is taken in or it fails or is canceled",
and that "The index build that follows an intake does not extend that
time."

1. `a.test.ts` is written plain as an outside change, and the script is the
   0 percent report. The test arms a hold for the first `parse` of the spec
   file that starts after the next `coverage` answer of the folder. Run
   Sync is invoked. The test waits for that `parse` request to arrive and
   requires that it does. This is the index build of the Run Sync report,
   and it now waits.
2. Requires the hover line `  - AC-01 (uncovered)`, which shows that the
   report was taken in. Requires that no `coverage` request of the folder is
   open or held.
3. `notes.md` is written with one more paragraph and saved. Then 5 seconds
   pass. Requires 0 coverage calls in any directory since before the save.
4. The held `parse` answer is released, and the test waits until the
   product is silent. Requires again 0 coverage calls in any directory
   since before the save.
5. The spec save control.

A product that treats the run as outstanding until its index build ends
lets the save of step 3 qualify. Its run cannot start while the `parse`
call is held, because the calls of a folder run one at a time. It starts
in step 4, once the call is released, and the count of step 4 is then 1.

## AC-107

Two tests. The open folders are `/A` and `/B`, each with the default
manifest and the `payments` spec file.

| Folder | `a.test.ts` | `b.test.ts` | `payments` entry |
| --- | --- | --- | --- |
| `/A` | both | plain | covered `[AC-01, AC-02]`, files `[a.test.ts]` |
| `/B` | both | both | covered `[AC-01, AC-02]`, files `[a.test.ts, b.test.ts]` |

save_1: `/A/b.test.ts` is saved as "plain, edited". save_2: `/A/a.test.ts`
is saved plain, and the report of `/A` is covered `[]`, files `[]`.

| Test | Requires |
| --- | --- |
| save_1 | Coverage calls after save_1: 0 in `/A`, 0 in `/B`. Then a save of the spec file of `/A`: 1 call in `/A`, 0 in `/B`. Then a save of the spec file of `/B`: 0 in `/A`, 1 in `/B`. |
| save_2 | After save_1: 0 and 0. After save_2: 1 in `/A`, 0 in `/B`. Hover in `/A`: `  - AC-01 (uncovered)`. Hover in `/B`: `  - AC-01 (covered)`. The notifications since before save_1 are exactly one `payments` drop message. Then a save of the spec file of `/B`: 0 calls in `/A`, 1 in `/B`. |

## AC-108

Three tests.

### case_a

Start of AC-104.

1. `a.test.ts` is written plain. The coverage script is "no document". Save.
   Requires at least one failure line, exactly 1 coverage call in the
   folder, no notification, and the hover line `  - AC-01 (covered)`.
2. The script becomes the 0 percent report. The file is saved again with
   the same text. Requires exactly 1 coverage call and exactly the
   `payments` drop message.

The count in step 1 is not an expected output of AC-108. It comes from
C-39: a save with no run outstanding requests exactly one run.

### case_b

Start of AC-104.

1. The invalid manifest is written as an outside change. `a.test.ts` is
   saved as "both, edited", and the script is the refusal. Requires exactly
   1 coverage call, no notification, and the hover line
   `  - AC-01 (not measured)`.
2. The default manifest is written back as an outside change. `a.test.ts`
   is saved plain, with the 0 percent report. Requires exactly 1 coverage
   call, no notification, and the hover line `  - AC-01 (uncovered)`.
3. The spec save control.

At step 2 the stored report is the refusal and the saved text is plain. The
last completed measurement, from activation, lists `a.test.ts`. AC-108 says
that this is why the save still qualifies.

### case_c

The host stand-in cannot remove the first workspace folder, because the
editor restarts extensions for that. So this test opens two folders,
`/work/kept` and `/work/removed`, each as at the start of AC-104, and
removes the second.

1. `/work/removed/a.test.ts` is written plain and the script of that folder
   is the 0 percent report. The next `coverage` request in that folder is
   held. The file is saved. The test waits for the request to arrive and
   requires that it does.
2. `/work/removed` is removed from the workspace. The folder change handlers
   are called and not awaited. The test waits until the client has canceled
   the held process, by `kill()` or through the `signal` option, and
   requires that it has. When the handlers return is not checked.
3. The held process is let go and ends as a canceled one does. The test
   waits until the product is silent. It then requires, all since before
   the save:
   - No notification.
   - Exactly 1 coverage request with `/work/removed` as `cwd`. That is the
     canceled one.
   - No Output line that contains both `coverage failed for` and
     `/work/removed`.
4. Control, in `/work/kept`: `a.test.ts` is saved plain with the "no
   document" script. At least one Output line since that save must contain
   both `coverage failed for` and `/work/kept`. The check of step 3 for
   `/work/removed` is made again and must still find no line. Then the
   script is the 0 percent report, the file is saved again, and the
   notifications of that save must be exactly the `payments` drop message.

The check of step 3 reads only lines that name the removed folder. AC-59
puts the folder in the line: `coverage failed for <folder>: <message>`. The
control of step 4 requires the folder path in the line of the folder that
stayed, so a product that names the folder another way fails there and not
silently in step 3. Coverage runs and Output lines of other folders are not
counted in step 3.

Step 4 repeats the two saves of case_a in the folder that stayed and
checks only the failure line and the message. It shows that both can appear
in the same run of the extension.

## AC-109

Four tests. Each runs the six saves below. The folder holds `auth` and
`notes`, `auth.test.ts` and `notes.test.ts`.

| State | `auth.test.ts` | `notes.test.ts` | `auth` entry | `notes` entry |
| --- | --- | --- | --- | --- |
| Both covered | auth | notes | covered `[AC-01]`, files `[auth.test.ts]` | covered `[AC-01]`, files `[notes.test.ts]` |
| Auth dropped | plain | notes | covered `[]`, files `[]` | as above |
| Both dropped | plain | plain | covered `[]`, files `[]` | covered `[]`, files `[]` |

Activation is in the state "both covered".

### The clock of the schedule

The rate rule counts from a message, and a product may show the message
some time after the save. So the times of AC-109 are kept on the clock of
the notifications:

1. save_1 comes right after activation. The test waits until the product
   is silent.
2. Time 0 is the simulated time at which the `auth` drop message of save_1
   was shown. The stand-in records that time with the call.
3. Every later save is at its listed number of seconds after time 0.

| Save | Seconds after time 0 | Saved file | State after it |
| --- | --- | --- | --- |
| save_1 | at or before 0 | `auth.test.ts` | Auth dropped |
| save_2 | 10 | `auth.test.ts` | Both covered |
| save_3 | 30 | `auth.test.ts` | Auth dropped |
| save_4 | 40 | `auth.test.ts` | Both covered |
| save_5 | 61 | `auth.test.ts` | Auth dropped |
| save_6 | 80 | `notes.test.ts` | Both dropped |

For each later save the test moves the clock to that time, writes the
file, scripts the report and calls the save handlers. Then it waits until
the product is silent and reads the counts and the notifications of that
save. AC-109 gives no time for save_6. The test puts it at 80 seconds.

A product that shows the message in the instant of the save sees save_1 at
0 and the other saves at exactly 10, 30, 40 and 61 seconds, as AC-109 lists
them. For a product that shows it later, this holds whatever each refresh
takes:

- The drop of save_3 is decided between 30 seconds after the message and
  the end of that save's wait. That is inside the 60 second window, so no
  message may follow.
- The drop of save_5 is decided 61 seconds after the message or later. The
  whole window has gone, so the message must follow.

If no `auth` drop message follows save_1, time 0 is the time save_1 was
made. The tests that read the notifications of save_1 then fail on that
assertion.

When the product is not yet silent at the time of a save, the save is made
late, by up to 5 seconds, as "Silent" says. When it would be more than 5
seconds late, the test fails with an error that says so. For a save made
on time and a next save 10 seconds after it, that means activity that
lasts more than 10 seconds. After a save that was itself late, the room is
smaller by that lateness. This is a limit of the tests.

### What the tests require

| Test | Requires |
| --- | --- |
| One run each | Coverage calls in the folder for each save: 1, six times. |
| save_1 and save_5 | The notifications of each are exactly the drop message for `auth` and `T1`. |
| save_2, save_3, save_4 | No notification for any of the three. save_1 and save_5 show the message, as above. |
| save_6 | No notification. save_5 shows the message. Status bar: see below. |

Status bar, read when the product is silent after save_5 and after save_6.
Before, exactly one
item's text matches `Specter: 2 specs · <number>% · 1 failing`. After,
exactly one matches `Specter: 2 specs · <number>% · 2 failing`, and no
item's text contains `1 failing`. The percentage must be written in
digits. Its value is not checked.

## AC-18

One test, under its own title, `[spec-vscode/AC-18] ...`, so that a test
runner report gives AC-18 a result from the save handlers. It carries
`// @ac AC-18`. It runs the six saves of AC-109 on the same clock and
requires the outputs AC-18 lists for a test file save:

| AC-18 input | Save | Requires |
| --- | --- | --- |
| save_a | save_1 | Exactly the drop message for `auth` and `T1`. |
| save_b | save_3, 30 seconds after the message | No notification. |
| save_c | save_5, 61 seconds after the message | Exactly the drop message for `auth` and `T1`. |
| save_d | save_6, the tier 3 drop | No notification, and the status bar check of AC-109. |

The helper tests of AC-18 in `coverage.test.ts` are unchanged.

## AC-110

Five tests. The first three run the saves below. The folder holds
`payments` and `auth`, `a.test.ts` and `auth.test.ts`.

| State | `a.test.ts` | `auth.test.ts` | `payments` entry | `auth` entry |
| --- | --- | --- | --- | --- |
| Start | both | auth | covered `[AC-01, AC-02]`, files `[a.test.ts]` | covered `[AC-01]`, files `[auth.test.ts]` |
| After save_1 | plain | auth | covered `[]`, files `[]` | as at the start |
| After save_2 | first | auth | covered `[AC-01]`, files `[a.test.ts]` | as at the start |
| After save_3 | first, edited | auth | as after save_2 | as at the start |
| After save_4 | first | plain | as after save_2 | covered `[]`, files `[]` |

The clock is the one of AC-109: time 0 is the simulated time at which the
`payments` drop message of save_1 was shown, or the time of save_1 if none
was. After each save the test waits until the product is silent.

| Step | Seconds after time 0 | What happens |
| --- | --- | --- |
| save_1 | at or before 0 | `a.test.ts` is saved. |
| save_2 | 61 | `a.test.ts` is saved. |
| save_3 | 122 | `a.test.ts` is saved. |
| Outside change | after save_3 is silent | `auth.test.ts` is written plain. The `auth` hover is read. |
| save_4 | 183 | `a.test.ts` is saved. When the product is silent the `auth` hover is read. |

Each later save is 61 seconds or more after the message of save_1 and
after the save before it. So the rate rule cannot be what keeps save_2,
save_3 and save_4 without a message.

| Test | Requires |
| --- | --- |
| save_1 | The notifications are exactly the `payments` drop message. |
| save_2 and save_3 | save_1 shows the message. save_2 and save_3 each make exactly 1 coverage call and show no notification. |
| save_4 | The `auth` hover reads `  - AC-01 (covered)` before save_4. save_4 makes exactly 1 coverage call and shows no notification. The `auth` hover then reads `  - AC-01 (uncovered)`. Then the two control saves below. |

Control saves of the save_4 test. Each comes when the product is silent
after the save before it, with no clock move. `auth.test.ts` is saved with
its two lines back, and the report is the one after save_2: no
notification. Then `auth.test.ts` is saved plain, with the report after
save_4: the notifications are exactly the drop message for `auth` and `T1`.

The fourth test is not one of the listed saves. C-39 lets either entry list
the saved file. In every listed save that shows a message, the earlier
entry lists it. This test is the case where only the later entry does.

| File | Start | After |
| --- | --- | --- |
| `a.test.ts` | first | first |
| `b.test.ts` | second | plain, as an outside change |
| `c.test.ts` | plain | spec only, saved |
| `payments` entry | covered `[AC-01, AC-02]`, files `[a.test.ts, b.test.ts]` | covered `[AC-01]`, files `[a.test.ts, c.test.ts]` |

It requires exactly 1 coverage call and exactly the `payments` drop message.

### Two saves during one outstanding run

The fifth test is not one of the listed saves either. C-39 says: "A run
that answers several saves is compared for each of them." The start is the
"Start" row of the first table of this section: `a.test.ts` and
`auth.test.ts` are annotated and both specs pass.

1. The next `coverage` request is held. Run Sync is invoked. The test waits
   for the request to arrive and requires that it does. The held answer is
   the start report.
2. The test notes its point for counts and notifications. The script
   becomes the report with both specs at 0 percent: `auth` covered `[]`,
   files `[]`, and `payments` covered `[]`, files `[]`. `a.test.ts` is
   written plain and saved. The test waits for quiet, with no simulated
   time passing. `auth.test.ts` is written plain and saved. Then 5 seconds
   pass.
3. The held answer is released. The test waits until the product is
   silent.

It then requires:

- At least 1 `coverage` request in the folder started after the point of
  step 2. Call the number N.
- The hover lines `  - AC-01 (uncovered)` in the `payments` spec file and in
  the `auth` spec file.
- The drop messages. These are the notifications since that point whose
  text contains `dropped below threshold`. Run Sync shows its own message,
  which is not one of them. Each must be a drop message as "How results are
  read" defines it. They are compared without regard to order.

| N | Drop messages allowed |
| --- | --- |
| 1 | Exactly two: one for `auth` and `T1`, one for `payments` and `T2`. |
| 2 or more | Those two, or the `auth` one alone, or the `payments` one alone. |

With N of 1, the one later run answers both saves. It replaces a report in
which both specs pass with one in which both are below, and each spec's
earlier entry lists one of the saved files.

With N of 2 or more, the first later run makes that drop for the saves it
answers, which is at least one of the two. Every run after it replaces a
report in which both specs are already below, so C-39 gives it no drop.
The test cannot see which save a run answers. So it accepts either message
alone, and both.

No message for either spec was shown earlier in the test, so the rate rule
holds nothing back.

## AC-111

Four tests. For the first two, the start is the folder of AC-104 with
`a.test.ts` plain and the 0 percent report. Both first require the hover
line
`  - AC-01 (uncovered)`. Then they show the Coverage view and require that
it has a row labeled `payments` and no row that names `a.test.ts`.

### schedule_a

1. `a.test.ts` is written as "both". The script is the 100 percent report,
   with files `[a.test.ts]`. The next `coverage` request is held. The file
   is saved. The test waits for the request to arrive and requires that it
   does. The held answer is fixed when the request starts.
2. `a.test.ts` is written plain. The script is the 0 percent report, so
   every `coverage` request that starts from here on gets it. The test notes
   the number of CLI requests. The file is saved, and 5 seconds pass.
3. The held answer is released. The test waits until the product is
   silent.

### schedule_b

1. `a.test.ts` is written as "both", as an outside change. The script is
   the 100 percent report. The next `coverage` request is held. Run Sync is
   invoked. The test waits for the request to arrive and requires that it
   does.
2. As step 2 of schedule_a.
3. As step 3 of schedule_a.

### What both schedules require

- At least 1 `coverage` request in the folder started after the point noted
  in step 2.
- No CLI request of the folder is unanswered.
- The hover lines `  - AC-01 (uncovered)` and `  - AC-02 (uncovered)`.
- The Coverage view has a row labeled `payments` and no row that names
  `a.test.ts`.
- Control: `a.test.ts` is written as "both" as an outside change, the script
  is the 100 percent report, Run Sync is invoked, and the test waits until
  the product is silent. Then at least one row of the view names
  `a.test.ts`.

The two schedule tests do not fix how many runs are queued, and they read
no notification after activation. The tests do not check whether the older
answer was stored before the later one.

The two schedule tests count no tree events. They read what the view shows. The
view shows no test file at the start, so a view that got no event at all
passes the check before the control. But the view reads at each event. In
schedule_b the answer of Run Sync is stored first, and Run Sync fires an
event today, so the view then shows `a.test.ts`. Only an event after the
later report is stored removes it again. The control requires an event
after its Run Sync, because the view shows `a.test.ts` only after a new
read.

### A spec file saved while a run is outstanding

The third test is not one of the two schedules. A run that is outstanding
makes a save qualify only if the saved document can qualify at all, and
C-39 says that such a document "is neither a spec file nor the manifest".
A spec file save has its own rule: `check` and one coverage run, by C-04
and AC-55. The start is the start of AC-104.

1. The next `coverage` request is held. The test notes its first point for
   counts. Run Sync is invoked. The test waits for the request to arrive
   and requires that it does.
2. The test notes its second point. The `payments` spec file is saved with
   its text as it is. Then 5 seconds pass.
3. The held answer is released, and the test waits until the product is
   silent.

It then requires:

| Count | Value |
| --- | --- |
| Coverage calls in the folder since the first point | Exactly 2: the run of Run Sync and the run of the spec save. |
| Coverage calls in the folder since the second point | Exactly 1: the run of the spec save. |
| Check calls since the second point | Exactly 1. It shows that the save was handled as a spec save. |

A product that lets the spec file qualify because a run is outstanding
starts one more coverage run, and both coverage counts are one too high.

### A save made while a requested run waits

The fourth test is not one of the two schedules either. C-39 says that a
run is outstanding "from its request", whatever requested it. A run that a
save has requested is outstanding while it still waits for the folder's
queue. A save made in that time qualifies by the third condition, and it
is owed an answer.

| File | Start | Later |
| --- | --- | --- |
| `a.test.ts` | first | first, edited (saved, step 1) |
| `b.test.ts` | second | plain, as an outside change (step 4) |
| `c.test.ts` | plain | plain, edited (saved, step 3), then spec only as an outside change (step 4) |
| `helper.ts` | plain | annotated (saved, step 2) |
| `payments` entry | covered `[AC-01, AC-02]`, files `[a.test.ts, b.test.ts]` | covered `[AC-01]`, files `[a.test.ts, c.test.ts]` |

The CLI does not read `helper.ts`, so no entry lists it.

Step 1 needs one thing from the product that the steps do not spell out:
after the run of a test save, the index build asks for the spec file with
a `parse` call even when the new report equals the stored one. C-37 has
each completed measurement replace the folder's index as a whole.

1. The test arms a hold for the first `parse` of the spec file that starts
   after the next `coverage` answer. `a.test.ts` is saved as "first,
   edited", and the script is still the start report. The test waits for
   that `parse` request to arrive and requires that it does. Requires that
   no `coverage` request of the folder is open or held. The test does not
   read the stored report here, because it equals the one before. For a
   product that takes a report in and then builds the index, the run of
   this save is no longer outstanding, and its index build keeps the
   folder's queue busy.
2. The test notes its point for counts and notifications. `helper.ts` is
   saved annotated. It qualifies by its text, and no run is outstanding, so
   it requests one. Then 5 seconds pass, with the `parse` call still held.
3. `c.test.ts` is saved as "plain, edited". No report lists it and its text
   selects no spec. Only the run that `helper.ts` requested makes it
   qualify. Then 5 seconds pass.
4. `b.test.ts` is written plain and `c.test.ts` is written as "spec only",
   as outside changes. The script becomes the later report.
5. The held `parse` answer is released, and the test waits until the
   product is silent.

It then requires:

- At least 1 `coverage` request in the folder started after the point of
  step 2. Call the number N.
- The hover lines `  - AC-01 (covered)` and `  - AC-02 (uncovered)`.
- The drop messages, read as in the fifth AC-110 test:

| N | Drop messages allowed |
| --- | --- |
| 1 | Exactly one, for `payments` and `T2`. |
| 2 or more | That one message, or none. Never two. |

With N of 1, the one later run starts after both saves, so it is the
answer to both and is compared for each. It replaces a report in which
`payments` passes with one in which it is below, and the later entry lists
`c.test.ts`. So the message must follow. A product that does not count the
`c.test.ts` save, because the run requested for `helper.ts` has not
started yet, also starts one later run. It compares that run for
`helper.ts` alone, which no entry lists, and shows nothing. The test fails
on that.

With N of 2 or more, the saves got runs of their own, which C-39 allows.
The first of them may store the drop as the answer to `helper.ts` alone
and show nothing. Every run after it replaces a report in which `payments`
is already below, so C-39 gives it no drop. The test cannot see which save
a run answers, so it accepts the message or its absence.

So with N of 2 or more the test cannot tell whether the `c.test.ts` save
was counted. It catches the product that starts exactly one later run and
leaves that save out.

What the harness allows and what it does not:

- Separate attempts are allowed. Each save may get a coverage run of its
  own, and the test does not fix the number of runs.
- Sharing is allowed and not required. One later run may answer both
  saves.
- A save need not wait for anything before it requests its run.
- Overlapping runs in one folder are not allowed. This is the overlap rule
  of C-04, as in every test: the stand-in records a request that starts in
  a directory while another request there is open or held, and the test
  fails if it recorded one. So the runs of the folder start one after the
  other, and none starts while the `parse` call is held.

## Tests that pass before the change

Eight tests pass against the product as it is. They must still pass after
the change.

- AC-104, drift. The drift scan runs after a test file save today.
- AC-106, the four listed cases. No such save starts a run today.
- AC-106, the sixth test. The same reason.
- AC-107, save_1. The same reason.
- AC-111, the third test. A spec file save runs coverage once today, and
  nothing else starts a coverage run for it.

## What the tests need to stay as it is

The tests find results by these names and texts. Where a criterion or
constraint fixes one, it is named beside it.

- The constraint hover lines, as in C-38 and AC-98.
- The drop message text and its call, `showInformationMessage`, by AC-18.
- The words `coverage failed for` in the failure line, by AC-59.
- The status bar text, by AC-12.
- The view ID `specterCoverage` and the command ID `specter.runSync`.
- A spec file save still runs `check` and one coverage run, by C-04, and
  still shows the message for a spec that is below its threshold, by AC-55.
- Run Sync still stores a new report and fires a tree event, so that the
  Coverage view then shows that report.
- After a report is taken in, the index build still reads the spec file
  with a `parse` call, by C-37. The sixth AC-106 test and the fourth
  AC-111 test hold that call.
- Removing a folder still cancels the call that is outstanding for it.
- The failure line of a coverage run still holds the path of its folder, by
  AC-59.
- The Coverage tree still has a row labeled with the spec ID, and for each
  listed test file a row that names it.

## What no test requires

- A new exported symbol, or a call to any product helper.
- How many save handlers there are, or which of them does the work.
- That saves made while a run is outstanding share one run, or do not.
- When a save handler, the Run Sync command or a folder change handler
  returns, or that its promise waits for the run.
- That the refresh starts in the same turn as the save. "Silent" says what
  the tests can see.
- How many tree events there are, or whether an event is for the whole
  tree, for an element or for an array of elements. "The Coverage view"
  says which element events change what the view shows.
- Whether the client cancels a call by `kill()` or through the `signal`
  option of `execFile`.
- Whether timer functions are the global ones or come from `timers` or
  `timers/promises`.
- Any rule about which text selects a spec beyond the cases in the sections
  above. In those cases a `// @spec <ID>` comment line in a `.ts` file and a
  `# @spec <ID>` comment line in a `.py` file select a spec. These do not:
  a file with no annotation, the line `// an unrelated edit`, the text of
  `notes.md`, and the two strings of the case_b `helper.ts`. The manifest
  starts no run even with `# @spec payments` as a comment line, and neither
  does a file in a folder that is not activated.

## Check against the real CLI

Each state was written to a real directory once and measured with the CLI
built from this repository at the frozen commit, with
`coverage --json --strictness annotation`. The scripted document was
compared with the output as parsed JSON.

| State | Exit | Result |
| --- | --- | --- |
| AC-104 start, and the start of AC-106 and AC-108 | 0 | Identical. |
| AC-104 after the save, and the start of AC-111 | 1 | Identical. |
| AC-105 start of case_a, case_c and case_d | 1 | Identical. |
| AC-105 case_a after the save | 0 | Identical. |
| AC-105 case_c after the save | 1 | Identical. |
| AC-105 case_d after the save | 1 | Identical. |
| AC-105 case_b, start and after the save | 1, 0 | Identical. |
| AC-106, with `notes.md`, the case_b `helper.ts` and the commented manifest on disk | 0 | Identical to the AC-104 start. |
| AC-107, `/A` at the start and after save_2 | 0, 1 | Identical. |
| AC-107, `/B` | 0 | Identical. |
| AC-108 case_b, the invalid manifest | 1 | Identical, with the real path in `message`. |
| AC-109, the three states | 0, 1, 1 | Identical. |
| AC-110, the start and the states after save_1 to save_4 | 0, 1, 1, 1, 1 | Identical. |
| AC-110 fourth test, start and after | 0, 1 | Identical. |
| AC-110 fifth test, both specs at 0 percent | 1 | Identical. |
| AC-111 fourth test: start, after the save of `a.test.ts`, and the later state | 0, 0, 1 | Identical. |

Exit 1 is a threshold miss or the refusal. The `parse --json` documents of
the spec files were compared the same way and were identical.

Two more runs checked what the CLI reads:

- The case_b `helper.ts` text, written as `strings.test.ts` beside a plain
  `a.test.ts`: the report was the 0 percent one, with files `[]`. With
  `// @spec payments` added as a first comment line, the entry listed
  `strings.test.ts`.
- The annotated `helper.ts` text, written as `helper.test.ts` in the start
  of case_a: the entry listed `helper.test.ts` and AC-02 was covered. So
  case_d leaves the report unchanged because of the file's name alone.
