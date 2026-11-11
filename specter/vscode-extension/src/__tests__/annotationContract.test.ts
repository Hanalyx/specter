// @spec spec-vscode
import * as fs from 'fs';
import * as path from 'path';
import { findNearestSpecAnnotation, buildACCompletions } from '../annotations';
import type { SpecIndex } from '../types';

interface CorpusCase {
  id: string; context: string; text: string;
  expected: { records: { tag: string; line: number; raw: string[]; valid: boolean[] }[] };
}
const corpus: { cases: CorpusCase[] } = JSON.parse(fs.readFileSync(
  path.resolve(__dirname, '../../../testdata/annotation/contract.json'), 'utf8',
));
const sourceCases = corpus.cases.filter(c => c.context === 'source');
const index: SpecIndex = { specs: {
  alpha: { id: 'alpha', title: 'Alpha', tier: 1, status: 'approved', file: '/alpha.spec.yaml', coveragePct: 0,
    acs: [{ id: 'AC-02', description: 'second' }, { id: 'AC-01', description: 'first' }] },
  beta: { id: 'beta', title: 'Beta', tier: 1, status: 'approved', file: '/beta.spec.yaml', coveragePct: 0,
    acs: [{ id: 'AC-03', description: 'third' }] },
  gamma: { id: 'gamma', title: 'Gamma', tier: 1, status: 'approved', file: '/gamma.spec.yaml', coveragePct: 0,
    acs: [{ id: 'AC-04', description: 'fourth' }] },
} };
const alphaItems = [
  { label: 'AC-02', insertText: 'AC-02', detail: 'AC-02', documentation: 'second' },
  { label: 'AC-01', insertText: 'AC-01', detail: 'AC-01', documentation: 'first' },
];

// @ac AC-84
describe('[spec-vscode/AC-84] shared Source corpus projection', () => {
  it('includes every Source case from the shared corpus', () => {
    expect(sourceCases.length).toBeGreaterThan(0);
    expect(sourceCases.map(c => c.id)).toEqual(corpus.cases.filter(c => c.context === 'source').map(c => c.id));
  });
  for (const c of sourceCases) {
    for (let bound = -1; bound <= c.text.split('\n').length; bound++) {
      it(`${c.id} inclusive bound ${bound}, twice`, () => {
        const records = c.expected.records.filter(r => r.tag === 'spec' && r.line <= bound + 1);
        const selected = records[records.length - 1];
        const expected = selected?.valid[0] === true ? selected.raw[0] : null;
        const first = findNearestSpecAnnotation(c.text, bound);
        const second = findNearestSpecAnnotation(c.text, bound);
        expect(first).toBe(expected);
        expect(second).toBe(expected);
        expect(second).toBe(first);
      });
    }
  }
});

// @ac AC-85
describe('[spec-vscode/AC-85] recognized records clear scope and unrecognized lines preserve it', () => {
  const suffixes: [string, string | null][] = [
    ['# @spec beta', 'beta'], ['* @spec gamma', 'gamma'], ['// @spec INVALID', null],
    ['# @spec ', null], ['* @spec bad_id', null], ['// @spec beta.suffix', null],
    ['// @spec beta\r', null], ['x // @spec beta', 'alpha'], ['// @spec', 'alpha'],
    ['// @SPEC beta', 'alpha'], ['// @specification beta', 'alpha'], ['// @ac AC-01', 'alpha'],
    ['\u00a0# @spec beta', 'alpha'], ['#\f@spec beta', 'alpha'], ['# @spec\u00a0beta', 'alpha'],
    ['\t*\t@spec\ta--b prose', 'a--b'], ['// @spec a-', 'a-'],
  ];
  it.each(suffixes.map(([suffix, expected], i) => ({ suffix, expected, number: i + 1 })))(
    'spec suffix example $number', ({ suffix, expected }) => {
      const text = `// @spec alpha\n${suffix}`;
      expect(findNearestSpecAnnotation(text, 0)).toBe('alpha');
      expect(findNearestSpecAnnotation(text, 1)).toBe(expected);
    },
  );
  it('counts CRLF as one break and preserves scope across an AC record', () => {
    const text = '// @spec alpha\r\n# @spec beta\r\n// @ac ';
    expect([0, 1, 2].map(bound => findNearestSpecAnnotation(text, bound))).toEqual(['alpha', 'beta', 'beta']);
  });
  const boundaries: [string, string | null][] = [
    ['// @spec beta\u00a0prose', null], ['// @spec beta\fprose', null],
    ['// @spec beta\rprose', null], ['// @spec beta\tprose', 'beta'],
    ['// @spec beta prose', 'beta'], ['// @spec beta\r\n', 'beta'],
    ['\r// @spec beta', 'alpha'], ['//\r@spec beta', 'alpha'], ['// @spec\rbeta', 'alpha'],
    ['// @spec béta', null], ['// @spec beta,b', null], ['// @spec beta;b', null],
  ];
  it.each(boundaries.map(([suffix, expected], i) => ({ suffix, expected, number: i + 1 })))(
    'whole-token spacing boundary $number', ({ suffix, expected }) => {
      expect(findNearestSpecAnnotation(`// @spec alpha\n${suffix}`, 1)).toBe(expected);
    },
  );
});

// @ac AC-86
describe('[spec-vscode/AC-86] inclusive lookup and strictly preceding completion scope', () => {
  const text = '// @spec alpha\n# @spec beta\n* @spec gamma';
  it.each([[-1, null], [0, 'alpha'], [1, 'beta'], [2, 'gamma'], [99, 'gamma']] as const)(
    'lookup bound %s selects %s', (bound, expected) => {
      expect(findNearestSpecAnnotation(text, bound)).toBe(expected);
    },
  );
  const expectedItems = [[], alphaItems,
    [{ label: 'AC-03', insertText: 'AC-03', detail: 'AC-03', documentation: 'third' }],
    [{ label: 'AC-04', insertText: 'AC-04', detail: 'AC-04', documentation: 'fourth' }],
  ];
  it.each(expectedItems.map((items, cursor) => ({ items, cursor })))(
    'cursor $cursor projects preceding scope in index order', ({ items, cursor }) => {
      expect(buildACCompletions(index, text, cursor)).toEqual(items);
    },
  );
});

// @ac AC-87
describe('[spec-vscode/AC-87] no stale indexed scope fallback', () => {
  const alphaIndex: SpecIndex = { specs: { alpha: {
    ...index.specs.alpha, acs: [{ id: 'AC-01', description: 'first' }],
  } } };
  const items = [{ label: 'AC-01', insertText: 'AC-01', detail: 'AC-01', documentation: 'first' }];
  const middles = [
    { middle: '# @spec missing', expected: [] }, { middle: '* @spec INVALID', expected: [] },
    { middle: '# @spec ', expected: [] }, { middle: 'x // @spec missing', expected: items },
    { middle: '// @ac AC-02', expected: items }, { middle: '# @spec alpha', expected: items },
  ];
  it.each(middles)('middle line $middle determines scope', ({ middle, expected }) => {
    expect(buildACCompletions(alphaIndex, `// @spec alpha\n${middle}\n// @ac `, 2)).toEqual(expected);
  });
  it('lookup returns an unindexed valid ID', () => {
    expect(findNearestSpecAnnotation('# @spec missing', 0)).toBe('missing');
  });
});
