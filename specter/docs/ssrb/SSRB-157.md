# SSRB-157: Identify the revision behind a test result

Status: ACCEPT (design only). The current CLI does not write or enforce this record.
Decided: 2026-12-16
Source: [Issue 157](https://github.com/Hanalyx/specter/issues/157)

## 1. Request

Let a reviewer tell whether a result describes the proposed change. Preserve
the identity of each test run through ingestion and merging. A recorded pass
alone cannot answer which revision ran.

## 2. Origin

A local test can pass and never reach the commit. For example, a test that
matches a Git ignore pattern can run locally but be absent from a clean CI
checkout. Copying the local results file into that checkout can hide the gap.

## 3. Universality

A reviewer comparing a pull request with a CI run, an editor reading cached
results and a build joining separate test jobs all need the same answer.
File times change when a job restores a cache. A commit alone misses changes
in a working copy. The need applies across runners and languages.

## 4. Cost of acceptance

The results writer and reader, merge logic, coverage and sync reports,
editor and third-party producers need a common record. Document it in a
results file reference and check the reference against the types in CI.
Keep existing spec files, manifests and test annotations valid. No migration
is required for older results. They have unknown provenance.

## 5. Existing coverage

Stream counts describe which inputs contributed. They cannot tie an input to
a revision. The stream rules in [SSRB-103](SSRB-103.md) still apply. Preserve
the default output promised by spec-ingest C-14, including its bytes.

## 6. Alternatives

A wrapper can test a clean export and store a file beside the results.
That solves the problem for one job if both files always travel together.
A merged report can outlive the companion file or combine several jobs.
Reading Git at ingest time would describe the machine that processed the
report. It cannot establish what the test process saw.

## 7. Decision

Accept an optional record for each run. The consumers in section 3 need
identity across jobs. Opt-in capture limits the cost in section 4 and keeps
the guarantees in section 5. Implement and test the contract separately.

- **Capture.** The test producer records the full commit and Git tree IDs,
  workspace state and a SHA-256 digest of all resolved workspace spec files
  before execution, including dependencies even for a single AC. Hash sorted repository-relative paths and exact contents with
  explicit byte lengths. Recheck at completion. If inputs changed, report
  the run as changed. Bind the record to the raw report by its SHA-256.
  Record the revision actually tested. A pull request merge commit and its
  head commit are distinct. Compare against the exact candidate requested.
  Ingest validates that binding and never supplies identity from its own checkout.
- **Workspace.** Use a clean, isolated export of the selected revision for
  revision-bound results. Report local tracked changes and untracked inputs
  as dirty. A clean Git status alone cannot rule out ignored tests. Mark
  ordinary working copies unverified when the input set is unknown. Avoid
  classifying unrelated ignored build output as an input.
- **Time.** Omit a generated timestamp. Replaying identical reports and
  records must produce the same bytes. A clock cannot prove identity.
- **Merge.** Keep the record with each contributing run, including an
  unlabeled run. Never apply one stream's record to another. Retain distinct
  identities when several inputs share a label. Preserve the identities of
  earlier contributions during accumulation under C-11 and when C-15
  combines duplicate results. Keep unknown origins explicit. If the caller
  requires a match, reject mixed or unknown revisions before replacing
  the output and report which inputs disagree.
- **Verdict.** Default behavior stays compatible. When a consumer requests
  a comparison, show missing, changed or mismatched identity with the cause.
  With matching required, coverage and sync must both fail for missing,
  dirty, changed, mixed or mismatched evidence. Report the expected and
  observed revisions in text and JSON. Clean streams with matching revision,
  tree and spec digest pass the identity check. Preserve genuine test failures.
  A matching record establishes neither assertion quality nor producer trust.

## 8. Reconsideration triggers

Revisit the record if a runner cannot capture its inputs before execution,
a merged result loses its source, or two runs with different test inputs
can both claim the same clean revision. Require fixtures for a cached report,
a dirty checkout, an ignored test, a changed spec and mixed revisions before
turning on any enforcement.

## 9. References

- [Ingest contract](../../specs/spec-ingest.spec.yaml)
- [Coverage contract](../../specs/spec-coverage.spec.yaml)
- [Sync contract](../../specs/spec-sync.spec.yaml)
