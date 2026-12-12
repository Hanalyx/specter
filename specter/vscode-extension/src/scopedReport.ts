// @spec spec-vscode

export type ScopedAction = 'explain' | 'check' | 'coverage' | 'sync' | 'syncRun';
export interface ScopedReport {
  document: Record<string, unknown>;
  exitCode: number;
}

function object(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function count(value: unknown): value is number {
  return typeof value === 'number' && Number.isSafeInteger(value) && value >= 0;
}

/** Distinguish a verb's selected document (including refusals) from an older
 * CLI's workspace report. Leave the document untouched for the output channel. */
function selectedDocument(doc: unknown, action: ScopedAction, selector: string): doc is Record<string, unknown> {
  if (!object(doc) || doc.scope !== selector || !object(doc.test_execution) || !count(doc.test_execution.tests_run)) {
    return false;
  }
  switch (action) {
    case 'explain':
      if (doc.target_lookup === 'found') {
        return doc.spec_id === selector.split(':')[0] && object(doc.target) && Array.isArray(doc.criteria);
      }
      return typeof doc.target_lookup === 'string' && object(doc.stop_reason)
        && typeof doc.stop_reason.kind === 'string' && typeof doc.stop_reason.message === 'string';
    case 'check':
      return object(doc.structural_check) && typeof doc.structural_check.status === 'string'
        && typeof doc.structural_check.target_lookup === 'string' && typeof doc.structural_check.dependency_resolution === 'string'
        && object(doc.summary) && (Array.isArray(doc.diagnostics) || doc.diagnostics === null);
    case 'coverage':
      return object(doc.policy) && typeof doc.policy.status === 'string' && Array.isArray(doc.criteria);
    case 'sync':
    case 'syncRun':
      return typeof doc.target_lookup === 'string' && typeof doc.passed === 'boolean'
        && typeof doc.evidence_source === 'string' && Array.isArray(doc.phases)
        && count(doc.test_execution.runner_invocations) && Array.isArray(doc.test_execution.tests)
        && typeof doc.test_execution.observations_complete === 'boolean';
  }
}

/** A parseable nonzero report retains the CLI's own exit code and details. */
export function decodeScopedReport(
  action: ScopedAction, selector: string, stdout: string, stderr: string, code: number | null,
): ScopedReport {
  const command = action === 'syncRun' ? 'sync' : action;
  if (code === null) throw new Error(`specter ${command} ended without an exit code.`);
  let doc: unknown;
  try {
    doc = JSON.parse(stdout);
  } catch {
    const reason = stderr.trim().slice(0, 500);
    throw new Error(`specter ${command} did not return scoped JSON. Check that the installed CLI supports scoped ${command}.${reason ? ' ' + reason : ''}`);
  }
  if (!selectedDocument(doc, action, selector)) {
    throw new Error(`specter ${command} did not return a scoped ${command} report matching "${selector}". Check that the installed CLI supports this action.`);
  }
  return { document: doc, exitCode: code };
}
