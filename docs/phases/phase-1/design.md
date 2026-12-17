# Phase 1 — Schema, loader, runner and first cases: Design

**Status:** Approved by the owner on 2026-11-29, after the cross-model design review (`reviews/design-codex.md`) and the owner's answers (D-027).
**Date:** 2026-11-29
**Base:** `ca95d5b` (the setup commit on `main`)
**Roadmap:** `docs/roadmap.md`, Phase 1
**Decisions:** D-001 … D-032 in `docs/decisions.md`
**kgateway refs:** at the tags named. Every kgateway path in this document was checked with `gh api repos/kgateway-dev/kgateway/contents/<path>?ref=<tag>` on 2026-11-29.

Markers: "(user, 2026-11-28)" is a decision the owner made; "(parent's call, 2026-11-29)" is a call by the coordinating session that the owner can override; "(our call)" is a decision this design makes; "(inferred)" is a fact or behaviour this design assumes but did not verify. Plan step 1.2 confirms every "(inferred)" runner fact on v2.5.2 before more runner code is written.

## Decisions for this phase

| # | Decision | Marker | Where |
|---|---|---|---|
| D-001 | The repo holds cases, a JSON Schema, a Go loader and a reference runner. No predictor. Public, neutral, Apache-2.0. | (user, 2026-11-28) | §3 |
| D-002 | The corpus describes what released kgateway does, per minor | (our call) | §11.1 |
| D-003 | Declared rule identity comes from marker Services served by the upstream Gateway API echo image | (our call) | §6 |
| D-004, D-024 | Two Go modules; source CI joins them with `go.work`; the released runner requires the matching root tag | (our call; review #11) | §3.2, §11.4 |
| D-005, D-016 | Port-forward to the proxy Pod; `no-listener` needs a remote refusal plus no active listener on that port | (our call; review #3) | §9.5 |
| D-006, D-026, D-027 | Minors 2.3, 2.4, 2.5 (user, 2026-11-28); patches v2.3.11, v2.4.8, v2.5.2 (confirmed by the user, 2026-11-29). Phase 1 proves v2.5.2 only. | (user) | §8 |
| D-007 | Settings are allow-listed `KGW_*` names; one install per settings profile | (our call) | §7 |
| D-008 | HTTP listeners only in Phase 1 | (our call) | §4 |
| D-009, D-014 | Public evidence contract: what the runner proves and what is declared only; optional backend expectation | (our call; review #1) | §5 |
| D-010, D-020, D-034 | `creationOrder` (renamed in D-034; entries `Kind/namespace/name`); in a case that uses it, every HTTPRoute is listed and every route timestamp is checked | (our call; review #7) | §4.4 |
| D-015 | Convergence gate on the same Pod that serves the traffic (supersedes D-011) | (our call; review #2) | §9.4 |
| D-017 | Admission on the pinned CRDs is part of accepting a case | (our call; review #4) | §4.5, §10 |
| D-018 | The target Gateway is part of the request; Phase 1 cases have one Gateway | (our call; review #5) | §4.2 |
| D-019 | Response classes never overlap; redirects not followed; no HEAD; controls for "no fall-through" claims | (our call; review #6) | §5.2 |
| D-021 | Verified coverage per exact patch and profile; the loader returns verified cases by default | (our call; review #8) | §11.3 |
| D-022 | Capture contract for passing runs, published outside the embedded corpus; built in Phase 2 | (our call; review #9) | §9.7 |
| D-023 | One effective expectation per request and minor; strict schema; newer cases skipped, not misread, by older loaders | (our call; review #10) | §4.6 |
| D-012 | Expectations change only with runner evidence, never for a consumer | (our call; from the first consumer's design) | §11 |
| D-013 | Feature tag `gateway-api-core` | (our call) | §4.1 |
| D-025 | Multiple delegation backendRefs on one rule: an authored case in Phase 2, no stand-in | (our call; review #12) | §12 |
| D-027 | Chain evidence is an opt-in, only where the chain is ambiguous; captures built in Phase 2 | (user, 2026-11-29) | §6.5, §9.7 |
| D-028 | Loader contract after the step 1.1 review: exact pinned patch in coverage, chain entries with parent rules, evidence header format, skip rules for unknown settings and fields, known kinds only | (parent's call, 2026-11-29) | §4.2, §4.5, §4.6, §6.5, §11.3 |
| D-029 | An unknown `schemaVersion` skips the whole case, except for values no version allows | (parent's call, 2026-11-30) | §4.6 |
| D-030 | Runner facts from kind: echo image v0.1.0, `update_failure` in the gate, route-config freshness by `version_info`, one connection per `no-listener` probe | mixed (user and parent's call, 2026-11-30) | §6.2, §9.4, §9.5 |
| D-031 | Case setup writes HTTPRoutes last, after the proxy serves; the gate baseline is read before them | (parent's call, 2026-11-30) | §9.3, §9.4 |
| D-032 | Step 1.3 findings: echo v0.1.0 reserved paths; same-port listener isolation | (parent's call, 2026-11-30) | §4.5, §12 |

## 1. Intent and why

Several tools predict which HTTPRoute rule handles a request on kgateway: a UI's route tester, a config viewer's route provenance, a CLI later. The answer depends on kgateway-specific rules: delegation and matcher inheritance, kgateway's route order (`sortable_route.go`), how listeners on one port share virtual hosts, and rule replacement. Although these rules are mostly stable, they can change between minors. Each tool can get these wrong in the same quiet way: its own unit tests agree with its own reading of the code.

This repo gives those tools one reference. A case states a set of resources and, for each request, the outcome. A reference runner proves the expectations it can prove against a real kgateway release on kind, and says plainly which parts it cannot prove. Tools load the cases at a pinned tag and compare their predictions.

The project must read as neutral and upstream-friendly, so kgateway can adopt it later. It names no product other than kgateway and Gateway API, and it reuses kgateway's own test inputs where it can.

## 2. Goals and non-goals

**Goals**
1. A versioned case format (`v1alpha1`, JSON Schema) for resources, requests and outcomes, with per-minor overrides.
2. A Go loader that decodes and validates cases, returns the full object set a consumer needs, and by default returns only cases verified on the consumer's minor.
3. A reference runner that proves each provable expectation on kind against a pinned release, and a report per run.
4. 14 seed cases proven on v2.5.2 in CI, tagged `v0.1.0`.

**Non-goals**
- Any predictor. Predictors live in consumers.
- Loser reasons and shadowing. Consumers assert those; a response cannot prove why a rule lost.
- Policy effects (rewrite, auth, ext-proc), and which weighted backend serves one request.
- GRPCRoute, TLSRoute and TCPRoute.
- Minors 2.3 and 2.4 in CI, HTTPS, the weighted profile and the capture bundle (Phase 2).

## 3. Precedent and layout

### 3.1 What we take from the Gateway API conformance suite

The Gateway API suite (`sigs.k8s.io/gateway-api` `conformance/`) keeps manifests next to tests, embeds them with `go:embed` (`conformance/embed.go`), uses one echo image (`echo-basic`), waits for consistent responses before checking (`RequiredConsecutiveSuccesses`), tags tests with features, and writes a report per implementation version.

| Taken | Changed, and why |
|---|---|
| Embedded manifests | Cases are data (`case.yaml`), not Go test functions, so non-Go consumers can read them |
| `echo-basic` reports `service` from `SERVICE_NAME` | One marker Service per declared rule, so the echo proves the rule (§6) |
| Feature tags | `gateway-api-core` marks cases a spec-only predictor must pass (§4.1) |
| Consistent responses before checking | Kept, after a convergence gate on the serving Pod (§9.4) |
| A report per run | Adds evidence per request, and a verified-coverage file (§11.3) |

### 3.2 Layout

```text
schema/v1alpha1/case.schema.json   JSON Schema for case.yaml
cases/<name>/case.yaml             one directory per case
cases/<name>/*.yaml                Kubernetes resources of the case
coverage.yaml                      verified coverage per case, patch and profile (§11.3)
embed.go, loader.go, ...           root module: loader; embeds cases/, schema/, coverage.yaml
runner/                            separate Go module: reference runner and its CLI
go.work                            joins both modules for source builds and CI (§11.4)
.github/workflows/                 loader, admission, runner per minor and profile, release checks
CHANGELOG.md                       lists every expectation change (§11)
```

**Two modules (D-004).** Consumers import only the root module, which depends on a YAML decoder and a JSON Schema validator, not on Kubernetes client libraries. The runner module brings client-go, Helm and kind, and is tagged `runner/v0.y.z`. Root module path: `github.com/DuncanDoyle/kgateway-route-conformance` (user, 2026-11-29; D-027). If kgateway adopts the repo, the move is a new module path and a new major version; consumers then change their import once. This is a known risk, accepted.

## 4. Case format, `v1alpha1`

### 4.1 Top-level fields

| Field | Req. | Meaning |
|---|---|---|
| `schemaVersion` | yes | `v1alpha1` |
| `name` | yes | Equal to the directory name; lowercase, digits and `-` |
| `description` | yes | One or two sentences: the behaviour the case shows |
| `source` | no | Where the case was adapted from: `{repo, path, ref}`, `ref` a tag. Authored cases omit it. |
| `kgateway` | yes | Minors the case applies to: `{min: "2.3"}`, optional `max`. Applies is not verified: see §11.3. |
| `features` | no | Tags for filtering, e.g. `delegation`, `matcher-inheritance`, `route-weight`, `hostname-specificity`, `replacement`, `no-fallthrough`, `listener-isolation`, `gateway-api-core`, `chain-evidence`. `listener-isolation`: the case needs the optional Gateway API feature `GatewayHTTPListenerIsolation` (kgateway 2.4 and later). |
| `settings` | no | Controller settings as allow-listed `KGW_*` names and string values (§7). Empty means chart defaults. |
| `resources` | yes | Files in the case directory, in input order. The runner stages objects by kind and `creationOrder` (§9.3), not by this order. |
| `creationOrder` | no | Groups of objects, as `Kind/namespace/name`, created in this order, oldest first; only HTTPRoute in `v1alpha1` (§4.4) |
| `nonForwarding` | no | Rules that do not forward to a backend, each with a response signature (§6.3) |
| `requests` | yes | One or more requests (§4.2) |

`gateway-api-core` means a spec-only predictor must give the same answer. It is set only when every expectation follows from core Gateway API rules: the listener is chosen by hostname, most specific first (`Listeners` field of gateway-api v1.7.0: "MUST match from the most specific to least specific Hostname"), and then the route precedence rules apply (exact before prefix, longest prefix, method, header count, query count, oldest route, then namespace/name). kgateway's own steps (regex order, weights, delegation) never carry it.

Route hostnames have a core rule too. In gateway-api v1.7.0, `HTTPRoute.spec.hostnames` says that when HTTPRoutes have intersecting hostnames, the route with the most characters in a matching non-wildcard hostname wins, then the most characters in a matching hostname (Support: Core). When the Listener/Route intersections tie, using the route's original hostnames instead is the Extended feature `GatewayRouteHostnameIntersectionPrecedence`. So `hostname-specificity` is not kgateway-only. A case with that tag says in its description which rule it relies on: the core rule, the Extended feature, or a kgateway-specific order. It carries `gateway-api-core` only when every expectation follows from core text. This is the v1.7.0 text; earlier Gateway API versions were not checked (D-033).

Listener isolation is not core. Whether a route on a less specific listener of the same port may still answer for a host that a more specific listener owns is the optional feature `GatewayHTTPListenerIsolation`. kgateway implements it from 2.4 (kgateway#14234, in v2.4.0), not in 2.3. A case that depends on it carries `listener-isolation`, not `gateway-api-core` (D-033).

### 4.2 Requests and expectations

| Field | Req. | Meaning |
|---|---|---|
| `name` | yes | Unique within the case |
| `request` | yes | The request (next table) |
| `expect` | yes | Expectation for every minor in range without an override |
| `overrides` | no | `[{minors: ["2.5"], expect: {...}, reason: "..."}]`. Each override is a complete expectation, not a patch. `reason` is required. |
| `control` | no | For a `no-match` request: the name of a `match` request in the same case that proves the competing route is live (§5.2) |

| `request` field | Req. | Meaning |
|---|---|---|
| `gateway` | see note | `{namespace, name}` of the Gateway whose proxy receives the request. Required when the case has more than one Gateway. Phase 1 cases have exactly one Gateway (loader check), so it may be omitted there. |
| `port` | yes | Listener port |
| `host` | yes | `Host` header |
| `method` | no | `GET` (default), `POST`, `PUT`, `PATCH`, `DELETE` or `OPTIONS`. `HEAD` is not allowed: its response has no body, so the marker cannot be read. |
| `path` | yes | Raw path and query, as sent, starting with `/` |
| `headers` | no | Map of name to one value |
| `scheme` | no | `http` only in Phase 1; `https` with `sni` comes in Phase 2 |

| Expectation field | For | Meaning |
|---|---|---|
| `outcome` | all | `match`, `no-match`, `replaced` or `no-listener` (§5) |
| `route` | `match` (required), `replaced` (optional) | `{namespace, name}`; kind is HTTPRoute in `v1alpha1` |
| `rule` | with `route` | `{index: n}` (declared index in the route's spec) or `{name: x}` |
| `backend` | `match`, optional | `{namespace, name, port}` of the Service that answers, or `backends: [...]`, the allowed set for a rule with several weighted backendRefs |
| `listener` | `match`, optional | `{name: <sectionName>}` on the request's Gateway |
| `chain` | `match`, optional | Delegation chain from the root route to `route`, as `namespace/name` strings. A parent entry may name its delegating rule as `namespace/name#<index>`; with `chain-evidence` every parent entry does (D-028). |
| `unprovable` | optional | `{reason}`, allowed only where the loader finds the ambiguity itself (§6.4) |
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
      backend: {namespace: team1, name: svc1-r0, port: 8000}
      chain: [infra/root, team1/svc1]
  - name: header-missing
    request: {port: 8080, host: example.com, path: /anything/team1/foo}
    expect: {outcome: no-match}
```

Values are illustrative; the real case comes from the cited file.

### 4.4 `creationOrder` and timestamps

Tie cases depend on `creationTimestamp`, which has one-second resolution. `creationOrder` orders objects, not files, by creation: groups are created in list order, at least one second apart, oldest first (D-034).

- `creationOrder` is a list of groups of objects, each written `Kind/namespace/name`, such as `HTTPRoute/infra/z-root`. In `v1alpha1` the loader orders only kind `HTTPRoute`. A well-formed entry of another kind skips the case as "needs a newer loader" (§4.6, D-034); a malformed entry is rejected. **If a case has `creationOrder`, every HTTPRoute in the case must be listed** (loader check). Only HTTPRoute timestamps take part in kgateway's route tie-break; other objects are created first and get no ordering claim.
- The expected next kind is ListenerSet. Gateway API v1.7.0 merges a Gateway's listeners in this order: the Gateway's own listeners, then ListenerSets oldest first, then by namespace/name (`listenerset_types.go`). A case about that order needs ListenerSet ages. This repo makes no claim yet about how kgateway applies it; that is not verified. Entries already carry their kind, so adding a kind is an additive change.
- Groups get strictly increasing timestamps; routes in one group should get equal timestamps.
- The runner waits for the next whole second before each group. After creation it reads back the timestamps of **every** HTTPRoute in the case and checks the full relationship: strict order between groups, equality inside a group. If it does not hold, the runner deletes the case and retries up to 3 times, then reports `setup-failed` (never a pass).
- For offline consumers the loader gives HTTPRoutes synthetic timestamps with the same relationships (group *i* at T0 + *i* seconds) and other objects T0 − 1 s.
- A group with more than one route is only used in a case that needs equal timestamps (Phase 2 `tie-namespace-name`). Such a case is run 3 times in a row in CI, and every run must pass.

### 4.5 Loader checks beyond the schema

The loader rejects a case when:

1. A resource is not a Kubernetes object, is of a kind the loader does not know the scope of, is cluster-scoped other than a Namespace, or does not decode as its kind. Gateways must use `gatewayClassName: kgateway` (D-028).
2. The case has more than one Gateway (Phase 1), or a request names a Gateway that is not in the case.
3. A Service `backendRef` has no port, or one marker Service is used with two ports (§6.1).
4. A rule that neither forwards to a Service nor delegates to HTTPRoutes is missing from `nonForwarding`.
5. Evidence is ambiguous and the request does not declare `unprovable`, or a request declares `unprovable` while its evidence is unique (§6.4).
6. Two `nonForwarding` signatures overlap (§5.2).
7. An expectation names a route, rule, listener or backend that is not in the case, or a rule index out of range; or a `backend` is not referenced by the expected rule.
8. `creationOrder` is present but misses an HTTPRoute, names a missing object, or names one twice. (An entry of a kind the loader does not order skips the case instead; §4.4.)
9. A `settings` key is `KGW_ENABLE_ROUTE_SOURCE_METADATA` (the runner sets it), or a known key has a value outside its list (§7). A well-formed `KGW_*` key the loader does not know skips the case as "needs a newer loader" (D-028).
10. A request path starts with `/health`, `/status/`, `/retry/` or `/ws` after `//` is collapsed to `/`, or is a bare subtree root such as `/status`, which the echo redirects. The echo image answers these itself and collapses `//` before routing (`echo-basic/echo-basic.go` at `kubernetes-sigs/gateway-api-conformance-images` v0.1.0; D-032).
11. Two overrides of one request name the same minor, an override names a minor outside the case's range, or has no `reason`.
12. A `no-match` request in a case with the `no-fallthrough` feature has no `control`, or its `control` is not a `match` request.

**Admission (D-017).** The loader cannot run Kubernetes admission. A case is only accepted when its objects, including the marker Services, pass a server-side dry-run apply against the pinned Gateway API and kgateway CRDs of every minor in its range. CI does this in the `admission` job (§10) with `runner admission -minor <minor>`: all of the case's Namespaces are created for real first, wherever they are in the resource list, since a dry run in a missing namespace fails; every other object gets the dry run, and each rejected object is named. Some kgateway test inputs are not admissible as they are: the translator input `unresolved_ref.yaml` at v2.5.2 has a delegation `backendRef` without `name`, which the v1.7.0 HTTPRoute CRD rejects.

**Known gaps (D-033).**

- Check 10 lists the paths that echo-basic v0.1.0 answers itself. A new echo image in `runner/versions/` means checking that list again; comments next to the image and next to `reservedPathPrefixes` in `build.go` say so.
- The runner sends the path as written, so a case can test whether slash merging or path normalisation changes matching: `/a//b` against an exact `/a/b` rule and a fallback rule shows which rule answered. A case cannot test the path the backend received, because the echo collapses `//` itself. That needs a backend that does not rewrite the path. Later phase.

### 4.6 Selecting an expectation and reading newer cases (D-023)

- For each request and minor there is exactly one effective expectation: the override that names the minor, else `expect`. The loader exposes only that one.
- The schema sets `additionalProperties: false` everywhere and closed enums, except three maps with name patterns: `settings`, request headers and signature headers. Minors have one canonical form, without leading zeros. Within `v1alpha1`, new fields and values are additive and arrive with a new repo minor tag.
- A case is skipped only when every schema error is at or under an unknown field or value. Any other error rejects it (D-028). An unknown `schemaVersion` skips the whole case (D-029).
- Skip reasons: an unknown field or enum value, an unknown `schemaVersion`, a well-formed `KGW_*` key outside the allow-list (D-028), and a well-formed `creationOrder` entry of a kind the loader does not order (D-034). Schema errors and check 9 win over every skip except an unknown `schemaVersion`: such a case is rejected, not skipped.
- A loader that meets a field or enum value it does not know (for example `scheme: https` before Phase 2) does not drop it and does not fail the whole load. It skips that case and reports "needs a newer loader" with the field. A consumer never runs a case it read only in part.
- Loader test data holds negative fixtures for every check in §4.5 and compatibility fixtures: a case with an unknown field, one with an unknown enum value, one with an unknown setting and one with an unordered `creationOrder` kind, each reported as skipped. Precedence fixtures pair a forbidden setting with an unknown field, value or kind (check 9 wins) and an unordered kind with a malformed entry (the schema error wins).

## 5. Evidence and outcomes

### 5.1 The evidence contract (D-014)

This is part of the public contract, stated in the README too. The runner reports one class per checked field.

| Field | Class | How |
|---|---|---|
| `outcome` | proven | By the response (§5.2) |
| `route`, `rule` (forwarding rule) | proven | The marker in the echo body maps to exactly one declared rule |
| `backend` | proven | The marker is the Service; its port is the marker's only port |
| `route`, `rule` (non-forwarding rule) | identified by response | The rule's signature in `nonForwarding` |
| `route`, `rule` for `replaced` | declared | kgateway's replacement body is the same for every replaced rule |
| `listener` | declared | kgateway can merge same-port HTTP listeners into one filter chain (`gateway_listener_translator.go` at v2.5.2), so no response shows which listener contributed the entry. The runner checks consistency only: the route is `Accepted` on a parentRef that resolves to this listener, on the request's port. |
| `chain` | declared, or proven by header | Declared by default. A case may add a request header per delegating parent rule (§6.5); then the chain is proven by the headers the echo reflects. |

Declared fields are reviewed against kgateway's source when a case is written, but no run proves them. The loader exposes the class, so consumers can weigh them. The listener and chain stay declared unless a case adds evidence that tells the runtime occurrences apart.

### 5.2 Outcomes and response classes (D-019)

The runner never follows redirects and keeps the first response. It sorts each response into exactly one class:

| Class | Condition | Outcome |
|---|---|---|
| echo | Body is echo JSON with a known marker in `service` and matching `namespace` | `match` (forwarding) |
| signature | Matches one `nonForwarding` signature | `match` (non-forwarding) |
| replaced | Status 500 and body `invalid route configuration detected and replaced with a direct response.` (same text at v2.3.11, v2.4.8 and v2.5.2, `pkg/kgateway/translator/irtranslator/route.go`) | `replaced` |
| not found | Status 404, no echo body, no signature match | `no-match` |
| refused | Remote refusal of the port, checked as in §9.5 | `no-listener` |
| other | Anything else, or more than one class matches | fails the request (`unclassified` or `ambiguous`) |

- **Signatures do not overlap.** A signature is a set of conditions: `status`, and optionally header values and a body substring. The loader rejects two signatures when one's conditions are a subset of the other's. It also rejects a signature with status 404 or 500 unless it has a header or body condition that a bare 404 and kgateway's replacement response do not meet. At run time, a response that still matches two classes is `ambiguous` and fails.
- **`no-match` cannot say why.** A 404 looks the same for "no virtual host" and "no rule". Where a case claims no fall-through (feature `no-fallthrough`), each `no-match` request names a `control`: a `match` request in the same case that reaches the competing route, proving that route is live. Without the control, a dead route would pass the claim.

## 6. Echo backends and declared identity

### 6.1 Markers

A **marker** is a Service referenced by a rule's `backendRefs`. Case YAML does not define marker Services. The loader derives them from the routes and adds them to the object set it returns; the runner applies the same objects. Each marker Service selects its namespace's echo Pod on its own target port.

kgateway compacts delegated rules and matches before numbering them (`pkg/kgateway/translator/httproute/delegation_helpers.go`), so an emitted `_rule-0` can be declared rule 1. Its route source metadata also omits the delegation chain. Markers avoid both problems: the identity is in the fixture, not in Envoy names.

### 6.2 The echo image

One image: `registry.k8s.io/gateway-api/conformance/echo-basic:v0.1.0`, the image of the Gateway API v1.7.0 conformance manifests, pinned by its index digest `sha256:640d843263062f4391ecd74effd68673a69800852eb4ff31b8452a3301eae83b` (user, 2026-11-30; D-030). The node pulls it by digest. The echo reports request header names in Go canonical form (`X-Rc-Via-Infra.parent.0`), so the runner compares header names case-insensitively.

- One echo Pod per namespace per case, with one container per marker. Each container sets `HTTP_PORT` and `H2C_PORT` to unique ports (the containers share the Pod's network), `SERVICE_NAME` to the marker name, and `NAMESPACE` from the downward API.
- The echo body reports `service`, `namespace` and the request headers.
- At most 30 markers per namespace per case (our call; loader check).

### 6.3 Non-forwarding rules

A rule with a `RequestRedirect` filter or a kgateway direct response has no backend. The case lists it in `nonForwarding` with a signature (§5.2). Delegating rules (all `backendRefs` of kind HTTPRoute) are exempt: they emit no route of their own.

### 6.4 Unprovable requests

If two declared rules share a marker, the runner cannot tell them apart. The loader finds every such case and requires `unprovable: {reason}` on requests whose expectation names one of those rules. It rejects `unprovable` anywhere else. The runner then checks only the outcome and reports `unprovable-declared`.

### 6.5 Optional chain evidence

A case can prove the delegation chain: each delegating parent rule gets a `RequestHeaderModifier` filter that adds its own header, `x-rc-via-<namespace>.<name>.<index>: "1"`. The echo reflects request headers, so the set of headers shows which parent rules the request passed through. Namespaces have no dots, so two parent rules never share a header name. Requests may not set headers that start with `x-rc-via-` (D-028).

kgateway appends a parent rule's request headers to the routes of its delegated children, also when the child rule has its own RequestHeaderModifier, and each parent rule adds only its own header (checked on kind with v2.5.2 in step 1.2). A case that uses the option says so with the feature `chain-evidence`, because the filter is an addition to any kgateway source file.

Cases use the option only where the chain is ambiguous: a child route reachable through more than one parent rule, or a chain of more than one delegation level (D-027). Every other case keeps `chain` declared only. A request with chain evidence must expect a `match` on a rule that forwards to an echo backend: a redirect or direct response reflects no headers, so the loader rejects chain evidence there (D-036).

## 7. Settings and profiles

Settings that change routing are controller environment variables (`envconfig.Process("KGW", ...)` in `api/settings/settings.go`), set through the chart's `controller.extraEnv` (present at v2.3.11, v2.4.8 and v2.5.2).

| Key | Values | Default | In profile |
|---|---|---|---|
| `KGW_WEIGHTED_ROUTE_PRECEDENCE` | `"true"`, `"false"` | `false` | `weighted` (Phase 2) |
| `KGW_VALIDATION_MODE` | `STANDARD`, `STRICT` | `STANDARD` | reserved; added only with a case that needs it |

- A **profile** is a distinct `settings` map. The runner installs kgateway once per (minor, profile). Phase 1 has only the default profile.
- The runner, never a case, sets `KGW_ENABLE_ROUTE_SOURCE_METADATA=true` where the minor has it (2.4, 2.5), for diagnostics and captures. It only adds route metadata after the match is built (`irtranslator/route.go` at v2.5.2), and six requests gave identical results with it on and off (step 1.2).
- **Per-minor differences** use `overrides` (§4.2), never a copied case. Example: on 2.5, route hostname specificity comes before path (`sortable_route.go` at v2.5.1; absent at v2.4.7).

## 8. Versions

| Minor | Patch | Gateway API CRDs (from the tag's `go.mod`) | In CI from |
|---|---|---|---|
| 2.3 | v2.3.11 | v1.5.1 | Phase 2 |
| 2.4 | v2.4.8 | v1.6.1 | Phase 2 |
| 2.5 | v2.5.2 | v1.7.0 | Phase 1 |

- Latest patches on 2026-11-29. `sortable_route.go` and `gateway_listener_translator.go` have the same git blob at v2.4.7 and v2.4.8, and at v2.5.1 and v2.5.2.
- Gateway API CRDs from the standard channel. The standard bundle at v1.5.1, v1.6.1 and v1.7.0 already contains ListenerSet. Experimental CRDs are added only with a case that needs them (our call).
- Charts: `oci://cr.kgateway.dev/kgateway-dev/charts/kgateway-crds` and `.../kgateway` at the patch version (path from kgateway's `RELEASE.md`).
- A new patch or minor is added by a change that pins it and shows its cases green (§11).

## 9. Reference runner

### 9.1 Inputs

The corpus (from the loader at the runner's own root version, §11.4), a minor, the pinned versions for that minor (one file per minor in `runner/`), and optional chart overrides. Overrides let a downstream build of kgateway run the same corpus against its own charts; the repo holds no such configuration.

### 9.2 Per (minor, profile)

1. Create a kind cluster (kind version and node image pinned by digest) with its own kubeconfig file; never touch the user's default kubeconfig.
2. Install the Gateway API CRDs, `kgateway-crds` and `kgateway` with the profile's settings in `controller.extraEnv`. Wait for the controller.
3. Let the node pull the echo image by digest (no `kind load`, which fails for an image pulled by its index digest).
4. Run each case in turn (§9.3–9.5). No parallel cases in Phase 1 (our call).
5. Write the report (§9.6). Delete the cluster.

### 9.3 Per case

1. Create the case's namespaces, marker Services and echo Pods; wait until the echo Pods are ready.
2. Apply every other resource except HTTPRoutes, wait for one ready proxy Pod, and read the gate baseline: counters and the route `version_info` of each sent-to port. Then apply the HTTPRoutes, in `creationOrder` groups when present (§4.4); check timestamps. The HTTPRoutes are the case's last writes (D-031).
3. Pass the convergence gate (§9.4).
4. Send each request (§9.5) until it gives the same class, marker or signature, and reflected chain evidence headers 3 times in a row; a changing result restarts the count. A request that never settles is `unstable` and fails.
5. Delete the namespaces and wait until they are gone.

### 9.4 Convergence gate (D-015)

The gate proves that the configuration the proxy is serving includes the case. It runs on **one** proxy Pod, and that Pod also gets every request.

1. **One serving Pod.** Exactly one ready proxy Pod exists for the Gateway. kgateway sets `replicas` only from GatewayParameters, so the default is one (checked on v2.5.2). The runner records its UID and container restart count. Gateway `Programmed=True` can come about 11 s before the Pod is ready (observed), so this step is needed.
2. **Status.** The Gateway has `Programmed=True` with a current `observedGeneration`. Each HTTPRoute that kgateway writes status for has a parent status from kgateway with `observedGeneration` equal to its generation. A delegated child gets a parent status whose `parentRef` is the parent HTTPRoute (`Accepted`, `ResolvedRefs`, `kgateway.dev/Programmed`), also when it has no `parentRefs`. A child whose `parentRefs` exclude the parent gets none, so the gate does not wait for one (checked on v2.5.2). `Accepted=True` is not required: invalid routes are part of some cases.
3. **Connected and nothing failed.** Through the Pod's admin port (19000), `control_plane.connected_state` is 1, and the LDS, RDS and CDS `update_rejected` and `update_failure` counters have not grown since the case started. `connected_state` alone is not enough: Envoy reports 1 while a reconnect is still pending (observed on v2.5.2 with xDS blocked; D-030).
4. **The case's config is active.** In `/config_dump`: each port the case sends to has an active (not warming) listener, and its route configuration is present. At least one of those route configurations has a `last_updated` at or after the second of the case's last write (creation, or the latest `managedFields` time for an edit), and a `version_info` that differs from the value read before that write. The case's last write must change the route configuration of a port the case sends to; a write that changes none makes the gate time out. Ports used only by `no-listener` requests are not part of this step. Known limit: an earlier `creationOrder` group whose update reaches the proxy late, in the same second as the final write, can look fresh (reviews/1.2-codex-r3.md #13). A route edit does not change the listener, so listener `last_updated` is not checked. `version_info` is a content hash, so a case must not end with a write that restores an earlier configuration (D-030). On kind the node and the API server share one clock; config arrived 0.4–0.6 s after the write (observed).
5. **Backends ready.** In `/clusters`, the cluster of every marker that a `match` expectation names for this minor has at least one healthy endpoint, and the active route configuration for that port routes to it. This uses the expectations only as a precondition for sending: if an expected marker never appears, the gate times out and the case fails.
6. **Quiet.** The `version_info` of those listeners and route configurations is unchanged across two reads 2 s apart.

Each step has a timeout (60 s by default, our call); a timeout fails the case and names the step. **Probe invalidation:** after the probes for each request, the runner reads the Pod UID, the restart count and the `version_info` values again. If any changed, all probes since the gate are discarded and the gate runs again (at most 3 times, then `unstable`).

### 9.5 Sending, and proving `no-listener` (D-016)

The runner opens a port-forward to the serving Pod per listener port, sends the request with the `Host` header, and keeps the first response (no redirects).

A `no-listener` outcome needs all three:
1. The port-forward stream to the target port was created, and its **error stream** reports `connect: connection refused` for that port. (In client-go the local socket is accepted before the remote connection is tried, so a local close alone proves nothing; `tools/portforward/portforward.go` at v0.37.0.)
2. The same Pod (same UID, ready, not being deleted, no restart) has no active listener bound to that port in `/config_dump`.
3. A request to a listening port of the same Pod, in the same run, succeeds.

Any error-stream message closes the whole port-forward connection (client-go `PortForwarder`; observed with WebSocket and SPDY on kubectl 1.37). The runner opens a separate connection for each `no-listener` probe and sends the control request on another (D-030). A failure to create the stream, an upgrade failure, a timeout, another error-stream message (`network namespace for sandbox … is closed`, `failed to find sandbox`), or a refusal without step 2 is **`setup-failed`**, never `no-listener`. Plan step 1.2 tests both paths on kind: a real `no-listener` case passes, and a tunnel failure (target Pod deleted during the run) is reported `setup-failed`.

The proxy Pod is found in the Gateway's namespace by the label `gateway.networking.k8s.io/gateway-name`. Its value is shortened for names over 63 characters, so the runner also matches the annotation `gateway.kgateway.dev/gateway-full-name` (v2.5.2).

### 9.6 Report

One YAML report per (minor, profile), uploaded as a CI artifact (field names final in step 1.2):

| Part | Content |
|---|---|
| Header | Corpus version (root module version from build info, or `devel` plus commit in a source build), runner version, kgateway version, chart versions, Gateway API version, kind version and node image, Envoy version from `/server_info`, profile settings |
| Per request | Case, request, minor, result, effective expectation, observed class, evidence class per field, marker or signature seen, attempts, gate restarts |
| Totals | Passed, failed, unprovable-declared, unstable, setup-failed, skipped |

Results: `pass`, `fail`, `unprovable-declared`, `unstable`, `setup-failed`, `skipped` (out of range, other profile, or "needs a newer loader"). On failure the runner also saves the proxy's config dump and the case objects' status.

### 9.7 Capture contract (D-022; built in Phase 2)

A config viewer that tests route provenance needs the proxy's real configuration and a way to join it to the declared rule. For every **passing** request, the runner writes a capture, keyed by case, request, kgateway patch and profile:

| File | Content |
|---|---|
| `config_dump.json` | Listeners, route configurations and clusters of the serving Pod, taken right after the request settled. Secrets excluded. |
| `server_info.json` | Envoy version and build |
| `objects.yaml` | The case objects as applied, with live status and timestamps |
| `join.yaml` | Per request: marker seen, declared route and rule, marker cluster name(s), and the route entries in the dump that target those clusters. More than one entry is listed as "not unique", never guessed. |
| `manifest.yaml` | Keys, corpus and runner versions, capture schema version |

- The bundle has its own schema (`schema/capture/v1alpha1`) and is published per tag as a release asset (`captures-<tag>.tar.gz`), not in the embedded corpus.
- Captures are made only from passing runs, so every join rests on a proven marker.

## 10. CI

| Job | When | What |
|---|---|---|
| `loader` | every PR and push | `go vet` and `go test ./...` in the root module with `GOWORK=off`, on the root module's Go version: all cases validate; negative and compatibility fixtures (§4.6) |
| `admission` (per minor) | every PR and push | kind with only the pinned CRDs; server-side dry-run apply of every case in range, marker Services included (§4.5): `runner admission` |
| `runner-unit` | every PR and push | Runner tests without a cluster: classification, gate logic over recorded admin output (including a rejected RDS update) |
| `runner (minor, profile)` | every PR and push to `main` | Runs §9.2 for one matrix entry; uploads the report |
| `coverage` | after the runner jobs | `runner coverage` rebuilds `coverage.yaml` from this run's reports; fails if the committed file differs (§11.3) |
| `release-check` | on every push to `main` (the pre-tag gate on that exact commit), on every PR (checks only a release PR: one whose full diff changes `runner/go.mod` or `runner/go.sum`) and on tags `v*` and `runner/v*` | `GOWORK=off` checks (§11.4) |

- Phase 1 matrix: (2.5, default). The (minor, profile) cells live in `.github/runner-matrix.json`, which feeds the runner and admission jobs and the coverage job's `-expect` cells; a cell without a report fails coverage. Phase 2: (2.3, 2.4, 2.5) × profiles that have cases.
- GitHub Actions pinned by commit SHA; kind and Helm pinned by version and SHA-256 (`.github/actions/kind-helm`); Go from `go.mod` (root jobs) and `runner/go.mod` (runner jobs).
- A case change must be green on every minor in its range that CI covers.
- A tag is created only when every workflow on the tagged commit passed.

## 11. Versioning, coverage and the expectation rule

### 11.1 What the corpus states (D-002)

The corpus records what each pinned release does. When that behaviour is an upstream bug, the expectation still records it, with a `note` linking the upstream issue. When a pinned patch fixes the bug, the expectation changes through §11.2.

### 11.2 Changing an expectation

1. A change needs a reason and a runner report from the pinned release that shows the new result.
2. **Expectations are never edited to make a consumer pass.** A consumer that disagrees with a proven expectation has a bug, or opens an issue here with runner evidence.
3. Every change is listed in `CHANGELOG.md`: case, request, minors, old and new result, reason, CI run.
4. The owner reviews every change to `cases/`, `schema/` and `coverage.yaml` (CODEOWNERS).

### 11.3 Verified coverage (D-021)

A case's `kgateway` range says where it **applies**. `coverage.yaml` says where it was **proven**: per case, the exact patches and profiles on which every request passed (or was `unprovable-declared`) in the CI run of that commit. The `coverage` job rebuilds the file from the reports and fails on any difference, so it cannot claim more than CI proved. A case is listed only when every request that the corpus defines for the minor has exactly one result in the reports of that patch and profile, and each is `pass` or `unprovable-declared`; a missing, repeated, failed, unstable, setup-failed or skipped result leaves it out. Each report carries `corpusDigest`, a SHA-256 over the cases and the minor's expectations; a report from another corpus, another patch or overridden charts is an error. The rebuilt file has the same header comment and order as the committed one: cases by name, then patch and profile (D-033).

- The loader's default selection for a minor returns only cases proven on that minor's pinned patch and the requested profile (default profile unless named). The root module embeds the pinned patches (`versions.yaml`), so coverage on another patch of the same minor does not count (D-028).
- A separate call returns every case in range, each marked verified or not, for authors and diagnostics.
- Coverage is joined to cases by name, patch and profile. The embedded corpus (`Load`) carries the coverage CI verified for that module version. Coverage read through `LoadFS` is the caller's attestation and is valid only for an unmodified snapshot of the same tag (D-036).
- At `v0.1.0` only 2.5 has coverage. A consumer that needs 2.3 or 2.4 gets no cases for them until Phase 2. The first consumer's Phase 9 plan has to accept Phase 1 coverage (one minor) until then; that is handled on the consumer side.

### 11.4 Tags and releases (D-012, D-024)

| Change | Tag bump |
|---|---|
| Runner fix, docs, CI; no change to cases, schema or coverage | patch: `v0.1.1` |
| New cases, changed expectations, new coverage, additive schema change | minor: `v0.2.0` |
| Breaking schema change | new `schemaVersion` (`v1alpha2`); the loader reads both for at least one minor release |

**Source builds.** A committed `go.work` joins the root and runner modules, so CI builds the runner against the corpus of the same commit. `runner/go.mod` never has a `replace`, for the root module or any other: Go refuses a versioned `go install` of a module with one.

**Release, in order:**
1. Tag the root module `v0.y.z` on a commit of `main` where every workflow passed, `release-check` included: on a push to `main` it runs a clean consumer against that commit's root module (D-036).
2. In a release PR, set `runner/go.mod` to require root `v0.y.z`. `release-check` runs with `GOWORK=off`: it builds the runner from its own `go.mod`, and checks that `runner version` reports corpus `v0.y.z`. On the runner tag it also checks that `runner/v0.y.z` requires root `v0.y.z`.
3. Tag `runner/v0.y.z` on the merged release commit, after `release-check` on that push ran the runner checks. The release PR and that push also check that the root module (everything outside `runner/`, `docs/`, `.github/` and the top-level `README.md`, `CHANGELOG.md` and `CONTRIBUTING.md`) equals the tag `v0.y.z`, so kind CI ran the corpus the runner embeds (D-036).
4. `release-check` on the tags: a clean module outside the repo imports root `v0.y.z` and loads the cases; `go install github.com/DuncanDoyle/kgateway-route-conformance/runner/cmd/runner@v0.y.z` (Go resolves the runner module's `v0.y.z` to the tag `runner/v0.y.z`) works and reports runner `v0.y.z` and corpus `v0.y.z`. The checks are in `.github/scripts/release-check.sh`.

`v1.0.0` waits for the schema to leave alpha.

**How consumers pin.** `go get github.com/DuncanDoyle/kgateway-route-conformance@v0.1.0`, then load the verified cases for a minor. The loader returns per case: objects (with marker Services and synthetic timestamps), requests, the effective expectation per minor, and the evidence class per field. A newer tag is a normal dependency bump, reviewed with the changelog. Non-Go consumers read `cases/`, `schema/` and `coverage.yaml` at the tag.

## 12. Seed cases

**Phase 1** (14 cases, v2.5.2):

| Case | Source | Shows | Outcomes |
|---|---|---|---|
| `path-exact-before-prefix` | authored | Exact before PathPrefix | match; `gateway-api-core` |
| `path-longest-prefix` | authored | Longer prefix first | match; `gateway-api-core` |
| `method-header-query-counts` | authored | Method before none; more headers; more query params | match; `gateway-api-core` |
| `tie-creation-time` | authored | Full tie; the older route wins although its name sorts later | match; `gateway-api-core` |
| `tie-creation-time-flip` | authored | Same routes, ages reversed: the winner flips | match; `gateway-api-core` |
| `vhost-miss-no-fallthrough` | authored | A miss in the selected virtual host does not fall through to another listener; a control request proves the other route is live | no-match, match; `no-fallthrough` |
| `same-port-wildcard-listener` | authored | On one port a host belongs to the most specific listener: a wildcard listener's route that names the exact listener's host does not compete there; a control proves it is live elsewhere (D-032). Applies from 2.4 (listener isolation). | match; `listener-isolation` |
| `no-listener-port` | authored | Request to a port with no listener, with a control on a listening port | no-listener, match |
| `delegation-basic` | e2e `basic.yaml` | Parent delegates to children by path | match, no-match |
| `delegation-matcher-inheritance` | e2e `matcher_inheritance.yaml` | Child inherits parent matchers | match, no-match |
| `delegation-relative-paths` | inputs `relative_paths.yaml` | Relative child paths | match |
| `delegation-unresolved-child` | authored on the e2e `unresolved_child.yaml` pattern | Wildcard delegation to a namespace with no routes, next to a forwarding rule in the same parent | replaced match |
| `delegated-vs-standalone-tie` | authored | Delegated and standalone entries share one sort; the tie falls to the root's age: the older root wins although its name sorts later | match |
| `delegated-vs-standalone-tie-flip` | authored | Same routes, ages reversed: the standalone route wins (added after the step 1.3 review, D-032) | match |

`delegation-unresolved-child` replaces the earlier `delegation-unresolved-ref`, which was not admissible (§4.5). Its `replaced` outcome was proven on kind with v2.5.2 in step 1.3 (D-032).

**Phase 2** (all minors):

| Case | Source | Shows |
|---|---|---|
| `delegation-header-query-match` | e2e `header_query_match.yaml` | Header and query matches through delegation |
| `delegation-multiple-parents` | e2e `multiple_parents.yaml` | One child under two parents; a candidate for chain evidence (§6.5) |
| `delegation-recursive` | e2e `recursive.yaml` | Multi-level delegation |
| `delegation-cyclic` | e2e `cyclic.yaml` | A cycle is dropped |
| `delegation-invalid-child` | e2e `invalid_child.yaml` | An invalid child is dropped |
| `delegation-route-weight` | e2e `route_weight.yaml` | `kgateway.dev/route-weight` on children; `weighted` profile |
| `delegation-nested-absolute-relative` | inputs `nested_absolute_relative.yaml` | Mixed absolute and relative paths |
| `delegation-label-based` | inputs `label_based.yaml` | Child selection by label |
| `delegation-discard-invalid-child-matches` | inputs `discard_invalid_child_matches.yaml` | Child matches outside the parent are dropped |
| `delegation-multiple-delegates-per-rule` | authored | One parent rule with several delegation backendRefs. kgateway's own fixture for this shape arrived with kgateway#14914 (merged 2026-11-18), after the pinned tags. The case records what the pinned tags do, with a `note` linking #14914. |
| `replacement-invalid-matcher` | replacement e2e `invalid-matcher.yaml` | An invalid matcher drops the rule; no replacement |
| `replacement-invalid-policy` | replacement e2e `route-attached-invalid-policy.yaml` | A rule with an invalid policy is replaced (500) |
| `hostname-specificity` | authored | 2.5 orders by route hostname before path; 2.3 and 2.4 do not (override). The description names the rule: core route-hostname precedence, the Extended `GatewayRouteHostnameIntersectionPrecedence`, or a kgateway-specific order (§4.1) |
| `path-regex-order` | authored | Exact before regex before prefix; regexes not ordered by length |
| `sort-steps-several-differ` | authored | Two entries differ in several sort steps; the first step decides |
| `shadowed-rule` | authored | A fully shadowed rule never wins (consumers assert the shadowing) |
| `delegation-only-parent` | authored | A parent with only delegating rules emits no route of its own |
| `tie-namespace-name` | authored | Equal timestamps; namespace/name decides; run 3 times |
| `https-sni` | authored | HTTPS listener selected by SNI (`scheme: https`) |

**Source paths, verified at v2.3.11, v2.4.7, v2.4.8 and v2.5.2:**

- e2e: `test/e2e/features/route_delegation/testdata/` — `basic`, `matcher_inheritance`, `header_query_match`, `multiple_parents`, `recursive`, `cyclic`, `invalid_child`, `unresolved_child`, `route_weight` (all `.yaml`).
- inputs: `pkg/kgateway/translator/gateway/testutils/inputs/delegation/` — `relative_paths`, `nested_absolute_relative`, `label_based`, `discard_invalid_child_matches`, `unresolved_ref` (all `.yaml`).
- replacement e2e: `test/e2e/features/routereplacement/testdata/` — `invalid-matcher.yaml`, `route-attached-invalid-policy.yaml`.
- `multiple_delegates_per_rule.yaml` does not exist at any pinned tag (D-025).

**Adapting a kgateway file.** Keep routes and matches as they are. Point each forwarding rule at its own marker Service. The e2e files attach to a Gateway made by the test harness (`kgateway-base/gateway`, per the e2e `common.yaml`), and the translator inputs use `gatewayClassName: example-gateway-class`; an adapted case defines its own Gateway with `gatewayClassName: kgateway` and rewrites `parentRefs` to it. Record `source` with the tag. The case must pass admission (§4.5). kgateway is Apache-2.0, like this repo; adapted files keep a header comment naming the source file and tag.

## 13. Testing of this repo

| Boundary | What |
|---|---|
| Loader | Every case validates; a negative fixture per check in §4.5; compatibility fixtures (§4.6); synthetic timestamps; one effective expectation per minor; default selection returns verified cases only |
| Admission | Every case in range passes server-side dry run on each pinned minor's CRDs |
| Runner, no cluster | Response classification, including overlap and `ambiguous`; gate logic over recorded admin output, including a rejected RDS update and a changed `version_info` |
| Runner, kind | Every seed case on v2.5.2. Negative tests: a known-wrong fixture fails; a stale-RDS fixture (a NetworkPolicy blocks the proxy's egress to the controller's xDS port 9977, the controller is restarted so the proxy cannot reconnect, then a route is edited so status moves on but RDS does not) must not pass the gate, which catches it through `connected_state` or `update_failure` (D-030; on kind it failed at `connected_state` 0); a tunnel failure (proxy Pod deleted during a probe) is never `no-listener`: the probe is `setup-failed`, and the engine discards it and runs the gate again (§9.4) |
| Release | `GOWORK=off` import and install checks (§11.4) |

## 14. Open questions for the owner

None. The owner answered the questions of this section on 2026-11-29 (D-027): chain evidence is an opt-in where the chain is ambiguous, captures are built in Phase 2, and D-026 stands.

## 15. Left to the builder

Go package and type names; the runner's CLI flags; report and capture field names within §9.6 and §9.7; marker naming inside cases; exact timeouts within the stated defaults.
