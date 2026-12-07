import * as ts from 'typescript';

/** Bind the supplied client AST so local variables and literal unions retain their types. */
export function jsonCommandSites(file: ts.SourceFile) {
  const options: ts.CompilerOptions = { target: ts.ScriptTarget.ES2020, types: [], strict: true };
  const host = ts.createCompilerHost(options);
  const readSource = host.getSourceFile.bind(host);
  host.getSourceFile = (name, ...args) => name === file.fileName ? file : readSource(name, ...args);
  const checker = ts.createProgram([file.fileName], options, host).getTypeChecker();
  const commands = new Set<string>();
  let method: ts.MethodDeclaration | undefined;
  let flagSites = 0;

  function visit(node: ts.Node, inHelper: boolean): void {
    if (ts.isMethodDeclaration(node)) {
      inHelper = ts.isIdentifier(node.name) && node.name.text === 'runJson';
      if (inHelper) method = node;
    }
    if (ts.isStringLiteralLike(node) && (node.text === '--json' || node.text.startsWith('--json='))) {
      if (!inHelper) throw new Error('JSON flag outside runJson');
      flagSites++;
    }
    if (ts.isCallExpression(node)) {
      const callee = checker.getResolvedSignature(node)?.declaration;
      if (callee && ts.isMethodDeclaration(callee) && ts.isIdentifier(callee.name)) {
        if (callee.name.text === 'runAllowingNonZero' && !inHelper) {
          throw new Error('runAllowingNonZero called outside runJson');
        }
        if (callee.name.text === 'runJson') {
          const arg = node.arguments[0];
          if (!arg) throw new Error('runJson needs a command');
          const type = checker.getTypeAtLocation(arg);
          for (const member of type.isUnion() ? type.types : [type]) {
            if (!member.isStringLiteral()) throw new Error('expected a string-literal command type');
            commands.add(member.value);
          }
        }
      }
    }
    ts.forEachChild(node, child => visit(child, inHelper));
  }
  visit(file, false);
  if (!method || flagSites !== 1) throw new Error('expected one JSON flag site inside runJson');
  return { method, commands: [...commands].sort() };
}
