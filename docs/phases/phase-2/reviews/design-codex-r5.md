Cross-model: YES (author: anthropic/claude-opus-5-5, reviewer: openai/gpt-6.3-astra, command: codex)
Scope: design (round 5)
Dimensions: architecture
Diff: n/a (design review of the revision `1aed05f..709f78e`)
Timing: on time
cli: codex · resolved_model: gpt-6.3-astra · status: ok

Both Round 4 findings are **resolved in the design and plan**. I found two new P2 approval blockers and no new P1 findings.

## Round 4 confirmation

| Item | Rank and dimension | Status | Evidence |
|---|---|---|---|
| 1. Capture fingerprint misses refusal ports | P2 · architecture | **Resolved** | The fingerprint now tracks listener presence, version, and HTTPS filter chains on refusal ports. The plan tests that a change on the refusal port alone invalidates the attempt. [Design §7.1](/Users/ddoyle/Development/claude/kgateway-route-conformance/docs/phases/phase-2/design.md:201) · [Plan 2.4](/Users/ddoyle/Development/claude/kgateway-route-conformance/docs/phases/phase-2/implementation-plan.md:55) |
| 2. Contradictory HTTPS refusal expectations | P2 · correctness | **Resolved** | The refusal and its control must use HTTPS. A refusal cannot assert a certificate. Both rules apply to each minor’s effective expectation, including overrides, and the plan adds negative fixtures. [Design §5.1](/Users/ddoyle/Development/claude/kgateway-route-conformance/docs/phases/phase-2/design.md:151) · [Plan 2.3](/Users/ddoyle/Development/claude/kgateway-route-conformance/docs/phases/phase-2/implementation-plan.md:44) |

## New approval blockers

1. **P2 · correctness · A TLS refusal can carry an unverified backend claim.** The new rules exclude `certificate` on `tls-refused` but leave the HTTP routing fields unspecified. The existing schema explicitly excludes `route`, `rule`, `backend`, `backends`, `listener`, and `chain` for `no-listener`. Without the equivalent restriction for `tls-refused`, the loader can label an asserted backend as proven while the evaluator passes on the refusal outcome alone. Apply the same exclusions to `tls-refused` in base expectations and overrides. [Design §5.1](/Users/ddoyle/Development/claude/kgateway-route-conformance/docs/phases/phase-2/design.md:151) · [Case schema](/Users/ddoyle/Development/claude/kgateway-route-conformance/schema/v1alpha1/case.schema.json:252) · [Loader evidence assignment](/Users/ddoyle/Development/claude/kgateway-route-conformance/build.go:558) · [Runner evaluator](/Users/ddoyle/Development/claude/kgateway-route-conformance/runner/internal/classify/evaluate.go:36)

2. **P2 · architecture · The coverage job has no specified input for assembling the capture bundle.** The accepted snapshot lives in the runner shard that served the request. The workflow specifies uploads for reports and failure diagnostics, while the separate coverage job is responsible for building the archive. The plan never specifies how sanitized captures move between those jobs. Define a per-shard handoff that exports and uploads sanitized captures on the runner, then assembles them in coverage. Make the CI acceptance check exercise assembly across multiple shards, including an empty shard. [Design §4.3](/Users/ddoyle/Development/claude/kgateway-route-conformance/docs/phases/phase-2/design.md:123) · [Design §7.1](/Users/ddoyle/Development/claude/kgateway-route-conformance/docs/phases/phase-2/design.md:196) · [Design §7.5](/Users/ddoyle/Development/claude/kgateway-route-conformance/docs/phases/phase-2/design.md:240) · [Plan 2.4](/Users/ddoyle/Development/claude/kgateway-route-conformance/docs/phases/phase-2/implementation-plan.md:59)

No files were edited. The green baseline is author-reported. I did not rerun tests or kind.

## Triage
| # | Finding | Dimension | Source | Decision | Note |
|---|---|---|---|---|---|
| 1 | `tls-refused` can carry routing fields | correctness | reviewer | accept | §5.1: same exclusions as `no-listener`; negative fixture |
| 2 | No handoff of captures from shards to coverage | architecture | reviewer | accept | §7.5: per-shard sanitized upload, assembly in coverage; CI check with an empty shard |
