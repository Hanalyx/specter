# Changelog

This changelog covers the Specter CLI and VS Code extension. Add user-visible changes under `## [Unreleased]`. At release, rename that section to `## [X.Y.Z] - YYYY-MM-DD` and open a new Unreleased section.

<!-- insert new changelog below this comment -->

## [Unreleased]

## [0.17.0] - 2026-12-21

The CLI and VS Code extension both move to v0.17.0. The extension selects CLI versions from 0.17.0 up to but excluding 0.18.0 by default. An explicit `specter.binaryPath` overrides this range.

### Action required

- `specter diff --exit-code` exits 10 for any change to tier or effective constraint enforcement. Review both stricter and weaker policies before accepting the change. (spec-diff C-15, AC-22 through AC-26) ([#219](https://github.com/Hanalyx/specter/pull/219))
- `specter reverse` writes fields, operators and operands in descriptions. Update scripts that read `constraint.validation` from generated drafts. (spec-reverse AC-31) ([#223](https://github.com/Hanalyx/specter/pull/223))

### Added

- `specter check` and `specter sync` compare cited examples with integer bounds and report missing or unusable values without awarding test coverage. (spec-check AC-98, spec-sync AC-37) ([#223](https://github.com/Hanalyx/specter/pull/223))
- VS Code marks the example or declaration and links to the cited constraint when it can locate the spec file. (spec-vscode AC-124) ([#223](https://github.com/Hanalyx/specter/pull/223))
- `specter ingest --jest-json` reads native Jest 30 reports alongside Go and JUnit results. (spec-ingest AC-59 and AC-60) ([#222](https://github.com/Hanalyx/specter/pull/222))
- The Specter skill guides Codex and Claude Code through setup, spec changes, verification and failure diagnosis. (spec-skill AC-01 through AC-03) ([#221](https://github.com/Hanalyx/specter/pull/221))

### Changed

- Specter warns about deprecated `constraint.validation` objects and preserves them when reading existing specs. (spec-parse AC-29) ([#223](https://github.com/Hanalyx/specter/pull/223))

### Fixed

- `specter check --test` reports uncertainty when pytest parameters, fixtures or conditional registration prevent it from proving a test unreachable. (spec-check AC-97) ([#219](https://github.com/Hanalyx/specter/pull/219))
- `specter explain` puts exact spec and criterion IDs in Go subtest names and JavaScript and TypeScript test titles. (spec-explain AC-27) ([#220](https://github.com/Hanalyx/specter/pull/220))

## [0.16.2] - 2026-12-16

The Specter CLI and VS Code extension both move to v0.16.2.

### Action required

- `specter check --test` discovers `*.test.tsx` and `test_*.py` by default. Action: review newly selected files and set `settings.tests_glob` if you need a narrower selection. (spec-check AC-93 and AC-94) ([5b834a0](https://github.com/Hanalyx/specter/commit/5b834a0143130ea9ecd489d7541a895c6fe4d48b))

### Added

- `specter sync --strict --json` includes a `diagnostics` array in workspace reports when it finds reachability issues. (spec-sync C-19 and AC-36) ([d195320](https://github.com/Hanalyx/specter/commit/d1953202ed1f546cbd0f2b5bd8fa9ec5a1188983))

### Fixed

- `specter ingest --junit` recognizes mixed-case XML tags, so a failure marked `<Failure/>` can now fail strict coverage. (spec-ingest AC-56) ([1d3c2da](https://github.com/Hanalyx/specter/commit/1d3c2da4a7a6eb5ab07b278207ac4b8e7778d550))
- `specter ingest --junit` preserves deeply nested failures, so strict coverage may now fail even when a sibling passes the same criterion. (spec-ingest AC-57) ([5f614e0](https://github.com/Hanalyx/specter/commit/5f614e0cc818f6822a919194a6e77311fa6427de))
- `specter sync --strict` now checks whether test annotations can reach runner output. Unreachable annotations may now fail the check phase. (spec-sync AC-36) ([d195320](https://github.com/Hanalyx/specter/commit/d1953202ed1f546cbd0f2b5bd8fa9ec5a1188983))
- `specter init --ai claude` writes the instructions in `CLAUDE.md` when `AGENTS.md` lacks a complete Specter guide. (spec-manifest AC-36 and AC-104) ([957ee70](https://github.com/Hanalyx/specter/commit/957ee70323ee8549885c569027e9abaac18a1993))
- The VS Code Problems panel shows workspace findings on the corresponding spec files and preserves the CLI severity. (spec-vscode AC-122) ([ecb85a4](https://github.com/Hanalyx/specter/commit/ecb85a4c3a2d02d8877636183d91b11480a69161))
- The VS Code Problems panel retains findings from the last save when coverage refreshes. (spec-vscode AC-123) ([f7f905c](https://github.com/Hanalyx/specter/commit/f7f905cc94f5b58f11300a1a0cf7c47e8e7eb572))

## [0.16.1] - 2026-12-14

The CLI and VS Code extension both move to v0.16.1. You can now follow one acceptance criterion from its definition to its linked tests and run supported Go tests directly.

### Action required

- The extension defaults to CLI 0.16.1 and looks for versions from 0.16.1 up to, but excluding, 0.17.0. Action: update any older CLI pin or custom binary path for scoped commands. (spec-vscode AC-82 and AC-83) ([scoped actions](https://github.com/Hanalyx/specter/pull/205))

- The pre-push hook blocks pushes when Git cannot find `specter` and checks remotes whose names start with a dash. Action: rerun `specter init --install-hook` and check Git's PATH. (spec-manifest C-22, AC-94 and AC-96) ([#194](https://github.com/Hanalyx/specter/pull/194))

- `specter init` registers only specs under `settings.specs_dir` and warns about files outside it. Action: move any specs you want to register into that directory. (spec-manifest C-45, AC-92 through AC-95) ([#194](https://github.com/Hanalyx/specter/pull/194))

- Source builds require Go 1.27.5 or newer. Action: update older build environments. ([#198](https://github.com/Hanalyx/specter/pull/198))

### Added

- `specter explain spec-coverage:AC-83` shows the criterion's definition, cited constraints and any source locations linked by implementation annotations. (spec-explain AC-25 and AC-26) ([#200](https://github.com/Hanalyx/specter/pull/200))

- `specter check` accepts a spec or criterion ID and reports the structural verdict, cited constraints and number of tests run. (spec-check C-26, AC-88 through AC-92) ([#199](https://github.com/Hanalyx/specter/pull/199))

- `specter coverage` and `specter sync` accept a spec or criterion ID and show linked tests, recorded outcomes and the applicable verdict. (spec-coverage AC-105 through AC-107, spec-sync AC-31) ([#200](https://github.com/Hanalyx/specter/pull/200))

- `specter sync spec-coverage:AC-83 --run` runs linked Go tests and reports any wider execution. Skipped, failed, missing or incomplete runs cannot earn a fresh pass. (spec-sync AC-32 through AC-34) ([#200](https://github.com/Hanalyx/specter/pull/200))

- In the VS Code Coverage sidebar, right-click a spec or criterion to explain, check or sync it, inspect coverage or run linked Go tests in a trusted workspace. (spec-vscode AC-120 and AC-121) ([#205](https://github.com/Hanalyx/specter/pull/205))

- `coverage` and `sync` report critical Tier 1 criteria with linked tests separately from those with recorded passes. (spec-coverage AC-108, spec-sync AC-35) ([#204](https://github.com/Hanalyx/specter/pull/204))

- VS Code shows Tier 1 counts and warnings in Coverage, Insights and Explorer. CodeLens shows each measured criterion's recorded outcome. (spec-vscode AC-118) ([#204](https://github.com/Hanalyx/specter/pull/204))

- Save `specter doctor --json` before a migration. Run `specter doctor --diff baseline.json` to see new and fixed findings, or add `--json` to include unchanged findings. (spec-doctor AC-43 and AC-44) ([#200](https://github.com/Hanalyx/specter/pull/200))

### Changed

- `coverage` and `sync` warn when the effective Tier 1 threshold falls below 100%. The warning leaves the gate verdict unchanged. (spec-coverage AC-109, spec-sync AC-35) ([#204](https://github.com/Hanalyx/specter/pull/204))

- `specter init --ai` tells assistants to find specs by ID in the configured specs directory. (spec-manifest AC-103) ([#200](https://github.com/Hanalyx/specter/pull/200))

### Fixed

- The VS Code Coverage sidebar lists test files under the criteria they link to, including tests with recorded failures. (spec-vscode AC-119) ([#205](https://github.com/Hanalyx/specter/pull/205))

- `doctor` and `init` identify a parse error shared by all failing files even when one file has more errors of another kind. (spec-doctor AC-42, spec-manifest AC-102) ([#200](https://github.com/Hanalyx/specter/pull/200))

- Missing dependency hints preserve the entire spec ID and point to the configured specs directory or the referencing file's directory. (spec-resolve AC-27) ([#200](https://github.com/Hanalyx/specter/pull/200))

- JUnit ingest retains a failed or errored duplicate Go subtest when the report identifies its original sibling. Strict coverage may now fail. (spec-ingest C-21, AC-55) ([#199](https://github.com/Hanalyx/specter/pull/199))

- `ingest --go-test` records interrupted annotated tests as errored and warns once per interruption. Strict coverage may now fail. (spec-ingest C-24, AC-49 through AC-52) ([#194](https://github.com/Hanalyx/specter/pull/194))

- `parse`, `check`, `coverage`, `doctor` and `sync` discover the same specs from a child directory as from the manifest directory. (spec-manifest C-30, AC-101) ([#199](https://github.com/Hanalyx/specter/pull/199))

- `doctor --fix` requests a manual edit when removing `spec.trust_level` would alter other YAML data. Dry runs report the same refusal. (spec-doctor AC-40 and AC-41) ([#199](https://github.com/Hanalyx/specter/pull/199))

- `specter init --install-hook` refuses symlinked hooks and hook directories and preserves user lines that mention fence markers. (spec-manifest C-22, AC-99 and AC-100) ([#198](https://github.com/Hanalyx/specter/pull/198))

- `specter init --refresh` preserves declared thresholds, omitted settings and empty custom spec lists. Edit shared or anchored default domains by hand when refresh refuses the change. (spec-manifest C-17, AC-90, AC-91, AC-97 and AC-98) ([#194](https://github.com/Hanalyx/specter/pull/194))

- `explain` shortens long descriptions at character boundaries so multibyte text stays valid UTF-8. (spec-explain C-15, AC-22 and AC-23) ([#194](https://github.com/Hanalyx/specter/pull/194))

- The extension's development tools use patched versions of `cross-spawn`, `glob` and `minimatch`. ([#208](https://github.com/Hanalyx/specter/pull/208))

### Documentation

- The schema reference and field help describe `constraint.validation` as metadata. Specter checks its shape without comparing example values. (spec-explain AC-24) ([#199](https://github.com/Hanalyx/specter/pull/199))

- The exit code guide documents when commands return 1 for a general failure. ([#203](https://github.com/Hanalyx/specter/pull/203))

---

## v0.16.0 - 2026-12-06

The CLI and the VS Code extension ship together at v0.16.0. With `specter.version` empty, the extension fetches CLI v0.16.0 by default, and it uses a CLI already on PATH when that CLI is at least v0.16.0 and older than v0.17.0.

### Added

- `specter classify BASE..HEAD` groups changed paths into five buckets and lists formatting-only Go edits separately. Build scripts can read the report with `--json` and select buckets with `--forbid`. After a complete comparison, the command exits 11 if any selected bucket contains a file. If a file comparison fails, the command exits 12 and reports the path and reason. Classify includes committed submodule updates under every submodule ignore setting. See spec-classify AC-01 through AC-07.

- `specter ingest --json` reports the counts and test names each runner file contributed. Merge reports list the input files for each stream and the counts those files recorded. An unlabeled Go run now exposes its zero-test-event package count on JSON stdout. See spec-ingest C-16, C-23 and AC-41 through AC-46.

- `coverage --json` lists each criterion in declaration order with its coverage status, merged run status and annotating files. The run status is null when no run was recorded. `explain --json <spec-id>[:<ac-id>]` returns the same rows for measured coverage and includes the ingest hint when required results are missing.

- Authors can set `evidence_required` on a constraint. A waiver requires an `evidence_waiver_reason`. Omission leaves the policy undeclared. The constraint report shows each policy, its waiver reason when present, and any missing citations, run results or dated approvals.
- `specter coverage --constraints` shows which criteria cite each constraint, where their annotations occur, and which run results and approvals are recorded. With `--json`, these rows appear in a `constraints` array.

### Changed

- Before ingest, a workspace using threshold mode (the default) has no results file. `explain`, `doctor` and `watch` now report missing evidence just as `coverage` and `sync` do. `explain` lists criteria and test files with the label `NO RESULTS` and exits 0. The doctor coverage check fails with exit 1, and watch reports a failed cycle and keeps running. Run `specter ingest` first, or select annotation mode for structural coverage (`--strictness annotation` on coverage and sync, or `settings.strictness: annotation` in the manifest without a declared annotation policy).

- A crash Specter recovers on the main goroutine now exits 70 instead of 2. Callers of `coverage` and `sync` can distinguish that crash from a zero-tolerance gate failure, which still exits 2. An unrecovered panic in another goroutine can still exit 2 through the Go runtime. See spec-system C-03, AC-08 and AC-09.

### Fixed

- A backslash inside a Go raw string no longer hides later annotations. A Go raw string has no escapes, so `coverage` and `check --test` now end it at the next backtick. In earlier releases, a raw string such as the single backslash in `` `\` `` kept the scan inside the string, and every annotation after it was lost. A backtick inside a Go block comment no longer opens a string either. Template literals in TypeScript and JavaScript keep their escapes. When a Go test file ends inside a raw string, `coverage` writes a warning to stderr that names the file and the line where the string opens, and it counts no annotation from that file. See spec-coverage C-11, C-53 and AC-101 through AC-103, and spec-check AC-84.

- A TypeScript or JavaScript regex literal is now read as data. In earlier releases, a backtick inside a regex such as `` /`/ `` opened a string that never closed. `coverage` then lost every later annotation in the file, and `check --test` missed a broken `@spec` reference after it. A brace inside a regex, such as `/[{]/`, also misled test reachability. Inside a test body it reported a correctly named later test as unreachable. Specter now decides whether a slash starts a regex or means division from the code before it, even when that code is on an earlier line or before a comment. A backtick inside a `/* */` block comment opens nothing, and a code line that starts with `*` or `#` is scanned as code. Reachability finds test registrations, bodies and scopes from code only. A test title inside a string, regex or comment is not a registration, and neither is a regex's `.test()` call. A `/*` inside a string, such as the glob `'**/*.spec.yaml'`, no longer reads as a comment. A test that starts after the end of a multi-line comment or string on its line is now found. A test after a one-statement `if` or loop body is read the same whether that statement ends with a semicolon or a line break, and a body statement that continues onto later lines still holds a test inside it. A test in an `else` body is conditional, like one in an `if` body, and the `while` that ends a `do` statement is not a loop. Code after a test registration on its own line, such as an `if` in the test's body, no longer makes that test conditional. See spec-coverage C-11 and AC-104, and spec-check C-09, C-23 and AC-85 through AC-87.

- `check --test`, `sync`, `explain`, `doctor` and `watch` now select the same test files as `coverage` when a manifest sets `settings.tests_glob`. An explicit `--tests` pattern still takes precedence for `sync` and `coverage`.

- The pre-push hook now reads annotation changes across the full repository even when Git colors its output or limits diffs to the current directory. The hook reads every changed file as text, even when Git attributes or the size threshold mark a file as binary. See spec-manifest AC-86 and AC-88.

- In earlier releases, the pre-push hook ignored code files when Git quoted their names, including non-ASCII names such as `café.go`. An unannotated code change in such a file could pass the hook. The hook now reads raw paths from Git and checks those files. See spec-classify AC-04.

- When the pre-push hook blocks a push, it now prints each file name on one line. A newline, tab or other control character in a name is escaped as in a Go string, and a backslash is doubled. A file named `two` and `lines.go` with a newline between them prints as `two\nlines.go`, and a file whose name holds a real backslash and `n` prints as `two\\nlines.go`. This applies to the list of changed implementation files and to each file the hook could not compare. Earlier releases did not list such names at all, because the hook ignored names that Git quotes. See spec-manifest C-22 and AC-87.

- Watch now detects test saves in directories created or moved in after startup. Earlier releases could keep showing a stale PASS until another file changed. Watch also refreshes when an empty directory replaces one that held selected tests. Creating a new empty directory stays quiet. See spec-watch AC-03.

- If writing the ingest summary to stdout returns an error after runner ingestion or merge, text mode now reports the error and exits 1, as JSON mode does. The results file stays written. See spec-ingest C-23 and AC-48.

- `ingest --go-test` now reads output records longer than 4 MiB and processes the test events that follow. A later failure for the same criterion is recorded in the results file. See spec-ingest C-02 and AC-47.

- The VS Code coverage client exposes source-only hints and invalid result statuses as the typed arrays `diagnosticHints` and `invalidStatusWarnings`. Both are empty when the CLI omits them. See spec-vscode C-31 and AC-75.

- `sync` and `coverage` print the same deprecated manifest key warnings as `check`, once per key. Valid manifest notices appear even when discovery or parsing stops the command. Sync also shows domain tier conflicts in its check phase and includes them in the text and JSON warning counts. Like `check --strict`, `sync --strict` now exits 1 at the check phase on a domain tier conflict. Setting `settings.strict` also promotes the conflict. See spec-sync C-15 and AC-25 through AC-30.

- `specter doctor --fix` now exits 1 if stdin ends before the first byte of an answer. It tells the operator to run interactively or pass `--yes`. Pressing Enter or typing `n` still declines the repair at exit 0. See spec-doctor C-16 and AC-25 through AC-27.

- When `specter ingest` reads two or more runner files without `--stream`, it warns on stderr for each file that supplied zero results. Each warning names the file and shows how many test cases it scanned. See spec-ingest C-22 and AC-36 through AC-40.

- `check`, `coverage` and `sync` exit 78 and identify the path and OS error when spec or test discovery fails. Coverage JSON omits `spec_candidates_count` when the spec walk is incomplete. A readable empty directory keeps its usual verdict. See spec-manifest C-44, spec-check C-25, spec-coverage C-49 and spec-sync C-14.

- `specter diff` lists changed `depends_on` version ranges in ascending dependency spec ID order on every run. See spec-diff C-05 and AC-21.

- `specter resolve --dot` and `specter resolve --mermaid` list nodes in ascending spec ID order on every run, including when the graph contains a cycle. See spec-resolve C-15, AC-25 and AC-26.

- `specter check` lists diagnostics in a fixed order in text and JSON. Within each rule, spec findings follow spec ID and declaration order, and test findings follow file path, line and token order. Existing snapshots with `tier_conflict` rows may change because these rows move from file order to spec ID order. Domain tier warnings are grouped by spec ID, then by domain name. See spec-check C-24 and AC-76 through AC-79.

- All CLI annotation scans, including doctor and watch, skip nonregular files and files over 4 MiB. Each skip warns on stderr with the path and reason. A file that grows beyond the limit during a read contributes no annotations. See spec-security C-01 and spec-check C-12.

- `specter resolve --json` writes the complete graph and exits 1 when it contains resolver diagnostics, matching text mode. See spec-resolve C-14 and AC-19 through AC-24.

- In the VS Code extension, saving a test file now refreshes the coverage of the workspace folder that owns it. The sidebar, the status bar, the hovers and the threshold message then reflect the file as you saved it. Before, saving a test file left the previous measurement in place, so the message for a spec that dropped below its threshold could not appear after a test save. Saving a file that is neither a spec file nor `specter.yaml` starts a coverage run when the last completed run listed the file, when the saved text has a `@spec` comment line with a valid ID, or while a coverage run for the folder is still pending. The file's path and name do not matter otherwise, so a `settings.tests_glob` in `specter.yaml` works with no extension setting. Saving any other such file starts no coverage run, and saving `specter.yaml` starts none either. Saves made while a run is pending can share one later run. The run reads annotations and any recorded test results. It does not run your tests, and it does not parse or check the saved file as a spec. After a test save, the threshold message appears only for a spec that passed its threshold before the run and is below it after, and only when the spec's entry before or after the run lists the saved file. The tier and rate rules of a spec save apply: tier 1 and tier 2 show an information message at most once per spec per minute, and tier 3 updates the status bar only. A failed or canceled run after a test save keeps the last report and shows no message. A test save run that replaces a refusal has no earlier measurement to compare with and shows no threshold message. Saving a spec file keeps its own rule: it shows the message when the saved spec is below its threshold, under the same tier and rate rules. Tests run the real activation against stand-ins for VS Code and the CLI. In VS Code 1.148.0, with the packaged extension and a workspace with one tier 1 spec, adding an annotation to a test file turned the sidebar row and the constraint hover to covered and the status bar from 0 to 100 percent. Removing the annotation reversed all three and showed "Specter: payments dropped below threshold (T1)." Saving an unrelated `notes.md` afterward changed nothing and started no coverage run. spec-vscode C-39 and AC-104 through AC-111.

- In the VS Code extension, the `@ac` hover and the constraint hover now show the coverage verdict that the CLI measured. Both read it from the coverage report of the workspace folder that owns the file: covered when the report lists the criterion as covered, uncovered when it lists it as uncovered. In earlier releases both hovers were empty, because the extension's spec index held no criteria or constraints. When there is no measurement to read, the hovers now say "not measured" and no longer guess. That is the case after a refused coverage run, for a spec the report does not list, and for a criterion a newer report no longer measures. A failed or canceled coverage run keeps the last report and its verdicts. The "Also covered by" list of the `@ac` hover now holds only other test files that test that spec and criterion. It used to list every test file of the spec, including files that test other criteria. The extension decides this the way `specter coverage` does: an annotation inside a multi-line string does not count, an invalid `@spec` line ends the previous spec's scope, and every valid ID on an `@ac` line counts. A listed file that cannot be read is not cited. A covered criterion with no other file shows the verdict and no list. The extension reads the listed test files after each completed coverage run, so a test file you edit is cited as it stood at the last run until the next run completes. A hover starts no CLI call and reads no file. Tests run the real activation against stand-ins for VS Code and the CLI. In VS Code 1.148.0, with the packaged extension, the `@ac` hover in a test file read covered and cited only the one other test file that tests the same criterion. The constraint hover showed two criteria covered and one uncovered, matching the CLI. spec-vscode C-38 and AC-98 through AC-103.

- In the VS Code extension, `@ac` completion, the `@ac` hover, the constraint hover, go-to-definition, Copy Spec Context for AI, annotation suggestions and Insights descriptions now return the content of your spec files. The extension built its spec index from coverage results alone, so these features had no criteria, constraints or file paths to show. After each completed coverage run the extension now reads every spec file the report lists through `specter parse --json`. Each workspace folder keeps its own index, so two folders that declare the same spec ID no longer share one entry. A spec whose ID is `constructor` is indexed like any other. A refused, failed or canceled coverage run keeps the last index. In a spec file, the coverage marks and the file badge now use the spec that the coverage report lists for that file, and the constraint hover and Copy Spec Context use the content the extension read from that file. None of them falls back to the first spec in the folder any more. A spec file the current report does not list has no coverage marks and no file badge. The constraint hover and Copy Spec Context can still serve it from the last published index, which is the case after a refused run and while a refresh is still reading files. Once a published index lacks the file, the hover is empty and Copy Spec Context warns and leaves the clipboard alone. In a workspace with several folders, the `@ac` hover and the coverage marks read the owning folder's own report. A folder added or removed while the extension starts, or while another folder is still being read, is now handled, and a folder removed and added again no longer receives results owed to the removed one. When a workspace starts with no Specter project and a folder with a `specter.yaml` is added later, the extension now sets that folder up without a window reload. Before, it did not listen for folder changes in such a workspace, so the new folder got no coverage run and no hover. A workspace with many specs spends more time in the CLI after each spec save, one `parse` call per spec file. Tests run the real activation against stand-ins for VS Code and the CLI. In a packaged extension in VS Code 1.146.0, on a workspace with one folder and one spec, these were observed: `@ac` completion offered the criterion, the hover showed its description, the constraint hover showed the constraint text and its reference, go-to-definition opened the correct spec file, and Copy Spec Context copied the constraint and criterion text. A saved edit refreshed the hover, and removing the spec and running Sync cleared completion and hover. In a separate run on VS Code 1.146.0, with two folders that declare the same spec and criterion IDs with different text, these were observed: the hover and Copy Spec Context used each folder's own text, go-to-definition opened the right spec file, a saved change refreshed the hover, removing one spec left the other folder working, and removing that folder cleared its hover. With the extension built from the source tree with Git tree ID `8cc92a4f`, we added a project folder to an already-open workspace that had no Specter project. Before any reload or Run Sync, the hover showed the criterion, `@ac` completion offered it, and Copy Spec Context copied its constraint and criterion. Annotation suggestions, Insights and a spec named `constructor` were not part of any host check. spec-vscode C-37 and AC-91 through AC-97.

- When the VS Code extension activates in a workspace with no specs or `specter.yaml`, it now requests the Getting Started walkthrough using its own extension ID. Activation asked VS Code for the walkthrough under a publisher name the extension is not published under, so the request matched nothing. Tests check the request the extension sends; opening the page in a live VS Code host remains unverified. spec-vscode C-25 and AC-46.

- In the VS Code extension, saving a spec file now warns when the save is a breaking change. That warning never appeared before, because the save handler read a field that the diff call never returned. After a spec save, the extension runs `specter diff --exit-code <file>@HEAD <file>` and reads the exit code. Exit code 10 shows the non-modal warning `Breaking change detected in <file name>` with View Diff and Dismiss. View Diff opens a terminal that runs `specter diff <file>@HEAD <file>` in the directory where the folder's CLI runs, and a path with spaces works. Exit code 0 shows nothing. Any other exit code, or a diff process that cannot start, writes one timestamped line to the Specter Output channel and shows no notification. A new spec file with no committed version takes this path. A canceled comparison shows and writes nothing. See spec-vscode C-40, AC-19 and AC-112 through AC-115.

- Annotation hover now returns empty contents when the supplied spec index has no own entry for the selected ID. Inherited entries cannot supply hover data or cause a crash. An own `constructor` entry keeps normal hover output. This fixes lookup for supplied index entries. The extension's own index now holds a spec whose ID is `constructor` (see the spec index entry above), so this lookup applies to it in the editor. This entry's own tests compose the real helpers. The tests of the spec index entry above run the real activation and exercise the registered completion and hover for a spec named `constructor`. A packaged VS Code host remains unverified for that ID. spec-vscode C-36 and AC-88 through AC-90.

- `check --test` now reports unknown for test registration through conditions, short-circuit expressions, ordinary callbacks or closures, and Go `defer` or `go` statements. Go output in deferred, concurrent or ordinary closure bodies is also unknown. Supported complete names still take priority over uncertain body output. Go roots now follow standard test name and signature rules; annotations in ineligible declarations keep their original lines. Unknown warnings and exit rules are unchanged. spec-check C-23 and AC-69 through AC-75.

- Go `t.Run` examples in the CLI reference, acceptance-criteria guide, VS Code walkthrough and AI prompts now use `/` before descriptions. This extends the earlier instruction fix across public guides. spec-manifest C-38 and AC-81.

- Go examples in `init --ai` instructions and `docs/GETTING_STARTED.md` now put `/` between each AC ID and its description. Go rewrites spaces in test names as underscores; the slash keeps the exact spec/AC pair and test status through ingest. Re-run `specter init --ai <tool>` to update generated instructions. spec-manifest C-38 and AC-80.

- `specter ingest` now warns for dropped JUnit names with Go-only duplicate-suffix evidence. It shows at most five named warnings per invocation, then an omitted count, with or without `--verbose`. Earlier releases counted these names. Because ingest now accepts only whole IDs, it drops them, so a failed suffixed duplicate no longer fails its criterion and an earlier pass can stand. The warning does not recover the dropped result or change results, counts, coverage or exits. **Action:** Ingest original Go JSON with `--go-test` to retain failed duplicates. spec-ingest C-21 and AC-30 through AC-35.

- `check --test` messages now state static reachability limits. Definite negatives name the pair no supported static route selects; unknown warnings allow for limits in names, output routes or test registration. They no longer promise a runtime print remedy. Kinds, severity and exit decisions are unchanged. spec-check C-10 and AC-68.

- `check --test` now reports unknown transport for TS/JS console output and Python print or logging-like calls without a selected supported name. Source text cannot establish reporter channels, testcase attachment or capture order. Supported names still take priority, and unknown warnings remain warnings under `--strict`. **Action:** Inspect actual testcase output and ingest results before using `@reachable manual`; prefer supported runner names when available. Go projection and ingest rules are unchanged. spec-check C-10, C-23, AC-15, AC-16, AC-50 through AC-52, AC-54, AC-57 and AC-64 through AC-67; spec-explain C-09 and AC-07.

- Go suffix names passed to unrecognized helpers now produce an unknown warning. Earlier releases reported no diagnostic for them. A selected Go name pair still takes priority over uncertain body output. **Action:** Re-run `check --test` and inspect unknown helper routes against actual runner output. This does not change JUnit suffix handling; use original Go JSON with `ingest --go-test` for Go duplicate names. spec-check C-10, C-23 and AC-62 through AC-63.
- Go duplicate subtests now retain failed AC evidence when the runner adds a suffix such as `#01` to the spec segment, as in `TestX/user-create#01/AC-03`. Earlier releases already kept a suffix on the AC segment or on a segment outside the pair. Go ingest and the checker share a Go-name rule for suffix chains on slash-delimited segments; raw test names and output records stay separate. Literal suffixes use the same rule. JUnit names and source/body IDs keep their existing grammar. **Action:** Re-ingest Go output that may have lost duplicate results. Check literal suffixes: a recognized name pair takes priority over body markers. spec-annotation C-10 and AC-13 through AC-15; spec-ingest C-03, C-20 and AC-26 through AC-29; spec-check C-10, C-23 and AC-59 through AC-61.
- VS Code's nearest-spec lookup now accepts `//`, `#` and `*` markers at the start of a line after spaces or tabs. It ignores markers inside prose and rejects malformed whole spec IDs. A recognized `@spec` with an invalid or empty ID clears the prior scope; a valid ID absent from the index gives no AC completions. **Action:** Fix invalid or empty `@spec` IDs and add a valid one before ACs that need a scope. spec-vscode C-35 and AC-84 through AC-87.
- The pre-push hook now detects changes to source annotation lines using the shared annotation rules. Inline or prefixed comment markers and form-feed or carriage-return spacing no longer qualify; source markers use ASCII spaces or tabs. Added or removed recognized records still count as an annotation delta, even when their IDs are invalid or empty. **Action:** Move annotations to recognized source comment lines and use spaces or tabs. The hook does not validate IDs or prove coverage. spec-manifest C-42 and AC-78 through AC-79.
- `specter check --test` now checks source references using the shared annotation grammar and reports malformed references it previously missed. Its reachability check follows the selected runner record: body output must contain both `@spec` and `@ac` markers for the selected pair. A bare printed pair or one marker alone does not establish reachability. Test records stay separate, and unsupported output shapes may produce an unknown warning. **Action:** Fix malformed references and add a runner-visible pair for source-only annotations that are reported as unreachable. spec-check C-09, C-10, C-23 and AC-49 through AC-58.
- `specter ingest` now accepts only whole, valid spec and AC IDs in runner names and body annotations. An invalid token such as `AC-01x` no longer yields `AC-01`. Ingest selects the first valid pair in the test name, then the JUnit classname, then the body. When it selects a body record, all valid AC IDs in that record receive the test's status. Go output chunks are joined per package and test before body matching. **Action:** Replace `AC-1` with the exact declared padded ID, such as `AC-01`, and uppercase spec IDs with the exact lowercase declared ID. Check runner names and body annotations for other malformed IDs. In Go, change `t.Run("spec-id/AC-01 description", ...)` to `t.Run("spec-id/AC-01/description", ...)`: Go turns the space into an underscore, making the first name's AC token invalid.
- `specter coverage` now accepts only whole, valid spec and AC IDs in source annotations. For example, `AC-01x` no longer counts as `AC-01`. A recognized `@spec` marker with an invalid or empty ID clears the current spec, so later ACs do not count toward the previous spec. The `//`, `#` and `*` markers and multiple valid AC IDs on one line remain supported. **Action:** Check annotations for invalid IDs and add a valid `@spec` before any ACs that need one.
- `specter resolve` prints its resolution order, its diagnostics and its "did you mean" suggestions in the same order on every run. Before, the same workspace produced a different order each run, in text and in `--json`. So byte comparison of `resolve --json` churned on unchanged input, and a reader comparing two runs could suspect the workspace had changed. Dependencies still come before dependents. Among specs that are ready at the same step, the smallest spec id goes first. Tied suggestions are ordered by spec id. Upgrade Specter; nothing in your specs or manifest changes. spec-resolve C-07, C-10, AC-16, AC-17 and AC-18.

### Documentation

- The VS Code extension README, the Getting Started walkthrough and `docs/GETTING_STARTED.md` now state two limits of the drift warning. The editor compares a saved spec file with its last committed version, so it does not report a spec change that is already committed. For an uncommitted change it can mark a criterion whose wording did not change, and its hover supplies neither the wording nor a change class. The README no longer says the hover shows the old and new wording with a change class. To list the changes Specter detects in a spec, run `specter diff <spec>@<ref> <spec>`.

---

## v0.15.3 - 2026-10-27

The CLI and the VS Code extension ship together at v0.15.3. With `specter.version` empty, the extension fetches CLI v0.15.3 by default. This release collects six weeks of parse, init, sidebar and CI action fixes since v0.15.1. It adds no new commands or settings.

### Changed

- `specter init --ai <tool>` writes a validation gate an adopter's agent can run. The old body told the agent to run `make dogfood-strict`, a target that exists only in Specter's own Makefile. It never mentioned `specter ingest`. The new body tells the agent to run `specter check --concrete` before coding and to read each criterion's `inputs`, `expected_output` and `error_cases`. It points at `specter explain annotation` and tells the agent to write both parts of an annotation on every test. One part is the `// @spec` and `// @ac` source comments. The other is the pair in the runner output, by Convention A or Convention B. To validate, the agent runs the project's own tests to JUnit XML or `go test -json`, then `specter ingest`, then `specter coverage --strict`. Before declaring done, it runs `specter diff ... --exit-code` against the commit it started from. Re-run `specter init --ai <tool>` to pick up the new body. Content outside the fenced region is kept. spec-manifest C-38 and AC-73.

### Fixed

- `specter init` no longer writes `system.tier` or `domains.default.tier`. A fresh workspace used to warn about the deprecated `system.tier` on its own first `check`. `init --refresh` no longer copies `system.tier` into a default domain it creates. Existing manifests are not changed; remove the keys by hand to stop the warning. spec-manifest C-39 and AC-74.
- `specter init` creates the `specs/` directory its manifest names, and `specter init --template <name>` writes into that directory instead of the current one. Under a manifest, `parse` and `check` never saw a template written to the current directory. With a rejected `specter.yaml`, `init --template` now exits non-zero and writes nothing. Upgrade Specter. spec-manifest C-40 and AC-75.
- All four `init --template` specs now pass `specter check` and `specter check --concrete`. Each used to fail `check` with orphan-constraint errors. Every criterion now carries placeholder `inputs` and `expected_output`, and a criterion about a failure also carries `error_cases`. The `service`, `auth` and `data-model` templates each gain one criterion. The next step `init --template` prints changed from `specter sync` to `specter check --concrete`. Upgrade Specter; specs already written from a template are not changed. spec-manifest C-41 and AC-76.
- `specter explain annotation` and `docs/TEST_ANNOTATION_REFERENCE.md` describe the `unreachable_annotation` severity under a `settings.annotation` block, instead of the deprecated strictness key. Upgrade Specter to see the corrected text.
- `docs/GETTING_STARTED.md` referenced `hanalyx/specter-sync-action@v1`, a repository that does not exist. The action is `Hanalyx/specter/specter/.github/actions/specter-sync@<tag>`. Use that path in your workflow, pinned to a release tag.
- The `specter-sync` composite action now works on macOS runners. It used to request a file name that no release has. On Windows or any other OS, it now stops with a message that names the OS. The message says it supports Linux and macOS only. Move the action's pin to v0.15.3 to run it on macOS runners. spec-ci-action C-04 and AC-07.

- `specter parse` reports every unknown field, one error per field, in a stable order. It used to report one per mapping, chosen differently from run to run. `specter doctor --fix` now applies `strip-trust-level` on every run. Specs with several unknown fields report more errors, and doctor's counts rise to match. For ordinary field names the message is unchanged. A name with a quote or a backslash now prints as written. Upgrade Specter. spec-parse AC-20 and AC-21, spec-doctor AC-34.
- A spec missing two or more required fields now gets one `required` error per field from `specter parse`, instead of one raw validator line. The same holds inside a constraint or a criterion. Such a spec reports more errors than before. `specter doctor` prints the same messages and names the shared pattern `[required]`. `specter init`'s drift note still fires when each failing spec carries several errors of one kind. Upgrade Specter. spec-parse AC-22, spec-manifest AC-77.
- `specter parse` gives a constraint or an acceptance criterion with no `id` the hint for its own id form. A constraint now gets `Missing required field 'id'. Add an id in C-NN form, e.g. id: C-01`. A criterion gets the same with the AC-NN form and `id: AC-01`. Both used to get the spec-level kebab-case hint, which `parse` then rejected. The message for a spec with no `id` is unchanged. Upgrade Specter. spec-parse AC-23.
- The VS Code Coverage sidebar names schema drift when the most frequent parse error pattern covers every spec file. A workspace whose specs each carried several errors of one kind used to get no drift diagnosis. One broken spec with as many errors as there were spec files used to get a false one. `specter doctor` and `specter init` decide by the files a pattern covers, and the sidebar now matches. Update the extension to v0.15.3. spec-vscode AC-35.
- When the VS Code Coverage sidebar names schema drift, the parse-error group's tooltip now tells you to run `specter doctor` for a full report. Update the extension to v0.15.3. spec-vscode AC-35.

### Security

- Building Specter from source now needs Go 1.27.3 or later, up from 1.25.13. Go no longer supports the 1.25 line. Go 1.25.13 carries 14 standard-library vulnerabilities that are fixed only in Go 1.26.9 and 1.26.10. None was reachable from Specter's code. Release binaries are built with Go 1.27.3 and carry none of the 14. Three findings in `golang.org/x/sys` and `golang.org/x/text` remain, and Specter's code does not call them. Install Go 1.27.3 or later before building from source; release binaries need no action.

- The `specter-sync` composite action verifies the release archive before it extracts it. It downloads `checksums.txt` from the same release and compares the archive's sha256 with the one entry that names it. A missing checksums file, a missing or repeated entry, a malformed hash, or a mismatch fails the step. Earlier pins extract the archive without a check. The action does not verify the cosign signature on `checksums.txt`. The cache key changed to `specter-<os>-<version>-v2`. Every runner downloads and verifies once more, instead of restoring a binary an older action cached without a check. A cache hit after that restores a binary that passed verification. Move the action's pin to v0.15.3 to get the check. spec-ci-action C-03, AC-03, C-06 and AC-06.

- Verify a release signature against the exact workflow identity. Earlier notes gave an unanchored `--certificate-identity-regexp`, which also accepts a signature made by a copy of the release workflow on another branch. Use:

  ```bash
  cosign verify-blob \
    --certificate-identity 'https://github.com/Hanalyx/specter/.github/workflows/release.yml@refs/heads/main' \
    --certificate-oidc-issuer https://token.actions.githubusercontent.com \
    --bundle checksums.txt.sigstore.json \
    checksums.txt
  ```

  Then check the archive against `checksums.txt`, for example with GNU `sha256sum -c --ignore-missing checksums.txt`. This was verified against the v0.15.1 release with cosign v3.0.5. Cosign v2.4.1 cannot read the bundle.

---

## v0.15.2 - 2026-09-18

VS Code extension only. The CLI stays at 0.15.1, and this extension fetches that CLI by default. Stable Marketplace users are updating from 0.12.1: the extension changes between then and now are in the v0.13.0 through v0.15.1 sections below.

### Fixed

- The VS Code extension now preserves independently installed Specter CLIs, including newer supported versions. Update the extension to receive the fix. Existing CLI installations need no reinstall. If you have no shell CLI, run Specter: Add CLI to Shell PATH.

### Changed

- The extension's version number no longer has to match the CLI's. With `specter.version` empty, the extension fetches the CLI version it declares, 0.15.1 for this release, rather than its own number. **Action:** none. A pinned `specter.version` or `latest` still works as before.

---

## v0.15.1 - 2026-09-13

### Fixed

- The pre-push hook now accepts Go import regrouping and supported formatting-only changes without requiring new test annotations. Upgrade Specter; existing hooks need no reinstall.

- The pre-push hook now blocks pushes when Git cannot list the changed files. Resolve the reported Git error and retry.

---

## v0.15.0 - 2026-09-02

### Added

- **`domains.<name>.tier` is now a checked assertion.** A domain's `tier` declares the risk level it asserts, and a spec listed in that domain whose declared `tier` disagrees produces a `domain_tier_conflict` warning naming both values. It does **not** change the spec's tier: the declared tier still governs. The warning appears in both text and `--json` output. **Action:** none under a plain run. Under `--strict` the warning is promoted to an error and fails the build, so a workspace declaring a domain tier that disagrees with a spec's own needs one of the two corrected. If you had set a domain tier expecting it to apply, it never did, and now it says so.

- **`settings.annotation` in `specter.yaml`.** A new manifest block carrying one sub-key, `permissive` (boolean, default `false`), which warns where the same configuration would otherwise fail. Declaring the block is what counts: `annotation: {}` and a bare `annotation:` both register as declared. A manifest carrying no `annotation` key behaves exactly as it did in v0.14, so nothing changes on upgrade unless you opt in. **Action:** none required. This is the replacement for `settings.strictness`, deprecated below, which keeps working until v1.0.0.

  Two behaviors worth knowing before you declare the block. When a manifest carries **both** `settings.strictness` and an `annotation` block, the block wins and `check`, `coverage` and `sync` each warn on stderr naming the ignored key; the exit code is unchanged by the warning. And a declared block currently resolves to the strict path, so a workspace on `settings.strictness: annotation` that declares one moves from the lenient path to the strict one and may go red.

  **The rule it enables now ships too.** With a block declared, every acceptance criterion must have a test, and the tier threshold does not excuse one that has none. A criterion with no test is listed on a `no test:` line, appears in `coverage --json` as `no_test_acs`, and exits **2**. A pass rate below the tier threshold exits **1**. Those are different failures and the strictness ladder had one code for both. **`specter sync` returns the same code and names the same cause**, because it is the CI entry point and a code that fires on `coverage` alone would tell CI a different story from a developer running locally. **Action:** if you declare the block, expect criteria with no test to fail where they previously passed on tier arithmetic. Set `permissive: true` to warn instead while you close the gap.

  `settings.annotation.scope` is **not** accepted. The key is rejected with a message naming it as not implemented in this release, rather than one that reads as a typo. `docs/ssrb/SSRB-104.md`.

- **Documentation style gate.** The shared Hanalyx checker (version 6) is vendored at `scripts/check-doc-style.py` and runs on every commit through the pre-commit hook. It enforces a grade 10 reading level, US English, no em dashes, no emojis, and no AI speak, across Markdown and whole-line code comments. Run it directly with `make doc-style-changed` (files changed against `main`), `make doc-style` (whole tree), or `make doc-style-grades` (the reading-level distribution). The failing gate is 11.0 against a writing target of 10.0. **Action:** run `make install-hooks` to pick up the new check. Existing debt does not block you; the gate applies to files you touch.

- **`specter check --concrete`.** Reports every acceptance criterion carrying neither `inputs` nor `expected_output`, as a `vague_criterion` diagnostic: error at Tier 1, warning at Tier 2, info at Tier 3. The rule checks presence only. Whether a criterion's wording is testable is a judgment Specter does not make. **Action:** none unless you want the rule. It is opt-in and `--strict` does not enable it, because both fields are optional in the schema, so a criterion without them is valid and failing a build on it would be failing on correct input.

- **`specter diff` compares the fields that make an acceptance criterion concrete.** It compared id and description only, so inverting an `expected_output` from `[1, 2, 3]` to `[3, 2, 1]`, flipping `approval_gate` from true to false, changing `priority`, or rewriting `inputs`, `error_cases` or `references_constraints` all reported `no changes` and exited 0. Each of those changes the contract a criterion's tests were written against, and each now reports and classifies as breaking. A priority change counts in both directions: a downgrade says a criterion matters less without touching a word of it. **Action:** a diff that reported no changes may now report a breaking one. That is the change being seen, not a new failure.

- **`specter diff --exit-code`.** Opt-in. With the flag, a breaking change exits `10`; without it, `diff` exits 0 as before. Code `10` is the first allocation from the orchestration band. **Action:** none unless you want the gate. Add the flag where you want a breaking change to fail a pipeline.

- **Multi-stream evidence: `specter ingest --stream`.** `--stream <name>` labels every entry a run produces, and the results file gains a top-level `streams` array with one row per stream carrying its `name`, `scanned` and `extracted` counts. Entries from different streams reporting on the same criterion are kept separately rather than collapsed to one. A stream that ran and extracted nothing appears in the array with `extracted: 0`, which is what separates it from a stream that never ran. **Action:** none. A run that reads runner output without `--stream`, meaning `--go-test` or `--junit`, writes no `streams` key and behaves exactly as it did in v0.14. `--merge` is the exception: it names no stream of its own and still writes the block its inputs declare.

  On the outcome-verified paths, `--strictness threshold` and `zero-tolerance`, a criterion is covered when at least one stream holds an entry for it and every stream holding one reports passed. Splitting one job into two does not move the coverage number. Under `--strictness annotation` the results file is not consulted for the coverage percentage, so splitting a job does not move that number either way. Consistency checking still runs on that path, so an inconsistent block still changes the exit code.

- **`specter ingest --merge`.** Builds the output from the named results files alone rather than accumulating into an existing one, so a criterion that passed in an earlier run and produces no entry now does not keep a stale pass. Each input is capped at 16 MiB, and so is the merged output. One input is enough to trip the output cap, because re-serializing adds indentation and the back-compat `passed` field: a 15.7 MB input produced a 22.5 MB output and was refused. Two inputs that each fit can sum past it the same way. Either result would be a file `coverage` cannot read. The two refusals read differently, because a missing stream declaration can be added and a size cannot. **Action:** if you split your test run across jobs, have each job write its own file with `--stream`, then merge them in a final step. If any `--merge` run refuses on size, splitting further will not help: the cap is on the artifact `coverage` has to read back, so the prospective output itself has to come under 16 MiB. Narrow what the run ingests, or drop entries you do not need traced.

- **A silent-package count on each stream.** `zero_test_event_packages` counts packages the test runner reported on that produced no test event. Omitted when zero. It originates only in a `--go-test` run that names a stream, because a JUnit report carries no package-level event to count, and `ingest --merge` carries a count forward from its inputs. **Action:** none. A non-zero count is a reason to look at that package rather than a diagnosis: it may have failed to build, had every test filtered out, or have no tests at all.

- **`streams` blocks are checked for consistency, and an inconsistent one exits `20`.** `coverage` and `sync` refuse a results file whose `streams` block contradicts the entries beside it. Five rules: every stream an entry names must be declared, a stream name must not be empty and a non-empty one must not repeat, no count may be negative, and a stream's `extracted` must not be lower than the number of entries carrying its label. Higher is allowed. `default` never requires declaration, whether an entry reaches it by carrying no label or by naming it outright. **Action:** if you write results files by hand or with your own tool, an inconsistent block now fails a build that passed. Run `coverage --json` for the list. `specter ingest --merge` refuses to write one: it checks the artifact it is about to produce and, if `coverage` would reject it, exits non-zero without writing. An existing file at the output path is left untouched. **Action:** if any merged input declares a `streams` block, make sure the combined declarations cover every non-default label carried by any input. Otherwise the merge exits non-zero and leaves the output file untouched. When every input omits the block, labeled entries stay legacy-shaped and the merge succeeds.

  **A file with no `streams` key is untouched.** A file carrying `streams: []` or `streams: null` is not that file: the key is present, so both are checked. **Action:** if a tool of yours emits an empty or null block beside labeled entries, either drop the key or declare the streams.

  The refusal appears in `coverage --json` as a `results_validation_errors` array. Each element carries `kind`, `stream`, `message`, and exactly one coordinate: `result_index` for `undeclared_stream`, `stream_index` for every other kind. Indexes point into the file as written. A refusal still emits the whole document.

  **A gate that shipped earlier keeps its code.** A workspace that is also below its tier threshold, or has a criterion with no test, or an unmet approval gate, exits with that gate's code, and the stream violations are still reported. Code `20` is what a workspace exits with when the block is the only thing wrong. The same code and the same cause line come back from `coverage`, `coverage --json`, `sync` and `sync --json`.

### Fixed

- **`--strict` did not promote warnings the command added after the check ran.** `tier_conflict`, `domain_tier_conflict` and `unreachable_annotation` were assembled after the strict upgrade had already run, so each stayed a warning and a run carrying only those exited **0** under `--strict`. `unreachable_annotation` only under `settings.strictness: threshold`, which is the level that routes it to warning; under `zero-tolerance` it was already an error. Error-severity diagnostics were never affected: they failed the run either way. Two kinds keep their own severity by design: `structural_conflict`, which reports at `info`, and `unreachable_annotation_unknown`, which stays a warning because the reachability scanner could not read the test shape and so has found nothing to report.

  **Action:** `check --strict` and `check --test --strict` may fail where they passed. Measured on this repository, `check --test --strict` moves from exit 0 to exit 1: 44 `unreachable_annotation` promote and 25 unknown ones stay warnings. On this repository the diagnostics were already reported and did not fail the build; `specter.yaml` declares `settings.annotation`, which resolves to threshold. Under `settings.strictness: annotation` they are not reported at all, and under `zero-tolerance` they already failed it. Fix the annotations, or turn strictness off for that invocation while you do. Dropping the `--strict` flag may not be enough: `settings.strict: true` in `specter.yaml` enables the same promotion on its own, so check the manifest as well as the command line.

- **Test-file discovery ignored `settings.exclude`.** Spec discovery honored the setting, including glob patterns, and test discovery did not. A directory you excluded still contributed its test files, and where the excluded copy held the only annotation for a criterion, that criterion counted as covered on the strength of a file you had put out of scope. Both default walks now apply the setting through one predicate.

  **This changes test discovery for every workspace, including one with no `specter.yaml`.** The setting falls back to a built-in list when it is not declared, and that list is `node_modules`, `dist`, `.git`, `vendor`, `__pycache__`, `.next`. Test discovery previously hardcoded the first three only, so test files under `vendor/`, `__pycache__/` and `.next/` were counted in v0.14 and are not counted now.

  `settings.tests_glob` is unchanged. It overrides discovery entirely and `settings.exclude` does not narrow it.

  **Action:** `coverage`, `sync` and `check --test` may all report fewer test files and a lower percentage than they did in v0.14, whether or not your manifest declares `settings.exclude`. Measured on a two-criterion spec with one test under `vendor/` and no manifest present: 100 percent before, 50 percent after, and `sync` moves from exit 0 to exit 1. If you keep tests in one of those directories and want them counted, declare `settings.exclude` without it, or set `settings.tests_glob`. **If you have no `specter.yaml` today, creating one to do that also moves spec discovery.** Without a manifest, `specter` walks from the current directory; with one, it walks `settings.specs_dir`, which defaults to `specs`. Measured: a workspace whose spec lives in `contracts/` is found before the manifest exists and not found after, until `specs_dir` names the right root. Set it explicitly, `settings.specs_dir: .` to keep the recursive walk.

- **`specter coverage --failing` returned before the exit gates when every spec was at 100 percent.** The filter left no rows, so the command printed `All N specs at 100% coverage.` and returned above the gates. A workspace that `specter coverage` exits 20 or 3 on exited 0 under `--failing`, with nothing on stderr. Both commands now take the same verdict and name the same cause. **Action:** a CI job gating on `coverage --failing` may start failing where it passed. That is the workspace failing, not the tool; run `coverage` without the flag for the detail.

- **`specter parse --json` exited 0 on a spec that failed to parse.** Text mode exited 1 for the same spec, so the two modes disagreed about whether the run succeeded and a CI job reading `--json` got a green build on a workspace `parse` rejects. Both modes now take one verdict, and `--json` still writes its document on the failure. This is the last of the three commands in that family; `coverage` was fixed in v0.13 and `check` earlier in this cycle. **Action:** a CI job gating on `parse --json` may start failing where it passed. That is the workspace failing, not the tool.

- **The coverage summary header averaged with float accumulation and could read one low.** Percentages were summed as `float64`, and the sum lands under the true total on common inputs: 33.3, 44.4 and 33.3 reach 110.99999999999999, a third of which floors to 36 where the exact mean is 37. The values are now summed as whole tenths, so the mean is exact. **Action:** none, unless you assert on the header text in a test. The figure may rise by one. The header still floors rather than rounds, deliberately, so it agrees with the per-spec column: a workspace with one spec at 100 percent and one at 33 reads 66 and always did.

- **`specter diff` printed the same description twice on a contract-only change.** A criterion whose `expected_output` changed but whose wording did not rendered `~AC-01: same text → same text` under a `[breaking]` header. The line now names the fields that differ: `~AC-01: expected_output changed (description unchanged)`. A criterion that changed both shows the transition and names the fields.

- **Two acceptance criteria sharing an id passed `check`, and coverage then reported 100 percent from a single annotation.** `check` now reports `duplicate_ac_id` at error severity, naming the id, how many times it is declared, and the positions. **Action:** a spec with a repeated criterion id now fails `check`. Its reported coverage was overstated before the fix, so the number may drop once the ids are made unique.

- **`structural_conflict` fired on sentences that merely mentioned the subject and an absence word.** The check fired on 34 pairs in Specter's own specs, none of them a genuine conflict. It now requires the absence expression to predicate the subject, and matches on whole words. The same specs produce zero. **Action:** none. A diagnostic you were ignoring may stop appearing. **Note:** this does not make the check sound, and it is still advisory for that reason. It cannot tell a contradiction from a criterion testing the constraint being enforced, because `Process checkout when email is absent` and `Registration fails when email is absent` differ only in the outcome verb.

- **The `structural_conflict` diagnostic named the wrong spec's constraint.** The header reads `<spec> <constraint-id>`, the spec was the downstream one, and the constraint id belonged to the upstream spec, so looking that id up in the named spec found nothing or found a different constraint sharing it. The id is now qualified with its owner: `spec-app spec-core/C-01`. **Action:** if you parse `constraint_id` from `check --json`, it now carries `<spec>/<id>` for this diagnostic kind.

- **Structural-conflict detection skipped `extends` and `conflicts_with` edges.** It scanned only `requires`, so the one relationship where a contradiction check has the strongest reason to look was the one place it did not look. It now scans every dependency edge. **Action:** none. No workspace in the corpus declares such an edge, so no existing output changes.

- **`specter check` no longer fails a build on a structural conflict.** The `structural_conflict` diagnostic is a lexical heuristic: it fires when a downstream criterion mentions an upstream constraint's subject near a word like `absent` or `without`. It cannot tell a genuine contradiction from a criterion that tests the constraint being enforced, because `Process checkout when email is absent` and `Registration fails when email is absent` differ only in the outcome verb, which the rule never looks at. It now reports at `info`, is not raised by the constraint's `enforcement` field, is not promoted by `--strict`, and never contributes to a non-zero exit. The diagnostic still appears and still names a real tension worth reading. **Action:** a build that failed on `structural_conflict` now passes. If you were suppressing it by rewording criteria, you can stop. If you relied on it as a gate, nothing replaces it. `spec-check` C-05 and C-22 record why: no lexical rule separates a contradiction from a criterion testing the constraint being enforced, because the two differ only in the polarity of the outcome verb, which the rule never reads.

- **`specter coverage --json` exited 0 on a workspace `specter coverage` failed.** With `settings.annotation` declared and a criterion carrying no test, text mode exits 2. Under `--json` the same workspace exited 0 whenever the tier threshold was otherwise met, so a CI job reading `--json` got a green build. It also stayed silent: the warning naming the criteria went to the text path only. Both modes now return the same code and name the same cause. **Action:** a CI job gating on `coverage --json` may start failing where it passed. That is the workspace failing, not the tool; run `coverage` for the criteria involved.

- **The zero-tolerance approval-gate demotion left three things wrong in the report it edited.** Three things in the report were wrong. A demoted criterion was appended to the end of the uncovered list instead of appearing in declaration order. An entry whose every covered criterion was demoted reported `covered_acs` as `null` rather than an empty array, against a JSON contract that declares it non-nullable. And `fully_covered` and `partially_covered` were never recomputed, so one document could report a spec as fully covered while showing it at 50 percent beside that count. All three are fixed. **Action:** none, unless you parse `covered_acs` and depended on the null, or on the append ordering. Both were defects.

- **`specter reverse --json` reported specs it never wrote.** The JSON branch returned before the write loop, so `--json` was an unconditional dry run and `--output` was accepted and ignored. The command reported `SpecsGenerated: 43`, wrote nothing, and exited 0. `--json` now selects the report format only, and `--dry-run` is the only flag that stops files being written. Under `--json`, stdout carries exactly one JSON document and the per-spec `GENERATED` and `SKIPPED` lines go to stderr, so machine-readable output stays parseable. A write that fails exits non-zero without emitting JSON. **Action:** if you used `--json` as a report-only mode, add `--dry-run`. This includes runs with no `--output`, which now write to the default `specs` directory.

- **`specter reverse` told you to run a command that does not do what it said.** The handoff line read `Run 'specter explain <id>' to triage gaps in each generated draft`, and `specter explain` has no gap handling. The line now says review the criteria, which is what `explain` does: it lists every acceptance criterion with its coverage status. **Action:** none.

- **The gap count included criteria that are not gaps.** When extraction found nothing for a spec, `reverse` synthesized a placeholder acceptance criterion and flagged it `gap: true`, which the summary counted alongside real findings. `go-chi/chi` reported `0 constraints, 21 gaps`. The placeholder no longer carries the flag. Across a 12-repository corpus the reported total dropped from 7,311 to 7,149, and every repository now reports gaps at or below its constraint count, where six previously reported more gaps than constraints. **Action:** none. **Note:** the remaining count is still not a measure of test coverage. A constraint counts as covered only when an assertion's text contains the constraint's field name, and real test names rarely do.

- **Under `--group-by file`, `specter reverse` put a test file in its own spec instead of with the source it tests.** Every file was its own group, so `user.go` and `user_test.go` became two specs. Gap detection compares a group's constraints against that group's assertions, so a source file grouped apart from its test was compared against nothing and every constraint it carried was reported `UNTESTED`, whether or not a test existed. A test file now joins the source it names, when the adapter can name it and that source is present in the run. A test whose source is absent, or that the adapter cannot map (a Python `conftest.py`, for example), keeps its own spec as before. `--group-by directory` is unchanged. **Action:** a regenerated workspace has fewer specs, and criteria derived from a test now sit in the same spec as the constraints from its source.

  **This does not repair gap detection on its own.** Measured across 12 repositories, it removed 49 false gaps out of 7,360. Treat the gap count as a prompt to look rather than as a coverage measure.

- **`specter reverse` generated colliding spec ids, and `specter resolve` rejected the result.** Two files called `coverage.go` in different packages both became the spec id `coverage`, with no warning, and the next command in the pipeline refused the workspace. Ids are now unique within a run: every member of a colliding set gains parent directory segments, one at a time, until the set is distinct, and each rename is reported as an `id_collision` warning naming the old id and the file. **Action:** ids in a regenerated workspace may differ from ids you generated earlier. The warning names every one that changed. If you pinned a generated id somewhere, check it against the new output.

  The same change ends a silent loss of generated specs. `reverse` reported 43 specs for one repository and wrote 37. Reported and written counts now agree.

  Measured across 12 repositories: none produced a workspace the pipeline accepts before, and all 12 do now.

- **`specter reverse` generated specs that `specter check` rejected.** It wrote `enforcement: error` on every constraint it produced, including the placeholder it synthesizes when extraction finds nothing to constrain. That field overrides the tier-based severity `check` gives an unreferenced constraint, so every generated constraint no acceptance criterion happened to reference failed the build at error severity. Generated specs are `status: draft` and `tier: 3`, whose default for that diagnostic is `info`. The field is now omitted, and the tier default applies. **Action:** regenerate to pick this up, or delete the `enforcement:` line from constraints in specs you generated earlier. Specs you wrote by hand are unaffected; `enforcement` still means what it always did when you set it yourself.

  Measured across 12 repositories: every generated workspace that reaches `check` now passes it, where none did before.

- **`tier_conflict` asserted something false on every run.** The warning ended `using override (N)` while nothing applied the override, so `check` claimed one tier was in use while `coverage` reported another for the same spec on the same run. It now states that the declared tier governs.

- **`tier_conflict` never reached `specter check --json`.** No JSON consumer had ever seen it, including the VS Code extension, and the two output modes disagreed on the warning count for the same workspace. Both `tier_conflict` and the new `domain_tier_conflict` now appear in `--json`, and the counts agree. **Action:** if you parse `check --json` and had compensated for the missing diagnostic, remove the workaround.

- **32 Dependabot alerts closed in the VS Code extension's dependency tree.** A lockfile-only refresh with no version-range changes. **No release was affected:** the extension declares zero runtime dependencies, and the published VSIX contains zero `node_modules` entries, so none of the flagged packages has ever shipped to a user. The exposure was to CI and developer machines, where these run during `npm ci`, `tsc`, `jest` and `vsce package`. **Action:** none. Run `npm ci` in `vscode-extension/` if you build the extension locally.

- **`specter check` documentation described a diagnostic that does not exist.** The README and `docs/CLI_REFERENCE.md` said `tier_conflict` catches "a Tier 1 spec depends on a Tier 3 spec", and the README printed it as an ERROR. It fires only when a spec's declared `tier:` disagrees with an entry in `settings.tier_overrides`. It is a warning, and it does appear in `--json` output. `--strict` promotes it to an error, which it did not do until the strictness fix recorded above. `settings.tier_overrides` does not change a spec's effective tier. **Action:** if you set `tier_overrides` expecting a stricter or looser gate, it is not in effect. Set `tier:` in the spec instead.
- **The pre-commit hook ran no checks once installed.** `gofmt` and `go vet` were skipped on every commit after `make install-hooks`. **Action:** run `make install-hooks`, then `make check` on any branch you have in flight.

### Removed

- **The tier inheritance cascade.** A spec's `tier` was documented as inheritable from its domain or from `system.tier`. It never was: the declared `tier:` has always governed, and the schema requires it. **Action:** none. No shipped behavior changes. `docs/ssrb/SSRB-106.md`.

### Deprecated

Four manifest surfaces are on a removal path for v1.0.0. Three of them resolve nothing, so removing them changes no workspace's tier or coverage. `settings.strictness` carries behavior and needs a migration. `settings.tier_overrides` needs a second look: it resolves no tier, but its value is still compared, and a value disagreeing with a spec's declared `tier:` fails a `--strict` run.

- **`system.tier` and `settings.tier_overrides` now warn on every run**, name themselves, and state that they are removed at v1.0.0. Neither resolves a tier, and neither said so before. The deprecation line changes no exit code for either. **`settings.tier_overrides` is not inert beyond that, and its line now says so.** Its value is still compared against each spec's declared `tier:`, and a value that disagrees produces a `tier_conflict` warning, which `--strict` promotes to an error. Measured: a **mismatching** override fails `check --strict`; a **matching** one prints the deprecation line and exits 0. Declaring the key is not what fails a strict run; disagreeing with the declared tier is. **Action:** set `tier:` in the `.spec.yaml` file, the only place that has ever governed a spec's tier.

- **The `registry` section is retired.** Its key is still accepted so an existing manifest parses, and its value is discarded. The key is removed at v1.0.0. **Action:** delete the block. Nothing is lost: the section never held anything a command read. `docs/ssrb/SSRB-105.md`.

- **`settings.strictness` and `--strictness` will be retired at v1.0.0.** Both keep their current behavior unchanged for every release before then, so nothing in your manifest or your CI stops working now. This is advance notice, not a migration you have to run today.

  The replacement is `settings.annotation`, which ships in this release and is described under Added. It carries one sub-key, `permissive`. `settings.annotation.scope` is not accepted in v0.15.0. It is set in `specter.yaml` only; there is no `--annotation` flag.

  Under a declared block, every acceptance criterion must have a test, and a criterion with no test fails regardless of any threshold. The `settings.coverage.tier1`, `tier2` and `tier3` thresholds you already have set the allowed failure rate among criteria that do have tests, so `tier2: 80` means 80 percent must pass. `permissive` sets severity, not scope. The decision record is `docs/ssrb/SSRB-104.md`.

  **Action:** none required for this release. If you set `settings.strictness` today, keep it; it works unchanged until v1.0.0. To move now, declare a `settings.annotation` block. Both are accepted until v1.0.0, and a manifest carrying both warns and applies the block.

  **Worth knowing now if you run `--strict`:** it is a separate setting from `--strictness` despite the names, and it means something different on each of the three commands that accept it.

### Changed

- **`settings.strict: true` no longer runs the test-annotation scan on `sync`.** The key promotes warning and info check diagnostics to errors, and that is now all it does. It used to also switch on the `@spec`/`@ac` cross-reference that `sync --strict` runs, which meant a severity setting decided which defects were found: on a workspace whose test file referenced a spec id that does not exist, `sync` exited 1 with the key and 0 without it, and no promotion was involved because `unknown_spec_ref` is always an error. **Action: this can quietly reduce what you check.** If you relied on the key for annotation checking, pick the migration that matches what you want. Use `sync --strict` if you also want zero-tolerance coverage for that run, since the flag still does all three things. Run `specter check --test` as its own step if you want the annotation check without changing coverage strictness. `sync --strict` is unchanged, and so is what the key does on `check`, where the two were always the same thing.

- British spellings corrected in `README.md`, `GOTCHAS.md`, `docs/CLI_REFERENCE.md`, `vscode-extension/README.md`, and three VS Code extension source comments. One decorative symbol removed from `docs/explainer/v0.10-ci-gated-coverage.md`. No behavior change.

### Security

- **Two Go standard library vulnerabilities are fixed by building on Go 1.25.13.** Both were reachable from code Specter runs, so both applied to the released binary.

  [`GO-2026-6218`](https://pkg.go.dev/vuln/GO-2026-6218) is quadratic complexity in `net/url`. Specter reached it while resolving schema references during spec parsing.

  [`GO-2026-6088`](https://pkg.go.dev/vuln/GO-2026-6088) is a missing recursion depth guard when decoding XML. Specter reached it in `specter ingest` when reading a JUnit report, where deep nesting could exhaust the stack.

  **Action:** none if you use a released binary. If you build from source, the minimum Go version is now 1.25.13. The `go` directive in `go.mod` enforces it, so an older pinned toolchain fails the build instead of producing a binary that still carries both.

---

## v0.14.1 - 2026-06-13

**Theme: stable-channel promotion, no functional change from v0.14.0.**

The 0.13.0 → 0.14.0 line shipped to the VS Code Marketplace pre-release channel only; the last stable release users on the default channel received was v0.12.1. This patch carries no code change from v0.14.0, it exists solely to obtain a fresh version number, because the Marketplace forbids republishing an already-published version (0.14.0) without its pre-release flag. v0.14.1 is the first **stable** release carrying the full 0.13 + 0.14 body of work (strict-coverage routing, resolver all-cycles, sync test-file cap, VS Code per-folder coverage). The packaged VSIX is byte-for-byte equivalent to the published 0.14.0 pre-release apart from the version string.

This also re-anchors release traceability: the `v0.14.0` tag was cut before #147 (`fix(vscode): exclude jest-junit output from the VSIX`); the `v0.14.1` tag points at the current `main` HEAD, which includes that fix.

### Changed

- Version bump only (`VERSION`, `vscode-extension/package.json`). No CLI, schema, or extension behavior change. See v0.14.0 below for the substantive release notes.

---

## v0.14.0 - 2026-06-11

**Theme: strictness enforcement parity, a correctness bundle from the 2026-06-11 six-finding review.**

An adversarially-verified review of the toolchain surfaced six findings; all six were confirmed against the code and fixed across four PRs (#140, #141, #144, #145). Per the pre-1.0 critical-issue handling, this minor is themed around the correctness bundle; the originally planned v0.14 headline feature moves to the next minor. This ships as a MINOR (not a patch) because the default behavior of `specter coverage` changes.

### Changed (action may be required)

- **`coverage --strictness threshold` / `zero-tolerance` now route through the same strict path as `--strict`** (spec-coverage 1.14.0 → 1.15.0, C-31/C-32 + AC-36/AC-37; #140). Previously the strict path keyed solely on the `--strict` boolean: `coverage --strictness threshold`, and plain `specter coverage` under the manifest default `threshold`, silently tolerated a missing `.specter-results.json` and counted failed Tier 2/3 annotated ACs as covered, while `sync` failed the same workspace. Now an effective strictness of `threshold` or `zero-tolerance` (flag or manifest) requires `.specter-results.json` and demotes non-passed annotated ACs across all tiers, matching `sync`'s routing since v0.13. When the strict mode comes from `--strictness` or the manifest (not the `--strict` flag), a missing results file fails with a mode-aware message: `strictness "threshold" requires .specter-results.json, run 'specter ingest' first, or use --strictness annotation for structural coverage`. **Migration:** pipelines running plain `specter coverage` without a results file should run `specter ingest` first (outcome-gated coverage), pass `--strictness annotation`, or set `settings.strictness: annotation` (structural coverage). The repo's own lightweight CI gates and `make dogfood` switched to `--strictness annotation`; `--strict` behavior is unchanged.
- **The VS Code extension pins `--strictness annotation` on its `coverage --json` calls** (#140), preserving the sidebar's structural coverage view and its "JSON document on every run" contract byte-for-byte under the new default.

### Fixed

- **`sync --strictness zero-tolerance` false-green** (spec-sync 1.3.0 → 1.4.0, C-09 + AC-12/AC-13; #140). Sync routed zero-tolerance through the strict report path but gated only on tier thresholds: a Tier 3 spec with one passing and one failing annotated AC passed sync at 50% while `coverage --strictness zero-tolerance` exited 2 on the same workspace, and `approval_gate` violations were never checked in sync at all. Sync's coverage phase now enforces both zero-tolerance gates with the same exit codes as `coverage` (2 = non-passed annotated AC, 3 = `approval_gate: true` with unset `approval_date`), demotes approval-gate violations in its report, and applies both identically under `--json`. The counting/demotion logic is shared (`internal/coverage/zero_tolerance.go`) so the parity is mechanical, not a review-time promise.
- **Resolver now reports ALL overlapping cycles** (spec-resolve 1.2.0 → 1.3.0, strengthened C-03 + AC-15; #141). The white/gray/black DFS silently skipped edges into fully-processed nodes, so two cycles sharing an edge (theta graph) dropped one cycle nondeterministically (~60% of runs, map-iteration-order dependent). `findCycles` is now Tarjan SCC decomposition + Johnson's simple-cycle enumeration with deterministic canonical output: each cycle starts at its lexicographically smallest spec ID and the set is sorted. Enumeration is capped at 1000 simple cycles (documented in C-03). Diagnostic kind and message format unchanged.
- **`sync` applies the 4 MiB test-file cap** (spec-sync 1.4.0 → 1.5.0, C-10 + AC-14; #144). Sync read every discovered test file with an unguarded `os.ReadFile`, bypassing the `MaxTestFileBytes` cap that `check --test`, `coverage`, and `explain` apply, the v0.13 H5 hardening commit claimed the sync site but never touched it, so a single large test artifact could OOM the primary CI command. Sync now stat-guards before reading (oversized files skip with a stderr warning, never failing the run) and unreadable test files warn + skip instead of silently becoming empty content.
- **VS Code: per-folder coverage reports + on-save whole-report refresh** (spec-vscode 1.6.0 → 1.7.0, amended AC-22/AC-33, new AC-54/AC-55; #145). Two extension-state bugs: (a) multi-root workspaces kept clients and diagnostic collections per folder but stored ONE module-global coverage report (last folder wins) and resolved CLI-relative paths against `workspaceFolders[0]`, so folder B's parse-error diagnostics pointed into folder A; (b) the on-save handler regex-scanned saved spec YAML for `// @spec` slash comments and spliced the fresh report's `entries[0]` into the matched spec's slot, corrupting coverage/status/notifications whenever the saved spec wasn't the report's first entry. Reports are now stored per folder with paths normalized to absolute against the owning folder's CLI cwd at ingestion time; the status bar/sidebar/Insights read a merged view (identity-returning for single-root); saving a spec re-runs coverage for its folder through the same path activation uses. Side effects: on-save now actually refreshes coverage (the old trigger almost never fired on real spec files), and sidebar tooltips show absolute paths.

### Docs

- `docs/CLI_REFERENCE.md`: coverage `--strictness` row documents the strict-path routing and the strict-by-default consequence; coverage exit codes 2/3 documented; sync synopsis gains `--strictness`; `--strict` correctly described as NOT overriding a manifest-set strictness level. Verified against the binary by an independent review pass per the Docs Review Policy.
- `docs/explainer/v0.13-sync-strict-coverage.md`: corrected the overstated historical claim that v0.12 `coverage` fully honored `strictness` (it honored only the zero-tolerance exit codes; strict report routing landed in this release).

---

## v0.13.3 - 2026-06-10

**Theme: DX patch, a non-misleading `sync` missing-results message.**

External adopter (Kensa) feedback on the v0.13 strict-coverage behavior. Under a strict mode, `specter sync`'s coverage phase fails when `.specter-results.json` is absent, but the error reused `coverage --strict`'s wording (`--strict requires .specter-results.json …`), naming a `--strict` flag the sync operator usually never passed. Under `sync` the strict mode comes from the manifest default (`threshold`), not an explicit flag, so the message pointed at the wrong lever. Patch-trigger: documentation/UX correction that materially misleads users.

### Fixed

- **`sync` missing-results message now names the active strictness mode and offers both remedies** (spec-sync 1.2.0 → 1.3.0, C-08/AC-10; `internal/sync/sync.go`). Under `threshold` / `zero-tolerance` with no `.specter-results.json`, sync now emits `strictness "threshold" requires .specter-results.json, run 'specter ingest' first, or use --strictness annotation for structural coverage`. The rewrite is gated on `errors.Is(err, coverage.ErrMissingResults)`, so **`coverage --strict`'s own message is unchanged**. Also corrects spec-sync C-06's stale parenthetical: the manifest default is `threshold` (per spec-manifest C-24), not `annotation`.

### Added

- **`docs/explainer/v0.13-sync-strict-coverage.md`.** A developer explainer for the v0.13 `sync` strict-coverage results-file requirement: the intent (v0.13 closed the gap where `sync` ignored `strictness` while `coverage` honored it), the local-vs-CI hazard during a partial-version upgrade, and three remedies (ingest before `sync`, split a structural `sync --strictness annotation` gate from a separate `coverage --strict` gate, or set `strictness: annotation`).

---

## v0.13.2 - 2026-05-18

**Theme: post-ship review patch, close two remaining spec-vs-code drift instances + one user-facing docs gap.**

A four-agent post-ship review of v0.13.0 + v0.13.1 surfaced 22 findings. Three meet the CLAUDE.md patch-trigger criteria ("documentation correction that materially misleads users"); they ship in this patch. The remaining 19 are cosmetic, design-pending, or in-scope for v0.14.

### Fixed

- **`approval_gate` schema description corrected** (`internal/parser/spec-schema.json:319`). The embedded schema claimed *"Specter does not enforce approval semantics, teams wire this into their own PR/CI gates."* Since v0.11.1 (GH #94 hotfix), `coverage` actually enforces `approval_gate` under zero-tolerance, an AC with `approval_gate: true` and unset `approval_date` is demoted and exits with code 3. `SPEC_SCHEMA_REFERENCE.md:221` already carried the correct text; the embedded schema was missed by the v0.11.1 update. Same shape as the v0.13.1 fix for `spec.status`, completes the b0ba292 sweep across all schema-field descriptions. `specter explain schema spec.acceptance_criteria.items.approval_gate` and the VS Code schema tooltip now match the documented behavior.

- **`specter diff spec <a> <b>` ghost form retracted** (spec-diff 2.1.0 → 2.2.0, AC-12 removed; `cmd/specter/main.go:3029-3046`). v0.13.0 promised an explicit `diff spec <a> <b>` form parallel to the implicit `diff <a> <b>`. The form was never implemented: cobra `ExactArgs(2)` rejects 3-arg invocations, and 2-arg `diff spec foo.yaml` misroutes `args[0]="spec"` into `readSpecAtRef` (which fails with "no such file"). The implicit form (AC-11) is the only invocation users have been using and is sufficient. Retracting the false promise is preferred over adding code because re-introducing a `spec` subcommand would collide with the polymorphic subcommand-dispatch pattern (where `coverage` is the registered kind). This is the third instance of the same drift class F3 surfaced in this cycle, spec-vs-code parity is now closed across every v0.13 spec change.

### Added

- **`// @reachable manual` documented in user-facing docs** (`docs/TEST_ANNOTATION_REFERENCE.md`, `internal/explain/annotation_reference.md`, `docs/CLI_REFERENCE.md`). v0.13.0 shipped the file-level off-switch for `unreachable_annotation` but the marker was only documented inside the spec, a user encountering the diagnostic in CI had no docs path to the escape hatch. The reference doc now carries: (a) a new "Suppressing `unreachable_annotation` per-file" section with the marker syntax per language family, scope semantics, when to use vs. when not to use, and strictness routing; (b) two new "Troubleshooting" entries for both `unreachable_annotation` and `unreachable_annotation_unknown`. The embedded mirror used by `specter explain annotation` is byte-for-byte updated via the existing parity test. The `check` command's Diagnostics table in CLI_REFERENCE also gains rows for both new diagnostic kinds (plus the pre-existing-but-undocumented `unknown_spec_ref` / `unknown_ac_ref` under `--test`).

### Not in this patch (tracked for v0.14)

The audit also identified items requiring design discussion rather than patching:

- `settings.exclude` glob patterns don't apply to test-file discovery (`discoverTestFiles` ignores `m.Settings.Exclude`). Spec C-29 frames broad coverage; code applies narrowly.
- `coverage_threshold: 0` silently falls through to the tier default (Yoke bug reporter's secondary issue). Decision pending: `*int` with explicit-presence detection vs. schema `minimum: 1` vs. docs-only.
- `parse` and `doctor` silently no-op when ParseManifest rejects a manifest (H1 error swallow at `main.go:292`). Security holds; UX is inconsistent.

### Audit context

Post-ship review used four parallel general-purpose agents covering: (1) feature behavior end-to-end, (2) spec-vs-code drift hunt, (3) docs parity, (4) bug/security fix boundary verification. No critical findings; two High (both addressed in this patch); four Medium (three addressed, four deferred); fourteen Low / Informational. The full finding set is captured in conversation history; a future schema-docs parity test (scheduled v0.17 D1) will mechanically catch the b0ba292-class drift going forward.

---

## v0.13.1 - 2026-05-17

**Theme: hotfix, finish the v0.12.1 status-claim docs/code parity work.**

The v0.12.1 cycle (commit `b0ba292`, 2026-05-07) updated `SPEC_SCHEMA_REFERENCE.md` and `FAQ.md` to drop the misleading claim that "only 'approved' specs are enforced by spec-sync", Specter's actual behavior is that every parseable spec is checked. That fix landed on the human-facing docs but **missed the embedded JSON schema description at `internal/parser/spec-schema.json:39`**, which is the source `specter explain schema spec.status` and the VS Code extension's schema tooltip read from.

Bug report from a third-party adopter (the Yoke project) running v0.13.0 surfaced the gap: `specter explain schema spec.status` still output the misleading claim, and operators reading it assumed `coverage --strict` would honor `status: draft`. It doesn't (and never did).

### Fixed

- **Schema description text** (`internal/parser/spec-schema.json:39`). Updated to match the v0.12.1 canonical text from `SPEC_SCHEMA_REFERENCE.md`: *"Lifecycle status. Specter parses and checks all discovered specs; status is informational. Use settings.warn_on_draft and settings.strict when draft specs should block release gates."* Closes the docs-vs-code drift class instance that `b0ba292` left incomplete. The VS Code extension picks this up via the next binary refresh.

### Not in this patch

The bug reporter's secondary ask, a way to have `coverage --strict` *actually* exempt draft specs from CI gates ("scaffolding lands first, per-area implementation is staged over weeks or months"), is a legitimate adoption-time feature request, but not a docs bug. Status-aware gating (e.g., `coverage --enforce-status approved` or `--exclude-status draft`) is a feature design discussion for a future minor release, gated on the feature-universality test from the project memory (does this generalize beyond one adopter?). Tracked as a follow-up; not blocking the v0.13.1 docs correction.

---

## v0.13.0 - 2026-05-16

**Theme: unreachable_annotation diagnostic + cycle cleanup.**

Headline feature: F3, `unreachable_annotation` diagnostic. When a test file carries `// @ac AC-NN` but the test produces no runner-visible spec-id/AC-NN token (neither in the subtest title nor as a runtime print of `// @spec` / `// @ac`), `specter check --test` now emits the diagnostic naming `file:line`. Pre-v0.13 the annotation would silently demote under `coverage --strict` with no signal, the same docs-vs-code drift class the v0.10.x CHANGELOG flagged. Covers Go (via `go/ast` + `ast.CommentMap`), TypeScript / Jest / Vitest (regex + block-comment state machine), and Python (regex + indentation). File-level off-switch: `// @reachable manual` (`# @reachable manual` for Python) suppresses both `unreachable_annotation` and `unreachable_annotation_unknown` for every `@ac` in the file.

### Added

#### F3, unreachable_annotation diagnostic (spec-check 1.3.0 → 1.5.0, C-10/C-11/C-12, AC-13..AC-20)

- `specter check --test` now runs the language-aware reachability scanner. Severity routes per `settings.strictness`: `annotation` suppresses; `threshold` (default) emits a warning (exit 0); `zero-tolerance` emits an error (exit non-zero).
- `unreachable_annotation_unknown` (always a warning, never an error) fires when the test shape is not recognized by any language-aware parser, operator may add `// @reachable manual` to assert manual verification.
- New CLI integration tests (`cmd/specter/check_test.go::TestCheckTest_UnreachableAnnotationFiresFromCLI` + `TestCheckTest_ReachableManualSuppressesFromCLI`) pin the wiring so future refactors can't re-orphan the diagnostic.

#### `specter diff coverage <baseline.json> <current.json>` (spec-diff 1.x → 2.1.0)

Polymorphic `diff` verb. First new kind is `coverage`, compares two `coverage --json` snapshots, emits per-spec AC delta (`+SpecID/AC-NN` gained, `-SpecID/AC-NN` lost, `~SpecID coverage_pct: X → Y`). Useful for tracking AC drift between CI runs. Backward compat preserved: `specter diff <path> <path>` continues to invoke the spec-comparison kind.

#### `specter resolve dependents <spec-id>` (spec-resolve)

Reverse dependency-graph query, "which specs depend on this one?" Companion to the existing `dependencies` operation.

#### Bundled enhancements

- `specter sync --strictness <annotation|threshold|zero-tolerance>`, explicit per-invocation override. Sync's strict-mode behavior now matches `coverage`'s; pre-v0.13 was a silent gap.
- `settings.exclude` accepts glob patterns (`.claude/**`, `**/worktrees`, `tests/fixtures/*`) in addition to bare directory names. (spec-manifest C-29)
- `specter reverse` emits a summary line and `specter explain` handoff at the end of a non-JSON run.
- `specter check --test` now lifts AC-14..AC-18 onto spec-parse (v0.7.0 parse behaviors that had test annotations but no spec ACs, closes the spec-vs-code drift in the opposite direction from F3).
- Auto-generated `specter help` subcommand suppressed (use `--help` or top-level `specter help`).
- CLI-flags ↔ `docs/CLI_REFERENCE.md` parity test catches the class where a flag is registered but undocumented.

### Fixed

- **D1, `doctor --fix` no longer corrupts description-block prose** (spec-doctor 1.9.0, C-17). The v0.12 rewrite used a content-pattern regex over every source line; a `description: |` block scalar mentioning `trust_level: high` in prose would be falsely matched and the doc line stripped. Now uses `yaml.v3 Node.Line` for exact-line deletion. The BETA warning's "Known limitation" claim removed; the BETA prompt itself is retained for v0.13 as soak time on a destructive operation.
- **D2, Unrecognized `status` value diagnostic** (spec-coverage 1.14.0, C-30, AC-35). A `.specter-results.json` entry with `status: "pass"` (typo missing `ed`) previously demoted the AC silently under `--strict` with no signal. `coverage` now emits a stderr warning per unique unrecognized value (`warning: .specter-results.json contains N entries with status="pass", not a recognized status (passed|failed|skipped|errored); treated as not-passed`) and exposes the data as a top-level `invalid_status_warnings` array under `--json`.
- **D3, `coverage --strict --json` exit-code parity** (spec-coverage 1.13.0, C-29, AC-34). Pre-v0.13, JSON mode exited 0 on zero-tolerance violations that text mode exited 2 (non-passed AC) or 3 (approval_gate unset). CI consumers reading `--json` could not gate on it. The JSON branch now runs the same exit checks text mode runs, after emitting the structured document.
- **D4, `internal/migrate/rewrite.go` C-10 → C-11 comment.** One-character documentation fix.

### Security

Three priority findings from the pre-release security audit closed this cycle (artifact at `docs/release-testing/v0.13.0-security.md`):

- **H1, `settings.specs_dir` workspace-scope** (spec-manifest 1.11.0, C-30, AC-46). `ParseManifest` refuses absolute paths, Windows drive-letter form (on every platform), `..` segments, and lexical-clean escapes. Closes the arbitrary-write path where a malicious workspace's `specter.yaml` with `settings.specs_dir: /home/victim` caused `filepath.Walk` and `doctor --fix` to operate outside the workspace.
- **H5, `MaxTestFileBytes` (4 MiB) cap on test files** (spec-check 1.5.0, C-12, AC-20). v0.13's F3 scanner reads every discovered test file via `os.ReadFile` and passes the full string to `go/parser.ParseFile` (Go), regex+state-machine (TS/JS), or regex+indentation (Python). A 4 GiB malicious test file would OOM the process; `go/parser` allocates an AST proportional to file size. The cap is enforced via `os.Stat` BEFORE `os.ReadFile`, so oversized files are never buffered into memory. Skip is per-file (not fatal); stderr warning names the file.
- **M3, `MaxCoverageReportBytes` (16 MiB) cap on `diff coverage` inputs** (spec-diff 2.1.0, C-12, AC-15). v0.13's new `diff coverage` subcommand previously did unbounded `os.ReadFile` followed by `json.Unmarshal`; multi-GiB JSON inputs would OOM CI. Now matches the existing `coverage.MaxResultsFileBytes` defense-in-depth pattern.

Defenses verified intact during the audit: GHA SHA pinning, BETA-gate TTY detection (not EOF-on-empty), pre-push hook SHA validation, manifest 64 KiB + results-file 16 MiB caps, XML DTD rejection, RE2 regex immunity to ReDoS across all 82 regex sites, webview CSP with per-render nonce, execFile (not exec), settings machine-scope, no extension telemetry.

Two HIGH findings remain as v0.14 follow-ups:
- **H3.** VS Code extension does not verify cosign signatures on the downloaded binary (signatures already published; consumer needs `sigstore-js` integration).
- **H4.** VS Code `capabilities.untrustedWorkspaces.supported: "limited"` declared in `package.json` but no code path checks `vscode.workspace.isTrusted` before downloading/executing the binary.

### Pre-release validation

- **Real-world test against 12 open-source repos** (`docs/release-testing/v0.13.0-realworld.md`): 0 crashes, 0 validation errors across 29,973 files / 4,156 generated specs / 32,752 extracted assertions. 5.5× the v0.2.x baseline of 5,434 files.
- **Feature smoke test** (`docs/release-testing/v0.13.0-smoke.md`): 16/16 pass across D1/D2/D3/C2/C4/C5+C6/B/F3/A4 surfaces. Reproducible harness at `scripts/smoketest_v013.sh`.
- **Spec coverage** via `make dogfood-strict`: 15/15 specs at 100% (spec-check 20/20 with the new AC-20, spec-diff 15/15 with AC-15, spec-manifest 45/46, only pre-existing AC-29 uncovered).

### Deferred to v0.14

E1 / E2 / E3, major-version migration PRs (`eslint` 8 → 10 flat-config, `typescript` 5 → 6, `jest` 29 → 30) bundled into v0.14 to keep v0.13 focused. v0.12.1 / v0.13 cumulatively absorbed 28 dependabot bumps; the three majors deserve dedicated revert paths.

---

## v0.12.1 - 2026-05-07

**Theme: release-infra hardening + user-facing docs parity.**

Patch cycle. No new CLI features. The v0.12.0 release surfaced four release-time landmines (cosign bundle format, `release.yml` `branches` filter excluding tag refs, `--new-bundle-format=false` silently ignored, goreleaser template field crash) that cumulatively cost ~1 day of post-tag iteration. v0.12.1 ships the pre-flight gate that catches that class pre-merge, plus brings user-facing docs into parity with v0.10–v0.12 shipped behavior.

### Added

#### Release-pipeline pre-flight gate

New CI workflow at `.github/workflows/release-snapshot.yml`. Triggers on PRs that touch release infrastructure (`release*.yml`, `.goreleaser.yml`, `Makefile`, `go.mod`, `go.sum`) and runs `goreleaser release --snapshot --skip=publish --clean` against the PR head. Catches:

- Goreleaser config crashes (template-field errors, malformed `signs:` / `sboms:` blocks).
- Cosign flag and bundle-format regressions (the cosign step actually executes on same-repo PRs).
- Missing or malformed artifacts (verify-outputs step asserts ≥5 archives, ≥5 SBOMs, and the `dist/checksums.txt.sigstore.json` cosign bundle on same-repo PRs).

Fork-PR handling: cosign keyless OIDC tokens are not issued for fork-PR runs, so fork PRs run with `--skip=sign`. Same-repo PRs run the full snapshot. This catches goreleaser config bugs from any contributor while accepting that cosign-flag changes are verified only on same-repo PRs (which is where signing changes actually land, fork PRs cannot push tags).

All actions SHA-pinned to the same versions as the production `release.yml` for consistency. Concurrency guard cancels superseded runs on the same PR.

### Documentation

#### v0.10–v0.12 user-facing docs parity

Six classes of doc-vs-code mismatches corrected in tracked user docs:

- **Status lifecycle**: `SPEC_SCHEMA_REFERENCE.md` and `FAQ.md` no longer claim "only `approved` specs are enforced by sync." All discovered specs are checked; `settings.warn_on_draft` + `settings.strict` gate release posture.
- **Approval gate**: `SPEC_SCHEMA_REFERENCE.md` now reflects the v0.11.1 enforcement contract, metadata under threshold, demoted under `strictness: zero-tolerance`.
- **CLI catch-up**: `CLI_REFERENCE.md` now documents `check --test`, `coverage --strictness/--quiet`, `init --install-hook`, `init --ai`, `doctor --fix/--dry-run/--yes`, and `ingest --junit/--go-test` glob + repeated-flag support, flags that shipped in v0.10–v0.12 but the docs lagged. Manifest example updated to v0.11+ shape (`schema_version`, nested `system`, `domains`, `settings.coverage`).
- **Test annotation realism for Python**: `GETTING_STARTED.md` teaches the runtime `print('// @spec ...')` form for pytest (function names cannot contain `/` or `:`) and shows the `pytest --junitxml -o junit_logging=all` invocation `ingest` actually requires.
- **Content-agnostic positioning**: README + FAQ frame `.spec.yaml` as a component-contract format covering behavior, data invariants, security, schema, and architecture rules, not API behavior alone.
- **Install snippet correctness**: root README now detects OS+arch and resolves the latest release tag instead of always grabbing `specter_Linux_x86_64.tar.gz`.

VS Code README clarifies `specter.binaryPath` and `specter.version` settings as machine-scoped per the v0.11 hardening; drops the de-listed `Open QuickStart` command row.

#### Reference-doc style discipline

Embedded `specter explain annotation` reference and the public `TEST_ANNOTATION_REFERENCE.md` no longer carry "is planned for a future release" promises. Reference docs state current behavior; planning lives elsewhere.

### Internal

#### Planning surface moved local-only

`BACKLOG.md` and `docs/roadmap/` (added this cycle) become maintainer-local working files. `CHANGELOG.md` (history), `docs/ssrb/` (formal schema decisions), `docs/CLI_REFERENCE.md` and `docs/SPEC_SCHEMA_REFERENCE.md` (reference docs), and `docs/TRIAGE_DISCIPLINE.md` (process) remain public. Forward planning now follows a 1-feature-per-minor cadence through v1.0.0 (the minor number rule applies pre-1.0 only; post-1.0 cadence is reactive).

22 tracked-file references to `BACKLOG.md` scrubbed across `CONTRIBUTING.md`, the embedded `specter explain` reference, three SSRBs, four `internal/` Go files, three `.spec.yaml` files, `cmd/specter/main.go` stderr text, and others. `CONTRIBUTING.md` now points contributors at GitHub's branch list (`gh api repos/Hanalyx/specter/branches`) for finding the active `release/*` branch.

Two stale planning docs deleted: `V0_11_PLAN.md` and `V0_12_PYTHON_FOLLOWUP_PLAN.md` (both explicitly marked themselves as temporary working documents to delete after their cycles shipped).

#### SSRB-101, source-file governance evaluation

Combined evaluation of two competing proposals for "how does Specter know which source files a spec governs", annotation-based (extend `@spec` to source files) and declarative (`governs: [string]` schema field). Status: `NEEDS-DESIGN`. Decision target: end of v0.16 cycle, with field evidence accumulated during v0.13–v0.16.

### Fixed

#### Spec narrative descriptions

`spec-coverage` 1.11.0 (one description), `spec-doctor` C-16/v1.7.0 (two descriptions), `spec-manifest` C-27/v1.7.0 (two descriptions) updated to drop external planning-doc references in favor of inline rationale. No AC or constraint shape changes; no spec version bump.

#### `internal/migrate/rewrite.go` package comment

Comment said "C-10" should say "C-11", the package implements the rewrite-table constraint, not the discovery-fallback one. One-character correction.

#### `doctor --fix` BETA warning text

Stderr text in `cmd/specter/main.go` no longer references an external planning doc. Operators see the same safety-relevant content (known string-literal corruption gap, recommendation to commit before running, `--dry-run` preview path) without an out-of-band pointer.

### Release notes

CLI behavior unchanged from v0.12.0. No new flags, no new commands, no schema changes. The pre-flight workflow runs only on PRs touching release infrastructure (no impact on regular feature/fix PRs). The VS Code extension VSIX is bumped to 0.12.1 for version alignment; no extension behavior changes.

The pre-flight gate's design was specified in BACKLOG before becoming local-only; the workflow file is the canonical artifact. A test PR that intentionally regresses `.goreleaser.yml` confirms the gate fails on bad config.

---

## v0.12.0 - 2026-04-29

**Theme: migration tooling + supply-chain hardening.** v0.12 ships the migration toolchain parked since v0.10 (`doctor --fix`, `schema_version` manifest field, VS Code quick-fix) so projects upgrading from older Specter releases can repair schema drift in-place. Paired with the M-tier security hardening bundle (size caps, webview CSP, SHA-pinned actions, sigstore signing, CycloneDX SBOM) so the supply chain catches up with the feature surface.

### Added

#### `specter doctor --fix`, table-driven rewrite engine (BETA)

Apply known-safe rewrites to spec files that fail parse against the current schema. v0.12 ships one rewrite (`strip-trust-level` for the v0.6.5-removed field) and the table is open for additions. Manifest canonicalization (`add-schema-version`) prepends `schema_version: 1` to a pre-v0.12 `specter.yaml`.

`--fix` is gated as **BETA** because the regex deletion does not yet handle string-literal mentions of the deprecated field. The gate emits a `[BETA]` warning naming the known corruption gap, prompts `Continue? (y/N): ` on stdin, and proceeds only on affirmative input. `--yes` (or `-y`) bypasses for CI; `--dry-run` is exempt (preview mode is read-only). Non-TTY stdin without `--yes` is refused via TTY detection (`os.Stdin.Stat()` character-device check) BEFORE stdin content is read, `echo y | specter doctor --fix` cannot bypass the gate.

The rewrite engine refuses structurally unsafe shapes via yaml.v3 inspection: block scalars, sequences, mapping values, anchored values, multi-line quoted scalars, and folded plain scalars all fall into the `needs-manual-edit` summary block rather than producing corrupted output.

spec-doctor 1.1.0 → 1.8.0 (C-10..C-16, AC-10..AC-29).

#### `specter init` writes `schema_version: 1`

`specter init` (scaffold mode) now emits `schema_version: 1` as the first field in the generated `specter.yaml`, ahead of `system:`. `init --refresh` preserves any existing `schema_version` value byte-for-byte (verified across `1`, `7`, `42`). Activates the schema-stability policy: at v1.0.0 the then-current schema becomes the canonical `schema_version: 1` permanently, and subsequent breaking changes bump the integer with `doctor --fix` migration paths.

spec-manifest 1.8.0 → 1.9.0 (C-27/28, AC-41/42/43).

#### GH #77, language-aware `specter explain`

When `discoverTestFiles` returns at least one `.py` file, `specter explain annotation` emits Python source-comment examples (`# @spec`, `# @ac`) and the autouse-fixture pattern alongside the JS/TS examples. Closes the Python-onboarding friction where users copying `// @spec` examples got "annotation not detected" despite the source comment being syntactically correct for their language.

spec-explain 1.1.0 → 1.2.0 (C-13, AC-11/12/13).

#### GH #80, source-only diagnostic hint under `--strict`

When an annotated AC has source-file `@ac` comments but no matching `.specter-results.json` entry, `coverage --strict` now emits a per-AC stderr hint above the table:

```
hint: my-spec/AC-01 has source annotation in tests/foo.py:13 but no
matching pass in .specter-results.json, did your test runner emit a
runner-visible annotation (Convention A: spec-id/AC-NN in the test
name; Convention B: print '// @spec'/'// @ac' from the test body)?
```

Limited to the first 5 affected pairs to keep CI logs compact. Suppressed by `--quiet`. Surfaced as a top-level `diagnostic_hints` array under `--json`. Closes the GH #80 confusion where Python users with source-only `# @ac` comments saw `--strict` exit non-zero with no signal about the missing runtime channel.

spec-coverage 1.11.0 → 1.12.0 (C-28, AC-31/32/33).

#### VS Code ("Remove deprecated field" quick-fix)

Lightbulb action on `Unknown field 'X'` parse errors offers "Remove deprecated field 'X'" when X is in the known-removed list (currently `trust_level`). The quick-fix performs YAML-shape inspection before rewriting, fields whose value spans multiple lines, lives inside a block scalar, or has unclosed quotes are silently refused (the parse error is still surfaced, just without a fix offer). Pairs with `doctor --fix` for the CLI path.

spec-vscode 1.4.0 → 1.6.0 (C-28/29, AC-51/52/53).

### Fixed

#### GH #93, `doctor` no-manifest discovery alignment

`specter doctor` returned "no specs" when run without `specter.yaml`, while `parse` discovered nested `*.spec.yaml` files recursively. The asymmetry confused first-run users. `doctor`'s no-manifest fallback now matches `parse`'s behavior, recursive discovery from the working directory.

spec-doctor C-10/AC-10/AC-11.

### Security

Supply-chain hardening bundle. None of these change user-facing behavior; all are defense-in-depth for the build/release path.

- **M1, 16 MiB cap on `.specter-results.json`.** Prevents memory exhaustion when a malicious CI runner commits a multi-GB results file. `internal/coverage/results.go` rejects oversized input before `json.Unmarshal` allocates. New `results_test.go` exercises both the rejection and the at-limit acceptance paths.
- **M2, 64 KiB cap on `specter.yaml`.** Same shape for the manifest path, caps a malicious specter.yaml before `yaml.Unmarshal` exposes the parser to billion-laughs / anchor-expansion. New `TestParseManifest_RejectsOversizedInput` enforces.
- **M4, Webview CSP with per-render nonce.** `vscode-extension/src/extension.ts`'s insights webview now serves with `Content-Security-Policy: default-src 'none'; style-src 'unsafe-inline'; script-src 'nonce-${nonce}';` and `localResourceRoots: []`. Nonce is `crypto.randomBytes(16)` per render. `csp.test.ts` enforces six source-level invariants (CSP meta tag presence, default-src 'none', script-src nonce template, inline `<script>` nonce attribute, randomBytes entropy, empty localResourceRoots) so a future regression that drops or weakens the CSP fails CI.
- **M5, GHA SHA-pinning + Dependabot config.** Every `uses:` line in every workflow is pinned to a 40-char SHA with the version comment preserved. `.github/dependabot.yml` resolves both the SHA and the version tag for ongoing maintenance.
- **M6, Sigstore cosign keyless signing + CycloneDX SBOM.** Releases now publish a `checksums.txt.sig` + `.pem` cert pair (verifiable with `cosign verify-blob --certificate-identity-regexp '...release.yml' --certificate-oidc-issuer https://token.actions.githubusercontent.com`) and a `<archive>.sbom.json` in CycloneDX format per release archive. `-trimpath` and reproducible `mod_timestamp` enabled in `.goreleaser.yml`.
- **M7, `release.yml` chained on Pre-Release Test Suite.** Releases trigger via `workflow_run` after the test suite completes successfully. Concurrency guard prevents overlapping releases. `id-token: write` declared for sigstore OIDC. The previously redundant in-release test job is removed.
- **M8, `jest-junit` ^16 → ^17.** Routine dev-dep bump; existing inline reporter config is forward-compatible.

### Process

- **Specter Schema Request Brief (SSRB).** Every schema-change request now gets a written brief documenting the decision and reasoning at `docs/ssrb/SSRB-NNN.md`. Backfilled briefs for the four post-v0.11 closures (GH #97/#98/#99/#100). Triage discipline (universality test, schema conservatism) extracted from internal CLAUDE.md to `docs/TRIAGE_DISCIPLINE.md`.

### Internal

- `internal/migrate/rewrite.go`, table-driven rewrite engine with yaml-aware safety predicates (`canSafelyStripTrustLevel`, `valueOccupiesOneSourceLine`, multi-doc iteration via `yaml.Decoder`).
- `cmd/specter/doctor_fix_test.go` + `init_schema_version_test.go` + `migrate/rewrite_test.go`, comprehensive test coverage for the new rewrite paths.
- `vscode-extension/src/quickFix.ts`, pure runtime-free helpers for the quick-fix YAML-shape inspection (16 chomp/indent variants tested).
- Spec/test parity tightening surfaced by the v0.12 review: AC-16 calls `ParseManifest`, AC-31 enforces `hintIdx < tableIdx` ordering, AC-43 parameterizes over `(1, 7, 42)` to assert byte-equality of the schema_version line.

### Behavior changes

None for greenfield projects on v0.11.x. Pre-v0.12 projects without `schema_version` in their `specter.yaml`: `doctor --fix` will offer the `add-schema-version` manifest canonicalization (gated behind the BETA prompt). The default value of `schema_version` is `1`, `ParseManifest` defaults to 1 when the field is absent, so v0.11 manifests parse cleanly under v0.12.

---

## v0.11.1 - 2026-04-26

**Theme: post-v0.11.0 hotfix.** Two bugs reported within hours of v0.11.0 shipping; both fixed.

### Fixed

#### GH #94, `strictness=zero-tolerance` + `approval_gate` report demotion

v0.11.0 fired exit code 3 when an AC carried `approval_gate: true` with unset `approval_date` under zero-tolerance, but the report cell continued to show the AC as PASS. Reporter expected the report to also reflect the demotion. v0.11.1 demotes such ACs in the report (moves them from `CoveredACs` to `UncoveredACs`, recomputes per-entry `CoveragePct` + `PassesThreshold`, recomputes `Summary.Passing` / `Summary.Failing`). Threshold mode unchanged, `approval_gate` stays metadata there per spec contract.

**Behavior change for `strictness: zero-tolerance` only:** a spec with an `approval_gate: true` AC and unset `approval_date` now shows as `NONE / uncovered` in the report (was `PASS` in v0.11.0). Exit code 3 unchanged.

#### GH #95, `check --test` false positive on multi-`@spec` test files

Test files declaring two `@spec` headers at the top got the second header as the parent context for following `@ac` lines. An `@ac` legitimately in the FIRST declared spec was flagged `unknown_ac_ref`. Fix: each `@ac` is now validated against the union of declared specs in the file. Cross-cutting tests that bridge two specs work as expected.

### Internal

- `cmd/specter/main.go`: new `demoteApprovalGateViolations` post-processor.
- `internal/checker/test_annotations.go`: `scanFileAnnotations` tracks `declaredSpecs` (slice + dedupe set) instead of single `currentSpec`.
- 5 new regression tests across `cmd/specter/coverage_strictness_test.go` and `internal/checker/test_annotations_test.go`.

### No spec changes

Spec contracts unchanged from v0.11.0; the v0.11.1 fix aligns the implementation with the contracts already declared (spec-coverage AC-29 always implied report demotion, even though the explicit AC text only mentioned exit code).

---

## v0.11.0 - 2026-04-26

**Theme: AI loop discipline + adoption hardening.**

Five new features close order-of-operations gaps; four GH issues from real adopter friction are fixed (#75, #76, #78, #79 cheap fix). Full walkthrough in `docs/explainer/v0.11-ai-loop-discipline.md`.

### Added

#### `specter explain`, three new read-only surfaces

Stdout-only. File writes are scoped to `init --ai <tool>` (below).

- `specter explain annotation`, prints the test-annotation reference (Convention A title form, Convention B runtime-log form, source-comment annotations that pair with either).
- `specter explain schema`, prints the full schema field reference. Walks JSON `$ref` into `$defs` so nested fields under `spec.acceptance_criteria.items.*` and `spec.constraints.items.*` resolve.
- `specter explain schema <field-path>`, prints single-field detail (type, default, enum, description). Returns non-zero with a `did you mean?` suggestion within Levenshtein 3 on unknown paths.
- `specter explain <spec-id>` (no AC suffix), now renders a spec card: tier, coverage %, per-AC test files. Previously showed only COVERED/UNCOVERED labels.

Spec: `spec-explain` 1.0.0 → 1.1.0 (C-09..C-12, AC-07..AC-10).

#### `specter check --test` (`-t`), test-annotation cross-reference

Opt-in flag. Scans test files for `@spec` / `@ac` source comments and emits diagnostics for references that don't resolve against parsed specs. Three diagnostic kinds:

- `unknown_spec_ref`, `// @spec foo` where no spec with that id exists.
- `unknown_ac_ref`, `// @spec real-spec` + `// @ac AC-99` where the named spec doesn't declare that AC.
- `malformed_ac_id`, IDs failing `^AC-\d{2,}$` (`AC-1` not zero-padded, `ac-01` wrong case, `AC-1A` suffixed).

Skips lines inside multi-line string literals (TS template strings, Python triple-quoted strings). Cascade rule: when `@spec` is unknown, child `@ac` lines are not separately checked. `specter sync --strict` (and `settings.strict: true`) routes the check through.

Spec: `spec-check` 1.1.0 → 1.2.0 (C-09, AC-09..AC-12).

#### `specter init --install-hook`, git pre-push hook

Writes `.git/hooks/pre-push` (mode 0755) that blocks pushes whose diff changes implementation files but adds or updates no `@spec` / `@ac` annotations. Hook delegates to a hidden `specter pre-push-check` subcommand that reads git's pre-push stdin format, runs `git diff` per ref, and exits non-zero on impl-only diffs.

- Doc / spec / test changes always pass.
- Diffs touching impl AND adding an annotation delta in any test file pass.
- New branches without `origin/HEAD` merge-base are skipped (no "before" to compare against).
- `git push --no-verify` bypasses (git's behavior, not Specter's).

Hook script wrapped in shell-comment fenced markers (`# specter:begin v1` / `# specter:end`). Re-runs replace only the fenced region.

Spec: `spec-manifest` C-22, AC-27..AC-29.

#### `specter init --ai <tool>`, per-tool AI instruction file

Five tools, one command per tool:

| `--ai <tool>` | Target file |
|---|---|
| `claude` | `CLAUDE.md` |
| `codex` | `AGENTS.md` |
| `cursor` | `.cursor/rules/specter.md` (creates parent dir) |
| `copilot` | `.github/copilot-instructions.md` (capped at 4096 bytes) |
| `gemini` | `GEMINI.md` |

Body wrapped in `<!-- specter:begin v1 -->` / `<!-- specter:end -->` markers. Re-runs replace only the fenced region; out-of-fence content preserved byte-for-byte.

Body teaches the AI to (1) read the spec before writing code, (2) use Convention A annotations with good/bad examples, (3) run `make dogfood-strict` before declaring work done, (4) call `specter explain` for spec content on demand.

`--ai claude` checks for an existing `AGENTS.md` and writes `@AGENTS.md` import directive instead of inlining the body, avoiding duplication.

Spec: `spec-manifest` C-23, AC-30..AC-36.

#### `settings.strictness`, three-level coverage gate

```yaml
settings:
  strictness: threshold     # annotation | threshold (default) | zero-tolerance
```

| Level | Behavior |
|---|---|
| `annotation` | Pre-v0.10 behavior. `coverage --strict` rejected as incoherent. |
| `threshold` (default) | v0.10.x `--strict` behavior. Tier threshold applies after demotion. |
| `zero-tolerance` | Any non-passed annotated AC exits 2. `approval_gate: true` with unset `approval_date` exits 3 (distinct). |

Override per invocation with `--strictness <level>`. CLI flag and manifest field validated against the same enum; typos at either layer error with valid values listed.

Spec: `spec-manifest` C-24, AC-37..AC-38; `spec-coverage` C-24..C-26, AC-27..AC-29.

#### `settings.tests_glob`, default test-discovery pattern

```yaml
settings:
  tests_glob: "tests/**/*.py"           # string form
  # OR
  tests_glob:                           # list form
    - "backend/**/*_test.go"
    - "frontend/**/*.test.ts"
```

Used when `--tests` is unset. Supports `**` (recursive). List form unions matches.

Spec: `spec-manifest` C-25, AC-39. Closes GH #78.

### Fixed

#### GH #75, silent 0% on empty test discovery (under `--strict`)

`specter coverage --strict` no longer falls through to `filepath.Walk(".")` when the configured glob matches zero files. Instead, it warns above the coverage table:

```
warn: no test files contained @spec/@ac annotations, coverage will report 0% for every spec
      set settings.tests_glob in specter.yaml or pass --tests <glob>
```

Under `strictness: zero-tolerance`, the warning escalates to a hard error.

Spec: `spec-coverage` C-27, AC-30.

#### GH #76, `specter.yaml` settings block silently accepted unknown keys

`ParseManifest` now errors on unknown top-level and `settings:` keys with did-you-mean suggestions (Levenshtein ≤ 3) and the full list of valid keys. Existing manifests with typo'd keys will start failing on parse, fix the typo or remove the field.

Spec: `spec-manifest` C-26, AC-40.

#### GH #79 (cheap fix), ingest body regex accepts `#` and `*`

`specter ingest`'s body-text annotation extractor (used to scan JUnit `<system-out>`) previously accepted `//` only. Now accepts `//`, `#`, `*`, the same three markers the source-file scanner already accepts. Cross-language Convention B output flows through ingest without language-specific kludges.

Pytest users can `print("# @spec my-spec")` from inside a test and ingest extracts identically to a Go test's `t.Log("// @spec my-spec")`.

The bigger fix (a `pytest-specter` plugin) is tracked for a follow-up.

Spec: `spec-ingest` 1.2.0 → 1.3.0 (C-12, AC-12).

### Security

A pre-release security review identified hardening opportunities across the VS Code extension, the CLI, and the build. All addressed in v0.11.0:

- **VS Code extension.** `specter.binaryPath` and `specter.version` are now declared `"scope": "machine"`, so workspace-level overrides are ignored. `specter.version` is additionally validated against strict semver (`^\d+\.\d+\.\d+(?:-[A-Za-z0-9.-]+)?$`) before being interpolated into download URLs. `package.json` declares `capabilities.untrustedWorkspaces` with `supported: "limited"`. The "View Diff" terminal command refuses paths containing shell metacharacters before reaching `terminal.sendText`. The `which` shim switched from `execSync` template strings to `execFileSync` array form.
- **CLI, pre-push hook** (new in v0.11.0): `ParsePushSpecs` validates `local_sha` and `remote_sha` against git's canonical 40-char hex form. `init --install-hook` uses `os.Lstat` and refuses to write through a `.git` symlink or worktree pointer file.
- **Build.** `go.mod` directive bumped from `1.25.8` to `1.25.9`, picking up five stdlib advisories (TLS, x509, archive/tar, html/template).

No CVEs were assigned; the findings were caught pre-release. The disclosure note in `docs/explainer/v0.11-ai-loop-discipline.md` covers the threat model and mitigations.

### Changed

- `loadManifest()` (internal) now returns an error when an existing `specter.yaml` fails to parse, rather than silently falling back to defaults. Library helpers (`noSpecsMessage`, `discoverSpecs`) tolerate missing manifests; RunE handlers fail-fast on invalid ones. Combined with the unknown-key rejection above, every typo in `specter.yaml` now surfaces at parse time.
- `discoverTestFiles` no longer falls through to walking `.` when an explicit glob matches zero files. The empty result is surfaced (and warned about) instead of hidden behind a noisy walk.
- `specter coverage --strict` exit codes: 0 (pass), 2 (strictness violation under zero-tolerance), 3 (approval-gate violation under zero-tolerance), errSilent (tier-threshold failure under threshold mode).

### Internal

- New package `internal/explain`, pure functions for schema walking and annotation reference rendering.
- New `internal/manifest/string_or_list.go`, custom `UnmarshalYAML` accepting scalar or sequence.
- New `internal/manifest/fenced.go`, `ReplaceFencedRegion` helper for idempotent file regions, used by both `init --install-hook` and `init --ai <tool>`.
- New `internal/manifest/{hook,ai_templates,prepush}.go`, pure logic for hook script, instruction templates, and pre-push diff classification.
- New `cmd/specter/glob.go`, `**`-aware glob matcher (no new dependency); used by `discoverTestFiles` when an explicit glob is provided.
- `internal/parser.SchemaBytes()` exposes the embedded JSON schema for consumers that need to walk it.

### Spec versions

| Spec | v0.10.2 | v0.11.0 |
|---|---|---|
| spec-explain | 1.0.0 | 1.1.0 |
| spec-check | 1.1.0 | 1.2.0 |
| spec-ingest | 1.2.0 | 1.3.0 |
| spec-manifest | 1.6.0 | 1.8.0 |
| spec-coverage | 1.10.0 | 1.11.0 |

### Migration

Most projects: drop-in. `settings.strictness` defaults to `threshold` (matches v0.10.x `--strict`); `tests_glob` is opt-in.

Projects with typos in `specter.yaml`: the parse error will surface on first invocation. Fix the offending key (the error names the closest valid key).

Python projects using pytest with `# @spec` source comments: `coverage` already worked via the source-file scanner. `coverage --strict` now also works if you wire the autouse-fixture pattern in `conftest.py` (documented in `docs/explainer/v0.11-ai-loop-discipline.md`).

---

## v0.10.2 - 2026-04-23

**Theme: docs/code parity fixes from jwtms Wave 0/1 integration.**

Two bugs surfaced during jwtms `--strict` rollout. Both are small; they ship together.

### Fixed

#### `specter ingest --junit` and `--go-test` accept globs and repeated flags

The v0.10.0 CHANGELOG claimed `--junit <path>` supports globs. The code used `os.ReadFile` on a single path with `StringVar`, so:

- `specter ingest --junit 'test-results/*.xml'` failed with `open test-results/*.xml: no such file or directory`.
- `specter ingest --junit a.xml --junit b.xml` silently overwrote, only the last file's results made it into the output.

v0.10.2 implements the documented behavior:

- Paths containing `*`, `?`, or `[...]` are expanded via `filepath.Glob`.
- `--junit` and `--go-test` flags may be repeated; all specified files are read.
- Results from all files merge into one output via the existing worst-status-wins rule.
- A glob matching zero files is now a hard error (`--junit "no-such-*.xml": no files matched`) rather than a silent empty output.

Single-invocation CI patterns now work as documented:

```
specter ingest --junit 'test-results/*.xml' --output .specter-results.json
specter ingest --junit unit.xml --junit integration.xml
specter ingest --go-test 'go-*.json'
```

spec-ingest 1.1.0 → **1.2.0** (+C-11/AC-11 covering multi-file input).

#### `approval_gate` documentation matches the schema

`docs/SPEC_SCHEMA_REFERENCE.md` claimed `specter coverage` demotes ACs with `approval_gate: true && approval_date == null`. The embedded JSON schema (the authoritative field definition) and the code both said the opposite, Specter does not enforce approval semantics; teams wire their own PR/CI gates. The human doc was the outlier.

v0.10.2 updates the human doc to match:

- `approval_gate` is metadata. `specter coverage` counts the AC as covered when a matching `@ac` annotation exists, regardless of `approval_gate` or `approval_date`.
- Teams wire enforcement into their own gates (example: pre-push hook rejecting diffs where any AC has `approval_gate: true && approval_date == null`).
- `approval_date` is metadata; Specter validates the ISO-8601 format at parse time but does not read the field at runtime.

No code or schema changes. The doc now states what the code actually does.

### Spec bumps

- `spec-ingest`: 1.1.0 → **1.2.0** (+C-11/AC-11 multi-file input).

### Release notes

No CLI behavior regressions from v0.10.1. `specter ingest`'s command surface gains documented behavior it was always supposed to have; no caller that worked under v0.10.1 breaks. VS Code extension runtime unchanged; bumped to 0.10.2 for version alignment.

---

## v0.10.1 - 2026-04-23

**Theme: Fix the docs that taught the wrong convention for `--strict`.**

v0.10.0 shipped `specter coverage --strict`, but every foundational guide still showed the v0.9-era source-only annotation form. Source comments (`// @spec` / `// @ac` above a test function) reach `specter coverage` but are invisible to `specter ingest`, so `--strict` demoted every test that only had source comments. A developer following the official guide wrote tests that demoted with no document to diagnose why. jwtms hit this on first `--strict` run. This patch fixes the foundation.

### Added

#### `docs/TEST_ANNOTATION_REFERENCE.md`

- Authoritative one-page reference for test annotations. The counterpart to `SPEC_SCHEMA_REFERENCE.md`.
- Two-channel rule (source comments count, runner-visible pair verifies).
- The extraction regex verbatim from `internal/ingest/annotations.go`.
- Per-runner sections: Go (`t.Run` subtests), TypeScript (jest/vitest with JUnit reporter), Python (known Convention A gap, Convention B as today's workaround), runtime-log form for any language.
- Parameterized tests per runner.
- Migration recipe from v0.9-style source-only, with file-atomic discipline.
- Common mistakes table (`AC-1` vs `AC-01`, `_` vs `/`, multi-AC tests).
- Troubleshooting keyed by symptom.

### Changed

- `docs/AI_PROMPTS.md` §3 (Spec → Tests), teaches both source comments and runner-visible annotations. AI prompt block now asks for `[spec-id/AC-NN]` in test titles.
- `docs/GETTING_STARTED.md` Phase 4, same update. TypeScript/Python/Go examples updated. Python encodes the pair in the function name; Go uses `t.Run` subtests.
- `docs/CLI_REFERENCE.md` coverage `--strict` section, adds the two-channel rule and the runner-visible format rules.
- `vscode-extension/walkthrough/step3.md`, onboarding walkthrough updated.
- All four docs cross-link into `TEST_ANNOTATION_REFERENCE.md` rather than duplicating the rules.

### No code changes

CLI and extension runtime unchanged from v0.10.0. This is a docs release, the version bump exists to mark "v0.10.0 shipped with misleading guidance, v0.10.1 corrects it." Extension version bumped from 0.10.0 to 0.10.1 to match.

---

## v0.10.0 - 2026-04-22

**Theme: CI-gated coverage, test outcome is mechanical.**

v0.9.x made test existence mechanical (`coverage` counts annotated ACs). v0.10 makes test outcome mechanical: `coverage --strict` demotes any annotated AC whose test did not pass. See `docs/explainer/v0.10-ci-gated-coverage.md` for the design rationale.

### Added

#### `specter ingest` (new command)

- Converts test runner output into `.specter-results.json`, the canonical results file `coverage --strict` reads.
- Flags: `--junit <path>` (JUnit XML, glob supported), `--go-test <path>` (`go test -json` output), `--output <path>` (defaults to `.specter-results.json`).
- Flavor-specific parsing is isolated here; adding a new runner is a change to `ingest` only. `coverage --strict` stays runner-agnostic.
- Reads the `(spec_id, ac_id)` pair from runner-visible surfaces, subtest names (`t.Run("spec-foo/AC-03 ...", ...)`) or runtime logs (`t.Log("// @spec ...")` / `t.Log("// @ac ...")`). Source-comment annotations are invisible to `ingest` by design.

#### `specter coverage --strict`

- New flag. When passed, every annotated AC must have a `status: passed` entry in `.specter-results.json`. Anything else (`failed`, `skipped`, `errored`, or no entry) demotes the AC to uncovered.
- Demotion applies to **all tiers**, not only Tier 1.
- Missing or empty `.specter-results.json` is a hard error: `--strict requires .specter-results.json, run 'specter ingest' first`. Fails closed so the flag cannot silently degrade to annotation-only behavior.

#### `.specter-results.json` status enum

- Adds `status` field: `passed` | `failed` | `skipped` | `errored`.
- `errored` is distinct from `failed`, it means the framework itself failed (setup panic, compile error) rather than an assertion.
- Worst-status-wins when the same `(spec_id, ac_id)` is observed across multiple tests: `errored > failed > skipped > passed`.
- The boolean `passed` field is retained for pre-1.9.0 consumers; no forced migration.

#### VS Code extension: CLI auto-download defaults to matching version

- `specter.version` config default changed from `"latest"` to `""` (empty). With the empty default, `downloadBinary` reads `ctx.extension.packageJSON.version` and fetches the matching CLI, a v0.10.0 VSIX always pulls v0.10.0 CLI. `"latest"` remains available as an explicit opt-in; pinned semvers (e.g. `"0.9.2"`) still work as before.
- Why: the GoReleaser workflow creates a GitHub Release on tag push, so the v0.10.0 CLI archive was live on `/releases/latest` before any v0.10.0 extension shipped to the Marketplace. Any v0.9.x extension with `autoDownload: true` then pulled v0.10.0 CLI via the old `"latest"` default, producing split-brain installs (v0.9.2 extension + v0.10.0 CLI). Pinning to the extension's own version closes the gap.

#### Adoption affordances: empty-results warning, `--scope`, `--verbose`

Three diagnostic/staged-adoption features found during v0.10.0 shake-down on jwtms. Without them, `--strict` is technically functional but operationally unusable on a workspace that hasn't migrated every test to runner-visible annotations.

- **`specter coverage --strict` empty-results warning.** When `.specter-results.json` parses cleanly but contains zero entries, the command now emits a stderr warning BEFORE the demotion report: *"no (spec_id, ac_id) pairs were extracted from test output, tests likely don't carry runner-visible annotations"* with a pointer to `docs/explainer/v0.10-ci-gated-coverage.md` (Conventions A and B). Prior behavior silently demoted 100% of annotated ACs with no clue why. (Note: missing file, as opposed to empty file, still errors per the existing AC-20 contract.)
- **`specter coverage --strict --scope <domain>`.** Narrows `--strict`'s demand set to specs listed under the named domain in `specter.yaml`. Specs outside the domain fall back to v0.9 boolean-passed logic (annotation alone counts for tier 2/3). Enables staged adoption: enforce `--strict` on one domain per wave instead of rewriting every annotated test before CI can pass. `--scope` without `--strict` fails fast. Combines with `--tests` as AND.
- **`specter ingest` default summary + `--verbose`.** Every run now emits to stderr: *"Scanned N test cases; extracted M (spec_id, ac_id) pairs; dropped K with no runner-visible annotation."* Replaces the terse `Wrote N result entries`. `--verbose` adds a per-case drop reason line for each skipped testcase, off by default to keep CI logs compact.

### Spec bumps

- `spec-coverage`: 1.8.0 → **1.10.0** (+C-19/AC-19 strict demotion all tiers; +C-20/AC-20 missing-results error; +C-21/AC-21/AC-22 status enum w/ back-compat; +C-22/AC-23 empty-results warning; +C-23/AC-24/AC-25/AC-26 `--scope` domain flag)
- `spec-ingest`: new spec at **1.1.0** (17 ACs covering JUnit/go-test parsing, status derivation, worst-status-wins, output contract; + C-09/AC-09 default scan summary; + C-10/AC-10 `--verbose` per-case drops)
- `spec-vscode`: 1.3.0 → **1.4.0** (+C-27/AC-50 covering the version-pinning default)

### Out of scope for v0.10

- Flake handling (planned: `status: flaky` + `--deny-flaky` in v0.11).
- Source-file tracking under `--strict`.
- VS Code red-dot rendering for failed annotated ACs (fast-follow, not this cut).

---

## v0.9.2 - 2026-04-20

**Theme: UX polish from jwtms migration testing.**

Two items surfaced when running v0.9.1 against the fully-migrated jwtms workspace (249 specs). Both are quality-of-life fixes; no security or correctness issues.

### Added

#### `specter coverage` visual redesign

- **Summary header** above the table:
  ```
  Spec Coverage Report, 249 specs · 97.2% avg coverage
    Tier 1: 32/34 passing (94%)
    Tier 2: 168/192 passing (88%)
    Tier 3: 11/23 passing (48%)
  ```
  Gives one-glance visibility into the overall shape before scanning the table. Tiers with zero specs are omitted.
- **Worst-first sort** in the default table: failing (below threshold) → partial (below 100% but passing threshold) → 100% covered. Within each bucket, tier descending (T1 > T2 > T3) so higher-risk work surfaces first.
- **`--failing` flag** filters the table to entries below 100% coverage. Summary header still reflects the full report. When every spec is at 100%, emits a single-line confirmation (`All N specs at 100% coverage.`) instead of an empty table.
- **Long spec ID truncation**: IDs over 40 characters are truncated with a trailing ellipsis (`…`) so the Tier column stays aligned. `--json` output is unaffected, it emits the full spec_id.

#### `specter init --refresh` for non-greenfield workspaces

- **`--refresh` flag**: updates only `domains.default.specs` in an existing `specter.yaml`. Preserves every other field, `settings`, `registry`, tier overrides, system metadata, and any custom domains the operator declared.
- **Smart diff**: specs on disk that are claimed by a non-default domain stay in that domain (aren't duplicated into `default`). Specs that used to be in `default.specs` but are no longer on disk are removed.
- **Summary line**: `updated specter.yaml: +A added, -B removed`.
- **`--dry-run` variant**: `specter init --refresh --dry-run` prints the proposed diff without writing the file. Matches `git add -p` / `terraform plan` discipline.
- **`--refresh` and `--force` mutually exclusive**: `--force` rewrites everything; `--refresh` preserves everything except `domains.default.specs`. Attempting both exits non-zero with a clear message.

### Spec bumps

- `spec-coverage`: 1.7.0 → **1.8.0** (+C-15/AC-15 sort, +C-16/AC-16 summary header, +C-17/AC-17 --failing, +C-18/AC-18 truncation)
- `spec-manifest`: 1.5.0 → **1.6.0** (+C-17/AC-23 through +C-21/AC-26 covering --refresh, --dry-run, custom domains, removed specs, flag conflict)

14 specs dogfood at 100% AC coverage. All Go + TS tests pass. No security changes.

---

## v0.9.1 - 2026-04-19

**Theme: post-ship audit fixes.**

Derived from `research/SPECTER_AUDIT_2026-04-19.md`. Five parallel audit agents reviewed the v0.9.0 codebase; findings were verified against live code before triage. This release ships the CRITICAL + BLOCKER + HIGH items; MEDIUM and LOW items are queued for v0.10.

### Fixed (CRITICAL)

- **Binary-download checksum verification is now mandatory.** Prior behavior: if `checksums.txt` was unreachable (404, timeout, MITM block), the extension silently fell back to installing the unverified binary. A MITM attacker with the ability to selectively block `checksums.txt` could deliver a tampered archive. Now: missing checksums file, missing entry for the specific archive, or hash mismatch all produce a modal error and refuse installation.

### Fixed (BLOCKER)

- **`specter.runReverse` is now registered.** The command was declared in `package.json` (including as the first step of the onboarding walkthrough) but had no handler in `extension.ts`. Invoking it produced "command not found." The handler opens the integrated terminal with `specter reverse` prefilled so the user can pick a source directory.
- **`specter.openQuickStart` orphan declaration removed.** Declared in `package.json` with no handler and no user-facing invocation. Removing the declaration is the honest move until an actual QuickStart walkthrough is designed.
- **Package.json ↔ extension.ts command parity is now CI-enforced.** A new `commands.test.ts` reads both sources and asserts set equality (minus `specter._`-prefixed internal commands, by convention). Prevents the declared-but-unregistered class that shipped three times in v0.9.0 (`specter.revealInTree`, `specter.runReverse`, `specter.openQuickStart`).

### Fixed (HIGH)

- **Fresh-install UX on new machines.** Extension activation now resolves the CLI binary (with auto-download, subject to `specter.autoDownload`) even when the current workspace contains no `.spec.yaml` files and no `specter.yaml`. Users who install the extension on a new machine and open a folder that isn't yet a Specter project can now invoke `specter.runReverse` and other commands without first having to manually trigger a download via the command palette.
- **Walkthrough reachable.** The `shouldShowWalkthrough` condition (no specs, no manifest) was mutually exclusive with the `shouldActivate` early-return that preceded it (has specs or manifest). The onboarding walkthrough that fires for empty workspaces could never run. Moved the check before the early-return.
- **`driftDecorationType` disposed on reload.** Created via `vscode.window.createTextEditorDecorationType` but never pushed to `ctx.subscriptions`; leaked across every Developer: Reload Window cycle. Now correctly disposed.
- **On-type parse errors and drift-scan failures route to the Output channel.** Three previously-silent `catch` sites (`catch { /* ignore parse failures */ }` and two `scanForDrift(...).catch(() => {})`) now log a timestamped entry to the Specter Output channel. Same discipline applied across v0.9.0 for coverage failures; caught these stragglers in the audit.
- **Nil slices in `CoverageReport` now marshal as `[]`, not `null`.** Go's zero-valued `[]string` previously marshalled to `null`, but TypeScript consumers declared `string[]` (non-nullable). Latent runtime-crash class for any future code trusting the type. Now consistent: fields without `omitempty` emit `[]`; fields with `omitempty` are absent.
- **`specter.insertAnnotation` renamed to `specter._insertAnnotation`.** VS Code community convention: internal commands (invoked programmatically from CodeActions / CodeLenses, never from the palette) use the `_` prefix and are exempt from the package.json declaration requirement.

### Spec bumps

- `spec-vscode`: 1.2.0 → **1.3.0**, adds C-22 through C-26 (parity, disposables, activation, checksum, error surfacing) and AC-41 through AC-49.
- `spec-coverage`: 1.6.0 → **1.7.0**, adds C-14 / AC-14 (empty array emits `[]`, never `null`).

All 14 specs dogfood at 100% AC coverage. 209 TypeScript tests pass. All Go tests pass under Go 1.25.8 + golangci-lint v2.6.2.

### Deferred to v0.10

From the audit's MEDIUM tier: HTTPS-redirect validation in `httpsGet`, cache-directory permission hardening (`mode: 0o700`), subprocess `maxBuffer` caps, tar-slip defenses via `node-tar`, YAML-bomb anchor limits, snake/camel conversion for `check --json` and `parse --json`, TOCTOU race on cache-path `exists()` check.

---

## v0.9.0 - 2026-04-19

**Theme: coherent failure-handling and intelligent diagnosis.**

When specs fail to parse, every seam of the tool used to lie in a different way: the coverage command swallowed JSON output, the VS Code sidebar pointed at `specter init` (wrong state), the Insights panel claimed "All specs passing ✓" on top of 17 broken files, and `specter doctor` printed 20 identical error lines that together named a schema mismatch nobody could see. v0.9.0 fixes the whole pipeline end-to-end. <!-- doc-style: allow --><!-- quotes the literal string vscode-extension/src/insights.ts renders -->

The trigger was a real workspace: `kensa-go` specs were written against the pre-v0.6.5 schema, and every tool in the suite disagreed about what that meant.

### Breaking changes

- **`specter coverage --json` now always emits a CoverageReport**, including when specs fail to parse. Exit code (not the presence/absence of JSON) signals pass/fail. Previous behavior: no JSON on parse error, tools had no structured data to work with. Any programmatic consumer that relied on "no JSON = failure" needs to check `exit_code` instead.

### Added

#### CLI (`cmd/specter`, `internal/coverage`)

- **`parse_errors` field** on `CoverageReport`, per-file schema violations (file, path, type, message, line, column).
- **`parse_error_patterns` field.** Errors grouped by `(type, path)` sorted by count descending. Enables one-sentence drift diagnosis: "20 specs: missing `objective` at `spec.objective`" instead of 20 individual messages.
- **`spec_candidates_count` field.** Count of `.spec.yaml` files on disk before any parse was attempted. Distinguishes "no specs exist" from "specs exist but drift."
- **`spec_file` field** on each entry, path to the source `.spec.yaml`. Populated by the CLI from discovery; previously not exposed.
- **`specter doctor` pattern analysis.** When the parse check fails, doctor prints a `Pattern analysis:` block that names schema version drift explicitly when every discovered spec hit the same error shape. Heterogeneous errors get a top-N list with counts.
- **`specter init` discovers existing specs.** Scans `specs/`, populates `domains.default.specs` from parseable spec IDs, prints a warning with pattern analysis for any that fail. Always emits a `domains:` section with a placeholder default domain when empty (fixes a silent-exclusion footgun where an empty domains map caused `specter sync` to ignore every later spec).

#### VS Code extension

- **Parse errors populate the Problems panel.** Each failing spec appears as a clickable `vscode.Diagnostic` entry at the reported line/column, prefixed with the error type (e.g. `[required] field is missing (at spec.objective)`).
- **Mixed-render Coverage sidebar.** Passing specs and a "Failed to parse" group render in the same tree. Each failing file is a clickable leaf that opens the file at the reported line. Previously the sidebar was all-or-nothing: tree OR error banner.
- **Click-to-open on tree nodes.** Spec nodes open their `.spec.yaml`, test-file leaves open the test file, failing spec leaves open the broken spec. Relative paths from the CLI are resolved against the workspace root.
- **Honest Insights panel.** Renders a `Parse failures` section listing each broken file with its error, alongside the normal `Coverage gaps` section. Header reflects the true mixed state ("17 parse error(s), 4 spec(s) parsing cleanly"). The "All specs passing ✓" headline now appears only when it's literally true. <!-- doc-style: allow --><!-- quotes the literal string vscode-extension/src/insights.ts renders -->
- **Clickable file-path headers** in Insights parse-error cards, webview posts an `{openFile, line}` message to the extension host, which opens the file.
- **`specter.revealInTree` command wired end-to-end.** Takes the active editor's file and reveals the matching node in the Coverage sidebar. Previously declared in `package.json` but never registered, surfacing as "command 'specter.revealInTree' not found."
- **Honest `specter.runSync` completion toast.** Info-level success vs warning-level "finished with errors in N folder(s)" with a "Show Output" button.
- **`@ac` hover populates covering files** from the live CoverageReport instead of always rendering as "uncovered" (latent UX regression).
- **Annotation extractor respects multi-line string literals.** `// @spec` inside a TypeScript template literal, Go raw string, or Python triple-quoted string is no longer treated as a real annotation.
- **Sidebar message names schema drift** when the pattern signature is unambiguous ("Every one of N .spec.yaml files hit the same failure: **required** at `spec.objective`").

### Fixed

- **Latent runtime bug: `entry.specID` was always undefined at runtime.** The VS Code types declared camelCase (`specID`, `coveragePct`, `parseErrors`) but the CLI emits snake_case JSON. A new `snakeToCamelCoverage` converter in the client layer handles the mapping; every downstream consumer now sees the shape its types promise.
- **Defensive guards against null arrays.** Go's `omitempty` emits `null` for empty slices, so `entry.coveredACs` could be `null` at runtime. Hardened every site that iterates entries/ACs/test files/parseErrors.
- **Insights panel crashed with `entries is not iterable`** when parses failed (`entries` was `null`).
- **Template-literal annotation bleed.** A `// @spec foo` mentioned inside a template literal (typical test-fixture content) no longer registers as a real annotation.
- **Annotation regex anchored to line start.** A prose comment that happened to quote `// @spec other-spec` no longer hijacked the surrounding `currentSpecID`. Caught when spec-coverage's own regression tests described string-literal handling.

### Spec bumps

- `spec-coverage`: 1.4.0 → **1.6.0** (C-10/AC-10 always-emit contract; C-11/AC-11 string-literal safety; C-12/AC-12 `spec_candidates_count`; C-13/AC-13 `parse_error_patterns`)
- `spec-doctor`: 1.0.0 → **1.1.0** (C-09/AC-09 pattern analysis + drift diagnosis)
- `spec-manifest`: 1.4.0 → **1.5.0** (C-16/AC-22 ScaffoldManifest always emits `domains:` section)
- `spec-vscode`: 1.1.0 → **1.2.0** (AC-29 rewritten; AC-30 no-specs-yet; AC-31 honest runSync toast; AC-32 hover populates coveredByFiles; AC-33 click-to-open; AC-34 Problems-panel plumbing; AC-35 drift diagnosis in sidebar; AC-36 mixed-render tree; AC-37 honest Insights; AC-38 revealInTree; AC-39 clickable Insights file headers)

All 14 specs dogfood at 100% AC coverage. 192 TypeScript tests pass. All Go tests pass under Go 1.25.8 + golangci-lint v2.6.2.

---

## v0.8.3 - 2026-04-18

### Fixed

- **`specter resolve --dot` and `specter resolve --mermaid` polluted stdout with a plain-English footer** (`No dependency issues found.`) after the structured output block. Piping to `dot -Tpng` or Mermaid renderers failed to parse. Fix: suppress the footer when `--dot`, `--mermaid`, or `--json` is set, the successful exit code already signals the no-issues status. Two regression tests added.

### Audit (no changes needed)

Full CLI audit performed, no other flag bugs found:
- `parse --json`, `check --json`, `coverage --json`, `sync --json`, all emit clean structured output, no trailing text
- Exit codes correct: unknown command / missing args / bad flag all exit 1
- `--version` works on root and via `-v`
- `sync --only <phase>` validates against the allowed set
- `init --template <name>` validates against the allowed set, errors on unknown
- `explain <unknown>` errors cleanly
- `diff` no-args errors cleanly (2 positional args required)

---

## v0.8.2 - 2026-04-18

### Fixed

- **Critical: extension passed CLI flags that don't exist.** `SpecterClient` called `specter parse --json --manifest <path>`, `specter check --json --manifest <path>`, `specter coverage --json --manifest <path>`, and `specter diff --json --base <ref> <file>`. None of the `--manifest`, `--spec`, `--base`, or `--json` (on diff) flags exist in the CLI. Every invocation threw "unknown flag" and the try/catch in `runCoverageForFolder` surfaced it as "No coverage data loaded yet" in the sidebar, so users following v0.8.1's fix for the manifest-discovery bug would reload, the extension would find specter.yaml correctly, then fail to run any specter command because of the flag mismatch.

  Fix: strip all fabricated flags. The CLI discovers `specter.yaml` by walking up from cwd, so `execFile` is now called with `cwd: path.dirname(manifestPath)`. Diff uses its actual positional `<path>[@<ref>]` syntax.

- **New integration test suite (`client.test.ts`) invokes the real built CLI binary** against a tmpdir workspace. Would have caught every one of the fabricated flags immediately. Previously all extension tests were unit-level against TypeScript mocks that described intent, not contract.

  GOTCHAS #17 documents the "mocks describe intent, not contract" lesson.

---

## v0.8.1 - 2026-04-18

### Fixed

- **Critical: "no specter.yaml found" when the file IS at the workspace root.** `resolveManifestPath` in the VS Code extension called `path.dirname()` on the workspace folder path before starting its search. `path.dirname("/home/user/project")` returns `/home/user` (the parent), so the resolver searched `/home/user/specter.yaml`, `/home/specter.yaml`, and so on, **never checking `/home/user/project/specter.yaml`** which is the canonical location the docs explicitly recommend. Affected every user since spec-vscode v1.0.

  Fix: `resolveManifestPath` now accepts an optional third argument `isDirectory` so the caller can say "this path IS the starting directory." The single runtime caller (`setupFolder`) supplies a real `statSync().isDirectory()` probe. Two regression tests pin both calling shapes.

  GOTCHAS #16 documents the trap.

  After updating, reload your VS Code window, the Coverage sidebar will populate.

---

## v0.8.0 - 2026-04-18

Followed the project's own SDD workflow: plan → specs first → failing tests → implement → validate → ship.

### Fixed

- **Wrong GitHub URL in `specter init` scaffold.** The header comment pointed at `github.com/Hanalyx/spec-dd` (wrong slug, that's the parent monorepo, not the Specter project). Now correctly emits `github.com/Hanalyx/specter`. spec-manifest C-15/AC-21 pin the canonical URL.

### Added

- **Coverage sidebar state messages.** When the Coverage tree has no data to display (report not yet loaded, or every spec failed parse), the panel now shows a synthetic node with a state explanation and a concrete next step. Previously the panel was silently empty, a dead-end UX. Two states distinguished:
  - *No coverage data loaded yet*, points at `specter init`, `specter reverse`, or `Specter: Run Sync`.
  - *All discovered specs failed to parse*, points at the Problems panel where the parse errors surface.

  spec-vscode C-21/AC-28/AC-29 pin the behavior. Pure `buildCoverageTreeRoot` function in `coverage.ts` carries the decision logic, unit-tested without VS Code mocks.

### Changed

- **Marketplace categories**: `Linters + Testing + Other` → `AI + Linters + Testing`. Drops the uninformative "Other" and adds "AI" to signal the AI-assistant integration use case (Specter's `Copy Spec Context for AI` command, spec-as-contract-for-AI workflow).

### Migration

- No schema changes; no breaking behavior changes. Upgrade is drop-in.

---

## v0.7.1 - 2026-04-18

### Fixed

- **Silent exit on unknown command or bad flag.** Typos like `specter covera` or `specter parse --wrong-flag` previously exited with code 1 and no output. Root cause: `SilenceErrors = true` on the root Cobra command was suppressing both our intentional silent-exit path AND Cobra's own usage errors. Now only the `errSilent` sentinel is truly silent; everything else prints the error message plus a pointer to `specter --help`. Cobra's "Did you mean?" suggestions now surface for near-miss typos.

### Changed

- **"No .spec.yaml files found" message** now explains where specter looked (the specs_dir from specter.yaml, or the default) and lists three concrete next steps (`specter reverse src/`, `specter init --template`, or editing specter.yaml). Previously it was a one-line dead-end.
- **`specter reverse` handoff.** Success output now concretely points at the first generated spec with a step-by-step triage walkthrough: `specter explain <spec-id>`, triage gaps, `specter parse`, `specter sync`. Previously it said "review each gap AC" without telling you where to start.
- **Parse-error hints refreshed.** Enum error messages for `status`, `constraint.type`, `constraint.enforcement`, `depends_on.relationship`, and `changelog.type` were out of date (listed old values or missing new ones). Added hints for `tier`, `constraint.validation.rule`, and a special case for `context.*` unknown-field errors that explains the v0.7.0 tightening and gives three remediation options.

### Docs

- **`docs/RELEASE_PLAN.md` archived** to `docs/archive/RELEASE_PLAN.md` with a prominent "stale" notice. Current release status → `CHANGELOG.md`.

---

## v0.7.0 - 2026-04-17

### Breaking

- **`context.additionalProperties` tightened to `false`.** Unknown keys under `context` now fail `specter parse` with a named error. Previously they were silently dropped because the schema said "extras are allowed" but `SpecContext` (types.go) was a closed struct. This was the only silent-data-loss site in the schema. Users with `context.role`, `context.callers`, or similar custom keys must either rename to an existing field (e.g. move narrative into `context.description`) or open an issue to propose a new schema field.

- **`references_constraints` cross-reference validation moved to parse time.** An AC that references a constraint not declared in the same spec (e.g. `references_constraints: ["C-99"]` when only C-01 exists) now fails `specter parse` with a `dangling_reference` error. Previously this was caught later by `specter check` as a warning. No impact on specs with clean references.

### Added

- `acceptance_criterion.notes`, optional free-form narrative per AC. Complements the top-level `changelog` (which is version-over-version) with lifetime-of-the-AC annotation.
- `acceptance_criterion.approval_gate` (bool) and `approval_criterion.approval_date` (date), optional audit metadata for regulated work. Specter does not enforce approval semantics; teams wire this into their own CI/PR gates.
- `spec.title`, optional human-readable display name. VS Code extension, tree views, `specter explain`, and PR renderings use this when present, falling back to `id`.
- Parse-time format validation for `date`-typed fields (`approval_date`, `changelog.date`, `generated_from.extraction_date`). Previously draft 2020-12's default was annotation-only; invalid dates slipped through.
- Internal `schema.ValidateEnums()` method and exported enum constants (`StatusApproved`, `EnforcementError`, etc.) for Go code that constructs specs without going through `ParseSpec` (reverse compiler, migration scripts).

### Changed

- VS Code extension now renders `spec.title` in the coverage tree view and `specter explain` output; falls back to `id` when absent.
- VS Code AC hover shows `notes` when present.
- `approval_gate: true` ACs get a subtle gutter indicator in the VS Code extension.

### Documentation

- `SPEC_SCHEMA_REFERENCE.md`, context extension escape hatch removed from docs; replaced with "propose a new schema field."
- `GOTCHAS.md` #14 added: documents the silent-context-drop trap and its v0.7.0 fix.

### Migration notes

- Specter's own dogfood: no changes needed. All 14 specs conform to the strict shape.
- External projects: run `specter parse` with v0.7.0 on your spec corpus. Any `context.*` unknown keys or dangling `references_constraints` will now surface as errors, fix them or propose new fields.
- CI consumers: pin `specter@v0.6.9` if you can't adopt v0.7.0 yet; otherwise update pin and fix surfaced errors.

---

## v0.6.9 - 2026-04-17

- VS Code: on activation, offer existing users the new **Specter: Add CLI to Shell PATH** command when the detected shell's rc file doesn't reference `~/.specter/bin` (dismissable with persistent "Don't show again").
- Docs: fixed broken install URLs across README, QUICKSTART, CLI_REFERENCE, GETTING_STARTED. Previously all used `uname`-based patterns that don't match goreleaser's lowercase `linux`/`amd64` naming, users got 9-byte "Not Found" files instead of binaries.
- QUICKSTART: fixed misplaced `gap: true` example (was at spec level; schema only allows on ACs) and wrong coverage example (T2 33% was shown as PASS; threshold is 80%).
- GOTCHAS #13 added: four-vocabulary arch/OS translation trap (uname / Node / VS Code runner / Go GOARCH).

## v0.6.8 - 2026-04-17

- VS Code: new **Specter: Add CLI to Shell PATH** command. Detects shell, appends idempotent export to the right rc file (`.bashrc`/`.bash_profile`/`.zshrc`/`config.fish`). Unknown shells get a clipboard fallback. 13 new unit tests.
- Extension README refreshed, commands table had been missing 5 commands.

## v0.6.7 - 2026-04-17

- VS Code: fixed arch mismatch that caused 404 on auto-download (`specter_0.6.6_linux_x64.tar.gz` → not found). `normaliseArch` now lowercases its input so `process.arch: "x64"` maps correctly to `amd64`.
- GOTCHAS #13 added.

## v0.6.6 - 2026-04-17

- VS Code: fixed release pipeline, `vsce package` was shipping stale `out/*.js` because it doesn't run the build. Added `vscode:prepublish` hook so builds always run before packaging.
- GOTCHAS.md introduced with 13 entries documenting traps hit during v0.6.x.

## v0.6.5 - 2026-04-17

- **Breaking**: `constraint.enforcement` now overrides tier-based severity in `specter check` diagnostics (previously parsed but unused).
- **Breaking**: `gap: true` ACs count as uncovered for threshold purposes. Previously a 100%-gap spec auto-passed threshold; this hid real coverage gaps.
- `trust_level` field removed from schema (was parsed but never enforced by any pipeline stage).
- `constraint.type` surfaces inline in `specter check` output: `warn [orphan_constraint] spec-auth C-04 (security): ...`.
- VS Code: validates resolved CLI binary regardless of source (cache/PATH/workspace-setting). Previously the validation was gated on `source === 'cache'`, so a corrupt binary on PATH slipped through. Output channel for errors, `Specter: Re-download CLI` recovery command, 30s timeout on downloads.

## Earlier versions

See git tags for v0.6.0–v0.6.4 and v0.3.0–v0.5.2. Tags: `git tag -l | sort -V`.
