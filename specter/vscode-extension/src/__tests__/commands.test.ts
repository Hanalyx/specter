// @spec spec-vscode
//
// Parity + structural tests for the VS Code extension's command wiring,
// disposable lifecycle, activation control-flow, and error-surfacing
// discipline. Static-analysis over extension.ts + package.json is the
// cheapest way to enforce structural invariants without spinning up a
// full vscode runtime mock.
//
// Every test in this file MUST pass as a single source of truth for the
// invariants described in spec-vscode v1.3.0 constraints C-22 through C-26.
// All of them currently FAIL against v0.9.0 code — that's the point; they
// define the v0.9.1 contract.

import * as fs from 'fs';
import * as path from 'path';

const EXT_ROOT = path.resolve(__dirname, '..', '..');
const EXT_TS = path.resolve(__dirname, '..', 'extension.ts');
const PKG_JSON = path.resolve(EXT_ROOT, 'package.json');

const readSrc = () => fs.readFileSync(EXT_TS, 'utf-8');
const readPkg = () => JSON.parse(fs.readFileSync(PKG_JSON, 'utf-8'));

// ---------------------------------------------------------------------------
// AC-41 / AC-44: command parity
// ---------------------------------------------------------------------------

interface PackageManifest {
  contributes?: { commands?: Array<{ command: string }> };
}

// Command ids package.json declares under contributes.commands.
function declaredCommands(pkg: PackageManifest): Set<string> {
  return new Set<string>((pkg.contributes?.commands ?? []).map(c => c.command));
}

// Command ids the extension source registers with registerCommand.
function registeredCommands(src: string): Set<string> {
  const registered = new Set<string>();
  for (const m of src.matchAll(/registerCommand\(\s*['"]([^'"]+)['"]/g)) {
    registered.add(m[1]);
  }
  return registered;
}

// The parity check AC-41 and AC-44 share. `orphans` are declared commands
// with no registered handler; `undeclared` are public registered handlers
// package.json does not declare. Ids beginning `specter._` are internal by
// VS Code community convention (invoked from CodeActions and CodeLenses,
// never from the palette) and need no declaration. Parity holds when both
// lists are empty.
function commandParity(pkg: PackageManifest, src: string): { orphans: string[]; undeclared: string[] } {
  const declared = declaredCommands(pkg);
  const registered = registeredCommands(src);
  const orphans = [...declared].filter(c => !registered.has(c)).sort();
  const undeclared = [...registered]
    .filter(c => c.startsWith('specter.') && !c.startsWith('specter._'))
    .filter(c => !declared.has(c))
    .sort();
  return { orphans, undeclared };
}

// @ac AC-41
describe('[spec-vscode/AC-41] command parity (package.json ↔ extension.ts)', () => {
  it('every declared command has a registered handler', () => {
    expect(commandParity(readPkg(), readSrc()).orphans).toEqual([]);
  });

  it('every public registered handler is declared in package.json', () => {
    // Catches the reverse: handlers for commands that were renamed/removed
    // and would be unreachable from the command palette.
    expect(commandParity(readPkg(), readSrc()).undeclared).toEqual([]);
  });

  it('the parity check sees the commands the real files hold', () => {
    // Guards the two tests above against passing on empty sets, which is
    // what a changed manifest shape or registration idiom would produce.
    expect(declaredCommands(readPkg()).size).toBeGreaterThan(0);
    expect(registeredCommands(readSrc()).size).toBeGreaterThan(0);
  });
});

// AC-44 names three states of `specter.openQuickStart` and the verdict the
// AC-41 parity check gives each. The shipped files are in one of them; the
// other two are built here from the shipped files by adding the declaration,
// the registration, or both, and run through the same commandParity().
//
// @ac AC-44
describe('[spec-vscode/AC-44] specter.openQuickStart has no orphan declaration', () => {
  const QUICK_START = 'specter.openQuickStart';

  // The shipped manifest and source with every trace of the command removed,
  // so each case starts from the same known state.
  const basePkg = (): PackageManifest => {
    const pkg = readPkg();
    pkg.contributes.commands = (pkg.contributes?.commands ?? []).filter(
      (c: { command: string }) => c.command !== QUICK_START,
    );
    return pkg;
  };
  const baseSrc = (): string =>
    readSrc().replace(/registerCommand\(\s*['"]specter\.openQuickStart['"]/g, 'registerCommand(REMOVED');
  const withDeclaration = (pkg: PackageManifest): PackageManifest => {
    pkg.contributes!.commands!.push({ command: QUICK_START });
    return pkg;
  };
  const withRegistration = (src: string): string =>
    `${src}\nctx.subscriptions.push(vscode.commands.registerCommand('${QUICK_START}', () => {}));\n`;

  it('the shipped files pass, in the registered or the removed state', () => {
    const declared = declaredCommands(readPkg()).has(QUICK_START);
    const registered = registeredCommands(readSrc()).has(QUICK_START);
    // Both or neither. Declared without a handler is the orphan.
    expect(declared).toBe(registered);
    expect(commandParity(readPkg(), readSrc()).orphans).not.toContain(QUICK_START);
  });

  it('case_registered: declared and registered passes the parity check', () => {
    const result = commandParity(withDeclaration(basePkg()), withRegistration(baseSrc()));
    expect(result).toEqual({ orphans: [], undeclared: [] });
  });

  it('case_removed: neither declared nor registered passes the parity check', () => {
    const pkg = basePkg();
    const src = baseSrc();
    expect(declaredCommands(pkg).has(QUICK_START)).toBe(false);
    expect(registeredCommands(src).has(QUICK_START)).toBe(false);
    expect(commandParity(pkg, src)).toEqual({ orphans: [], undeclared: [] });
  });

  it('case_orphan: declared and not registered fails and reports the id', () => {
    const result = commandParity(withDeclaration(basePkg()), baseSrc());
    expect(result.orphans).toEqual([QUICK_START]);
    // The AC-41 assertion, applied to this state, fails.
    expect(() => expect(result.orphans).toEqual([])).toThrow(QUICK_START);
  });
});

// ---------------------------------------------------------------------------
// AC-42: disposables pushed to ctx.subscriptions
// ---------------------------------------------------------------------------

// @ac AC-42
describe('[spec-vscode/AC-42] disposables lifecycle', () => {
  it('driftDecorationType is pushed to ctx.subscriptions', () => {
    const src = readSrc();
    // Creation site must exist (sanity check — if the factory call is gone,
    // this test is stale).
    expect(src).toMatch(
      /driftDecorationType\s*=\s*vscode\.window\.createTextEditorDecorationType\(/,
    );
    // And the disposable MUST be pushed to subscriptions somewhere.
    expect(src).toMatch(/ctx\.subscriptions\.push\(\s*driftDecorationType/);
  });
});

// ---------------------------------------------------------------------------
// AC-45 / AC-46: activation structure
// ---------------------------------------------------------------------------

// @ac AC-45
describe('[spec-vscode/AC-45] activation control flow', () => {
  it('binary resolution runs before the hasSpecOrManifest early-return', () => {
    // AC-45: commands like specter.runReverse must work in empty workspaces.
    // That requires resolveBinary to run before we short-circuit on
    // "workspace has no specs." The invariant is encoded as: the result
    // of shouldActivate(...) is captured into a variable, and the early-
    // return happens AFTER resolveBinary. The test searches for the
    // early-return by whichever variable name the code uses; both
    // `hasSpecOrManifest` and the legacy inline `shouldActivate(...)`
    // form are accepted.
    const src = readSrc();
    const resolveBinaryIdx = src.indexOf('await resolveBinary(ctx)');
    expect(resolveBinaryIdx).toBeGreaterThan(-1);

    // The early-return can be any of:
    //   if (!shouldActivate(filePaths)) return
    //   if (!hasSpecOrManifest) return
    // Take the first that matches.
    const candidates = [
      'if (!shouldActivate(filePaths)) return',
      'if (!hasSpecOrManifest) return',
    ];
    const earlyReturnIdx = candidates
      .map(p => src.indexOf(p))
      .filter(i => i > -1)
      .sort((a, b) => a - b)[0] ?? -1;
    expect(earlyReturnIdx).toBeGreaterThan(-1);
    expect(resolveBinaryIdx).toBeLessThan(earlyReturnIdx);
  });
});

// Structural: this compares positions in the source text. The behavior is
// tested in activationFlow.test.ts, which runs activate() and observes the
// walkthrough command.
//
// @ac AC-46
describe('[spec-vscode/AC-46] walkthrough check precedes the early return (source order)', () => {
  it('shouldShowWalkthrough is reachable when its condition holds', () => {
    // AC-46: the walkthrough check MUST run regardless of whether the
    // workspace has spec files, since its whole point is "show me how to
    // start a new Specter project."
    const src = readSrc();
    const walkthroughIdx = src.indexOf('shouldShowWalkthrough(');
    expect(walkthroughIdx).toBeGreaterThan(-1);

    const candidates = [
      'if (!shouldActivate(filePaths)) return',
      'if (!hasSpecOrManifest) return',
    ];
    const earlyReturnIdx = candidates
      .map(p => src.indexOf(p))
      .filter(i => i > -1)
      .sort((a, b) => a - b)[0] ?? -1;
    expect(earlyReturnIdx).toBeGreaterThan(-1);
    expect(walkthroughIdx).toBeLessThan(earlyReturnIdx);
  });
});

// ---------------------------------------------------------------------------
// AC-47: mandatory checksum verification
// ---------------------------------------------------------------------------

// @ac AC-47
describe('[spec-vscode/AC-47] binary download integrity', () => {
  it('does not silently fall back when checksum verification is unavailable', () => {
    // The v0.9.0 code has:
    //   try { ...verify... } catch { /* proceed without verification */ }
    // This is the CRITICAL security finding. The fallback MUST be removed.
    const src = readSrc();
    expect(src).not.toMatch(/proceed without verification/i);
    expect(src).not.toMatch(/Checksum file not available/i);
  });

  it('missing checksum entry for the archive is treated as failure', () => {
    // Current code:
    //   if (expectedHash) { ...verify... }
    // If expectedHash is undefined (entry missing from checksums.txt), the
    // code skips verification entirely. This too must go — missing-entry
    // is a failure signal, not a green light.
    const src = readSrc();
    // The anti-pattern: an `if (expectedHash)` gate around verifyChecksum
    // that has no `else { throw }` branch. Heuristic — if the code still
    // reads "if (expectedHash) {" without a corresponding error branch
    // nearby, flag it.
    const m = src.match(/if\s*\(\s*expectedHash\s*\)/);
    // If the pattern is gone, AC satisfied.
    if (!m) return;
    // If it's still there, the code around it must include a throw/return
    // null on the else path. Check for a matching "else" or "!expectedHash"
    // failure-branch nearby.
    const idx = m.index!;
    const window = src.slice(idx, idx + 800);
    const hasFailureBranch =
      /else\s*\{[^}]*(throw|return\s+null)/s.test(window) ||
      /!\s*expectedHash/.test(window);
    expect(hasFailureBranch).toBe(true);
  });
});

// ---------------------------------------------------------------------------
// AC-48 / AC-49: error-surfacing discipline
// ---------------------------------------------------------------------------

// @ac AC-48
describe('[spec-vscode/AC-48] on-type parse-error surfacing', () => {
  it('does not silently ignore parse failures in the on-change hook', () => {
    // v0.9.0 has:
    //   } catch { /* ignore parse failures */ }
    // inside the onDidChangeTextDocument hook. AC-48 requires routing to
    // the Output channel instead.
    const src = readSrc();
    expect(src).not.toMatch(/\/\*\s*ignore parse failures\s*\*\//);
  });
});

// @ac AC-49
describe('[spec-vscode/AC-49] drift-scan error surfacing', () => {
  it('does not silently swallow drift detection failures', () => {
    // v0.9.0 has two sites with `scanForDrift(...).catch(() => {})` — one
    // in onDidChangeActiveTextEditor, one in onDidSaveTextDocument. AC-49
    // requires each to log to the Output channel.
    const src = readSrc();
    const silentDrift = src.match(
      /scanForDrift\s*\([^)]*\)\s*\.catch\(\s*\(\s*\)\s*=>\s*\{\s*\}\s*\)/g,
    );
    expect(silentDrift).toBeNull();
  });
});
