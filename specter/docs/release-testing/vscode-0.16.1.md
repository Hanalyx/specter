# VS Code 0.16.1 pre-release sign-off

The Specter release owner confirmed the live review on 2026-12-14. The review covered the pre-release package below in an isolated VS Code 1.150.0 profile on Linux with CLI 0.16.1.

| Review detail | Value |
| --- | --- |
| Verifier | Specter release owner |
| Release account | Remylus Losius (GitHub `remyluslosius`) |
| Candidate | `3d4c7fa26f83b1113ec5ffa7e00abf347ebbc4d3` |
| Package | `specter-vscode-0.16.1-pre.vsix` |
| SHA-256 | `b39a97a1effb2d6fb26a74029f22ac1e5923354f90d8c36ef5a4bbaeba62b90a` |

## Live review

The owner confirmed the three workspace checks together.

- The Specter workspace showed 20 specs. The review covered Explain, Check, Coverage, Sync and Run Linked Tests for `spec-coverage:AC-83`.
- The invalid workspace showed two parse errors, the error status and the schema drift indication.
- The empty workspace showed no stale coverage results.

## Supporting checks

VS Code loaded the installed extension in all three workspaces. The Specter output listed both invalid files and identified the missing version in each.

For `spec-coverage:AC-83`, the installed extension client reported zero test executions for Explain, Check, Coverage and Sync. Run Linked Tests ran two tests in one Go invocation and passed. The saved evidence stayed unchanged.

This sign-off covers only the package with the checksum above. A rebuilt package or stable release needs a separate review.
