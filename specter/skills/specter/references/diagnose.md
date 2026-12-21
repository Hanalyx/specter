# Diagnose the first failed step

Save the command, exit, stderr and report. Treat each cause as a hypothesis.
Keep the failed run and previous configuration. Rerun the same scope after
a correction. Do not silence a diagnostic, weaken policy or overwrite evidence.

| Observation | Possible cause and smallest check |
|---|---|
| ID absent | Wrong root or specs_dir. Compare the working directory and manifest with the spec path, then rerun `specter explain orders:AC-01 --json`. |
| No linked tests | Check excludes, tests_glob and exact source markers. Correct the path or link and rerun `specter coverage orders:AC-01 --strict --json`. |
| Parse error | Check the reported line and structure. Fix syntax, then run `specter parse specs/orders.spec.yaml` and `specter check --concrete`. |
| Unreachable or uncertain annotation | Compare source comments with the runner name in actual output. Use a supported literal name if feasible. Repeat `specter check --test` and verify ingestion. A static forecast may stay uncertain. |
| No matching result | Inspect the testcase ID or Go subtest path. Repeat the runner and ingest steps into a new file. Verify the extracted pair. |
| Absent or stale evidence | Verify paths and streams. Rerun the trusted suite in a copy and repeat strict coverage. If the runner is unavailable, report unverified and preserve the old result. |
| Editor and CLI disagree | Compare saved files, workspace root, executable versions and settings. Save intended edits and refresh the editor. Compare again with `specter check --json` from that root. Record unresolved differences. |
