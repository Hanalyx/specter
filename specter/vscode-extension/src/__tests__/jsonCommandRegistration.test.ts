// @spec spec-vscode
// @ac AC-117
import * as fs from 'fs';
import * as os from 'os';
import * as path from 'path';
import * as vm from 'vm';
import * as ts from 'typescript';

const root = path.resolve(__dirname, '../..');
const clientPath = path.join(root, 'src/client.ts');
const source = fs.readFileSync(clientPath, 'utf8');

function parse(text: string): ts.SourceFile {
  return ts.createSourceFile(clientPath, text, ts.ScriptTarget.Latest, true);
}

function walk(node: ts.Node, visit: (child: ts.Node) => void): void {
  visit(node);
  ts.forEachChild(node, child => walk(child, visit));
}

function commandTable(file: ts.SourceFile): ts.ObjectLiteralExpression {
  let table: ts.ObjectLiteralExpression | undefined;
  walk(file, node => {
    if (!ts.isVariableDeclaration(node) || node.name.getText() !== 'ARRAY_FIELDS') return;
    let value = node.initializer;
    while (value && (ts.isAsExpression(value) || ts.isSatisfiesExpression(value) || ts.isParenthesizedExpression(value))) {
      value = value.expression;
    }
    if (value && ts.isObjectLiteralExpression(value)) table = value;
  });
  if (!table) throw new Error('ARRAY_FIELDS object literal missing from client.ts');
  return table;
}

function invocations(file: ts.SourceFile) {
  const calls: { command: string; readers: string[] }[] = [];
  walk(file, call => {
    if (!ts.isCallExpression(call) || !ts.isPropertyAccessExpression(call.expression)) return;
    if (!['run', 'runAllowingNonZero'].includes(call.expression.name.text)) return;
    for (const argv of call.arguments) {
      if (!ts.isArrayLiteralExpression(argv)) continue;
      if (!argv.elements.some(arg => ts.isStringLiteralLike(arg) && arg.text === '--json')) continue;
      const command = argv.elements[0];
      if (!ts.isStringLiteralLike(command)) throw new Error('expected a literal JSON command: ' + argv.getText());
      // Inspect only the handler attached to this invocation. A matching reader
      // in another command must not satisfy this assertion.
      const then = call.parent;
      if (!ts.isPropertyAccessExpression(then) || then.name.text !== 'then' || !ts.isCallExpression(then.parent)) {
        throw new Error('expected a result handler for ' + command.text);
      }
      const readers: string[] = [];
      walk(then.parent.arguments[0], node => {
        if (ts.isCallExpression(node) && ts.isIdentifier(node.expression) && node.expression.text === 'jsonDocumentFrom') {
          const name = node.arguments[0];
          if (ts.isStringLiteralLike(name)) readers.push(name.text);
        }
      });
      calls.push({ command: command.text, readers });
    }
  });
  return calls;
}

function registeredNames(file: ts.SourceFile): string[] {
  return commandTable(file).properties.map(entry => {
    if (!ts.isPropertyAssignment(entry) || !(ts.isIdentifier(entry.name) || ts.isStringLiteralLike(entry.name))) {
      throw new Error('expected a named JSON command registration: ' + entry.getText());
    }
    return entry.name.text;
  }).sort();
}

function projectDiagnostics(dir: string): string[] {
  const config = ts.readConfigFile(path.join(dir, 'tsconfig.json'), ts.sys.readFile);
  const project = ts.parseJsonConfigFileContent(config.config, ts.sys, dir);
  const program = ts.createProgram(project.fileNames, { ...project.options, noEmit: true });
  const diagnostics = [...project.errors, ...ts.getPreEmitDiagnostics(program)];
  return diagnostics.map(d => path.basename(d.file?.fileName ?? '') + ': ' + ts.flattenDiagnosticMessageText(d.messageText, '\n'));
}

// Expose the private reader only in this transpiled copy. Each probe receives
// its own table and executes the production reader on the same wire document.
function probe(register: boolean): unknown {
  const trailer = (register ? "Object.assign(ARRAY_FIELDS, { probe: [] });" : '') +
    '\nmodule.exports = jsonDocumentFrom("probe", \'{"label":"sample"}\');';
  const js = ts.transpileModule(source + '\n' + trailer, {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2020 },
  }).outputText;
  const mod = { exports: {} };
  vm.runInNewContext(js, { module: mod, exports: mod.exports, require });
  return mod.exports;
}

describe('[spec-vscode/AC-117] JSON command registration', () => {
  it('registers each invoked JSON command and dispatches its stdout to that reader', () => {
    const file = parse(source);
    const calls = invocations(file);
    const names = [...new Set(calls.map(call => call.command))].sort();
    expect(names).toEqual(expect.arrayContaining(['parse', 'check', 'coverage']));
    expect(registeredNames(file)).toEqual(names);
    for (const call of calls) expect(call.readers).toEqual([call.command]);
  });

  it('ignores a comment that looks like another JSON invocation', () => {
    const comment = "// this.run(['diff', '--json'], signal).then(({ stdout }) => jsonDocumentFrom('diff', stdout));";
    expect(invocations(parse(comment + '\n' + source))).toEqual(invocations(parse(source)));
  });

  it('type-checks the intact project but reports the missing coverage registration in a temporary copy', () => {
    const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'specter-command-table-'));
    try {
      fs.copyFileSync(path.join(root, 'tsconfig.json'), path.join(dir, 'tsconfig.json'));
      fs.cpSync(path.join(root, 'src'), path.join(dir, 'src'), { recursive: true });
      fs.symlinkSync(path.join(root, 'node_modules'), path.join(dir, 'node_modules'), 'junction');
      expect(projectDiagnostics(dir)).toEqual([]);
      const entry = commandTable(parse(source)).properties.find(p => p.name?.getText() === 'coverage' ||
        (p.name && ts.isStringLiteralLike(p.name) && p.name.text === 'coverage'));
      if (!entry) throw new Error('missing positive control: coverage registration');
      const incomplete = source.slice(0, entry.getFullStart()) + source.slice(entry.end).replace(/^\s*,/, '');
      fs.writeFileSync(path.join(dir, 'src/client.ts'), incomplete);
      const errors = projectDiagnostics(dir);
      expect(errors).toEqual(expect.arrayContaining([expect.stringMatching(/^client\.ts:.*\bcoverage\b.*missing/is)]));
    } finally {
      fs.rmSync(dir, { recursive: true, force: true });
    }
  });

  it('rejects an unregistered command by name', () => {
    expect(() => probe(false)).toThrow(/^Unregistered JSON command: probe$/);
  });

  it('returns the document for an explicit empty registration', () => {
    expect(probe(true)).toEqual({ label: 'sample' });
  });
});
