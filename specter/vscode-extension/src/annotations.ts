// @spec spec-vscode

import type {
  AnnotationEvidence,
  CoverageVerdict,
  SpecIndex,
  CompletionItem,
  HoverResult,
  QuickFixResult,
  ACSuggestion,
} from './types';

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

/** Count how many leading path components two absolute paths share. */
function pathProximity(a: string, b: string): number {
  const aParts = a.split('/');
  const bParts = b.split('/');
  let common = 0;
  for (let i = 0; i < Math.min(aParts.length, bParts.length); i++) {
    if (aParts[i] === bParts[i]) common++;
    else break;
  }
  return common;
}

// ---------------------------------------------------------------------------
// AC-07: @spec completions ranked by directory proximity
// ---------------------------------------------------------------------------

/**
 * Returns completion items for every spec in the index, ranked by directory
 * proximity to `fromFile` (closer specs sort higher).
 */
export function buildSpecCompletions(index: SpecIndex, fromFile: string): CompletionItem[] {
  return Object.values(index.specs)
    .map(spec => {
      const proximity = pathProximity(fromFile, spec.file);
      return {
        label: spec.id,
        insertText: spec.id,
        detail: spec.title,
        documentation: `T${spec.tier} · ${spec.status}`,
        // Lower sortText sorts earlier; negate proximity to sort descending
        sortText: String(1000 - proximity).padStart(6, '0') + spec.id,
      };
    })
    .sort((a, b) => a.sortText!.localeCompare(b.sortText!));
}

// ---------------------------------------------------------------------------
// AC-08: findNearestSpecAnnotation helper
// ---------------------------------------------------------------------------

/** A recognized Source record of spec-annotation: its tag and the text after it. */
interface SourceRecord {
  tag: 'spec' | 'ac';
  payload: string;
}

/**
 * Recognizes a Source record at the start of one line. Spacing is ASCII
 * space/tab, and the tag must be followed by one of them.
 */
function sourceRecord(line: string): SourceRecord | null {
  const marker = line.match(/^[ \t]*(?:\/\/|#|\*)[ \t]*@(spec|ac)[ \t]/);
  if (!marker) return null;
  return { tag: marker[1] as SourceRecord['tag'], payload: line.slice(marker[0].length) };
}

/**
 * The spec ID a recognized @spec record selects, or null when its candidate
 * is empty or invalid. Only the first candidate counts.
 */
function selectedSpecID(payload: string): string | null {
  const candidate = payload.replace(/^[ \t]+/, '').split(/[ \t]/)[0];
  // Validate the complete candidate without salvaging a valid substring.
  const valid = candidate.match(/^[a-z][a-z0-9-]*$/);
  return valid && valid[0] === candidate ? candidate : null;
}

/** Every valid criterion ID of a recognized @ac record, in order. */
function validACIDs(payload: string): string[] {
  return payload.split(/[ \t,;]+/).filter(token => /^AC-[0-9]{2,}$/.test(token));
}

/**
 * Walks backwards from the inclusive zero-based `line` bound. The closest
 * recognized Source @spec record sets scope; an empty or invalid ID clears it.
 * This projects spec-annotation's Source grammar without language lexing:
 * spacing is ASCII space/tab, and only LF or CRLF ends a line (bare CR is payload).
 */
export function findNearestSpecAnnotation(content: string, line: number): string | null {
  const lines = content.split(/\r?\n/);
  for (let i = Math.min(line, lines.length - 1); i >= 0; i--) {
    const record = sourceRecord(lines[i]);
    if (record?.tag === 'spec') return selectedSpecID(record.payload);
  }
  return null;
}

// ---------------------------------------------------------------------------
// C-38: which spec and criteria a test file references, as coverage decides it
// ---------------------------------------------------------------------------

/** The multi-line string literals that can be open at the end of a line. */
interface StringState {
  backtick: boolean;
  tripleDouble: boolean;
  tripleSingle: boolean;
}

/**
 * Advances the multi-line string state over one line that is not a comment
 * line. It mirrors `updateMultilineStringState` of the CLI's coverage
 * (spec-coverage C-11): a backtick string and a triple-quoted string can
 * stay open across lines, a one-line string cannot, and `//` or `#` outside
 * a string ends the scan.
 */
function advanceStringState(line: string, state: StringState): StringState {
  let { backtick, tripleDouble, tripleSingle } = state;
  let quote = '';
  for (let i = 0; i < line.length; ) {
    const c = line[i];
    const triple = line.slice(i, i + 3);
    if (backtick || quote) {
      if (c === '\\' && i + 1 < line.length) {
        i += 2;
        continue;
      }
      if (backtick && c === '`') backtick = false;
      else if (c === quote) quote = '';
      i++;
    } else if (tripleDouble || tripleSingle) {
      if (triple === (tripleDouble ? '"""' : "'''")) {
        tripleDouble = tripleSingle = false;
        i += 3;
      } else {
        i++;
      }
    } else if (line.startsWith('//', i) || c === '#') {
      break;
    } else if (triple === '"""' || triple === "'''") {
      tripleDouble = c === '"';
      tripleSingle = c === "'";
      i += 3;
    } else {
      if (c === '`') backtick = true;
      else if (c === '"' || c === "'") quote = c;
      i++;
    }
  }
  return { backtick, tripleDouble, tripleSingle };
}

/** The characters Go's `strings.TrimSpace` removes, which decide a comment line. */
const LEADING_SPACE = /^[\t\n\v\f\r \u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]*/;

/**
 * The annotations of one test file, attributed as the CLI's coverage
 * attributes them (spec-coverage C-01, C-02 and C-11). It mirrors
 * `ExtractAnnotations`: a line that starts inside a multi-line string is not
 * a comment line and changes nothing; a recognized @spec selects its valid
 * ID or, when the candidate is empty or invalid, clears the selection; and
 * every valid ID of a recognized @ac record counts for the selected spec.
 *
 * This is the file's own association from its first line down. The
 * nearest-spec lookup above serves the cursor and can disagree with it.
 */
export function extractAnnotationEvidence(content: string, file: string): AnnotationEvidence[] {
  const bySpec = new Map<string, Set<string>>();
  let activeSpec: string | null = null;
  let strings: StringState = { backtick: false, tripleDouble: false, tripleSingle: false };

  const lines = content.split('\n');
  lines.forEach((line, i) => {
    const inString = strings.backtick || strings.tripleDouble || strings.tripleSingle;
    const isCommentLine = !inString && /^(?:\/\/|#|\*)/.test(line.replace(LEADING_SPACE, ''));
    if (!isCommentLine) {
      strings = advanceStringState(line, strings);
      return;
    }
    // CRLF ends a line, and a bare CR on the last line is payload.
    const record = sourceRecord(i < lines.length - 1 ? line.replace(/\r$/, '') : line);
    if (record?.tag === 'spec') {
      activeSpec = selectedSpecID(record.payload);
      if (activeSpec !== null && !bySpec.has(activeSpec)) bySpec.set(activeSpec, new Set());
    } else if (record?.tag === 'ac' && activeSpec !== null) {
      for (const acID of validACIDs(record.payload)) bySpec.get(activeSpec)?.add(acID);
    }
  });

  return Array.from(bySpec, ([specID, acIDs]) => ({ file, specID, acIDs: Array.from(acIDs) }));
}

// ---------------------------------------------------------------------------
// AC-08: @ac completions scoped to the nearest @spec annotation
// ---------------------------------------------------------------------------

/**
 * Returns completion items for AC IDs from the spec referenced by the
 * nearest `@spec` annotation above `cursorLine`.
 */
export function buildACCompletions(
  index: SpecIndex,
  fileContent: string,
  cursorLine: number,
): CompletionItem[] {
  const specID = findNearestSpecAnnotation(fileContent, cursorLine - 1);
  if (!specID) return [];
  if (!Object.prototype.hasOwnProperty.call(index.specs, specID)) return [];

  const spec = index.specs[specID];
  if (!spec) return [];

  return spec.acs.map(ac => ({
    label: ac.id,
    insertText: ac.id,
    detail: ac.id,
    documentation: ac.description,
  }));
}

// ---------------------------------------------------------------------------
// AC-09: Hover on @ac shows description, coverage status, other files
// ---------------------------------------------------------------------------

export interface AnnotationHoverContext {
  /** Read from the owning folder's report, never from `coveredByFiles` (C-38). */
  verdict: CoverageVerdict;
  /** The peer files to cite, in order. The hovered file is not among them. */
  coveredByFiles: string[];
}

/**
 * Builds a hover card for `// @ac <acID>` in a test file, showing:
 *   • Full AC description
 *   • The verdict it is given: covered, uncovered or not measured
 *   • For a covered AC, the other test files that also cover it
 */
export function buildAnnotationHover(
  index: SpecIndex,
  specID: string,
  acID: string,
  ctx: AnnotationHoverContext,
): HoverResult {
  if (!Object.prototype.hasOwnProperty.call(index.specs, specID)) return { contents: '' };

  const spec = index.specs[specID];
  if (!spec) return { contents: '' };

  const ac = spec.acs.find(a => a.id === acID);
  if (!ac) return { contents: '' };

  const lines: string[] = [
    `**${acID}** — ${ac.description}`,
    '',
    `Status: **${ctx.verdict}**`,
  ];

  // v0.7.0+ metadata. Shown only when the underlying spec declared them.
  if (ac.approvalGate) {
    const dateSuffix = ac.approvalDate ? ` (approved ${ac.approvalDate})` : ' (pending approval)';
    lines.push('', `🔒 Requires human approval${dateSuffix}`);
  }
  if (ac.notes) {
    lines.push('', `_${ac.notes}_`);
  }

  // C-38: an uncovered or unmeasured criterion shows no peer list. The
  // verdict is the current report's, and the files can come from older
  // evidence, so this check is the one that decides.
  if (ctx.verdict === 'covered' && ctx.coveredByFiles.length > 0) {
    lines.push('', 'Also covered by:');
    for (const f of ctx.coveredByFiles) {
      lines.push(`  - ${f}`);
    }
  }

  return { contents: lines.join('\n') };
}

// ---------------------------------------------------------------------------
// AC-15: Quick-fix — insert @spec + @ac snippet above unannotated function
// ---------------------------------------------------------------------------

export interface QuickFixOptions {
  specID: string;
  functionLine: number;
}

/**
 * Builds the quick-fix edit that inserts `// @spec <id>` and
 * `// @ac AC-` (with a snippet tab stop at the AC ID position)
 * above the unannotated function.
 */
export function buildQuickFix(opts: QuickFixOptions): QuickFixResult {
  const text = `// @spec ${opts.specID}\n// @ac AC-\${1:??}\n`;
  return {
    insertLine: opts.functionLine,
    text,
    isSnippet: true,
  };
}

// ---------------------------------------------------------------------------
// AC-21: tf-idf AC suggestion — offline, no LM call
// ---------------------------------------------------------------------------

const STOP_WORDS = new Set([
  'the', 'a', 'an', 'is', 'are', 'was', 'were', 'be', 'been', 'being',
  'have', 'has', 'had', 'do', 'does', 'did', 'will', 'would', 'shall',
  'should', 'may', 'might', 'can', 'could', 'to', 'of', 'in', 'for',
  'on', 'with', 'at', 'by', 'from', 'and', 'or', 'not', 'no', 'that',
  'this', 'it', 'its', 'if', 'else', 'while', 'return', 'returns',
  'function', 'const', 'let', 'var', 'class', 'import', 'export',
  'test', 'it', 'describe', 'expect', 'result', 'results', 'when',
  'then', 'given', 'should', 'assert', 'new', 'null', 'undefined',
  'true', 'false', 'type', 'interface', 'any', 'void', 'string', 'number',
]);

/**
 * Splits text into lowercase tokens by splitting on non-word characters and
 * camelCase boundaries, then removes stop words and tokens shorter than 3 chars.
 */
function tokenize(text: string): string[] {
  // Split camelCase: insertTextHere → insert Text Here
  const withSpaces = text.replace(/([a-z])([A-Z])/g, '$1 $2');
  const words = withSpaces.toLowerCase().split(/[^a-z0-9]+/);
  return words.filter(w => w.length >= 3 && !STOP_WORDS.has(w));
}

/** Returns the count of tokens shared between two arrays (multiset intersection). */
function overlapScore(aTokens: string[], bTokens: string[]): number {
  const bSet = new Map<string, number>();
  for (const t of bTokens) bSet.set(t, (bSet.get(t) ?? 0) + 1);

  let score = 0;
  for (const t of aTokens) {
    const count = bSet.get(t) ?? 0;
    if (count > 0) {
      score++;
      bSet.set(t, count - 1);
    }
  }
  return score;
}

/**
 * AC-21 — Scores every AC in the index against the function body using a
 * simple tf-idf-inspired token overlap heuristic.  Returns the top-2
 * suggestions with score > 0, ranked highest-first.
 *
 * Entirely synchronous — no network or LM API call.
 */
export function suggestACsForFunction(index: SpecIndex, functionBody: string): ACSuggestion[] {
  const bodyTokens = tokenize(functionBody);
  if (bodyTokens.length === 0) return [];

  const candidates: ACSuggestion[] = [];

  for (const spec of Object.values(index.specs)) {
    for (const ac of spec.acs) {
      const acTokens = tokenize(ac.description);
      const score = overlapScore(bodyTokens, acTokens);
      if (score > 0) {
        candidates.push({ specID: spec.id, acID: ac.id, description: ac.description, score });
      }
    }
  }

  return candidates
    .sort((a, b) => b.score - a.score)
    .slice(0, 2);
}
