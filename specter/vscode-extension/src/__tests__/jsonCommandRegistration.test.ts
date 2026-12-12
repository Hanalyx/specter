// @spec spec-vscode
// @ac AC-117
import * as fs from 'fs';
import * as os from 'os';
import * as path from 'path';
import * as vm from 'vm';
import * as ts from 'typescript';
import type { SpecterClient } from '../client';
import { jsonCommandSites } from './jsonCommandSites';

// These two controls compile several client variants. Give them time to finish
// when the full suite shares CPU with another build.
const compilerControlTimeoutMs = 15_000;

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
// Client imports are resolved relative to client.ts by the real extension host.
function clientRequire(id: string): unknown {
  return id.startsWith('./') ? require(path.resolve(root, 'src', id)) : require(id);
}

function probe(register: boolean): unknown {
  const trailer = (register ? "Object.assign(ARRAY_FIELDS, { probe: [] });" : '') +
    '\nmodule.exports = jsonDocumentFrom("probe", \'{"label":"sample"}\');';
  const js = ts.transpileModule(source + '\n' + trailer, {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2020 },
  }).outputText;
  const mod = { exports: {} };
  vm.runInNewContext(js, { module: mod, exports: mod.exports, require: clientRequire });
  return mod.exports;
}

function registration(text: string): string[] {
  const file = parse(text);
  const { method, commands } = jsonCommandSites(file);
  const readers: ts.CallExpression[] = [];
  walk(method, node => {
    if (ts.isCallExpression(node) && node.expression.getText() === 'jsonDocumentFrom') readers.push(node);
  });
  if (readers.length !== 1 || readers[0].arguments[0]?.getText() !== method.parameters[0].name.getText()) {
    throw new Error('reader command differs from invocation parameter');
  }
  expect(commands).toEqual(expect.arrayContaining(['parse', 'check', 'coverage']));
  expect(commands).toEqual(registeredNames(file));
  return commands;
}

function checkMethod(text: string): ts.MethodDeclaration {
  let found: ts.MethodDeclaration | undefined;
  walk(parse(text), node => {
    if (ts.isMethodDeclaration(node) && node.name.getText() === 'check') found = node;
  });
  if (!found?.body) throw new Error('missing check method');
  return found;
}

// Keep the two controls on the very same source. Only the body of check or
// the added fourth method differs. Neither control writes to the real client.
function checkVariant(awaited: boolean): string {
  const method = checkMethod(source);
  const helper = jsonCommandSites(parse(source)).method.name.getText();
  const call = `this.${helper}('check', [], signal)`;
  const body = awaited
    ? `{ return this.enqueue(async signal => {
          const doc = await ${call};
          return snakeToCamelCheck(doc) as CheckResult;
        }); }`
    : `{ return this.enqueue(signal => ${call}.then(doc => snakeToCamelCheck(doc) as CheckResult)); }`;
  return source.slice(0, method.body!.getStart()) + body + source.slice(method.end);
}

const fourthCall = `
  explainParcel(): Promise<unknown> {
    const args = ['explain', '--json', 'parcel'];
    return this.enqueue(async signal => {
      const { stdout } = await this.runAllowingNonZero(args, signal);
      return jsonDocumentFrom('parse', stdout);
    });
  }
`;

const cwd = path.resolve(root, 'parcel-workspace');
const explainWire = { spec_id: 'parcel', criteria: [{ ac_id: 'AC-01', status: 'uncovered' }] };
const checkWire = {
  diagnostics: [{ severity: 'error', spec_id: 'billing', constraint_id: 'C-07' }],
  summary: { errors: 1, warnings: 0 },
};

function queuedClient(text: string) {
  const calls: Array<{ argv: string[]; cwd: string }> = [];
  let active = 0;
  let peak = 0;
  function execFile(_binary: string, argv: string[], options: { cwd: string },
    done: (err: Error | null, stdout: string, stderr: string) => void) {
    calls.push({ argv, cwd: options.cwd });
    peak = Math.max(peak, ++active);
    const isCheck = argv[0] === 'check';
    const wire = isCheck ? checkWire : argv[0] === 'explain' ? explainWire : { entries: [] };
    const code = isCheck ? 1 : 0;
    setImmediate(() => {
      active--;
      done(isCheck ? Object.assign(new Error('check'), { code }) : null, JSON.stringify(wire), '');
    });
    return { exitCode: code };
  }
  const js = ts.transpileModule(text, {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2020 },
  }).outputText;
  const mod = { exports: {} as { SpecterClient: typeof SpecterClient } };
  vm.runInNewContext(js, {
    module: mod, exports: mod.exports, AbortController,
    require: (id: string) => id === 'child_process' ? { execFile } : clientRequire(id),
  });
  const client = new mod.exports.SpecterClient({
    binaryPath: 'specter', workspaceFolder: cwd, manifestPath: path.join(cwd, 'specter.yaml'),
  });
  return { client, calls, peak: () => peak };
}

describe('[spec-vscode/AC-117] JSON command registration', () => {
  it('registers each invoked JSON command and dispatches its stdout to that reader', () => {
    registration(source);
  });

  it('rejects a helper that reads every invocation with the parse reader', () => {
    const { method } = jsonCommandSites(parse(source));
    let reader: ts.CallExpression | undefined;
    walk(method, node => {
      if (ts.isCallExpression(node) && node.expression.getText() === 'jsonDocumentFrom') reader = node;
    });
    if (!reader) throw new Error('missing production reader');
    const arg = reader.arguments[0];
    const wrong = source.slice(0, arg.getStart()) + "'parse'" + source.slice(arg.end);
    expect(() => registration(wrong)).toThrow('reader command differs from invocation parameter');
  });

  it('ignores a comment that looks like another JSON invocation', () => {
    const comment = "// this.run(['diff', '--json'], signal);";
    expect(registration(comment + '\n' + source)).toEqual(registration(source));
  });

  it.each(['--json', '--json=true'])('rejects the local-array explain bypass with %s', async flag => {
    const at = checkMethod(source).end;
    const variant = source.slice(0, at) + fourthCall.replace('--json', flag) + source.slice(at);
    const { client, calls, peak } = queuedClient(variant);
    const probeClient = client as SpecterClient & { explainParcel(): Promise<unknown> };
    const [, explain] = await Promise.all([client.check(), probeClient.explainParcel()]);
    expect(calls).toEqual([
      { argv: ['check', '--json'], cwd }, { argv: ['explain', flag, 'parcel'], cwd },
    ]);
    expect(peak()).toBe(1);
    expect(explain).toEqual({ ...explainWire, errors: [] });
    expect(() => registration(variant)).toThrow('JSON flag outside runJson');
  });

  it('rejects a direct runner call even without a JSON literal', () => {
    const at = checkMethod(source).end;
    const bypass = fourthCall.replace("'--json'", "'--help'");
    expect(() => registration(source.slice(0, at) + bypass + source.slice(at)))
      .toThrow('runAllowingNonZero called outside runJson');
  });

  it('collects both members of a literal union and rejects a widened string', () => {
    const at = checkMethod(source).end;
    function extra(type: string) {
      const body = `probe(command: ${type}, signal: AbortSignal) { return this.runJson(command, [], signal); }`;
      return source.slice(0, at) + body + source.slice(at);
    }
    expect(jsonCommandSites(parse(extra("'check' | 'other'"))).commands).toContain('other');
    expect(() => registration(extra("'check' | 'other'"))).toThrow();
    expect(() => registration(extra('string'))).toThrow('expected a string-literal command type');
  });

  it('accepts a queued await and preserves arguments, cwd, serialization and returned documents', async () => {
    async function observe(text: string) {
      registration(text);
      const { client, calls, peak } = queuedClient(text);
      const docs = await Promise.all([client.check(), client.coverage(), client.check()]);
      expect(calls).toEqual([
        { argv: ['check', '--json'], cwd },
        { argv: ['coverage', '--json', '--strictness', 'annotation'], cwd },
        { argv: ['check', '--json'], cwd },
      ]);
      expect(peak()).toBe(1);
      expect(docs[0]).toEqual({
        diagnostics: [{ severity: 'error', specID: 'billing', constraintID: 'C-07' }],
        summary: checkWire.summary,
      });
      expect(docs[2]).toEqual(docs[0]);
      return docs;
    }
    const actual = await observe(source);
    expect(await observe(checkVariant(false))).toEqual(actual);
    const awaited = checkVariant(true);
    expect(await observe(awaited)).toEqual(actual);
    const typed = awaited.replace("const doc = await this.runJson('check',",
      "const command: JsonCommand = 'check'; const doc = await this.runJson(command,");
    expect(typed).not.toBe(awaited);
    expect(await observe(typed)).toEqual(actual);
  }, compilerControlTimeoutMs);

  it('type-checks the intact project but reports the missing coverage registration in a temporary copy', () => {
    const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'specter-command-table-'));
    try {
      fs.copyFileSync(path.join(root, 'tsconfig.json'), path.join(dir, 'tsconfig.json'));
      fs.cpSync(path.join(root, 'src'), path.join(dir, 'src'), { recursive: true });
      fs.symlinkSync(path.join(root, 'node_modules'), path.join(dir, 'node_modules'), 'junction');
      expect(projectDiagnostics(dir)).toEqual([]);
      const { method } = jsonCommandSites(parse(source));
      const extra = `probeCommand(signal: AbortSignal) { return this.${method.name.getText()}('unregistered', [], signal); }`;
      const position = checkMethod(source).end;
      fs.writeFileSync(path.join(dir, 'src/client.ts'), source.slice(0, position) + extra + source.slice(position));
      expect(projectDiagnostics(dir)).toEqual([
        expect.stringMatching(/^client\.ts:.*unregistered.*not assignable/i),
      ]);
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
  }, compilerControlTimeoutMs);

  it('rejects an unregistered command by name', () => {
    expect(() => probe(false)).toThrow(/^Unregistered JSON command: probe$/);
  });

  it('returns the document for an explicit empty registration', () => {
    expect(probe(true)).toEqual({ label: 'sample' });
  });
});
