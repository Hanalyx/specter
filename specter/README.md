# Specter

**A type system for specs.** Validates, links, and type-checks `.spec.yaml` files the way `tsc` validates `.ts` files.

Specs without validation are just documents. They can contradict each other, reference dependencies that don't exist, have constraints that no test ever covers, and silently rot as code evolves. Specter treats specs as typed artifacts in a dependency graph, subject to the same static analysis you apply to code.

Specter is content-agnostic. A `.spec.yaml` can describe runtime behavior, data invariants, security policy, schema contracts, architecture rules, or any other component contract. The pipeline validates the shape (constraints, ACs, traceability), not the category of rule you are encoding.

```
$ specter sync
Specter Sync

  PASS parse: 15 spec(s) parsed successfully
  PASS resolve: 15 specs, 23 dependencies resolved
  PASS check: 0 warning(s), 0 info
  PASS coverage: 15 spec(s) meet coverage thresholds


All checks passed.
```

---

## Human Intent, AI Execution

Specter's schema is deliberately detailed: constraints, acceptance criteria, tiers, provenance, coverage thresholds. Writing all of that by hand for every module would be impractical, and that was never the intention.

The intended workflow is a collaboration between you and your AI coding assistant:

1. **You provide intent:** a brief description of what a module should do, its key constraints, and any non-obvious judgment calls or trade-offs
2. **The AI writes the spec:** translating your intent into a fully structured `.spec.yaml` file with constraints, ACs, and tier assignments
3. **The AI writes the tests:** derived directly from the ACs in the spec
4. **You review:** the spec and tests are the approval gate; you validate that the AI correctly captured your intent before any implementation begins
5. **The AI implements:** with the spec as the contract and the tests as the verification

Specter validates the artifacts in front of it, not the order you wrote them in. It checks that every spec parses and resolves. It measures coverage from the `@spec` and `@ac` annotations in your tests. By default it counts an annotated criterion only when its test passed, in the results you load with `specter ingest`. It fails `specter sync` when a spec sits below its tier threshold. That makes the rules infrastructure rather than a suggestion.

**The core mission: guide your AI coding assistant through spec, test, implement and eval in the right order, every time, with your intent preserved throughout.**

---

## Install

### VS Code extension (recommended for most users)

Search **Specter SDD** in the Extensions panel. The extension uses a CLI already on your PATH when its version is one the extension supports, and otherwise downloads its own copy under `~/.specter/cli/`. It never replaces a CLI you installed. To call `specter` from a terminal, run **Specter: Add CLI to Shell PATH** from the command palette once; it puts a copy at `~/.specter/bin/specter` when nothing is there.

### CLI, Linux / macOS (tar.gz)

Asset names follow Go's `GOOS`/`GOARCH` conventions (lowercase `linux`/`darwin`, `amd64`/`arm64`), not `uname`'s `Linux`/`x86_64`. This snippet translates and picks the latest version automatically:

```bash
OS=$(uname -s | tr '[:upper:]' '[:lower:]')
ARCH=$(uname -m); case "$ARCH" in x86_64) ARCH=amd64 ;; aarch64) ARCH=arm64 ;; esac
VERSION=$(curl -sL https://api.github.com/repos/Hanalyx/specter/releases/latest | grep '"tag_name"' | head -n1 | cut -d'"' -f4 | sed 's/^v//')
curl -LO "https://github.com/Hanalyx/specter/releases/download/v${VERSION}/specter_${VERSION}_${OS}_${ARCH}.tar.gz"
tar xzf "specter_${VERSION}_${OS}_${ARCH}.tar.gz"
sudo mv specter /usr/local/bin/
specter --version
```

### CLI, Debian / Ubuntu (.deb)

```bash
ARCH=$(dpkg --print-architecture)   # amd64 or arm64
VERSION=$(curl -sL https://api.github.com/repos/Hanalyx/specter/releases/latest | grep '"tag_name"' | head -n1 | cut -d'"' -f4 | sed 's/^v//')
curl -LO "https://github.com/Hanalyx/specter/releases/download/v${VERSION}/specter_${VERSION}_linux_${ARCH}.deb"
sudo dpkg -i "specter_${VERSION}_linux_${ARCH}.deb"
```

### CLI, Fedora / RHEL / openSUSE (.rpm)

```bash
ARCH=$(uname -m); case "$ARCH" in x86_64) ARCH=amd64 ;; aarch64) ARCH=arm64 ;; esac
VERSION=$(curl -sL https://api.github.com/repos/Hanalyx/specter/releases/latest | grep '"tag_name"' | head -n1 | cut -d'"' -f4 | sed 's/^v//')
curl -LO "https://github.com/Hanalyx/specter/releases/download/v${VERSION}/specter_${VERSION}_linux_${ARCH}.rpm"
sudo rpm -i "specter_${VERSION}_linux_${ARCH}.rpm"
```

### CLI, Windows (PowerShell)

```powershell
$version = (Invoke-RestMethod https://api.github.com/repos/Hanalyx/specter/releases/latest).tag_name -replace '^v',''
$asset = "specter_${version}_windows_amd64.zip"
Invoke-WebRequest -Uri "https://github.com/Hanalyx/specter/releases/download/v${version}/${asset}" -OutFile specter.zip
Expand-Archive specter.zip -DestinationPath "$env:USERPROFILE\.specter\bin"
[Environment]::SetEnvironmentVariable("Path", "$env:Path;$env:USERPROFILE\.specter\bin", "User")
specter --version  # restart terminal first, or reload $env:Path
```

### Build from source

```bash
git clone https://github.com/Hanalyx/specter.git
cd specter/specter
make build
./bin/specter --version
```

### Manual download

If you prefer clicking, every asset is listed on the [Releases page](https://github.com/Hanalyx/specter/releases/latest). Naming pattern: `specter_<version>_<os>_<arch>.<ext>`, lowercase OS, `amd64`/`arm64` arch.

---

## The Pipeline

Specter runs four stages in sequence, and `specter sync` runs all four for you. Each stage catches a different class of problem:

```
.spec.yaml files
      │
   [parse]      Schema validation: missing fields, invalid IDs, wrong types
      │
  [resolve]     Dependency graph: cycles, dangling refs, version mismatches
      │
   [check]      Structural analysis: orphan constraints, spec conflicts
      │
  [coverage]    Traceability: ACs without tests, below-threshold tiers

  specter sync  Runs all four in this order. Exits non-zero on any failure.
```

### What each stage catches

**`specter parse`.** Catches malformed specs before anything else runs. Missing required fields, IDs that don't match the allowed pattern, invalid enum values, wrong types. Like a compiler catching syntax errors.

```bash
specter parse

# FAIL specs/auth.spec.yaml
#   error [required] spec: Missing required field 'acceptance_criteria'. Add at least one AC with id (AC-01 format) and description
#   error [pattern] spec.constraints[0].id: Constraint ID must match the C-NN pattern (e.g. C-01, C-02). Use uppercase C followed by a dash and two digits
```

**`specter resolve`.** Builds the dependency graph across all specs and validates it. Catches circular dependencies and references to specs that don't exist. The `did you mean` and `fix` lines that follow a dangling reference are cut from this sample.

```bash
specter resolve

# Spec Graph: 3 specs, 2 dependencies
#
# error [dangling_reference] Spec "spec-auth" depends on "spec-session" which does not exist
# error [circular_dependency] Circular dependency detected: spec-a -> spec-b -> spec-a
```

**`specter check`.** Finds structural problems within and between specs. An orphan constraint, one that no acceptance criterion references, is a constraint that can never be tested. A tier conflict catches a spec whose declared `tier:` disagrees with the deprecated `settings.tier_overrides`. The declared tier governs and the override is not applied. The warning is not cosmetic: `--strict` promotes it to an error, so a disagreement fails a strict build.

```bash
specter check

# warn: settings.tier_overrides is deprecated and resolves no tier. Its value is still compared: one that disagrees with a spec's declared tier warns, and --strict makes that an error. Set tier: in each .spec.yaml file. It is removed at v1.0.0.
# error [orphan_constraint] spec-auth C-04 (security): Constraint C-04 in "spec-auth" is not referenced by any acceptance criterion
# warn [tier_conflict] spec-payments: spec "spec-payments" declares tier: 2 but specter.yaml tier_overrides assigns tier: 1. The declared tier governs; tier_overrides is not applied.
#
# 1 error(s), 1 warning(s), 0 info
```

**`specter coverage`.** Reads `@spec` and `@ac` annotations from your test files and produces a traceability matrix. Enforces tier-based coverage thresholds.

The default strictness is `threshold`, which is outcome-verified: it requires
`.specter-results.json` and refuses without one. On a fresh workspace, run
`specter ingest` first, or pass `--strictness annotation` to count annotations
alone.

```bash
specter coverage --strictness annotation

# Spec ID                                   Tier   ACs      Covered   Coverage   Status
# ----------------------------------------------------------------------------------
# spec-auth                                 T1     6        4         66%        FAIL
#   uncovered: AC-05, AC-06
# spec-payments                             T2     5        5         100%       PASS
```

**`specter sync`.** Runs all four stages and exits 0 only when everything passes. Put this in CI.

---

## Write a Spec

```yaml
spec:
  id: user-registration
  version: "1.0.0"
  status: approved
  tier: 1

  context:
    system: Auth service
    description: >
      Handles new user account creation. Email is the primary identifier.
      Passwords are hashed with bcrypt before storage, never stored in plaintext.

  objective:
    summary: >
      Register a new user with email and password.
      Return a session token on success.
    scope:
      excludes:
        - "Social login (OAuth), separate spec"
        - "Email verification, handled post-registration"

  constraints:
    - id: C-01
      description: "Email MUST be a valid RFC 5322 address"
      type: technical
      enforcement: error
    - id: C-02
      description: "Password MUST be at least 12 characters"
      type: security
      enforcement: error
    - id: C-03
      description: "Passwords MUST be hashed with bcrypt, cost factor ≥ 12"
      type: security
      enforcement: error

  acceptance_criteria:
    - id: AC-01
      description: "Returns 201 with session token when registration succeeds"
      references_constraints: ["C-01", "C-02", "C-03"]
    - id: AC-02
      description: "Returns 422 when email format is invalid"
      references_constraints: ["C-01"]
    - id: AC-03
      description: "Returns 422 when password is shorter than 12 characters"
      references_constraints: ["C-02"]
    - id: AC-04
      description: "Returns 409 when email is already registered"
      references_constraints: ["C-01"]
```

Validate it:

```bash
specter parse user-registration.spec.yaml
# PASS user-registration.spec.yaml — user-registration@1.0.0
```

---

## Annotate Tests

Link test functions to acceptance criteria with source comments. `specter coverage` reads these comments to build the traceability matrix.

```go
// @spec user-registration
// @ac AC-01
func TestRegistration_ValidEmailAndPassword_Returns201(t *testing.T) {
    // ...
}

// @spec user-registration
// @ac AC-02
func TestRegistration_InvalidEmail_Returns422(t *testing.T) {
    // ...
}
```

For `coverage --strict`, the test runner must also expose the same `(spec_id, ac_id)` pair in its output. Put `spec-id/AC-NN` in the test title, or print `// @spec` and `// @ac` from the test body before running `specter ingest`.

---

## Tier-Based Enforcement

Coverage thresholds scale with risk:

| Tier | Examples | Default coverage required |
|---|---|---|
| **T1**, security and money | Auth, payments, encryption | 100% |
| **T2**, business logic | Booking flow, pricing rules | 80% |
| **T3**, utility | Formatters, helpers | 50% |

A spec below its threshold fails at every tier. The tier sets how much coverage is demanded, not how the shortfall is treated: the row reads FAIL whether the spec is Tier 1 or Tier 3. The threshold gate itself exits 1, but it runs after the annotation, zero-tolerance, and approval gates. A run that trips one of those exits 2 or 3 instead. The [exit codes reference](docs/EXIT_CODES.md) carries the full order.

These thresholds are defaults. `settings.coverage.tier1` through `tier3` change them per workspace, and `coverage_threshold` on a spec overrides its tier.

---

## The Type System Analogy

Specs map to programming type concepts one-for-one:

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
    schema/          Canonical types + embedded JSON Schema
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

No package in `internal/` imports the CLI framework; `cmd/specter/` owns flag parsing and process exit. Most are pure: `internal/ingest` is the exception, because reading a test-runner artifact and writing `.specter-results.json` is what it is for.

---

## Dogfooding

Specter validates its own specs. The dogfood set covers the CLI pipeline and VS Code extension. The strict gate verifies test results with `go test -json`, Jest JUnit output, `specter ingest`, and `coverage --strict`.

These figures are outcome-verified: they come from `make dogfood-strict`, which
runs the tests, feeds the results through `specter ingest`, and gates on them. A
coverage number means nothing without its strictness level, because the same
workspace reports differently under each.

Three `hint:` lines about annotations with no matching result precede the report
and are elided below, as are some table rows, marked `...`.

```
$ specter coverage --strict

Spec Coverage Report — 15 specs · 99% avg coverage
  Tier 1: 4/4 passing (100%)
  Tier 2: 9/9 passing (100%)
  Tier 3: 2/2 passing (100%)

Spec ID                                   Tier   ACs      Covered   Coverage   Status
----------------------------------------------------------------------------------
spec-diff                                 T2     19       18        94%        PASS
  uncovered: AC-11
  no test: AC-11
spec-manifest                             T2     72       71        98%        PASS
  uncovered: AC-29
  no test: AC-29
...
spec-check                                T1     46       46        100%       PASS
spec-ingest                               T1     18       18        100%       PASS
...

15 specs: 15 passing, 0 failing
warn: 3 acceptance criterion(s) have no test. settings.annotation.permissive is true, so this does not fail the run
```

---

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
