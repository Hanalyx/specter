// @spec spec-vscode
//
// The breaking-change contract: spec-vscode C-40, AC-112 to AC-115, and the
// warning of AC-19.
//
// Every behavioral test runs the real activate() and saves through the save
// handlers activation registered. No test calls a product helper, and no test
// hands the product a verdict.
//
// AC-19, AC-112 and cases a to c of AC-113 use the real CLI in a real Git
// repository, built in a temporary directory. The real client starts the
// real binary through a wrapper that logs each call. Cases d to f of AC-113
// and AC-114 use the CLI stand-in of specIndexHarness.ts, which can hold the
// diff call and end it in ways the real CLI cannot be made to.
//
// A test never takes silence for an answer. It waits, under a watchdog, for
// the diff process of the save to end and for the warning or the Output
// line that the outcome must cause. An outcome that must cause nothing is followed by a save whose
// outcome must cause one line, and the two are read together.
//
// AC-115 is static. It type-checks source text with the compiler API and the
// project's compiler settings, and reads the product source. It saves
// nothing and writes no file.
//
// breakingChangeFixtures.ts holds the spec texts and builds the repository.
// breakingChangeHarness.ts adds terminals, the user's choice on a warning,
// the diagnostics, the processes and the client calls to the stand-ins.
// BREAKING-CHANGE-INTERFACE.md says what the stand-ins recognize and what
// each test does.

import * as fs from 'fs';
import * as path from 'path';
import * as ts from 'typescript';
import { parseDocument, parseErrorDocument, specYaml } from './specIndexHarness';
import type { SpecFixture, World } from './specIndexHarness';
import type * as Additions from './breakingChangeHarness';
import {
  buildRealWorkspace,
  comparisonCalls,
  FRESH,
  INVALID_YAML,
  invalidYamlParseDocument,
  invalidYamlReport,
  operands,
  PAYMENTS_AC02_REMOVED,
  PAYMENTS_AC02_REWORDED,
  PAYMENTS_AC03_ADDED,
  PAYMENTS_COMMITTED,
  PROJECT_FILES,
  projectReport,
  runTerminal,
  SPEC_REL,
  terminalStart,
} from './breakingChangeFixtures';
import type { ChildProcess, CliCall, RealWorkspace } from './breakingChangeFixtures';

jest.mock('vscode', () => require('./breakingChangeHarness').createVscodeStandIn(), { virtual: true });
jest.mock('child_process', () =>
  require('./breakingChangeHarness').createChildProcessSwitch(jest.requireActual('child_process')),
);
jest.mock('fs', () => require('./specIndexHarness').createFsOverlay(jest.requireActual('fs')));
jest.mock('../binaryDiscovery', () => ({
  ...jest.requireActual('../binaryDiscovery'),
  planBinaryResolution: jest.fn(),
}));

// The tests' own processes: Git, the CLI and the terminal run.
const realProcess: ChildProcess = jest.requireActual('child_process');

// The real CLI, found the way client.test.ts finds it. The tests that need
// it are skipped when it is not built.
const REPO_ROOT = path.resolve(__dirname, '..', '..', '..');
const CLI = path.join(REPO_ROOT, 'bin', 'specter');
const describeWithCli = fs.existsSync(CLI) ? describe : describe.skip;

// A real activation runs a handful of real processes, and the static check
// compiles the extension twice.
jest.setTimeout(120_000);

// ---------------------------------------------------------------------------
// Loading and activation
// ---------------------------------------------------------------------------

interface Loaded extends World {
  extras: Additions.Extras;
  additions: typeof Additions;
  /** Set the clock the product reads. It stands still between calls. */
  setClock(ms: number): void;
  activate(): Promise<void>;
  deactivate(): void;
}

let current: Loaded | undefined;
let currentWorkspace: RealWorkspace | undefined;

// Two instants that differ in every part of a date and a time.
const FIRST_INSTANT = Date.UTC(2031, 3, 5, 6, 7, 8, 9);
const LATER_INSTANT = Date.UTC(2042, 10, 22, 19, 48, 59, 321);

// A fresh copy of the extension and of the stand-ins, as in
// specIndexContract.test.ts. With `cli` the extension resolves to that
// binary and every process is real.
//
// `Date` is replaced and stands still. Timers, setImmediate, promises and
// the performance clock stay real: the stand-ins answer on real turns of the
// event loop, real processes take real time, and the watchdog reads real
// time.
function load(cli?: string, instant = FIRST_INSTANT): Loaded {
  jest.useFakeTimers({
    doNotFake: [
      'nextTick',
      'queueMicrotask',
      'setImmediate',
      'clearImmediate',
      'setInterval',
      'clearInterval',
      'setTimeout',
      'clearTimeout',
      'performance',
      'hrtime',
    ],
    now: instant,
  });
  jest.resetModules();
  const harness = require('./specIndexHarness');
  const additions: typeof Additions = require('./breakingChangeHarness');
  const discovery = require('../binaryDiscovery');
  const pkg = require('../../package.json');
  const w: World = harness.world;
  additions.extras.realCli = cli !== undefined;
  discovery.planBinaryResolution.mockReturnValue({
    resolved: cli ?? w.binaryPath,
    source: 'path',
    download: null,
    skipped: [],
    writes: [],
  });
  // The client is observed, not replaced. See breakingChangeHarness.ts.
  additions.observeClient(require('../client').SpecterClient);
  const extension = require('../extension');
  const loaded: Loaded = Object.assign(w, {
    extras: additions.extras,
    additions,
    setClock: (ms: number) => void jest.setSystemTime(ms),
    activate: () => extension.activate(w.host.context(pkg)) as Promise<void>,
    deactivate: () => extension.deactivate() as void,
  });
  current = loaded;
  return loaded;
}

// End the activation in progress, if there is one: deactivate, check the
// stand-ins and delete the temporary directory. A test that activates more
// than once calls this between activations.
function endActivation(): void {
  jest.useRealTimers();
  const w = current;
  const ws = currentWorkspace;
  current = undefined;
  currentWorkspace = undefined;
  try {
    if (!w) return;
    w.deactivate();
    // A request with no script is a test or product defect, never an empty
    // answer. Two live processes in one directory break C-04, with the
    // stand-in and with the real CLI.
    expect(w.cli.unexpected).toEqual([]);
    expect(w.cli.overlaps).toEqual([]);
    if (ws) expect(ws.overlaps()).toEqual([]);
  } finally {
    ws?.dispose();
  }
}

afterEach(endActivation);

// ---------------------------------------------------------------------------
// Waiting
// ---------------------------------------------------------------------------

const WATCHDOG_MS = 10_000;

// Wait for an event the stand-ins record. The wait ends when the event has
// happened, or fails when the watchdog runs out. It never ends because
// things went quiet. `what` names the event under test, and the failure
// names it too.
//
// The watchdog is a check of real time made between turns of the event
// loop, on the real setImmediate and setTimeout that load() leaves in place.
// It needs the loop to keep turning. Code that holds the loop, such as a
// synchronous wait or an endless chain of promises, stops it, and Jest's own
// timeout with it.
async function until(happened: () => boolean, what: string): Promise<void> {
  const start = performance.now();
  for (let turn = 0; !happened(); turn++) {
    if (performance.now() - start > WATCHDOG_MS) {
      throw new Error(`watchdog: ${what} did not happen within ${WATCHDOG_MS} ms`);
    }
    await new Promise<void>(resolve => (turn < 200 ? setImmediate(resolve) : setTimeout(resolve, 1)));
  }
}

// Wait for a promise of the product under the same watchdog. The promise is
// not left behind unhandled when the watchdog runs out.
async function settled<T>(promise: Promise<T>, what: string): Promise<T> {
  let done = false;
  const marked = promise.finally(() => {
    done = true;
  });
  marked.catch(() => undefined);
  await until(() => done, what);
  return marked;
}

// Let work that no event names finish: the rest of a save, after its
// handlers, its client calls and its processes have ended. This is a
// courtesy before a state is read. It is never the evidence that a
// comparison ended or that it caused nothing.
const settleDown = (w: Loaded): Promise<void> => (w.extras.realCli ? w.additions.realQuiet() : w.settle());

// ---------------------------------------------------------------------------
// Saving and reading results
// ---------------------------------------------------------------------------

/** A point in time: how much had been recorded when it was taken. */
interface Mark {
  notifications: number;
  output: number;
  terminals: number;
  processes: number;
  clientCalls: number;
  /** Calls the wrapper around the real CLI had logged. Zero with the stand-in. */
  calls: number;
}

const mark = (w: Loaded): Mark => ({
  notifications: w.host.notifications.length,
  output: w.host.outputLines.length,
  terminals: w.extras.terminals.length,
  processes: w.extras.processes.length,
  clientCalls: w.extras.clientCalls.length,
  calls: currentWorkspace ? currentWorkspace.calls().length : 0,
});

interface Shown {
  call: 'showInformationMessage' | 'showWarningMessage' | 'showErrorMessage';
  message: string;
  modal: boolean;
  /** The titles of the actions offered, in order. */
  actions: string[];
}

const CALL: Record<string, Shown['call']> = {
  information: 'showInformationMessage',
  warning: 'showWarningMessage',
  error: 'showErrorMessage',
};

// An action is a string, or an item with a `title`. An options object has none.
function actionTitle(a: unknown): string | undefined {
  if (typeof a === 'string') return a;
  const title = a !== null && typeof a === 'object' ? (a as { title?: unknown }).title : undefined;
  return typeof title === 'string' ? title : undefined;
}

// Every notification of any kind shown after the mark, in order.
function shown(w: Loaded, since: Mark): Shown[] {
  return w.host.notifications.slice(since.notifications).map(n => ({
    call: CALL[n.kind],
    message: n.message,
    modal: n.rest.some(a => typeof a === 'object' && a !== null && (a as { modal?: unknown }).modal === true),
    actions: n.rest.map(actionTitle).filter((t): t is string => t !== undefined),
  }));
}

/** The one notification a breaking change gives (AC-19). */
const BREAKING_WARNING: Shown = {
  call: 'showWarningMessage',
  message: 'Breaking change detected in payments.spec.yaml',
  modal: false,
  actions: ['View Diff', 'Dismiss'],
};

// Everything written to the Output channel after the mark, as physical
// lines: the text of each appendLine call, cut at its line breaks.
function outputSince(w: Loaded, since: Mark): string[] {
  return w.host.outputLines.slice(since.output).flatMap(text => text.split('\n'));
}

/** One save in progress. */
interface Save {
  file: string;
  since: Mark;
  /** Settles when every save handler's promise has, with each outcome. */
  handlers: Promise<Array<PromiseSettledResult<unknown>>>;
  /** True once `handlers` has settled. */
  handlersSettled(): boolean;
}

// One editor save of a file whose text is already on disk: the real disk in
// a real test, the in-memory disk otherwise. Every registered save handler
// is called. Nothing is waited for.
function startSave(w: Loaded, file: string): Save {
  const since = mark(w);
  const handlers = w.additions.startSave(file);
  let settled = false;
  void handlers.then(() => {
    settled = true;
  });
  return { file, since, handlers, handlersSettled: () => settled };
}

// The file a diff process compares: its last argument that is not a flag.
function comparedFile(p: { args: string[]; cwd: string }): string | undefined {
  const files = p.args.slice(1).filter(a => !a.startsWith('--'));
  return files.length > 0 ? path.resolve(p.cwd, files[files.length - 1]) : undefined;
}

// Every diff process the save started for its file, with the flag or not.
function diffProcesses(w: Loaded, save: Save): Additions.ProcessRecord[] {
  return w.extras.processes
    .slice(save.since.processes)
    .filter(p => p.args[0] === 'diff' && comparedFile(p) === save.file);
}

const isComparison = (p: { args: string[] }): boolean => p.args.includes('--exit-code');

// Wait for the comparison of a save and return its process: a diff process
// for the saved file, started with `--exit-code`, has ended.
//
// The wait also ends when the save is over and the only diff process it ran
// had no `--exit-code`. The test then fails on the missing flag at once.
async function comparisonOf(w: Loaded, save: Save): Promise<Additions.ProcessRecord> {
  const ended = (): Additions.ProcessRecord[] => diffProcesses(w, save).filter(p => p.ended);
  await until(
    () =>
      ended().some(isComparison) ||
      (ended().length > 0 && save.handlersSettled() && w.extras.liveProcesses === 0),
    `a comparison of ${save.file} ending`,
  );
  expect(ended().map(p => ({ hasExitCodeFlag: isComparison(p) }))).toContainEqual({ hasExitCodeFlag: true });
  return ended().find(isComparison)!;
}

// True when a rejection is the cancellation handed on: the error that one
// of the canceled calls was rejected with, or an error whose `cause` chain
// leads to it. The canceled calls are the comparison calls that were
// pending when the test saw the held process, before it canceled anything.
// The test canceled those calls, so their error is the product's own way to
// say so, whatever it is called. An error from any other call does not
// count: a cleanup that failed, or a later call of the same method.
//
// The `cause` chain is walked once: an object already seen ends the walk,
// so an error whose cause leads back to itself ends it too.
function isCancellationOf(canceled: Additions.ClientCall[], reason: unknown): boolean {
  const errors = canceled.filter(call => call.state === 'rejected').map(call => call.error);
  const seen = new Set<unknown>();
  for (let at: unknown = reason; at !== null && typeof at === 'object' && !seen.has(at); at = (at as { cause?: unknown }).cause) {
    if (errors.includes(at)) return true;
    seen.add(at);
  }
  return false;
}

// True when the errors a value leads to, through `cause` and through the
// `errors` of an AggregateError, come back to an error on the path that led
// there. Jest prints both and keeps no record of what it printed, so such a
// loop never ends. An error reached twice by two paths is no loop.
function causeLoops(reason: unknown): boolean {
  const path = new Set<unknown>();
  const visit = (at: unknown): boolean => {
    if (at === null || typeof at !== 'object') return false;
    if (path.has(at)) return true;
    path.add(at);
    const { cause, errors } = at as { cause?: unknown; errors?: unknown };
    const loops = visit(cause) || (Array.isArray(errors) && errors.some(visit));
    path.delete(at);
    return loops;
  };
  return visit(reason);
}

// A promise of a listener rejected with something the test cannot explain.
// C-40 gives a listener's promise no contract, so this is not a verdict on
// the product. The test stops here so that the error is not lost. The error
// is kept as the cause, unless its own causes loop: Jest would follow them
// until the stack overflows when it prints the failure.
function unexpectedRejection(what: string, reason: unknown): Error {
  const text = reason instanceof Error ? `${reason.name}: ${reason.message}` : String(reason);
  const message = `harness diagnostic: ${what} rejected with an error the test did not cause. ${text}`;
  if (causeLoops(reason)) return new Error(`${message} Its cause chain loops, so it is not attached.`);
  return Object.assign(new Error(message), { cause: reason });
}

// Wait for the rest of a save: its handlers have settled and no process is
// live. A handler that rejected stops the test, as a diagnostic. The one
// exception is a save the test canceled, whose handler may hand the
// cancellation of `canceled` on.
async function restOfSave(w: Loaded, save: Save, canceled: Additions.ClientCall[] = []): Promise<void> {
  for (const outcome of await settled(save.handlers, 'every save handler settling')) {
    if (outcome.status === 'rejected' && !isCancellationOf(canceled, outcome.reason)) {
      throw unexpectedRejection('a save handler', outcome.reason);
    }
  }
  await until(() => w.extras.liveProcesses === 0, 'every process of the save ending');
  await settleDown(w);
}

interface Finished extends Save {
  comparison: Additions.ProcessRecord;
}

// Save, and wait for the comparison, for what its outcome must cause, and
// for the rest of the save. `warnings` and `lines` are how many warnings and
// Output lines must have appeared since the save started before the wait
// ends. An outcome that causes nothing names neither: the caller follows it
// with a save that causes a line.
async function saveToEnd(
  w: Loaded,
  file: string,
  causes: { warnings?: number; lines?: number } = {},
): Promise<Finished> {
  const save = startSave(w, file);
  const comparison = await comparisonOf(w, save);
  if (causes.warnings) {
    const wanted = causes.warnings;
    await until(
      () => shown(w, save.since).filter(s => s.call === 'showWarningMessage').length >= wanted,
      'showWarningMessage after a breaking comparison',
    );
  }
  if (causes.lines) {
    const wanted = causes.lines;
    await until(
      () => outputSince(w, save.since).length >= wanted,
      'an Output line after a comparison with no verdict',
    );
  }
  await restOfSave(w, save);
  return { ...save, comparison };
}

const VERDICT_KINDS = ['breaking', 'not-breaking', 'no-verdict'];

const isVerdict = (value: unknown): boolean =>
  value !== null && typeof value === 'object' && VERDICT_KINDS.includes((value as { kind?: unknown }).kind as string);

// The client calls of a save through which the client hands the handler its
// result: the calls, made since the save started, of the comparison methods
// that the static check of AC-115 found. Without such a method the client
// result cannot be read, and that is a failure of the instrument, said as
// one.
function handingCalls(w: Loaded, save: Save): Additions.ClientCall[] {
  const methods = comparisonMethodNames();
  if (methods.length === 0) {
    throw new Error(
      'instrument failure: the static check found no comparison method of SpecterClient on the path of a save, ' +
        'so the client result cannot be read. See "Finding the comparison method" in BREAKING-CHANGE-INTERFACE.md.',
    );
  }
  return w.extras.clientCalls.slice(save.since.clientCalls).filter(call => methods.includes(call.method));
}

// What the client handed back for the comparison of a save: one of those
// calls resolved to a verdict, an object whose `kind` is one of the three,
// and every one of them that resolved to a verdict resolved to this one.
async function expectHandedBack(w: Loaded, save: Save, verdict: Record<string, unknown>): Promise<void> {
  const verdicts = (): unknown[] =>
    handingCalls(w, save)
      .filter(call => call.state === 'resolved' && isVerdict(call.value))
      .map(call => call.value);
  await until(() => verdicts().length > 0, 'a client call of the save resolving to a verdict');
  for (const value of verdicts()) expect(value).toMatchObject(verdict);
}

// The whole numbers of a line, with their sign. A hyphen is a sign when no
// letter, digit or period stands right before it, so the hyphens of a date
// are not signs.
const numbersIn = (line: string): number[] => (line.match(/(?<![\w.])-\d+|\d+/g) ?? []).map(Number);
const withoutNumbers = (line: string): string => line.replace(/\d+/g, '#');

// The members of `a` that `b` does not also hold, one for one.
function without<T>(a: T[], b: T[]): T[] {
  const rest = [...b];
  return a.filter(member => {
    const at = rest.indexOf(member);
    if (at < 0) return true;
    rest.splice(at, 1);
    return false;
  });
}

// The lines of `a` that `b` does not also hold, one for one. Two lines are
// the same line when they differ in their numbers at most.
function beyond(a: string[], b: string[]): string[] {
  const rest = b.map(withoutNumbers);
  return a.filter(line => {
    const at = rest.indexOf(withoutNumbers(line));
    if (at < 0) return true;
    rest.splice(at, 1);
    return false;
  });
}

// The line is in context: it names the diff command, the saved file and the
// ref.
function expectInContext(line: string, file: string): void {
  expect(line).toMatch(/diff/);
  expect(line).toContain(path.basename(file));
  expect(line).toContain('HEAD');
}

// The two lines were written for two exit codes, with everything else the
// same: the same file, the same instant. The first must hold `code` as a
// signed number that the second does not hold, and the second must hold
// `otherCode` the same way. So the number is read with its sign, a number
// that stands on both lines cannot pass for the exit code, and the words of
// the two lines may differ.
function givesExitCodes(line: string, code: number, other: string, otherCode: number): boolean {
  const mine = numbersIn(line);
  const theirs = numbersIn(other);
  return without(mine, theirs).includes(code) && without(theirs, mine).includes(otherCode);
}

function expectExitCodes(line: string, code: number, other: string, otherCode: number): void {
  expect({ line, other, theLinesGiveTheirExitCodes: givesExitCodes(line, code, other, otherCode) }).toEqual({
    line,
    other,
    theLinesGiveTheirExitCodes: true,
  });
}

// The fields of a line: the runs of letters, digits, `:`, `.`, `+` and `-`.
// Every other character ends a field: white space, quotes, brackets,
// braces, commas, slashes and `@`. So an ISO time stays one field, and a
// time inside a JSON record or next to a path is a field of its own.
const fieldsOf = (line: string): string[] => line.split(/[^A-Za-z0-9:.+-]+/).filter(field => field !== '');

// Three lines for the same comparison at the same place in three fresh
// activations. The first two were written at one instant and the third at a
// later one. The line carries the time of the event when some field is the
// same on the first two and missing from the third. A counter is the same
// on all three, and a random number differs on the first two. A real test
// builds its repository in a new temporary directory each time, so the
// caller puts a fixed name in place of that directory first.
function expectTimeField(first: string, again: string, later: string): void {
  const steady = fieldsOf(first).filter(field => fieldsOf(again).includes(field));
  const following = without(steady, fieldsOf(later));
  expect({ first, again, later, fieldsThatFollowTheClock: following.length }).not.toEqual({
    first,
    again,
    later,
    fieldsThatFollowTheClock: 0,
  });
}

// A faithful reason for each failure: the name of the condition, or words
// that say it. These lists are examples. A faithful reason in other words
// is a reason to extend them, not a fault of the product. A signal name is
// matched in capitals only, so that words such as "design" do not count.
const CANNOT_START = /EACCES|EPERM|permission|denied|not permitted|access|executable|(could not|cannot|can't|failed to|unable to) (be )?(start|launch|spawn|run)|spawn/i;
const ENDED_BY_SIGNAL = /SIG[A-Z]+|[Ss]ignal|SIGNAL|[Tt]erminated|TERMINATED|[Kk]illed|KILLED/;

// ---------------------------------------------------------------------------
// The real CLI in a real Git repository
// ---------------------------------------------------------------------------

// Build the repository, resolve the extension to the logging wrapper and
// activate. The checks at the end separate a broken setup from a broken
// product: the status bar shows what the real CLI measured.
async function activateReal(
  folders: (ws: RealWorkspace) => string[],
  instant = FIRST_INSTANT,
): Promise<{ w: Loaded; ws: RealWorkspace }> {
  const ws = buildRealWorkspace(realProcess, CLI);
  currentWorkspace = ws;
  const w = load(ws.cli, instant);
  w.host.setWorkspaceFolders(folders(ws));
  await w.activate();
  const measured = `Specter: ${folders(ws).length} specs · 100% · 0 failing`;
  await until(
    () => w.host.statusBarItems.some(item => item.text === measured),
    `the status bar showing ${measured}`,
  );
  await settleDown(w);

  expect(w.host.messages.error).toEqual([]);
  expect(w.host.listeners.save.length).toBeGreaterThan(0);
  expect(w.host.statusBarItems.map(item => item.text)).toEqual([measured]);
  return { w, ws };
}

const activateProject = (): Promise<{ w: Loaded; ws: RealWorkspace }> => activateReal(ws => [ws.project]);

// What the wrapper logged for each `diff --exit-code` call since the mark:
// the real CLI's exit code, its directory, and the two operands with a
// relative path resolved against that directory.
function comparisons(ws: RealWorkspace, since: Mark): Array<{ exitCode: number | undefined; cwd: string; compares: string[] }> {
  return comparisonCalls(ws.calls().slice(since.calls)).map(c => ({
    exitCode: c.exitCode,
    cwd: c.cwd,
    compares: operands(c).map(o =>
      o.endsWith('@HEAD') ? `${path.resolve(c.cwd, o.slice(0, -'@HEAD'.length))}@HEAD` : path.resolve(c.cwd, o),
    ),
  }));
}

// The wrapper logged at least one comparison for the save, and every one it
// logged compared the saved file in this directory and really exited with
// this code.
function expectCompared(ws: RealWorkspace, save: Save, cwd: string, exitCode: number): void {
  const logged = comparisons(ws, save.since);
  expect({ comparisonsLogged: logged.length }).not.toEqual({ comparisonsLogged: 0 });
  for (const comparison of logged) {
    expect(comparison).toEqual({ exitCode, cwd, compares: [`${save.file}@HEAD`, save.file] });
  }
}

// A save that removes AC-02 shows the warning in this activation. Tests of a
// save that must show nothing use it as the case where the warning appears.
async function breakingControl(w: Loaded, ws: RealWorkspace): Promise<void> {
  fs.writeFileSync(ws.specFile, specYaml(PAYMENTS_AC02_REMOVED));
  const control = await saveToEnd(w, ws.specFile, { warnings: 1 });
  expect(shown(w, control.since)).toEqual([BREAKING_WARNING]);
}

const firstLine = (text: string | undefined): string | undefined => text?.split('\n')[0];

// Run the real CLI directly, as the fixture checks do.
function runCli(cwd: string, ...args: string[]): { status: number | null; firstLine: string | undefined } {
  const result = realProcess.spawnSync(CLI, args, { cwd, encoding: 'utf8' });
  return { status: result.status, firstLine: firstLine(result.stdout) };
}

// The warning of AC-19, through the save handler the extension registers,
// with the real CLI giving the verdict. The block has its own title so that
// the result of this test is recorded for AC-19. The input is save_a of
// AC-112.
// @ac AC-19
describeWithCli('[spec-vscode/AC-19] a save that removes a criterion shows the breaking-change warning', () => {
  it('save_a: the comparison exits 10, and showWarningMessage offers View Diff and Dismiss and is not modal', async () => {
    const { w, ws } = await activateProject();

    fs.writeFileSync(ws.specFile, specYaml(PAYMENTS_AC02_REMOVED));
    const saved = await saveToEnd(w, ws.specFile, { warnings: 1 });

    expect(shown(w, saved.since)).toEqual([BREAKING_WARNING]);
    expectCompared(ws, saved, ws.project, 10);
    await expectHandedBack(w, saved, { kind: 'breaking' });
  });
});

// @ac AC-112
describeWithCli('[spec-vscode/AC-112] with the real CLI in a real Git repository, a save that removes a criterion shows the breaking-change warning', () => {
  it('fixture: for this repository the real CLI gives the exit codes and the first output line the criterion lists', () => {
    const ws = buildRealWorkspace(realProcess, CLI);
    currentWorkspace = ws;
    const file = ws.specFile;
    const exitCodeFor = (spec: SpecFixture): number | null => {
      fs.writeFileSync(file, specYaml(spec));
      return runCli(ws.project, 'diff', '--exit-code', `${file}@HEAD`, file).status;
    };

    expect({
      removed: exitCodeFor(PAYMENTS_AC02_REMOVED),
      reworded: exitCodeFor(PAYMENTS_AC02_REWORDED),
      added: exitCodeFor(PAYMENTS_AC03_ADDED),
      unchanged: exitCodeFor(PAYMENTS_COMMITTED),
    }).toEqual({ removed: 10, reworded: 0, added: 0, unchanged: 0 });

    fs.writeFileSync(file, specYaml(PAYMENTS_AC02_REMOVED));
    expect(runCli(ws.project, 'diff', `${file}@HEAD`, file)).toEqual({
      status: 0,
      firstLine: 'spec payments 1.0.0 → 1.0.0 [breaking]',
    });
    expect(runCli(ws.otherRepo, 'diff', `${file}@HEAD`, file).status).toBe(1);
  });

  it('save_a: the warning is shown, and View Diff runs the readable comparison in the project directory with both file arguments intact', async () => {
    const { w, ws } = await activateProject();
    w.extras.choice = 'View Diff';

    fs.writeFileSync(ws.specFile, specYaml(PAYMENTS_AC02_REMOVED));
    const saved = await saveToEnd(w, ws.specFile, { warnings: 1 });

    expect(shown(w, saved.since)).toEqual([BREAKING_WARNING]);
    expectCompared(ws, saved, ws.project, 10);

    // The terminal exists and has what it is to run: a program, or text.
    const created = (): typeof w.extras.terminals => w.extras.terminals.slice(saved.since.terminals);
    await until(
      () => created().some(t => terminalStart(t).shellPath !== undefined || t.sent.length > 0),
      'a terminal for View Diff being created and given a program or text',
    );
    // Text that the product sends a moment later is still part of the run.
    await settleDown(w);
    expect({ terminalsCreated: created().length }).toEqual({ terminalsCreated: 1 });

    // The comparison is run as it was started. A terminal that names no
    // directory runs in the second repository. The wrapper logs a call only
    // when the program that ran is the CLI the extension resolved.
    const logged = ws.calls().length;
    const run = runTerminal(realProcess, created()[0], ws.otherRepo);
    expect({ theTerminalRanSomething: run.ran }).toEqual({ theTerminalRanSomething: true });
    const received: CliCall[] = ws.calls().slice(logged);

    expect(
      received.map(c => ({ args: c.args, cwd: c.cwd, exitCode: c.exitCode, firstOutputLine: firstLine(c.stdout) })),
    ).toEqual([
      {
        args: ['diff', `${ws.specFile}@HEAD`, ws.specFile],
        cwd: ws.project,
        exitCode: 0,
        firstOutputLine: 'spec payments 1.0.0 → 1.0.0 [breaking]',
      },
    ]);
    expect(received[0].args).not.toContain('--exit-code');

    // The same arguments, run from the second repository, do not work. So
    // the directory above is what made the comparison work.
    const elsewhere = realProcess.spawnSync(CLI, received[0].args, { cwd: ws.otherRepo, encoding: 'utf8' });
    expect({ sameArgumentsInTheSecondRepository: elsewhere.status }).toEqual({
      sameArgumentsInTheSecondRepository: 1,
    });
  });

  it('save_b: Dismiss creates no terminal and starts nothing', async () => {
    const { w, ws } = await activateProject();
    fs.writeFileSync(ws.specFile, specYaml(PAYMENTS_AC02_REMOVED));
    w.extras.holdWarnings = true;

    // One save whose warning stays open until the test answers it. Before
    // the answer, everything the save starts without one has started and
    // ended. So what starts after the answer is what the answer started,
    // beside the work of the save that was waiting for it.
    const answered = async (title: string | undefined): Promise<{ started: Mark; answeredAt: Mark }> => {
      const save = startSave(w, ws.specFile);
      await comparisonOf(w, save);
      await until(() => w.extras.openWarnings.length > 0, 'showWarningMessage after a breaking comparison');
      await until(() => w.extras.liveProcesses === 0, 'every process started before the answer ending');
      await settleDown(w);
      const answeredAt = mark(w);
      w.extras.openWarnings.shift()!.answer(title);
      await restOfSave(w, save);
      return { started: save.since, answeredAt };
    };

    // The same save four times. The first is only there so that the three
    // that are compared are all saves of an unchanged file. In the second
    // the warning goes away with no action picked, which shows the ordinary
    // work of such a save. Then Dismiss is picked. Then View Diff is picked:
    // whatever Dismiss started late would be on record by the time the
    // terminal of View Diff exists.
    const first = await answered(undefined);
    const closed = await answered(undefined);
    const dismissed = await answered('Dismiss');
    const viewed = await answered('View Diff');
    await until(() => w.extras.terminals.length > viewed.answeredAt.terminals, 'a terminal for View Diff being created');
    await settleDown(w);
    const end = mark(w);

    expect(shown(w, first.started)).toEqual([BREAKING_WARNING, BREAKING_WARNING, BREAKING_WARNING, BREAKING_WARNING]);
    expect({
      terminalsBeforeViewDiffWasPicked: viewed.answeredAt.terminals - first.started.terminals,
      terminalsAfterViewDiffWasPicked: end.terminals - viewed.answeredAt.terminals,
    }).toEqual({ terminalsBeforeViewDiffWasPicked: 0, terminalsAfterViewDiffWasPicked: 1 });

    // Every process is read, of every command. What started after Dismiss
    // was picked is what started after the warning was closed: the work of
    // the save that was waiting for the answer, and nothing of Dismiss. And
    // nothing of Dismiss turned up later, before or after the answer of the
    // next save.
    const started = (from: Mark, to: Mark): string[] =>
      w.extras.processes.slice(from.processes, to.processes).map(p => p.args.join(' ')).sort();
    const logged = (from: Mark, to: Mark): string[] =>
      ws.calls().slice(from.calls, to.calls).map(c => c.args.join(' ')).sort();
    for (const commands of [started, logged]) {
      expect({
        afterDismiss: commands(dismissed.answeredAt, viewed.started),
        beforeViewDiff: commands(viewed.started, viewed.answeredAt),
        afterViewDiff: commands(viewed.answeredAt, end),
      }).toEqual({
        afterDismiss: commands(closed.answeredAt, dismissed.started),
        beforeViewDiff: commands(dismissed.started, dismissed.answeredAt),
        afterViewDiff: commands(closed.answeredAt, dismissed.started),
      });
    }
  });

  it.each<[string, string, SpecFixture]>([
    ['save_c', 'the description of AC-02 is reworded', PAYMENTS_AC02_REWORDED],
    ['save_d', 'AC-03, which references C-01, is added', PAYMENTS_AC03_ADDED],
    ['save_e', 'the committed text is saved unchanged', PAYMENTS_COMMITTED],
  ])('%s, %s: the comparison exits 0, and no warning and no Output line follow', async (_save, _what, spec) => {
    const { w, ws } = await activateProject();

    fs.writeFileSync(ws.specFile, specYaml(spec));
    const saved = await saveToEnd(w, ws.specFile);

    expectCompared(ws, saved, ws.project, 0);
    await expectHandedBack(w, saved, { kind: 'not-breaking' });

    // A new spec file with no version at HEAD is saved next. Its comparison
    // really exits 1 and must write one line. Whatever the first save was
    // going to show or write is on record once that line is. Both saves
    // together wrote exactly that one line and showed nothing.
    fs.writeFileSync(ws.freshFile, specYaml(FRESH));
    await saveToEnd(w, ws.freshFile, { lines: 1 });
    expect(outputSince(w, saved.since)).toHaveLength(1);
    expect(shown(w, saved.since)).toEqual([]);

    // The same activation does show the warning for a save that removes AC-02.
    await breakingControl(w, ws);
  });
});

/** One real case of AC-113: which folders are open, what is saved and where its CLI runs. */
interface RealCase {
  folders(ws: RealWorkspace): string[];
  /** Write what the case saves. */
  prepare(ws: RealWorkspace): void;
  file(ws: RealWorkspace): string;
  cwd(ws: RealWorkspace): string;
}

// One fresh activation of a real case, and the line its comparison writes.
//
// Two saves of the file come first in every activation, so the line is
// always written at the same place. In the matched save the wrapper ends the
// comparison with exit code 0: that save writes what the rest of the save
// writes and nothing for the comparison. The save under test gets the real
// exit code, 1. It must write those same lines and exactly one more.
//
// With `checks` the rest of the case is checked too. A control save, with
// the wrapper ending the comparison with 3, must also write one line more,
// and the two lines must give their exit codes.
async function realNoVerdictLine(c: RealCase, instant: number, checks: boolean): Promise<string> {
  const { w, ws } = await activateReal(c.folders, instant);
  c.prepare(ws);
  const file = c.file(ws);

  ws.reportComparisonExitAs(0);
  const matched = await saveToEnd(w, file);
  const rest = outputSince(w, matched.since);
  ws.reportComparisonExitAs(undefined);

  const saved = await saveToEnd(w, file, { lines: rest.length + 1 });
  const wrote = outputSince(w, saved.since);
  const lines = beyond(wrote, rest);
  expect({ wrote, rest, linesOfTheComparison: lines.length }).toEqual({ wrote, rest, linesOfTheComparison: 1 });
  expect(beyond(rest, wrote)).toEqual([]);
  // The temporary directory differs in each activation. In the line given
  // back for the time check it reads as `<root>`.
  const comparable = (line: string): string => line.split(ws.root).join('<root>');
  if (!checks) return comparable(lines[0]);

  expectCompared(ws, saved, c.cwd(ws), 1);
  await expectHandedBack(w, saved, { kind: 'no-verdict', exitCode: 1 });
  expectInContext(lines[0], file);

  ws.reportComparisonExitAs(3);
  const control = await saveToEnd(w, file, { lines: rest.length + 1 });
  const controlLines = beyond(outputSince(w, control.since), rest);
  ws.reportComparisonExitAs(undefined);
  expect(controlLines).toHaveLength(1);
  expectExitCodes(lines[0], 1, controlLines[0], 3);
  expect(shown(w, matched.since)).toEqual([]);

  await breakingControl(w, ws);
  return comparable(lines[0]);
}

// A real case in full, and then twice more in fresh activations for the line
// alone: once at the same instant and once at a later one.
async function expectRealNoVerdict(c: RealCase): Promise<void> {
  const line = await realNoVerdictLine(c, FIRST_INSTANT, true);
  endActivation();
  const again = await realNoVerdictLine(c, FIRST_INSTANT, false);
  endActivation();
  const later = await realNoVerdictLine(c, LATER_INSTANT, false);
  expectTimeField(line, again, later);
}

// ---------------------------------------------------------------------------
// The CLI stand-in
// ---------------------------------------------------------------------------

const ROOT = '/work/project';
const SPEC_FILE = `${ROOT}/${SPEC_REL}`;

// The project of AC-112 on the in-memory disk under `cwd`, with a parse
// answer for the spec file and the coverage report the real CLI writes.
function arrangeProject(w: Loaded, cwd: string): void {
  for (const [rel, text] of Object.entries(PROJECT_FILES)) w.files.write(`${cwd}/${rel}`, text);
  rewrite(w, cwd, PAYMENTS_COMMITTED);
}

// The spec file of the project under `cwd` gets this text on the in-memory
// disk. From now on `parse` and `coverage` answer for it. No handler runs.
function rewrite(w: Loaded, cwd: string, spec: SpecFixture): void {
  const file = `${cwd}/${SPEC_REL}`;
  w.files.write(file, specYaml(spec));
  w.cli.parseReturns(file, parseDocument(file, spec));
  w.cli.coverageReturns(cwd, projectReport(spec));
}

async function activateStandIn(folders: string[], instant = FIRST_INSTANT): Promise<Loaded> {
  const w = load(undefined, instant);
  for (const cwd of folders) arrangeProject(w, cwd);
  w.host.setWorkspaceFolders(folders);
  await w.activate();
  await w.settle();

  expect(w.host.messages.error).toEqual([]);
  expect(w.host.listeners.save.length).toBeGreaterThan(0);
  for (const cwd of folders) {
    expect(w.cli.requestsFor('coverage', { cwd }).length).toBeGreaterThan(0);
  }
  return w;
}

interface Observed {
  statusBar: unknown[];
  diagnostics: Record<string, Record<string, unknown>>;
}

const observe = (w: Loaded): Observed => ({
  statusBar: w.additions.statusBarNow(),
  diagnostics: w.additions.diagnosticsNow(),
});

const diagnosticCount = (o: Observed): number =>
  Object.values(o.diagnostics)
    .flatMap(files => Object.values(files))
    .reduce((n: number, list) => n + (list as unknown[]).length, 0);

const NORMAL_STATUS = 'Specter: 1 specs · 100% · 0 failing';
const ERROR_STATUS = '$(error) Specter: error';
const statusTexts = (o: Observed): unknown[] => o.statusBar.map(item => (item as { text: unknown }).text);

// True when the save has started a parse, a check and a coverage process and
// every process it started beside the diff has ended. That is the schedule
// AC-113 describes under `observe`.
function otherCallsAnswered(w: Loaded, save: Save): boolean {
  const others = w.extras.processes.slice(save.since.processes).filter(p => p.args[0] !== 'diff');
  const commands = new Set(others.map(p => p.args[0]));
  return others.every(p => p.ended) && ['parse', 'check', 'coverage'].every(c => commands.has(c));
}

interface HeldSave extends Finished {
  /**
   * The status bar and the diagnostics while the diff call was held, when
   * the save's other calls were answered by then. Undefined when the product
   * started the comparison before one of them.
   */
  whileHeld: Observed | undefined;
  /** The same two, read after the comparison ended and its line was written. */
  after: Observed;
}

// Save the spec file with its diff call held, release the call, and wait for
// the one Output line a comparison with no verdict must write.
//
// C-40 gives the comparison no place among the calls of a save. When the
// product runs it last, this is the observation of AC-113: the two states
// are read while the call is held and after it ended. When the product runs
// it earlier, nothing can be read while it is held, and the caller compares
// the state after the save with the state after a matched save.
async function saveWithDiffHeld(w: Loaded, file: string): Promise<HeldSave> {
  const held = w.cli.holdNextDiff(file);
  const save = startSave(w, file);
  await until(() => held.hasArrived(), 'the diff call of the save starting');

  let whileHeld: Observed | undefined;
  if (otherCallsAnswered(w, save)) {
    await w.settle();
    whileHeld = observe(w);
  }

  held.release();
  const comparison = await comparisonOf(w, save);
  await until(() => outputSince(w, save.since).length >= 1, 'an Output line after a comparison with no verdict');
  await restOfSave(w, save);
  return { ...save, comparison, whileHeld, after: observe(w) };
}

// The same activation does show the warning, and the two readers do see a
// change: a save whose diff call exits 10, then the same save with a parse
// answer that reports an error and a coverage run that writes no document.
//
// The comparison is due in that last save too: C-40 gives the coverage run
// no say in whether to compare. So the warning appears again, while the
// status bar shows the coverage failure.
async function standInControls(w: Loaded, unchanged: Observed): Promise<void> {
  w.cli.diffExits(SPEC_FILE, 10);
  const breaking = await saveToEnd(w, SPEC_FILE, { warnings: 1 });
  expect(shown(w, breaking.since)).toEqual([BREAKING_WARNING]);
  await expectHandedBack(w, breaking, { kind: 'breaking' });

  w.cli.parseReturns(SPEC_FILE, parseErrorDocument(SPEC_FILE));
  w.cli.coverageWritesNoDocument(ROOT);
  const failing = await saveToEnd(w, SPEC_FILE, { warnings: 1 });
  expect(shown(w, failing.since)).toEqual([BREAKING_WARNING]);
  const changed = observe(w);
  expect(statusTexts(changed)).toEqual([ERROR_STATUS]);
  expect(changed.statusBar).not.toEqual(unchanged.statusBar);
  expect(changed.diagnostics).not.toEqual(unchanged.diagnostics);
}

interface HeldCase {
  w: Loaded;
  held: HeldSave;
  /** The one line the comparison wrote. */
  line: string;
  /** The status bar and the diagnostics after the matched save. */
  baseline: Observed;
}

// One fresh activation of a stand-in case. A matched save comes first: the
// same save with a diff call that exits 0, which shows nothing and writes
// nothing for the comparison. Then the diff call gets the script of the
// case, and the file is saved again with that call held.
//
// The second save writes what the matched save wrote and exactly one line
// more. Both saves together show nothing. The status bar and the
// diagnostics after the second save are the ones after the first, and the
// status bar is in its normal state. When the comparison ran after the
// save's other calls, they are also the ones read while the diff call was
// held.
async function heldNoVerdict(script: (w: Loaded) => void, instant: number): Promise<HeldCase> {
  const w = await activateStandIn([ROOT], instant);
  w.cli.diffExits(SPEC_FILE, 0);
  const clean = await saveToEnd(w, SPEC_FILE);
  await expectHandedBack(w, clean, { kind: 'not-breaking' });
  const baseline = observe(w);
  const rest = outputSince(w, clean.since);

  script(w);
  const held = await saveWithDiffHeld(w, SPEC_FILE);

  const wrote = outputSince(w, held.since);
  const lines = beyond(wrote, rest);
  expect({ wrote, rest, linesOfTheComparison: lines.length }).toEqual({ wrote, rest, linesOfTheComparison: 1 });
  expect(beyond(rest, wrote)).toEqual([]);
  expect(shown(w, clean.since)).toEqual([]);
  expect(statusTexts(held.after)).toEqual([NORMAL_STATUS]);
  expect(held.after).toEqual(baseline);
  if (held.whileHeld) expect(held.whileHeld).toEqual(held.after);
  expectInContext(lines[0], SPEC_FILE);
  return { w, held, line: lines[0], baseline };
}

// The line of the same case in two more fresh activations: once at the same
// instant and once at a later one. The line is written at the same place in
// each.
async function expectTimeOfTheEvent(script: (w: Loaded) => void, line: string): Promise<void> {
  endActivation();
  const again = (await heldNoVerdict(script, FIRST_INSTANT)).line;
  endActivation();
  const later = (await heldNoVerdict(script, LATER_INSTANT)).line;
  expectTimeField(line, again, later);
}

const CASE_A: RealCase = {
  folders: ws => [ws.project],
  prepare: ws => fs.writeFileSync(ws.freshFile, specYaml(FRESH)),
  file: ws => ws.freshFile,
  cwd: ws => ws.project,
};

// The second folder is the project in the repository. It is where the
// warning appears in this activation.
const CASE_B: RealCase = {
  folders: ws => [ws.plain, ws.project],
  prepare: () => undefined,
  file: ws => ws.plainSpecFile,
  cwd: ws => ws.plain,
};

// The save itself writes lines about the text that does not parse. The
// matched save writes the same ones.
const CASE_C: RealCase = {
  folders: ws => [ws.project],
  prepare: ws => fs.writeFileSync(ws.specFile, INVALID_YAML),
  file: ws => ws.specFile,
  cwd: ws => ws.project,
};

// @ac AC-113
describe('[spec-vscode/AC-113] a comparison that gives no verdict shows no warning and writes one Output line', () => {
  describeWithCli('with the real CLI', () => {
    it('fixture: for a file with no version at HEAD, a folder outside Git and invalid YAML the real CLI exits 1', () => {
      const ws = buildRealWorkspace(realProcess, CLI);
      currentWorkspace = ws;
      const exitCodeIn = (cwd: string, file: string): number | null =>
        runCli(cwd, 'diff', '--exit-code', `${file}@HEAD`, file).status;

      // The folder of case_b is in no Git work tree, whatever holds the
      // temporary directory.
      expect(ws.git(ws.plain, 'rev-parse', '--is-inside-work-tree')).not.toBe(0);
      expect(ws.git(ws.project, 'rev-parse', '--is-inside-work-tree')).toBe(0);

      fs.writeFileSync(ws.freshFile, specYaml(FRESH));
      const fresh = exitCodeIn(ws.project, ws.freshFile);
      const outsideGit = exitCodeIn(ws.plain, ws.plainSpecFile);
      fs.writeFileSync(ws.specFile, INVALID_YAML);
      const invalidYaml = exitCodeIn(ws.project, ws.specFile);

      expect({ fresh, outsideGit, invalidYaml }).toEqual({ fresh: 1, outsideGit: 1, invalidYaml: 1 });
    });

    it('fixture: the parse and coverage documents the stand-in is scripted with are the ones the real CLI writes', () => {
      const ws = buildRealWorkspace(realProcess, CLI);
      currentWorkspace = ws;
      const json = (...args: string[]): unknown =>
        JSON.parse(realProcess.spawnSync(CLI, args, { cwd: ws.project, encoding: 'utf8' }).stdout);
      const coverage = (): unknown => json('coverage', '--json', '--strictness', 'annotation');
      const parse = (): unknown => json('parse', '--json', ws.specFile);

      for (const spec of [PAYMENTS_COMMITTED, PAYMENTS_AC02_REMOVED]) {
        fs.writeFileSync(ws.specFile, specYaml(spec));
        expect(coverage()).toEqual(projectReport(spec));
        expect(parse()).toEqual(parseDocument(ws.specFile, spec));
      }
      fs.writeFileSync(ws.specFile, INVALID_YAML);
      expect(coverage()).toEqual(invalidYamlReport());
      expect(parse()).toEqual(invalidYamlParseDocument(ws.specFile));
    });

    it('case_a: a new spec file with no version at HEAD is saved, and the one line gives exit code 1', async () => {
      await expectRealNoVerdict(CASE_A);
    });

    it('case_b: the spec file of a folder that is not a Git repository is saved, and the one line gives exit code 1', async () => {
      await expectRealNoVerdict(CASE_B);
    });

    it('case_c: the spec file is saved with text that is not valid YAML, and the one line of the comparison gives exit code 1', async () => {
      await expectRealNoVerdict(CASE_C);
    });
  });

  describe('with a stand-in for the CLI, the diff call held', () => {
    it('case_d: the diff process cannot be started, and the client result and the line carry the failure', async () => {
      const script = (w: Loaded): void => w.cli.diffFailsToSpawn(SPEC_FILE);
      const { w, held, line, baseline } = await heldNoVerdict(script, FIRST_INSTANT);

      // The client hands back no verdict, no exit code and the failure.
      await expectHandedBack(w, held, { kind: 'no-verdict', exitCode: null, reason: expect.stringMatching(CANNOT_START) });
      expect(line).toMatch(CANNOT_START);

      await standInControls(w, baseline);
      await expectTimeOfTheEvent(script, line);
    });

    it('case_e: the diff call exits 2, and the client result and the line give exit code 2', async () => {
      const script = (w: Loaded): void => w.cli.diffExits(SPEC_FILE, 2);
      const { w, held, line, baseline } = await heldNoVerdict(script, FIRST_INSTANT);

      await expectHandedBack(w, held, { kind: 'no-verdict', exitCode: 2, reason: expect.any(String) });

      // Exit code 11 is in the band of the breaking code and is not a
      // breaking diff. It shows nothing and writes one line, and the two
      // lines give their exit codes. The words of the two may differ.
      w.cli.diffExits(SPEC_FILE, 11);
      const other = await saveToEnd(w, SPEC_FILE, { lines: 1 });
      expect(shown(w, other.since)).toEqual([]);
      await expectHandedBack(w, other, { kind: 'no-verdict', exitCode: 11 });
      const otherWrote = outputSince(w, other.since);
      expect(otherWrote).toHaveLength(1);
      expectExitCodes(line, 2, otherWrote[0], 11);

      await standInControls(w, baseline);
      await expectTimeOfTheEvent(script, line);
    });

    it('case_f: a signal ends the diff process while the folder stays active, and the client result and the line carry the failure', async () => {
      const script = (w: Loaded): void => w.cli.diffEndsBySignal(SPEC_FILE);
      const { w, held, line, baseline } = await heldNoVerdict(script, FIRST_INSTANT);

      // Nothing was canceled: the client resolved, with no verdict, no exit
      // code and the failure.
      await expectHandedBack(w, held, { kind: 'no-verdict', exitCode: null, reason: expect.stringMatching(ENDED_BY_SIGNAL) });
      expect(line).toMatch(ENDED_BY_SIGNAL);

      await standInControls(w, baseline);
      await expectTimeOfTheEvent(script, line);
    });

    it('diagnostics and an error state that the save itself produced stay as they are', async () => {
      // Not a listed case. In cases d to f the folder has no diagnostic, so
      // a comparison that cleared the diagnostics would not show there. Here
      // the saved text is not valid YAML, as in case_c: the save itself
      // publishes diagnostics, puts the status bar in its error state and
      // writes lines of its own.
      const w = await activateStandIn([ROOT]);
      w.files.write(SPEC_FILE, INVALID_YAML);
      w.cli.parseReturns(SPEC_FILE, invalidYamlParseDocument(SPEC_FILE));
      w.cli.coverageReturns(ROOT, invalidYamlReport());

      // The matched save: its diff call exits 0, so the comparison leaves
      // everything as the rest of the save made it.
      w.cli.diffExits(SPEC_FILE, 0);
      const clean = await saveToEnd(w, SPEC_FILE);
      const baseline = observe(w);
      const cleanWrote = outputSince(w, clean.since);
      expect(statusTexts(baseline)).toEqual([ERROR_STATUS]);
      expect(diagnosticCount(baseline)).toBeGreaterThan(0);

      // The same save with a diff call that exits 1, then with one that
      // exits 3. Each writes what the matched save wrote and one line more.
      w.cli.diffExits(SPEC_FILE, 1);
      const failed = await saveToEnd(w, SPEC_FILE, { lines: cleanWrote.length + 1 });
      const after = observe(w);
      const failedWrote = outputSince(w, failed.since);
      const lines = beyond(failedWrote, cleanWrote);
      w.cli.diffExits(SPEC_FILE, 3);
      const control = await saveToEnd(w, SPEC_FILE, { lines: cleanWrote.length + 1 });
      const controlLines = beyond(outputSince(w, control.since), cleanWrote);

      expect(shown(w, clean.since)).toEqual([]);
      expect(after).toEqual(baseline);
      expect(observe(w)).toEqual(baseline);
      expect(lines).toHaveLength(1);
      expect(controlLines).toHaveLength(1);
      expect(beyond(cleanWrote, failedWrote)).toEqual([]);
      expect(beyond(cleanWrote, outputSince(w, control.since))).toEqual([]);
      expectInContext(lines[0], SPEC_FILE);
      expectExitCodes(lines[0], 1, controlLines[0], 3);
    });
  });
});

// A save of the spec file whose diff call is held, and then a second save of
// the same file, with other text, made while that call is held.
//
// The held process has read its input, so it cannot stand for the second
// save. Nothing may start beside it (C-04). After the release the test
// waits for a comparison of the file that started after the second save
// did. Which save the product ran it for is not read: a build may retry.
async function saveDuringAHeldComparison(
  w: Loaded,
  first: { spec: SpecFixture; exitCode: number },
  second: { spec: SpecFixture; exitCode: number },
): Promise<{ earlier: Save; later: Save }> {
  rewrite(w, ROOT, first.spec);
  w.cli.diffExits(SPEC_FILE, first.exitCode);
  const held = w.cli.holdNextDiff(SPEC_FILE);
  const earlier = startSave(w, SPEC_FILE);
  await until(() => held.hasArrived(), 'the diff call of the first save starting');
  expect(diffProcesses(w, earlier).map(isComparison)).toEqual([true]);

  // The product gets room to start a process, and must start none: a held
  // process counts as live.
  const heldAt = w.extras.processes.length;
  rewrite(w, ROOT, second.spec);
  w.cli.diffExits(SPEC_FILE, second.exitCode);
  const later = startSave(w, SPEC_FILE);
  await w.settle();
  expect(w.extras.processes.slice(heldAt).map(p => p.args.join(' '))).toEqual([]);

  held.release();
  await until(
    () =>
      w.extras.processes
        .slice(heldAt)
        .some(p => p.args[0] === 'diff' && isComparison(p) && comparedFile(p) === SPEC_FILE && p.ended),
    'a comparison that started after the second save ending',
  );
  return { earlier, later };
}

// @ac AC-114
describe('[spec-vscode/AC-114] a comparison that is canceled is quiet', () => {
  it('the folder is removed while the diff call is held, and no warning and no Output line follow', async () => {
    // The editor restarts extensions when the first folder leaves, so the
    // folder that is removed is not the first. All three hold the project of
    // AC-112. The first one stays and serves as the control. The second is
    // removed with no save in progress, to learn what a removal by itself
    // writes and shows.
    const KEPT = '/A';
    const IDLE = '/B';
    const REMOVED = '/C';
    const removedFile = `${REMOVED}/${SPEC_REL}`;
    const keptFile = `${KEPT}/${SPEC_REL}`;
    const w = await activateStandIn([KEPT, IDLE, REMOVED]);

    const idle = mark(w);
    await settled(w.host.changeWorkspaceFolders({ remove: [IDLE] }), 'the folder change handlers settling').catch(
      reason => {
        throw unexpectedRejection('a folder change handler', reason);
      },
    );
    await w.settle();
    const aRemovalWrote = outputSince(w, idle).length;
    const aRemovalShowed = shown(w, idle).map(s => s.call);

    // The spec file of the third folder is saved with AC-02 removed. Its
    // diff call would exit 10. It is held.
    rewrite(w, REMOVED, PAYMENTS_AC02_REMOVED);
    w.cli.diffExits(removedFile, 10);
    const held = w.cli.holdNextDiff(removedFile);
    const save = startSave(w, removedFile);
    await until(() => held.hasArrived(), 'the diff call of the save starting');
    const [comparison] = diffProcesses(w, save);
    expect({ hasExitCodeFlag: isComparison(comparison) }).toEqual({ hasExitCodeFlag: true });

    // The comparison calls pending now are the ones the removal cancels. Only
    // their own rejection, or an error whose cause chain leads to it, counts
    // as the cancellation handed on. A call made after this point does not.
    const canceled = handingCalls(w, save).filter(call => call.state === 'pending');
    expect({ pendingComparisonCalls: canceled.length }).not.toEqual({ pendingComparisonCalls: 0 });

    // The folder leaves. The client cancels the held call, by kill() or
    // through the signal it gave execFile. The call is still held then: the
    // folder change handlers are not waited for first.
    const removal = w.host.changeWorkspaceFolders({ remove: [REMOVED] });
    removal.catch(() => undefined);
    await until(() => held.wasKilled(), 'the client canceling the held diff call');
    held.release();
    await settled(removal, 'the folder change handlers settling').catch(reason => {
      if (!isCancellationOf(canceled, reason)) throw unexpectedRejection('a folder change handler', reason);
    });
    await restOfSave(w, save, canceled);

    // The canceled call was rejected, and no comparison call of the save
    // produced any of the three outcomes.
    await until(
      () => canceled.some(call => call.state === 'rejected'),
      'the client call of the canceled comparison being rejected',
    );
    expect(handingCalls(w, save).filter(call => call.state === 'resolved' && isVerdict(call.value))).toEqual([]);

    // A save in the folder that stayed, whose diff call exits 7, must write
    // one line. Whatever the canceled save was going to show or write is on
    // record once that line is. Beyond what a removal by itself writes and
    // shows, both saves together wrote exactly that one line and showed
    // nothing.
    w.cli.diffExits(keptFile, 7);
    await saveToEnd(w, keptFile, { lines: 1 });
    expect({ linesBeyondARemoval: outputSince(w, save.since).length - aRemovalWrote }).toEqual({
      linesBeyondARemoval: 1,
    });
    expect(shown(w, save.since).map(s => s.call)).toEqual(aRemovalShowed);
    expect(shown(w, save.since)).not.toContainEqual(BREAKING_WARNING);

    // The same world does show the warning: the save that was canceled, made
    // in the folder that stayed.
    rewrite(w, KEPT, PAYMENTS_AC02_REMOVED);
    w.cli.diffExits(keptFile, 10);
    const breaking = await saveToEnd(w, keptFile, { warnings: 1 });
    expect(shown(w, breaking.since)).toEqual([BREAKING_WARNING]);
  });

  it('the instruments: a handed-on error is matched to the canceled call by identity or cause, and a cause cycle ends', () => {
    // No product is read. The canceled call is rejected with one error. A
    // later call of the same method, not on the list, is rejected with
    // another.
    const call = (state: Additions.ClientCall['state'], error: unknown): Additions.ClientCall => ({
      method: 'compare',
      state,
      value: undefined,
      error,
    });
    const aborted = new Error('aborted');
    const canceled = [call('rejected', aborted)];
    const later = call('rejected', new TypeError('missing comparison ref'));
    const causedBy = (cause: unknown): Error => Object.assign(new Error('wrapped'), { cause });
    const selfCaused = Object.assign(new Error('self'), { cause: undefined as unknown });
    selfCaused.cause = selfCaused;
    const first = Object.assign(new Error('first'), { cause: undefined as unknown });
    const second = causedBy(first);
    first.cause = second;

    expect({
      theError: isCancellationOf(canceled, aborted),
      wrapped: isCancellationOf(canceled, causedBy(aborted)),
      wrappedTwice: isCancellationOf(canceled, causedBy(causedBy(aborted))),
      theErrorOfALaterCallOffTheList: isCancellationOf(canceled, later.error),
      aCallStillPending: isCancellationOf([call('pending', undefined)], aborted),
      notAnObject: isCancellationOf([call('rejected', 'aborted')], 'aborted'),
      selfCaused: isCancellationOf(canceled, selfCaused),
      aCycleOfTwo: isCancellationOf(canceled, first),
    }).toEqual({
      theError: true,
      wrapped: true,
      wrappedTwice: true,
      theErrorOfALaterCallOffTheList: false,
      aCallStillPending: false,
      notAnObject: false,
      selfCaused: false,
      aCycleOfTwo: false,
    });

    // A self-caused error, and an AggregateError that holds itself, reach
    // the harness diagnostic, which does not carry the loop on.
    const holdsItself = Object.assign(new Error('aggregate'), { errors: [] as unknown[] });
    holdsItself.errors.push(holdsItself);
    const diagnostics = [selfCaused, holdsItself].map(reason => unexpectedRejection('a save handler', reason));
    expect(diagnostics.map(d => ({ message: d.message, causeLoops: causeLoops(d) }))).toEqual([
      { message: expect.stringMatching(/^harness diagnostic: a save handler rejected .*Its cause chain loops/), causeLoops: false },
      { message: expect.stringMatching(/^harness diagnostic: a save handler rejected .*Its cause chain loops/), causeLoops: false },
    ]);

    // An error reached twice, with no loop, is kept as the cause.
    const shared = new Error('shared');
    const twice = Object.assign(new Error('twice'), { cause: shared, errors: [shared, shared] });
    expect({ causeLoops: causeLoops(twice), keptAsCause: (unexpectedRejection('a save handler', twice) as Error & { cause?: unknown }).cause === twice }).toEqual({
      causeLoops: false,
      keptAsCause: true,
    });
  });

  it('a save made while a comparison is held gets a comparison of its own: its breaking verdict is shown', async () => {
    // Not a listed case. C-40 runs the comparison for each saved spec file,
    // through the folder's queue (C-04). The first save is of the committed
    // text and its diff call exits 2. The second is of the text with AC-02
    // removed, and its diff call exits 10.
    const w = await activateStandIn([ROOT]);
    const { earlier, later } = await saveDuringAHeldComparison(
      w,
      { spec: PAYMENTS_COMMITTED, exitCode: 2 },
      { spec: PAYMENTS_AC02_REMOVED, exitCode: 10 },
    );

    await until(
      () => shown(w, earlier.since).some(s => s.call === 'showWarningMessage'),
      'showWarningMessage after the breaking comparison of the second save',
    );
    await restOfSave(w, earlier);
    await restOfSave(w, later);

    // The second save was compared on its own, and its verdict is the one
    // of the changed file.
    await expectHandedBack(w, later, { kind: 'breaking' });
    const warnings = shown(w, earlier.since);
    expect(warnings).toContainEqual(BREAKING_WARNING);
    expect(warnings.filter(s => s.message !== BREAKING_WARNING.message)).toEqual([]);
  });

  it('two saves with no verdict, the second made while the first comparison is held, write one line each', async () => {
    // Not a listed case. The diff call of the first save exits 2. The second
    // save is of a reworded text, and its diff call exits 3.
    const w = await activateStandIn([ROOT]);
    const { earlier, later } = await saveDuringAHeldComparison(
      w,
      { spec: PAYMENTS_COMMITTED, exitCode: 2 },
      { spec: PAYMENTS_AC02_REWORDED, exitCode: 3 },
    );

    await until(() => outputSince(w, earlier.since).length >= 2, 'one Output line for each of the two saves');
    await restOfSave(w, earlier);
    await restOfSave(w, later);
    const wrote = outputSince(w, earlier.since);
    expect(wrote).toHaveLength(2);
    expect(shown(w, earlier.since)).toEqual([]);

    // One of the two lines is the line of the later comparison: it gives
    // exit code 3. A control save whose diff call exits 5 shows which number
    // that is.
    w.cli.diffExits(SPEC_FILE, 5);
    const control = await saveToEnd(w, SPEC_FILE, { lines: 1 });
    const controlWrote = outputSince(w, control.since);
    expect(controlWrote).toHaveLength(1);
    expect({
      wrote,
      linesThatGiveExitCode3: wrote.filter(line => givesExitCodes(line, 3, controlWrote[0], 5)).length,
    }).not.toEqual({ wrote, linesThatGiveExitCode3: 0 });
  });
});

// ---------------------------------------------------------------------------
// AC-115: the static check
// ---------------------------------------------------------------------------

const EXTENSION_ROOT = path.resolve(__dirname, '..', '..');
const SRC = path.join(EXTENSION_ROOT, 'src');

const KINDS = ['breaking', 'no-verdict', 'not-breaking'];

// Source text that is type-checked and never written to disk. Each text
// reads the resolved result type of `<Client>.<method>` from `module`.
const resultType = (module: string, client: string, method: string): string =>
  [
    `import type { ${client} } from '${module}';`,
    `type Result = Awaited<ReturnType<${client}['${method}']>>;`,
    'declare const result: Result;',
  ].join('\n');

const probeText = (module: string, client: string, method: string): string =>
  [resultType(module, client, method), 'export const read = result.changeClass;', ''].join('\n');

const controlText = (module: string, client: string, method: string): string =>
  [
    resultType(module, client, method),
    'export function read(): string {',
    "  if (result.kind === 'no-verdict') {",
    '    const exitCode: number | null = result.exitCode;',
    '    const reason: string = result.reason;',
    '    return `${String(exitCode)} ${reason}`;',
    '  }',
    '  return result.kind;',
    '}',
    '',
  ].join('\n');

const kindsText = (module: string, client: string, method: string): string =>
  [resultType(module, client, method), "export type Kinds = Result['kind'];", ''].join('\n');

// Stand-in clients for checking the instruments themselves. `RenamedClient`
// gives the verdict of C-40 from a method with another name, declares it
// with interfaces, and keeps a separate method that gives readable text.
// `UntypedClient` is what the probe has to catch.
const CLIENTS_TEXT = `
declare function start(args: string[]): Promise<number | null>;
declare function text(args: string[]): Promise<string>;
export interface Breaking { kind: 'breaking' }
export interface NotBreaking { kind: 'not-breaking' }
export interface NoVerdict { kind: 'no-verdict'; exitCode: number | null; reason: string }
export type Verdict = Breaking | NotBreaking | NoVerdict;
function verdictOf(code: number | null): Verdict {
  if (code === 10) return { kind: 'breaking' };
  if (code === 0) return { kind: 'not-breaking' };
  return { kind: 'no-verdict', exitCode: code, reason: '' };
}
export class RenamedClient {
  async compareWithHead(file: string): Promise<Verdict> {
    return verdictOf(await start(['diff', '--exit-code', file + '@HEAD', file]));
  }
  diff(file: string): Promise<string> {
    return text(['diff', file + '@HEAD', file]);
  }
  parse(file: string): Promise<string> {
    return text(['parse', '--json', file]);
  }
}
export class UntypedClient {
  async compareWithHead(file: string): Promise<any> {
    return verdictOf(await start(['diff', '--exit-code', file + '@HEAD', file]));
  }
}
`;

// Save handlers that use RenamedClient. `warn()` stands for the warning.
// The handlers come in these groups. The test reads them in its own order.
//
//   - Four keep the type of the result.
//   - Eleven erase it on the way to the decision.
//   - Six more do so through an alias, a guard, a derived value, a helper
//     that warns, and a cast inside a helper whose result feeds the
//     decision, written as a function and as an arrow.
//   - Four more erase a value read from the result, or erase the result
//     where only control flow carries it to the decision.
//   - Three cast the whole result only to write it down, beside a typed
//     decision: to `unknown` after it and before it, and to `object` after
//     it.
//   - Nine read a field off the untyped result only to write it down: off
//     the cast, off a variable annotated `any`, through a shape asserted on
//     a variable, on a helper's return and on a parameter declared
//     `unknown`, through the result type itself asserted back, and after an
//     `in` check, on a field the result has, on one it lacks, and through a
//     const alias. Two more erase a result already narrowed on `kind`, and
//     read through an `in` check or an asserted shape. One more asserts the
//     whole result back and narrows it with `in`. Three more read through a
//     `let` alias that a destructuring assigns again, through a guard to an
//     index signature, and through a guard to a branded member. Five more
//     read a name whose type an assignment narrowed with no proof: a slot
//     given an asserted shape, a name given `value as Error`, a name given a
//     guarded and an asserted value on two paths, a name checked only for
//     truth, and a name given an asserted value after its guard. Ten more
//     prove nothing at run time: a negated guard, `typeof` for 'object', a
//     guard in `||`, a predicate about another argument, a `do` condition,
//     an assignment later in a loop, a `var` declared twice, a write through
//     a cast, a shorthand destructuring, and an asserted branch of `?:`.
//   - Eight hand the whole result to a helper that takes `unknown` and reads
//     a field only after `instanceof Error`: by a member access, by a
//     destructuring, through a const alias, with an `in` check beside it,
//     with both, a field that only the `in` check supplies, through a `let`
//     alias, and through an alias annotated `Error`. Two more read a name
//     given a value by assignment: inside that branch, and on two paths with
//     a new `Error` on the other. Six more prove at run time: an assignment
//     inside the guard, a `for` step, an assignment followed by `return`, a
//     pattern default that reads the alias, a closure under the guard, and a
//     call that asserts `Error`. Six more, from a review: the normalize
//     idiom, `switch (true)`, `switch (typeof value)`, an exit by `if` and
//     `else`, a member of a proven instance, and one proven name on both
//     branches of `?:`. None of these casts the verdict.
//   - Nine more, from a third review, read or cast values that cannot hold
//     the result: casts of destructured fields, of a callback's destructured
//     parameter, of a `for...in` key and of a tuple sibling; reads off `any`
//     from a shared generic helper and from an `any` property beside the
//     verdict, twice; and a cast in a generic utility.
//   - Ten assert a type onto the verdict and then prove it, so R1 takes
//     the brand off: `instanceof Error` on a `let`, on a `const`, on a
//     `const` annotated `Error`, on a second name given the first, on a
//     name with no written type, after `??=` and `||=`, and inside a
//     closure that assigns the name; a type predicate; and an `asserts`
//     function. Two more read after a call of a closure that assigns the
//     name, a limit: the compiler keeps the narrowing across the call.
//     Three more cast the verdict to a type it is already assignable to.
//     One more asserts `Error` onto a variable typed `any` and checks it.
//     Four more cast a container that holds `any`, `[verdict as any]` or
//     `{ v: verdict as any }`, to a shape of `Error`, with and without a
//     check of the element. The probe does not look into the container,
//     so none is reported; the unchecked two are a limit.
//   - Five use an asserted value with no proof: a check for truth only, a
//     parameter typed `Error`, a return typed `Error`, a bare `in` check,
//     and a read off an assertion to a function type. Two more assert a
//     shape onto a value typed `any`: `as any as Other`, and a variable
//     typed `any`.
//   - One hands the result to a helper that takes `unknown` and whose return
//     feeds the decision.
//   - One reads the text method and leaves the typed one unused.
const HANDLERS_TEXT = `
import type { NoVerdict, RenamedClient, Verdict } from './__staticCheck_Clients';
interface Doc { uri: { fsPath: string } }
declare const client: RenamedClient;
declare function warn(): void;
declare const workspace: { onDidSaveTextDocument(listener: (doc: Doc) => unknown): void };

export async function typed(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
}
function decides(verdict: Verdict): boolean {
  return verdict.kind === 'breaking';
}
export async function typedHelper(doc: Doc): Promise<void> {
  if (decides(await client.compareWithHead(doc.uri.fsPath))) warn();
}
export async function alias(doc: Doc): Promise<void> {
  const compare = client.compareWithHead.bind(client);
  const verdict = await compare(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
}
export async function unrelatedCast(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  const language = (doc as any).languageId as unknown;
  if (verdict.kind === 'breaking' && language !== 'json') warn();
}

export async function castOnTheCall(doc: Doc): Promise<void> {
  const verdict = (await client.compareWithHead(doc.uri.fsPath)) as any;
  if (verdict.changeClass) warn();
}
export async function castOnTheValue(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if ((verdict as unknown as { changeClass?: string }).changeClass) warn();
}
export async function annotated(doc: Doc): Promise<void> {
  const verdict: any = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.changeClass) warn();
}
export async function assigned(doc: Doc): Promise<void> {
  let verdict: unknown;
  verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict) warn();
}
function decidesUntyped(verdict: any): boolean {
  return verdict.changeClass === 'breaking';
}
export async function untypedHelper(doc: Doc): Promise<void> {
  if (decidesUntyped(await client.compareWithHead(doc.uri.fsPath))) warn();
}
async function fetchUntyped(file: string): Promise<any> {
  return client.compareWithHead(file);
}
export async function untypedReturn(doc: Doc): Promise<void> {
  const verdict = await fetchUntyped(doc.uri.fsPath);
  if (verdict.changeClass) warn();
}
export async function untypedArrowReturn(doc: Doc): Promise<void> {
  const fetch = async (): Promise<unknown> => client.compareWithHead(doc.uri.fsPath);
  if (await fetch()) warn();
}
export function untypedCallback(doc: Doc): Promise<void> {
  return client.compareWithHead(doc.uri.fsPath).then((verdict: any) => {
    if (verdict.changeClass) warn();
  });
}
export async function angleCast(doc: Doc): Promise<void> {
  const verdict = <any>await client.compareWithHead(doc.uri.fsPath);
  if (verdict.changeClass) warn();
}
class UntypedDecision {
  constructor(readonly verdict: any) {}
}
export async function untypedConstructor(doc: Doc): Promise<void> {
  if (new UntypedDecision(await client.compareWithHead(doc.uri.fsPath)).verdict.changeClass) warn();
}
export async function assignedToParameter(doc: Doc, slot: unknown): Promise<void> {
  slot = await client.compareWithHead(doc.uri.fsPath);
  if (slot) warn();
}

type Loose = any;
export async function aliasCast(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if ((verdict as Loose).changeClass) warn();
}
export async function guardedByReturn(doc: Doc): Promise<void> {
  const verdict: Loose = await client.compareWithHead(doc.uri.fsPath);
  if (!verdict.changeClass) return;
  warn();
}
export async function derivedDecision(doc: Doc): Promise<void> {
  const breaking = decidesUntyped(await client.compareWithHead(doc.uri.fsPath));
  if (breaking) warn();
}
function warnsIfBreaking(verdict: any): void {
  if (verdict.changeClass) warn();
}
export async function helperWarns(doc: Doc): Promise<void> {
  warnsIfBreaking(await client.compareWithHead(doc.uri.fsPath));
}
function loosen(verdict: Verdict) {
  return verdict as unknown as { changeClass?: string };
}
export async function castInHelper(doc: Doc): Promise<void> {
  if (loosen(await client.compareWithHead(doc.uri.fsPath)).changeClass) warn();
}
const loosenArrow = (verdict: Verdict) => verdict as unknown;
export async function castInArrowHelper(doc: Doc): Promise<void> {
  if (loosenArrow(await client.compareWithHead(doc.uri.fsPath))) warn();
}

export async function kindCast(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if ((verdict.kind as any) === 'breaking') warn();
}
export async function kindDestructured(doc: Doc): Promise<void> {
  const { kind } = await client.compareWithHead(doc.uri.fsPath);
  if ((kind as unknown) === 'breaking') warn();
}
function looksBreaking(verdict: Verdict): boolean {
  if (String(verdict as unknown).includes('breaking')) return true;
  return false;
}
export async function helperReturnsLiteral(doc: Doc): Promise<void> {
  if (looksBreaking(await client.compareWithHead(doc.uri.fsPath))) warn();
}
export async function flagSet(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  let breaking = false;
  if (String(verdict as unknown).includes('breaking')) breaking = true;
  if (breaking) warn();
}

declare function record(text: string): void;
export async function serializedAfter(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(JSON.stringify(verdict as unknown));
}
export async function serializedBefore(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  const kept = verdict as unknown;
  record(String(kept));
  if (verdict.kind === 'breaking') warn();
}
export async function untypedRead(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  else if (verdict.kind === 'no-verdict') record(String((verdict as any).reason));
}
function describeValue(value: unknown): string {
  return value instanceof Error ? value.message : JSON.stringify(value);
}
export async function narrowedBeforeTheRead(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(describeValue(verdict));
}
function readsUnknown(value: unknown): void {
  record(String((value as { reason?: string }).reason));
}
export async function unknownParameterRead(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  readsUnknown(verdict);
}
function decidesFromUnknown(value: unknown): boolean {
  return (value as { kind?: string }).kind === 'breaking';
}
export async function unknownParameterDecides(doc: Doc): Promise<void> {
  if (decidesFromUnknown(await client.compareWithHead(doc.uri.fsPath))) warn();
}
function describeDestructured(value: unknown): string {
  if (value instanceof Error) {
    const { message } = value;
    return message;
  }
  return JSON.stringify(value);
}
export async function narrowedDestructuring(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(describeDestructured(verdict));
}
export async function castAgainThroughVariable(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  const v = verdict as unknown as { reason: string };
  record(v.reason);
}
export async function helperResultRead(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(String(loosen(verdict).changeClass));
}
export async function inCheckRead(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  const raw: unknown = verdict;
  if (typeof raw === 'object' && raw !== null && 'reason' in raw) record(String(raw.reason));
}
export async function assertedAsResultType(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  const asserted = verdict as unknown as NoVerdict;
  record(asserted.reason);
}
export async function inCheckOnAMissingField(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  const raw: unknown = verdict;
  if (typeof raw === 'object' && raw !== null && 'changeClass' in raw) record(String(raw.changeClass));
}
function describeThroughAlias(value: unknown): string {
  if (value instanceof Error) {
    const error = value;
    return error.message;
  }
  return JSON.stringify(value);
}
export async function narrowedAlias(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(describeThroughAlias(verdict));
}
function describeGuarded(value: unknown): string {
  if (value instanceof Error && 'code' in value) return value.message;
  return JSON.stringify(value);
}
export async function guardedField(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(describeGuarded(verdict));
}
function describeGuardedAlias(value: unknown): string {
  if (value instanceof Error && 'code' in value) {
    const error = value;
    return error.message;
  }
  return JSON.stringify(value);
}
export async function aliasAndInCheck(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(describeGuardedAlias(verdict));
}
function describeErrno(value: unknown): string {
  if (value instanceof Error && 'code' in value) return value.message + ' ' + String(value.code);
  return JSON.stringify(value);
}
export async function guardedCode(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(describeErrno(verdict));
}
function describeThroughLet(value: unknown): string {
  if (value instanceof Error) {
    let error = value;
    return error.message;
  }
  return JSON.stringify(value);
}
export async function letAlias(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(describeThroughLet(verdict));
}
function describeThroughAnnotation(value: unknown): string {
  if (value instanceof Error) {
    const error: Error = value;
    return error.message;
  }
  return JSON.stringify(value);
}
export async function annotatedAlias(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(describeThroughAnnotation(verdict));
}
function describeReassigned(value: unknown, again: unknown): string {
  if (value instanceof Error) {
    let error = value;
    [error] = [again as Error];
    return error.message;
  }
  return '';
}
export async function letAliasReassigned(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(describeReassigned(verdict, verdict));
}
function isIndexed(v: unknown): v is { [key: string]: unknown } {
  return typeof v === 'object' && v !== null;
}
function describeIndexed(value: unknown): string {
  return isIndexed(value) ? String(value.reason) : '';
}
export async function indexSignatureGuard(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(describeIndexed(verdict));
}
function isCheckedNoVerdict(v: unknown): v is NoVerdict & { readonly checked: true } {
  return typeof v === 'object' && v !== null;
}
function describeBranded(value: unknown): string {
  return isCheckedNoVerdict(value) ? value.reason : '';
}
export async function brandedMemberGuard(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(describeBranded(verdict));
}
type Other = { changeClass: string };
export async function assertedSlot(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  let detail: Other | undefined;
  detail = verdict as unknown as Other;
  record(String(detail.changeClass));
}
function describeAssigned(value: unknown): string {
  let error: Error | undefined;
  error = value as Error;
  return error.message;
}
export async function assignmentOnly(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(describeAssigned(verdict));
}
function describeAssignedGuarded(value: unknown): string {
  let error: Error | undefined;
  if (value instanceof Error) {
    error = value;
    return error.message;
  }
  return JSON.stringify(value);
}
export async function assignmentGuarded(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(describeAssignedGuarded(verdict));
}
function describeTwoPaths(value: unknown): string {
  let error: Error;
  if (value instanceof Error) error = value;
  else error = value as Error;
  return error.message;
}
export async function assignmentOnTwoPaths(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(describeTwoPaths(verdict));
}
function describeGuardedElsePlain(value: unknown): string {
  let error: Error;
  if (value instanceof Error) error = value;
  else error = new Error(JSON.stringify(value));
  return error.message;
}
export async function guardedElsePlain(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(describeGuardedElsePlain(verdict));
}
function describeCheckedAfterAssertion(value: unknown): string {
  let error: Error | undefined;
  error = value as Error;
  if (error instanceof Error) return error.message;
  return '';
}
export async function guardAfterAssertedAssignment(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(describeCheckedAfterAssertion(verdict));
}
function describeTruthyAfterAssertion(value: unknown): string {
  let error: Error | undefined;
  error = value as Error | undefined;
  if (error) return error.message;
  return '';
}
export async function truthyAfterAssertedAssignment(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(describeTruthyAfterAssertion(verdict));
}
function describeReplacedAfterTheGuard(value: unknown, again: unknown): string {
  let current: Error | number = 0;
  current = value as Error;
  if (current instanceof Error) {
    current = again as Error;
    return current.message;
  }
  return '';
}
export async function guardThenAssertedAssignment(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(describeReplacedAfterTheGuard(verdict, verdict));
}
type Msg = { message: string };
declare function isFirstError(a: unknown, b: unknown): a is Error;
declare function assertError(v: unknown): asserts v is Error;
function read_negatedGuard(value: unknown, again: unknown, flag: boolean): string {
  let error: Error | Msg | undefined;
  error = value as Msg;
  if (error instanceof Error) return '';
  return error.message;
}
export async function negatedGuard(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_negatedGuard(verdict, verdict, doc.uri.fsPath === ''));
}
function read_typeofObjectGuard(value: unknown, again: unknown, flag: boolean): string {
  let error: Error | undefined;
  error = value as Error;
  if (typeof error === 'object') return error.message;
  return '';
}
export async function typeofObjectGuard(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_typeofObjectGuard(verdict, verdict, doc.uri.fsPath === ''));
}
function read_orGuard(value: unknown, again: unknown, flag: boolean): string {
  let error: Error | undefined;
  error = value as Error;
  if (error instanceof Error || flag) return error.message;
  return '';
}
export async function orGuard(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_orGuard(verdict, verdict, doc.uri.fsPath === ''));
}
function read_predicateOnAnother(value: unknown, again: unknown, flag: boolean): string {
  let error: Error | undefined;
  error = value as Error;
  if (isFirstError(again, error)) return error.message;
  return '';
}
export async function predicateOnAnother(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_predicateOnAnother(verdict, verdict, doc.uri.fsPath === ''));
}
function read_doWhileGuard(value: unknown, again: unknown, flag: boolean): string {
  let error: Error | undefined;
  error = value as Error;
  let text = '';
  do {
    text += error.message;
  } while (error instanceof Error && text.length < 10);
  return text;
}
export async function doWhileGuard(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_doWhileGuard(verdict, verdict, doc.uri.fsPath === ''));
}
function read_loopAssignmentAfterTheRead(value: unknown, again: unknown, flag: boolean): string {
  let error: Error | Msg = value as Msg;
  let text = '';
  if (error instanceof Error) {
    for (let i = 0; i < 2; i++) {
      text += error.message;
      error = again as Error;
    }
  }
  return text;
}
export async function loopAssignmentAfterTheRead(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_loopAssignmentAfterTheRead(verdict, verdict, doc.uri.fsPath === ''));
}
function read_varDeclaredTwice(value: unknown, again: unknown, flag: boolean): string {
  if (value instanceof Error) {
    var error = value;
    var error = again as Error;
    return error.message;
  }
  return '';
}
export async function varDeclaredTwice(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_varDeclaredTwice(verdict, verdict, doc.uri.fsPath === ''));
}
function read_castTargetAssignment(value: unknown, again: unknown, flag: boolean): string {
  let error: Error | undefined;
  if (value instanceof Error) {
    error = value;
    (error as unknown) = again;
    return error.message;
  }
  return '';
}
export async function castTargetAssignment(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_castTargetAssignment(verdict, verdict, doc.uri.fsPath === ''));
}
function read_shorthandAssignment(value: unknown, again: unknown, flag: boolean): string {
  let error: Error | undefined;
  if (value instanceof Error) {
    error = value;
    ({ error } = { error: again as Error });
    return error.message;
  }
  return '';
}
export async function shorthandAssignment(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_shorthandAssignment(verdict, verdict, doc.uri.fsPath === ''));
}
function read_ternarySource(value: unknown, again: unknown, flag: boolean): string {
  let error: Error | undefined;
  if (value instanceof Error) {
    error = flag ? (again as Error) : value;
    return error.message;
  }
  return '';
}
export async function ternarySource(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_ternarySource(verdict, verdict, doc.uri.fsPath === ''));
}
function read_assignmentInTheGuard(value: unknown, again: unknown, flag: boolean): string {
  let error: unknown;
  if ((error = value) instanceof Error) return error.message;
  return '';
}
export async function assignmentInTheGuard(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_assignmentInTheGuard(verdict, verdict, doc.uri.fsPath === ''));
}
function read_forLoopIncrementor(value: unknown, again: unknown, flag: boolean): string {
  let text = '';
  for (let error: unknown = value; error instanceof Error; error = again) text += error.message;
  return text;
}
export async function forLoopIncrementor(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_forLoopIncrementor(verdict, verdict, doc.uri.fsPath === ''));
}
function read_assignmentThatReturns(value: unknown, again: unknown, flag: boolean): string {
  if (value instanceof Error) {
    if (flag) {
      value = again;
      return '';
    }
    return value.message;
  }
  return '';
}
export async function assignmentThatReturns(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_assignmentThatReturns(verdict, verdict, doc.uri.fsPath === ''));
}
function read_checkAfterAConstAssertion(value: unknown, again: unknown, flag: boolean): string {
  const error = value as Error;
  if (error instanceof Error) return error.message;
  return '';
}
export async function checkAfterAConstAssertion(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_checkAfterAConstAssertion(verdict, verdict, doc.uri.fsPath === ''));
}
function read_patternDefaultReadsTheAlias(value: unknown, again: unknown, flag: boolean): string {
  if (value instanceof Error) {
    const error = value;
    let other: Error | undefined;
    [other = error] = [];
    return error.message + String(other);
  }
  return '';
}
export async function patternDefaultReadsTheAlias(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_patternDefaultReadsTheAlias(verdict, verdict, doc.uri.fsPath === ''));
}
function read_closureUnderTheGuard(value: unknown, again: unknown, flag: boolean): string {
  if (value instanceof Error) return [0].map(() => value.message).join('');
  return '';
}
export async function closureUnderTheGuard(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_closureUnderTheGuard(verdict, verdict, doc.uri.fsPath === ''));
}
function read_assertsGuard(value: unknown, again: unknown, flag: boolean): string {
  assertError(value);
  return value.message;
}
export async function assertsGuard(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_assertsGuard(verdict, verdict, doc.uri.fsPath === ''));
}
function identity<T>(x: T): T {
  return x;
}
class Wrapped extends Error {
  constructor(readonly inner: Error) {
    super('w');
  }
}
function read_returnThatCanBeSkipped(value: unknown, again: unknown, flag: boolean): string {
  let error: Error | Msg | undefined = value as Msg;
  let text = '';
  if (error instanceof Error) {
    for (const item of [flag, !flag]) {
      text += error.message;
      if (item) {
        error = again as Error;
        if (flag) continue;
        return text;
      }
    }
  }
  return text;
}
export async function returnThatCanBeSkipped(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_returnThatCanBeSkipped(verdict, verdict, doc.uri.fsPath === ''));
}
function read_throwThatIsCaught(value: unknown, again: unknown, flag: boolean): string {
  let error: Error | Msg | undefined = value as Msg;
  if (error instanceof Error) {
    try {
      error = again as Error;
      throw new TypeError('x');
    } catch {
      // resumes
    }
    return error.message;
  }
  return '';
}
export async function throwThatIsCaught(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_throwThatIsCaught(verdict, verdict, doc.uri.fsPath === ''));
}
function read_closureAssignsBeforeTheRead(value: unknown, again: unknown, flag: boolean): string {
  let error: Error | Msg | undefined = value as Msg;
  if (error instanceof Error) {
    const reset = (): void => {
      error = again as Msg;
    };
    reset();
    return error.message;
  }
  return '';
}
export async function closureAssignsBeforeTheRead(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_closureAssignsBeforeTheRead(verdict, verdict, doc.uri.fsPath === ''));
}
function read_varDeclaredAgainInTheGuard(value: unknown, again: unknown, flag: boolean): string {
  var error: Error | Msg = value as Msg;
  if (error instanceof Error) {
    var error: Error | Msg = again as Msg;
    return error.message;
  }
  return '';
}
export async function varDeclaredAgainInTheGuard(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_varDeclaredAgainInTheGuard(verdict, verdict, doc.uri.fsPath === ''));
}
function read_hoistedFunctionBeforeTheGuard(value: unknown, again: unknown, flag: boolean): string {
  const error = value as Error | Msg;
  const early = inner();
  if (!(error instanceof Error)) return early;
  function inner(): string {
    return error.message;
  }
  return early;
}
export async function hoistedFunctionBeforeTheGuard(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_hoistedFunctionBeforeTheGuard(verdict, verdict, doc.uri.fsPath === ''));
}
function read_passThroughHelper(value: unknown, again: unknown, flag: boolean): string {
  if (value instanceof Error) {
    let error = value;
    error = identity(again as Error);
    return error.message;
  }
  return '';
}
export async function passThroughHelper(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_passThroughHelper(verdict, verdict, doc.uri.fsPath === ''));
}
function read_destructuredFromALiteral(value: unknown, again: unknown, flag: boolean): string {
  const [error] = [value as Error];
  const { e } = { e: again as Error };
  return error.message + e.message;
}
export async function destructuredFromALiteral(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_destructuredFromALiteral(verdict, verdict, doc.uri.fsPath === ''));
}
function read_normalizeIdiom(value: unknown, again: unknown, flag: boolean): string {
  const error = value instanceof Error ? value : new Error(String(value));
  return error.message;
}
export async function normalizeIdiom(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_normalizeIdiom(verdict, verdict, doc.uri.fsPath === ''));
}
function read_switchOnTrue(value: unknown, again: unknown, flag: boolean): string {
  switch (true) {
    case value instanceof Error:
      return value.message;
    default:
      return '';
  }
}
export async function switchOnTrue(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_switchOnTrue(verdict, verdict, doc.uri.fsPath === ''));
}
function read_switchOnTypeof(value: unknown, again: unknown, flag: boolean): string {
  switch (typeof value) {
    case 'string':
      return value.toUpperCase();
    default:
      return '';
  }
}
export async function switchOnTypeof(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_switchOnTypeof(verdict, verdict, doc.uri.fsPath === ''));
}
function read_earlyExitByIfElse(value: unknown, again: unknown, flag: boolean): string {
  if (!(value instanceof Error)) {
    if (flag) return 'a';
    else return 'b';
  }
  return value.message;
}
export async function earlyExitByIfElse(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_earlyExitByIfElse(verdict, verdict, doc.uri.fsPath === ''));
}
function read_memberOfAProvenInstance(value: unknown, again: unknown, flag: boolean): string {
  if (value instanceof Wrapped) {
    let error: Error = value;
    error = value.inner;
    return error.message;
  }
  return '';
}
export async function memberOfAProvenInstance(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_memberOfAProvenInstance(verdict, verdict, doc.uri.fsPath === ''));
}
function read_sameProvenNameOnBothBranches(value: unknown, again: unknown, flag: boolean): string {
  if (value instanceof Error) {
    const error = flag ? value : value;
    return error.message;
  }
  return '';
}
export async function sameProvenNameOnBothBranches(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_sameProvenNameOnBothBranches(verdict, verdict, doc.uri.fsPath === ''));
}
function read_returnInATryThatCatches(value: unknown, again: unknown, flag: boolean): string {
  let error: Error | Msg | undefined = value as Msg;
  if (error instanceof Error) {
    try {
      error = again as Error;
      return String(JSON.parse(String(flag)));
    } catch {
      // resumes
    }
    return error.message;
  }
  return '';
}
export async function returnInATryThatCatches(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_returnInATryThatCatches(verdict, verdict, doc.uri.fsPath === ''));
}
function read_closureDefinedBeforeTheGuard(value: unknown, again: unknown, flag: boolean): string {
  let error: Error | Msg | undefined = value as Msg;
  const reset = (): void => {
    error = again as Msg;
  };
  if (error instanceof Error) {
    reset();
    return error.message;
  }
  return '';
}
export async function closureDefinedBeforeTheGuard(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_closureDefinedBeforeTheGuard(verdict, verdict, doc.uri.fsPath === ''));
}
export async function serializedObjectAfter(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(JSON.stringify(verdict as object));
}
declare function isError(v: unknown): v is Error;
function read_checkAfterAnAnnotatedConstAssertion(value: unknown, again: unknown, flag: boolean): string {
  const error: Error = value as Error;
  if (error instanceof Error) return error.message;
  return '';
}
export async function checkAfterAnAnnotatedConstAssertion(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_checkAfterAnAnnotatedConstAssertion(verdict, verdict, doc.uri.fsPath === ''));
}
function read_checkAfterAnAliasOfTheAssertion(value: unknown, again: unknown, flag: boolean): string {
  const first: Error | undefined = value as Error;
  let second: Error | undefined;
  second = first;
  if (second instanceof Error) return second.message;
  return '';
}
export async function checkAfterAnAliasOfTheAssertion(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_checkAfterAnAliasOfTheAssertion(verdict, verdict, doc.uri.fsPath === ''));
}
function read_checkAfterAnUnannotatedAssignment(value: unknown, again: unknown, flag: boolean): string {
  let error = new Error(String(flag));
  error = value as Error;
  if (error instanceof Error) return error.message;
  return '';
}
export async function checkAfterAnUnannotatedAssignment(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_checkAfterAnUnannotatedAssignment(verdict, verdict, doc.uri.fsPath === ''));
}
function read_predicateAfterAnAssertion(value: unknown, again: unknown, flag: boolean): string {
  const error = value as Error;
  if (isError(error)) return error.message;
  return '';
}
export async function predicateAfterAnAssertion(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_predicateAfterAnAssertion(verdict, verdict, doc.uri.fsPath === ''));
}
function read_assertsAfterAnAssertion(value: unknown, again: unknown, flag: boolean): string {
  const error = value as Error;
  assertError(error);
  return error.message;
}
export async function assertsAfterAnAssertion(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_assertsAfterAnAssertion(verdict, verdict, doc.uri.fsPath === ''));
}
function read_truthyAfterAnAssertion(value: unknown, again: unknown, flag: boolean): string {
  let error: Error | undefined;
  error = value as Error;
  if (error) return error.message;
  return '';
}
export async function truthyAfterAnAssertion(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_truthyAfterAnAssertion(verdict, verdict, doc.uri.fsPath === ''));
}
function takesError(error: Error): string {
  return error.message;
}
function read_assertionToATypedParameter(value: unknown, again: unknown, flag: boolean): string {
  return takesError(value as Error);
}
export async function assertionToATypedParameter(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_assertionToATypedParameter(verdict, verdict, doc.uri.fsPath === ''));
}
function asError(v: unknown): Error {
  return v as Error;
}
function read_assertionToATypedReturn(value: unknown, again: unknown, flag: boolean): string {
  const error = asError(value);
  if (error instanceof Error) return error.message;
  return '';
}
export async function assertionToATypedReturn(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_assertionToATypedReturn(verdict, verdict, doc.uri.fsPath === ''));
}
function read_inCheckAfterAnAssertion(value: unknown, again: unknown, flag: boolean): string {
  const error = value as Msg;
  if ('message' in error) return error.message;
  return '';
}
export async function inCheckAfterAnAssertion(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_inCheckAfterAnAssertion(verdict, verdict, doc.uri.fsPath === ''));
}
function read_checkAfterANullishAssignment(value: unknown, again: unknown, flag: boolean): string {
  let error: Error | undefined = flag ? new Error('x') : undefined;
  error ??= value as Error;
  if (error instanceof Error) return error.message;
  return '';
}
export async function checkAfterANullishAssignment(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_checkAfterANullishAssignment(verdict, verdict, doc.uri.fsPath === ''));
}
function read_checkAfterAnOrAssignment(value: unknown, again: unknown, flag: boolean): string {
  let error: Error | undefined = flag ? new Error('x') : undefined;
  error ||= value as Error;
  if (error instanceof Error) return error.message;
  return '';
}
export async function checkAfterAnOrAssignment(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_checkAfterAnOrAssignment(verdict, verdict, doc.uri.fsPath === ''));
}
function read_checkInTheClosureThatAssigns(value: unknown, again: unknown, flag: boolean): string {
  let last: Error | undefined;
  const remember = (item: unknown): string => {
    last = item as Error;
    if (last instanceof Error) return last.message;
    return '';
  };
  return remember(value);
}
export async function checkInTheClosureThatAssigns(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_checkInTheClosureThatAssigns(verdict, verdict, doc.uri.fsPath === ''));
}
function read_assertionToAFunctionType(value: unknown, again: unknown, flag: boolean): string {
  const read = value as () => string;
  return read.name;
}
export async function assertionToAFunctionType(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(read_assertionToAFunctionType(verdict, verdict, doc.uri.fsPath === ''));
}
type SameVerdict =
  | { kind: 'breaking' }
  | { kind: 'not-breaking' }
  | { kind: 'no-verdict'; exitCode: number | null; reason: string };
export async function upcastToAnEquivalentType(doc: Doc): Promise<void> {
  const verdict = (await client.compareWithHead(doc.uri.fsPath)) as SameVerdict;
  if (verdict.kind === 'breaking') warn();
  else if (verdict.kind === 'no-verdict') record(verdict.reason);
}
export async function upcastToReadonly(doc: Doc): Promise<void> {
  const verdict = (await client.compareWithHead(doc.uri.fsPath)) as Readonly<Verdict>;
  if (verdict.kind === 'breaking') warn();
}
export async function upcastWithUndefined(doc: Doc): Promise<void> {
  const verdict = (await client.compareWithHead(doc.uri.fsPath)) as Verdict | undefined;
  if (verdict?.kind === 'breaking') warn();
}
export async function assertedThroughAny(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  let detail: Other | undefined;
  detail = verdict as any as Other;
  record(String(detail.changeClass));
}
export async function assertedFromAnyVariable(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  const raw: any = verdict;
  const detail = raw as Error;
  record(detail.message);
}
export async function assertedFromAnyVariableAndChecked(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  const raw: any = verdict;
  const detail = raw as Error;
  if (detail instanceof Error) record(detail.message);
}
export async function anyInsideAnArray(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  const list = [verdict as any] as Error[];
  record(list[0].message);
}
export async function anyInsideAnObject(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  const box = { v: verdict as any } as { v: Error };
  record(box.v.message);
}
export async function anyInsideAnArrayChecked(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  const list = [verdict as any] as Error[];
  if (list[0] instanceof Error) record(list[0].message);
}
export async function anyInsideAnObjectChecked(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  const box = { v: verdict as any } as { v: Error };
  if (box.v instanceof Error) record(box.v.message);
}
type Kind = Verdict['kind'];
declare const LABELS: Record<Kind, string>;
declare function readJson(file: string): Promise<any>;
async function withTimeout<T>(work: Promise<T>, ms: number): Promise<T> {
  try {
    return await work;
  } finally {
    record(String(ms));
  }
}
async function compareAndRead(file: string): Promise<{ verdict: Verdict; details: any }> {
  return { verdict: await client.compareWithHead(file), details: await readJson(file) };
}
function lastOf<T>(items: T[]): T {
  return items[items.length - 1] as T;
}
export async function destructuredKindCast(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  const { kind } = verdict;
  record(LABELS[kind as Kind]);
}
export async function destructuredFieldCastAfterNarrowing(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  if (verdict.kind === 'no-verdict') {
    const { exitCode, reason } = verdict;
    record(reason + String(exitCode as number));
  }
}
export async function destructuredCallbackParameterCast(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  const verdicts = [verdict];
  record(verdicts.map(({ kind }) => LABELS[kind as Kind]).join(','));
}
export async function forInKeyCast(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  for (const key in verdict) record(key + '=' + String(verdict[key as keyof typeof verdict]));
}
export async function tupleSiblingCast(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  const pair = [verdict, doc.uri.fsPath] as const;
  record(pair[1] as string);
}
export async function sharedGenericHelper(doc: Doc): Promise<void> {
  const verdict = await withTimeout(client.compareWithHead(doc.uri.fsPath), 1000);
  if (verdict.kind === 'breaking') warn();
  const index = await withTimeout(readJson(doc.uri.fsPath), 1000);
  record(String(index.specs));
}
export async function siblingAnyField(doc: Doc): Promise<void> {
  const outcome = await compareAndRead(doc.uri.fsPath);
  if (outcome.verdict.kind === 'breaking') warn();
  record(String(outcome.details.version));
}
export async function siblingAnyFieldDestructured(doc: Doc): Promise<void> {
  const { verdict, details } = await compareAndRead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  record(String(details.version));
}
export async function genericUtilityCast(doc: Doc): Promise<void> {
  const verdict = lastOf([await client.compareWithHead(doc.uri.fsPath)]);
  if (verdict.kind === 'breaking') warn();
}
export async function unionAssertedThenIn(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  const raw = verdict as unknown as Verdict;
  if ('reason' in raw) record(raw.reason);
}
export async function inCheckThroughAlias(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  const raw: unknown = verdict;
  if (typeof raw === 'object' && raw !== null && 'reason' in raw) {
    const alias = raw;
    record(String(alias.reason));
  }
}
export async function inCheckAfterNarrowingOnKind(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'no-verdict') {
    const raw: unknown = verdict;
    if (typeof raw === 'object' && raw !== null && 'reason' in raw) record(String(raw.reason));
  }
}
export async function shapeAfterNarrowingOnKind(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'no-verdict') {
    const raw: unknown = verdict;
    record(String((raw as { reason?: string }).reason));
  }
}
export async function untypedReadThroughVariable(doc: Doc): Promise<void> {
  const verdict = await client.compareWithHead(doc.uri.fsPath);
  if (verdict.kind === 'breaking') warn();
  const loose: any = verdict;
  record(String(loose.reason));
}

export async function unusedTypedMethod(doc: Doc): Promise<void> {
  const text = (await client.diff(doc.uri.fsPath)) as any;
  if (text.changeClass) warn();
}

workspace.onDidSaveTextDocument(typed);
workspace.onDidSaveTextDocument(doc => typedHelper(doc));
`;

// The texts live under `src/` so that `./client` resolves. Their names start
// with `__staticCheck_`, which no product file does.
const virtualFile = (name: string): string => path.join(SRC, `__staticCheck_${name}.ts`);
const isVirtual = (file: string): boolean => path.basename(file).startsWith('__staticCheck_');

const INSTRUMENT_TEXTS: Record<string, string> = {
  [virtualFile('Clients')]: CLIENTS_TEXT,
  [virtualFile('Handlers')]: HANDLERS_TEXT,
  [virtualFile('RenamedProbe')]: probeText('./__staticCheck_Clients', 'RenamedClient', 'compareWithHead'),
  [virtualFile('RenamedControl')]: controlText('./__staticCheck_Clients', 'RenamedClient', 'compareWithHead'),
  [virtualFile('RenamedKinds')]: kindsText('./__staticCheck_Clients', 'RenamedClient', 'compareWithHead'),
  [virtualFile('UntypedProbe')]: probeText('./__staticCheck_Clients', 'UntypedClient', 'compareWithHead'),
};

interface Checked {
  program: ts.Program;
  checker: ts.TypeChecker;
}

// The product source and the given texts, as one program with the compiler
// settings of the project's tsconfig.json. Nothing is emitted.
function checkProject(texts: Record<string, string>, earlier?: ts.Program, extra: ts.CompilerOptions = {}): Checked {
  const configFile = path.join(EXTENSION_ROOT, 'tsconfig.json');
  const read = ts.readConfigFile(configFile, ts.sys.readFile);
  if (read.error) throw new Error(ts.flattenDiagnosticMessageText(read.error.messageText, '\n'));
  const parsed = ts.parseJsonConfigFileContent(read.config, ts.sys, EXTENSION_ROOT);
  const options: ts.CompilerOptions = { ...parsed.options, ...extra, noEmit: true };
  const host = ts.createCompilerHost(options, true);
  const onDisk = {
    fileExists: host.fileExists.bind(host),
    readFile: host.readFile.bind(host),
    getSourceFile: host.getSourceFile.bind(host),
  };
  host.fileExists = file => texts[path.normalize(file)] !== undefined || onDisk.fileExists(file);
  host.readFile = file => texts[path.normalize(file)] ?? onDisk.readFile(file);
  host.getSourceFile = (file, languageVersion, ...rest) => {
    const text = texts[path.normalize(file)];
    if (text !== undefined) return ts.createSourceFile(file, text, languageVersion, true);
    // A file on disk is parsed once: a later program takes it from the earlier one.
    return earlier?.getSourceFile(file) ?? onDisk.getSourceFile(file, languageVersion, ...rest);
  };
  const program = ts.createProgram({
    rootNames: [...parsed.fileNames, ...Object.keys(texts)],
    options,
    host,
    oldProgram: earlier,
  });
  return { program, checker: program.getTypeChecker() };
}

function sourceOf(c: Checked, file: string): ts.SourceFile {
  const sf = c.program.getSourceFile(file);
  if (!sf) throw new Error(`static check: ${file} is not part of the program`);
  return sf;
}

interface Problem {
  code: number;
  message: string;
}

// What the compiler reports for one text: syntax and types.
function problemsIn(c: Checked, name: string): Problem[] {
  const sf = sourceOf(c, virtualFile(name));
  return [...c.program.getSyntacticDiagnostics(sf), ...c.program.getSemanticDiagnostics(sf)].map(d => ({
    code: d.code,
    message: ts.flattenDiagnosticMessageText(d.messageText, ' '),
  }));
}

// The one problem the probe must have: TS2339, the property does not exist.
const NO_SUCH_PROPERTY = 2339;
const readsUndeclaredChangeClass = (problems: Problem[]): boolean =>
  problems.length > 0 &&
  problems.every(p => p.code === NO_SUCH_PROPERTY && p.message.includes("'changeClass' does not exist"));

// The members of the exported type `Kinds` of a text, as the checker sees
// them: the text of each string literal, or the type's own text.
function kindsIn(c: Checked, name: string): string[] {
  const sf = sourceOf(c, virtualFile(name));
  const alias = sf.statements.find(
    (s): s is ts.TypeAliasDeclaration => ts.isTypeAliasDeclaration(s) && s.name.text === 'Kinds',
  );
  if (!alias) throw new Error(`static check: ${name} declares no type Kinds`);
  const type = c.checker.getTypeFromTypeNode(alias.type);
  const members = type.isUnion() ? type.types : [type];
  return members.map(m => (m.isStringLiteral() ? m.value : c.checker.typeToString(m))).sort();
}

type InScope = (sf: ts.SourceFile) => boolean;

// The declarations a name refers to, in the files of the scope.
function declarationsOf(c: Checked, name: ts.Node, inScope: InScope): ts.Declaration[] {
  let symbol = c.checker.getSymbolAtLocation(name);
  if (symbol && symbol.flags & ts.SymbolFlags.Alias) symbol = c.checker.getAliasedSymbol(symbol);
  return (symbol?.declarations ?? []).filter(d => inScope(d.getSourceFile()));
}

// The code a declaration stands for, when it has any: a function or a method
// itself, or the initializer of a variable or a property.
function codeOf(d: ts.Declaration): ts.Node | undefined {
  if (ts.isFunctionLike(d)) return d;
  if (ts.isVariableDeclaration(d) || ts.isPropertyDeclaration(d) || ts.isPropertyAssignment(d)) return d.initializer;
  return undefined;
}

const isName = (n: ts.Node): boolean =>
  ts.isIdentifier(n) || (ts.isStringLiteralLike(n) && ts.isElementAccessExpression(n.parent));

// Everything the roots can run, as a set of code nodes: the roots, and the
// code of every function, method and initialized variable of the scope that
// they name, and so on. A name counts whether it is called or only passed
// on, so the set is never too small.
function reach(c: Checked, roots: ts.Node[], inScope: InScope): Set<ts.Node> {
  const reached = new Set<ts.Node>();
  const queue = [...roots];
  const follow = (n: ts.Node): void => {
    if (isName(n)) {
      for (const d of declarationsOf(c, n, inScope)) {
        const code = codeOf(d);
        if (code && !reached.has(code)) queue.push(code);
      }
    }
    ts.forEachChild(n, follow);
  };
  for (let node = queue.pop(); node; node = queue.pop()) {
    if (reached.has(node)) continue;
    reached.add(node);
    follow(node);
  }
  return reached;
}

// Every node of the reached code, each one once.
function nodesOf(reached: Set<ts.Node>): ts.Node[] {
  const all = new Set<ts.Node>();
  const add = (n: ts.Node): void => {
    if (all.has(n)) return;
    all.add(n);
    ts.forEachChild(n, add);
  };
  reached.forEach(add);
  return Array.from(all);
}

const holdsLiteral = (nodes: ts.Node[], text: string): boolean =>
  nodes.some(n => ts.isStringLiteralLike(n) && n.text === text);

// The first argument of every `onDidSaveTextDocument(...)` call in the files.
function saveHandlers(files: ts.SourceFile[]): ts.Node[] {
  const found: ts.Node[] = [];
  const visit = (n: ts.Node): void => {
    if (
      ts.isCallExpression(n) &&
      ts.isPropertyAccessExpression(n.expression) &&
      n.expression.name.text === 'onDidSaveTextDocument' &&
      n.arguments.length > 0
    ) {
      found.push(n.arguments[0]);
    }
    ts.forEachChild(n, visit);
  };
  files.forEach(visit);
  return found;
}

function classNamed(c: Checked, file: string, name: string): ts.ClassDeclaration {
  const declaration = sourceOf(c, file).statements.find(
    (s): s is ts.ClassDeclaration => ts.isClassDeclaration(s) && s.name?.text === name,
  );
  if (!declaration) throw new Error(`static check: ${file} declares no class ${name}`);
  return declaration;
}

const within = (n: ts.Node, ancestor: ts.Node): boolean => {
  for (let at: ts.Node | undefined = n; at; at = at.parent) if (at === ancestor) return true;
  return false;
};

interface SavePath {
  /** The names of the comparison methods the save handlers reach, sorted. */
  methods: string[];
  /** How many calls that show the warning the reached code holds. */
  warnings: number;
  /**
   * Places where a comparison result loses its type on the way to the
   * decision to warn, as `file:line why: text`.
   */
  erased: string[];
}

const isCast = (node: ts.Node): node is ts.AsExpression | ts.TypeAssertion =>
  ts.isAsExpression(node) || ts.isTypeAssertionExpression(node);

const isJump = (node: ts.Node): boolean =>
  ts.isReturnStatement(node) || ts.isThrowStatement(node) || ts.isBreakStatement(node) || ts.isContinueStatement(node);

// True when the node holds a jump that is not inside a function of its own.
function holdsJump(node: ts.Node): boolean {
  if (isJump(node)) return true;
  if (ts.isFunctionLike(node)) return false;
  return ts.forEachChild(node, holdsJump) === true;
}

/** One place where a comparison result loses its type. */
interface Erasure {
  node: ts.Node;
  why: string;
}

// The widened probe of R1 rewrites the text of the program. These helpers
// edit a text and map positions between the text as written and the edited
// text. An edit only inserts text.
const BRAND = '__Unproven_';
interface Edit {
  pos: number;
  text: string;
}
// The position in the edited text of a position in the text as written.
// Text inserted at the position comes before it.
const shifted = (edits: Edit[], pos: number): number =>
  pos + edits.reduce((n, e) => (e.pos <= pos ? n + e.text.length : n), 0);
// The position in the text as written of a position in the edited text.
function unshifted(edits: Edit[], pos: number): number {
  let low = 0;
  let high = pos;
  while (low < high) {
    const middle = Math.ceil((low + high) / 2);
    if (shifted(edits, middle) <= pos) low = middle;
    else high = middle - 1;
  }
  return low;
}
function edited(text: string, edits: Edit[]): string {
  let out = text;
  for (const e of [...edits].sort((a, b) => b.pos - a.pos)) out = out.slice(0, e.pos) + e.text + out.slice(e.pos);
  return out;
}
// The deepest node of a kind that spans exactly these positions.
function nodeSpanning(sf: ts.SourceFile, start: number, end: number, kind: ts.SyntaxKind): ts.Node | undefined {
  const visit = (n: ts.Node): ts.Node | undefined => {
    if (n.getStart(sf) > start || n.getEnd() < end) return undefined;
    const deeper = ts.forEachChild(n, visit);
    if (deeper) return deeper;
    return n.kind === kind && n.getStart(sf) === start && n.getEnd() === end ? n : undefined;
  };
  return visit(sf);
}
// The deepest node that holds a position.
function nodeAt(sf: ts.SourceFile, pos: number): ts.Node {
  let found: ts.Node = sf;
  const visit = (n: ts.Node): void => {
    if (n.getStart(sf) <= pos && pos < n.getEnd()) {
      found = n;
      ts.forEachChild(n, visit);
    }
  };
  ts.forEachChild(sf, visit);
  return found;
}
// The brands a type holds, in a union or an intersection.
function brandsOf(type: ts.Type, seen = new Set<ts.Type>()): number[] {
  if (seen.has(type)) return [];
  seen.add(type);
  if (type.isUnionOrIntersection()) return type.types.flatMap(t => brandsOf(t, seen));
  const name = type.getSymbol()?.getName() ?? '';
  return name.startsWith(BRAND) ? [Number(name.slice(BRAND.length))] : [];
}
const brandsNamedIn = (text: string): number[] =>
  Array.from(text.matchAll(new RegExp(`${BRAND}(\\d+)`, 'g')), m => Number(m[1]));
// One brand for each assertion: a class that no other type is assignable
// to and that is not an `Error`. It is itself assignable to wide types
// such as `object`. Its index signature keeps it through an `in` check.
const brandsText = (count: number): string =>
  'export {};\ndeclare global {\n' +
  Array.from(
    { length: count },
    (_, i) => `  class ${BRAND}${i} {\n    private readonly ${BRAND.toLowerCase()}${i}: true;\n    [key: string]: unknown;\n  }\n`,
  ).join('') +
  '}\n';

// Read the path of a save, from the handlers to the decision to warn.
//
// The comparison method is found, not named: it is a member of the client
// class that the code of the handlers reaches from outside the class, and
// whose own code, with the client code it runs, holds the two string
// literals `diff` and `--exit-code`.
//
// A comparison result is any expression in the reached code whose type is
// the resolved result type of such a method, one or more members of that
// type, or a promise of it. A value read from a result counts too: a member
// such as `kind`, and a name bound to one by a declaration or a
// destructuring. Types are read from the compiler, so `any` and `unknown`
// count under any alias. The result loses its type when such an expression
// is
//
//   - the operand of a cast to any or unknown;
//   - the initializer of a variable annotated any or unknown, or assigned to
//     one;
//   - an argument for a parameter that the scope declares any or unknown;
//   - what a callback gets in a parameter it annotates any or unknown;
//   - returned by a function whose return type is any, unknown or a promise
//     of either.
//
// Two kinds of erasure are reported.
//
//   - One that supplies the decision. The decision is every condition that a
//     call of `isWarning` hangs on: the conditions of the branches around
//     it, and the conditions of the jumps before it. A function that holds
//     such a call counts as one at its own call sites. An erasure supplies a
//     condition when it stands in it, or when a variable, a parameter or a
//     function result that came from it does. A function result comes from
//     what it returns and from the conditions its returns hang on, so a
//     helper that returns `true` or `false` after a cast is followed.
//   - One that a field is read off, anywhere in the reached code: C-40 says
//     the handler must not read a field off an untyped value, and that is
//     read as the comparison result. The field may be read off the cast
//     itself, or off a variable, a parameter or a function result that holds
//     the untyped result, or off a type that an assertion put on the result
//     with no check that proves it. See R1 to R4 under "Rule 2, the field
//     reads" below.
//
// A cast that hands the whole result on, such as to `JSON.stringify`, and
// supplies no condition, is not reported.
function readSavePath(
  c: Checked,
  handlers: ts.Node[],
  client: ts.ClassDeclaration,
  inScope: InScope,
  isWarning: (call: ts.CallExpression) => boolean,
): SavePath {
  const reached = reach(c, handlers, inScope);
  const nodes = nodesOf(reached);

  // The comparison methods, with their resolved result types.
  const methods = new Map<string, ts.Type>();
  const looked = new Set<ts.Declaration>();
  for (const n of nodes) {
    if (!isName(n) || within(n, client)) continue;
    for (const d of declarationsOf(c, n, inScope)) {
      if (looked.has(d) || d.parent !== client || !ts.isClassElement(d) || !d.name) continue;
      looked.add(d);
      const code = nodesOf(reach(c, [d], inScope));
      if (!holdsLiteral(code, 'diff') || !holdsLiteral(code, '--exit-code')) continue;
      const signatures = c.checker.getTypeOfSymbolAtLocation(c.checker.getSymbolAtLocation(d.name)!, d).getCallSignatures();
      if (signatures.length === 0) continue;
      const returned = signatures[signatures.length - 1].getReturnType();
      methods.set(d.name.getText(), c.checker.getAwaitedType(returned) ?? returned);
    }
  }

  // A result that is any, unknown or a primitive cannot be told from other
  // values of that type, so no expression is taken for it.
  const results = Array.from(methods.values()).filter(
    r =>
      (r.flags &
        (ts.TypeFlags.Any |
          ts.TypeFlags.Unknown |
          ts.TypeFlags.StringLike |
          ts.TypeFlags.NumberLike |
          ts.TypeFlags.BooleanLike |
          ts.TypeFlags.Void |
          ts.TypeFlags.Undefined |
          ts.TypeFlags.Null |
          ts.TypeFlags.Never)) ===
      0,
  );
  const parts = (t: ts.Type): ts.Type[] => (t.isUnion() ? t.types : [t]);
  const isResultType = (t: ts.Type): boolean =>
    results.some(r => t === r || c.checker.getAwaitedType(t) === r || parts(t).every(p => parts(r).includes(p)));
  const symbolOf = (name: ts.Node): ts.Symbol | undefined => c.checker.getSymbolAtLocation(name);

  // The expression inside parentheses, `!` and `await`.
  const inner = (n: ts.Node): ts.Node => {
    let e = n;
    while (ts.isParenthesizedExpression(e) || ts.isNonNullExpression(e) || ts.isAwaitExpression(e)) e = e.expression;
    return e;
  };
  // The declaration whose initializer a binding element takes its value from.
  const rootDeclaration = (d: ts.BindingElement): ts.VariableDeclaration | undefined => {
    let at: ts.Node = d;
    while (ts.isBindingElement(at) || ts.isObjectBindingPattern(at) || ts.isArrayBindingPattern(at)) at = at.parent;
    return ts.isVariableDeclaration(at) ? at : undefined;
  };
  // A comparison result, or a value read from one.
  const isResult = (n: ts.Node, depth = 0): boolean => {
    if (depth > 8) return false;
    const e = inner(n);
    if (isResultType(c.checker.getTypeAtLocation(e))) return true;
    if (ts.isPropertyAccessExpression(e) || ts.isElementAccessExpression(e)) return isResult(e.expression, depth + 1);
    if (ts.isIdentifier(e)) {
      const declared = symbolOf(e)?.valueDeclaration;
      if (!declared || !inScope(declared.getSourceFile())) return false;
      if (ts.isVariableDeclaration(declared) && ts.isIdentifier(declared.name) && declared.initializer) {
        return isResult(declared.initializer, depth + 1);
      }
      if (ts.isBindingElement(declared)) {
        const root = rootDeclaration(declared);
        return root?.initializer !== undefined && isResult(root.initializer, depth + 1);
      }
    }
    return false;
  };

  // `any` and `unknown`, as the compiler resolves the written type.
  const isUntyped = (type: ts.Type | undefined): boolean =>
    type !== undefined && (type.flags & (ts.TypeFlags.Any | ts.TypeFlags.Unknown)) !== 0;
  const erases = (node: ts.TypeNode | undefined): boolean =>
    node !== undefined && isUntyped(c.checker.getTypeFromTypeNode(node));
  const erasesTheReturn = (node: ts.TypeNode | undefined): boolean => {
    if (!node) return false;
    const type = c.checker.getTypeFromTypeNode(node);
    return isUntyped(type) || isUntyped(c.checker.getAwaitedType(type));
  };

  const calleeOf = (call: ts.CallExpression | ts.NewExpression): ts.Node | undefined =>
    c.checker.getResolvedSignature(call)?.declaration;
  const parametersOf = (call: ts.CallExpression | ts.NewExpression): Array<ts.ParameterDeclaration | undefined> => {
    const parameters = c.checker.getResolvedSignature(call)?.parameters ?? [];
    return (call.arguments ?? []).map((_, i) => {
      const declared = parameters[Math.min(i, parameters.length - 1)]?.valueDeclaration;
      return declared && ts.isParameter(declared) && inScope(declared.getSourceFile()) ? declared : undefined;
    });
  };

  // What came from an erasure: the erasure itself, by its node, and then
  // every variable or parameter it reached and every function that returns
  // it.
  const direct = new Map<ts.Node, Erasure>();
  const carried = new Map<ts.Symbol, Set<Erasure>>();
  const returned = new Map<ts.Node, Set<Erasure>>();
  // The names and functions that hold an untyped result as it is: a field
  // read off them is a field read off an untyped value.
  const holders = new Map<ts.Symbol, Set<Erasure>>();
  const returners = new Map<ts.Node, Set<Erasure>>();
  let grew = false;
  const give = <K>(to: Map<K, Set<Erasure>>, key: K | undefined, erasures: Iterable<Erasure>): void => {
    if (key === undefined) return;
    let held = to.get(key);
    if (!held) to.set(key, (held = new Set()));
    for (const erasure of erasures) {
      if (!held.has(erasure)) {
        held.add(erasure);
        grew = true;
      }
    }
  };
  const erasure = (node: ts.Node, why: string): Erasure[] => {
    let found = direct.get(node);
    if (!found) direct.set(node, (found = { node, why }));
    return [found];
  };

  for (const n of nodes) {
    if (isCast(n) && erases(n.type) && isResult(n.expression)) erasure(n, 'cast');
    if (ts.isVariableDeclaration(n) && n.initializer && erases(n.type) && isResult(n.initializer)) {
      const found = erasure(n, 'untyped variable');
      give(carried, symbolOf(n.name), found);
      give(holders, symbolOf(n.name), found);
    }
    if (ts.isBinaryExpression(n) && n.operatorToken.kind === ts.SyntaxKind.EqualsToken && isResult(n.right)) {
      const target = symbolOf(n.left);
      const declared = target?.valueDeclaration;
      if (declared && (ts.isVariableDeclaration(declared) || ts.isParameter(declared)) && erases(declared.type)) {
        const found = erasure(n, 'untyped variable');
        give(carried, target, found);
        give(holders, target, found);
      }
    }
    if (ts.isCallExpression(n) || ts.isNewExpression(n)) {
      parametersOf(n).forEach((declared, i) => {
        const argument = n.arguments![i];
        if (declared && erases(declared.type) && isResult(argument)) {
          const found = erasure(argument, 'untyped parameter');
          give(carried, symbolOf(declared.name), found);
          give(holders, symbolOf(declared.name), found);
        }
      });
    }
    if ((ts.isArrowFunction(n) || ts.isFunctionExpression(n)) && n.parameters.some(p => erases(p.type))) {
      const contextual = c.checker.getContextualType(n);
      const expected = contextual ? c.checker.getNonNullableType(contextual).getCallSignatures()[0]?.parameters ?? [] : [];
      n.parameters.forEach((p, i) => {
        const given = expected[i] ? c.checker.getTypeOfSymbolAtLocation(expected[i], n) : undefined;
        if (erases(p.type) && given && isResultType(given)) {
          const found = erasure(p, 'untyped parameter');
          give(carried, symbolOf(p.name), found);
          give(holders, symbolOf(p.name), found);
        }
      });
    }
    if (ts.isReturnStatement(n) && n.expression && isResult(n.expression)) {
      const owner = ts.findAncestor(n, ts.isFunctionLike);
      if (owner && erasesTheReturn(owner.type)) {
        const found = erasure(n, 'untyped return');
        give(returned, owner, found);
        give(returners, owner, found);
      }
    }
    if (ts.isArrowFunction(n) && !ts.isBlock(n.body) && erasesTheReturn(n.type) && isResult(n.body)) {
      const found = erasure(n.body, 'untyped return');
      give(returned, n, found);
      give(returners, n, found);
    }
  }

  // The erasures an expression came from: the ones that stand in it, the
  // ones its variables carry, and the ones the functions it calls return.
  const supplying = (expression: ts.Node): Set<Erasure> => {
    const found = new Set<Erasure>();
    const visit = (n: ts.Node): void => {
      const here = direct.get(n);
      if (here) found.add(here);
      if (ts.isIdentifier(n)) {
        const symbol = symbolOf(n);
        for (const e of (symbol && carried.get(symbol)) ?? []) found.add(e);
      }
      if (ts.isCallExpression(n) || ts.isNewExpression(n)) {
        const callee = calleeOf(n);
        for (const e of (callee && returned.get(callee)) ?? []) found.add(e);
      }
      ts.forEachChild(n, visit);
    };
    visit(expression);
    return found;
  };

  // The conditions a node hangs on, inside its own function: a call, a
  // return or an assignment.
  const conditionsKnown = new Map<ts.Node, ts.Node[]>();
  const conditionsOf = (call: ts.Node): ts.Node[] => {
    const known = conditionsKnown.get(call);
    if (known) return known;
    const conditions: ts.Node[] = [];
    const guardsIn = (statement: ts.Node): void => {
      if (ts.isFunctionLike(statement)) return;
      if (ts.isIfStatement(statement) && holdsJump(statement)) conditions.push(statement.expression);
      ts.forEachChild(statement, guardsIn);
    };
    for (let child: ts.Node = call, parent = call.parent; parent && !ts.isFunctionLike(child); child = parent, parent = parent.parent) {
      if (ts.isIfStatement(parent) && parent.expression !== child) conditions.push(parent.expression);
      if (ts.isConditionalExpression(parent) && parent.condition !== child) conditions.push(parent.condition);
      if (
        ts.isBinaryExpression(parent) &&
        parent.right === child &&
        [
          ts.SyntaxKind.AmpersandAmpersandToken,
          ts.SyntaxKind.BarBarToken,
          ts.SyntaxKind.QuestionQuestionToken,
        ].includes(parent.operatorToken.kind)
      ) {
        conditions.push(parent.left);
      }
      if (ts.isCaseClause(parent)) conditions.push(parent.expression);
      if (ts.isCaseBlock(parent)) conditions.push(parent.parent.expression);
      if ((ts.isWhileStatement(parent) || ts.isDoStatement(parent)) && parent.expression !== child) {
        conditions.push(parent.expression);
      }
      if (ts.isForStatement(parent) && parent.condition && parent.condition !== child) conditions.push(parent.condition);
      if (ts.isBlock(parent) || ts.isSourceFile(parent) || ts.isCaseClause(parent) || ts.isDefaultClause(parent)) {
        for (const statement of parent.statements) {
          if (statement === child) break;
          guardsIn(statement);
        }
      }
    }
    conditionsKnown.set(call, conditions);
    return conditions;
  };

  // The untyped result an expression is, as it is: a cast of a result to
  // any or unknown, possibly cast again; a name that holds one; or a call
  // of a function that returns one. With the erasures that made it so.
  const untypedOrigins = (expression: ts.Node, depth = 0): Set<Erasure> => {
    const found = new Set<Erasure>();
    if (depth > 8) return found;
    const e = inner(expression);
    if (isCast(e)) {
      const here = direct.get(e);
      if (here) found.add(here);
      for (const x of untypedOrigins(e.expression, depth + 1)) found.add(x);
    }
    if (ts.isIdentifier(e)) {
      const symbol = symbolOf(e);
      for (const x of (symbol && holders.get(symbol)) ?? []) found.add(x);
    }
    if (ts.isCallExpression(e)) {
      const callee = calleeOf(e);
      for (const x of (callee && returners.get(callee)) ?? []) found.add(x);
    }
    return found;
  };


  // The untyped results an expression can hand on as its own value: those
  // of the expression, and of every part its value can come from. The walk
  // follows the branches of `?:`, both sides of `??`, `||` and `&&`, the
  // right side of a comma or an assignment, casts, `await`, and the parts of
  // an array or object literal. It does not enter a call or `new`.
  const flowOrigins = (expression: ts.Node): Set<Erasure> => {
    const found = new Set<Erasure>();
    const visit = (n: ts.Node): void => {
      if (ts.isFunctionLike(n)) return;
      for (const e of untypedOrigins(n)) found.add(e);
      if (
        ts.isParenthesizedExpression(n) ||
        ts.isAsExpression(n) ||
        ts.isTypeAssertionExpression(n) ||
        ts.isNonNullExpression(n) ||
        ts.isSatisfiesExpression(n) ||
        ts.isAwaitExpression(n) ||
        ts.isSpreadElement(n) ||
        ts.isSpreadAssignment(n)
      ) {
        visit(n.expression);
      } else if (ts.isConditionalExpression(n)) {
        visit(n.whenTrue);
        visit(n.whenFalse);
      } else if (ts.isBinaryExpression(n)) {
        const op = n.operatorToken.kind;
        if (op === ts.SyntaxKind.QuestionQuestionToken || op === ts.SyntaxKind.BarBarToken || op === ts.SyntaxKind.AmpersandAmpersandToken) {
          visit(n.left);
          visit(n.right);
        } else if (op === ts.SyntaxKind.CommaToken || op === ts.SyntaxKind.EqualsToken) {
          visit(n.right);
        }
      } else if (ts.isArrayLiteralExpression(n)) {
        n.elements.forEach(visit);
      } else if (ts.isObjectLiteralExpression(n)) {
        for (const property of n.properties) {
          if (ts.isPropertyAssignment(property)) visit(property.initializer);
          else if (ts.isShorthandPropertyAssignment(property)) visit(property.name);
          else if (ts.isSpreadAssignment(property)) visit(property.expression);
        }
      }
    };
    visit(expression);
    return found;
  };
  // The names an assignment writes to: a name, possibly behind a cast, or
  // every name in a destructuring pattern, defaults left out.
  const namesWritten = (target: ts.Node): ts.Symbol[] => {
    const found: ts.Symbol[] = [];
    const visit = (n: ts.Node): void => {
      let at = n;
      while (
        ts.isParenthesizedExpression(at) ||
        ts.isNonNullExpression(at) ||
        ts.isAsExpression(at) ||
        ts.isTypeAssertionExpression(at) ||
        ts.isSatisfiesExpression(at)
      ) {
        at = at.expression;
      }
      if (ts.isIdentifier(at)) {
        const symbol = symbolOf(at);
        if (symbol) found.push(symbol);
      } else if (ts.isArrayLiteralExpression(at)) {
        for (const element of at.elements) {
          if (!ts.isOmittedExpression(element)) visit(ts.isSpreadElement(element) ? element.expression : element);
        }
      } else if (ts.isObjectLiteralExpression(at)) {
        for (const property of at.properties) {
          if (ts.isPropertyAssignment(property)) visit(property.initializer);
          else if (ts.isShorthandPropertyAssignment(property)) {
            const symbol = c.checker.getShorthandAssignmentValueSymbol(property);
            if (symbol) found.push(symbol);
          } else if (ts.isSpreadAssignment(property)) visit(property.expression);
        }
      } else if (ts.isBinaryExpression(at) && at.operatorToken.kind === ts.SyntaxKind.EqualsToken) {
        visit(at.left);
      }
    };
    visit(target);
    return found;
  };

  // Carry the erasures on, until nothing new is reached.
  for (let round = 0; round < 20; round++) {
    grew = false;
    for (const n of nodes) {
      if (ts.isVariableDeclaration(n) && n.initializer && ts.isIdentifier(n.name)) {
        give(carried, symbolOf(n.name), supplying(n.initializer));
        give(holders, symbolOf(n.name), flowOrigins(n.initializer));
      }
      // A name bound by a destructuring declaration holds what its
      // initializer can hand on.
      if (ts.isVariableDeclaration(n) && n.initializer && !ts.isIdentifier(n.name)) {
        const bound: ts.Symbol[] = [];
        const visit = (b: ts.Node): void => {
          if (ts.isBindingElement(b) && ts.isIdentifier(b.name)) {
            const symbol = symbolOf(b.name);
            if (symbol) bound.push(symbol);
          }
          ts.forEachChild(b, visit);
        };
        visit(n.name);
        for (const symbol of bound) give(holders, symbol, flowOrigins(n.initializer));
      }
      if (ts.isBinaryExpression(n) && n.operatorToken.kind === ts.SyntaxKind.EqualsToken && ts.isIdentifier(n.left)) {
        give(carried, symbolOf(n.left), supplying(n.right));
        for (const condition of conditionsOf(n)) give(carried, symbolOf(n.left), supplying(condition));
        give(holders, symbolOf(n.left), flowOrigins(n.right));
      }
      // A write through a cast or a destructuring pattern hands on what the
      // right side can hand on, to every name it writes.
      if (ts.isBinaryExpression(n) && n.operatorToken.kind === ts.SyntaxKind.EqualsToken && !ts.isIdentifier(n.left)) {
        for (const symbol of namesWritten(n.left)) give(holders, symbol, flowOrigins(n.right));
      }
      if ((ts.isForOfStatement(n) || ts.isForInStatement(n)) && !ts.isVariableDeclarationList(n.initializer)) {
        for (const symbol of namesWritten(n.initializer)) give(holders, symbol, flowOrigins(n.expression));
      }
      if (ts.isCallExpression(n) || ts.isNewExpression(n)) {
        parametersOf(n).forEach((declared, i) => {
          if (declared) give(carried, symbolOf(declared.name), supplying(n.arguments![i]));
        });
      }
      if (ts.isReturnStatement(n)) {
        const owner = ts.findAncestor(n, ts.isFunctionLike);
        if (n.expression) {
          give(returned, owner, supplying(n.expression));
          give(returners, owner, flowOrigins(n.expression));
        }
        for (const condition of conditionsOf(n)) give(returned, owner, supplying(condition));
      }
      if (ts.isArrowFunction(n) && !ts.isBlock(n.body)) {
        give(returned, n, supplying(n.body));
        give(returners, n, flowOrigins(n.body));
      }
    }
    if (!grew) break;
  }

  // The calls that show the warning, and the calls of the functions that
  // hold one.
  const warningCalls = new Set<ts.Node>();
  const warningFunctions = new Set<ts.Node>();
  let warnings = 0;
  for (const n of nodes) {
    if (ts.isCallExpression(n) && isWarning(n)) {
      warningCalls.add(n);
      warnings++;
    }
  }
  for (let round = 0; round < 20; round++) {
    const before = warningCalls.size;
    for (const call of warningCalls) {
      const owner = ts.findAncestor(call, ts.isFunctionLike);
      if (owner) warningFunctions.add(owner);
    }
    for (const n of nodes) {
      if (!ts.isCallExpression(n) && !ts.isNewExpression(n)) continue;
      const callee = calleeOf(n);
      if (callee && warningFunctions.has(callee)) warningCalls.add(n);
    }
    if (warningCalls.size === before) break;
  }

  const onThePath = new Set<Erasure>();
  for (const call of warningCalls) {
    for (const condition of conditionsOf(call)) {
      for (const e of supplying(condition)) onThePath.add(e);
    }
  }

  // Rule 2, the field reads. It does no flow analysis of its own. Two
  // properties of a value are worked out over the whole reached code, on
  // every path at once:
  //
  //   - CARRYING: the value can hold the comparison result.
  //   - ERASED: on its way from the result, it passed through a slot typed
  //     `any` or `unknown`, or through a cast.
  //
  // A value is followed through initializers, every kind of assignment,
  // destructuring, `for...of` and `for...in`, call arguments to the
  // parameters of a function in the reached code, the returns of such a
  // function, `?:`, `??`, `||`, `&&`, the comma, casts, `await`, and array
  // and object literals.
  //
  // On a carrying value the scan reports:
  //
  //   R1  a type assertion whose operand is carrying, `as T` or `<T>`,
  //       where T is not `any`, `unknown`, the declared result type or
  //       `const`, when what it asserts is used before a check proves it;
  //       and any write through a cast of a carrying value. The widened
  //       probe below decides it. A cast to `any` or `unknown` is an
  //       erasure, which R2 to R4 and rule 1 judge where the value is used.
  //   R2  a field read or a destructuring whose receiver type at the read is
  //       `any`.
  //   R3  a field read or a destructuring of an erased value whose receiver
  //       type at the read has no part other than `object`, `unknown`, a
  //       type with a string index signature, or a `Record`, such as the one
  //       an `in` check adds.
  //   R4  a field read or a destructuring of an erased value whose receiver
  //       type at the read has a part that is a member of the result type.
  //
  // Everything else passes. Without a cast, an erased value gains a class
  // type such as `Error` only by a check at run time, and the compiler's own
  // type at the read follows that check through closures, `switch`, nested
  // `if`s, loops, `asserts` functions and `?:`.
  const resultTypes = new Set(results);
  const resultParts = results.flatMap(parts);
  const typeAt = (n: ts.Node): ts.Type => c.checker.getTypeAtLocation(n);
  const isRecordLike = (part: ts.Type): boolean =>
    part.aliasSymbol?.getName() === 'Record' || part.getStringIndexType() !== undefined;
  const isEmptyObject = (part: ts.Type): boolean =>
    (part.flags & ts.TypeFlags.NonPrimitive) !== 0 || (part.flags & ts.TypeFlags.Unknown) !== 0;
  const isResultMember = (part: ts.Type): boolean => results.some(r => parts(r).includes(part) || r === part);
  const partsOf = (type: ts.Type): ts.Type[] => (type.isIntersection() ? type.types : [type]);
  // A cast that R1 leaves alone: `as const`, a cast to `any` or `unknown`,
  // or a cast to a type that the operand's own type is assignable to. Such
  // a cast asserts nothing. It covers the declared result type, an
  // equivalent declaration of it, `Readonly<...>` of it, a union that holds
  // it, and `object`. An operand typed `any` is assignable to anything, so
  // it proves no shape and earns no exemption. A union or an intersection
  // with `any` is `any` itself. A container that holds `any`, such as
  // `any[]`, is not looked into; the note lists that as a limit.
  const castExempt = (cast: ts.AsExpression | ts.TypeAssertion): boolean => {
    if (ts.isConstTypeReference(cast.type)) return true;
    const target = c.checker.getTypeFromTypeNode(cast.type);
    if (isUntyped(target)) return true;
    const operand = typeAt(cast.expression);
    return !(operand.flags & ts.TypeFlags.Any) && c.checker.isTypeAssignableTo(operand, target);
  };

  // The value positions of an expression: the parts its value can come from.
  const valueParts = (n: ts.Node): ts.Node[] => {
    if (
      ts.isParenthesizedExpression(n) ||
      ts.isAsExpression(n) ||
      ts.isTypeAssertionExpression(n) ||
      ts.isNonNullExpression(n) ||
      ts.isSatisfiesExpression(n) ||
      ts.isAwaitExpression(n) ||
      ts.isSpreadElement(n) ||
      ts.isSpreadAssignment(n)
    ) {
      return [n.expression];
    }
    if (ts.isConditionalExpression(n)) return [n.whenTrue, n.whenFalse];
    if (ts.isBinaryExpression(n)) {
      const op = n.operatorToken.kind;
      if (op === ts.SyntaxKind.QuestionQuestionToken || op === ts.SyntaxKind.BarBarToken || op === ts.SyntaxKind.AmpersandAmpersandToken) {
        return [n.left, n.right];
      }
      if (op === ts.SyntaxKind.CommaToken || (op >= ts.SyntaxKind.FirstAssignment && op <= ts.SyntaxKind.LastAssignment)) return [n.right];
      return [];
    }
    if (ts.isArrayLiteralExpression(n)) return [...n.elements];
    if (ts.isObjectLiteralExpression(n)) {
      return n.properties.flatMap(p =>
        ts.isPropertyAssignment(p) ? [p.initializer] : ts.isShorthandPropertyAssignment(p) ? [p.name] : ts.isSpreadAssignment(p) ? [p.expression] : [],
      );
    }
    // A member of a value that is not the result itself, such as
    // `holder.verdict`, may be the result.
    if ((ts.isPropertyAccessExpression(n) || ts.isElementAccessExpression(n)) && !isResultType(typeAt(n.expression))) {
      return [n.expression];
    }
    return [];
  };

  // True when a value of this type could hold the result: the type is
  // `any` or `unknown`, a member of the result is assignable to it, or it
  // holds such a type in a union, behind a promise or as an array element.
  // A string, a number or a literal key type cannot.
  const typeCanHold = (type: ts.Type, depth = 0): boolean => {
    if (depth > 4) return false;
    if (isUntyped(type)) return true;
    if (type.isUnion()) return type.types.some(part => typeCanHold(part, depth + 1));
    const awaited = c.checker.getAwaitedType(type);
    if (awaited && awaited !== type && typeCanHold(awaited, depth + 1)) return true;
    const element = c.checker.getIndexTypeOfType(type, ts.IndexKind.Number);
    if (element && typeCanHold(element, depth + 1)) return true;
    return resultParts.some(member => c.checker.isTypeAssignableTo(member, type));
  };
  const declaredTypeOf = (symbol: ts.Symbol): ts.Type | undefined => {
    const declared = symbol.valueDeclaration;
    return declared ? c.checker.getTypeOfSymbolAtLocation(symbol, declared) : undefined;
  };

  // CARRYING, as a fixed point over names and functions. A name carries
  // only when its declared type could hold the result, and a member read or
  // a call only when its own type could. So `kind` destructured from the
  // verdict, a `for...in` key, or a string beside the verdict in a tuple
  // does not carry. Inside a generic function a value of type `T` cannot
  // hold the result either, so a generic helper is judged at each call by
  // the type the call has there.
  const carryingNames = new Set<ts.Symbol>();
  const carryingFunctions = new Set<ts.Node>();
  const isCarrying = (n: ts.Node, depth = 0): boolean => {
    if (depth > 12 || ts.isFunctionLike(n)) return false;
    if (isResultType(typeAt(n))) return true;
    if (ts.isIdentifier(n)) {
      const symbol = symbolOf(n);
      const declared = symbol && declaredTypeOf(symbol);
      return symbol !== undefined && carryingNames.has(symbol) && declared !== undefined && typeCanHold(declared);
    }
    if ((ts.isPropertyAccessExpression(n) || ts.isElementAccessExpression(n) || ts.isCallExpression(n)) && !typeCanHold(typeAt(n))) {
      return false;
    }
    if (ts.isCallExpression(n)) {
      const callee = calleeOf(n);
      if (callee && carryingFunctions.has(callee)) return true;
    }
    return valueParts(n).some(p => isCarrying(p, depth + 1));
  };

  // ERASED, as a fixed point, with the erasures that made each value so.
  const erasedNames = new Map<ts.Symbol, Set<Erasure>>();
  const erasedFunctions = new Map<ts.Node, Set<Erasure>>();
  const erasedBy = (n: ts.Node, depth = 0): Set<Erasure> => {
    const found = new Set<Erasure>();
    if (depth > 12 || ts.isFunctionLike(n)) return found;
    if (isCast(n) && !ts.isConstTypeReference(n.type) && isCarrying(n.expression)) {
      const target = c.checker.getTypeFromTypeNode(n.type);
      if (!resultTypes.has(target)) {
        for (const e of erasure(n, 'cast')) found.add(e);
      }
    }
    if (ts.isIdentifier(n)) {
      const symbol = symbolOf(n);
      for (const e of (symbol && erasedNames.get(symbol)) ?? []) found.add(e);
    }
    if (ts.isCallExpression(n)) {
      const callee = calleeOf(n);
      for (const e of (callee && erasedFunctions.get(callee)) ?? []) found.add(e);
    }
    for (const p of valueParts(n)) for (const e of erasedBy(p, depth + 1)) found.add(e);
    return found;
  };

  // The names a declaration or an assignment target binds or writes.
  const boundNames = (name: ts.BindingName): ts.Symbol[] => {
    if (ts.isIdentifier(name)) {
      const symbol = symbolOf(name);
      return symbol ? [symbol] : [];
    }
    return name.elements.flatMap(element => (ts.isBindingElement(element) ? boundNames(element.name) : []));
  };

  let changed = true;
  const mark = (set: Set<ts.Symbol> | Set<ts.Node>, key: ts.Symbol | ts.Node | undefined): void => {
    if (key === undefined || (set as Set<unknown>).has(key)) return;
    (set as Set<unknown>).add(key);
    changed = true;
  };
  const markErased = <K>(map: Map<K, Set<Erasure>>, key: K | undefined, erasures: Iterable<Erasure>): void => {
    if (key === undefined) return;
    let held = map.get(key);
    if (!held) map.set(key, (held = new Set()));
    for (const e of erasures) {
      if (!held.has(e)) {
        held.add(e);
        changed = true;
      }
    }
  };
  // Every place a value is handed to names or to a function's result, with
  // the slot's declared type when it has one.
  interface Handoff {
    from: ts.Node;
    names: ts.Symbol[];
    function?: ts.Node;
    /** The written type of the slot, when the slot erases. */
    slot?: { node: ts.Node; why: string };
  }
  const handoffs: Handoff[] = [];
  for (const n of nodes) {
    if (ts.isVariableDeclaration(n) && n.initializer) {
      handoffs.push({
        from: n.initializer,
        names: boundNames(n.name),
        slot: erases(n.type) ? { node: n, why: 'untyped variable' } : undefined,
      });
    }
    if (ts.isBinaryExpression(n) && n.operatorToken.kind >= ts.SyntaxKind.FirstAssignment && n.operatorToken.kind <= ts.SyntaxKind.LastAssignment) {
      const names = namesWritten(n.left);
      const declared = names.length === 1 ? names[0].valueDeclaration : undefined;
      const slotType = declared && (ts.isVariableDeclaration(declared) || ts.isParameter(declared)) ? declared.type : undefined;
      handoffs.push({ from: n.right, names, slot: erases(slotType) ? { node: n, why: 'untyped variable' } : undefined });
    }
    if (ts.isForOfStatement(n) || ts.isForInStatement(n)) {
      const names = ts.isVariableDeclarationList(n.initializer)
        ? n.initializer.declarations.flatMap(d => boundNames(d.name))
        : namesWritten(n.initializer);
      handoffs.push({ from: n.expression, names });
    }
    if (ts.isCallExpression(n) || ts.isNewExpression(n)) {
      parametersOf(n).forEach((declared, i) => {
        if (!declared) return;
        handoffs.push({
          from: n.arguments![i],
          names: boundNames(declared.name),
          slot: erases(declared.type) ? { node: n.arguments![i], why: 'untyped parameter' } : undefined,
        });
      });
    }
    if ((ts.isArrowFunction(n) || ts.isFunctionExpression(n)) && n.parameters.length > 0) {
      const contextual = c.checker.getContextualType(n);
      const expected = contextual ? c.checker.getNonNullableType(contextual).getCallSignatures()[0]?.parameters ?? [] : [];
      n.parameters.forEach((p, i) => {
        const given = expected[i] ? c.checker.getTypeOfSymbolAtLocation(expected[i], n) : undefined;
        if (given && isResultType(given)) {
          handoffs.push({ from: p, names: boundNames(p.name), slot: erases(p.type) ? { node: p, why: 'untyped parameter' } : undefined });
        }
      });
    }
    if (ts.isReturnStatement(n) && n.expression) {
      const owner = ts.findAncestor(n, ts.isFunctionLike);
      if (owner) {
        handoffs.push({
          from: n.expression,
          names: [],
          function: owner,
          slot: erasesTheReturn(owner.type) ? { node: n, why: 'untyped return' } : undefined,
        });
      }
    }
    if (ts.isArrowFunction(n) && !ts.isBlock(n.body)) {
      handoffs.push({
        from: n.body,
        names: [],
        function: n,
        slot: erasesTheReturn(n.type) ? { node: n.body, why: 'untyped return' } : undefined,
      });
    }
  }
  // A callback parameter is handed the result by its caller, not by an
  // expression in the scope. It carries when its contextual type is the
  // result.
  const handedByCaller = (h: Handoff): boolean => ts.isParameter(h.from);
  for (let round = 0; changed && round < 40; round++) {
    changed = false;
    for (const h of handoffs) {
      const carrying = handedByCaller(h) || isCarrying(h.from);
      if (!carrying) continue;
      for (const name of h.names) mark(carryingNames, name);
      mark(carryingFunctions, h.function);
      const erasures = handedByCaller(h) ? new Set<Erasure>() : erasedBy(h.from);
      if (h.slot) for (const e of erasure(h.slot.node, h.slot.why)) erasures.add(e);
      if (erasures.size === 0) continue;
      for (const name of h.names) markErased(erasedNames, name, erasures);
      markErased(erasedFunctions, h.function, erasures);
    }
  }

  // The widened probe of R1. It gives the assertions to report, and the
  // places of problems that the rewrite brought and that name no brand.
  const readUnproven = (
    assertions: Array<ts.AsExpression | ts.TypeAssertion>,
  ): { assertions: Set<ts.Node>; unnamed: ts.Node[] } => {
    const found = { assertions: new Set<ts.Node>(), unnamed: [] as ts.Node[] };
    if (assertions.length === 0) return found;
    const files = new Set<ts.SourceFile>();
    for (const r of reached) if (inScope(r.getSourceFile())) files.add(r.getSourceFile());
    for (const a of assertions) files.add(a.getSourceFile());

    // The variables given a branded value, with the brands they are given.
    // The written type of each is widened to hold them, so that the
    // assignment narrows the name to the asserted type and its brand. A
    // variable with no written type is given one: its declared type and the
    // brands. Parameters, returns and properties are not widened.
    // Destructuring assignments are: a name in the pattern is widened.
    const slots = new Map<ts.VariableDeclaration, Set<number>>();
    const widen = (d: ts.VariableDeclaration | undefined, brands: number[]): boolean => {
      if (!d || !ts.isIdentifier(d.name) || !files.has(d.getSourceFile())) return false;
      let held = slots.get(d);
      if (!held) slots.set(d, (held = new Set()));
      const before = held.size;
      for (const b of brands) held.add(b);
      return held.size > before;
    };
    // The assignments that can store the asserted value itself.
    const stores = (kind: ts.SyntaxKind): boolean =>
      kind === ts.SyntaxKind.EqualsToken ||
      kind === ts.SyntaxKind.QuestionQuestionEqualsToken ||
      kind === ts.SyntaxKind.BarBarEqualsToken ||
      kind === ts.SyntaxKind.AmpersandAmpersandEqualsToken;
    const declarationOf = (name: ts.Node): ts.VariableDeclaration | undefined => {
      const declared = symbolOf(name)?.valueDeclaration;
      return declared && ts.isVariableDeclaration(declared) ? declared : undefined;
    };
    // The variable a problem stands on: the name of its declaration, a name
    // that `=`, `??=`, `||=` or `&&=` assigns, or a name in a pattern that
    // `=` assigns.
    const slotAt = (sf: ts.SourceFile, pos: number): ts.VariableDeclaration | undefined => {
      const n = nodeAt(sf, pos);
      if (!ts.isIdentifier(n)) return undefined;
      if (ts.isVariableDeclaration(n.parent) && n.parent.name === n) return n.parent;
      let at: ts.Node = n;
      while (
        ts.isParenthesizedExpression(at.parent) ||
        ts.isArrayLiteralExpression(at.parent) ||
        ts.isObjectLiteralExpression(at.parent) ||
        ts.isShorthandPropertyAssignment(at.parent) ||
        (ts.isPropertyAssignment(at.parent) && at.parent.initializer === at) ||
        ts.isSpreadElement(at.parent) ||
        ts.isSpreadAssignment(at.parent)
      ) {
        at = at.parent;
      }
      const assignment = at.parent;
      if (!ts.isBinaryExpression(assignment) || assignment.left !== at || !stores(assignment.operatorToken.kind)) {
        return undefined;
      }
      const symbol = ts.isShorthandPropertyAssignment(n.parent) ? c.checker.getShorthandAssignmentValueSymbol(n.parent) : symbolOf(n);
      const declared = symbol?.valueDeclaration;
      return declared && ts.isVariableDeclaration(declared) ? declared : undefined;
    };
    // An assertion given straight to a variable with a written type widens
    // it from the start. The compiler names the others.
    assertions.forEach((cast, i) => {
      let at: ts.Node = cast;
      while (ts.isParenthesizedExpression(at.parent)) at = at.parent;
      const parent = at.parent;
      if (ts.isVariableDeclaration(parent) && parent.initializer === at && parent.type) widen(parent, [i]);
      if (
        ts.isBinaryExpression(parent) &&
        parent.right === at &&
        stores(parent.operatorToken.kind) &&
        ts.isIdentifier(parent.left)
      ) {
        const declared = declarationOf(parent.left);
        if (declared?.type) widen(declared, [i]);
      }
    });
    const editsNow = (): Map<ts.SourceFile, Edit[]> => {
      const edits = new Map<ts.SourceFile, Edit[]>();
      const add = (sf: ts.SourceFile, pos: number, text: string): void => {
        const list = edits.get(sf) ?? [];
        list.push({ pos, text });
        edits.set(sf, list);
      };
      // `x as T` becomes `x as (T) | __Unproven_N`, so that the brand stays
      // outside a function type or a conditional type.
      assertions.forEach((cast, i) => {
        add(cast.getSourceFile(), cast.type.getStart(), '(');
        add(cast.getSourceFile(), cast.type.getEnd(), `) | ${BRAND}${i}`);
      });
      for (const [d, brands] of slots) {
        const tail = Array.from(brands)
          .sort((a, b) => a - b)
          .map(b => ` | ${BRAND}${b}`)
          .join('');
        if (d.type) {
          add(d.getSourceFile(), d.type.getStart(), '(');
          add(d.getSourceFile(), d.type.getEnd(), `)${tail}`);
        } else {
          const declared = c.checker.typeToString(c.checker.getTypeAtLocation(d.name), d, ts.TypeFormatFlags.NoTruncation);
          add(d.getSourceFile(), d.name.getEnd(), `: (${declared})${tail}`);
        }
      }
      return edits;
    };

    // Check the rewritten files in memory, beside the other texts of the
    // program, again after each widening, until no variable needs it. A
    // probe that still widens after twenty checks stops the test.
    const virtualTexts: Record<string, string> = {};
    for (const sf of c.program.getSourceFiles()) if (isVirtual(sf.fileName)) virtualTexts[path.normalize(sf.fileName)] = sf.text;
    const message = (d: ts.Diagnostic): string => ts.flattenDiagnosticMessageText(d.messageText, ' ');
    const NOT_ASSIGNABLE = 2322;
    const MAX_CHECKS = 20;
    let edits = editsNow();
    let probe: Checked | undefined;
    for (let round = 1; ; round++) {
      edits = editsNow();
      const texts: Record<string, string> = { ...virtualTexts, [virtualFile('Unproven')]: brandsText(assertions.length) };
      for (const sf of files) texts[path.normalize(sf.fileName)] = edited(sf.text, edits.get(sf) ?? []);
      probe = checkProject(texts, c.program, { noErrorTruncation: true });
      let grew = false;
      for (const sf of files) {
        for (const d of probe.program.getSemanticDiagnostics(sourceOf(probe, sf.fileName))) {
          if (d.start === undefined || d.code !== NOT_ASSIGNABLE) continue;
          const brands = brandsNamedIn(message(d));
          if (brands.length > 0 && widen(slotAt(sf, unshifted(edits.get(sf) ?? [], d.start)), brands)) grew = true;
        }
      }
      if (!grew) break;
      if (round === MAX_CHECKS) {
        throw new Error(`static check: the widened probe still widens a variable after ${MAX_CHECKS} checks`);
      }
    }
    const final = probe!;
    const report = (brands: number[]): void => {
      for (const b of brands) found.assertions.add(assertions[b]);
    };
    // The brands in the types of the expressions under a span. A problem
    // such as a return of the wrong type stands on a keyword, not on the
    // value, so when its own span holds no brand the statement around it is
    // read.
    const brandsUnder = (sf: ts.SourceFile, start: number, end: number): number[] => {
      const brands: number[] = [];
      const visit = (n: ts.Node): void => {
        if (n.getEnd() <= start || n.getStart(sf) >= end) return;
        if (n.getStart(sf) >= start && n.getEnd() <= end && ts.isExpression(n)) brands.push(...brandsOf(final.checker.getTypeAtLocation(n)));
        ts.forEachChild(n, visit);
      };
      visit(sf);
      return brands;
    };
    const brandsAround = (sf: ts.SourceFile, pos: number): number[] => {
      const statement = ts.findAncestor(nodeAt(sf, pos), n => ts.isStatement(n) || ts.isVariableDeclaration(n)) ?? sf;
      const brands: number[] = [];
      const visit = (n: ts.Node): void => {
        if (ts.isFunctionLike(n)) return;
        if (ts.isExpression(n)) brands.push(...brandsOf(final.checker.getTypeAtLocation(n)));
        ts.forEachChild(n, visit);
      };
      visit(statement);
      return brands;
    };
    // The assertion that encloses a position, or else the nearest one before
    // it in its file.
    const nearestAssertion = (sf: ts.SourceFile, pos: number): number | undefined => {
      const inFile = assertions.map((cast, i) => ({ cast, i })).filter(({ cast }) => cast.getSourceFile() === sf);
      const enclosing = inFile.filter(({ cast }) => cast.getStart() <= pos && pos < cast.getEnd());
      if (enclosing.length > 0) return enclosing.reduce((x, y) => (y.cast.getStart() > x.cast.getStart() ? y : x)).i;
      const before = inFile.filter(({ cast }) => cast.getEnd() <= pos);
      return before.length > 0 ? before.reduce((x, y) => (y.cast.getEnd() > x.cast.getEnd() ? y : x)).i : undefined;
    };
    const inReached = (sf: ts.SourceFile, pos: number): boolean =>
      Array.from(reached).some(r => r.getSourceFile() === sf && r.getStart() <= pos && pos < r.getEnd());

    // (a) A problem in the reached code that the rewrite brought, such as
    // the asserted value handed to a parameter, a return or a property
    // typed T, or a field of T read off `T | brand` and then used where a
    // typed value is needed. A problem is tied to the brands it names, else
    // to the brands in the types under its span or its statement, else to
    // the nearest assertion that encloses or precedes it.
    for (const sf of files) {
      const list = edits.get(sf) ?? [];
      const written = new Set(c.program.getSemanticDiagnostics(sf).map(d => `${d.start}:${d.code}`));
      const rewritten = sourceOf(final, sf.fileName);
      for (const d of final.program.getSemanticDiagnostics(rewritten)) {
        if (d.start === undefined) continue;
        const at = unshifted(list, d.start);
        if (written.has(`${at}:${d.code}`) || !inReached(sf, at)) continue;
        let brands = brandsNamedIn(message(d));
        if (brands.length === 0) brands = brandsUnder(rewritten, d.start, d.start + (d.length ?? 0));
        if (brands.length === 0) brands = brandsAround(rewritten, d.start);
        const nearest = brands.length === 0 ? nearestAssertion(sf, at) : undefined;
        if (brands.length > 0) report(brands);
        else if (nearest !== undefined) report([nearest]);
        else found.unnamed.push(nodeAt(sf, at));
      }
    }

    // (b) A field read or a destructuring whose receiver type at the read
    // still holds a brand. This is the main detector for reads: the index
    // signature of a brand makes a read of a field of T off `T | brand`
    // give `unknown` with no problem of its own. The compiler's type at the
    // read follows the checks. It keeps a narrowing across a call of a
    // closure that assigns the name; the note lists that as a limit.
    const rewrittenNode = (n: ts.Node): ts.Node => {
      const sf = n.getSourceFile();
      const list = edits.get(sf) ?? [];
      const at = nodeSpanning(sourceOf(final, sf.fileName), shifted(list, n.getStart()), shifted(list, n.getEnd()), n.kind);
      if (!at) throw new Error(`static check: the widened probe has no node for ${n.getText()}`);
      return at;
    };
    for (const n of nodes) {
      const receiver =
        ts.isPropertyAccessExpression(n) || ts.isElementAccessExpression(n)
          ? n.expression
          : ts.isVariableDeclaration(n) && n.initializer && !ts.isIdentifier(n.name)
            ? n.initializer
            : undefined;
      if (!receiver || !files.has(receiver.getSourceFile())) continue;
      report(brandsOf(final.checker.getTypeAtLocation(rewrittenNode(receiver))));
    }
    return found;
  };

  // R1, the widened probe. Each assertion onto a carrying value, other than
  // to `any`, `unknown`, the declared result type or `const`, is rewritten
  // from `x as T` to `x as (T | __Unproven_N)`, with a brand of its own.
  // The compiler checks the rewritten files in memory. A check that proves
  // T at run time takes the brand off: `instanceof`, a type predicate or an
  // `asserts` function. Truthiness, `typeof` and `in` do not.
  const assertions = nodes
    .filter((n): n is ts.AsExpression | ts.TypeAssertion => isCast(n) && isCarrying(n.expression) && !castExempt(n))
    .sort((a, b) => a.getSourceFile().fileName.localeCompare(b.getSourceFile().fileName) || a.getStart() - b.getStart());
  const unproven = readUnproven(assertions);
  for (const n of unproven.assertions) for (const e of erasure(n, 'cast')) onThePath.add(e);
  for (const n of unproven.unnamed) for (const e of erasure(n, 'unproven')) onThePath.add(e);
  // A write through a cast hides the write from the compiler, whatever the
  // cast's type, so it is reported whenever the value written carries.
  for (const n of nodes) {
    if (ts.isBinaryExpression(n) && n.operatorToken.kind === ts.SyntaxKind.EqualsToken && isCast(inner(n.left)) && isCarrying(n.right)) {
      for (const e of erasure(inner(n.left), 'cast')) onThePath.add(e);
    }
  }

  // R2 to R4: a field read or a destructuring of a carrying value.
  const readReport = (receiver: ts.Node): Set<Erasure> => {
    const report = new Set<Erasure>();
    if (!isCarrying(receiver)) return report;
    const type = typeAt(receiver);
    const erased = erasedBy(receiver);
    if (type.flags & ts.TypeFlags.Any) {
      for (const e of erased) report.add(e);
      if (report.size === 0) for (const e of erasure(receiver, 'any read')) report.add(e);
      return report;
    }
    if (erased.size === 0) return report;
    const typeParts = partsOf(type);
    const noShape = typeParts.every(part => isEmptyObject(part) || isRecordLike(part));
    const aMember = typeParts.some(isResultMember);
    if (noShape || aMember) for (const e of erased) report.add(e);
    return report;
  };
  for (const n of nodes) {
    if (ts.isPropertyAccessExpression(n) || ts.isElementAccessExpression(n)) {
      for (const e of readReport(n.expression)) onThePath.add(e);
    }
    if (ts.isVariableDeclaration(n) && n.initializer && !ts.isIdentifier(n.name)) {
      for (const e of readReport(n.initializer)) onThePath.add(e);
    }
  }

  const describe = (e: Erasure): string => {
    const sf = e.node.getSourceFile();
    const line = sf.getLineAndCharacterOfPosition(e.node.getStart()).line + 1;
    return `${path.basename(sf.fileName)}:${line} ${e.why}: ${e.node.getText().replace(/\s+/g, ' ')}`;
  };
  return { methods: Array.from(methods.keys()).sort(), warnings, erased: Array.from(onThePath).map(describe) };
}

// In the product the warning is a `showWarningMessage` call whose message
// holds the words of AC-19.
function isBreakingWarning(c: Checked, inScope: InScope): (call: ts.CallExpression) => boolean {
  const saysIt = (n: ts.Node): boolean =>
    (ts.isStringLiteralLike(n) || ts.isTemplateHead(n)) && n.text.includes('Breaking change detected');
  return call =>
    ts.isPropertyAccessExpression(call.expression) &&
    call.expression.name.text === 'showWarningMessage' &&
    nodesOf(reach(c, [...call.arguments], inScope)).some(saysIt);
}

// One program for the product and the instrument texts, built on first use.
let instruments: Checked | undefined;
const checked = (): Checked => (instruments ??= checkProject(INSTRUMENT_TEXTS));

// The product files of the program: what the project compiles under `src/`.
const isProduct: InScope = sf =>
  !sf.isDeclarationFile && path.normalize(sf.fileName).startsWith(SRC + path.sep) && !isVirtual(sf.fileName);

// The path of the save in the product: from every handler registered with
// onDidSaveTextDocument in the product source, with SpecterClient as the
// client.
let productPath: SavePath | undefined;
function productSavePath(): SavePath {
  if (productPath) return productPath;
  const c = checked();
  const files = c.program.getSourceFiles().filter(isProduct);
  productPath = readSavePath(
    c,
    saveHandlers(files),
    classNamed(c, path.join(SRC, 'client.ts'), 'SpecterClient'),
    isProduct,
    isBreakingWarning(c, isProduct),
  );
  return productPath;
}

/** The names of the comparison methods the product's save handlers reach. */
const comparisonMethodNames = (): string[] => productSavePath().methods;

// A second program, with a probe, a control and a kinds text for each
// comparison method of the product.
let probes: Checked | undefined;
function productProbes(): Checked {
  if (probes) return probes;
  const texts: Record<string, string> = { ...INSTRUMENT_TEXTS };
  for (const method of comparisonMethodNames()) {
    texts[virtualFile(`Probe_${method}`)] = probeText('./client', 'SpecterClient', method);
    texts[virtualFile(`Control_${method}`)] = controlText('./client', 'SpecterClient', method);
    texts[virtualFile(`Kinds_${method}`)] = kindsText('./client', 'SpecterClient', method);
  }
  probes = checkProject(texts, checked().program);
  return probes;
}

// The comparison methods, or a failed test when the save reaches none.
function comparisonMethods(): string[] {
  const methods = comparisonMethodNames();
  expect({ comparisonMethodsTheSaveHandlersReach: methods.length }).not.toEqual({
    comparisonMethodsTheSaveHandlersReach: 0,
  });
  return methods;
}

// @ac AC-115
describe('[spec-vscode/AC-115] the compiler sees the verdict', () => {
  it('the instruments: they find a renamed method, pass typed delegation and casts beside the decision, and catch each way to erase the type on the way to it', () => {
    const c = checked();
    expect(problemsIn(c, 'Clients')).toEqual([]);
    expect(problemsIn(c, 'Handlers')).toEqual([]);

    // A client that gives the verdict from `compareWithHead`, declared with
    // three interfaces.
    expect(readsUndeclaredChangeClass(problemsIn(c, 'RenamedProbe'))).toBe(true);
    expect(problemsIn(c, 'RenamedControl')).toEqual([]);
    expect(kindsIn(c, 'RenamedKinds')).toEqual(KINDS);

    // A client whose result is `any`: the probe type-checks, which is what
    // the product test below refuses.
    expect(problemsIn(c, 'UntypedProbe')).toEqual([]);

    // The registered handlers are found.
    const handlersFile = sourceOf(c, virtualFile('Handlers'));
    const inTexts: InScope = sf => isVirtual(sf.fileName);
    expect(saveHandlers([handlersFile]).map(h => h.getText())).toEqual(['typed', 'doc => typedHelper(doc)']);

    // Each handler on its own, as if it were the one registered. `warn()`
    // is the warning.
    const client = classNamed(c, virtualFile('Clients'), 'RenamedClient');
    const isWarn = (call: ts.CallExpression): boolean => ts.isIdentifier(call.expression) && call.expression.text === 'warn';
    const read = (name: string): { methods: string[]; erased: string[] } => {
      const handler = handlersFile.statements.find(
        (s): s is ts.FunctionDeclaration => ts.isFunctionDeclaration(s) && s.name?.text === name,
      );
      if (!handler) throw new Error(`static check: no handler ${name}`);
      const { methods, erased } = readSavePath(c, [handler], client, inTexts, isWarn);
      return { methods, erased: erased.map(e => e.replace(/^\S+ /, '').replace(/:.*$/, '')) };
    };
    const found = ['compareWithHead'];
    const kept = { methods: found, erased: [] };

    // The type is kept: nothing is reported.
    expect({
      typed: read('typed'),
      typedHelper: read('typedHelper'),
      alias: read('alias'),
      unrelatedCast: read('unrelatedCast'),
    }).toEqual({ typed: kept, typedHelper: kept, alias: kept, unrelatedCast: kept });

    // The type is erased on the way to the decision: each way is reported.
    expect({
      castOnTheCall: read('castOnTheCall'),
      castOnTheValue: read('castOnTheValue'),
      annotated: read('annotated'),
      assigned: read('assigned'),
      untypedHelper: read('untypedHelper'),
      untypedReturn: read('untypedReturn'),
      untypedArrowReturn: read('untypedArrowReturn'),
      untypedCallback: read('untypedCallback'),
      angleCast: read('angleCast'),
      untypedConstructor: read('untypedConstructor'),
      assignedToParameter: read('assignedToParameter'),
    }).toEqual({
      castOnTheCall: { methods: found, erased: ['cast'] },
      castOnTheValue: { methods: found, erased: ['cast', 'cast'] },
      annotated: { methods: found, erased: ['untyped variable'] },
      assigned: { methods: found, erased: ['untyped variable'] },
      untypedHelper: { methods: found, erased: ['untyped parameter'] },
      untypedReturn: { methods: found, erased: ['untyped return'] },
      untypedArrowReturn: { methods: found, erased: ['untyped return'] },
      untypedCallback: { methods: found, erased: ['untyped parameter'] },
      angleCast: { methods: found, erased: ['cast'] },
      untypedConstructor: { methods: found, erased: ['untyped parameter'] },
      assignedToParameter: { methods: found, erased: ['untyped variable'] },
    });

    // The same through an alias for `any`, through a guard that returns
    // before the warning, through a value worked out from the result,
    // through a helper that shows the warning itself, and through a cast
    // inside a helper whose result feeds the decision.
    expect({
      aliasCast: read('aliasCast'),
      guardedByReturn: read('guardedByReturn'),
      derivedDecision: read('derivedDecision'),
      helperWarns: read('helperWarns'),
      castInHelper: read('castInHelper'),
      castInArrowHelper: read('castInArrowHelper'),
    }).toEqual({
      aliasCast: { methods: found, erased: ['cast'] },
      guardedByReturn: { methods: found, erased: ['untyped variable'] },
      derivedDecision: { methods: found, erased: ['untyped parameter'] },
      helperWarns: { methods: found, erased: ['untyped parameter'] },
      castInHelper: { methods: found, erased: ['cast', 'cast'] },
      castInArrowHelper: { methods: found, erased: ['cast'] },
    });

    // The same for a value read from the result, `kind`, cast on its own or
    // after a destructuring. And a cast that reaches the decision only
    // through control flow: a helper that returns `true` or `false`, and a
    // flag set in a branch.
    expect({
      kindCast: read('kindCast'),
      kindDestructured: read('kindDestructured'),
      helperReturnsLiteral: read('helperReturnsLiteral'),
      flagSet: read('flagSet'),
    }).toEqual({
      kindCast: { methods: found, erased: ['cast'] },
      kindDestructured: { methods: found, erased: ['cast'] },
      helperReturnsLiteral: { methods: found, erased: ['cast'] },
      flagSet: { methods: found, erased: ['cast'] },
    });

    // A cast that only hands the whole result on to be written down, beside
    // a typed decision, is not on the way to the decision and reads no
    // field.
    expect({
      serializedAfter: read('serializedAfter'),
      serializedBefore: read('serializedBefore'),
      narrowedBeforeTheRead: read('narrowedBeforeTheRead'),
      narrowedDestructuring: read('narrowedDestructuring'),
      narrowedAlias: read('narrowedAlias'),
      guardedField: read('guardedField'),
      aliasAndInCheck: read('aliasAndInCheck'),
      guardedCode: read('guardedCode'),
      letAlias: read('letAlias'),
      annotatedAlias: read('annotatedAlias'),
      assignmentGuarded: read('assignmentGuarded'),
      guardedElsePlain: read('guardedElsePlain'),
      guardAfterAssertedAssignment: read('guardAfterAssertedAssignment'),
      assignmentInTheGuard: read('assignmentInTheGuard'),
      forLoopIncrementor: read('forLoopIncrementor'),
      assignmentThatReturns: read('assignmentThatReturns'),
      checkAfterAConstAssertion: read('checkAfterAConstAssertion'),
      patternDefaultReadsTheAlias: read('patternDefaultReadsTheAlias'),
      closureUnderTheGuard: read('closureUnderTheGuard'),
      assertsGuard: read('assertsGuard'),
      destructuredKindCast: read('destructuredKindCast'),
      destructuredFieldCastAfterNarrowing: read('destructuredFieldCastAfterNarrowing'),
      destructuredCallbackParameterCast: read('destructuredCallbackParameterCast'),
      forInKeyCast: read('forInKeyCast'),
      tupleSiblingCast: read('tupleSiblingCast'),
      sharedGenericHelper: read('sharedGenericHelper'),
      siblingAnyField: read('siblingAnyField'),
      siblingAnyFieldDestructured: read('siblingAnyFieldDestructured'),
      genericUtilityCast: read('genericUtilityCast'),
      normalizeIdiom: read('normalizeIdiom'),
      switchOnTrue: read('switchOnTrue'),
      switchOnTypeof: read('switchOnTypeof'),
      earlyExitByIfElse: read('earlyExitByIfElse'),
      memberOfAProvenInstance: read('memberOfAProvenInstance'),
      sameProvenNameOnBothBranches: read('sameProvenNameOnBothBranches'),
      serializedObjectAfter: read('serializedObjectAfter'),
      checkAfterAnAnnotatedConstAssertion: read('checkAfterAnAnnotatedConstAssertion'),
      checkAfterAnAliasOfTheAssertion: read('checkAfterAnAliasOfTheAssertion'),
      checkAfterAnUnannotatedAssignment: read('checkAfterAnUnannotatedAssignment'),
      predicateAfterAnAssertion: read('predicateAfterAnAssertion'),
      assertsAfterAnAssertion: read('assertsAfterAnAssertion'),
      closureAssignsBeforeTheRead: read('closureAssignsBeforeTheRead'),
      closureDefinedBeforeTheGuard: read('closureDefinedBeforeTheGuard'),
      checkAfterANullishAssignment: read('checkAfterANullishAssignment'),
      checkAfterAnOrAssignment: read('checkAfterAnOrAssignment'),
      checkInTheClosureThatAssigns: read('checkInTheClosureThatAssigns'),
      upcastToAnEquivalentType: read('upcastToAnEquivalentType'),
      upcastToReadonly: read('upcastToReadonly'),
      upcastWithUndefined: read('upcastWithUndefined'),
      assertedFromAnyVariableAndChecked: read('assertedFromAnyVariableAndChecked'),
      anyInsideAnArrayChecked: read('anyInsideAnArrayChecked'),
      anyInsideAnObjectChecked: read('anyInsideAnObjectChecked'),
      anyInsideAnArray: read('anyInsideAnArray'),
      anyInsideAnObject: read('anyInsideAnObject'),
    }).toEqual({
      serializedAfter: kept,
      serializedBefore: kept,
      narrowedBeforeTheRead: kept,
      narrowedDestructuring: kept,
      narrowedAlias: kept,
      guardedField: kept,
      aliasAndInCheck: kept,
      guardedCode: kept,
      letAlias: kept,
      annotatedAlias: kept,
      assignmentGuarded: kept,
      guardedElsePlain: kept,
      guardAfterAssertedAssignment: kept,
      assignmentInTheGuard: kept,
      forLoopIncrementor: kept,
      assignmentThatReturns: kept,
      checkAfterAConstAssertion: kept,
      patternDefaultReadsTheAlias: kept,
      closureUnderTheGuard: kept,
      assertsGuard: kept,
      destructuredKindCast: kept,
      destructuredFieldCastAfterNarrowing: kept,
      destructuredCallbackParameterCast: kept,
      forInKeyCast: kept,
      tupleSiblingCast: kept,
      sharedGenericHelper: kept,
      siblingAnyField: kept,
      siblingAnyFieldDestructured: kept,
      genericUtilityCast: kept,
      normalizeIdiom: kept,
      switchOnTrue: kept,
      switchOnTypeof: kept,
      earlyExitByIfElse: kept,
      memberOfAProvenInstance: kept,
      sameProvenNameOnBothBranches: kept,
      serializedObjectAfter: kept,
      checkAfterAnAnnotatedConstAssertion: kept,
      checkAfterAnAliasOfTheAssertion: kept,
      checkAfterAnUnannotatedAssignment: kept,
      predicateAfterAnAssertion: kept,
      assertsAfterAnAssertion: kept,
      closureAssignsBeforeTheRead: kept,
      closureDefinedBeforeTheGuard: kept,
      checkAfterANullishAssignment: kept,
      checkAfterAnOrAssignment: kept,
      checkInTheClosureThatAssigns: kept,
      upcastToAnEquivalentType: kept,
      upcastToReadonly: kept,
      upcastWithUndefined: kept,
      assertedFromAnyVariableAndChecked: kept,
      anyInsideAnArrayChecked: kept,
      anyInsideAnObjectChecked: kept,
      anyInsideAnArray: kept,
      anyInsideAnObject: kept,
    });

    // A parameter declared `unknown` still carries the result to the
    // decision: a helper whose return feeds it is followed.
    expect(read('unknownParameterDecides')).toEqual({ methods: found, erased: ['untyped parameter', 'cast'] });

    // A field read off the untyped result is reported, though it only
    // writes the field down: C-40 forbids reading a field off an untyped
    // value.
    expect({
      untypedRead: read('untypedRead'),
      untypedReadThroughVariable: read('untypedReadThroughVariable'),
      castAgainThroughVariable: read('castAgainThroughVariable'),
      helperResultRead: read('helperResultRead'),
      unknownParameterRead: read('unknownParameterRead'),
      inCheckRead: read('inCheckRead'),
      assertedAsResultType: read('assertedAsResultType'),
      inCheckOnAMissingField: read('inCheckOnAMissingField'),
      inCheckThroughAlias: read('inCheckThroughAlias'),
      inCheckAfterNarrowingOnKind: read('inCheckAfterNarrowingOnKind'),
      shapeAfterNarrowingOnKind: read('shapeAfterNarrowingOnKind'),
      unionAssertedThenIn: read('unionAssertedThenIn'),
      letAliasReassigned: read('letAliasReassigned'),
      indexSignatureGuard: read('indexSignatureGuard'),
      brandedMemberGuard: read('brandedMemberGuard'),
      assertedSlot: read('assertedSlot'),
      assignmentOnly: read('assignmentOnly'),
      assignmentOnTwoPaths: read('assignmentOnTwoPaths'),
      truthyAfterAssertedAssignment: read('truthyAfterAssertedAssignment'),
      guardThenAssertedAssignment: read('guardThenAssertedAssignment'),
      negatedGuard: read('negatedGuard'),
      typeofObjectGuard: read('typeofObjectGuard'),
      orGuard: read('orGuard'),
      predicateOnAnother: read('predicateOnAnother'),
      doWhileGuard: read('doWhileGuard'),
      loopAssignmentAfterTheRead: read('loopAssignmentAfterTheRead'),
      varDeclaredTwice: read('varDeclaredTwice'),
      castTargetAssignment: read('castTargetAssignment'),
      shorthandAssignment: read('shorthandAssignment'),
      ternarySource: read('ternarySource'),
      returnThatCanBeSkipped: read('returnThatCanBeSkipped'),
      throwThatIsCaught: read('throwThatIsCaught'),
      varDeclaredAgainInTheGuard: read('varDeclaredAgainInTheGuard'),
      hoistedFunctionBeforeTheGuard: read('hoistedFunctionBeforeTheGuard'),
      passThroughHelper: read('passThroughHelper'),
      destructuredFromALiteral: read('destructuredFromALiteral'),
      returnInATryThatCatches: read('returnInATryThatCatches'),
      truthyAfterAnAssertion: read('truthyAfterAnAssertion'),
      assertionToATypedParameter: read('assertionToATypedParameter'),
      assertionToATypedReturn: read('assertionToATypedReturn'),
      inCheckAfterAnAssertion: read('inCheckAfterAnAssertion'),
      assertionToAFunctionType: read('assertionToAFunctionType'),
      assertedThroughAny: read('assertedThroughAny'),
      assertedFromAnyVariable: read('assertedFromAnyVariable'),
    }).toEqual({
      untypedRead: { methods: found, erased: ['cast'] },
      untypedReadThroughVariable: { methods: found, erased: ['untyped variable'] },
      castAgainThroughVariable: { methods: found, erased: ['cast'] },
      helperResultRead: { methods: found, erased: ['cast'] },
      unknownParameterRead: { methods: found, erased: ['cast'] },
      inCheckRead: { methods: found, erased: ['untyped variable'] },
      assertedAsResultType: { methods: found, erased: ['cast', 'cast'] },
      inCheckOnAMissingField: { methods: found, erased: ['untyped variable'] },
      inCheckThroughAlias: { methods: found, erased: ['untyped variable'] },
      inCheckAfterNarrowingOnKind: { methods: found, erased: ['untyped variable'] },
      shapeAfterNarrowingOnKind: { methods: found, erased: ['cast'] },
      unionAssertedThenIn: { methods: found, erased: ['cast', 'cast'] },
      letAliasReassigned: { methods: found, erased: ['cast'] },
      indexSignatureGuard: { methods: found, erased: ['untyped parameter'] },
      brandedMemberGuard: { methods: found, erased: ['untyped parameter'] },
      assertedSlot: { methods: found, erased: ['cast'] },
      assignmentOnly: { methods: found, erased: ['cast'] },
      assignmentOnTwoPaths: { methods: found, erased: ['cast'] },
      truthyAfterAssertedAssignment: { methods: found, erased: ['cast'] },
      guardThenAssertedAssignment: { methods: found, erased: ['cast'] },
      negatedGuard: { methods: found, erased: ['cast'] },
      typeofObjectGuard: { methods: found, erased: ['cast'] },
      orGuard: { methods: found, erased: ['cast'] },
      predicateOnAnother: { methods: found, erased: ['cast'] },
      doWhileGuard: { methods: found, erased: ['cast'] },
      loopAssignmentAfterTheRead: { methods: found, erased: ['cast'] },
      varDeclaredTwice: { methods: found, erased: ['cast'] },
      castTargetAssignment: { methods: found, erased: ['cast'] },
      shorthandAssignment: { methods: found, erased: ['cast'] },
      ternarySource: { methods: found, erased: ['cast'] },
      returnThatCanBeSkipped: { methods: found, erased: ['cast'] },
      throwThatIsCaught: { methods: found, erased: ['cast'] },
      varDeclaredAgainInTheGuard: { methods: found, erased: ['cast', 'cast'] },
      hoistedFunctionBeforeTheGuard: { methods: found, erased: ['cast'] },
      passThroughHelper: { methods: found, erased: ['cast'] },
      destructuredFromALiteral: { methods: found, erased: ['cast', 'cast'] },
      returnInATryThatCatches: { methods: found, erased: ['cast'] },
      truthyAfterAnAssertion: { methods: found, erased: ['cast'] },
      assertionToATypedParameter: { methods: found, erased: ['cast'] },
      assertionToATypedReturn: { methods: found, erased: ['cast'] },
      inCheckAfterAnAssertion: { methods: found, erased: ['cast'] },
      assertionToAFunctionType: { methods: found, erased: ['cast'] },
      assertedThroughAny: { methods: found, erased: ['cast'] },
      assertedFromAnyVariable: { methods: found, erased: ['cast'] },
    });

    // A handler that reads the text method reaches no comparison method,
    // though the client has a typed one.
    expect(read('unusedTypedMethod')).toEqual({ methods: [], erased: [] });
  });

  it('the save handlers reach a client method that runs `diff --exit-code`', () => {
    // A typed method that the registered save does not use is not found.
    comparisonMethods();
  });

  it('probe: reading `.changeClass` off the resolved result of that method does not type-check', () => {
    for (const method of comparisonMethods()) {
      const problems = problemsIn(productProbes(), `Probe_${method}`);

      expect({ method, problems, readsUndeclaredChangeClass: readsUndeclaredChangeClass(problems) }).toEqual({
        method,
        problems,
        readsUndeclaredChangeClass: true,
      });
    }
  });

  it('control: reading `.kind`, and `.exitCode` and `.reason` after narrowing on `no-verdict`, type-checks', () => {
    for (const method of comparisonMethods()) {
      expect({ method, problems: problemsIn(productProbes(), `Control_${method}`) }).toEqual({ method, problems: [] });
    }
  });

  it('the kinds of the result are exactly breaking, not-breaking and no-verdict', () => {
    for (const method of comparisonMethods()) {
      expect({ method, kinds: kindsIn(productProbes(), `Kinds_${method}`) }).toEqual({ method, kinds: KINDS });
    }
  });

  it('scan: the comparison result keeps its type from the client to the decision to warn', () => {
    comparisonMethods();

    // The scan needs the warning call to know where the decision is.
    expect({ warningCallsOnTheSavePath: productSavePath().warnings }).not.toEqual({ warningCallsOnTheSavePath: 0 });
    expect(productSavePath().erased).toEqual([]);
  });
});
