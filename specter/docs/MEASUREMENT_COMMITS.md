# Commits cited as measurement points

Some specs and test fixtures record the commit at which a measurement was
taken. The table pairs each recorded run with the corresponding published revision.
The published trees use descriptive labels for fixture paths and historical defects.

To inspect the published source for a measurement, check out the commit in the
second column. The third column identifies the tree in that commit.

| Cited commit | Release branch commit | Published tree ID |
|---|---|---|
| `71961d37d141eb5ef6daf8944e0b90818c9802df` | `f2e001d4e17978d5c3208726bf2722fcd4842ee6` | `0525db716913b973fea81f24ff0cbe68a901c9a2` |
| `871f4945ee3e0f09af56239a1d9a173b1a9bcaae` | `ac74505d83d23d3b7824d9e9b24a768fb6077a90` | `1cb604790663d9a9a2dbb2db5716da8814b7e1ca` |
| `7879bc2297c9b51165a50f6f241e964436f2a34e` | `d76f5247747bca79e05f48ff19787284ee4fcb64` | `53d79ff1c5cb5eeadc0d7d658bfb2b06663c6924` |
| `36df5454725e611b7ff72f33d14719ce50bc36ac` | `5a1e2ef27da1a5f424825e896ea1ac15b7043b90` | `11ee6c5256cd12922247e0e1c25ed1638b8a58fc` |
| `bf731e88414bdbf1b59c0ab04384bf173425f2ba` | `816d20ae5676c193cbc06afe4b3a285c34c7fc46` | `9b330ef1966391f5db77fa34138ed3c6207691f6` |
| `b922e3d9063261a1924763b90bd3f2aed42b4cd5` | `b17e2adec6f925c3f653852c8a71a2c22dce7607` | `8d327783cc4245aacc6c016a6762d555aa6ab3b0` |
| `83bff2478ec070d9c400bb5b28373aa32c3523ab` | `e4706dffc49a1821b31e02598a627b2dc2d60028` | `3bc13b89885264bf4aade0345a76d2a3ef08b7d9` |

Where each is cited:

| Cited commit | Cited in |
|---|---|
| `71961d3` | `specs/spec-check.spec.yaml` (AC-68 inputs), `testdata/ingest-go-suffix-warning/README.md` |
| `871f494` | `testdata/annotation/transport/README.md`, `testdata/annotation/transport/js/environment.json` |
| `7879bc2` | `specs/spec-ingest.spec.yaml` (5.0.0 changelog entry) |
| `36df545` | `specs/spec-check.spec.yaml` (8.2.0 changelog entry) |
| `bf731e8` | `specs/spec-check.spec.yaml` (6.0.0 changelog entry) |
| `b922e3d` | Go raw-string baseline (spec-check AC-84 and spec-coverage AC-101 through AC-103) |
| `83bff24` | TypeScript and JavaScript baseline (spec-check AC-85 through AC-87 and spec-coverage AC-104) |

The cited IDs are kept as written. They identify the runs that produced the
recorded output, and changing one inside an acceptance criterion's inputs
would be a breaking change to that criterion.

To confirm a row, run `git rev-parse <release branch commit>^{tree}` and compare
the result with the third column.
