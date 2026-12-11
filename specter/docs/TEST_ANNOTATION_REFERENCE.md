# Test Annotation Reference

Use source annotations to link tests to acceptance criteria and runner output
to record their results. See `SPEC_SCHEMA_REFERENCE.md` for spec fields.

## Two channels

| Channel | Input | Consumer | Purpose |
|---|---|---|---|
| Source | Test file comments | `specter coverage` | Counts annotated criteria. |
| Runner | Test names or captured output | `specter ingest` | Records test status in `.specter-results.json`. |

Write both when using outcome-verified coverage. A source annotation alone
provides no passing result for `specter coverage --strict`.

## IDs and source markers

Spec IDs are ASCII: a lowercase letter followed by zero or more lowercase
letters, digits, or hyphens (`[a-z][a-z0-9-]*`). AC IDs are `AC-` followed
by at least two ASCII digits (`AC-[0-9]{2,}`). IDs are case-sensitive and
must match the declared IDs exactly. `AC-1` is invalid; use the declared ID,
for example `AC-01`. `User-create` is invalid; use the exact lowercase ID,
for example `user-create`. Specter does not normalize either value. `a`, `a-`,
and `a--b` are valid spec IDs.

Place source markers at the start of a line, after optional ASCII spaces or
tabs. The prefix is `//`, `#`, or `*`, followed by optional spaces or tabs,
then `@spec` or `@ac` and at least one space or tab. `--` is not a marker.
Source reads only the marker at the start of each line, so put `@spec` and
`@ac` on separate lines. For example:

```go
// @spec user-create
// @ac AC-01, AC-02; AC-03
```

An `@spec` record takes its first candidate, delimited by ASCII spaces or
tabs. An `@ac` record takes candidates separated by ASCII spaces, tabs,
commas, or semicolons.
Each candidate must be a whole valid ID. Invalid candidates do not yield valid
prefixes or suffixes. Valid AC siblings still count.

LF and CRLF end lines. A bare carriage return is not a line break or a
candidate delimiter. Form feed and nonbreaking space are not candidate
delimiters either.

Coverage scope and the VS Code nearest-spec lookup follow recognized `@spec`
records. A recognized marker with an invalid or empty spec ID clears the
previous scope. An unrecognized line,
including a marker embedded in prose, does not change it. Put a valid `@spec`
before the ACs it should scope. The VS Code extension uses these Source rules
for nearest-spec lookup and AC completion. The pre-push hook uses Source
recognition for annotation deltas, including invalid or empty records; it does
not validate IDs or prove coverage.

## Runner evidence

Ingest checks each runner record in this order:

1. Select the first valid `spec-id/AC-01` or `spec-id:AC-01` pair in the
   test name.
2. For JUnit, select the first valid pair in the testcase `classname` if the
   name has none.
3. Otherwise, read the captured body. Select the first valid body spec ID and
   all valid AC candidates in the first `@ac` record with a valid candidate.

Name pairs use whole adjacent components. ASCII whitespace and `/`, `:`,
`[`, `]`, `(`, `)`, `{`, `}`, `,`, `;`, and `.` bound components. A malformed
component cannot contribute a valid substring. A name or classname selects
one pair even if it contains more. A body record can select several ACs.

Go names have one extra rule. Before matching pairs, Specter removes a chain
of duplicate suffixes from the end of each slash-delimited segment. Accepted
suffixes are `#01` through `#09`, then `#10` and higher without leading zeros.
Thus `user-create/AC-03#01` and `user-create#01/AC-03` select `user-create/AC-03`.
Chains such as `AC-03#01#01` select `AC-03` too. `#00`, `#1`, `#001`, and
`#01x` are not removed, and an invalid base such as `AC-03x#01` stays invalid.

This suffix syntax is reserved in Go names, even when written literally.
Runner output cannot distinguish a literal suffix from a generated one.
Source and body IDs and JUnit names keep their rules; `#` is not a generic
name delimiter. Go results retain their raw names and statuses, and output
is joined only for the same raw package and test name. A failed duplicate
therefore contributes failed evidence for the selected pair. The checker uses
the same suffix rule for supported static Go names.

JUnit first uses the ordinary name, classname and body rules. A failed or
errored case can also take a pair from a sibling when all of these hold:

- Its own rules found no pair.
- Its suite declares a `go.version` property with a nonblank XML `value` attribute.
- Another testcase in that suite has the same nonempty classname. Its raw
  name matches the full name left after removing canonical Go suffixes, and
  selects a whole pair under the ordinary name rules.

Either case can appear first. Ingest keeps the duplicate's raw name and its
failed or errored status. For example, a failing `TestDup/cart/AC-01#01` and a
passing `TestDup/cart/AC-01` in that suite give `cart/AC-01` a failed result.
A passing or skipped suffixed case cannot gain a pair this way.

Ingest warns on stderr when a dropped JUnit name has a pair under Go name
rules but none under generic name rules. A classname or body that retains
the case prevents the warning. The name pattern does not prove which runner
produced the case. Warnings appear without `--verbose`, after the summary
and before any verbose drop lines. Names use Go double-quoted string literals
so control characters cannot add warning lines. Ingest shows the first five
eligible occurrences per invocation, including repeated names and files,
then reports how many warnings it omitted. Go input drops do not qualify.

For a case that still drops, ingest the original `go test -json` output or
the output saved by `gotestsum --jsonfile` with `--go-test`.

Body markers use the same prefixes and payload rules as source markers, but
may occur anywhere in a line. A body line can contain multiple markers; each
payload ends at the next recognized marker or the end of the line. Both a
valid `@spec` and a valid `@ac` marker are needed. A bare printed pair or a single marker does not provide body
evidence. JUnit ingest reads testcase `system-out`; Go ingest joins output
chunks for each package and test before matching. The result carries the
record's status for every selected pair. When results for a pair collide in
the same stream, ingest keeps the worst status: errored, failed, skipped, then
passed.

## Examples

### Runner names: Convention A

#### Go

Use a slash before a description in `t.Run`. Go replaces spaces in subtest
names with underscores, which can make an AC component invalid.

```go
// @spec user-create
// @ac AC-01
func TestCreateUser(t *testing.T) {
    t.Run("user-create/AC-01/valid credentials", func(t *testing.T) {
        // assertions
    })
}
```

Capture and ingest the output:

```sh
go test -json ./... > test-results.json
specter ingest --go-test test-results.json
specter coverage --strict
```

#### JUnit

Put a pair in the runner-visible title. This example uses a Jest or Vitest
test with a configured JUnit reporter:

```typescript
// @spec user-create
// @ac AC-01
test('[user-create/AC-01] creates a user', () => {
    // assertions
});
```

Run the configured reporter to write `test-results.xml`, then:

```sh
specter ingest --junit test-results.xml
specter coverage --strict
```

### Captured body: Convention B

Use body markers when a runner name cannot carry a pair. For pytest, configure
JUnit to capture output from passing tests as well. Save this example as
`test_registration.py`:

```python
# @spec user-create
# @ac AC-01, AC-02
def test_registration():
    print('// @spec user-create')
    print('// @ac AC-01, AC-02')
    assert True
```

```sh
pytest --junitxml=test-results.xml -o junit_logging=all -o junit_log_passing_tests=True
specter ingest --junit test-results.xml
specter coverage --strict --tests '**/test_*.py'
```

The `--tests` pattern includes `test_*.py` files in source discovery. You can
configure source discovery with `settings.tests_glob` instead.

The body record assigns the test status to both criteria. If the test name
or JUnit classname already contains a valid pair, that pair takes precedence.
JUnit ingest reads body markers from each testcase's `<system-out>`. It does
not use `<system-err>` or suite output for body evidence. Check the actual
report: a console or logging call alone does not establish where its bytes go.
Capture settings can also change the order of stdout and log records.

When saved as `registration_test.py`, this pytest example is scanned and reports
`unreachable_annotation_unknown` even after you verify that ingest selects the
pair from the actual report. The checker skips `test_registration.py`; a clean
`check --test` result for that filename does not mean it was checked. See
[test discovery](#test-discovery). The static checker does not read that report
or its capture settings. A runtime print alone cannot establish script reachability.

## Migrating to v0.16

1. Replace `AC-1` and other malformed AC tokens with the exact declared ID,
   such as `AC-01`. Replace uppercase spec IDs with their exact lowercase
   declared IDs in both source annotations and runner evidence.
2. Fix whole tokens such as `AC-01x`; Specter no longer extracts a valid
   prefix. Restore a valid source `@spec` after an invalid or empty one.
3. Change Go subtest names such as `user-create/AC-01 description` to
   `user-create/AC-01/description` so Go's space rewriting cannot alter
   the AC token.
4. Check Go names that end in a suffix such as `#01`, including literal ones.
   A pair recognized by the Go suffix rule takes priority over body markers.
   Re-ingest prior Go output to recover results dropped because of these suffixes.
5. Keep source markers and add runner names or captured body markers where
   outcome-verified coverage is required. Check the ingest summary and use
   `--verbose` to inspect dropped test names.

An unmatched input glob or missing input file is an error. Check the reporter
path before running ingest. See `CLI_REFERENCE.md` for ingest, coverage,
`--scope`, and test discovery options.

### Test discovery

The coverage `--tests` option does not change `check --test` discovery.
When the manifest sets `settings.tests_glob`, `check --test` selects the
files that match it, as coverage does. A file outside the glob is not
scanned, even when its name ends in a built-in test suffix. Without
`settings.tests_glob`, the checker uses its built-in filename suffixes. A
file named `test_registration.py` is then not selected, while
`registration_test.py` is. In either case, a clean checker result does not
establish that a given file was scanned.

## Reachability diagnostics

A Go literal passed to an unrecognized helper counts as possible evidence
when it contains body markers or a valid Go name pair, including reserved
suffixes such as `#01`. The checker reports unknown because it does not execute
or expand the helper. In a supported Go test record, a selected name pair still
wins when body output is uncertain. Script helpers keep generic name rules.

`specter check --test` cannot verify script body transport from source alone.
TS/JS `console.log`, `info`, `debug`, `warn` and `error`, plus Python `print`
and logging-like method calls, make body selection unknown. This includes
complete literal markers and methods on arbitrary receivers such as
`warnings.warn`. The checker does not read reporter capture settings or join
these calls into a presumed output stream.

A selected pair in a supported TS/JS test title still takes priority over
uncertain body output. Matching that pair gives no reachability diagnostic;
a different selected pair makes the source target unreachable. Go's supported
names also take priority over uncertain body output. Script tests with no possible
output or material helper route remain definite negatives.

Registration support is checked before name selection. A complete literal title
cannot make registration through a condition, short-circuit expression, ordinary
callback or closure supported. These routes remain unknown, as do Go registrations
through `defer` or `go`. Python test functions nested in ordinary functions also
remain unknown. Literal test, subtest and describe callbacks retain their existing
name rules. Conditions are not evaluated, even when they are literal booleans.

Go body output is supported only in the existing straight-line subset. Output
inside an ordinary closure, `defer` or `go` statement makes body selection unknown.
A complete name from supported registration still selects its pair despite that
body uncertainty, including when it selects a different source pair.

Supported Go roots have no receiver, type parameters or results, and exactly one
nonvariadic parameter of the concrete unaliased type `*testing.T`. Their name is
`Test` alone or `Test` followed by a Unicode rune that is not lowercase.
`TestMain(*testing.T)` is a test; `TestMain(*testing.M)` is a harness entrypoint.
Aliased testing imports remain unsupported. Annotations on or inside ineligible
declarations yield unknown at their own source lines; a nearby real test cannot
satisfy them.

The checker forecasts supported static routes; it does not prove that a test
ran or passed. `unreachable_annotation` means no supported static route selects
the exact source spec/AC pair for the enclosing test. Its message names that
pair and the source AC at file:line. `unreachable_annotation_unknown` means
static reachability cannot be determined. Names, output routes or test
registration may exceed the supported forecast; the message does not identify
an exact cause. Both messages retain the source AC and file:line.

Inspect the actual runner report and verify the pairs that ingest selects.
Adding script output does not resolve a static unknown warning. After that
verification, you can suppress both diagnostics for a whole file with
`// @reachable manual` or `# @reachable manual` on its own line. This marker
suppresses both kinds for every source AC in that file.
This also hides definite errors in other tests in the file, including tests
added later. With `zero-tolerance` and `--strict`, a file with one definite
error and one unknown warning changes from exit 1 to exit 0 after adding the
marker. Prefer a small file whose actual report and ingested pairs you have checked.

**Severity** (when the marker is absent):

- With a `settings.annotation` block in `specter.yaml`, `unreachable_annotation`
  is a `warning`. With this diagnostic alone, no strict mode, and no other
  errors, `check --test` exits 0. The block's `permissive` value
  does not change this diagnostic.
- `check --test --strict`, or `settings.strict: true`, promotes the
  `warning` to an `error`, and `check` exits non-zero. It cannot promote a
  diagnostic the manifest suppressed.
- A manifest with no `settings.annotation` block falls back to an older
  `settings.strictness` key, which SSRB-104 deprecates. Its default
  also gives a `warning`. Its value `annotation` suppresses the diagnostic
  even under `--strict`, and its value `zero-tolerance` makes it an `error`
  without `--strict`.

`unreachable_annotation_unknown` is always a `warning`, and `--strict` does
not promote it. The scanner cannot determine the selected runner evidence
because names, output routes or test registration may exceed its limits.

## See also

- `CLI_REFERENCE.md` for `specter coverage` and `specter ingest`.
- `docs/explainer/v0.10-ci-gated-coverage.md` for the two-channel design.
