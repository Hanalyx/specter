// @spec spec-vscode
//
// Stand-ins for the spec index contract tests (spec-vscode C-37, AC-91 to
// AC-97). SPEC-INDEX-INTERFACE.md, beside this file, is the short description of
// what they recognize. This file is the long one.
//
// Three stand-ins, one shared `world`:
//
//   files  An in-memory file tree laid over `fs`. It answers accessSync,
//          existsSync, statSync, readFileSync, readFile and promises.readFile
//          for any path whose first segment it holds, and passes every other
//          path to the real `fs`.
//          The product finds a manifest by walking up with accessSync and
//          statSync, so this is what makes /A/specter.yaml discoverable.
//          The hover verdict tests (C-38, HOVER-INTERFACE.md) also use it to
//          count the reads the product attempts, to make one file fail on
//          read and to hold one asynchronous read.
//          The test save tests (C-39, TEST-SAVE-INTERFACE.md) use what the
//          host records: every notification with its arguments, the status
//          bar items, the registered tree views with their change events,
//          and the decorations set on a visible editor.
//
//   cli    Replaces child_process.execFile, the one call SpecterClient makes.
//          The real client runs above it: argument building, the queue, the
//          JSON reading and the key conversion. It answers by command, by
//          working directory and by file path, with the documents the real
//          CLI writes. A request it has no script for is recorded in
//          `unexpected` and fails as a spawn error.
//          The breaking-change tests (C-40, BREAKING-CHANGE-INTERFACE.md)
//          also script the `diff` answer by file and hold it.
//
//   host   The `vscode` module. It records what activation registers and
//          dispatches a request to every registered provider whose selector
//          matches the document, the way the editor does.
//
// The module holds state, so a test must take `world` from a require() made
// after jest.resetModules(). The fixture builders at the end are pure and can
// be imported normally.

import * as path from 'path';
import { promisify } from 'util';

// ---------------------------------------------------------------------------
// Files
// ---------------------------------------------------------------------------

/**
 * One read of a file that the test asked the file stand-in to hold. The
 * outcome of the read is fixed when the product asks: the text the file held
 * then, or the failure. It reaches the product only on release().
 */
export class HeldRead {
  private waiting: (() => void) | null = null;
  private arrived = false;

  constructor(readonly file: string) {}

  /** Called by the stand-in when the matching read arrives. */
  attach(): Promise<void> {
    this.arrived = true;
    return new Promise<void>(resolve => {
      this.waiting = resolve;
    });
  }

  hasArrived(): boolean {
    return this.arrived;
  }

  release(): void {
    if (!this.waiting) throw new Error(`file stand-in: nothing to release, no read arrived for ${this.file}`);
    const waiting = this.waiting;
    this.waiting = null;
    waiting();
  }
}

export class VirtualFiles {
  private readonly contents = new Map<string, string>();
  private readHolds: HeldRead[] = [];
  private readonly unreadable = new Set<string>();
  /**
   * Every read the product attempted through an `fs` entry point of the
   * overlay or through `vscode.workspace.fs.readFile`, in order, by path.
   * A failed read is listed too. The test's own reads, through read() and
   * the host's openDocument(), are not listed.
   */
  readonly readAttempts: string[] = [];

  write(file: string, text: string): void {
    if (!path.isAbsolute(file)) throw new Error(`file stand-in: ${file} is not absolute`);
    this.contents.set(file, text);
  }

  remove(file: string): void {
    this.contents.delete(file);
    this.unreadable.delete(file);
  }

  /** Move a file, as a rename on disk does. The old path no longer exists. */
  rename(from: string, to: string): void {
    const text = this.contents.get(from);
    if (text === undefined) throw new Error(`file stand-in: no such file ${from}`);
    if (!path.isAbsolute(to)) throw new Error(`file stand-in: ${to} is not absolute`);
    this.contents.delete(from);
    this.contents.set(to, text);
  }

  /**
   * The file stays on disk, but every read of it by the product fails with
   * EACCES, as for a file whose read permission was removed. It still
   * exists for existsSync, statSync and an accessSync that does not ask for
   * read access.
   */
  makeUnreadable(file: string): void {
    if (!this.contents.has(file)) throw new Error(`file stand-in: no such file ${file}`);
    this.unreadable.add(file);
  }

  isUnreadable(file: string): boolean {
    return this.unreadable.has(file);
  }

  /**
   * Hold the next read of this file that the product makes through an
   * asynchronous entry point: fs.readFile, fs.promises.readFile or
   * vscode.workspace.fs.readFile. One read only. fs.readFileSync returns at
   * once and cannot be held: it does not use up the hold.
   */
  holdNextRead(file: string): HeldRead {
    const handle = new HeldRead(file);
    this.readHolds.push(handle);
    return handle;
  }

  /**
   * Stop waiting for a read that never came, so a later read of the file is
   * answered normally. A hold whose read has arrived is not affected.
   */
  dropReadHold(handle: HeldRead): void {
    this.readHolds = this.readHolds.filter(h => h !== handle);
  }

  /**
   * Called by the asynchronous read entry points once the outcome of a read
   * is fixed. Resolves when that outcome may be delivered.
   */
  gate(file: string): Promise<void> {
    const at = this.readHolds.findIndex(h => h.file === file);
    if (at < 0) return Promise.resolve();
    const [handle] = this.readHolds.splice(at, 1);
    return handle.attach();
  }

  /** Called by the stand-ins for each read the product attempts. */
  noteRead(file: string): void {
    this.readAttempts.push(file);
  }

  /** How many reads of this file the product has attempted so far. */
  readsOf(file: string): number {
    return this.readAttempts.filter(f => f === file).length;
  }

  read(file: string): string | undefined {
    return this.contents.get(file);
  }

  isFile(p: string): boolean {
    return this.contents.has(p);
  }

  isDirectory(p: string): boolean {
    const prefix = p.replace(/\/+$/, '') + '/';
    for (const file of this.contents.keys()) {
      if (file.startsWith(prefix)) return true;
    }
    return false;
  }

  /** True when the path lies under a top-level directory this tree holds. */
  owns(p: string): boolean {
    const top = p.split('/')[1];
    if (!top) return false;
    for (const file of this.contents.keys()) {
      if (file.split('/')[1] === top) return true;
    }
    return false;
  }

  list(): string[] {
    return Array.from(this.contents.keys()).sort();
  }
}

/* eslint-disable @typescript-eslint/no-explicit-any */

/**
 * The `fs` module with the virtual tree laid over its read-only calls.
 *
 * Served from the tree: accessSync, existsSync, statSync, readFileSync,
 * readFile and promises.readFile. Each of the three read calls is counted in
 * `world.files.readAttempts` and fails with EACCES for a file made
 * unreadable.
 *
 * Counted and then passed to the real `fs`, where a path of the tree does
 * not exist: openSync, open, promises.open and createReadStream. They are
 * counted so that a product reading a file that way is seen to try.
 */
export function createFsOverlay(actual: any): any {
  const missing = (syscall: string, p: string): Error =>
    Object.assign(new Error(`ENOENT: no such file or directory, ${syscall} '${p}'`), {
      code: 'ENOENT',
      errno: -2,
      syscall,
      path: p,
    });
  const denied = (syscall: string, p: string): Error =>
    Object.assign(new Error(`EACCES: permission denied, ${syscall} '${p}'`), {
      code: 'EACCES',
      errno: -13,
      syscall,
      path: p,
    });
  const virtual = (p: unknown): p is string => typeof p === 'string' && world.files.owns(p);
  const present = (p: string): boolean => world.files.isFile(p) || world.files.isDirectory(p);
  // One counted read of a file of the tree, in the encoding the caller asked for.
  const readCounted = (p: string, options: unknown): unknown => {
    world.files.noteRead(p);
    if (world.files.isUnreadable(p)) throw denied('open', p);
    const text = world.files.read(p);
    if (text === undefined) throw missing('open', p);
    const encoding = typeof options === 'string' ? options : (options as { encoding?: string } | undefined)?.encoding;
    return encoding ? text : Buffer.from(text, 'utf8');
  };
  const countedOnly = (name: string, from: any) => (p: unknown, ...rest: unknown[]): unknown => {
    if (virtual(p)) world.files.noteRead(p);
    return from[name](p, ...rest);
  };

  return {
    ...actual,
    accessSync(p: unknown, mode?: number): void {
      if (!virtual(p)) return actual.accessSync(p, mode);
      if (!present(p)) throw missing('access', p);
      if (world.files.isUnreadable(p) && ((mode ?? 0) & actual.constants.R_OK) !== 0) throw denied('access', p);
    },
    existsSync(p: unknown): boolean {
      if (!virtual(p)) return actual.existsSync(p);
      return present(p);
    },
    statSync(p: unknown, options?: unknown): unknown {
      if (!virtual(p)) return actual.statSync(p, options);
      if (!present(p)) throw missing('stat', p);
      const file = world.files.isFile(p);
      return {
        isFile: () => file,
        isDirectory: () => !file,
        isSymbolicLink: () => false,
        size: file ? (world.files.read(p) ?? '').length : 0,
      };
    },
    readFileSync(p: unknown, options?: unknown): unknown {
      if (!virtual(p)) return actual.readFileSync(p, options);
      return readCounted(p, options);
    },
    readFile(p: unknown, ...rest: unknown[]): void {
      if (!virtual(p)) return actual.readFile(p, ...rest);
      const callback = rest[rest.length - 1] as (err: unknown, data?: unknown) => void;
      const options = rest.length > 1 ? rest[0] : undefined;
      // The attempt is counted now. The answer comes on a later turn.
      let outcome: { err: unknown } | { data: unknown };
      try {
        outcome = { data: readCounted(p, options) };
      } catch (err) {
        outcome = { err };
      }
      void world.files
        .gate(p)
        .then(() => setImmediate(() => ('err' in outcome ? callback(outcome.err) : callback(null, outcome.data))));
    },
    openSync: countedOnly('openSync', actual),
    open: countedOnly('open', actual),
    createReadStream: countedOnly('createReadStream', actual),
    promises: {
      ...actual.promises,
      readFile: async (p: unknown, options?: unknown): Promise<unknown> => {
        if (!virtual(p)) return actual.promises.readFile(p, options);
        let outcome: { err: unknown } | { data: unknown };
        try {
          outcome = { data: readCounted(p, options) };
        } catch (err) {
          outcome = { err };
        }
        await world.files.gate(p);
        if ('err' in outcome) throw outcome.err;
        return outcome.data;
      },
      open: countedOnly('open', actual.promises),
    },
  };
}

// ---------------------------------------------------------------------------
// CLI
// ---------------------------------------------------------------------------

export interface CliRequest {
  seq: number;
  command: 'coverage' | 'parse' | 'check' | 'diff' | 'unrecognized';
  args: string[];
  cwd: string;
  /** Absolute path of the file a parse request names, or a diff request compares. */
  file?: string;
  state: 'open' | 'held' | 'answered';
  /** The client called kill() on the process, as dispose() does. */
  killed: boolean;
}

type Answer =
  // `asNode`: the error of a non-zero exit carries the message Node gives it,
  // `Command failed: <command>`, a line break and the stderr text.
  | { kind: 'exit'; stdout: string; stderr: string; exitCode: number; asNode?: boolean }
  // `errno`: the process object gets this value as its `exitCode`, as in Node.
  | { kind: 'spawn-error'; message: string; code: string; errno?: number }
  // The process started and a signal ended it: it has no exit code.
  | { kind: 'signal'; stdout: string; stderr: string; signal: string };

type ExecCallback = (err: unknown, stdout: string, stderr: string) => void;

/**
 * One request the test asked the stand-in to hold. The answer is fixed when
 * the request arrives, from the scripts in force at that moment, and reaches
 * the client only on release().
 */
export class HeldRequest {
  private request: CliRequest | null = null;
  private deliver: (() => void) | null = null;

  constructor(readonly description: string) {}

  /** Called by the stand-in when the matching request arrives. */
  attach(request: CliRequest, deliver: () => void): void {
    this.request = request;
    this.deliver = deliver;
  }

  hasArrived(): boolean {
    return this.request !== null;
  }

  wasKilled(): boolean {
    return this.request?.killed ?? false;
  }

  /**
   * Let the held process finish. After a kill() it finishes the way a killed
   * child does: the callback gets the output it had written and an error
   * that carries `killed: true` and no exit code.
   */
  release(): void {
    if (!this.deliver) {
      throw new Error(`CLI stand-in: nothing to release, no request arrived for ${this.description}`);
    }
    const deliver = this.deliver;
    this.deliver = null;
    deliver();
  }
}

/**
 * The most CLI requests one test may start before the stand-in takes the
 * product to be running away. The busiest test of the extension suite
 * starts 14 requests with the product as it was when the cap was set, and
 * 21 with a change that passed every test save test.
 */
export const CLI_CALL_CAP = 200;

export class CliStandIn {
  readonly requests: CliRequest[] = [];
  /**
   * How many requests this stand-in answers. A product that keeps starting
   * CLI calls would otherwise never let a test end: every call gets its
   * answer on the next turn, and the product starts the next one. Past this
   * number the stand-in holds each further request and never answers it, so
   * the product waits, and world.settle() fails with the text of `runaway`.
   * A rejected call would not stop such a product: a failed run can be
   * retried just as fast.
   */
  callCap = CLI_CALL_CAP;
  /**
   * Null until the cap is passed. Then a sentence that names the count, the
   * commands and the last request. world.settle() throws it. A test file
   * should also assert that it is null when a test ends, and should not
   * deactivate a product that ran away: a canceled call can make it loop
   * without ever calling the stand-in again.
   */
  runaway: string | null = null;
  /** Requests with no script. A test fails when this is not empty. */
  readonly unexpected: string[] = [];
  /**
   * Two live processes in one working directory at once, which C-04
   * forbids. A process is live from the execFile call until its callback
   * runs, whether the stand-in will answer it on the next turn (open) or
   * the test is holding it (held). A process the client killed is not
   * live: the client has let go of it, and the folder-replacement tests
   * keep one held past the start of the folder's next client.
   *
   * This is separate from isIdle(), which only tells settle() whether an
   * answer is still on its way.
   */
  readonly overlaps: string[] = [];

  private readonly selectedScripts = new Map<string, Answer>();

  selectedReturns(cwd: string, verb: string, selector: string, stdout: string, exitCode: number): void {
    this.selectedScripts.set(JSON.stringify([cwd, verb, selector]), { kind: 'exit', stdout, stderr: '', exitCode });
  }

  private readonly coverageScripts = new Map<string, Answer>();
  private readonly parseScripts = new Map<string, Answer>();
  private readonly diffScripts = new Map<string, Answer>();
  private holds: Array<{ matches: (r: CliRequest) => boolean; handle: HeldRequest }> = [];
  private seq = 0;

  // -- Scripting ------------------------------------------------------------

  /** `coverage --json` run in `cwd` writes this document. */
  coverageReturns(cwd: string, document: unknown): void {
    const failing = (document as { summary?: { failing?: number } }).summary?.failing ?? 0;
    const refused = (document as { stop_reason?: unknown }).stop_reason !== undefined;
    this.coverageScripts.set(cwd, {
      kind: 'exit',
      stdout: JSON.stringify(document, null, 2) + '\n',
      stderr: '',
      // The real CLI exits 1 on a failing threshold and on a refusal. The
      // client does not read the code (C-30). It is set for fidelity only.
      exitCode: failing > 0 || refused ? 1 : 0,
    });
  }

  /** `coverage --json` run in `cwd` never starts: the spawn fails. */
  coverageFailsToSpawn(cwd: string): void {
    this.coverageScripts.set(cwd, {
      kind: 'spawn-error',
      message: `spawn ${world.binaryPath} EACCES`,
      code: 'EACCES',
    });
  }

  /**
   * `coverage --json` run in `cwd` writes no document: stdout is empty, one
   * line goes to stderr and the exit code is 2. The client rejects, because
   * there is nothing to read (C-30).
   */
  coverageWritesNoDocument(cwd: string): void {
    this.coverageScripts.set(cwd, {
      kind: 'exit',
      stdout: '',
      stderr: 'specter: internal error\n',
      exitCode: 2,
    });
  }

  /**
   * `coverage --json` run in `cwd` ends the way a run the client canceled
   * ends: the client rejects with the error whose message is `aborted`.
   *
   * This is the one synthetic answer in the stand-in. The real client makes
   * that error only inside dispose(), and the product calls dispose() only
   * on deactivation and on folder removal, both of which also end the
   * folder. AC-92 needs a canceled run on a folder that stays activated, so
   * the error is injected here, one layer down, as a spawn-level failure.
   */
  coverageIsCanceled(cwd: string): void {
    this.coverageScripts.set(cwd, { kind: 'spawn-error', message: 'aborted', code: 'ABORT_ERR' });
  }

  /** `parse --json <file>` writes this document. Exit 1 when `ok` is false. */
  parseReturns(file: string, document: { ok: boolean }): void {
    this.parseScripts.set(file, {
      kind: 'exit',
      stdout: JSON.stringify(document, null, 2) + '\n',
      stderr: '',
      exitCode: document.ok ? 0 : 1,
    });
  }

  /**
   * `parse --json <file>` writes no document, as the real CLI does for a
   * file it cannot open: the message goes to stderr, stdout is empty and the
   * exit code is 1. The client rejects, because there is nothing to read.
   */
  parseWritesNoDocument(file: string): void {
    this.parseScripts.set(file, {
      kind: 'exit',
      stdout: '',
      stderr: `FAIL ${file}: open ${file}: permission denied\n`,
      exitCode: 1,
    });
  }

  /** Hold the next `parse --json` request for this file. One request only. */
  holdNextParse(file: string): HeldRequest {
    const handle = new HeldRequest(`parse --json ${file}`);
    this.holds.push({ matches: r => r.command === 'parse' && r.file === file, handle });
    return handle;
  }

  /**
   * Hold the first `parse --json` request for this file that starts after a
   * `coverage --json` answer has been delivered in the same directory, where
   * that coverage request itself started after this call. A parse that
   * starts before then, such as the one a save runs for its own diagnostics,
   * is answered as usual. One request only.
   */
  holdNextParseAfterCoverage(file: string): HeldRequest {
    const armedAt = this.seq;
    const handle = new HeldRequest(`parse --json ${file}, after the next coverage answer`);
    this.holds.push({
      matches: r =>
        r.command === 'parse' &&
        r.file === file &&
        this.requests.some(
          c => c.command === 'coverage' && c.cwd === r.cwd && c.seq > armedAt && c.state === 'answered',
        ),
      handle,
    });
    return handle;
  }

  /** Hold the next `coverage --json` request run in this directory. */
  holdNextCoverage(cwd: string): HeldRequest {
    const handle = new HeldRequest(`coverage --json in ${cwd}`);
    this.holds.push({ matches: r => r.command === 'coverage' && r.cwd === cwd, handle });
    return handle;
  }

  /**
   * `diff` for this file ends with this exit code (spec-vscode C-40). With
   * no script, `diff` exits 1, as the real CLI does outside a Git
   * repository.
   *
   * Exit codes 0 and 10 write nothing to stderr, as the real CLI. Every
   * other code writes two lines there. The error of a non-zero exit carries
   * the message Node gives it: `Command failed: <command>`, a line break and
   * the stderr text.
   *
   * Exit code 10 is the code of `diff --exit-code` for a breaking change. A
   * request without `--exit-code` gets exit 0 for that script, because the
   * real CLI signals a breaking change through its exit code only when the
   * flag is present (spec-diff C-14).
   */
  diffExits(file: string, exitCode: number): void {
    const stderr =
      exitCode === 0 || exitCode === 10 ? '' : `error comparing ${file}@HEAD: scripted failure\n  detail on a second line\n`;
    this.diffScripts.set(file, { kind: 'exit', stdout: '', stderr, exitCode, asNode: true });
  }

  /**
   * `diff` for this file never starts: the spawn fails with EACCES. As in
   * Node, the process object gets the errno, -13, as its `exitCode`.
   */
  diffFailsToSpawn(file: string): void {
    this.diffScripts.set(file, {
      kind: 'spawn-error',
      message: `spawn ${world.binaryPath} EACCES`,
      code: 'EACCES',
      errno: -13,
    });
  }

  /**
   * `diff` for this file starts and is ended by SIGKILL from outside. The
   * client did not call kill(). The callback gets what Node gives for such a
   * child: an error with `code: null`, `signal: 'SIGKILL'` and
   * `killed: false`, whose message is `Command failed: <command>` and a line
   * break. The process object keeps `exitCode: null` and gets
   * `signalCode: 'SIGKILL'`.
   */
  diffEndsBySignal(file: string): void {
    this.diffScripts.set(file, { kind: 'signal', stdout: '', stderr: '', signal: 'SIGKILL' });
  }

  /** Hold the next `diff` request that compares this file. One request only. */
  holdNextDiff(file: string): HeldRequest {
    const handle = new HeldRequest(`diff ${file}`);
    this.holds.push({ matches: r => r.command === 'diff' && r.file === file, handle });
    return handle;
  }

  /**
   * Stop waiting for a request that never came, so a later request for the
   * same file or directory is answered normally. A hold whose request has
   * arrived is not affected.
   */
  dropHold(handle: HeldRequest): void {
    this.holds = this.holds.filter(h => h.handle !== handle);
  }

  // -- Observation ----------------------------------------------------------

  /** The directories a coverage report is scripted for. */
  coverageDirectories(): string[] {
    return Array.from(this.coverageScripts.keys());
  }

  /** True when no request is waiting for an answer the stand-in will give. */
  isIdle(): boolean {
    return !this.requests.some(r => r.state === 'open');
  }

  requestsFor(command: CliRequest['command'], where?: { cwd?: string; file?: string }): CliRequest[] {
    return this.requests.filter(
      r =>
        r.command === command &&
        (where?.cwd === undefined || r.cwd === where.cwd) &&
        (where?.file === undefined || r.file === where.file),
    );
  }

  // -- child_process.execFile -----------------------------------------------

  execFile(binary: string, ...rest: unknown[]): unknown {
    const callback = rest.find(a => typeof a === 'function') as ExecCallback | undefined;
    const args = (Array.isArray(rest[0]) ? rest[0] : []) as string[];
    const options = (rest.find(a => a !== null && typeof a === 'object' && !Array.isArray(a)) ?? {}) as {
      cwd?: string;
      signal?: AbortSignal;
    };

    const request: CliRequest = {
      seq: ++this.seq,
      command: 'unrecognized',
      args,
      cwd: options.cwd ?? '',
      state: 'open',
      killed: false,
    };
    const answer = this.answerFor(binary, request);

    const live = this.requests.find(r => r.cwd === request.cwd && r.state !== 'answered' && !r.killed);
    if (live) {
      this.overlaps.push(
        `${describeRequest(request)} started while ${describeRequest(live)} was still running`,
      );
    }
    this.requests.push(request);
    const overTheCap = this.requests.length > this.callCap;
    if (overTheCap && this.runaway === null) this.runaway = this.describeRunaway(request);

    const proc = {
      pid: 4000 + request.seq,
      exitCode: null as number | null,
      killed: false,
      kill: (): boolean => {
        request.killed = true;
        proc.killed = true;
        return true;
      },
    };

    // The caller can also cancel through the `signal` option of execFile.
    // The process then counts as killed, and it ends the way Node ends such
    // a child: the callback gets an AbortError.
    let aborted = false;
    const abort = (): void => {
      aborted = true;
      request.killed = true;
      proc.killed = true;
    };
    if (options.signal?.aborted) abort();
    else options.signal?.addEventListener('abort', abort, { once: true });

    const deliver = (): void => {
      request.state = 'answered';
      if (!callback) return;
      if (answer.kind === 'spawn-error') {
        if (answer.errno !== undefined) {
          // The fields Node puts on the error of a process it could not start.
          proc.exitCode = answer.errno;
          const fields = { code: answer.code, errno: answer.errno, syscall: `spawn ${binary}`, path: binary, spawnargs: args };
          callback(Object.assign(new Error(answer.message), fields), '', '');
          return;
        }
        callback(Object.assign(new Error(answer.message), { code: answer.code }), '', '');
        return;
      }
      if (aborted) {
        callback(
          Object.assign(new Error('The operation was aborted'), { name: 'AbortError', code: 'ABORT_ERR' }),
          answer.stdout,
          answer.stderr,
        );
        return;
      }
      if (request.killed) {
        callback(
          Object.assign(new Error('Command failed'), { killed: true, code: null, signal: 'SIGTERM' }),
          answer.stdout,
          answer.stderr,
        );
        return;
      }
      if (answer.kind === 'signal') {
        Object.assign(proc, { signalCode: answer.signal });
        callback(
          Object.assign(new Error(`Command failed: ${binary} ${args.join(' ')}\n${answer.stderr}`), {
            killed: false,
            code: null,
            signal: answer.signal,
            cmd: `${binary} ${args.join(' ')}`,
          }),
          answer.stdout,
          answer.stderr,
        );
        return;
      }
      proc.exitCode = answer.exitCode;
      const failure = `Command failed: ${binary} ${args.join(' ')}` + (answer.asNode ? `\n${answer.stderr}` : '');
      const err =
        answer.exitCode === 0
          ? null
          : Object.assign(new Error(failure), {
              code: answer.exitCode,
              ...(answer.asNode ? { killed: false, signal: null, cmd: `${binary} ${args.join(' ')}` } : {}),
            });
      callback(err, answer.stdout, answer.stderr);
    };

    if (overTheCap) {
      // Held for good: no test has a handle to release it.
      request.state = 'held';
      return proc;
    }

    const held = this.holds.findIndex(h => h.matches(request));
    if (held >= 0) {
      const [{ handle }] = this.holds.splice(held, 1);
      request.state = 'held';
      handle.attach(request, deliver);
    } else {
      // A process answers on a later turn of the event loop, never inside
      // the call that started it.
      setImmediate(deliver);
    }
    return proc;
  }

  private describeRunaway(last: CliRequest): string {
    const counts = new Map<string, number>();
    for (const r of this.requests) counts.set(r.command, (counts.get(r.command) ?? 0) + 1);
    const byCommand = Array.from(counts, ([command, n]) => `${command} ${n}`).join(', ');
    return (
      `CLI stand-in: runaway. The product started more than ${this.callCap} CLI requests in one test ` +
      `(${byCommand}). The stand-in holds every further request and does not answer it. ` +
      `The first request it held was ${describeRequest(last)}.`
    );
  }

  private answerFor(binary: string, request: CliRequest): Answer {
    const unrecognized = (why: string): Answer => {
      const text = `${why}: ${binary} ${request.args.join(' ')} (cwd ${request.cwd || 'not given'})`;
      this.unexpected.push(text);
      return { kind: 'spawn-error', message: `CLI stand-in: ${text}`, code: 'ESTANDIN' };
    };

    if (binary !== world.binaryPath) return unrecognized('not the Specter binary');
    if (!request.cwd) return unrecognized('no working directory');
    const [command] = request.args;
    const json = request.args.includes('--json');

    if (json) {
      for (const arg of request.args.slice(1)) {
        const answer = this.selectedScripts.get(JSON.stringify([request.cwd, command, arg]));
        if (answer) return answer;
      }
    }
    if (command === 'coverage' && json) {
      request.command = 'coverage';
      return this.coverageScripts.get(request.cwd) ?? unrecognized('no coverage report is scripted for this directory');
    }

    if (command === 'parse' && json) {
      request.command = 'parse';
      const operands = request.args.slice(1).filter(a => !a.startsWith('--'));
      if (operands.length !== 1) return unrecognized('parse takes exactly one file');
      // The real CLI resolves a relative operand against its own directory.
      request.file = path.resolve(request.cwd, operands[0]);
      return this.parseScripts.get(request.file) ?? unrecognized(`no parse answer is scripted for ${request.file}`);
    }

    if (command === 'check' && json) {
      request.command = 'check';
      return {
        kind: 'exit',
        stdout: JSON.stringify({ diagnostics: null, summary: { errors: 0, warnings: 0, info: 0 } }, null, 2) + '\n',
        stderr: '',
        exitCode: 0,
      };
    }

    if (command === 'diff') {
      request.command = 'diff';
      // The compared file is the last operand. `<file>@<ref>` comes before it.
      const operands = request.args.slice(1).filter(a => !a.startsWith('--'));
      if (operands.length > 0) request.file = path.resolve(request.cwd, operands[operands.length - 1]);
      const scripted = request.file === undefined ? undefined : this.diffScripts.get(request.file);
      if (scripted) {
        const breaking = scripted.kind === 'exit' && scripted.exitCode === 10;
        return breaking && !request.args.includes('--exit-code') ? { ...scripted, exitCode: 0 } : scripted;
      }
      // What the real CLI does outside a git repository.
      return {
        kind: 'exit',
        stdout: '',
        stderr: `error reading ${request.args[1]}: git show failed: exit status 128\n`,
        exitCode: 1,
      };
    }

    return unrecognized('unrecognized command');
  }
}

function describeRequest(r: CliRequest): string {
  return `#${r.seq} ${r.args.join(' ')} (cwd ${r.cwd})`;
}

/** The `child_process` module with execFile and execFileSync replaced. */
export function createChildProcessStandIn(actual: any): any {
  return {
    ...actual,
    execFile: (binary: string, ...rest: unknown[]) => world.cli.execFile(binary, ...rest),
    execFileSync: (binary: string, args: string[] = []) => {
      const text = `execFileSync ${binary} ${args.join(' ')}`;
      world.cli.unexpected.push(text);
      throw new Error(`CLI stand-in: ${text} is not scripted`);
    },
  };
}

// ---------------------------------------------------------------------------
// Timers
// ---------------------------------------------------------------------------

/**
 * The `timers` module with its timer functions sent to the global ones.
 *
 * Jest fake timers replace the global setTimeout and setInterval, and leave
 * the functions a module gets from `require('timers')` on the wall clock. A
 * test that mocks `timers` with this stand-in puts both on one clock: each
 * call goes to whatever the global function is when the call is made.
 * `util.promisify` of its setTimeout gives the promise form of the global
 * one, and its `promises` member is the stand-in below. setImmediate and
 * clearImmediate are passed through unchanged.
 */
export function createTimersStandIn(actual: any): any {
  const setTimeoutStandIn = (...args: unknown[]): unknown => (globalThis.setTimeout as any)(...args);
  Object.defineProperty(setTimeoutStandIn, promisify.custom, {
    get: () => (globalThis.setTimeout as any)[promisify.custom],
  });
  return {
    ...actual,
    setTimeout: setTimeoutStandIn,
    clearTimeout: (timer: unknown) => (globalThis.clearTimeout as any)(timer),
    setInterval: (...args: unknown[]) => (globalThis.setInterval as any)(...args),
    clearInterval: (timer: unknown) => (globalThis.clearInterval as any)(timer),
    promises: createTimersPromisesStandIn(actual.promises),
  };
}

/**
 * The `timers/promises` module with setTimeout and scheduler.wait built on
 * the global setTimeout, for the same reason. Both honor the `signal`
 * option. setImmediate, setInterval and scheduler.yield of this module are
 * passed through unchanged, so its setInterval stays on the wall clock.
 */
export function createTimersPromisesStandIn(actual: any): any {
  const aborted = (signal: AbortSignal): Error =>
    Object.assign(new Error('The operation was aborted'), { name: 'AbortError', code: 'ABORT_ERR', cause: signal.reason });
  const wait = <T>(delay?: number, value?: T, options?: { signal?: AbortSignal }): Promise<T> =>
    new Promise<T>((resolve, reject) => {
      const signal = options?.signal;
      if (signal?.aborted) {
        reject(aborted(signal));
        return;
      }
      const onAbort = (): void => {
        globalThis.clearTimeout(timer);
        reject(aborted(signal as AbortSignal));
      };
      const timer = globalThis.setTimeout(() => {
        signal?.removeEventListener('abort', onAbort);
        resolve(value as T);
      }, delay);
      signal?.addEventListener('abort', onAbort, { once: true });
    });
  return {
    ...actual,
    setTimeout: wait,
    scheduler: {
      ...actual.scheduler,
      wait: (delay?: number, options?: { signal?: AbortSignal }) => wait(delay, undefined, options),
      // yield is defined on the prototype, so the spread above drops it.
      yield: actual.scheduler.yield.bind(actual.scheduler),
    },
  };
}

// ---------------------------------------------------------------------------
// Host: value classes
// ---------------------------------------------------------------------------

export class Position {
  constructor(readonly line: number, readonly character: number) {}
}

export class Range {
  readonly start: Position;
  readonly end: Position;

  constructor(a: Position | number, b: Position | number, c?: number, d?: number) {
    if (typeof a === 'number') {
      this.start = new Position(a, b as number);
      this.end = new Position(c as number, d as number);
    } else {
      this.start = a;
      this.end = b as Position;
    }
  }

  intersection(other: Range): Range | undefined {
    const later = (p: Position, q: Position): Position =>
      p.line > q.line || (p.line === q.line && p.character >= q.character) ? p : q;
    const earlier = (p: Position, q: Position): Position => (later(p, q) === p ? q : p);
    const start = later(this.start, other.start);
    const end = earlier(this.end, other.end);
    if (later(start, end) === start && (start.line !== end.line || start.character !== end.character)) {
      return undefined;
    }
    return new Range(start, end);
  }
}

export class Uri {
  readonly scheme = 'file';
  readonly path: string;

  private constructor(readonly fsPath: string) {
    this.path = fsPath;
  }

  static file(fsPath: string): Uri {
    return new Uri(fsPath);
  }

  toString(): string {
    return `file://${this.fsPath}`;
  }
}

class Location {
  readonly range: Range;

  constructor(readonly uri: Uri, at: Range | Position) {
    this.range = at instanceof Range ? at : new Range(at, at);
  }
}

class MarkdownString {
  constructor(public value = '') {}

  appendMarkdown(text: string): this {
    this.value += text;
    return this;
  }

  appendText(text: string): this {
    this.value += text;
    return this;
  }
}

class Hover {
  constructor(readonly contents: unknown, readonly range?: Range) {}
}

class CompletionItem {
  insertText?: unknown;
  detail?: string;
  documentation?: unknown;
  sortText?: string;
  filterText?: string;

  constructor(readonly label: string | { label: string }, readonly kind?: number) {}
}

class CompletionList {
  constructor(readonly items: CompletionItem[] = [], readonly isIncomplete = false) {}
}

class CodeLens {
  constructor(readonly range: Range, public command?: { title: string; command: string; arguments?: unknown[] }) {}
}

class CodeAction {
  edit?: unknown;
  diagnostics?: unknown[];
  isPreferred?: boolean;

  constructor(readonly title: string, readonly kind?: unknown) {}
}

class Diagnostic {
  source?: string;

  constructor(readonly range: Range, readonly message: string, readonly severity?: number) {}
}

class ThemeColor {
  constructor(readonly id: string) {}
}

class ThemeIcon {
  constructor(readonly id: string, readonly color?: ThemeColor) {}
}

class TreeItem {
  constructor(readonly label: unknown, readonly collapsibleState?: number) {}
}

class WorkspaceEdit {
  readonly edits: unknown[] = [];

  insert(uri: Uri, position: Position, text: string): void {
    this.edits.push({ kind: 'insert', uri, position, text });
  }

  delete(uri: Uri, range: Range): void {
    this.edits.push({ kind: 'delete', uri, range });
  }

  replace(uri: Uri, range: Range, text: string): void {
    this.edits.push({ kind: 'replace', uri, range, text });
  }
}

class EventEmitter<T> {
  private readonly listeners = new Set<(e: T) => unknown>();

  readonly event = (listener: (e: T) => unknown): { dispose(): void } => {
    this.listeners.add(listener);
    return { dispose: () => void this.listeners.delete(listener) };
  };

  fire(e: T): void {
    for (const listener of Array.from(this.listeners)) listener(e);
  }

  dispose(): void {
    this.listeners.clear();
  }
}

// ---------------------------------------------------------------------------
// Host: documents and selectors
// ---------------------------------------------------------------------------

const LANGUAGE_BY_EXTENSION: Record<string, string> = {
  '.yaml': 'yaml',
  '.yml': 'yaml',
  '.ts': 'typescript',
  '.js': 'javascript',
  '.go': 'go',
  '.py': 'python',
};

export class TextDocument {
  readonly fileName: string;
  readonly languageId: string;
  private readonly lines: string[];

  constructor(readonly uri: Uri, private readonly text: string) {
    this.fileName = uri.fsPath;
    this.languageId = LANGUAGE_BY_EXTENSION[path.extname(uri.fsPath)] ?? 'plaintext';
    this.lines = text.split(/\r?\n/);
  }

  get lineCount(): number {
    return this.lines.length;
  }

  /** The whole text when no range is given, as in the editor. */
  getText(range?: Range): string {
    if (!range) return this.text;
    return this.text.slice(this.offsetAt(range.start), this.offsetAt(range.end));
  }

  lineAt(at: number | Position): {
    lineNumber: number;
    text: string;
    range: Range;
    rangeIncludingLineBreak: Range;
    isEmptyOrWhitespace: boolean;
  } {
    const lineNumber = typeof at === 'number' ? at : at.line;
    if (lineNumber < 0 || lineNumber >= this.lines.length) {
      throw new Error(`Illegal value for \`line\`: ${lineNumber} in ${this.fileName}`);
    }
    const text = this.lines[lineNumber];
    const last = lineNumber === this.lines.length - 1;
    return {
      lineNumber,
      text,
      range: new Range(lineNumber, 0, lineNumber, text.length),
      rangeIncludingLineBreak: last
        ? new Range(lineNumber, 0, lineNumber, text.length)
        : new Range(lineNumber, 0, lineNumber + 1, 0),
      isEmptyOrWhitespace: text.trim() === '',
    };
  }

  offsetAt(position: Position): number {
    let offset = 0;
    for (let i = 0; i < position.line && i < this.lines.length; i++) {
      offset = this.text.indexOf('\n', offset) + 1;
    }
    return offset + position.character;
  }

  positionAt(offset: number): Position {
    const before = this.text.slice(0, offset).split('\n');
    return new Position(before.length - 1, before[before.length - 1].length);
  }

  /** The match of `regex` on the position's line that contains the position. */
  getWordRangeAtPosition(position: Position, regex: RegExp = /[\w$]+/): Range | undefined {
    const text = this.lines[position.line] ?? '';
    const flags = regex.flags.includes('g') ? regex.flags : regex.flags + 'g';
    const global = new RegExp(regex.source, flags);
    let m: RegExpExecArray | null;
    while ((m = global.exec(text)) !== null) {
      if (m[0].length === 0) {
        global.lastIndex++;
        continue;
      }
      if (m.index <= position.character && position.character <= m.index + m[0].length) {
        return new Range(position.line, m.index, position.line, m.index + m[0].length);
      }
    }
    return undefined;
  }
}

/** `**`, `*`, `?` and `{a,b}`: the glob forms a document selector uses. */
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

function matchesSelector(selector: unknown, doc: TextDocument): boolean {
  if (Array.isArray(selector)) return selector.some(s => matchesSelector(s, doc));
  if (typeof selector === 'string') return selector === '*' || selector === doc.languageId;
  if (selector === null || typeof selector !== 'object') {
    throw new Error(`host stand-in: unsupported document selector ${String(selector)}`);
  }
  const { language, scheme, pattern, ...other } = selector as Record<string, unknown>;
  if (Object.keys(other).length > 0) {
    throw new Error(`host stand-in: unsupported document selector keys ${Object.keys(other).join(', ')}`);
  }
  if (language !== undefined && language !== doc.languageId) return false;
  if (scheme !== undefined && scheme !== doc.uri.scheme) return false;
  if (pattern !== undefined) {
    if (typeof pattern !== 'string') {
      throw new Error('host stand-in: a selector pattern must be a glob string');
    }
    if (!globToRegExp(pattern).test(doc.uri.fsPath)) return false;
  }
  return true;
}

// ---------------------------------------------------------------------------
// Host
// ---------------------------------------------------------------------------

interface WorkspaceFolder {
  uri: Uri;
  name: string;
  index: number;
}

interface Registration {
  selector: unknown;
  provider: any;
}

type ProviderKind = 'completion' | 'hover' | 'definition' | 'codeLens' | 'codeAction';

/** One showInformationMessage, showWarningMessage or showErrorMessage call. */
export interface NotificationRecord {
  kind: 'information' | 'warning' | 'error';
  message: string;
  /** The arguments after the text: an options object, action items, or none. */
  rest: unknown[];
  /** `Date.now()` when the call was made. A test with a simulated clock reads it. */
  at: number;
}

/** The status bar item the product holds. The product writes these fields. */
export interface StatusBarRecord {
  text: string;
  tooltip: unknown;
  command: unknown;
  backgroundColor: unknown;
  show(): void;
  hide(): void;
  dispose(): void;
}

/** One editor of `window.visibleTextEditors`. */
export interface VisibleEditor {
  document: TextDocument;
  /** Every setDecorations call on this editor, in order. */
  decorations: Array<{ type: unknown; options: unknown[] }>;
  setDecorations(type: unknown, options: unknown[]): void;
}

/** One row of a registered tree, as treeRows() reads it. */
export interface TreeRow {
  label: string;
  /** The labels from the root row down to this row. */
  trail: string[];
  description: string | undefined;
  tooltip: string | undefined;
  /** The file of the row's resourceUri, when it has one. */
  resourcePath: string | undefined;
}

/** One row of a tree with the element the provider gave for it. */
interface ShownNode {
  element: unknown;
  row: Omit<TreeRow, 'trail'>;
  children: ShownNode[];
}

/**
 * One registered tree, and a model of the view the editor draws from it.
 *
 * The editor reads a tree when its view becomes visible. After that it reads
 * again only what the provider invalidates through onDidChangeTreeData, and
 * it reads when the event arrives, not when someone looks. The event names
 * nothing for the whole tree, one element, or an array of elements. For an
 * element the view reads that element's item and its children again.
 *
 * show() is the first read. From then on each event starts a read of what it
 * names, with the data the provider has at that moment. The reads run one
 * after another. shownRows() waits for the reads already started and returns
 * what the view shows. A provider that fires no event keeps the view as it
 * was last read, whatever the provider would answer now.
 */
export class TreeViewRecord {
  /**
   * Every onDidChangeTreeData event of the provider, in order, as it was
   * fired: undefined for the whole tree, an element, or an array of elements.
   */
  readonly invalidations: unknown[] = [];
  private shown: ShownNode[] | null = null;
  private reads: Promise<void> = Promise.resolve();
  private failure: unknown = undefined;

  constructor(readonly id: string, readonly provider: any) {
    if (typeof provider?.onDidChangeTreeData === 'function') {
      provider.onDidChangeTreeData((payload: unknown) => {
        const fired = payload ?? undefined;
        this.invalidations.push(fired);
        // A view that was never shown has nothing to read again.
        if (this.shown === null) return;
        this.enqueue(() => this.answer(fired));
      });
    }
  }

  /** The first read of the whole tree, as when the view becomes visible. */
  async show(): Promise<void> {
    this.enqueue(async () => {
      this.shown = await this.read(undefined);
    });
    await this.settled();
  }

  /**
   * The rows the view shows now. Every read that an event has started is
   * finished first. No new read is made here.
   */
  async shownRows(): Promise<TreeRow[]> {
    await this.settled();
    if (this.shown === null) throw new Error(`host stand-in: the view ${this.id} was never shown`);
    const rows: TreeRow[] = [];
    const flatten = (nodes: ShownNode[], trail: string[]): void => {
      for (const node of nodes) {
        const here = [...trail, node.row.label];
        rows.push({ ...node.row, trail: here });
        flatten(node.children, here);
      }
    };
    flatten(this.shown, []);
    return rows;
  }

  private enqueue(read: () => Promise<void>): void {
    this.reads = this.reads.then(read).catch(reason => {
      this.failure = reason;
    });
  }

  private async settled(): Promise<void> {
    // A read can start another event, so wait until no read is left.
    let seen: Promise<void> | null = null;
    while (seen !== this.reads) {
      seen = this.reads;
      await seen;
    }
    if (this.failure !== undefined) {
      const reason = this.failure;
      this.failure = undefined;
      throw reason;
    }
  }

  /**
   * Answer one event. An array names several elements, and each is answered
   * in turn. An element the view does not show is ignored, as the editor
   * ignores it: the element must be the same object the view got from
   * getChildren in its last read.
   */
  private async answer(fired: unknown): Promise<void> {
    for (const element of Array.isArray(fired) ? fired : [fired]) {
      if (this.shown === null) return;
      if (element === undefined || element === null) {
        this.shown = await this.read(undefined);
        continue;
      }
      const node = TreeViewRecord.find(this.shown, element);
      if (!node) continue;
      node.row = await this.row(element);
      node.children = await this.read(element);
    }
  }

  private async row(element: unknown): Promise<Omit<TreeRow, 'trail'>> {
    const item = await this.provider.getTreeItem(element);
    return {
      label: typeof item.label === 'string' ? item.label : item.label?.label ?? '',
      description: typeof item.description === 'string' ? item.description : undefined,
      tooltip: typeof item.tooltip === 'string' ? item.tooltip : item.tooltip?.value,
      resourcePath: item.resourceUri?.fsPath,
    };
  }

  private async read(parent: unknown): Promise<ShownNode[]> {
    const elements: unknown[] = (await this.provider.getChildren(parent)) ?? [];
    const nodes: ShownNode[] = [];
    for (const element of elements) {
      nodes.push({ element, row: await this.row(element), children: await this.read(element) });
    }
    return nodes;
  }

  private static find(nodes: ShownNode[], element: unknown): ShownNode | undefined {
    for (const node of nodes) {
      if (node.element === element) return node;
      const below = TreeViewRecord.find(node.children, element);
      if (below) return below;
    }
    return undefined;
  }
}

const NO_CANCELLATION = {
  isCancellationRequested: false,
  onCancellationRequested: () => ({ dispose: () => undefined }),
};

export class HostStandIn {
  folders: WorkspaceFolder[] = [];
  activeTextEditor: { document: TextDocument } | undefined;

  readonly commandHandlers = new Map<string, (...args: unknown[]) => unknown>();
  readonly providers: Record<ProviderKind, Registration[]> = {
    completion: [],
    hover: [],
    definition: [],
    codeLens: [],
    codeAction: [],
  };
  readonly listeners = {
    save: [] as Array<(doc: TextDocument) => unknown>,
    workspaceFolders: [] as Array<(e: { added: WorkspaceFolder[]; removed: WorkspaceFolder[] }) => unknown>,
  };

  /**
   * Every vscode.commands.executeCommand call the extension made, in order.
   * Commands a test runs through this stand-in are not listed.
   */
  readonly commandsRequested: Array<{ id: string; args: unknown[] }> = [];
  /** Every string handed to vscode.env.clipboard.writeText, in order. */
  readonly clipboard: string[] = [];
  /** Every webview panel created, in order. Tests read `webview.html`. */
  readonly panels: Array<{ viewType: string; title: string; dispose(): void; webview: { html: string } }> = [];
  readonly messages = { information: [] as string[], warning: [] as string[], error: [] as string[] };
  /**
   * Every showInformationMessage, showWarningMessage and showErrorMessage
   * call, in order, with the arguments that followed the text. `messages`
   * above holds the same texts by kind.
   */
  readonly notifications: NotificationRecord[] = [];
  readonly outputLines: string[] = [];
  readonly outputs = new Map<string, string[]>();
  trusted = true;
  readonly inputAnswers: Array<string | undefined> = [];
  readonly pickChoices: Array<(items: Array<{ label: string; description?: string; detail?: string }>) => unknown> = [];
  /** Every status bar item created, in order. Tests read `text`. */
  readonly statusBarItems: StatusBarRecord[] = [];
  readonly fileDecorations: Array<{ provideFileDecoration(uri: Uri): { tooltip: string } | undefined }> = [];
  /** Every tree view created or tree data provider registered, in order. */
  readonly treeViews: TreeViewRecord[] = [];
  /** Every decoration type created, in order. */
  readonly decorationTypes: unknown[] = [];
  /** The editors `window.visibleTextEditors` returns. See showEditor(). */
  readonly visibleEditors: VisibleEditor[] = [];

  // -- What a test does to the host -----------------------------------------

  setWorkspaceFolders(paths: string[]): void {
    this.folders = paths.map((p, index) => ({ uri: Uri.file(p), name: path.basename(p), index }));
  }

  /**
   * Remove and add workspace folders, then call every handler activation
   * registered with onDidChangeWorkspaceFolders. Resolves when the handlers'
   * own promises do.
   */
  async changeWorkspaceFolders(change: { add?: string[]; remove?: string[] }): Promise<void> {
    if (this.listeners.workspaceFolders.length === 0) {
      throw new Error('host stand-in: activation registered no workspace-folder change handler');
    }
    await this.changeWorkspaceFoldersAtAnyTime(change);
  }

  /**
   * The same change, made the way the editor makes it at any moment,
   * including while activate() is still running. The folder list changes
   * first. Then the event goes to the handlers registered at that moment.
   * If there is none, the event is lost: the editor does not replay it to a
   * handler registered later, and only `workspace.workspaceFolders` shows
   * the new state. Returns how many handlers were called.
   *
   * The first folder cannot change this way. The editor does not deliver an
   * event for that: it stops every extension and starts it again. A test
   * that needs to remove or replace a folder keeps another one first.
   */
  async changeWorkspaceFoldersAtAnyTime(change: { add?: string[]; remove?: string[] }): Promise<number> {
    const removed = this.folders.filter(f => (change.remove ?? []).includes(f.uri.fsPath));
    const kept = this.folders.filter(f => !removed.includes(f));
    const added = (change.add ?? []).map(p => ({ uri: Uri.file(p), name: path.basename(p), index: 0 }));
    const next = [...kept, ...added].map((f, index) => ({ ...f, index }));
    if (this.folders[0]?.uri.fsPath !== next[0]?.uri.fsPath) {
      throw new Error(
        'host stand-in: this change would add, remove or replace the first workspace folder. ' +
          'The editor restarts extensions for that and fires no event.',
      );
    }
    this.folders = next;
    const fresh = this.folders.slice(kept.length);
    const told = [...this.listeners.workspaceFolders];
    await Promise.all(told.map(l => l({ added: fresh, removed })));
    return told.length;
  }

  /** The document the editor would hold for this file, from the file tree. */
  openDocument(file: string): TextDocument {
    const text = world.files.read(file);
    if (text === undefined) throw new Error(`host stand-in: no such file ${file}`);
    return new TextDocument(Uri.file(file), text);
  }

  setActiveEditor(file: string | undefined): void {
    this.activeTextEditor = file === undefined ? undefined : { document: this.openDocument(file) };
  }

  /**
   * Show the file in a visible editor, as a tab the user has open. The
   * editor records every setDecorations call. No event is fired.
   */
  showEditor(file: string): VisibleEditor {
    const editor: VisibleEditor = {
      document: this.openDocument(file),
      decorations: [],
      setDecorations(type: unknown, options: unknown[]): void {
        editor.decorations.push({ type, options });
      },
    };
    this.visibleEditors.push(editor);
    return editor;
  }

  /**
   * Call every handler registered with onDidSaveTextDocument for this file.
   * The document holds the text the file tree has now. A visible editor on
   * the file gets that same document object before the handlers run, because
   * in the editor a saved document and its editor's document are one object.
   */
  async save(file: string): Promise<void> {
    if (this.listeners.save.length === 0) {
      throw new Error('host stand-in: activation registered no save handler');
    }
    const doc = this.openDocument(file);
    for (const editor of this.visibleEditors) {
      if (editor.document.uri.fsPath === file) editor.document = doc;
    }
    await Promise.all(this.listeners.save.map(l => l(doc)));
  }

  /** The tree registered under this view ID. Throws when there is none. */
  treeView(viewId: string): TreeViewRecord {
    const view = this.treeViews.find(v => v.id === viewId);
    if (!view) throw new Error(`host stand-in: no tree is registered for the view ${viewId}`);
    return view;
  }

  /**
   * Every row of a registered tree, from a new read of the whole tree:
   * getChildren from the root down, and getTreeItem for each element. This
   * read does not wait for the provider to invalidate anything. A test of
   * what the sidebar shows after a change uses treeView().shownRows().
   * Throws when no tree is registered under this view ID.
   */
  async treeRows(viewId: string): Promise<TreeRow[]> {
    const view = this.treeView(viewId);
    const rows: TreeRow[] = [];
    const walk = async (element: unknown, trail: string[]): Promise<void> => {
      const children: unknown[] = (await view.provider.getChildren(element)) ?? [];
      for (const child of children) {
        const item = await view.provider.getTreeItem(child);
        const label: string = typeof item.label === 'string' ? item.label : item.label?.label ?? '';
        const here = [...trail, label];
        rows.push({
          label,
          trail: here,
          description: typeof item.description === 'string' ? item.description : undefined,
          tooltip: typeof item.tooltip === 'string' ? item.tooltip : item.tooltip?.value,
          resourcePath: item.resourceUri?.fsPath,
        });
        await walk(child, here);
      }
    };
    await walk(undefined, []);
    return rows;
  }

  async executeCommand(id: string, ...args: unknown[]): Promise<unknown> {
    // Commands the editor itself provides. Everything else needs a handler.
    if (id === 'workbench.action.openWalkthrough' || id === 'vscode.open' || id === 'setContext') {
      return undefined;
    }
    const handler = this.commandHandlers.get(id);
    if (!handler) throw new Error(`command '${id}' not found`);
    return handler(...args);
  }

  /**
   * The position of the `occurrence`-th `needle` in the file, moved right by
   * `offset` characters. Tests name text, never line numbers.
   */
  locate(file: string, needle: string, options: { occurrence?: number; offset?: number } = {}): Position {
    const doc = this.openDocument(file);
    const text = doc.getText();
    let index = -1;
    for (let n = 0; n <= (options.occurrence ?? 0); n++) {
      index = text.indexOf(needle, index + 1);
      if (index < 0) throw new Error(`host stand-in: "${needle}" (occurrence ${n}) is not in ${file}`);
    }
    const at = doc.positionAt(index);
    return new Position(at.line, at.character + (options.offset ?? 0));
  }

  // -- What a test reads from the registered providers ----------------------

  /**
   * How many registered providers of this kind the editor would ask about
   * this file. A test of a state where providers may be missing asserts on
   * this first, so the failure names the missing provider. The reading
   * methods below throw when no provider matches.
   */
  providerCountFor(kind: ProviderKind, file: string): number {
    const doc = this.openDocument(file);
    return this.providers[kind].filter(r => matchesSelector(r.selector, doc)).length;
  }

  /** How many providers of each kind are registered, whatever they match. */
  providerCounts(): Record<ProviderKind, number> {
    return {
      completion: this.providers.completion.length,
      hover: this.providers.hover.length,
      definition: this.providers.definition.length,
      codeLens: this.providers.codeLens.length,
      codeAction: this.providers.codeAction.length,
    };
  }

  private matching(kind: ProviderKind, doc: TextDocument): any[] {
    const matched = this.providers[kind].filter(r => matchesSelector(r.selector, doc)).map(r => r.provider);
    if (matched.length === 0) {
      // "No result" must mean a provider answered with nothing, never that
      // no provider was asked.
      throw new Error(`host stand-in: no ${kind} provider is registered for ${doc.uri.fsPath}`);
    }
    return matched;
  }

  /** Labels of the completion items, in the order the providers returned them. */
  async completionLabels(file: string, position: Position): Promise<string[]> {
    const doc = this.openDocument(file);
    const labels: string[] = [];
    for (const provider of this.matching('completion', doc)) {
      const result = await provider.provideCompletionItems(doc, position, NO_CANCELLATION, {
        triggerKind: 0,
        triggerCharacter: undefined,
      });
      const items: CompletionItem[] = Array.isArray(result) ? result : result?.items ?? [];
      for (const item of items) {
        labels.push(typeof item.label === 'string' ? item.label : item.label.label);
      }
    }
    return labels;
  }

  /** The hover text, or undefined when every matching provider returned none. */
  async hoverText(file: string, position: Position): Promise<string | undefined> {
    const doc = this.openDocument(file);
    const parts: string[] = [];
    for (const provider of this.matching('hover', doc)) {
      const hover = await provider.provideHover(doc, position, NO_CANCELLATION);
      if (!hover) continue;
      const contents = Array.isArray(hover.contents) ? hover.contents : [hover.contents];
      for (const c of contents) {
        const text = typeof c === 'string' ? c : c?.value;
        if (typeof text === 'string' && text !== '') parts.push(text);
      }
    }
    return parts.length > 0 ? parts.join('\n\n') : undefined;
  }

  /** The files the definition providers point at. */
  async definitionFiles(file: string, position: Position): Promise<string[]> {
    const doc = this.openDocument(file);
    const files: string[] = [];
    for (const provider of this.matching('definition', doc)) {
      const result = await provider.provideDefinition(doc, position, NO_CANCELLATION);
      if (!result) continue;
      for (const target of Array.isArray(result) ? result : [result]) {
        // A Location carries `uri`, a LocationLink carries `targetUri`.
        const uri = target.uri ?? target.targetUri;
        files.push(uri.fsPath);
      }
    }
    return files;
  }

  /** The title of every CodeLens on the file, with the line it sits on. */
  async codeLenses(file: string): Promise<Array<{ line: number; title: string }>> {
    const doc = this.openDocument(file);
    const lenses: Array<{ line: number; title: string }> = [];
    for (const provider of this.matching('codeLens', doc)) {
      const result: CodeLens[] = (await provider.provideCodeLenses(doc, NO_CANCELLATION)) ?? [];
      for (const lens of result) {
        lenses.push({ line: lens.range.start.line, title: lens.command?.title ?? '' });
      }
    }
    return lenses;
  }

  /** The extension context activate() receives. */
  context(packageJSON: { publisher?: string; name?: string }): unknown {
    return {
      subscriptions: [] as unknown[],
      extension: { id: `${packageJSON.publisher}.${packageJSON.name}`, packageJSON },
      environmentVariableCollection: { prepend: () => undefined },
      globalState: {
        get: (_key: string, fallback?: unknown) => fallback,
        update: async () => undefined,
      },
    };
  }

  // -- The module the product imports ---------------------------------------

  module(): unknown {
    // eslint-disable-next-line @typescript-eslint/no-this-alias
    const host = this;
    const disposable = (dispose: () => void = () => undefined) => ({ dispose });
    const message = (kind: NotificationRecord['kind']) => (text: string, ...rest: unknown[]) => {
      host.messages[kind].push(text);
      host.notifications.push({ kind, message: text, rest, at: Date.now() });
      return Promise.resolve(undefined);
    };
    const register = (kind: ProviderKind) => (selector: unknown, provider: unknown) => {
      const registration = { selector, provider };
      host.providers[kind].push(registration);
      return disposable(() => {
        host.providers[kind] = host.providers[kind].filter(r => r !== registration);
      });
    };
    /** An event the tests never fire: registration is accepted and kept. */
    const quietEvent = () => (_listener: unknown, _thisArg?: unknown, disposables?: unknown[]) => {
      const d = disposable();
      if (Array.isArray(disposables)) disposables.push(d);
      return d;
    };
    const event = <T>(sink: Array<(e: T) => unknown>) =>
      (listener: (e: T) => unknown, _thisArg?: unknown, disposables?: unknown[]) => {
        sink.push(listener);
        const d = disposable(() => {
          const at = sink.indexOf(listener);
          if (at >= 0) sink.splice(at, 1);
        });
        if (Array.isArray(disposables)) disposables.push(d);
        return d;
      };
    const folderOf = (uri: Uri): WorkspaceFolder | undefined => {
      // The folder that contains the file. The deepest one wins.
      const containing = host.folders.filter(
        f => uri.fsPath === f.uri.fsPath || uri.fsPath.startsWith(f.uri.fsPath.replace(/\/+$/, '') + '/'),
      );
      return containing.sort((a, b) => b.uri.fsPath.length - a.uri.fsPath.length)[0];
    };

    return {
      Position,
      Range,
      Uri,
      Location,
      MarkdownString,
      Hover,
      CompletionItem,
      CompletionList,
      CodeLens,
      CodeAction,
      Diagnostic,
      ThemeColor,
      ThemeIcon,
      TreeItem,
      WorkspaceEdit,
      EventEmitter,
      CompletionItemKind: { Text: 0, Reference: 17 },
      CodeActionKind: { QuickFix: 'quickfix' },
      DiagnosticSeverity: { Error: 0, Warning: 1, Information: 2, Hint: 3 },
      TreeItemCollapsibleState: { None: 0, Collapsed: 1, Expanded: 2 },
      StatusBarAlignment: { Left: 1, Right: 2 },
      OverviewRulerLane: { Left: 1, Center: 2, Right: 4, Full: 7 },
      ViewColumn: { Active: -1, Beside: -2, One: 1 },
      ProgressLocation: { SourceControl: 1, Window: 10, Notification: 15 },

      commands: {
        registerCommand: (id: string, handler: (...args: unknown[]) => unknown) => {
          if (host.commandHandlers.has(id)) throw new Error(`command '${id}' already exists`);
          host.commandHandlers.set(id, handler);
          return disposable(() => void host.commandHandlers.delete(id));
        },
        executeCommand: (id: string, ...args: unknown[]) => {
          host.commandsRequested.push({ id, args });
          return host.executeCommand(id, ...args);
        },
      },

      env: {
        clipboard: {
          writeText: async (text: string) => {
            host.clipboard.push(text);
          },
        },
      },

      languages: {
        registerCompletionItemProvider: register('completion'),
        registerHoverProvider: register('hover'),
        registerDefinitionProvider: register('definition'),
        registerCodeLensProvider: register('codeLens'),
        registerCodeActionsProvider: register('codeAction'),
        createDiagnosticCollection: (name: string) => {
          const entries = new Map<string, unknown[]>();
          return {
            name,
            set: (uri: Uri, diagnostics: unknown[]) => void entries.set(uri.fsPath, diagnostics),
            delete: (uri: Uri) => void entries.delete(uri.fsPath),
            get: (uri: Uri) => entries.get(uri.fsPath),
            clear: () => entries.clear(),
            dispose: () => entries.clear(),
          };
        },
      },

      window: {
        get activeTextEditor() {
          return host.activeTextEditor;
        },
        // Empty unless a test called showEditor(). With no visible editor
        // the drift scan has nothing to decorate.
        get visibleTextEditors() {
          return host.visibleEditors;
        },
        createOutputChannel: (name: string) => {
          const lines: string[] = [];
          host.outputs.set(name, lines);
          return {
            appendLine: (line: string) => { lines.push(line); host.outputLines.push(line); },
            clear: () => { lines.length = 0; },
            show: () => undefined,
            dispose: () => undefined,
          };
        },
        showInputBox: async () => host.inputAnswers.shift(),
        showQuickPick: async (items: Array<{ label: string; description?: string; detail?: string }>) =>
          host.pickChoices.shift()?.(items),
        showInformationMessage: message('information'),
        showWarningMessage: message('warning'),
        showErrorMessage: message('error'),
        createStatusBarItem: () => {
          const item: StatusBarRecord = {
            text: '',
            tooltip: '',
            command: undefined,
            backgroundColor: undefined,
            show: () => undefined,
            hide: () => undefined,
            dispose: () => undefined,
          };
          host.statusBarItems.push(item);
          return item;
        },
        createTreeView: (id: string, options?: { treeDataProvider?: unknown }) => {
          host.treeViews.push(new TreeViewRecord(id, options?.treeDataProvider));
          return {
            // The view counts as visible from the start, and that never changes.
            visible: true,
            onDidChangeVisibility: quietEvent(),
            reveal: async () => undefined,
            dispose: () => undefined,
          };
        },
        registerTreeDataProvider: (id: string, provider: unknown) => {
          host.treeViews.push(new TreeViewRecord(id, provider));
          return disposable();
        },
        createTextEditorDecorationType: (options?: unknown) => {
          const type = { options, dispose: () => undefined };
          host.decorationTypes.push(type);
          return type;
        },
        registerFileDecorationProvider: (provider: typeof host.fileDecorations[number]) => {
          host.fileDecorations.push(provider);
          return disposable();
        },
        createTerminal: () => ({ show: () => undefined, sendText: () => undefined, dispose: () => undefined }),
        createWebviewPanel: (viewType: string, title: string) => {
          const closed = new EventEmitter<void>();
          const panel = {
            viewType,
            title,
            webview: { html: '', onDidReceiveMessage: quietEvent() },
            reveal: () => undefined,
            onDidDispose: closed.event,
            dispose: () => { closed.fire(); closed.dispose(); },
          };
          host.panels.push(panel);
          return panel;
        },
        withProgress: (_options: unknown, task: (progress: unknown, token: unknown) => unknown) =>
          task({ report: () => undefined }, NO_CANCELLATION),
        onDidChangeActiveTextEditor: quietEvent(),
      },

      workspace: {
        get isTrusted() { return host.trusted; },
        get workspaceFolders() {
          return host.folders.length > 0 ? host.folders : undefined;
        },
        getWorkspaceFolder: (uri: Uri) => folderOf(uri),
        // Files of the open folders only, as in the editor: a file above or
        // beside every open folder is never found.
        findFiles: async (include: unknown, _exclude?: unknown, maxResults?: number) => {
          if (typeof include !== 'string') {
            throw new Error('host stand-in: findFiles takes a glob string');
          }
          const pattern = globToRegExp(include);
          const found: Uri[] = [];
          for (const file of world.files.list()) {
            const folder = folderOf(Uri.file(file));
            if (!folder) continue;
            if (pattern.test(path.relative(folder.uri.fsPath, file))) found.push(Uri.file(file));
          }
          return maxResults === undefined ? found : found.slice(0, maxResults);
        },
        getConfiguration: () => ({ get: (_key: string, fallback?: unknown) => fallback }),
        fs: {
          readFile: async (uri: Uri) => {
            world.files.noteRead(uri.fsPath);
            const denied = world.files.isUnreadable(uri.fsPath);
            const text = world.files.read(uri.fsPath);
            // The outcome is fixed now. A held read delivers it later.
            await world.files.gate(uri.fsPath);
            if (denied) throw new Error(`NoPermissions (FileSystemError): ${uri.fsPath}`);
            if (text === undefined) throw new Error(`EntryNotFound (FileSystemError): ${uri.fsPath}`);
            return Buffer.from(text, 'utf8');
          },
        },
        applyEdit: async () => true,
        createFileSystemWatcher: () => ({
          onDidCreate: quietEvent(),
          onDidChange: quietEvent(),
          onDidDelete: quietEvent(),
          dispose: () => undefined,
        }),
        onDidChangeWorkspaceFolders: event(host.listeners.workspaceFolders),
        onDidSaveTextDocument: event(host.listeners.save),
        onDidChangeTextDocument: quietEvent(),
        onDidRenameFiles: quietEvent(),
        onDidDeleteFiles: quietEvent(),
      },
    };
  }
}

/* eslint-enable @typescript-eslint/no-explicit-any */

// ---------------------------------------------------------------------------
// Hang watchdog
// ---------------------------------------------------------------------------

/**
 * How long, in wall-clock seconds, the test thread may go without one turn
 * of its event loop before the watchdog stops the process.
 */
export const HANG_LIMIT_SECONDS = 20;

/** How often the heartbeat timer of the test thread fires, in milliseconds. */
const HEARTBEAT_MS = 250;

/**
 * The watchdog runs in a worker thread, with its own event loop and real
 * timers. Once a second it reads a counter. The heartbeat timer of the test
 * thread raises it, and arming a test raises it once. Nothing else does. A
 * counter that stands still for HANG_LIMIT_SECONDS while a test is armed
 * means that the timer did not fire in that time: the event loop of the
 * test thread did not turn. The line it writes says that and no more. It
 * cannot know why.
 */
const WATCHDOG_SOURCE = `
  const { workerData } = require('worker_threads');
  const fs = require('fs');
  const state = new Int32Array(workerData.state);
  const label = new Uint8Array(workerData.label);
  let last = -1;
  let stale = 0;
  setInterval(() => {
    if (Atomics.load(state, 0) === 0) { last = -1; stale = 0; return; }
    const beats = Atomics.load(state, 1);
    if (beats !== last) { last = beats; stale = 0; return; }
    stale += 1;
    if (stale < workerData.limit) return;
    const name = Buffer.from(label.slice(2, 2 + label[0] * 256 + label[1])).toString('utf8');
    fs.writeSync(2,
      '\\nspecter test watchdog: no turn of the event loop for ' + workerData.limit +
      ' seconds during the test "' + name + '". The heartbeat timer of the test thread ' +
      'did not fire in that time. The watchdog ends this process so that the run can end.\\n');
    process.kill(process.pid, 'SIGKILL');
  }, 1000);
`;

interface HangWatchdog {
  /** [0] is 1 while a test is armed. [1] is the counter of heartbeats. */
  state: Int32Array;
  /** The name of the armed test: two bytes of length, then UTF-8. */
  label: Uint8Array;
  stop(): void;
}

const WATCHDOG_KEY = Symbol.for('specter.vscode.tests.hangWatchdog');

function hangWatchdog(create: boolean): HangWatchdog | undefined {
  const holder = globalThis as unknown as Record<symbol, HangWatchdog | undefined>;
  if (!holder[WATCHDOG_KEY] && create) {
    // eslint-disable-next-line @typescript-eslint/no-var-requires
    const { Worker } = require('worker_threads');
    const state = new Int32Array(new SharedArrayBuffer(8));
    const label = new Uint8Array(new SharedArrayBuffer(514));
    const worker = new Worker(WATCHDOG_SOURCE, {
      eval: true,
      workerData: { state: state.buffer, label: label.buffer, limit: HANG_LIMIT_SECONDS },
    });
    worker.unref();
    // The heartbeat is a real timer of the test thread. A test may replace
    // the global timers and the `timers` module, so the real function is
    // taken from Jest. The timer fires only when the event loop turns, and
    // it fires whatever the test is waiting for.
    const realTimers = jest.requireActual('timers') as typeof import('timers');
    const heartbeat = realTimers.setInterval(() => void Atomics.add(state, 1, 1), HEARTBEAT_MS);
    heartbeat.unref();
    holder[WATCHDOG_KEY] = {
      state,
      label,
      stop: () => {
        Atomics.store(state, 0, 0);
        realTimers.clearInterval(heartbeat);
        void worker.terminate();
        holder[WATCHDOG_KEY] = undefined;
      },
    };
  }
  return holder[WATCHDOG_KEY];
}

/**
 * Arm the watchdog for one test. Jest cannot end a test whose code never
 * returns to the event loop: its timeout is a timer, and a timer needs a
 * turn. Code can get into that state without calling any stand-in, for
 * example by awaiting in a loop a call that is rejected at once, as a call
 * on a disposed client is. The call cap of the CLI stand-in cannot see such
 * a loop.
 *
 * The watchdog sees one thing: whether the heartbeat timer of the test
 * thread fires. While it fires, the test may wait as long as it likes, with
 * or without calls to the stand-ins. When it has not fired for
 * HANG_LIMIT_SECONDS of wall-clock time, the watchdog writes one line to
 * stderr that names the test, and ends the process with SIGKILL. A debugger
 * that pauses the test thread for that long trips it too.
 *
 * With more than one Jest worker the run goes on, and Jest reports the test
 * file as failed because its worker was ended. With one worker, or in band,
 * the whole run ends there.
 *
 * Call disarmHangWatchdog() when the test ends and stopHangWatchdog() when
 * the file ends.
 */
export function armHangWatchdog(testName: string): void {
  const dog = hangWatchdog(true) as HangWatchdog;
  const bytes = Buffer.from(testName, 'utf8').subarray(0, 512);
  dog.label[0] = bytes.length >> 8;
  dog.label[1] = bytes.length & 255;
  dog.label.set(bytes, 2);
  // A beat at arming, so that the time before this test does not count.
  Atomics.add(dog.state, 1, 1);
  Atomics.store(dog.state, 0, 1);
}

export function disarmHangWatchdog(): void {
  const dog = hangWatchdog(false);
  if (dog) Atomics.store(dog.state, 0, 0);
}

export function stopHangWatchdog(): void {
  hangWatchdog(false)?.stop();
}

// ---------------------------------------------------------------------------
// The world
// ---------------------------------------------------------------------------

export interface World {
  /** The path activation resolves the CLI to. The stand-in answers only it. */
  binaryPath: string;
  files: VirtualFiles;
  cli: CliStandIn;
  host: HostStandIn;
  /**
   * Wait for the product to finish what it started. Returns when `until`
   * holds, or when the CLI stand-in has had no open request and no new one
   * for several turns of the event loop. Held requests do not count as open.
   * Rejects with the text of `cli.runaway` once the product has started more
   * CLI requests than `cli.callCap`.
   */
  settle(until?: () => boolean): Promise<void>;
}

export const world: World = {
  binaryPath: '/opt/specter/bin/specter',
  files: new VirtualFiles(),
  cli: new CliStandIn(),
  host: new HostStandIn(),
  async settle(until?: () => boolean): Promise<void> {
    let quietTurns = 0;
    let seen = world.cli.requests.length;
    for (let turn = 0; turn < 2000; turn++) {
      if (world.cli.runaway !== null) throw new Error(world.cli.runaway);
      if (until?.()) return;
      await new Promise<void>(resolve => setImmediate(resolve));
      if (world.cli.runaway !== null) throw new Error(world.cli.runaway);
      const now = world.cli.requests.length;
      quietTurns = world.cli.isIdle() && now === seen ? quietTurns + 1 : 0;
      seen = now;
      if (quietTurns >= 10) return;
    }
    throw new Error('stand-ins: the product did not go quiet');
  },
};

export function createVscodeStandIn(): unknown {
  return world.host.module();
}

// ---------------------------------------------------------------------------
// Fixtures (pure)
// ---------------------------------------------------------------------------

export interface SpecFixture {
  id: string;
  tier: number;
  status: string;
  constraints: Array<{ id: string; description: string }>;
  criteria: Array<{ id: string; description: string; references: string[] }>;
  /** Spec IDs this spec depends on, written as depends_on entries. */
  dependsOn?: string[];
}

/** The text of a spec file, in the order the fixture lists things. */
export function specYaml(spec: SpecFixture): string {
  const lines = [
    'spec:',
    `  id: ${spec.id}`,
    '  version: "1.0.0"',
    `  status: ${spec.status}`,
    `  tier: ${spec.tier}`,
    '',
    '  context:',
    '    system: Test system',
    '',
    '  objective:',
    `    summary: Fixture spec ${spec.id}.`,
    '',
    '  constraints:',
  ];
  for (const c of spec.constraints) {
    lines.push(`    - id: ${c.id}`, `      description: "${c.description}"`);
  }
  lines.push('', '  acceptance_criteria:');
  for (const ac of spec.criteria) {
    lines.push(
      `    - id: ${ac.id}`,
      `      description: "${ac.description}"`,
      `      references_constraints: [${ac.references.join(', ')}]`,
    );
  }
  if (spec.dependsOn && spec.dependsOn.length > 0) {
    lines.push('', '  depends_on:');
    for (const id of spec.dependsOn) {
      lines.push(`    - spec_id: ${id}`, '      version_range: "^1.0.0"');
    }
  }
  return lines.join('\n') + '\n';
}

/**
 * The document `parse --json <file>` writes for a valid spec. The shape was
 * read off the real CLI: `errors` is null, `value` is the parsed spec with
 * the spec schema's own snake_case keys.
 */
export function parseDocument(file: string, spec: SpecFixture): { ok: boolean } & Record<string, unknown> {
  const value: Record<string, unknown> = {
    id: spec.id,
    version: '1.0.0',
    status: spec.status,
    tier: spec.tier,
    context: { system: 'Test system' },
    objective: { summary: `Fixture spec ${spec.id}.` },
    constraints: spec.constraints.map(c => ({ id: c.id, description: c.description })),
    acceptance_criteria: spec.criteria.map(ac => ({
      id: ac.id,
      description: ac.description,
      references_constraints: ac.references,
    })),
  };
  if (spec.dependsOn && spec.dependsOn.length > 0) {
    value.depends_on = spec.dependsOn.map(id => ({ spec_id: id, version_range: '^1.0.0' }));
  }
  return { errors: null, file, ok: true, value };
}

/** The document `parse --json <file>` writes for a file that fails the schema. */
export function parseErrorDocument(file: string): { ok: boolean } & Record<string, unknown> {
  return {
    errors: [
      {
        path: 'spec',
        type: 'required',
        message: "Missing required field 'objective'. Add an objective block with a summary",
      },
    ],
    file,
    ok: false,
    value: null,
  };
}

export interface EntryFixture {
  specId: string;
  tier: number;
  covered: string[];
  uncovered: string[];
  /** Relative to the CLI's directory, as the CLI writes it. Omit for an entry with no file. */
  specFile?: string;
  testFiles?: string[];
  criteria?: Array<{
    ac_id: string;
    status: 'covered' | 'uncovered' | 'no_test';
    result_status: string | null;
    files: string[];
  }>;
  /**
   * The criteria no test file annotates. Omit it when every uncovered
   * criterion is one of them, which is the tier 2 and tier 3 case. A tier 1
   * criterion with an annotation and a failing recorded result is uncovered
   * and is not in this list.
   */
  noTest?: string[];
}

const THRESHOLD_BY_TIER: Record<number, number> = { 1: 100, 2: 80, 3: 50 };

/** One entry of a `coverage --json` report, with the CLI's snake_case keys. */
export function coverageEntry(e: EntryFixture): Record<string, unknown> {
  const total = e.covered.length + e.uncovered.length;
  const pct = total === 0 ? 0 : Math.round((e.covered.length / total) * 100);
  const threshold = THRESHOLD_BY_TIER[e.tier];
  const entry: Record<string, unknown> = {
    spec_id: e.specId,
    tier: e.tier,
    total_acs: total,
    covered_acs: e.covered,
    uncovered_acs: e.uncovered,
    no_test_acs: e.noTest ?? e.uncovered,
    coverage_pct: pct,
    threshold,
    passes_threshold: pct >= threshold,
    test_files: e.testFiles ?? [],
  };
  if (e.specFile !== undefined) entry.spec_file = e.specFile;
  if (e.criteria !== undefined) entry.criteria = e.criteria;
  return entry;
}

/** A completed `coverage --json` report: no stop_reason. */
export function coverageDocument(entries: EntryFixture[]): Record<string, unknown> {
  const built = entries.map(coverageEntry);
  const full = built.filter(e => e.coverage_pct === 100).length;
  const none = built.filter(e => e.coverage_pct === 0).length;
  const passing = built.filter(e => e.passes_threshold).length;
  return {
    entries: built,
    summary: {
      total_specs: built.length,
      fully_covered: full,
      partially_covered: built.length - full - none,
      uncovered: none,
      passing,
      failing: built.length - passing,
    },
    spec_candidates_count: built.length,
  };
}

/** The report of a run the CLI refused: stop_reason and an empty entries list. */
export function refusalDocument(): Record<string, unknown> {
  return {
    entries: [],
    summary: {
      total_specs: 0,
      fully_covered: 0,
      partially_covered: 0,
      uncovered: 0,
      passing: 0,
      failing: 0,
    },
    stop_reason: {
      kind: 'manifest_error',
      message: 'invalid specter.yaml: unknown settings key "settings.bogus_key"',
    },
    spec_candidates_count: 0,
  };
}

/**
 * The manifest of a one-folder workspace. The stand-in never reads it, but
 * it says what the real CLI would discover: spec files under specs/.
 */
export const MANIFEST_TEXT = 'schema_version: 1\nsystem:\n  name: fixture\nsettings:\n  specs_dir: specs\n';

/**
 * The manifest one level above an open folder named `service` (AC-96). With
 * these bytes the real CLI reports the spec at the relative path
 * service/specs/shared.spec.yaml, reads annotations only from
 * service/checks, and so leaves the file the tests hover in, under
 * service/src, out of the measurement.
 */
export const SERVICE_MANIFEST_TEXT = [
  'schema_version: 1',
  'system:',
  '  name: fixture',
  'settings:',
  '  specs_dir: service/specs',
  '  tests_glob: "service/checks/**/*.test.ts"',
  '',
].join('\n');

/** The second spec file of a service folder. It references `shared`. */
export const SERVICE_CONSUMER: SpecFixture = {
  id: 'consumer',
  tier: 3,
  status: 'approved',
  constraints: [{ id: 'C-01', description: 'MUST hold for consumer' }],
  criteria: [{ id: 'AC-01', description: 'Consumer uses the shared spec', references: ['C-01'] }],
  dependsOn: ['shared'],
};

/**
 * Every file of one AC-96 folder, keyed by absolute path. `cwd` is the
 * manifest directory (/A) and the open folder is `cwd`/service.
 *
 *   specter.yaml                        the manifest, one level up
 *   service/specs/<id>.spec.yaml        one per spec in `specs`, measured
 *   service/drafts/consumer.spec.yaml   references shared, outside specs_dir
 *   service/checks/covering.test.ts     annotates AC-01 of each spec, measured
 *   service/src/shared.test.ts          `annotations`, not measured
 *
 * The same bytes, written to a real directory, make the real CLI return the
 * report the tests script. That was checked once by hand and is recorded in
 * SPEC-INDEX-INTERFACE.md.
 */
export function serviceFolderFiles(
  cwd: string,
  specs: SpecFixture[],
  annotations: Array<{ spec: string; ac: string }>,
): Record<string, string> {
  const files: Record<string, string> = {
    [`${cwd}/specter.yaml`]: SERVICE_MANIFEST_TEXT,
    [`${cwd}/service/drafts/consumer.spec.yaml`]: specYaml(SERVICE_CONSUMER),
    [`${cwd}/service/checks/covering.test.ts`]: testFileText(specs.map(sp => ({ spec: sp.id, ac: 'AC-01' }))),
    [`${cwd}/service/src/shared.test.ts`]: testFileText(annotations),
  };
  for (const sp of specs) files[`${cwd}/service/specs/${sp.id}.spec.yaml`] = specYaml(sp);
  return files;
}

/** A test file: each pair is a `// @spec` line followed by a `// @ac` line. */
export function testFileText(pairs: Array<{ spec: string; ac: string }>): string {
  const lines: string[] = [];
  for (const p of pairs) lines.push(`// @spec ${p.spec}`, `// @ac ${p.ac}`);
  lines.push("test('fixture', () => {});");
  return lines.join('\n') + '\n';
}

/** Write a spec file and script its `parse --json` answer from one fixture. */
export function addSpec(w: World, file: string, spec: SpecFixture): void {
  w.files.write(file, specYaml(spec));
  w.cli.parseReturns(file, parseDocument(file, spec));
}
