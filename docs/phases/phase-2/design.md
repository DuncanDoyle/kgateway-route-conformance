# Phase 2 — All supported minors and the full seed corpus: Design

**Status:** Draft, for the cross-model design review and the owner's approval.
**Date:** 2026-12-17
**Base:** set at Phase 2 start, after Phase 1 closes (`phase-status.md`)
**Roadmap:** `docs/roadmap.md`, Phase 2
**Builds on:** `docs/phases/phase-1/design.md` (cited as "P1 §n"). This document states only what Phase 2 adds or changes.
**Decisions:** D-037 … D-044 in `docs/decisions.md`
**kgateway refs:** at v2.3.11 (`c2af2887`), v2.4.8 (`c7c897cb`) and v2.5.2 (`078f23da`), read on 2026-12-17. Paths are under `pkg/kgateway/` unless stated.

Markers as in Phase 1: "(user, date)", "(parent's call)", "(our call)", "(inferred)". Every "(inferred)" runner fact is checked on kind at the start of the sub-phase that needs it, before code that depends on it.

## Decisions for this phase

| # | Decision | Marker | Where |
|---|---|---|---|
| D-037 | Minors stay 2.3, 2.4 and 2.5; older minors are out of support and out of scope | (user, 2026-12-17) | §2 |
| D-038 | Every case runs on every pinned minor in its range; differences are `overrides` with a source reason, never copies | (our call; extends P1 §7) | §3 |
| D-039 | Runner cells are split into shards; coverage joins the shards of one cell | (our call) | §4 |
| D-040 | HTTPS: `scheme: https`, `sni`, runner-generated certificates, new outcome `tls-refused` | (our call) | §5 |
| D-041 | The `weighted` profile runs as its own cell on every minor | (our call) | §6 |
| D-042 | Captures come from the gate-validated snapshot; every passing request gets one, markers or not | (our call; carry-over from P1 reviews) | §7 |
| D-043 | The capture bundle of a tag is built by the `main` CI run of the tagged commit and attached by a release workflow | (our call) | §7.4 |
| D-044 | Cases record released behaviour, known bugs included (kgateway#14914) | open question 1 | §8 |

## 1. Intent

Phase 1 proved 14 cases on kgateway v2.5.2. The tools that use the corpus must also support older minors that are still in support, since those are what downstream builds run on. Phase 2 proves every case on v2.3.11, v2.4.8 and v2.5.2. It adds the rest of the seed list (P1 §12), HTTPS listeners selected by SNI, and the weighted-precedence profile. It also builds the capture bundle that config viewers need (P1 §9.7), and publishes per-minor reports and the bundle.

The release at the end of Phase 2 is `v0.2.0`: new coverage, new cases and an additive schema change (P1 §11.4).

## 2. Goals and non-goals

**Goals**

1. CI runs every case on v2.3.11, v2.4.8 and v2.5.2 with the default profile, and the `weighted` cases on all three with the `weighted` profile.
2. The 19 Phase 2 seed cases of P1 §12, plus the cases §8 adds, each proven on every minor in its range.
3. HTTPS listeners with SNI (§5).
4. The capture bundle per tag as a release asset (§7).
5. Per-minor reports as CI artifacts with a stated retention (§4.3).
6. The Phase 1 carry-over items (`phase-status.md`), each done or deferred with a reason.

**Non-goals**

- kgateway 2.1 and 2.2: out of support (D-037). The latest patches are v2.1.3 (2026-04-13, Gateway API v1.4.0) and v2.2.9 (2026-07-13, v1.4.1).
- New patches. The pins stay v2.3.11, v2.4.8 and v2.5.2. Moving a pin is a separate change with its own evidence (P1 §8, §11.2).
- Strict validation (`KGW_VALIDATION_MODE=STRICT`): reserved until a case needs it (P1 §7; see §8 for `replacement-invalid-matcher`).
- GRPCRoute, TLSRoute, TCPRoute; policy effects; a predictor (roadmap, deferred).
- 421 Misdirected Request: kgateway exempts `GatewayHTTPSListenerDetectMisdirectedRequests` at all three tags (`pkg/deployer/gatewayclass.go`), so no case expects it.

## 3. Minors and overrides

### 3.1 What differs between the minors

Read from source at the three tags. Each row is what a case can observe.

| Area | 2.3.11 | 2.4.8 | 2.5.2 | Source |
|---|---|---|---|---|
| Sort keys, in order | weight, path, method, header count, query count, root age, root ns/name, delegated source age, its ns/name, rule index | same | weight, **route hostname specificity**, then as 2.4 | `translator/routeutils/sortable_route.go` |
| Regex paths | exact, then regex, then prefix; regexes not ordered by length | same | same | `lessPath`, unchanged |
| Same-port HTTP listener isolation | none: routes group by hostname across listeners | a host is dropped from a less specific listener's routes | same as 2.4 | `translator/listener/gateway_listener_translator.go` (`filterHTTPListenerIsolationHostnames` from 2.4) |
| Delegation merge | — | same as 2.3 | moved to `utils/delegation`; only nil-path edge cases differ | `translator/httproute/delegation_helpers.go`, `utils/delegation/delegation.go` |
| Several delegation backendRefs in one rule | bug kgateway#14914 | bug | bug | `query/route.go` (`refChildren`); fix not in any pinned tag |
| Replacement body and 500 | same | same | same | `translator/irtranslator/route.go` |
| Status of a replaced or dropped rule | `Accepted=False` | `kgateway.dev/Programmed=False` | same as 2.4 | `irtranslator/route.go` |
| `KGW_ENABLE_ROUTE_SOURCE_METADATA` | absent | present | present | `api/settings/settings.go` |
| `KGW_WEIGHTED_ROUTE_PRECEDENCE`, `kgateway.dev/route-weight` | present | same | same | `api/settings/settings.go` |
| HTTPS filter chains and SNI | one chain per listener; `server_names` from the hostname | same | same | `irtranslator/fc.go`, `irtranslator/gateway.go` |
| Gateway API standard CRDs | v1.5.1 | v1.6.1 (HTTPRoute identical to v1.5.1) | v1.7.0 (adds `rules[].retry`; rule names must be unique) | tag `go.mod`; CRD schemas compared |

The route-ordering research predicts that the 14 Phase 1 cases hold on 2.3.11 and 2.4.8 without overrides (`same-port-wildcard-listener` stays `min: "2.4"`). Sub-phase 2.1 proves or disproves this on kind.

### 3.2 Rules (D-038)

- A case's `kgateway` range says where it applies. CI runs it on every pinned minor in that range. A case that cannot hold on a minor narrows its range only when the behaviour does not exist there (listener isolation on 2.3); it uses an override when the behaviour exists but differs (hostname specificity on 2.3 and 2.4).
- An override's `reason` names the source difference from §3.1, with the file and tag.
- A case never asserts the status condition of a replaced rule: the condition differs between 2.3 and 2.4 (table above). The `replaced` class rests on the 500 and its body, which are the same on all minors (P1 §5.2).
- Admission runs per minor on that minor's CRDs (P1 §4.5). A case that uses `rules[].retry` or repeats a rule name passes admission only on 2.5; such a case sets `min: "2.5"`. The loader does not try to predict admission per minor.
- The runner sets `KGW_ENABLE_ROUTE_SOURCE_METADATA` only on 2.4 and 2.5, as today.

### 3.3 Per-minor runner files

`runner/versions/2.3.yaml` and `2.4.yaml` join `2.5.yaml`: patch, both chart refs, the Gateway API version and manifest, the echo image digest, kind and node image (P1 §8). Phase 2 adds the guards that Phase 1 lists as carry-over:

| Guard | Fails when |
|---|---|
| Runner versions ↔ root pins | a minor in `versions.yaml` has no runner file, or a runner file pins another patch (the second exists today) |
| Matrix ↔ pins | a pinned minor has no `default` cell in `.github/runner-matrix.json`, or a cell names an unpinned minor |
| Matrix ↔ profiles | a profile used by a case in range on a minor has no cell for that minor |
| Profile names | an allow-listed settings key gives a profile name that `report.ProfilePattern` rejects |

The kind node image stays the same for all three minors unless a minor fails on it (inferred: all three support the pinned Kubernetes version; checked in 2.1).

## 4. CI

### 4.1 Run time (D-039)

Phase 1 measured about 50 s per case, mostly proxy start and the gate (706 s for 13 cases). Phase 2 has 37 cases, so one cell would take about 31 minutes, over the 30-minute target per job.

Each runner cell is split into shards. The runner takes `-shard i/n`. A case goes to shard `fnv32(name) mod n`, so the split depends only on case names, not on order or count. The matrix file gains `shards` per cell (default 1). Each shard is its own job and uploads its own report.

Shards keep every case isolated, as in Phase 1. A shared Gateway per batch was the alternative (P1 plan, risks). It would cut proxy start-up, but cases would then share a proxy and a route config, so one case's routes could change another's winner. That breaks the case model.

### 4.2 Coverage over shards

`runner coverage` reads every report of a cell. Each report records its shard (`i/n`) in the header. Coverage checks that the shards of a cell are exactly `0..n-1`, all with the same corpus digest, patch and profile, and that no request appears in two. A missing shard leaves every case of that shard unproven, and the job fails, as a missing cell does today.

### 4.3 Reports as artifacts

The runner job uploads `report-<minor>-<profile>-<shard>` with `retention-days: 90`. The coverage job also uploads one merged artifact per minor, `reports-<minor>`, holding all of that minor's reports. A tag's reports are attached to its release (§7.4), so they outlive the retention.

### 4.4 Release check

`release-check` now checks every pinned minor and profile: `Select(minor, profile)` must equal what `coverage.yaml` lists for the pin, for each cell in the matrix (today only `2.5/default`).

## 5. HTTPS with SNI (D-040)

### 5.1 Schema, additive in `v1alpha1`

| Field | Where | Meaning |
|---|---|---|
| `scheme: https` | request | New enum value |
| `sni` | request | Server name to send. Default: `host`. `""` sends no SNI. Allowed only with `scheme: https`. |
| `tls` | case, top level | `[{secret: {namespace, name}, hosts: [..]}]`: Secrets the runner creates with a fresh self-signed certificate for these DNS names. Listeners reference them in `certificateRefs` as usual. |
| `tls-refused` | `outcome` | The TLS handshake failed: the proxy closed the connection or sent a handshake alert before any HTTP response |

A loader older than `v0.2.0` skips these cases as "needs a newer loader" (P1 §4.6). Cases never hold key material: a Secret is not a known kind for resource files (P1 §4.5). The runner generates it.

New loader checks:

- `sni` only with `https`.
- Every `certificateRefs` entry of a listener names a Secret in `tls`, in the same namespace or with a ReferenceGrant in the case.
- An HTTPS listener has a `tls` block with `mode: Terminate` (kgateway builds no TLS config without a mode).
- A `tls-refused` request names a `control` on the same port that completes a handshake. This proves the listener is live, as a `no-match` control does in P1 §5.2.

### 5.2 Runner

- At case setup the runner creates each `tls` Secret (`kubernetes.io/tls`) before the Gateway.
- The runner sends over the port-forward stream (P1 §9.5), wrapped in a TLS client: `ServerName` = `sni`, trust = the case's generated certificates, HTTP/1.1, no ALPN `h2`.
- Classification: an HTTP response is classified as in P1 §5.2. A handshake failure is `tls-refused`. A stream error before the TLS ClientHello is sent stays `setup-failed`, as in P1 §9.5.
- The convergence gate (P1 §9.4) also waits for the TLS filter chains: every HTTPS listener's chain is in the dump, with its `server_names`.

### 5.3 What kgateway does (all three tags)

| Request | Result |
|---|---|
| SNI equals an HTTPS listener's hostname | That listener's filter chain and its virtual hosts |
| SNI matches no listener, and the port has a listener without a hostname | The listener without a hostname, which has no `server_names` |
| SNI matches no listener, and every listener on the port has a hostname | Handshake failure: no `default_filter_chain` |
| SNI `a.example.com`, Host `b.example.com`, `b` is another HTTPS listener on the port | The `a` chain; its virtual hosts do not cover `b`, so 404 (`no-match`) |
| No SNI | As "matches no listener" |

These come from reading the source and are (inferred) until 2.3 proves them on kind. They become the `https-*` cases of §8.

## 6. Weighted precedence (D-041)

`KGW_WEIGHTED_ROUTE_PRECEDENCE=true` makes the `kgateway.dev/route-weight` annotation the first sort key, ahead of hostname specificity on 2.5. It applies to standalone and delegated routes, and each rule takes the weight of the HTTPRoute that holds it. Invalid or missing values count as 0. The setting and annotation are identical at all three tags (§3.1).

The loader already maps the `weighted` profile (`build.go`). Phase 2 adds `weighted` cells for 2.3, 2.4 and 2.5 and these cases:

- `delegation-route-weight` (P1 §12; e2e `route_weight.yaml`)
- `route-weight-standalone`: two standalone routes, where the higher weight wins over a longer path
- `route-weight-delegated-child`: a delegated child's own weight applies, not its parent's

A consumer that predicts with weights on can then select `weighted` cases.

## 7. Capture bundle (D-042, D-043)

The contract is P1 §9.7. Phase 2 builds it and settles the open points.

### 7.1 Source snapshot

A capture uses the config dump that the convergence gate validated on the serving Pod, plus the snapshot taken after the request settled, if the fingerprint matches (P1 §9.4). The runner keeps the raw `/config_dump` and `/server_info` bytes of the gate snapshot. It does not take a fresh read for the capture. When the settled fingerprint differs from the gate's, the request is already not a pass, so there is no capture.

### 7.2 Which requests

Every request whose result is `pass` or `unprovable-declared` gets a capture, whatever its outcome:

| Outcome | `join.yaml` |
|---|---|
| `match` | Marker seen, declared route and rule, marker cluster names, and the route entries that target those clusters. Several entries are "not unique", never guessed. |
| `replaced` | No marker. The route entries with the replacement direct response for the request's virtual host. The declared rule, if the case states one, is marked `declared`. |
| `no-match` | No marker. The virtual host chosen for the host, or `none`. |
| `no-listener`, `tls-refused` | No marker. The listener and filter chain state for the port (absent, or the chains and their `server_names`). |

### 7.3 Content and redaction

- `config_dump.json` keeps listeners, route configurations and clusters. It drops secrets: the `SecretsConfigDump` part and any inline private key. The certificates are throwaway, but the rule keeps the bundle safe if a later case uses real ones.
- `objects.yaml` holds the case objects as applied, with status. Generated Secrets are listed by name only.
- `manifest.yaml` has the keys (case, request, kgateway patch, profile), corpus and runner versions, Envoy version from `/server_info`, and `captureSchema: v1alpha1`.
- Keys are names, never Envoy-generated names or UIDs (program guideline P-011). Envoy route names inside `join.yaml` are valid only within that capture's dump.
- The bundle schema is `schema/capture/v1alpha1`, not embedded in the root module (P1 §9.7).

### 7.4 Publication (D-043)

- The runner writes captures next to its report. The shard job uploads them, and the coverage job merges them into `captures-<sha>.tar.gz`, keeping only captures of cases that `coverage.yaml` lists. A capture of a case that is not proven would rest on a pass that coverage does not count.
- A new workflow, `release`, runs on tags `v*`. It finds the successful `ci` run of the tagged commit's push to `main` and downloads its captures and reports. It creates the GitHub release with `captures-<tag>.tar.gz` and `reports-<tag>.tar.gz` as assets. It has `contents: write`; other workflows keep `contents: read`.
- No run → no release. The tag already requires a green `ci` run on the commit (P1 §11.4), so this only fails on a process error.
- Runner tags (`runner/v*`) get no assets.

## 8. Seed cases

**From P1 §12, unchanged in intent:** `delegation-header-query-match`, `delegation-multiple-parents`, `delegation-recursive`, `delegation-cyclic`, `delegation-invalid-child`, `delegation-route-weight` (weighted), `delegation-nested-absolute-relative`, `delegation-label-based`, `delegation-discard-invalid-child-matches`, `delegation-multiple-delegates-per-rule`, `replacement-invalid-matcher`, `replacement-invalid-policy`, `hostname-specificity`, `path-regex-order`, `sort-steps-several-differ`, `shadowed-rule`, `delegation-only-parent`, `tie-namespace-name`, `https-sni`.

**Changed or added in Phase 2:**

| Case | Shows | Notes |
|---|---|---|
| `hostname-specificity` | 2.5 orders by route hostname before path | Base expectation for 2.5; override for 2.3 and 2.4 citing `sortable_route.go` |
| `delegation-multiple-delegates-per-rule` | One parent rule with delegation refs to namespaces `b` then `a` | Records the #14914 behaviour of the pinned tags (open question 1): `/a/1` reaches the child of `b`. `note` links kgateway#14914 |
| `delegation-mixed-backendrefs` | A rule with a delegation ref and a Service ref | All tags: the Service ref is dropped; the child routes serve |
| `https-sni` | Two HTTPS listeners on one port; SNI selects the chain | §5.3 rows 1 and 4 |
| `https-sni-unknown` | SNI matches no listener | `tls-refused`, with a control; and a variant with a catch-all listener |
| `route-weight-standalone`, `route-weight-delegated-child` | §6 | weighted profile |
| `replacement-invalid-matcher` | An invalid matcher drops the rule | (inferred) kgateway detects it only with `KGW_VALIDATION_MODE=STRICT`. Sub-phase 2.2 checks on kind first. If the default profile does not drop the rule, the case states what the default profile does, and a `strict` profile is proposed to the owner, not added silently |
| `tie-namespace-name` | Equal timestamps; namespace/name decides | The runner creates both routes in one API second and retries up to 3 times, then `setup-failed` (P1 plan, risks) |

**Adapting kgateway files** follows P1 §12. The sources were checked at v2.3.11, v2.4.8 and v2.5.2 (`test/e2e/features/route_delegation/testdata/`, `test/e2e/features/routereplacement/testdata/`, `translator/gateway/testutils/inputs/delegation/`), and Phase 2 records the source tag per case.

## 9. Testing of this repo

| Boundary | Adds |
|---|---|
| Loader | Fixtures for the new checks (§5.1); compatibility fixtures: a `v0.1.0`-era loader view (unknown `scheme` value, `sni`, `tls`, `tls-refused`) each skip; guards of §3.3 as tests |
| Admission | Every case on each minor's CRDs |
| Runner, no cluster | Shard assignment is stable and total; coverage over shards (missing, repeated, mixed digest); TLS classification over recorded handshakes; capture redaction over a recorded dump with a secret; `join.yaml` for each outcome |
| Runner, kind | Every case on every cell. Negative: a known-wrong HTTPS fixture fails; an SNI with no listener is `tls-refused`, never `no-listener` |
| Release | `release-check` for every cell; the `release` workflow in a dry-run mode on a PR that changes it (no release created) |

## 10. Program

- Consumers: the proposed edge "kgateway-route-conformance" (Snellius route prediction, xdsview route provenance). `v0.2.0` gives them 2.3 and 2.4 coverage, the `weighted` profile and the capture bundle. Snellius's Phase 9 design waits on the weighted profile (its D-162) and runs cases per pinned patch. xdsview needs the bundle.
- P-011: capture keys are names (§7.3).
- P-012: each minor's CRDs are pinned and admission runs per minor (§3.2). The CRD differences found are in §3.1.
- Phase close: a `cross-repo` notice per consumer, naming the edge and `v0.2.0`, after the tag and its checks.

## 11. Open questions for the owner

1. **Known bugs as expectations (D-044).** kgateway#14914 misroutes when one rule has several delegation backendRefs. The fix is on the 2.4 and 2.5 release branches but in no pinned tag, and has no 2.3 backport. Following D-002 (the corpus states what released kgateway does), the case records the misrouting with a `note`. When a later patch is pinned, the expectation changes for that minor with runner evidence. A consumer that predicts the case must reproduce the bug. The alternative: leave the case out until the fixed patches are pinned. Recommendation: record it. It is what users of those patches see, and it shows the fix when the pin moves.

## 12. Left to the builder

Shard count per cell; flag names; the capture file layout inside the tarball; the TLS client's timeouts; field names within §5.1 and §7, provided the schema stays additive.
