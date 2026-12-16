// @spec spec-vscode
import { coverageDocument, MANIFEST_TEXT, parseDocument, specYaml, type World } from './specIndexHarness';
import type { Extras } from './breakingChangeHarness';

jest.mock('vscode', () => require('./breakingChangeHarness').createVscodeStandIn(), { virtual: true });
jest.mock('child_process', () =>
  require('./breakingChangeHarness').createChildProcessSwitch(jest.requireActual('child_process')),
);
jest.mock('fs', () => require('./specIndexHarness').createFsOverlay(jest.requireActual('fs')));
jest.mock('../binaryDiscovery', () => ({
  ...jest.requireActual('../binaryDiscovery'),
  planBinaryResolution: jest.fn(),
}));

const root = '/work/project';
const manifest = root + '/specter.yaml';
const file = (tier: number) => root + '/specs/f' + tier + '.spec.yaml';
const report = coverageDocument([1, 2, 3].map(tier => ({
  specId: 'probe-' + tier, tier, specFile: 'specs/f' + tier + '.spec.yaml',
  covered: ['AC-01'], uncovered: [],
})));

async function activate() {
  jest.resetModules();
  const w: World = require('./specIndexHarness').world;
  const extras: Extras = require('./breakingChangeHarness').extras;
  require('../binaryDiscovery').planBinaryResolution.mockReturnValue({
    resolved: w.binaryPath, source: 'path', download: null, skipped: [], writes: [],
  });
  const extension = require('../extension');
  w.host.setWorkspaceFolders([root]);
  w.files.write(manifest, MANIFEST_TEXT);
  for (const tier of [1, 2, 3]) {
    const spec = {
      id: 'probe-' + tier, tier, status: 'approved',
      constraints: [{ id: 'C-01', description: 'First' }, { id: 'C-02', description: 'Second' }],
      criteria: [{ id: 'AC-01', description: 'test', references: ['C-01'] }],
    };
    w.files.write(file(tier), specYaml(spec));
    w.cli.parseReturns(file(tier), parseDocument(file(tier), spec));
  }
  w.cli.coverageReturns(root, report);
  w.cli.diffExits(file(1), 0);
  const check = jest.spyOn(require('../client').SpecterClient.prototype, 'check').mockResolvedValue({
    diagnostics: ['error', 'warning', 'info', 'warning'].map((severity, i) => ({
      severity, kind: 'orphan_constraint', specID: i === 3 ? 'missing' : 'probe-' + (i + 1),
      message: 'Orphan C-02',
    })),
  });
  await extension.activate(w.host.context(require('../../package.json')));
  await w.settle();
  const entries = extras.collections[0].entries;
  return { ...w, entries, check };
}

afterEach(() => {
  require('../extension').deactivate();
  jest.restoreAllMocks();
});

// @ac AC-122
it('[spec-vscode/AC-122] assigns workspace findings even if the subsequent coverage call fails', async () => {
  const w = await activate();
  w.cli.coverageFailsToSpawn(root);
  await w.host.save(file(1));
  await w.settle();
  for (const tier of [1, 2, 3]) {
    expect(w.entries.get(file(tier))).toEqual([
      expect.objectContaining({ severity: tier - 1, message: 'Orphan C-02' }),
    ]);
  }
  expect(w.entries.get(manifest)).toEqual([
    expect.objectContaining({ message: expect.stringContaining('missing'), severity: 1 }),
  ]);
  w.check.mockResolvedValue({ diagnostics: [] });
  await w.host.save(file(1));
  await w.settle();
  expect(w.entries.size).toBe(0);
});

// @ac AC-123
it('[spec-vscode/AC-123] replaces only coverage findings, including on shared URIs', async () => {
  const w = await activate();
  const old = root + '/specs/old.spec.yaml';
  w.cli.coverageReturns(root, {
    ...report,
    parse_errors: [
      { file: 'specs/f3.spec.yaml', message: 'Invalid value' },
      { file: 'specs/old.spec.yaml', message: 'Invalid syntax' },
    ],
  });
  await w.host.save(file(1));
  await w.settle();
  const info = expect.objectContaining({ message: 'Orphan C-02', severity: 2 });
  const error = expect.objectContaining({ message: 'Orphan C-02', severity: 0 });
  expect(w.entries.get(file(1))).toEqual([error]);
  expect(w.entries.get(file(3))).toEqual([info, expect.objectContaining({ message: 'Invalid value' })]);
  expect(w.entries.get(old)).toEqual([expect.objectContaining({ message: 'Invalid syntax' })]);

  w.cli.coverageReturns(root, report);
  await w.host.commandHandlers.get('specter.runSync')!();
  await w.settle();
  expect(w.entries.get(file(1))).toEqual([error]);
  expect(w.entries.get(file(3))).toEqual([info]);
  expect(w.entries.has(old)).toBe(false);
});

// @ac AC-123
it('[spec-vscode/AC-123] shows the same parse failure only once and retains it after a coverage-only refresh', async () => {
  const w = await activate();
  const failure = { file: 'specs/f1.spec.yaml', type: 'yaml_syntax', message: 'Unexpected end', line: 3 };
  const invalid = { ok: false, errors: [failure] };
  w.cli.parseReturns(file(1), invalid);
  w.cli.coverageReturns(root, { ...report, parse_errors: [failure] });
  await w.host.save(file(1));
  await w.settle();
  const count = () => (w.entries.get(file(1)) as { message: string }[]).filter(
    d => d.message.includes(failure.message),
  ).length;
  expect(count()).toBe(1);
  w.cli.coverageReturns(root, report);
  await w.host.commandHandlers.get('specter.runSync')!();
  await w.settle();
  expect(count()).toBe(1);
});
