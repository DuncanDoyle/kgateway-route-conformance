# Phase status

## Phase
Phase: 1 — Schema, loader, runner and first cases on one minor
Base: n/a until the first pushed commit (setup docs are committed locally as `ca95d5b`, not pushed; record the base SHA here when the setup commit lands on `main`)
Author: anthropic (claude-opus-5-5) for the design and plan; code author not chosen yet
Advisory: none
Docs: docs/phases/phase-1/
Status: design and plan revised after the cross-model review (12 findings, all accepted); awaiting owner approval. No code before approval.

### Queue
- [x] Q1 Cross-model review of design + plan → `docs/phases/phase-1/reviews/design-codex.md`, triaged (12 accepted)
- [ ] Q2 Owner answers the open questions (design §14) and approves design + plan ← CURRENT
- [ ] Q3 Plan step 1.1 — schema and loader
- [ ] Q4 Plan step 1.2 — runner (starts with the "(inferred)" checks)
- [ ] Q5 Plan step 1.3 — 13 seed cases on v2.5.2
- [ ] Q6 Plan step 1.4 — CI, docs and tags `v0.1.0` / `runner/v0.1.0`

### Exit gates
- [ ] tests/vet pass (observed)
- [ ] all queue items done or deferred
- [x] design+plan cross-model review + triage: docs/phases/phase-1/reviews/design-codex.md
- [ ] phase cross-model review + triage: docs/phases/phase-1/reviews/phase-codex.md
- [ ] decisions.md / design / plan in sync with code
- [ ] phase-1-complete.md written, roadmap updated, tracked items closed

## Sub-phase
none

## Program
Waiting on: none
Consumers: proposed edge "kgateway-route-conformance" (consumers: Snellius route prediction, xdsview route provenance, a kgateway CLI later). Not registered in the program file yet; registration needs the owner's approval. At phase close: first tag and a `cross-repo` notice per consumer, saying `v0.1.0` covers 2.5 only.

## Carry-over (deferred to later phases)
- Minors 2.3 and 2.4 in CI — Phase 2.
- HTTPS listeners with SNI, weighted-precedence profile — Phase 2.
- Capture bundle for config viewers (contract in design §9.7) — Phase 2.
- Multiple delegation backendRefs on one rule (D-025) — Phase 2.

## Open questions for the owner
1. Chain evidence: allow an opt-in header filter on parent rules to prove delegation chains, or keep `chain` declared only? (design §6.5)
2. Captures defined now but built in Phase 2, so `v0.1.0` gives config viewers no runtime input. Accept? (design §9.7)
3. Parent's calls you may override (D-026): patches v2.3.11, v2.4.8, v2.5.2; module path stays under the personal account.

## Notes
- 2026-11-29: kgateway patches checked with `gh release list`: latest are v2.3.11, v2.4.8 and v2.5.2. The route order and listener translator files at v2.4.8 and v2.5.2 are byte-identical to v2.4.7 and v2.5.1 (same git blob SHAs).
- 2026-11-29: the first consumer's Phase 9 plan must accept Phase 1 coverage (2.5 only) until Phase 2; handled on the consumer side.
