# Phase 1 — Implementation plan

**Status:** Written, waiting for review and approval with the design. No code before approval.
**Design:** `docs/phases/phase-1/design.md`
**Base:** n/a until the first commit

Phase 1 is one reviewable change per step. The steps run in order; each ends with its tests green. Sub-phases are not planned: the phase is small enough for one phase review.

## Step 1.1 — Schema and loader

| Item | Done when |
|---|---|
| `schema/v1alpha1/case.schema.json` with every field of design §4 | The schema validates the design's example and rejects a case missing a required field |
| Root `go.mod`, `embed.go` embedding `cases/` and `schema/` | `go build ./...` passes |
| Loader: decode, schema validation, the 9 checks of design §4.5 | One invalid fixture per check (in loader test data, not in `cases/`) fails with a message naming the case and the field |
| Object set: case resources, Namespaces, marker Services (design §6.1), synthetic timestamps (§4.4) | Unit test: marker Services and timestamps match the design for a two-group `createOrder` |
| Expectation per minor: override first, then `expect`; evidence class per field (§5) | Unit test over a case with a 2.5 override |
| Public API for consumers: load all, filter by minor and feature | Example test in the package docs |

## Step 1.2 — Reference runner

| Item | Done when |
|---|---|
| `runner/` module, version file per minor (kgateway patch, chart versions, Gateway API version, echo image digest, kind node image) | Values for 2.5 match design §8 |
| Cluster setup per (minor, profile), with its own kubeconfig file | Runs locally and in CI; the user's default kubeconfig is untouched |
| Case setup: namespaces, marker Services, echo Pods, resources, `createOrder` with timestamp check and retry | A two-group tie fixture gets the expected timestamps |
| Reconciliation gates (design §9.4) | A gate timeout reports which gate failed |
| Port-forward to the proxy Pod, request send, response classification (§9.5) | Unit tests over recorded responses for each class |
| Report (§9.6) | Report written for a run; totals add up |
| Confirm on v2.5.2 the points the design marks (inferred): proxy Pod labels, admin port, status on delegated children, the error shape of `no-listener`, route source metadata not changing matching | Each result written into the design (replacing the "(inferred)" marker) or raised as a design change |
| Known-wrong fixture | The runner fails it |

## Step 1.3 — Seed cases on v2.5.2

| Item | Done when |
|---|---|
| The 12 Phase 1 cases of design §12 | Each validates in the loader |
| Adapted kgateway files carry `source` and a header comment with the source path and tag | Checked in review |
| Each case run on v2.5.2 | All pass, or a mismatch is investigated: the expectation is fixed only with runner evidence and a reason (design §11.2) |

## Step 1.4 — CI, docs and first tag

| Item | Done when |
|---|---|
| Workflows `loader`, `runner-unit`, `runner (2.5, default)` (design §10), actions pinned by SHA | Green on the PR |
| `CHANGELOG.md` with the initial case list | Present |
| `CODEOWNERS` for `cases/` and `schema/` | Present |
| `CONTRIBUTING.md`: how to add a case, adapt a kgateway file, and change an expectation | Present, short |
| README status updated | Says what `v0.1.0` covers |
| Tag `v0.1.0` and `runner/v0.1.0` | Only after every workflow on the commit passed (owner approves the tag) |

## Phase close

- Cross-model phase review of `git diff <base>..HEAD` with triage.
- Program: with the owner's approval, propose the edge in the program file, then send a `cross-repo` notice with the tag to each consumer.
- `phase-1-complete.md`, roadmap and status updated.

## Risks

| Risk | Handling |
|---|---|
| A runner check that the design marks (inferred) does not hold on v2.5.2 | Step 1.2 confirms each one first; a failure changes the design through `decisions.md` before more code |
| Proxy startup per case makes CI slow | Measure in step 1.3; if a run exceeds 30 minutes, propose a shared Gateway per batch as a design change |
| Equal timestamps for tie groups are hard to get | Retry, then `setup-failed`; if it is common, move name ties to Phase 2 only |
