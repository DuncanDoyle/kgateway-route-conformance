# Phase 2 — Implementation plan

**Status:** Draft, for the cross-model design review and the owner's approval.
**Design:** `docs/phases/phase-2/design.md`
**Base:** set at Phase 2 start, after Phase 1 closes

Four planned sub-phases, each one reviewable PR with green CI. Each starts by checking on kind the "(inferred)" facts it depends on; a fact that does not hold changes the design through `decisions.md` before code that depends on it. Planned sub-phases are reviewed at the phase review; each PR still gets the owner's review.

## Sub-phase 2.1 — Every case on every minor

| Item | Done when |
|---|---|
| Check on kind: v2.3.11 and v2.4.8 install with the pinned node image; admin, gate and port-forward work as on 2.5 | Noted in the brief; a failure changes the design first |
| `runner/versions/2.3.yaml`, `2.4.yaml` (design §3.3) | Values match design §3.1 and the tags' `go.mod` |
| Guards of design §3.3 (versions, matrix, profiles, profile names) | Each guard has a test that fails on a broken fixture |
| Shards (design §4.1): `-shard i/n`, `shards` in the matrix, shard in the report header | Unit tests: assignment stable and total; flag validation |
| Coverage over shards (design §4.2) | Unit tests: missing, repeated and mixed-digest shards fail |
| Report artifacts with retention; merged `reports-<minor>` (design §4.3) | Present in a CI run |
| `release-check` over every cell (design §4.4) | Passes on the PR's `main`-mode run |
| The 14 Phase 1 cases on 2.3 and 2.4 | All green on kind in CI, or each difference is an override with a source reason (design §3.2) and runner evidence |
| `coverage.yaml` lists 2.3.11 and 2.4.8 | The coverage job reproduces it |

## Sub-phase 2.2 — HTTP seed cases and the weighted profile

| Item | Done when |
|---|---|
| Check on kind: does `replacement-invalid-matcher` drop the rule with the default profile? (design §8) | Answer recorded; if not, the case states the default behaviour and a `strict` profile goes to the owner as a question |
| The HTTP cases of design §8: the P1 §12 list (without `https-sni`), plus `delegation-mixed-backendrefs` | Each validates, passes admission on every minor in range, and is green on kind; overrides cite design §3.1 |
| `delegation-multiple-delegates-per-rule` | Per the owner's answer to open question 1 |
| `weighted` cells for 2.3, 2.4, 2.5; `delegation-route-weight`, `route-weight-standalone`, `route-weight-delegated-child` | Green on all three weighted cells |
| `tie-namespace-name` retry (design §8) | A forced timestamp mismatch gives `setup-failed` after 3 tries (unit test); the case is green |
| CHANGELOG entries | Every new case listed |

## Sub-phase 2.3 — HTTPS with SNI

| Item | Done when |
|---|---|
| Check on kind (v2.5.2 first, then 2.3, 2.4): the five rows of design §5.3 | Noted in the brief; a different result changes the design first |
| Schema: `scheme: https`, `sni`, top-level `tls`, outcome `tls-refused` (design §5.1) | Schema tests; compatibility fixtures show a `v0.1.0`-style view skips each |
| Loader checks of design §5.1 | One negative fixture per check |
| Runner: Secret generation, TLS client over the port-forward, `tls-refused` classification, gate waits for TLS chains | Unit tests over recorded handshakes; a stream error before the ClientHello stays `setup-failed` |
| `https-sni`, `https-sni-unknown` | Green on every minor |
| README, CONTRIBUTING: HTTPS cases | Updated |

## Sub-phase 2.4 — Capture bundle and release assets

| Item | Done when |
|---|---|
| Runner keeps the gate snapshot's raw `config_dump` and `server_info` (design §7.1) | Unit test: a capture uses the gate snapshot, never a fresh read |
| Captures for every passing request, `join.yaml` per outcome (design §7.2) | Unit tests per outcome over recorded dumps; "not unique" when several entries target one cluster |
| Redaction (design §7.3) | Unit test over a dump with a secret and an inline key |
| `schema/capture/v1alpha1` | Every capture of a CI run validates |
| Coverage job builds `captures-<sha>.tar.gz` with proven cases only | Present in a CI run |
| `release` workflow (design §7.4), with a dry-run on PRs that change it | Dry-run green; finds the `main` run by SHA |
| README: how a config viewer reads the bundle | Updated |

## Phase close and release `v0.2.0`

1. Cross-model phase review of `git diff <base>..HEAD`, with triage; accepted findings fixed or tracked.
2. Release gate (agentic-engineering-sdlc, Releases): review covers `v0.1.0..candidate`; pre-release check (the README consumer path for 2.3, 2.4 and 2.5; `weighted` selection; download and read the bundle of a dry run); freeze.
3. The owner approves the candidate SHA with every workflow green; tag root `v0.2.0`; `release-check` and `release` on the tag pass; the assets are on the release.
4. Release PR for the runner; the owner approves; tag `runner/v0.2.0`.
5. Program: edge status and a `cross-repo` notice per consumer (owner approval).
6. `phase-2-complete.md`, roadmap and status.

## Risks

| Risk | Handling |
|---|---|
| 2.3 or 2.4 needs another kind node image | 2.1 checks first; a per-minor node image is a versions-file value already |
| HTTPS facts in design §5.3 do not hold on kind | 2.3 checks first; the design changes through `decisions.md` |
| A capture misattributes a route entry | `join.yaml` never guesses: several entries are "not unique" |
| CI time grows past the target | Raise `shards` for that cell; no change to cases |
| The Docker VM disk on the build machine is nearly full | Local kind runs one minor at a time and remove their clusters; CI is the proof |
| A new kgateway patch lands during the phase (2.4.9, 2.5.3 with the #14914 fix) | The pins do not move in Phase 2 (design §2); a pin move is its own change after `v0.2.0` |
