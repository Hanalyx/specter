// @spec spec-vscode
//
// Additions to the stand-ins of specIndexHarness.ts for the breaking-change
// contract tests (spec-vscode C-40, AC-112 to AC-115).
// BREAKING-CHANGE-INTERFACE.md, beside this file, is the short description.
//
// Nothing in specIndexHarness.ts is replaced. This file wraps the `vscode`
// module and the `child_process` module that harness builds:
//
//   host   showWarningMessage is still recorded by the harness, and now
//          resolves to the action a test chose, as when the user clicks it.
//          A test can also keep a warning open and answer it later.
//          createTerminal records what the terminal was created with and
//          what it was sent. createDiagnosticCollection records what each
//          collection holds.
//
//   cli    execFile goes to the CLI stand-in of the harness, or to the real
//          child_process when a test turned on `extras.realCli`. Every
//          process is recorded: its arguments, its directory, when its
//          callback ran and with what exit code.
//
//   client Every method of the SpecterClient prototype is wrapped. Each
//          call that returns a promise is recorded with how the promise
//          settles. The wrapper adds nothing to the call and changes nothing
//          about it. No call is linked to a process, so the way the client
//          queues its work does not matter.
//
// In the real mode the disk is the real disk. The in-memory tree holds no
// file, so the `fs` overlay passes every call through, and findFiles and
// workspace.fs.readFile read the real workspace folders.
//
// The module holds state, so a test must take `extras` from a require() made
// after jest.resetModules(), as it does for `world`.

import * as fs from 'fs';
import * as path from 'path';
import { createChildProcessStandIn, TextDocument, Uri, world } from './specIndexHarness';
import type { TerminalRecord } from './breakingChangeFixtures';

/* eslint-disable @typescript-eslint/no-explicit-any */

/** One call of a SpecterClient method that returned a promise. */
export interface ClientCall {
  method: string;
  /** `pending` until the promise the method returned settles. */
  state: 'pending' | 'resolved' | 'rejected';
  /** What the promise resolved to. */
  value: unknown;
  /** What the promise rejected with. */
  error: unknown;
}

/** One process started through execFile, real or answered by the stand-in. */
export interface ProcessRecord {
  args: string[];
  cwd: string;
  /** True once the execFile callback has run. */
  ended: boolean;
  /** `exitCode` of the process object when the callback ran. */
  exitCode: number | null | undefined;
}

/** A warning the user has not answered yet. */
export interface OpenWarning {
  message: string;
  /**
   * The user picks the action with this title, or closes the warning with
   * no action when the title is undefined. The promise of the
   * showWarningMessage call resolves then.
   */
  answer(title: string | undefined): void;
}

export interface Extras {
  /** When true, execFile and execFileSync are the real ones. */
  realCli: boolean;
  /** Real processes started through execFile that have not ended. */
  liveProcesses: number;
  /** Every process started through execFile, in order. */
  processes: ProcessRecord[];
  /** Every client call that returned a promise, in the order they were made. */
  clientCalls: ClientCall[];
  /**
   * The title of the action the user picks on every warning from now on.
   * Undefined is a warning that goes away with no action picked.
   */
  choice: string | undefined;
  /**
   * When true, a warning stays open: its promise settles only when the test
   * answers it. `choice` is not read then.
   */
  holdWarnings: boolean;
  /** The warnings that are open, oldest first. A test takes one and answers it. */
  openWarnings: OpenWarning[];
  /** Every terminal created, in order. */
  terminals: TerminalRecord[];
  /** Every diagnostic collection created, in order, with what it holds now. */
  collections: Array<{ name: string; entries: Map<string, unknown[]> }>;
}

export const extras: Extras = {
  realCli: false,
  liveProcesses: 0,
  processes: [],
  clientCalls: [],
  choice: undefined,
  holdWarnings: false,
  openWarnings: [],
  terminals: [],
  collections: [],
};

// ---------------------------------------------------------------------------
// The client
// ---------------------------------------------------------------------------

/**
 * Wrap every method of the class prototype. Each call that returns a promise
 * is recorded, whoever makes it: the extension, or the client itself. Its
 * outcome is noted when the promise settles. The caller gets the same
 * promise and the same outcome.
 */
export function observeClient(clientClass: { prototype: object }): void {
  const proto = clientClass.prototype as Record<string, unknown>;
  for (const name of Object.getOwnPropertyNames(proto)) {
    const descriptor = Object.getOwnPropertyDescriptor(proto, name);
    if (name === 'constructor' || typeof descriptor?.value !== 'function') continue;
    const original = descriptor.value as (...args: unknown[]) => unknown;
    proto[name] = function (this: unknown, ...args: unknown[]): unknown {
      const result = original.apply(this, args);
      if (result !== null && typeof result === 'object' && typeof (result as any).then === 'function') {
        const call: ClientCall = { method: name, state: 'pending', value: undefined, error: undefined };
        extras.clientCalls.push(call);
        (result as Promise<unknown>).then(
          value => {
            call.state = 'resolved';
            call.value = value;
          },
          error => {
            call.state = 'rejected';
            call.error = error;
          },
        );
      }
      return result;
    };
  }
}

// ---------------------------------------------------------------------------
// child_process
// ---------------------------------------------------------------------------

// Run execFile through `start` and record the process. The callback is
// wrapped only to note that it ran.
function recorded(args: unknown[], start: (passed: unknown[]) => any): unknown {
  const options = args.find(a => a !== null && typeof a === 'object' && !Array.isArray(a)) as
    | { cwd?: string }
    | undefined;
  const record: ProcessRecord = {
    args: Array.isArray(args[1]) ? (args[1] as string[]) : [],
    cwd: options?.cwd ?? '',
    ended: false,
    exitCode: undefined,
  };
  extras.processes.push(record);
  extras.liveProcesses++;
  const holder: { proc?: { exitCode?: number | null } } = {};
  const end = (): void => {
    if (record.ended) return;
    record.ended = true;
    record.exitCode = holder.proc?.exitCode;
    extras.liveProcesses--;
  };
  const at = args.findIndex(a => typeof a === 'function');
  const passed = [...args];
  if (at >= 0) {
    const callback = args[at] as (...results: unknown[]) => unknown;
    passed[at] = (...results: unknown[]) => {
      end();
      return callback(...results);
    };
  }
  holder.proc = start(passed);
  return holder.proc;
}

/**
 * The `child_process` module. execFile and execFileSync go to the CLI
 * stand-in, or to the real module while `extras.realCli` is true.
 */
export function createChildProcessSwitch(actual: any): any {
  const standIn = createChildProcessStandIn(actual);
  return {
    ...actual,
    execFile: (...args: unknown[]) =>
      recorded(args, passed =>
        extras.realCli ? actual.execFile(...passed) : standIn.execFile(...(passed as [string, ...unknown[]])),
      ),
    execFileSync: (...args: unknown[]) =>
      extras.realCli ? actual.execFileSync(...args) : standIn.execFileSync(...(args as [string, string[]])),
  };
}

/**
 * Wait until no process has been running for 80 milliseconds. This lets the
 * rest of a save finish before a test reads state. It is never the evidence
 * that a comparison ended: a test waits for that process and for what it
 * causes by name.
 */
export async function realQuiet(): Promise<void> {
  const step = 5;
  let quiet = 0;
  for (let waited = 0; waited < 20000; waited += step) {
    await new Promise<void>(resolve => setTimeout(resolve, step));
    quiet = extras.liveProcesses === 0 ? quiet + step : 0;
    if (quiet >= 80) return;
  }
  throw new Error('real CLI: the product did not go quiet');
}

// ---------------------------------------------------------------------------
// vscode
// ---------------------------------------------------------------------------

/** `**`, `*`, `?` and `{a,b}`, as in the harness. */
function globToRegExp(glob: string): RegExp {
  let out = '';
  for (let i = 0; i < glob.length; i++) {
    const ch = glob[i];
    if (ch === '*' && glob[i + 1] === '*') {
      if (glob[i + 2] === '/') {
        out += '(?:.*/)?';
        i += 2;
      } else {
        out += '.*';
        i += 1;
      }
    } else if (ch === '*') {
      out += '[^/]*';
    } else if (ch === '?') {
      out += '[^/]';
    } else if (ch === '{') {
      const close = glob.indexOf('}', i);
      if (close < 0) throw new Error(`host stand-in: unbalanced brace in glob ${glob}`);
      const options = glob.slice(i + 1, close).split(',');
      out += '(?:' + options.map(o => globToRegExp(o).source.slice(1, -1)).join('|') + ')';
      i = close;
    } else {
      out += ch.replace(/[.+^$()|[\]\\]/g, '\\$&');
    }
  }
  return new RegExp(`^${out}$`);
}

// Files of the open folders on the real disk. `.git` is not searched.
function findRealFiles(include: unknown, maxResults: number | undefined): Uri[] {
  if (typeof include !== 'string') throw new Error('host stand-in: findFiles takes a glob string');
  const pattern = globToRegExp(include);
  const found: Uri[] = [];
  const walk = (root: string, dir: string): void => {
    for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
      const full = path.join(dir, entry.name);
      if (entry.isDirectory()) {
        if (entry.name !== '.git') walk(root, full);
      } else if (pattern.test(path.relative(root, full))) {
        found.push(Uri.file(full));
      }
    }
  };
  for (const folder of world.host.folders) walk(folder.uri.fsPath, folder.uri.fsPath);
  found.sort((a, b) => a.fsPath.localeCompare(b.fsPath));
  return maxResults === undefined ? found : found.slice(0, maxResults);
}

/** The action with this title, as the item the product passed, or undefined. */
function picked(rest: unknown[], title: string | undefined): unknown {
  if (title === undefined) return undefined;
  for (const item of rest) {
    if (item === title) return item;
    if (item !== null && typeof item === 'object' && (item as { title?: unknown }).title === title) {
      return item;
    }
  }
  return undefined;
}

/** The `vscode` module of the harness, with the additions above. */
export function createVscodeStandIn(): unknown {
  const base = world.host.module() as any;

  const window = Object.create(base.window);
  window.showWarningMessage = (text: string, ...rest: unknown[]) => {
    // The harness records the call. The answer is the user's choice, at
    // once, or when the test gives it.
    void base.window.showWarningMessage(text, ...rest);
    if (!extras.holdWarnings) return Promise.resolve(picked(rest, extras.choice));
    return new Promise(resolve => {
      extras.openWarnings.push({ message: text, answer: title => resolve(picked(rest, title)) });
    });
  };
  window.createTerminal = (...createdWith: unknown[]) => {
    const record: TerminalRecord = { createdWith, sent: [], shown: 0 };
    extras.terminals.push(record);
    const first = createdWith[0];
    const name = typeof first === 'string' ? first : (first as { name?: string } | undefined)?.name;
    return {
      name: name ?? '',
      show: () => void record.shown++,
      hide: () => undefined,
      sendText: (text: string, addNewLine?: boolean) => void record.sent.push({ text, addNewLine }),
      dispose: () => undefined,
    };
  };

  const languages = Object.create(base.languages);
  languages.createDiagnosticCollection = (name: string) => {
    const entries = new Map<string, unknown[]>();
    extras.collections.push({ name, entries });
    const setOne = (uri: Uri, diagnostics: unknown[] | undefined): void => {
      if (diagnostics === undefined) entries.delete(uri.fsPath);
      else entries.set(uri.fsPath, diagnostics);
    };
    return {
      name,
      set: (target: Uri | Array<[Uri, unknown[] | undefined]>, diagnostics?: unknown[]) => {
        if (Array.isArray(target)) for (const [uri, list] of target) setOne(uri, list);
        else setOne(target, diagnostics);
      },
      delete: (uri: Uri) => void entries.delete(uri.fsPath),
      get: (uri: Uri) => entries.get(uri.fsPath),
      has: (uri: Uri) => entries.has(uri.fsPath),
      forEach: (callback: (uri: Uri, diagnostics: unknown[]) => unknown) => {
        for (const [file, list] of entries) callback(Uri.file(file), list);
      },
      clear: () => entries.clear(),
      dispose: () => entries.clear(),
    };
  };

  const workspace = Object.create(base.workspace);
  workspace.findFiles = async (include: unknown, exclude?: unknown, maxResults?: number) =>
    extras.realCli ? findRealFiles(include, maxResults) : base.workspace.findFiles(include, exclude, maxResults);
  workspace.fs = {
    readFile: async (uri: Uri) =>
      extras.realCli ? fs.promises.readFile(uri.fsPath) : base.workspace.fs.readFile(uri),
  };

  return { ...base, window, languages, workspace };
}

/* eslint-enable @typescript-eslint/no-explicit-any */

// ---------------------------------------------------------------------------
// What a test does and reads
// ---------------------------------------------------------------------------

/**
 * Call every handler registered with onDidSaveTextDocument for this file,
 * once each, with one document. The document holds the text the file has
 * now: on the in-memory disk when the file is there, on the real disk
 * otherwise. Returns at once. The promise resolves when every handler's own
 * promise has settled, with each outcome, and never rejects.
 */
export function startSave(file: string): Promise<Array<PromiseSettledResult<unknown>>> {
  if (world.host.listeners.save.length === 0) {
    throw new Error('host stand-in: activation registered no save handler');
  }
  const doc =
    world.files.read(file) !== undefined
      ? world.host.openDocument(file)
      : new TextDocument(Uri.file(file), fs.readFileSync(file, 'utf8'));
  return Promise.allSettled(world.host.listeners.save.map(async l => l(doc)));
}

/** What every diagnostic collection holds now, by collection name and file. */
export function diagnosticsNow(): Record<string, Record<string, unknown>> {
  const out: Record<string, Record<string, unknown>> = {};
  for (const { name, entries } of extras.collections) {
    const files: Record<string, unknown> = {};
    for (const [file, list] of entries) files[file] = JSON.parse(JSON.stringify(list));
    out[name] = files;
  }
  return out;
}

/**
 * What the status bar items show now: the text, the command a click runs and
 * the background color. These are the fields AC-12 and AC-24 give the normal
 * state and the error state.
 */
export function statusBarNow(): unknown[] {
  return world.host.statusBarItems.map(item =>
    JSON.parse(
      JSON.stringify({
        text: item.text,
        command: item.command ?? null,
        backgroundColor: item.backgroundColor ?? null,
      }),
    ),
  );
}
