# Runner transport evidence

These Linux runs used Specter `871f494`. They are new measurements, not a
replay of an unknown reviewer setup. For the corresponding published commit in the public
history, see [docs/MEASUREMENT_COMMITS.md](../../../docs/MEASUREMENT_COMMITS.md).
Spec-check AC-64 through AC-67 set the
contract. Go tests read the saved reports and manifest. They need no Node or
pytest install.

`manifest.json` keeps testcase names, classnames, both output fields, and suite
output. Null means the field is absent. The ordered pairs come from AC-64 and
AC-65, not the production parser. Duplicate pairs are kept on purpose. Recorded
XML, Go JSON, logs, commands, exits, parser output and ingest results are kept.
Reports, manifests and command records use descriptive temporary directory names.
Tool paths use `/workspace/spec-dd` for Specter and `/workspace/test-runner`
for the separate runner checkout.
Tests extract real testcase subtrees to check each record on its own.

The runs used Node 24.14.1, Jest 29.7.0, jest-junit 17.0.0, ts-jest 29.4.9,
TypeScript 5.9.3, Vitest 4.1.12, Python 3.12.3, pytest 9.0.2 and Go 1.27.3.
`python/requirements.txt` pins the Python packages. Each
`js/*-measured-lock-inventory.json` keeps the public dependency tree from its npm lock,
with versions, hashes and links. Private root fields and unrelated packages
were removed. These files record the runs; they are not npm locks that can
be used to install. The measurements used existing Node package installs, as
recorded in the saved commands. The filtered inventories describe those
installs. The two small install manifests are replay recipes; they pin
direct versions. A fresh install may choose new versions of indirect
packages. Use the saved inventory to check such changes.

To replay, install the Python requirements with Python 3.12.3. Use Go 1.27.3
and Node 24.14.1. Build Specter with `make build`. In two empty install dirs,
copy `js/jest-package.json` or `js/vitest-package.json` to `package.json` and
run `npm install`. Then run:

```sh
SPECTER_PROJECT=/path/to/specter \
JEST_NODE_MODULES=/path/to/jest-install/node_modules \
VITEST_NODE_MODULES=/path/to/vitest-install/node_modules \
GOCACHE=/path/to/writable-go-cache \
python3 testdata/annotation/transport/replay.py --output /new/output/directory
```

`SPECTER` may set the binary path. Every command must exit zero. Every
report and parser result must exist and parse. The script checks each direct
package version. It has no skip paths. Checks also run when Python uses
`-O`. It checks testcase fields and ordered parser pairs against the saved
manifest. It then checks CLI deduplication for each real testcase alone and
for whole reports. The fresh Go stream must select exactly the complete body
control and the named child control, in order. Each Go record is also
ingested alone, including the split and parent negatives. A Go probe is made
and removed inside the chosen checkout, which must be writable. The output
dir must be new.

Paths and times change between runs. Raw files stay intact. Testcase names,
classnames and output fields must match exactly. Only the pytest source dir in
default log prefixes becomes `/REPLAY` on both sides. Suite names and both
suite output fields must also match. Absolute install paths ending in
`node_modules/` become `/NODE_MODULES/`. Absolute source paths ending in
`fixture.test.js`, `fixture.test.ts` or `test_transport.py` become
`/REPLAY/<filename>`. Stack frames and line numbers must match. XML timestamp
and duration attributes are not manifest fields. No channel bytes, markers,
testcase order or duplicate selected pairs are changed.

The pytest source is named `test_transport.py`. CLI tests use
`transport_test.py`, a suffix the CLI already supports. This task adds no
file discovery rules or static pytest parameter names. The runtime parameter
name is only an ingest check.

Before the test phase was frozen, the TS runs were repeated in
`/tmp/runner-transport-resumed-replay`. They used the fixed ts-jest pattern `^.+\.tsx?$`
and the TS-only line `const typescriptCompilerControl: number = 1;`.
The old pattern had too many backslashes, so ts-jest had not run.
The saved TS reports contain the new captures. The old ones remain in the
first temporary run dir. The expected pairs did not change.
