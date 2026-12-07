// @spec spec-vscode
//
// Workspaces and coverage reports for the hover verdict contract tests
// (spec-vscode C-38, AC-98 to AC-103). Everything here is pure data: paths
// relative to the directory the CLI runs in, file text, and report entries.
// hoverVerdictContract.test.ts writes them to the in-memory disk.
// HOVER-INTERFACE.md, beside this file, lists the same content in prose.
//
// The same bytes were written to a real directory and measured once with the
// real CLI. HOVER-INTERFACE.md records what it returned for each.

import { specYaml, MANIFEST_TEXT, SERVICE_CONSUMER, SERVICE_MANIFEST_TEXT } from './specIndexHarness';
import type { EntryFixture, SpecFixture } from './specIndexHarness';

export interface HoverWorkspace {
  /** Spec files, by path relative to the CLI's directory. */
  specs: Record<string, SpecFixture>;
  /** Every other file, by path relative to the CLI's directory. */
  files: Record<string, string>;
  /** The entries of the completed coverage report scripted for it. */
  report: EntryFixture[];
}

/** Every file of the workspace, with the spec files written out as YAML. */
export function allFiles(ws: HoverWorkspace): Record<string, string> {
  const out: Record<string, string> = { ...ws.files };
  for (const [file, spec] of Object.entries(ws.specs)) out[file] = specYaml(spec);
  return out;
}

export const DESCRIPTIONS: Record<string, string> = {
  'AC-01': 'Payment intent is created',
  'AC-02': 'Payment intent is rejected',
  'AC-03': 'Payment intent is captured',
  'AC-011': 'Payment intent is logged',
};
export const REFUND_ISSUED = 'Refund is issued once';

/** Spec `payments`, tier 2: C-01, referenced by each criterion given. */
export function payments(criteria: string[]): SpecFixture {
  return {
    id: 'payments',
    tier: 2,
    status: 'approved',
    constraints: [{ id: 'C-01', description: 'MUST validate the payment' }],
    criteria: criteria.map(id => ({ id, description: DESCRIPTIONS[id], references: ['C-01'] })),
  };
}

const REFUNDS: SpecFixture = {
  id: 'refunds',
  tier: 2,
  status: 'approved',
  constraints: [{ id: 'C-01', description: 'MUST validate the refund' }],
  criteria: [{ id: 'AC-01', description: REFUND_ISSUED, references: ['C-01'] }],
};

const BODY = "test('fixture', () => {});";

/** A test file: the lines given, then one line of test code. */
export function source(...lines: string[]): string {
  return [...lines, BODY].join('\n') + '\n';
}

const PAYMENTS_FILE = 'specs/payments.spec.yaml';

// ---------------------------------------------------------------------------
// AC-98
// ---------------------------------------------------------------------------

export const AC98: HoverWorkspace = {
  specs: { [PAYMENTS_FILE]: payments(['AC-01', 'AC-02']) },
  files: {
    'specter.yaml': MANIFEST_TEXT,
    'tests/create.test.ts': source('// @spec payments', '// @ac AC-01'),
  },
  report: [
    {
      specId: 'payments',
      tier: 2,
      covered: ['AC-01'],
      uncovered: ['AC-02'],
      specFile: PAYMENTS_FILE,
      testFiles: ['tests/create.test.ts'],
    },
  ],
};

// ---------------------------------------------------------------------------
// AC-99
// ---------------------------------------------------------------------------

/**
 * f.test.ts holds a real reference to payments AC-01. The test makes it fail
 * on read, so it is the one listed file that would be a peer if its text
 * could be had.
 */
export const AC99_UNREADABLE = 'f.test.ts';

export const AC99: HoverWorkspace = {
  specs: {
    [PAYMENTS_FILE]: payments(['AC-01', 'AC-02', 'AC-03', 'AC-011']),
    'specs/refunds.spec.yaml': REFUNDS,
  },
  files: {
    'specter.yaml': MANIFEST_TEXT,
    'a.test.ts': source('// @spec payments', '// @ac AC-01'),
    'b.test.ts': source('// @spec payments', '// @ac AC-01'),
    'c.test.ts': source('// @spec payments', '// @ac AC-03'),
    'd.test.ts': source('// @spec refunds', '// @ac AC-01', '// @spec payments', '// @ac AC-03'),
    'e.test.ts': source(
      '// @spec payments',
      '// @ac AC-02',
      '// see AC-01 in the spec',
      "const note = '// @ac AC-01';",
    ),
    'f.test.ts': source('// @spec payments', '// @ac AC-01'),
    'g.test.ts': source('// @spec payments', '// @ac AC-011'),
    'h.test.ts': source(
      '// @spec payments',
      'const example = `',
      '// @spec refunds',
      '`;',
      '// @ac AC-02; AC-01',
    ),
    'i.test.ts': source('// @spec payments', '// @spec Not_Valid', '// @ac AC-01'),
  },
  report: [
    {
      specId: 'payments',
      tier: 2,
      covered: ['AC-01', 'AC-02', 'AC-03', 'AC-011'],
      uncovered: [],
      specFile: PAYMENTS_FILE,
      testFiles: [
        'a.test.ts',
        'b.test.ts',
        'c.test.ts',
        'd.test.ts',
        'e.test.ts',
        'f.test.ts',
        'g.test.ts',
        'h.test.ts',
        'i.test.ts',
      ],
    },
    {
      // d.test.ts annotates refunds AC-01, and no other file names refunds.
      specId: 'refunds',
      tier: 2,
      covered: ['AC-01'],
      uncovered: [],
      specFile: 'specs/refunds.spec.yaml',
      testFiles: ['d.test.ts'],
    },
  ],
};

// ---------------------------------------------------------------------------
// AC-101 and AC-102
// ---------------------------------------------------------------------------

export const AC101: HoverWorkspace = {
  specs: { [PAYMENTS_FILE]: payments(['AC-01', 'AC-02']) },
  files: {
    'specter.yaml': MANIFEST_TEXT,
    'a.test.ts': source('// @spec payments', '// @ac AC-01'),
    'b.test.ts': source('// @spec payments', '// @ac AC-01'),
  },
  report: [
    {
      specId: 'payments',
      tier: 2,
      covered: ['AC-01'],
      uncovered: ['AC-02'],
      specFile: PAYMENTS_FILE,
      testFiles: ['a.test.ts', 'b.test.ts'],
    },
  ],
};

/** AC-102 starts as AC-101 does: the same files and the same report. */
export const AC102_START: HoverWorkspace = AC101;

/** AC-102 after the edit and the next measurement: b.test.ts annotates AC-02 only. */
export const AC102_REFRESHED: HoverWorkspace = {
  specs: AC101.specs,
  files: { ...AC101.files, 'b.test.ts': source('// @spec payments', '// @ac AC-02') },
  report: [
    {
      specId: 'payments',
      tier: 2,
      covered: ['AC-01', 'AC-02'],
      uncovered: [],
      specFile: PAYMENTS_FILE,
      testFiles: ['a.test.ts', 'b.test.ts'],
    },
  ],
};

// ---------------------------------------------------------------------------
// AC-103
// ---------------------------------------------------------------------------

export const AC103_START: HoverWorkspace = {
  specs: { [PAYMENTS_FILE]: payments(['AC-01', 'AC-02']) },
  files: {
    'specter.yaml': MANIFEST_TEXT,
    'a.test.ts': source('// @spec payments', '// @ac AC-01'),
    'b.test.ts': source('// @spec payments', '// @ac AC-02'),
    'c.test.ts': source('// @spec payments', '// @ac AC-02'),
  },
  report: [
    {
      specId: 'payments',
      tier: 2,
      covered: ['AC-01', 'AC-02'],
      uncovered: [],
      specFile: PAYMENTS_FILE,
      testFiles: ['a.test.ts', 'b.test.ts', 'c.test.ts'],
    },
  ],
};

/** After c.test.ts is renamed to d.test.ts and AC-01 is removed from the spec. */
export const AC103_CHANGED: HoverWorkspace = {
  specs: { [PAYMENTS_FILE]: payments(['AC-02']) },
  files: {
    'specter.yaml': MANIFEST_TEXT,
    'a.test.ts': AC103_START.files['a.test.ts'],
    'b.test.ts': AC103_START.files['b.test.ts'],
    'd.test.ts': AC103_START.files['c.test.ts'],
  },
  report: [
    {
      specId: 'payments',
      tier: 2,
      covered: ['AC-02'],
      uncovered: [],
      specFile: PAYMENTS_FILE,
      testFiles: ['a.test.ts', 'b.test.ts', 'd.test.ts'],
    },
  ],
};

// ---------------------------------------------------------------------------
// Service folders: AC-100 and the stale evidence tests of AC-103
// ---------------------------------------------------------------------------

const SHARED_FILE = 'service/specs/shared.spec.yaml';
const EXTRA_FILE = 'service/specs/extra.spec.yaml';
/** Annotated, outside the manifest's test glob. The tests hover here. */
export const SHARED_HOVERED = 'service/src/shared.test.ts';
export const SERVICE_DRAFT = 'service/drafts/consumer.spec.yaml';

export interface ServiceOptions {
  /** The description of shared AC-01, different in each folder. */
  description: string;
  /**
   * The files under service/checks, by name. True: the file holds
   * `// @spec shared` then `// @ac AC-01`. False: test code and no annotation.
   */
  checks: Record<string, boolean>;
  /** Add a second measured spec, `extra`, that no test file annotates. */
  extra?: boolean;
  /** Add service/drafts/consumer.spec.yaml, outside specs_dir, to save. */
  draft?: boolean;
}

/**
 * One service folder, as the real CLI measures it. The manifest is one level
 * above the open folder `service`, as in the two-folder tests of C-37, so the
 * CLI's directory and the open folder differ. The report follows from the
 * files: shared AC-01 is covered when a file under service/checks annotates
 * it, and the entry lists exactly those files.
 */
export function serviceFolder(o: ServiceOptions): HoverWorkspace {
  const annotated = Object.keys(o.checks)
    .filter(name => o.checks[name])
    .sort()
    .map(name => `service/checks/${name}`);
  const specs: Record<string, SpecFixture> = {
    [SHARED_FILE]: {
      id: 'shared',
      tier: 2,
      status: 'approved',
      constraints: [{ id: 'C-01', description: 'MUST hold for shared' }],
      criteria: [{ id: 'AC-01', description: o.description, references: ['C-01'] }],
    },
  };
  const files: Record<string, string> = {
    'specter.yaml': SERVICE_MANIFEST_TEXT,
    [SHARED_HOVERED]: source('// @spec shared', '// @ac AC-01'),
  };
  for (const [name, hasAnnotation] of Object.entries(o.checks)) {
    files[`service/checks/${name}`] = hasAnnotation ? source('// @spec shared', '// @ac AC-01') : source();
  }
  const report: EntryFixture[] = [];
  if (o.extra) {
    specs[EXTRA_FILE] = {
      id: 'extra',
      tier: 2,
      status: 'approved',
      constraints: [{ id: 'C-01', description: 'MUST hold for extra' }],
      criteria: [{ id: 'AC-01', description: 'Extra criterion', references: ['C-01'] }],
    };
    report.push({ specId: 'extra', tier: 2, covered: [], uncovered: ['AC-01'], specFile: EXTRA_FILE, testFiles: [] });
  }
  if (o.draft) files[SERVICE_DRAFT] = specYaml(SERVICE_CONSUMER);
  report.push({
    specId: 'shared',
    tier: 2,
    covered: annotated.length > 0 ? ['AC-01'] : [],
    uncovered: annotated.length > 0 ? [] : ['AC-01'],
    specFile: SHARED_FILE,
    testFiles: annotated,
  });
  return { specs, files, report };
}

/** The one file under service/checks in AC-100. */
export const AC100_EVIDENCE = 'service/checks/evidence.test.ts';

/**
 * One folder of AC-100. `annotated` says whether its evidence file carries
 * the annotation in this measurement.
 */
export function ac100Folder(description: string, annotated: boolean): HoverWorkspace {
  return serviceFolder({ description, checks: { 'evidence.test.ts': annotated } });
}

// ---------------------------------------------------------------------------
// AC-103, superseded build
// ---------------------------------------------------------------------------

const OTHER: SpecFixture = {
  id: 'other',
  tier: 2,
  status: 'approved',
  constraints: [{ id: 'C-01', description: 'MUST hold for other' }],
  criteria: [{ id: 'AC-01', description: 'Other criterion', references: ['C-01'] }],
};

/**
 * The older measurement: two specs, and old.test.ts is the peer of
 * a.test.ts. new.test.ts is on disk with no annotation.
 */
export const SUPERSEDED_OLDER: HoverWorkspace = {
  specs: { 'specs/other.spec.yaml': OTHER, [PAYMENTS_FILE]: payments(['AC-01']) },
  files: {
    'specter.yaml': MANIFEST_TEXT,
    'a.test.ts': source('// @spec payments', '// @ac AC-01'),
    'old.test.ts': source('// @spec payments', '// @ac AC-01'),
    'new.test.ts': source(),
  },
  report: [
    { specId: 'other', tier: 2, covered: [], uncovered: ['AC-01'], specFile: 'specs/other.spec.yaml', testFiles: [] },
    {
      specId: 'payments',
      tier: 2,
      covered: ['AC-01'],
      uncovered: [],
      specFile: PAYMENTS_FILE,
      testFiles: ['a.test.ts', 'old.test.ts'],
    },
  ],
};

/**
 * The newer measurement: the other spec file is gone, the annotation has
 * moved from old.test.ts to new.test.ts.
 */
export const SUPERSEDED_NEWER: HoverWorkspace = {
  specs: { [PAYMENTS_FILE]: payments(['AC-01']) },
  files: {
    'specter.yaml': MANIFEST_TEXT,
    'a.test.ts': source('// @spec payments', '// @ac AC-01'),
    'old.test.ts': source(),
    'new.test.ts': source('// @spec payments', '// @ac AC-01'),
  },
  report: [
    {
      specId: 'payments',
      tier: 2,
      covered: ['AC-01'],
      uncovered: [],
      specFile: PAYMENTS_FILE,
      testFiles: ['a.test.ts', 'new.test.ts'],
    },
  ],
};

// ---------------------------------------------------------------------------
// AC-103, a criterion that turns covered while the refresh is unpublished
// ---------------------------------------------------------------------------

/** Spec `payments` at tier 1: C-01, referenced by AC-01. */
const PAYMENTS_TIER_1: SpecFixture = { ...payments(['AC-01']), tier: 1 };

/** The file the CLI reads recorded test results from, in its own directory. */
export const RESULTS_FILE = '.specter-results.json';

/** A results file with one recorded result, for payments AC-01. */
function recordedResult(status: 'failed' | 'passed'): string {
  return JSON.stringify({ results: [{ spec_id: 'payments', ac_id: 'AC-01', status }] }) + '\n';
}

/**
 * Tier 1, and the recorded result of AC-01 is failing. Both test files
 * annotate payments AC-01, so the CLI lists both, and it reports the
 * criterion uncovered. No criterion is without a test.
 */
export const RESULT_FAILING: HoverWorkspace = {
  specs: { [PAYMENTS_FILE]: PAYMENTS_TIER_1 },
  files: {
    'specter.yaml': MANIFEST_TEXT,
    'a.test.ts': source('// @spec payments', '// @ac AC-01'),
    'b.test.ts': source('// @spec payments', '// @ac AC-01'),
    [RESULTS_FILE]: recordedResult('failed'),
  },
  report: [
    {
      specId: 'payments',
      tier: 1,
      covered: [],
      uncovered: ['AC-01'],
      noTest: [],
      specFile: PAYMENTS_FILE,
      testFiles: ['a.test.ts', 'b.test.ts'],
    },
  ],
};

/** The same files after the recorded result of AC-01 turns passing. */
export const RESULT_PASSING: HoverWorkspace = {
  specs: RESULT_FAILING.specs,
  files: { ...RESULT_FAILING.files, [RESULTS_FILE]: recordedResult('passed') },
  report: [
    {
      specId: 'payments',
      tier: 1,
      covered: ['AC-01'],
      uncovered: [],
      specFile: PAYMENTS_FILE,
      testFiles: ['a.test.ts', 'b.test.ts'],
    },
  ],
};

// ---------------------------------------------------------------------------
// AC-103, superseded by an empty measurement
// ---------------------------------------------------------------------------

/**
 * The one-folder manifest after `specs_dir` is pointed at a directory that
 * holds no spec file. The spec file under specs/ and the test files stay
 * where they are, so a `parse` of the spec file still succeeds.
 */
export const NO_SPECS_MANIFEST_TEXT = 'schema_version: 1\nsystem:\n  name: fixture\nsettings:\n  specs_dir: moved\n';

/**
 * The completed report the real CLI writes when it finds no spec file: no
 * stop_reason, and `entries` is null, not an empty list.
 */
export function emptyMeasurementDocument(): Record<string, unknown> {
  return {
    entries: null,
    summary: {
      total_specs: 0,
      fully_covered: 0,
      partially_covered: 0,
      uncovered: 0,
      passing: 0,
      failing: 0,
    },
    spec_candidates_count: 0,
  };
}
