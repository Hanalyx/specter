# VS Code 0.16.2 release review

## Stable sign-off

The Specter release owner approved this package on 2026-12-16 after a live review on Linux. The review used VS Code 1.150.0 in Restricted Mode, isolated profiles and Specter CLI 0.16.2.

| Review detail | Value |
| --- | --- |
| Verifier | Specter release owner |
| Candidate | `78267a111b8b3297084375e22611f1f60ca65ace` |
| Package | `specter-vscode-0.16.2.vsix` |
| SHA-256 | `f28a55d15682528d28f75d3d201d007e510c6a822eee6091f99f599d72c97684` |

The installed extension activated in all three workspaces.

- **Valid** showed all 20 specs, 100% coverage and 115 of 115 recorded Tier 1 passes. The Specter Output channel was clear.
- **Invalid** grouped two files under schema drift and showed the error status. Output named both `alpha.spec.yaml` and `beta.spec.yaml` and reported the missing version in each.
- **SaveDemo** kept one C-02 finding per file after save and sync. The Problems panel showed an error for probe-1, a warning for probe-2 and an information message for probe-3.

The first SaveDemo save logged a diff error because the sample had no Git history. After adding a local baseline, the CLI diff reported no changes.

This approval applies only to the stable package with the checksum above.
