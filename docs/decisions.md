# Decision log

Append-only. Newest at the bottom. Supersede, don't edit.

## D-001 — What the repo is (2026-11-28, phase 1)
**Context:** Tools that predict kgateway routing need one shared, proven reference for route composition and order per minor.
**Decision:** A public repo, `kgateway-route-conformance`, with request-level cases, a versioned JSON Schema (`v1alpha1`), a Go loader (decode and validate only) and a reference runner on kind. No predictor. Minors 2.3, 2.4 and 2.5. Apache-2.0. Neutral wording, so kgateway can adopt it later. (user, 2026-11-28)
**Alternatives:** Cases inside each consumer: they drift apart and each proves only its own reading. A predictor in this repo: it would become the thing under test.
**Consequences:** Consumers own their predictors and adapters. The repo names no product other than kgateway and Gateway API.

## D-002 — The corpus is descriptive (2026-11-29, phase 1)
**Context:** Some released behaviour may be an upstream bug.
**Decision:** Expectations record what the pinned release does. A known bug is recorded as observed, with a `note` linking the upstream issue. (our call)
**Alternatives:** Normative expectations (what kgateway should do): consumers predict the proxy, so these would make correct predictors fail.
**Consequences:** A fixed patch changes the expectation through D-012.

## D-003 — Declared identity from marker Services and the upstream echo image (2026-11-29, phase 1)
**Context:** kgateway compacts delegated rules before numbering them, and route source metadata omits the delegation chain. Envoy names cannot prove a declared rule.
**Decision:** Each forwarding rule sends to its own marker Service. One `echo-basic` Pod per namespace per case, one container per marker, reports the marker in `service`. Non-forwarding rules carry a response signature. Ambiguity must be declared `unprovable`. (our call)
**Alternatives:** A request header added by a filter per rule: changes the routes under test. A Deployment per marker: more Pods and slower. A custom echo image: one more image to build and maintain.
**Consequences:** Adapted kgateway files get their backendRefs rewritten to markers. The loader adds marker Services to the object set so offline consumers see the same objects.

## D-004 — Two Go modules (2026-11-29, phase 1)
**Context:** Consumers need the loader in unit tests without Kubernetes client libraries.
**Decision:** Root module: loader plus the corpus embedded with `go:embed`. `runner/`: its own module, tagged `runner/v0.y.z`. (our call)
**Alternatives:** One module: every consumer pulls client-go, Helm and kind.
**Consequences:** Two tags per release at the same commit.

## D-005 — Port-forward to the proxy Pod (2026-11-29, phase 1)
**Context:** The runner must reach listeners on a laptop and in CI, and must observe "nothing listens here".
**Decision:** Port-forward to the Gateway's proxy Pod per listener port. (our call)
**Alternatives:** LoadBalancer addresses through a kind cloud provider: not reachable from the host on every platform. An in-cluster client Pod: an extra exec layer.
**Consequences:** `no-listener` is proven by a refused connection.

## D-006 — Versions (2026-11-29, phase 1)
**Context:** Minors are given; patches move.
**Decision:** Minors 2.3, 2.4, 2.5 (user, 2026-11-28). Patches v2.3.11, v2.4.8, v2.5.2, the latest on 2026-11-29 (our call). Phase 1 proves v2.5.2 only.
**Alternatives:** v2.4.7 and v2.5.1: their route order and listener translator files are identical, but newer patches carry fixes.
**Consequences:** Adding a patch or minor is a change that pins it and shows the corpus green.

## D-007 — Settings as allow-listed environment names, one install per profile (2026-11-29, phase 1)
**Context:** Some cases need controller settings, set through `controller.extraEnv`.
**Decision:** `settings` keys are an allow-list of `KGW_*` names (first: `KGW_WEIGHTED_ROUTE_PRECEDENCE`). Each distinct settings map is a profile with its own install. The runner alone sets `KGW_ENABLE_ROUTE_SOURCE_METADATA`. (our call)
**Alternatives:** Neutral setting names mapped to env vars: one more mapping to keep current per minor.
**Consequences:** The CI matrix is minors × profiles.

## D-008 — HTTP only in Phase 1 (2026-11-29, phase 1)
**Context:** HTTPS needs certificates and SNI handling in the runner.
**Decision:** `scheme: http` only in Phase 1; `https` with `sni` is added in Phase 2 as an additive `v1alpha1` change. (our call)
**Alternatives:** HTTPS in Phase 1: delays the first tag.
**Consequences:** SNI-selected filter chains are not covered until Phase 2.

## D-009 — Outcomes and evidence classes (2026-11-29, phase 1)
**Context:** Not every field of an expectation can be proven by a response.
**Decision:** Outcomes `match`, `no-match`, `replaced`, `no-listener`. Each checked field has a class: proven, identified by response, status-checked or declared. The loader exposes the class. (our call)
**Alternatives:** Treat every field as proven: overstates the evidence for `chain`, `listener` and replaced rules.
**Consequences:** Consumers can weigh declared fields lower.

## D-010 — `createOrder` and synthetic timestamps (2026-11-29, phase 1)
**Context:** Tie cases depend on `creationTimestamp`, which has one-second resolution.
**Decision:** Ordered groups; the runner waits a whole second between groups and checks the result, retrying up to 3 times. The loader assigns synthetic timestamps with the same relationships. (our call)
**Alternatives:** Sleep and hope: ties would be flaky and offline consumers would have no timestamps.
**Consequences:** Equal timestamps inside a group are best effort; failure is `setup-failed`, never a pass.

## D-011 — Reconciliation gates (2026-11-29, phase 1)
**Context:** Checking before kgateway and Envoy settle gives false failures; waiting on time alone is flaky.
**Decision:** Status gate, then xDS quiet check through the admin API, then 3 consecutive identical answers per request. (our call)
**Alternatives:** A sentinel route applied last: it cannot attach to listeners with restricted hostnames without changing the case.
**Consequences:** The corpus states settled behaviour.

## D-012 — Tags and the expectation rule (2026-11-29, phase 1)
**Context:** Consumers must be able to trust that an expectation reflects the controller.
**Decision:** An expectation changes only with a reason and runner evidence from the pinned release, listed in `CHANGELOG.md`. Expectations are never edited to make a consumer pass. Tags `v0.y.z`: patch for no case change, minor for case or expectation changes. Tag only when all CI on the commit passed. (our call; the rule comes from the first consumer's design)
**Alternatives:** Free edits with review only: no evidence trail.
**Consequences:** Consumers see expectation changes only in a minor bump.

## D-013 — `gateway-api-core` feature tag (2026-11-29, phase 1)
**Context:** A consumer may also run a spec-only predictor for non-kgateway installs.
**Decision:** Cases whose every expectation follows from Gateway API precedence alone carry `gateway-api-core`. (our call)
**Alternatives:** A boolean field: less flexible than feature tags.
**Consequences:** kgateway-specific steps (regex order, weights, hostname specificity, delegation) never carry the tag.
