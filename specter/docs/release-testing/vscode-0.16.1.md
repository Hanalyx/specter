# VS Code 0.16.1 release sign-offs

## Stable sign-off

The Specter release owner confirmed the stable package on 2026-12-14 after a separate live review in an isolated VS Code 1.150.0 profile on Linux with CLI 0.16.1.

| Review detail | Value |
| --- | --- |
| Verifier | Specter release owner |
| Candidate | `3d4c7fa26f83b1113ec5ffa7e00abf347ebbc4d3` |
| Package | `specter-vscode-0.16.1.vsix` |
| SHA-256 | `e687c3acdb480c5520cca9937710f1ce545408495e4bba2a9a5087d042930764` |

The owner confirmed the following results.

- The working workspace showed 20 specs. Explain, Check, Coverage, Sync and Run Linked Tests worked for `spec-coverage:AC-83`.
- The invalid workspace showed both expected parse errors.
- The empty workspace showed no stale results.

The installed extension activated in all three workspaces. All 13 automated client checks matched the pre-release results. Only `extension.vsixmanifest` differed between the two packages. The stable approval applies only to the checksum above.

## Earlier pre-release sign-off

The Specter release owner confirmed the live review on 2026-12-14. The review covered the pre-release package below in an isolated VS Code 1.150.0 profile on Linux with CLI 0.16.1.

| Review detail | Value |
| --- | --- |
| Verifier | Specter release owner |
| Release account | Remylus Losius (GitHub `remyluslosius`) |
| Candidate | `3d4c7fa26f83b1113ec5ffa7e00abf347ebbc4d3` |
| Package | `specter-vscode-0.16.1-pre.vsix` |
| SHA-256 | `b39a97a1effb2d6fb26a74029f22ac1e5923354f90d8c36ef5a4bbaeba62b90a` |

### Live review

The owner confirmed the three workspace checks together.

- The Specter workspace showed 20 specs. The review covered Explain, Check, Coverage, Sync and Run Linked Tests for `spec-coverage:AC-83`.
- The invalid workspace showed two parse errors, the error status and the schema drift indication.
- The empty workspace showed no stale coverage results.

### Supporting checks

VS Code loaded the installed extension in all three workspaces. The Specter output listed both invalid files and identified the missing version in each.

For `spec-coverage:AC-83`, the installed extension client reported zero test executions for Explain, Check, Coverage and Sync. Run Linked Tests ran two tests in one Go invocation and passed. The saved evidence stayed unchanged.

The earlier review covered only the pre-release package. The stable review is recorded separately above.
