# Change one behavior

Find the declared ID under settings.specs_dir, then run
`specter explain orders:AC-01 --json` with the actual target. Read the
criterion, cited constraints and examples. If absent, propose a draft.
For existing code, `specter reverse --dry-run .` can suggest candidates.
Separate observed behavior from agreed intent. Surface conflicts for review.

1. Save the baseline spec outside the workspace. State expected inputs,
   outputs, error cases and limits. For example, a quantity of 1 succeeds,
   0 fails at the boundary and a negative quantity raises a validation error.
   For an agreed change to an existing minimum of 2, test both 1 and 2.
   For a new upper limit of 10, add a new criterion with 10 and 11.
2. Amend the spec and its version history first. Run
   `specter check --concrete`. Inspect the values yourself. A structural
   check alone cannot prove their meaning.
3. Use the runner guide. Test the exact value or error. Capture the expected
   failing assertion before changing code. A compile or setup failure cannot
   show the behavior is wrong. If the test already passes, explain why.
4. Make the narrow change. Rerun the test and relevant regressions. Keep
   failures visible. Never tune expectations to match current code.
5. Compare existing specs with their saved originals, for example
   `specter diff /path/to/before.spec.yaml specs/orders.spec.yaml --exit-code`.
   Exit 10 needs human review. On any other error inspect stderr. Read the
   full file diff even on exit 0. Specter 0.17.0 flags tier and effective
   enforcement changes in either direction. Spelling out the same default
   leaves the policy unchanged. Specter 0.16.2 misses these policy changes.
   Always review policy and wording. Review new files in full.

Use the verification report. Include changed paths, commands, red and green
evidence and any outstanding decision. Do not claim approval for a draft.
