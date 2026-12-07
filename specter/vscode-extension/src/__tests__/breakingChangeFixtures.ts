// @spec spec-vscode
//
// Fixtures for the breaking-change contract tests (spec-vscode C-40, AC-112
// to AC-115). Nothing here holds state between tests.
//
//   Spec texts     The committed text of spec `payments` and the texts the
//                  criteria save over it.
//   Real workspace A temporary directory with two real Git repositories, a
//                  folder that is in no repository, and a wrapper around the
//                  real CLI that logs every call.
//   Terminal       Runs what a recorded terminal was given, the way the
//                  terminal would.
//
// BREAKING-CHANGE-INTERFACE.md, beside this file, lists the same content in
// prose.

import * as fs from 'fs';
import * as os from 'os';
import * as path from 'path';
import { coverageDocument, MANIFEST_TEXT, specYaml } from './specIndexHarness';
import type { EntryFixture, SpecFixture } from './specIndexHarness';
import { DESCRIPTIONS, payments, source } from './hoverFixtures';

/** The real `child_process` module. A test file that mocks it passes the actual one. */
export type ChildProcess = typeof import('child_process');

// ---------------------------------------------------------------------------
// Spec texts
// ---------------------------------------------------------------------------

export const SPEC_REL = 'specs/payments.spec.yaml';
export const FRESH_REL = 'specs/fresh.spec.yaml';
export const TEST_REL = 'tests/payments.test.ts';
export const FRESH_TEST_REL = 'tests/fresh.test.ts';

/** Spec payments, tier 2: C-01, referenced by AC-01 and AC-02. */
export const PAYMENTS_COMMITTED: SpecFixture = payments(['AC-01', 'AC-02']);
/** save_a and save_b of AC-112: AC-02 is removed. */
export const PAYMENTS_AC02_REMOVED: SpecFixture = payments(['AC-01']);
/** save_c of AC-112: the description of AC-02 is reworded. */
export const PAYMENTS_AC02_REWORDED: SpecFixture = {
  ...PAYMENTS_COMMITTED,
  criteria: PAYMENTS_COMMITTED.criteria.map(ac =>
    ac.id === 'AC-02' ? { ...ac, description: `${DESCRIPTIONS['AC-02']} with a reason` } : ac,
  ),
};
/** save_d of AC-112: AC-03, which references C-01, is added. */
export const PAYMENTS_AC03_ADDED: SpecFixture = payments(['AC-01', 'AC-02', 'AC-03']);
/** case_a of AC-113: a valid spec with no version at HEAD. */
export const FRESH: SpecFixture = { ...PAYMENTS_COMMITTED, id: 'fresh' };

/** case_c of AC-113: text that is not valid YAML. */
export const INVALID_YAML = 'spec:\n  id: payments\n   bad: [unclosed\n';

/**
 * The test files. They annotate every criterion a fixture text can hold, so
 * each spec passes its threshold in every state and no save shows the
 * threshold message of AC-18. The real CLI ignores an annotation for a
 * criterion or a spec that does not exist yet.
 */
export const PAYMENTS_TEST_TEXT = source('// @spec payments', '// @ac AC-01', '// @ac AC-02', '// @ac AC-03');
export const FRESH_TEST_TEXT = source('// @spec fresh', '// @ac AC-01', '// @ac AC-02');

/** Every file of the project directory at the one commit, by relative path. */
export const PROJECT_FILES: Record<string, string> = {
  'specter.yaml': MANIFEST_TEXT,
  [SPEC_REL]: specYaml(PAYMENTS_COMMITTED),
  [TEST_REL]: PAYMENTS_TEST_TEXT,
  [FRESH_TEST_REL]: FRESH_TEST_TEXT,
};

/** The entry of the coverage report the real CLI writes for a text of `payments`. */
export function paymentsEntry(spec: SpecFixture): EntryFixture {
  return {
    specId: spec.id,
    tier: spec.tier,
    covered: spec.criteria.map(ac => ac.id),
    uncovered: [],
    specFile: SPEC_REL,
    testFiles: [TEST_REL],
  };
}

/**
 * The report the real CLI writes for the project with this text of
 * `payments`. Each entry carries one criterion row per criterion: the files
 * that annotate it, and no recorded result, since the project has none.
 */
export function projectReport(spec: SpecFixture): Record<string, unknown> {
  const doc = coverageDocument([paymentsEntry(spec)]);
  const entries = (doc.entries as Record<string, unknown>[]).map(entry => ({
    ...entry,
    criteria: spec.criteria.map(ac => ({
      ac_id: ac.id,
      files: [TEST_REL],
      result_status: null,
      status: 'covered',
    })),
  }));
  return { ...doc, entries };
}

/**
 * The document `parse --json <file>` writes for INVALID_YAML, read off the
 * real CLI. It exits 1.
 */
export function invalidYamlParseDocument(file: string): { ok: boolean } & Record<string, unknown> {
  return {
    errors: [
      {
        path: '',
        type: 'yaml_syntax',
        message: 'yaml: line 3: mapping values are not allowed in this context',
        line: 3,
      },
    ],
    file,
    ok: false,
    value: null,
  };
}

/**
 * The report the real CLI writes for the project when the `payments` file
 * holds INVALID_YAML, read off the real CLI. It exits 1.
 */
export function invalidYamlReport(): Record<string, unknown> {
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
    parse_errors: [
      {
        file: SPEC_REL,
        type: 'yaml_syntax',
        message: 'yaml: line 3: mapping values are not allowed in this context',
        line: 3,
      },
    ],
    spec_candidates_count: 1,
    parse_error_patterns: [{ type: 'yaml_syntax', count: 1, example_file: SPEC_REL, files: [SPEC_REL] }],
  };
}

// ---------------------------------------------------------------------------
// Real workspace
// ---------------------------------------------------------------------------

/** One call the CLI wrapper logged. */
export interface CliCall {
  /** The arguments the CLI received, in order. */
  args: string[];
  /** The directory the CLI ran in, with symbolic links resolved. */
  cwd: string;
  /** The exit code of the real CLI. Undefined when the call did not finish. */
  exitCode: number | undefined;
  /**
   * The exit code the wrapper ended with. It is the real one, except for a
   * comparison while reportComparisonExitAs() is in force.
   */
  reported: number | undefined;
  /** What the real CLI wrote to stdout. Undefined when the call did not finish. */
  stdout: string | undefined;
}

export interface RealWorkspace {
  /** The temporary directory that holds everything below. */
  root: string;
  /** The Git repository `my repo`, with one commit. */
  repo: string;
  /** The project directory `my repo/app one`. It holds the manifest. */
  project: string;
  /** `my repo/app one/specs/payments.spec.yaml`. */
  specFile: string;
  /** `my repo/app one/specs/fresh.spec.yaml`. It does not exist at the start. */
  freshFile: string;
  /** A second Git repository beside the first, with one commit and no spec. */
  otherRepo: string;
  /** A project directory that is in no Git repository. */
  plain: string;
  /** `specs/payments.spec.yaml` of the folder that is in no repository. */
  plainSpecFile: string;
  /** The CLI the extension is given: a wrapper that logs and runs the real one. */
  cli: string;
  /** Every call the wrapper logged so far, in the order they started. */
  calls(): CliCall[];
  /**
   * From now on the wrapper ends every `diff --exit-code` call with this
   * code, whatever the real CLI exited with. It still runs the real CLI and
   * logs its real exit code. Undefined restores the real code.
   *
   * Control saves use it for a comparison that really exits 1: a second
   * non-zero code shows which number on a line is the exit code, and code 0
   * gives a matched save that writes only what the rest of the save writes.
   * With code 0 the stderr of the real CLI is not passed on.
   */
  reportComparisonExitAs(code: number | undefined): void;
  /**
   * Calls that ran in one directory at the same time, which C-04 forbids. A
   * call that never finished counts as running until the log ends.
   */
  overlaps(): string[];
  /** Run Git in a directory. Returns the exit status. */
  git(cwd: string, ...args: string[]): number;
  /** Delete the temporary directory. */
  dispose(): void;
}

const SEPARATOR = '\x1f';

// The wrapper logs one `start` line when it is called and one `exit` line when
// the real CLI has ended. It keeps the real CLI's stdout in a file and then
// writes it to its own stdout, so the caller sees the same bytes and the same
// exit code. While the override file exists, a call with `--exit-code` ends
// with the code that file holds. For code 0 the wrapper also keeps the real
// CLI's stderr to itself, because a comparison that exits 0 writes none.
function wrapperScript(realCli: string, log: string, captures: string, override: string): string {
  const quote = (s: string): string => `'${s.replace(/'/g, `'\\''`)}'`;
  return [
    '#!/bin/sh',
    `REAL=${quote(realCli)}`,
    `LOG=${quote(log)}`,
    `CAPTURES=${quote(captures)}`,
    `OVERRIDE=${quote(override)}`,
    'id="$$"',
    'record=$(printf \'start\\037%s\\037%s\' "$id" "$(pwd -P)")',
    'for a in "$@"; do record=$(printf \'%s\\037%s\' "$record" "$a"); done',
    'printf \'%s\\n\' "$record" >> "$LOG"',
    'out=$(mktemp "$CAPTURES/out.XXXXXX")',
    '"$REAL" "$@" > "$out" 2> "$out.err"',
    'rc=$?',
    'reported=$rc',
    'if [ -f "$OVERRIDE" ]; then',
    '  for a in "$@"; do',
    '    if [ "$a" = "--exit-code" ]; then reported=$(cat "$OVERRIDE"); fi',
    '  done',
    'fi',
    'printf \'exit\\037%s\\037%s\\037%s\\037%s\\n\' "$id" "$rc" "$out" "$reported" >> "$LOG"',
    'if [ "$reported" != 0 ] || [ "$rc" = 0 ]; then cat "$out.err" >&2; fi',
    'cat "$out"',
    'exit $reported',
    '',
  ].join('\n');
}

function readCalls(log: string): CliCall[] {
  if (!fs.existsSync(log)) return [];
  const calls: CliCall[] = [];
  const open = new Map<string, CliCall>();
  for (const line of fs.readFileSync(log, 'utf8').split('\n')) {
    if (line === '') continue;
    const [kind, id, ...rest] = line.split(SEPARATOR);
    if (kind === 'start') {
      const call: CliCall = {
        cwd: rest[0],
        args: rest.slice(1),
        exitCode: undefined,
        reported: undefined,
        stdout: undefined,
      };
      calls.push(call);
      open.set(id, call);
    } else if (kind === 'exit') {
      const call = open.get(id);
      if (!call) continue;
      open.delete(id);
      call.exitCode = Number(rest[0]);
      call.stdout = fs.readFileSync(rest[1], 'utf8');
      call.reported = Number(rest[2]);
    }
  }
  return calls;
}

function writeFiles(dir: string, files: Record<string, string>): void {
  for (const [rel, text] of Object.entries(files)) {
    const file = path.join(dir, rel);
    fs.mkdirSync(path.dirname(file), { recursive: true });
    fs.writeFileSync(file, text);
  }
}

/**
 * Build the workspace of AC-112 in a new temporary directory:
 *
 *   my repo/                a Git repository with one commit
 *     app one/              the project: specter.yaml, specs/, tests/
 *   other repo/             a second Git repository, with no copy of the spec
 *   plain/                  the same project files, in no repository
 *   cli/specter             the wrapper around the real CLI
 *
 * The commits name their author on the command line, so no Git identity of
 * the machine is used or needed.
 */
export function buildRealWorkspace(cp: ChildProcess, realCli: string): RealWorkspace {
  const root = fs.realpathSync(fs.mkdtempSync(path.join(os.tmpdir(), 'specter-breaking-')));

  const repo = path.join(root, 'my repo');
  const project = path.join(repo, 'app one');
  const otherRepo = path.join(root, 'other repo');
  const plain = path.join(root, 'plain');
  const cliDir = path.join(root, 'cli');
  const log = path.join(cliDir, 'calls.log');
  const captures = path.join(cliDir, 'captures');
  const override = path.join(cliDir, 'report-exit-code-as');
  const cli = path.join(cliDir, 'specter');

  const git = (cwd: string, ...args: string[]): number =>
    cp.spawnSync(
      'git',
      [
        '-c', 'user.name=Specter Test',
        '-c', 'user.email=test@example.invalid',
        '-c', 'commit.gpgsign=false',
        '-c', 'init.defaultBranch=main',
        ...args,
      ],
      { cwd, encoding: 'utf8' },
    ).status ?? -1;
  const mustGit = (cwd: string, ...args: string[]): void => {
    const status = git(cwd, ...args);
    if (status !== 0) throw new Error(`real workspace: git ${args.join(' ')} exited ${status} in ${cwd}`);
  };

  writeFiles(project, PROJECT_FILES);
  mustGit(repo, 'init', '--quiet');
  mustGit(repo, 'add', '--all');
  mustGit(repo, 'commit', '--quiet', '--message', 'one commit');

  writeFiles(otherRepo, { 'README.md': 'A second repository. It holds no copy of the spec.\n' });
  mustGit(otherRepo, 'init', '--quiet');
  mustGit(otherRepo, 'add', '--all');
  mustGit(otherRepo, 'commit', '--quiet', '--message', 'one commit');

  writeFiles(plain, PROJECT_FILES);

  fs.mkdirSync(captures, { recursive: true });
  fs.writeFileSync(cli, wrapperScript(realCli, log, captures, override), { mode: 0o755 });

  return {
    root,
    repo,
    project,
    specFile: path.join(project, SPEC_REL),
    freshFile: path.join(project, FRESH_REL),
    otherRepo,
    plain,
    plainSpecFile: path.join(plain, SPEC_REL),
    cli,
    calls: () => readCalls(log),
    reportComparisonExitAs: code => {
      if (code === undefined) fs.rmSync(override, { force: true });
      else fs.writeFileSync(override, `${code}\n`);
    },
    overlaps: () => overlappingCalls(log),
    git,
    dispose: () => fs.rmSync(root, { recursive: true, force: true }),
  };
}

/** The calls that are the comparison of C-40: `diff` with `--exit-code`. */
export function comparisonCalls(calls: CliCall[]): CliCall[] {
  return calls.filter(c => c.args[0] === 'diff' && c.args.includes('--exit-code'));
}

/** The arguments of a call that are not flags, after the command name. */
export function operands(call: { args: string[] }): string[] {
  return call.args.slice(1).filter(a => !a.startsWith('--'));
}

function overlappingCalls(log: string): string[] {
  if (!fs.existsSync(log)) return [];
  const found: string[] = [];
  const live = new Map<string, { cwd: string; text: string }>();
  for (const line of fs.readFileSync(log, 'utf8').split('\n')) {
    if (line === '') continue;
    const [kind, id, ...rest] = line.split(SEPARATOR);
    if (kind === 'start') {
      const text = rest.slice(1).join(' ');
      for (const other of live.values()) {
        if (other.cwd === rest[0]) found.push(`${text} started while ${other.text} was still running in ${rest[0]}`);
      }
      live.set(id, { cwd: rest[0], text });
    } else if (kind === 'exit') {
      live.delete(id);
    }
  }
  return found;
}

// ---------------------------------------------------------------------------
// Terminal
// ---------------------------------------------------------------------------

/** What the host stand-in recorded for one createTerminal call. */
export interface TerminalRecord {
  /** The arguments of the createTerminal call, as given. */
  createdWith: unknown[];
  /** Every sendText call on the terminal, in order. */
  sent: Array<{ text: string; addNewLine: boolean | undefined }>;
  /** How many times show() was called. */
  shown: number;
}

export interface TerminalStart {
  /** The program the terminal was created with, when it names one. */
  shellPath: string | undefined;
  shellArgs: string[];
  /** The directory the terminal was created in, when it names one. */
  cwd: string | undefined;
  env: Record<string, string | null | undefined> | undefined;
  /**
   * The text the terminal was sent that a shell would run: everything up to
   * the last line break. Text sent with `addNewLine` false and never followed
   * by a line break is typed and not run, so it is left out.
   */
  commands: string;
}

/** Read a terminal record the way the editor reads the same calls. */
export function terminalStart(record: TerminalRecord): TerminalStart {
  const [first, second, third] = record.createdWith;
  const options: Record<string, unknown> =
    first !== null && typeof first === 'object'
      ? (first as Record<string, unknown>)
      : { name: first, shellPath: second, shellArgs: third };
  const cwd = options.cwd;
  const shellArgs = options.shellArgs;
  if (shellArgs !== undefined && !Array.isArray(shellArgs)) {
    throw new Error('terminal: shellArgs must be an array of strings. A single string is the Windows form.');
  }
  const typed = record.sent.map(s => s.text + (s.addNewLine === false ? '' : '\n')).join('');
  return {
    shellPath: typeof options.shellPath === 'string' ? options.shellPath : undefined,
    shellArgs: (shellArgs as string[] | undefined) ?? [],
    cwd:
      typeof cwd === 'string'
        ? cwd
        : cwd !== null && typeof cwd === 'object'
          ? (cwd as { fsPath?: string }).fsPath
          : undefined,
    env: options.env as TerminalStart['env'],
    commands: typed.slice(0, typed.lastIndexOf('\n') + 1),
  };
}

export interface TerminalRun {
  /** False when the terminal was given no program and no text that runs. */
  ran: boolean;
  /** The directory the terminal ran in. */
  cwd: string;
  status: number | null;
  stdout: string;
  stderr: string;
}

/**
 * Run what the terminal was given.
 *
 * A terminal created with a program runs that program with its arguments,
 * and gets the sent text on stdin. A terminal created with no program is a
 * shell: the sent text runs with `/bin/sh -c`.
 *
 * The directory is the terminal's `cwd` option. A terminal created with no
 * `cwd` runs in `elsewhere`, so text that does not set its own directory
 * does not run in the project by accident.
 */
export function runTerminal(cp: ChildProcess, record: TerminalRecord, elsewhere: string): TerminalRun {
  const start = terminalStart(record);
  const cwd = start.cwd ?? elsewhere;
  const env: NodeJS.ProcessEnv = { ...process.env };
  for (const [name, value] of Object.entries(start.env ?? {})) {
    if (value === null || value === undefined) delete env[name];
    else env[name] = value;
  }
  if (start.shellPath === undefined && start.commands.trim() === '') {
    return { ran: false, cwd, status: null, stdout: '', stderr: '' };
  }
  const result =
    start.shellPath !== undefined
      ? cp.spawnSync(start.shellPath, start.shellArgs, { cwd, env, input: start.commands, encoding: 'utf8' })
      : cp.spawnSync('/bin/sh', ['-c', start.commands], { cwd, env, encoding: 'utf8' });
  return { ran: true, cwd, status: result.status, stdout: result.stdout ?? '', stderr: result.stderr ?? '' };
}
