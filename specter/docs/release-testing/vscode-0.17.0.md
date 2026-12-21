# VS Code 0.17.0 release review

## Stable sign-off

The Specter release owner confirmed that all four live review scenarios passed and approved the stable package on 2026-12-21. The review used VS Code 1.150.0 on Linux with an isolated profile and Specter CLI 0.17.0.

| Review detail | Value |
| --- | --- |
| Verifier | Specter release owner |
| Candidate | `364bb1ba3e126009005eb390ee914593895a74b2` |
| Package | `specter-vscode-0.17.0.vsix` |
| SHA-256 | `62564bfe3a7ab4f70d3873d3f648cebb9c9f33be3a6c894229ad54a2ca5da455` |

The review covered activation after reload, the Coverage view, diagnostics and the Specter Output channel.

- **Valid** showed full coverage for the demo spec. Check and sync passed for AC-01 with the recorded Jest result.
- **Invalid** showed two files with missing versions, the schema drift group and the error status. Output named both files.
- **Comparison** flagged a quantity of 22 against a maximum of 20. The diagnostic on line 22 linked to C-01 on line 12. Correcting the value cleared the violation. The workspace still lacked runtime evidence.
- **Empty** showed no specs or stale findings.

Approval applies only to the stable package with the checksum above.
