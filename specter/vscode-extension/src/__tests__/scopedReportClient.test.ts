// @spec spec-vscode
import { SpecterClient } from '../client';

type Action = 'explain' | 'check' | 'coverage' | 'sync' | 'syncRun';
type Report = { document: Record<string, unknown>; exitCode: number };
const mockExec = jest.fn();
jest.mock('child_process', () => ({ execFile: (...args: unknown[]) => mockExec(...args) }));

const scope = 'orders:AC-01';
const target = { description: 'Place an order', source: { file: 'specs/orders.spec.yaml', line: 18 } };
const execution = { tests_run: 0 };
const stopped = { kind: 'unknown_scope', message: 'unknown spec "orders"' };
const phases = ['parse', 'resolve', 'check', 'coverage'].map(phase => ({ phase, status: 'passed' }));
const docs = {
  explain: { scope, target_lookup: 'found', target, spec_id: 'orders', criteria: [], test_execution: execution },
  check: { scope, target, structural_check: { status: 'pass', target_lookup: 'found', dependency_resolution: 'resolved', findings: 0 },
    diagnostics: [], summary: { errors: 0, warnings: 0, info: 0 }, test_execution: execution },
  coverage: { scope, target, policy: { status: 'pass', threshold: 100, strictness: 'annotation' }, criteria: [], test_execution: execution },
  sync: { scope, target_lookup: 'found', target, phases, passed: true, evidence_source: 'artifact',
    test_execution: { runner_invocations: 0, tests_run: 0, tests: [], observations_complete: true } },
};
const stops = {
  explain: { scope, target_lookup: 'not_found', stop_reason: stopped, entries: [], summary: {}, test_execution: execution },
  check: { ...docs.check, target: undefined, structural_check: { status: 'not_run', target_lookup: 'not_found', dependency_resolution: 'not_run' },
    diagnostics: [{ kind: 'unknown_scope', severity: 'error', message: stopped.message, spec_id: '' }], summary: { errors: 1, warnings: 0, info: 0 } },
  coverage: { scope, stop_reason: stopped, policy: { status: 'not_measured' }, criteria: [], test_execution: execution },
  sync: { ...docs.sync, target: undefined, target_lookup: 'not_found', passed: false, evidence_source: 'none', reason: stopped.message },
};

let client: SpecterClient;
const call = (action: Action, selector = scope): Promise<Report> =>
  (client as SpecterClient & { scopedReport(a: Action, s: string): Promise<Report> }).scopedReport(action, selector);
const tick = () => new Promise<void>(done => setImmediate(done));
function reply(doc: object | string, code: number | null) {
  mockExec.mockImplementationOnce((_binary, _argv, _options, callback) => {
    const error = code === 0 ? null : Object.assign(new Error('CLI stopped'), { code });
    setImmediate(() => callback(error, typeof doc === 'string' ? doc : JSON.stringify(doc), 'diagnostic'));
    return { exitCode: code, kill: jest.fn() };
  });
}
beforeEach(() => {
  mockExec.mockReset();
  client = new SpecterClient({ binaryPath: '/opt/specter', manifestPath: '/workspace/folder/nested/specter.yaml', workspaceFolder: '/workspace/folder' });
});
afterEach(() => client.dispose());

// @ac AC-120
describe('[spec-vscode/AC-120] scoped CLI reports', () => {
  it.each(['explain', 'check', 'coverage', 'sync', 'syncRun'] as const)('executes one literal %s action and preserves the wire report', async action => {
    const command = action === 'syncRun' ? 'sync' : action;
    const doc = docs[command];
    reply(doc, 0);
    await expect(call(action)).resolves.toEqual({ document: doc, exitCode: 0 });
    const [binary, args, options] = mockExec.mock.calls[0];
    expect([binary, args, options.cwd]).toEqual(['/opt/specter', [command, '--json', ...(action === 'syncRun' ? ['--run'] : []), '--', scope], '/workspace/folder/nested']);
    expect(options.shell).toBeFalsy();
    expect(mockExec).toHaveBeenCalledTimes(1);
  });
  it.each(['explain', 'check', 'coverage', 'sync'] as const)('preserves a nonzero %s refusal', async action => {
    const stoppedReport = stops[action];
    reply(stoppedReport, 1);
    await expect(call(action)).resolves.toEqual({ document: stoppedReport, exitCode: 1 });
  });
  it.each([
    ['coverage', { entries: [], summary: {} }],
    ['check', { scope, diagnostics: [], summary: {} }],
    ['sync', { ...docs.sync, scope: 'sibling' }],
    ['explain', docs.sync],
    ['check', 'unknown flag: --json'],
  ] as const)('rejects unsupported, unscoped or mismatched %s output', async (action, doc) => {
    reply(doc, 1);
    await expect(call(action)).rejects.toThrow(/exit(?: code)? 1/i);
    expect(mockExec).toHaveBeenCalledTimes(1);
  });
  it('retains a selected report larger than the default Node buffer', async () => {
    const doc = { ...docs.check, diagnostics: [{ kind: 'detail', message: 'a'.repeat(1024 * 1024 + 100) }] };
    const stdout = JSON.stringify(doc);
    mockExec.mockImplementationOnce((_file, _args, opts, cb) => {
      const tooLarge = Buffer.byteLength(stdout) > (opts.maxBuffer ?? 1024 * 1024);
      const err = tooLarge ? Object.assign(new Error('stdout maxBuffer exceeded'), { code: 'ERR_CHILD_PROCESS_STDIO_MAXBUFFER' }) : null;
      setImmediate(() => cb(err, tooLarge ? '' : stdout, ''));
      return { exitCode: 0, kill: jest.fn() };
    });
    await expect(call('check')).resolves.toEqual({ document: doc, exitCode: 0 });
    expect(mockExec).toHaveBeenCalledTimes(1);
  });
  it('reports the finite capture limit without retrying a linked test', async () => {
    mockExec.mockImplementationOnce((_file, _args, opts, cb) => {
      expect(Number.isFinite(opts.maxBuffer)).toBe(true);
      setImmediate(() => cb(Object.assign(new Error('stdout maxBuffer exceeded'), { code: 'ERR_CHILD_PROCESS_STDIO_MAXBUFFER' }), '', ''));
      return { exitCode: null, kill: jest.fn() };
    });
    await expect(call('syncRun')).rejects.toThrow(/scoped.*32 MiB/i);
    expect(mockExec).toHaveBeenCalledTimes(1);
  });
  it('rejects a process ended without an exit code despite a partial or complete document', async () => {
    reply(docs.sync, null);
    await expect(call('sync')).rejects.toThrow();
  });
});

// @ac AC-121
describe('[spec-vscode/AC-121] explicit selected tests', () => {
  it('serializes a background refresh behind the running process', async () => {
    let finish!: () => void;
    const proc = { exitCode: 0, kill: jest.fn() };
    mockExec.mockImplementationOnce((_file, _args, _opts, cb) => {
      finish = () => cb(null, JSON.stringify(docs.sync), '');
      return proc;
    });
    reply({ entries: [], summary: {} }, 0);
    const run = call('syncRun');
    const refresh = client.coverage();
    await tick();
    expect(mockExec).toHaveBeenCalledTimes(1);
    expect(proc.kill).not.toHaveBeenCalled();
    finish();
    await run;
    await refresh;
    expect(mockExec).toHaveBeenCalledTimes(2);
  });
  it('terminates an outstanding run on folder disposal and starts no queued action', async () => {
    const proc = { exitCode: null, kill: jest.fn() };
    mockExec.mockReturnValueOnce(proc);
    const run = expect(call('syncRun')).rejects.toThrow('aborted');
    const queued = expect(call('explain')).rejects.toThrow('aborted');
    await tick();
    client.dispose();
    await Promise.all([run, queued]);
    expect(proc.kill).toHaveBeenCalledTimes(1);
    expect(mockExec).toHaveBeenCalledTimes(1);
  });
});
