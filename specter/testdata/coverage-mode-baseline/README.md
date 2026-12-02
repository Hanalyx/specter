# Coverage mode baseline

These process captures precede the shared coverage mode resolver. Each scenario uses a fresh directory with one Tier 2 spec, an 80% threshold and a test annotation for each of its three criteria. To recreate the workspace, copy the files under `fixture/` and remove the final `.in` suffix from each filename.

| Scenario | Manifest strictness | Results |
|---|---|---|
| failed | threshold | Use the fixture as supplied. AC-01 failed. AC-02 and AC-03 passed. |
| all-passed | threshold | Set AC-01's status to passed and its passed flag to true. |
| no-results-annotation | annotation | Remove .specter-results.json. |
| no-results-threshold | threshold | Remove .specter-results.json. |

Run `coverage --json`, `coverage`, `sync`, `explain parcel`, `doctor` and `watch` from the workspace. Send SIGINT after the first watch summary. Each scenario stores raw stdout and each nonempty stderr stream. The runs.json file records process exits and byte counts, including zero-byte streams. Doctor's absolute path and the watch clock time belong to the original invocation.
