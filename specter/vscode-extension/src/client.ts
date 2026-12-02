// @spec spec-vscode

import { execFile } from 'child_process';
import type { ChildProcess, ExecFileException } from 'child_process';
import * as path from 'path';

import type { SpecterParseError, SpecterCheckDiagnostic, CoverageReport } from './types';

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

export interface ClientOptions {
  binaryPath: string;
  manifestPath: string;
  workspaceFolder: string;
}

/**
 * The `parse --json` document. The CLI names the file once, on the document,
 * and `value` is the parsed spec on a successful run and null on a failed one.
 * The error shape is the one declared in types.ts, so the two declaration
 * sites cannot drift apart (C-32).
 */
export interface ParseResult {
  errors: SpecterParseError[];
  file?: string;
  ok?: boolean;
  value?: unknown;
}

/**
 * C-40: what the comparison of a saved spec file with its committed version
 * found. The client reads it from the exit code of `diff --exit-code`, never
 * from text. `no-verdict` is every outcome that answers neither way: an exit
 * code other than 0 and 10, a process that could not start, and a process
 * that ended with no exit code. A canceled call is none of these and rejects.
 */
export type DiffVerdict =
  | { kind: 'breaking' }
  | { kind: 'not-breaking' }
  | { kind: 'no-verdict'; exitCode: number | null; reason: string };

/** The exit code docs/EXIT_CODES.md allocates to a breaking diff. */
const BREAKING_EXIT_CODE = 10;

/**
 * How much of the comparison's stderr the client keeps for a no-verdict
 * reason, in characters. The CLI explains a failure in its first line, so
 * the bound loses nothing a reader needs, and a runaway stderr cannot grow
 * the extension host's memory.
 */
const STDERR_REASON_LIMIT = 4096;

/** The `check --json` document, after key conversion. */
export interface CheckResult {
  diagnostics: SpecterCheckDiagnostic[];
  summary: {
    errors: number;
    warnings: number;
  };
}

// ---------------------------------------------------------------------------
// SpecterClient — one instance per workspace folder (AC-22)
// ---------------------------------------------------------------------------

/**
 * AC-04, AC-22 — Wraps specter CLI invocations for one workspace folder.
 * All invocations are serialized through a Promise queue to prevent
 * concurrent specter processes against the same manifest (C-04).
 */
export class SpecterClient {
  private queue: Promise<void> = Promise.resolve();
  private abortController: AbortController | null = null;
  private disposed = false;

  constructor(private readonly opts: ClientOptions) {}

  /**
   * The directory the CLI runs in (the manifest's directory — see run()).
   * CLI-emitted relative paths are relative to this, so it is the
   * resolution root for report-path normalization (AC-33, AC-54).
   */
  get cliCwd(): string {
    return path.dirname(this.opts.manifestPath);
  }

  /** The CLI this folder runs, as the extension resolved it. */
  get cliPath(): string {
    return this.opts.binaryPath;
  }

  /** Enqueue a task, ensuring it runs after the previous one completes. */
  private enqueue<T>(task: (signal: AbortSignal) => Promise<T>): Promise<T> {
    const controller = new AbortController();
    const result = this.queue.then(() => {
      // C-18: a disposed client starts nothing. A call that was still queued
      // at dispose() would otherwise run in the directory of a folder that
      // was removed, beside the client of a folder added again at that path.
      if (this.disposed) throw new Error('aborted');
      this.abortController = controller;
      return task(controller.signal);
    });
    this.queue = result.then(
      () => {},
      () => {},
    );
    return result;
  }

  /** Run `specter parse --json <file>`.
   *
   * v0.8.2: no --manifest flag (CLI doesn't support one). The CLI discovers
   * the manifest by walking up from cwd, so we set cwd to the manifest's
   * directory before invoking. Passing --manifest previously caused every
   * parse/check/coverage invocation to fail with "unknown flag: --manifest"
   * which surfaced to users as "no specter.yaml found in workspace" and
   * an error-state status bar.
   */
  parse(filePath: string): Promise<ParseResult> {
    return this.enqueue(signal =>
      this.runAllowingNonZero(
        ['parse', '--json', path.resolve(this.opts.workspaceFolder, filePath)],
        signal,
      ).then(({ stdout }) => jsonDocumentFrom('parse', stdout) as ParseResult),
    );
  }

  /** Run `specter check --json`.
   *
   * C-30: the exit code is not an input to whether the document is kept.
   * `check --json` exits non-zero whenever it reports an error-severity
   * diagnostic (spec-check C-14), so the workspace that most needs its
   * diagnostics is the workspace whose exit code is non-zero.
   *
   * C-32: the CLI emits `spec_id` and `constraint_id`, so the document's keys
   * are converted here the way the coverage path converts its own. Before
   * v0.15.0 the check path skipped the step, and every read of
   * `diagnostic.specID` returned undefined.
   */
  check(): Promise<CheckResult> {
    return this.enqueue(signal =>
      this.runAllowingNonZero(['check', '--json'], signal).then(
        ({ stdout }) => snakeToCamelCheck(jsonDocumentFrom('check', stdout)) as CheckResult,
      ),
    );
  }

  /** Run `specter coverage --json`.
   *
   * v0.9.0+: the CLI emits a CoverageReport JSON on every run, including
   * when specs fail parse (exit non-zero). Callers branch on
   * `result.parseErrors` to distinguish success vs parse-failed vs
   * no-specs-yet. Since v0.15.0 parse() and check() route the same way, and
   * check() converts its own document's keys with its own map.
   *
   * The CLI emits snake_case field names (spec_id, coverage_pct, etc.);
   * this method converts them to the camelCase shape the rest of the
   * extension uses before returning. Prior versions skipped the
   * conversion, which meant every access to `entry.specID`/`coveragePct`
   * etc. silently read `undefined` — a latent bug that would have become
   * a crash the moment any code iterated `coveredACs`.
   */
  coverage(): Promise<CoverageReport> {
    // The CLI has no per-spec filter — coverage() always returns the
    // whole-workspace report. Callers filter the result if they need a
    // single spec's entry (see findEntryBySpecFile, AC-55).
    // --strictness annotation: the sidebar is a structural coverage view.
    // Since spec-coverage 1.15.0 (C-31) the manifest default `threshold`
    // routes plain `coverage` through the strict path, which hard-fails
    // without .specter-results.json and emits no JSON. Annotation mode
    // preserves the "JSON document on every run" contract this method is
    // built on (and is byte-identical to the pre-1.15.0 default path,
    // including Tier-1 pass-awareness when a results file exists).
    return this.enqueue(signal =>
      this.runAllowingNonZero(['coverage', '--json', '--strictness', 'annotation'], signal).then(
        ({ stdout }) => snakeToCamelCoverage(jsonDocumentFrom('coverage', stdout)) as CoverageReport,
      ),
    );
  }

  /**
   * C-40: compare a saved spec file with its version at HEAD, as
   * `specter diff --exit-code <file>@HEAD <file>`, through the folder's queue
   * (C-04). The exit code is the verdict (spec-diff C-14), so this call is
   * outside C-30 and reads no document. The promise resolves to a verdict for
   * every way the process can end, and rejects only when the call is
   * canceled.
   */
  compareWithHead(specFile: string): Promise<DiffVerdict> {
    return this.enqueue(signal =>
      this.runForVerdict(['diff', '--exit-code', `${specFile}@HEAD`, specFile], signal),
    );
  }

  /**
   * Cancel any in-flight invocation and reject every queued one — called on
   * deactivation and on folder removal (C-18).
   */
  dispose(): void {
    this.disposed = true;
    this.abortController?.abort();
  }

  /**
   * The one invocation that reads the exit code as its verdict rather than a
   * document. C-30 puts it out of scope on purpose, so a later sweep cannot
   * break it by applying the tolerant rule everywhere. Nothing that passes
   * `--json` may use this path (AC-58 fails the build if one does).
   */
  private runForVerdict(args: string[], signal: AbortSignal): Promise<DiffVerdict> {
    return new Promise((resolve, reject) => {
      if (signal.aborted) {
        reject(new Error('aborted'));
        return;
      }

      // v0.8.2: set cwd to the manifest's directory so the CLI's findManifest
      // walk-up lands on the right specter.yaml, and Git resolves the file in
      // the repository that holds it.
      const cwd = path.dirname(this.opts.manifestPath);
      // The verdict is the exit code alone, so it must not depend on how much
      // readable text the CLI writes. A breaking change between two large
      // specs writes megabytes, and execFile's default maxBuffer of 1 MiB
      // kills the process before it exits, which loses the verdict. So the
      // limit is lifted, and takeOverOutput below stops execFile from
      // buffering either stream at all.
      //
      // execFile starts the binary directly, with no shell. On Windows that
      // cannot start a `.cmd` or `.bat` shim, which then gives no verdict
      // with a reason that says the process could not be started.
      let proc: ChildProcess;
      let keptStderr: (() => string) | undefined;
      try {
        proc = execFile(this.opts.binaryPath, args, { cwd, maxBuffer: Infinity }, (err, _stdout, stderr) => {
          // After a cancellation the promise has already rejected, and the
          // late answer of the killed process is not a verdict.
          if (signal.aborted) return;
          const said = keptStderr ? keptStderr() : String(stderr).slice(0, STDERR_REASON_LIMIT);
          resolve(verdictFrom(err, said));
        });
        keptStderr = takeOverOutput(proc);
      } catch (err) {
        resolve({ kind: 'no-verdict', exitCode: null, reason: startFailure(err) });
        return;
      }

      signal.addEventListener('abort', () => {
        proc.kill();
        reject(new Error('aborted'));
      }, { once: true });
    });
  }

  /**
   * The path every `--json` invocation takes (C-30). It treats a non-zero
   * exit as data rather than an error and resolves with stdout, stderr, and
   * the exit code, because execFile otherwise rejects and discards stdout.
   * A process that never spawned produced no document, so a spawn failure
   * still rejects and carries its own errno.
   *
   * v0.13 moved coverage() here and left parse() and check() on run(). The
   * v0.14 `check --json` exit-code fix then reached users while check() was
   * still on the rejecting path, so a workspace with one error-severity
   * diagnostic lost its on-save diagnostics entirely.
   */
  private runAllowingNonZero(
    args: string[],
    signal: AbortSignal,
  ): Promise<{ stdout: string; stderr: string; code: number | null }> {
    return new Promise((resolve, reject) => {
      if (signal.aborted) {
        reject(new Error('aborted'));
        return;
      }
      const cwd = path.dirname(this.opts.manifestPath);
      const proc = execFile(this.opts.binaryPath, args, { cwd }, (err, stdout, stderr) => {
        // err.code may be a number (process exit code) or a string (ENOENT
        // etc.). Only reject on "failed to spawn" — for a real exit we
        // still want the output.
        if (err && typeof (err as NodeJS.ErrnoException).code === 'string') {
          reject(err);
          return;
        }
        const code = proc.exitCode;
        resolve({ stdout: stdout.toString(), stderr: stderr.toString(), code });
      });
      signal.addEventListener('abort', () => {
        proc.kill();
        reject(new Error('aborted'));
      }, { once: true });
    });
  }
}

type JsonCommand = 'parse' | 'check' | 'coverage';

/**
 * C-40: the verdict of a finished `diff --exit-code` process. Exit 10 is
 * breaking and exit 0 is not. Every other exit code, the rest of the 10 to 19
 * band included, gives no verdict with that code. A process that could not
 * start, or that ended with no exit code, gives no verdict with a null code
 * and says what failed.
 */
function verdictFrom(err: ExecFileException | null, stderr: string): DiffVerdict {
  if (!err) return { kind: 'not-breaking' };
  const code = err.code;
  if (typeof code === 'number') {
    if (code === BREAKING_EXIT_CODE) return { kind: 'breaking' };
    if (code === 0) return { kind: 'not-breaking' };
    const said = oneLine(stderr);
    return { kind: 'no-verdict', exitCode: code, reason: said || `specter exited with code ${code}` };
  }
  if (typeof code === 'string') {
    const started = !(typeof err.syscall === 'string' && err.syscall.startsWith('spawn'));
    const what = started ? 'the diff process failed' : 'the diff process could not be started';
    return { kind: 'no-verdict', exitCode: null, reason: `${what}: ${oneLine(err.message)} (${code})` };
  }
  if (err.signal) {
    return {
      kind: 'no-verdict',
      exitCode: null,
      reason: `the diff process was ended by signal ${err.signal}`,
    };
  }
  return {
    kind: 'no-verdict',
    exitCode: null,
    reason: `the diff process ended with no exit code: ${oneLine(err.message)}`,
  };
}

/**
 * Take the output of a comparison away from execFile's buffers, in the same
 * turn execFile started the process, before any output has arrived. stdout
 * is the readable diff, which the verdict never reads, so it is discarded as
 * it arrives. stderr is kept up to STDERR_REASON_LIMIT characters for the
 * reason, and the rest is discarded. Memory therefore stays bounded however
 * much the CLI writes, while both pipes keep draining so the CLI never blocks
 * on a full pipe and always reaches its exit code. execFile still calls back
 * on exit, with empty output of its own. Returns the reader of the kept
 * stderr, or undefined for a process with no streams, whose stderr then
 * comes from the callback.
 */
function takeOverOutput(proc: ChildProcess): (() => string) | undefined {
  const { stdout, stderr } = proc;
  if (stdout) {
    stdout.removeAllListeners('data');
    stdout.resume();
  }
  if (!stderr) return undefined;
  stderr.removeAllListeners('data');
  let kept = '';
  stderr.on('data', (chunk: string | Buffer) => {
    if (kept.length < STDERR_REASON_LIMIT) {
      kept += String(chunk).slice(0, STDERR_REASON_LIMIT - kept.length);
    }
  });
  stderr.resume();
  return () => kept;
}

/** The reason of a process that `execFile` refused to start at all. */
function startFailure(err: unknown): string {
  const detail = err instanceof Error ? err.message : String(err);
  return `the diff process could not be started: ${oneLine(detail)}`;
}

/** Text folded onto one line, so a reason never splits an Output line. */
function oneLine(text: string): string {
  return text.split(/\r\n|\r|\n/).map(part => part.trim()).filter(Boolean).join(' ');
}

/**
 * The array-valued fields of each `--json` document, under the names the CLI
 * emits them by. Go marshals a nil slice as `null` and drops an `omitempty`
 * field entirely, so a workspace with nothing wrong in it is the shape most
 * likely to arrive with a field missing (C-31).
 */
const ARRAY_FIELDS: Record<JsonCommand, readonly string[]> = {
  parse: ['errors'],
  check: ['diagnostics'],
  coverage: [
    'entries',
    'parse_errors',
    'parse_error_patterns',
    'diagnostic_hints',
    'invalid_status_warnings',
    'results_validation_errors',
  ],
};

/**
 * Read the JSON document a `--json` run wrote to stdout.
 *
 * C-30: the failure predicate is the absence of a parseable document, not the
 * exit code. A run that wrote a document succeeded whatever it exited with,
 * and a run that wrote none failed even at exit 0. Throwing here is what puts
 * the second case on the failure path.
 *
 * The document starts at the first '{'. The CLI may print warn-level lines
 * first, and execFile folds stderr into stdout on some platforms.
 *
 * C-31: this is the single point where stdout becomes a document, so it is
 * where `null` and absent become `[]`, before any caller sees the document.
 * A document whose array fields are `null` is still a parseable document, so
 * it stays on the C-30 success path and a clean run still clears the
 * Problems panel. Only the named fields are touched, and only at the top
 * level: `value` on the parse document is null on a failed parse and is not
 * an array field, so normalizing it would fabricate a spec.
 */
function jsonDocumentFrom(command: JsonCommand, stdout: string): unknown {
  if (!Object.prototype.hasOwnProperty.call(ARRAY_FIELDS, command)) {
    throw new Error(`Unregistered JSON command: ${command}`);
  }
  const start = stdout.indexOf('{');
  if (start < 0) {
    throw new Error(`specter ${command} --json did not emit a JSON document.\n${stdout}`);
  }
  const doc: unknown = JSON.parse(stdout.slice(start));
  if (doc === null || typeof doc !== 'object' || Array.isArray(doc)) {
    return doc;
  }
  const out = doc as Record<string, unknown>;
  for (const field of ARRAY_FIELDS[command]) {
    if (out[field] === null || out[field] === undefined) {
      out[field] = [];
    }
  }
  return out;
}

/**
 * Rewrite the Specter CLI's snake_case coverage JSON into the camelCase
 * shape the extension's TypeScript types expect. The CLI emits
 *   spec_id, covered_acs, coverage_pct, passes_threshold, parse_errors, ...
 * but the extension reads
 *   specID, coveredACs, coveragePct, passesThreshold, parseErrors, ...
 * The domain-specific acronyms (ID / ACs) preclude a generic snake→camel
 * rewrite (which would yield specId / coveredAcs). This converter handles
 * the known coverage shape explicitly. Prior versions skipped the step
 * entirely, which meant every access to `entry.specID` silently returned
 * undefined at runtime — a latent bug fixed alongside the v0.9.0 parse
 * errors contract.
 */
const FIELD_MAP: Record<string, string> = {
  spec_id: 'specID',
  total_acs: 'totalACs',
  covered_acs: 'coveredACs',
  uncovered_acs: 'uncoveredACs',
  coverage_pct: 'coveragePct',
  passes_threshold: 'passesThreshold',
  test_files: 'testFiles',
  spec_file: 'specFile',
  spec_candidates_count: 'specCandidatesCount',
  parse_error_patterns: 'parseErrorPatterns',
  example_file: 'exampleFile',
  total_specs: 'totalSpecs',
  fully_covered: 'fullyCovered',
  partially_covered: 'partiallyCovered',
  parse_errors: 'parseErrors',
  // spec-coverage C-10's refusal reason. Without this entry the raw
  // snake_case key survives the conversion and every access to
  // report.stopReason returns undefined, which is the defect this map's own
  // comment records for spec_id.
  stop_reason: 'stopReason',
  // C-44's document. The outer key and both coordinate names, because
  // convertKeys rewrites at every depth and an element's own keys are as much
  // the CLI's spelling as the document's.
  results_validation_errors: 'resultsValidationErrors',
  stream_index: 'streamIndex',
  result_index: 'resultIndex',
};

/**
 * The check document's own keys. Kept separate from the coverage map because
 * the two documents are different shapes and a name correct on one is not
 * automatically correct on the other. `diagnostics` is deliberately absent:
 * the CLI already names it the way the extension reads it.
 */
const CHECK_FIELD_MAP: Record<string, string> = {
  spec_id: 'specID',
  constraint_id: 'constraintID',
  constraint_type: 'constraintType',
  // `change_type` was here until spec-check 2.0.0 retracted version-change
  // classification. No check diagnostic can carry it, and converting a key the
  // CLI never sends is the mirror of the defect C-32 forbids.
};

/** Rewrite every key in `value` through `fieldMap`, at every depth. */
function convertKeys(value: unknown, fieldMap: Record<string, string>): unknown {
  if (Array.isArray(value)) {
    return value.map(v => convertKeys(v, fieldMap));
  }
  if (value === null || typeof value !== 'object') {
    return value;
  }
  const out: Record<string, unknown> = {};
  for (const [k, v] of Object.entries(value as Record<string, unknown>)) {
    const mapped = fieldMap[k] ?? k;
    out[mapped] = convertKeys(v, fieldMap);
  }
  return out;
}

export function snakeToCamelCoverage(value: unknown): unknown {
  if (value === null || typeof value !== 'object' || Array.isArray(value)) {
    return convertKeys(value, FIELD_MAP);
  }
  const doc: Record<string, unknown> = {};
  for (const [key, field] of Object.entries(value)) {
    if (key === 'diagnostic_hints') {
      // Constraint evidence also contains ac_id, with its own wire contract.
      doc.diagnosticHints = convertKeys(field, { spec_id: 'specID', ac_id: 'acID' });
    } else if (key === 'invalid_status_warnings') {
      doc.invalidStatusWarnings = convertKeys(field, {});
    } else {
      doc[FIELD_MAP[key] ?? key] = convertKeys(field, FIELD_MAP);
    }
  }
  if (Array.isArray(doc.entries)) {
    for (const entry of doc.entries) {
      if (entry && typeof entry === 'object') {
        // Older supported CLIs omit criteria. Translate row keys only here:
        // other sections, such as constraint evidence, have their own contract.
        entry.criteria = (entry.criteria ?? []).map((row: Record<string, unknown>) => {
          const { ac_id, result_status, ...rest } = row;
          return { ...rest, acID: ac_id, resultStatus: result_status };
        });
      }
    }
  }
  return doc;
}

/**
 * The same rewrite for the `check --json` document. The parse document gets
 * no converter: its keys are already the ones types.ts declares, and its
 * `value` member holds the parsed spec, whose keys are the spec schema's and
 * must not be rewritten.
 */
function snakeToCamelCheck(value: unknown): unknown {
  return convertKeys(value, CHECK_FIELD_MAP);
}
