// @spec spec-vscode

import type {
  ACDecoration,
  Tier1Evidence,
  AnnotationEvidence,
  CoverageVerdict,
  SpecCoverageEntry,
  CoverageReport,
  CoverageStopReason,
  MergedCoverageReport,
  SpecTreeNode,
  SpecTreeRootNode,
  ACNode,
  FileDecoration,
  NotificationResult,
} from './types';

// ---------------------------------------------------------------------------
// AC-31: honest sync-completion message
// ---------------------------------------------------------------------------

export interface SyncCompletion {
  kind: 'info' | 'warning';
  message: string;
}

/**
 * Returns the completion toast for `specter.runSync` based on how many
 * workspace folders ended up in the error state. Pure so the behavior is
 * testable without a VS Code mock. The v0.8.x bug was an unconditional
 * "Specter sync complete" toast; AC-31 requires the notification to reflect
 * actual outcome.
 */
export function formatSyncCompletion(erroredFolderCount: number): SyncCompletion {
  if (erroredFolderCount <= 0) {
    return { kind: 'info', message: 'Specter sync complete.' };
  }
  const folderLabel = erroredFolderCount === 1 ? 'folder' : 'folders';
  return {
    kind: 'warning',
    message: `Specter sync finished with errors in ${erroredFolderCount} ${folderLabel}. See the Specter Output channel.`,
  };
}

// ---------------------------------------------------------------------------
// AC-38: match an absolute path to a CLI-emitted (often relative) file
// ---------------------------------------------------------------------------

/**
 * Given an index (CLI-emitted path → value) and a target absolute path,
 * return the index key that corresponds to the same file. Matches by
 * (1) exact equality, (2) trailing-path suffix on either side — the CLI
 * may emit `specs/foo.spec.yaml` while VS Code's activeTextEditor returns
 * `/home/user/proj/specs/foo.spec.yaml`. Pure so `specter.revealInTree`
 * can be unit-tested without the VS Code runtime.
 */
export function matchFileInIndex<T>(
  index: ReadonlyMap<string, T>,
  absPath: string,
): T | undefined {
  const direct = index.get(absPath);
  if (direct !== undefined) return direct;
  const norm = absPath.replace(/\\/g, '/');
  for (const [key, value] of index) {
    const keyNorm = key.replace(/\\/g, '/');
    if (norm.endsWith('/' + keyNorm) || keyNorm.endsWith('/' + norm)) return value;
  }
  return undefined;
}

// ---------------------------------------------------------------------------
// AC-33: workspace path resolution for Coverage tree click-to-open
// ---------------------------------------------------------------------------

/**
 * Resolves a CLI-emitted path (often workspace-relative) to the absolute
 * path that `vscode.Uri.file` needs. Pure so the logic is unit-testable
 * without the VS Code runtime. Returns the input unchanged when there's
 * no workspace root to resolve against (zero-folder windows) or when the
 * path is already absolute.
 *
 * Uses POSIX semantics for isAbsolute to stay platform-agnostic in tests;
 * the production caller wraps this with path.resolve which handles
 * Windows-style paths correctly.
 */
export function resolveWorkspacePathPure(
  p: string,
  workspaceRoot: string | undefined,
  join: (a: string, b: string) => string,
  isAbsolute: (p: string) => boolean,
): string {
  if (!p) return p;
  if (isAbsolute(p)) return p;
  if (!workspaceRoot) return p;
  return join(workspaceRoot, p);
}

// ---------------------------------------------------------------------------
// AC-33 / AC-54: ingestion-time path normalization + per-folder report store
// ---------------------------------------------------------------------------

/**
 * Injectable path operations so the helpers below stay platform-agnostic
 * in tests (POSIX semantics) while the production caller passes node's
 * `path.resolve` / `path.isAbsolute`. Same convention as
 * resolveWorkspacePathPure.
 */
export interface PathOps {
  resolve: (base: string, p: string) => string;
  isAbsolute: (p: string) => boolean;
}

/**
 * AC-33 (v1.7.0): resolve every CLI-emitted relative path in a coverage
 * report — entries[*].specFile, entries[*].testFiles[*], and
 * parseErrors[*].file — against the OWNING folder's root (the manifest's
 * directory, which is the CLI's cwd), once, at report-ingestion time.
 * Stored reports therefore carry absolute paths and downstream consumers
 * (sidebar click-to-open, hover, parse-error diagnostics, Insights) need
 * no folder context. Absolute paths pass through untouched, so the
 * first-folder fallback in resolveWorkspacePath becomes a no-op.
 *
 * Pure: returns a new report, never mutates the input. Defensive against
 * the Go CLI's `omitempty` nulls (testFiles/entries may be null at
 * runtime despite the TypeScript types).
 */
export function normalizeReportPaths(
  report: CoverageReport,
  folderRoot: string,
  ops: PathOps,
  folderKey?: string,
): CoverageReport {
  const abs = (p: string): string =>
    p && !ops.isAbsolute(p) ? ops.resolve(folderRoot, p) : p;

  return {
    ...report,
    entries: (report.entries ?? []).map(e => ({
      ...e,
      folderKey,
      specFile: e.specFile ? abs(e.specFile) : e.specFile,
      testFiles: e.testFiles ? e.testFiles.map(abs) : e.testFiles,
      criteria: (e.criteria ?? []).map(row => ({ ...row, files: (row.files ?? []).map(abs) })),
    })),
    parseErrors: report.parseErrors
      ? report.parseErrors.map(pe => ({ ...pe, file: abs(pe.file) }))
      : report.parseErrors,
  };
}

/**
 * AC-54 (v1.7.0): per-workspace-folder coverage reports, keyed the same
 * way as the per-folder SpecterClient / DiagnosticCollection maps. Fixes
 * the multi-root bug where a single module-global report meant the last
 * folder's coverage run silently overwrote every other folder's.
 *
 * Reports are normalized via normalizeReportPaths at set() time, so
 * everything read back from the store carries absolute paths rooted in
 * the owning folder.
 */
export class CoverageReportStore {
  private readonly reports = new Map<string, CoverageReport>();

  constructor(private readonly ops: PathOps) {}

  /** Normalize against the owning folder root (AC-33), then store (AC-54). */
  set(key: string, report: CoverageReport, folderRoot: string): void {
    this.reports.set(key, normalizeReportPaths(report, folderRoot, this.ops, key));
  }

  get(key: string): CoverageReport | undefined {
    return this.reports.get(key);
  }

  /** Folder removed from the workspace — drop its report (AC-54). */
  delete(key: string): void {
    this.reports.delete(key);
  }

  get size(): number {
    return this.reports.size;
  }

  /**
   * Aggregate view for the status bar, Coverage sidebar, and Insights.
   * A single-folder workspace gets the pre-1.7.0 behavior observationally,
   * entry for entry, but NOT the stored object. spec-vscode C-33 requires the
   * aggregate type in every case, because returning the folder's own report
   * would hand back a singular stopReason on an aggregate, a reason with no
   * owner. Returns null when nothing is stored (the sidebar's "coverage not
   * run yet" state).
   * The optional fields (parseErrors, specCandidatesCount,
   * parseErrorPatterns) stay absent unless at least one folder's report
   * defined them. That distinction no longer reaches the sidebar: since C-31
   * shipped, the client normalizes every array field, so a client-produced
   * report carries `[]` rather than nothing, and every consumer reads through
   * `?? []` and then `.length`. Absent and empty read the same (AC-28/29/30).
   */
  merged(): MergedCoverageReport | null {
    if (this.reports.size === 0) return null;
    const all = Array.from(this.reports.values());

      // Refusals, keyed by the folder that produced them, built before the
      // single-folder shortcut. That path used to return the stored report
      // itself, which would hand back a singular stopReason on an aggregate:
      // a reason with no owner, which C-33 forbids.
      const byFolder: Record<string, CoverageStopReason> = {};
      for (const [key, report] of this.reports) {
        if (report.stopReason) byFolder[key] = report.stopReason;
      }
      const refusals = Object.keys(byFolder).length > 0 ? byFolder : undefined;

      // One folder is OBSERVATIONALLY the same report, not the same object.
      // AC-54 asked only that the merged view contain the folder's specs.
      if (all.length === 1) {
        const only = all[0];
        return {
          entries: only.entries,
          summary: only.summary,
          parseErrors: only.parseErrors,
          specCandidatesCount: only.specCandidatesCount,
          parseErrorPatterns: only.parseErrorPatterns,
          resultsValidationErrors: only.resultsValidationErrors,
          folderStopReasons: refusals,
        };
      }

    const withParseErrors = all.filter(r => r.parseErrors !== undefined);
    const withCandidates = all.filter(r => r.specCandidatesCount !== undefined);
    const withPatterns = all.filter(r => r.parseErrorPatterns !== undefined);
    const sum = (pick: (r: CoverageReport) => number | undefined): number =>
      all.reduce((s, r) => s + (pick(r) ?? 0), 0);

    return {
      entries: all.flatMap(r => r.entries ?? []),
      summary: {
        totalSpecs: sum(r => r.summary?.totalSpecs),
        passing: sum(r => r.summary?.passing),
        failing: sum(r => r.summary?.failing),
        fullyCovered: sum(r => r.summary?.fullyCovered),
        partiallyCovered: sum(r => r.summary?.partiallyCovered),
        uncovered: sum(r => r.summary?.uncovered),
      },
      parseErrors: withParseErrors.length > 0
        ? withParseErrors.flatMap(r => r.parseErrors ?? [])
        : undefined,
      specCandidatesCount: withCandidates.length > 0
        ? withCandidates.reduce((s, r) => s + (r.specCandidatesCount ?? 0), 0)
        : undefined,
      parseErrorPatterns: withPatterns.length > 0
        ? withPatterns.flatMap(r => r.parseErrorPatterns ?? [])
        : undefined,
      folderStopReasons: refusals,
    };
  }
}

// ---------------------------------------------------------------------------
// AC-55: locate the saved spec's fresh coverage entry by specFile
// ---------------------------------------------------------------------------

/**
 * AC-55 (v1.7.0): after an on-save coverage refresh, find the entry for
 * the saved .spec.yaml by its file path — never by position (the old
 * entries[0] splice) and never by a regex-derived spec ID. Exact match
 * first; falls back to trailing-path suffix match in either direction so
 * a CLI-relative stored path still matches an absolute editor path (same
 * tolerance as matchFileInIndex). Returns undefined when nothing
 * matches — the caller must not fabricate or duplicate entries.
 */
export function findEntryBySpecFile(
  entries: ReadonlyArray<SpecCoverageEntry>,
  absPath: string,
): SpecCoverageEntry | undefined {
  const norm = absPath.replace(/\\/g, '/');
  let suffixHit: SpecCoverageEntry | undefined;
  for (const e of entries) {
    const f = e.specFile;
    if (!f) continue;
    if (f === absPath) return e;
    const fNorm = f.replace(/\\/g, '/');
    if (!suffixHit && (norm.endsWith('/' + fNorm) || fNorm.endsWith('/' + norm))) {
      suffixHit = e;
    }
  }
  return suffixHit;
}

// ---------------------------------------------------------------------------
// C-38: the verdict a hover shows, read from the report
// ---------------------------------------------------------------------------

/**
 * The entry for `specID` in a measured report. A folder with no report, a
 * refusal (C-33) and a report that does not list the spec have none.
 */
export function measuredEntry(
  report: CoverageReport | null | undefined,
  specID: string,
): SpecCoverageEntry | undefined {
  if (!report || report.stopReason) return undefined;
  return (report.entries ?? []).find(e => e.specID === specID);
}

/**
 * The verdict for one criterion from a report entry's two lists. A criterion
 * in neither list is not measured: nothing here says covered or uncovered
 * without the report saying so.
 */
export function verdictFromLists(
  coveredACs: readonly string[],
  uncoveredACs: readonly string[],
  acID: string,
): CoverageVerdict {
  if (coveredACs.includes(acID)) return 'covered';
  if (uncoveredACs.includes(acID)) return 'uncovered';
  return 'not measured';
}

/** The verdict for (specID, acID) in `report`, by the two functions above. */
export function criterionVerdict(
  report: CoverageReport | null | undefined,
  specID: string,
  acID: string,
): CoverageVerdict {
  const entry = measuredEntry(report, specID);
  return verdictFromLists(entry?.coveredACs ?? [], entry?.uncoveredACs ?? [], acID);
}

// ---------------------------------------------------------------------------
// AC-32: covering-files lookup for @ac hovers
// ---------------------------------------------------------------------------

/**
 * Returns the peer files an `@ac` hover cites for (specID, acID): the test
 * files of the spec's report entry, in that order, other than `currentFile`,
 * for which `evidence` holds a record naming the file, the spec and the
 * criterion (C-38). The report lists test files per spec, not per criterion,
 * so a listed file with no such record is left out. There is no unfiltered
 * result: with no evidence the list is empty.
 *
 * It does not decide the verdict and does not read the entry's covered
 * list. `report` is the report published with `evidence`, which can be older
 * than the folder's current one, so its verdict can differ from the one the
 * hover shows. The hover cites the list only when the current report reads
 * the criterion covered (buildAnnotationHover). A criterion tested only in
 * the hovered file is covered and has no peer.
 *
 * Pure so it's testable without the VS Code runtime.
 */
export function resolveCoveringFiles(
  report: CoverageReport | null,
  evidence: readonly AnnotationEvidence[],
  specID: string,
  acID: string,
  currentFile: string,
  normalize: (p: string) => string = (p) => p,
): string[] {
  const entry = measuredEntry(report, specID);
  if (!entry) return [];
  const current = normalize(currentFile);
  const verified = new Set(
    evidence
      .filter(e => e.specID === specID && e.acIDs.includes(acID))
      .map(e => normalize(e.file)),
  );
  return (entry.testFiles ?? []).filter(f => {
    const file = normalize(f);
    return file !== current && verified.has(file);
  });
}

// ---------------------------------------------------------------------------
// AC-05: Coverage gutter decorations
// ---------------------------------------------------------------------------

export interface BuildACDecorationsInput {
  coveredACs: string[];
  uncoveredACs: string[];
  testCountByAC?: Record<string, number>;
}

/**
 * Returns one ACDecoration per AC ID, with the correct kind and
 * optional end-of-line test count for covered ACs.
 */
export function buildACDecorations(input: BuildACDecorationsInput): ACDecoration[] {
  const decs: ACDecoration[] = [];

  for (const id of input.coveredACs) {
    const count = input.testCountByAC?.[id];
    decs.push({
      acID: id,
      kind: 'covered',
      endOfLineText: count !== undefined ? `${count} test${count !== 1 ? 's' : ''}` : undefined,
    });
  }

  for (const id of input.uncoveredACs) {
    decs.push({ acID: id, kind: 'uncovered' });
  }

  // No gap branch. spec-vscode 5.0.0 retracted the gray-dash promise from
  // C-07 and AC-05: `coverage --json` emits no gap criterion ids, so this loop
  // only ever ran over an empty list.

  return decs;
}

// ---------------------------------------------------------------------------
// AC-11: Tree view data model
// ---------------------------------------------------------------------------

/**
 * v0.9.0+: returns the sidebar root. Key shift from v0.8.x: passing and
 * failing specs render *together* — parse failures appear as a collapsible
 * "Failed to parse" group alongside the normal spec trees, so the user
 * can act on either kind without the UI hiding one to show the other.
 *
 * State matrix:
 *   1. report === null
 *        → single message node ("coverage not run yet"). Nothing to show.
 *   2. entries === [] AND parseErrors === []
 *        → either greenfield or manifest-excludes-everything. One message.
 *   3. any other combination
 *        → ParseErrorGroupNode (if parseErrors present) + one spec node
 *          per entry. Either list can be empty; we still render the other.
 */
/**
 * Format one folder's refusal for the Output channel, spec-vscode C-33.
 *
 * The folder is named because an operator who cannot see which of the seven
 * refusals fired, and where, cannot act on it. The kind sits beside the
 * message so the line is greppable by the same value a consumer branches on.
 */
export function formatStopReasonNotice(
  folderKey: string,
  reason: CoverageStopReason,
): string {
  return `coverage refused for ${folderKey} [${reason.kind}]: ${reason.message}`;
}

/**
 * Write one line per refused folder to the Output channel, C-33.
 *
 * Takes the aggregate rather than a single report, so a refusal always arrives
 * with the folder that produced it. A successful folder contributes nothing,
 * or an operator cannot tell which one needs attention.
 */
export function reportStopReasons(
  channel: { appendLine(value: string): void },
  merged: MergedCoverageReport | null,
): void {
  const byFolder = merged?.folderStopReasons;
  if (!byFolder) return;
  for (const key of Object.keys(byFolder).sort()) {
    channel.appendLine(formatStopReasonNotice(key, byFolder[key]));
  }
}


/**
 * Whether any folder in the workspace refused, spec-vscode C-33.
 *
 * Order-independent by construction, which is the point: the aggregate holds
 * every folder, so a later successful run cannot erase an earlier refusal.
 * Reading entries instead makes the answer depend on which folder ran last.
 */
export function hasAnyRefusal(merged: MergedCoverageReport | null | undefined): boolean {
  return Object.keys(merged?.folderStopReasons ?? {}).length > 0;
}

/**
 * What the status bar should show, spec-vscode C-33.
 *
 * A pure decision, separated from the VS Code item it drives, so the outcome
 * is observable. A guard over call order alone left two mutants alive:
 * inverting the refusal condition, and deleting the error message while
 * keeping the early return. Both preserve the order and both leave the status
 * wrong.
 *
 * Refusal is read before entries, and that ordering is a property rather than
 * a style: a refused folder contributes an empty entries list, so a status
 * derived from entries first would let a later successful folder erase an
 * earlier refusal and make the answer depend on run order.
 *
 * A workspace that was measured and fell short is `measured`, not `error`. The
 * two are different states, and conflating them sends an operator looking in
 * the wrong place.
 */
export type StatusBarPresentation =
  | { kind: 'hidden' }
  | { kind: 'error'; message: string }
  | { kind: 'measured'; text: string; tooltip?: string; colorToken?: string };

export function statusBarPresentation(
  merged: MergedCoverageReport | null | undefined,
): StatusBarPresentation {
  if (!merged) return { kind: 'hidden' };

  if (hasAnyRefusal(merged)) {
    return {
      kind: 'error',
      message: 'Specter: coverage did not run for one or more folders. Click to view details.',
    };
  }

  const entries = merged.entries ?? [];
  const hasT1OrT2Failure = entries.some(
    e => !e.passesThreshold && (e.tier === 1 || e.tier === 2),
  );
  const totalPct = entries.length === 0
    ? 0
    : Math.round(entries.reduce((s, e) => s + e.coveragePct, 0) / entries.length);
  const failing = entries.filter(e => !e.passesThreshold).length;

  const { text, colorToken } = formatStatusBar({
    totalSpecs: entries.length,
    coveragePct: totalPct,
    failing,
    hasT1OrT2Failure,
  });
  const rows = entries.flatMap(entry => entry.tier1Evidence ? [entry.tier1Evidence] : []);
  if (!rows.length) return { kind: 'measured', text, colorToken };

  const sums = rows.reduce((sum, row) => ({
    linked: sum.linked + row.criticalLinked,
    passed: sum.passed + row.criticalPassed,
    total: sum.total + row.criticalTotal,
  }), { linked: 0, passed: 0, total: 0 });
  const tier1Count = entries.filter(entry => entry.tier === 1).length;
  const scope = rows.length < tier1Count ? ` (${rows.length} of ${tier1Count} Tier 1 specs reporting)` : '';
  return {
    kind: 'measured',
    text: `Specter: ${entries.length} specs · ${totalPct}% coverage · ${failing} below threshold · T1 recorded passes ${sums.passed}/${sums.total}`,
    tooltip: `Tier 1 · ${criticalCounts(sums.linked, sums.passed, sums.total)}${scope}`,
    colorToken,
  };
}

/**
 * Whether one folder refused, read from the aggregate, spec-vscode C-33.
 *
 * The aggregate is what every consumer holds; a folder's own report is not
 * reachable from the tree or the status bar. Answering per folder is what lets
 * a caller mark the refused one errored without touching the others.
 */
export function isFolderRefused(
  merged: MergedCoverageReport | null | undefined,
  folderKey: string,
): boolean {
  return Boolean(merged?.folderStopReasons?.[folderKey]);
}

export function buildCoverageTreeRoot(
  report: CoverageReport | MergedCoverageReport | null,
): SpecTreeRootNode[] {
  if (report === null) {
    return [{
      kind: 'message',
      label: 'No coverage data loaded yet.',
      detail: 'Run `specter init` to create a manifest, `specter reverse src/` to generate specs, or use the Specter: Run Sync command from the palette.',
      iconId: 'info',
    }];
  }

  const entries = report.entries ?? [];
  const parseErrors = report.parseErrors ?? [];

  // Refusals, C-33. Read from the AGGREGATE, because that is what the tree
  // provider passes. An aggregate never carries a singular stopReason, so a
  // check on that field alone cannot fire in production and a refused folder
  // falls through to the empty-workspace message below.
  //
  // The singular field is still honored for a report handed in directly, keyed
  // under an empty folder name because there is no folder to name.
  const refusals: Record<string, CoverageStopReason> = {
    ...('folderStopReasons' in report ? report.folderStopReasons ?? {} : {}),
    ...('stopReason' in report && report.stopReason ? { '': report.stopReason } : {}),
  };
  const refusedFolders = Object.keys(refusals).sort();
  const refusalNodes: SpecTreeRootNode[] = refusedFolders.map(folder => ({
    kind: 'message' as const,
    label: folder
      ? `Coverage did not run for ${folder}: ${refusals[folder].message}`
      : `Coverage did not run: ${refusals[folder].message}`,
    detail: 'Specter stopped before measuring anything in this folder, so it is neither an empty workspace nor a parse failure. Fix the cause and run coverage again.',
    iconId: 'warning',
  }));

  // Before the degenerate case, because a refusal carries an empty entries
  // list and no parse errors and is otherwise identical to a clean empty
  // workspace. Only when nothing else was measured: a refusal must not blank
  // the folders that were.
  if (refusedFolders.length > 0 && entries.length === 0 && parseErrors.length === 0) {
    return refusalNodes;
  }


  // Both empty: degenerate case. Name the likely cause.
  if (entries.length === 0 && parseErrors.length === 0) {
    if ((report.specCandidatesCount ?? 0) > 0) {
      return [{
        kind: 'message',
        label: `${report.specCandidatesCount} spec file(s) found but none reached coverage analysis.`,
        detail: 'The manifest (`specter.yaml`) may be excluding your specs — check the `domains` and `settings.specs_dir` sections. Running `specter init` on a workspace with existing specs should auto-populate `domains`.',
        iconId: 'warning',
      }];
    }
    return [{
      kind: 'message',
      label: 'No specs found in this workspace.',
      detail: 'Run `specter init` to scaffold a manifest and your first spec, or `specter reverse src/` to bootstrap specs from existing code.',
      iconId: 'info',
    }];
  }

  // Refusals first, so a folder that could not be measured is the first thing
  // a reader sees, ahead of the folders that were.
  const roots: SpecTreeRootNode[] = [...refusalNodes];

  // Parse-failure group goes first so it's the first thing the user sees
  // when there's work to do. Collapsible so a workspace with many failures
  // doesn't dominate the view after the errors are triaged.
  if (parseErrors.length > 0) {
    const byFile = new Map<string, { message: string; line?: number }>();
    for (const e of parseErrors) {
      if (!byFile.has(e.file)) {
        const prefix = e.type ? `[${e.type}] ` : '';
        const pathSuffix = e.path ? ` (at ${e.path})` : '';
        byFile.set(e.file, { message: `${prefix}${e.message}${pathSuffix}`, line: e.line });
      }
    }
    const candidates = report.specCandidatesCount ?? byFile.size;
    const top = report.parseErrorPatterns?.[0];
    // A pattern's count is its number of errors (spec-coverage C-13), so drift
    // is decided by its distinct files.
    const topDominant = !!top && (top.files?.length ?? 0) === candidates && candidates > 1;
    // Label names the shape when it's a drift pattern; stays generic otherwise.
    const label = topDominant
      ? `Failed to parse: ${byFile.size} file(s) — schema drift (${top.type}${top.path ? ` at ${top.path}` : ''})`
      : `Failed to parse: ${byFile.size} file(s)`;
    // sidebar diagnostic guidance: drift is the case one command explains, so the tooltip
    // points at it. A plain string: tree item tooltips here are not Markdown.
    const detail = topDominant
      ? 'Every failing spec hit the same error. This is the signature of schema drift: the specs may have been written against an older Specter schema. Run specter doctor for a full report.'
      : undefined;
    roots.push({
      kind: 'parseErrorGroup',
      label,
      detail,
      children: Array.from(byFile, ([file, info]) => ({
        kind: 'parseErrorFile' as const,
        file,
        message: info.message,
        line: info.line,
      })),
    });
  }

  // Then the passing specs as normal tree nodes.
  for (const n of buildTreeNodes(report)) {
    roots.push({
      kind: 'spec',
      ...n,
    });
  }
  return roots;
}

/** The two independent counts the CLI measured for critical criteria. */
function criticalCounts(linked: number, passed: number, total: number): string {
  return `linked critical ACs ${linked}/${total} · recorded passes ${passed}/${total}`;
}

export function formatTier1Evidence(row: Tier1Evidence): string {
  const counts = criticalCounts(row.criticalLinked, row.criticalPassed, row.criticalTotal);
  return row.weakThreshold
    ? `${counts} · Warning: ${row.thresholdSource} sets the threshold to ${row.threshold}%, below the recommended 100%.`
    : counts;
}

/**
 * Converts a CoverageReport into SpecTreeNode[]  for the Specter sidebar.
 * Hierarchy: spec → AC children (with icon) → test file leaves.
 *
 * Defensive against nullable arrays: the Go CLI emits `null` (not `[]`)
 * for empty slices via `omitempty`, so coveredACs/uncoveredACs/testFiles
 * can be null at runtime even though TypeScript types them as arrays.
 */
export function buildTreeNodes(report: CoverageReport): SpecTreeNode[] {
  return (report.entries ?? []).map(entry => {
    const acNodes: ACNode[] = [];
    const covered = entry.coveredACs ?? [];
    const uncovered = entry.uncoveredACs ?? [];
    const filesByCriterion = new Map((entry.criteria ?? []).map(row => [row.acID, row.files]));
    const childrenFor = (id: string) => [...new Set(filesByCriterion.get(id))].map(path => ({ path }));

    for (const id of covered) {
      acNodes.push({
        id,
        icon: 'covered',
        children: childrenFor(id),
      });
    }

    for (const id of uncovered) {
      acNodes.push({
        id,
        icon: 'uncovered',
        children: childrenFor(id),
      });
    }

    return {
      specID: entry.specID,
      file: entry.specFile ?? '',
      folderKey: entry.folderKey,
      legacyTestFiles: entry.criteria?.length ? undefined : entry.testFiles,
      evidenceDetail: entry.tier1Evidence && formatTier1Evidence(entry.tier1Evidence),
      children: acNodes,
    };
  });
}

// ---------------------------------------------------------------------------
// AC-12: Status bar text formatting
// ---------------------------------------------------------------------------

interface StatusBarBase {
  totalSpecs: number;
  coveragePct: number;
  failing: number;
}

export interface StatusBarOptions extends StatusBarBase {
  hasT1OrT2Failure?: boolean;
}

export interface StatusBarResult {
  text: string;
  colorToken?: string;
}

/**
 * Formats the status bar text as "Specter: N specs · X% · F failing".
 *
 * Overloads:
 *   - Without `hasT1OrT2Failure` → returns the plain text string.
 *   - With `hasT1OrT2Failure` (true or false) → returns a StatusBarResult
 *     object with an optional `colorToken` for the warning background.
 */
export function formatStatusBar(opts: StatusBarBase & { hasT1OrT2Failure: boolean }): StatusBarResult;
export function formatStatusBar(opts: StatusBarBase): string;
export function formatStatusBar(opts: StatusBarOptions): string | StatusBarResult {
  const text = `Specter: ${opts.totalSpecs} specs · ${opts.coveragePct}% · ${opts.failing} failing`;

  if (opts.hasT1OrT2Failure === undefined) {
    return text;
  }

  return {
    text,
    colorToken: opts.hasT1OrT2Failure ? 'statusBarItem.warningBackground' : undefined,
  };
}

// ---------------------------------------------------------------------------
// AC-18 / AC-19: Notification classification
// ---------------------------------------------------------------------------

export interface NotifyOptions {
  tier?: number;
  droppedBelowThreshold?: boolean;
  changeClass?: 'breaking' | 'additive' | 'patch';
  binaryNotFound?: boolean;
}

/**
 * Classifies what kind of user notification (if any) should be shown for
 * a given event, according to the notification discipline in C-19.
 */
export function classifyNotification(opts: NotifyOptions): NotificationResult {
  if (opts.binaryNotFound) {
    return { kind: 'modal-error' };
  }

  if (opts.changeClass === 'breaking') {
    return { kind: 'warning-toast', actions: ['View Diff', 'Dismiss'] };
  }

  if (opts.changeClass === 'additive' || opts.changeClass === 'patch') {
    return { kind: 'none' };
  }

  if (opts.droppedBelowThreshold) {
    // T3 → status-bar only; T1/T2 → information toast
    if (opts.tier === 3) {
      return { kind: 'status-bar-only' };
    }
    return { kind: 'information-toast' };
  }

  return { kind: 'none' };
}

// ---------------------------------------------------------------------------
// C-39: which specs a test file save dropped
// ---------------------------------------------------------------------------

/**
 * The entries of `stored` for the specs that a run answering `savedFiles`
 * dropped (spec-vscode C-39). A spec dropped when its entry in `replaced`, the
 * report the run's answer replaced, passes its threshold, its entry in
 * `stored` does not, and either entry lists one of the saved files among its
 * test files. A refusal holds no measured entry, so as either report it
 * yields no drop. Paths are compared as stored: absolute, as the report store
 * resolves them (AC-33).
 */
export function droppedByTestSaves(
  replaced: CoverageReport | null | undefined,
  stored: CoverageReport,
  savedFiles: readonly string[],
): SpecCoverageEntry[] {
  const listsASavedFile = (entry: SpecCoverageEntry): boolean =>
    (entry.testFiles ?? []).some(file => savedFiles.includes(file));
  const dropped: SpecCoverageEntry[] = [];
  for (const later of stored.stopReason ? [] : stored.entries ?? []) {
    if (later.passesThreshold) continue;
    const earlier = measuredEntry(replaced, later.specID);
    if (!earlier?.passesThreshold) continue;
    if (listsASavedFile(earlier) || listsASavedFile(later)) dropped.push(later);
  }
  return dropped;
}

// ---------------------------------------------------------------------------
// AC-18: Notification rate limiter — at most 1 per spec per window
// ---------------------------------------------------------------------------

export interface RateLimiterOptions {
  windowMs: number;
  now?: () => number;
}

/**
 * Prevents notification floods: at most one notification per spec per
 * `windowMs` milliseconds.
 */
export class NotificationRateLimiter {
  private readonly lastNotified = new Map<string, number>();
  private readonly windowMs: number;
  private readonly now: () => number;

  constructor(opts: RateLimiterOptions) {
    this.windowMs = opts.windowMs;
    this.now = opts.now ?? (() => Date.now());
  }

  shouldNotify(specID: string): boolean {
    const last = this.lastNotified.get(specID) ?? -Infinity;
    const elapsed = this.now() - last;
    if (elapsed >= this.windowMs) {
      this.lastNotified.set(specID, this.now());
      return true;
    }
    return false;
  }
}

// ---------------------------------------------------------------------------
// AC-20: File decoration — tier badge and coverage health color
// ---------------------------------------------------------------------------

/**
 * Returns the Explorer file decoration for a .spec.yaml node:
 * tier badge (T1/T2/T3) and a coverage health color (green / yellow / red).
 */
export function buildFileDecoration(entry: SpecCoverageEntry): FileDecoration {
  const badge = `T${entry.tier}`;

  let color: string;
  if (entry.passesThreshold) {
    color = 'specter.green';
  } else if (entry.tier === 1) {
    color = 'specter.red';
  } else {
    // T2 failing
    color = 'specter.yellow';
  }

  const tooltip = `${entry.specID} · ${entry.coveragePct}% coverage (threshold ${entry.threshold}%)`;
  const row = entry.tier1Evidence;
  return { badge, color, tooltip: row ? `${tooltip} · ${formatTier1Evidence(row)}` : tooltip };
}
