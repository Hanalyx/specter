# Specter SDD for VS Code

**Bring the spec, test, implement loop into your editor.**

In Spec-Driven Development, the specification is the source of truth, not the code. Tests trace to acceptance criteria through `@spec` and `@ac` annotations, and each spec has to meet its tier threshold before the pipeline passes. This extension makes that discipline visible and low-friction: you see what's covered, what drifted, and what your AI assistant needs, without switching windows.

---

## Get Started

New to Specter? Open the built-in walkthrough directly in VS Code:

> Press `Ctrl+Shift+P`, run **Welcome: Open Walkthrough**, and choose **Get Started with Specter**.

It covers install, generating specs from your code, closing gaps with AI, annotating tests, and locking coverage into CI, all without leaving the editor.

Prefer a written guide?
- **[QuickStart](https://github.com/Hanalyx/specter/blob/main/specter/docs/QUICKSTART.md).** 5-minute path: install, specs, tests, CI
- **[Getting Started](https://github.com/Hanalyx/specter/blob/main/specter/docs/GETTING_STARTED.md).** Full walkthrough with AI prompts at every step

---

## Human Intent, AI Execution

Specter's schema is deliberately detailed, constraints, acceptance criteria, tiers, provenance, coverage thresholds. Writing all of that by hand for every module would be impractical, and that was never the intention.

The intended workflow is a collaboration between you and your AI coding assistant:

1. **You provide intent**, a brief description of what a module should do, its key constraints, and any non-obvious judgment calls or trade-offs
2. **The AI writes the spec**, translating your intent into a fully structured `.spec.yaml` file with constraints, ACs, and tier assignments
3. **The AI writes the tests**, derived directly from the ACs in the spec
4. **You review**, the spec and tests are the approval gate; you validate that the AI correctly captured your intent before any implementation begins
5. **The AI implements**, with the spec as the contract and the tests as the verification

Specter validates the artifacts in front of it, not the order you wrote them in. It checks that every spec parses and resolves. It measures coverage from the `@spec` and `@ac` annotations in your tests. By default it counts an annotated criterion only when its test passed, in the results you load with `specter ingest`. It fails `specter sync` when a spec sits below its tier threshold. That makes the rules infrastructure rather than a suggestion.

**The core mission: guide your AI coding assistant through spec, test, implement and eval in the right order, every time, with your intent preserved throughout.**

---

## The Problem This Solves

When you work with AI coding tools, two things go wrong silently:

**Coverage gaps you can't see.** You write a spec with eight requirements. The AI implements six. Tests pass for those six. The other two are simply absent, no error, no warning, no indicator anywhere. You find out in production.

**Specs that change after tests are written.** A requirement gets clarified, tightened, or removed. The test that covered it still says `@ac AC-03`. That annotation is now a lie, it references a requirement that no longer means the same thing. Nobody notices.

Specter SDD surfaces both problems in the editor, continuously, as you work.

---

## Features

### Know what's covered without running a report

A CodeLens above each measured requirement shows its coverage state. When the CLI supplies Tier 1 evidence, the lens also shows the result recorded for that criterion. In annotation mode you can see a covered check mark beside `no recorded result`.

The Coverage sidebar and Insights show how many critical Tier 1 criteria have linked tests and how many have a recorded pass. For example, a spec can meet its 100% threshold with two linked critical criteria and zero recorded passes. If the effective threshold is below 100%, the warning names the setting that supplied it. Hover over the spec in Explorer for the same evidence. These views read the CLI report. Older CLI reports omit this evidence.

### Catch spec errors as you save

Schema mistakes in `.spec.yaml` files, such as missing required fields, appear in the Problems panel when you save the file. With auto-save on, that is shortly after you stop typing. Broken cross-spec references and orphaned constraints also appear when you save.

### Write `@spec` and `@ac` annotations in seconds

Type `// @spec` in a test file and Specter suggests spec names ranked by how close the spec file is to your test file. Type `// @ac` on the next line and completions are scoped to only the requirements from the spec you just referenced. No memorizing IDs, no switching to another file.

### See the full requirement on hover

Hover over `// @ac AC-03` in a test to see the requirement's full description, its current coverage status, and which other test files also cover it. Hover over a constraint ID in a spec to see which requirements depend on it and whether those requirements are covered.

### Get warned when a spec changes under your tests

While a saved spec file differs from its last committed version, a **drift warning** can appear inline after `@ac` annotations in a test file. It reads `spec changed`, with a marker in the overview ruler at the right edge of the editor.

The warning has two limits in this release:

- **It misses committed changes.** The editor compares the saved spec file with its last committed version. Once the saved spec matches that version, the next scan of a test clears the marker. A spec change that is already committed, including one you pulled from a teammate, shows no warning.
- **It can misdescribe uncommitted changes.** When the editor next scans a test, it can mark a criterion whose wording did not change. The hover supplies neither the requirement's wording nor a change class.

To see what changed in a spec, run `specter diff` with an explicit Git ref:

```bash
specter diff specs/user-create.spec.yaml@HEAD~1 specs/user-create.spec.yaml
```

The first argument is the spec at a commit, tag or branch. The second is the file on disk. The output lists the changes Specter detects, with a class of breaking, additive or patch.

### Navigate specs like code

Go-to-definition works on spec cross-references: jump from a `depends_on` reference to the target spec file, or from a constraint reference to the exact line where that constraint is declared.

### Inspect or test one requirement

Right-click a spec or acceptance criterion in the Coverage sidebar. From a spec editor, open **Specter: Inspect Spec or Criterion** in the Command Palette and choose the spec or AC. In a workspace with several folders, the picker identifies which folder owns each target.

If a new spec has no sidebar row yet, or coverage stopped before measuring it, enter its exact spec ID or `spec-id:AC-id` for the owning folder.

| Action | What you get |
|---|---|
| Explain | The definition, cited constraints, and any evidence that links the selected AC to an implementation location. |
| Check | The structural verdict and diagnostics for the selection. |
| Coverage | The linked tests, recorded outcomes, tested revisions when known, and gaps under the selected workspace's policy. |
| Sync | Validation phases for the selection using available evidence. |
| Run Linked Tests | A fresh scoped Sync in a trusted workspace. For supported Go tests, the report identifies the tests that ran and their outcomes. |

The **Specter Scoped Reports** output channel shows the selector, folder, CLI exit code and full JSON report for a completed invocation. A nonzero exit can carry a diagnostic or a failed test. The four inspection actions execute zero tests. **Run Linked Tests** requests a fresh run.

Expand a criterion in the sidebar to see its own linked test files, including a linked file whose test failed. An older CLI that supplies only a spec-wide file list cannot identify which criterion a file belongs to.

### See the full picture when something fails

Open the Specter sidebar to browse specs, their requirements, and the test files that cover them in a tree. When something is below threshold, an Insights panel shows a plain-English explanation: what's uncovered, what the requirements actually say, and which constraints are affected.

### Hand your AI the full contract

**Specter: Copy Spec Context for AI** formats the current spec, tier, constraints, and all requirements with their full descriptions, as a structured markdown block and copies it to your clipboard. Paste into Claude, Cursor, or Copilot so your AI starts from the contract, not a guess.

### Get annotation suggestions automatically

A hint appears above any test function not yet linked to a spec, suggesting the most relevant requirements based on the test's name and body. Everything runs locally, no API call, no network access. Click to insert the annotation.

---

## How the SDD Workflow Looks in VS Code

**1. Write the spec.** Create a `.spec.yaml` file. Specter validates it when you save, and schema errors appear in the Problems panel.

**2. Annotate the test.** Use `// @spec` and `// @ac` completions to link your test function to a requirement. The CodeLens above that requirement turns into a check mark.

**3. Implement with the contract.** Run **Copy Spec Context for AI** before prompting your AI assistant. It receives the exact requirements and constraints, not a paraphrase.

**4. See gaps instantly.** Any requirement still showing a slashed circle after implementation is a coverage gap. The status bar shows the count. The Insights panel explains what's missing.

**5. Stay aligned as specs evolve.** While a saved spec differs from its last committed version, drift warnings can appear on tests annotated for it. The editor does not report a change that is already committed. For those, run `specter diff <spec>@<ref> <spec>`. See [the limits of the drift warning](#get-warned-when-a-spec-changes-under-your-tests).

---

## Requirements

- VS Code 1.85 or later
- A workspace containing `specter.yaml` or at least one `*.spec.yaml` file
- The `specter` binary. The extension downloads it on first use when no supported version is on PATH or at `~/.specter/bin/specter`. It does not when `specter.binaryPath` names an existing file or `specter.autoDownload` is false.

---

## Annotation Format

```typescript
// @spec payment-create-intent
// @ac AC-01
function testValidCurrencyCreatesIntent() {
  const result = createIntent({ currency: 'USD', amount: 1000 });
  expect(result.status).toBe('pending');
}
```

The annotations are plain comments, no build step, no framework, works in any language.

---

## Settings

| Setting | Default | Description |
|---|---|---|
| `specter.binaryPath` | `""` | Path to the specter binary. Leave empty to auto-resolve: a CLI on PATH or at `~/.specter/bin/specter` is used when its version is one the extension supports, and otherwise the extension uses its own copy under `~/.specter/cli`. A path set here must be a working binary that answers `--version`, but it is not checked against the supported range, because it is your explicit choice. A path that does not exist is ignored and resolution continues. Machine-scoped; workspace settings are ignored. |
| `specter.autoDownload` | `true` | Download the extension's own CLI copy when no supported CLI is found. |
| `specter.version` | `""` | Version of the extension's own CLI copy. Empty means the CLI version this extension build declares, which can differ from the extension's own version; `latest` tracks the newest GitHub release. A supported CLI on PATH is used regardless. Machine-scoped; workspace settings are ignored. |
| `specter.showInsightsOnFailure` | `true` | Open Insights panel automatically when a spec fails threshold. |

---

## Commands

| Command | What it does |
|---|---|
| `Specter: Open Insights Panel` | Coverage findings and reported Tier 1 evidence |
| `Specter: Copy Spec Context for AI` | Copy current spec as a structured AI prompt preamble |
| `Specter: Inspect Spec or Criterion` | Choose one spec or AC and an action for that selection. Requires a CLI with scoped report support. |
| `Specter: Run Sync` | Refresh workspace coverage and the editor index across folders. |
| `Specter: Run Reverse Compiler` | Generate draft specs from your source code |
| `Specter: Add CLI to Shell PATH` | Install a copy of the CLI at `~/.specter/bin/specter` if none is there, and append `~/.specter/bin` to your shell rc file so `specter` works in external terminals. An existing file there is left alone. When you already have a working CLI on PATH, in the supported range or not, the command does nothing, so it never puts a copy ahead of yours. |
| `Specter: Re-download CLI` | Force a fresh download of the extension's own CLI copy (recovery if it is broken). Your `~/.specter/bin/specter` is not touched. |
| `Specter: Show Output Log` | Open the Specter output channel with download/coverage error details |
| `Specter: Reveal in Tree View` | Jump to the current spec in the Coverage sidebar |

---

## Using `specter` from external terminals

The extension keeps its own CLI copy under `~/.specter/cli`, one file per version, and never changes a CLI you installed yourself. `~/.specter/bin/specter` is yours: the extension creates it only when you run the shell PATH command and nothing is there, and it never replaces it afterward. VS Code's integrated terminal gets `~/.specter/bin` prepended automatically. External terminals (iTerm, Windows Terminal, tmux, etc.) don't, you'd need to type the full path. If you have no CLI of your own on PATH, typing `specter` there yourself needs that copy to exist, so run the shell PATH command once. The extension's own commands that open a terminal, such as Run Reverse Compiler and View Diff, use the CLI the extension resolved and need no setup.

Run `Specter: Add CLI to Shell PATH` from the command palette once, and the extension will append an idempotent export to your shell's rc file (`.bashrc` on Linux, `.bash_profile` on macOS, `.zshrc` for zsh, `config.fish` for fish). Restart your terminal and `specter` works from anywhere.

The command is idempotent, running it again when the path is already set tells you so and makes no changes.

---

## Links

- [QuickStart](https://github.com/Hanalyx/specter/blob/main/specter/docs/QUICKSTART.md), zero to working pipeline in 5 minutes
- [Getting Started](https://github.com/Hanalyx/specter/blob/main/specter/docs/GETTING_STARTED.md), full walkthrough from zero specs to 100% coverage
- [AI Prompts](https://github.com/Hanalyx/specter/blob/main/specter/docs/AI_PROMPTS.md), ready-to-use prompts for every stage of the SDD loop
- [CLI Reference](https://github.com/Hanalyx/specter/blob/main/specter/docs/CLI_REFERENCE.md)
- [Specter on GitHub](https://github.com/Hanalyx/specter)
- [Mastering Spec-Driven Development](https://github.com/Hanalyx/specter/tree/main/sddbook), the methodology behind the tool
- [Report an issue](https://github.com/Hanalyx/specter/issues)
