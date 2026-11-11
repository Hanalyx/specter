// @spec spec-vscode
import { buildACCompletions, findNearestSpecAnnotation } from '../annotations';
import type { SpecIndex } from '../types';

// @ac AC-87
describe('[spec-vscode/AC-87] constructor scope requires an own indexed entry', () => {
  const alpha = {
    id: 'alpha', title: 'Alpha', tier: 1, status: 'approved',
    file: '/alpha.spec.yaml', coveragePct: 0,
    acs: [{ id: 'AC-01', description: 'older alpha criterion' }],
  };
  const source = '// @spec alpha\n// @spec constructor\n// @ac ';

  it('returns no items for constructor absent from an ordinary empty index', () => {
    const emptyIndex: SpecIndex = { specs: {} };
    expect(buildACCompletions(emptyIndex, '// @spec constructor\n// @ac ', 1)).toEqual([]);
  });

  it('does not throw or revive older alpha when constructor has no own indexed entry', () => {
    const index: SpecIndex = { specs: { alpha } };
    expect(buildACCompletions(index, source, 2)).toEqual([]);
  });

  it('projects an own indexed constructor entry exactly in index order', () => {
    const index: SpecIndex = {
      specs: {
        alpha,
        constructor: {
          id: 'constructor', title: 'Constructor', tier: 1, status: 'approved',
          file: '/constructor.spec.yaml', coveragePct: 0,
          acs: [
            { id: 'AC-03', description: 'constructor third' },
            { id: 'AC-02', description: 'constructor second' },
          ],
        },
      },
    };
    expect(buildACCompletions(index, source, 2)).toEqual([
      { label: 'AC-03', insertText: 'AC-03', detail: 'AC-03', documentation: 'constructor third' },
      { label: 'AC-02', insertText: 'AC-02', detail: 'AC-02', documentation: 'constructor second' },
    ]);
  });

  it('recognizes constructor as a valid spec ID independently of index membership', () => {
    expect(findNearestSpecAnnotation('// @spec constructor', 0)).toBe('constructor');
    expect(findNearestSpecAnnotation(source, 1)).toBe('constructor');
  });
});
