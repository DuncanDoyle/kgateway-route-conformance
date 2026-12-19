# Phase status

## Phase
Phase: 2 — All supported minors and the full seed corpus
Base: set when the owner approves the design and plan (the `main` commit the Phase 2 work starts from)
Author: anthropic (claude-opus-5-5) for the design and plan
Advisory: none
Docs: docs/phases/phase-2/
Status: design and plan on branch `duncandoyle/phase2Design`, reviewed by Codex in seven rounds (all findings accepted); pins v2.3.11, v2.4.9, v2.5.3 (D-046); awaiting the owner's approval.

### Queue
- [x] Q1 Owner decides the minors: 2.3–2.5 only (D-037, 2026-12-17)
- [x] Q2 Design + plan → `docs/phases/phase-2/design.md`, `implementation-plan.md`
- [x] Q3 Cross-model review of design + plan → `docs/phases/phase-2/reviews/design-codex.md`, `-r2` … `-r7`, triaged (all accepted)
- [x] Q4a Owner decides D-044 (no bug with a released fix as an expected result) and D-046 (pins move to v2.4.9 and v2.5.3), 2026-12-19
- [ ] Q4 Owner approves design + plan ← CURRENT
- [ ] Q5 Sub-phase 2.1 — every case on every minor
- [ ] Q6 Sub-phase 2.2 — HTTP seed cases and the weighted profile
- [ ] Q7 Sub-phase 2.3 — HTTPS with SNI
- [ ] Q8 Sub-phase 2.4 — capture bundle
- [ ] Q9 Sub-phase 2.5 — release assets
- [ ] Q10 Phase review, release gate, `v0.2.0` and `runner/v0.2.0`, phase close

### Exit gates
- [ ] tests/vet pass (observed)
- [ ] all queue items done or deferred
- [x] design+plan cross-model review + triage: docs/phases/phase-2/reviews/design-codex.md (+ r2–r5)
- [ ] phase cross-model review + triage: docs/phases/phase-2/reviews/phase-codex.md
- [ ] decisions.md / design / plan in sync with code
- [ ] phase-2-complete.md written, roadmap updated, tracked items closed

## Sub-phase
none

## Program
Waiting on: none
Consumers: proposed edge E17 "kgateway-route-conformance" (Snellius route prediction, xdsview route provenance; a kgateway CLI later). The program session places it after Phase 1's tags (owner's approval of the release, 2026-12-17). `cross-repo` notices per consumer for `v0.1.0` need the owner's approval.

## Carry-over (from Phase 1; each has a home in the Phase 2 design)
- Minors 2.3 and 2.4 in CI — design §3, sub-phase 2.1.
- HTTPS listeners with SNI, weighted-precedence profile — design §5, §6.
- Capture bundle for config viewers (Phase 1 design §9.7) — design §7, §8.
- Multiple delegation backendRefs on one rule (D-025) — design §9, D-044, D-046.
- Capture bundle must use the gate-validated snapshot of the serving Pod (phase-1 `reviews/1.2-codex.md` #14) — design §7.1.
- Capture contract for passing requests without a marker (phase-1 `reviews/1.3-codex.md` #4) — design §7.2.
- CI: every pinned (minor, profile) has a matrix cell (phase-1 `reviews/1.4-codex-r2.md` #4 residual) — design §3.3.
- Allow-listed settings keys give profile names that match `report.ProfilePattern` (phase-1 `reviews/1.4-codex-r4.md`) — design §3.3.

## Open questions for the owner
1. Approve the Phase 2 design and plan.

## Notes
- 2026-11-29: kgateway patches checked with `gh release list`: latest are v2.3.11, v2.4.8 and v2.5.2.
- 2026-12-17: kgateway 2.1 (v2.1.3, Gateway API v1.4.0) and 2.2 (v2.2.9, v1.4.1) are out of support and out of scope (D-037).
- 2026-12-17: root `v0.1.0` tagged on `cdc14b6` (owner: "Do the releases", via the program session); `release-check` on the tag passed.
- 2026-12-19: `runner/v0.1.0` tagged on `57922ee` (owner approved the SHA). Phase 1 closed: `docs/phases/phase-1/phase-1-complete.md`.
