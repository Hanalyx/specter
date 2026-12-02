// @spec spec-vscode
// @ac AC-116
import * as fs from 'fs';
import * as path from 'path';
import * as ts from 'typescript';
import { SpecterClient } from '../client';

type Fields = Record<string, unknown>;
const capture = fs.readFileSync(path.join(__dirname, 'fixtures/coverage-criterion-rows.json'), 'utf8');
let stdout: string;

jest.mock('child_process', () => ({
  execFile: (_file: string, args: string[], _opts: unknown,
    callback: (error: Error, stdout: string, stderr: string) => void) => {
    expect(args).toEqual(expect.arrayContaining(['coverage', '--json']));
    process.nextTick(() => callback(Object.assign(new Error('threshold'), { code: 1 }), stdout, ''));
    return { exitCode: 1, kill: jest.fn() };
  },
}));

// Observe the same decoded names readers get. Types must declare the fields at
// those names, whether the client retains or converts a given wire key.
function decodedKey(row: Fields, wireKey: string): string {
  const names: Record<string, string[]> = {
    ac_id: ['ac_id', 'acID', 'acId'],
    result_status: ['result_status', 'resultStatus'],
  };
  const present = (names[wireKey] ?? [wireKey]).filter(k => Object.prototype.hasOwnProperty.call(row, k));
  expect(present).toHaveLength(1);
  return present[0];
}

async function readRows(document: string): Promise<Fields[]> {
  stdout = document;
  const client = new SpecterClient({ binaryPath: 'specter', manifestPath: '/ws/specter.yaml', workspaceFolder: '/ws' });
  try {
    const report = await client.coverage();
    expect(report.entries).toHaveLength(1);
    const entry = report.entries[0] as unknown as Fields;
    expect(Array.isArray(entry.criteria)).toBe(true);
    return entry.criteria as Fields[];
  } finally {
    client.dispose();
  }
}

describe('[spec-vscode/AC-116] coverage criterion rows', () => {
  it.each([false, true])('reads the recorded wire values, extra field = %s', async extra => {
    const doc = JSON.parse(capture);
    const wire: Fields[] = doc.entries[0].criteria;
    if (extra) for (const row of wire) row.future_field = 42;
    const rows = await readRows(JSON.stringify(doc));
    expect(rows).toHaveLength(3);
    for (const [i, row] of rows.entries()) {
      for (const key of ['ac_id', 'status', 'result_status', 'files']) {
        expect(row[decodedKey(row, key)]).toEqual(wire[i][key]);
      }
    }
  });

  it('declares the required fields and their types at the reader boundary', async () => {
    const [sample] = await readRows(capture);
    const typesPath = path.resolve(__dirname, '../types.ts');
    const program = ts.createProgram([typesPath], { strict: true, skipLibCheck: true, noEmit: true });
    const checker = program.getTypeChecker();
    const source = program.getSourceFile(typesPath)!;
    const exported = checker.getExportsOfModule(checker.getSymbolAtLocation(source)!);
    const report = checker.getDeclaredTypeOfSymbol(exported.find(sym => sym.name === 'CoverageReport')!);

    function required(type: ts.Type, key: string): ts.Type {
      const symbol = checker.getPropertyOfType(type, key);
      if (!symbol || symbol.flags & ts.SymbolFlags.Optional) {
        throw new Error(`${checker.typeToString(type)} must declare required property ${key}`);
      }
      return checker.getTypeOfSymbolAtLocation(symbol, source);
    }
    function element(type: ts.Type): ts.Type {
      expect(checker.isArrayType(type)).toBe(true);
      return checker.getIndexTypeOfType(type, ts.IndexKind.Number)!;
    }

    const entry = element(required(report, 'entries'));
    const row = element(required(entry, 'criteria'));
    expect(checker.typeToString(required(row, decodedKey(sample, 'ac_id')))).toBe('string');
    expect(checker.typeToString(element(required(row, 'files')))).toBe('string');
    const status = required(row, 'status');
    expect(status.isUnion() && status.types.map(t => t.isStringLiteral() ? t.value : checker.typeToString(t)).sort())
      .toEqual(['covered', 'no_test', 'uncovered']);
    const result = required(row, decodedKey(sample, 'result_status'));
    expect(result.isUnion()).toBe(true);
    const members = result.isUnion() ? result.types : [];
    expect(members.some(t => t.flags & ts.TypeFlags.Null)).toBe(true);
    expect(members.every(t => t.flags & (ts.TypeFlags.Null | ts.TypeFlags.String | ts.TypeFlags.StringLiteral))).toBe(true);
    for (const value of ['passed', 'skipped', 'failed', 'errored']) {
      expect(checker.isTypeAssignableTo(checker.getStringLiteralType(value), result)).toBe(true);
    }
  });
});
