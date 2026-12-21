// @spec spec-vscode
import { checksByFile } from '../diagnostics';

// @ac AC-124
it('[spec-vscode/AC-124] locates the example and links to its constraint only for a resolved spec', () => {
  const finding = { kind: 'example_comparison', severity: 'error' as const, specID: 'demo',
    message: 'AC-01 violated expected_output.y <= 20', constraintID: 'C-01', line: 14, constraintLine: 6 };
  const entries = [{ specID: 'demo', specFile: 'demo.spec.yaml' }];
  for (const line of [14, 10]) {
    const sample = { ...finding, line };
    const file = checksByFile([sample], entries, 'specter.yaml');
    expect(file.get('demo.spec.yaml')?.[0]).toMatchObject({
      message: finding.message, severity: 'error', range: { start: { line: line - 1 } },
      relatedConstraint: { id: 'C-01', line: 5 },
    });
  }
  const unresolved = checksByFile([finding], [], 'specter.yaml');
  expect(unresolved.get('specter.yaml')?.[0]).not.toHaveProperty('relatedConstraint');
});

import * as diagnostics from '../diagnostics';
import type { SpecterCheckDiagnostic } from '../types';

it('[spec-vscode/AC-124] scoped check and sync preserve comparison findings for the requested spec only', () => {
  const raw = {
    kind: 'example_comparison', severity: 'error', message: 'AC-01 violated expected_output.y <= 20',
    spec_id: 'demo', ac_id: 'AC-01', constraint_id: 'C-01', line: 14, constraint_line: 6,
  };
  const decode = (diagnostics as unknown as {
    scopedComparisons: (doc: unknown, spec: string) => SpecterCheckDiagnostic[];
  }).scopedComparisons;
  for (const doc of [{ summary: {} }, { phases: [] }]) {
    const found = decode({ ...doc, diagnostics: [raw, { ...raw, spec_id: 'other' }] }, 'demo');
    const result = checksByFile(found, [{ specID: 'demo', specFile: 'demo.spec.yaml' }], 'specter.yaml');
    expect(result.get('demo.spec.yaml')).toHaveLength(1);
    expect(result.get('demo.spec.yaml')?.[0]).toMatchObject({
      message: raw.message, severity: raw.severity, range: { start: { line: 13 } },
      relatedConstraint: { id: 'C-01', line: 5 },
    });
  }
});
