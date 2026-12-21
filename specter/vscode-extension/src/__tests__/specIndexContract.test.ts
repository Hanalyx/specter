// @spec spec-vscode
//
// The spec index contract: spec-vscode C-37, AC-91 to AC-97.
//
// Every test runs the real activate() and the real index construction. The
// host is a stand-in for the `vscode` module and the CLI is a stand-in for
// child_process.execFile, so the real SpecterClient runs above it. Results
// are read only through what activation registers: the completion, hover,
// definition and CodeLens providers, the registered commands, the save
// handler and the workspace-folder change handler, and through what those
// write (the clipboard, the Insights webview HTML).
//
// No test builds an index, imports the index builder or reads a module
// variable. specIndexHarness.ts holds the stand-ins and SPEC-INDEX-INTERFACE.md says
// what they recognize.
//
// planBinaryResolution is replaced, as in activationFlow.test.ts, so no test
// probes PATH, the home directory or the network.

import {
  addSpec,
  coverageDocument,
  coverageEntry,
  parseDocument,
  parseErrorDocument,
  refusalDocument,
  serviceFolderFiles,
  specYaml,
  testFileText,
  MANIFEST_TEXT,
  SERVICE_CONSUMER,
  Uri,
} from './specIndexHarness';
import type { CliStandIn, SpecFixture, World } from './specIndexHarness';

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

// A fresh copy of the extension and of the stand-ins. resetModules, and not
// isolateModules: the product calls require('fs') and require('child_process')
// at run time, and those calls must reach the same stand-ins as the test.
function load(): Loaded {
  jest.resetModules();
  const harness = require('./specIndexHarness');
  const discovery = require('../binaryDiscovery');
  const pkg = require('../../package.json');
  const w: World = harness.world;
  // A CLI the user already has on PATH: nothing to download or write.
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
// The checks at the end separate a broken setup from a broken product: the
// run reached provider registration and asked the CLI for every folder's
// coverage.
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

// ---------------------------------------------------------------------------
// Reading results
// ---------------------------------------------------------------------------

// `C-02` is a substring of `AC-02`, so IDs are matched as whole tokens.
function tokenIndex(text: string, id: string): number {
  const m = new RegExp(`(?<![A-Za-z0-9-])${id}(?![0-9])`).exec(text);
  return m ? m.index : -1;
}

function names(text: string, id: string): boolean {
  return tokenIndex(text, id) >= 0;
}

// The IDs of `ids` that the text names, in the order the text names them.
function orderIn(text: string, ids: string[]): string[] {
  return ids
    .filter(id => names(text, id))
    .sort((a, b) => tokenIndex(text, a) - tokenIndex(text, b));
}

// `@spec` completion at the end of the n-th `// @spec ` in the file.
function specCompletion(w: Loaded, file: string): Promise<string[]> {
  return w.host.completionLabels(file, w.host.locate(file, '// @spec ', { offset: '// @spec '.length }));
}

// `@ac` completion right after the n-th `// @ac ` in the file.
function acCompletion(w: Loaded, file: string, occurrence = 0): Promise<string[]> {
  return w.host.completionLabels(
    file,
    w.host.locate(file, '// @ac ', { occurrence, offset: '// @ac '.length }),
  );
}

// Hover on the criterion ID of the n-th `// @ac <id>` line in the file.
function acHover(w: Loaded, file: string, ac: string, occurrence = 0): Promise<string | undefined> {
  return w.host.hoverText(file, w.host.locate(file, `// @ac ${ac}`, { occurrence, offset: '// @ac '.length + 1 }));
}

function sorted(ids: string[]): string[] {
  return [...ids].sort();
}

// The verdict the CodeLens shows for the criterion declared on `id: <ac>` in
// a spec file. Exactly one lens must sit on that line.
async function lensVerdict(w: Loaded, file: string, ac: string): Promise<string> {
  const line = w.host.locate(file, `id: ${ac}`).line;
  const onLine = (await w.host.codeLenses(file)).filter(l => l.line === line);
  expect(onLine).toHaveLength(1);
  const title = onLine[0].title;
  if (/uncovered|circle-slash/.test(title)) return 'uncovered';
  if (/covered|\$\(check\)/.test(title)) return 'covered';
  return `unreadable CodeLens title: ${title}`;
}

// Hover on the constraint ID of the `id: C-01` line of a spec file.
function constraintHover(w: Loaded, file: string): Promise<string | undefined> {
  return w.host.hoverText(file, w.host.locate(file, 'id: C-01', { offset: 5 }));
}

// Run Copy Spec Context with `file` active. Returns what this one run wrote
// to the clipboard and which warnings it showed.
async function copySpecContext(w: Loaded, file: string): Promise<{ copied: string[]; warnings: string[] }> {
  const clipboardBefore = w.host.clipboard.length;
  const warningsBefore = w.host.messages.warning.length;
  w.host.setActiveEditor(file);
  await w.host.executeCommand('specter.copySpecContext');
  return {
    copied: w.host.clipboard.slice(clipboardBefore),
    warnings: w.host.messages.warning.slice(warningsBefore),
  };
}

// ---------------------------------------------------------------------------
// One-folder workspace
// ---------------------------------------------------------------------------

const ROOT = '/work/project';
const MANIFEST = `${ROOT}/specter.yaml`;
const TEST_FILE = `${ROOT}/src/parser.test.ts`;
const SIMPLE_FILE = `${ROOT}/specs/test-simple.spec.yaml`;
const SIMPLE_RELATIVE = 'specs/test-simple.spec.yaml';

const VALID_SPECAST = 'Parser returns a valid SpecAST';

// AC-91's spec. Constraints and criteria are deliberately not in ID order.
const TEST_SIMPLE: SpecFixture = {
  id: 'test-simple',
  tier: 2,
  status: 'review',
  constraints: [
    { id: 'C-02', description: 'MUST reject an empty document' },
    { id: 'C-01', description: 'MUST return a valid SpecAST' },
  ],
  criteria: [
    { id: 'AC-02', description: 'Parser rejects an empty document', references: ['C-02'] },
    { id: 'AC-01', description: VALID_SPECAST, references: ['C-01'] },
    { id: 'AC-03', description: 'Parser reports the file name', references: ['C-01', 'C-02'] },
  ],
};

// A spec with one constraint and the criteria given, each referencing it.
function smallSpec(id: string, criteria: Record<string, string>, tier = 2): SpecFixture {
  return {
    id,
    tier,
    status: 'approved',
    constraints: [{ id: 'C-01', description: `MUST hold for ${id}` }],
    criteria: Object.entries(criteria).map(([ac, description]) => ({
      id: ac,
      description,
      references: ['C-01'],
    })),
  };
}

// A spec file whose name is not its spec ID: specs/billing.spec.yaml declares
// `invoice`. The report names that path for `invoice`. A second spec, `alpha`,
// comes first in the report and has the opposite verdict on each criterion.
const ALPHA_FILE = `${ROOT}/specs/alpha.spec.yaml`;
const BILLING_FILE = `${ROOT}/specs/billing.spec.yaml`;

function activateWithBilling(): Promise<Loaded> {
  return activateIn([ROOT], w => {
    w.files.write(MANIFEST, MANIFEST_TEXT);
    addSpec(w, ALPHA_FILE, smallSpec('alpha', { 'AC-01': 'Alpha criterion one', 'AC-02': 'Alpha criterion two' }));
    addSpec(
      w,
      BILLING_FILE,
      smallSpec('invoice', { 'AC-01': 'Invoice criterion one', 'AC-02': 'Invoice criterion two' }),
    );
    // One annotation per covered criterion, so the real CLI returns the
    // report scripted below. `invoice` comes first: the `@ac` completion in
    // this file is asked under `@spec invoice`.
    w.files.write(
      TEST_FILE,
      testFileText([
        { spec: 'invoice', ac: 'AC-02' },
        { spec: 'alpha', ac: 'AC-01' },
      ]),
    );
    w.cli.coverageReturns(
      ROOT,
      coverageDocument([
        {
          specId: 'alpha',
          tier: 2,
          covered: ['AC-01'],
          uncovered: ['AC-02'],
          specFile: 'specs/alpha.spec.yaml',
          testFiles: ['src/parser.test.ts'],
        },
        {
          specId: 'invoice',
          tier: 2,
          covered: ['AC-02'],
          uncovered: ['AC-01'],
          specFile: 'specs/billing.spec.yaml',
          testFiles: ['src/parser.test.ts'],
        },
      ]),
    );
  });
}

// @ac AC-91
describe('[spec-vscode/AC-91] providers and Copy Spec Context return the spec file content', () => {
  // Outside specs/, so the real CLI would not measure it either: the report
  // lists test-simple alone.
  const CONSUMER_FILE = `${ROOT}/drafts/consumer.spec.yaml`;
  const CONSUMER: SpecFixture = {
    ...smallSpec('consumer', { 'AC-01': 'Consumer calls the parser' }, 3),
    dependsOn: ['test-simple'],
  };

  // The workspace and CLI of AC-91. `parseAnswer` is what `parse --json`
  // writes for the spec file: its content by default.
  function arrange(w: Loaded, parseAnswer = parseDocument(SIMPLE_FILE, TEST_SIMPLE)): void {
    w.files.write(MANIFEST, MANIFEST_TEXT);
    addSpec(w, SIMPLE_FILE, TEST_SIMPLE);
    // The second spec file. The report does not list it.
    addSpec(w, CONSUMER_FILE, CONSUMER);
    w.files.write(TEST_FILE, testFileText([{ spec: 'test-simple', ac: 'AC-01' }]));
    w.cli.parseReturns(SIMPLE_FILE, parseAnswer);
    w.cli.coverageReturns(
      ROOT,
      coverageDocument([
        {
          specId: 'test-simple',
          tier: 2,
          covered: ['AC-01'],
          uncovered: ['AC-02', 'AC-03'],
          specFile: SIMPLE_RELATIVE,
          testFiles: ['src/parser.test.ts'],
        },
      ]),
    );
  }

  it('`@ac` completion lists the criteria in file order', async () => {
    const w = await activateIn([ROOT], arrange);

    expect(await acCompletion(w, TEST_FILE)).toEqual(['AC-02', 'AC-01', 'AC-03']);
  });

  it('the `@ac` hover carries the criterion description', async () => {
    const w = await activateIn([ROOT], arrange);

    expect(await acHover(w, TEST_FILE, 'AC-01')).toContain(VALID_SPECAST);
  });

  it('each constraint hover names the criteria that reference it, in file order, and no other', async () => {
    const w = await activateIn([ROOT], arrange);
    const criteria = ['AC-01', 'AC-02', 'AC-03'];

    const c01 = await w.host.hoverText(SIMPLE_FILE, w.host.locate(SIMPLE_FILE, 'id: C-01', { offset: 5 }));
    expect(c01).toBeDefined();
    expect(orderIn(c01!, criteria)).toEqual(['AC-01', 'AC-03']);
    expect(names(c01!, 'AC-02')).toBe(false);

    const c02 = await w.host.hoverText(SIMPLE_FILE, w.host.locate(SIMPLE_FILE, 'id: C-02', { offset: 5 }));
    expect(c02).toBeDefined();
    expect(orderIn(c02!, criteria)).toEqual(['AC-02', 'AC-03']);
    expect(names(c02!, 'AC-01')).toBe(false);
  });

  it('go-to-definition resolves a constraint and a spec reference to the absolute spec file', async () => {
    const w = await activateIn([ROOT], arrange);

    // C-01 where AC-01 references it.
    const onConstraint = w.host.locate(SIMPLE_FILE, 'references_constraints: [C-01]', {
      offset: 'references_constraints: ['.length + 1,
    });
    expect(await w.host.definitionFiles(SIMPLE_FILE, onConstraint)).toEqual([SIMPLE_FILE]);

    // test-simple where the second spec file depends on it.
    const onSpecReference = w.host.locate(CONSUMER_FILE, 'spec_id: test-simple', {
      offset: 'spec_id: '.length + 1,
    });
    expect(await w.host.definitionFiles(CONSUMER_FILE, onSpecReference)).toEqual([SIMPLE_FILE]);
  });

  it('Copy Spec Context writes the status, constraints and criteria in file order', async () => {
    const w = await activateIn([ROOT], arrange);
    w.host.setActiveEditor(SIMPLE_FILE);

    await w.host.executeCommand('specter.copySpecContext');

    expect(w.host.clipboard).toHaveLength(1);
    const text = w.host.clipboard[0];
    expect(text).toMatch(/\breview\b/);
    expect(orderIn(text, ['C-01', 'C-02'])).toEqual(['C-02', 'C-01']);
    expect(orderIn(text, ['AC-01', 'AC-02', 'AC-03'])).toEqual(['AC-02', 'AC-01', 'AC-03']);
    expect(text).toContain('MUST return a valid SpecAST');
    expect(text).toContain('Parser reports the file name');
  });

  it('control: the same run with no spec content from `parse --json` returns none of it', async () => {
    // The spec's control replaces index construction with the coverage-only
    // form. A test cannot edit the product, so this is the nearest run the
    // CLI seam allows: the same workspace and the same coverage report, with
    // a parse answer that carries no content. It shows the results above
    // come from the parse document and from nowhere else. The stricter
    // control, the product as it stood before C-37, is the failure of every
    // other test in this block against that product.
    const w = await activateIn([ROOT], w0 => arrange(w0, parseErrorDocument(SIMPLE_FILE)));
    w.host.setActiveEditor(SIMPLE_FILE);

    // The report was taken in: the run is the same up to the parse answer.
    expect(w.cli.requestsFor('coverage', { cwd: ROOT })).toHaveLength(1);

    expect(await acCompletion(w, TEST_FILE)).toEqual([]);
    expect(await acHover(w, TEST_FILE, 'AC-01')).toBeUndefined();
    await w.host.executeCommand('specter.copySpecContext');
    expect(w.host.clipboard.join('\n')).not.toContain(VALID_SPECAST);
  });

  it('Copy Spec Context copies the spec the active file declares when the file name is not the spec ID', async () => {
    const w = await activateWithBilling();
    // The index holds `invoice`: its criteria are offered under `@spec invoice`.
    expect(await acCompletion(w, TEST_FILE)).toEqual(['AC-01', 'AC-02']);

    const { copied } = await copySpecContext(w, BILLING_FILE);

    expect(copied).toHaveLength(1);
    expect(copied[0]).toContain('Invoice criterion one');
    expect(copied[0]).toContain('Invoice criterion two');
    expect(copied[0]).not.toContain('Alpha criterion');
  });
});

// ---------------------------------------------------------------------------
// AC-92 and AC-93: two specs in one folder
// ---------------------------------------------------------------------------

// A one-folder workspace whose report lists test-simple and one neighbor,
// each with AC-01. Returns after checking the start state the criteria name.
async function startWithNeighbor(
  neighborId: string,
  extra: (w: Loaded) => void = () => undefined,
): Promise<{ w: Loaded; neighborFile: string; entries: Parameters<typeof coverageDocument>[0] }> {
  const neighborFile = `${ROOT}/specs/${neighborId}.spec.yaml`;
  const entries = [
    {
      specId: 'test-simple',
      tier: 2,
      covered: ['AC-01'],
      uncovered: [],
      specFile: SIMPLE_RELATIVE,
      testFiles: ['src/parser.test.ts'],
    },
    {
      specId: neighborId,
      tier: 2,
      covered: [],
      uncovered: ['AC-01'],
      specFile: `specs/${neighborId}.spec.yaml`,
    },
  ];
  const w = await activateIn([ROOT], w0 => {
    w0.files.write(MANIFEST, MANIFEST_TEXT);
    addSpec(w0, SIMPLE_FILE, smallSpec('test-simple', { 'AC-01': VALID_SPECAST }));
    addSpec(w0, neighborFile, smallSpec(neighborId, { 'AC-01': 'The neighbor does its work' }));
    w0.files.write(TEST_FILE, testFileText([{ spec: 'test-simple', ac: 'AC-01' }]));
    w0.cli.coverageReturns(ROOT, coverageDocument(entries));
    extra(w0);
  });

  // The start state: both IDs, and the index holds content, not IDs alone.
  expect(sorted(await specCompletion(w, TEST_FILE))).toEqual(sorted([neighborId, 'test-simple']));
  expect(await acHover(w, TEST_FILE, 'AC-01')).toContain(VALID_SPECAST);
  return { w, neighborFile, entries };
}

// @ac AC-92
describe('[spec-vscode/AC-92] a completed measurement replaces the index, anything else keeps it', () => {
  const BOTH = ['other-spec', 'test-simple'];

  it('edit: a saved spec file carries its new description after the save hook', async () => {
    const { w } = await startWithNeighbor('other-spec');
    const edited = smallSpec('test-simple', { 'AC-01': 'Parser returns a complete SpecAST' });
    w.files.write(SIMPLE_FILE, specYaml(edited));
    w.cli.parseReturns(SIMPLE_FILE, parseDocument(SIMPLE_FILE, edited));

    await w.host.save(SIMPLE_FILE);
    await w.settle();

    const hover = await acHover(w, TEST_FILE, 'AC-01');
    expect(hover).toContain('Parser returns a complete SpecAST');
    expect(hover).not.toContain(VALID_SPECAST);
  });

  it('removal: a spec the new report no longer lists is gone', async () => {
    const { w, entries } = await startWithNeighbor('other-spec');
    w.cli.coverageReturns(ROOT, coverageDocument([entries[0]]));

    await runSync(w);

    expect(await specCompletion(w, TEST_FILE)).toEqual(['test-simple']);
  });

  it('empty report: a completed report with no entries empties the index', async () => {
    const { w } = await startWithNeighbor('other-spec');
    w.cli.coverageReturns(ROOT, coverageDocument([]));

    await runSync(w);

    // The start state above listed both, so this is a change, not a default.
    expect(await specCompletion(w, TEST_FILE)).toEqual([]);
  });

  it('refusal: a report with stop_reason and no entries keeps the last completed index', async () => {
    const { w } = await startWithNeighbor('other-spec');
    w.cli.coverageReturns(ROOT, refusalDocument());

    await runSync(w);

    expect(w.cli.requestsFor('coverage', { cwd: ROOT })).toHaveLength(2);
    expect(sorted(await specCompletion(w, TEST_FILE))).toEqual(BOTH);
    expect(await acHover(w, TEST_FILE, 'AC-01')).toContain(VALID_SPECAST);
  });

  it('failed run: a coverage call that rejects keeps the last completed index', async () => {
    const { w } = await startWithNeighbor('other-spec');
    w.cli.coverageFailsToSpawn(ROOT);

    await runSync(w);

    expect(w.cli.requestsFor('coverage', { cwd: ROOT })).toHaveLength(2);
    expect(sorted(await specCompletion(w, TEST_FILE))).toEqual(BOTH);
    expect(await acHover(w, TEST_FILE, 'AC-01')).toContain(VALID_SPECAST);
  });

  it('canceled run: a coverage call that is aborted keeps the last completed index', async () => {
    const { w } = await startWithNeighbor('other-spec');
    // See coverageIsCanceled in the harness for why the abort is injected.
    w.cli.coverageIsCanceled(ROOT);

    await runSync(w);

    expect(w.cli.requestsFor('coverage', { cwd: ROOT })).toHaveLength(2);
    expect(sorted(await specCompletion(w, TEST_FILE))).toEqual(BOTH);
    expect(await acHover(w, TEST_FILE, 'AC-01')).toContain(VALID_SPECAST);
  });

  it('refusal: content asked for by spec file is kept like content asked for by annotation', async () => {
    // The same index answers both ways of asking. The `@ac` hover names the
    // spec by annotation. Copy Spec Context and the constraint hover name it
    // by the spec file that is open.
    const { w } = await startWithNeighbor('other-spec');
    const copiedBefore = await copySpecContext(w, SIMPLE_FILE);
    expect(copiedBefore.copied).toHaveLength(1);
    expect(copiedBefore.copied[0]).toContain(VALID_SPECAST);
    expect(await constraintHover(w, SIMPLE_FILE)).toContain('MUST hold for test-simple');

    w.cli.coverageReturns(ROOT, refusalDocument());
    await runSync(w);
    expect(w.cli.requestsFor('coverage', { cwd: ROOT })).toHaveLength(2);

    expect(await acHover(w, TEST_FILE, 'AC-01')).toContain(VALID_SPECAST);
    const copiedAfter = await copySpecContext(w, SIMPLE_FILE);
    expect(copiedAfter.warnings).toEqual([]);
    expect(copiedAfter.copied).toEqual(copiedBefore.copied);
    expect(await constraintHover(w, SIMPLE_FILE)).toContain('MUST hold for test-simple');
  });
});

// @ac AC-93
describe('[spec-vscode/AC-93] an unreadable spec leaves the index alone, an unlisted one never enters', () => {
  const UNLISTED_FILE = `${ROOT}/specs/unlisted.spec.yaml`;

  // The start state of AC-93. unlisted.spec.yaml is a valid spec file inside
  // the open folder with a valid parse answer, so findFiles returns it and
  // `parse --json` would read it. Only the report leaves it out.
  async function start(): Promise<Awaited<ReturnType<typeof startWithNeighbor>>> {
    const started = await startWithNeighbor('broken-spec', w0 => {
      addSpec(w0, UNLISTED_FILE, smallSpec('unlisted', { 'AC-01': 'Unlisted criterion' }));
    });
    const found: Array<{ fsPath: string }> = await (
      require('vscode') as { workspace: { findFiles(glob: string): Promise<Array<{ fsPath: string }>> } }
    ).workspace.findFiles('**/*.spec.yaml');
    expect(found.map(u => u.fsPath)).toContain(UNLISTED_FILE);
    expect(await specCompletion(started.w, TEST_FILE)).not.toContain('unlisted');
    return started;
  }

  // What every case leaves behind: broken-spec is gone, test-simple is whole.
  async function expectOnlyTestSimple(w: Loaded): Promise<void> {
    const ids = await specCompletion(w, TEST_FILE);
    expect(ids).toEqual(['test-simple']);
    expect(ids).not.toContain('unlisted');
    expect(await acCompletion(w, TEST_FILE)).toEqual(['AC-01']);
    expect(await acHover(w, TEST_FILE, 'AC-01')).toContain(VALID_SPECAST);
  }

  it('parse error document: `parse --json` answers ok false with one error', async () => {
    const { w, neighborFile } = await start();
    w.cli.parseReturns(neighborFile, parseErrorDocument(neighborFile));

    await expect(runSync(w)).resolves.toBeUndefined();

    await expectOnlyTestSimple(w);
  });

  it('parse call rejects: `parse --json` writes no document, as for an unreadable file', async () => {
    const { w, neighborFile } = await start();
    w.cli.parseWritesNoDocument(neighborFile);

    await expect(runSync(w)).resolves.toBeUndefined();

    await expectOnlyTestSimple(w);
  });

  it('entry without a file: the report entry carries the ID and no spec_file', async () => {
    const { w, entries } = await start();
    // The file and its parse answer stay valid. Only the entry lost its path.
    const { specFile: _dropped, ...withoutFile } = entries[1];
    w.cli.coverageReturns(ROOT, coverageDocument([entries[0], withoutFile]));

    await expect(runSync(w)).resolves.toBeUndefined();

    await expectOnlyTestSimple(w);
  });

  it('Copy Spec Context on the unreadable spec copies nothing of its neighbor', async () => {
    const NEIGHBOR_TEXT = 'The neighbor does its work';
    const { w, neighborFile } = await start();
    // While both specs are indexed the command copies the active file's own.
    const whileReadable = await copySpecContext(w, neighborFile);
    expect(whileReadable.copied).toHaveLength(1);
    expect(whileReadable.copied[0]).toContain(NEIGHBOR_TEXT);
    expect(whileReadable.copied[0]).not.toContain(VALID_SPECAST);

    // Same report. Only broken-spec's file can no longer be read.
    w.cli.parseWritesNoDocument(neighborFile);
    await runSync(w);
    await expectOnlyTestSimple(w);

    // broken-spec has no content now, so there is nothing of its own to
    // copy. test-simple's content is not an answer for this file.
    const afterFailure = await copySpecContext(w, neighborFile);
    for (const text of afterFailure.copied) {
      expect(text).not.toContain(VALID_SPECAST);
      expect(names(text, 'test-simple')).toBe(false);
    }
    // The product's own miss path: nothing copied, and the user is told.
    expect(afterFailure.copied).toEqual([]);
    expect(afterFailure.warnings).toHaveLength(1);
  });
});

// @ac AC-94
describe('[spec-vscode/AC-94] a spec whose ID is an inherited object key is indexed from its file', () => {
  it('spec `constructor` answers `@ac` completion and the `@ac` hover', async () => {
    const file = `${ROOT}/specs/constructor.spec.yaml`;
    const w = await activateIn([ROOT], w0 => {
      w0.files.write(MANIFEST, MANIFEST_TEXT);
      addSpec(w0, file, smallSpec('constructor', { 'AC-01': 'Builds the object' }));
      w0.files.write(TEST_FILE, testFileText([{ spec: 'constructor', ac: 'AC-01' }]));
      w0.cli.coverageReturns(
        ROOT,
        coverageDocument([
          {
            specId: 'constructor',
            tier: 2,
            covered: ['AC-01'],
            uncovered: [],
            specFile: 'specs/constructor.spec.yaml',
            testFiles: ['src/parser.test.ts'],
          },
        ]),
      );
    });

    expect(await acCompletion(w, TEST_FILE)).toEqual(['AC-01']);
    expect(await acHover(w, TEST_FILE, 'AC-01')).toContain('Builds the object');
  });
});

// @ac AC-95
describe('[spec-vscode/AC-95] coverage verdicts follow the report, not the spec file', () => {
  const REJECTS_EMPTY = 'Parser rejects an empty document';

  const verdict = (w: Loaded, ac: string): Promise<string> => lensVerdict(w, SIMPLE_FILE, ac);

  it('changing only the report flips both verdicts while each description stays', async () => {
    const spec = smallSpec('test-simple', { 'AC-01': VALID_SPECAST, 'AC-02': REJECTS_EMPTY });
    const report = (covered: string, uncovered: string): Record<string, unknown> =>
      coverageDocument([
        {
          specId: 'test-simple',
          tier: 2,
          covered: [covered],
          uncovered: [uncovered],
          specFile: SIMPLE_RELATIVE,
          testFiles: ['src/parser.test.ts'],
        },
      ]);
    const w = await activateIn([ROOT], w0 => {
      w0.files.write(MANIFEST, MANIFEST_TEXT);
      addSpec(w0, SIMPLE_FILE, spec);
      w0.files.write(TEST_FILE, testFileText([{ spec: 'test-simple', ac: 'AC-02' }]));
      w0.cli.coverageReturns(ROOT, report('AC-01', 'AC-02'));
    });

    expect(await verdict(w, 'AC-01')).toBe('covered');
    expect(await verdict(w, 'AC-02')).toBe('uncovered');
    expect(await acHover(w, TEST_FILE, 'AC-02')).toContain(REJECTS_EMPTY);

    // The parse answer is not touched: only the report changes.
    w.cli.coverageReturns(ROOT, report('AC-02', 'AC-01'));
    await runSync(w);

    expect(await verdict(w, 'AC-01')).toBe('uncovered');
    expect(await verdict(w, 'AC-02')).toBe('covered');
    expect(await acHover(w, TEST_FILE, 'AC-02')).toContain(REJECTS_EMPTY);
  });

  it.each([
    ['writes no document', (w: Loaded, file: string): void => w.cli.parseWritesNoDocument(file)],
    ['answers ok false', (w: Loaded, file: string): void => w.cli.parseReturns(file, parseErrorDocument(file))],
  ])('a spec file whose parse %s keeps the verdict its report entry gives', async (_how, failParse) => {
    // test-simple is covered and other-spec is not. The report says so before
    // and after, byte for byte. Only other-spec's parse answer changes.
    const { w, neighborFile } = await startWithNeighbor('other-spec');
    expect(await lensVerdict(w, neighborFile, 'AC-01')).toBe('uncovered');
    expect(await lensVerdict(w, SIMPLE_FILE, 'AC-01')).toBe('covered');

    failParse(w, neighborFile);
    await runSync(w);
    // The failed read took effect: other-spec has left the index.
    expect(await specCompletion(w, TEST_FILE)).toEqual(['test-simple']);

    expect(await lensVerdict(w, neighborFile, 'AC-01')).toBe('uncovered');
    expect(await lensVerdict(w, SIMPLE_FILE, 'AC-01')).toBe('covered');
  });

  it('a spec file whose name is not its spec ID shows the verdicts of the entry that names the file', async () => {
    const w = await activateWithBilling();

    // `alpha`, the first spec of the report, has the opposite verdicts.
    expect(await lensVerdict(w, ALPHA_FILE, 'AC-01')).toBe('covered');
    expect(await lensVerdict(w, ALPHA_FILE, 'AC-02')).toBe('uncovered');
    expect(await lensVerdict(w, BILLING_FILE, 'AC-01')).toBe('uncovered');
    expect(await lensVerdict(w, BILLING_FILE, 'AC-02')).toBe('covered');
  });
});

// ---------------------------------------------------------------------------
// AC-96 and AC-97: two folders
// ---------------------------------------------------------------------------

// Each open folder is /X/service and its manifest is one level up, at
// /X/specter.yaml, so the folder's CLI runs in /X and the report names the
// spec file relative to /X.
const A = { open: '/A/service', cwd: '/A' };
const B = { open: '/B/service', cwd: '/B' };
const OUTSIDE_TEST = '/elsewhere/outside.test.ts';

const sharedFile = (f: typeof A): string => `${f.open}/specs/shared.spec.yaml`;
// Outside the manifest's specs_dir, so no report lists it.
const consumerFile = (f: typeof A): string => `${f.open}/drafts/consumer.spec.yaml`;
// Outside the manifest's tests_glob: the tests hover here, the CLI does not
// read it, and so AC-02 stays uncovered although this file annotates it.
const sharedTest = (f: typeof A): string => `${f.open}/src/shared.test.ts`;

function sharedSpec(ac02: string, tier = 1): SpecFixture {
  return smallSpec('shared', { 'AC-01': 'Shared criterion one', 'AC-02': ac02 }, tier);
}

// One of two criteria covered: below the threshold of tier 1 and of tier 2.
function sharedEntry(tier = 1): Parameters<typeof coverageDocument>[0][0] {
  return {
    specId: 'shared',
    tier,
    covered: ['AC-01'],
    uncovered: ['AC-02'],
    specFile: 'service/specs/shared.spec.yaml',
    testFiles: ['service/checks/covering.test.ts'],
  };
}

// Write one service folder: its files, a parse answer for each of its spec
// files, and its coverage report.
function arrangeFolder(
  w: Loaded,
  f: typeof A,
  specs: SpecFixture[],
  report: Record<string, unknown>,
  annotations: Array<{ spec: string; ac: string }> = [{ spec: 'shared', ac: 'AC-02' }],
): void {
  for (const [file, text] of Object.entries(serviceFolderFiles(f.cwd, specs, annotations))) {
    w.files.write(file, text);
  }
  for (const sp of specs) {
    const file = `${f.open}/specs/${sp.id}.spec.yaml`;
    w.cli.parseReturns(file, parseDocument(file, sp));
  }
  w.cli.parseReturns(consumerFile(f), parseDocument(consumerFile(f), SERVICE_CONSUMER));
  w.cli.coverageReturns(f.cwd, report);
}

function arrangeTwoFolders(w: Loaded): void {
  arrangeFolder(w, A, [sharedSpec('From folder A')], coverageDocument([sharedEntry()]));
  arrangeFolder(w, B, [sharedSpec('From folder B')], coverageDocument([sharedEntry()]));
  w.files.write(OUTSIDE_TEST, testFileText([{ spec: 'shared', ac: 'AC-02' }]));
}

// A folder with no manifest above it, kept first in the workspace by the
// tests that remove or replace A or B. The editor delivers a folder-change
// event only when the first folder stays as it is. For any other change it
// restarts the extension. The anchor has no CLI, no index and no Insights
// card.
const ANCHOR = '/anchor/notes';

function arrangeAnchor(w: Loaded): void {
  w.files.write(`${ANCHOR}/README.md`, 'No specs here.\n');
}

// Activate with both folders open. The product found each manifest one level
// up by its own walk-up, so one coverage run started in /A and one in /B.
async function startTwoFolders(): Promise<Loaded> {
  const w = await activateIn([A.open, B.open], arrangeTwoFolders);
  expect(w.cli.requestsFor('coverage').map(r => r.cwd)).toEqual([A.cwd, B.cwd]);
  return w;
}

// The Insights panel as the webview receives it, opened with `file` active.
async function insights(w: Loaded, file: string): Promise<{ sharedCards: number; uncovered: string[] }> {
  w.host.setActiveEditor(file);
  const before = w.host.panels.length;
  await w.host.executeCommand('specter.openInsights');
  expect(w.host.panels).toHaveLength(before + 1);
  const html = w.host.panels[before].webview.html;

  const sharedCards = (html.match(/<h2>\s*shared\s*<\/h2>/g) ?? []).length;
  // One list item per uncovered criterion: its ID, a dash, its description.
  const uncovered = Array.from(
    html.matchAll(/<li><strong>AC-\d+<\/strong>\s*[—-]\s*([^<]*)<\/li>/g),
    m => m[1].trim(),
  );
  return { sharedCards, uncovered: sorted(uncovered) };
}

// @ac AC-96
describe('[spec-vscode/AC-96] each workspace folder has its own index', () => {
  // The same panel, read card by card. A card for `shared` runs from its
  // heading to the next `shared` heading, so a summary and a description are
  // reported together only when the panel put them in the same card.
  async function sharedCards(w: Loaded, file: string): Promise<Array<{ requires: string; uncovered: string[] }>> {
    w.host.setActiveEditor(file);
    const before = w.host.panels.length;
    await w.host.executeCommand('specter.openInsights');
    expect(w.host.panels).toHaveLength(before + 1);
    return readSharedCards(w.host.panels[before].webview.html);
  }

  function readSharedCards(html: string): Array<{ requires: string; uncovered: string[] }> {
    const starts = Array.from(html.matchAll(/<h2>\s*shared\s*<\/h2>/g), m => m.index as number);
    return starts
      .map((start, i) => {
        const card = html.slice(start, starts[i + 1] ?? html.length);
        return {
          // The summary sentence comes from the report entry: its tier and threshold.
          requires: /Tier \d+ requires \d+%/.exec(card)?.[0] ?? 'no summary',
          uncovered: Array.from(
            card.matchAll(/<li><strong>AC-\d+<\/strong>\s*[\u2014-]\s*([^<]*)<\/li>/g),
            m => m[1].trim(),
          ),
        };
      })
      .sort((a, b) => a.requires.localeCompare(b.requires));
  }

  it('a colliding spec ID resolves to the requesting document`s folder', async () => {
    const w = await startTwoFolders();

    const inA = await acHover(w, sharedTest(A), 'AC-02');
    expect(inA).toContain('From folder A');
    expect(inA).not.toContain('From folder B');
    expect(await acHover(w, sharedTest(B), 'AC-02')).toContain('From folder B');
  });

  it('a relative spec path resolves against the folder`s CLI directory', async () => {
    const w = await startTwoFolders();

    const onReference = w.host.locate(consumerFile(A), 'spec_id: shared', { offset: 'spec_id: '.length + 1 });
    expect(await w.host.definitionFiles(consumerFile(A), onReference)).toEqual([
      '/A/service/specs/shared.spec.yaml',
    ]);
  });

  it('Insights shows each card from the folder that measured it, whichever editor is active', async () => {
    const w = await startTwoFolders();

    const withA = await insights(w, sharedTest(A));
    const withB = await insights(w, sharedTest(B));

    expect(withA).toEqual({ sharedCards: 2, uncovered: ['From folder A', 'From folder B'] });
    expect(withB).toEqual(withA);
  });

  it('Insights pairs each description with the card of the entry that folder measured', async () => {
    // The literal fixture above gives both cards the same summary, so it
    // cannot tell a card that shows the other folder's description. Here
    // the two entries differ in what only the report carries: A measures
    // `shared` at tier 1 (requires 100%), B at tier 2 (requires 80%).
    const w = await activateIn([A.open, B.open], w0 => {
      arrangeTwoFolders(w0);
      arrangeFolder(w0, B, [sharedSpec('From folder B', 2)], coverageDocument([sharedEntry(2)]));
    });
    const paired = [
      { requires: 'Tier 1 requires 100%', uncovered: ['From folder A'] },
      { requires: 'Tier 2 requires 80%', uncovered: ['From folder B'] },
    ];

    expect(await sharedCards(w, sharedTest(A))).toEqual(paired);
    expect(await sharedCards(w, sharedTest(B))).toEqual(paired);
  });

  it('emptying B, then removing it, leaves A intact, and a file no folder owns gets nothing', async () => {
    const w = await startTwoFolders();
    expect(await acHover(w, sharedTest(A), 'AC-02')).toContain('From folder A');
    expect(await acHover(w, sharedTest(B), 'AC-02')).toContain('From folder B');

    // For B only: saving a spec file of B runs B's coverage and no other.
    w.cli.coverageReturns(B.cwd, coverageDocument([]));
    const before = w.cli.requestsFor('coverage', { cwd: A.cwd }).length;
    await w.host.save(sharedFile(B));
    await w.settle();
    expect(w.cli.requestsFor('coverage', { cwd: A.cwd })).toHaveLength(before);
    expect(w.cli.requestsFor('coverage', { cwd: B.cwd })).toHaveLength(2);

    expect(await acHover(w, sharedTest(A), 'AC-02')).toContain('From folder A');
    expect(await acHover(w, sharedTest(B), 'AC-02')).toBeUndefined();

    await w.host.changeWorkspaceFolders({ remove: [B.open] });
    await w.settle();

    expect(await acHover(w, sharedTest(A), 'AC-02')).toContain('From folder A');
    // The same two annotation lines, outside both folders. A's index still
    // holds `shared` with AC-02, so nothing here is empty by default.
    expect(await acHover(w, OUTSIDE_TEST, 'AC-02')).toBeUndefined();
    expect(await acCompletion(w, OUTSIDE_TEST)).toEqual([]);
  });

  // Both folders declare `shared`. In `passing` the report covers AC-02, by
  // that folder's own service/checks/covering.test.ts. In the other folder
  // the report leaves AC-02 uncovered, as in the literal fixture.
  function arrangeOppositeVerdicts(w: Loaded, passing: typeof A): void {
    arrangeTwoFolders(w);
    w.files.write(`${passing.open}/checks/covering.test.ts`, testFileText([{ spec: 'shared', ac: 'AC-02' }]));
    w.cli.coverageReturns(
      passing.cwd,
      coverageDocument([{ ...sharedEntry(), covered: ['AC-02'], uncovered: ['AC-01'] }]),
    );
  }

  it.each([
    ['A covers AC-02 and B does not', A, B],
    ['B covers AC-02 and A does not', B, A],
  ])('verdicts come from the owning folder`s report: %s', async (_case, passing, failing) => {
    const w = await activateIn([A.open, B.open], w0 => arrangeOppositeVerdicts(w0, passing));
    const coveringFile = (f: typeof A): string => `${f.open}/checks/covering.test.ts`;

    // Only what differs between the two folders is asserted: the verdict
    // word and whose test file is named.
    expect(await lensVerdict(w, sharedFile(passing), 'AC-02')).toBe('covered');
    expect(await lensVerdict(w, sharedFile(failing), 'AC-02')).toBe('uncovered');

    const inPassing = await acHover(w, sharedTest(passing), 'AC-02');
    expect(inPassing).toContain(coveringFile(passing));
    expect(inPassing).not.toContain('uncovered');
    expect(inPassing).not.toContain(`${failing.cwd}/`);

    const inFailing = await acHover(w, sharedTest(failing), 'AC-02');
    expect(inFailing).toContain('uncovered');
    expect(inFailing).not.toContain(`${passing.cwd}/`);
  });

  // Start activate() with `folders` open and stop it inside A's first build,
  // on the parse of A's spec file. Returns once that parse is held.
  async function activateUpToFirstParse(
    folders: string[],
  ): Promise<{ w: Loaded; activation: Promise<void>; release: () => void }> {
    const w = load();
    arrangeTwoFolders(w);
    w.host.setWorkspaceFolders(folders);
    const held = w.cli.holdNextParse(sharedFile(A));
    const activation = w.activate();
    await w.settle(() => held.hasArrived());
    expect(held.hasArrived()).toBe(true);
    return { w, activation, release: () => held.release() };
  }

  it('a folder added while the first build is running is activated and indexed', async () => {
    const { w, activation, release } = await activateUpToFirstParse([A.open]);

    // The editor adds B now. Its folder list shows B from this moment. The
    // change event reaches whatever handler is registered now, and no other.
    const added = w.host.changeWorkspaceFoldersAtAnyTime({ add: [B.open] });
    release();
    await Promise.all([activation, added]);
    await w.settle();

    expect(w.host.messages.error).toEqual([]);
    expect(await acHover(w, sharedTest(A), 'AC-02')).toContain('From folder A');
    expect(w.cli.requestsFor('coverage', { cwd: B.cwd }).length).toBeGreaterThan(0);
    expect(await acHover(w, sharedTest(B), 'AC-02')).toContain('From folder B');
  });

  it('a folder removed while the first build is running is not shown afterwards', async () => {
    const { w, activation, release } = await activateUpToFirstParse([A.open, B.open]);
    // B has not been measured yet: activation is still inside A's build.
    expect(w.cli.requestsFor('coverage', { cwd: B.cwd })).toHaveLength(0);

    const removed = w.host.changeWorkspaceFoldersAtAnyTime({ remove: [B.open] });
    release();
    await Promise.all([activation, removed]);
    await w.settle();

    expect(w.host.messages.error).toEqual([]);
    expect(await acHover(w, sharedTest(A), 'AC-02')).toContain('From folder A');
    // A workspace-wide view shows what the workspace holds: A's card alone.
    expect(await insights(w, sharedTest(A))).toEqual({ sharedCards: 1, uncovered: ['From folder A'] });
    expect(await acHover(w, sharedTest(B), 'AC-02')).toBeUndefined();
  });

  it('a folder added before activate() listens for folder changes is activated and indexed', async () => {
    const w = load();
    arrangeTwoFolders(w);
    w.host.setWorkspaceFolders([A.open]);

    // activate() has run up to its first wait, the search for YAML files.
    // The editor adds B now. If no handler is registered yet the event is
    // lost, and only `workspace.workspaceFolders` shows that B is open.
    const activation = w.activate();
    await w.host.changeWorkspaceFoldersAtAnyTime({ add: [B.open] });
    await activation;
    await w.settle();

    expect(w.host.messages.error).toEqual([]);
    expect(await acHover(w, sharedTest(A), 'AC-02')).toContain('From folder A');
    expect(w.cli.requestsFor('coverage', { cwd: B.cwd }).length).toBeGreaterThan(0);
    expect(await acHover(w, sharedTest(B), 'AC-02')).toContain('From folder B');
  });

  // A workspace that holds no Specter project when activation starts: the
  // anchor alone. Files and CLI answers of A and B exist, unused so far.
  function loadEmptyWorkspace(): Loaded {
    const w = load();
    arrangeTwoFolders(w);
    arrangeAnchor(w);
    w.host.setWorkspaceFolders([ANCHOR]);
    return w;
  }

  // The first project has joined: it was measured in its own directory, the
  // editor now has providers to ask, and they answer from that folder.
  async function expectServedLikeAnyFolder(w: Loaded, f: typeof A, text: string): Promise<void> {
    expect(w.host.messages.error).toEqual([]);
    expect(w.cli.requestsFor('coverage', { cwd: f.cwd }).length).toBeGreaterThan(0);
    expect(w.host.providerCountFor('hover', sharedTest(f))).toBe(1);
    expect(await acHover(w, sharedTest(f), 'AC-02')).toContain(text);
  }

  it('control: a workspace with no project still gets the walkthrough request and the commands', async () => {
    const w = loadEmptyWorkspace();
    await w.activate();
    await w.settle();

    expect(w.host.messages.error).toEqual([]);
    const walkthrough = w.host.commandsRequested.filter(c => c.id === 'workbench.action.openWalkthrough');
    expect(walkthrough).toHaveLength(1);
    expect(String(walkthrough[0].args[0])).toMatch(/#specter\.gettingStarted$/);
    for (const id of ['specter.runReverse', 'specter.runSync', 'specter.openInsights', 'specter.copySpecContext']) {
      expect(w.host.commandHandlers.has(id)).toBe(true);
    }
    // Nothing to measure yet: no CLI call was made anywhere.
    expect(w.cli.requests).toEqual([]);
  });

  it('empty start: the first project, added while activate() searches for files, is activated and indexed', async () => {
    const w = loadEmptyWorkspace();

    // activate() has run up to its first wait, the search for YAML files.
    // The editor adds B now. The search may or may not see it.
    const activation = w.activate();
    await w.host.changeWorkspaceFoldersAtAnyTime({ add: [B.open] });
    await activation;
    await w.settle();

    await expectServedLikeAnyFolder(w, B, 'From folder B');
  });

  it('empty start: the first project, added after activate() has finished, is activated and indexed', async () => {
    const w = loadEmptyWorkspace();
    await w.activate();
    await w.settle();
    expect(w.cli.requests).toEqual([]);

    // The editor adds B and fires the event. Nothing is reloaded.
    await w.host.changeWorkspaceFoldersAtAnyTime({ add: [B.open] });
    await w.settle();

    await expectServedLikeAnyFolder(w, B, 'From folder B');
    // More than one registered surface exists and answers from B.
    expect(w.host.providerCountFor('completion', sharedTest(B))).toBe(1);
    expect(await acCompletion(w, sharedTest(B))).toEqual(['AC-01', 'AC-02']);
    const { copied } = await copySpecContext(w, sharedFile(B));
    expect(copied).toHaveLength(1);
    expect(copied[0]).toContain('From folder B');
  });

  it('empty start: providers are registered once, however many projects join afterwards', async () => {
    const w = loadEmptyWorkspace();
    await w.activate();
    await w.settle();

    await w.host.changeWorkspaceFoldersAtAnyTime({ add: [B.open] });
    await w.settle();
    await expectServedLikeAnyFolder(w, B, 'From folder B');
    const registered = w.host.providerCounts();
    const commands = Array.from(w.host.commandHandlers.keys()).sort();

    // A second project joins. It is served by the providers already there.
    await w.host.changeWorkspaceFoldersAtAnyTime({ add: [A.open] });
    await w.settle();

    await expectServedLikeAnyFolder(w, A, 'From folder A');
    expect(w.host.providerCounts()).toEqual(registered);
    expect(Array.from(w.host.commandHandlers.keys()).sort()).toEqual(commands);
    expect(w.host.providerCountFor('hover', sharedTest(B))).toBe(1);
    expect(await acHover(w, sharedTest(B), 'AC-02')).toContain('From folder B');
  });
});

// Controls for the CLI stand-in's own C-04 check, run from inside the AC-97
// mid-refresh test, where "no overlap while a parse is held" is asserted
// about the product. They call fresh stand-in instances the way
// SpecterClient calls execFile, and touch neither the extension nor the
// test's own stand-in. They are not product evidence by themselves, which is
// why they are not tests of their own.
async function expectStandInDetectsOverlaps(): Promise<void> {
  const harness = require('./specIndexHarness');
  const binary: string = harness.world.binaryPath;
  const cwd = '/control/project';
  const file = `${cwd}/specs/one.spec.yaml`;
  const fresh = (): CliStandIn => {
    const cli: CliStandIn = new harness.CliStandIn();
    cli.parseReturns(file, parseDocument(file, smallSpec('one', { 'AC-01': 'It holds' })));
    cli.coverageReturns(cwd, coverageDocument([]));
    cli.coverageReturns('/control/other', coverageDocument([]));
    return cli;
  };
  // Start a CLI process. `done` resolves when its callback runs.
  const run = (cli: CliStandIn, args: string[], dir = cwd): { kill(): void; done: Promise<void> } => {
    let proc!: { kill(): boolean };
    const done = new Promise<void>(resolve => {
      proc = cli.execFile(binary, args, { cwd: dir }, () => resolve()) as { kill(): boolean };
    });
    return { kill: () => void proc.kill(), done };
  };
  const turns = async (): Promise<void> => {
    for (let i = 0; i < 5; i++) await new Promise<void>(resolve => setImmediate(resolve));
  };

  // 1. A call started while a held process is running is an overlap. Waiting
  //    does not release the held process and does not hide it.
  {
    const cli = fresh();
    const held = cli.holdNextParse(file);
    const first = run(cli, ['parse', '--json', file]);
    expect(held.hasArrived()).toBe(true);
    await turns();
    expect(cli.isIdle()).toBe(true);
    expect(cli.overlaps).toEqual([]);
    const second = run(cli, ['check', '--json']);
    expect(cli.overlaps).toHaveLength(1);
    expect(cli.overlaps[0]).toContain('check --json');
    expect(cli.overlaps[0]).toContain(`parse --json ${file}`);
    held.release();
    await Promise.all([first.done, second.done]);
  }

  // 2. So is a call started while an unanswered process is running.
  {
    const cli = fresh();
    const first = run(cli, ['coverage', '--json']);
    const second = run(cli, ['check', '--json']);
    expect(cli.overlaps).toHaveLength(1);
    await Promise.all([first.done, second.done]);
  }

  // 3. A held process the client killed is not live, and says it was killed.
  //    The folder-replacement tests depend on this.
  {
    const cli = fresh();
    const held = cli.holdNextParse(file);
    const first = run(cli, ['parse', '--json', file]);
    first.kill();
    expect(held.wasKilled()).toBe(true);
    const second = run(cli, ['check', '--json']);
    expect(cli.overlaps).toEqual([]);
    held.release();
    await Promise.all([first.done, second.done]);
  }

  // 4. Calls in sequence, and calls in two directories, are not overlaps.
  {
    const cli = fresh();
    await run(cli, ['coverage', '--json']).done;
    await run(cli, ['check', '--json']).done;
    const here = run(cli, ['coverage', '--json']);
    const there = run(cli, ['coverage', '--json'], '/control/other');
    await Promise.all([here.done, there.done]);
    expect(cli.overlaps).toEqual([]);
    expect(cli.unexpected).toEqual([]);
  }
}

// @ac AC-97
describe('[spec-vscode/AC-97] an index changes only by publishing a complete build', () => {
  it('mid refresh: while one parse is held, both specs still answer from the previous index', async () => {
    const one = `${ROOT}/specs/spec-one.spec.yaml`;
    const two = `${ROOT}/specs/spec-two.spec.yaml`;
    const w = await activateIn([ROOT], w0 => {
      w0.files.write(MANIFEST, MANIFEST_TEXT);
      addSpec(w0, one, smallSpec('spec-one', { 'AC-01': 'One old' }));
      addSpec(w0, two, smallSpec('spec-two', { 'AC-01': 'Two old' }));
      w0.files.write(
        TEST_FILE,
        testFileText([
          { spec: 'spec-one', ac: 'AC-01' },
          { spec: 'spec-two', ac: 'AC-01' },
        ]),
      );
      w0.cli.coverageReturns(
        ROOT,
        coverageDocument([
          { specId: 'spec-one', tier: 2, covered: ['AC-01'], uncovered: [], specFile: 'specs/spec-one.spec.yaml' },
          { specId: 'spec-two', tier: 2, covered: ['AC-01'], uncovered: [], specFile: 'specs/spec-two.spec.yaml' },
        ]),
      );
    });
    const hoverOne = (): Promise<string | undefined> => acHover(w, TEST_FILE, 'AC-01', 0);
    const hoverTwo = (): Promise<string | undefined> => acHover(w, TEST_FILE, 'AC-01', 1);
    expect(await hoverOne()).toContain('One old');
    expect(await hoverTwo()).toContain('Two old');

    // Both files change. The stand-in answers spec-one and holds spec-two.
    addSpec(w, one, smallSpec('spec-one', { 'AC-01': 'One new' }));
    addSpec(w, two, smallSpec('spec-two', { 'AC-01': 'Two new' }));
    const held = w.cli.holdNextParse(two);
    const sync = w.host.executeCommand('specter.runSync');
    await w.settle(() => held.hasArrived());
    expect(held.hasArrived()).toBe(true);
    // Let anything the product can do without the held answer happen first.
    await w.settle();
    const startedBeforeHovers = w.cli.requests.length;

    const oneWhileHeld = await hoverOne();
    expect(oneWhileHeld).toContain('One old');
    expect(oneWhileHeld).not.toContain('One new');
    expect(await hoverTwo()).toContain('Two old');
    // CLI calls stayed serialized (C-04). The held parse is a live process,
    // so any call started in this directory before the release is recorded
    // as an overlap and fails the test in afterEach. On top of that, nothing
    // started during the hovers and no second coverage call was started.
    expect(w.cli.overlaps).toEqual([]);
    // An empty overlap list is evidence only if the stand-in would have
    // recorded one. Prove that here, on stand-in instances of its own.
    await expectStandInDetectsOverlaps();
    expect(w.cli.requests).toHaveLength(startedBeforeHovers);
    expect(w.cli.requestsFor('coverage', { cwd: ROOT })).toHaveLength(2);

    held.release();
    await sync;
    await w.settle();

    expect(await hoverOne()).toContain('One new');
    expect(await hoverTwo()).toContain('Two new');
  });

  it('two refreshes: a build from an older report cannot replace the result of a newer one', async () => {
    // One folder that stays open, and two measurements of it. C-04
    // serializes single CLI calls, not whole builds, so the client can run
    // the newer coverage call between the older report and the older
    // build's parse. The newer report is empty. Whichever way the product
    // orders the two builds, the folder must end empty.
    const { w } = await startWithNeighbor('other-spec');

    // The older measurement: its report, fixed on arrival, lists both specs.
    const held = w.cli.holdNextCoverage(ROOT);
    const older = w.host.executeCommand('specter.runSync');
    await w.settle(() => held.hasArrived());
    expect(held.hasArrived()).toBe(true);

    // The newer measurement, started while the older report is still held.
    w.cli.coverageReturns(ROOT, coverageDocument([]));
    const newer = w.host.executeCommand('specter.runSync');
    await w.settle();
    // The client keeps the newer call queued behind the held one.
    expect(w.cli.requestsFor('coverage', { cwd: ROOT })).toHaveLength(2);

    held.release();
    await Promise.all([older, newer]);
    await w.settle();

    // Both measurements ran: activation, the older one, the newer one.
    expect(w.cli.requestsFor('coverage', { cwd: ROOT })).toHaveLength(3);
    expect(await specCompletion(w, TEST_FILE)).toEqual([]);
    expect(await acHover(w, TEST_FILE, 'AC-01')).toBeUndefined();
  });

  // Start a measurement of B and of no other folder: save B's second spec
  // file. The save hook reads that file for diagnostics and then runs B's
  // coverage. Run Sync is not used here because it walks every folder and
  // would measure a B added during the walk a second time, after the old
  // answer is released, which would repair a stale write before the test
  // could see it.
  function measureB(w: Loaded): Promise<void> {
    return w.host.save(consumerFile(B));
  }

  it('folder replaced: a build of a removed folder cannot write into the folder added at its path', async () => {
    const w = await startTwoFolders();
    expect(await acHover(w, sharedTest(A), 'AC-02')).toContain('From folder A');
    expect(await acHover(w, sharedTest(B), 'AC-02')).toContain('From folder B');

    // A measurement of B is in progress. Its parse answer, fixed on arrival
    // with the description `B old`, is held.
    addSpec(w, sharedFile(B), sharedSpec('B old'));
    const held = w.cli.holdNextParse(sharedFile(B));
    const measurement = measureB(w);
    await w.settle(() => held.hasArrived());
    expect(held.hasArrived()).toBe(true);

    // B is removed, then added again at the same path. The new B gets a new
    // client and completes a build whose description is `B new`.
    addSpec(w, sharedFile(B), sharedSpec('B new'));
    await w.host.changeWorkspaceFolders({ remove: [B.open] });
    // The removal canceled the old client's call (C-18). The process is
    // still held: the stand-in decides when it exits.
    expect(held.wasKilled()).toBe(true);
    await w.settle();
    await w.host.changeWorkspaceFolders({ add: [B.open] });
    await w.settle();
    expect(await acHover(w, sharedTest(B), 'AC-02')).toContain('B new');

    // The old client's held answer arrives last.
    expect(() => held.release()).not.toThrow();
    await measurement;
    await w.settle();

    const inB = await acHover(w, sharedTest(B), 'AC-02');
    expect(inB).toContain('B new');
    expect(inB).not.toContain('B old');
    expect(await acHover(w, sharedTest(A), 'AC-02')).toContain('From folder A');
  });

  it('folder replaced, two specs: a call the old client still makes after removal cannot publish', async () => {
    // Beyond the letter of AC-97, which gives B one spec. With one spec the
    // removal cancels the only call in flight (C-18), so the old build ends
    // at the removal, before the new B exists, and the case above cannot
    // tell a guarded build from an unguarded one. dispose() cancels the call
    // in flight and no other: a call the old build makes afterwards runs to
    // completion. With two specs that call can be held past the new B's
    // build, which is the order the criterion describes.
    const extraFile = `${B.open}/specs/extra.spec.yaml`;
    const bSpecs = (shared: string, extra: string): void => {
      addSpec(w, sharedFile(B), sharedSpec(shared));
      addSpec(w, extraFile, smallSpec('extra', { 'AC-01': extra }));
    };
    const w = await activateIn([A.open, B.open], w0 => {
      arrangeTwoFolders(w0);
      arrangeFolder(
        w0,
        B,
        [smallSpec('extra', { 'AC-01': 'Extra at start' }), sharedSpec('From folder B')],
        coverageDocument([
          {
            specId: 'extra',
            tier: 2,
            covered: ['AC-01'],
            uncovered: [],
            specFile: 'service/specs/extra.spec.yaml',
            testFiles: ['service/checks/covering.test.ts'],
          },
          sharedEntry(),
        ]),
        [
          { spec: 'shared', ac: 'AC-02' },
          { spec: 'extra', ac: 'AC-01' },
        ],
      );
    });
    expect(await acHover(w, sharedTest(B), 'AC-02')).toContain('From folder B');
    expect(await acHover(w, sharedTest(B), 'AC-01')).toContain('Extra at start');

    // A measurement of B is in progress. Whichever spec file it reads first
    // is held. The order is the product's choice, so both are armed.
    bSpecs('B old', 'Extra old');
    const holds = [w.cli.holdNextParse(sharedFile(B)), w.cli.holdNextParse(extraFile)];
    const measurement = measureB(w);
    await w.settle(() => holds.some(h => h.hasArrived()));
    expect(holds.some(h => h.hasArrived())).toBe(true);

    // B is removed. If the old build goes on to its other spec file, that
    // call is now held too. A hold nothing arrived for is dropped, so it
    // cannot catch a call of the new B.
    await w.host.changeWorkspaceFolders({ remove: [B.open] });
    await w.settle();
    for (const h of holds) w.cli.dropHold(h);

    bSpecs('B new', 'Extra new');
    await w.host.changeWorkspaceFolders({ add: [B.open] });
    await w.settle();
    expect(await acHover(w, sharedTest(B), 'AC-02')).toContain('B new');
    expect(await acHover(w, sharedTest(B), 'AC-01')).toContain('Extra new');

    // Everything the old client was still owed arrives last.
    for (const h of holds) {
      if (h.hasArrived()) expect(() => h.release()).not.toThrow();
    }
    await measurement;
    await w.settle();

    const shared = await acHover(w, sharedTest(B), 'AC-02');
    expect(shared).toContain('B new');
    expect(shared).not.toContain('B old');
    const extra = await acHover(w, sharedTest(B), 'AC-01');
    expect(extra).toContain('Extra new');
    expect(extra).not.toContain('Extra old');
    expect(await acHover(w, sharedTest(A), 'AC-02')).toContain('From folder A');
  });

  it('folder replaced, queued coverage: a report owed to the removed folder cannot empty its replacement', async () => {
    const w = await startTwoFolders();
    expect(await acHover(w, sharedTest(B), 'AC-02')).toContain('From folder B');

    // Two saves of B close together. Every report the old B can still be
    // given is empty. The first coverage call is held. The second waits in
    // the old client's queue behind it.
    w.cli.coverageReturns(B.cwd, coverageDocument([]));
    const first = w.cli.holdNextCoverage(B.cwd);
    const second = w.cli.holdNextCoverage(B.cwd);
    const saves = [w.host.save(consumerFile(B)), w.host.save(consumerFile(B))];
    await w.settle(() => first.hasArrived());
    expect(first.hasArrived()).toBe(true);
    expect(second.hasArrived()).toBe(false);

    // B is removed, which cancels the call in flight (C-18). If the old
    // client goes on to start its queued call, the stand-in holds that one
    // too. A hold nothing arrived for is dropped, so it cannot catch a call
    // of the new B.
    await w.host.changeWorkspaceFolders({ remove: [B.open] });
    expect(first.wasKilled()).toBe(true);
    await w.settle();
    w.cli.dropHold(second);

    // B is added again at the same path and completes its own build.
    w.cli.coverageReturns(B.cwd, coverageDocument([sharedEntry()]));
    addSpec(w, sharedFile(B), sharedSpec('Replacement B'));
    await w.host.changeWorkspaceFolders({ add: [B.open] });
    await w.settle();
    expect(await acHover(w, sharedTest(B), 'AC-02')).toContain('Replacement B');

    // Whatever the old client was still owed arrives last.
    first.release();
    if (second.hasArrived()) second.release();
    await Promise.all(saves);
    await w.settle();

    expect(await acHover(w, sharedTest(B), 'AC-02')).toContain('Replacement B');
    expect(await acHover(w, sharedTest(A), 'AC-02')).toContain('From folder A');
    // C-04: a call of the removed folder that was not killed is a live
    // process. If one was still running when the new B's client started in
    // the same directory, the stand-in recorded it here.
    expect(w.cli.overlaps).toEqual([]);
  });

  it('mid refresh, spec dropped: its file still answers with the old content until the build is published', async () => {
    const NEIGHBOR_TEXT = 'The neighbor does its work';
    const { w, neighborFile, entries } = await startWithNeighbor('other-spec');
    const copiedBefore = await copySpecContext(w, neighborFile);
    expect(copiedBefore.copied).toHaveLength(1);
    expect(copiedBefore.copied[0]).toContain(NEIGHBOR_TEXT);
    expect(await constraintHover(w, neighborFile)).toContain('MUST hold for other-spec');

    // The next completed report lists test-simple alone. Its parse is held,
    // so the build that drops other-spec cannot be published yet.
    w.cli.coverageReturns(ROOT, coverageDocument([entries[0]]));
    const held = w.cli.holdNextParse(SIMPLE_FILE);
    const sync = w.host.executeCommand('specter.runSync');
    await w.settle(() => held.hasArrived());
    expect(held.hasArrived()).toBe(true);
    await w.settle();

    // The previous index is whole: by annotation and by spec file alike.
    expect(sorted(await specCompletion(w, TEST_FILE))).toEqual(['other-spec', 'test-simple']);
    const copiedWhileHeld = await copySpecContext(w, neighborFile);
    expect(copiedWhileHeld.warnings).toEqual([]);
    expect(copiedWhileHeld.copied).toEqual(copiedBefore.copied);
    expect(await constraintHover(w, neighborFile)).toContain('MUST hold for other-spec');

    held.release();
    await sync;
    await w.settle();

    // Published: other-spec is gone both ways. test-simple still answers.
    expect(await specCompletion(w, TEST_FILE)).toEqual(['test-simple']);
    const copiedAfter = await copySpecContext(w, neighborFile);
    expect(copiedAfter.copied).toEqual([]);
    expect(copiedAfter.warnings).toHaveLength(1);
    expect(await constraintHover(w, neighborFile)).toBeUndefined();
    expect(await constraintHover(w, SIMPLE_FILE)).toContain('MUST hold for test-simple');
  });

  it('one event replaces B with A: a B added again while A builds is not torn down', async () => {
    // The anchor and B are open at first. A's files and CLI answers exist,
    // unused.
    const w = load();
    arrangeTwoFolders(w);
    arrangeAnchor(w);
    w.host.setWorkspaceFolders([ANCHOR, B.open]);
    await w.activate();
    await w.settle();
    expect(w.host.messages.error).toEqual([]);
    expect(await acHover(w, sharedTest(B), 'AC-02')).toContain('From folder B');

    // One event: B removed, A added. A's build stops on its held parse.
    const held = w.cli.holdNextParse(sharedFile(A));
    const replaced = w.host.changeWorkspaceFolders({ remove: [B.open], add: [A.open] });
    await w.settle(() => held.hasArrived());
    expect(held.hasArrived()).toBe(true);

    // While A is building, B is added again with new content. This B is a
    // new folder instance. It builds in /B, where nothing is held.
    addSpec(w, sharedFile(B), sharedSpec('Replacement B'));
    const readded = w.host.changeWorkspaceFolders({ add: [B.open] });
    await w.settle();

    held.release();
    await Promise.all([replaced, readded]);
    await w.settle();

    expect(await acHover(w, sharedTest(A), 'AC-02')).toContain('From folder A');
    const inB = await acHover(w, sharedTest(B), 'AC-02');
    expect(inB).toContain('Replacement B');
    expect(inB).not.toContain('From folder B');
  });

  it('one event adds A and B: a B removed while A builds is not set up afterwards', async () => {
    const w = await activateIn([ANCHOR, A.open, B.open], w0 => {
      arrangeTwoFolders(w0);
      arrangeAnchor(w0);
    });
    await w.host.changeWorkspaceFolders({ remove: [A.open, B.open] });
    await w.settle();

    // One event adds both. A comes first and its build stops on its parse.
    const held = w.cli.holdNextParse(sharedFile(A));
    const added = w.host.changeWorkspaceFolders({ add: [A.open, B.open] });
    await w.settle(() => held.hasArrived());
    expect(held.hasArrived()).toBe(true);
    await w.settle();

    // B leaves again while A is still building. A product may set the two
    // folders up one after the other or side by side, so B may or may not
    // have been measured by now. Either is fine. What counts is that
    // nothing is measured for B from here on.
    const measuredWhenRemoved = w.cli.requestsFor('coverage', { cwd: B.cwd }).length;
    const removed = w.host.changeWorkspaceFolders({ remove: [B.open] });
    held.release();
    await Promise.all([added, removed]);
    await w.settle();

    expect(await acHover(w, sharedTest(A), 'AC-02')).toContain('From folder A');
    // B is not open. Nothing of it is shown, and no measurement of it was
    // started after it left.
    expect(await insights(w, sharedTest(A))).toEqual({ sharedCards: 1, uncovered: ['From folder A'] });
    expect(await acHover(w, sharedTest(B), 'AC-02')).toBeUndefined();
    expect(w.cli.requestsFor('coverage', { cwd: B.cwd })).toHaveLength(measuredWhenRemoved);
  });

  it('folder replaced, answer already delivered: the old report is not taken for the new folder`s', async () => {
    // The other folder-replacement cases cancel or never start the old call.
    // Here the old coverage call has finished: its callback has run and the
    // client's promise is resolved. Only the code waiting on that promise
    // has not run yet. B is removed and added again in the same turn, before
    // it can. Nothing can cancel the call any more, so the result itself
    // must be dropped.
    const w = await startTwoFolders();
    const BOTH = { sharedCards: 2, uncovered: ['From folder A', 'From folder B'] };
    expect(await insights(w, sharedTest(A))).toEqual(BOTH);

    const old = w.cli.holdNextCoverage(B.cwd);
    const save = w.host.save(consumerFile(B));
    await w.settle(() => old.hasArrived());
    expect(old.hasArrived()).toBe(true);

    // No `await` between these four lines: they run in one turn.
    old.release();
    const removed = w.host.changeWorkspaceFoldersAtAnyTime({ remove: [B.open] });
    const fresh = w.cli.holdNextCoverage(B.cwd);
    const added = w.host.changeWorkspaceFoldersAtAnyTime({ add: [B.open] });

    await w.settle(() => fresh.hasArrived());
    expect(fresh.hasArrived()).toBe(true);
    await w.settle();

    // The new B has asked for its first measurement and has no answer yet.
    // A workspace-wide view has nothing of B to show.
    expect(await insights(w, sharedTest(A))).toEqual({ sharedCards: 1, uncovered: ['From folder A'] });

    fresh.release();
    await Promise.all([save, removed, added]);
    await w.settle();
    expect(await insights(w, sharedTest(A))).toEqual(BOTH);
  });
});

// @spec spec-vscode
// @ac AC-118
describe('[spec-vscode/AC-118] Tier 1 CodeLens reads each recorded outcome', () => {
  it('shows a missing result on a covered criterion and updates after a new measurement', async () => {
    const spec = smallSpec('test-simple', { 'AC-01': 'Create an order', 'AC-02': 'Reject a duplicate' }, 1);
    const report = (advisory: boolean, status: string | null) => {
      const covered = status === 'failed' ? ['AC-02'] : ['AC-01', 'AC-02'];
      const uncovered = status === 'failed' ? ['AC-01'] : [];
      const fixture = { specId: spec.id, tier: 1, covered, uncovered, specFile: SIMPLE_RELATIVE };
      return {
        ...coverageDocument([fixture]),
        entries: [{
          ...coverageEntry(fixture),
          criteria: ['AC-01', 'AC-02'].map(ac => ({
            ac_id: ac, status: covered.includes(ac) ? 'covered' : 'uncovered',
            result_status: ac === 'AC-01' ? status : 'passed', files: ['orders_test.go'],
          })),
        }],
        ...(advisory ? { tier1_evidence: [{
          spec_id: spec.id, threshold: 100, threshold_source: 'default', weak_threshold: false,
          critical_total: 2, critical_linked: 2, critical_passed: status === 'passed' ? 2 : 1,
        }] } : {}),
      };
    };
    const w = await activateIn([ROOT], setup => {
      setup.files.write(MANIFEST, MANIFEST_TEXT);
      addSpec(setup, SIMPLE_FILE, spec);
      setup.cli.coverageReturns(ROOT, report(true, null));
    });
    async function title(ac: string): Promise<string | undefined> {
      const line = w.host.locate(SIMPLE_FILE, 'id: ' + ac).line;
      return (await w.host.codeLenses(SIMPLE_FILE)).find(lens => lens.line === line)?.title;
    }

    const requests = w.cli.requestsFor('coverage', { cwd: ROOT }).length;
    expect(await title('AC-01')).toContain('no recorded result');
    expect(await title('AC-02')).toContain('recorded: passed');
    expect(w.cli.requestsFor('coverage', { cwd: ROOT })).toHaveLength(requests);

    w.cli.coverageReturns(ROOT, report(true, 'failed'));
    await runSync(w);
    expect(await title('AC-01')).toContain('recorded: failed');

    w.cli.coverageReturns(ROOT, report(false, 'passed'));
    await runSync(w);
    expect(await title('AC-01')).not.toContain('recorded');
  });
});

// @ac AC-118
describe('[spec-vscode/AC-118] Tier 1 evidence in the editor', () => {
  const folderA = { cwd: '/A&one', open: '/A&one/service' };
  const report = (passed: number, weak: boolean) => {
    const doc = coverageDocument([{ ...sharedEntry(), covered: ['AC-01', 'AC-02'], uncovered: [] }]);
    (doc.entries as Array<Record<string, unknown>>)[0].threshold = weak ? 50 : 100;
    return { ...doc, tier1_evidence: [{
      spec_id: 'shared', critical_total: 2, critical_linked: 2, critical_passed: passed,
      threshold: weak ? 50 : 100, threshold_source: weak ? 'spec.coverage_threshold' : 'default',
      weak_threshold: weak,
    }] };
  };

  async function startReports() {
    return activateIn([folderA.open, B.open], w => {
      arrangeFolder(w, folderA, [sharedSpec('Folder A')], report(0, false));
      arrangeFolder(w, B, [sharedSpec('Folder B')], report(1, true));
    });
  }

  it('shows distinct links and recorded passes even when both thresholds pass', async () => {
    const w = await startReports();
    const rows = await w.host.treeRows('specterCoverage');
    const a = rows.find(row => row.resourcePath === sharedFile(folderA))!;
    const b = rows.find(row => row.resourcePath === sharedFile(B))!;
    const linked = /linked critical ACs 2\/2/i;
    const weak = /spec\.coverage_threshold.*50%.*100%/;
    expect(a.description).toMatch(linked);
    expect(a.description).toMatch(/recorded passes 0\/2/i);
    expect(a.description).not.toMatch(weak);
    expect(b.description).toMatch(linked);
    expect(b.description).toMatch(/recorded passes 1\/2/i);
    expect(b.description).toMatch(weak);
    const decorate = (file: string) => w.host.fileDecorations[0].provideFileDecoration(Uri.file(file))?.tooltip;
    expect(decorate(sharedFile(folderA))).toMatch(/recorded passes 0\/2/i);
    expect(decorate(sharedFile(B))).toMatch(weak);
    const status = w.host.statusBarItems[0];
    expect(status.text).toContain('2 specs');
    expect(status.text).toMatch(/threshold/i);
    expect(status.text + ' ' + status.tooltip).toMatch(/linked critical ACs 4\/4.*recorded passes 1\/4/i);

    await w.host.executeCommand('specter.openInsights');
    const html = w.host.panels[0].webview.html;
    expect(html).toMatch(/<h1>[^<]*threshold/i);
    expect(html).toContain('/A&amp;one/service');
    expect(html).not.toContain('/A&one/service');
    expect(html).toMatch(/linked critical ACs 2\/2.*recorded passes 0\/2/i);
    expect(html).toMatch(/linked critical ACs 2\/2.*recorded passes 1\/2/i);
    expect(html).toMatch(weak);
  });

  it('drops unavailable counts for one folder and retains the other folder’s report', async () => {
    const w = await startReports();
    await w.host.executeCommand('specter.openInsights');
    const panel = w.host.panels[0];
    expect(panel.webview.html).toMatch(/recorded passes 0\/2/i);
    const legacy = coverageDocument([{ ...sharedEntry(), covered: ['AC-01','AC-02'], uncovered: [] }]);
    w.cli.coverageReturns(folderA.cwd, legacy);
    await runSync(w);
    const status = w.host.statusBarItems[0];
    expect(status.text + ' ' + status.tooltip).toMatch(/1 of 2 Tier 1 specs/i);
    for (const replacement of [legacy, refusalDocument()]) {
      w.cli.coverageReturns(folderA.cwd, replacement);
      await runSync(w);
      const rows = await w.host.treeRows('specterCoverage');
      const other = rows.find(row => row.resourcePath === sharedFile(B));
      expect(other?.description).toMatch(/recorded passes 1\/2/i);
      const html = panel.webview.html;
      expect(html).not.toMatch(/recorded passes 0\/2/i);
      expect(html).toMatch(/recorded passes 1\/2/i);
    }
    expect(status.text).toContain('error');
    expect(panel.webview.html).toMatch(/refus|did not run/i);
    await w.host.changeWorkspaceFolders({ remove: [B.open] });
    expect(panel.webview.html).not.toMatch(/recorded passes/i);
    const lastHTML = panel.webview.html;
    panel.dispose();
    w.cli.coverageReturns(folderA.cwd, report(2, false));
    await runSync(w);
    expect(panel.webview.html).toBe(lastHTML);
  });
});

// @ac AC-119
describe('[spec-vscode/AC-119] each criterion links its own reported files', () => {
  it('keeps failed links, resolves paths per manifest and reveals a legacy file at its spec', async () => {
    const files = ['tests/create.ts', 'tests/refund.ts'];
    const fixture = { ...sharedEntry(), testFiles: files, noTest: [] };
    const report = coverageDocument([fixture]);
    (report.entries as Array<Record<string, unknown>>)[0].criteria = [
      { ac_id: 'AC-01', status: 'covered', result_status: 'passed', files: [files[0]] },
      { ac_id: 'AC-02', status: 'uncovered', result_status: 'failed', files: [files[1]] },
    ];
    const w = await activateIn([A.open, B.open], world => {
      for (const folder of [A, B]) arrangeFolder(world, folder, [sharedSpec('Parcel')], report);
    });
    const provider = w.host.treeView('specterCoverage').provider;
    const leaves = async () => (await w.host.treeRows('specterCoverage'))
      .filter(row => row.trail.length === 3).map(row => [row.trail[1], row.resourcePath]);
    const paths = (folder: typeof A) => [
      ['AC-01', folder.cwd + '/' + files[0]], ['AC-02', folder.cwd + '/' + files[1]],
    ];
    expect(await leaves()).toEqual([...paths(A), ...paths(B)]);
    const itemFor = async (file: string) => provider.getTreeItem(provider.findElementForFile(file));
    const refund = paths(A)[1][1];
    expect((await itemFor(refund)).command.arguments[0].fsPath).toBe(refund);

    w.cli.coverageReturns(B.cwd, coverageDocument([fixture]));
    await runSync(w);
    expect(await leaves()).toEqual(paths(A));
    expect((await itemFor(paths(B)[1][1])).command.arguments[0].fsPath).toBe(sharedFile(B));
    const ids = (await w.host.treeRows('specterCoverage')).filter(row => row.trail.length === 2);
    expect(ids.map(row => [row.label, row.description])).toEqual([
      ['AC-01', 'covered'], ['AC-02', 'uncovered'], ['AC-01', 'covered'], ['AC-02', 'uncovered'],
    ]);
  });
});

describe('scoped actions from the registered editor', () => {
  const command = {
    explain: 'specter.explainSelected', check: 'specter.checkSelected',
    coverage: 'specter.coverageSelected', sync: 'specter.syncSelected', syncRun: 'specter.runLinkedTests',
  } as const;
  const verbs = ['explain', 'check', 'coverage', 'sync'] as const;
  const inspect = 'specter.inspectTarget';
  const scope = 'shared:AC-02';
  const channel = (w: Loaded) => w.host.outputs.get('Specter Scoped Reports')?.join('\n') ?? '';
  function document(verb: typeof verbs[number], selector: string) {
    const common = { scope: selector, target: { description: 'Shared target' }, test_execution: { tests_run: 0 } };
    switch (verb) {
      case 'explain': return { ...common, target_lookup: 'found', spec_id: 'shared', criteria: [] };
      case 'check': return { ...common, structural_check: { status: 'pass', target_lookup: 'found', dependency_resolution: 'resolved' }, diagnostics: [], summary: {} };
      case 'coverage': return { ...common, policy: { status: 'pass' }, criteria: [] };
      case 'sync': return { ...common, target_lookup: 'found', phases: [], passed: false, evidence_source: 'artifact',
        test_execution: { tests_run: 0, runner_invocations: 0, tests: [], observations_complete: true } };
    }
  }
  async function treeTargets(w: Loaded) {
    const p = w.host.treeView('specterCoverage').provider;
    const spec = (await p.getChildren()).find((n: { file: string }) => n.file === sharedFile(B));
    return { spec, ac: (await p.getChildren(spec)).find((n: { id: string }) => n.id === 'AC-02') };
  }

  // @ac AC-120
  it('[spec-vscode/AC-120] opens the complete selected spec and criterion reports from folder B, including a nonzero verdict', async () => {
    const w = await startTwoFolders();
    const targets = await treeTargets(w);
    const pkg = require('../../package.json');
    for (const [target, selector] of [[targets.spec, 'shared'], [targets.ac, scope]]) {
      for (const verb of verbs) {
        const doc = { ...document(verb, selector), future_field: 'retained' };
        const code = verb === 'sync' ? 1 : 0;
        w.cli.selectedReturns(B.cwd, verb, selector, JSON.stringify(doc), code);
        const before = w.cli.requests.length;
        await w.host.executeCommand(command[verb], target);
        const issued = w.cli.requests.slice(before);
        expect(issued).toHaveLength(1);
        expect(issued[0].cwd).toBe(B.cwd);
        expect(issued[0].args).toEqual(expect.arrayContaining([verb, selector, '--json']));
        expect(issued[0].args).not.toContain('--run');
        expect(channel(w)).toContain(B.open);
        expect(channel(w)).toContain(selector);
        expect(channel(w)).toMatch(new RegExp('exit (code )?' + code, 'i'));
        expect(channel(w)).toContain(JSON.stringify(doc, null, 2));
        expect(pkg.contributes.menus['view/item/context'].some((m: {command: string}) => m.command === command[verb])).toBe(true);
      }
    }
    w.cli.selectedReturns(B.cwd, 'coverage', scope, '{"entries":[]}', 0);
    await w.host.executeCommand(command.coverage, targets.ac);
    expect(channel(w)).toMatch(/fail|incompatible|error/i);
    expect(channel(w)).not.toContain('future_field');
  });

  it('[spec-vscode/AC-120] offers the spec and each AC in the active file and makes duplicate global choices distinct', async () => {
    const w = await startTwoFolders();
    w.host.setActiveEditor(sharedFile(B));
    const doc = document('explain', scope);
    w.cli.selectedReturns(B.cwd, 'explain', scope, JSON.stringify(doc), 0);
    w.host.pickChoices.push(items => {
      expect(items.map(i => i.label)).toEqual(expect.arrayContaining(['shared', 'shared:AC-01', scope]));
      expect(items.filter(i => i.label === scope)).toHaveLength(1);
      return items.find(i => i.label === scope);
    }, items => items.find(i => i.label === 'Explain'));
    await w.host.executeCommand(inspect);
    expect(channel(w)).toContain(JSON.stringify(doc, null, 2));
    w.host.activeTextEditor = undefined;
    const before = w.cli.requests.length;
    w.host.pickChoices.push(items => {
      const matches = items.filter(i => i.label === scope);
      expect(matches).toHaveLength(2);
      expect(matches.map(i => i.description)).toEqual(expect.arrayContaining([A.open, B.open]));
      return undefined;
    });
    await w.host.executeCommand(inspect);
    expect(w.host.pickChoices).toHaveLength(0);
    expect(w.cli.requests).toHaveLength(before);
  });

  it('[spec-vscode/AC-120] inspects a literal selector in the chosen folder after workspace coverage refuses', async () => {
    const w = await startTwoFolders();
    w.cli.coverageReturns(B.cwd, refusalDocument());
    await runSync(w);
    const selector = '--run';
    const doc = { scope: selector, target_lookup: 'not_found',
      stop_reason: { kind: 'unknown_scope', message: 'No matching spec' }, test_execution: { tests_run: 0 } };
    w.cli.selectedReturns(B.cwd, 'explain', selector, JSON.stringify(doc), 1);
    w.host.activeTextEditor = undefined;
    w.host.pickChoices.push(items => items.find(i => i.description === B.open && /enter/i.test(i.label)),
      items => items.find(i => i.label === 'Explain'));
    w.host.inputAnswers.push(selector);
    let before = w.cli.requests.length;
    await w.host.executeCommand(inspect);
    const issued = w.cli.requests.slice(before);
    expect(issued).toHaveLength(1);
    expect(issued[0].cwd).toBe(B.cwd);
    expect(issued[0].args).toEqual(['explain', '--json', '--', selector]);
    expect(channel(w)).toMatch(/exit code 1/i);
    expect(channel(w)).toContain(JSON.stringify(doc, null, 2));

    w.host.setActiveEditor(sharedFile(B));
    for (const answer of [undefined, '   ']) {
      w.host.inputAnswers.push(answer);
      before = w.cli.requests.length;
      await w.host.executeCommand(inspect);
      expect(w.cli.requests).toHaveLength(before);
    }
    expect(w.host.inputAnswers).toHaveLength(0);
  });

  // @ac AC-121
  it('[spec-vscode/AC-121] runs linked tests only for an explicit trusted action, and rejects a removed folder’s row', async () => {
    const w = await startTwoFolders();
    const { ac } = await treeTargets(w);
    expect(w.cli.requests.some(r => r.args.includes('--run'))).toBe(false);
    const doc = { ...document('sync', scope), evidence_source: 'fresh',
      test_execution: { tests_run: 2, runner_invocations: 1, tests: [], observations_complete: false } };
    w.cli.selectedReturns(B.cwd, 'sync', scope, JSON.stringify(doc), 1);
    await w.host.executeCommand(command.syncRun, ac);
    expect(w.cli.requests.filter(r => r.args.includes('--run')).map(r => r.cwd)).toEqual([B.cwd]);
    expect(channel(w)).toContain(JSON.stringify(doc, null, 2));

    w.host.trusted = false;
    const before = w.cli.requests.length;
    await w.host.executeCommand(command.syncRun, ac);
    expect(w.cli.requests).toHaveLength(before);
    expect(channel(w)).toMatch(/trust/i);
    expect(channel(w)).not.toContain('runner_invocations');
    await w.host.changeWorkspaceFolders({ remove: [B.open] });
    const afterRemoval = w.cli.requests.length;
    await w.host.executeCommand(command.coverage, ac);
    expect(w.cli.requests).toHaveLength(afterRemoval);
    expect(channel(w)).toMatch(/unavailable|stale|no longer/i);
  });
});
