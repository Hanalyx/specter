// @spec spec-coverage
import { readFileSync } from 'fs';
import * as path from 'path';
import { SpecterClient } from '../client';

const mockExecFile = jest.fn();
jest.mock('child_process', () => ({
  execFile: (...args: unknown[]) => mockExecFile(...args),
}));

// @ac AC-86
it('[spec-coverage/AC-86] reads the existing coverage fields with an added constraints array on exit 2', async () => {
  const golden = path.resolve(__dirname, '../../../cmd/specter/testdata/constraint-view/failed.json.stdout');
  const baseline: object = JSON.parse(readFileSync(golden, 'utf8'));
  const extended = {
    ...baseline,
    constraints: [{
      spec_id: 'parcel-label',
      constraint_id: 'C-01',
      description: 'A label must identify its parcel.',
      cited_by: [{
        ac_id: 'AC-01',
        annotations: [{ path: 'label_test.go', line: 2 }],
        run_results: [{ status: 'failed', stream: 'default' }],
        approval: { state: 'not_gated' },
      }],
      missing: [],
    }],
  };
  const client = new SpecterClient({
    binaryPath: 'specter', manifestPath: 'specter.yaml', workspaceFolder: '.',
  });
  async function readReport(document: object) {
    mockExecFile.mockImplementationOnce((_file, _args, _options, callback) => {
      const error = Object.assign(new Error('coverage failed'), { code: 2 });
      process.nextTick(() => callback(error, JSON.stringify(document), ''));
      return { exitCode: 2, kill: jest.fn() };
    });
    return client.coverage();
  }

  const original = await readReport(baseline);
  const report = await readReport(extended);
  expect(original.entries).toHaveLength(1);
  expect(original.entries[0].specID).toBe('parcel-label');
  expect(report.entries).toEqual(original.entries);
  expect(report.summary).toEqual(original.summary);
});
