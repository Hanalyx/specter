# Releasing Specter

This document defines the gate that must be satisfied before any `vsce publish` (VS Code extension) or `git push origin vX.Y.Z` (CLI release).

It exists because of extension releases v0.8.0 to v0.8.3. There were four patch releases in one day, each fixing a bug the first real user hit on install. They proved that running `make check` and `vsce package` is not sufficient to ship. Marketplace is a distribution channel, not a test harness.

---

## The gate

Every step is mandatory.

### 1. CI green

Every job in `ci.yml` passes in GitHub Actions. Required, and not sufficient on its own.

### 2. Install the packaged VSIX locally

Choose the VS Code Marketplace channel by the extension version change.

| Version change | Example | First publication |
|---|---|---|
| Patch | 0.16.0 to 0.16.1 | Stable |
| Minor | 0.16.1 to 0.17.0 | Stable |
| Major | 0.17.0 to 1.0.0 | Pre-release |

Run `make release-check` from `specter/` for every channel. For a stable
release, you can review the VSIX it produced. Keep that file unchanged.

After the CLI release is public, the Marketplace helper can prepare a new
candidate from the released extension source. Use a clean checkout with
the release tag and its history available locally. Install Python 3.10 or
newer, Node 26 and the GitHub CLI. Run these commands from `specter/`.

```bash
npm ci --prefix vscode-extension
python3 scripts/marketplace.py prepare
```

The helper uses the project's pinned VSCE, compares the extension version
with the latest Marketplace version and selects the channel. It writes a
VSIX under `dist/` and prints a sign-off table. It refuses to overwrite a
candidate. If you already have a reviewed VSIX, skip preparation and keep
the original file.

Set `VSIX` to the exact file you will review. For example, for a stable
0.16.1 package built by the helper, run the following commands.

```bash
VSIX="$PWD/dist/specter-vscode-0.16.1.vsix"
code --install-extension "$VSIX" --force
```

### 3. Reload, then open a known-working test workspace

The `specter/` repo itself is a good choice. The Coverage sidebar should list every dogfood spec, not the empty-state message.

### 4. Reload, then open a known-failing test workspace

A directory whose `.spec.yaml` files fail Specter's schema (for example, specs written in an older custom schema). Check three things:

- **Coverage sidebar.** It shows a collapsible group labeled `Failed to parse: N file(s)`, with one child per failing file. Clicking a child opens that file. Suppose every spec in the workspace failed with the same error type at the same path, and there are at least two. Then the label adds `schema drift` with the error's type and its path when there is one, for example `schema drift (required at spec)`. The group's tooltip also tells you to run `specter doctor`. Otherwise, the label is the bare count. The sidebar shows the empty-state message only when the workspace has no specs and no parse errors.
- **Status bar.** It reads `Specter: error` on the error background. Its tooltip reads "Specter: parse errors. Click to view details."
- **Output channel.** It lists each parse error under a line that counts them, one line per error with the file and message.

The sidebar group is in `vscode-extension/src/coverage.ts`. The status bar and the Output channel lines are in `vscode-extension/src/extension.ts`, where the coverage run handles parse errors.

### 5. Exercise every changed code path

If the change touches:
- **Binary resolution**: run **Specter: Re-download CLI** and watch the download into `~/.specter/cli/`. Deleting the private copy alone does not always trigger a download, because the extension first uses an in-range CLI from `specter.binaryPath`, PATH, or `~/.specter/bin/specter`.
- **Tree rendering**: verify both empty and populated states.
- **CLI flag handling**: invoke the affected command from the integrated terminal.
- **Activation flow**: open a workspace that matches the activation trigger but wasn't open when VS Code started.

If a change doesn't obviously route through one of these, write down the path it does exercise and test that explicitly.

### 6. Check the Output channel

Open the Output panel from the View menu and pick Specter in its dropdown, or run **Specter: Show Output Log**. Expect no unexplained red entries during normal use.

### 7. Human verifies and signs off

A person reproduces the change in a live VS Code window and confirms it matches intent. A test report or an agent's statement does not satisfy this step. This step did not exist during the v0.8.x releases, which is why the gate exists.

Before publication, commit a sign-off under
`docs/release-testing/vscode-X.Y.Z.md`. Record the verifier, date, VS Code
version, candidate commit SHA, VSIX filename and SHA-256. List the workspaces,
checks and observed results from steps 2 through 6. Take the checksum from the
package you installed. Run `sha256sum <vsix-file>` on Linux or
`shasum -a 256 <vsix-file>` on macOS.

Use the heading `## Stable sign-off` or `## Pre-release sign-off` and the
table from `prepare`. Include one row each for `Verifier`, `Candidate`
(full commit SHA), `Package` (filename) and `SHA-256`. Record the date,
VS Code version and observations alongside the table. Merge the record to
`main` before publishing. A rebuild or channel change needs a new live review.

### 8. Publish and verify the approved package

The release owner runs the helper locally from `specter/` using the same
`VSIX` path. Sign in once with the pinned VSCE as the Hanalyx publisher.
Keep publisher credentials out of the repository and command arguments.

```bash
# Optional read-only check
python3 scripts/marketplace.py check "$VSIX"

# Owner only. Repeats the checks, publishes once and verifies the download.
python3 scripts/marketplace.py publish "$VSIX"
```

The helper reads the review from GitHub's `main`, checks the candidate's
extension tree against the published CLI tag and checks the VSIX identity,
version, channel and checksum. It uploads a private copy of those exact
bytes. Only major releases use the pre-release flag. A stable version
following a published major pre-release needs a higher unused version.

If the listing is delayed or the upload result is uncertain, rerun only
verification. It waits for the listing and compares the downloaded package
with the signed-off SHA-256. A mismatch requires investigation.

```bash
python3 scripts/marketplace.py verify "$VSIX"
```

---

## CLI release tags

A pushed tag starts the CLI release. The Pre-Release Test Suite runs on the tag, and `release.yml` builds and signs only after a read-only gate job allows it. The gate lives in `.github/scripts/release-gate.sh`. It allows a release only when all of these hold:

- The tag is an annotated tag named `vX.Y.Z`, or `vX.Y.Z-suffix` for a pre-release. Create a signed annotated tag with `git tag -s vX.Y.Z -m "vX.Y.Z"`. If you have no signing key configured, `git tag -a` also satisfies the gate. The gate does not verify signatures.
- The tag points at a commit on `main`.
- `specter/VERSION` at that commit matches the tag without its `v`.
- The Pre-Release Test Suite passed on the push of that tag, at that commit.

A manual dispatch of `release.yml` must run from `main` and passes through the same gate.

### Tag protection

Two repository rulesets cover `refs/tags/v*`:

- **Release tags: creation by the release operator only.** Only the release operator can create a `v*` tag.
- **Release tags: immutable.** Nobody can move or delete a `v*` tag. This ruleset has no bypass.

The GitHub release is bound to the tag name, not to the commit that was built. A tag that moved during a release would leave the release page pointing at a different commit than the binaries. The immutable ruleset is what prevents that.

### Recovering a release tag

Moving or deleting a release tag is a recovery step, not routine work. Do it only when a tag was pushed to the wrong commit and no release was published from it.

1. Record why in an issue, with the tag, the wrong commit, and the right one.
2. In Settings, Rules, Rulesets, set **Release tags: immutable** to Disabled.
3. Delete or move the tag, and push the corrected tag.
4. Set the ruleset back to Active. Confirm with `gh api repos/Hanalyx/specter/rulesets` that both rulesets read `active`.

The ruleset history records who disabled and re-enabled it, and when. Do not move a tag that already has a published release. Cut a new patch version instead.

### Release build tools

`release.yml` and `release-snapshot.yml` install GoReleaser and syft through `.github/scripts/install-release-tools.sh`. It downloads each archive from a fixed release URL and checks it against a pinned SHA-256 before extracting it. To upgrade a tool:

1. Download the new release's checksums file and its signature.
2. Verify the signature with `cosign verify-blob` against the tool's own release workflow identity. The script's header names each identity.
3. In one change, update the script: the version, the archive's hash from the verified checksums file, and the identity in the header. GoReleaser's identity names its release tag, so it changes with every version. Verify with `--certificate-oidc-issuer https://token.actions.githubusercontent.com`.
4. Open the change as a pull request. The snapshot pre-flight runs on any change under `.github/scripts/`, so a wrong hash fails there, not on a release tag.

---

## The helper

`make release-check` automates the first half of the gate. It runs `make prerelease`: `make check`, the race-detector tests, govulncheck, dogfood, the cross-compile, and the extension's typecheck, lint, tests, and VSIX package. Then it prints a checklist of steps 2 to 8, numbered 1 to 7. It does **not** run `vsce publish` under any circumstance. The owner starts publication separately after live verification.

```bash
make release-check
# ... prints the checklist, then exits. You then perform gate steps 2 to 7 by hand
#     before starting the Marketplace helper in publish mode.
```

---

## Related docs

- `GOTCHAS.md` #18: the failure mode this gate exists to prevent.
- `CHANGELOG.md`: release history.
