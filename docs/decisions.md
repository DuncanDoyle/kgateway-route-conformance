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

## D-014 — Public evidence contract and backend expectation (2026-11-29, phase 1; amends D-009)
**Context:** Design review #1: a marker proves the leaf route and rule, not the listener (kgateway merges same-port listeners into one filter chain) or the delegation chain (two parents can reach one leaf).
**Decision:** The README and design state which fields the runner proves and which are declared only. `listener` and `chain` are declared only, with a consistency check for `listener`. A case may prove `chain` with a request header per parent rule, if kgateway carries parent filters into delegated routes (inferred; checked in step 1.2). New optional `backend` expectation: Service namespace, name and port, or an allowed set for weighted rules. (our call)
**Alternatives:** Keep `listener` as status-checked: status shows attachment, not which listener produced the entry.
**Consequences:** Consumers weigh declared fields lower; the evidence class is in the loader API.

## D-015 — Convergence gate on the serving Pod (2026-11-29, phase 1; supersedes D-011)
**Context:** Design review #2: status and a quiet period can pass against stale or rejected RDS.
**Decision:** One proxy Pod serves both admin reads and traffic. The gate checks status, control-plane connection, no rejected xDS updates, active listeners and route configurations updated after the last case object, healthy endpoints for expected markers, and a quiet period. A Pod restart or config change during probing discards the probes. A negative test on kind with stale RDS must not pass. (our call)
**Alternatives:** D-011 as written: false passes on stale configuration.
**Consequences:** The runner reads the admin API of the proxy Pod; Phase 1 needs exactly one proxy replica per Gateway.

## D-016 — Proving `no-listener` (2026-11-29, phase 1; refines D-005)
**Context:** Design review #3: client-go accepts the local socket before the remote connection, so a local close can be a tunnel failure.
**Decision:** `no-listener` needs a remote refusal on the port-forward error stream, no active listener on that port in the same healthy Pod's config dump, and a working control request on a listening port. Tunnel failures are `setup-failed`. Both paths are tested on kind. (our call)
**Alternatives:** Treat any close as refusal: a broken tunnel would pass.
**Consequences:** The runner uses the port-forward error stream directly.

## D-017 — Admission is part of accepting a case (2026-11-29, phase 1)
**Context:** Design review #4: the translator input `unresolved_ref.yaml` is rejected by the v1.7.0 HTTPRoute CRD.
**Decision:** Every case, with its marker Services, must pass a server-side dry-run apply against the pinned CRDs of each minor in range (CI `admission` job). The unresolved seed becomes `delegation-unresolved-child`, authored on the admissible e2e pattern, with a forwarding control. (our call)
**Alternatives:** Trust kgateway's test inputs: some are translator-only and never meet an API server.
**Consequences:** One more CI job per minor; adapted files may need small admission fixes, recorded in the case.

## D-018 — Target Gateway in the request (2026-11-29, phase 1)
**Context:** Design review #5: port and host cannot pick a proxy when two Gateways share a port.
**Decision:** `request.gateway` names the target Gateway; required when a case has more than one. Phase 1 cases have exactly one Gateway (loader check). (our call)
**Alternatives:** Use the expectation's Gateway: lets the asserted answer choose where the request goes.
**Consequences:** Expectations name only the listener `sectionName` on the request's Gateway.

## D-019 — Response classes (2026-11-29, phase 1)
**Context:** Design review #6: overlapping signatures, HEAD without a body, redirects and bare 404s can mislead.
**Decision:** Each response falls in exactly one class; overlapping signatures are rejected by the loader and an overlap at run time is `ambiguous`. Redirects are never followed. `HEAD` is not allowed in `v1alpha1`. A `no-match` that claims no fall-through needs a `control` request that proves the competing route is live. (our call)
**Alternatives:** Mark HEAD unobservable: it would add a request kind that proves nothing.
**Consequences:** Consumers that predict HEAD use the GET case.

## D-020 — All HTTPRoutes in `createOrder` (2026-11-29, phase 1; amends D-010)
**Context:** Design review #7: unlisted objects can straddle a second boundary and disagree with the synthetic timestamps.
**Decision:** A case with `createOrder` lists every HTTPRoute. The runner checks the timestamps of all of them. A flip case reverses the ages and requires the winner to change. Equal-timestamp groups are run 3 times in CI. (our call)
**Alternatives:** Model unlisted objects as equal: not what the cluster does.
**Consequences:** Tie cases are a little longer to write.

## D-021 — Verified coverage (2026-11-29, phase 1)
**Context:** Design review #8: a case's range says where it applies, not where it was proven.
**Decision:** `coverage.yaml`, rebuilt by CI from the runner reports and checked for differences, lists per case the exact patches and profiles where it passed. The loader's default selection returns only verified cases. (our call)
**Alternatives:** Trust the range: a consumer on 2.3 would test against unproven expectations at `v0.1.0`.
**Consequences:** `v0.1.0` serves 2.5 only. The first consumer's plan accepts that until Phase 2 (parent handles the consumer side).

## D-022 — Capture contract for passing runs (2026-11-29, phase 1)
**Context:** Design review #9: a config viewer needs the proxy's real config and a join to declared identity.
**Decision:** For passing requests the runner writes a capture per case, request, patch and profile: config dump, server info, applied objects, and a join from marker to declared rule to clusters and route entries. Published per tag as a release asset with its own schema, not in the embedded corpus. Defined in Phase 1, built in Phase 2. (our call)
**Alternatives:** Captures in the embedded corpus: large, and tied to runner details.
**Consequences:** The config viewer gets runtime input from the first Phase 2 tag.

## D-023 — One effective expectation; strict schema; older loaders skip (2026-11-29, phase 1)
**Context:** Design review #10: overlapping overrides and loose `unprovable` declarations are ambiguous; older loaders could misread newer cases.
**Decision:** Exactly one effective expectation per request and minor; overrides are complete and must not overlap. `unprovable` only where the loader finds the ambiguity. Closed schema; a loader that meets an unknown field or value skips the case and says "needs a newer loader". Negative and compatibility fixtures in loader tests. (our call)
**Alternatives:** Merge overrides into `expect`: unclear for readers and consumers.
**Consequences:** Additive schema changes need a repo minor tag.

## D-024 — Module release flow (2026-11-29, phase 1; amends D-004)
**Context:** Design review #11: a workspace build can hide a runner that depends on an older corpus.
**Decision:** A committed `go.work` joins the modules for source CI; no `replace` in `runner/go.mod`. Release: tag root, set the runner's requirement to that tag in a release PR, check with `GOWORK=off`, tag `runner/v0.y.z`, then check external import and `go install` from the tags. The runner reports the corpus version it embeds. (our call)
**Alternatives:** One module: rejected in D-004.
**Consequences:** Each release is two commits and two tags.

## D-025 — Multiple delegation backendRefs on one rule (2026-11-29, phase 1)
**Context:** Design review #12: `multiple_children.yaml` has separate delegating rules and cannot stand in. kgateway's `multiple_delegates_per_rule.yaml` came with kgateway#14914 (merged 2026-11-18), after the pinned tags.
**Decision:** No stand-in. An authored Phase 2 case covers the shape and records what the pinned tags do, with a `note` linking #14914. (our call)
**Alternatives:** Copy the later fixture: it describes a fix the pinned tags may not have.
**Consequences:** When a pinned patch contains #14914, the expectation may change through D-012.

## D-026 — Patch pins and module path confirmed (2026-11-29, phase 1)
**Context:** Open questions 1 and 3 of the first design draft.
**Decision:** Pin v2.3.11, v2.4.8 and v2.5.2. The module path stays `github.com/DuncanDoyle/kgateway-route-conformance`; a move on upstream adoption is a new major path, recorded as a risk. (parent's call, 2026-11-29; the owner can override)
**Alternatives:** v2.4.7 and v2.5.1; a neutral organisation now.
**Consequences:** D-006's patch list is confirmed.

## D-027 — Owner answers on the Phase 1 design (2026-11-29, phase 1)
**Context:** Design §14 open questions and the parent's calls in D-026.
**Decision:** (user, 2026-11-29)
1. Chain evidence (§6.5) is allowed as an opt-in, used only where the chain is ambiguous: a child route reachable through more than one parent rule, or a chain of more than one delegation level. Every other case keeps `chain` declared only.
2. Captures (D-022) are built in Phase 2; `v0.1.0` gives config viewers no runtime input.
3. D-026 is confirmed: patches v2.3.11, v2.4.8 and v2.5.2; the module path stays `github.com/DuncanDoyle/kgateway-route-conformance`.
**Alternatives:** Chain declared only everywhere: no case could catch a tool that shows the wrong parent. Chain evidence in every case: cases move away from kgateway's own files where nothing is ambiguous.
**Consequences:** `delegation-multiple-parents` is the first case to use `chain-evidence`. If step 1.2 shows that a parent's header filter does not reach child routes, the option is dropped as §6.5 says.

## D-028 — Loader contract after the step 1.1 review (2026-11-29, phase 1; amends D-021, D-023, D-027)
**Context:** Cross-model review of step 1.1 (`reviews/1.1-codex.md`).
**Decision:** (parent's call, 2026-11-29; the owner can override)
1. The root module embeds the pinned patch of each minor (`versions.yaml`). The default selection returns a case only when `coverage.yaml` lists that exact patch and the profile. Runner version files must agree with it.
2. A chain entry for a parent route may name the delegating rule as `namespace/name#<index>`. With `chain-evidence` every parent entry names its rule.
3. The evidence header is `x-rc-via-<namespace>.<name>.<index>`. Namespaces have no dots, so names cannot collide. Requests may not set headers that start with `x-rc-via-`.
4. The loader accepts `chain-evidence` only on chains that D-027 allows: more than one delegation level, or a child that more than one parent rule in the case selects.
5. An `unprovable` request has every field except `outcome` declared.
6. A well-formed `KGW_*` key the loader does not know skips the case as "needs a newer loader". `KGW_ENABLE_ROUTE_SOURCE_METADATA` (set by the runner) and bad values of known keys are rejected. The allow-list is `KGW_WEIGHTED_ROUTE_PRECEDENCE` only, until a case needs more.
7. A case is skipped only when every schema error is at or under an unknown field or value. Any other error rejects it.
8. The loader accepts only resource kinds it knows the scope of. Other kinds are rejected until a case needs them.
9. The schema stays closed except for three maps with name patterns: `settings`, request headers and signature headers.
**Alternatives:** Keep chains as route names only: a case with two parent rules to one child cannot be proven. Reject unknown `KGW_*` keys: an additive setting would break older loaders.
**Consequences:** Design §4.2, §4.5, §4.6, §6.5 and §11.3 follow these rules.

## D-029 — Unknown schema version skips the whole case (2026-11-30, phase 1; amends D-028)
**Context:** Re-review of step 1.1 (`reviews/1.1-codex-r2.md` #5). D-028 item 7 skips a case only when every error is at or under an unknown field or value.
**Decision:** A `schemaVersion` the loader does not know skips the case as "needs a newer loader", whatever other errors it has. The one exception is a value no version allows, such as `method: HEAD`: it always rejects the case. A newer schema version may change any rule, so the current schema cannot judge the rest of the case. (parent's call; the owner can override)
**Alternatives:** Validate the rest against the current schema: it would reject valid newer cases.
**Consequences:** Typos in `schemaVersion` read as "newer"; `TestLoadEmbedded` (zero skips) catches them in this repo.

## D-030 — Runner facts from step 1.2 on kind (2026-11-30, phase 1; amends D-015, D-016)
**Context:** Plan step 1.2 checked the design's "(inferred)" facts on kind with kgateway v2.5.2 (kind v0.33.0, Kubernetes v1.37.0, Envoy 1.39.6).
**Decision:**
1. Echo image `registry.k8s.io/gateway-api/conformance/echo-basic:v0.1.0` by index digest; the node pulls it. (user, 2026-11-30)
2. The stale-RDS fixture blocks the proxy's xDS port and restarts the controller, so the proxy is disconnected and stale. A connected-but-stale fixture is not built. (user, 2026-11-30)
3. Gate step 3 also requires LDS, RDS and CDS `update_failure` to stay flat: `control_plane.connected_state` reads 1 during reconnect attempts. (parent's call)
4. Gate step 4 needs at least one route configuration of a sent-to port with `last_updated` at or after the last write's second and a changed `version_info`; the last write must change such a route configuration. Listener `last_updated` is not checked, because route edits do not move it. (parent's call)
5. `no-listener` needs `connect: connection refused` on the error stream. Any error-stream message closes the whole port-forward connection, so each `no-listener` probe uses its own connection. (parent's call)
**Alternatives:** Keep `connected_state` alone: the stale fixture passes the gate about half the time.
**Consequences:** Design §6.2, §6.5, §7, §9.2, §9.4, §9.5 and §13 are updated, and their "(inferred)" markers removed. `delegation-unresolved-child` stays inferred until step 1.3, although kind already returned the replacement response for an excluded child. The reserved echo paths of check 10 (`/health`, `/status/`, `/ws`) still cite the v1.5.1 echo source and are rechecked for v0.1.0 in step 1.3.

## D-031 — Case setup writes the routes last, on a serving proxy (2026-11-30, phase 1; amends D-015, D-030)
**Context:** Step 1.2 review (`reviews/1.2-codex.md` #3, #13). Each case brings its own Gateway, so the proxy was not serving when the routes were written. The gate then had no route `version_info` from before the last write, and took its counter baseline after startup failures.
**Decision:** Case setup applies everything except HTTPRoutes first (namespaces, Gateway, markers, echo Pods, other resources) and waits for one ready proxy Pod. It then reads the counter baseline. Just before the last write group it reads every sent-to port's route `version_info` (empty when the port has no route config yet), so the final group must change it. The HTTPRoutes, in `createOrder` groups, are the case's last writes. Gate step 4 requires a route `version_info` that differs from the baseline, so a config from before the routes cannot pass. (parent's call; the owner can override)
**Alternatives:** Keep the order and rely on `last_updated` alone: a config from an earlier write in the same second passes.
**Consequences:** A case cannot depend on HTTPRoutes existing before its Gateway. Cases that edit objects after setup (Phase 2) read a new baseline before each edit.

## D-032 — Findings from the step 1.3 run (2026-11-30, phase 1)
**Context:** Step 1.3 ran the 13 seed cases on kind with v2.5.2 (39 of 39 requests passed, 706 s).
**Decision:** (parent's call; the owner can override)
1. Check 10 follows echo-basic v0.1.0, whose source moved to `kubernetes-sigs/gateway-api-conformance-images`: the reserved paths are `/health`, `/status/`, `/retry/` and `/ws`, checked after `//` is collapsed to `/`, as the echo does before routing. A bare subtree root (`/status`, `/retry`) is reserved too, because the echo redirects it.
2. `same-port-wildcard-listener` shows what v2.5.2 does: on one port a host belongs to the most specific listener that covers it (`filterHTTPListenerIsolationHostnames` in `gateway_listener_translator.go` at v2.5.2, also at v2.4.8, not at v2.3.11). A wildcard listener's route that names that host does not compete there. The case applies from 2.4.
3. `delegation-unresolved-child`'s `replaced` outcome is proven (status 500 with kgateway's replacement text).
4. A 14th seed case, `delegated-vs-standalone-tie-flip`, reverses the ages, so the tie case cannot pass on name order (review `1.3-codex.md` #1).
**Alternatives:** Keep the design's original claim for the wildcard case: v2.5.2 does not behave that way, so the case could never pass (§11.1).
**Consequences:** Design §4.5 and §12 updated. Phase 2 run time is close to the 30-minute limit (plan risk row).

## D-033 — PR #5 follow-ups and the CI choices of step 1.4 (2026-12-01, phase 1)
**Context:** Owner review of the step 1.3 PR (#5), and the parts of design §10 and §11 that the design left to the builder.
**Decision:** (parent's call; the owner can override)
1. Choosing the listener by hostname, most specific first, is core Gateway API (`Listeners` field docs, gateway-api v1.7.0). Whether a route on a less specific listener of the same port may still answer for a host that a more specific listener owns is the optional feature `GatewayHTTPListenerIsolation`. kgateway has it from 2.4 (kgateway#14234, in v2.4.0), not in 2.3. Route-hostname precedence is not kgateway-only: `HTTPRoute.spec.hostnames` in v1.7.0 makes precedence between routes with intersecting hostnames core (most characters in a matching non-wildcard hostname, then in a matching hostname), and using the original route hostnames when the intersections tie is the Extended feature `GatewayRouteHostnameIntersectionPrecedence`. A `hostname-specificity` case says which rule it relies on, and carries `gateway-api-core` only when every expectation follows from core text. Earlier Gateway API versions were not checked. (Fix round 1, review `1.4-codex.md` #7.)
2. New feature tag `listener-isolation` for cases that need that feature. It does not carry `gateway-api-core`. `same-port-wildcard-listener` has it.
3. Known gaps: check 10's reserved paths belong to echo-basic v0.1.0, so a new echo image means checking them again (comments next to the image and the list). The runner sends the path as written, so a case can test whether slash merging changes matching (`/a//b` against an exact `/a/b` rule and a fallback). It cannot test the path the backend received, because the echo collapses `//`; that needs a backend that does not rewrite the path, in a later phase (review #8).
4. The descriptions of `delegated-vs-standalone-tie` and `-flip` say that the pair pins the root's age, not the child's age and not the name. Requests and expectations are unchanged.
5. Admission is a runner command, `runner admission -minor <minor>`, not a Go test: it reuses the kind installer and the loader, and runs the same way locally and in CI. It installs only the Gateway API CRDs and the `kgateway-crds` chart. All of a case's Namespaces, explicit or derived, are created for real first, wherever they are in the resource list, because a dry run in a missing namespace fails (review #3). Every other object, marker Services included, then gets a server-side dry-run apply. Each rejected object is printed with its case, file (or "derived marker") and name.
6. Coverage is a runner command, `runner coverage -reports <dir> -expect <minor>/<profile> [-expect ...] [-out <file>]`; at least one `-expect` is required, so the matrix check cannot be left out. Each report header carries `corpusDigest`, a SHA-256 over the cases and the minor's effective expectations; a report from another corpus is an error, and so is one from another patch or from overridden charts. The digest is needed because a source build's corpus version (`devel <sha> (modified)`) cannot show uncommitted edits. A case is listed for a (patch, profile) only when every request the corpus defines for the minor has exactly one result in the reports, all `pass` or `unprovable-declared` (review #1). A case-level `skipped` entry for a case the loader skipped ("needs a newer loader") is accepted and the case is left out; any other entry for a case that is not loaded is an error. Output is byte-identical to the committed format.
7. A release PR is any PR that changes `runner/go.mod` or `runner/go.sum`. `release-check` runs on every PR and decides from the full PR diff (`base...head`), because a workflow path filter sees only the first 300 files (review #5). The diff is path-scoped with rename detection off, so a rename or delete of either file counts, and a failed `git diff` fails the job; it also runs on tags `v*` and `runner/v*`. While `runner/go.mod` does not require the root module, the PR check passes with a notice; on a runner tag a missing requirement fails. `runner/v0.y.z` must require root `v0.y.z` (review #2). `runner/go.mod` may have no `replace` at all, since Go refuses a versioned `go install` of a module with one (review #6). The runner tag check installs with `go install …/runner/cmd/runner@v0.y.z`, which Go resolves to the tag `runner/v0.y.z`.
8. kind and helm are installed in CI from their release downloads, pinned by version and SHA-256 (helm v4.3.2), not through a third-party action.
9. The CI matrix of (minor, profile) cells lives in one file, `.github/runner-matrix.json`. It feeds the runner and admission matrices, and the coverage job passes each cell as `-expect`, so a cell without a report fails coverage (review #4). `.github/scripts/matrix-cells.sh` validates the file (exactly one JSON value: a non-empty array of string `minor` and `profile`, the profile matching the runner's profile name rule, which `run -profile` and `-expect` also enforce) for both uses, and the coverage step fails if it yields no cells.
**Alternatives:** Admission as a Go test behind an env var: it would need its own cluster setup and could not be run on one case from the command line. Release PR by branch name: a PR on another branch would skip the check.
**Consequences:** Design §4.1, §4.5, §10, §11.3, §11.4 and plan step 1.4 updated. Items 1, 3, 5, 6, 7 and 9 were revised after the step 1.4 review (`reviews/1.4-codex.md`). Reports written before `corpusDigest` existed cannot be used for coverage. A loader older than this tag skips `same-port-wildcard-listener` as "needs a newer loader"; no tag exists yet, so no consumer is affected.

## D-034 — `creationOrder` with kind-qualified entries (2026-12-02, phase 1; amends D-010, D-020)
**Context:** Before the `v0.1.0` tag the owner read `createOrder` as the order in which files are applied. "Create order" also reads as a verb phrase. The field sets object ages; Kubernetes calls that `creationTimestamp`. Gateway API v1.7.0 also gives age-based precedence to ListenerSets (`listenerset_types.go`: the Gateway's own listeners, then ListenerSets oldest first, then namespace/name), so ordering may not stay HTTPRoute-only.
**Decision:** (user, 2026-12-02)
1. The case field `createOrder` is renamed `creationOrder`. It orders objects, not files: groups are created in list order, at least one second apart, oldest first.
2. Entries are `Kind/namespace/name`, such as `HTTPRoute/infra/z-root`. In `v1alpha1` the loader orders only kind HTTPRoute. Following D-023, a well-formed entry of another kind skips the case as "needs a newer loader" (field `creationOrder[i][j]: "<Kind>"`), like an unknown setting. Schema errors and check 9 win over this and every other skip except an unknown `schemaVersion` (D-029); check 9 runs first, on the settings read straight from the document (exact top-level keys), before schema validation, typed decoding or any skip; a newer `schemaVersion` is decided from that same read, never from error text (reviews `creation-order-codex.md`, `-r2`). Malformed entries stay errors: a bad form always, and missing or duplicate objects or an unlisted HTTPRoute in a case that is not skipped. The other rules of D-010 and D-020 stay: every HTTPRoute is listed, no missing or duplicate entries, synthetic timestamps for offline consumers, and the runner checks the real timestamps.
3. The Go API follows: `Case.CreationOrder` is `[][]KindRef`, so a new kind is an additive change. ListenerSet is the expected next kind; how kgateway applies ListenerSet age is not verified. A cluster-scoped kind would need a new entry form, since `Kind//name` fails the schema; ListenerSet is namespaced and does not.
**Alternatives:** Keep `createOrder`: the owner's reading shows it is easy to misread. A route-only name such as `routeCreateOrder`: a ListenerSet case would then need a new field or schema version. Accept every kind now: the runner and loader would order objects whose effect on kgateway nobody has checked.
**Consequences:** Schema, loader, runner, the four tie cases, fixtures (`08-creation-order-missing`, `08-order-kind-malformed-sibling`, `09-runner-key-with-unknown-scheme`, `09-runner-key-with-unknown-order-kind`, and a `newer-order-kind` case in the compatibility fixtures), `doc.go`, design §4.6, design §4.1, §4.4, §4.5 and §9.3, the plan, CONTRIBUTING and CHANGELOG use the new name. No tag exists yet, so no consumer is affected. A loader from this tag skips a later case that orders another kind; `TestLoadEmbedded` keeps this repo's own corpus free of skips. A skipped case's other creationOrder errors are not reported, as with an unknown setting.

## D-035 — Tags after the phase review (2026-12-04, phase 1; amends the plan of step 1.4)
**Context:** The plan put the `v0.1.0` and `runner/v0.1.0` tags in step 1.4, before the phase review. The lifecycle the project follows now has a release gate: every tag waits for a cross-model review of the release diff, a pre-release check and the owner's approval of the exact SHA.
**Decision:** (parent's call, following the lifecycle's release gate; the owner can override) Step 1.4 ends with CI and docs (merged as #6). The tags move to phase close: phase review and triage, then the release gate, then root `v0.1.0`, the release PR, and `runner/v0.1.0`. The phase review covers the release diff, since there is no earlier tag.
**Alternatives:** Tag at the end of step 1.4: a tag would go on code that no phase review has seen, and a fix from that review would need a new tag at once.
**Consequences:** Plan step 1.4 and phase close, `phase-status.md` and the roadmap show the new order. Consumers get the tag later, after the review.

## D-036 — Fixes from the phase 1 review (2026-12-04, phase 1; amends D-012, D-021, D-027, D-029)
**Context:** The cross-model phase review (`reviews/phase-codex.md`) held the tags on six findings. The owner accepted all six.
**Decision:** (owner accepted the findings; the details are the parent's call)
1. **Pre-tag gate on the exact SHA.** `release-check` also runs on every push to `main`. It checks that `runner/go.mod` has no `replace`, and runs a clean consumer module (a `replace` to the checkout) against that commit's root module: `Select("2.5", default)` must equal what `coverage.yaml` lists for the pin, with nothing skipped. When the push changes `runner/go.mod` or `go.sum` and the runner requires a root tag, it also runs the released-runner checks of item 4. The post-tag import and install checks stay. A tag goes only on a `main` commit where every workflow passed, this one included.
2. **Header evidence needs an echo.** The loader rejects `chain-evidence` on a request whose expected rule does not forward to an echo backend. A redirect or direct response reflects no headers. The runner's settling also compares the reflected evidence headers, so responses with the wrong headers do not count.
3. **`LoadFS` coverage is the caller's attestation.** Coverage joins cases by name, patch and profile only. The embedded corpus (`Load`) carries the coverage CI verified for that module version. Coverage read through `LoadFS` is valid only for an unmodified snapshot of the same tag. Documented in `doc.go`, README and design §11.3; no code change.
4. **The runner release runs the tagged corpus.** On a release PR, on the merged release commit and on the runner tag, the root module must equal the required root tag: `git diff <tag> HEAD` is empty outside `runner/`, `docs/`, `.github/` and the top-level `README.md`, `CHANGELOG.md` and `CONTRIBUTING.md`. Everything else (Go files, `go.mod`, `go.sum`, `cases/` including `cases/README.md`, `schema/`, `coverage.yaml`, `versions.yaml`, `testdata/`) counts as root module content.
5. **Newer schema skip before the JSON conversion.** The loader reads `schemaVersion` before converting the YAML to JSON values, so a newer case with a value JSON cannot hold (an unquoted date) is skipped, as D-029 says.
6. **Input order.** `Case.Objects` and the schema's `resources` are in input order. Live consumers follow the runner's staging (Namespaces and markers, then other objects, then HTTPRoutes in `creationOrder` groups); offline consumers use the synthetic timestamps.
**Alternatives:** Bind coverage to a content digest of each case (item 3): stronger, but a new coverage format before the first tag. Run kind CI with the standalone runner build (item 4): costs a second kind run per release and still needs the same identity rule to name what was tested.
**Consequences:** Design §6.5, §9.3, §10, §11.3, §11.4 and §4.1, README, CONTRIBUTING and `doc.go` follow. Development on `main` after a runner release does not trip item 4, because the main-push check runs it only on a push that changes the runner's `go.mod` or `go.sum`.

## D-037 — Phase 2 covers kgateway 2.3, 2.4 and 2.5 only (2026-12-17, phase 2)
**Context:** The owner was asked whether Phase 2 should also cover 2.1 (latest v2.1.3, Gateway API v1.4.0) and 2.2 (latest v2.2.9, v1.4.1). Route order is the same from 2.1 to 2.3, but the listener code and CRDs differ.
**Decision:** (user, 2026-12-17) 2.3–2.5 only. 2.1 and 2.2 are out of support.
**Alternatives:** Add 2.2, or 2.1 and 2.2: more cells for minors nobody supports.
**Consequences:** `versions.yaml` keeps its three pins. Design phase 2 §2.

## D-038 — Every case on every pinned minor in its range (2026-12-17, phase 2; extends D-006)
**Context:** Phase 1 proved cases on 2.5 only. The minors differ in sort keys, listener isolation and CRDs (design phase 2 §3.1).
**Decision:** (our call) CI runs each case on every pinned minor in its range, in the cell of its profile. A behaviour that does not exist on a minor narrows the range; a behaviour that differs uses an override whose reason cites the source file and tag. No case asserts the status condition of a replaced rule, and no case repeats a rule name.
**Alternatives:** Copied cases per minor: P1 §7 already rules them out.
**Consequences:** Design phase 2 §3.2; guards in §3.3.

## D-039 — Shards, with coverage derived from the corpus and matrix (2026-12-17, phase 2; amends D-021)
**Context:** About 50 s per case; the `default` cell of 2.5 will hold about 34 cases. The design review (`reviews/design-codex.md` #3) showed that coverage checked only what the reports themselves claimed.
**Decision:** (our call) A cell runs in `n` shards from the matrix; a case goes to shard `fnv32(name) mod n`. Coverage derives the expected (cell, shard, case, request, execution) set from the corpus and the matrix, and rejects a wrong shard count, a misplaced case, a missing shard, missing, unexpected and duplicate results. Shard counts follow a measured 30-minute target per job.
**Alternatives:** A shared Gateway per batch: cases would share a proxy, so one case's routes could change another's winner.
**Consequences:** Report header gains cell and shard; design phase 2 §4.

## D-040 — HTTPS cases (2026-12-17, phase 2; supersedes D-008)
**Context:** The roadmap adds HTTPS listeners with SNI. Cases must not carry key material. The design review (#1) showed that a plain TLS client would turn its own verification errors into a refusal, and fail a correct catch-all listener.
**Decision:** (our call) Additive `v1alpha1` fields: `scheme: https`, `sni`, a top-level `tls` list of Secrets the runner generates from a per-case CA, an optional proven `certificate`, and the outcome `tls-refused` with a control that must pass. The client checks only the chain to the case CA, never names. `tls-refused` needs proof from the proxy: no ServerHello after the ClientHello, plus the proxy-side proof for its `refusal` (amended by D-046: `no_filter_chain_match` for `no-chain`, the reject chain's `downstream_cx_no_route` for `reject-chain`; round 2 #1, round 6 #1); every other observation is classified by design phase 2 §5.5 (round 7 #2). `certificate` names the serving listener only when one listener on the port uses that Secret.
**Alternatives:** Secrets in case files: key material in a public corpus, and the loader would have to allow the Secret kind.
**Consequences:** Design phase 2 §5; `v0.2.0` is a minor bump.

## D-041 — The `weighted` profile on every minor (2026-12-17, phase 2)
**Context:** The setting and annotation are identical at the three tags. A consumer's route prediction waits on weighted coverage.
**Decision:** (our call) A `weighted` cell per minor, with three weighted cases.
**Consequences:** Design phase 2 §6.

## D-042 — Captures from the accepted snapshot, joined by evidence class (2026-12-17, phase 2; amends D-022)
**Context:** Phase 1 carry-over: captures must use the gate-validated snapshot of the serving Pod (`reviews/1.2-codex.md` #14), and the contract must say how passing requests without a marker are recorded (`reviews/1.3-codex.md` #4). The design review added evidence classes (#7), snapshot selection (#8), redaction (#9), identity (#17) and completeness (#6).
**Decision:** (our call) One snapshot per accepted gate pass; an invalidated attempt's snapshot is dropped. Every `pass` or `unprovable-declared` request gets a capture whose `join.yaml` keeps each fact's evidence class. A separate exporter keeps allow-listed config types and fields, fails closed on unknown extension types wherever they sit, keeps the case objects as written, the generated non-Secret objects and a live projection with the checked timestamps, drops secrets and credential values, and names what it dropped. One capture per execution. Keys are scoped to a build (commit and corpus digest) and bound to a tag at publication; Envoy names stay local to a dump. The coverage job checks the archive holds exactly the expected keys.
**Consequences:** Design phase 2 §7.

## D-043 — Release assets from the trusted `main` run (2026-12-17, phase 2)
**Context:** The bundle and reports must belong to the exact tagged commit. A SHA alone does not identify a trusted run (design review #4), and a PR cannot rehearse against a `main` run of its own commit (#5).
**Decision:** (our call) A `release` workflow on `v*` tags selects the `ci.yaml` push run on `main` for the tag's commit (latest attempt, success, every artifact stamped with that attempt, so a partial rerun fails), validates the artifacts as data in a read-only job, and only then publishes from a job with `contents: write`. PRs test selection over recorded API responses; a rehearsal job runs against `main` and is part of the pre-release check, which also needs 14 days left before the artifacts expire. After tagging, expired artifacts block publication; the tag never moves. `release.yaml` binds tag, commit, run and a per-minor corpus digest, each checked against the tagged checkout.
**Alternatives:** Run the runner again on the tag: a second kind run per minor, with results that could differ from the gated run.
**Consequences:** Design phase 2 §8; sub-phase 2.5 is separate from the capture work.

## D-044 — A kgateway bug with a released fix is never an expected result (2026-12-19, phase 2)
**Context:** kgateway#14914 misroutes when one rule has several delegation backendRefs. The fix shipped in v2.4.9 and v2.5.3 (2026-12-17); 2.3 has no backport. The draft proposed recording the bug as released behaviour on the old pins.
**Decision:** (user, 2026-12-19) The corpus does not record a kgateway bug as an expected result once a fix has shipped in a patch. A minor that never gets the fix leaves the case's range, and the case's `note` says why. D-002 (the corpus states what released kgateway does) still covers real differences between minors that are not bugs, such as 2.5's hostname sort key. `delegation-multiple-delegates-per-rule` sets `min: "2.4"` and expects the fixed behaviour.
**Alternatives:** Record the bug as the expected result on the old pins (the draft's proposal); leave the case out of Phase 2.
**Consequences:** Design phase 2 §3.1, §9; needs D-046.

## D-045 — Repeated executions and `requires` (2026-12-17, phase 2; amends D-028)
**Context:** P1 §4.4 runs `tie-namespace-name` three times, but coverage counts exactly one result per request (design review #2). The `v0.1.0` loader rejects an unknown resource kind as an error, which would fail a whole `LoadFS` of a newer corpus (#11).
**Decision:** (our call) A case may set `executions: n`; coverage expects `n` results per request and counts the case only if all pass. A case that needs a kind or loader behaviour `v0.1.0` lacks sets `requires: [..]`, a field older loaders skip on. CI runs the tagged `v0.1.0` loader over the new corpus.
**Consequences:** Design phase 2 §3.4, §9.2.

## D-046 — Pins move to v2.4.9 and v2.5.3; `misdirected` outcome (2026-12-19, phase 2; amends the Phase 2 design's non-goals)
**Context:** v2.4.9 and v2.5.3 (2026-12-17) carry the #14914 fix and #15158, which kgateway marks breaking: HTTPS and TLS listeners on one port are isolated by hostname, with 421 Misdirected Request for a more specific listener's hostname and reject chains that close the connection. Route ordering, delegation merge, the Gateway API version and the controller chart are unchanged from v2.4.8 and v2.5.2 (same git blobs).
**Decision:** (user, 2026-12-19: the pin move; our call: the outcome and proofs) Phase 2 pins v2.3.11, v2.4.9 and v2.5.3. A new outcome `misdirected` (421), proven by Envoy's chain selection, the certificate and the 421 virtual host the Host picks. `tls-refused` states its `refusal`: `no-chain` (proof: `no_filter_chain_match`) or `reject-chain` (proof: the reject chain's `tcp.<prefix>.downstream_cx_no_route`); the runner never picks the proof from what it observes. Amends D-040. HTTPS cases override 2.3, which has neither behaviour.
**Alternatives:** Keep the old pins and defer the #14914 case (leaves D-025 open and proves patches one release behind).
**Consequences:** Design phase 2 §2, §2.1, §3.1, §5.3–§5.5, §7, §9, §10; plan 2.1 and 2.3. Consumers on v2.4.8 or v2.5.2 get no verified cases from `v0.2.0`; the `v0.2.0` notice says so.

## D-047 — The status race on 2.3 and 2.4 fails a run; it is not worked around (2026-12-19, phase 2)
**Context:** In one of five full 2.3 runs, kgateway v2.3.11 never wrote a status for the delegated child `a/route-b` of `delegation-relative-paths`; Envoy routed it correctly. `syncRouteStatus` reads the route from the manager cache and skips it, without a retry, when that cache does not have it yet (`proxy_syncer/status_syncer.go`, v2.3.11 and v2.4.9). kgateway#14519 moves the read to the KRT cache; it is in v2.5.3 only. The gate needs every route's status, so the case fails.
**Decision:** (user, 2026-12-19) The runner keeps the status gate on every minor and does not nudge a route to get a status. A run that hits the race fails with the gate's reason and is rerun. No expectation changes.
**Alternatives:** Touch a route without status at the step timeout (untested; hides a kgateway bug inside the tool that tests kgateway); ask kgateway to backport #14519 to 2.3 and 2.4 (a large refactor).
**Consequences:** Design phase 2 §3.1 row "Route status write". 2.3 and 2.4 cells may need a rerun; 2.1b's run-time measurement counts reruns.
