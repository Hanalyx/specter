// @spec spec-vscode

import type {
  ExtensionDiagnostic,
  SpecterParseError,
  SpecterCheckDiagnostic,
  CoverageParseError,
} from './types';

// ---------------------------------------------------------------------------
// AC-03 / AC-04: Build VS-Code-agnostic diagnostics from specter JSON output
// ---------------------------------------------------------------------------

/**
 * Both halves accept null and undefined (C-31). The client normalizes them to
 * [] before any caller sees a document, and the builder tolerates them anyway,
 * so a caller that reaches here by some other route cannot throw.
 */
export interface BuildDiagnosticsInput {
  parseErrors: SpecterParseError[] | null | undefined;
  checkDiagnostics: SpecterCheckDiagnostic[] | null | undefined;
}

/**
 * The range for a diagnostic the CLI reported at `line`, which is 1-indexed
 * where VS Code is 0-indexed. C-32: an absent position is 0, giving a range at
 * the start of the file, rather than arithmetic on `undefined`. The end sits on
 * the start line at `Number.MAX_SAFE_INTEGER`, so the highlight runs to the end
 * of that line, and an end equal to the start is prohibited. The claim that VS
 * Code widens a zero-width range to the word it lands on was never checked in
 * an editor, so nothing here rests on it.
 */
function rangeAtLine(line: number | undefined): ExtensionDiagnostic['range'] {
  const zeroBased = Math.max(0, (line ?? 1) - 1);
  return {
    start: { line: zeroBased, character: 0 },
    end: { line: zeroBased, character: Number.MAX_SAFE_INTEGER },
  };
}

/**
 * Converts specter parse errors and check diagnostics into the
 * VS-Code-agnostic ExtensionDiagnostic format.
 *
 * Until v1.9.0 this read `err.col` and `diag.line`, which the CLI emits under
 * no name and in no form. Every range it produced from a real document was
 * `NaN`.
 */
export function buildDiagnostics(input: BuildDiagnosticsInput): ExtensionDiagnostic[] {
  const result: ExtensionDiagnostic[] = [];

  for (const err of input.parseErrors ?? []) {
    result.push({
      severity: 'error',
      source: 'specter',
      message: err.message,
      range: rangeAtLine(err.line),
    });
  }

  for (const diag of input.checkDiagnostics ?? []) {
    result.push({
      severity: diag.severity,
      source: 'specter',
      message: diag.message,
      range: rangeAtLine(diag.kind === 'example_comparison' && validLine(diag.line) ? diag.line : undefined),
    });
  }

  return result;
}

// ---------------------------------------------------------------------------
// AC-34 (v0.9.0): Coverage-level parse errors → per-file diagnostics.
// The `specter coverage --json` output carries a parse_errors array that
// covers every failing spec in one CLI call; grouping by file produces the
// set of DiagnosticCollection.set(...) arguments the Problems panel needs.
// ---------------------------------------------------------------------------

export interface CoverageDiagnosticsPerFile {
  file: string;
  diagnostics: ExtensionDiagnostic[];
}

/**
 * Groups CoverageParseError entries by file and converts each into a
 * VS-Code-agnostic diagnostic. Handles missing line/column gracefully
 * (falls back to line 0) and includes the error type as a prefix so
 * "[required] field objective is missing" reads cleanly in the UI.
 */
export function buildCoverageParseDiagnostics(
  parseErrors: readonly CoverageParseError[] | undefined | null,
): CoverageDiagnosticsPerFile[] {
  if (!parseErrors || parseErrors.length === 0) return [];

  const byFile = new Map<string, ExtensionDiagnostic[]>();
  for (const err of parseErrors) {
    const line = Math.max(0, (err.line ?? 1) - 1);
    const char = Math.max(0, (err.column ?? 1) - 1);
    const prefix = err.type ? `[${err.type}] ` : '';
    const pathSuffix = err.path && err.path !== '' ? ` (at ${err.path})` : '';
    const diag: ExtensionDiagnostic = {
      severity: 'error',
      source: 'specter',
      message: `${prefix}${err.message}${pathSuffix}`,
      // C-32: all four positions are finite integers, and the end sits on the
      // start line at `Number.MAX_SAFE_INTEGER`, the same end the parse and
      // check paths use. The same schema error reaches the Problems panel by
      // both paths, so one end has to serve both. Ending at the start was a
      // test's choice and it removed a highlight users had.
      range: {
        start: { line, character: char },
        end: { line, character: Number.MAX_SAFE_INTEGER },
      },
    };
    const bucket = byFile.get(err.file);
    if (bucket) bucket.push(diag);
    else byFile.set(err.file, [diag]);
  }
  return Array.from(byFile, ([file, diagnostics]) => ({ file, diagnostics }));
}

// ---------------------------------------------------------------------------
// AC-04: Atomic diagnostic replacement
// ---------------------------------------------------------------------------

export interface DiagnosticStore<T> {
  set: (uri: string, diagnostics: T[]) => void;
  delete: (uri: string) => void;
}

/** A workspace check can span many files, while a parse owns only one. */
export class DiagnosticReplacer<T = unknown> {
  private readonly parsed = new Map<string, T[]>();
  private checked = new Map<string, T[]>();
  private scoped = new Map<string, T[]>();

  replaceScoped(next: Map<string, T[]>): void {
    const changed = new Set([...this.scoped.keys(), ...next.keys()]);
    this.scoped = next;
    for (const file of changed) this.publish(file);
  }

  private coverage = new Map<string, T[]>();

  constructor(
    private readonly store: DiagnosticStore<T>,
    private readonly sameParseError: (parsed: T, covered: T) => boolean = Object.is,
  ) {}

  replaceCoverage(next: Map<string, T[]>): void {
    const changed = new Set([...this.coverage.keys(), ...next.keys()]);
    this.coverage = next;
    for (const file of changed) this.publish(file);
  }

  replace(uri: string, diagnostics: T[]): void {
    this.setParse(uri, diagnostics);
    this.publish(uri);
  }

  replaceOnSave(uri: string, parsed: T[], checked: Map<string, T[]>): void {
    const changed = new Set([uri, ...this.checked.keys(), ...checked.keys(), ...this.scoped.keys()]);
    this.scoped.clear();
    this.setParse(uri, parsed);
    this.checked = checked;
    for (const file of changed) this.publish(file);
  }

  remove(uri: string): void {
    this.parsed.delete(uri);
    this.checked.delete(uri);
    this.scoped.delete(uri);
    this.coverage.delete(uri);
    this.store.delete(uri);
  }

  private setParse(uri: string, diagnostics: T[]): void {
    if (diagnostics.length) this.parsed.set(uri, diagnostics);
    else this.parsed.delete(uri);
  }

  private publish(uri: string): void {
    const coverage = this.coverage.get(uri) ?? [];
    // Prefer the richer coverage message when both sources report the same
    // parse error. The original remains available if coverage stops listing it.
    const parsed = (this.parsed.get(uri) ?? []).filter(
      error => !coverage.some(other => this.sameParseError(error, other)),
    );
    const checked = this.checked.get(uri) ?? [];
    const selected = (this.scoped.get(uri) ?? []).filter(
      item => !checked.some(other => this.sameParseError(item, other)),
    );
    const diagnostics = [...parsed, ...checked, ...selected, ...coverage];
    if (diagnostics.length) this.store.set(uri, diagnostics);
    else this.store.delete(uri);
  }
}

/** Check JSON names the spec. Coverage supplies its normalized path. */
export function checksByFile(
  diagnostics: SpecterCheckDiagnostic[],
  entries: ReadonlyArray<{ specID: string; specFile?: string }>,
  manifest: string,
): Map<string, ExtensionDiagnostic[]> {
  const paths = new Map<string, string | undefined>();
  for (const entry of entries) {
    paths.set(entry.specID, paths.has(entry.specID) ? undefined : entry.specFile);
  }
  const grouped = new Map<string, ExtensionDiagnostic[]>();
  for (const finding of diagnostics) {
    const file = paths.get(finding.specID);
    const target = file || manifest;
    const batch = grouped.get(target) ?? [];
    const [diagnostic] = buildDiagnostics({ parseErrors: [], checkDiagnostics: [finding] });
    if (!file) {
      diagnostic.message = `[Unresolved spec: ${finding.specID}] ${diagnostic.message}`;
      diagnostic.range = rangeAtLine(undefined);
    } else if (finding.kind === 'example_comparison' && finding.constraintID && validLine(finding.constraintLine)) {
      diagnostic.relatedConstraint = { id: finding.constraintID, line: finding.constraintLine - 1 };
    }
    batch.push(diagnostic);
    grouped.set(target, batch);
  }
  return grouped;
}

// shouldRunCoverageForFile was removed in v1.7.0 (spec-vscode AC-55): it
// regex-scanned saved YAML for `// @spec` slash comments — a shape normal
// #-commented spec files never match — to scope a per-spec coverage run
// the CLI never supported. The on-save hook now refreshes the saved
// file's folder report wholesale; see extension.ts.

function validLine(line: unknown): line is number {
  return typeof line === 'number' && Number.isSafeInteger(line) && line > 0;
}

// Scoped reports retain CLI field names. Never use a path from a finding.
export function scopedComparisons(doc: Record<string, unknown>, specID: string): SpecterCheckDiagnostic[] {
  if (!Array.isArray(doc.diagnostics)) return [];
  const results: SpecterCheckDiagnostic[] = [];
  for (const row of doc.diagnostics) {
    if (row?.kind !== 'example_comparison' || row.spec_id !== specID ||
        typeof row.message !== 'string' || typeof row.constraint_id !== 'string' ||
        (row.severity !== 'info' && row.severity !== 'error')) continue;
    results.push({ kind: row.kind, severity: row.severity, message: row.message,
      specID, constraintID: row.constraint_id, line: row.line, constraintLine: row.constraint_line });
  }
  return results;
}
