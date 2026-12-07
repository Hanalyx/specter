// @spec spec-vscode
//
// Runs the real activate() from extension.ts against a test-local stand-in
// for the `vscode` module. No VS Code host is involved: the stand-in records
// command registrations and calls, and its executeCommand rejects an id with
// no handler the way the host does ("command '<id>' not found").
//
// planBinaryResolution is replaced, so no test here probes PATH, the home
// directory or the network. Everything else in binaryDiscovery is real.

import * as fs from 'fs';
import * as path from 'path';

const PKG = JSON.parse(
  fs.readFileSync(path.resolve(__dirname, '..', '..', 'package.json'), 'utf-8'),
);

const WALKTHROUGH_COMMAND = 'workbench.action.openWalkthrough';
const FAKE_BINARY = '/opt/specter/bin/specter';

jest.mock(
  'vscode',
  () => {
    const handlers = new Map<string, (...args: unknown[]) => unknown>();
    // Commands the host provides. Anything else needs a registered handler.
    const hostCommands = new Set<string>(['workbench.action.openWalkthrough']);
    const terminals: Array<{ options: unknown; show: jest.Mock; sendText: jest.Mock }> = [];
    return {
      __handlers: handlers,
      __terminals: terminals,
      commands: {
        registerCommand: jest.fn((id: string, handler: (...args: unknown[]) => unknown) => {
          handlers.set(id, handler);
          return { dispose: () => handlers.delete(id) };
        }),
        executeCommand: jest.fn(async (id: string, ...args: unknown[]) => {
          if (hostCommands.has(id)) return undefined;
          const handler = handlers.get(id);
          if (!handler) throw new Error(`command '${id}' not found`);
          return handler(...args);
        }),
      },
      workspace: {
        workspaceFolders: undefined as unknown,
        findFiles: jest.fn(async () => [] as Array<{ fsPath: string }>),
        // The editor always provides this event. No test here fires it. It
        // is present so that activation may listen for folder changes in a
        // workspace with no project (spec-vscode C-37, AC-96).
        onDidChangeWorkspaceFolders: jest.fn(() => ({ dispose: jest.fn() })),
        getConfiguration: jest.fn(() => ({
          get: (_key: string, fallback?: unknown) => fallback,
        })),
      },
      window: {
        createOutputChannel: jest.fn(() => ({ appendLine: jest.fn(), show: jest.fn(), dispose: jest.fn() })),
        showErrorMessage: jest.fn(async () => undefined),
        showInformationMessage: jest.fn(async () => undefined),
        createTerminal: jest.fn((options: unknown) => {
          const terminal = { options, show: jest.fn(), sendText: jest.fn() };
          terminals.push(terminal);
          return terminal;
        }),
        createStatusBarItem: jest.fn(),
      },
    };
  },
  { virtual: true },
);

jest.mock('../binaryDiscovery', () => ({
  ...jest.requireActual('../binaryDiscovery'),
  planBinaryResolution: jest.fn(),
}));

interface Loaded {
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  vscode: any;
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  discovery: any;
  activate: (ctx: unknown) => Promise<void>;
}

// A fresh copy of the extension module and of both stand-ins, so module-level
// state (the resolved binary path, the handler table) never crosses tests.
function load(): Loaded {
  let loaded: Loaded | undefined;
  jest.isolateModules(() => {
    const vscode = require('vscode');
    const discovery = require('../binaryDiscovery');
    const extension = require('../extension');
    loaded = { vscode, discovery, activate: extension.activate };
  });
  return loaded!;
}

// The extension context. packageJSON is the real manifest unless a test
// passes another: resolveBinary reads specterCli from it. `id` is what the
// host gives every extension: `<publisher>.<name>` from its manifest.
function makeContext(packageJSON: unknown = PKG) {
  const m = (packageJSON ?? {}) as { publisher?: string; name?: string };
  return {
    subscriptions: [] as unknown[],
    extension: { id: `${m.publisher}.${m.name}`, packageJSON },
    environmentVariableCollection: { prepend: jest.fn() },
    globalState: { get: jest.fn((_k: string, fallback?: unknown) => fallback), update: jest.fn() },
  };
}

// A CLI the user already has on PATH: nothing to download, nothing to write.
function binaryOnPath(l: Loaded): void {
  l.discovery.planBinaryResolution.mockReturnValue({
    resolved: FAKE_BINARY,
    source: 'path',
    download: null,
    skipped: [],
    writes: [],
  });
}

function setFiles(l: Loaded, files: string[]): void {
  l.vscode.workspace.findFiles.mockResolvedValue(files.map(fsPath => ({ fsPath })));
}

function walkthroughCalls(l: Loaded): unknown[][] {
  return l.vscode.commands.executeCommand.mock.calls.filter(
    (call: unknown[]) => call[0] === WALKTHROUGH_COMMAND,
  );
}

// ---------------------------------------------------------------------------
// AC-43: specter.runReverse is registered and reachable
// ---------------------------------------------------------------------------

// @ac AC-43
describe('[spec-vscode/AC-43] specter.runReverse is registered', () => {
  it('the stand-in host rejects a command id that has no handler', async () => {
    // Control: without this, "does not raise not found" below would hold for
    // any id at all.
    const l = load();
    binaryOnPath(l);
    await l.activate(makeContext());
    await expect(l.vscode.commands.executeCommand('specter.noSuchCommand')).rejects.toThrow(
      "command 'specter.noSuchCommand' not found",
    );
  });

  it('activation registers the handler through vscode.commands.registerCommand', async () => {
    const l = load();
    binaryOnPath(l);
    await l.activate(makeContext());

    const registeredIds = l.vscode.commands.registerCommand.mock.calls.map((c: unknown[]) => c[0]);
    expect(registeredIds).toContain('specter.runReverse');
    expect(typeof l.vscode.__handlers.get('specter.runReverse')).toBe('function');
  });

  it('executeCommand reaches the handler, which prefills `specter reverse` in a terminal', async () => {
    const l = load();
    binaryOnPath(l);
    l.vscode.workspace.workspaceFolders = [{ uri: { fsPath: '/work/project' }, name: 'project', index: 0 }];
    await l.activate(makeContext());

    await expect(l.vscode.commands.executeCommand('specter.runReverse')).resolves.toBeUndefined();

    expect(l.vscode.window.showErrorMessage).not.toHaveBeenCalled();
    expect(l.vscode.__terminals).toHaveLength(1);
    const terminal = l.vscode.__terminals[0];
    expect(terminal.options).toEqual({ name: 'Specter Reverse', cwd: '/work/project' });
    expect(terminal.show).toHaveBeenCalledTimes(1);
    // Prefilled and not executed: the second argument is addNewLine.
    expect(terminal.sendText).toHaveBeenCalledWith(`${FAKE_BINARY} reverse `, false);
  });

  it('is registered even when the CLI cannot be resolved', async () => {
    // A manifest with no specterCli.range stops resolveBinary before any
    // lookup. The command must still be there; it reports the missing CLI
    // instead of the host reporting an unknown command.
    const l = load();
    const { specterCli: _dropped, ...withoutCli } = PKG;
    await l.activate(makeContext(withoutCli));

    await expect(l.vscode.commands.executeCommand('specter.runReverse')).resolves.toBeUndefined();
    const messages = l.vscode.window.showErrorMessage.mock.calls.map((c: unknown[]) => String(c[0]));
    expect(messages.some((m: string) => m.includes('Specter CLI is not available'))).toBe(true);
    expect(messages.some((m: string) => /not found/i.test(m))).toBe(false);
    expect(l.vscode.__terminals).toHaveLength(0);
  });

  it('is declared for the command palette and linked from the walkthrough', () => {
    const declared = (PKG.contributes?.commands ?? []).map((c: { command: string }) => c.command);
    expect(declared).toContain('specter.runReverse');

    const steps = (PKG.contributes?.walkthroughs ?? []).flatMap(
      (w: { steps?: Array<{ description?: string }> }) => w.steps ?? [],
    );
    const linked = steps.some((s: { description?: string }) =>
      (s.description ?? '').includes('(command:specter.runReverse)'),
    );
    expect(linked).toBe(true);
  });
});

// ---------------------------------------------------------------------------
// AC-46: the walkthrough check runs in a workspace with no specs and no manifest
// ---------------------------------------------------------------------------

// @ac AC-46
describe('[spec-vscode/AC-46] onboarding walkthrough in an empty workspace', () => {
  it('opens specter.gettingStarted when there are no specs and no manifest', async () => {
    // The binary resolves, so activation runs on to the early return for a
    // workspace with no specs or manifest. A walkthrough check placed after
    // that return would not run here.
    const l = load();
    binaryOnPath(l);
    setFiles(l, []);
    const ctx = makeContext();
    await l.activate(ctx);

    const calls = walkthroughCalls(l);
    expect(calls).toHaveLength(1);
    expect(String(calls[0][1])).toMatch(/#specter\.gettingStarted$/);

    // The run went past binary resolution and stopped at the early return.
    expect(ctx.environmentVariableCollection.prepend).toHaveBeenCalledTimes(1);
    expect(l.vscode.window.createStatusBarItem).not.toHaveBeenCalled();
  });

  it('opens it when the workspace holds YAML that is neither a spec nor the manifest', async () => {
    const l = load();
    binaryOnPath(l);
    setFiles(l, ['/work/project/.github/workflows/ci.yml', '/work/project/docker-compose.yaml']);
    await l.activate(makeContext());

    expect(walkthroughCalls(l)).toHaveLength(1);
  });

  it('opens it before the CLI is resolved, as on a fresh install', async () => {
    const l = load();
    const { specterCli: _dropped, ...withoutCli } = PKG;
    setFiles(l, []);
    await l.activate(makeContext(withoutCli));

    expect(walkthroughCalls(l)).toHaveLength(1);
  });

  it('does not open it when the workspace has a spec file', async () => {
    // Control: the call above is the outcome of the check, not unconditional.
    // The manifest without specterCli stops activation after the check, so
    // this test needs no per-folder wiring.
    const l = load();
    const { specterCli: _dropped, ...withoutCli } = PKG;
    setFiles(l, ['/work/project/specs/auth.spec.yaml']);
    await l.activate(makeContext(withoutCli));

    expect(walkthroughCalls(l)).toHaveLength(0);
  });

  it('does not open it when the workspace has a specter.yaml', async () => {
    const l = load();
    const { specterCli: _dropped, ...withoutCli } = PKG;
    setFiles(l, ['/work/project/specter.yaml']);
    await l.activate(makeContext(withoutCli));

    expect(walkthroughCalls(l)).toHaveLength(0);
  });

  it('the walkthrough it names is contributed by package.json', () => {
    const ids = (PKG.contributes?.walkthroughs ?? []).map((w: { id: string }) => w.id);
    expect(ids).toContain('specter.gettingStarted');
  });

  it('names the walkthrough by the id this extension publishes it under', async () => {
    // workbench.action.openWalkthrough takes `<publisher>.<name>#<walkthrough
    // id>`. The host files a contributed walkthrough under the id of the
    // extension that contributes it, so a reference built from another
    // publisher names a walkthrough that does not exist and nothing opens.
    const l = load();
    binaryOnPath(l);
    setFiles(l, []);
    await l.activate(makeContext());

    const calls = walkthroughCalls(l);
    expect(calls).toHaveLength(1);
    expect(calls[0][1]).toBe(`${PKG.publisher}.${PKG.name}#specter.gettingStarted`);
  });
});
