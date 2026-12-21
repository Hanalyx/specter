# Verify the requested scope

For an AC use the exact target below. For one spec replace it with the spec
ID. For the workspace omit the target from check, coverage and sync and use
explain for each relevant spec. Output shapes differ. Never infer execution
scope from a report filter.

This example has one tier 2 criterion at the default threshold, one source
link in test_orders.py and no results. Each row shows exit and observation.
The last row is a refusal control, not a way to run Python.

| Command | Exit and observation |
|---|---|
| `specter explain orders:AC-01 --json` | 0 no_results |
| `specter check orders:AC-01 --test --concrete --json` | 0 pass |
| `specter coverage orders:AC-01 --strict --json` | 1 no_results |
| `specter sync orders:AC-01 --json` | 1 failed |
| `specter sync orders:AC-01 --run --json` | 1 unsupported runner |

Read diagnostics even on success. For an AC inspect scope, target.source,
target.references_constraints, criteria[].linked_tests, recorded_results
and policy_status where present. Report implementation locations only from
evidence. An unknown location stays unknown. A structural pass can coexist
with warnings. A threshold pass can coexist with a missing criterion.

Only request sync --run for a supported selected Go subtest with a literal
runner name and an authorized runner. Review the package first. Check
test_execution, actual target outcomes, completeness and exit. Do not assume
only one test ran. For other runners use the runner guide. Missing tools,
unsupported execution or missing reports mean unverified. A fresh failure
is a failure even if a prior report passed.

Report root, CLI version, spec and AC, cited constraints, test paths and
lines, known implementation evidence, exact commands, exits and actual
execution scope. Separate source links, prior recorded statuses and fresh
observations. State the policy verdict, unresolved gaps and next action.
A passing result proves neither revision identity nor assertion quality.
