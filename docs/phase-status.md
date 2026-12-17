# Phase status

## Phase
Phase: 1 — Schema, loader, runner and first cases on one minor
Base: ca95d5b50ffceac23a54ad4cb3abf35ef64797ea
Author: anthropic (claude-opus-5-5) for the design, plan and code of steps 1.1–1.4 and the creationOrder rename
Advisory: none
Docs: docs/phases/phase-1/
Status: design and plan approved (2026-11-29). Steps 1.1 (#3), 1.2 (#4), 1.3 (#5) and 1.4 (#6) merged, and the creationOrder rename (#7, D-034). The tags wait for the phase review and the release gate (D-035).

### Queue
- [x] Q1 Cross-model review of design + plan → `docs/phases/phase-1/reviews/design-codex.md`, triaged (12 accepted)
- [x] Q2 Owner answers the open questions (D-027) and approves design + plan (2026-11-29)
- [x] Q3 Plan step 1.1 — schema and loader (reviews 1.1-codex, -r2, -r3; D-028, D-029)
- [x] Q3a Owner reviews and merges the step 1.1 PR (#3, 2026-11-30)
- [x] Q4 Plan step 1.2 — runner (reviews 1.2-codex, -r2, -r3; D-030, D-031)
- [x] Q4a Owner reviews and merges the step 1.2 PR (#4, 2026-11-30)
- [x] Q5 Plan step 1.3 — 14 seed cases on v2.5.2 (review 1.3-codex; D-032)
- [x] Q5a Owner reviews and merges the step 1.3 PR (#5, 2026-12-01)
- [x] Q6 Plan step 1.4 — CI, docs, PR #5 follow-ups (D-033; reviews 1.4-codex, -r2, -r3, -r4), merged as #6 (2026-12-02)
- [x] Q6a Rename `createOrder` to `creationOrder` with `Kind/namespace/name` entries (D-034; reviews creation-order-codex, -r2, -r3), merged as #7 (2026-12-02)
- [x] Q6b Pre-release fixes: README "Using the cases", release-check consumer and runner tests, CHANGELOG, status docs (D-035), merged as #8 (2026-12-17, `64e5eec`)
- [x] Q7 Cross-model phase review of `git diff <base>..HEAD` → `reviews/phase-codex.md`, with triage; accepted findings fixed or tracked — reviews/phase-codex.md, -r2 … -r5 (triaged; 9 fixed)
- [ ] Q8 Pre-release PR: release gate on the candidate (pre-release check, freeze, every CI workflow green on the SHA) ← CURRENT
- [ ] Q9 Owner approves; tag root `v0.1.0`; `release-check` on the tag passes
- [ ] Q10 Release PR: `runner/go.mod` requires root `v0.1.0`; merged with green CI
- [ ] Q11 Owner approves; tag `runner/v0.1.0`; `release-check` on the tag passes
- [ ] Q12 Phase close: program edge and consumer notices (owner approval), `phase-1-complete.md`, roadmap, status

### Exit gates
- [ ] tests/vet pass (observed)
- [ ] all queue items done or deferred
- [x] design+plan cross-model review + triage: docs/phases/phase-1/reviews/design-codex.md
- [x] phase cross-model review + triage: docs/phases/phase-1/reviews/phase-codex.md (+ r2–r5)
- [ ] decisions.md / design / plan in sync with code
- [ ] phase-1-complete.md written, roadmap updated, tracked items closed

## Sub-phase
none

## Program
Waiting on: none
Consumers: proposed edge "kgateway-route-conformance" (consumers: Snellius route prediction, xdsview route provenance, a kgateway CLI later). Not registered in the program file yet; registration needs the owner's approval. At phase close, after both tags and their checks: a `cross-repo` notice per consumer, saying `v0.1.0` covers 2.5 only.

## Carry-over (deferred to later phases)
- Minors 2.3 and 2.4 in CI — Phase 2.
- HTTPS listeners with SNI, weighted-precedence profile — Phase 2.
- Capture bundle for config viewers (contract in design §9.7) — Phase 2.
- Multiple delegation backendRefs on one rule (D-025) — Phase 2.
- Capture bundle must use the gate-validated snapshot of the serving Pod, not a fresh read (reviews/1.2-codex.md #14) — Phase 2.
- Capture contract must say how passing requests without a marker (replaced, no-match, no-listener) are recorded (reviews/1.3-codex.md #4) — Phase 2.
- CI: check that every pinned (minor, profile) has a cell in `.github/runner-matrix.json` (reviews/1.4-codex-r2.md, #4 residual) — Phase 2.
- A new settings key in the allow-list must give profile names that match `report.ProfilePattern` (reviews/1.4-codex-r4.md) — Phase 2.

## Open questions for the owner
None open. Answers recorded in D-027; design and plan approved 2026-11-29.

## Notes
- 2026-11-29: kgateway patches checked with `gh release list`: latest are v2.3.11, v2.4.8 and v2.5.2. The route order and listener translator files at v2.4.8 and v2.5.2 are byte-identical to v2.4.7 and v2.5.1 (same git blob SHAs).
- 2026-11-29: the first consumer's Phase 9 plan must accept Phase 1 coverage (2.5 only) until Phase 2; handled on the consumer side.
- 2026-12-04: the lifecycle now has a release gate; the tags move after the phase review (D-035).
- 2026-12-17: release gate for root `v0.1.0`. Release diff `ca95d5b..64e5eec` is covered by reviews/phase-codex.md (`ca95d5b..78825d9`) and r2–r5 (`78825d9..df8f0b1`); `df8f0b1..64e5eec` adds only review files and status, and the merge tree equals the reviewed PR head. Pre-release check: the README consumer path (`go get` at `64e5eec`, `Load`, `Select`) gives 14 cases for 2.5 and none for 2.4, as documented. This record commit dates the CHANGELOG only.
