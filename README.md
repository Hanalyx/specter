# Spec-Driven Development

**Which requirements did your passing tests miss?**

A bakery can pack 20 cookies per order. Checkout accepts 20, and the test
passes. Would checkout also accept 21?

With **Spec-Driven Development (SDD)**, you write down both outcomes before
you or your AI assistant implement the rule. **Specter** connects each
acceptance criterion to its tests and their results. In VS Code, you can see
which case still needs a test. In CI, you can block a change when coverage
falls below the threshold you set.

[Try Specter](specter/README.md#quick-start) ·
[Install the VS Code extension](https://marketplace.visualstudio.com/items?itemName=Hanalyx.specter-vscode) ·
[Read the book](sddbook/INDEX.md)

## The Core Loop

![Write the spec, review tests for both sides of the limit, implement the rule, then verify both results. Repeat when the rule changes.](.github/media/core-loop.svg)

Give each example an ID in the spec. Link the test to that example with
`@spec` and `@ac` comments. Include the same IDs in the test name so Specter
can match the result to the criterion when it reads the test report.

| Criterion | Expected behavior | Go subtest name |
| --- | --- | --- |
| `AC-01` | Accept an order for 20 cookies | `order-limit/AC-01` |
| `AC-02` | Reject an order for 21 cookies | `order-limit/AC-02` |

## Quick Start

[Install the CLI](specter/README.md#install) and
[run a complete example](specter/README.md#quick-start) in an empty directory.
The example includes a spec, Go code and a test.

In a Go project with a spec and linked tests, run these commands from the
project root in Bash. The `&&` operators stop the sequence if a step fails.

```bash
go test -count=1 -json ./... > run.json &&
  specter ingest --go-test run.json &&
  specter sync
```

By default, a criterion needs a passing result to count toward coverage.
If you see a missing result, check that the report includes the spec and
criterion IDs. Source comments alone do not appear in Go's test report.

### What Specter checks

| Command | What it checks |
| --- | --- |
| `specter parse` | Required fields and IDs in each spec |
| `specter resolve` | Dependencies, cycles and version compatibility |
| `specter check` | Structural problems such as constraints with no linked criteria |
| `specter coverage` | Which criteria have tests and recorded results |
| `specter sync` | All four checks, including the coverage threshold for each spec |

For other test runners, see the [test annotation reference](specter/docs/TEST_ANNOTATION_REFERENCE.md)
and [CLI reference](specter/docs/CLI_REFERENCE.md).

## Working with an AI assistant

Start with a rule and ask for examples you can review before the assistant
changes the code. Try this prompt in a checkout project.

> Each order ships in one box that holds up to 20 cookies. Write a Specter
> spec and Go tests for the largest order we accept and the smallest order
> we reject. Link each test to its criterion. Show me the spec and tests
> before you change checkout.

Check that the examples capture your intent. If the assistant rejects 20,
correct the boundary before it writes the implementation. Once you approve
the examples, ask it to implement the rule, run the tests and verify the
results with Specter.

[Browse AI prompts for each step](specter/docs/AI_PROMPTS.md)

## Mastering Spec-Driven Development

> *"Specs are not a crutch for weak models. They are safety equipment for powerful ones."* <!-- doc-style: allow --><!-- verbatim quotation from sddbook/MODULE_01/CHAPTER_01.md -->
>
> Mastering Spec-Driven Development, Chapter 1

[Read the book](sddbook/INDEX.md) to learn how to turn ambiguous requests
into testable rules and share those decisions across teams and AI sessions.

## License

[MIT](LICENSE)
