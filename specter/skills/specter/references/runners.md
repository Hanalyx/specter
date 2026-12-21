# Connect both channels

Read `specter explain annotation` on the installed CLI. Use the exact spec
and AC IDs in real source comments and in runner output. The examples assume
the project defines valid. Keep test paths inside its configured globs.

```go
// @spec orders
// @ac AC-01
func TestOrders(t *testing.T) {
    t.Run("orders/AC-01", func(t *testing.T) {
        if !valid(1) { t.Fatal("rejected one") }
    })
}
```

```ts
// @spec orders
// @ac AC-01
test("orders/AC-01", () => expect(valid(1)).toBe(true))
```

```python
# @spec orders
# @ac AC-01
@pytest.mark.parametrize("quantity", [1], ids=["orders/AC-01"])
def test_one(quantity):
    assert valid(quantity)
```

Use a fresh disposable copy of the selected workspace including the actual
edits, manifest, dependencies and tests. Keep secrets out. Preserve the
original results. Note the exact scope and runner exit, including failures.
Use a new output directory outside discovery. Examples for matching projects:

- Go: `go test -count=1 -json ./... > "$out/tests.json"`, then
  `specter ingest --go-test "$out/tests.json" --output "$out/results.json"`.
- pytest: `python -m pytest --junitxml="$out/tests.xml"`. Import pytest in
  the test. Inspect the testcase name in the XML.
- For Jest 30 with Specter 0.17.0, a test script that invokes Jest can run
  `npm test -- --json --outputFile="$out/jest.json"`. Save the runner exit
  even if the next command succeeds. Run
  `specter ingest --jest-json "$out/jest.json" --output "$out/results.json"`.
  Choose one report per run to avoid counting the same evidence twice.
- For Vitest, older Specter versions or projects that require JUnit, use
  the project's existing JUnit reporter. Confirm the actual XML path.
  Do not install a reporter without permission.
- For XML use `specter ingest --junit "$out/tests.xml" --output "$out/results.json"`.
  Inspect the extracted ID pairs and statuses. A zero exit alone cannot
  confirm that any target was extracted. Keep failed and skipped entries.

In the disposable copy only, use the project's expected results path for
coverage. For the default, copy the fresh file to .specter-results.json
after saving any prior file. A selected result cannot replace a broader
report in the original workspace. For multiple streams follow the manifest.
If isolation is unavailable, stop before a write and report the gap.
