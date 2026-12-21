# Specter

**A type system for specs.** Specter validates `.spec.yaml` files, checks links
between them and connects acceptance criteria to test results. Start with
[one working example](#quick-start) or follow the
[full walkthrough](docs/GETTING_STARTED.md) for an existing project.

## Install

- **VS Code.** Install **Specter SDD**. The extension can use a supported CLI
  on your PATH or download a private copy. To use the CLI in a terminal, run
  **Specter: Add CLI to Shell PATH** from the command palette.
- **Linux or macOS.** On the [release page](https://github.com/Hanalyx/specter/releases/latest),
  choose the `linux` or `darwin` archive for your CPU. Use `amd64` for x86-64
  and `arm64` for ARM64. Extract the `.tar.gz` and put `specter` on your PATH.
  Linux users can also install the matching `.deb` or `.rpm` with their
  package manager.
- **Windows.** Download the `windows_amd64.zip` release for x86-64, extract
  `specter.exe` and add its directory to your user PATH.

Before installing a download, compare its SHA-256 digest with the matching
entry in the release's `checksums.txt`. For example, use `sha256sum` on Linux,
`shasum -a 256` on macOS or `Get-FileHash` in PowerShell.
Open a new terminal and run `specter --version`.

### Build from source

With Git, Go and Make installed, run the following commands.

```bash
git clone https://github.com/Hanalyx/specter.git
cd specter/specter
make build
./bin/specter --version
```

For the examples below, add the full path of the resulting `bin` directory
to your PATH.

## Quick start

Check one rule for creating a user. You need Specter, Go and an empty
directory. The commands below use Bash. For Python and JavaScript examples,
see the [test annotation reference](docs/TEST_ANNOTATION_REFERENCE.md).

### 1. Write a spec

Create `specs/user-create.spec.yaml` with the following content.

```yaml
spec:
  id: user-create
  version: "1.0.0"
  status: draft
  tier: 2
  context:
    system: User service
  objective:
    summary: "Reject a missing user name."
  constraints:
    - id: C-01
      description: "The service MUST reject an empty user name."
      type: technical
  acceptance_criteria:
    - id: AC-01
      description: "Reject an empty user name."
      references_constraints: [C-01]
      inputs: {name: ""}
      expected_output: {accepted: false}
      priority: high
```

Create the workspace manifest, then check the spec.

```bash
specter init
specter check --concrete
```

### 2. Link a test to the criterion

Save this example as `user_test.go`. It includes the function under test so
you can run it without a Go module. In a project, call your own implementation.

```go
package users

import "testing"

func acceptsName(name string) bool {
    return name != ""
}

// @spec user-create
// @ac AC-01
func TestCreateUser(t *testing.T) {
    t.Run("user-create/AC-01", func(t *testing.T) {
        if acceptsName("") {
            t.Fatal("accepted an empty user name")
        }
    })
}
```

The comments link the test source to the criterion. The subtest name carries
the same pair in the Go test report. Keep the hyphen in `user-create` in both
places. To inspect source links before running tests, use
`specter coverage --strictness annotation`.

### 3. Verify a passing result

```bash
go test -json -count=1 user_test.go > go-results.json &&
  specter ingest --go-test go-results.json &&
  specter coverage --strict &&
  specter sync
```

Expect one covered criterion for `user-create` and a passing sync. To see
a failure, change the function to return `true` and run the chain again.
The Go test fails and the chain stops before ingest. The prior Specter
results file still describes the earlier run. Restore the function and
rerun the whole chain before relying on coverage.

For CI, run the project's test suite, ingest the fresh Go JSON or JUnit XML
report, and check coverage and sync. Keep the test exit status as a gate.
See [Getting Started](docs/GETTING_STARTED.md) for the full workflow.

### Start from existing code

In a separate project, preview draft specs before writing them. Replace
`src/` with the directory containing your Go, Python or TypeScript sources.

```bash
specter reverse --dry-run --json src/
specter reverse src/
specter init
```

Review drafts in `specs/` before adopting them. For each `gap: true`, decide
what the system should do and record a testable example. When working with
an AI assistant, ask it to preserve IDs, identify missing constraints and
propose concrete inputs and expected results. Review its proposals before
removing gap flags or implementing changes. See the
[AI prompts](docs/AI_PROMPTS.md) and [schema reference](docs/SPEC_SCHEMA_REFERENCE.md).

## The Pipeline

Run `specter sync` to check a workspace in order. The first failing
stage stops the pipeline. Use the individual commands to investigate.

| Stage | Command in the example | What it checks |
|---|---|---|
| Parse | `specter parse specs/user-create.spec.yaml` | Required fields, IDs and types |
| Resolve | `specter resolve` | Missing dependencies, version ranges and cycles |
| Check | `specter check` | Structural issues such as constraints that no criterion cites |
| Coverage | `specter coverage` | Test evidence and coverage thresholds |

The default coverage mode, `threshold`, requires a results file. Run
`specter ingest` to create `.specter-results.json`. Results can go stale.
Run tests again after a change and ingest their new report.

## Tier-Based Enforcement

Coverage thresholds scale with risk:

| Tier | Examples | Default coverage required |
|---|---|---|
| **T1**, security and money | Auth, payments, encryption | 100% |
| **T2**, business logic | Booking flow, pricing rules | 80% |
| **T3**, utility | Formatters, helpers | 50% |

A spec below its threshold fails at every tier. Set workspace defaults with
`settings.coverage.tier1`, `tier2` and `tier3`. A spec's `coverage_threshold`
overrides its tier default. For the order of checks and their exit codes,
see the [exit codes reference](docs/EXIT_CODES.md).

## The Type System Analogy

These analogies can help you read a spec.

| Type system | Specter equivalent |
|---|---|
| Type definition | Constraint. Defines what's allowed |
| Function signature | Acceptance criterion. Input and expected output |
| Import statement | `depends_on`. A formal contract between specs |
| Type error | Spec conflict. Caught before code runs |
| Unused variable | Orphan constraint. No AC references it |
| Missing null check | Coverage gap. An AC with no test |

---

## Project Structure

```
specter/
  cmd/specter/       CLI entry point (Cobra)
  internal/
    parser/          M1: YAML to validated SpecAST
    resolver/        M2: Dependency graph, cycle detection
    checker/         M3: Orphan constraints, structural conflicts
    coverage/        M4: Spec-to-test traceability matrix
    sync/            M5: CI pipeline orchestrator
    reverse/         M6: Reverse-compile specs from existing code
    ingest/          Test-runner output to .specter-results.json
    diff/            Semantic diff between two specs
    explain/         Read-only reference surfaces
    manifest/        specter.yaml parsing and validation
    migrate/         Schema migration paths
    schema/          Canonical types
  specs/             Specter's own specs (dogfooding)
  testdata/          Test fixtures
  docs/              User documentation
```

---

## Development

```bash
make check           # gofmt-check, go vet, golangci-lint, go test, go build. The CI gate
make dogfood         # run specter against its own specs (annotation-counting gate)
make dogfood-strict  # mechanical eval gate: go test -json + jest, then specter ingest, then coverage --strict
make build-all       # cross-compile for linux/darwin/windows
```

The CLI in `cmd/specter/` handles flags and exit codes. See the [contributor guide](../CONTRIBUTING.md) before changing the toolchain.

---

## Dogfooding

Specter validates its own specs. The dogfood set covers the CLI pipeline and VS Code extension. The strict gate verifies test results with `go test -json`, Jest JUnit output, `specter ingest`, and `coverage --strict`.

## Documentation

| | |
|---|---|
| [Getting Started](docs/GETTING_STARTED.md) | Write and validate your first spec |
| [Assistant skill](docs/AI_SKILL.md) | Install and verify the portable Specter skill |
| [AI Prompts](docs/AI_PROMPTS.md) | Ready-to-use prompts for every stage of the SDD loop |
| [Spec Schema Reference](docs/SPEC_SCHEMA_REFERENCE.md) | Every field in the `.spec.yaml` format |
| [CLI Reference](docs/CLI_REFERENCE.md) | All commands, flags, and exit codes |
| [FAQ](docs/FAQ.md) | Common questions about SDD and Specter |

---

## License

MIT
