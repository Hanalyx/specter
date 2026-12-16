// @spec spec-vscode

import * as vscode from 'vscode';
import * as path from 'path';
import * as fs from 'fs';

import { shouldActivate, resolveManifestPath, createClientKey, isSpecFilePath } from './activation';
import {
  planBinaryResolution,
  planRedownload,
  privateCliDir,
  installUserCopy,
  privateVersionFor,
  BinaryPlan,
  shellInstallDecision,
  terminalInvocation,
  keepOpenTerminalCommand,
  buildDownloadUrl,
  defaultCachePath,
  resolveLatestVersion,
  assetName,
  httpsGet,
  extractBinary,
  verifyChecksum,
  downloadChecksums,
  isBinaryFile,
} from './binaryDiscovery';
import { checksByFile, buildDiagnostics, buildCoverageParseDiagnostics, DiagnosticReplacer } from './diagnostics';
import { matchRemovedFieldDiagnostic, isLineSafeToDelete } from './quickFix';
import {
  buildSpecCompletions,
  buildACCompletions,
  buildAnnotationHover,
  buildQuickFix,
  suggestACsForFunction,
  findNearestSpecAnnotation,
  extractAnnotationEvidence,
} from './annotations';
import {
  classifyNotification,
  buildFileDecoration,
  buildACDecorations,
  buildCoverageTreeRoot,
  NotificationRateLimiter,
  resolveCoveringFiles,
  criterionVerdict,
  measuredEntry,
  formatSyncCompletion,
  formatTier1Evidence,
  resolveWorkspacePathPure,
  matchFileInIndex,
  CoverageReportStore,
  findEntryBySpecFile,
  reportStopReasons,
  isFolderRefused,
  statusBarPresentation,
  droppedByTestSaves,
} from './coverage';
import { buildConstraintHover, resolveDefinitionTarget } from './navigation';
import { buildInsightCards, computeInsightsStatus, formatSpecContextForAI, shouldShowWalkthrough } from './insights';
import { detectDrift, buildDriftHover } from './drift';
import { SpecterClient } from './client';
import type { DiffVerdict, ScopedAction } from './client';
import { SpecIndexStore, PeerEvidence } from './specIndex';
import { detectShellConfig, isPathAlreadyPresent, formatAppendBlock, shouldPromptAddPath } from './shellPath';
import * as crypto from 'crypto';
import * as os from 'os';
import type {
  SpecIndex,
  SpecEntry,
  SpecCoverageEntry,
  CoverageReport,
  MergedCoverageReport,
} from './types';

// ---------------------------------------------------------------------------
// Module-level state
// ---------------------------------------------------------------------------

const clients = new Map<string, SpecterClient>();
const diagnosticReplacers = new Map<string, DiagnosticReplacer>();
const diagnosticCollections = new Map<string, vscode.DiagnosticCollection>();
// C-37: one spec index per folder, keyed like `clients`. Read it through
// specIndexFor, which picks the folder that owns the document. C-38: the
// store also holds each folder's peer evidence, read through peerEvidenceFor.
const specIndexes = new SpecIndexStore();
// AC-54 (v1.7.0): per-folder coverage reports, keyed like `clients`. The
// pre-1.7.0 single module-global meant the last folder's coverage run
// silently overwrote every other folder's report in a multi-root
// workspace. Paths inside each stored report are normalized to absolute
// against the owning folder's CLI cwd at ingestion time (AC-33), so
// downstream consumers need no folder context. Aggregate views read
// coverageReports.merged(), which returns MergedCoverageReport in every case,
// including a single-root workspace. There it carries the same entries,
// summary and parse errors as the folder's own report, but it is not that
// object: spec-vscode C-33 requires the aggregate type always, so a lone
// refused folder cannot hand back a report carrying a singular stopReason.
const coverageReports = new CoverageReportStore({
  resolve: (base, p) => path.resolve(base, p),
  isAbsolute: p => path.isAbsolute(p),
});
// Folders where the most recent coverage run failed (parse errors or
// process-level failure). Consulted by specter.runSync to emit an honest
// completion message — see AC-31.
const coverageErrorFolders = new Set<string>();
let statusBarItem: vscode.StatusBarItem | null = null;
let binaryPath: string | null = null;
// C-34: where the running CLI came from, so the shell PATH command knows
// whether the user already has a CLI of their own.
let lastPlan: BinaryPlan | null = null;
const rateLimiter = new NotificationRateLimiter({ windowMs: 60_000 });
let treeProvider: SpecterTreeProvider | null = null;
let specterTreeView: vscode.TreeView<unknown> | null = null;
let driftDecorationType: vscode.TextEditorDecorationType | null = null;
let outputChannel: vscode.OutputChannel | null = null;
// Set by startWorkspaceServices, which runs at most once per activation.
let workspaceServicesStarted = false;

/**
 * C-39: what one folder instance knows when a test file is saved. Keyed by
 * the folder's client, so a folder removed and added again at the same path
 * starts with fresh state and a run of the removed one cannot touch it.
 */
interface TestSaveState {
  /** The test files the last completed measurement lists, as absolute paths. */
  listed: Set<string>;
  /**
   * The coverage runs requested and not yet taken in, failed or canceled.
   * Each promise resolves at that point, whatever requested the run.
   */
  outstanding: Set<Promise<void>>;
  /**
   * Saved files that wait for a run that starts after their save. A file here
   * means a run was requested at its save and is outstanding, even while the
   * index build of an earlier run still holds the folder's queue.
   */
  waiting: Set<string>;
  /** True while refreshAfterTestSaves runs for this folder. */
  refreshing: boolean;
}
const testSaveStates = new WeakMap<SpecterClient, TestSaveState>();

// ---------------------------------------------------------------------------
// Activation
// ---------------------------------------------------------------------------

export async function activate(ctx: vscode.ExtensionContext): Promise<void> {
  // Commands declared in package.json menus MUST be registered unconditionally.
  // If they are registered inside the shouldActivate guard, clicking a toolbar
  // button before the workspace passes that check produces "command not found".
  registerCommands(ctx);

  // Output channel for errors and logs — create early so every downstream
  // path (binary resolution, walkthrough, download) can route errors here.
  outputChannel = vscode.window.createOutputChannel('Specter');
  ctx.subscriptions.push(outputChannel);

  // AC-01: discover YAML to decide how much of the per-folder wiring runs.
  const allFiles = await vscode.workspace.findFiles('**/*.{yaml,yml}', undefined, 500);
  const filePaths = allFiles.map(u => u.fsPath);
  const hasSpecOrManifest = shouldActivate(filePaths);

  // AC-17 / AC-46 (v1.3.0): walkthrough for empty workspaces. Fires when
  // the workspace has neither specs nor manifest — which means it MUST be
  // checked BEFORE the `shouldActivate` early-return (the two conditions
  // are mutually exclusive, so gating the walkthrough behind shouldActivate
  // made it unreachable).
  const specFiles = filePaths.filter(f => path.basename(f).endsWith('.spec.yaml'));
  const manifestFiles = filePaths.filter(f => path.basename(f) === 'specter.yaml');
  if (shouldShowWalkthrough({ specFiles, hasSpecterManifest: manifestFiles.length > 0 })) {
    // The host files a contributed walkthrough under the contributing
    // extension's own id, so the reference is built from that id and never
    // from a literal publisher.
    void vscode.commands.executeCommand(
      'workbench.action.openWalkthrough',
      `${ctx.extension.id}#specter.gettingStarted`,
    );
  }

  // AC-02 / AC-45 (v1.3.0): binary resolution runs UNCONDITIONALLY (subject
  // to specter.autoDownload). The user's freshly-installed extension must
  // have the CLI available even before any specs exist — otherwise
  // specter.runReverse (the walkthrough's first step) has nothing to call.
  const resolved = await resolveBinary(ctx);
  if (!resolved) return; // modal error already shown from inside resolveBinary

  binaryPath = resolved;

  // Add ~/.specter/bin to the integrated terminal PATH so users can type
  // `specter` directly without needing to configure their shell profile.
  const specterBinDir = path.dirname(defaultCachePath());
  ctx.environmentVariableCollection.prepend('PATH', specterBinDir + path.delimiter);

  // One-time prompt for existing users (and anyone whose rc file doesn't
  // include ~/.specter/bin): offer to run the shell-path command so the
  // CLI works from external terminals. Non-blocking — fire and forget.
  // C-34: only when the shell PATH command would have something to do.
  // A user with their own CLI on PATH, in range or out, has nothing to add.
  const shellDecision = lastPlan ? shellInstallDecision(lastPlan, defaultCachePath()) : null;
  if (shellDecision?.addPath) {
    // The prompt offers what the command will do: install only when the
    // decision says so, not merely because the extension runs its own copy.
    void maybePromptAddCliToShellPath(ctx, specterBinDir, shellDecision.install);
  }

  // Per-workspace-folder setup (AC-22)
  // Subscribed before the initial setup, which awaits one coverage run and
  // one index build per folder: a folder added meanwhile would otherwise
  // never be set up. Removed folders are retired first and without an await,
  // so a handler that is still setting up its additions cannot later tear
  // down a folder that was added again at the same path.
  //
  // Subscribed in every workspace, including one with no project: the first
  // project may join later, and its event is the only notice of it.
  vscode.workspace.onDidChangeWorkspaceFolders(async e => {
    for (const folder of e.removed) teardownFolder(folder);
    await setupOpenFolders(ctx, e.added);
  }, undefined, ctx.subscriptions);

  // The folder list is read here, after the subscription: activation has
  // awaited since it started, and a folder added in that time fired its event
  // before anything was listening. A folder with no manifest costs one walk
  // up the directory tree and gets no client, so in a workspace with no
  // project this loop starts no CLI call and no shared service.
  await setupOpenFolders(ctx, vscode.workspace.workspaceFolders ?? []);

  // If the workspace has no specs or manifest, we're done. Commands are
  // registered, the binary is available, the walkthrough fired if needed.
  // No per-folder client wiring, no tree provider — there's nothing to
  // track coverage for yet. The shared services start when the first folder
  // with a manifest is set up (setupFolder).
  if (!hasSpecOrManifest) return;

  // Spec files with no manifest above them: no folder was set up, and the
  // status bar, the sidebar and the providers are still shown.
  startWorkspaceServices(ctx);
}

/**
 * Create what every activated folder shares: the status bar item, the
 * manifest watcher, the Coverage sidebar, the drift decoration type, and the
 * providers and document hooks. Runs once per activation, however many
 * folders are set up and whichever is first: every creation is behind the one
 * flag, and nothing else in this file creates any of them.
 */
function startWorkspaceServices(ctx: vscode.ExtensionContext): void {
  if (workspaceServicesStarted) return;
  workspaceServicesStarted = true;

  // Status bar (AC-12) — only when we have something to report on.
  statusBarItem = vscode.window.createStatusBarItem(vscode.StatusBarAlignment.Left, 100);
  statusBarItem.command = 'specter.openInsights';
  statusBarItem.text = 'Specter: loading…';
  statusBarItem.show();
  ctx.subscriptions.push(statusBarItem);

  // Watch for specter.yaml creation so `specter init` works without reload.
  const manifestWatcher = vscode.workspace.createFileSystemWatcher('**/specter.yaml');
  manifestWatcher.onDidCreate(async () => {
    for (const folder of (vscode.workspace.workspaceFolders ?? [])) {
      await setupFolder(ctx, folder);
    }
  });
  ctx.subscriptions.push(manifestWatcher);

  // AC-11: Tree view sidebar
  // AC-38 (v0.9.0): createTreeView instead of registerTreeDataProvider so
  // specter.revealInTree has a handle to call .reveal() on — the command
  // was declared in package.json from the start but never actually wired,
  // surfacing as "command 'specter.revealInTree' not found" when invoked.
  treeProvider = new SpecterTreeProvider();
  specterTreeView = vscode.window.createTreeView('specterCoverage', {
    treeDataProvider: treeProvider,
    showCollapseAll: true,
  });
  ctx.subscriptions.push(specterTreeView, treeProvider);

  // AC-14: Drift decoration type
  // AC-42 (v1.3.0): push to subscriptions so the decoration type is
  // disposed on extension deactivation. Previously it leaked across
  // Developer: Reload Window cycles.
  driftDecorationType = vscode.window.createTextEditorDecorationType({
    gutterIconPath: new vscode.ThemeIcon('warning').id ? undefined : undefined,
    overviewRulerColor: 'orange',
    overviewRulerLane: vscode.OverviewRulerLane.Left,
    after: {
      contentText: ' ⚠ spec changed',
      color: new vscode.ThemeColor('editorWarning.foreground'),
    },
  });
  ctx.subscriptions.push(driftDecorationType);

  // Providers (registered once, they read per-folder state as needed)
  registerProviders(ctx);
}

export function deactivate(): void {
  for (const client of clients.values()) client.dispose();
  clients.clear();
  // C-37: a build still waiting on a canceled call must not go on to the next.
  specIndexes.clear();
}

// ---------------------------------------------------------------------------
// Per-folder lifecycle
// ---------------------------------------------------------------------------

/**
 * Set up each of `folders` that is still open when its turn comes. Each setup
 * awaits a coverage run and an index build, and the workspace can change
 * meanwhile: a folder that has left is skipped.
 */
async function setupOpenFolders(
  ctx: vscode.ExtensionContext,
  folders: readonly vscode.WorkspaceFolder[],
): Promise<void> {
  for (const folder of folders) {
    const open = (vscode.workspace.workspaceFolders ?? []).some(
      f => f.uri.fsPath === folder.uri.fsPath,
    );
    if (open) await setupFolder(ctx, folder);
  }
}

async function setupFolder(
  ctx: vscode.ExtensionContext,
  folder: vscode.WorkspaceFolder,
): Promise<void> {
  const key = createClientKey(folder.uri.fsPath);
  if (clients.has(key)) return;

  const manifestPath = resolveManifestPath(
    folder.uri.fsPath,
    p => {
      try { require('fs').accessSync(p); return true; }
      catch { return false; }
    },
    // Pre-v0.8.1, this call only passed the first two args. That caused
    // resolveManifestPath to treat folder.uri.fsPath as a file path and
    // dirname() up one level before the first check — so /home/.../jwtms
    // would search /home/.../projects/specter.yaml first and never check
    // /home/.../jwtms/specter.yaml at all. The third arg fixes that by
    // telling the resolver "this path IS the starting directory."
    p => {
      try { return require('fs').statSync(p).isDirectory(); }
      catch { return false; }
    },
  );
  if (!manifestPath) return;

  // The first folder with a manifest brings up the shared services, before
  // its coverage run so the status bar and the providers exist when the
  // report arrives. It may be a folder that joined a workspace with no project.
  startWorkspaceServices(ctx);

  const client = new SpecterClient({
    binaryPath: binaryPath!,
    manifestPath,
    workspaceFolder: folder.uri.fsPath,
  });
  clients.set(key, client);
  specIndexes.open(key);

  const dc = vscode.languages.createDiagnosticCollection(`specter-${key}`);
  ctx.subscriptions.push(dc);
  diagnosticCollections.set(key, dc);

  const replacer = new DiagnosticReplacer({
    set: (uri, diags) => dc.set(vscode.Uri.file(uri), diags as vscode.Diagnostic[]),
    delete: uri => dc.delete(vscode.Uri.file(uri)),
  });
  diagnosticReplacers.set(key, replacer);

  // Initial coverage run
  await runCoverageForFolder(key, client);
}

function teardownFolder(folder: vscode.WorkspaceFolder): void {
  const key = createClientKey(folder.uri.fsPath);
  clients.get(key)?.dispose();
  clients.delete(key);
  // C-37: the index goes with the folder, and a build in progress goes stale.
  specIndexes.close(key);
  diagnosticCollections.get(key)?.dispose();
  diagnosticCollections.delete(key);
  diagnosticReplacers.delete(key);
  // AC-54: a removed folder's report must not linger in the merged view.
  coverageReports.delete(key);
  coverageErrorFolders.delete(key);
  if (!coverageErrorFolders.size) updateStatusBar(coverageReports.merged());
  treeProvider?.refresh();
}

// ---------------------------------------------------------------------------
// Binary resolution (AC-02)
// ---------------------------------------------------------------------------

async function resolveBinary(ctx: vscode.ExtensionContext): Promise<string | null> {
  const cfg = vscode.workspace.getConfiguration('specter');
  const workspaceSetting = cfg.get<string>('binaryPath') || null;
  const nodeFs = require('fs');

  const range = ctx.extension.packageJSON?.specterCli?.range as string | undefined;
  if (!range) {
    vscode.window.showErrorMessage(
      'Specter: this extension build declares no supported CLI range (package.json specterCli.range). Reinstall the extension.',
      { modal: true },
    );
    return null;
  }
  const privateVersion = await resolvePrivateVersion(ctx);
  if (!privateVersion) return null;

  // C-34: the decision is a pure plan. Everything below only carries it out.
  const plan = planBinaryResolution({
    workspaceSetting,
    which: name => {
      try {
        const out = require('child_process').execFileSync('which', [name], { encoding: 'utf8' });
        return (out as string).trim() || null;
      } catch { return null; }
    },
    fs: {
      exists: p => { try { nodeFs.accessSync(p); return true; } catch { return false; } },
      isExecutable: p => {
        try { nodeFs.accessSync(p, nodeFs.constants.X_OK); return true; }
        catch { return false; }
      },
    },
    // C-01: a candidate counts only if it is a real binary that answers
    // --version. A corrupt file on PATH is not a candidate, wherever it is.
    probeVersion: p => (isBinaryFile(p) ? getCachedBinaryVersion(p) : null),
    userBinPath: defaultCachePath(),
    privateDir: privateCliDir(),
    privateVersion,
    range,
    platform: process.platform,
  });
  lastPlan = plan;

  for (const sk of plan.skipped) {
    outputChannel?.appendLine(
      `Specter: not using ${sk.path} (version ${sk.version}); this extension supports ${sk.range}. ` +
      'The file was left unchanged. The extension uses its own copy instead.',
    );
  }

  if (plan.source === 'workspace-setting') {
    // C-01: validated regardless of source. A path the user named is never
    // modified; an invalid one is reported and the run stops.
    if (!isBinaryFile(plan.resolved) || !getCachedBinaryVersion(plan.resolved)) {
      vscode.window.showErrorMessage(
        `Specter binary at ${plan.resolved} (via specter.binaryPath) is not a valid executable. Fix or clear the setting.`,
        { modal: true },
      );
      return null;
    }
    return plan.resolved;
  }

  if (!plan.download) return plan.resolved;

  if (!cfg.get<boolean>('autoDownload', true)) {
    vscode.window.showErrorMessage(
      'Specter binary not found. Set specter.binaryPath or enable specter.autoDownload.',
      { modal: true },
    );
    return null;
  }
  // The private copy is the extension's own: a stale or corrupt file there
  // is replaced. Nothing else is ever unlinked from here.
  try { nodeFs.unlinkSync(plan.download.target); } catch { /* absent */ }
  return downloadBinary(ctx, plan.download);
}

/**
 * C-27: the version the private copy should be. The extension's own version
 * unless specter.version names another or asks for the latest release.
 */
async function resolvePrivateVersion(ctx: vscode.ExtensionContext): Promise<string | null> {
  const versionSetting = vscode.workspace.getConfiguration('specter').get<string>('version', '');
  let wanted: string;
  try {
    wanted = privateVersionFor(versionSetting, ctx.extension.packageJSON);
  } catch (e) {
    vscode.window.showErrorMessage(`Specter: ${e instanceof Error ? e.message : String(e)}`, { modal: true });
    return null;
  }
  if (wanted !== 'latest') return wanted;
  try {
    return await resolveLatestVersion();
  } catch (e) {
    vscode.window.showErrorMessage(`Specter: could not resolve the latest release: ${e}`, { modal: true });
    return null;
  }
}

async function downloadBinary(ctx: vscode.ExtensionContext, target: { version: string; target: string }): Promise<string | null> {

  return vscode.window.withProgress(
    { location: vscode.ProgressLocation.Notification, title: 'Downloading Specter CLI…', cancellable: false },
    async (progress) => {
      try {
        // 1. The version and the target come from the plan (C-34): always
        // the private copy, never the user's.
        progress.report({ message: 'resolving version…' });
        const version = target.version;

        // 2. Build download URL
        const dlOpts = { version, os: process.platform, arch: process.arch };
        const url = buildDownloadUrl(dlOpts);
        const targetPath = target.target;
        const archiveName = assetName(dlOpts);
        const format: 'tar.gz' | 'zip' = process.platform === 'win32' ? 'zip' : 'tar.gz';

        // 3. Download archive
        progress.report({ message: `downloading v${version}…` });
        const archiveData = await httpsGet(url);

        // 4. Verify SHA256 — MANDATORY.
        // AC-47 (v1.3.0): no silent fallback. Any failure in the
        // verification chain (checksums.txt unreachable, archive absent
        // from checksums.txt, hash mismatch) is a hard fail. Prior
        // behavior let a MITM attacker selectively block checksums.txt
        // while delivering a tampered archive; that class of attack is
        // no longer possible.
        progress.report({ message: 'verifying checksum…' });
        let checksums: Map<string, string>;
        try {
          checksums = await downloadChecksums(version);
        } catch (e) {
          const msg = e instanceof Error ? e.message : String(e);
          vscode.window.showErrorMessage(
            `Specter download failed: unable to retrieve checksums.txt for v${version} (${msg}). Refusing to install unverified binary.`,
            { modal: true },
          );
          return null;
        }
        const expectedHash = checksums.get(archiveName);
        if (!expectedHash) {
          vscode.window.showErrorMessage(
            `Specter download failed: no checksum entry for ${archiveName} in checksums.txt for v${version}. Refusing to install unverified binary.`,
            { modal: true },
          );
          return null;
        }
        const valid = await verifyChecksum(archiveData, expectedHash);
        if (!valid) {
          vscode.window.showErrorMessage(
            'Specter download failed: SHA256 checksum mismatch. The binary may have been tampered with.',
            { modal: true },
          );
          return null;
        }

        // 5. Extract binary from archive
        progress.report({ message: 'extracting binary…' });
        await extractBinary(archiveData, format, targetPath);

        // 6. Validate the extracted binary is actually executable
        const installedVersion = getCachedBinaryVersion(targetPath);
        if (!installedVersion) {
          // Extraction produced a corrupt file — clean up and report
          try { require('fs').unlinkSync(targetPath); } catch { /* ignore */ }
          vscode.window.showErrorMessage(
            'Specter download failed: extracted binary is not executable. Try again or install manually.',
            { modal: true },
          );
          return null;
        }

        vscode.window.showInformationMessage(`Specter CLI v${installedVersion} installed successfully.`);
        return targetPath;
      } catch (e) {
        vscode.window.showErrorMessage(`Failed to download Specter: ${e}`, { modal: true });
        return null;
      }
    },
  );
}

// ---------------------------------------------------------------------------
// External-terminal PATH prompt
// ---------------------------------------------------------------------------

const ADD_PATH_PROMPT_DISMISSED_KEY = 'specter.addPathPromptDismissed';

/**
 * Backwards-compat DX: users who installed the extension before v0.6.8 may
 * have the CLI cached at `~/.specter/bin/specter` but not on their shell
 * PATH. Every time they drop to a non-VS-Code terminal they have to type
 * the full path. Prompt them (non-blocking) to run the shell-path command.
 *
 * Skips silently for: unknown shells, missing rc files (we don't create one
 * on someone's behalf), rc files that already reference the bin dir, and
 * users who've opted out via "Don't show again".
 */
async function maybePromptAddCliToShellPath(
  ctx: vscode.ExtensionContext,
  binDir: string,
  installFirst: boolean,
): Promise<void> {
  const fs = require('fs');

  const dismissed = ctx.globalState.get<boolean>(ADD_PATH_PROMPT_DISMISSED_KEY, false);
  const shell = process.env.SHELL || '';
  const cfg = detectShellConfig({ shell, platform: process.platform, home: os.homedir() }, binDir);
  if (!cfg) return;

  let rcContents: string | null = null;
  try { rcContents = fs.readFileSync(cfg.rcFile, 'utf8'); } catch { /* missing file → null */ }

  if (!shouldPromptAddPath(rcContents, binDir, dismissed)) return;

  const pick = await vscode.window.showInformationMessage(
    installFirst
      ? `The Specter CLI is available to VS Code but not to your shell. Install a copy at ${binDir} and add it to ${cfg.rcFile}?`
      : `Specter CLI is installed at ${binDir} but not on your shell PATH. ` +
        `Run \`specter\` from external terminals by adding it to ${cfg.rcFile}.`,
    'Add to PATH',
    "Don't show again",
  );

  if (pick === 'Add to PATH') {
    await vscode.commands.executeCommand('specter.addCliToShellPath');
  } else if (pick === "Don't show again") {
    await ctx.globalState.update(ADD_PATH_PROMPT_DISMISSED_KEY, true);
  }
}

// ---------------------------------------------------------------------------
// Coverage run helpers
// ---------------------------------------------------------------------------

/** C-39: the test-save state of one folder instance, made on first use. */
function testSaveState(client: SpecterClient): TestSaveState {
  let state = testSaveStates.get(client);
  if (!state) {
    state = { listed: new Set(), outstanding: new Set(), waiting: new Set(), refreshing: false };
    testSaveStates.set(client, state);
  }
  return state;
}

/**
 * What a coverage run took in: the report its answer replaced, which is
 * undefined for a folder's first report, and the report it stored.
 */
interface CoverageIntake {
  replaced: CoverageReport | undefined;
  stored: CoverageReport;
}

/**
 * Run coverage for one folder and take the report in. Every coverage run goes
 * through here: the load at activation, a spec save (AC-55), Run Sync and a
 * test file save (C-39). Resolves with what was taken in, or undefined when
 * the run failed, was canceled or belongs to a removed folder.
 */
async function runCoverageForFolder(
  key: string,
  client: SpecterClient,
): Promise<CoverageIntake | undefined> {
  // C-37: the run belongs to the folder instance that owns `client`. Once that
  // folder is removed, or removed and added again under the same key, its
  // answer and its failure are dropped before anything is written.
  const retired = (): boolean => clients.get(key) !== client;
  // C-39: the run is outstanding from here until its report is taken in or it
  // fails or is canceled. The index build after the intake does not extend it.
  const state = testSaveState(client);
  let endRun!: () => void;
  const run = new Promise<void>(resolve => { endRun = resolve; });
  state.outstanding.add(run);
  const settle = (): void => {
    state.outstanding.delete(run);
    endRun();
  };
  try {
    const result = await client.coverage();
    if (retired()) return undefined;
    // AC-54: store under the folder key; AC-33: normalize CLI-relative
    // paths against the owning folder's CLI cwd at ingestion time.
    //
    // No cast. coverage() returns CoverageReport, the same declaration the
    // store holds, so the two cannot drift. The `as unknown as` that used to
    // sit here erased the compiler's ability to notice when they did.
    const replaced = coverageReports.get(key);
    coverageReports.set(key, result, client.cliCwd);
    const report = coverageReports.get(key)!;
    const intake: CoverageIntake = { replaced, stored: report };
    // C-39: a completed measurement says which files reached a report. A
    // refusal leaves that list as it was.
    if (!report.stopReason) {
      state.listed = new Set((report.entries ?? []).flatMap(entry => entry.testFiles ?? []));
    }
    settle();

    // spec-vscode C-33: name any refused folder in the Output channel, after
    // the store write so the aggregate reflects this run. The aggregate, not
    // this folder's report: a refusal has to arrive with the folder that
    // produced it, and a singular report carries no folder identity at all.
    const merged = coverageReports.merged();
    if (outputChannel) {
      reportStopReasons(outputChannel, merged);
    }

    // spec-vscode C-33: refusal state is read BEFORE entries, summary or parse
    // errors. A refused run carries an empty entries list and no parse errors,
    // so the branch below would take it for a clean measurement: update the
    // status bar from a zero-entry aggregate and delete the folder from
    // coverageErrorFolders. A run that measured nothing would be recorded as a
    // run that found nothing wrong.
    if (isFolderRefused(merged, key)) {
      setStatusBarError('Specter: coverage did not run. Click to view details.');
      coverageErrorFolders.add(key);
      treeProvider?.refresh();
      return intake;
    }

    // v0.9.0: parse errors flow through the report now, not a rejected
    // promise. Distinguish "CLI ran but parses failed" from the happy path
    // so the sidebar + status bar reflect the real state.
    const parseErrors = report.parseErrors ?? [];
    pushCoverageParseDiagnostics(key, parseErrors);
    if (parseErrors.length > 0) {
      outputChannel?.appendLine(
        `[${new Date().toISOString()}] coverage for ${key}: ${parseErrors.length} parse error(s):`,
      );
      for (const pe of parseErrors) {
        const loc = pe.line ? `:${pe.line}` : '';
        outputChannel?.appendLine(`  ${pe.file}${loc} — ${pe.message}`);
      }
      setStatusBarError('Specter: parse errors. Click to view details.');
      coverageErrorFolders.add(key);
    } else {
      updateStatusBar(merged);
      coverageErrorFolders.delete(key);
    }
    treeProvider?.refresh();

    // C-37: a completed measurement replaces the folder's index. This is the
    // last step, so everything above still runs in the turn the report
    // arrived in. The build reads each spec file through the same client, so
    // its calls queue behind one another (C-04), and it never rejects.
    // C-38: the same build reads the test files the report lists and
    // publishes that peer evidence with the index.
    await specIndexes.rebuild(key, report, client, file => fs.promises.readFile(file, 'utf8'));
    treeProvider?.refreshSpecIndex();
    return intake;
  } catch (e) {
    // AC-59: the run yielded no parseable document, either because it failed
    // to spawn or because stdout carried nothing the client could read. Those
    // are process-level problems, not per-spec parse failures. The stored
    // report and the folder's diagnostics stay as they were, because an empty
    // sidebar would claim a clean workspace that was never measured.
    if (isAborted(e) || retired()) return undefined;
    const msg = e instanceof Error ? e.message : String(e);
    outputChannel?.appendLine(`[${new Date().toISOString()}] coverage failed for ${key}: ${msg}`);
    setStatusBarError('Specter coverage failed. Click to view details.');
    coverageErrorFolders.add(key);
    return undefined;
  } finally {
    // Every path that did not take a report in ends the run here.
    settle();
  }
}

/**
 * AC-34 (v0.9.0): push CLI-reported parse errors into the per-folder
 * DiagnosticCollection so VS Code's Problems panel shows one clickable
 * entry per broken spec file. Previously the only surfacing was a single
 * sidebar message and lines in the Output channel — users couldn't jump
 * to the offending file without copy-pasting the path.
 */
function pushCoverageParseDiagnostics(
  key: string,
  parseErrors: ReadonlyArray<{ file: string; path?: string; type?: string; message: string; line?: number; column?: number }>,
): void {
  const dc = diagnosticCollections.get(key);
  if (!dc) return;
  // Clear prior coverage-sourced diagnostics for this folder. We clear
  // everything tagged with our source; per-file replacement happens below.
  dc.clear();
  const grouped = buildCoverageParseDiagnostics(parseErrors as { file: string; path?: string; type?: string; message: string; line?: number; column?: number }[]);
  for (const { file, diagnostics } of grouped) {
    // AC-54: parse-error paths arrive absolute — normalized against the
    // OWNING folder at report-ingestion time (AC-33). resolveWorkspacePath
    // is a no-op for absolute paths; it remains only as a safety net for
    // a path that somehow skipped ingestion.
    const abs = resolveWorkspacePath(file);
    const uri = vscode.Uri.file(abs);
    const vsDiags = diagnostics.map(d => {
      // C-32 binds the range that reaches the collection, so the builder's
      // range arrives here unchanged, the way toVscodeDiagnostic passes the
      // check and parse ranges. This site used to clamp the end character to
      // 1,000,000. Under C-32 the end is a constant the builder sets, so the
      // clamp guarded no input and only re-decided a value the spec fixes. It
      // could also invert a range, because the start character comes from the
      // CLI and was never clamped.
      const range = new vscode.Range(
        d.range.start.line,
        d.range.start.character,
        d.range.end.line,
        d.range.end.character,
      );
      const diag = new vscode.Diagnostic(
        range,
        d.message,
        d.severity === 'error' ? vscode.DiagnosticSeverity.Error : vscode.DiagnosticSeverity.Warning,
      );
      diag.source = d.source;
      return diag;
    });
    dc.set(uri, vsDiags);
  }
}

/**
 * C-18, C-30: deactivation cancels whatever is in flight. A run the extension
 * canceled itself is not a failure and is not reported as one.
 */
function isAborted(err: unknown): boolean {
  return err instanceof Error && err.message === 'aborted';
}

/**
 * AC-59: name the command and the file in a failed invocation, so the
 * Output-channel line reads `check failed for <file>: <message>` rather than a
 * bare CLI error. The original message is kept whole, which is what lets a
 * spawn failure name its own errno (AC-60). A cancellation is rethrown
 * untouched so the caller can still tell it apart.
 */
function failedInvocation(command: string, target: string): (err: unknown) => never {
  return (err: unknown): never => {
    if (isAborted(err)) {
      throw err;
    }
    const msg = err instanceof Error ? err.message : String(err);
    throw new Error(`${command} failed for ${target}: ${msg}`);
  };
}

/**
 * AC-49: curry a rejection handler that logs drift-scan failures to the
 * Specter Output channel. Replaces `.catch(() => {})` at the two drift
 * hook sites so the user has somewhere to see the failure.
 */
function logDriftFailure(filePath: string): (err: unknown) => void {
  return (err: unknown) => {
    const msg = err instanceof Error ? err.message : String(err);
    outputChannel?.appendLine(
      `[${new Date().toISOString()}] drift scan failed for ${filePath}: ${msg}`,
    );
  };
}

function setStatusBarError(tooltip: string): void {
  if (!statusBarItem) return;
  statusBarItem.show();
  statusBarItem.text = '$(error) Specter: error';
  statusBarItem.backgroundColor = new vscode.ThemeColor('statusBarItem.errorBackground');
  statusBarItem.tooltip = tooltip;
  statusBarItem.command = 'specter.showOutput';
}

function updateStatusBar(report: MergedCoverageReport | null): void {
  if (!statusBarItem) return;

  // The wrapper applies the decision and holds no policy of its own. The rule
  // lives in statusBarPresentation, where its outcome is testable; a copy here
  // would be a second rule that can disagree with the tested one.
  const presentation = statusBarPresentation(report);
  if (presentation.kind === 'hidden') {
    statusBarItem.hide();
    return;
  }
  statusBarItem.show();
  if (presentation.kind === 'error') {
    setStatusBarError(presentation.message);
    return;
  }
  statusBarItem.text = presentation.text;
  statusBarItem.tooltip = presentation.tooltip;
  statusBarItem.command = 'specter.openInsights';
  statusBarItem.backgroundColor = presentation.colorToken
    ? new vscode.ThemeColor(presentation.colorToken)
    : undefined;
}

// ---------------------------------------------------------------------------
// Provider registration
// ---------------------------------------------------------------------------

function registerProviders(ctx: vscode.ExtensionContext): void {
  const specYamlSelector: vscode.DocumentSelector = {
    language: 'yaml',
    pattern: '**/*.spec.yaml',
  };
  const testFileSelector: vscode.DocumentSelector = [
    { pattern: '**/*.test.{ts,js,go,py}' },
    { pattern: '**/*_test.go' },
    { pattern: '**/*_test.py' },
  ];

  // -- Completion: @spec and @ac in test files (AC-07, AC-08)
  ctx.subscriptions.push(
    vscode.languages.registerCompletionItemProvider(
      testFileSelector,
      {
        provideCompletionItems(doc, pos) {
          const lineText = doc.lineAt(pos.line).text;

          if (/@spec\s*$/.test(lineText.slice(0, pos.character))) {
            return buildSpecCompletions(specIndexFor(doc.uri), doc.uri.fsPath).map(item =>
              toVscodeCompletion(item),
            );
          }

          if (/@ac\s*$/.test(lineText.slice(0, pos.character))) {
            return buildACCompletions(
              specIndexFor(doc.uri),
              doc.getText(),
              pos.line,
            ).map(item => toVscodeCompletion(item));
          }

          return [];
        },
      },
      '@',
    ),
  );

  // -- Hover: @ac annotation in test files (AC-09, AC-32)
  ctx.subscriptions.push(
    vscode.languages.registerHoverProvider(testFileSelector, {
      provideHover(doc, pos) {
        const line = doc.lineAt(pos.line).text;
        const m = line.match(/\/\/\s*@ac\s+(AC-\d+)/);
        if (!m) return;

        const specID = findNearestSpecAnnotation(doc.getText(), pos.line);
        if (!specID) return;

        // C-38: the verdict is read from the owning folder's current report
        // and from nothing else. The peer files come from the evidence last
        // published with that folder's index, which can be one measurement
        // behind the report. The list is shown only for a covered verdict,
        // whatever the older report read. Nothing is read or run here.
        const verdict = criterionVerdict(coverageReportFor(doc.uri), specID, m[1]);
        const peers = peerEvidenceFor(doc.uri);
        const coveredByFiles = resolveCoveringFiles(
          peers.report,
          peers.records,
          specID,
          m[1],
          doc.uri.fsPath,
          path.resolve,
        );

        const hover = buildAnnotationHover(specIndexFor(doc.uri), specID, m[1], {
          verdict,
          coveredByFiles,
        });
        if (!hover.contents) return;
        return new vscode.Hover(new vscode.MarkdownString(hover.contents));
      },
    }),
  );

  // -- Hover: constraint ID in spec files (AC-06)
  ctx.subscriptions.push(
    vscode.languages.registerHoverProvider(specYamlSelector, {
      provideHover(doc, pos) {
        const word = doc.getText(doc.getWordRangeAtPosition(pos, /C-\d+/));
        if (!word) return;

        const specID = specEntryFor(doc.uri)?.id;
        if (!specID) return;

        // C-38: each criterion's verdict comes from the spec's entry in the
        // owning folder's current measured report. With no such entry both
        // lists are empty and every criterion reads not measured.
        const entry = measuredEntry(coverageReportFor(doc.uri), specID);
        const hover = buildConstraintHover(specIndexFor(doc.uri), specID, word, {
          coveredACIDs: entry?.coveredACs ?? [],
          uncoveredACIDs: entry?.uncoveredACs ?? [],
        });
        if (!hover.contents) return;
        return new vscode.Hover(new vscode.MarkdownString(hover.contents));
      },
    }),
  );

  // -- Go-to-definition (AC-10)
  ctx.subscriptions.push(
    vscode.languages.registerDefinitionProvider(specYamlSelector, {
      provideDefinition(doc, pos) {
        const word = doc.getText(doc.getWordRangeAtPosition(pos, /[\w-]+/));
        if (!word) return;

        // Check if it's a constraint ref (C-NN pattern)
        if (/^C-\d+$/.test(word)) {
          const target = resolveDefinitionTarget(specIndexFor(doc.uri), {
            kind: 'constraint_ref',
            value: word,
            sourceFile: doc.uri.fsPath,
          });
          if (target) {
            return new vscode.Location(vscode.Uri.file(target.file), new vscode.Position(target.line, 0));
          }
        }

        // Check if it's a spec_id reference
        const target = resolveDefinitionTarget(specIndexFor(doc.uri), {
          kind: 'spec_id',
          value: word,
          sourceFile: doc.uri.fsPath,
        });
        if (target) {
          return new vscode.Location(vscode.Uri.file(target.file), new vscode.Position(target.line, 0));
        }
      },
    }),
  );

  // -- Code actions: quick-fix for unannotated test functions (AC-15)
  ctx.subscriptions.push(
    vscode.languages.registerCodeActionsProvider(testFileSelector, {
      provideCodeActions(doc, range, context) {
        const actions: vscode.CodeAction[] = [];
        for (const diag of context.diagnostics) {
          const diagnostic = diag as vscode.Diagnostic & {
            __specterQuickFix?: boolean;
            __specterBestGuessSpecID?: string;
          };
          if (diagnostic.__specterQuickFix) {
            const fix = buildQuickFix({
              specID: diagnostic.__specterBestGuessSpecID ?? '',
              functionLine: range.start.line,
            });
            const action = new vscode.CodeAction(
              'Add @spec and @ac annotation',
              vscode.CodeActionKind.QuickFix,
            );
            action.edit = new vscode.WorkspaceEdit();
            const insertPos = new vscode.Position(fix.insertLine, 0);
            action.edit.insert(doc.uri, insertPos, fix.text);
            action.isPreferred = true;
            actions.push(action);
          }
        }
        return actions;
      },
    }),
  );

  // -- Code actions: quick-fix for known-removed fields (spec-vscode AC-52,
  //    with shape-aware refusal per AC-53). When a parse diagnostic on a
  //    .spec.yaml file flags `Unknown field 'X'` and X is in the
  //    known-removed-fields list (initial v0.12 list: `trust_level`), offer
  //    a `Remove deprecated field 'X'` CodeAction that deletes the
  //    offending line. Pairs with `specter doctor --fix`'s strip-trust-level
  //    rewrite (CLI path applies the same repair).
  //
  //    C-29: refuse to offer the action when the diagnostic's line has a
  //    block-scalar value, an empty value (next-line content), or an
  //    unterminated quoted string — line-deletion on those shapes orphans
  //    continuation lines and corrupts the file. Mirrors the migrate
  //    package's yaml-aware refusal.
  ctx.subscriptions.push(
    vscode.languages.registerCodeActionsProvider(specYamlSelector, {
      provideCodeActions(doc, range, context) {
        const actions: vscode.CodeAction[] = [];
        for (const diag of context.diagnostics) {
          // Only act on diagnostics whose range overlaps the requested range.
          if (!diag.range.intersection(range)) {
            continue;
          }
          const fieldName = matchRemovedFieldDiagnostic(diag.message);
          if (!fieldName) {
            continue;
          }
          const lineNumber = diag.range.start.line;
          const line = doc.lineAt(lineNumber);
          // C-29: shape-aware refusal. Silent skip — no action offered.
          if (!isLineSafeToDelete(line.text)) {
            continue;
          }
          const action = new vscode.CodeAction(
            `Remove deprecated field '${fieldName}'`,
            vscode.CodeActionKind.QuickFix,
          );
          action.diagnostics = [diag];
          action.isPreferred = true;
          // Delete the offending line (and its trailing newline so the
          // surrounding YAML stays clean).
          const deleteRange = line.rangeIncludingLineBreak;
          action.edit = new vscode.WorkspaceEdit();
          action.edit.delete(doc.uri, deleteRange);
          actions.push(action);
        }
        return actions;
      },
    }, {
      providedCodeActionKinds: [vscode.CodeActionKind.QuickFix],
    }),
  );

  // -- Code lens: AC suggestions (AC-21)
  ctx.subscriptions.push(
    vscode.languages.registerCodeLensProvider(testFileSelector, {
      provideCodeLenses(doc) {
        const lenses: vscode.CodeLens[] = [];
        const text = doc.getText();
        const fnPattern = /^(export\s+)?(async\s+)?function\s+(\w+)/gm;
        let m: RegExpExecArray | null;

        while ((m = fnPattern.exec(text)) !== null) {
          const pos = doc.positionAt(m.index);
          // Skip if already annotated
          const prevLine = pos.line > 0 ? doc.lineAt(pos.line - 1).text : '';
          if (/@spec|@ac/.test(prevLine)) continue;

          const body = text.slice(m.index, m.index + 400);
          const suggestions = suggestACsForFunction(specIndexFor(doc.uri), body);
          if (suggestions.length === 0) continue;

          for (const sug of suggestions) {
            lenses.push(
              new vscode.CodeLens(new vscode.Range(pos, pos), {
                title: `$(lightbulb) @ac ${sug.acID} — ${sug.description.slice(0, 50)}…`,
                command: 'specter._insertAnnotation',
                arguments: [doc.uri, pos.line, sug.specID, sug.acID],
              }),
            );
          }
        }

        return lenses;
      },
    }),
  );

  // -- File decoration provider (AC-20)
  ctx.subscriptions.push(
    vscode.window.registerFileDecorationProvider({
      onDidChangeFileDecorations: treeProvider?.onDidChangeTreeData,
      provideFileDecoration(uri) {
        if (!uri.fsPath.endsWith('.spec.yaml')) return;
        const entry = coverageEntryFor(uri);
        if (!entry) return;

        const dec = buildFileDecoration(entry);
        return {
          badge: dec.badge,
          color: new vscode.ThemeColor(dec.color),
          tooltip: dec.tooltip,
        };
      },
    }),
  );

  // -- AC-05: Gutter icons on ACs in spec files via CodeLens
  ctx.subscriptions.push(
    vscode.languages.registerCodeLensProvider(specYamlSelector, {
      onDidChangeCodeLenses: treeProvider?.onDidChangeTreeData,
      provideCodeLenses(doc) {
        const entry = coverageEntryFor(doc.uri);
        if (!entry) return [];

        const decorations = buildACDecorations({
          coveredACs: entry.coveredACs ?? [],
          uncoveredACs: entry.uncoveredACs ?? [],
        });
        const outcomes = new Map(entry.tier1Evidence
          ? entry.criteria.map(row => [row.acID, row.resultStatus] as const)
          : []);

        const lenses: vscode.CodeLens[] = [];
        for (let i = 0; i < doc.lineCount; i++) {
          const lineText = doc.lineAt(i).text;
          const acMatch = lineText.match(/id:\s*(AC-\d+)/);
          if (!acMatch) continue;
          const acID = acMatch[1];
          const dec = decorations.find(d => d.acID === acID);
          if (!dec) continue;

          const icon = dec.kind === 'covered' ? '$(check)'
            : dec.kind === 'uncovered' ? '$(circle-slash)'
            : '$(warning)';
          let label = `${icon} ${dec.endOfLineText || dec.kind}`;
          const outcome = outcomes.get(acID);
          if (outcome === null) label += ' · no recorded result';
          else if (outcome !== undefined) label += ` · recorded: ${outcome}`;
          lenses.push(new vscode.CodeLens(new vscode.Range(i, 0, i, 0), {
            title: label,
            command: '',
          }));
        }
        return lenses;
      },
    }),
  );

  // -- Diagnostics on type/save (AC-03, AC-04)
  registerDiagnosticHooks(ctx);
}

function registerDiagnosticHooks(ctx: vscode.ExtensionContext): void {
  const debounceMap = new Map<string, NodeJS.Timeout>();

  // On-type debounce: 400ms, parse only (AC-03)
  // client.parse gets the file path, so the run reports the file on disk,
  // not the buffer (AC-03).
  ctx.subscriptions.push(
    vscode.workspace.onDidChangeTextDocument(e => {
      // AC-40: `specter parse` is spec-schema-only. Running it against the
      // project manifest (specter.yaml) surfaces false "Missing required
      // field 'spec'" / "Unknown field 'settings'" diagnostics — the
      // manifest has a system: block, not a spec: block. Gate on
      // `.spec.yaml` like the hover, completion, and codelens hooks do.
      if (!isSpecDocument(e.document)) return;
      const uri = e.document.uri.toString();
      const existing = debounceMap.get(uri);
      if (existing) clearTimeout(existing);

      debounceMap.set(
        uri,
        setTimeout(async () => {
          debounceMap.delete(uri);
          const client = clientForDocument(e.document);
          const replacer = replacerForDocument(e.document);
          if (!client || !replacer) return;

          try {
            const result = await client.parse(e.document.uri.fsPath);
            const diags = buildDiagnostics({ parseErrors: result.errors, checkDiagnostics: [] });
            replacer.replace(
              e.document.uri.fsPath,
              diags.map(d => toVscodeDiagnostic(d)),
            );
          } catch (err) {
            // AC-48: route to Output channel instead of silent ignore.
            // AC-59: the existing diagnostics stay put. replace() runs on the
            // success path only, so a failed run never empties the panel.
            if (isAborted(err)) return;
            const msg = err instanceof Error ? err.message : String(err);
            outputChannel?.appendLine(
              `[${new Date().toISOString()}] parse failed for ${e.document.uri.fsPath}: ${msg}`,
            );
            setStatusBarError('Specter: parse failed. Click to view details.');
          }
        }, 400),
      );
    }),
  );

  // On-save: check + coverage (AC-04)
  ctx.subscriptions.push(
    vscode.workspace.onDidSaveTextDocument(async doc => {
      // AC-40: same gate as on-change — don't parse-as-spec a manifest.
      if (!isSpecDocument(doc)) return;
      const client = clientForDocument(doc);
      const replacer = replacerForDocument(doc);
      if (!client || !replacer) return;

      try {
        const [parseResult, checkResult] = await Promise.all([
          client.parse(doc.uri.fsPath).catch(failedInvocation('parse', doc.uri.fsPath)),
          client.check().catch(failedInvocation('check', doc.uri.fsPath)),
        ]);

        const owner = vscode.workspace.getWorkspaceFolder(doc.uri);
        if (!owner) return;
        const ownerKey = createClientKey(owner.uri.fsPath);
        if (clients.get(ownerKey) !== client) return;
        const parsed = buildDiagnostics({ parseErrors: parseResult.errors, checkDiagnostics: [] });
        const checked = checksByFile(
          checkResult.diagnostics, coverageReports.get(ownerKey)?.entries ?? [],
          path.join(client.cliCwd, 'specter.yaml'),
        );
        replacer.replaceOnSave(
          doc.uri.fsPath,
          parsed.map(toVscodeDiagnostic),
          new Map(Array.from(checked, ([file, list]) => [file, list.map(toVscodeDiagnostic)])),
        );

        // AC-55: whole-report refresh for the saved file's folder — the
        // same ingestion path the initial activation load uses (path
        // normalization, parse-error diagnostics, status bar and tree
        // refresh). The pre-1.7.0 implementation regex-scanned the saved
        // YAML for `// @spec` slash comments (a shape normal #-commented
        // spec files never match) and spliced the fresh report's
        // entries[0] into the matched spec's slot — corrupting the report
        // whenever the saved spec wasn't the report's first entry.
        const folder = vscode.workspace.getWorkspaceFolder(doc.uri);
        if (folder) {
          const key = createClientKey(folder.uri.fsPath);
          await runCoverageForFolder(key, client);
          // The folder was removed during the run. Whatever the key holds now
          // belongs to another folder instance, so this save stops here.
          if (clients.get(key) !== client) return;

          // Notification discipline (AC-18), evaluated against the fresh
          // report's entry for the saved spec — located by specFile, not
          // by position or regex-derived ID (AC-55).
          const fresh = coverageReports.get(key);
          const entry = fresh
            ? findEntryBySpecFile(fresh.entries ?? [], doc.uri.fsPath)
            : undefined;
          if (entry && !entry.passesThreshold) notifyBelowThreshold(entry);
        }
      } catch (err) {
        // AC-59, C-26: an invocation that produced no parseable document
        // failed, whatever it exited with. Report it and leave the folder's
        // diagnostics alone. Replacing them with an empty set would put an
        // empty Problems panel in front of the user, which claims a clean
        // workspace that was never checked. No notification: the Output
        // channel and the status bar are the surfacing (C-30).
        if (!isAborted(err)) {
          const msg = err instanceof Error ? err.message : String(err);
          outputChannel?.appendLine(`[${new Date().toISOString()}] ${msg}`);
          setStatusBarError('Specter: on-save run failed. Click to view details.');
        }
      }

      // C-40: every save of a spec file in an active folder is compared with
      // its committed version, whatever the rest of the save found. It runs
      // after the save's own calls, in the folder's queue (C-04).
      await compareSavedSpec(doc, client);
    }),
  );

  // C-39: a test file save refreshes the coverage of the folder that owns it.
  ctx.subscriptions.push(vscode.workspace.onDidSaveTextDocument(refreshCoverageOnTestSave));

  // AC-14: Scan for drift when test files are opened or saved.
  // AC-49 (v1.3.0): route failures to the Output channel, not `.catch(() => {})`.
  ctx.subscriptions.push(
    vscode.window.onDidChangeActiveTextEditor(editor => {
      if (editor) scanForDrift(editor.document).catch(logDriftFailure(editor.document.uri.fsPath));
    }),
  );
  // Also trigger drift scan after save (test file may reference a changed spec)
  ctx.subscriptions.push(
    vscode.workspace.onDidSaveTextDocument(doc => {
      if (!doc.uri.fsPath.endsWith('.spec.yaml')) {
        scanForDrift(doc).catch(logDriftFailure(doc.uri.fsPath));
      }
    }),
  );

  // Clean up diagnostics on file rename / delete (AC-04)
  ctx.subscriptions.push(
    vscode.workspace.onDidRenameFiles(e => {
      for (const { oldUri } of e.files) {
        const replacer = replacerForUri(oldUri);
        replacer?.remove(oldUri.fsPath);
      }
    }),
    vscode.workspace.onDidDeleteFiles(e => {
      for (const uri of e.files) {
        const replacer = replacerForUri(uri);
        replacer?.remove(uri.fsPath);
      }
    }),
  );
}

/**
 * C-39: queue a coverage refresh for a saved file that is neither a spec file
 * nor the manifest, in an activated folder, when the save qualifies. It
 * qualifies when the folder's last completed measurement lists the file, when
 * the saved text selects a spec, or while a coverage run for the folder is
 * outstanding. The path is otherwise not part of the rule.
 */
function refreshCoverageOnTestSave(doc: vscode.TextDocument): void {
  const file = doc.uri.fsPath;
  if (isSpecFilePath(file) || path.basename(file) === 'specter.yaml') return;
  const folder = vscode.workspace.getWorkspaceFolder(doc.uri);
  if (!folder) return;
  const key = createClientKey(folder.uri.fsPath);
  const client = clients.get(key);
  if (!client) return;
  const state = testSaveState(client);
  // The association rules of C-38: a recognized `@spec` comment line with a
  // valid ID, outside a multi-line string.
  const qualifies = state.listed.has(file)
    || extractAnnotationEvidence(doc.getText(), file).length > 0
    || state.outstanding.size > 0
    || state.waiting.size > 0;
  if (!qualifies) return;
  state.waiting.add(file);
  if (!state.refreshing) void refreshAfterTestSaves(key, client, state);
}

/**
 * C-39: run coverage for the saved files that wait, until none waits. Each
 * round first lets every outstanding run finish, because such a run may have
 * read a file before its save. One run then answers every save made up to its
 * request. It goes through the folder's queue (C-04) and the intake every
 * coverage run uses (AC-55), and its answer is compared for each of those
 * saves. A failed or canceled run owes the saves nothing more.
 */
async function refreshAfterTestSaves(
  key: string,
  client: SpecterClient,
  state: TestSaveState,
): Promise<void> {
  state.refreshing = true;
  try {
    while (state.waiting.size > 0) {
      while (state.outstanding.size > 0) await Promise.all(state.outstanding);
      const saved = Array.from(state.waiting);
      state.waiting.clear();
      // A removed folder's client is disposed, so its run is canceled and
      // yields no intake. The folder's state goes with it.
      const intake = await runCoverageForFolder(key, client);
      if (!intake || clients.get(key) !== client) continue;
      for (const entry of droppedByTestSaves(intake.replaced, intake.stored, saved)) {
        notifyBelowThreshold(entry);
      }
    }
  } finally {
    state.refreshing = false;
  }
}

// ---------------------------------------------------------------------------
// Command registration
// ---------------------------------------------------------------------------

interface SelectedTarget {
  manual?: boolean;
  folderKey: string;
  client: SpecterClient;
  specID: string;
  file?: string;
  acID?: string;
}

const selectedActions: ReadonlyArray<{ label: string; action: ScopedAction }> = [
  { label: 'Explain', action: 'explain' },
  { label: 'Check', action: 'check' },
  { label: 'Coverage', action: 'coverage' },
  { label: 'Sync', action: 'sync' },
  { label: 'Run Linked Tests', action: 'syncRun' },
];

function selectorFor(target: SelectedTarget): string {
  return target.acID ? `${target.specID}:${target.acID}` : target.specID;
}

// Match by both declaration and folder. The same file can be measured by two
// clients when adjacent workspace folders share a manifest.
function targetsForEntry(folderKey: string, client: SpecterClient, entry: SpecCoverageEntry): SelectedTarget[] {
  const spec = { folderKey, client, specID: entry.specID, file: entry.specFile };
  const declared = specIndexes.get(folderKey).specs[entry.specID];
  const ids = new Set([
    ...(entry.coveredACs ?? []), ...(entry.uncoveredACs ?? []),
    ...(declared?.file === entry.specFile ? (declared?.acs ?? []).map(ac => ac.id) : []),
  ]);
  return [spec, ...Array.from(ids, acID => ({ ...spec, acID }))];
}

function currentTarget(target: SelectedTarget): boolean {
  if (clients.get(target.folderKey) !== target.client) return false;
  if (target.manual) return true;
  const report = coverageReports.get(target.folderKey);
  if (!report || report.stopReason) return false;
  const entry = report.entries.find(e => e.specID === target.specID && e.specFile === target.file);
  return !!entry && targetsForEntry(target.folderKey, target.client, entry).some(t => t.acID === target.acID);
}

type TargetChoice = vscode.QuickPickItem & {
  description: string;
  client: SpecterClient;
  target?: SelectedTarget;
};

async function pickScopedTarget(resource?: vscode.Uri): Promise<SelectedTarget | undefined> {
  const uri = resource ?? vscode.window.activeTextEditor?.document.uri;
  const file = uri && isSpecFilePath(uri.fsPath) ? uri.fsPath : undefined;
  const owner = file && uri ? vscode.workspace.getWorkspaceFolder(uri) : undefined;
  const items: TargetChoice[] = [];
  for (const [key, client] of clients) {
    if (owner && key !== createClientKey(owner.uri.fsPath)) continue;
    const report = coverageReports.get(key);
    for (const entry of report?.stopReason ? [] : report?.entries ?? []) {
      if (file && entry.specFile !== file) continue;
      for (const target of targetsForEntry(key, client, entry)) {
        items.push({ label: selectorFor(target), description: key, detail: entry.specFile, client, target });
      }
    }
    items.push({ label: 'Enter a selector…', description: key, client });
  }
  if (!items.length) {
    vscode.window.showInformationMessage('No Specter workspace is available for this selection.');
    return;
  }
  const choice = items.length === 1 && owner
    ? items[0]
    : await vscode.window.showQuickPick(items, {
      title: 'Select a spec or criterion', matchOnDescription: true, matchOnDetail: true,
    });
  if (!choice || choice.target) return choice?.target;
  const selector = await vscode.window.showInputBox({
    title: `Enter a selector for ${choice.description}`,
    placeHolder: 'spec-id or spec-id:AC-01',
    validateInput: text => text.trim() ? undefined : 'Enter a spec ID or spec:AC selector.',
  });
  if (!selector?.trim()) return;
  return { manual: true, specID: selector, folderKey: choice.description, client: choice.client };
}

function registerSelectedCommands(ctx: vscode.ExtensionContext): void {
  let channel: vscode.OutputChannel | undefined;
  let latest = 0;

  const run = async (action: ScopedAction, target?: SelectedTarget) => {
    if (!channel) {
      channel = vscode.window.createOutputChannel('Specter Scoped Reports');
      ctx.subscriptions.push(channel);
    }
    const out = channel;
    const request = ++latest;
    out.clear();
    out.show(true);
    if (action === 'syncRun' && !vscode.workspace.isTrusted) {
      out.appendLine('Run Linked Tests requires a trusted workspace.');
      return;
    }
    if (!target || !currentTarget(target)) {
      out.appendLine('Selection unavailable. Choose a current spec or criterion.');
      return;
    }
    const selector = selectorFor(target);
    out.appendLine(`Folder ${JSON.stringify(target.folderKey)}`);
    out.appendLine(`specter ${action === 'syncRun' ? 'sync' : action} --json${action === 'syncRun' ? ' --run' : ''} -- ${JSON.stringify(selector)}`);
    try {
      const result = await target.client.scopedReport(action, selector);
      if (request !== latest) return;
      if (!currentTarget(target)) {
        out.appendLine('Selection unavailable. The folder or target changed during the request.');
        return;
      }
      out.appendLine(`${result.exitCode === 0 ? 'Completed' : 'Failed'} (exit code ${result.exitCode})`);
      out.appendLine(JSON.stringify(result.document, null, 2));
    } catch (error) {
      if (request === latest) out.appendLine(`Request failed: ${JSON.stringify(error instanceof Error ? error.message : String(error))}`);
    }
  };
  const selected = (action: ScopedAction, row: TreeElement) => run(action, treeProvider?.targetFor(row));
  ctx.subscriptions.push(
    vscode.commands.registerCommand('specter.explainSelected', row => selected('explain', row)),
    vscode.commands.registerCommand('specter.checkSelected', row => selected('check', row)),
    vscode.commands.registerCommand('specter.coverageSelected', row => selected('coverage', row)),
    vscode.commands.registerCommand('specter.syncSelected', row => selected('sync', row)),
    vscode.commands.registerCommand('specter.runLinkedTests', row => selected('syncRun', row)),
    vscode.commands.registerCommand('specter.inspectTarget', async (resource?: vscode.Uri) => {
      const target = await pickScopedTarget(resource);
      if (!target) return;
      const actions = selectedActions.filter(a => a.action !== 'syncRun' || vscode.workspace.isTrusted);
      const choice = await vscode.window.showQuickPick(actions, { title: `Action for ${selectorFor(target)}` });
      if (choice) await run(choice.action, target);
    }),
  );
}

function registerCommands(ctx: vscode.ExtensionContext): void {
  registerSelectedCommands(ctx);
  // AC-13: Insights panel
  ctx.subscriptions.push(
    vscode.commands.registerCommand('specter.openInsights', () => {
      // AC-54: aggregate view across all folders' reports.
      if (!coverageReports.merged()) {
        vscode.window.showInformationMessage('Specter coverage not yet loaded.');
        return;
      }
      const panel = vscode.window.createWebviewPanel(
        'specterInsights',
        'Specter Insights',
        vscode.ViewColumn.Beside,
        {
          enableScripts: true,
          // Restrict resource loading to nothing — the panel renders only
          // inline content. Without this, an XSS regression could load
          // arbitrary local files via vscode-resource: URIs.
          localResourceRoots: [],
        },
      );
      ctx.subscriptions.push(panel);
      const render = () => {
        const coverageReport = coverageReports.merged();
        const cards = Array.from(clients.keys()).flatMap(key =>
          buildInsightCards(coverageReports.get(key)?.entries ?? [], specIndexes.get(key)),
        );
        const evidence = Array.from(clients.keys()).flatMap(folder =>
          (coverageReports.get(folder)?.entries ?? []).flatMap(entry => entry.tier1Evidence
            ? [{ folder, specID: entry.specID, detail: formatTier1Evidence(entry.tier1Evidence) }]
            : []),
        );
        panel.webview.html = renderInsightsHTML({
          evidence,
          refusedFolders: Object.keys(coverageReport?.folderStopReasons ?? {}),
          cards,
          parseErrors: coverageReport?.parseErrors ?? [],
          specCandidatesCount: coverageReport?.specCandidatesCount ?? 0,
          entryCount: coverageReport?.entries.length ?? 0,
          nonce: crypto.randomBytes(16).toString('hex'),
        });
      };
      render();
      const refresh = treeProvider?.onDidChangeTreeData(render);
      const indexUpdate = treeProvider?.onDidUpdateSpecIndex(render);
      panel.onDidDispose(() => {
        refresh?.dispose();
        indexUpdate?.dispose();
      });
      // AC-39: parse-failure cards emit {openFile: path} messages when the
      // user clicks the header. Route them to vscode.open with the
      // resolved absolute URI so the file opens at the reported line.
      panel.webview.onDidReceiveMessage((msg: { openFile?: string; line?: number }) => {
        if (!msg?.openFile) return;
        const abs = resolveWorkspacePath(msg.openFile);
        const uri = vscode.Uri.file(abs);
        const selection = msg.line && msg.line > 0
          ? new vscode.Range(msg.line - 1, 0, msg.line - 1, 0)
          : undefined;
        void vscode.commands.executeCommand('vscode.open', uri, selection ? { selection } : undefined);
      }, undefined, ctx.subscriptions);
    }),
  );

  // AC-16: Copy spec context for AI
  ctx.subscriptions.push(
    vscode.commands.registerCommand('specter.copySpecContext', async () => {
      const editor = vscode.window.activeTextEditor;
      if (!editor) return;

      const spec = specEntryFor(editor.document.uri);
      if (!spec) {
        vscode.window.showWarningMessage('No spec found for this file.');
        return;
      }

      const text = formatSpecContextForAI(spec);
      await vscode.env.clipboard.writeText(text);
      vscode.window.showInformationMessage('Spec context copied to clipboard.');
    }),
  );

  // specter.runSync
  ctx.subscriptions.push(
    vscode.commands.registerCommand('specter.runSync', async () => {
      // Retry setup if clients are empty (specter.yaml may have been created
      // after activation, e.g. via `specter init` in the terminal).
      if (clients.size === 0 && binaryPath) {
        for (const folder of (vscode.workspace.workspaceFolders ?? [])) {
          await setupFolder(ctx, folder);
        }
      }
      if (clients.size === 0) {
        vscode.window.showWarningMessage(
          'Specter: no specter.yaml found in this workspace. Run `specter init` to get started.',
        );
        return;
      }
      coverageErrorFolders.clear();
      for (const [key, client] of clients) {
        await runCoverageForFolder(key, client);
      }
      // AC-31: completion message reflects reality. A silent success toast
      // after a failed coverage run (the v0.8.x behavior) misled the user
      // into thinking everything was fine — fixed per quality-audit H1.
      const completion = formatSyncCompletion(coverageErrorFolders.size);
      if (completion.kind === 'warning') {
        vscode.window.showWarningMessage(completion.message, 'Show Output').then(pick => {
          if (pick === 'Show Output') {
            void vscode.commands.executeCommand('specter.showOutput');
          }
        });
      } else {
        vscode.window.showInformationMessage(completion.message);
      }
    }),
  );

  // Insert annotation (used by code lens)
  ctx.subscriptions.push(
    vscode.commands.registerCommand(
      'specter._insertAnnotation',
      async (uri: vscode.Uri, line: number, specID: string, acID: string) => {
        const edit = new vscode.WorkspaceEdit();
        const pos = new vscode.Position(line, 0);
        edit.insert(uri, pos, `// @spec ${specID}\n// @ac ${acID}\n`);
        await vscode.workspace.applyEdit(edit);
      },
    ),
  );

  // Show the Specter output channel. Bound to the status bar when coverage
  // fails so a user stuck on "Specter: error" can click through to details.
  ctx.subscriptions.push(
    vscode.commands.registerCommand('specter.showOutput', () => {
      outputChannel?.show(true);
    }),
  );

  // AC-43: Bootstrap specs from source code via `specter reverse`. The
  // command is the first step of the onboarding walkthrough; prior to
  // v0.9.1 it was declared in package.json but unregistered, surfacing
  // as "command not found" when a new user clicked the walkthrough link.
  // Implementation opens the integrated terminal and prefills the
  // command so the user can see what's happening, pick a target
  // directory, and review output. Chosen over silent CLI invocation
  // because `reverse` needs a source path and human review of the
  // generated gaps.
  ctx.subscriptions.push(
    vscode.commands.registerCommand('specter.runReverse', async () => {
      if (!binaryPath) {
        vscode.window.showErrorMessage(
          'Specter CLI is not available. Run `Specter: Re-download CLI` first.',
        );
        return;
      }
      const folders = vscode.workspace.workspaceFolders;
      if (!folders || folders.length === 0) {
        vscode.window.showErrorMessage(
          'Open a folder or workspace first, then run Specter: Run Reverse Compiler.',
        );
        return;
      }
      const folder = folders[0];
      const terminal = vscode.window.createTerminal({
        name: 'Specter Reverse',
        cwd: folder.uri.fsPath,
      });
      terminal.show();
      // Don't execute — let the user pick the source directory.
      terminal.sendText(terminalInvocation(binaryPath, 'reverse '), false);
    }),
  );

  // AC-38: Reveal the active file in the Coverage sidebar. Matches in this
  // priority: (1) a spec entry whose specFile resolves to the active file,
  // (2) a parse-error leaf, (3) the spec whose @spec annotations live in
  // the active test file. Opens the Specter view container if collapsed.
  ctx.subscriptions.push(
    vscode.commands.registerCommand('specter.revealInTree', async () => {
      const editor = vscode.window.activeTextEditor;
      if (!editor) {
        vscode.window.showInformationMessage('Open a spec or test file first, then invoke Specter: Reveal in Tree View.');
        return;
      }
      if (!treeProvider || !specterTreeView) {
        vscode.window.showInformationMessage('Specter sidebar is not available in this workspace.');
        return;
      }
      const activePath = editor.document.uri.fsPath;
      const target = treeProvider.findElementForFile(activePath);
      if (!target) {
        vscode.window.showInformationMessage(
          'This file is not tracked by Specter coverage yet. Save it (for test files with @spec annotations) or re-run Specter: Run Sync.',
        );
        return;
      }
      try {
        await specterTreeView.reveal(target, { select: true, focus: true, expand: true });
      } catch (e) {
        outputChannel?.appendLine(`revealInTree failed: ${e instanceof Error ? e.message : String(e)}`);
      }
    }),
  );

  // Append ~/.specter/bin to the user's shell rc file so `specter` works in
  // external terminals (the integrationVariableCollection path only affects
  // VS Code's integrated terminals). Idempotent — does nothing if the path
  // is already referenced.
  ctx.subscriptions.push(
    vscode.commands.registerCommand('specter.addCliToShellPath', async () => {
      const fs = require('fs');
      const binDir = path.dirname(defaultCachePath());

      // C-34: the one permitted write to the user's copy, and only when the
      // extension is running its own copy. A CLI already on PATH is the
      // user's; putting ~/.specter/bin ahead of it would shadow it.
      const decision = lastPlan ? shellInstallDecision(lastPlan, defaultCachePath()) : null;
      if (!decision || !decision.addPath) {
        vscode.window.showInformationMessage(`Specter: ${decision?.reason ?? 'no CLI is resolved yet. Nothing was installed.'}`);
        return;
      }
      if (decision.install && binaryPath) {
        const install = installUserCopy(binaryPath, defaultCachePath());
        outputChannel?.appendLine(`Specter: ${install.message}`);
      }

      const shell = process.env.SHELL || '';
      const cfg = detectShellConfig({ shell, platform: process.platform, home: os.homedir() }, binDir);

      if (!cfg) {
        const manual = `export PATH="${binDir}:$PATH"`;
        await vscode.env.clipboard.writeText(manual);
        vscode.window.showWarningMessage(
          `Specter: couldn't detect your shell (SHELL=${shell || 'unset'}). The export line has been copied to your clipboard — paste it into your shell's rc file.`,
        );
        return;
      }

      let existing = '';
      try { existing = fs.readFileSync(cfg.rcFile, 'utf8'); } catch { /* file may not exist yet */ }

      if (isPathAlreadyPresent(existing, binDir)) {
        vscode.window.showInformationMessage(
          `Specter: ${binDir} is already referenced in ${cfg.rcFile}. Nothing to do.`,
        );
        return;
      }

      try {
        fs.mkdirSync(path.dirname(cfg.rcFile), { recursive: true });
        fs.appendFileSync(cfg.rcFile, formatAppendBlock(cfg.exportLine), 'utf8');
      } catch (e) {
        vscode.window.showErrorMessage(`Specter: could not write to ${cfg.rcFile}: ${e}`);
        return;
      }

      const sourceCmd = `source "${cfg.rcFile}"`;
      const pick = await vscode.window.showInformationMessage(
        `Specter: added ${binDir} to PATH via ${cfg.rcFile}. Restart your terminal or run "${sourceCmd}" to pick it up.`,
        'Copy source command',
      );
      if (pick === 'Copy source command') {
        await vscode.env.clipboard.writeText(sourceCmd);
      }
    }),
  );

  // Force a fresh download of the Specter CLI — the explicit recovery path
  // when the cached binary is broken. Deletes the cached file first so
  // downloadBinary always writes a new copy, then re-runs activation wiring.
  ctx.subscriptions.push(
    vscode.commands.registerCommand('specter.redownloadCli', async () => {
      // C-34: refreshes the extension's own copy and nothing else. The
      // user's ~/.specter/bin/specter is not touched.
      const version = await resolvePrivateVersion(ctx);
      if (!version) return;
      const plan = planRedownload({ privateDir: privateCliDir(), version, platform: process.platform });
      try { require('fs').unlinkSync(plan.download.target); } catch { /* ignore */ }
      const resolved = await downloadBinary(ctx, plan.download);
      if (!resolved) return;
      binaryPath = resolved;
      for (const folder of (vscode.workspace.workspaceFolders ?? [])) {
        await setupFolder(ctx, folder);
      }
      vscode.window.showInformationMessage('Specter CLI re-downloaded.');
    }),
  );
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

function clientForDocument(doc: vscode.TextDocument): SpecterClient | undefined {
  const folder = vscode.workspace.getWorkspaceFolder(doc.uri);
  if (!folder) return undefined;
  return clients.get(createClientKey(folder.uri.fsPath));
}

/**
 * AC-40: predicate used by the on-change / on-save hooks to gate
 * `specter parse` invocations. The CLI's parse command validates against
 * the spec schema only — running it on a manifest (specter.yaml) surfaces
 * spurious "Missing required field 'spec'" / "Unknown field 'settings'"
 * diagnostics because the manifest uses a different schema.
 *
 * Pure path predicate lives in activation.ts so it's testable without
 * importing vscode.
 */
function isSpecDocument(doc: vscode.TextDocument): boolean {
  return isSpecFilePath(doc.uri.fsPath);
}

function replacerForDocument(doc: vscode.TextDocument): DiagnosticReplacer | undefined {
  const folder = vscode.workspace.getWorkspaceFolder(doc.uri);
  if (!folder) return undefined;
  return diagnosticReplacers.get(createClientKey(folder.uri.fsPath));
}

function replacerForUri(uri: vscode.Uri): DiagnosticReplacer | undefined {
  const folder = vscode.workspace.getWorkspaceFolder(uri);
  if (!folder) return undefined;
  return diagnosticReplacers.get(createClientKey(folder.uri.fsPath));
}

/**
 * C-37: the index of the folder that owns `uri`. A file no activated folder
 * owns gets an empty index.
 */
function specIndexFor(uri: vscode.Uri): SpecIndex {
  const folder = vscode.workspace.getWorkspaceFolder(uri);
  return specIndexes.get(folder ? createClientKey(folder.uri.fsPath) : undefined);
}

/**
 * C-38: the peer evidence last published for the folder that owns `uri`. A
 * file no activated folder owns gets none.
 */
function peerEvidenceFor(uri: vscode.Uri): PeerEvidence {
  const folder = vscode.workspace.getWorkspaceFolder(uri);
  return specIndexes.peers(folder ? createClientKey(folder.uri.fsPath) : undefined);
}

/** C-37: the report of the folder that owns `uri`, never another folder's. */
function coverageReportFor(uri: vscode.Uri): CoverageReport | undefined {
  const folder = vscode.workspace.getWorkspaceFolder(uri);
  return folder ? coverageReports.get(createClientKey(folder.uri.fsPath)) : undefined;
}

/**
 * The coverage entry of the spec file at `uri`: the entry of the owning
 * folder's report that names this file. The report says which spec a file
 * is, so a file named billing.spec.yaml that declares `invoice` resolves to
 * `invoice`, and the answer does not depend on the file having parsed. A file
 * the report does not name has no entry. There is no fallback to another spec.
 */
function coverageEntryFor(uri: vscode.Uri): SpecCoverageEntry | undefined {
  return findEntryBySpecFile(coverageReportFor(uri)?.entries ?? [], uri.fsPath);
}

/**
 * The indexed content of the spec file at `uri`: the entry of the owning
 * folder's published index that was read from this file. Content asked for by
 * file comes from the same index as content asked for by annotation, so it is
 * kept after a refusal and stays whole until the next build is published. The
 * coverage report is not consulted: it decides verdicts, not content.
 */
function specEntryFor(uri: vscode.Uri): SpecEntry | undefined {
  return Object.values(specIndexFor(uri).specs).find(spec => spec.file === uri.fsPath);
}

/**
 * C-40, AC-19: compare a saved spec file with its version at HEAD and act on
 * the verdict. The decision reads `kind` off the typed result. `breaking`
 * shows the warning, `not-breaking` shows and writes nothing, and
 * `no-verdict` writes one Output line and leaves the status bar and the
 * diagnostics as the rest of the save left them. A canceled call, as on
 * folder removal, is quiet.
 */
async function compareSavedSpec(doc: vscode.TextDocument, client: SpecterClient): Promise<void> {
  const file = doc.uri.fsPath;
  let verdict: DiffVerdict;
  try {
    verdict = await client.compareWithHead(file);
  } catch (err) {
    if (isAborted(err)) return;
    // C-26: the client resolves a verdict for every way the process ends, so
    // this is a failure of the extension itself. It is reported, not hidden.
    const msg = err instanceof Error ? err.message : String(err);
    outputChannel?.appendLine(
      `[${new Date().toISOString()}] ${comparisonCommand(file)} failed: ${singleLine(msg)}`,
    );
    return;
  }

  switch (verdict.kind) {
    case 'breaking':
      await offerBreakingChange(file, client);
      return;
    case 'not-breaking':
      return;
    case 'no-verdict': {
      const outcome = verdict.exitCode === null
        ? 'no exit code'
        : `exit code ${verdict.exitCode}`;
      outputChannel?.appendLine(
        `[${new Date().toISOString()}] ${comparisonCommand(file)} gave no verdict (${outcome}): ${singleLine(verdict.reason)}`,
      );
      return;
    }
  }
}

/**
 * The comparison as the Output channel names it: command, file and ref. The
 * file is shown through visibleOperand, so a path that holds a line break
 * cannot split the event across lines (AC-113). The CLI got the real path.
 */
function comparisonCommand(file: string): string {
  const shown = visibleOperand(file);
  return `specter diff --exit-code ${shown}@HEAD ${shown}`;
}

/**
 * A path as one line of text: each control character, and each Unicode line
 * or paragraph separator, is written as an escape such as `\n` or `\u0085`.
 * A path with none of them is shown unchanged. The escape is for reading
 * only, so a path that holds a literal backslash and `n` looks the same.
 */
function visibleOperand(text: string): string {
  return text.replace(/[\u0000-\u001f\u007f-\u009f\u2028\u2029]/g, ch => {
    switch (ch) {
      case '\n': return '\\n';
      case '\r': return '\\r';
      case '\t': return '\\t';
      default: return `\\u${ch.charCodeAt(0).toString(16).padStart(4, '0')}`;
    }
  });
}

/**
 * Text folded onto one line, so one event is one Output line. Line breaks
 * become spaces, and any other character that could break or hide part of a
 * line is escaped as in visibleOperand.
 */
function singleLine(text: string): string {
  const folded = text.split(/\r\n|\r|\n|\u2028|\u2029/).map(part => part.trim()).filter(Boolean).join(' ');
  return visibleOperand(folded);
}

/**
 * AC-19: the non-modal breaking-change warning. View Diff opens a terminal
 * that runs the readable comparison, with no `--exit-code`, in the directory
 * the folder's CLI runs in, so Git resolves the file in the repository that
 * holds it. The terminal stays open after the CLI exits, so the output can
 * be read until the user closes it. The two file arguments reach the CLI
 * unchanged: on POSIX they are positional parameters that no shell parses,
 * and on Windows they are single-quoted for PowerShell. See
 * keepOpenTerminalCommand; only the POSIX form has been run on a host.
 * Dismiss starts nothing.
 */
async function offerBreakingChange(file: string, client: SpecterClient): Promise<void> {
  const choice = await vscode.window.showWarningMessage(
    `Breaking change detected in ${path.basename(file)}`,
    'View Diff',
    'Dismiss',
  );
  if (choice !== 'View Diff') return;
  const terminal = vscode.window.createTerminal({
    name: 'Specter Diff',
    cwd: client.cliCwd,
    ...keepOpenTerminalCommand(client.cliPath, ['diff', `${file}@HEAD`, file]),
  });
  terminal.show();
}

/**
 * AC-18: the threshold message for a spec below its threshold, under the tier
 * and rate rules. A spec save calls it for the saved spec (AC-55), a test save
 * for each spec the save dropped (C-39).
 */
function notifyBelowThreshold(entry: SpecCoverageEntry): void {
  const kind = classifyNotification({ tier: entry.tier, droppedBelowThreshold: true });
  maybeNotify(entry.specID, kind.kind, entry.tier);
}

function maybeNotify(specID: string, kind: string, tier: number): void {
  if (kind === 'none' || kind === 'status-bar-only') return;
  if (!rateLimiter.shouldNotify(specID)) return;

  const msg = `Specter: ${specID} dropped below threshold (T${tier}).`;
  if (kind === 'warning-toast') {
    vscode.window.showWarningMessage(msg, 'View Diff', 'Dismiss');
  } else {
    vscode.window.showInformationMessage(msg);
  }
}

function toVscodeCompletion(item: ReturnType<typeof buildSpecCompletions>[0]): vscode.CompletionItem {
  const ci = new vscode.CompletionItem(item.label, vscode.CompletionItemKind.Reference);
  ci.insertText = item.insertText;
  ci.detail = item.detail;
  ci.documentation = item.documentation ? new vscode.MarkdownString(item.documentation) : undefined;
  ci.sortText = item.sortText;
  return ci;
}

function toVscodeDiagnostic(d: ReturnType<typeof buildDiagnostics>[0]): vscode.Diagnostic {
  const range = new vscode.Range(
    d.range.start.line, d.range.start.character,
    d.range.end.line, d.range.end.character,
  );
  const severity = d.severity === 'error'
    ? vscode.DiagnosticSeverity.Error
    : d.severity === 'warning'
    ? vscode.DiagnosticSeverity.Warning
    : vscode.DiagnosticSeverity.Information;
  const diag = new vscode.Diagnostic(range, d.message, severity);
  diag.source = d.source;
  return diag;
}

interface RenderInsightsInput {
  evidence: Array<{ folder: string; specID: string; detail: string }>;
  refusedFolders: string[];
  cards: ReturnType<typeof buildInsightCards>;
  parseErrors: Array<{ file: string; line?: number; message: string; type?: string; path?: string }>;
  specCandidatesCount: number;
  entryCount: number;
  nonce: string;
}

function renderInsightsHTML(input: RenderInsightsInput): string {
  const { cards, parseErrors, specCandidatesCount, entryCount, nonce } = input;

  // AC-37: single source of truth for "what does the panel claim?".
  // See insights.ts computeInsightsStatus — the webview is a dumb
  // renderer around that decision.
  const status = computeInsightsStatus({
    parseErrorCount: parseErrors.length,
    uncoveredCardCount: cards.length,
    refusalCount: input.refusedFolders.length,
    entryCount,
    specCandidatesCount,
  });
  const header = `<h1>${escapeHtml(status.header)}</h1>`;

  // Parse-failures section (when applicable).
  let parseErrorHTML = '';
  if (status.showParseErrorsSection) {
    // Group by file so multiple errors on one file fold into one card.
    const byFile = new Map<string, Array<{ message: string; type?: string; path?: string; line?: number }>>();
    for (const e of parseErrors) {
      const arr = byFile.get(e.file) ?? [];
      arr.push({ message: e.message, type: e.type, path: e.path, line: e.line });
      byFile.set(e.file, arr);
    }
    const fileCards = Array.from(byFile, ([file, errs]) => {
      const items = errs.map(e => {
        const prefix = e.type ? `[${escapeHtml(e.type)}] ` : '';
        const pathSuffix = e.path ? ` <em>(at ${escapeHtml(e.path)})</em>` : '';
        const lineSuffix = e.line ? ` <span class="dim">(line ${e.line})</span>` : '';
        return `<li>${prefix}${escapeHtml(e.message)}${pathSuffix}${lineSuffix}</li>`;
      }).join('');
      // AC-39: header is a clickable link that posts {openFile} to the
      // extension host, which opens the file at the reported line.
      const firstLine = errs.find(e => e.line)?.line ?? 0;
      const payload = JSON.stringify({ openFile: file, line: firstLine });
      return `
        <div class="card parse-error-card">
          <h2><a class="open-file" href="#" data-payload='${escapeAttr(payload)}'>${escapeHtml(file)}</a></h2>
          <ul>${items}</ul>
        </div>
      `;
    }).join('');
    parseErrorHTML = `
      <section>
        <h2 class="section-heading">Parse failures</h2>
        <p class="muted">These spec files could not be parsed and are excluded from coverage analysis. Fix each one and re-run sync.</p>
        ${fileCards}
      </section>
    `;
  }

  const evidenceSection = input.evidence.length
    ? `<section><h2>Tier 1 critical evidence</h2><ul>${input.evidence.map(row =>
      `<li><strong>${escapeHtml(row.specID)}</strong> (${escapeHtml(row.folder)}) · ${escapeHtml(row.detail)}</li>`,
    ).join('')}</ul></section>`
    : '';
  const refusedSection = input.refusedFolders.length
    ? `<section><h2>Coverage did not run</h2><ul>${input.refusedFolders.map(folder =>
      `<li>${escapeHtml(folder)}</li>`,
    ).join('')}</ul></section>`
    : '';

  // Normal uncovered-AC cards (may be empty).
  const cardHTML = cards.map(card => {
    const acList = card.uncoveredACDetails
      .map(ac => `<li><strong>${ac.id}</strong> — ${escapeHtml(ac.description)}</li>`)
      .join('');
    const callouts = card.constraintCallouts
      .map(c => `<li><strong>${c.constraintID}</strong>: ${escapeHtml(c.description)}</li>`)
      .join('');

    return `
      <div class="card">
        <h2>${escapeHtml(card.specID)}</h2>
        <p>${escapeHtml(card.summary)}</p>
        <h3>Uncovered ACs</h3>
        <ul>${acList}</ul>
        ${callouts ? `<h3>Relevant Constraints</h3><ul>${callouts}</ul>` : ''}
      </div>
    `;
  }).join('');

  const coverageSection = status.showCoverageSection
    ? `<section><h2 class="section-heading">Coverage gaps</h2>${cardHTML}</section>`
    : '';

  return `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; script-src 'nonce-${nonce}';">
<style>
  body { font-family: var(--vscode-font-family); padding: 1rem; }
  h1 { color: var(--vscode-foreground); }
  .section-heading { color: var(--vscode-descriptionForeground); margin-top: 1.5rem; }
  .muted { color: var(--vscode-descriptionForeground); font-size: 0.9em; }
  .dim { color: var(--vscode-descriptionForeground); }
  .card { border: 1px solid var(--vscode-panel-border); border-radius: 4px; padding: 1rem; margin-bottom: 1rem; }
  .card h2 { margin-top: 0; color: var(--vscode-errorForeground); }
  .card h3 { color: var(--vscode-descriptionForeground); }
  .parse-error-card { border-left: 3px solid var(--vscode-errorForeground); }
  .parse-error-card h2 { font-family: var(--vscode-editor-font-family); font-size: 1em; word-break: break-all; }
  .parse-error-card h2 a.open-file { color: var(--vscode-textLink-foreground); text-decoration: none; cursor: pointer; }
  .parse-error-card h2 a.open-file:hover { text-decoration: underline; }
</style>
</head>
<body>
${header}
${refusedSection}
${evidenceSection}
${parseErrorHTML}
${coverageSection}
<script nonce="${nonce}">
  (function() {
    const vscode = acquireVsCodeApi();
    document.querySelectorAll('a.open-file').forEach(a => {
      a.addEventListener('click', (e) => {
        e.preventDefault();
        try {
          const payload = JSON.parse(a.getAttribute('data-payload') || '{}');
          vscode.postMessage(payload);
        } catch (_) { /* ignore malformed payloads */ }
      });
    });
  })();
</script>
</body>
</html>`;
}

function escapeAttr(s: string): string {
  return s
    .replace(/&/g, '&amp;')
    .replace(/'/g, '&#39;')
    .replace(/"/g, '&quot;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;');
}

// ---------------------------------------------------------------------------
// AC-11: Tree view provider
// ---------------------------------------------------------------------------

type TreeElement = { kind: 'spec'; specID: string; file: string; evidenceDetail?: string; children: TreeElement[] }
  | { kind: 'ac'; id: string; icon: 'covered' | 'uncovered'; children: TreeElement[] }
  | { kind: 'testFile'; path: string }
  | { kind: 'message'; label: string; detail?: string; iconId?: string }
  | { kind: 'parseErrorGroup'; label: string; detail?: string; children: TreeElement[] }
  | { kind: 'parseErrorFile'; file: string; message: string; line?: number };

/**
 * AC-33 (v1.7.0): report paths are normalized to absolute against the
 * OWNING folder's CLI cwd at ingestion time (see CoverageReportStore), so
 * this is a no-op for everything read from the store. It remains as a
 * safety net for a relative path that somehow skipped ingestion: passing
 * a relative path directly to `Uri.file` treats it as absolute from '/'
 * and silently yields a non-existent URI — the "file not found" path
 * users hit when clicking a leaf in the Coverage sidebar (v0.9.0). The
 * first-folder fallback here is only correct for single-root workspaces,
 * which is exactly the case ingestion-time normalization can't get wrong.
 */
function resolveWorkspacePath(p: string): string {
  const root = vscode.workspace.workspaceFolders?.[0]?.uri.fsPath;
  return resolveWorkspacePathPure(p, root, (a, b) => path.resolve(a, b), path.isAbsolute);
}

class SpecterTreeProvider implements vscode.TreeDataProvider<TreeElement> {
  private _onDidChange = new vscode.EventEmitter<undefined>();
  readonly onDidChangeTreeData = this._onDidChange.event;
  private readonly indexUpdates = new vscode.EventEmitter<void>();
  readonly onDidUpdateSpecIndex = this.indexUpdates.event;
  refreshSpecIndex(): void { this.indexUpdates.fire(); }

  dispose(): void {
    this._onDidChange.dispose();
    this.indexUpdates.dispose();
  }

  // Caches rebuilt each time getChildren(undefined) runs. Needed so
  // TreeView.reveal() can walk from a leaf back up to its parent and so
  // findElementForFile() can answer O(1) lookups by absolute path.
  private rootCache: TreeElement[] = [];
  private parentMap = new WeakMap<object, TreeElement>();
  private readonly targets = new WeakMap<TreeElement, SelectedTarget>();

  targetFor(row: TreeElement): SelectedTarget | undefined { return this.targets.get(row); }
  private fileIndex = new Map<string, TreeElement>();

  refresh(): void { this._onDidChange.fire(undefined); }

  getTreeItem(el: TreeElement): vscode.TreeItem {
    switch (el.kind) {
      case 'spec': {
        const item = new vscode.TreeItem(el.specID, vscode.TreeItemCollapsibleState.Collapsed);
        item.contextValue = 'spec';
        item.iconPath = new vscode.ThemeIcon('file-code');
        // AC-33: clicking a spec node opens the .spec.yaml. Only wired when
        // the CLI supplied a file path (spec_file field, v1.5.0+).
        if (el.file) {
          const uri = vscode.Uri.file(resolveWorkspacePath(el.file));
          item.resourceUri = uri;
          item.command = { command: 'vscode.open', title: 'Open Spec', arguments: [uri] };
          item.tooltip = el.file;
        }
        if (el.evidenceDetail) {
          item.description = el.evidenceDetail;
          item.tooltip = [el.file, el.evidenceDetail].filter(Boolean).join('\n');
        }
        return item;
      }
      case 'ac': {
        const icon = el.icon === 'covered' ? 'pass' : el.icon === 'uncovered' ? 'error' : 'warning';
        const item = new vscode.TreeItem(el.id, vscode.TreeItemCollapsibleState.Collapsed);
        item.iconPath = new vscode.ThemeIcon(icon);
        item.description = el.icon;
        item.contextValue = 'specterCriterion';
        return item;
      }
      case 'testFile': {
        // AC-33: the CLI emits workspace-relative paths; resolve before use.
        const abs = resolveWorkspacePath(el.path);
        const uri = vscode.Uri.file(abs);
        const item = new vscode.TreeItem(path.basename(el.path), vscode.TreeItemCollapsibleState.None);
        item.resourceUri = uri;
        item.command = { command: 'vscode.open', title: 'Open', arguments: [uri] };
        item.tooltip = el.path;
        item.iconPath = new vscode.ThemeIcon('file');
        return item;
      }
      case 'message': {
        // v0.8.0: synthetic empty-state node shown when there is no coverage data.
        const item = new vscode.TreeItem(el.label, vscode.TreeItemCollapsibleState.None);
        item.description = el.detail;
        item.tooltip = el.detail ?? el.label;
        item.iconPath = new vscode.ThemeIcon(el.iconId ?? 'info');
        item.contextValue = 'specterMessage';
        return item;
      }
      case 'parseErrorGroup': {
        // AC-36: the "Failed to parse" collapsible group. Rendered alongside
        // passing spec nodes so the user can see both and act on either.
        const item = new vscode.TreeItem(el.label, vscode.TreeItemCollapsibleState.Expanded);
        item.iconPath = new vscode.ThemeIcon('error');
        item.contextValue = 'specterParseErrorGroup';
        item.tooltip = el.detail ?? 'Spec files the CLI could not parse. Each child opens the failing file.';
        return item;
      }
      case 'parseErrorFile': {
        // AC-36: each failing file is a clickable leaf. Click opens the
        // file; the error message is surfaced as both description (inline)
        // and tooltip (for the full detail) so the user doesn't have to
        // visit the Problems panel to know what broke.
        const abs = resolveWorkspacePath(el.file);
        const uri = vscode.Uri.file(abs);
        const item = new vscode.TreeItem(path.basename(el.file), vscode.TreeItemCollapsibleState.None);
        item.resourceUri = uri;
        // Jump to the reported line when the CLI provided one.
        const selection = el.line && el.line > 0
          ? new vscode.Range(el.line - 1, 0, el.line - 1, 0)
          : undefined;
        item.command = {
          command: 'vscode.open',
          title: 'Open failing spec',
          arguments: selection ? [uri, { selection }] : [uri],
        };
        item.description = el.message;
        item.tooltip = `${el.file}${el.line ? `:${el.line}` : ''} — ${el.message}`;
        item.iconPath = new vscode.ThemeIcon('error');
        return item;
      }
    }
  }

  getChildren(el?: TreeElement): TreeElement[] {
    if (!el) {
      // v0.9.0: buildCoverageTreeRoot may now return a mix of spec nodes,
      // a parse-error group, and/or a message node. Map each root shape to
      // the corresponding TreeElement so the provider renders all three.
      //
      // Also rebuild parentMap + fileIndex on every root refresh so
      // TreeView.reveal() can walk leaves back to their parents and
      // findElementForFile() can answer in O(1).
      this.parentMap = new WeakMap<object, TreeElement>();
      this.fileIndex = new Map<string, TreeElement>();

      const roots = buildCoverageTreeRoot(coverageReports.merged());
      const legacyFileOwners = new Map<string, TreeElement | null>();
      const built: TreeElement[] = roots.map(n => {
        if (n.kind === 'message') {
          return { kind: 'message' as const, label: n.label, detail: n.detail, iconId: n.iconId };
        }
        if (n.kind === 'parseErrorGroup') {
          const group: TreeElement = { kind: 'parseErrorGroup', label: n.label, detail: n.detail, children: [] };
          group.children = n.children.map(c => {
            const leaf: TreeElement = { kind: 'parseErrorFile', file: c.file, message: c.message, line: c.line };
            this.parentMap.set(leaf as object, group);
            this.indexFile(c.file, leaf);
            return leaf;
          });
          return group;
        }
        const specEl: TreeElement = { kind: 'spec', specID: n.specID, file: n.file, evidenceDetail: n.evidenceDetail, children: [] };
        const client = n.folderKey && clients.get(n.folderKey);
        const target = client && n.folderKey
          ? { folderKey: n.folderKey, client, specID: n.specID, file: n.file || undefined }
          : undefined;
        if (target) this.targets.set(specEl, target);
        specEl.children = n.children.map(ac => {
          const acEl: TreeElement = {
            kind: 'ac', id: ac.id, icon: ac.icon,
            children: ac.children.map(tf => {
              const tfEl: TreeElement = { kind: 'testFile', path: tf.path };
              this.indexFile(tf.path, tfEl);
              return tfEl;
            }),
          };
          for (const child of acEl.children) this.parentMap.set(child as object, acEl);
          this.parentMap.set(acEl as object, specEl);
          if (target) this.targets.set(acEl, { ...target, acID: ac.id });
          return acEl;
        });
        if (n.file) this.indexFile(n.file, specEl);
        for (const file of new Set(n.legacyTestFiles)) {
          legacyFileOwners.set(file, legacyFileOwners.has(file) ? null : specEl);
        }
        return specEl;
      });
      // Older reports name files at spec level. Reveal a unique owner when
      // there is no attributed leaf or spec/diagnostic for the file itself.
      for (const [file, owner] of legacyFileOwners) {
        if (owner && !this.fileIndex.has(file)) this.indexFile(file, owner);
      }
      this.rootCache = built;
      return built;
    }
    if (el.kind === 'testFile' || el.kind === 'message' || el.kind === 'parseErrorFile') return [];
    return el.children;
  }

  getParent(el: TreeElement): TreeElement | null {
    return this.parentMap.get(el as object) ?? null;
  }

  /**
   * AC-38: resolve the active file (absolute path) to the best-matching
   * tree element. Tries absolute-path match first; falls back to suffix
   * match so a CLI-emitted relative path ("specs/foo.spec.yaml") still
   * finds its element when the query is the absolute form.
   */
  findElementForFile(absPath: string): TreeElement | undefined {
    return matchFileInIndex(this.fileIndex, absPath);
  }

  private indexFile(file: string, el: TreeElement): void {
    if (!file) return;
    this.fileIndex.set(file, el);
    // Also index the workspace-absolute form so activeTextEditor's
    // absolute URI can match the CLI-relative path we stored.
    const abs = resolveWorkspacePath(file);
    if (abs !== file) this.fileIndex.set(abs, el);
  }
}

// ---------------------------------------------------------------------------
// AC-14: Drift detection helpers
// ---------------------------------------------------------------------------

function hashContent(content: string): string {
  return crypto.createHash('sha256').update(content).digest('hex');
}

async function scanForDrift(doc: vscode.TextDocument): Promise<void> {
  if (!driftDecorationType) return;
  const editor = vscode.window.visibleTextEditors.find(e => e.document === doc);
  if (!editor) return;

  const text = doc.getText();
  const specRefMatch = text.match(/\/\/\s*@spec\s+([\w-]+)|#\s*@spec\s+([\w-]+)/);
  if (!specRefMatch) {
    editor.setDecorations(driftDecorationType, []);
    return;
  }
  const specID = specRefMatch[1] || specRefMatch[2];

  // Find the spec file
  const specFiles = await vscode.workspace.findFiles(`**/${specID}.spec.yaml`, undefined, 1);
  if (specFiles.length === 0) {
    editor.setDecorations(driftDecorationType, []);
    return;
  }
  const specFile = specFiles[0].fsPath;

  // Current spec hash
  const currentContent = (await vscode.workspace.fs.readFile(specFiles[0])).toString();
  const currentHash = hashContent(currentContent);

  // Baseline: spec at HEAD (committed version)
  let baselineHash: string;
  try {
    const { execFile }: typeof import('child_process') = require('child_process');
    const baseContent: string = await new Promise((resolve, reject) => {
      execFile('git', ['show', `HEAD:${path.relative(
        vscode.workspace.workspaceFolders?.[0]?.uri.fsPath ?? '.', specFile,
      )}`], { cwd: vscode.workspace.workspaceFolders?.[0]?.uri.fsPath },
      (err, stdout) => err ? reject(err) : resolve(stdout));
    });
    baselineHash = hashContent(baseContent);
  } catch {
    // Not a git repo or file not tracked — no drift possible
    editor.setDecorations(driftDecorationType, []);
    return;
  }

  // Find @ac lines and check for drift
  const decorations: vscode.DecorationOptions[] = [];
  const acPattern = /\/\/\s*@ac\s+(AC-\d+)|#\s*@ac\s+(AC-\d+)/g;
  let match: RegExpExecArray | null;
  while ((match = acPattern.exec(text)) !== null) {
    const acID = match[1] || match[2];
    const result = detectDrift(
      { specID, acID, specFileHashAtAnnotation: baselineHash },
      {
        currentSpecFileHash: currentHash,
        getDiff: () => null, // simplified: just detect hash change
      },
    );
    if (result.hasDrift) {
      const pos = doc.positionAt(match.index);
      const line = doc.lineAt(pos.line);
      const hover = buildDriftHover({
        specID,
        acID,
        changeClass: result.changeClass,
        baselineDescription: null,
        headDescription: null,
      });
      decorations.push({
        range: line.range,
        hoverMessage: new vscode.MarkdownString(hover.contents ?? `Spec \`${specID}\` has changed since this annotation was committed.`),
      });
    }
  }
  editor.setDecorations(driftDecorationType, decorations);
}

// ---------------------------------------------------------------------------
// Binary version check
// ---------------------------------------------------------------------------

/** Runs `specter --version` and returns the semver string, or null on failure. */
function getCachedBinaryVersion(binaryPath: string): string | null {
  try {
    const { execFileSync } = require('child_process');
    const out: string = execFileSync(binaryPath, ['--version'], {
      encoding: 'utf8',
      timeout: 5000,
    });
    // Output format: "specter version 0.6.0"
    const m = out.match(/(\d+\.\d+\.\d+)/);
    return m ? m[1] : null;
  } catch {
    return null;
  }
}

// ---------------------------------------------------------------------------
// Utility
// ---------------------------------------------------------------------------

function escapeHtml(s: string): string {
  return s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
}
