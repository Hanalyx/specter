# SSRB-107: Keep, replace, or retire `constraint.validation`

Status: NEEDS-DESIGN  
Decided: Pending owner review  
Source: design review of `constraint.validation` before the schema lock

## 1. Request

Decide whether to keep, replace, or retire the optional `constraint.validation` object before the schema lock. The owner wants authors to be able to require or waive verification evidence with an optional boolean named `evidence_required`. An explicit waiver must carry a reason in `evidence_waiver_reason`. The field ships only with a report that reads it. A separate proposal would let a checker compare a criterion's example with a constraint it cites. The two serve different decisions and can coexist.

## 2. Origin

Specter's file-size cap illustrates the problem a reviewer faces. In `spec-check`, C-12 requires the CLI to check the size before reading a test file. AC-20 cites C-12 and also requires a warning with the path and byte count. The CLI test exercises the cap and checks warning text and continued scanning. Reading the file first and then skipping it could produce the same output. The at-cap subtest in `check_test.go` checks for the absence of a skip warning. A silently skipped file could pass that assertion. A reviewer needs to know which observations support each claim.

The reference gives `password / min / 8` and `yaml_features / enum / [anchors, aliases]` as examples of validation. The first leaves the unit open. The second accompanies a requirement to support both YAML features. An enum of allowed values cannot establish support for both. Typing the operand alone leaves both ambiguities unresolved.

## 3. Universality

Verdict: UNCLEAR for a new schema shape. Any project with mandatory constraints needs a way to review them. Specter supplies a real case for reviewing evidence. The integer example below illustrates a separate need for checking examples. Evidence of demand for that check across independent projects is still missing.

## 4. Cost of acceptance

The current schema accepts an optional object with three required members. The Go model preserves the operand as an open value. The reverse compiler emits the object, including numeric bounds captured as strings by the TypeScript adapter. A tighter rule would affect existing drafts, the parser, reverse output, serialized specs, editor tooling, the reference, AI templates, and fixtures. Adopter usage remains unknown.

For a replacement, compare representative old specs and generated drafts with the proposed reader. A legacy rule describes a predicate. Neither its presence nor its absence records an author's evidence policy. Migration must preserve an omitted `evidence_required` unless the author makes a choice. For removal, SSRB-105 offers a precedent for a warning period and migration guidance. A removal plan would also need to retire the writer and preserve the author's intent before dropping the field. Neither path has an approved schedule.

Adding `evidence_required` and `evidence_waiver_reason` reaches the canonical schema, the Go model, the parser's diagnostics, the reference, AI templates, and fixtures. It also needs the per-constraint report as its reader. A field with no reader would enter the locked schema inert, which is the defect this brief exists to fix.

The typed comparison candidate in section 6 adds `comparison` on a constraint and an optional `outcome` on a criterion. Both reach the same places as the evidence fields, plus the starter templates. The requirement to declare `outcome` applies only where a cited constraint declares `applies_to`. Existing criteria need no edit.

## 5. Existing coverage

`references_constraints` links a criterion to a constraint. The checker uses those links to find orphans. Coverage classifies criteria using annotations and, where the mode requires it, test results. These records could support a report listing each constraint, its cited criteria, and their available results. A reviewer would still need to inspect whether the assertions expose each violation.

The stronger test for a file at the cap runs under `spec-sync/AC-14`. Its boundary file supplies the only annotation and the test requires the coverage phase to pass. A report that follows only references to `spec-check/C-12` would miss that evidence. Closing that gap is work for the per-constraint evidence report in section 6, not for this schema change.

C-12 also shows the limit of any link-based report. No test asserts the byte count in the warning, and no test observes whether an oversized file is read. Those gaps were found by inspecting the tests, not by following links. A report can list the criteria and records it found, and give a reviewer a place to start. It cannot show which obligation a test observed.

Specter already records human sign-off on a criterion through `approval_gate` and `approval_date`. SSRB-098 rejected a per-criterion `status` field partly because it overlapped with those fields. Human review of a constraint uses that route first. A criterion names the reviewed obligation, cites the constraint, and carries the approval fields. The report can then say that AC-20 cites C-12 and records human approval on a given date. That statement is traceable. It does not make all of C-12 verified, because the other obligations still need their own evidence. `evidence_required` records an evidence policy for a constraint, not a sign-off, so it does not overlap with the approval fields. The candidate `outcome` names the behavior a criterion specifies, not where the criterion stands in review, so it does not repeat the lifecycle status SSRB-098 rejected.

The spec parser already checks the shape of a validation declaration. It accepts several operand types without tying them to individual rules. The reference and schema description claim deterministic checking by `spec-check`. Correcting that claim is useful under every option.

## 6. Alternatives

**Declare whether evidence is required.** The agreed design uses an optional boolean at `spec.constraints[].evidence_required`. Its scope is verification of the implementation. The constraint keeps its stated force under each choice. For each mandatory constraint, the author should be able to describe an observation that would reveal a violation. If the author cannot identify one, clarify the constraint before deciding whether to require or waive evidence. One test may supply evidence for several obligations. A review or another check can also supply evidence if it could detect the violation.

| Author's declaration | Meaning for review |
|---|---|
| `evidence_required: true` | The author requires evidence. Surface missing evidence when the reviewer has no observation that supports the obligation. |
| `evidence_required: false` | The author explicitly waives the evidence requirement. Show the waiver and exclude the waived constraint from the verified count. A mandatory constraint still binds the implementation. |
| Omitted | The author made no explicit choice. Preserve that distinction when reading and writing existing specs. The default policy for newly authored specs is open. |

**Waiver reason.** When `evidence_required` is `false`, `evidence_waiver_reason` is required and must contain a non-whitespace character. When the policy is `true` or omitted, a reason is rejected, so changing the policy cannot leave a stale waiver behind. The parser checks that a reason exists. The reviewer decides whether it justifies the waiver.

Merge the following members into the existing constraint definition. Add the two property declarations alongside the existing properties. The condition checks key presence so older specs can omit the policy. The reason pattern uses the Unicode White_Space character set. Specter's Go validator accepts a reason consisting of a single nonbreaking space with the shorter `\S` pattern.

```json
{
  "properties": {
    "evidence_required": { "type": "boolean" },
    "evidence_waiver_reason": {
      "type": "string",
      "pattern": "[^\u0009-\u000d\u0020\u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]"
    }
  },
  "if": {
    "required": ["evidence_required"],
    "properties": { "evidence_required": { "const": false } }
  },
  "then": {
    "required": ["evidence_waiver_reason"]
  },
  "else": { "not": { "required": ["evidence_waiver_reason"] } }
}
```

**Author examples.** Each example uses spec-check C-01 as it reads today. Only the evidence fields differ. The description, type, and enforcement are the same in all three, so the policy cannot change what C-01 requires.

Example 1 requires evidence. The report can say that evidence is required and list the records it found. Establishing what those records support takes an observation, such as a test that builds specs with known orphans and compares the reported set with the expected set.

```yaml
constraints:
  - id: C-01
    description: "MUST detect all orphan constraints in every spec (constraints with no AC reference)"
    type: technical
    enforcement: error
    evidence_required: true
```

Example 2 waives evidence. The reason is illustrative. C-01 still binds the implementation.

```yaml
constraints:
  - id: C-01
    description: "MUST detect all orphan constraints in every spec (constraints with no AC reference)"
    type: technical
    enforcement: error
    evidence_required: false
    evidence_waiver_reason: "The cross-spec fixture is pending. The release owner accepts the gap for this release."
```

Example 3 declares no policy. This is the current text of C-01. An existing spec reads this way without an edit and without an implied waiver.

```yaml
constraints:
  - id: C-01
    description: "MUST detect all orphan constraints in every spec (constraints with no AC reference)"
    type: technical
    enforcement: error
```

The rejected example waives evidence without a reason.

```yaml
constraints:
  - id: C-01
    description: "MUST detect all orphan constraints in every spec (constraints with no AC reference)"
    type: technical
    enforcement: error
    evidence_required: false
```

**What the parser and report must show.** Each example was checked against the fragment above merged into the current constraint definition. Python `jsonschema` and the Go library the parser uses gave the same results. The report rows are candidate acceptance criteria for the per-constraint evidence report.

| Example | Parser result | What the report shows |
|---|---|---|
| 1, `true` | Accepted | Evidence required. Show the linked criteria, available run results and dated criterion approvals. Identify missing records. The reviewer judges which obligations those records support. |
| 2, `false` with a reason | Accepted | Waived, with the reason visible. The constraint is excluded from the verified count. |
| 3, omitted | Accepted | No policy declared. The constraint counts as neither verified nor waived. Linked criteria and their results still appear. |
| Rejected, `false` without a reason | Rejected with a required error naming `evidence_waiver_reason` | None. The spec fails schema validation. |

**Report display.** When a record supplies a test name and path, the report shows them, so the reviewer has something to open. A source annotation and an ingested run result carry separate labels, so the display shows what was actually observed. A constraint that no criterion cites still appears, with "Cited by: none" and its declared policy, so the constraint most in need of attention stays in the reviewer's inventory. Under `true`, a missing run result is listed as missing. A criterion without `approval_gate` shows "Approval: not gated" as context. The absence of a dated approval counts as missing only when the criterion sets `approval_gate`.

A reason with `true` or with no policy is also rejected, but the Go library reports only `'not' failed` at the constraint. The parser classifies that message as a generic `validation` error, so the author would not learn which field to remove. The parser needs its own message naming `evidence_waiver_reason` and the policy. This is part of the diagnostic cost in section 4.

`specter parse --json` must keep each policy as the author wrote it. An explicit `true` is printed. An explicit `false` is printed with its reason, unchanged. An omitted policy prints neither key, not `false` and not `null`. A plain boolean cannot hold all three states, so the Go model needs a nullable value. Each printed constraint must validate against the schema again.

For example, waiving runtime evidence for C-02's maximum of 20 would still leave a declared example of 22 in conflict with C-02. A schema-level example check would apply independently of the waiver. The existing `enforcement` field governs diagnostic severity. It cannot express the author's choice about evidence.

**Keep the object as descriptive metadata.** Preserve existing drafts and describe exactly what the parser accepts. Identify who uses the structured metadata and what they can decide from it before locking in that meaning.

**Retire the object.** Authors can state observable obligations in constraints and link focused criteria to them. A criterion can describe evidence such as a byte count in a warning or a read that must never occur. This approach relies on review to catch contradictions in examples.

**Bind a typed predicate to a named example value.** Consider the predicate and the example it reads in the same decision. The existing `inputs` and `expected_output` maps can already contain integers. One candidate is to type only a value targeted by a predicate. Requiring a type declaration for every example key would have a wider migration cost. `comparison` is a working name for this candidate.

| Candidate contract element | Requirement and rationale |
|---|---|
| Target | A top-level key in the citing criterion's `inputs` or `expected_output`. This gives the checker one value to inspect in each citing example. |
| Operation and operand | A `type` plus inclusive `minimum` and `maximum`. An exact value uses equal bounds. String length would require its own operation and unit. |
| Applicability | An optional `applies_to`, either `success` or `rejection`. Omitted, the comparison applies to every citing criterion. |
| Check result | Distinguish a satisfied comparison, a violated comparison, an inapplicable comparison, and an example the checker cannot evaluate. A missing target or wrong type cannot establish satisfaction. |

**Criterion outcome.** A criterion's `expected_output` does not show whether it describes a success or a rejection. Specter's starter template puts error responses in `expected_output`, such as `status: 400` with an `error_message`, and its `error_cases` entries are prose. A missing key could be an intentional rejection or a typo, so the checker cannot infer intent from field names. The candidate adds an optional `outcome` to each criterion, either `success` or `rejection`. Each field then has one job. `references_constraints` records why the criterion matters to the constraint. `outcome` records what the operation does with the criterion's inputs. `applies_to` decides whether a comparison runs. A rejection does not switch off every comparison, because a comparison can apply to rejections.

Worked example for review: an operation returns integer `y = x + x` and rejects an input whose double would exceed 20.

```yaml
constraints:
  - id: C-01
    description: "When the operation succeeds, the returned integer y MUST be at least 1."
    comparison:
      applies_to: success
      target: { source: expected_output, key: y }
      type: integer
      minimum: 1
  - id: C-02
    description: "When the operation succeeds, the returned integer y MUST be at most 20."
    comparison:
      applies_to: success
      target: { source: expected_output, key: y }
      type: integer
      maximum: 20
  - id: C-03
    description: "The operation MUST reject an input whose double would exceed 20, with error out_of_range."
  - id: C-04
    description: "When the operation rejects an input, the response status MUST be 400."
    comparison:
      applies_to: rejection
      target: { source: expected_output, key: status }
      type: integer
      minimum: 400
      maximum: 400

acceptance_criteria:
  - id: AC-01
    description: "Doubling 10 returns 20."
    outcome: success
    inputs: { x: 10 }
    expected_output: { status: 200, y: 20 }
    references_constraints: [C-01, C-02]
  - id: AC-02
    description: "Doubling 11 is rejected because 22 exceeds the maximum."
    outcome: rejection
    inputs: { x: 11 }
    expected_output: { status: 400, error: out_of_range }
    references_constraints: [C-02, C-03, C-04]
```

| Citing criterion declares | Expected checker result |
|---|---|
| AC-01, `y: 20` | C-01 and C-02 pass. |
| AC-01, `y: 22` | C-02 is violated. The diagnostic names AC-01, C-02, `expected_output.y`, the observed 22, and the inclusive maximum 20. |
| AC-01, `y: "20"` or `y: 20.5` | C-01 and C-02 report that `expected_output.y` must be an integer. The checker does not coerce the value. |
| AC-01, `y: 20.0` | C-01 and C-02 pass. |
| AC-01, `expected_output: { status: 200, yy: 20 }` | C-01 and C-02 apply, because AC-01 declares success. Both report that they cannot evaluate AC-01, because `expected_output.y` is missing. |
| AC-02, `status: 400` | C-04 passes. C-02 is cited, and its comparison is inapplicable to a rejection. |
| AC-02, `status: 200` | C-04 is violated. The diagnostic names AC-02, C-04, `expected_output.status`, the observed 200, and the required 400. C-02 stays inapplicable. |
| AC-02, `y: 22` added | C-02 stays inapplicable, and the report says why. C-04 still runs. |
| AC-02 without `outcome` | C-02 and C-04 are outcome-scoped, so the checker reports that AC-02 must declare an outcome. The diagnostic names AC-02 and each scoped constraint. |

AC-02 cites C-02, and adding `y: 22` still leaves C-02's success-scoped comparison inapplicable, because AC-02 declares a rejection. The misspelled `yy` row shows the other side. A success that lacks `y` is reported as a value the checker cannot evaluate, not skipped. The checker reads applicability from `outcome` and `applies_to`, never from which keys are present.

The candidate rules behind those results:

- **Omitted outcome.** `outcome` stays optional for existing criteria. A criterion that cites a comparison with `applies_to` must declare its outcome. No default is assigned, so an existing rejection example is never read as a success. A comparison without `applies_to` runs on every citing criterion.
- **Fields a rejection returns.** A bound on a successful value says nothing about which fields a rejection may return. If returning `y` on rejection is forbidden, that needs its own declared rule.
- **Integer values.** `integer` follows JSON Schema value semantics. `20` and `20.0` are integers. `20.5` and `"20"` are not. Python `jsonschema` and the Go library the parser uses give the same results for whole, fractional, and quoted numbers, so the result does not depend on how the YAML decoder represents the number.
- **Two outcomes.** Start with `success` and `rejection`. Add a third when a real spec demonstrates the need.
- **No applicable examples.** If every criterion citing C-02 is a rejection, the report shows that C-02's comparison has zero applicable examples. That is a gap even with no failed comparison.

The feature checks supplied example values only. For `x = 3, y = 8`, C-01 and C-02 pass even though the arithmetic is wrong. The author still defines the input domain and the behavior outside it. Application tests supply runtime evidence.

**Compare two fields of one example.** Some constraints relate two values in the same example, so a constant bound cannot express them. Consider a separate grading spec whose C-01 reads "A submission passes if and only if its score meets or exceeds the pass mark." The pass mark varies by course, so each example supplies it.

| Criterion | `score` | `pass_mark` | `passed` |
|---|---|---|---|
| AC-01 | 80 | 100 | false |
| AC-02 | 60 | 50 | true |

The candidate rule is an equality: `passed` must equal the result of `score >= pass_mark`. The rule catches a contradictory verdict in either direction:

- `score: 60`, `pass_mark: 50`, `passed: false` contradicts C-01, because 60 >= 50 is true.
- `score: 60`, `pass_mark: 80`, `passed: true` contradicts C-01, because 60 >= 80 is false.

Each value has a valid type, so a type check alone accepts both contradictions. The syntax should state the rule as an equality. A form that reads as a condition, such as `when`, could be read as skipping the check when the comparison is false. That would skip the case that motivates the rule. A rule also need not state an exception for an input the schema already rejects. An implementation may guard such an input defensively without authors having to represent it.

The rule checks the verdict, not how the score was computed. With a pass mark of 70, `66.67` and `66.7` are both below it, so either is consistent with `passed: false`. Checking how a value was computed or rounded needs a separate rule.

Three example shapes affect what a comparison can reach:

- **Key names.** A comparison names the keys its examples use. If two specs spell the same value differently, such as `pass_mark` and `threshold`, each comparison uses its own spelling.
- **Values inside strings.** An example that writes `config: "pass_mark: 50"` holds the value inside a string. A target key cannot reach it until the value becomes its own key.
- **Several cases in one example.** An example may hold cases under prefixed keys, such as `case_a_score` and `case_b_score`. A comparison can target `case_a_score` directly. Applying the same rule to both cases requires separate targets or a shared example structure.

**Exact equality for scalar values.** Exact equality is useful when a scalar value is part of the contract. The schema already allows strings and nulls under `expected_output`. The candidate adds `const`, with JSON Schema `const` semantics, as an alternative to `type` with bounds. A separate export spec shows it:

```yaml
constraints:
  - id: C-01
    description: "A successful export MUST write nothing to stderr."
    comparison:
      applies_to: success
      target: { source: expected_output, key: stderr }
      const: ""
  - id: C-02
    description: "A title with no reviews must have a null rating. A title with reviews must have a numeric rating, including zero."

acceptance_criteria:
  - id: AC-01
    description: "Exporting a valid catalog writes the file and no diagnostics."
    outcome: success
    expected_output: { exit_code: 0, stderr: "" }
    references_constraints: [C-01]
```

| AC-01 declares | Expected checker result |
|---|---|
| `stderr: ""` | C-01 passes. |
| `stderr: " "` or `stderr: warning` | C-01 is violated. The diagnostic names AC-01, C-01, `expected_output.stderr`, the observed value, and the required empty string. |
| `stderr: null` or `stderr: "null"` | C-01 is violated. Neither value is the empty string. |
| `stderr:` with no value | YAML decodes the value as null, so C-01 is violated. The diagnostic shows the decoded null, so the author can see the cause. |
| `stderr` removed | C-01 cannot evaluate AC-01, and the diagnostic names `expected_output.stderr`. |

The comparison does not coerce values. `""`, `null`, `"null"`, `0`, and `false` are distinct. `0` equals `0.0`, matching the integer rule above. Python `jsonschema` and the Go library the parser uses gave the same result for each pair. A presence check runs before equality, because `const: null` alone cannot tell an explicit null from a missing key.

Exact equality does not fit free-form prose. Suppose an example expects `summary: "Returns the two active titles"`. A `const` on that string rejects a wrong count, but it also rejects "Returns only the two active titles," a valid paraphrase. That feedback would mislead the author. Use exact equality on keys whose literal content is the contract, and keep descriptions for behavior that needs a human reader. `evidence_required` stays independent of value type. An example can satisfy C-01 while the implementation still prints a warning, and only a runtime observation shows that.

**Open question: two successes that require different values.** C-02 shows a case that `outcome: success` alone may not decide.

```yaml
acceptance_criteria:
  - id: AC-02
    description: "A title with no reviews has no rating."
    outcome: success
    inputs: { review_count: 0 }
    expected_output: { rating: null }
    references_constraints: [C-02]
  - id: AC-03
    description: "A title whose every review gave zero stars has a rating of 0."
    outcome: success
    inputs: { review_count: 4, total_stars: 0 }
    expected_output: { rating: 0 }
    references_constraints: [C-02]
```

Both criteria are successes, and both cite C-02. A success-scoped `const: null` on C-02 would reject AC-03, a valid example. Another value in the example, `review_count`, decides which result applies. The brief does not choose syntax for that condition. Any candidate should handle these cases:

1. AC-02 and AC-03 as written are both satisfied.
2. AC-02 with `rating: 0` is violated. The diagnostic explains that a title with no reviews must have a null rating.
3. AC-03 with `rating: null` is violated. The diagnostic explains that a title with reviews must have a numeric rating, including zero.
4. AC-02 with `rating` removed cannot be evaluated, and the diagnostic names `expected_output.rating`.
5. AC-02 with `rating: "null"` or `rating: false` is violated.

A condition must not hide a violation, which is why the field comparison above is stated as an equality. The deciding value may also sit inside a nested map, while the contract table limits a target to a top-level key. A condition would then either read a nested path or require the author to add a top-level key.

## 7. Decision

NEEDS-DESIGN. Ship the policy with or after the per-constraint evidence report, which displays each constraint's policy using the rows in section 6. The release test starts with an existing constraint, shows “No policy declared,” adds a waiver and checks its displayed reason, then switches to required evidence and removes the reason. With no linked result or dated approval, the final report must identify the missing evidence. Section 3 leaves demand for typed comparisons open, and section 5 describes the limits of evidence links. Before adopting a schema change for the evidence policy or the typed comparison, settle the default for new specs, test the migration cases in section 4, and review the typed comparison, including the outcome-scoped worked example and the open question on two successes in section 6. Section 7.1 recommends retiring `validation`. That recommendation does not depend on either proposal.

### 7.1 Recommendation: retire `constraint.validation`

This is a recommendation for the maintainer's decision. It does not change the status above.

**The deciding question.** What can a reader reliably learn from `constraint.validation` that the constraint and its linked criteria do not already say? The object can preserve source details, but a reader cannot consistently interpret them without the original context. Running `specter reverse` on small synthetic Go, TypeScript, and Python sources shows why.

- **`field` has no defined referent.** The schema says only "The field this validation applies to." Reverse writes the source-language name, so one input appears as `Password` from a Go struct and as `password` from a Zod schema. The reference examples use an input name, `password`, and a spec concept, `yaml_features`. A reader cannot tell whether `field` names an input, an implementation field, or an example key.
- **`value` is not tied to `rule`.** Reverse writes numeric bounds as strings, such as `"8"`. It writes an enum as one string, such as `"admin member"`, even though the schema allows a list.
- **Normalization can change the meaning.** Reverse maps both Go `gt=17` and `gte=17` to `rule: min` with `value: "17"`, although they disagree about whether 17 is valid. A reader cannot tell which one the source meant. The schema cannot state a strict bound.
- **No command evaluates it.** The parser validates the object's required fields and allowed types. It does not check that the operand makes sense for the rule, so `rule: min` with `value: "seventeen"` parses. No command evaluates the rule against application data.
- **In some generated specs, the object repeats the description.** "password MUST have minimum value/length of 8" already says what `password / min / 8` says.

Authors can lose detail the object holds alone. Python `Field(min_length=8)` produces "password MUST satisfy min_length constraint", with the 8 only in the object. Go `gt=17` produces "Age MUST satisfy gt constraint", with the 17 only in the object. That is a gap in how reverse builds descriptions, and closing it is part of the retirement.

**Why not keep it as metadata.** Locking the object at v1.0.0 would freeze an undefined `field` and an untyped `value`. Every later reader would have to accept every current reading, including the wrong strictness above. Correcting the schema description is still useful while the object exists, but it does not give the object a meaning.

**Why not replace it.** The typed comparison in section 6 targets a key in a citing criterion's example. `validation.field` does not name an example key, so no validation object converts mechanically into a comparison. The comparison answers a different question: is an example consistent with a declared rule? `evidence_required` answers another: is evidence required or waived? Neither establishes that the implementation obeys the constraint. Neither depends on retiring `validation`, so each should be decided on its own merits, not as a successor.

**Effect on existing specs.** Following SSRB-105, retire the object in two steps.

1. **Deprecation release, to be selected by the maintainer: accept and warn.**
   - The parser still accepts the object and returns a warning for each affected constraint. The parser performs no I/O, so the CLI displays the warning, once per affected constraint. The warning gives the spec ID, the constraint ID, the field, the rule, the value, and the migration action, and says the object leaves the schema at v1.0.0.
   - An otherwise valid spec still exits 0. `specter parse --json` keeps the legacy object in its output and emits valid JSON.
   - The schema description and the reference call the object deprecated and stop claiming that `spec-check` evaluates it. The `spec-check` assumption that validation rules enable deterministic checking is removed.
   - `specter reverse` stops writing the object. Each newly generated description preserves the field, the operand, and the exact operation, for example "Age MUST be greater than 17" for `gt=17` and "Age MUST be at least 17" for `gte=17`. Reverse still extracts the field, rule, and value, because gap detection matches on the field name.
2. **v1.0.0: remove.** The object leaves the canonical schema and the Go model. A spec that still carries it fails to parse with a message that names `validation`, the constraint, and the fix, rather than a generic unknown-property error.

- **Authored specs.** The author moves anything the object adds into the description, or into a criterion's example if a checker should read it. The warning shows the object's content, so nothing is lost silently. No automatic conversion is proposed, because `field` has no defined target.
- **Generated specs.** A draft generated before the change becomes an authored spec once committed and follows the same path. Where its object leaves strictness or units ambiguous, such as `min: "17"`, the author consults the original source before rewriting the description. A draft generated after the change carries no object.
- **Code and tests.** The change reaches the writer in `internal/reverse/reverse.go`, the enum check in `internal/schema/validate.go`, the parse hint in `internal/parser/humanize.go`, and the Go model. No parser fixture or reverse test asserts the emitted object today. New tests cover the warning, the description wording, and the removal message.

**What the maintainer decides.** Whether to accept the retirement, and which release carries the warning. Accepting it does not decide the evidence policy or the typed comparison.

## 8. Reconsideration triggers

- An adopter provides a spec where a typed example check catches a meaningful error and identifies who acts on the diagnostic.
- A consumer demonstrates a decision it makes from the current validation object and supplies a fixture for compatibility review.
- A trial report using existing criterion links and results shows which evidence a reviewer can identify and which obligations still need a separate observation.

## 9. References

- [Constraint validation examples](../SPEC_SCHEMA_REFERENCE.md#constraint-validation-object) and [canonical schema](../../internal/parser/spec-schema.json)
- [Checker constraints and criteria](../../specs/spec-check.spec.yaml), [CLI assertions for AC-20](../../cmd/specter/check_test.go), and [sync assertions for AC-14](../../cmd/specter/sync_test.go)
- [Criterion verdicts](../../internal/coverage/verdict.go) and [orphan detection](../../internal/checker/check.go)
- [Reverse compiler](../../internal/reverse/reverse.go) and [TypeScript adapter](../../internal/reverse/adapter_typescript.go)
- [SSRB-105, registry retirement](SSRB-105.md), [SSRB-098, per-criterion status](SSRB-098.md), and [schema triage policy](../TRIAGE_DISCIPLINE.md)
