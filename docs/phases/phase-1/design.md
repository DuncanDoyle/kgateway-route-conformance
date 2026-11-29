# Phase 1 — Schema, loader, runner and first cases: Design

**Status:** Written, waiting for the cross-model review and the owner's approval. No code before approval.
**Date:** 2026-11-29
**Base:** n/a until the first commit
**Roadmap:** `docs/roadmap.md`, Phase 1
**Decisions:** D-001 … D-013 in `docs/decisions.md`
**kgateway refs:** at the tags named. Every kgateway path in this document was checked with `gh api repos/kgateway-dev/kgateway/contents/<path>?ref=<tag>` on 2026-11-29.

Markers: "(user, 2026-11-28)" is a decision the owner made; "(our call)" is a decision this design makes and the review may challenge; "(inferred)" is a fact or behaviour this design assumes but did not verify.

## Decisions for this phase

| # | Decision | Marker | Where |
|---|---|---|---|
| D-001 | The repo holds cases, a JSON Schema, a Go loader and a reference runner. No predictor. Public, neutral, Apache-2.0. | (user, 2026-11-28) | §3 |
| D-002 | The corpus describes what released kgateway does, per minor. It does not say what kgateway should do. | (our call) | §11.1 |
| D-003 | Declared rule identity comes from the fixture: each forwarding rule sends to its own marker Service, served by the upstream Gateway API echo image | (our call) | §6 |
| D-004 | Two Go modules: the root module (loader and embedded corpus) and `runner/` | (our call) | §3.2 |
| D-005 | The runner reaches the proxy by port-forward to the proxy Pod | (our call) | §9.3 |
| D-006 | Minors 2.3, 2.4, 2.5 (user, 2026-11-28); pinned patches v2.3.11, v2.4.8, v2.5.2 (our call). Phase 1 proves v2.5.2 only. | mixed | §8 |
| D-007 | Settings are allow-listed `KGW_*` environment names. Cases that share settings share one install. | (our call) | §7 |
| D-008 | HTTP listeners only in Phase 1. HTTPS with SNI is an additive schema change in Phase 2. | (our call) | §4 |
| D-009 | Four outcomes, each with an evidence class per field | (our call; outcome names refine the first consumer's sketch) | §5 |
| D-010 | `createOrder` groups; the loader gives offline consumers synthetic timestamps with the same order | (our call) | §4.4 |
| D-011 | Reconciliation: status gate, xDS quiet check, then 3 consistent answers | (our call) | §9.4 |
| D-012 | Tags and the expectation rule: expectations change only with runner evidence, never for a consumer | (our call; the rule comes from the first consumer's design) | §11 |
| D-013 | Feature tag `gateway-api-core` marks cases a spec-only predictor must pass | (our call) | §4.1 |

## 1. Intent and why

Several tools predict which HTTPRoute rule handles a request on kgateway: a UI's route tester, a config viewer's route provenance, a CLI later. The answer depends on rules that are kgateway-specific and change between minors: delegation and matcher inheritance, kgateway's route order (`sortable_route.go`), how listeners on one port share virtual hosts, and rule replacement. Each tool can get these wrong in the same quiet way: its own unit tests agree with its own reading of the code.

This repo gives those tools one reference. A case states a set of resources and, for each request, the outcome. A reference runner proves every expectation against a real kgateway release on kind. Tools load the cases at a pinned tag and compare their predictions.

The project must read as neutral and upstream-friendly, so kgateway can adopt it later. It names no product other than kgateway and Gateway API, and it reuses kgateway's own test inputs where it can, so maintainers recognise them.

## 2. Goals and non-goals

**Goals**
1. A versioned case format (`v1alpha1`, JSON Schema) that states resources, requests and outcomes, with per-minor overrides.
2. A Go loader that decodes and validates cases and returns the full object set a consumer needs, including the objects the runner adds.
3. A reference runner that proves each expectation on kind against a pinned kgateway release, and a report per run.
4. About 12 seed cases proven on v2.5.2 in CI, tagged `v0.1.0`.

**Non-goals**
- Any predictor of the winner. Predictors live in consumers.
- Loser reasons and shadowing. Consumers assert those in their own tests; a response cannot prove why a rule lost.
- Policy effects (rewrite, auth, ext-proc), and which weighted backend serves one request.
- GRPCRoute, TLSRoute and TCPRoute.
- Minors 2.3 and 2.4 in CI, HTTPS listeners, the weighted-precedence profile (Phase 2).

## 3. Precedent and layout

### 3.1 What we take from the Gateway API conformance suite

The Gateway API suite (`sigs.k8s.io/gateway-api` `conformance/`) keeps test manifests next to tests, embeds them with `go:embed` (`conformance/embed.go`), uses one echo image (`echo-basic`) that reports which backend answered, waits for a run of consistent responses before it checks (`RequiredConsecutiveSuccesses`), tags tests with features, and writes a `ConformanceReport` per implementation version.

| Taken | Changed, and why |
|---|---|
| Embedded manifests; the same files drive every consumer | Cases are data (`case.yaml`), not Go test functions, so consumers in any language can read them |
| `echo-basic` as the backend; it reports `service` from `SERVICE_NAME` | One marker Service per declared rule, so the echo proves the rule, not just the backend (§6) |
| Feature tags to select tests | One tag, `gateway-api-core`, marks cases whose expectation follows from the Gateway API spec alone (§4.1) |
| Consecutive consistent responses before checking | Kept, after a status gate and an xDS quiet check (§9.4) |
| A report per run | Same idea; our report adds the evidence for each request (§9.6) |

### 3.2 Layout

```text
schema/v1alpha1/case.schema.json   JSON Schema for case.yaml
cases/<name>/case.yaml             one directory per case
cases/<name>/*.yaml                Kubernetes resources of the case
embed.go, loader.go, ...           root module: loader, embeds cases/ and schema/
runner/                            separate Go module: reference runner and its CLI
.github/workflows/                 loader tests; runner per minor and profile
CHANGELOG.md                       includes every expectation change (§11)
```

**Two modules (D-004).** Consumers import only the root module. It depends on a YAML decoder and a JSON Schema validator, nothing from Kubernetes client libraries. The runner module brings client-go, Helm and kind; it is tagged `runner/v0.y.z` (Go's multi-module tag form). Root module path: `github.com/DuncanDoyle/kgateway-route-conformance` (inferred to stay until an upstream move; a move is a new module path and a major tag).

## 4. Case format, `v1alpha1`

### 4.1 Top-level fields

| Field | Req. | Meaning |
|---|---|---|
| `schemaVersion` | yes | `v1alpha1` |
| `name` | yes | Equal to the directory name; lowercase, digits and `-` |
| `description` | yes | One or two sentences: the behaviour the case shows |
| `source` | no | Where the case was adapted from: `{repo, path, ref}` with `ref` a tag. Authored cases omit it. |
| `kgateway` | yes | Minors the case holds for: `{min: "2.3"}`, optional `max`. The runner skips other minors. |
| `features` | no | Tags for filtering, e.g. `delegation`, `matcher-inheritance`, `route-weight`, `hostname-specificity`, `replacement`, `gateway-api-core` |
| `settings` | no | Controller settings as allow-listed `KGW_*` names and string values (§7). Empty means chart defaults. |
| `resources` | yes | Files in the case directory, applied in this order |
| `createOrder` | no | Groups of objects whose creation order matters (§4.4) |
| `nonForwarding` | no | Rules that do not forward to a backend, each with its response signature (§6.3) |
| `requests` | yes | One or more requests with expectations (§4.2) |

`gateway-api-core` means: a spec-only predictor must give the same answer. It is set only when every expectation follows from the Gateway API precedence rules (exact before prefix, longest prefix, method, header count, query count, oldest route, then namespace/name). kgateway's own steps (regex order, weights, hostname specificity, delegation) never carry it.

### 4.2 Requests and expectations

| Field | Req. | Meaning |
|---|---|---|
| `name` | yes | Unique within the case |
| `request` | yes | The request (next table) |
| `expect` | yes | Expectation for every minor in range |
| `overrides` | no | `[{minors: ["2.5"], expect: {...}, reason: "..."}]`; `reason` is required and cites the tag's code or release note |

| `request` field | Req. | Meaning |
|---|---|---|
| `port` | yes | Listener port the request is sent to |
| `host` | yes | `Host` header |
| `method` | no | Default `GET` |
| `path` | yes | Raw path and query, as sent, starting with `/` |
| `headers` | no | Map of name to one value |
| `scheme` | no | `http` only in Phase 1; `https` with `sni` is added in Phase 2 |

| Expectation field | For | Meaning |
|---|---|---|
| `outcome` | all | `match`, `no-match`, `replaced` or `no-listener` (§5) |
| `route` | `match` (required), `replaced` (optional) | `{namespace, name}`; kind is HTTPRoute in `v1alpha1` |
| `rule` | with `route` | `{index: n}` (declared index in the route's spec) or `{name: x}` |
| `listener` | `match`, optional | `{gateway: {namespace, name}, name: <sectionName>}` |
| `chain` | `match`, optional | Delegation chain from the root route to `route`, as `namespace/name` strings |
| `unprovable` | optional | `{reason}`: the runner cannot prove the route and rule for this request (§6.4) |
| `note` | optional | Free text, e.g. a link to the upstream issue when the behaviour is a known bug (§11.1) |

### 4.3 Example

```yaml
schemaVersion: v1alpha1
name: delegation-matcher-inheritance
description: A child rule inherits the parent's path prefix and header match when inheritance is on.
source: {repo: kgateway-dev/kgateway, path: test/e2e/features/route_delegation/testdata/matcher_inheritance.yaml, ref: v2.5.2}
kgateway: {min: "2.3"}
features: [delegation, matcher-inheritance]
resources: [gateway.yaml, routes.yaml]
requests:
  - name: inherited-header
    request: {port: 8080, host: example.com, path: /anything/team1/foo, headers: {x-team: one}}
    expect:
      outcome: match
      route: {namespace: team1, name: svc1}
      rule: {index: 0}
      chain: [infra/root, team1/svc1]
  - name: header-missing
    request: {port: 8080, host: example.com, path: /anything/team1/foo}
    expect: {outcome: no-match}
```

Field values above are illustrative; the real case comes from the cited file.

### 4.4 `createOrder` and timestamps

Tie cases depend on `creationTimestamp`, which has one-second resolution in Kubernetes.

- `createOrder` is a list of groups; each group lists objects as `Kind/namespace/name`. An object appears at most once.
- Objects not listed are created first, in `resources` order. Then each group in turn. Objects in one group should get the same timestamp; groups get strictly increasing timestamps.
- The runner waits for the next whole second between groups. After creation it reads the timestamps back. If the order or equality does not hold, it deletes and retries the case up to 3 times, then reports `setup-failed` (never a pass).
- **For offline consumers** the loader sets synthetic timestamps with the same relationships: unlisted objects at T0, group *i* at T0 + *i* + 1 seconds. A consumer that orders by timestamp then sees what the live proxy saw.

### 4.5 Loader checks beyond the schema

The loader rejects a case when:

1. A resource is not a Kubernetes object, or is cluster-scoped other than a Namespace (no GatewayClass, no CRDs). Gateways must use `gatewayClassName: kgateway`.
2. A Service `backendRef` has no port, or one marker Service is referenced with two ports (§6.1).
3. A rule that neither forwards to a Service nor delegates to HTTPRoutes is missing from `nonForwarding`.
4. A marker is used by more than one declared rule, and an expectation names one of those rules without `unprovable` (§6.4).
5. An expectation names a route, rule or listener that is not in the resources, or a rule index out of range.
6. A `createOrder` entry names a missing object, or names one twice.
7. A `settings` key is not in the allow-list (§7).
8. A request path starts with `/health`, `/status/` or `/ws`. The echo image answers these itself, so a response would not show the rule (verified in `echo-basic.go` at gateway-api v1.5.1).
9. An override names a minor outside the case's range, or has no `reason`.

## 5. Outcomes and how each is proven

| Outcome | Meaning | Runner's evidence |
|---|---|---|
| `match` | A forwarding rule wins | Response body is echo JSON whose `service` is a marker, and `namespace` matches. The marker maps to exactly one declared rule (§6). |
| `match`, non-forwarding rule | A redirect or direct-response rule wins | The response matches the rule's signature in `nonForwarding`; reported as "identified by response" |
| `no-match` | No rule in the selected virtual host matches, or no virtual host matches the host | Status 404 and no echo body. Both causes look the same to the client; the case may say which in `note`, but the runner does not prove it. |
| `replaced` | kgateway answers with its own direct response for an invalid rule or an unresolved delegation | Status 500 and kgateway's body `invalid route configuration detected and replaced with a direct response.` (same text at v2.3.11, v2.4.8 and v2.5.2, `pkg/kgateway/translator/irtranslator/route.go`) |
| `no-listener` | Nothing listens on the port | The connection to the proxy Pod's port is refused or closed before any HTTP response (inferred: the shape of this error through port-forward is confirmed in plan step 1.2) |

**Evidence per field.** The report labels each checked field with its evidence class.

| Field | Class | How |
|---|---|---|
| `outcome` | proven | By the response, as above |
| `route`, `rule` (forwarding) | proven | Marker in the echo body |
| `route`, `rule` (non-forwarding) | identified by response | Signature in `nonForwarding` |
| `route`, `rule` for `replaced` | declared | kgateway's body is the same for every replaced rule; the rule is not provable by the response |
| `listener` | status-checked | The route has an `Accepted=True` parent status for a parentRef that resolves to this listener, and the listener is on the request's port |
| `chain` | declared | Not checked by the runner. Where the minor has route source metadata, the runner records it as a diagnostic only. |

A consumer can read the class from the loader and decide how much weight to give a field. Declared fields are still reviewed against kgateway's source when the case is written.

## 6. Echo backends and declared identity

### 6.1 Markers

A **marker** is a Service referenced by a rule's `backendRefs`. The case YAML does not define marker Services; the loader derives them from the routes and adds them to the object set it returns, and the runner applies the same objects. Each marker Service selects the echo Pod of its namespace and gets its own target port.

kgateway compacts delegated rules and matches before numbering them (`pkg/kgateway/translator/httproute/delegation_helpers.go`), so an emitted `_rule-0` can be declared rule 1. Its route source metadata also omits the delegation chain. Markers avoid both problems: the identity is in the fixture, not in Envoy names.

### 6.2 The echo image

One image: `gcr.io/k8s-staging-gateway-api/echo-basic`, pinned by digest, at the tag the Gateway API conformance base manifests use (`v20260204-monthly-2026.01-60-g28382302` at gateway-api v1.5.1).

- One echo Pod per namespace per case. It has one container per marker in that namespace. Each container sets `HTTP_PORT` and `H2C_PORT` to unique ports (containers share the Pod's network) and `SERVICE_NAME` to the marker name, and `NAMESPACE` from the downward API.
- The echo body reports `service` and `namespace`, so a response names the marker directly.
- A Pod with many containers is cheaper than a Deployment per marker and starts as one unit. The limit is 30 markers per namespace per case (our call; the loader enforces it).

### 6.3 Non-forwarding rules

A rule with a `RequestRedirect` filter or a kgateway direct response has no backend. The case lists it in `nonForwarding` with a signature: `status` and optionally headers (e.g. `location`) or a body substring. The loader checks that signatures are pairwise distinct, and distinct from kgateway's replacement response and a bare 404. Delegating rules (all `backendRefs` of kind HTTPRoute) are exempt: they emit no route of their own.

### 6.4 Unprovable requests

If two declared rules share a marker, or two non-forwarding signatures are equal, the runner cannot tell them apart. Such a request must carry `unprovable: {reason}`. The runner then checks only the outcome and reports the request as `unprovable-declared`. An undeclared ambiguity fails CI. No expectation rests on ambiguous evidence.

## 7. Settings and profiles

Settings that change routing are controller environment variables (`envconfig.Process("KGW", ...)` in `api/settings/settings.go`). The chart sets them through `controller.extraEnv` (present at v2.3.11, v2.4.8 and v2.5.2).

| Key | Values | Default | In profile |
|---|---|---|---|
| `KGW_WEIGHTED_ROUTE_PRECEDENCE` | `"true"`, `"false"` | `false` | `weighted` (Phase 2) |
| `KGW_VALIDATION_MODE` | `STANDARD`, `STRICT` | `STANDARD` | reserved; added only with a case that needs it |

- A **profile** is a distinct `settings` map. The runner installs kgateway once per (minor, profile) and runs the cases of that profile. Phase 1 has only the default profile.
- `KGW_ENABLE_ROUTE_SOURCE_METADATA` is set by the runner, never by a case: on where the minor has it (2.4 and 2.5), for diagnostics. It adds metadata to routes and does not change matching (inferred; plan step 1.2 compares one case with it on and off).
- A setting that matters for one minor only is still one profile; cases restrict minors with `kgateway.min` and `max`.

**Per-minor differences** are expressed with `overrides` on a request (§4.2), never by copying the case. Example: on 2.5, route hostname specificity comes before path (`sortable_route.go` at v2.5.1; absent at v2.4.7), so a case where the two disagree has `expect` for 2.3 and 2.4 and an override for 2.5.

## 8. Versions

| Minor | Patch | Gateway API CRDs (from the tag's `go.mod`) | In CI from |
|---|---|---|---|
| 2.3 | v2.3.11 | v1.5.1 | Phase 2 |
| 2.4 | v2.4.8 | v1.6.1 | Phase 2 |
| 2.5 | v2.5.2 | v1.7.0 | Phase 1 |

- These are the latest patches on 2026-11-29 (`gh release list -R kgateway-dev/kgateway`). `sortable_route.go` and `gateway_listener_translator.go` have the same git blob at v2.4.7 and v2.4.8, and at v2.5.1 and v2.5.2, so consumers that cite v2.4.7 or v2.5.1 read the same order code.
- Gateway API CRDs come from the standard channel. Experimental CRDs (for example ListenerSet) are added only with a case that needs them (our call).
- Charts: `oci://cr.kgateway.dev/kgateway-dev/charts/kgateway-crds` and `.../kgateway` at the patch version (path from kgateway's `RELEASE.md`).
- A new patch or minor is added by a change that pins it and shows the corpus green on it (§11).

## 9. Reference runner

### 9.1 Inputs

The runner takes the corpus (from the loader), a minor, the pinned versions for that minor (one file per minor in `runner/`), and optional chart overrides. Overrides let a downstream build of kgateway run the same corpus against its own charts; the repo holds no such configuration itself.

### 9.2 Per (minor, profile)

1. Create a kind cluster (kind version and node image pinned by digest) with a kubeconfig file of its own; never touch the user's default kubeconfig.
2. Install the Gateway API CRDs, then `kgateway-crds` and `kgateway` with the profile's settings in `controller.extraEnv`. Wait for the controller to be ready.
3. Load the echo image into the cluster.
4. Run each case in turn (§9.3–9.5). Cases do not run in parallel in Phase 1 (our call: simpler isolation; parallel runs are a later speed-up).
5. Write the report (§9.6). Delete the cluster.

### 9.3 Per case

1. Create the case's namespaces, the marker Services and the echo Pods. Wait for the echo Pods to be ready.
2. Apply the unlisted resources, then the `createOrder` groups (§4.4). Check timestamps.
3. Wait for reconciliation (§9.4).
4. For each request, open a port-forward to the Gateway's proxy Pod on the listener port, send the request with the `Host` header, and record the response (§9.5).
5. Delete the case's namespaces and wait until they are gone.

**Why port-forward to the Pod (D-005).** It works the same on a laptop and in CI, needs no LoadBalancer, and a port with no listener gives a refused connection, which is how `no-listener` is proven. The kgateway proxy Pod for a Gateway is found by the labels kgateway sets on it (inferred; the label keys are confirmed per minor in plan step 1.2).

### 9.4 Waiting for reconciliation

The runner checks in three gates. Each has a timeout (60 s by default, our call); a timeout is a failure with the gate named.

1. **Status.** Each Gateway in the case has `Programmed=True` with a current `observedGeneration`, and its proxy Deployment is ready. Each HTTPRoute that kgateway writes status for has a parent status from kgateway's controller with `observedGeneration` equal to its generation. Delegated child routes are included when the minor writes status for them (inferred; confirmed per minor in plan step 1.2). The runner does not require `Accepted=True`: invalid routes are part of some cases.
2. **xDS quiet.** Through the proxy's admin port, the `version_info` of the listeners and route configurations in `/config_dump` is unchanged across two reads 2 s apart, and a route configuration exists for each listener port the case sends to (except `no-listener` requests). Admin port 19000 is inferred.
3. **Consistent answers.** Each request is sent until it gives the same result 3 times in a row. A changing result restarts the count. A request that never settles within the timeout is reported `unstable` and fails.

The result is the settled behaviour. A brief wrong answer during reconciliation is not a finding for this corpus.

### 9.5 Checking a request

The runner classifies the response (echo body with marker; `nonForwarding` signature; 404 without echo body; 500 with kgateway's body; connection refused), compares it with the expectation for this minor (override first, then `expect`), and records the result: `pass`, `fail`, `unprovable-declared`, `unstable`, `setup-failed` or `skipped`. On failure it also saves the proxy's route configuration and the case objects' status as diagnostics.

### 9.6 Report

One YAML report per (minor, profile), uploaded as a CI artifact (inferred field names, final in plan step 1.2):

| Part | Content |
|---|---|
| Header | Corpus version (tag or commit), runner version, kgateway version, chart versions, Gateway API version, kind version and node image, Envoy version from `/server_info`, profile settings |
| Per request | Case, request, minor, result, expected and observed outcome, evidence class per field, marker or signature seen, attempts until stable |
| Totals | Passed, failed, unprovable-declared, unstable, setup-failed, skipped |

## 10. CI

| Job | When | What |
|---|---|---|
| `loader` | every PR and push | `go test ./...` in the root module: schema and loader checks over every case, plus loader unit tests |
| `runner (minor, profile)` | every PR and push to `main` | Builds the runner, runs §9.2 for one matrix entry, uploads the report |
| `runner-unit` | every PR and push | `go test ./...` in `runner/` without a cluster |

- Phase 1 matrix: (2.5, default). Phase 2: (2.3, 2.4, 2.5) × (default, weighted), where cases exist for the profile.
- GitHub Actions are pinned by commit SHA. Tool versions (kind, Helm, Go) are pinned in the workflow.
- A PR that changes a case must be green on every minor in the case's range that CI covers.
- A tag is created only when every workflow on the tagged commit passed.

## 11. Versioning and the expectation rule

### 11.1 What the corpus states (D-002)

The corpus records what each pinned kgateway release does. It is descriptive. When that behaviour is an upstream bug, the expectation still records it, with a `note` that links the upstream issue. When a pinned patch fixes the bug, the expectation changes through the rule below. Consumers predict what the proxy does, so this is the useful truth for them.

### 11.2 Changing an expectation

1. A change to an expected result needs a reason, and a runner report from the pinned release that shows the new result.
2. **Expectations are never edited to make a consumer pass.** A consumer that disagrees with a proven expectation has a bug, or opens an issue here with runner evidence.
3. Every expectation change is listed in `CHANGELOG.md`: case, request, minors, old and new result, reason, link to the CI run.
4. The owner reviews every change to `cases/` (CODEOWNERS).

### 11.3 Tags

| Change | Tag bump |
|---|---|
| Runner fix, docs, CI, no change to any case | patch: `v0.1.1` |
| New cases, changed expectations, minor added or removed, additive schema change | minor: `v0.2.0` |
| Breaking schema change | new `schemaVersion` (`v1alpha2`); the loader reads both for at least one minor release |

The runner module is tagged `runner/v0.y.z` alongside, at the same commit. `v1.0.0` waits for the schema to leave alpha.

### 11.4 How consumers pin

A consumer adds the root module at a tag (`go get github.com/DuncanDoyle/kgateway-route-conformance@v0.1.0`) and loads the cases for a minor from the embedded corpus. The loader returns, per case: the objects (with marker Services and synthetic timestamps), the requests, the expectation for that minor and the evidence class per field. Moving to a newer tag is a normal dependency bump in the consumer, reviewed with the changelog's expectation changes. Non-Go consumers read `cases/` and `schema/` at the tag directly.

## 12. Seed cases

**Phase 1** (12 cases, v2.5.2):

| Case | Source | Shows | Outcomes |
|---|---|---|---|
| `path-exact-before-prefix` | authored | Exact before PathPrefix | match; `gateway-api-core` |
| `path-longest-prefix` | authored | Longer prefix first | match; `gateway-api-core` |
| `method-header-query-counts` | authored | Method before none; more headers; more query params | match; `gateway-api-core` |
| `tie-creation-time` | authored | Older route wins a full tie; `createOrder` | match; `gateway-api-core` |
| `vhost-miss-no-fallthrough` | authored | A miss in the selected virtual host does not fall through to another listener | no-match |
| `same-port-wildcard-listener` | authored | A route on a wildcard listener competes in an exact host's virtual host on the same port | match |
| `no-listener-port` | authored | Request to a port with no listener | no-listener |
| `delegation-basic` | e2e `basic.yaml` | Parent delegates to children by path | match, no-match |
| `delegation-matcher-inheritance` | e2e `matcher_inheritance.yaml` | Child inherits parent matchers | match, no-match |
| `delegation-relative-paths` | inputs `relative_paths.yaml` | Relative child paths | match |
| `delegation-unresolved-ref` | inputs `unresolved_ref.yaml` | Unresolved delegation answers kgateway's 500 | replaced, match |
| `delegated-vs-standalone-tie` | authored | Delegated and standalone entries share one sort; the tie falls to the root's age | match |

**Phase 2** (all minors):

| Case | Source | Shows |
|---|---|---|
| `delegation-header-query-match` | e2e `header_query_match.yaml` | Header and query matches through delegation |
| `delegation-multiple-parents` | e2e `multiple_parents.yaml` | One child under two parents |
| `delegation-recursive` | e2e `recursive.yaml` | Multi-level delegation |
| `delegation-cyclic` | e2e `cyclic.yaml` | A cycle is dropped |
| `delegation-invalid-child` | e2e `invalid_child.yaml` | An invalid child is dropped |
| `delegation-unresolved-child` | e2e `unresolved_child.yaml` | A missing child |
| `delegation-route-weight` | e2e `route_weight.yaml` | `kgateway.dev/route-weight` on children; `weighted` profile |
| `delegation-nested-absolute-relative` | inputs `nested_absolute_relative.yaml` | Mixed absolute and relative paths |
| `delegation-label-based` | inputs `label_based.yaml` | Child selection by label |
| `delegation-multiple-children` | inputs `multiple_children.yaml` | Several delegating rules in one parent (stands in for "multiple delegates per rule", see note) |
| `delegation-discard-invalid-child-matches` | inputs `discard_invalid_child_matches.yaml` | Child matches outside the parent are dropped |
| `replacement-invalid-matcher` | replacement e2e `invalid-matcher.yaml` | An invalid matcher drops the rule; no replacement |
| `replacement-invalid-policy` | replacement e2e `route-attached-invalid-policy.yaml` | A rule with an invalid policy is replaced (500) |
| `hostname-specificity` | authored | 2.5 orders by route hostname before path; 2.3 and 2.4 do not (override) |
| `path-regex-order` | authored | Exact before regex before prefix; regexes not ordered by length |
| `sort-steps-several-differ` | authored | Two entries differ in several sort steps; the first step decides |
| `shadowed-rule` | authored | A fully shadowed rule never wins (consumers assert the shadowing) |
| `delegation-only-parent` | authored | A parent with only delegating rules emits no route of its own |
| `tie-namespace-name` | authored | Equal timestamps; namespace/name decides |
| `https-sni` | authored | HTTPS listener selected by SNI (schema `scheme: https`) |

**Source paths, verified at v2.3.11, v2.4.7, v2.4.8 and v2.5.2:**

- e2e: `test/e2e/features/route_delegation/testdata/` — `basic`, `matcher_inheritance`, `header_query_match`, `multiple_parents`, `recursive`, `cyclic`, `invalid_child`, `unresolved_child`, `route_weight` (all `.yaml`).
- inputs: `pkg/kgateway/translator/gateway/testutils/inputs/delegation/` — `relative_paths`, `nested_absolute_relative`, `label_based`, `multiple_children`, `discard_invalid_child_matches`, `unresolved_ref` (all `.yaml`).
- replacement e2e: `test/e2e/features/routereplacement/testdata/` — `invalid-matcher.yaml`, `route-attached-invalid-policy.yaml`.
- **Note:** `multiple_delegates_per_rule`, named in the first consumer's design, does not exist under `inputs/delegation/` at any of these tags. `multiple_children.yaml` is the nearest file (inferred); the owner confirms in §14.

Adapting a kgateway file: keep routes and matches as they are; point each forwarding rule at its own marker Service; add the Gateway and namespaces from the file's `common.yaml`; record `source` with the tag. kgateway is Apache-2.0, like this repo; adapted files keep a header comment naming the source file and tag.

## 13. Testing of this repo

| Boundary | What |
|---|---|
| Loader | Every case in `cases/` validates; one invalid fixture per loader check in §4.5 fails with a clear message; synthetic timestamps follow `createOrder`; override selection per minor |
| Schema | The JSON Schema and the loader's Go types agree: a round-trip test over every case |
| Runner, no cluster | Response classification (§9.5) over recorded responses; report shape |
| Runner, kind | Every seed case on v2.5.2 in CI. A "known-wrong" fixture under the runner's test data (not in `cases/`) must fail, proving the runner can fail |

## 14. Open questions for the owner

1. **Patch pins.** The brief named v2.4.7; v2.4.8 is out (2026-11-13) and its route order and listener translator files are identical. Pin v2.4.8 and v2.5.2, as this design does?
2. **`multiple_delegates_per_rule`.** It does not exist in kgateway at any pinned tag. Use `multiple_children.yaml` in its place, or did you mean another file?
3. **Module path.** The Go module path carries your GitHub account (`github.com/DuncanDoyle/...`). An upstream move later means a new module path. Accept that, or create the repo under a neutral organisation now?

## 15. Left to the builder

Go package and type names; the runner's CLI flags; report field names within §9.6; marker naming inside cases; exact timeouts within the stated defaults.
