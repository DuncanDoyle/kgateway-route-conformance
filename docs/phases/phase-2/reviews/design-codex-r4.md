Cross-model: YES (author: anthropic/claude-opus-5-5, reviewer: openai/gpt-6.3-astra, command: codex)
Scope: design (round 4)
Dimensions: architecture
Diff: n/a (design review of the revision `604d525..1aed05f`)
Timing: on time
cli: codex · resolved_model: gpt-6.3-astra · status: ok

**Revise before approval.** All five round-three items are resolved in `1aed05f`. I found two new P2 blockers and no new P1.

## Round-three disposition

| Item | Rank and dimension | Status | Evidence |
|---|---|---|---|
| r1-9 | P2 architecture | Resolved | The exporter applies recursive field allow-lists and checks typed extensions wherever they occur. The credential fixture covers an unlisted field in an allowed extension and `typed_per_filter_config`. [Design §7.3](/Users/ddoyle/Development/claude/kgateway-route-conformance/docs/phases/phase-2/design.md:223) |
| New 1 | P2 correctness | Resolved | Settling compares the presented certificate, the report preserves expected and observed identity, and the plan tests changing certificates with identical HTTP results. [Design §5.2](/Users/ddoyle/Development/claude/kgateway-route-conformance/docs/phases/phase-2/design.md:166) · [Plan 2.3](/Users/ddoyle/Development/claude/kgateway-route-conformance/docs/phases/phase-2/implementation-plan.md:45) |
| New 2 | P2 correctness | Resolved | The invalid-matcher fixture has a valid final route write and a `match` control. The design requires the exact fixture to pass the real gate on every pin and makes any strict-profile requirement or case omission an owner decision. [Design §9](/Users/ddoyle/Development/claude/kgateway-route-conformance/docs/phases/phase-2/design.md:280) |
| New 3 | P2 architecture | Resolved | The archive retains generated Namespaces and marker Services, including Service ports. The feasibility check resolves the marker backend and port from the archive alone. [Design §7.3](/Users/ddoyle/Development/claude/kgateway-route-conformance/docs/phases/phase-2/design.md:224) · [Plan 2.4](/Users/ddoyle/Development/claude/kgateway-route-conformance/docs/phases/phase-2/implementation-plan.md:54) |
| New 4 | P2 architecture | Resolved | `release.yaml` maps each minor to its corpus digest. Publication recomputes those digests from the tag and checks the corresponding reports and captures. The fixture exercises an override that yields different digests. [Design §8.1](/Users/ddoyle/Development/claude/kgateway-route-conformance/docs/phases/phase-2/design.md:254) · [Plan 2.5](/Users/ddoyle/Development/claude/kgateway-route-conformance/docs/phases/phase-2/implementation-plan.md:66) |

## New approval blockers

1. **P2 · architecture · The capture fingerprint can accept a dump that contradicts a passing `no-listener` result.** Phase 2 exports the gate snapshot and uses the existing post-probe fingerprint to decide whether it still represents the accepted attempt. `PlanFor` excludes ports probed only for `no-listener`, and `FingerprintOf` checks listeners only on planned ports. The refusal probe checks listener absence in a later dump. If the same Pod loses a listener on the refused port while its other listeners stay unchanged, the probe can pass and the archive can still show that listener as active. Track listener presence and version on refusal ports in the snapshot fingerprint, independently of the gate’s requirement for an active listener. Test the transition on the same Pod with all other versions held steady. [Design §7.1](/Users/ddoyle/Development/claude/kgateway-route-conformance/docs/phases/phase-2/design.md:194) · [Design §7.2](/Users/ddoyle/Development/claude/kgateway-route-conformance/docs/phases/phase-2/design.md:212) · [gate.go:107](/Users/ddoyle/Development/claude/kgateway-route-conformance/runner/internal/gate/gate.go:107) · [gate.go:155](/Users/ddoyle/Development/claude/kgateway-route-conformance/runner/internal/gate/gate.go:155) · [nolistener.go:68](/Users/ddoyle/Development/claude/kgateway-route-conformance/runner/internal/nolistener/nolistener.go:68)

2. **P2 · correctness · The HTTPS schema leaves contradictory refusal expectations valid.** Section 5.1 restricts `sni` and `certificate` to HTTPS, but gives `tls-refused` no corresponding scheme restriction. It also permits `certificate` on any HTTPS expectation even though the refusal proof requires that no ServerHello arrived. The current schema explicitly excludes incompatible evidence fields from negative outcomes. Without equivalent rules, a consumer can load an HTTP request that expects a TLS refusal or a refusal that claims a certificate was presented. Require `scheme: https` for the refusal and its control, prohibit `certificate` on `tls-refused`, and validate these constraints for the effective expectation on every applicable minor, including overrides. [Design §5.1](/Users/ddoyle/Development/claude/kgateway-route-conformance/docs/phases/phase-2/design.md:139) · [Design §5.2](/Users/ddoyle/Development/claude/kgateway-route-conformance/docs/phases/phase-2/design.md:164) · [case.schema.json:241](/Users/ddoyle/Development/claude/kgateway-route-conformance/schema/v1alpha1/case.schema.json:241)

I edited no files. The green `64e5eec` baseline is author-reported. I did not rerun tests or kind.

## Triage
| # | Finding | Dimension | Source | Decision | Note |
|---|---|---|---|---|---|
| 1 | Fingerprint misses ports probed for refusal | architecture | reviewer | accept | §7.1: fingerprint covers `no-listener` and `tls-refused` ports; test |
| 2 | Contradictory HTTPS refusal expectations load | correctness | reviewer | accept | §5.1: `tls-refused` and its control `https` only; no `certificate` on it; per effective expectation |
