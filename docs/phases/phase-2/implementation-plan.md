# Phase 2 — Implementation plan

**Status:** Draft, revised after the cross-model design review (`reviews/design-codex.md`). For the owner's approval.
**Design:** `docs/phases/phase-2/design.md`
**Base:** set at Phase 2 start, after Phase 1 closes

Five planned sub-phases, each one reviewable PR with green CI and the owner's review. Each starts by checking on kind the "(inferred)" facts it depends on. A fact that does not hold changes the design through `decisions.md` before code that depends on it. Planned sub-phases are reviewed together at the phase review.

## Sub-phase 2.1 — Every case on every minor

| Item | Done when |
|---|---|
| Pin move (design §2.1, D-046): `runner/versions/2.5.yaml` moves to v2.5.3 (patch and chart); `2.4.yaml` starts at v2.4.9. The 14 Phase 1 cases run on v2.5.3, and the 14 in range on v2.4.9, before v2.5.2 is dropped | Green in CI on both. A result that differs from `v0.1.0` without a design §3.1 reason stops the move and goes to the owner; one with a §3.1 reason is an override with runner evidence |
| Check on kind: v2.3.11 and v2.4.9 install with the pinned node image; admin, gate and port-forward work as on 2.5 | Noted in the brief; a failure changes the design first |
| `runner/versions/2.3.yaml` (design §3.3) | Values match design §3.1 and the tags' `go.mod` |
| Guards of design §3.3 | Each has a test that fails on a broken fixture |
| Shards (design §4.1, §4.3): runner flags, `shards` in the matrix, `<i>of<n>` names, shard in the report header | Unit tests: assignment stable and total; flag validation. Workflow fixture: multi-shard cell, unsharded cell, empty shard, failed shard |
| Coverage from corpus and matrix (design §4.2) | Unit tests reject wrong `shards`, a misplaced case, a missing shard, missing, unexpected and duplicate results |
| Report artifacts with retention; `reports-<minor>` (design §4.4) | Present in a CI run |
| `release-check` over every cell, with the new PR `consumer` mode (design §4.5) | The consumer check runs and passes on the PR; the `main` run passes after merge |
| The 13 Phase 1 cases with `min: "2.3"` on 2.3 | Green in CI, or each difference is an override with a source reason (design §3.2) and runner evidence |
| `coverage.yaml` lists 2.3.11, 2.4.9 and 2.5.3 | The coverage job reproduces it |
| Run time | Slowest job per cell measured and under 30 minutes (design §4.1); shard counts set from the measurement |

## Sub-phase 2.2 — HTTP seed cases and the weighted profile

| Item | Done when |
|---|---|
| Feasibility (design §9.1): mixed backendRefs in the loader model; the policy kind of `replacement-invalid-policy` at the three tags; `replacement-invalid-matcher` with the default profile; the #14914 fixture through the real gate on v2.4.9 and v2.5.3, control included, 5 runs, giving the fixed winner (design §9) | Each answered on kind or from source and recorded; open points go to the owner before authoring |
| Loader: mixed rules are delegating; policy kind allow-listed; `requires` (design §3.4) | Negative tests keep every existing check |
| `executions` (design §9.2) | Unit tests: `n` results expected per request; one failed execution fails the case; capture source named |
| `v0.1.0` loader test (design §3.4) | CI runs the tagged loader over the corpus: exact loaded and skipped sets, no error |
| HTTP cases of design §9 (P1 §12 list without `https-sni`, plus `delegation-mixed-backendrefs`) | Each validates, passes admission on every minor in range and is green in CI; overrides cite design §3.1 |
| `delegation-multiple-delegates-per-rule` | `min: "2.4"`, the fixed winner and a `note` on 2.3 (D-044); stable over 5 runs on v2.4.9 and v2.5.3. If the feasibility check fails, the owner decides (design §9) |
| `weighted` cells for 2.3, 2.4, 2.5; `delegation-route-weight`, `route-weight-standalone`, `route-weight-delegated-child` | Green on the three weighted cells |
| Run time with the full HTTP corpus and weighted cells | Slowest job per cell measured again and under 30 minutes; shard counts updated |
| CHANGELOG | Every new case listed |

## Sub-phase 2.3 — HTTPS with SNI

| Item | Done when |
|---|---|
| Check on kind (v2.5.3 first, then 2.4.9, 2.3.11): the rows of design §5.3 per minor; for each `refusal` the counter of design §5.5 rises by one (and, for `reject-chain`, the listener counter does not move); a tunnel lost before the ClientHello reached Envoy moves no counter (a tunnel lost after delivery is a recorded-observation test, design §5.5); Envoy's chain selection and virtual-host lookup match design §5.4; a listener with an absent Secret is `Programmed=False` while the others serve | Noted in the brief; a different result changes the design first |
| Schema: `https`, `sni`, `tls` (with `absent`), `tls-refused`, `refusal` (`no-chain`, `reject-chain`), `misdirected`, `certificate` (design §5.1, §5.4, §5.5) | Schema tests, including an invalid `refusal` value, `tls-refused` without `refusal`, and `refusal` on another outcome; the `v0.1.0` loader test still passes (skips each) |
| Loader checks of design §5.1 | One positive and one negative fixture per check, including `tls-refused` on `http`, `certificate` or a routing field on `tls-refused`, `tls-refused` without `refusal`, `refusal` on another outcome (and through an override), `misdirected` on `http` or with `chain`, `misdirected` without `listener` or `certificate`, the classification order of design §5.5 over recorded snapshots and counters, and an override that makes `misdirected` or `refusal: reject-chain` apply on 2.3 only |
| Runner (design §5.2, §5.4, §5.5): CA and Secret generation (`absent` skipped), TLS client, the refusal proof per `refusal`, the 421 proof (chain selection, certificate, virtual-host lookup), `setup-failed` cases, gate waits for the chains of §5.2 and §5.5, settling compares the certificate | Unit tests over recorded handshakes for every class in design §10; a changing certificate does not settle |
| `https-sni`, `https-sni-unknown` (both variants, distinct certificates per listener), `https-misdirected`, `https-reject-chain` (with their 2.3 overrides) and the negative kind cases of design §10 | Green in CI on every minor in range: on 2.3 the 2.3 overrides; the reject-chain negative on 2.4 and 2.5 only (the 421 negatives are recorded-snapshot tests, design §5.4). A 2.3 expectation of `misdirected` or `refusal: reject-chain` is a loader fixture |
| Cross-namespace `tls` Secret with a ReferenceGrant, and one without (design §5.1) | Through admission and kind setup; the one without is rejected |
| README, CONTRIBUTING: HTTPS cases | Updated |

## Sub-phase 2.4 — Capture bundle

| Item | Done when |
|---|---|
| Feasibility on kind, one passing case per minor (2.3 without route source metadata): which dump entries and cluster names support the joins; that the redacted dump stays usable; that `replaced`, `no-match` and a shared marker can be represented; that the archive alone resolves a route's marker backend and port, using only its schema and layout | Recorded in the brief; gaps change the design first |
| Accepted snapshot per execution; fingerprint covers refused ports (design §7.1) | Unit tests: an invalidated first attempt with a different dump never reaches a capture; a listener change on a refused port alone invalidates the attempt |
| `join.yaml` by evidence class (design §7.2) | A fixture per row |
| Allow-list exporter, fail-closed extensions, `authored`/`live` objects (design §7.3); inventory per pin | Seeded-credential test passes (unknown extension included); a creation-order capture shows the live timestamps; inventory in the design |
| Identity and manifest, one capture per execution (design §7.4); `schema/capture/v1alpha1` | Every capture of a CI run validates; `tie-namespace-name` has three per request |
| Per-shard capture upload and assembly in the coverage job; archive completeness (design §7.5) | Unit tests: missing, duplicate and foreign keys fail; a missing shard upload fails; a CI run with several shards and an empty shard builds the archive |
| README: how a config viewer reads the bundle | Updated |

## Sub-phase 2.5 — Release assets

| Item | Done when |
|---|---|
| `release` workflow (design §8.1): read-only selection and validation job, per-minor digest check, write job that only publishes the assets and `release.yaml` | Run selection tests over recorded API responses (design §8.2 point 1), a partial rerun included; a fixture with an override gives different digests per minor and passes |
| Rehearsal job on `main` (design §8.2 point 2) | Green on `main` after merge; reports artifact expiry |
| CONTRIBUTING: release steps include the rehearsal, the 14-day expiry check and the blocked-publication path | Updated |

## Phase close and release `v0.2.0`

1. Cross-model phase review of `git diff <base>..HEAD`, with triage; accepted findings fixed or tracked.
2. Release gate (agentic-engineering-sdlc, Releases): review covers `v0.1.0..candidate`; pre-release check: the README consumer path for 2.3, 2.4 and 2.5, `weighted` selection, the `release` rehearsal on the candidate, and reading one capture with only the documented layout; freeze.
3. The owner approves the candidate SHA with every workflow green; tag root `v0.2.0`; `release-check` and `release` on the tag pass; the assets are on the release.
4. Release PR for the runner; the owner approves; tag `runner/v0.2.0`.
5. Program: edge status and a `cross-repo` notice per consumer (owner approval).
6. `phase-2-complete.md`, roadmap and status.

## Risks

| Risk | Handling |
|---|---|
| 2.3 or 2.4 needs another kind node image | 2.1 checks first; the node image is a versions-file value already |
| HTTPS facts in design §5.3 do not hold on kind | 2.3 checks first; the design changes through `decisions.md` |
| A capture misattributes a route entry | `join.yaml` never guesses: several entries are "not unique"; evidence classes are never upgraded |
| A new resource kind breaks older loaders | `requires` plus the `v0.1.0` loader test (design §3.4) |
| CI time grows past the target | More shards for that cell; no change to cases |
| Release artifacts expire around tagging | The pre-release check needs 14 days left; after tagging, publication is blocked and the owner decides (design §8.1); the tag never moves |
| `tls-refused` cannot be proven from the proxy's side, for either proof (design §5.5) | 2.3 checks both counters first; a refusal without its proof is not added as a case and the owner decides |
| The Docker VM disk on the build machine is nearly full | Local kind runs one minor at a time and delete their clusters; CI is the proof |
| A Phase 1 case changes result on v2.4.9 or v2.5.3 | 2.1 runs the 14 cases on the new pins before dropping the old ones; a change is a new override with a source reason, or goes to the owner |
| Another kgateway patch lands during the phase | The pins do not move again in Phase 2 (design §2); a later move is its own change after `v0.2.0` |
