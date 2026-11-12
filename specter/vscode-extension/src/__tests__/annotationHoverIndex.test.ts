// @spec spec-vscode
import * as path from 'path';
import { buildACCompletions, buildAnnotationHover, findNearestSpecAnnotation } from '../annotations';
import { resolveCoveringFiles } from '../coverage';
import type { HoverResult, SpecIndex, SpecEntry, CoverageReport } from '../types';

const description = 'The full description stays intact.';
const uncovered = '**AC-01** \u2014 The full description stays intact.\n\nStatus: **uncovered**';
const covered = '**AC-01** \u2014 The full description stays intact.\n\nStatus: **covered**\n\nAlso covered by:\n  - /tests/one.test.ts\n  - /tests/two.test.ts';
const composed = '**AC-01** \u2014 The full description stays intact.\n\nStatus: **covered**\n\nAlso covered by:\n  - /tests/other.test.ts';
const fileLists = [[], ['/tests/one.test.ts', '/tests/two.test.ts']];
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
    expect(() => { result = buildAnnotationHover(index, id, 'AC-01', { coveredByFiles: [] }); }).not.toThrow();
    expect(result).toEqual({ contents: '' });
  });
  it.each(['constructor', 'missing'])('inherited complete entry %s', id => {
    const index = inheritedIndex(id);
    expect(Object.prototype.hasOwnProperty.call(index.specs, id)).toBe(false);
    let result: HoverResult | undefined;
    expect(() => { result = buildAnnotationHover(index, id, 'AC-01', { coveredByFiles: [] }); }).not.toThrow();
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
    it(`${id} uncovered hover`, () => {
      expect(buildAnnotationHover(ownIndex, id, 'AC-01', { coveredByFiles: [] })).toEqual({ contents: uncovered });
    });
    it(`${id} covered hover`, () => {
      expect(buildAnnotationHover(ownIndex, id, 'AC-01', { coveredByFiles: fileLists[1] })).toEqual({ contents: covered });
    });
    it.each(fileLists.map((files, count) => ({ files, count })))(`${id} missing AC file list $count`, ({ files }) => {
      expect(buildAnnotationHover(ownIndex, id, 'AC-02', { coveredByFiles: files })).toEqual({ contents: '' });
    });
    it(`${id} completion retains the full criterion`, () => {
      expect(buildACCompletions(ownIndex, `// @spec ${id}\n// @ac `, 1)).toEqual(completion);
    });
  }
});

// @ac AC-90
describe('spec-vscode/AC-90/document-hover-composition', () => {
  const document = '// @spec alpha\n// @spec constructor\n// @ac AC-01';
  const report: CoverageReport = {
    entries: [{ specID: 'constructor', tier: 1, totalACs: 1, coveredACs: ['AC-01'], uncoveredACs: [],
      coveragePct: 100, threshold: 100, passesThreshold: true,
      testFiles: ['/tests/current.test.ts', '/tests/other.test.ts'] }],
    summary: { totalSpecs: 1, passing: 1, failing: 0, fullyCovered: 1, partiallyCovered: 0, uncovered: 0 },
  };
  it('absent constructor stays empty despite coverage and older alpha', () => {
    const selected = findNearestSpecAnnotation(document, 2);
    expect(selected).toBe('constructor');
    const files = resolveCoveringFiles(report, selected!, 'AC-01', '/tests/current.test.ts', path.resolve);
    expect(files).toEqual(['/tests/other.test.ts']);
    const index: SpecIndex = { specs: { alpha: entry('alpha') } };
    let result: HoverResult | undefined;
    expect(() => { result = buildAnnotationHover(index, selected!, 'AC-01', { coveredByFiles: files }); }).not.toThrow();
    expect(result).toEqual({ contents: '' });
  });
  it('own constructor preserves resolved covering files', () => {
    const selected = findNearestSpecAnnotation(document, 2);
    expect(selected).toBe('constructor');
    const files = resolveCoveringFiles(report, selected!, 'AC-01', '/tests/current.test.ts', path.resolve);
    expect(files).toEqual(['/tests/other.test.ts']);
    expect(buildAnnotationHover(ownIndex, selected!, 'AC-01', { coveredByFiles: files })).toEqual({ contents: composed });
  });
  it.each(['toString', '__proto__'])('invalid nearest ID %s clears older scope', id => {
    expect(findNearestSpecAnnotation(document.replace('constructor', id), 2)).toBeNull();
  });
});
