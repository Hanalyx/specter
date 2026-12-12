// @spec spec-vscode
// @ac AC-118
import * as path from 'path';
import { SpecterClient } from '../client';
import { CoverageReportStore } from '../coverage';

let output = '';
jest.mock('child_process', () => ({
  execFile: (_file: string, args: string[], _opts: unknown,
    callback: (error: Error, stdout: string, stderr: string) => void) => {
    expect(args).toEqual(expect.arrayContaining(['coverage', '--json']));
    process.nextTick(() => callback(Object.assign(new Error('coverage policy'), { code: 1 }), output, ''));
    return { exitCode: 1, kill: jest.fn() };
  },
}));

const entry = {
  spec_id: 'orders', spec_file: 'orders.spec.yaml', tier: 1, total_acs: 3, covered_acs: [],
  uncovered_acs: [], coverage_pct: 100, threshold: 50, passes_threshold: true, test_files: [],
};
const evidence = {
  spec_id: 'orders', threshold: 50, threshold_source: 'settings.coverage.tier1',
  weak_threshold: true, critical_total: 3, critical_linked: 2, critical_passed: 1,
};
const report = { entries: [entry], summary: { total_specs: 1 } };

async function receive(store: CoverageReportStore, folder: string, doc: object): Promise<void> {
  output = JSON.stringify(doc);
  const client = new SpecterClient({ binaryPath: 'specter', manifestPath: folder + '/specter.yaml', workspaceFolder: folder });
  try {
    store.set(folder, await client.coverage(), folder);
  } finally {
    client.dispose();
  }
}

describe('[spec-vscode/AC-118] Tier 1 evidence intake', () => {
  let store: CoverageReportStore;
  beforeEach(() => { store = new CoverageReportStore(path.posix); });

  it('joins the CLI values to the owning folder and spec on each refresh', async () => {
    await receive(store, '/a', { ...report, tier1_evidence: [evidence] });
    await receive(store, '/b', { ...report, tier1_evidence: [{ ...evidence, critical_passed: 0, threshold: 100, threshold_source: 'default', weak_threshold: false }] });
    expect(store.merged()?.entries).toMatchObject([
      { specFile: '/a/orders.spec.yaml', tier1Evidence: { specID: 'orders', threshold: 50, thresholdSource: 'settings.coverage.tier1', weakThreshold: true, criticalTotal: 3, criticalLinked: 2, criticalPassed: 1 } },
      { specFile: '/b/orders.spec.yaml', tier1Evidence: { threshold: 100, thresholdSource: 'default', weakThreshold: false, criticalPassed: 0 } },
    ]);
    await receive(store, '/a', report); // a supported older CLI returns no advisory
    expect(store.get('/a')?.entries[0]).not.toHaveProperty('tier1Evidence');
    expect(store.get('/b')?.entries[0]).toHaveProperty('tier1Evidence.criticalPassed', 0);
  });

  it('looks up IDs without JavaScript object-key collisions and ignores extra fields', async () => {
    await receive(store, '/a', {
      ...report, entries: [{ ...entry, spec_id: 'constructor' }],
      tier1_evidence: [{ ...evidence, spec_id: 'constructor', future_criterion_count: 99 }],
    });
    expect(store.get('/a')?.entries[0]).toHaveProperty('tier1Evidence.specID', 'constructor');
    expect(store.get('/a')?.entries[0]).not.toHaveProperty('tier1Evidence.future_criterion_count');
  });

  it.each([
    ['missing evidence', { ...report, tier1_evidence: null }],
    ['unrelated spec', { ...report, tier1_evidence: [{ ...evidence, spec_id: 'other' }] }],
    ['unmeasured refusal', { ...report, stop_reason: { kind: 'unmet_precondition', message: 'Missing results' }, tier1_evidence: [evidence] }],
    ['lower tier', { ...report, entries: [{ ...entry, tier: 2 }], tier1_evidence: [evidence] }],
    ['missing count', { ...report, tier1_evidence: [{ ...evidence, critical_passed: undefined }] }],
    ['unrecognized threshold source', { ...report, tier1_evidence: [{ ...evidence, threshold_source: 'future' }] }],
    ['non-numeric threshold', { ...report, tier1_evidence: [{ ...evidence, threshold: '50' }] }],
    ['fractional count', { ...report, tier1_evidence: [{ ...evidence, critical_passed: 0.5 }] }],
    ['negative count', { ...report, tier1_evidence: [{ ...evidence, critical_passed: -1 }] }],
    ['count above total', { ...report, tier1_evidence: [{ ...evidence, critical_passed: 4 }] }],
    ['ambiguous spec entry', { ...report, entries: [entry, entry], tier1_evidence: [evidence] }],
    ['ambiguous evidence', { ...report, tier1_evidence: [evidence, { ...evidence, critical_passed: 0 }] }],
  ])('clears a previous advisory on %s', async (_label, doc) => {
    await receive(store, '/a', { ...report, tier1_evidence: [evidence] });
    expect(store.get('/a')?.entries[0]).toHaveProperty('tier1Evidence');
    await receive(store, '/a', doc as object);
    expect(store.get('/a')?.entries[0]).not.toHaveProperty('tier1Evidence');
  });
});
