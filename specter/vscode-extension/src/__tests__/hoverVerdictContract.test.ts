// @spec spec-vscode
//
// The hover verdict contract: spec-vscode C-38, AC-98 to AC-103.
//
// Every test runs the real activate() against the stand-ins of
// specIndexHarness.ts: the host is a stand-in for the `vscode` module, the CLI
// is a stand-in for child_process.execFile, and the disk is an in-memory
// tree laid over `fs`. Both hovers are read only through the hover providers
// activation registers. Reports reach the product through activation, the
// Run Sync command and the save handler.
//
// No test calls a hover helper, and no test hands the product a verdict or a
// file list. The test files hold real annotation text on the in-memory disk,
// and the product has to read them from there.
//
// hoverFixtures.ts holds the workspaces and reports. HOVER-INTERFACE.md says
// what the stand-ins recognize and what each test does.

import * as path from 'path';
import { coverageDocument, parseDocument, refusalDocument, SERVICE_CONSUMER as SERVICE_CONSUMER_SPEC } from './specIndexHarness';
import type { CliRequest, HeldRead, HeldRequest, World } from './specIndexHarness';
import {
  ac100Folder,
  allFiles,
  AC98,
  AC99,
  AC99_UNREADABLE,
  AC100_EVIDENCE,
  AC101,
  AC102_REFRESHED,
  AC102_START,
  AC103_CHANGED,
  AC103_START,
  DESCRIPTIONS,
  emptyMeasurementDocument,
  NO_SPECS_MANIFEST_TEXT,
  REFUND_ISSUED,
  RESULT_FAILING,
  RESULT_PASSING,
  serviceFolder,
  SERVICE_DRAFT,
  SHARED_HOVERED,
  SUPERSEDED_NEWER,
  SUPERSEDED_OLDER,
} from './hoverFixtures';
import type { HoverWorkspace } from './hoverFixtures';

jest.mock('vscode', () => require('./specIndexHarness').createVscodeStandIn(), { virtual: true });
jest.mock('child_process', () =>
  require('./specIndexHarness').createChildProcessStandIn(jest.requireActual('child_process')),
);
jest.mock('fs', () => require('./specIndexHarness').createFsOverlay(jest.requireActual('fs')));
jest.mock('../binaryDiscovery', () => ({
  ...jest.requireActual('../binaryDiscovery'),
  planBinaryResolution: jest.fn(),
}));

// ---------------------------------------------------------------------------
// Loading and activation
// ---------------------------------------------------------------------------

interface Loaded extends World {
  activate(): Promise<void>;
  deactivate(): void;
}

let current: Loaded | undefined;

// A fresh copy of the extension and of the stand-ins, as in
// specIndexContract.test.ts.
function load(): Loaded {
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
  return loaded;
}

// Arrange the files and the CLI scripts, open the folders, run activate().
// The checks at the end separate a broken setup from a broken product.
async function activateIn(folders: string[], arrange: (w: Loaded) => void): Promise<Loaded> {
  const w = load();
  arrange(w);
  w.host.setWorkspaceFolders(folders);
  await w.activate();
  await w.settle();

  expect(w.host.messages.error).toEqual([]);
  expect(w.host.providers.hover.length).toBeGreaterThan(0);
  for (const cwd of w.cli.coverageDirectories()) {
    expect(w.cli.requestsFor('coverage', { cwd }).length).toBeGreaterThan(0);
  }
  return w;
}

afterEach(() => {
  const w = current;
  current = undefined;
  if (!w) return;
  w.deactivate();
  // A request with no script is a test or product defect, never an empty
  // answer. Two live requests in one directory break C-04.
  expect(w.cli.unexpected).toEqual([]);
  expect(w.cli.overlaps).toEqual([]);
});

async function runSync(w: Loaded): Promise<void> {
  await w.host.executeCommand('specter.runSync');
  await w.settle();
}

// Write a workspace under `cwd`, the directory its CLI runs in: every file,
// a parse answer for each spec file, and the coverage report.
function materialize(w: Loaded, cwd: string, ws: HoverWorkspace): void {
  writeFiles(w, cwd, ws);
  scriptCli(w, cwd, ws);
}

// The files of a workspace, on the in-memory disk.
function writeFiles(w: Loaded, cwd: string, ws: HoverWorkspace): void {
  for (const [rel, text] of Object.entries(allFiles(ws))) w.files.write(`${cwd}/${rel}`, text);
}

// What the CLI answers for a workspace: each spec file's parse document and
// the coverage report.
function scriptCli(w: Loaded, cwd: string, ws: HoverWorkspace): void {
  for (const [rel, spec] of Object.entries(ws.specs)) {
    w.cli.parseReturns(`${cwd}/${rel}`, parseDocument(`${cwd}/${rel}`, spec));
  }
  w.cli.coverageReturns(cwd, coverageDocument(ws.report));
}

// ---------------------------------------------------------------------------
// Reading results
// ---------------------------------------------------------------------------

const COVERED = 'Status: **covered**';
const UNCOVERED = 'Status: **uncovered**';
const NOT_MEASURED = 'Status: **not measured**';
const PEER_HEADING = 'Also covered by:';

interface AnnotationHover {
  /** The whole hover text, or undefined when the provider returned none. */
  text: string | undefined;
  /** The one line that starts with `Status: `. */
  status: string | undefined;
  /**
   * The files listed under `Also covered by:`, as paths relative to the
   * directory of the owning folder's manifest, without duplicates and
   * sorted. Each listed path is resolved against that directory first, so a
   * relative spelling and an absolute one name the same file, and a file
   * under another folder's manifest directory comes out with a leading `..`.
   * Undefined when the hover has no such heading.
   */
  peers: string[] | undefined;
  /** The same paths exactly as the hover lists them, in its order. */
  listed: string[];
}

function readAnnotationHover(text: string | undefined, manifestDir: string): AnnotationHover {
  if (text === undefined) return { text, status: undefined, peers: undefined, listed: [] };
  const lines = text.split('\n');
  const status = lines.find(l => l.startsWith('Status: '));
  const heading = lines.indexOf(PEER_HEADING);
  if (heading < 0) return { text, status, peers: undefined, listed: [] };
  const listed: string[] = [];
  for (let i = heading + 1; i < lines.length; i++) {
    const item = /^ {2}- (.+)$/.exec(lines[i]);
    if (!item) break;
    listed.push(item[1]);
  }
  const relative = listed.map(p => path.relative(manifestDir, path.resolve(manifestDir, p)));
  return { text, status, peers: Array.from(new Set(relative)).sort(), listed };
}

// Hover on the criterion ID of the n-th `// @ac <id>` line in the file,
// through the registered providers.
async function acHover(
  w: Loaded,
  manifestDir: string,
  file: string,
  ac: string,
  occurrence = 0,
): Promise<AnnotationHover> {
  const at = w.host.locate(file, `// @ac ${ac}`, { occurrence, offset: '// @ac '.length + 1 });
  return readAnnotationHover(await w.host.hoverText(file, at), manifestDir);
}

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
const SPEC_FILE = `${ROOT}/specs/payments.spec.yaml`;
const at = (rel: string): string => `${ROOT}/${rel}`;

function activateProject(ws: HoverWorkspace, more: (w: Loaded) => void = () => undefined): Promise<Loaded> {
  return activateIn([ROOT], w => {
    materialize(w, ROOT, ws);
    more(w);
  });
}

// @ac AC-98
describe('[spec-vscode/AC-98] a criterion tested only in the hovered file reads covered in both hovers', () => {
  const TEST_FILE = at('tests/create.test.ts');

  it('the `@ac` hover reads covered and shows no peer list', async () => {
    const w = await activateProject(AC98);

    const hover = await acHover(w, ROOT, TEST_FILE, 'AC-01');

    expect(hover.text).toContain(DESCRIPTIONS['AC-01']);
    expect(hover.status).toBe(COVERED);
    expect(hover.text).not.toContain(PEER_HEADING);
  });

  it('the constraint hover gives each criterion the verdict the report gives it', async () => {
    const w = await activateProject(AC98);

    const lines = await constraintLines(w, SPEC_FILE);

    expect(lines).toContain(line('AC-01', 'covered'));
    expect(lines).toContain(line('AC-02', 'uncovered'));
  });
});

// @ac AC-99
describe('[spec-vscode/AC-99] the `@ac` hover cites only files that reference the spec and criterion', () => {
  const UNREADABLE = at(AC99_UNREADABLE);

  // f.test.ts stays on disk and every read of it fails.
  const activate99 = (): Promise<Loaded> => activateProject(AC99, w => w.files.makeUnreadable(UNREADABLE));

  it('AC-01 in a.test.ts reads covered and cites exactly b.test.ts and h.test.ts', async () => {
    const w = await activate99();

    const hover = await acHover(w, ROOT, at('a.test.ts'), 'AC-01');

    expect(hover.text).toContain(DESCRIPTIONS['AC-01']);
    expect(hover.status).toBe(COVERED);
    expect(hover.peers).toEqual(['b.test.ts', 'h.test.ts']);
  });

  it('h.test.ts is cited: its `@spec refunds` line sits inside a template literal, and AC-01 is second on its `@ac` line', async () => {
    const w = await activate99();

    const hover = await acHover(w, ROOT, at('a.test.ts'), 'AC-01');

    expect(hover.peers).toContain('h.test.ts');
  });

  it.each([
    ['c.test.ts', 'it annotates payments AC-03 only'],
    ['d.test.ts', 'its AC-01 is under `@spec refunds`, and under payments it has AC-03'],
    ['e.test.ts', 'it names AC-01 only in a prose comment and in a one-line string'],
    ['g.test.ts', 'it annotates AC-011, a longer token'],
    ['i.test.ts', 'an invalid `@spec` line clears the active spec before its AC-01'],
  ])('%s is not cited: %s', async (file, _why) => {
    const w = await activate99();

    const hover = await acHover(w, ROOT, at('a.test.ts'), 'AC-01');

    // b.test.ts is cited, so the list is there and this file is left out of it.
    expect(hover.peers).toContain('b.test.ts');
    expect(hover.peers).not.toContain(file);
  });

  it('f.test.ts is not cited: it is on disk, it is listed, and it cannot be read', async () => {
    const w = await activate99();
    // The stand-in itself: the file exists and a read of it fails.
    const fs = require('fs');
    expect(fs.existsSync(UNREADABLE)).toBe(true);
    expect(() => fs.readFileSync(UNREADABLE, 'utf8')).toThrow(/EACCES/);

    const hover = await acHover(w, ROOT, at('a.test.ts'), 'AC-01');

    expect(hover.status).toBe(COVERED);
    expect(hover.peers).toContain('b.test.ts');
    expect(hover.peers).not.toContain(AC99_UNREADABLE);
  });

  it('AC-03 in c.test.ts reads covered and cites exactly d.test.ts', async () => {
    const w = await activate99();

    const hover = await acHover(w, ROOT, at('c.test.ts'), 'AC-03');

    expect(hover.text).toContain(DESCRIPTIONS['AC-03']);
    expect(hover.status).toBe(COVERED);
    expect(hover.peers).toEqual(['d.test.ts']);
  });

  it('AC-01 under `@spec refunds` in d.test.ts reads covered and shows no peer list', async () => {
    const w = await activate99();

    // The first `// @ac AC-01` line of d.test.ts is the one under refunds.
    // No other file names refunds, so the criterion is covered by the
    // hovered file alone.
    const hover = await acHover(w, ROOT, at('d.test.ts'), 'AC-01');

    expect(hover.text).toContain(REFUND_ISSUED);
    expect(hover.status).toBe(COVERED);
    expect(hover.text).not.toContain(PEER_HEADING);
  });
});

// ---------------------------------------------------------------------------
// Service folders: the manifest is one level above the open folder
// ---------------------------------------------------------------------------

// A folder with no manifest above it. It stays first in the workspace.
const ANCHOR = '/anchor/notes';

interface Service {
  open: string;
  /** The directory of the manifest, where the folder's CLI runs. */
  cwd: string;
}
const A: Service = { open: '/A/service', cwd: '/A' };
const B: Service = { open: '/B/service', cwd: '/B' };
const hovered = (f: Service): string => `${f.cwd}/${SHARED_HOVERED}`;
const sharedSpecFile = (f: Service): string => `${f.cwd}/service/specs/shared.spec.yaml`;

// The `@ac AC-01` hover in a service folder. Its peer paths are resolved
// against that folder's manifest directory, so `peers` names files of the
// hovering folder by their path under it. An identically named file of the
// other folder resolves to a path that starts with `..` and matches no
// expected list.
function serviceHover(w: Loaded, f: Service): Promise<AnnotationHover> {
  return acHover(w, f.cwd, hovered(f), 'AC-01');
}

// The files the hover lists, as absolute paths, resolved against the
// folder's manifest directory. Without duplicates and sorted.
function citedFiles(hover: AnnotationHover, f: Service): string[] {
  return Array.from(new Set(hover.listed.map(p => path.resolve(f.cwd, p)))).sort();
}

// @ac AC-100
describe('[spec-vscode/AC-100] with one spec ID in two folders, each hover shows its own folder`s verdict', () => {
  const FROM_A = 'From folder A';
  const FROM_B = 'From folder B';

  // First measurement: A's evidence file annotates shared AC-01 and B's
  // holds plain test code.
  function start(): Promise<Loaded> {
    return activateIn([ANCHOR, A.open, B.open], w => {
      w.files.write(`${ANCHOR}/README.md`, 'No specs here.\n');
      materialize(w, A.cwd, ac100Folder(FROM_A, true));
      materialize(w, B.cwd, ac100Folder(FROM_B, false));
    });
  }

  // Second measurement: the annotation moves from A's evidence file to B's
  // on disk, and Run Sync takes in both folders' new reports. The specs and
  // the two hovered files are written again with the same bytes.
  async function exchange(w: Loaded): Promise<void> {
    const hoveredBefore = [w.files.read(hovered(A)), w.files.read(hovered(B))];
    materialize(w, A.cwd, ac100Folder(FROM_A, false));
    materialize(w, B.cwd, ac100Folder(FROM_B, true));
    expect([w.files.read(hovered(A)), w.files.read(hovered(B))]).toEqual(hoveredBefore);
    await runSync(w);
    expect(w.cli.requestsFor('coverage', { cwd: A.cwd })).toHaveLength(2);
    expect(w.cli.requestsFor('coverage', { cwd: B.cwd })).toHaveLength(2);
  }

  async function expectCovered(w: Loaded, f: Service, description: string): Promise<void> {
    const hover = await serviceHover(w, f);
    expect(hover.text).toContain(description);
    expect(hover.status).toBe(COVERED);
    expect(hover.peers).toEqual([AC100_EVIDENCE]);
    // The one cited file is this folder's own evidence file, whether the
    // hover spells it relative to the manifest directory or in full.
    expect(citedFiles(hover, f)).toEqual([`${f.cwd}/${AC100_EVIDENCE}`]);
    expect(await constraintLines(w, sharedSpecFile(f))).toContain(line('AC-01', 'covered'));
  }

  async function expectUncovered(w: Loaded, f: Service, description: string): Promise<void> {
    const hover = await serviceHover(w, f);
    expect(hover.text).toContain(description);
    expect(hover.status).toBe(UNCOVERED);
    expect(hover.text).not.toContain(PEER_HEADING);
    expect(await constraintLines(w, sharedSpecFile(f))).toContain(line('AC-01', 'uncovered'));
  }

  it('first measurement: folder A reads covered and cites its own evidence file', async () => {
    const w = await start();

    await expectCovered(w, A, FROM_A);
  });

  it('first measurement: folder B reads uncovered and shows no peer list', async () => {
    const w = await start();

    await expectUncovered(w, B, FROM_B);
  });

  it('after the annotation moves and Run Sync: folder A reads uncovered and shows no peer list', async () => {
    const w = await start();

    await exchange(w);

    await expectUncovered(w, A, FROM_A);
  });

  it('after the annotation moves and Run Sync: folder B reads covered and cites its own evidence file', async () => {
    const w = await start();

    await exchange(w);

    await expectCovered(w, B, FROM_B);
  });
});

// @ac AC-101
describe('[spec-vscode/AC-101] without a measurement the hovers say not measured, and a failed call changes nothing', () => {
  const A_TEST = at('a.test.ts');

  async function both(w: Loaded): Promise<{ hover: AnnotationHover; constraint: string[] }> {
    return {
      hover: await acHover(w, ROOT, A_TEST, 'AC-01'),
      constraint: await constraintLines(w, SPEC_FILE),
    };
  }

  // Run Sync where the coverage call rejects.
  async function failedRun(w: Loaded): Promise<void> {
    const before = w.cli.requestsFor('coverage', { cwd: ROOT }).length;
    w.cli.coverageFailsToSpawn(ROOT);
    await runSync(w);
    expect(w.cli.requestsFor('coverage', { cwd: ROOT })).toHaveLength(before + 1);
  }

  // Run Sync where coverage returns a report with stop_reason and entries [].
  async function refusal(w: Loaded): Promise<void> {
    const before = w.cli.requestsFor('coverage', { cwd: ROOT }).length;
    w.cli.coverageReturns(ROOT, refusalDocument());
    await runSync(w);
    expect(w.cli.requestsFor('coverage', { cwd: ROOT })).toHaveLength(before + 1);
  }

  it('start: AC-01 reads covered and cites b.test.ts', async () => {
    const w = await activateProject(AC101);

    const { hover } = await both(w);

    expect(hover.status).toBe(COVERED);
    expect(hover.peers).toEqual(['b.test.ts']);
  });

  it('failed run: the verdicts and the peer list stay as they were', async () => {
    const w = await activateProject(AC101);

    await failedRun(w);

    const { hover, constraint } = await both(w);
    expect(hover.status).toBe(COVERED);
    expect(hover.peers).toEqual(['b.test.ts']);
    expect(constraint).toContain(line('AC-02', 'uncovered'));
  });

  it('refusal: the `@ac` hover keeps the description, reads not measured and cites no peer', async () => {
    const w = await activateProject(AC101);
    await failedRun(w);

    await refusal(w);

    const { hover } = await both(w);
    expect(hover.text).toContain(DESCRIPTIONS['AC-01']);
    expect(hover.status).toBe(NOT_MEASURED);
    expect(hover.text).not.toContain(PEER_HEADING);
  });

  it('refusal: the constraint hover reads not measured for both criteria', async () => {
    const w = await activateProject(AC101);
    await failedRun(w);

    await refusal(w);

    const { constraint } = await both(w);
    expect(constraint).toContain(line('AC-01', 'not measured'));
    expect(constraint).toContain(line('AC-02', 'not measured'));
  });

  it('recovery: Run Sync with the start report restores the verdicts and the peer list', async () => {
    const w = await activateProject(AC101);
    await failedRun(w);
    await refusal(w);
    const before = w.cli.requestsFor('coverage', { cwd: ROOT }).length;
    w.cli.coverageReturns(ROOT, coverageDocument(AC101.report));

    await runSync(w);

    expect(w.cli.requestsFor('coverage', { cwd: ROOT })).toHaveLength(before + 1);
    const { hover, constraint } = await both(w);
    expect(hover.status).toBe(COVERED);
    expect(hover.peers).toEqual(['b.test.ts']);
    expect(constraint).toContain(line('AC-02', 'uncovered'));
  });
});

// @ac AC-102
describe('[spec-vscode/AC-102] peer evidence is as of the last completed measurement', () => {
  const A_TEST = at('a.test.ts');
  const B_TEST = at('b.test.ts');

  const hoverA = (w: Loaded): Promise<AnnotationHover> => acHover(w, ROOT, A_TEST, 'AC-01');

  // b.test.ts is rewritten on disk to annotate AC-02 only. Nothing is saved
  // through the host and no coverage run is started.
  function edit(w: Loaded): void {
    w.files.write(B_TEST, AC102_REFRESHED.files['b.test.ts']);
  }

  // A completed report is taken in through Run Sync.
  async function refresh(w: Loaded): Promise<void> {
    w.cli.coverageReturns(ROOT, coverageDocument(AC102_REFRESHED.report));
    await runSync(w);
    expect(w.cli.requestsFor('coverage', { cwd: ROOT })).toHaveLength(2);
  }

  // One hover request, and what the product started while it ran. The wait
  // after the hover catches a read or a CLI call the request put off to a
  // later turn of the event loop.
  async function counted(w: Loaded): Promise<{ hover: AnnotationHover; cliRequests: number; peerFileReads: number }> {
    const reads = (): number => w.files.readsOf(A_TEST) + w.files.readsOf(B_TEST);
    const cliBefore = w.cli.requests.length;
    const readsBefore = reads();
    const hover = await hoverA(w);
    await w.settle();
    return { hover, cliRequests: w.cli.requests.length - cliBefore, peerFileReads: reads() - readsBefore };
  }

  it('start: the hover cites b.test.ts', async () => {
    const w = await activateProject(AC102_START);

    const hover = await hoverA(w);

    expect(hover.status).toBe(COVERED);
    expect(hover.peers).toEqual(['b.test.ts']);
  });

  it('after the edit, with no new measurement, b.test.ts is still cited', async () => {
    const w = await activateProject(AC102_START);

    edit(w);

    const hover = await hoverA(w);
    expect(hover.status).toBe(COVERED);
    expect(hover.peers).toEqual(['b.test.ts']);
  });

  it('after the next completed measurement the hover reads covered and shows no peer list', async () => {
    const w = await activateProject(AC102_START);
    edit(w);

    await refresh(w);

    const hover = await hoverA(w);
    expect(hover.text).toContain(DESCRIPTIONS['AC-01']);
    expect(hover.status).toBe(COVERED);
    expect(hover.text).not.toContain(PEER_HEADING);
  });

  it('no hover request starts a CLI request or reads a.test.ts or b.test.ts', async () => {
    const w = await activateProject(AC102_START);
    // The counter sees the product's reads: b.test.ts was read when the
    // first measurement was taken in.
    const readsAtStart = w.files.readsOf(B_TEST);
    expect(readsAtStart).toBeGreaterThan(0);

    const first = await counted(w);
    edit(w);
    const second = await counted(w);
    await refresh(w);
    // The second measurement read b.test.ts again, outside any hover.
    expect(w.files.readsOf(B_TEST)).toBeGreaterThan(readsAtStart);
    const third = await counted(w);

    expect(first.hover.peers).toEqual(['b.test.ts']);
    expect(second.hover.peers).toEqual(['b.test.ts']);
    expect(third.hover.status).toBe(COVERED);
    expect({ cliRequests: first.cliRequests, peerFileReads: first.peerFileReads }).toEqual({
      cliRequests: 0,
      peerFileReads: 0,
    });
    expect({ cliRequests: second.cliRequests, peerFileReads: second.peerFileReads }).toEqual({
      cliRequests: 0,
      peerFileReads: 0,
    });
    expect({ cliRequests: third.cliRequests, peerFileReads: third.peerFileReads }).toEqual({
      cliRequests: 0,
      peerFileReads: 0,
    });
  });
});

// @ac AC-103
describe('[spec-vscode/AC-103] while a refresh is unpublished, verdicts are new and peer files are the published ones', () => {
  const A_TEST = at('a.test.ts');
  const B_TEST = at('b.test.ts');

  interface Refresh {
    w: Loaded;
    held: HeldRequest;
    /** The save in flight. It resolves only after the held parse is released. */
    saved: Promise<void>;
  }

  // Start state, then the change, stopped where the index-build parse of the
  // new measurement is held.
  async function saveAndHold(): Promise<Refresh> {
    const w = await activateProject(AC103_START);
    const parsesAtStart = w.cli.requestsFor('parse', { file: SPEC_FILE }).length;

    // c.test.ts is renamed to d.test.ts on disk. a.test.ts and b.test.ts are
    // untouched.
    w.files.rename(at('c.test.ts'), at('d.test.ts'));
    // AC-01 is removed from the spec file.
    const changed = AC103_CHANGED.specs['specs/payments.spec.yaml'];
    w.files.write(SPEC_FILE, allFiles(AC103_CHANGED)['specs/payments.spec.yaml']);
    w.cli.parseReturns(SPEC_FILE, parseDocument(SPEC_FILE, changed));
    w.cli.coverageReturns(ROOT, coverageDocument(AC103_CHANGED.report));

    const held = w.cli.holdNextParseAfterCoverage(SPEC_FILE);
    const saved = w.host.save(SPEC_FILE);
    await w.settle(() => held.hasArrived());

    // The save took in the new report and then asked for the spec file
    // again. That request is the one held.
    expect(w.cli.requestsFor('coverage', { cwd: ROOT })).toHaveLength(2);
    expect(w.cli.requestsFor('coverage', { cwd: ROOT })[1].state).toBe('answered');
    expect(held.hasArrived()).toBe(true);
    // Every earlier request of the save was answered: only one is held.
    expect(w.cli.requests.filter(r => r.state !== 'answered')).toHaveLength(1);
    expect(w.cli.requestsFor('parse', { file: SPEC_FILE }).length).toBeGreaterThan(parsesAtStart);
    return { w, held, saved };
  }

  async function release(r: Refresh): Promise<void> {
    r.held.release();
    await r.saved;
    await r.w.settle();
  }

  it('held: AC-01, which the new report no longer measures, keeps its description and reads not measured', async () => {
    const r = await saveAndHold();

    const hover = await acHover(r.w, ROOT, A_TEST, 'AC-01');

    expect(hover.text).toContain(DESCRIPTIONS['AC-01']);
    expect(hover.status).toBe(NOT_MEASURED);
    expect(hover.text).not.toContain(PEER_HEADING);
    await release(r);
  });

  it('held: AC-02 reads covered and cites c.test.ts, the peer of the published evidence', async () => {
    const r = await saveAndHold();

    const hover = await acHover(r.w, ROOT, B_TEST, 'AC-02');

    expect(hover.status).toBe(COVERED);
    expect(hover.peers).toEqual(['c.test.ts']);
    await release(r);
  });

  it('held: the constraint hover reads AC-01 not measured and AC-02 covered', async () => {
    const r = await saveAndHold();

    const lines = await constraintLines(r.w, SPEC_FILE);

    expect(lines).toContain(line('AC-01', 'not measured'));
    expect(lines).toContain(line('AC-02', 'covered'));
    await release(r);
  });

  it('released: AC-01 has no hover, and AC-02 reads covered and cites d.test.ts', async () => {
    const r = await saveAndHold();
    // The state the release has to change: AC-01 still has a hover.
    expect((await acHover(r.w, ROOT, A_TEST, 'AC-01')).text).toContain(DESCRIPTIONS['AC-01']);

    await release(r);

    expect((await acHover(r.w, ROOT, A_TEST, 'AC-01')).text).toBeUndefined();
    const hover = await acHover(r.w, ROOT, B_TEST, 'AC-02');
    expect(hover.text).toContain(DESCRIPTIONS['AC-02']);
    expect(hover.status).toBe(COVERED);
    expect(hover.peers).toEqual(['d.test.ts']);
  });

  it('released: the constraint hover no longer names AC-01 and reads AC-02 covered', async () => {
    const r = await saveAndHold();

    await release(r);

    const lines = await constraintLines(r.w, SPEC_FILE);
    expect(lines).toContain(line('AC-02', 'covered'));
    expect(lines.filter(l => /(?<![A-Za-z0-9-])AC-01(?![0-9])/.test(l))).toEqual([]);
  });

  // The verdict of AC-01 turns from uncovered to covered between two
  // measurements, and both list the same two test files. The evidence
  // published with the first one already holds b.test.ts as a listed file
  // that references payments AC-01. So the peer is cited as soon as the
  // current report says covered, before the second build is published.
  it('a criterion that turns from uncovered to covered cites b.test.ts while the refresh is held, and after it', async () => {
    // First measurement. The spec is tier 1 and the recorded result of AC-01
    // is failing, so the CLI reports the criterion uncovered and still lists
    // both annotated files.
    const w = await activateProject(RESULT_FAILING);
    const hoverA = (): Promise<AnnotationHover> => acHover(w, ROOT, A_TEST, 'AC-01');

    const initial = await hoverA();
    expect(initial.text).toContain(DESCRIPTIONS['AC-01']);
    expect(initial.status).toBe(UNCOVERED);
    expect(initial.text).not.toContain(PEER_HEADING);

    // Second measurement. Only the recorded result changes, to passing. The
    // spec file and both test files keep their bytes.
    const unchanged = [SPEC_FILE, A_TEST, B_TEST];
    const before = unchanged.map(f => w.files.read(f));
    materialize(w, ROOT, RESULT_PASSING);
    expect(unchanged.map(f => w.files.read(f))).toEqual(before);

    // Run Sync takes in the new report. The parse that builds the index is
    // held, so the new index and the new evidence are not published.
    const held = w.cli.holdNextParseAfterCoverage(SPEC_FILE);
    const refresh = w.host.executeCommand('specter.runSync');
    await w.settle(() => held.hasArrived());
    expect(w.cli.requestsFor('coverage', { cwd: ROOT })).toHaveLength(2);
    expect(w.cli.requestsFor('coverage', { cwd: ROOT })[1].state).toBe('answered');
    expect(held.hasArrived()).toBe(true);
    expect(w.cli.requests.filter(r => r.state !== 'answered')).toHaveLength(1);

    // Held: the verdict is the current report's, and the peer is the one the
    // published evidence holds.
    const whileHeld = await hoverA();
    expect(whileHeld.text).toContain(DESCRIPTIONS['AC-01']);
    expect(whileHeld.status).toBe(COVERED);
    expect(whileHeld.peers).toEqual(['b.test.ts']);

    held.release();
    await refresh;
    await w.settle();

    // Published: the same verdict and the same peer.
    const published = await hoverA();
    expect(published.text).toContain(DESCRIPTIONS['AC-01']);
    expect(published.status).toBe(COVERED);
    expect(published.peers).toEqual(['b.test.ts']);
  });
});

// C-38, Timing: peer evidence is published with the index under the rules of
// C-37. The sequences are those of the AC-97 tests in
// specIndexContract.test.ts. Here the older and the newer measurement name
// different peer files, and the peer names are what is asserted.
// @ac AC-103
describe('[spec-vscode/AC-103] peer evidence of an older measurement or a removed folder is never published', () => {
  it('superseded build: after two refreshes the hover cites the newer measurement`s peer, never the older one`s', async () => {
    const A_TEST = at('a.test.ts');
    const w = await activateProject(SUPERSEDED_OLDER);
    // The start state cites the old peer, so its absence below is a change.
    expect((await acHover(w, ROOT, A_TEST, 'AC-01')).peers).toEqual(['old.test.ts']);

    // The older measurement. Its report, fixed on arrival, lists two specs
    // and the peer old.test.ts.
    const held = w.cli.holdNextCoverage(ROOT);
    const older = w.host.executeCommand('specter.runSync');
    await w.settle(() => held.hasArrived());
    expect(held.hasArrived()).toBe(true);

    // On disk the annotation moves from old.test.ts to new.test.ts and the
    // other spec file is deleted. The newer measurement starts while the
    // older report is still held. Its report lists one spec, so its build
    // needs fewer parse calls than the older one.
    for (const [rel, text] of Object.entries(allFiles(SUPERSEDED_NEWER))) w.files.write(at(rel), text);
    w.files.remove(at('specs/other.spec.yaml'));
    w.cli.coverageReturns(ROOT, coverageDocument(SUPERSEDED_NEWER.report));
    const newer = w.host.executeCommand('specter.runSync');
    await w.settle();
    expect(w.cli.requestsFor('coverage', { cwd: ROOT })).toHaveLength(2);

    held.release();
    await Promise.all([older, newer]);
    await w.settle();

    expect(w.cli.requestsFor('coverage', { cwd: ROOT })).toHaveLength(3);
    const hover = await acHover(w, ROOT, A_TEST, 'AC-01');
    expect(hover.text).toContain(DESCRIPTIONS['AC-01']);
    expect(hover.status).toBe(COVERED);
    expect(hover.peers).toEqual(['new.test.ts']);
    expect(hover.listed.join('\n')).not.toContain('old.test.ts');
  });

  const OLD_PEER = 'service/checks/old-peer.test.ts';
  const NEW_PEER = 'service/checks/new-peer.test.ts';
  const draft = (f: Service): string => `${f.cwd}/${SERVICE_DRAFT}`;

  // Folder B as its old instance measures it, and as its replacement does:
  // the annotation moves from old-peer.test.ts to new-peer.test.ts.
  const oldB = (extra: boolean): HoverWorkspace =>
    serviceFolder({
      description: 'B old',
      checks: { 'old-peer.test.ts': true, 'new-peer.test.ts': false },
      extra,
      draft: true,
    });
  const newB = (extra: boolean): HoverWorkspace =>
    serviceFolder({
      description: 'B new',
      checks: { 'old-peer.test.ts': false, 'new-peer.test.ts': true },
      extra,
      draft: true,
    });

  // A, which never changes, and B as its old instance. The draft spec file
  // of B is outside specs_dir. Saving it measures B and no other folder.
  async function startWithOldB(extra: boolean): Promise<Loaded> {
    const w = await activateIn([A.open, B.open], w0 => {
      materialize(w0, A.cwd, ac100Folder('From folder A', true));
      materialize(w0, B.cwd, oldB(extra));
      w0.cli.parseReturns(draft(B), parseDocument(draft(B), SERVICE_CONSUMER_SPEC));
    });
    const inB = await serviceHover(w, B);
    expect(inB.text).toContain('B old');
    expect(inB.peers).toEqual([OLD_PEER]);
    return w;
  }

  async function expectNewPeerOnly(w: Loaded): Promise<void> {
    const inB = await serviceHover(w, B);
    expect(inB.text).toContain('B new');
    expect(inB.status).toBe(COVERED);
    expect(inB.peers).toEqual([NEW_PEER]);
    expect(citedFiles(inB, B)).toEqual([`${B.cwd}/${NEW_PEER}`]);
    expect(inB.listed.join('\n')).not.toContain('old-peer');
  }

  it('folder replaced, two specs: after the old instance`s held work is released, the hover cites only the new instance`s peer', async () => {
    const extraSpecFile = `${B.cwd}/service/specs/extra.spec.yaml`;
    const w = await startWithOldB(true);

    // A measurement of the old B is in progress. Its report lists
    // old-peer.test.ts. Whichever spec file its build reads first is held.
    // So is its read of old-peer.test.ts, if it reads the file through an
    // asynchronous entry point: a removed folder's client starts no CLI
    // call, so that read is the one piece of old work that can still be in
    // flight when the new B publishes.
    const holds = [w.cli.holdNextParse(sharedSpecFile(B)), w.cli.holdNextParse(extraSpecFile)];
    const oldRead = w.files.holdNextRead(`${B.cwd}/${OLD_PEER}`);
    const measurement = w.host.save(draft(B));
    const stopped = (): boolean => holds.some(h => h.hasArrived()) || oldRead.hasArrived();
    await w.settle(stopped);
    expect(stopped()).toBe(true);

    // B is removed. If the old build goes on to its other spec file, that
    // call is held too. A hold nothing arrived for is dropped.
    await w.host.changeWorkspaceFolders({ remove: [B.open] });
    await w.settle();
    for (const h of holds) w.cli.dropHold(h);
    w.files.dropReadHold(oldRead);

    // On disk the annotation moves to new-peer.test.ts. B is added again at
    // the same path and completes its own build.
    materialize(w, B.cwd, newB(true));
    await w.host.changeWorkspaceFolders({ add: [B.open] });
    await w.settle();
    await expectNewPeerOnly(w);

    // Everything the old instance was still owed arrives last.
    for (const h of holds) {
      if (h.hasArrived()) expect(() => h.release()).not.toThrow();
    }
    if (oldRead.hasArrived()) oldRead.release();
    await measurement;
    await w.settle();

    await expectNewPeerOnly(w);
    expect((await serviceHover(w, A)).peers).toEqual([AC100_EVIDENCE]);
  });

  it('folder replaced, answer already delivered: the old instance`s report gives the new instance no peer', async () => {
    const w = await startWithOldB(false);

    // A measurement of the old B. Its coverage answer, which lists
    // old-peer.test.ts, is held.
    const old = w.cli.holdNextCoverage(B.cwd);
    const save = w.host.save(draft(B));
    await w.settle(() => old.hasArrived());
    expect(old.hasArrived()).toBe(true);

    // The answers the new B will get are scripted now. The disk still holds
    // the old state.
    scriptCli(w, B.cwd, newB(false));

    // If the old instance still reads old-peer.test.ts for that report,
    // through an asynchronous entry point, the read is held. Its outcome is
    // fixed first, so it carries the annotation the file held then.
    const oldRead = w.files.holdNextRead(`${B.cwd}/${OLD_PEER}`);

    // No `await` between these four lines: they run in one turn. The old
    // answer is delivered, and before the code that waits for it can run, B
    // is removed and added again. The new B's first measurement is held.
    old.release();
    const removed = w.host.changeWorkspaceFoldersAtAnyTime({ remove: [B.open] });
    const fresh = w.cli.holdNextCoverage(B.cwd);
    const added = w.host.changeWorkspaceFoldersAtAnyTime({ add: [B.open] });
    await w.settle(() => fresh.hasArrived());
    expect(fresh.hasArrived()).toBe(true);
    await w.settle();

    // The new B has no measurement yet and its index is empty, so it has no
    // annotation hover at all: nothing of the old instance shows, not even
    // its description under a `not measured` status. A's hover is unchanged.
    const waiting = await serviceHover(w, B);
    expect(waiting.text).toBeUndefined();
    expect((await serviceHover(w, A)).peers).toEqual([AC100_EVIDENCE]);

    // On disk the annotation moves to new-peer.test.ts, and the new B's
    // measurement completes.
    w.files.dropReadHold(oldRead);
    writeFiles(w, B.cwd, newB(false));
    fresh.release();
    await Promise.all([removed, added]);
    await w.settle();
    await expectNewPeerOnly(w);

    // Whatever the old instance was still reading arrives last.
    if (oldRead.hasArrived()) oldRead.release();
    await save;
    await w.settle();

    await expectNewPeerOnly(w);
  });

  // Two Run Sync commands, the newer one started before the older one has
  // ended. A product may run them overlapped or one after the other. Where
  // they overlap, each schedule lets the older build end after the newer
  // measurement was taken in. The newer measurement is empty. Once both runs
  // have ended there is no hover, and anything the older build publishes
  // over it shows as a hover that comes back.
  interface Superseded {
    /** The older Run Sync, then the newer one. */
    runs: Array<Promise<unknown>>;
    /** The older build's read of b.test.ts, when it is still held. */
    read?: HeldRead;
    /** The older build's parse of the spec file, when it starts after the newer coverage answer. */
    parse: HeldRequest;
  }

  const PEER = at('b.test.ts');
  const startSync = (w: Loaded): Promise<unknown> => w.host.executeCommand('specter.runSync');
  const coverageRuns = (w: Loaded): CliRequest[] => w.cli.requestsFor('coverage', { cwd: ROOT });

  // What the newer measurement finds: the manifest names a directory with no
  // spec file, so the report is complete and has no entry. The spec file and
  // the test files stay on disk, and a parse of the spec file still succeeds.
  function scriptEmptyMeasurement(w: Loaded): void {
    w.files.write(at('specter.yaml'), NO_SPECS_MANIFEST_TEXT);
    w.cli.coverageReturns(ROOT, emptyMeasurementDocument());
  }

  // The older build waits on its read of a peer file. Where the commands
  // overlap, the newer coverage call runs and is answered meanwhile. The
  // read is released by the test body.
  async function readHeldAcross(w: Loaded): Promise<Superseded> {
    const read = w.files.holdNextRead(PEER);
    const older = startSync(w);
    await w.settle(() => read.hasArrived());
    expect(coverageRuns(w)).toHaveLength(2);
    expect(coverageRuns(w)[1].state).toBe('answered');

    const parse = w.cli.holdNextParseAfterCoverage(SPEC_FILE);
    scriptEmptyMeasurement(w);
    const newer = startSync(w);
    await w.settle();
    return { runs: [older, newer], read, parse };
  }

  // The older build waits on its read of a peer file, outside the CLI queue.
  // Where the commands overlap, the newer coverage call starts and is held.
  // The read is then released, so the older build's next CLI call waits
  // behind the newer coverage call. A product that runs one Run Sync at a
  // time starts no newer coverage call while the read is held. The read is
  // then released with no coverage call held, and the two runs end in turn.
  async function parseQueuedBehind(w: Loaded): Promise<Superseded> {
    const read = w.files.holdNextRead(PEER);
    const older = startSync(w);
    await w.settle(() => read.hasArrived());
    expect(coverageRuns(w)).toHaveLength(2);
    expect(coverageRuns(w)[1].state).toBe('answered');

    const parse = w.cli.holdNextParseAfterCoverage(SPEC_FILE);
    const newerCoverage = w.cli.holdNextCoverage(ROOT);
    scriptEmptyMeasurement(w);
    const newer = startSync(w);
    await w.settle(() => newerCoverage.hasArrived());
    const newerCoverageHeld = newerCoverage.hasArrived();
    if (!newerCoverageHeld) w.cli.dropHold(newerCoverage);

    if (read.hasArrived()) read.release();
    else w.files.dropReadHold(read);
    await w.settle();
    if (newerCoverageHeld) {
      // CLI calls of one folder stay serialized (C-04): the held coverage
      // call is the only one not answered, and the older parse has not
      // started.
      expect(parse.hasArrived()).toBe(false);
      expect(w.cli.requests.filter(r => r.state !== 'answered')).toHaveLength(1);

      newerCoverage.release();
      await w.settle();
    }
    return { runs: [older, newer], parse };
  }

  // The older coverage answer is held and the newer Run Sync waits behind
  // it. Where the commands overlap, the newer coverage call is already in
  // the client's queue when the older build asks for its parse. No read is
  // held, so this order does not depend on how the product reads test files.
  async function syncQueuedBehind(w: Loaded): Promise<Superseded> {
    const olderCoverage = w.cli.holdNextCoverage(ROOT);
    const older = startSync(w);
    await w.settle(() => olderCoverage.hasArrived());
    expect(olderCoverage.hasArrived()).toBe(true);

    const parse = w.cli.holdNextParseAfterCoverage(SPEC_FILE);
    scriptEmptyMeasurement(w);
    const newer = startSync(w);
    await w.settle();
    expect(coverageRuns(w)).toHaveLength(2);

    olderCoverage.release();
    await w.settle();
    return { runs: [older, newer], parse };
  }

  it.each<[string, (w: Loaded) => Promise<Superseded>]>([
    ['the older build`s peer read is released after the newer measurement', readHeldAcross],
    ['the older build`s parse waits behind the newer coverage call', parseQueuedBehind],
    ['the newer Run Sync waits behind the older coverage call', syncQueuedBehind],
  ])('superseded by an empty measurement, %s: the older build brings no hover back', async (_schedule, stage) => {
    const A_TEST = at('a.test.ts');
    const w = await activateProject(AC101);
    const hoverA = (): Promise<AnnotationHover> => acHover(w, ROOT, A_TEST, 'AC-01');
    const expectStartState = async (): Promise<void> => {
      const hover = await hoverA();
      expect(hover.text).toContain(DESCRIPTIONS['AC-01']);
      expect(hover.status).toBe(COVERED);
      expect(hover.peers).toEqual(['b.test.ts']);
    };
    // The start state has a hover with content, so its absence below is a
    // change.
    await expectStartState();

    // The older measurement is the start report again. The newer one is
    // empty. It is taken in before the older build ends, or after it when
    // the product runs the commands one after the other.
    const { runs, read, parse } = await stage(w);

    // Whatever the older build still waits for arrives now.
    if (read) {
      if (read.hasArrived()) read.release();
      else w.files.dropReadHold(read);
      await w.settle();
    }
    if (parse.hasArrived()) parse.release();
    else w.cli.dropHold(parse);
    await Promise.all(runs);
    await w.settle();
    // Both commands ran their coverage call, in either order of work.
    expect(coverageRuns(w)).toHaveLength(3);
    expect(coverageRuns(w)[2].state).toBe('answered');

    // Both runs have ended and the empty measurement is the newest one, so
    // the index is empty: no hover at all, not even the old description
    // under a `not measured` status.
    expect((await hoverA()).text).toBeUndefined();

    // The folder still answers: the next completed measurement brings the
    // hover back, so the check above saw an emptied index.
    writeFiles(w, ROOT, AC101);
    w.cli.coverageReturns(ROOT, coverageDocument(AC101.report));
    await runSync(w);
    expect(coverageRuns(w)).toHaveLength(4);
    await expectStartState();
  });
});
