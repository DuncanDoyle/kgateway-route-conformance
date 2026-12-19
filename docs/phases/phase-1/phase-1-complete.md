# Phase 1 — Schema, loader, runner and first cases on one minor (Complete)

**Completed:** 2026-12-19
**Range:** `ca95d5b..cdc14b6` (root `v0.1.0`), plus the runner release PR (#10, `runner/v0.1.0` on `57922ee`)

## Summary

The `v1alpha1` case schema, a Go loader with the corpus embedded, a reference runner and 14 seed cases. CI proves every case on kgateway v2.5.2 on kind (default profile) and rebuilds `coverage.yaml` from the reports. Consumers `go get` root `v0.1.0`, call `Load` and `Select("2.5", DefaultProfile)`, and get the 14 proven cases; 2.3 and 2.4 return none until Phase 2. The runner installs as `runner/v0.1.0`. The capture contract for config viewers is defined (design §9.7) but not built.

## Sub-phases (phase record only)

No sub-phases; the plan ran as four steps, each its own PR.

| Step | PR | Description |
|---|---|---|
| 1.1 | #3 | Schema and loader |
| 1.2 | #4 | Reference runner, inferred runner facts checked on kind (D-030) |
| 1.3 | #5 | 14 seed cases on v2.5.2 |
| 1.4 | #6 | CI, docs, step 1.3 follow-ups |
| rename | #7 | `createOrder` → `creationOrder` with `Kind/namespace/name` entries (D-034) |
| pre-release | #8 | Phase review fixes (D-036), README "Using the cases", release checks |
| release record | #9 | CHANGELOG date for `v0.1.0` |
| runner release | #10 | `runner/go.mod` requires root `v0.1.0` |

## Reviews

All cross-model (Codex), each triaged in its file:

- `reviews/design-codex.md` — design and plan
- `reviews/1.1-codex.md`, `-r2`, `-r3` — step 1.1
- `reviews/1.2-codex.md`, `-r2`, `-r3` — step 1.2
- `reviews/1.3-codex.md`, `-r2` — step 1.3
- `reviews/1.4-codex.md`, `-r2`, `-r3`, `-r4` — step 1.4
- `reviews/creation-order-codex.md`, `-r2`, `-r3` — the rename
- `reviews/phase-codex.md`, `-r2` … `-r5` — phase review; the last round found no blocker

No accepted P1 or P2 is open. Deferred findings are the carry-over items below.

## Releases

| Tag | Commit | Gate |
|---|---|---|
| `v0.1.0` | `cdc14b6` | Release diff covered by the phase review rounds; README consumer path checked; `ci` and `release-check` green on the commit; owner approved ("Do the releases", 2026-12-17); `release-check` on the tag passed |
| `runner/v0.1.0` | `57922ee` | Release PR #10 with `release-check` in PR mode; `ci` and `release-check` green on the merge commit; owner approved the SHA ("yes", 2026-12-19); `release-check` on the tag passed (`go install` of the runner reports runner and corpus `v0.1.0`) |

## Waivers

none

## Deliverables

- Root module `github.com/DuncanDoyle/kgateway-route-conformance`: `schema/v1alpha1/case.schema.json`, loader (`Load`, `LoadFS`, `Select`, `List`, `Coverage`), `cases/` (14), `coverage.yaml`, `versions.yaml`.
- Runner module `.../runner`: `run`, `admission`, `coverage`, `version`; kind install per (minor, profile); convergence gate; `no-listener` proof.
- CI: `ci.yaml` (loader, matrix, admission, runner-unit, runner, coverage) and `release-check.yaml` (main, PR, tag modes).
- Dependencies: `go.yaml.in/yaml/v3` and `github.com/santhosh-tekuri/jsonschema/v6` in the root; `k8s.io/*` client libraries in the runner.

## Notes for later phases

- Run time is about 50 s per case, mostly proxy start and the gate; Phase 2 needs sharding (Phase 2 design §4).
- `LoadFS` coverage is the caller's attestation (D-036); older loaders reject unknown kinds, so new kinds need a skip path (Phase 2 design §3.4).
- The tag order is fixed: root tag, release PR, runner tag (design §11.4, D-024, D-036).

## Deferred / open

Carried into Phase 2 (`phase-status.md`, Phase 2 design §2 goal 6):

- Minors 2.3 and 2.4 in CI.
- HTTPS listeners with SNI; the weighted-precedence profile.
- The capture bundle (design §9.7), from the gate-validated snapshot (`reviews/1.2-codex.md` #14), including passing requests without a marker (`reviews/1.3-codex.md` #4).
- Multiple delegation backendRefs on one rule (D-025).
- CI guard: every pinned (minor, profile) has a matrix cell (`reviews/1.4-codex-r2.md` #4 residual).
- Allow-listed settings keys give profile names that match `report.ProfilePattern` (`reviews/1.4-codex-r4.md`).
