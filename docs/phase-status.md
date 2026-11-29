# Phase status

## Phase
Phase: 1 — Schema, loader, runner and first cases on one minor
Base: n/a until the first commit (the first commit holds only these setup docs; record its SHA here when it lands)
Author: anthropic (claude-opus-5-5) for the design and plan; code author not chosen yet
Advisory: none
Docs: docs/phases/phase-1/
Status: design and plan written; cross-model design review and owner approval pending. No code before approval.

### Queue
- [ ] Q1 Cross-model review of design + plan → `docs/phases/phase-1/reviews/design-codex.md`, with triage ← CURRENT
- [ ] Q2 Owner answers the open questions (design §14) and approves design + plan
- [ ] Q3 Plan step 1.1 — schema and loader
- [ ] Q4 Plan step 1.2 — runner
- [ ] Q5 Plan step 1.3 — seed cases on v2.5.2
- [ ] Q6 Plan step 1.4 — CI, docs and tag `v0.1.0`

### Exit gates
- [ ] tests/vet pass (observed)
- [ ] all queue items done or deferred
- [ ] design+plan cross-model review + triage: docs/phases/phase-1/reviews/design-codex.md
- [ ] phase cross-model review + triage: docs/phases/phase-1/reviews/phase-codex.md
- [ ] decisions.md / design / plan in sync with code
- [ ] phase-1-complete.md written, roadmap updated, tracked items closed

## Sub-phase
none

## Program
Waiting on: none
Consumers: proposed edge "kgateway-route-conformance" (consumers: Snellius route prediction, xdsview route provenance, a kgateway CLI later). Not registered in the program file yet; registration needs the owner's approval. At phase close: first tag and a `cross-repo` notice per consumer.

## Carry-over (deferred to later phases)
- Minors 2.3 and 2.4 in CI — Phase 2.
- HTTPS listeners with SNI, weighted-precedence profile — Phase 2.

## Notes
- 2026-11-29: kgateway patches checked with `gh release list`: latest are v2.3.11, v2.4.8 and v2.5.2. The route order and listener translator files at v2.4.8 and v2.5.2 are byte-identical to v2.4.7 and v2.5.1 (same git blob SHAs).
