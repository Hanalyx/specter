// @spec spec-vscode
import { measuredCriteria } from './fixtures/measuredCriteria';
import * as path from 'path';
import { buildACCompletions, buildAnnotationHover, findNearestSpecAnnotation } from '../annotations';
import { resolveCoveringFiles } from '../coverage';
import type { HoverResult, SpecIndex, SpecEntry, CoverageReport, SpecCoverageEntry } from '../types';

// The helper inputs of spec-vscode 10.0.0 (C-38), as HOVER-INTERFACE.md states
// them. The verdict is supplied on its own and is never inferred from the
// file list. The peer evidence is one record per file and spec, as the CLI's
// coverage attributes annotations.
//
// The helpers are called through these two signatures. The casts keep this
// file compiling whatever the helpers declare, so a helper that does not
// take these inputs fails the assertions below and not the type check.
type Verdict = 'covered' | 'uncovered' | 'not measured';
interface HoverInput { verdict: Verdict; coveredByFiles: string[] }
interface PeerReference { file: string; specID: string; acIDs: string[] }
const annotationHover = buildAnnotationHover as unknown as (
  index: SpecIndex, specID: string, acID: string, ctx: HoverInput,
) => HoverResult;
const coveringFiles = resolveCoveringFiles as unknown as (
  report: CoverageReport | null, evidence: PeerReference[], specID: string, acID: string,
  currentFile: string, normalize?: (p: string) => string,
) => string[];

const description = 'The full description stays intact.';
const uncovered = '**AC-01** — The full description stays intact.\n\nStatus: **uncovered**';
const covered = '**AC-01** — The full description stays intact.\n\nStatus: **covered**\n\nAlso covered by:\n  - /tests/one.test.ts\n  - /tests/two.test.ts';
const coveredAlone = '**AC-01** — The full description stays intact.\n\nStatus: **covered**';
const notMeasured = '**AC-01** — The full description stays intact.\n\nStatus: **not measured**';
const composed = '**AC-01** — The full description stays intact.\n\nStatus: **covered**\n\nAlso covered by:\n  - /tests/other.test.ts';
const peerPaths = ['/tests/one.test.ts', '/tests/two.test.ts'];
// AC-89's four calls, each with the exact contents it must give.
const hoverCalls: Array<{ name: string; input: HoverInput; contents: string }> = [
  { name: 'uncovered', input: { verdict: 'uncovered', coveredByFiles: [] }, contents: uncovered },
  { name: 'covered with two peers', input: { verdict: 'covered', coveredByFiles: peerPaths }, contents: covered },
  { name: 'covered with no peer', input: { verdict: 'covered', coveredByFiles: [] }, contents: coveredAlone },
  { name: 'not measured', input: { verdict: 'not measured', coveredByFiles: [] }, contents: notMeasured },
];
const completion = [{ label: 'AC-01', insertText: 'AC-01', detail: 'AC-01', documentation: description }];
const entry = (id: string): SpecEntry => ({
  id, title: id, tier: 1, status: 'approved', file: `/${id}.spec.yaml`, coveragePct: 0,
  acs: [{ id: 'AC-01', description }],
});
const ownIndex: SpecIndex = { specs: { alpha: entry('alpha'), constructor: entry('constructor') } };
const inheritedIndex = (id: string): SpecIndex => ({ specs: Object.create({
  [id]: { ...entry(id), acs: [{ id: 'AC-01', description: 'inherited criterion' }] },
}) });

// @ac AC-88
describe('spec-vscode/AC-88/absent-own-entry', () => {
  it.each(['constructor', 'toString', '__proto__', 'missing'])('empty index %s', id => {
    const index: SpecIndex = { specs: {} };
    expect(Object.getPrototypeOf(index.specs)).toBe(Object.prototype);
    expect(Object.prototype.hasOwnProperty.call(index.specs, id)).toBe(false);
    let result: HoverResult | undefined;
    expect(() => { result = annotationHover(index, id, 'AC-01', { verdict: 'uncovered', coveredByFiles: [] }); }).not.toThrow();
    expect(result).toEqual({ contents: '' });
  });
  it.each(['constructor', 'missing'])('inherited complete entry %s', id => {
    const index = inheritedIndex(id);
    expect(Object.prototype.hasOwnProperty.call(index.specs, id)).toBe(false);
    let result: HoverResult | undefined;
    expect(() => { result = annotationHover(index, id, 'AC-01', { verdict: 'uncovered', coveredByFiles: [] }); }).not.toThrow();
    expect(result).toEqual({ contents: '' });
  });
  it('empty index completion excludes constructor', () => {
    expect(buildACCompletions({ specs: {} }, '// @spec constructor\n// @ac ', 1)).toEqual([]);
  });
  it('inherited constructor completion is empty', () => {
    const index = inheritedIndex('constructor');
    expect(Object.prototype.hasOwnProperty.call(index.specs, 'constructor')).toBe(false);
    expect(buildACCompletions(index, '// @spec constructor\n// @ac ', 1)).toEqual([]);
  });
});

// @ac AC-89
describe('spec-vscode/AC-89/own-entry-output', () => {
  for (const id of ['constructor', 'alpha']) {
    it.each(hoverCalls)(`${id} $name hover`, ({ input, contents }) => {
      expect(annotationHover(ownIndex, id, 'AC-01', input)).toEqual({ contents });
    });
    it.each(hoverCalls)(`${id} missing AC with $name`, ({ input }) => {
      expect(annotationHover(ownIndex, id, 'AC-02', input)).toEqual({ contents: '' });
    });
    it(`${id} completion retains the full criterion`, () => {
      expect(buildACCompletions(ownIndex, `// @spec ${id}\n// @ac `, 1)).toEqual(completion);
    });
  }
  it.each(hoverCalls)('constructor and alpha give the same $name hover', ({ input }) => {
    expect(annotationHover(ownIndex, 'constructor', 'AC-01', input))
      .toEqual(annotationHover(ownIndex, 'alpha', 'AC-01', input));
  });
});

// @ac AC-90
describe('spec-vscode/AC-90/document-hover-composition', () => {
  const document = '// @spec alpha\n// @spec constructor\n// @ac AC-01';
  const constructorEntry: SpecCoverageEntry = {
    ...measuredCriteria(['AC-01'], [], ['/tests/current.test.ts', '/tests/other.test.ts']),
    specID: 'constructor', tier: 1, totalACs: 1, coveredACs: ['AC-01'], uncoveredACs: [],
    coveragePct: 100, threshold: 100, passesThreshold: true,
    testFiles: ['/tests/current.test.ts', '/tests/other.test.ts'],
  };
  const report: CoverageReport = {
    entries: [constructorEntry],
    summary: { totalSpecs: 1, passing: 1, failing: 0, fullyCovered: 1, partiallyCovered: 0, uncovered: 0 },
  };
  // /tests/other.test.ts holds `// @spec constructor` then `// @ac AC-01`.
  // /tests/current.test.ts holds the document above.
  const evidence: PeerReference[] = [
    { file: '/tests/other.test.ts', specID: 'constructor', acIDs: ['AC-01'] },
    { file: '/tests/current.test.ts', specID: 'alpha', acIDs: [] },
    { file: '/tests/current.test.ts', specID: 'constructor', acIDs: ['AC-01'] },
  ];
  // The verdict, read from the same report entry.
  const verdictOf = (e: SpecCoverageEntry, acID: string): Verdict => {
    if ((e.coveredACs ?? []).includes(acID)) return 'covered';
    if ((e.uncoveredACs ?? []).includes(acID)) return 'uncovered';
    return 'not measured';
  };
  it('absent constructor stays empty despite coverage and older alpha', () => {
    const selected = findNearestSpecAnnotation(document, 2);
    expect(selected).toBe('constructor');
    const files = coveringFiles(report, evidence, selected!, 'AC-01', '/tests/current.test.ts', path.resolve);
    expect(files).toEqual(['/tests/other.test.ts']);
    const verdict = verdictOf(constructorEntry, 'AC-01');
    expect(verdict).toBe('covered');
    const index: SpecIndex = { specs: { alpha: entry('alpha') } };
    let result: HoverResult | undefined;
    expect(() => { result = annotationHover(index, selected!, 'AC-01', { verdict, coveredByFiles: files }); }).not.toThrow();
    expect(result).toEqual({ contents: '' });
  });
  it('own constructor preserves resolved covering files', () => {
    const selected = findNearestSpecAnnotation(document, 2);
    expect(selected).toBe('constructor');
    const files = coveringFiles(report, evidence, selected!, 'AC-01', '/tests/current.test.ts', path.resolve);
    expect(files).toEqual(['/tests/other.test.ts']);
    const verdict = verdictOf(constructorEntry, 'AC-01');
    expect(verdict).toBe('covered');
    expect(annotationHover(ownIndex, selected!, 'AC-01', { verdict, coveredByFiles: files })).toEqual({ contents: composed });
  });
  it.each(['toString', '__proto__'])('invalid nearest ID %s clears older scope', id => {
    expect(findNearestSpecAnnotation(document.replace('constructor', id), 2)).toBeNull();
  });
});
