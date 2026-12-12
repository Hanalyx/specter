// @spec spec-vscode
//
// Workspaces and coverage reports for the test save contract tests
// (spec-vscode C-39, AC-104 to AC-111). Everything here is pure data: paths
// relative to the directory the CLI runs in, file text, and report entries.
// testSaveCoverageContract.test.ts writes them to the in-memory disk.
// TEST-SAVE-INTERFACE.md, beside this file, lists the same content in prose.
//
// Each constant is one state of a folder: the files on disk and the report
// the CLI gives for those files. A save in a test moves a folder from one
// state to the next. The test writes the changed file, scripts the next
// state's report and calls the save handlers.
//
// The same bytes were written to a real directory and measured once with the
// real CLI. TEST-SAVE-INTERFACE.md records what it returned for each.

import { MANIFEST_TEXT } from './specIndexHarness';
import type { EntryFixture, SpecFixture } from './specIndexHarness';
import { payments, source } from './hoverFixtures';
import type { HoverWorkspace } from './hoverFixtures';

export const PAYMENTS_FILE = 'specs/payments.spec.yaml';
export const AUTH_FILE = 'specs/auth.spec.yaml';
export const NOTES_FILE = 'specs/notes.spec.yaml';

/** Spec `payments`, tier 2: C-01, referenced by AC-01 and AC-02. */
export const PAYMENTS: SpecFixture = payments(['AC-01', 'AC-02']);

/** Spec `auth`, tier 1: C-01, referenced by AC-01. */
export const AUTH: SpecFixture = {
  id: 'auth',
  tier: 1,
  status: 'approved',
  constraints: [{ id: 'C-01', description: 'MUST authenticate the caller' }],
  criteria: [{ id: 'AC-01', description: 'Login succeeds', references: ['C-01'] }],
};

/** Spec `notes`, tier 3: C-01, referenced by AC-01. */
export const NOTES: SpecFixture = {
  id: 'notes',
  tier: 3,
  status: 'approved',
  constraints: [{ id: 'C-01', description: 'MUST keep the note' }],
  criteria: [{ id: 'AC-01', description: 'Note is stored', references: ['C-01'] }],
};

// ---------------------------------------------------------------------------
// File text
// ---------------------------------------------------------------------------

/** The line an unrelated edit adds. It is a comment and no annotation. */
const EDIT = '// an unrelated edit';

/** A test file with no annotation. */
export const PLAIN = source();
/** The same file after an unrelated edit. */
export const PLAIN_EDITED = source(EDIT);
/** `// @spec payments`, `// @ac AC-01` and `// @ac AC-02`. */
export const PAYMENTS_BOTH = source('// @spec payments', '// @ac AC-01', '// @ac AC-02');
/** The same three lines and an unrelated edit. */
export const PAYMENTS_BOTH_EDITED = source('// @spec payments', '// @ac AC-01', '// @ac AC-02', EDIT);
/** `// @spec payments` and `// @ac AC-01`. */
export const PAYMENTS_FIRST = source('// @spec payments', '// @ac AC-01');
/** The same two lines and an unrelated edit. */
export const PAYMENTS_FIRST_EDITED = source('// @spec payments', '// @ac AC-01', EDIT);
/** `// @spec payments` and `// @ac AC-02`. */
export const PAYMENTS_SECOND = source('// @spec payments', '// @ac AC-02');
/** `// @spec payments` and no `@ac` line. */
export const PAYMENTS_SPEC_ONLY = source('// @spec payments');
/** `// @spec auth` and `// @ac AC-01`. */
export const AUTH_FIRST = source('// @spec auth', '// @ac AC-01');
/** `// @spec notes` and `// @ac AC-01`. */
export const NOTES_FIRST = source('// @spec notes', '// @ac AC-01');

/** A source file that is not a test file and holds no annotation. */
export const HELPER_PLAIN = 'export const helper = 1;\n';
/** The same file with `// @spec payments` and `// @ac AC-02` as comment lines. */
export const HELPER_ANNOTATED = '// @spec payments\n// @ac AC-02\nexport const helper = 1;\n';
/**
 * AC-106 case_b. The text `// @spec payments` is here twice: in a one-line
 * string, and at the start of a line inside a template literal. No line of
 * the file is a comment line.
 */
export const HELPER_STRINGS = [
  "export const one = '// @spec payments';",
  'export const many = `',
  '// @spec payments',
  '`;',
  '',
].join('\n');

/** A Python check file with no annotation. */
export const PY_PLAIN = 'def test_fixture():\n    pass\n';
/** The same file with `# @spec payments`, `# @ac AC-01` and `# @ac AC-02`. */
export const PY_ANNOTATED = '# @spec payments\n# @ac AC-01\n# @ac AC-02\ndef test_fixture():\n    pass\n';

/** AC-105 case_b: default specs directory, tests found by a configured glob. */
export const GLOB_MANIFEST_TEXT = [
  'schema_version: 1',
  'system:',
  '  name: fixture',
  'settings:',
  '  specs_dir: specs',
  '  tests_glob: "checks/**/*.py"',
  '',
].join('\n');

/** AC-106 case_d: the manifest with an annotation in a comment at its top. */
export const COMMENTED_MANIFEST_TEXT = '# @spec payments\n' + MANIFEST_TEXT;

/** AC-108 case_b: a manifest the CLI refuses. */
export const INVALID_MANIFEST_TEXT = MANIFEST_TEXT + '  bogus_key: 1\n';

/**
 * The report the CLI writes for INVALID_MANIFEST_TEXT at this path: a
 * refusal, with `stop_reason` and an empty entries list.
 */
export function manifestRefusal(manifestPath: string): Record<string, unknown> {
  return {
    entries: [],
    summary: {
      total_specs: 0,
      fully_covered: 0,
      partially_covered: 0,
      uncovered: 0,
      passing: 0,
      failing: 0,
    },
    stop_reason: {
      kind: 'manifest_error',
      message:
        `invalid ${manifestPath}: unknown settings key "settings.bogus_key" ` +
        '(valid keys: annotation, coverage, exclude, specs_dir, strict, strictness, ' +
        'tests_glob, tier_overrides, warn_on_draft)',
    },
    spec_candidates_count: 0,
  };
}

/** A file that is no test and holds no annotation, before and after a save. */
export const NOTES_MD_START = '# Notes\n';
export const NOTES_MD = '# Notes\n\nNothing here is a test.\n';

// ---------------------------------------------------------------------------
// Report entries
// ---------------------------------------------------------------------------

/** The `payments` entry with these criteria covered by these test files. */
export function paymentsEntry(covered: string[], testFiles: string[]): EntryFixture {
  return {
    specId: 'payments',
    tier: 2,
    covered,
    uncovered: ['AC-01', 'AC-02'].filter(ac => !covered.includes(ac)),
    specFile: PAYMENTS_FILE,
    testFiles,
  };
}

function oneCriterionEntry(specId: string, tier: number, specFile: string, testFile: string | null): EntryFixture {
  return {
    specId,
    tier,
    covered: testFile === null ? [] : ['AC-01'],
    uncovered: testFile === null ? ['AC-01'] : [],
    specFile,
    testFiles: testFile === null ? [] : [testFile],
  };
}

/** The `auth` entry: covered by auth.test.ts, or uncovered with no test file. */
export const authEntry = (covered: boolean): EntryFixture =>
  oneCriterionEntry('auth', 1, AUTH_FILE, covered ? 'auth.test.ts' : null);

/** The `notes` entry: covered by notes.test.ts, or uncovered with no test file. */
export const notesEntry = (covered: boolean): EntryFixture =>
  oneCriterionEntry('notes', 3, NOTES_FILE, covered ? 'notes.test.ts' : null);

// ---------------------------------------------------------------------------
// AC-104, and the start of AC-106, AC-108 and AC-111
// ---------------------------------------------------------------------------

function paymentsFolder(files: Record<string, string>, report: EntryFixture[]): HoverWorkspace {
  return {
    specs: { [PAYMENTS_FILE]: PAYMENTS },
    files: { 'specter.yaml': MANIFEST_TEXT, ...files },
    report,
  };
}

/** a.test.ts annotates both criteria. `payments` is at 100 percent and passes. */
export const ANNOTATED: HoverWorkspace = paymentsFolder(
  { 'a.test.ts': PAYMENTS_BOTH },
  [{
    ...paymentsEntry(['AC-01', 'AC-02'], ['a.test.ts']),
    criteria: ['AC-01', 'AC-02'].map(ac_id => ({
      ac_id, status: 'covered', result_status: null, files: ['a.test.ts'],
    })),
  }],
);

/** a.test.ts holds no annotation. `payments` is at 0 percent with no test file. */
export const UNANNOTATED: HoverWorkspace = paymentsFolder(
  { 'a.test.ts': PLAIN },
  [{
    ...paymentsEntry([], []),
    criteria: ['AC-01', 'AC-02'].map(ac_id => ({
      ac_id, status: 'no_test', result_status: null, files: [],
    })),
  }],
);

// ---------------------------------------------------------------------------
// AC-105
// ---------------------------------------------------------------------------

/** Start of case_a, case_c and case_d: a.test.ts covers AC-01, the rest is plain. */
export const HALF: HoverWorkspace = paymentsFolder(
  { 'a.test.ts': PAYMENTS_FIRST, 'b.test.ts': PLAIN, 'helper.ts': HELPER_PLAIN },
  [paymentsEntry(['AC-01'], ['a.test.ts'])],
);

/** case_a after the save: b.test.ts covers AC-02. */
export const HALF_THEN_B_COVERS: HoverWorkspace = paymentsFolder(
  { 'a.test.ts': PAYMENTS_FIRST, 'b.test.ts': PAYMENTS_SECOND, 'helper.ts': HELPER_PLAIN },
  [paymentsEntry(['AC-01', 'AC-02'], ['a.test.ts', 'b.test.ts'])],
);

/** case_c after the save: b.test.ts selects the spec and annotates no criterion. */
export const HALF_THEN_B_SELECTS: HoverWorkspace = paymentsFolder(
  { 'a.test.ts': PAYMENTS_FIRST, 'b.test.ts': PAYMENTS_SPEC_ONLY, 'helper.ts': HELPER_PLAIN },
  [paymentsEntry(['AC-01'], ['a.test.ts', 'b.test.ts'])],
);

/** case_d after the save: helper.ts is annotated and the CLI does not read it. */
export const HALF_THEN_HELPER_ANNOTATED: HoverWorkspace = paymentsFolder(
  { 'a.test.ts': PAYMENTS_FIRST, 'b.test.ts': PLAIN, 'helper.ts': HELPER_ANNOTATED },
  [paymentsEntry(['AC-01'], ['a.test.ts'])],
);

/** Start of case_b: tests are found by the glob, and the one check file is plain. */
export const GLOB_START: HoverWorkspace = {
  specs: { [PAYMENTS_FILE]: PAYMENTS },
  files: { 'specter.yaml': GLOB_MANIFEST_TEXT, 'checks/pay_check.py': PY_PLAIN },
  report: [paymentsEntry([], [])],
};

/** case_b after the save: the check file covers both criteria. */
export const GLOB_COVERED: HoverWorkspace = {
  specs: { [PAYMENTS_FILE]: PAYMENTS },
  files: { 'specter.yaml': GLOB_MANIFEST_TEXT, 'checks/pay_check.py': PY_ANNOTATED },
  report: [paymentsEntry(['AC-01', 'AC-02'], ['checks/pay_check.py'])],
};

// ---------------------------------------------------------------------------
// AC-106
// ---------------------------------------------------------------------------

/**
 * The activated folder of AC-106 after its three saves: notes.md, the
 * helper.ts of case_b and the commented manifest of case_d are on disk. The
 * report is the one of ANNOTATED, because none of them changes a measurement.
 */
export const ANNOTATED_WITH_BYSTANDERS: HoverWorkspace = {
  specs: { [PAYMENTS_FILE]: PAYMENTS },
  files: {
    'specter.yaml': COMMENTED_MANIFEST_TEXT,
    'a.test.ts': PAYMENTS_BOTH,
    'notes.md': NOTES_MD,
    'helper.ts': HELPER_STRINGS,
  },
  report: ANNOTATED.report,
};

// ---------------------------------------------------------------------------
// AC-107
// ---------------------------------------------------------------------------

/** Folder A: a.test.ts annotates both criteria, b.test.ts is plain. */
export const FOLDER_A: HoverWorkspace = paymentsFolder(
  { 'a.test.ts': PAYMENTS_BOTH, 'b.test.ts': PLAIN },
  [paymentsEntry(['AC-01', 'AC-02'], ['a.test.ts'])],
);

/** Folder A after save_2: neither test file holds an annotation. */
export const FOLDER_A_UNANNOTATED: HoverWorkspace = paymentsFolder(
  { 'a.test.ts': PLAIN, 'b.test.ts': PLAIN_EDITED },
  [paymentsEntry([], [])],
);

/** Folder B: a.test.ts and b.test.ts both annotate both criteria. */
export const FOLDER_B: HoverWorkspace = paymentsFolder(
  { 'a.test.ts': PAYMENTS_BOTH, 'b.test.ts': PAYMENTS_BOTH },
  [paymentsEntry(['AC-01', 'AC-02'], ['a.test.ts', 'b.test.ts'])],
);

// ---------------------------------------------------------------------------
// AC-109
// ---------------------------------------------------------------------------

function tieredFolder(auth: boolean, notes: boolean): HoverWorkspace {
  return {
    specs: { [AUTH_FILE]: AUTH, [NOTES_FILE]: NOTES },
    files: {
      'specter.yaml': MANIFEST_TEXT,
      'auth.test.ts': auth ? AUTH_FIRST : PLAIN,
      'notes.test.ts': notes ? NOTES_FIRST : PLAIN,
    },
    report: [authEntry(auth), notesEntry(notes)],
  };
}

/** Both test files annotated: `auth` and `notes` at 100 percent. */
export const TIERS_BOTH = tieredFolder(true, true);
/** auth.test.ts plain: `auth` at 0 percent, below its threshold of 100. */
export const TIERS_AUTH_DROPPED = tieredFolder(false, true);
/** Both plain: `notes` at 0 percent as well, below its threshold of 50. */
export const TIERS_BOTH_DROPPED = tieredFolder(false, false);

// ---------------------------------------------------------------------------
// AC-110
// ---------------------------------------------------------------------------

function twoSpecFolder(a: string, payments: EntryFixture, auth: boolean): HoverWorkspace {
  return {
    specs: { [AUTH_FILE]: AUTH, [PAYMENTS_FILE]: PAYMENTS },
    files: {
      'specter.yaml': MANIFEST_TEXT,
      'a.test.ts': a,
      'auth.test.ts': auth ? AUTH_FIRST : PLAIN,
    },
    report: [authEntry(auth), payments],
  };
}

/** Start: both specs pass, each with its own test file. */
export const TWO_PASSING = twoSpecFolder(PAYMENTS_BOTH, paymentsEntry(['AC-01', 'AC-02'], ['a.test.ts']), true);
/** After save_1: `payments` at 0 percent, `auth` unchanged. */
export const TWO_PAYMENTS_DROPPED = twoSpecFolder(PLAIN, paymentsEntry([], []), true);
/** After save_2: `payments` at 50 percent, still below, `auth` unchanged. */
export const TWO_PAYMENTS_HALF = twoSpecFolder(PAYMENTS_FIRST, paymentsEntry(['AC-01'], ['a.test.ts']), true);
/** After save_3: an unrelated edit, and the report of save_2. */
export const TWO_PAYMENTS_HALF_EDITED = twoSpecFolder(
  PAYMENTS_FIRST_EDITED,
  paymentsEntry(['AC-01'], ['a.test.ts']),
  true,
);
/** After the outside change and save_4: `auth` at 0 percent with no test file. */
export const TWO_AUTH_DROPPED = twoSpecFolder(PAYMENTS_FIRST, paymentsEntry(['AC-01'], ['a.test.ts']), false);

// ---------------------------------------------------------------------------
// A drop that only the later entry ties to the saved file
// ---------------------------------------------------------------------------

function threeFileFolder(b: string, c: string, report: EntryFixture[]): HoverWorkspace {
  return paymentsFolder({ 'a.test.ts': PAYMENTS_FIRST, 'b.test.ts': b, 'c.test.ts': c }, report);
}

/** a.test.ts covers AC-01, b.test.ts covers AC-02 and c.test.ts is plain. */
export const LATER_ONLY_START: HoverWorkspace = threeFileFolder(PAYMENTS_SECOND, PLAIN, [
  paymentsEntry(['AC-01', 'AC-02'], ['a.test.ts', 'b.test.ts']),
]);

/**
 * b.test.ts lost its annotations and c.test.ts selects the spec with no
 * `@ac` line. `payments` is at 50 percent and its entry lists c.test.ts.
 */
export const LATER_ONLY_SAVED: HoverWorkspace = threeFileFolder(PLAIN, PAYMENTS_SPEC_ONLY, [
  paymentsEntry(['AC-01'], ['a.test.ts', 'c.test.ts']),
]);

// ---------------------------------------------------------------------------
// Two saves that one later run may answer
// ---------------------------------------------------------------------------

/**
 * The folder of TWO_PASSING after a.test.ts and auth.test.ts have both lost
 * their annotations: `payments` and `auth` are at 0 percent with no test file.
 */
export const TWO_BOTH_DROPPED = twoSpecFolder(PLAIN, paymentsEntry([], []), false);

// ---------------------------------------------------------------------------
// A save that waits behind an index build
// ---------------------------------------------------------------------------

function fourFileFolder(a: string, b: string, c: string, helper: string, report: EntryFixture[]): HoverWorkspace {
  return paymentsFolder({ 'a.test.ts': a, 'b.test.ts': b, 'c.test.ts': c, 'helper.ts': helper }, report);
}

/**
 * a.test.ts covers AC-01 and b.test.ts covers AC-02. c.test.ts is plain and
 * helper.ts, which the CLI does not read, holds no annotation.
 */
export const BEHIND_BUILD_START: HoverWorkspace = fourFileFolder(PAYMENTS_FIRST, PAYMENTS_SECOND, PLAIN, HELPER_PLAIN, [
  paymentsEntry(['AC-01', 'AC-02'], ['a.test.ts', 'b.test.ts']),
]);

/** a.test.ts after an unrelated edit. The report is the one of the start. */
export const BEHIND_BUILD_TRIGGERED: HoverWorkspace = fourFileFolder(
  PAYMENTS_FIRST_EDITED,
  PAYMENTS_SECOND,
  PLAIN,
  HELPER_PLAIN,
  BEHIND_BUILD_START.report,
);

/**
 * What the later runs measure. helper.ts holds `@spec payments` and
 * `@ac AC-02`, and the CLI still does not read it. b.test.ts lost its
 * annotations and c.test.ts selects the spec with no `@ac` line. `payments`
 * is at 50 percent. Its entry lists c.test.ts and does not list helper.ts.
 */
export const BEHIND_BUILD_LATER: HoverWorkspace = fourFileFolder(
  PAYMENTS_FIRST_EDITED,
  PLAIN,
  PAYMENTS_SPEC_ONLY,
  HELPER_ANNOTATED,
  [paymentsEntry(['AC-01'], ['a.test.ts', 'c.test.ts'])],
);
