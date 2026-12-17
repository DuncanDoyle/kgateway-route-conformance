# Phase 1 — Implementation plan

**Status:** Approved by the owner on 2026-11-29, after the cross-model design review (`reviews/design-codex.md`) and the owner's answers (D-027).
**Design:** `docs/phases/phase-1/design.md`
**Base:** `ca95d5b` (the setup commit on `main`)

One reviewable change per step, in order; each step ends with its tests green. No sub-phases are planned: the phase is small enough for one phase review.

## Step 1.1 — Schema and loader

| Item | Done when |
|---|---|
| `schema/v1alpha1/case.schema.json`, closed (`additionalProperties: false`, closed enums), every field of design §4 | Validates the design's example; rejects a missing required field, an unknown field and `method: HEAD` |
| Root `go.mod`, `embed.go` embedding `cases/`, `schema/` and `coverage.yaml`; committed `go.work` with the runner module | `go build ./...` passes in both modules |
| Loader: decode, schema, the 12 checks of design §4.5 | One negative fixture per check (loader test data, not `cases/`) fails with a message naming the case and field |
| Compatibility: unknown field or enum value skips the case with "needs a newer loader" (§4.6) | Two compatibility fixtures are reported as skipped; the rest of the load succeeds |
| Object set: resources, Namespaces, marker Services (§6.1), synthetic timestamps (§4.4) | Unit test over a two-group `creationOrder` case |
| One effective expectation per request and minor; evidence class per field (§5.1) | Unit test with a 2.5 override; overlapping overrides rejected |
| Coverage: read `coverage.yaml`; default selection returns verified cases only (§11.3) | Unit test: an unverified case is absent by default and present, marked, in the full listing |

## Step 1.2 — Reference runner

Start with the checks the design marks "(inferred)". Each result goes into the design (the marker is removed) or becomes a design change through `decisions.md` before more runner code. Done 2026-11-30 on kind with v2.5.2: all seven checked, results in D-030.

| Check on v2.5.2 | Design ref |
|---|---|
| Proxy Pod label key; one replica by default; admin port 19000 | §9.4, §9.5 |
| Status written on delegated child routes | §9.4 |
| `last_updated` in the config dump is comparable with object creation times | §9.4 |
| Refusal shape on the port-forward error stream | §9.5 |
| A parent rule's `RequestHeaderModifier` reaches delegated child routes | §6.5 |
| `KGW_ENABLE_ROUTE_SOURCE_METADATA` does not change matching (one case, on and off) | §7 |
| kindnet enforces a NetworkPolicy that cuts the proxy's xDS connection (needed for the stale-RDS test) | §13 |

| Item | Done when |
|---|---|
| `runner/` module; a version file per minor (patch, charts, Gateway API, echo digest, kind node image) | Values for 2.5 match design §8 |
| Cluster setup per (minor, profile) with its own kubeconfig file | Runs locally and in CI; the default kubeconfig is untouched |
| Case setup with `creationOrder` and the full timestamp check (§4.4) | A two-route tie fixture gets the checked timestamps; a forced mismatch gives `setup-failed` after 3 tries |
| Convergence gate (§9.4) with probe invalidation | Unit tests over recorded admin output: rejected RDS and a changed `version_info` block the gate. On kind: the stale-RDS fixture does not pass |
| Send and classify (§5.2, §9.5); no redirects | Unit tests per class, plus overlap → `ambiguous` |
| `no-listener` proof (§9.5) | On kind: a real no-listener request passes; a tunnel failure (Pod deleted mid-run) is `setup-failed` |
| Report (§9.6) with the corpus version from build info | Report written; totals add up; a source build reports `devel` plus commit |
| Known-wrong fixture | The runner fails it |

## Step 1.3 — Seed cases on v2.5.2

| Item | Done when |
|---|---|
| The 14 Phase 1 cases of design §12 | Each validates in the loader and passes admission on the v2.5.2 CRDs |
| Adapted kgateway files: own Gateway, `parentRefs` rewritten, markers, `source`, header comment | Checked in review |
| `delegation-unresolved-child`: the inferred `replaced` outcome | Proven on kind, or the expectation changed with runner evidence and a reason |
| Every case run on v2.5.2 | All pass, or a mismatch is investigated; an expectation changes only with runner evidence (§11.2) |
| `coverage.yaml` built from the run | Lists each case for v2.5.2, default profile |

## Step 1.4 — CI, docs and PR #5 follow-ups

| Item | Done when |
|---|---|
| Workflows `loader`, `admission (2.5)`, `runner-unit`, `runner (2.5, default)`, `coverage`, `release-check` (§10); actions pinned by SHA. New runner commands `admission` and `coverage` back the two jobs (D-033). | Green on the PR |
| PR #5 follow-ups (D-033): `listener-isolation` tag, `gateway-api-core` wording, known gaps, tie pair descriptions | Done |
| `CHANGELOG.md`, `CODEOWNERS` (`cases/`, `schema/`, `coverage.yaml`), short `CONTRIBUTING.md` (add a case, adapt a kgateway file, change an expectation) | Present |
| README: status and what `v0.1.0` covers (2.5 only) | Updated |
| Release checks of design §11.4 in CI (`GOWORK=off`). A release PR is any PR that changes `runner/go.mod` or `runner/go.sum`. | Present; they run at the tags below |

The tags are not part of step 1.4. They come after the phase review (D-035).

## Phase close and release

In this order:

1. Cross-model phase review of `git diff <base>..HEAD`, with triage. Accepted findings are fixed or tracked first.
2. Release gate (agentic-engineering-sdlc, Releases): the phase review covers the release diff, since there is no earlier tag. A pre-release check on the candidate (one consumer path from the README, names against the docs, open owner questions settled), then a freeze.
3. Owner approves the candidate SHA, with every CI workflow passed on it. Tag root `v0.1.0`; wait for `release-check` on the tag.
4. Release PR: `runner/go.mod` requires root `v0.1.0`. After the merge and green CI, the owner approves; tag `runner/v0.1.0`; wait for `release-check` on that tag.
5. Program: with the owner's approval, propose the edge in the program file, then a `cross-repo` notice with the tag to each consumer. The notice says that `v0.1.0` covers 2.5 only.
6. `phase-1-complete.md`, roadmap and status updated.

## Risks

| Risk | Handling |
|---|---|
| An "(inferred)" runner fact does not hold on v2.5.2 | Step 1.2 checks them first; a failure changes the design via `decisions.md` |
| The stale-RDS test cannot be built on kind | Resolved in step 1.2: kindnet enforces NetworkPolicy on new connections only, so the fixture restarts the controller (D-030) |
| Proxy startup per case makes CI slow | Measured in step 1.3: 706 s for 13 cases (about 50 s per case, mostly proxy startup and the gate). Phase 2's ~32 cases would take about 28 minutes per (minor, profile), close to the 30-minute limit: Phase 2 design decides on a shared Gateway per batch or parallel jobs. |
| Equal timestamps are hard to get | Not needed in Phase 1 cases; Phase 2 `tie-namespace-name` retries, then `setup-failed` |
| Module path changes on upstream adoption | Accepted (D-026); a move is a new major path |
