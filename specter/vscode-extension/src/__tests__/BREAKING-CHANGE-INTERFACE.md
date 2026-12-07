# Breaking-change test interface

This note is for whoever implements spec-vscode C-40. You will not see the
test source. This note says what the tests drive, what they send, and how
they read results. It does not say how to build the change.

## Scope

| Tests | File | Criteria |
| --- | --- | --- |
| Contract tests, 26 | `breakingChangeContract.test.ts` | AC-112 to AC-115, and AC-19 |

The contract is spec-vscode 11.0.0. The behavioral tests call `activate` and
`deactivate`. They call no other product function. They do observe the
class `SpecterClient` of `src/client.ts`. See "The client is observed". The
static tests of AC-115 read the product source.

The tests use the stand-ins of `specIndexHarness.ts`.
`SPEC-INDEX-INTERFACE.md`, `HOVER-INTERFACE.md` and `TEST-SAVE-INTERFACE.md`
describe those stand-ins. Read them first. This note lists what was added.
The diff answers and the hold of a diff call were added to
`specIndexHarness.ts`. Nothing that file did before was changed. The host
additions, the process records, the client observation and the switch to
the real CLI are in `breakingChangeHarness.ts`. The spec texts and the real
repository are in `breakingChangeFixtures.ts`.

Five of the 26 tests pass before the change. See "Tests that pass before the
change". No other test file was changed. The 774 tests of the other files
pass before the change and must still pass.

## What the tests require, and on what ground

C-40 leaves several things open, and the tests leave them open too. They
fix no method name, no timestamp format, no wording for the line, no order
among the calls of a save and no way to queue the client's work.

Each requirement below names its ground in the spec.

| Requirement of the tests | Ground |
| --- | --- |
| The save runs `diff --exit-code <file>@HEAD <file>`, and its exit code gives the verdict. | C-40, "The comparison". |
| The client method that the save handler reaches returns a promise that resolves to the verdict itself: an object with `kind`. | C-40, "The verdict": the client hands the save handler the typed result. |
| Exit 10 is `breaking`. Exit 0 is `not-breaking`. Every other code, 11 included, is `no-verdict` with that code. | C-40, "The verdict". |
| A process that cannot start, or that a signal ends while its folder stays active, is `no-verdict` with `exitCode` null and a reason that says what failed. | C-40, "The verdict". AC-113, case_d and case_f. |
| Every save of a spec file in an active folder runs a comparison: a save of an unchanged file, a save made while an earlier comparison still runs, and a save whose coverage run failed. See the note below the table. | C-40, "The comparison" and "What each outcome shows". C-04. |
| Every breaking save shows the warning: `showWarningMessage`, not modal, with the text of AC-19 and the actions View Diff and Dismiss. | C-40, "What each outcome shows", and AC-19. C-40 names no limit on how often. |
| A `not-breaking` save shows nothing and writes nothing. | C-40, "What each outcome shows". |
| A `no-verdict` save writes one line and shows nothing. The status bar and the diagnostics stay as the rest of the save left them. | C-40, "What each outcome shows". AC-113. |
| The no-verdict line contains `diff`, the base name of the saved file and `HEAD`. It gives the exit code with its sign, or the failure, and the time of the event. | C-40: one timestamped line that names the diff command, the file, the ref and the exit code or the failure reason. |
| View Diff runs the readable comparison, with no `--exit-code`, in the project directory. | C-40, "What each outcome shows". AC-112, save_a. |
| The arguments View Diff passes are the saved file's path as it is. | C-40: both file arguments reach the CLI unchanged. AC-112 lists them. |
| Dismiss starts nothing. | C-40, "What each outcome shows". |
| The comparison never runs beside another process of its folder. | C-40, "The comparison", and C-04. |
| A canceled call rejects, shows nothing and writes nothing. | C-40, "The verdict" and "What each outcome shows". AC-114. |
| Reading `changeClass` off the result does not type-check. Reading `kind`, and `exitCode` and `reason` after narrowing, does. No erasure to `any` or `unknown` supplies the decision to warn: a cast, an annotated variable or parameter, a callback parameter or a return type. No field is read off an erased result. See the note below the table. | C-40, "The verdict". AC-115, expected output `casts_to_any_or_unknown_between_comparison_result_and_warning_decision: 0`. |
| The same status bar means the same text, click command and background color. | AC-12 and AC-24 give the normal state and the error state by these. |

The row on every save rests on three parts of the spec. C-40 runs the
comparison for a saved spec file and counts one line per save. C-04
serializes the processes, so a later save waits for its turn. C-40 gives
the coverage run no say in whether to compare. From the first two the tests
infer that a call that already read the first save cannot give the verdict
of the second.

The scan of AC-115 follows the value that decides whether to warn: the
result, the values read from it such as `kind`, its aliases, and the
results of helpers it passes through. The scan test of AC-115 enforces two
rules.

1. No erasure to `any` or `unknown` stands between the client's result and
   that decision. Rule 1 counts the casts that the expected output of
   AC-115 counts as of spec-vscode 11.0.0,
   `casts_to_any_or_unknown_between_comparison_result_and_warning_decision: 0`,
   following the words of C-40, "no cast to `any` or `unknown` may stand
   between the client's result and that decision". It also counts the
   other erasures listed under "Scan": annotated variables and parameters,
   callback parameters and return types. The description of AC-115, "does
   not erase that type", grounds the wider list.
2. No field is read off an untyped comparison result, anywhere in the code
   a save handler reaches, such as `(verdict as any).reason` in a log line.
   A field read off a type that an assertion put on the verdict, such as
   `(value as Error).message`, counts too, unless a check at run time
   proved that type first. This rule comes from C-40, which says the handler
   "MUST NOT read a field off an untyped value". The 11.0.0 changelog keeps
   it for the verdict. "Scan" states it as four checks, R1 to R4.

Rule 1 rests on AC-115 as of 11.0.0. For rule 2 the tests read the C-40
sentence as being about the comparison result. It stands in the paragraph
on the verdict: "The save handler MUST decide from `kind`. It MUST NOT read
a field off an untyped value." So a cast on the document or on any other
value, such as `(doc as any).languageId`, is outside AC-115 and is not
reported.

A cast that only hands the whole verdict on to be written down, such as
`JSON.stringify(verdict as unknown)`, is not reported, before or after the
typed decision. The 11.0.0 changelog names a serialization after the
decision. The tests accept one before it too, because a serialization that
does not feed the decision does not stand between the result and the
decision. See "Scan" under AC-115.

### Limits of the instruments

The tests watch the product through a few probes. Each probe describes this
harness, not the spec. A build can meet C-40 and still not be seen by one
of them. If a valid implementation reaches such a limit, the probe must
change. The implementation is not at fault.

1. Processes are seen only through `child_process.execFile`. Another
   process adapter can meet C-40. See "The CLI seam".
2. The client result is seen only through an instance method declared on
   the class `SpecterClient`. See "The client is observed".
3. The static check finds the comparison method by the string literals
   `diff` and `--exit-code`. It cannot follow an interface, an inherited
   method or a registration helper. See "What the static check cannot
   follow".
4. A canceled process is seen only when the client calls `kill()` on it or
   aborts the `signal` it gave `execFile`. Another way to stop a process
   can meet C-40.
5. A failure reason is recognized from a list of names and words. The list
   holds examples, not the rule. The words are English. A reason in another
   language is matched only by an error code such as `EACCES`, by `spawn`,
   or by a signal name such as `SIGTERM`. A faithful reason in other words
   is a reason to extend the list. See "The failure reason".
6. Silence is observed for a bounded time only. See "An outcome that causes
   nothing".
7. Some line counts are absolute. They take a save that finds nothing wrong
   to write nothing else to the Output channel, as the product does today.
   These are save_c to save_e with their sentinel, the second save of
   case_e, the removal test of AC-114 beyond what a removal writes, and the
   test of two saves with no verdict with its control. Where a save writes
   lines of its own, a matched save takes them off.
8. The scan of AC-115 reads the code, not the run, and it follows an
   erasure only along the paths "Scan" lists. Some erasures it does not
   see. A typed parameter given `verdict as any`, as in
   `logReason(verdict as any)` with `function logReason(v: { reason?:
   string })`, is not reported: the parameter's own type has a shape. A
   destructured parameter is not read as a destructuring, and neither is a
   destructuring assignment such as `({ reason } = verdict as any)`. A
   compound assignment, as in
   `breaking ||= String(verdict as unknown).includes('breaking')`, is not
   followed to the decision. A user-defined type guard is an assertion the
   compiler does not check. The compiler trusts a guard's own types, and so
   does the scan: whether the guard is true is outside it. After
   `function hasChangeClass(v: unknown): v is { changeClass: string }`, a
   read of `v.changeClass` is typed, because the result can never have that
   type. Some guards prove nothing even so, and a read after them is
   untyped: a guard to the result or one of its members, such as
   `v is NoVerdict`; a guard to a branded member, such as
   `v is NoVerdict & { readonly checked: true }`, because a part that is a
   member of the result undoes any proof; and a guard to a type with a
   string index signature, written as `Record` or not, such as
   `v is { [key: string]: unknown }`. A build that erases the type in one
   of the ways above is not caught, though it does not meet C-40.

   The scan follows a value only through the code a save handler reaches.
   A value handed through a function outside that code, such as
   `[value].find(Boolean)` or `Promise.resolve(value)`, is not followed,
   and neither is a value stored in a property and read back, as in
   `box.value = verdict` followed by `box.value as Error`. A container whose
   own type cannot hold the result does not carry, so a result kept in its
   property typed `any`, as in a function returning `{ v: any }`, is not
   followed through the container. A cast or a read after such a step is
   not reported. Inside a generic function a value of type `T` cannot hold
   the result, so a generic loosening helper such as
   `function loosen<T>(v: T) { return v as unknown as { changeClass: string }; }`,
   called as `loosen(verdict).changeClass`, is not reported. A check of
   this shape passed the scan.

   R1 trusts the compiler's narrowing, as the rest of the scan does. It
   can fail a faithful build, and it can pass one that does not meet
   C-40.

   These faithful builds fail the scan test:

   - An asserted value handed to a parameter, a return or a property with
     a written type, as in `takesError(value as Error)`. It is reported
     where it is handed on, whatever check follows it. Only variables are
     widened to hold a brand.
   - A check on the value itself followed by a read through a name given
     the assertion earlier, as in `const error = value as Error;` and then
     `if (value instanceof Error) return error.message;`. Both names hold
     the same object, but the compiler does not link them.
   - The usual body of a type guard that is handed the verdict, as in
     `typeof (v as { reason?: unknown }).reason === 'string'`. The read is
     off the cast. The form with `'reason' in v` is reported by R3.
   - A read off an assertion that a check just before made redundant, as
     in `if (value instanceof Error) (value as Error).message`. The brand
     goes on after the check. A faithful build can read `value.message`
     without the cast.

   These builds pass though they do not meet C-40:

   - A container that holds `any` is cast to a shape and read with no
     check, as in `const list = [verdict as any] as Error[];` and then
     `list[0].message`, or `const box = { v: verdict as any } as
     { v: Error };` and then `box.v.message`. The operand `any[]` or
     `{ v: any }` is assignable to the target, so the cast earns the
     exemption. Rewriting it instead would brand the whole container, and
     the probe could not tell a checked element from an unchecked one:
     `if (list[0] instanceof Error)` reads `list[0]` off the branded
     container too. These forms are left to implementation review.

   - A brand comes off under any narrowing that excludes the brand class,
     not only one that proves T. In `value as NodeJS.ErrnoException`
     followed by `instanceof Error` and a read of `.code`, the check
     establishes that the value is an `Error`. It does not establish the
     extra fields of `ErrnoException`, so code that reads `.code` must
     still check that field. The scan does not report the missing check.
     Other examples are `value as Error[]` followed by `Array.isArray` and
     `e.message` on an element, and `value as () => string` followed by
     `typeof fn === 'function'`.
   - A user-defined type guard takes the brand off, as in
     `const error = value as Error;` followed by `if (isError(error))`.
   - The compiler keeps a narrowing across a call of a closure that
     assigns the name. So `let error: Error | Msg = value as Msg;`, then
     `if (error instanceof Error) { reset(); return error.message; }`,
     where `reset` assigns `error = again as Msg`, is not reported.

   A variable with no written type that is given an asserted value later
   is given a written type in the probe: the type the compiler prints for
   it. A problem that the rewrite brings and that names no brand, and has
   none in the types under its span or its statement, is put on the
   nearest assertion that encloses it or comes before it in its file. A
   type the compiler cannot print as valid code can make such a problem.
9. The real tests and the fixture tests were run on Linux only. They need
   a POSIX host. Other POSIX hosts, such as macOS, were not run. See "Kinds
   of test".

### Listener promises

C-40 gives the promise of a registered listener no contract. The tests
still have to do something when one rejects. They stop with a harness
diagnostic, so that an unexpected error is not lost. That is a property of
the harness and no verdict on the product. See "Handler promises".

## Terms

- Save: the test calls every handler that activation registered with
  `vscode.workspace.onDidSaveTextDocument`, once each, with one document.
- Diff process: a process whose first argument is `diff`. Its file is its
  last argument that does not start with `--`, resolved against its
  directory.
- Comparison: a diff process that has `--exit-code` among its arguments.
- Saved file: the absolute path of the document, `document.uri.fsPath`.
- Project directory: the directory of the manifest, where the folder's CLI
  runs. In every test here it is also the open folder.
- Line: one physical line of the Output channel. The text of each
  `appendLine` call is cut at its line breaks, and each piece is a line.
- Client call: a call of a `SpecterClient` method that returned a promise.
  See "The client is observed".

## Kinds of test

| Kind | Tests | CLI | Disk |
| --- | --- | --- | --- |
| Real, 9 | The test of AC-19, the five save tests of AC-112, and case_a to case_c of AC-113 | The real binary, through the real client | A temporary directory with real Git repositories |
| Fixture, 3 | One of AC-112 and two of AC-113 | The real binary, started by the test itself | The same temporary directory |
| Stand-in, 7 | case_d to case_f of AC-113, its diagnostics test, and the three stand-in tests of AC-114 | The CLI stand-in of the harness | The in-memory disk of the harness |
| Static, 5 | The product tests of AC-115 | None | The product source, read and never written |
| Instrument, 2 | The instruments of AC-115, and the matcher for a handed-on cancellation of AC-114 | None | Source text held in memory, or errors made in memory |

The real tests and the fixture tests need the CLI built at `bin/specter`
under the Specter project root, and `git` on `PATH`. When the binary is
absent these twelve are skipped, as in `client.test.ts`. The stand-in
tests, the instrument tests and the product tests of AC-115 always run.

The skip looks at the binary and at nothing else. It does not check the
host. The nine real tests need a POSIX runner: the CLI wrapper is a shell
script, and View Diff's terminal is run with `/bin/sh`. On another host
with the binary present they would run and fail. The three fixture tests
run the binary directly, but they build the same repository, wrapper
included. They were run on Linux only.

## What runs for real

- `activate()` and everything it calls in `extension.ts`.
- `SpecterClient`: its arguments, its queue and its reading of results.
- Manifest discovery through `resolveManifestPath`.

`planBinaryResolution` is replaced in every test. It returns the CLI path
with the source `path`. Each test loads a fresh copy of the extension.

### The client is observed

Before the extension loads, the test wraps every function it finds on
`SpecterClient.prototype`. The wrapper passes the same arguments and returns
what the method returns. It changes nothing about the call.

Every call of a wrapped method that returns a promise is a client call,
whoever makes it: the extension, or the client itself. The test records the
method name and how the promise settles: resolved with what value, or
rejected with what error. A promise that never settles is no problem,
unless it is the promise of a comparison method: one of those must resolve
to a verdict, and in the removal test of AC-114 one of the calls pending
when the test saw the held process must be rejected.

No call is tied to a process. So the way the client queues its work does
not matter to the tests: a chain of promises as today, or a queue that
starts the next task from the end of the one before it. Both were run.

A verdict is a resolved value that is an object whose `kind` is `breaking`,
`not-breaking` or `no-verdict`. The client result of a save is read from
the calls, made since the save started, of the comparison methods that the
static check of AC-115 found. Those are the methods the save handlers
reach. If the static check found none, the client result cannot be read.
The test then stops with an instrument failure and says so. It does not
fall back to other calls.

- The test waits until one of those calls has resolved to a verdict. It
  does not wait for more.
- Then every one of them that has resolved to a verdict by that moment must
  have resolved to the expected one. A call still pending then is not read.

The calls are picked by method name alone. So a call that the client makes
on itself of a comparison method is read too, and when the static check
found several comparison methods, the calls of each are read. What any
other method resolves to is not read.

So the tests see the comparison's result only when all of this holds:

- `src/client.ts` exports a class named `SpecterClient`.
- The comparison method is an instance method declared on the class, and
  it returns a promise. A function kept in an instance property is not
  wrapped, and neither is a static method.
- The verdict is the resolved value itself, not a field of a larger object.

These tests read the client result: the test of AC-19, save_c to save_e of
AC-112, case_a to case_f of AC-113, the removal test of AC-114, and the
test of AC-114 whose second save is breaking.

## The CLI seam

The tests see a CLI process only when it starts through
`child_process.execFile`, with the binary, an argument array, an options
object with `cwd`, and a callback. The stand-in answers no process that
starts another way, and the tests do not see one. This is a limit of the
harness, not a rule of C-40. Another process adapter can meet C-40. If a
valid implementation uses one, the probe must change.

In the stand-in tests `execFile` is the stand-in of the harness, and the CLI
path is `/opt/specter/bin/specter`. In the real tests `execFile` is the real
one. In both, the test records each process: its arguments, its directory,
that its callback ran, and the `exitCode` of the process object at that
moment.

In every test the replaced `execFile` is a plain function. `util.promisify`
of it resolves to stdout alone.

Two more properties hold in the stand-in tests only. In a real test the
options go to Node's own `execFile`.

- The stand-in reads `cwd` and `signal` from the options and nothing else. A
  `timeout` option has no effect.
- The stand-in passes stdout and stderr to the callback as strings.

### The diff answers of the stand-in

| Script for the file | What the callback gets | The process object |
| --- | --- | --- |
| None | An error with `code: 1` and the one-line message `Command failed: <binary> <arguments>`. Empty stdout, and one line on stderr that ends with a line break. This is unchanged. | `exitCode` 1 |
| Exits with code 0 | No error. Empty stdout and stderr. | `exitCode` 0 |
| Exits with code 10 | An error with `code: 10`. Empty stdout and stderr. | `exitCode` 10 |
| Exits with another code N | An error with `code: N`. Empty stdout, and two lines on stderr. | `exitCode` N |
| Cannot be started | An error with `code: 'EACCES'`, `errno: -13`, `syscall`, `path`, `spawnargs` and the message `spawn /opt/specter/bin/specter EACCES`. | `exitCode` -13 |
| Ended by a signal | An error with `code: null`, `signal: 'SIGKILL'`, `killed: false` and `cmd`. | `exitCode` null, `signalCode` `'SIGKILL'` |

The error of a scripted exit with a code other than 0 also has
`killed: false`, `signal: null` and `cmd`. The error of an unscripted exit
has `code` alone.

Every test here scripts the diff call of each file it saves.

The stand-in answers at most 200 requests in one test and holds every
further one. `TEST-SAVE-INTERFACE.md` describes that cap. No test here
comes near it.

Four details, each as Node behaves:

- A script of exit code 10 answers with exit 0 when the request has no
  `--exit-code` argument. The real CLI does the same for a breaking change.
- The message of a scripted exit error is `Command failed: <binary>
  <arguments>`, a line break, and the stderr text. So it holds a line break
  even when stderr is empty, and three when stderr has two lines.
- The message of the signal error is `Command failed: <binary> <arguments>`
  and a line break. It does not name the signal. The `signal` field does.
- A process that cannot be started has the errno as its `exitCode`. The
  error's `code` is the string.

The stderr text and the error message are inputs to the one-line rule of
"The no-verdict line". A line built from either, as it is, holds a line
break. The real CLI writes to stderr when it exits 1.

The process object has `pid`, `exitCode`, `killed` and `kill()`. It has
`signalCode` only in the signal case. It has no `on` method and no streams.
The answer comes through the callback alone, on a later turn of the event
loop.

### A held diff call, and canceling it

The test can hold the next diff request for a file. The answer is fixed
when the request arrives and reaches the callback when the test releases it.

The stand-in knows two ways to cancel a call. Either counts. These two are
what the harness can see, not what C-40 asks. See "Limits of the
instruments".

| The client | The process object | What the callback gets on release |
| --- | --- | --- |
| Calls `kill()` | `killed` true | An error with `killed: true`, `code: null` and `signal: 'SIGTERM'` |
| Aborts the `signal` it gave `execFile` | `killed` true | An error named `AbortError` with `code: 'ABORT_ERR'` and the message `The operation was aborted` |

### After each test

`deactivate()` is called. It must not throw. Then the unrecognized requests
and the overlap records of the stand-in must both be empty. The overlap rule
is the one of C-04: two CLI processes are never live in one directory at
once, and a held request counts as live. In a real test the log of the CLI
wrapper is checked the same way.

## How the tests wait

No test takes quiet for an answer. Each wait names the event under test,
which the stand-ins record, and ends when the event has happened. A
watchdog fails the wait after 10 seconds of real time and names that
event. Each wait has its own watchdog, started when the wait starts. The
waits for a handler's promise are under the same kind of watchdog.

The watchdog is a check of real time made between turns of the event loop.
It runs on the real `setImmediate` and `setTimeout`, which the tests do not
replace. It needs the loop to keep turning. Code that holds the loop, such
as a synchronous wait or an endless chain of promises, stops the watchdog.
It stops Jest's own limit of 120 seconds too, because that limit is also a
timer. A loop held for a while and then let go is caught when the next
check reads the time.

For a save that a test follows to its end, the waits are these, in order:

1. A comparison for the saved file has ended. This wait also ends when the
   save is over and the only diff process it ran for the file had no
   `--exit-code`. The test then fails on the missing flag.
2. What the outcome must cause has appeared: a `showWarningMessage` call
   after a breaking outcome, an Output line after an outcome with no
   verdict.
3. Every save handler's promise has settled.
4. No process is live.

Then the test gives the product ten quiet turns of the event loop, or 80
quiet milliseconds with the real CLI. That pause only lets the rest of the
save finish before a state is read. It is never the evidence for a
comparison.

Two waits are easy to confuse:

- A save followed to its end, such as the control saves that show the
  status bar and the diagnostics do change, waits for every save handler's
  promise to settle and for no process to be live. Only then are the
  readers read.
- The check of the client result waits for one matching result only: one
  call of a comparison method resolved to a verdict. It does not wait for
  the handlers or the processes. See "The client is observed".

### An outcome that causes nothing

Exit 0 and a canceled call must show nothing and write nothing. Nothing
cannot be waited for. So the test follows such a save with a sentinel: a
save whose comparison gives no verdict and must write one line. When that
line is there, the test reads both saves together.

This bounds the time over which silence was observed: from the start of the
quiet save to the line of the sentinel. It does not prove silence after
that, and a longer sleep could not prove it either. It is a weaker kind of
evidence than a command that was seen to complete, and the note keeps the
two apart: "the comparison ended" is observed, "nothing was written" is
observed up to the sentinel.

Other checks of silence are bounded too, each by a quiet pause or by a
later event:

- save_a of AC-112: "exactly one terminal" is read 80 quiet milliseconds
  after the first terminal appeared.
- save_b of AC-112: each answer is given after no process is live and 80
  quiet milliseconds have passed. What Dismiss started is seen until 80
  quiet milliseconds after the terminal of View Diff appeared.
- The tests of a save made while a comparison is held: "no process
  started" is seen over ten quiet turns of the event loop. In the breaking
  one, "no other notification" is read after the rest of both saves.
- The removal test of AC-114: what a removal by itself writes is counted
  after ten quiet turns.

### Handler promises

A save handler's promise that rejects stops the test with a harness
diagnostic. The message starts with `harness diagnostic:` and carries the
error. C-40 does not say that a listener's promise must resolve, so this is
not a requirement on the product. A rejection the test cannot explain would
otherwise go unseen.

On a removal that cancels a comparison, two builds are accepted:

- The listener handles the cancellation, and its promise resolves.
- The listener hands the cancellation on, and its promise rejects with it.

The second is recognized from the canceled comparison call itself, not
from the error's name or message. When the test sees the held process, and
before it removes the folder, it notes the calls of a comparison method,
made since the save started, that are still pending. The comparison methods
are the ones the static check of AC-115 found. Those are the canceled
calls. The rejection must be the error one of them was rejected with, or an
error whose `cause` chain leads to it. So any error the client rejects a
canceled comparison with passes, whatever it is called, as long as it is
an object. A rejection that is not an object, such as a string, does not
pass. A wrapper made by the listener passes when its `cause` chain leads to
that error.

A call made after that moment does not count, even a call of the same
method for the same file. A listener that calls the comparison method again
on cancellation, and hands on the error of that second call, stops the test
with a harness diagnostic.

The `cause` chain is walked until it reaches the error of a canceled call
or an object it has already seen. So a chain that loops ends the walk. It
passes only if the canceled call's error comes before the loop closes. An
error whose cause is itself, with no canceled error on the way, does not
pass. The walk follows `cause` only, so an AggregateError that lists the
canceled error in its `errors` does not pass.

The harness diagnostic for an error whose causes loop, through `cause` or
through an `errors` list, does not attach that error as its cause. A loop
here means a path that comes back to an error on it. Jest would follow such
a loop until the stack overflows when it prints the failure. The message
says so. An error reached twice by two paths, with no loop, is attached.

An error from any other client call does not pass, even when that call
also failed during the removal. A listener that runs a cleanup call on
cancellation and hands on the cleanup's error, such as a `TypeError`, stops
the test with a harness diagnostic.

The same holds for the folder change handlers of that removal. The removal
of `/B` in the same test, made with no save in progress, accepts no
rejection: a folder change handler that rejects there stops the test with a
harness diagnostic.

### The order of the calls of a save

The tests fix no order among `parse`, `check`, `coverage` and the
comparison. Two builds were run against them: one that runs the comparison
last, and one that runs it first. Both pass. The tests require only what
C-04 requires: one process at a time in a directory.

## The clock

In every test that loads the extension, `Date` is replaced and stands
still. It reads 2031-04-05T06:07:08.009Z, or in some activations
2042-11-22T19:48:59.321Z. Timers, `setImmediate`, promises,
`performance.now()` and `process.hrtime` stay real.

The clock is set before the extension loads and does not move during an
activation. A test that needs two instants activates anew. See "The time on
the line".

## The real repository

Each real test builds this tree in a new temporary directory and deletes it
afterward.

```text
my repo/                 a Git repository with one commit
  app one/               the project directory and the open folder
    specter.yaml
    specs/payments.spec.yaml
    tests/payments.test.ts
    tests/fresh.test.ts
other repo/              a second Git repository, one commit, no spec
plain/                   the four project files again, in no repository
cli/specter              the CLI the extension is given
```

The commits name their author on the command line. No Git identity of the
machine is used.

### The CLI wrapper

`cli/specter` is a shell script. It logs its arguments and its directory,
runs the real binary with the same arguments, logs the exit code and the
stdout of the real binary, and then writes that stderr and that stdout and
exits with that code. So the extension sees the real CLI's output and exit
code.

The script is not a binary file. A product that checks the resolved CLI for
a binary header, for the source `path`, fails every real test that loads
the extension.

### Another exit code for the same comparison

The real CLI gives one exit code for one state of the disk. Two checks need
the same comparison with another code. For those the test tells the wrapper
to end every comparison with a code it names. The wrapper still runs the
real CLI and logs its real exit code.

| Code | Use |
| --- | --- |
| 0 | The matched save. The comparison then writes nothing, so the save writes only what the rest of the save writes. The wrapper keeps the real CLI's stderr to itself for this code, because a comparison that exits 0 writes none. |
| 3 | The control save. Its line shows which number on the line is the exit code. |

Only matched and control saves use this. The save under test always gets
the real code.

### After activation

Every real test waits until a status bar item reads
`Specter: 1 specs · 100% · 0 failing`. Then it checks that no error message
was shown, that a save handler is registered, and that this is the only
status bar text. In case_b of AC-113 two folders are open and the text is
`Specter: 2 specs · 100% · 0 failing`.

## The host seam

`breakingChangeHarness.ts` wraps the `vscode` stand-in of the harness.

| Host call | What changed |
| --- | --- |
| `showWarningMessage` | It is recorded as before. Its promise resolves to the action the test chose: the item the product passed whose text, or whose `title`, equals the choice. With no choice it resolves to `undefined`. In the save_b test the warning stays open until the test answers it. |
| `createTerminal` | The stand-in records the arguments of the call, every `sendText(text, addNewLine)` call and the `show()` calls. |
| `createDiagnosticCollection` | The stand-in records what each collection holds. The collection has `name`, `set`, `delete`, `get`, `has`, `forEach`, `clear` and `dispose`. |

The terminal object has `name`, `show`, `hide`, `sendText` and `dispose`.

A choice is made in two tests only: `View Diff` in the View Diff test, and
in the save_b test no action twice, then `Dismiss`, then `View Diff`. In every other
test each warning resolves to `undefined` at once.

The tests see a terminal only through `vscode.window.createTerminal`. The
stand-in has no `vscode.tasks`, no `window.terminals`, no
`workspace.asRelativePath`, and nothing under `vscode.env` but `clipboard`.
The Output channel has `appendLine`, `show` and `dispose` and nothing else.
A call to a host function the stand-in lacks throws.

In a real test three more things read the real disk: the saved document,
`workspace.findFiles` and `workspace.fs.readFile`. `findFiles` searches the
open folders and skips `.git`.

In all tests `window.activeTextEditor` is undefined,
`window.visibleTextEditors` is empty, and
`workspace.getConfiguration().get(key, fallback)` returns the fallback.

## How results are read

| Value | How it is read |
| --- | --- |
| Notification | Every `show...Message` call since the save started, of any kind, in order. Each is read as the call name, the text, whether an argument is an object with `modal: true`, and the actions. |
| Actions | The arguments after the text that are strings, or objects with a string `title`. |
| The warning | Exactly `showWarningMessage`, the text `Breaking change detected in payments.spec.yaml`, no `modal: true`, and the actions `View Diff` and `Dismiss` in that order. |
| No notification | The list of notifications since that point is empty. An information message counts. |
| Lines | Every line written to the Output channel since the save started. No line is filtered out by its text. |
| Comparison, real | A call in the wrapper's log whose first argument is `diff` and that has `--exit-code`. Its real exit code, its directory, and its other arguments that do not start with `--`. The log must hold at least one for the save, and every one it holds must match. |
| Client result | The verdicts that calls of the comparison methods resolved to since the save started. See "The client is observed". |
| Status bar | The `text`, `command` and `backgroundColor` of every item, compared as JSON. The tooltip is not read. |
| Diagnostics | What every collection holds, by collection name and file, compared as JSON. |

A comparison in the log matches when its two operands, resolved against its
directory, are `<saved file>@HEAD` and `<saved file>`. The flag may stand
anywhere after `diff`.

A verdict is compared field by field. Fields beyond `kind`, `exitCode` and
`reason` are not read.

### The no-verdict line

A comparison with no verdict must write exactly one line. The tests count
every line the save writes, so nothing else may be written for the
comparison: no second line, no closing remark, and no line break in the
text. A line break at the end of the text counts too, as a second, empty
line.

The lines of the comparison are told from the rest of the save by a matched
save. It is the same save of the same file with a comparison that exits 0,
so it writes what the rest of the save writes and nothing for the
comparison. The save under test must write those lines again and exactly
one more. Lines are matched one for one, so a line that the save writes
twice counts twice. Two lines count as the same when they differ in
numbers at most.

The line is in context when it contains `diff`, the base name of the saved
file, such as `payments.spec.yaml`, and `HEAD`.

### The exit code on the line

The tests do not look for words like `exit code`. They compare two lines
from two saves that differ in the exit code alone: say 2 and 11.

- The first line holds 2 as a whole number that the second line does not
  hold.
- The second line holds 11 as a whole number that the first line does not
  hold.

Numbers are read with their sign. A hyphen is a sign unless a letter, a
digit, an underscore or a period stands right before it. So `-2` does not give exit code
2. A number that stands on both lines, such as `attempt 1`, cannot pass for
the exit code. Numbers are matched one for one, so a number that the first
line holds twice and the second once still counts once. The words of the
two lines may differ, and other numbers may differ too.

### The time on the line

The tests do not look for a timestamp format. They take the line of the
same comparison from three fresh activations. In each, the same saves come
first, so the line is written at the same place.

| Activation | Clock |
| --- | --- |
| First | 2031-04-05T06:07:08.009Z |
| Again | 2031-04-05T06:07:08.009Z |
| Later | 2042-11-22T19:48:59.321Z |

A field is a run of ASCII letters, digits, `:`, `.`, `+` and `-`. Every
other character ends a field, such as white space, quotes, brackets,
braces, commas, slashes, `@`, `_` and `=`. So an ISO time stays one field,
also inside a JSON record or right after a path.

A real test builds its repository in a new temporary directory in each
activation. Before the three lines are compared, that directory is replaced
by the same fixed name in each line, so the path reads the same in all
three. A time right after the path is found because `/` and `@` end a
field. In the stand-in tests the path is the same anyway.

The line carries the time of the event when some field is the same in the
first two lines and missing from the third. A counter is the same in all
three. A random number differs already between the first two. Neither
passes for the time. A JSON record with an ISO `timestamp` passes, and so
does a time written right after the path.

### The failure reason

The reason must say what failed. It is read in two places: the `reason` of
the client result, and the line.

| Case | Both places must match one of these |
| --- | --- |
| The process cannot be started, in any letter case | `EACCES`, `EPERM`, `permission`, `denied`, `not permitted`, `access`, `executable`, `spawn`, or "could not", "cannot", "can't", "failed to" or "unable to", with or without "be", then "start", "launch", "spawn" or "run" |
| A signal ended the process | `SIG` and capital letters, in capitals only; `signal`, `terminated` or `killed`, with or without a capital first letter, or in capitals |

`Command failed` alone says neither. These lists are examples, and they are
a limit of the instrument: see "Limits of the instruments".

## Fixtures

### Spec texts

The spec file is written by `specYaml` of the harness. Spec `payments` has
tier 2, status `approved` and one constraint, `C-01`. Every criterion
references `C-01`.

| Name here | Criteria |
| --- | --- |
| Committed | AC-01 `Payment intent is created`, AC-02 `Payment intent is rejected` |
| AC-02 removed | AC-01 |
| Reworded | As committed, with AC-02 `Payment intent is rejected with a reason` |
| AC-03 added | As committed, then AC-03 `Payment intent is captured` |

Two more texts:

- Fresh: the committed spec under the ID `fresh`, in
  `specs/fresh.spec.yaml`.
- Invalid YAML: three lines. `parse --json` reports one `yaml_syntax` error
  at line 3 for it.

### Other files

- `specter.yaml`: `schema_version: 1`, `system.name: fixture` and
  `settings.specs_dir: specs`.
- `tests/payments.test.ts`: `// @spec payments`, `// @ac AC-01`,
  `// @ac AC-02`, `// @ac AC-03`, then one line of test code.
- `tests/fresh.test.ts`: `// @spec fresh`, `// @ac AC-01`, `// @ac AC-02`,
  then one line of test code.

The test files annotate every criterion a text can hold. So each spec is at
100 percent in every valid state, and no save shows the threshold message of
AC-18.

### Scripted documents

In a stand-in test the `parse` answer is the document of the text on the
in-memory disk. The coverage report has one entry, `payments`, with every
criterion of that text covered and the test file
`tests/payments.test.ts`.

For the invalid YAML text the `parse` answer holds the one `yaml_syntax`
error and `ok: false`. The coverage report holds `entries: null`, a zero
`summary` and one `parse_errors` item for `specs/payments.spec.yaml`.

One fixture test compares these documents with the output of the real CLI.
See AC-113.

## AC-19

One real test. Its block is titled for AC-19, so its result is recorded
for AC-19. The input is save_a of AC-112.

The spec file is written with AC-02 removed and saved. No action is chosen.
The test waits for a `showWarningMessage` call.

Requires:

- The notifications of the save are exactly the warning.
- The log holds a comparison for the save. Its exit code is 10, its
  directory is the project directory, and it compares the saved file.
- The client result is `kind` `breaking`.

## AC-112

Six tests. The open folder is `my repo/app one`.

### Fixture

This test does not load the extension. It runs the real binary in the
project directory with `diff --exit-code <file>@HEAD <file>` for four texts
and requires exit 10 for "AC-02 removed" and exit 0 for "reworded", "AC-03
added" and "committed". With "AC-02 removed" on disk it then runs
`diff <file>@HEAD <file>`. In the project directory it requires exit 0 and
the first line `spec payments 1.0.0 → 1.0.0 [breaking]`. In `other repo` it
requires exit 1.

### save_a, View Diff

The choice is `View Diff`. The spec file is written with AC-02 removed and
saved. The test waits for a `showWarningMessage` call.

Requires, in order:

1. The notifications of the save are exactly the warning.
2. The log holds a comparison for the save, with exit code 10, in the
   project directory, comparing the saved file.
3. The test waits until a terminal was created since the save started and
   has something to run: a `shellPath`, or at least one `sendText` call.
   Then it waits for 80 quiet milliseconds. Exactly one terminal must have
   been created.
4. The test runs what the terminal was given. See "Running the terminal".
   Something must run.
5. The wrapper logged exactly one call during that run. Its arguments are
   exactly `diff`, `<saved file>@HEAD` and `<saved file>`. Its directory is
   the project directory. Its exit code is 0. The first line of its stdout
   is `spec payments 1.0.0 → 1.0.0 [breaking]`.
6. The real binary, run by the test with those same arguments in
   `other repo`, exits 1.

Item 5 means the terminal has to run the CLI path the extension resolved.
A bare `specter` does not reach the wrapper.

Text sent to the terminal later than the pause of item 3 is not run.

### Running the terminal

The test reads the `createTerminal` call in both forms: one options object,
or the positional `name`, `shellPath` and `shellArgs`. It reads `shellPath`,
`shellArgs`, `cwd` and `env` and no other option. `cwd` may be a string or
an object with `fsPath`. `shellArgs` must be an array.

The text that runs is every `sendText` text in order, each followed by a
line break unless `addNewLine` is `false`, cut after the last line break.
Text with no line break after it is typed and never run.

| The terminal was created | What the test runs |
| --- | --- |
| With `shellPath` | That program with `shellArgs`. The text that runs goes to its stdin. |
| With no `shellPath` | `/bin/sh -c <the text that runs>`. With no such text, nothing runs. |

The directory is the `cwd` option. A terminal with no `cwd` option runs in
`other repo`. So text that sets no directory of its own runs there, and the
comparison exits 1.

These builds pass, and each was run against the tests:

- An options object with `cwd`, and the quoted command sent as text.
- No `cwd`, and text that changes to the project directory first.
- `shellPath` set to the CLI, `shellArgs` set to the three arguments, a
  `cwd`, and no text.
- `shellPath` set to `/bin/sh`, a `cwd`, and the quoted command sent as
  text.

No test matches the text of the command.

This run is evidence on a POSIX host only: quoting is read by `/bin/sh`,
and the tests were run on Ubuntu. The contract is the outcome: the resolved
program, the three literal arguments, and the project directory. On another
host the extension may reach that outcome by other means. These tests do
not run there, because the CLI wrapper is a shell script.

### save_b

The spec file is written with AC-02 removed. In this test a warning stays
open until the test answers it. The file is saved four times.

| Save | Answer |
| --- | --- |
| First | The warning is closed with no action. This save only makes the next three saves of an unchanged file. |
| Second | The warning is closed with no action. Its promise resolves to `undefined`. |
| Third | `Dismiss` |
| Fourth | `View Diff` |

For each save the test waits for the comparison and for the warning. Then
it waits until no process is live, and for 80 quiet milliseconds. Only then
does it answer. So what starts after the answer is what the answer started,
along with the rest of that save's work. Then the test waits
for the rest of the save.

After the fourth save the test waits until a terminal was created since
the fourth answer, and then for 80 quiet milliseconds.

Requires:

- The notifications of the four saves are exactly the warning, four times.
- No terminal was created before the fourth answer. One was created after
  it.
- Every process is read, of every command, by its argument list, in no
  order. What started after `Dismiss` was picked is what started after the
  second warning was closed.
- What the fourth save started before its answer is what the third save
  started before its own. What started after `View Diff` was picked is
  what started after the second warning was closed.
- The same holds for the calls the wrapper logged.

The second save accounts for the ordinary work of a save, whenever the
product does it. The fourth save is the sentinel: a process that Dismiss
started late would show there. These checks take three saves of the same
unchanged file to start the same processes.

### save_c, save_d, save_e

Three tests. Each activates anew, writes its text and saves.

| Save | Text |
| --- | --- |
| save_c | Reworded |
| save_d | AC-03 added |
| save_e | Committed |

Requires:

- The log holds a comparison for the save, with exit code 0, in the
  project directory, comparing the saved file.
- The client result is `kind` `not-breaking`.

Then the sentinel: `specs/fresh.spec.yaml` is written with the fresh text
and saved. It has no version at HEAD, so its comparison really exits 1. The
test waits for one line.

Requires:

- Both saves together wrote exactly one line.
- Both saves together showed no notification.

Then the control: the spec file is written with AC-02 removed and saved. The test waits for a
`showWarningMessage` call, and the notifications of that save must be
exactly the warning.

## AC-113

Nine tests.

### Fixtures

Two tests that do not load the extension.

The first requires that `plain` is in no Git work tree and that the project
directory is in one. Then it runs `diff --exit-code <file>@HEAD <file>` with
the real binary and requires exit 1 three times: for the fresh file, for the
spec file of `plain` run in `plain`, and for the spec file holding the
invalid YAML text.

The second runs `coverage --json --strictness annotation` and
`parse --json` with the real binary for the texts "committed", "AC-02
removed" and "invalid YAML". It requires each output, as parsed JSON, to
equal the document the stand-in tests script for that text.

### case_a, case_b, case_c

Three real tests.

| Case | Open folders | Saved file |
| --- | --- | --- |
| case_a | `my repo/app one` | `specs/fresh.spec.yaml`, written with the fresh text after activation |
| case_b | `plain`, then `my repo/app one` | `specs/payments.spec.yaml` of `plain`, unchanged |
| case_c | `my repo/app one` | The spec file, written with the invalid YAML text |

Each test activates three times: first, again at the same instant, and
later. See "The time on the line". In every activation the file is saved
twice. The real CLI runs and exits 1 both times.

| Save | Wrapper | The test waits for |
| --- | --- | --- |
| Matched | Ends the comparison with 0 | The comparison |
| Under test | Real code, 1 | One line more than the matched save wrote |

Requires, in every activation:

- The save under test wrote every line the matched save wrote, and exactly
  one line more. See "The no-verdict line".

The first activation goes on:

- The log holds a comparison for the save under test, with real exit code
  1, comparing the saved file. Its directory is the project directory, and
  in case_b it is `plain`.
- The client result is `kind` `no-verdict` with `exitCode` 1.
- The line is in context.
- A control save follows, with the wrapper ending the comparison with 3. It
  must also write exactly one line more than the matched save, and the two
  lines must give the exit codes 1 and 3. See "The exit code on the line".
- No notification since the matched save started.
- Then the control for the warning: the spec file of `my repo/app one` is
  written with AC-02 removed and saved, and the notifications of that save
  must be exactly the warning. In case_b that is why the second folder is
  open.

Last, the three lines of the comparison must carry the time of the event.

So the comparison runs for a file that Git does not track, in a folder
outside Git, and for text that does not parse. In case_c the save itself
writes lines about the text. The matched save writes them too, so a second
line for the comparison shows as a second extra line.

### case_d, case_e, case_f

Three stand-in tests. The open folder is `/work/project`, with the project
files and the committed text. The spec file is saved unchanged every time.

| Case | Script for the spec file |
| --- | --- |
| case_d | Cannot be started |
| case_e | Exits with code 2 |
| case_f | Ended by a signal |

Each test activates three times, as the real cases do. In every activation:

1. The matched save. The diff script is exit code 0. The file is saved to
   its end. The client result must be `kind` `not-breaking`. The test reads
   the status bar and the diagnostics.
2. The diff script becomes the one of the case. The next diff request for
   the file is held. The file is saved, and the test waits until the
   request is held.
3. If, at that moment, the save has started a `parse`, a `check` and a
   `coverage` process and every process it started beside the diff has
   ended, the test waits for quiet and reads the status bar and the
   diagnostics. This is the observation of AC-113. If the product started
   the comparison earlier, nothing is read here.
4. The held call is released. The test waits for the comparison, for one
   line, and for the rest of the save. It reads the status bar and the
   diagnostics again.

Requires, in every activation:

- The second save wrote every line the matched save wrote, and exactly one
  line more. That line is in context.
- Both saves together showed no notification.
- The status bar read at step 4 is in its normal state:
  `Specter: 1 specs · 100% · 0 failing`.
- The status bar and the diagnostics read at step 4 equal the ones of
  step 1.
- When step 3 read them, they equal the ones of step 3 too.

The first activation goes on:

| Case | Also requires |
| --- | --- |
| case_d | The client result is `kind` `no-verdict`, `exitCode` null and a `reason` that says the process could not start. The line says it too. |
| case_e | The client result is `kind` `no-verdict`, `exitCode` 2 and a string `reason`. Then the script becomes exit code 11 and the file is saved again: no notification, `kind` `no-verdict` with `exitCode` 11, exactly one line, and the two lines give the exit codes 2 and 11. |
| case_f | The client result is `kind` `no-verdict`, `exitCode` null and a `reason` that says a signal ended the process. The line says it too. |

Then two control saves, each followed to its end:

1. The script becomes exit code 10. The test waits for a
   `showWarningMessage` call. The save must show exactly the warning, and
   the client result must be `kind` `breaking`.
2. The `parse` answer becomes a document with one schema error, and the
   coverage run writes no document. The diff script is still exit code 10.
   The comparison is due in this save too. The test waits for it and for
   the warning. The save must show exactly the warning. After it the status
   bar texts must be exactly `$(error) Specter: error`, and both the status
   bar and the diagnostics must differ from what was read at step 1.

Last, the three lines of the comparison must carry the time of the event.

### Diagnostics that the save produced

One more stand-in test. It is not a listed case. In case_d to case_f the
folder holds no diagnostic, so a comparison that cleared the diagnostics
would not show there.

The spec file is written with the invalid YAML text. The `parse` answer and
the coverage report are the ones for that text. The file is saved three
times.

| Save | Diff script | The test waits for |
| --- | --- | --- |
| Matched | Exit code 0 | The comparison |
| Under test | Exit code 1 | One line more than the matched save wrote |
| Control | Exit code 3 | The same |

Requires:

- After the matched save the status bar texts are exactly
  `$(error) Specter: error`, and the collections hold at least one
  diagnostic.
- After the save under test, and again after the control, the status bar
  and the diagnostics equal the ones after the matched save.
- No notification.
- The save under test wrote every line the matched save wrote and exactly
  one more. The control, read on its own, did the same. Two lines count as the same line here when they differ in numbers
  at most.
- That line is in context, and the two lines give the exit codes 1 and 3.

## AC-114

Three stand-in tests and one instrument test.

### The folder is removed

The host stand-in cannot remove the first workspace folder, because the
editor restarts extensions for that. So this test opens three folders,
`/A`, `/B` and `/C`, each with the project files and the committed text.

1. `/B` is removed with no save in progress. The test counts the lines that
   follow and notes the notification calls. This is what a removal by
   itself writes and shows.
2. The spec file of `/C` is written with AC-02 removed. Its diff script is
   exit code 10. The next diff request for it is held. The file is saved,
   and the test waits until the request is held. The held process must be a
   comparison.
3. The test notes the comparison calls of the save that are pending now:
   at least one must be. These are the canceled calls. See "Handler
   promises". Then `/C` is removed from the workspace. The test does not
   wait for the folder change handlers yet. It waits until the client has
   canceled the held call, in either way the stand-in knows.
4. The held process ends the way a canceled child does. Then the test
   waits for the folder change handlers and for the rest of the save. See
   "Handler promises".
5. The test waits until one of the canceled calls is rejected. No call of
   a comparison method made since the save started may have resolved to a
   verdict.
6. The sentinel, in `/A`: its diff script is exit code 7, and its spec file
   is saved. The test waits for one line.
7. Since the save of step 2 started, the lines written must number one more
   than a removal by itself writes. The notification calls must be the ones
   a removal by itself makes, and none may be the warning.
8. Control, in `/A`: the spec file is written with AC-02 removed, the
   script is exit code 10, and the file is saved. The test waits for a
   `showWarningMessage` call. The notifications must be exactly the
   warning.

The test does not require the save's other calls to be answered before the
folder leaves.

### The matcher for a handed-on cancellation

One instrument test. It reads no product. It checks the rule of "Handler
promises" on errors made in memory. The canceled call was rejected with one
error. Requires:

- That error passes, and so does an error whose cause is that error, once
  or twice removed.
- An error that no listed call was rejected with does not pass, such as
  the error of a later call of the same method. The removal test fixes the
  list before it removes the folder; this test does not check that step.
- A call still pending gives no error to match.
- A rejection that is not an object does not pass.
- An error whose cause is itself does not pass, and neither does one in a
  cycle of two. Both end the walk.
- The harness diagnostics for the self-caused error, and for an error
  whose `errors` list holds itself, say that the cause chain loops. Their
  own causes do not loop.
- An error that reaches one shared error twice, through `cause` and
  `errors`, is no loop, and its diagnostic keeps it as the cause.

### A save made while a comparison is held

Two tests. They are not listed cases. C-40 runs the comparison for each
saved spec file, and C-04 puts it in the folder's queue. A call that
already read the first save cannot supply the verdict of the second.

The open folder is `/work/project`. Both tests start the same way:

1. The spec file holds the committed text, and its diff script is exit
   code 2. The next diff request is held. The file is saved, and the test
   waits until the request is held. The held process must be a comparison.
2. The file gets another text, the `parse` answer and the coverage report
   follow it, and the diff script gets another exit code. The file is saved
   again. The test gives the product ten quiet turns. No process may have
   started since the request was held.
3. The held call is released. The test waits until a comparison of the
   file that started after step 2 has ended.

| Test | Second text | Second exit code |
| --- | --- | --- |
| Breaking | AC-02 removed | 10 |
| No verdict twice | Reworded | 3 |

The breaking test then waits for a `showWarningMessage` call and for the
rest of both saves. Requires:

- The client result of the second save is `kind` `breaking`.
- The warning was shown, and no other notification was.

The other test waits until two lines were written since the first save
started, and for the rest of both saves. Requires:

- Exactly two lines since the first save started.
- No notification.
- A control save follows, with exit code 5, and writes one line. At least
  one of the two lines and that line give the exit codes 3 and 5. So one
  line is the line of the later comparison.

These tests allow a build that retries a comparison, either kind of queue,
and a callback that submits the next work at once. They require no
snapshot of the file and no order among `parse`, `check`, `coverage` and
the comparison. They do not read which save a comparison was run for. A
build that drops the second save, or lets the first comparison answer for
it, fails.

## AC-115

Six tests: five static tests of the product and one instrument test. They
save nothing and write no file.

### The program

The tests build a TypeScript program from `tsconfig.json` in the extension
root: its compiler options, and the files it includes. They add source
texts that exist only in memory, as `src/__staticCheck_*.ts`. A product file
with such a name would be replaced by the text. Nothing is emitted.

The product files are the files that program compiles under `src/`.

### Finding the comparison method

The tests do not name the method. They find it from the save handlers.

1. A save handler is the first argument of a call written
   `<something>.onDidSaveTextDocument(...)` in a product file.
2. The reached code is the code of the handlers, and the code of every
   function, method and initialized variable or property of the product
   that this code names, and so on. A name counts whether it is called or
   only passed on.
3. A comparison method is a member of the class `SpecterClient` of
   `src/client.ts` that the reached code names from outside the class, and
   whose own reached code holds both string literals `diff` and
   `--exit-code`. A plain string and a template with no substitution both
   count.

Point 3 looks at everything the member can run, shared helpers and
constants included. If the two literals stand in a runner that `parse`,
`check` or `coverage` also reach, those members count as comparison methods
too, and the control test and the kinds test fail on them. Keep the two
literals where only the comparison reaches them.

One test requires that at least one comparison method is found. A typed
method that no save handler reaches is not found, and this test fails. So
do the four tests below, which start from the same list.

One more tie is made at run time: the tests that read the client result
read only calls of the methods found here. See "The client is observed".

A method with another name passes. So does a text-returning `diff` beside
it, as long as nothing that method can run holds `--exit-code`.

### What the static check cannot follow

These ways of reaching the comparison can meet C-40 and are not found. Each
fails the five product tests of AC-115, and the tests that read the client
result then stop with an instrument failure. See "The client is observed"
for that list. If your implementation is one of these, the probe must
change. Say so in your report.

- The handler reaches the method through an interface that the class
  implements, not through the class type.
- The method is inherited, not declared in the body of `SpecterClient`.
- The handler gets the method as a value that was made outside the reached
  code, such as a function bound during activation and passed in.
- The handler is passed to a registration helper, and only that helper
  calls `onDidSaveTextDocument` with it. A handler wrapped in place, as in
  `onDidSaveTextDocument(wrap(handler))`, is found.

Two more are found by the static check and not seen at run time. See "The
client is observed".

- A static method.
- A function kept in an instance property.

### Probe, control and kinds

For each comparison method found, with its name in place of `<name>`, each
text starts with these lines:

```ts
import type { SpecterClient } from './client';
type Result = Awaited<ReturnType<SpecterClient['<name>']>>;
declare const result: Result;
```

| Test | The text goes on | Requires |
| --- | --- | --- |
| Probe | `export const read = result.changeClass;` | The compiler reports at least one problem in the text. Every problem is TS2339 and says `'changeClass' does not exist`. |
| Control | A function that reads `result.kind`, and inside `if (result.kind === 'no-verdict')` assigns `result.exitCode` to a `number \| null` and `result.reason` to a `string` | The compiler reports no problem in the text. |
| Kinds | `export type Kinds = Result['kind'];` | The members of `Kinds` are exactly the string literals `breaking`, `not-breaking` and `no-verdict`. |

The name `DiffVerdict` is not read. Any declaration that gives the same
type passes. The parameters of the method are not read.

### Scan

The scan reads the reached code and nothing else. It answers two
questions. Does the comparison result keep its type on the way to the
decision to warn? And is a field ever read off the result after its type was
erased?

A comparison result is any expression in the reached code whose type is the
resolved result type of a comparison method, one or more members of that
type, or a promise of it. A value read from a result counts too: a member
such as `verdict.kind`, and a name that a declaration or a destructuring
binds to such a member, such as `const { kind } = verdict`.

The result is erased when such an expression is:

- The operand of a cast to `any` or `unknown`. Both `as` and the angle
  bracket form count.
- The initializer of a variable annotated `any` or `unknown`, or assigned
  to a variable or parameter declared with that annotation.
- An argument for a parameter that is declared in a product file as `any`
  or `unknown`. A function, a constructor, a function type and an interface
  signature all count. The instruments check the first two.
- What a callback gets in a parameter that the callback annotates `any` or
  `unknown`.
- Returned by a function whose written return type is `any`, `unknown` or
  a promise of either. A return type that is only inferred is not read.

Types are read from the compiler. So an alias for `any`, such as
`type Loose = any`, counts as `any`.

The decision is found from the warning. A warning call is a call written
`<something>.showWarningMessage(...)` whose arguments, or the constants and
functions they name, hold the words `Breaking change detected` in a string
or at the start of a template. The decision is every condition that this
call hangs on inside its function:

- the conditions of the `if`, `?:`, `&&`, `||`, `??`, `switch`, `while`,
  `do` and `for` around it, where a `for` gives its condition only, and
  `for...of` and `for...in` give none;
- the condition of every `if` before it that holds a `return`, `throw`,
  `break` or `continue`.

A function that holds a warning call counts as a warning call where it is
called.

An erasure is reported in two cases.

1. It supplies such a condition. It stands in the condition, or a variable,
   a parameter or a function result that came from it does. A function
   result comes from what the function returns, and also from the
   conditions its returns hang on. So a helper that casts the result and
   then returns `true` or `false` is followed. A variable comes from what is
   assigned to it with `=`, and also from the conditions that assignment
   hangs on. So a flag set to `true` in a branch whose condition holds a
   cast is followed. A compound assignment such as `||=` is not followed.
2. Rule 2 uses no flow analysis of its own. The compiler's type at the
   read does that work. The scan works out two properties of every value
   in the reached code, on all paths at once:

   - Carrying: the value can hold the comparison result.
   - Erased: on its way from the result, the value passed through a slot
     typed `any` or `unknown`, or through a cast.

   A value is followed through initializers, every kind of assignment,
   destructuring, `for...of` and `for...in`, call arguments to the
   parameters of a function in the reached code, the returns of such a
   function, `?:`, `??`, `||`, `&&`, the comma, casts, `await`, and array
   and object literals. A `var` declared again is followed too.

   A name carries only when its declared type could hold the result: the
   type is `any` or `unknown`, a member of the result is assignable to it,
   or it holds such a type in a union, behind a promise or as an array
   element. A member read and a call carry only when their own type could.
   So `kind` destructured from the verdict, a `for...in` key, or a string
   beside the verdict in a tuple does not carry, and a cast of it is not
   reported. A generic helper is judged at each call by the type the call
   has there.

   On a carrying value the scan reports:

   - R1, a type assertion whose operand is carrying, `as T` or `<T>`,
     where T is not `any`, `unknown` or `const`, and the operand is typed
     `any` or its own type is not assignable to T, when what it asserts
     is used before a check proves it. An assertion by itself is not
     reported. A field read off the asserted type with no check is the
     untyped read C-40 forbids. See "The widened probe"
     below. R1 also reports any write through a cast of a carrying value,
     such as `(error as unknown) = verdict`, because the compiler does not
     see that write.
   - R2, a field read or a destructuring whose receiver type at the read
     is `any`, as in `(verdict as any).reason` or `loose.reason` with
     `const loose: any = verdict`.
   - R3, a field read or a destructuring of an erased value whose receiver
     type at the read has no part other than `object`, `unknown`, a type
     with a string index signature, written as `Record` or not, or the
     `Record` an `in` check adds. So a read after a bare `'reason' in raw`
     is reported, whether or not the result has that field, and so is a
     read after a guard to `{ [key: string]: unknown }`.
   - R4, a field read or a destructuring of an erased value whose receiver
     type at the read has a part that is a member of the result type, as
     after `'reason' in raw` on a value asserted to be the result, or after
     a guard `v is NoVerdict` or `v is NoVerdict & { checked: true }`.

   The widened probe. The compiler decides R1 from a second program.
   An assertion to `any`, `unknown` or `const` is left alone. So is an
   assertion to T when the operand's own type is assignable to T, because
   it asserts nothing. That covers the declared result type, an
   equivalent declaration of it, `Readonly<...>` of it, a union that holds
   it, and `object`. An operand typed `any` earns no such exemption,
   because `any` is assignable to every type and proves no shape. A union
   or an intersection with `any` is `any` itself. So
   `verdict as any as Other` and `raw as Error` with
   `const raw: any = verdict` are each rewritten and judged at their
   reads. A container that holds `any`, such as `any[]` or `{ v: any }`,
   is not looked into. See item 8 of "Limits of the instruments". Each
   other
   assertion of R1 is rewritten from `x as T` to
   `x as (T) | __Unproven_N`, and `<T>x` to `<(T) | __Unproven_N>x`,
   with one brand class for each assertion. The parentheses keep the
   brand outside a function type or a conditional type. No other type is
   assignable to a brand, and a brand is not an `Error`. A brand is
   assignable to wide types such as `object`, so handing an asserted
   value to an `object` parameter brings no problem. A brand has a string
   index signature, so an `in` check keeps it, and a read of a field off
   `T | __Unproven_N` gives `unknown` with no problem of its own.

   The tests check the rewritten files in memory, with the compiler
   options of `tsconfig.json`. A variable that is given a branded value
   has its written type widened to hold the brand, so that the assignment
   narrows the name to `T | __Unproven_N`. That holds for `=`, `??=`,
   `||=` and `&&=`, and for a name in a destructuring assignment. The
   compiler names the variables to widen: a problem TS2322 on a variable
   that names a brand widens that variable, and the files are checked
   again. This repeats until no variable needs widening. A probe that
   still widens after 20 checks stops the test with an error. Then R1
   reports an assertion in two cases.

   - (b) A field read or a destructuring has a receiver type at the read
     that still holds its brand, alone, in a union or in an intersection.
     This is the main detector for reads, such as `error.message` with
     `error` typed `Error | __Unproven_N`.
   - (a) The rewrite brings a problem in the reached code that the
     program as written does not have. Examples are
     `takesError(value as Error)` with a parameter typed `Error`, and
     `return error.message;` in a function that returns `string`, where
     the read gives `unknown`. A problem is tied to the brands it names,
     else to the brands in the types under its span, else to those in its
     statement. A problem with no brand at all is put on the nearest
     assertion. See item 8 of "Limits of the instruments".

   A check that proves T at run time takes the brand off: `instanceof`, a
   type predicate or an `asserts` function. Truthiness, `typeof x ===
   'object'` and `in` do not. A new assertion assigned to the name brings
   a brand back. So `const error = value as Error;` followed by
   `if (error instanceof Error) return error.message;` passes, and the
   same with `if (error)` is reported. `const e: Error = value as Error;`
   is judged at its reads in the same way. Positions are mapped back from
   the rewritten text, so the report names the cast as it is written.

   Everything else passes. Without a cast, an erased value gains a class
   type such as `Error` only through a check at run time, such as
   `value instanceof Error`. The compiler follows that check to the read
   through closures, `switch`, nested `if`s, loops, `asserts` functions and
   `?:`, so the scan does not need to.

   This does not claim that the verdict can never be an `Error`. TypeScript
   accepts an `Error` that also carries `kind: 'breaking'` as a verdict.
   The reasoning is this. `value instanceof Error` establishes the runtime
   type, so reading `value.message` reads a field that `Error` declares.
   `'code' in value` beside it establishes that `code` exists, and its type
   is `unknown`, so the code must check it before using it as anything
   more specific. The decision to warn still comes from the typed verdict.

Requires:

- The reached code holds at least one warning call. Without one the scan
  cannot tell where the decision is.
- No erasure is reported.

These pass:

- A helper that takes the result under its own type, or under a wider
  declared type, and decides from it.
- A cast to `any` or `unknown` of a value that is not a comparison result.
- A cast of the whole comparison result to `unknown` that only hands it on
  to be written down, such as to `JSON.stringify`, before or after a
  decision made from the typed value. No field is read off it.
- A helper that takes the whole result as `unknown` and reads a field off
  it where the compiler's type is `Error` or another type the result can
  never have, with no cast on the way. For example
  `value instanceof Error ? value.message : JSON.stringify(value)`,
  `const error = value instanceof Error ? value : new Error(String(value))`,
  a `case` of `switch (true)` or `switch (typeof value)`, a guard in an
  `if` and `else` that both return, a call of a function that
  `asserts value is Error`, a closure under the guard, an alias by
  `const`, `let` or an annotation such as `Error`, and a field that an `in`
  check beside `instanceof Error` supplies.
- A cast of a comparison result in code that no save handler reaches.

Two things look alike and differ. `JSON.stringify(verdict as unknown)`
passes: it writes the whole value down and reads no field. `(verdict as
any).reason` fails, even in a log line: it reads a field off an untyped
value. Read `verdict.reason` after narrowing on `no-verdict` instead.

### The instruments

One test checks the other five against texts that exist only in memory. It
does not read the product. Its client gives the verdict from a method named
`compareWithHead`, declares it with three interfaces, and keeps a
text-returning `diff`. A call of `warn()` stands for the warning.
One hundred and twenty-five handlers use the client.

- Four keep the type: a direct read, a typed helper, a bound alias of the
  method, and one with an unrelated cast. The scan must find the method and
  report nothing.
- Eleven erase the type on the way to the decision. Between them they use
  each of the five rules, both cast forms, a function and a constructor.
  The scan must report each.
- Six more do the same through an alias for `any`, through a guard that
  returns before the warning, through a value worked out from the result,
  through a helper that shows the warning itself, and through a cast to
  `unknown` inside a helper whose result feeds the decision. That helper is
  written once as a function and once as an arrow. The scan must report
  each.
- Four more do the same in other ways. Two cast `kind`, read from the
  result, on its own or after a destructuring. Two cast the result where
  only control flow carries it to the decision: a helper that returns
  `true` or `false`, and a flag set in a branch. The scan must report
  each.
- Three cast the whole result only to write it down: to `unknown` after
  the typed decision and before it, and to `object` after it. The scan
  must report nothing.
- Nine read a field off the untyped result only to write it down: off
  the cast, off a variable annotated `any`, off a variable that holds a
  shape asserted through `as unknown as`, off a helper's return that does
  the same, off a cast of a parameter declared `unknown`, off the result
  type asserted back, and after an `in` check, on a field the result has,
  on one it lacks, and through a const alias. Two more erase a result
  already narrowed on `kind` and then read through an `in` check or an
  asserted shape. One more asserts the whole result back and narrows it
  with `in`. Three more read through a `let` alias that a destructuring
  assigns again, through a guard to an index signature, and through a
  guard to a branded member. Five more read a name whose type an
  assignment narrowed: a slot given `verdict as unknown as Other`, a name
  given `value as Error`, a name given a guarded and an asserted value on
  two paths, a name given `value as Error | undefined` and checked only
  for truth, and a name given an asserted value again after its guard. Ten
  more prove nothing at run time: a negated `instanceof`, `typeof` for
  `'object'`, a guard in `||`, a predicate about another argument, a `do`
  condition, an assignment later in a loop that holds the read, a `var`
  declared twice, a write through a cast, a shorthand destructuring
  assignment, and a source with an asserted value in one branch of a
  `?:`. Seven more prove nothing at run time either: a `return` that a
  `continue` can skip, a `throw` that a `catch` resumes, a `return` in a
  `try` that catches, a `var` declared again in the guarded branch, a read in a hoisted function declaration,
  a value passed through a helper that hands its argument back, and names
  bound by destructuring an array or object literal that holds a cast.
  Five more use an asserted value with no proof: a name given
  `value as Error` and checked only for truth, an assertion handed to a
  parameter typed `Error`, an assertion returned from a function typed
  `Error` and checked by the caller, a field read after a bare `in`
  check, and a field read off an assertion to a function type. Two more
  assert a shape onto a value typed `any` and read it with no check:
  `verdict as any as Other`, and `raw as Error` with
  `const raw: any = verdict`. Most of these are reported by R1, at the
  cast that gives the name its asserted value. Where a name is checked by
  `instanceof Error` after its first assertion and then given another,
  only the second is reported. The scan must report each.
- Eight hand the whole result to a helper that takes `unknown` and reads a
  field only after `instanceof Error`, with no cast: `.message` by a member access, by a
  destructuring, through a `const` alias, with an `in` check beside it,
  with both, through a `let` alias and through an alias annotated `Error`,
  and `.code` that only the `in` check beside it supplies. Two more read a
  name given a value by assignment: `value` inside the `instanceof Error`
  branch, and `value` there or a new `Error` on the other path. Six more
  prove at run time: an assignment inside the guard, a `for` loop whose
  step assigns the name, an assignment followed by `return`, a
  destructuring default that only reads the alias, a closure under the
  guard, and a call of a function that asserts `Error`. Six more prove at run time too:
  `value instanceof Error ? value : new Error(...)`, a `case` of
  `switch (true)`, a `case 'string'` of `switch (typeof value)`, an exit by
  an `if` and `else` that both return, a member read off a proven instance
  whose own type is `Error`, and the same proven name on both branches of
  a `?:`. Ten more assert a type onto the verdict and then prove it: a
  name given `value as Error` and checked by `instanceof Error`, a `const`
  asserted the same way and checked, a `const` annotated `Error` and
  checked, a second name given the asserted one and checked, a name with
  no written type given an asserted value and checked, a name given the
  assertion by `??=` and by `||=` and checked, a name that a closure
  assigns and checks in the closure, a type predicate, and a function
  that asserts `Error`. Two more read a name after a call of a closure
  that assigns it an asserted value, once with the closure defined in the
  guard and once before it. The compiler keeps the narrowing across the
  call, which is a limit. Three more cast the verdict to a type it is
  already assignable to: an equivalent declaration of the result type,
  `Readonly<...>` of it, and the result type with `undefined`. One more
  asserts `Error` onto a variable typed `any` that holds the verdict, and
  checks it by `instanceof Error` before the read. Two more cast a
  container that holds `verdict as any` to a shape of `Error`, as
  `[verdict as any] as Error[]` and `{ v: verdict as any } as { v: Error }`,
  and check the element by `instanceof Error` before the read. Two more
  do the same with no check, which is a limit. The scan must report
  nothing.
- Nine more read or cast values that cannot hold the result, or untyped
  values that are not the result: a cast of `kind` destructured from the
  verdict, of `exitCode` destructured after narrowing, of `kind`
  destructured in a callback parameter, of a `for...in` key, and of a
  string beside the verdict in a tuple; a field read off `any` returned by
  a generic helper that another call gives the verdict; a field read off
  an `any` property beside the verdict in a returned object, read as a
  member and as a destructured name; and a cast in a generic utility that
  the verdict passes through. The scan must report nothing.
- One hands the result to a helper that takes `unknown` and whose return
  feeds the decision. The scan must report it.
- One reads the text method and leaves the typed one unused. The scan must
  find no comparison method.

A client whose method returns `Promise<any>` must pass the probe, which is
what the probe test refuses.

These cases of the scope were also checked against builds of the product
outside this repository:

| Case | Instrument handler | Build of the product | Result |
| --- | --- | --- | --- |
| A cast through an alias for `any` feeds the decision | `aliasCast` | The decision reads `(verdict as Loose).kind`, with `type Loose = any` | The scan test fails |
| A cast to `unknown` inside a helper feeds the decision | `castInHelper`, `castInArrowHelper` | The decision reads `loosen(verdict).kind`, where `loosen` returns `v as unknown as { kind?: string }`, once as an arrow and once as a function | The scan test fails, in both builds |
| `kind` is cast in the condition | `kindCast` | The decision reads `(verdict.kind as any) === 'breaking'` | The scan test fails |
| A helper casts the result and returns `true` or `false` | `helperReturnsLiteral` | The decision calls a helper that returns `true` when `(v as unknown as { kind: string }).kind` is `breaking`, and `false` otherwise. This build is also caught by rule 2, a field read off the cast. The instrument handler isolates the return rule. | The scan test fails |
| A flag is set in a branch whose condition casts the result | `flagSet` | `breaking` is set to `true` when `JSON.stringify(verdict as unknown)` holds `"breaking"` | The scan test fails |
| A field is read off the untyped result for the log | `untypedRead` | The line of a no-verdict outcome reads `(verdict as any).reason` | The scan test fails |
| A shape asserted through a variable is read for the log | `castAgainThroughVariable` | `const asserted = verdict as unknown as { reason: string }`, and the line reads `asserted.reason` | The scan test fails |
| A shape asserted through a helper's return is read for the log | `helperResultRead` | The line reads `loosen(verdict).reason`, where `loosen` returns `v as unknown as { reason?: string }` | The scan test fails |
| A field is read after an `in` check | `inCheckRead` | `const raw: unknown = verdict`, and the line reads `raw.reason` after `'reason' in raw` | The scan test fails |
| The result type is asserted back and read | `assertedAsResultType` | `const asserted = verdict as unknown as` the no-verdict member, and the line reads `asserted.reason` | The scan test fails |
| An `in` check on a field the result lacks | `inCheckOnAMissingField` | `raw.changeClass` is written to the Output channel after `'changeClass' in raw` | The scan test fails |
| A helper takes `unknown` and reads a field only after `instanceof Error` | `narrowedBeforeTheRead`, `narrowedDestructuring`, `narrowedAlias`, `letAlias`, `annotatedAlias`, `guardedField`, `guardedCode`, `aliasAndInCheck` | The helper reads `value.message` or `value.code` after `value instanceof Error`, with or without `'code' in value`, by a member access, a destructuring, a `const` or `let` alias or an alias annotated `Error`, and is given the verdict | All tests pass, in each of ten builds: a member read, a destructuring, a `const` alias, a `const` alias then a destructuring, an `in` check beside `instanceof Error` in an `if` and in a conditional, a `const` alias with that `in` check, a `let` alias, an alias annotated `Error`, and a read of `.code` that the `in` check supplies |
| The whole result is asserted back and narrowed with `in` | `unionAssertedThenIn` | `const asserted = verdict as unknown as` the result type, and the line reads `asserted.reason` after `'reason' in asserted` | The scan test fails |
| A slot is given an asserted shape and read | `assertedSlot` | `let detail: Other \| undefined; detail = verdict as unknown as Other;` and a read of `detail.changeClass` | The scan test fails |
| A helper's name is given `value as Error` and read | `assignmentOnly` | `let error: Error \| undefined; error = value as Error; return error.message;` | The scan test fails |
| A helper's name is given `value` inside `instanceof Error` and read there | `assignmentGuarded` | The same name given `value` inside `if (value instanceof Error)`, and read there | All tests pass |
| A guarded and an asserted value reach the name on two paths | `assignmentOnTwoPaths` | `if (value instanceof Error) error = value; else error = value as Error;` and a read after | The scan test fails |
| A guarded value or a new `Error` reaches the name on two paths | `guardedElsePlain` | The same, with `new Error(...)` on the other path | All tests pass |
| The whole verdict is serialized after the typed decision | `serializedAfter` | `JSON.stringify(verdict as unknown)` after the decision | All tests pass |
| A helper's name is given `value as Error` and checked by `instanceof Error` | `guardAfterAssertedAssignment` | `let error: Error \| undefined; error = value as Error; if (error instanceof Error) return error.message;` | All tests pass |
| A `const` is given `value as Error` and checked by `instanceof Error` | `checkAfterAConstAssertion` | `const error = value as Error; if (error instanceof Error) return error.message;` | All tests pass |
| A helper's name is given `value as Error` and checked only for truth | `truthyAfterAnAssertion` | `let error: Error \| undefined; error = value as Error; if (error) return error.message;` | The scan test fails |
| The whole verdict is serialized as `object` after the typed decision | `serializedObjectAfter` | `JSON.stringify(verdict as object)` after the decision | All tests pass |
| The whole verdict is serialized before the typed decision | `serializedBefore` | `JSON.stringify(verdict as unknown)` before the decision | All tests pass |

## Tests that pass before the change

Five tests pass against the product as it is. They must still pass after
the change.

- AC-112, fixture. It does not load the extension.
- AC-113, both fixtures. They do not load the extension.
- AC-114, the matcher for a handed-on cancellation. It does not read the
  product.
- AC-115, the instruments. It does not read the product.

The other 21 fail. Every test that loads the extension fails before the
change where it requires the diff process of the save to be a comparison:
the diff process of today has no `--exit-code`. The five product tests of
AC-115 fail because the save handlers reach no comparison method.

## What the tests need to stay as it is

- A spec file save that finds nothing wrong still writes nothing to the
  Output channel, as today. The absolute line counts of item 7 of "Limits
  of the instruments" rest on it.
- The class `SpecterClient`, exported from `src/client.ts`, with its
  methods declared on the class.
- Save handlers registered by a call written
  `<something>.onDidSaveTextDocument(<handler>, ...)` in a product file.
- `tsconfig.json` in the extension root, including the product source.
- The warning text and its call, `showWarningMessage`, by AC-19.
- A spec file save still runs `parse` and a coverage run, by AC-04. The
  second control save of case_d to case_f reads their effects. A `check`
  run is read only to decide whether step 3 of case_d to case_f applies.
- The warning call keeps the words `Breaking change detected` in its
  arguments, or in a constant or function they name, by AC-19. The scan finds the decision from them.
- The status bar text, by AC-12, and its error state, by AC-24.
- A coverage run with no document still puts the status bar in its error
  state, and a `parse` answer with an error still gives the saved file a
  diagnostic, by AC-59 and AC-04.
- A removed folder still has its in-flight call canceled, by the `removal`
  input of AC-114.

## What no test requires

- An exported type, or the name `DiffVerdict`.
- The name of the comparison method, or its parameters.
- Where `--exit-code` stands among the arguments, or whether the operands
  of the comparison are absolute. The arguments View Diff passes must be
  the saved file's path as it is.
- An order among the calls of a save.
- A timestamp format, or the words of the line.
- An Output line for a breaking verdict, or its absence. No test counts
  lines over a breaking save.
- The name of the terminal, or a call to `show()`.
- That a handler's promise waits for the comparison.
- That a handler's promise resolves when its save is canceled.
- How the client cancels a call: `kill()` or the abort signal.
- How the client queues its work, as long as one process runs at a time.
- That a save runs one comparison only. A second one for the same save
  must end with the same exit code.
- That the folder change handlers settle before the canceled process ends.
- That the same save writes the same line twice, byte for byte.
- What a folder removal by itself writes or shows.
- The tooltip of the status bar.
- That every promise a client method returns settles. The promise of a
  comparison method must.
- An order among the processes of a later save. The save_b test does take
  three saves of one unchanged file to start the same processes.
