# Sub-phase 2.1 — Every case on every minor

Kind: planned
Base: fb00c0ef007255ff539cfb97df33521bf89bb869
Issues: none | Plan steps: implementation-plan.md, sub-phase 2.1

## Problem / goal
CI proves the corpus on one cell only, (2.5, default) on v2.5.2. Consumers run older supported minors, and v2.4.9 and v2.5.3 now carry fixes the corpus must follow (D-046). After 2.1, CI proves every Phase 1 case on every pinned minor in its range (v2.3.11, v2.4.9, v2.5.3), coverage is derived from the corpus and the matrix instead of trusted from the reports, and cells can be split into shards so CI time stays bounded as 2.2 and 2.3 add cases.

The work lands in two PRs, each reviewable on its own:

1. **2.1a — pins and minors:** the pin move, runner files for 2.3 and 2.4, the guards of design §3.3, the matrix cells, and the Phase 1 cases proven on all three minors.
2. **2.1b — shards and coverage:** runner shard flags, shard expansion in the workflow, coverage over shards, report artifacts, `release-check` over every cell with the PR `consumer` mode, run-time measurement.

## Expected behaviour

| Input / action | Expected |
|---|---|
| `versions.yaml` and `runner/versions/*.yaml` | Pins v2.3.11 (Gateway API v1.5.1), v2.4.9 (v1.6.1), v2.5.3 (v1.7.0); charts at the same versions |
| A minor in `versions.yaml` without a runner file, or a runner file with another patch | Guard test fails |
| A pinned minor without a `default` cell, or a cell for an unpinned minor | Guard test fails |
| A profile used by a case in range on a minor, with no cell for that minor | Guard test fails |
| An allow-listed settings key whose profile name `report.ProfilePattern` rejects | Guard test fails |
| CI on a PR | admission per minor; runner cells (2.3, default), (2.4, default), (2.5, default); coverage; all green |
| The 14 Phase 1 cases on v2.5.3; the 14 in range on v2.4.9; the 13 with `min: "2.3"` on v2.3.11 | `pass` or `unprovable-declared` as in `v0.1.0`; a difference without a design §3.1 reason stops the work and goes to the owner |
| `runner run -shard i -shards n` | Runs exactly the cases with `fnv32(name) mod n == i`; the report header holds cell, shard and `shards` |
| `runner coverage` with a wrong `shards`, a misplaced case, a missing shard, a missing, unexpected or duplicate result | Rejected, with the reason |
| `coverage.yaml` | Lists 2.3.11, 2.4.9 and 2.5.3 with their cases; reproduced by the coverage job |
| CI artifacts | `report-<minor>-<profile>-<i>of<n>`, `reports-<minor>` with 90-day retention |
| `release-check` | `Select(minor, profile)` equals `coverage.yaml` for every cell; the `consumer` mode runs on PRs |

## Root cause (if known)
n/a (planned work).

## Checks first (design §3.3, plan 2.1)
Before code that depends on them, on kind, one minor at a time (the build machine's Docker disk is nearly full):

- v2.3.11 and v2.4.9 install with the pinned kind node image; the Envoy admin at 127.0.0.1:19000, the convergence gate and the port-forward work as on 2.5.
- `controller.extraEnv` and the route-source metadata setting behave as design §3.1 says (absent on 2.3).

A failure changes the design first, through `decisions.md`.

## Acceptance tests
- Guard tests (Go, root or runner module) with a broken fixture for each guard; each fails on the fixture.
- Runner unit tests: shard assignment stable and total over the corpus; flag validation; coverage rejections listed above.
- Workflow fixture (design §4.3): multi-shard cell, unsharded cell, empty shard, two failed shards; unique artifact names, exact cells and shard counts passed to coverage, one admission job per minor.
- CI on each PR: every cell green, coverage reproduces `coverage.yaml`, `release-check` green in PR and `main` modes.
- Run time: the slowest job per cell, install and teardown included, measured and under 30 minutes.

## Scope
In: `versions.yaml`, `runner/versions/`, `.github/runner-matrix.json`, `.github/scripts/`, `.github/workflows/ci.yaml`, `.github/workflows/release-check.yaml`, the runner's run and coverage commands and report header, `coverage.yaml`, guard tests, case `overrides` only where design §3.1 names a reason, README and CONTRIBUTING sections on minors and CI.
Out: new cases (2.2), HTTPS and the new outcomes (2.3), the weighted cells (2.2), captures (2.4), the `release` workflow (2.5), any schema change.

## Plan / design impact
none expected. A Phase 1 case that changes result on a new pin without a §3.1 reason goes to the owner before any override.

## Definition of done
- [ ] acceptance tests fail before, pass after (report both)
- [ ] full test suite passes in both modules, also with `GOWORK=off`
- [ ] CI green on both PRs and on `main` after each merge
- [ ] phase-2.1-complete.md written; phase-status.md updated
