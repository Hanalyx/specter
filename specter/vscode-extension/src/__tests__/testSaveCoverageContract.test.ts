// @spec spec-vscode
//
// The test save contract: spec-vscode C-39, AC-104 to AC-111.
//
// Every test runs the real activate() against the stand-ins of
// specIndexHarness.ts: the host is a stand-in for the `vscode` module, the CLI
// is a stand-in for child_process.execFile, and the disk is an in-memory
// tree laid over `fs`. A save goes to the save handlers activation
// registered. Reports reach the product through the real client.
//
// No test calls a product helper, and no test hands the product a report or
// a verdict. The tests read four things: the CLI requests that started after
// a save, the stored report through the registered constraint hover, the
// notifications, and what the host recorded for the Output channel, the
// status bar, the Coverage tree and a visible editor.
//
// Every test runs on a simulated clock, and every wait moves that clock. So
// a product may request its refresh at once or from a timer, and may keep
// the 60 second rule by reading a clock or by a timer. The timer functions
// of the `timers` and `timers/promises` modules run on the same clock. See
// "Time" below.
//
// testSaveFixtures.ts holds the workspaces and reports.
// TEST-SAVE-INTERFACE.md says what the stand-ins recognize and what each
// test does.

import { coverageDocument, MANIFEST_TEXT, parseDocument } from './specIndexHarness';
import type { CliRequest, TreeRow, TreeViewRecord, World } from './specIndexHarness';
import { allFiles } from './hoverFixtures';
import type { HoverWorkspace } from './hoverFixtures';
import {
  ANNOTATED,
  AUTH_FILE,
  BEHIND_BUILD_LATER,
  BEHIND_BUILD_START,
  BEHIND_BUILD_TRIGGERED,
  COMMENTED_MANIFEST_TEXT,
  FOLDER_A,
  FOLDER_A_UNANNOTATED,
  FOLDER_B,
  GLOB_COVERED,
  GLOB_START,
  HALF,
  HELPER_ANNOTATED,
  HALF_THEN_B_COVERS,
  HALF_THEN_B_SELECTS,
  HALF_THEN_HELPER_ANNOTATED,
  HELPER_PLAIN,
  HELPER_STRINGS,
  INVALID_MANIFEST_TEXT,
  LATER_ONLY_SAVED,
  LATER_ONLY_START,
  manifestRefusal,
  NOTES_MD,
  NOTES_MD_START,
  PAYMENTS_BOTH_EDITED,
  PAYMENTS_FILE,
  PAYMENTS_FIRST,
  PLAIN,
  PLAIN_EDITED,
  TIERS_AUTH_DROPPED,
  TIERS_BOTH,
  TIERS_BOTH_DROPPED,
  TWO_AUTH_DROPPED,
  TWO_BOTH_DROPPED,
  TWO_PASSING,
  TWO_PAYMENTS_DROPPED,
  TWO_PAYMENTS_HALF,
  TWO_PAYMENTS_HALF_EDITED,
  UNANNOTATED,
} from './testSaveFixtures';

jest.mock('vscode', () => require('./specIndexHarness').createVscodeStandIn(), { virtual: true });
jest.mock('child_process', () =>
  require('./specIndexHarness').createChildProcessStandIn(jest.requireActual('child_process')),
);
jest.mock('fs', () => require('./specIndexHarness').createFsOverlay(jest.requireActual('fs')));
jest.mock('../binaryDiscovery', () => ({
  ...jest.requireActual('../binaryDiscovery'),
  planBinaryResolution: jest.fn(),
}));
// A product that takes its timer functions from a module gets the same
// simulated clock as one that uses the global ones.
jest.mock('timers', () => require('./specIndexHarness').createTimersStandIn(jest.requireActual('timers')));
jest.mock('node:timers', () => require('./specIndexHarness').createTimersStandIn(jest.requireActual('timers')));
jest.mock('timers/promises', () =>
  require('./specIndexHarness').createTimersPromisesStandIn(jest.requireActual('timers/promises')),
);
jest.mock('node:timers/promises', () =>
  require('./specIndexHarness').createTimersPromisesStandIn(jest.requireActual('timers/promises')),
);

interface Loaded extends World {
  activate(): Promise<void>;
  deactivate(): void;
}

// ---------------------------------------------------------------------------
// Time
// ---------------------------------------------------------------------------

// Jest replaces the clocks the product can read (Date, performance.now() and
// process.hrtime) and the timers it can set (setTimeout and setInterval).
// setImmediate, process.nextTick and promises stay real, because the
// stand-ins answer on real turns of the event loop. Simulated time stands
// still except where a test moves it, and a timer fires when the simulated
// time reaches it.
//
// The tests wait in three ways:
//
//   waitFor   for something a test expects, such as a held run. It ends when
//             the thing has happened. The watchdog below only stops a test
//             that would never end.
//   silence   until the product has done nothing for SILENCE_MS. This is
//             how a test decides that nothing more will happen: a count is
//             read, and a missing run or message is asserted, only after it.
//   pass      a fixed stretch of simulated time, while a test holds a run.
//
// C-39 sets no deadline for a refresh. SILENCE_MS is how long the tests look
// before they say that nothing happened. A refresh may start any time before
// the product has been silent that long, and may then take as long as it
// needs.

/** The silence after which the tests take the product to be done. */
const SILENCE_MS = 5000;
/** A wait moves the clock in steps of this size and lets the product run after each. */
const STEP_MS = 100;
/** The simulated time after which a wait gives up, so that no test hangs. */
const WATCHDOG_MS = 60_000;

const CLOCK_START = Date.UTC(2026, 0, 1);

/** Simulated milliseconds since the clock of this test was installed. */
let elapsedMs = 0;

function installClock(): void {
  jest.useFakeTimers({
    doNotFake: ['nextTick', 'queueMicrotask', 'setImmediate', 'clearImmediate'],
    now: CLOCK_START,
  });
  elapsedMs = 0;
}

function tick(ms: number): void {
  jest.advanceTimersByTime(ms);
  elapsedMs += ms;
}

// What the tests start and do not await: the save handlers, a command, a
// folder change, activation. The product may finish them at once or after
// simulated time has passed. A rejection fails the test at its next wait.
let rejections: unknown[] = [];

function background(work: Promise<unknown>): void {
  void work.catch(reason => {
    rejections.push(reason);
  });
}

function failOnRejection(): void {
  if (rejections.length === 0) return;
  const [first] = rejections;
  rejections = [];
  throw first;
}

// After each step of the clock the test waits until no CLI answer is on its
// way and no new CLI request has come for ten turns of the event loop, so
// promises, timer callbacks and CLI answers all get their turn.
async function step(w: Loaded): Promise<void> {
  tick(STEP_MS);
  await w.settle();
}

// Let a fixed stretch of simulated time pass.
async function pass(w: Loaded, ms: number = SILENCE_MS): Promise<void> {
  await w.settle();
  for (let spent = 0; spent < ms; spent += STEP_MS) await step(w);
  failOnRejection();
}

// Wait for something the test expects. Returns whether it happened before
// the watchdog ended the wait.
async function waitFor(w: Loaded, happened: () => boolean): Promise<boolean> {
  await w.settle(happened);
  for (let spent = 0; spent < WATCHDOG_MS && !happened(); spent += STEP_MS) {
    tick(STEP_MS);
    await w.settle(happened);
  }
  failOnRejection();
  return happened();
}

// Everything the stand-ins record that shows the product at work.
function activity(w: Loaded): string {
  return [
    w.cli.requests.length,
    w.cli.requests.filter(r => r.state === 'answered').length,
    w.files.readAttempts.length,
    w.host.notifications.length,
    w.host.outputLines.length,
    w.host.treeViews.reduce((n, view) => n + view.invalidations.length, 0),
  ].join(' ');
}

// Wait until the product has been silent for SILENCE_MS of simulated time:
// through that whole time no CLI request started or was answered, no file
// was read, nothing was shown or logged, no tree event came, and no CLI
// request was open or held. So no coverage run and no index build is in
// flight, and work the product put off has had SILENCE_MS to start.
async function silence(w: Loaded): Promise<void> {
  await w.settle();
  let last = activity(w);
  let silent = 0;
  for (let spent = 0; silent < SILENCE_MS; spent += STEP_MS) {
    if (spent >= WATCHDOG_MS) throw new Error('the product did not go silent in 60 simulated seconds');
    await step(w);
    const now = activity(w);
    const busy = w.cli.requests.some(r => r.state !== 'answered');
    silent = now === last && !busy ? silent + STEP_MS : 0;
    last = now;
  }
  failOnRejection();
}

// Move the simulated clock, in one jump, to this many seconds after it was
// installed. Timers due on the way fire in order. When the product only
// just went silent, the clock can already be past that time. It then stays
// where it is, so what follows happens up to SILENCE_MS late and never early.
async function clockTo(w: Loaded, seconds: number): Promise<void> {
  const ms = Math.round(seconds * 1000) - elapsedMs;
  if (ms < -SILENCE_MS) throw new Error(`the clock is far past ${seconds}s: the product was not silent in time`);
  if (ms > 0) tick(ms);
  await w.settle();
  failOnRejection();
}

// ---------------------------------------------------------------------------
// Loading and activation
// ---------------------------------------------------------------------------

let current: Loaded | undefined;

// A fresh copy of the extension and of the stand-ins, as in
// specIndexContract.test.ts. The clock is installed before the extension
// module is loaded.
function load(): Loaded {
  installClock();
  rejections = [];
  jest.resetModules();
  const harness = require('./specIndexHarness');
  const discovery = require('../binaryDiscovery');
  const pkg = require('../../package.json');
  const w: World = harness.world;
  discovery.planBinaryResolution.mockReturnValue({
    resolved: w.binaryPath,
    source: 'path',
    download: null,
    skipped: [],
    writes: [],
  });
  const extension = require('../extension');
  const loaded: Loaded = Object.assign(w, {
    activate: () => extension.activate(w.host.context(pkg)) as Promise<void>,
    deactivate: () => extension.deactivate() as void,
  });
  current = loaded;
  // From here to the end of the test, a test thread that stops turning its
  // event loop is ended by the watchdog of the harness.
  harness.armHangWatchdog(expect.getState().currentTestName ?? 'a test save contract test');
  return loaded;
}

// Arrange the files and the CLI scripts, open the folders, run activate().
// The checks at the end separate a broken setup from a broken product.
async function activateIn(folders: string[], arrange: (w: Loaded) => void): Promise<Loaded> {
  const w = load();
  arrange(w);
  w.host.setWorkspaceFolders(folders);
  background(w.activate());
  await silence(w);

  expect(w.host.messages.error).toEqual([]);
  expect(w.host.providers.hover.length).toBeGreaterThan(0);
  expect(w.host.listeners.save.length).toBeGreaterThan(0);
  for (const cwd of w.cli.coverageDirectories()) {
    expect(w.cli.requestsFor('coverage', { cwd }).length).toBeGreaterThan(0);
  }
  return w;
}

afterEach(async () => {
  const w = current;
  current = undefined;
  try {
    if (!w) return;
    // A product that is still starting CLI calls when the test ends is given
    // the turns to go quiet. One that never does runs into the cap of the
    // stand-in, which holds its next call for good.
    let wentQuiet = true;
    try {
      await w.settle();
    } catch {
      wentQuiet = false;
    }
    // C-39 owes one attempt for a qualifying save and no further run.
    expect({ runaway: w.cli.runaway }).toEqual({ runaway: null });
    expect({ theProductWentQuiet: wentQuiet }).toEqual({ theProductWentQuiet: true });
    // Reached only for a product that went quiet. Deactivation cancels what
    // is outstanding, and a product that retries a canceled call without a
    // pause would then loop without ever reaching the stand-in again.
    w.deactivate();
    // A request with no script is a test or product defect, never an empty
    // answer. A `parse` of a test file or of the manifest is such a request.
    // Two live requests in one directory break C-04.
    expect(w.cli.unexpected).toEqual([]);
    expect(w.cli.overlaps).toEqual([]);
    expect(rejections).toEqual([]);
  } finally {
    jest.useRealTimers();
    require('./specIndexHarness').disarmHangWatchdog();
  }
});

afterAll(() => {
  require('./specIndexHarness').stopHangWatchdog();
});

// Write a workspace under `cwd`, the directory its CLI runs in: every file,
// a parse answer for each spec file, and the coverage report.
function materialize(w: Loaded, cwd: string, ws: HoverWorkspace): void {
  for (const [rel, text] of Object.entries(allFiles(ws))) w.files.write(`${cwd}/${rel}`, text);
  for (const [rel, spec] of Object.entries(ws.specs)) {
    w.cli.parseReturns(`${cwd}/${rel}`, parseDocument(`${cwd}/${rel}`, spec));
  }
  w.cli.coverageReturns(cwd, coverageDocument(ws.report));
}

// The folder moves to the state `next`. The named files get that state's
// text on disk, and from now on a coverage run in `cwd` returns that state's
// report. No handler runs: the caller saves, or leaves it an outside change.
function moveTo(w: Loaded, cwd: string, next: HoverWorkspace, ...changed: string[]): void {
  const files = allFiles(next);
  for (const rel of changed) w.files.write(`${cwd}/${rel}`, files[rel]);
  w.cli.coverageReturns(cwd, coverageDocument(next.report));
}

// ---------------------------------------------------------------------------
// Saving and reading results
// ---------------------------------------------------------------------------

/** A point in time: how much the stand-ins had recorded when it was taken. */
interface Mark {
  requests: number;
  notifications: number;
  output: number;
}

const mark = (w: Loaded): Mark => ({
  requests: w.cli.requests.length,
  notifications: w.host.notifications.length,
  output: w.host.outputLines.length,
});

// One editor save of a file whose new text is already on the in-memory disk.
// Every registered save handler is called. The test does not wait for the
// promises they return: it waits until the product is silent. The mark was
// taken before the save, so the readers below see only what happened from
// the save until then.
async function save(w: Loaded, file: string): Promise<Mark> {
  const before = mark(w);
  background(w.host.save(file));
  await silence(w);
  return before;
}

// CLI requests that started after the mark. A queued call starts when the
// client runs the process, so a call requested before the mark and started
// after it is listed.
function started(
  w: Loaded,
  since: Mark,
  command: CliRequest['command'],
  where: { cwd?: string; file?: string } = {},
): CliRequest[] {
  return w.cli.requests
    .slice(since.requests)
    .filter(
      r =>
        r.command === command &&
        (where.cwd === undefined || r.cwd === where.cwd) &&
        (where.file === undefined || r.file === where.file),
    );
}

const coverageCalls = (w: Loaded, since: Mark, cwd?: string): number => started(w, since, 'coverage', { cwd }).length;

const unanswered = (w: Loaded, cwd: string): CliRequest[] =>
  w.cli.requests.filter(r => r.cwd === cwd && r.state !== 'answered');

interface Shown {
  call: 'showInformationMessage' | 'showWarningMessage' | 'showErrorMessage';
  message: string;
  modal: boolean;
}

const CALL: Record<string, Shown['call']> = {
  information: 'showInformationMessage',
  warning: 'showWarningMessage',
  error: 'showErrorMessage',
};

// Every notification of any kind shown after the mark, in order.
function shown(w: Loaded, since: Mark): Shown[] {
  return w.host.notifications.slice(since.notifications).map(n => ({
    call: CALL[n.kind],
    message: n.message,
    modal: n.rest.some(a => typeof a === 'object' && a !== null && (a as { modal?: unknown }).modal === true),
  }));
}

/** The one notification a threshold drop gives: an information message, not modal. */
const dropMessage = (specID: string, tier: number): Shown => ({
  call: 'showInformationMessage',
  message: `Specter: ${specID} dropped below threshold (T${tier}).`,
  modal: false,
});

const outputSince = (w: Loaded, since: Mark): string[] => w.host.outputLines.slice(since.output);

/** The words of the Output line AC-59 defines for a coverage run with no document. */
const COVERAGE_FAILURE = 'coverage failed for';

// The lines of the hover on the constraint ID of the `id: C-01` line of a
// spec file, through the registered providers. No hover gives no lines.
async function constraintLines(w: Loaded, file: string): Promise<string[]> {
  const text = await w.host.hoverText(file, w.host.locate(file, 'id: C-01', { offset: 5 }));
  return text === undefined ? [] : text.split('\n');
}

const line = (ac: string, verdict: string): string => `  - ${ac} (${verdict})`;

// ---------------------------------------------------------------------------
// One-folder workspace
// ---------------------------------------------------------------------------

const ROOT = '/work/project';
const at = (rel: string): string => `${ROOT}/${rel}`;
const SPEC_FILE = at(PAYMENTS_FILE);
const A_TEST = at('a.test.ts');

const COVERAGE_VIEW = 'specterCoverage';

// The rows of a tree that name a.test.ts of the one-folder workspace.
const namesTheTestFile = (rows: TreeRow[]): TreeRow[] =>
  rows.filter(r => r.label === 'a.test.ts' || r.resourcePath === A_TEST || (r.tooltip ?? '').includes('a.test.ts'));

function activateProject(ws: HoverWorkspace, more: (w: Loaded) => void = () => undefined): Promise<Loaded> {
  return activateIn([ROOT], w => {
    materialize(w, ROOT, ws);
    more(w);
  });
}

// A spec file save runs coverage today (AC-55) and shows the message for a
// spec that is below its threshold (AC-18). Tests of a save that must start
// no run, or show no message, use it as the case where the run and the
// message do appear.
async function specSaveControl(w: Loaded, cwd: string, specFile: string, specID: string, tier: number): Promise<void> {
  const control = await save(w, specFile);
  expect({ controlSpecSaveCoverageCalls: coverageCalls(w, control, cwd) }).toEqual({ controlSpecSaveCoverageCalls: 1 });
  expect(shown(w, control)).toEqual([dropMessage(specID, tier)]);
}

// @ac AC-104
describe('[spec-vscode/AC-104] a save that removes the last annotation of a test file refreshes coverage once and reports the drop', () => {
  // a.test.ts is open in a visible editor and is saved with its three
  // annotation lines removed. The run the save starts returns 0 percent.
  async function saveWithoutAnnotations() {
    const w = await activateProject(ANNOTATED);
    const editor = w.host.showEditor(A_TEST);
    const hoverBefore = await constraintLines(w, SPEC_FILE);
    const decorationsBefore = editor.decorations.length;

    moveTo(w, ROOT, UNANNOTATED, 'a.test.ts');
    const saved = await save(w, A_TEST);

    return { w, editor, hoverBefore, decorationsBefore, saved };
  }

  it('the save starts exactly one coverage run for the owning folder', async () => {
    const { w, saved } = await saveWithoutAnnotations();

    expect({ coverageCallsForTheSave: coverageCalls(w, saved, ROOT) }).toEqual({ coverageCallsForTheSave: 1 });
  });

  it('the constraint hover reads covered before the save and uncovered after the refresh', async () => {
    const { w, hoverBefore } = await saveWithoutAnnotations();

    expect(hoverBefore).toContain(line('AC-01', 'covered'));
    const after = await constraintLines(w, SPEC_FILE);
    expect(after).toContain(line('AC-01', 'uncovered'));
    expect(after).toContain(line('AC-02', 'uncovered'));
  });

  it('the saved file is not parsed or checked, and the index build parses the spec file once', async () => {
    const { w, saved } = await saveWithoutAnnotations();

    expect({
      parseCallsForTheSavedFile: started(w, saved, 'parse', { file: A_TEST }).length,
      checkCallsForTheSave: started(w, saved, 'check').length,
      indexParseCallsForTheSpecFile: started(w, saved, 'parse', { file: SPEC_FILE }).length,
    }).toEqual({
      parseCallsForTheSavedFile: 0,
      checkCallsForTheSave: 0,
      indexParseCallsForTheSpecFile: 1,
    });

    // A spec file save does run check, so the count above can see one.
    const specSave = await save(w, SPEC_FILE);
    expect(started(w, specSave, 'check')).toHaveLength(1);
  });

  it('showInformationMessage names the spec that dropped, once', async () => {
    const { w, saved } = await saveWithoutAnnotations();

    expect(shown(w, saved)).toEqual([dropMessage('payments', 2)]);
  });

  it('the drift scan still sets decorations on the editor of the saved file', async () => {
    const { w, editor, decorationsBefore } = await saveWithoutAnnotations();

    // Nothing was set before the save, so every call below came from it.
    expect(decorationsBefore).toBe(0);
    expect(editor.decorations.length).toBeGreaterThan(0);
    // The decoration type is one the extension created.
    expect(w.host.decorationTypes.length).toBeGreaterThan(0);
    for (const call of editor.decorations) expect(w.host.decorationTypes).toContain(call.type);
  });

  // The sidebar of C-39. A view that is open reads the tree once, when it
  // is shown. After that it reads again only what the provider invalidates
  // through onDidChangeTreeData, and it reads when the event arrives. So an
  // event that comes before the new report is stored leaves the old rows in
  // the view. The run of the save is held here, to give the view the time
  // to answer every event that came before the report.
  it('the Coverage view is invalidated after the new report is stored, and then no longer shows the saved file', async () => {
    const w = await activateProject(ANNOTATED);
    const view: TreeViewRecord = w.host.treeView(COVERAGE_VIEW);
    await view.show();
    const before = await view.shownRows();
    expect(before.map(r => r.label)).toContain('payments');
    expect(namesTheTestFile(before).length).toBeGreaterThan(0);
    const invalidationsBefore = view.invalidations.length;

    moveTo(w, ROOT, UNANNOTATED, 'a.test.ts');
    const held = w.cli.holdNextCoverage(ROOT);
    background(w.host.save(A_TEST));
    expect({ theSaveStartedACoverageRun: await waitFor(w, () => held.hasArrived()) }).toEqual({
      theSaveStartedACoverageRun: true,
    });

    // While the run is held, time passes and the view finishes every read
    // that an event has started. What it shows now is not checked.
    await pass(w);
    await view.shownRows();

    // The run answers with the new report. Events from here on update the view.
    held.release();
    await silence(w);

    expect({ treeInvalidationsAcrossTheSave: view.invalidations.length - invalidationsBefore }).not.toEqual({
      treeInvalidationsAcrossTheSave: 0,
    });
    const after = await view.shownRows();
    expect(after.map(r => r.label)).toContain('payments');
    expect(namesTheTestFile(after)).toEqual([]);
  });
});

// @ac AC-105
describe('[spec-vscode/AC-105] a save that gives a file its first annotation runs coverage once and shows no message', () => {
  it('case_a, default discovery: b.test.ts gains `@spec payments` and `@ac AC-02`, and AC-02 reads covered', async () => {
    const w = await activateProject(HALF);
    expect(await constraintLines(w, SPEC_FILE)).toContain(line('AC-02', 'uncovered'));

    moveTo(w, ROOT, HALF_THEN_B_COVERS, 'b.test.ts');
    const saved = await save(w, at('b.test.ts'));

    expect({ coverageCalls: coverageCalls(w, saved, ROOT) }).toEqual({ coverageCalls: 1 });
    expect(await constraintLines(w, SPEC_FILE)).toContain(line('AC-02', 'covered'));
    expect(shown(w, saved)).toEqual([]);

    // The message does appear when the same file loses the annotation again:
    // the spec passed, is below after the save, and its entry listed the file.
    moveTo(w, ROOT, HALF, 'b.test.ts');
    const removed = await save(w, at('b.test.ts'));
    expect(shown(w, removed)).toEqual([dropMessage('payments', 2)]);
  });

  it('case_b, tests_glob "checks/**/*.py": checks/pay_check.py gains its annotations, and AC-01 reads covered', async () => {
    const CHECK = at('checks/pay_check.py');
    const w = await activateProject(GLOB_START);
    expect(await constraintLines(w, SPEC_FILE)).toContain(line('AC-01', 'uncovered'));

    moveTo(w, ROOT, GLOB_COVERED, 'checks/pay_check.py');
    const saved = await save(w, CHECK);

    expect({ coverageCalls: coverageCalls(w, saved, ROOT) }).toEqual({ coverageCalls: 1 });
    expect(await constraintLines(w, SPEC_FILE)).toContain(line('AC-01', 'covered'));
    expect(shown(w, saved)).toEqual([]);

    // The message does appear when the file loses its annotations again.
    moveTo(w, ROOT, GLOB_START, 'checks/pay_check.py');
    const removed = await save(w, CHECK);
    expect(shown(w, removed)).toEqual([dropMessage('payments', 2)]);
  });

  it('case_c: b.test.ts gains the single line `@spec payments` and no `@ac` line', async () => {
    const w = await activateProject(HALF);

    moveTo(w, ROOT, HALF_THEN_B_SELECTS, 'b.test.ts');
    const saved = await save(w, at('b.test.ts'));

    expect({ coverageCalls: coverageCalls(w, saved, ROOT) }).toEqual({ coverageCalls: 1 });
    expect(shown(w, saved)).toEqual([]);

    // payments is below its threshold, and a spec file save says so.
    await specSaveControl(w, ROOT, SPEC_FILE, 'payments', 2);
  });

  it('case_d: helper.ts, which the CLI does not read, gains annotations, and the report stays as it was', async () => {
    const w = await activateProject(HALF);

    moveTo(w, ROOT, HALF_THEN_HELPER_ANNOTATED, 'helper.ts');
    const saved = await save(w, at('helper.ts'));

    expect({ coverageCalls: coverageCalls(w, saved, ROOT) }).toEqual({ coverageCalls: 1 });
    expect(await constraintLines(w, SPEC_FILE)).toContain(line('AC-02', 'uncovered'));
    expect(shown(w, saved)).toEqual([]);

    // payments is below its threshold, and a spec file save says so.
    await specSaveControl(w, ROOT, SPEC_FILE, 'payments', 2);
  });
});

// @ac AC-106
describe('[spec-vscode/AC-106] a save that the last measurement does not list and that selects no spec starts no coverage run', () => {
  // The second folder has no manifest above it, so it is not activated.
  const UNACTIVATED = '/work/plain';

  const activate106 = (): Promise<Loaded> =>
    activateIn([ROOT, UNACTIVATED], w => {
      materialize(w, ROOT, ANNOTATED);
      w.files.write(at('notes.md'), NOTES_MD_START);
      w.files.write(at('helper.ts'), HELPER_PLAIN);
      w.files.write(`${UNACTIVATED}/c.test.ts`, PLAIN);
    });

  it.each([
    ['case_a: notes.md, which no report lists and which holds no annotation', at('notes.md'), NOTES_MD],
    [
      'case_b: helper.ts with `// @spec payments` in a one-line string and inside a template literal',
      at('helper.ts'),
      HELPER_STRINGS,
    ],
    [
      'case_c: c.test.ts with `@spec payments` and `@ac AC-01`, in the folder that is not activated',
      `${UNACTIVATED}/c.test.ts`,
      PAYMENTS_FIRST,
    ],
    [
      'case_d: specter.yaml of the activated folder with `# @spec payments` as its first line',
      at('specter.yaml'),
      COMMENTED_MANIFEST_TEXT,
    ],
  ])('%s', async (_case, file, text) => {
    const w = await activate106();
    // The folder that is not activated never got a coverage run.
    expect(w.cli.requestsFor('coverage', { cwd: UNACTIVATED })).toEqual([]);

    w.files.write(file, text);
    const saved = await save(w, file);

    // Coverage calls in any directory, from the save to the end of the wait.
    expect({ coverageCalls: coverageCalls(w, saved) }).toEqual({ coverageCalls: 0 });
    expect(shown(w, saved)).toEqual([]);
    expect(await constraintLines(w, SPEC_FILE)).toContain(line('AC-01', 'covered'));

    // The same count sees a run and the same reader sees a message. The
    // annotations of a.test.ts are removed on disk, with no editor save, and
    // the spec file is saved.
    moveTo(w, ROOT, UNANNOTATED, 'a.test.ts');
    await specSaveControl(w, ROOT, SPEC_FILE, 'payments', 2);
  });

  // Not one of the four listed cases. It applies the sentence the criterion
  // opens with to a file that an earlier measurement listed.
  it('a file that an earlier measurement listed and the last completed one does not list starts no run', async () => {
    const w = await activate106();

    // a.test.ts loses its annotations. This save qualifies and its run
    // returns a report that lists no test file.
    moveTo(w, ROOT, UNANNOTATED, 'a.test.ts');
    const removing = await save(w, A_TEST);
    expect({ coverageCalls: coverageCalls(w, removing, ROOT) }).toEqual({ coverageCalls: 1 });
    expect(shown(w, removing)).toEqual([dropMessage('payments', 2)]);

    // The same file is saved again with an unrelated edit. The last
    // completed measurement does not list it, its text selects no spec and
    // no run is outstanding.
    w.files.write(A_TEST, PLAIN_EDITED);
    const again = await save(w, A_TEST);

    expect({ coverageCalls: coverageCalls(w, again) }).toEqual({ coverageCalls: 0 });
    expect(shown(w, again)).toEqual([]);
  });

  // Not one of the four listed cases. C-39 ends a run's time as outstanding
  // when its report is taken in: "The index build that follows an intake
  // does not extend that time." So a save made while that build is still
  // reading spec files is a save with no run outstanding.
  it('while the index build that follows an intake is held, no run is outstanding, and such a save starts no run', async () => {
    const w = await activate106();

    // a.test.ts loses its annotations on disk, and Run Sync measures again.
    // Its report is taken in. Then the index build asks for the spec file,
    // and that parse call is held.
    moveTo(w, ROOT, UNANNOTATED, 'a.test.ts');
    const heldParse = w.cli.holdNextParseAfterCoverage(SPEC_FILE);
    background(w.host.executeCommand('specter.runSync'));
    expect({ theIndexBuildAskedForTheSpecFile: await waitFor(w, () => heldParse.hasArrived()) }).toEqual({
      theIndexBuildAskedForTheSpecFile: true,
    });
    // The report is in: the hover takes its verdict from it. And every
    // coverage run of the folder has been answered, so none is outstanding.
    expect(await constraintLines(w, SPEC_FILE)).toContain(line('AC-01', 'uncovered'));
    expect(w.cli.requestsFor('coverage', { cwd: ROOT }).filter(r => r.state !== 'answered')).toEqual([]);

    // notes.md is saved. No measurement lists it and it selects no spec.
    w.files.write(at('notes.md'), NOTES_MD);
    const saved = mark(w);
    background(w.host.save(at('notes.md')));
    await pass(w);
    expect({ coverageCallsWhileTheBuildIsHeld: coverageCalls(w, saved) }).toEqual({
      coverageCallsWhileTheBuildIsHeld: 0,
    });

    // The build goes on and ends. A run that the save had put in the queue
    // behind the held call would start now.
    heldParse.release();
    await silence(w);
    expect({ coverageCallsAfterTheBuild: coverageCalls(w, saved) }).toEqual({ coverageCallsAfterTheBuild: 0 });

    // The same count sees a run and the message reader sees a message.
    await specSaveControl(w, ROOT, SPEC_FILE, 'payments', 2);
  });
});

// @ac AC-107
describe('[spec-vscode/AC-107] a test save refreshes only the folder that owns the file', () => {
  const A = '/A';
  const B = '/B';
  const specOf = (cwd: string): string => `${cwd}/${PAYMENTS_FILE}`;

  const activate107 = (): Promise<Loaded> =>
    activateIn([A, B], w => {
      materialize(w, A, FOLDER_A);
      materialize(w, B, FOLDER_B);
    });

  // save_1. A's b.test.ts gets an unrelated edit and still no annotation.
  // B's report lists a b.test.ts, and A's report does not.
  async function saveUnlistedFileOfA(w: Loaded): Promise<Mark> {
    w.files.write(`${A}/b.test.ts`, PLAIN_EDITED);
    return save(w, `${A}/b.test.ts`);
  }

  it('save_1: b.test.ts of A, which only the report of B lists by that name, starts no run in either folder', async () => {
    const w = await activate107();

    const save1 = await saveUnlistedFileOfA(w);

    expect({ inA: coverageCalls(w, save1, A), inB: coverageCalls(w, save1, B) }).toEqual({ inA: 0, inB: 0 });

    // The same counts see a run in each folder: a spec file save runs
    // coverage in the folder that owns the spec file.
    const controlA = await save(w, specOf(A));
    expect({ inA: coverageCalls(w, controlA, A), inB: coverageCalls(w, controlA, B) }).toEqual({ inA: 1, inB: 0 });
    const controlB = await save(w, specOf(B));
    expect({ inA: coverageCalls(w, controlB, A), inB: coverageCalls(w, controlB, B) }).toEqual({ inA: 0, inB: 1 });
  });

  it('save_2: a.test.ts of A loses its annotations, and only A runs coverage, changes its hover and gets the message', async () => {
    const w = await activate107();
    const save1 = await saveUnlistedFileOfA(w);
    expect({ inA: coverageCalls(w, save1, A), inB: coverageCalls(w, save1, B) }).toEqual({ inA: 0, inB: 0 });

    moveTo(w, A, FOLDER_A_UNANNOTATED, 'a.test.ts');
    const save2 = await save(w, `${A}/a.test.ts`);

    expect({ inA: coverageCalls(w, save2, A), inB: coverageCalls(w, save2, B) }).toEqual({ inA: 1, inB: 0 });
    expect(await constraintLines(w, specOf(A))).toContain(line('AC-01', 'uncovered'));
    expect(await constraintLines(w, specOf(B))).toContain(line('AC-01', 'covered'));
    // One message over both saves.
    expect(shown(w, save1)).toEqual([dropMessage('payments', 2)]);

    // The count for B does see a run: a spec file save in B runs one there.
    const controlB = await save(w, specOf(B));
    expect({ inA: coverageCalls(w, controlB, A), inB: coverageCalls(w, controlB, B) }).toEqual({ inA: 0, inB: 1 });
  });
});

// @ac AC-108
describe('[spec-vscode/AC-108] a run that does not complete establishes no drop', () => {
  it('case_a: a failed run shows nothing and keeps the report, and the next completed run reports the drop', async () => {
    const w = await activateProject(ANNOTATED);

    // The annotation lines are removed and the run writes no document.
    w.files.write(A_TEST, PLAIN);
    w.cli.coverageWritesNoDocument(ROOT);
    const first = await save(w, A_TEST);

    expect({ outputLinesNamingTheFailure: outputSince(w, first).filter(l => l.includes(COVERAGE_FAILURE)).length })
      .not.toEqual({ outputLinesNamingTheFailure: 0 });
    // C-39: the save requests exactly one run, and a failed run is not
    // followed by another one for that save.
    expect({ coverageCalls: coverageCalls(w, first, ROOT) }).toEqual({ coverageCalls: 1 });
    expect(shown(w, first)).toEqual([]);
    expect(await constraintLines(w, SPEC_FILE)).toContain(line('AC-01', 'covered'));

    // The file is saved again unchanged and the run returns 0 percent.
    w.cli.coverageReturns(ROOT, coverageDocument(UNANNOTATED.report));
    const second = await save(w, A_TEST);

    expect({ coverageCalls: coverageCalls(w, second, ROOT) }).toEqual({ coverageCalls: 1 });
    expect(shown(w, second)).toEqual([dropMessage('payments', 2)]);
  });

  it('case_b: a refusal replaces the report, so the run after it has no passing entry and reports no drop', async () => {
    const w = await activateProject(ANNOTATED);

    // The manifest is made invalid on disk. a.test.ts is saved with an
    // unrelated edit, and the run returns the refusal.
    w.files.write(at('specter.yaml'), INVALID_MANIFEST_TEXT);
    w.files.write(A_TEST, PAYMENTS_BOTH_EDITED);
    w.cli.coverageReturns(ROOT, manifestRefusal(at('specter.yaml')));
    const first = await save(w, A_TEST);

    expect({ coverageCalls: coverageCalls(w, first, ROOT) }).toEqual({ coverageCalls: 1 });
    expect(shown(w, first)).toEqual([]);
    expect(await constraintLines(w, SPEC_FILE)).toContain(line('AC-01', 'not measured'));

    // The manifest is repaired on disk. a.test.ts is saved with its
    // annotation lines removed. The stored report is the refusal and the
    // saved text selects no spec: only the last completed measurement, which
    // lists the file, makes this save qualify.
    w.files.write(at('specter.yaml'), MANIFEST_TEXT);
    moveTo(w, ROOT, UNANNOTATED, 'a.test.ts');
    const second = await save(w, A_TEST);

    expect({ coverageCalls: coverageCalls(w, second, ROOT) }).toEqual({ coverageCalls: 1 });
    expect(shown(w, second)).toEqual([]);
    expect(await constraintLines(w, SPEC_FILE)).toContain(line('AC-01', 'uncovered'));

    // payments is below its threshold now, and a spec file save says so. So
    // the silence above is not a message path that cannot fire.
    await specSaveControl(w, ROOT, SPEC_FILE, 'payments', 2);
  });

  it('case_c: removing the folder cancels the held run, and no message and no failure line follow', async () => {
    // The editor restarts extensions when the first folder leaves, so the
    // folder that is removed is the second of two. Both are the folder of
    // AC-104. The first one stays and serves as the control.
    const KEPT = '/work/kept';
    const REMOVED = '/work/removed';
    const w = await activateIn([KEPT, REMOVED], w0 => {
      materialize(w0, KEPT, ANNOTATED);
      materialize(w0, REMOVED, ANNOTATED);
    });
    // An Output line that AC-59 defines for a coverage run of this folder:
    // `coverage failed for <folder>: <message>`.
    const failureLinesFor = (folder: string, since: Mark): string[] =>
      outputSince(w, since).filter(l => l.includes(COVERAGE_FAILURE) && l.includes(folder));

    // a.test.ts of the second folder loses its annotations. The run the
    // save starts would return 0 percent, a drop. It is held.
    moveTo(w, REMOVED, UNANNOTATED, 'a.test.ts');
    const held = w.cli.holdNextCoverage(REMOVED);
    const before = mark(w);
    background(w.host.save(`${REMOVED}/a.test.ts`));
    expect({ theSaveStartedACoverageRun: await waitFor(w, () => held.hasArrived()) }).toEqual({
      theSaveStartedACoverageRun: true,
    });

    // The folder leaves. The test does not wait for the folder change
    // handlers to return. It lets the teardown work until the client has
    // canceled the held run, by kill() or through the signal it gave to
    // execFile, and only then lets that process end.
    background(w.host.changeWorkspaceFolders({ remove: [REMOVED] }));
    expect({ theClientCanceledTheHeldRun: await waitFor(w, () => held.wasKilled()) }).toEqual({
      theClientCanceledTheHeldRun: true,
    });
    held.release();
    await silence(w);

    expect(shown(w, before)).toEqual([]);
    // The canceled run is the only coverage run of the removed folder since
    // the save, and no failure line names that folder.
    expect({ coverageCallsInTheRemovedFolder: coverageCalls(w, before, REMOVED) }).toEqual({
      coverageCallsInTheRemovedFolder: 1,
    });
    expect(failureLinesFor(REMOVED, before)).toEqual([]);

    // The same world does write the failure line and show the message: in
    // the folder that stayed, a run with no document and then a completed
    // one. The line names its folder, so the check above can see such a line.
    w.files.write(`${KEPT}/a.test.ts`, PLAIN);
    w.cli.coverageWritesNoDocument(KEPT);
    const failed = await save(w, `${KEPT}/a.test.ts`);
    expect(failureLinesFor(KEPT, failed).length).toBeGreaterThan(0);
    expect(failureLinesFor(REMOVED, before)).toEqual([]);
    w.cli.coverageReturns(KEPT, coverageDocument(UNANNOTATED.report));
    const completed = await save(w, `${KEPT}/a.test.ts`);
    expect(shown(w, completed)).toEqual([dropMessage('payments', 2)]);
  });
});

// ---------------------------------------------------------------------------
// The tier and rate rules: AC-109, and AC-18 through the save handlers
// ---------------------------------------------------------------------------

interface SaveResult {
  coverageCalls: number;
  shown: Shown[];
}

// The time of the first drop message for this spec since the mark, in
// seconds on the test clock. The rate rule of AC-18 counts from a message,
// and a product may show it some time after the save. Without a message the
// test fails on its own assertions, and the time of the save stands in so
// that the schedule can go on.
function firstMessageSeconds(w: Loaded, since: Mark, specID: string, tier: number, savedAtMs: number): number {
  const text = dropMessage(specID, tier).message;
  const first = w.host.notifications.slice(since.notifications).find(n => n.message === text);
  return ((first ? first.at - CLOCK_START : savedAtMs)) / 1000;
}

const statusTexts = (w: Loaded): string[] => w.host.statusBarItems.map(item => item.text);

// save_1 to save_6 of AC-109. auth.test.ts loses and regains its two
// annotation lines, then notes.test.ts loses its own.
//
// The times of AC-109 are kept on the clock of the notifications. Time 0 is
// the moment the message of save_1 is shown. Each later save happens at its
// listed number of seconds after that moment. So save_3, 30 seconds after
// the message, has its drop decided inside the 60 second window however
// long its refresh takes to come, and save_5, 61 seconds after the message,
// has its drop decided with the whole window gone. A product that shows the
// message in the instant of the save sees exactly the 0, 10, 30, 40 and 61
// seconds of the criterion. AC-109 gives save_6 no time. It is at 80 seconds.
async function sixSaves() {
  const w = await activateProject(TIERS_BOTH);
  const saves: SaveResult[] = [];
  const saveNow = async (next: HoverWorkspace, rel: string): Promise<Mark> => {
    moveTo(w, ROOT, next, rel);
    const saved = await save(w, at(rel));
    saves.push({ coverageCalls: coverageCalls(w, saved, ROOT), shown: shown(w, saved) });
    return saved;
  };

  const savedAtMs = elapsedMs;
  const save1 = await saveNow(TIERS_AUTH_DROPPED, 'auth.test.ts');
  const zero = firstMessageSeconds(w, save1, 'auth', 1, savedAtMs);

  await clockTo(w, zero + 10);
  await saveNow(TIERS_BOTH, 'auth.test.ts');
  await clockTo(w, zero + 30);
  await saveNow(TIERS_AUTH_DROPPED, 'auth.test.ts');
  await clockTo(w, zero + 40);
  await saveNow(TIERS_BOTH, 'auth.test.ts');
  await clockTo(w, zero + 61);
  await saveNow(TIERS_AUTH_DROPPED, 'auth.test.ts');
  const statusBeforeSave6 = statusTexts(w);
  await clockTo(w, zero + 80);
  await saveNow(TIERS_BOTH_DROPPED, 'notes.test.ts');
  const statusAfterSave6 = statusTexts(w);

  return { saves, statusBeforeSave6, statusAfterSave6 };
}

// AC-12: `Specter: N specs · X% · F failing`. One spec fails before save_6
// and two fail after it.
function expectTheStatusBarToCountTheTierThreeDrop(before: string[], after: string[]): void {
  expect(before.filter(t => /^Specter: 2 specs · \d+% · 1 failing$/.test(t))).toHaveLength(1);
  expect(after.filter(t => /^Specter: 2 specs · \d+% · 2 failing$/.test(t))).toHaveLength(1);
  expect(after.filter(t => /1 failing/.test(t))).toEqual([]);
}

// @ac AC-109
describe('[spec-vscode/AC-109] the tier and rate rules of AC-18 apply to drops after a test save', () => {
  it('each of the six saves starts exactly one coverage run', async () => {
    const { saves } = await sixSaves();

    expect(saves.map(s => s.coverageCalls)).toEqual([1, 1, 1, 1, 1, 1]);
  });

  it('save_1 at 0 seconds and save_5 at 61 seconds show the tier 1 information message, not modal', async () => {
    const { saves } = await sixSaves();

    expect(saves[0].shown).toEqual([dropMessage('auth', 1)]);
    expect(saves[4].shown).toEqual([dropMessage('auth', 1)]);
  });

  it('save_2 and save_4 raise the spec, save_3 drops it again 30 seconds after the message, and none shows anything', async () => {
    const { saves } = await sixSaves();

    // The message is shown before and after these three saves.
    expect(saves[0].shown).toEqual([dropMessage('auth', 1)]);
    expect({ save2: saves[1].shown, save3: saves[2].shown, save4: saves[3].shown }).toEqual({
      save2: [],
      save3: [],
      save4: [],
    });
    expect(saves[4].shown).toEqual([dropMessage('auth', 1)]);
  });

  it('save_6, a tier 3 drop, shows no message and updates the status bar', async () => {
    const { saves, statusBeforeSave6, statusAfterSave6 } = await sixSaves();

    // The tier 1 drop just before it did show its message.
    expect(saves[4].shown).toEqual([dropMessage('auth', 1)]);
    expect(saves[5].shown).toEqual([]);
    expectTheStatusBarToCountTheTierThreeDrop(statusBeforeSave6, statusAfterSave6);
  });
});

// AC-18 states these rules for a test file save. This test gives AC-18 a
// result of its own from the registered save handlers: the saves of AC-109
// that are the inputs save_a to save_d of AC-18.
// @ac AC-18
describe('[spec-vscode/AC-18] threshold notifications after a test file save, through the registered save handlers', () => {
  it('a tier 1 drop shows the information message at most once in 60 seconds, and a tier 3 drop updates the status bar only', async () => {
    const { saves, statusBeforeSave6, statusAfterSave6 } = await sixSaves();

    // save_a: the first drop of auth.
    expect(saves[0].shown).toEqual([dropMessage('auth', 1)]);
    // save_b: auth is below again 30 seconds after the message.
    expect(saves[2].shown).toEqual([]);
    // save_c: and again 61 seconds after it.
    expect(saves[4].shown).toEqual([dropMessage('auth', 1)]);
    // save_d: notes, tier 3, drops.
    expect(saves[5].shown).toEqual([]);
    expectTheStatusBarToCountTheTierThreeDrop(statusBeforeSave6, statusAfterSave6);
  });
});

// @ac AC-110
describe('[spec-vscode/AC-110] only a spec that passed before, is below after and lists the saved file gets the message', () => {
  const AUTH_SPEC_FILE = at(AUTH_FILE);

  // save_1 to save_4, with the outside change to auth.test.ts before
  // save_4. Time 0 is the moment the message of save_1 is shown, as in
  // AC-109, and each later save is 61 seconds after the one before. So the
  // rate rule cannot be what keeps save_2, save_3 and save_4 silent.
  async function fourSaves() {
    const w = await activateProject(TWO_PASSING);
    const saves: SaveResult[] = [];
    const step = async (next: HoverWorkspace, rel: string): Promise<Mark> => {
      moveTo(w, ROOT, next, rel);
      const saved = await save(w, at(rel));
      saves.push({ coverageCalls: coverageCalls(w, saved, ROOT), shown: shown(w, saved) });
      return saved;
    };

    const savedAtMs = elapsedMs;
    const save1 = await step(TWO_PAYMENTS_DROPPED, 'a.test.ts');
    const zero = firstMessageSeconds(w, save1, 'payments', 2, savedAtMs);
    await clockTo(w, zero + 61);
    await step(TWO_PAYMENTS_HALF, 'a.test.ts');
    await clockTo(w, zero + 122);
    await step(TWO_PAYMENTS_HALF_EDITED, 'a.test.ts');

    // The annotation lines of auth.test.ts are removed on disk. No handler
    // runs, so the stored report still lists auth as passing.
    w.files.write(at('auth.test.ts'), PLAIN);
    const authBeforeSave4 = await constraintLines(w, AUTH_SPEC_FILE);

    await clockTo(w, zero + 183);
    await step(TWO_AUTH_DROPPED, 'a.test.ts');
    const authAfterSave4 = await constraintLines(w, AUTH_SPEC_FILE);

    return { w, saves, step, authBeforeSave4, authAfterSave4 };
  }

  it('save_1: payments passed and is below after the save, and its message is shown', async () => {
    const { saves } = await fourSaves();

    expect(saves[0].shown).toEqual([dropMessage('payments', 2)]);
  });

  it('save_2 raises payments while it stays below, save_3 leaves it below, and each runs coverage once and shows nothing', async () => {
    const { saves } = await fourSaves();

    // The message is shown for save_1, and each later save comes more than
    // 60 seconds after the one before it.
    expect(saves[0].shown).toEqual([dropMessage('payments', 2)]);
    expect({ save2: saves[1], save3: saves[2] }).toEqual({
      save2: { coverageCalls: 1, shown: [] },
      save3: { coverageCalls: 1, shown: [] },
    });
  });

  it('save_4: auth dropped in the report, its entries never listed a.test.ts, and nothing is shown', async () => {
    const { saves, step, authBeforeSave4, authAfterSave4 } = await fourSaves();

    expect(authBeforeSave4).toContain(line('AC-01', 'covered'));
    expect(saves[3]).toEqual({ coverageCalls: 1, shown: [] });
    expect(authAfterSave4).toContain(line('AC-01', 'uncovered'));

    // The message for auth does appear when the saved file is its own test
    // file: auth.test.ts regains its annotations, then loses them again.
    await step(TWO_PAYMENTS_HALF, 'auth.test.ts');
    await step(TWO_AUTH_DROPPED, 'auth.test.ts');
    expect({ restored: saves[4].shown, removedAgain: saves[5].shown }).toEqual({
      restored: [],
      removedAgain: [dropMessage('auth', 1)],
    });
  });

  // Not one of the listed saves. C-39 says that either entry may list the
  // saved file. In every listed save that shows a message it is the earlier
  // entry that lists it, so this is the case of the later entry alone.
  it('a spec that drops gets the message when only its later entry lists the saved file', async () => {
    const w = await activateProject(LATER_ONLY_START);

    // b.test.ts loses its annotations on disk, with no editor save. Then
    // c.test.ts, which no report has listed, is saved with `@spec payments`.
    w.files.write(at('b.test.ts'), PLAIN);
    moveTo(w, ROOT, LATER_ONLY_SAVED, 'c.test.ts');
    const saved = await save(w, at('c.test.ts'));

    expect({ coverageCalls: coverageCalls(w, saved, ROOT) }).toEqual({ coverageCalls: 1 });
    expect(shown(w, saved)).toEqual([dropMessage('payments', 2)]);
  });

  // Not one of the listed saves. C-39 says: "A run that answers several
  // saves is compared for each of them." Two files of two passing specs are
  // saved while an older run is outstanding. The product may answer both
  // saves with one later run or with a run for each, and the expected
  // messages follow from which it did.
  it('two saves during one outstanding run: a later run that answers both is compared for each of them', async () => {
    const w = await activateProject(TWO_PASSING);

    // Run Sync is invoked and its run is held. Its answer is fixed now: the
    // start report, in which payments and auth both pass.
    const held = w.cli.holdNextCoverage(ROOT);
    background(w.host.executeCommand('specter.runSync'));
    expect({ runSyncStartedACoverageRun: await waitFor(w, () => held.hasArrived()) }).toEqual({
      runSyncStartedACoverageRun: true,
    });

    // While it is held, a.test.ts and auth.test.ts are each saved with
    // their annotation lines removed. Every run that starts from here on
    // returns both specs at 0 percent. No message for either spec has been
    // shown, so the rate rule holds nothing back. The two saves are turns of
    // the event loop apart and no simulated time passes between them.
    const before = mark(w);
    w.cli.coverageReturns(ROOT, coverageDocument(TWO_BOTH_DROPPED.report));
    w.files.write(at('a.test.ts'), PLAIN);
    background(w.host.save(at('a.test.ts')));
    await w.settle();
    w.files.write(at('auth.test.ts'), PLAIN);
    background(w.host.save(at('auth.test.ts')));
    await pass(w);

    held.release();
    await silence(w);

    // Both saves are followed by a run, and the last report is stored.
    const laterRuns = coverageCalls(w, before, ROOT);
    expect({ coverageCallsStartedAfterTheSaves: laterRuns }).not.toEqual({ coverageCallsStartedAfterTheSaves: 0 });
    expect(await constraintLines(w, SPEC_FILE)).toContain(line('AC-01', 'uncovered'));
    expect(await constraintLines(w, AUTH_SPEC_FILE)).toContain(line('AC-01', 'uncovered'));

    // Run Sync shows its own completion message. Only drop messages count.
    const drops = shown(w, before).filter(n => n.message.includes('dropped below threshold'));
    const both = [dropMessage('auth', 1), dropMessage('payments', 2)];
    const byText = (a: Shown, b: Shown): number => a.message.localeCompare(b.message);
    // One later run answers both saves. It replaces a report in which both
    // specs pass with one in which both are below, and each spec's earlier
    // entry lists one of the saved files. So each spec gets its message,
    // once, in either order.
    //
    // With more than one later run, the first one makes the same drop for
    // the saves it answers, at least one of the two. Every run after it
    // replaces a report in which both specs are already below, so it can
    // show nothing more.
    const allowed = laterRuns === 1 ? [both] : [both, [both[0]], [both[1]]];
    expect(allowed).toContainEqual([...drops].sort(byText));
  });
});

// @ac AC-111
describe('[spec-vscode/AC-111] an answer measured before the last save is not the last answer', () => {
  // The Coverage view is shown at the start, as a sidebar the user has
  // open. It shows payments and no test file.
  async function start(): Promise<{ w: Loaded; view: TreeViewRecord }> {
    const w = await activateProject(UNANNOTATED);
    expect(await constraintLines(w, SPEC_FILE)).toContain(line('AC-01', 'uncovered'));
    const view = w.host.treeView(COVERAGE_VIEW);
    await view.show();
    const rows = await view.shownRows();
    expect(rows.map(r => r.label)).toContain('payments');
    expect(namesTheTestFile(rows)).toEqual([]);
    return { w, view };
  }

  // What both schedules expect once the folder has settled. `lastSave` was
  // taken just before the last save.
  async function expectTheLastSaveToStand(w: Loaded, view: TreeViewRecord, lastSave: Mark): Promise<void> {
    expect({ coverageCallsStartedAfterTheLastSave: coverageCalls(w, lastSave, ROOT) }).not.toEqual({
      coverageCallsStartedAfterTheLastSave: 0,
    });
    expect(unanswered(w, ROOT)).toEqual([]);

    const lines = await constraintLines(w, SPEC_FILE);
    expect(lines).toContain(line('AC-01', 'uncovered'));
    expect(lines).toContain(line('AC-02', 'uncovered'));

    // The view answers the invalidations it got and shows the folder's report.
    const rows = await view.shownRows();
    expect(rows.map(r => r.label)).toContain('payments');
    expect(namesTheTestFile(rows)).toEqual([]);

    // The same view does show the file once a report lists it: the three
    // lines go back on disk and Run Sync measures them.
    moveTo(w, ROOT, ANNOTATED, 'a.test.ts');
    background(w.host.executeCommand('specter.runSync'));
    await silence(w);
    expect(namesTheTestFile(await view.shownRows()).length).toBeGreaterThan(0);
  }

  it('schedule_a: the run of an earlier save of the same file is still held when the last annotation is removed', async () => {
    const { w, view } = await start();

    // a.test.ts gains its three lines. The run this save requests is held.
    // Its answer is fixed when it starts: 100 percent, with a.test.ts as
    // test file.
    moveTo(w, ROOT, ANNOTATED, 'a.test.ts');
    const held = w.cli.holdNextCoverage(ROOT);
    background(w.host.save(A_TEST));
    expect({ theFirstSaveStartedACoverageRun: await waitFor(w, () => held.hasArrived()) }).toEqual({
      theFirstSaveStartedACoverageRun: true,
    });

    // While it is held the three lines are removed. Every run that starts
    // from here on returns 0 percent.
    moveTo(w, ROOT, UNANNOTATED, 'a.test.ts');
    const lastSave = mark(w);
    background(w.host.save(A_TEST));
    await pass(w);

    held.release();
    await silence(w);

    await expectTheLastSaveToStand(w, view, lastSave);
  });

  it('schedule_b: the run of Run Sync is still held when the last annotation is removed', async () => {
    const { w, view } = await start();

    // The three lines are added on disk with no editor save. Run Sync is
    // invoked and its run is held, with the 100 percent answer.
    moveTo(w, ROOT, ANNOTATED, 'a.test.ts');
    const held = w.cli.holdNextCoverage(ROOT);
    background(w.host.executeCommand('specter.runSync'));
    expect({ runSyncStartedACoverageRun: await waitFor(w, () => held.hasArrived()) }).toEqual({
      runSyncStartedACoverageRun: true,
    });

    // While it is held a.test.ts is saved in the editor with the three
    // lines removed. Every run that starts from here on returns 0 percent.
    moveTo(w, ROOT, UNANNOTATED, 'a.test.ts');
    const lastSave = mark(w);
    background(w.host.save(A_TEST));
    await pass(w);

    held.release();
    await silence(w);

    await expectTheLastSaveToStand(w, view, lastSave);
  });

  // Not one of the two schedules. An outstanding run makes a save qualify
  // only if the saved document can qualify at all, and C-39 says that it
  // "is neither a spec file nor the manifest". A spec file save has its own
  // rule: check and one coverage run (C-04, AC-55).
  it('a spec file saved while a run is outstanding gets the one coverage run of a spec save and no other', async () => {
    const w = await activateProject(ANNOTATED);

    // Run Sync is invoked and its run is held.
    const held = w.cli.holdNextCoverage(ROOT);
    const beforeRunSync = mark(w);
    background(w.host.executeCommand('specter.runSync'));
    expect({ runSyncStartedACoverageRun: await waitFor(w, () => held.hasArrived()) }).toEqual({
      runSyncStartedACoverageRun: true,
    });

    // While it is held the spec file of the folder is saved.
    const beforeTheSave = mark(w);
    background(w.host.save(SPEC_FILE));
    await pass(w);

    held.release();
    await silence(w);

    // The held run of Run Sync, and the run of the spec save. The check
    // call shows that the spec save was handled as one.
    expect({
      coverageCallsSinceRunSync: coverageCalls(w, beforeRunSync, ROOT),
      coverageCallsSinceTheSpecSave: coverageCalls(w, beforeTheSave, ROOT),
      checkCallsSinceTheSpecSave: started(w, beforeTheSave, 'check').length,
    }).toEqual({
      coverageCallsSinceRunSync: 2,
      coverageCallsSinceTheSpecSave: 1,
      checkCallsSinceTheSpecSave: 1,
    });
  });

  // Not one of the two schedules. C-39: "A run is outstanding from its
  // request", whatever requested it. A run that a save has requested is
  // outstanding while it still waits in the folder's queue, here behind the
  // index build of the run before it. So a save made in that time
  // qualifies by the third condition and is owed an answer.
  //
  // C-39 lets such a save share a later run and does not require it. So
  // the test does not fix the number of runs. It requires what holds either
  // way. With one later run, that run answers both saves, so it is compared
  // for each: the spec dropped and its later entry lists the second saved
  // file, and the message follows. With more than one, the first of them
  // may already have stored the drop as the answer to the first save alone.
  // That save's file is in neither entry, so nothing is shown, and no later
  // run can then find a passing entry to compare with.
  it('a save made while a requested run waits behind an index build qualifies and is answered', async () => {
    const w = await activateProject(BEHIND_BUILD_START);

    // a.test.ts is saved with an unrelated edit. Its run is answered and its
    // report is taken in, so that run is no longer outstanding. The index
    // build that follows asks for the spec file, and that call is held: it
    // keeps the folder's queue busy.
    const heldParse = w.cli.holdNextParseAfterCoverage(SPEC_FILE);
    moveTo(w, ROOT, BEHIND_BUILD_TRIGGERED, 'a.test.ts');
    background(w.host.save(A_TEST));
    expect({ theIndexBuildAskedForTheSpecFile: await waitFor(w, () => heldParse.hasArrived()) }).toEqual({
      theIndexBuildAskedForTheSpecFile: true,
    });
    expect(w.cli.requestsFor('coverage', { cwd: ROOT }).filter(r => r.state !== 'answered')).toEqual([]);

    // helper.ts is saved with `@spec payments`. It qualifies by its text,
    // and no run is outstanding, so it requests one. That run cannot start
    // while the parse call is held.
    const before = mark(w);
    w.files.write(at('helper.ts'), HELPER_ANNOTATED);
    background(w.host.save(at('helper.ts')));
    await pass(w);

    // c.test.ts is saved with an unrelated edit. No report lists it and its
    // text selects no spec. Only the run that helper.ts requested makes
    // this save qualify.
    w.files.write(at('c.test.ts'), PLAIN_EDITED);
    background(w.host.save(at('c.test.ts')));
    await pass(w);

    // Outside changes, with no editor save: b.test.ts loses its annotations
    // and c.test.ts gains `@spec payments`. Every run that starts from here
    // on measures payments at 50 percent, with c.test.ts as a test file and
    // helper.ts in no entry.
    moveTo(w, ROOT, BEHIND_BUILD_LATER, 'b.test.ts', 'c.test.ts');
    heldParse.release();
    await silence(w);

    // Both saves are followed by a run, and the last report is stored.
    const laterRuns = coverageCalls(w, before, ROOT);
    expect({ coverageCallsStartedAfterTheSaves: laterRuns }).not.toEqual({ coverageCallsStartedAfterTheSaves: 0 });
    const lines = await constraintLines(w, SPEC_FILE);
    expect(lines).toContain(line('AC-01', 'covered'));
    expect(lines).toContain(line('AC-02', 'uncovered'));

    // No message for payments was shown before, so the rate rule holds
    // nothing back. One later run must show the message, once. With more
    // runs the message may be missing, and it is never shown twice.
    const drops = shown(w, before).filter(n => n.message.includes('dropped below threshold'));
    const message = dropMessage('payments', 2);
    const allowed = laterRuns === 1 ? [[message]] : [[message], []];
    expect(allowed).toContainEqual(drops);
  });
});
