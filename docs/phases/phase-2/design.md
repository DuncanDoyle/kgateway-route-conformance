# Phase 2 — All supported minors and the full seed corpus: Design

**Status:** Approved by the owner (2026-12-19). Revised after five cross-model design review rounds (`reviews/design-codex.md`, `-r2` to `-r5`; all findings accepted), then for the pin move (D-046; reviews `-r6` to `-r8`, all findings accepted).
**Date:** 2026-12-19
**Base:** `836dd05c62de6d0dda429339b5fe7dc9b4852885` (`main` after the Phase 1 close-out, #11)
**Roadmap:** `docs/roadmap.md`, Phase 2
**Builds on:** `docs/phases/phase-1/design.md` (cited as "P1 §n"). This document states only what Phase 2 adds or changes.
**Decisions:** D-037 … D-046 in `docs/decisions.md`
**kgateway refs:** at v2.3.11 (`c2af2887`), v2.4.9 and v2.5.3 (the new pins, D-046), read on 2026-12-19; v2.4.8 and v2.5.2 for comparison. Paths are under `pkg/kgateway/` unless stated.

Markers as in Phase 1: "(user, date)", "(parent's call)", "(our call)", "(inferred)". Every "(inferred)" fact is checked on kind at the start of the sub-phase that needs it, before code that depends on it. "Review #n" cites `reviews/design-codex.md`.

## Decisions for this phase

| # | Decision | Marker | Where |
|---|---|---|---|
| D-037 | Minors stay 2.3, 2.4 and 2.5; older minors are out of support and out of scope | (user, 2026-12-17) | §2 |
| D-038 | Every case runs on every pinned minor in its range, under its own profile; differences are `overrides` with a source reason, never copies | (our call; extends P1 §7) | §3 |
| D-039 | Runner cells are split into shards; coverage derives the expected results from the corpus and the matrix | (our call; review #3, #14, #15) | §4 |
| D-040 | HTTPS: `scheme: https`, `sni`, runner-generated certificates, outcome `tls-refused`; peer authentication separate from SNI selection | (our call; review #1, #13) | §5 |
| D-041 | The `weighted` profile runs as its own cell on every minor | (our call) | §6 |
| D-042 | Captures come from the accepted gate snapshot; every passing request gets one, joined by evidence class | (our call; P1 carry-over; review #7, #8, #9, #17) | §7 |
| D-043 | Release assets come from the trusted `main` CI run of the tagged commit; a separate workflow publishes them | (our call; review #4, #5, #6) | §8 |
| D-044 | A kgateway bug with a released fix is never an expected result; a minor without the fix leaves the case's range, with a note | (user, 2026-12-19) | §9 |
| D-045 | Repeated executions for cases that need them; a case needing a kind or field an older loader lacks carries a `requires` entry | (our call; review #2, #11) | §3.4, §9 |
| D-046 | Pins move to v2.3.11, v2.4.9 and v2.5.3; HTTPS on a shared port differs between 2.3 and 2.4+, with outcome `misdirected` (421) | (user, 2026-12-19; outcome our call) | §2, §3.1, §5 |

## 1. Intent

Phase 1 proved 14 cases on kgateway v2.5.2. The tools that use the corpus must also support older minors that are still in support, since those are what downstream builds run on. Phase 2 proves every case on v2.3.11, v2.4.9 and v2.5.3. It adds the rest of the seed list (P1 §12), HTTPS listeners selected by SNI and the weighted-precedence profile. It also builds the capture bundle that config viewers need (P1 §9.7), and publishes per-minor reports and the bundle with each tag.

The release at the end of Phase 2 is `v0.2.0`: new coverage, new cases and additive schema changes (P1 §11.4).

## 2. Goals and non-goals

**Goals**

1. **One invariant:** CI runs every case on every pinned minor in its range, under the profile its `settings` give. Cases without settings run in the `default` cell of each minor; weighted cases in the `weighted` cell of each minor (review #12).
2. The 19 Phase 2 seed cases of P1 §12, plus the cases §9 adds, each proven where it applies.
3. HTTPS listeners with SNI (§5).
4. The capture bundle per tag as a release asset (§7, §8).
5. Per-minor reports as CI artifacts with a stated retention, and on each release (§4.4, §8).
6. The Phase 1 carry-over items (`phase-status.md`), each done with an acceptance test.

**Non-goals**

- kgateway 2.1 and 2.2: out of support (D-037). The latest patches are v2.1.3 (2026-04-13, Gateway API v1.4.0) and v2.2.9 (2026-07-13, v1.4.1).
- Patches after v2.4.9 and v2.5.3. Phase 2 moves the 2.4 and 2.5 pins once, in sub-phase 2.1 (D-046); a later move is a separate change with its own evidence (P1 §8, §11.2).
- Strict validation (`KGW_VALIDATION_MODE=STRICT`): reserved until a case needs it (P1 §7; see §9 for `replacement-invalid-matcher`).
- GRPCRoute, TLSRoute, TCPRoute; policy effects; a predictor (roadmap, deferred).
- Gateway API's `GatewayHTTPSListenerDetectMisdirectedRequests` feature: kgateway still exempts it at all three pins (`pkg/deployer/gatewayclass.go`), because it sends 421 only for a more specific listener's hostname and 404 outside its own hostname. Cases state what kgateway does (§5.3), not the Gateway API feature.

### 2.1 The pin move (D-046)

v2.4.9 and v2.5.3 were released on 2026-12-17. They contain the fix for kgateway#14914 (one rule with several delegation refs; backports #15093 and #15088) and #15158, which kgateway marks as breaking: HTTPS and TLS listeners on one port are isolated by hostname. 2.3 has no newer patch and no backport of either.

- Unchanged between v2.4.8 and v2.4.9, and between v2.5.2 and v2.5.3: `sortable_route.go`, `hostname.go`, `delegation_helpers.go`, `utils/delegation/delegation.go`, `irtranslator/gateway.go` (same git blobs), the Gateway API version and the controller chart.
- Changed: `query/route.go` (the #14914 fix), `irtranslator/route.go` (the 421 route only), `irtranslator/fc.go` and the listener translator (HTTPS hostname ownership and reject chains). Plain HTTP routing does not change: the 14 Phase 1 cases are expected to keep their results (inferred; proven in 2.1).
- `versions.yaml` pins v2.4.9 and v2.5.3. Coverage for v2.4.8 and v2.5.2 is no longer listed, so a consumer on those patches gets no verified cases from `v0.2.0`. The CHANGELOG and the `v0.2.0` notice say so.

## 3. Minors and overrides

### 3.1 What differs between the minors

Read from source at the three pins. Each row is what a case can observe.

| Area | 2.3.11 | 2.4.9 | 2.5.3 | Source |
|---|---|---|---|---|
| Sort keys, in order | weight, path, method, header count, query count, root age, root ns/name, delegated source age, its ns/name, rule index | same | weight, **route hostname specificity**, then as 2.4 | `translator/routeutils/sortable_route.go` |
| Regex paths | exact, then regex, then prefix; regexes not ordered by length | same | same | `lessPath`, unchanged |
| Same-port HTTP listener isolation | none: routes group by hostname across listeners | a host is dropped from a less specific listener's routes | same as 2.4 | `translator/listener/gateway_listener_translator.go` (`filterHTTPListenerIsolationHostnames` from 2.4) |
| Delegation merge | — | same as 2.3 | moved to `utils/delegation`; only nil-path edge cases differ | `translator/httproute/delegation_helpers.go`, `utils/delegation/delegation.go` |
| Several delegation backendRefs in one rule | bug kgateway#14914: a later ref also collects the earlier refs' children | fixed (#15093) | fixed (#15088) | `query/route.go` (`refChildren`) |
| A rule with a delegation ref and a Service ref | the rule delegates; the Service ref is dropped | same | same | `translator/irtranslator/route.go` |
| Replacement body and 500 | same | same | same | `translator/irtranslator/route.go` |
| Status of a replaced or dropped rule | `Accepted=False` | `kgateway.dev/Programmed=False` | same as 2.4 | `irtranslator/route.go` |
| `KGW_ENABLE_ROUTE_SOURCE_METADATA` | absent | present | present | `api/settings/settings.go` |
| `KGW_WEIGHTED_ROUTE_PRECEDENCE`, `kgateway.dev/route-weight` | present | same | same | `api/settings/settings.go` |
| HTTPS filter chains and SNI | one chain per listener; `server_names` from the hostname | same, plus hostname ownership across the port (#15158): a route hostname owned by a more specific listener leaves the chain's virtual hosts, and gets 421 there | same as 2.4 | `irtranslator/fc.go`, listener translator |
| 421 Misdirected Request | never | a `direct_response` 421, empty body, for each more specific listener's hostname, in the chain of a less specific listener | same as 2.4 | `irtranslator/route.go` |
| Reject chains | none | a listener hostname whose own chain fails (e.g. missing Secret) gets an exact-SNI chain that closes the connection when a less specific chain would serve it | same as 2.4 | listener translator (`rejectFilterChains`) |
| Route status write | skipped, never retried, if the manager cache does not have the route yet (kgateway#14519 fixes it) | same as 2.3 | fixed | `proxy_syncer/status_syncer.go` (D-047) |
| Gateway API standard CRDs | v1.5.1 | v1.6.1 (HTTPRoute identical to v1.5.1) | v1.7.0: adds `rules[].retry`; rule names must be unique in a route | tag `go.mod`; CRD schemas compared |

The source reading predicts that the 13 Phase 1 cases with `min: "2.3"` hold on 2.3.11 and 2.4.9 without overrides, and that all 14 keep their result on 2.5.3. `same-port-wildcard-listener` keeps `min: "2.4"`, since 2.3 has no listener isolation. Sub-phase 2.1 proves or disproves this on kind. It did: every request passed on all three minors (D-047 covers a status race on 2.3 and 2.4 that fails the gate, not a result).

### 3.2 Rules (D-038)

- A case's `kgateway` range says where it applies. CI runs it on every pinned minor in that range, in its profile's cell. A behaviour that does not exist on a minor narrows the range (listener isolation on 2.3). A behaviour that exists but differs uses an override (hostname specificity on 2.3 and 2.4).
- An override's `reason` names the source difference from §3.1, with the file and tag.
- No case asserts the status condition of a replaced rule: it differs between 2.3 and 2.4. The `replaced` class rests on the 500 and its body, which are the same on all minors (P1 §5.2).
- Admission runs per minor on that minor's CRDs (P1 §4.5). Cases never repeat a rule name in a route (rejected from 2.5). A case that uses `rules[].retry` sets `min: "2.5"`.
- The runner sets `KGW_ENABLE_ROUTE_SOURCE_METADATA` only on 2.4 and 2.5, as today.

### 3.3 Per-minor runner files and guards

`runner/versions/2.3.yaml` and `2.4.yaml` join `2.5.yaml`: patch, both chart refs, the Gateway API version and manifest, the echo image digest, kind and node image (P1 §8). The guards close the Phase 1 carry-over items:

| Guard | Fails when |
|---|---|
| Runner versions ↔ root pins | a minor in `versions.yaml` has no runner file, or a runner file pins another patch (the second exists today) |
| Matrix ↔ pins | a pinned minor has no `default` cell, or a cell names an unpinned minor |
| Matrix ↔ profiles | a profile used by a case in range on a minor has no cell for that minor |
| Profile names | an allow-listed settings key gives a profile name that `report.ProfilePattern` rejects |

The kind node image stays the same for all three minors unless a minor fails on it. That all three support the pinned Kubernetes version is (inferred), checked first in 2.1.

### 3.4 Compatibility with older loaders (D-045)

`v0.1.0` consumers use `Load`, which reads the corpus embedded at that tag, so new cases cannot break them. A consumer that runs an older loader with `LoadFS` on a newer checkout is told not to (README), but the corpus should still not break it.

- New fields and enum values (`https`, `sni`, `tls`, `tls-refused`) make an older loader skip the case (P1 §4.6).
- A new resource kind does not: the `v0.1.0` loader rejects an unknown kind as an error (D-028), which fails the whole load. So any case that needs a kind or loader behaviour `v0.1.0` lacks also sets a top-level `requires: [<capability>]`, such as `requires: [kind:TrafficPolicy]`. The field is unknown to `v0.1.0`, so it skips the case before the kind check. The new loader checks that every case using a new kind lists it.
- **Test:** CI runs the tagged `v0.1.0` loader with `LoadFS` over the new corpus. It must load exactly the cases with no new field or kind, skip exactly the others with "needs a newer loader", and report no error (review #11).

## 4. CI (D-039)

### 4.1 Shards

Phase 1 measured about 50 s per case, mostly proxy start and the gate (706 s for 13 cases). The `default` cell of 2.5 will hold about 34 cases, so about 28 minutes plus install, against a 45-minute job limit.

- The runner takes `-shard i -shards n`. A case goes to shard `fnv32(name) mod n`. The split depends only on case names.
- The matrix file gains `shards` per cell, default 1. Shard ids in artifact and job names are `<i>of<n>`.
- Shards keep every case isolated, as in Phase 1. A shared Gateway per batch would cut proxy start-up, but cases would share a proxy and a route config, so one case's routes could change another's winner.
- **Target, measured:** in 2.1 and 2.2 the slowest job of each cell, install and teardown included, stays under 30 minutes. A cell keeps `shards: 1` while it meets that target. A cell that misses it gets more shards. If hashing leaves a shard uneven, a cell may name its own salt; no scheduler (review #15).

### 4.2 Coverage over shards

Coverage no longer trusts the reports to say what should exist (review #3).

- From the corpus and the matrix it derives the expected set: per cell (minor, profile), per shard, every case in range with that profile, and every request in those cases.
- A report states its cell, shard and `shards`. Coverage rejects a report whose `shards` differs from the matrix, a case in the wrong shard, a missing shard, an expected request without a result, an unexpected request, and a duplicate result. Digest and pin checks stay as in P1 §11.3.
- A case is proven on a cell only if every expected request of every expected execution (§9, `tie-namespace-name`) is `pass` or `unprovable-declared`.

### 4.3 Workflow

`.github/scripts/matrix-cells.sh` accepts `shards` and expands cells into shard jobs. Admission still runs once per minor. Each shard job uploads `report-<minor>-<profile>-<i>of<n>` and, on failure, `diagnostics-<minor>-<profile>-<i>of<n>`, so names never collide. The coverage job passes the expected cells and shard counts to `runner coverage`.

A workflow fixture test covers a multi-shard cell, an unsharded weighted cell, an empty shard and two failed shards in one cell. It asserts unique artifact names, the exact cells and shard counts passed to coverage, and one admission job per minor (review #14).

### 4.4 Reports as artifacts

Shard reports are kept with `retention-days: 90`. Once the coverage job passes, a `reports` job per minor uploads `reports-<minor>` with that minor's shard reports, also for 90 days. A tag's reports are attached to its release (§8), so they outlive the retention.

### 4.5 Release check

`release-check` checks every cell: `Select(minor, profile)` must equal what `coverage.yaml` lists for the pin (today only `2.5/default`). The clean-consumer check runs today only on a push to `main`. Phase 2 adds a read-only `consumer` mode that also runs on every PR, so a PR shows the check before merge; the exact-SHA run on `main` stays the pre-tag gate.

## 5. HTTPS with SNI (D-040)

### 5.1 Schema, additive in `v1alpha1`

| Field | Where | Meaning |
|---|---|---|
| `scheme: https` | request | New enum value |
| `sni` | request | Server name to send. Omitted: `host`. Empty string: no SNI extension. Allowed only with `scheme: https`. |
| `tls` | case, top level | `[{secret: {namespace, name}, hosts: [..]}]`: Secrets the runner creates with a fresh certificate for these DNS names, signed by a per-case CA. Listeners reference them in `certificateRefs` as usual. |
| `tls-refused` | `outcome` | The proxy refused the handshake (§5.2) |
| `refusal` | expectation, required with `tls-refused` | `no-chain` or `reject-chain`: how kgateway refuses (§5.5) |
| `misdirected` | `outcome` | Status 421 from kgateway's misdirected-request route (§5.4) |
| `absent` | `tls` entry, optional | `true`: the runner does not create this Secret (§5.5) |
| `certificate` | expectation, optional, `https` only | `{namespace, name}` of the `tls` Secret whose certificate the proxy presented. Proven. It identifies the serving listener only when exactly one listener on that Gateway and port references that Secret; the loader requires that for any request that states `certificate`. |

Cases never hold key material: Secret is not a known resource kind (P1 §4.5), so the runner generates it.

New loader checks:

- `sni` only with `https`. `tls-refused` only on an `https` request, and its control is `https` too.
- `certificate` only on an `https` request whose outcome completes a handshake (`match`, `no-match`, `replaced`, `misdirected`); never on `tls-refused`, which by definition saw no ServerHello.
- `tls-refused` allows no routing fields, like `no-listener` today: no `route`, `rule`, `backend`, `backends`, `listener` or `chain`. It requires `refusal` (§5.5). `refusal` is allowed on no other outcome.
- `misdirected` (§5.4) only on an `https` request. It requires `listener` and `certificate`, and allows no `route`, `rule`, `backend`, `backends` or `chain`.
- `misdirected` and `refusal: reject-chain` only where the effective minor is 2.4 or later; on 2.3 they are load errors.
- These rules apply to the effective expectation on every minor in range, overrides included (P1 §4.6). The schema states them where it can, as it does for the other outcomes.
- Every `certificateRefs` entry of a listener names a Secret in `tls`, in the same namespace or with a ReferenceGrant in the case.
- A `tls` Secret's namespace is one of the case's Namespaces, so setup and admission create it before the Secret. A fixture exercises a cross-namespace reference with its ReferenceGrant through admission and kind setup, and one without the grant is rejected.
- An HTTPS listener has a `tls` block with `mode: Terminate` (kgateway builds no TLS config without a mode).
- A `tls-refused` request names a `control`: a request to the same Gateway and port whose expectation completes a handshake (`match` or `no-match`). The control's own result must be `pass`, or the `tls-refused` result is not a pass.

### 5.2 Runner: authentication separate from selection (review #1)

- At case setup the runner creates a CA and each `tls` Secret (`kubernetes.io/tls`) before the Gateway.
- It sends over the port-forward stream (P1 §9.5), wrapped in a TLS client: SNI as the request says (none for `""`), HTTP/1.1, no ALPN `h2`.
- The client does not check the certificate against the SNI or the host. It checks only that the chain leads to the case CA, then records which `tls` Secret's certificate was presented. A catch-all listener may present a certificate whose names do not match the SNI; that is a correct result, not a failure.
- `tls-refused` needs proof from the proxy's side, as `no-listener` does (P1 §9.5). A close seen by the client is not enough: through a port-forward, a tunnel loss looks the same. Two facts must both hold: (1) the client wrote its ClientHello and got no ServerHello, and (2) the proxy-side proof that §5.5 defines for the expectation's `refusal`, read before and after on the serving Pod. §5.5 is the only definition of that proof. How each other observation is classified, `fail` or `setup-failed`, is in §5.5 (classification order). One probe at a time per proxy, so another connection cannot move the counter.
- The convergence gate (P1 §9.4) also waits for the TLS filter chains: every HTTPS listener's chain is in the dump with its `server_names`, except a listener whose Secret is `absent` (§5.5). It does not wait for a reject chain: §5.5 checks that against the accepted snapshot.
- Settling (P1 §9.3: three consecutive observations with the same evidence) also compares the presented certificate. The report keeps the expected and the observed certificate. A test: identical HTTP results with a changing certificate do not settle.

### 5.3 What kgateway does, per minor

From source at the three pins (2.4.9 and 2.5.3 behave the same).

| Request | 2.3.11 | 2.4.9, 2.5.3 |
|---|---|---|
| SNI equals an HTTPS listener's hostname | That listener's chain and its virtual hosts | Same; a Host owned by a more specific listener on the port gets 421 (`misdirected`) |
| SNI matches no listener; the port has a listener without a hostname | The listener without a hostname (no `server_names`) | Same; a Host that is another listener's hostname gets 421 |
| SNI matches no listener; every listener on the port has a hostname | Handshake refused: no chain matches (`no_filter_chain_match`) | Same |
| SNI `a.example.com`, Host `b.example.com`, both exact HTTPS listeners on the port | The `a` chain; 404 (`no-match`) | Same: `b` is outside `a`'s hostname |
| SNI `x.example.com` on a `*.example.com` listener, Host `b.example.com`, where `b.example.com` is another HTTPS listener | The wildcard chain serves its routes for `b.example.com` | 421: `b.example.com` belongs to the more specific listener |
| No SNI, Host = another listener's hostname, the port has a listener without a hostname | The listener without a hostname serves its routes | 421 |
| A listener whose own chain cannot be built (its Secret is absent), its hostname covered by a wildcard listener | The wildcard chain serves it with the wildcard's certificate | Handshake refused by a reject chain (`tcp_proxy` to a blackhole) |

These come from reading the source and are (inferred) until sub-phase 2.3 proves them on kind. They differ between 2.3 and 2.4+, so the HTTPS cases use overrides for 2.3 (§3.2), citing #15158.

### 5.4 The `misdirected` outcome (D-046)

| Field | Where | Meaning |
|---|---|---|
| `misdirected` | `outcome` | Status 421 with an empty body, from kgateway's misdirected-request route. A new response class (P1 §5.2); no other class uses 421. |

Loader rules are in §5.1. The proof has three parts, all from the gate's dump and the response:

1. **Selected chain.** The runner computes which chain Envoy selects for the SNI, using Envoy's order: a chain whose `server_names` holds the SNI exactly, then the longest matching wildcard in `server_names`, then the chain without `server_names`. With no SNI, the chain without `server_names`. That chain must belong to the expectation's `listener`.
2. **Certificate.** The presented certificate is the one of the expectation's `certificate`, and is that chain's. Cases that expect `misdirected` give each listener its own Secret, so the certificate tells the chains apart.
3. **Virtual host.** In the selected chain, Envoy's virtual-host lookup for the Host (exact domain, then the longest wildcard, then `*`) picks a 421 `direct_response` virtual host whose domains are exactly the hostname of the listener that owns the Host: the most specific listener hostname on the port that covers the Host, read from the case's Gateway. The response is 421 with an empty body.

A 421 that fails any part is a failure, not a pass. Negative tests, over recorded and deliberately changed snapshots in which every earlier check passes (right chain, certificate and 421 response): the correct 421 virtual host exists only on another chain of the port; the selected chain'"'"'s 421 virtual host has a domain broader than the owning listener'"'"'s hostname (for example `*.example.com` instead of `b.example.com`). The fixed pins never build these configs, so kind runs only the positive 421 cases.

On 2.3 the same request is served or gets 404, so cases that expect `misdirected` override it for 2.3 (§5.3). An older loader skips the case (unknown enum value, P1 §4.6).

### 5.5 Refusal proof

A `tls-refused` expectation states how kgateway refuses, in a required field `refusal`. The runner never picks the proof from what it observes, so a regression cannot pass by refusing the other way.

| `refusal` | The accepted snapshot must hold | Proof (before and after the probe, on the serving Pod) | Capture records |
|---|---|---|---|
| `no-chain` | No chain of the port matches the SNI (rule of §5.4, part 1) | The listener's `no_filter_chain_match` rises by exactly one | The port's chains with their `server_names`, and both counter values |
| `reject-chain` (2.4 and later) | An exact-SNI reject chain (`tcp_proxy` to the blackhole cluster) for the SNI | That chain's `tcp.<prefix>.downstream_cx_no_route` rises by exactly one, and the listener's `no_filter_chain_match` does not move | The reject chain, and both counters' values |

- The prefix differs per minor: the filter chain name on 2.4.9, `rejected_<port>_<section>` on 2.5.3. The runner reads it from the reject chain in the dump, never from a per-minor constant.
- **Classification order.** After the gate accepts a snapshot, the runner checks in this order and stops at the first that applies:
  1. The gate did not converge: `setup-failed` (P1 §9.4).
  2. The accepted snapshot does not hold what the table'"'"'s second column requires: `fail`, without a probe. kgateway configured something other than the case states.
  3. A failure before the ClientHello was written, a local verification failure (chain not from the case CA), a timeout, a cancellation or a tunnel error: `setup-failed`.
  4. A ServerHello arrived: `fail`.
  5. The required counter rose by exactly one and, for `reject-chain`, the listener counter did not move: `pass`.
  6. For `reject-chain` only: the listener's `no_filter_chain_match` moved: `fail`. (For `no-chain` the runner reads no TCP counter, so a missing listener-counter rise falls to step 7; an unexpected matching chain is already caught in step 2.)
  7. Anything else, including a close where no counter moved: `setup-failed`.
- A tunnel error has precedence over counters (step 3): a tunnel lost after Envoy processed the ClientHello is `setup-failed` even when the expected counter rose.
- Steps 2, 3 (tunnel lost after delivery) and 6 are tested without a cluster, over recorded snapshots and counter readings. Step 2 is also a kind case: `refusal: reject-chain` on a fixture with no absent Secret.
- For `no-chain` the runner reads no TCP counter: there is no chain to name it.
- Both stat names are (inferred) until 2.3 checks them on kind.

**Absent Secrets.** A reject chain needs a listener whose Secret is missing. A `tls` entry may set `absent: true`: the runner does not create that Secret, and the loader allows `certificateRefs` to name it. The gate does not wait for that listener's own chain or its `Programmed` condition. It still waits for every other listener's chain on all minors. Whether the reject chain is there is step 2 of the classification order. That kgateway reports the listener `Programmed=False` while the others serve is (inferred), checked first in 2.3.

## 6. Weighted precedence (D-041)

`KGW_WEIGHTED_ROUTE_PRECEDENCE=true` makes the `kgateway.dev/route-weight` annotation the first sort key, ahead of hostname specificity on 2.5. It applies to standalone and delegated routes, and each rule takes the weight of the HTTPRoute that holds it. Invalid or missing values count as 0. The setting and annotation are identical at the three tags (§3.1).

The loader already maps the `weighted` profile (`build.go`). Phase 2 adds `weighted` cells for 2.3, 2.4 and 2.5 and these cases:

- `delegation-route-weight` (P1 §12; e2e `route_weight.yaml`)
- `route-weight-standalone`: two standalone routes, where the higher weight wins over a longer path
- `route-weight-delegated-child`: a delegated child's own weight applies, not its parent's

## 7. Capture bundle (D-042)

The contract is P1 §9.7. Phase 2 builds it and settles the open points.

### 7.1 One accepted snapshot per execution (review #8)

- A gate pass yields one snapshot: the raw `/config_dump` and `/server_info` bytes, the case objects with status, the proxy Pod's name, UID and restart count, and the read time. The runner keeps it with the attempt.
- If a probe invalidates the attempt (P1 §9.4), its snapshot is dropped with it. Only the snapshot of the attempt whose results were accepted is used.
- The settled fingerprint after each request decides whether the attempt stands. It is not merged into the capture. A capture may add post-request facts only under a separate `after` key.
- The fingerprint also covers every port a case probes for `no-listener` or `tls-refused`: listener presence, its version and, for HTTPS, its filter chains. The gate does not need a listener there, but a change on that port invalidates the attempt. Today the fingerprint covers only the ports the gate waits on, so a listener appearing or vanishing on a refused port would go unnoticed. A test changes only that port on the same Pod, with every other version held steady.

### 7.2 Joins by evidence class (review #7)

Every request whose result is `pass` or `unprovable-declared` gets a capture. `join.yaml` records what was observed, the declared references, and the candidate dump entries, each with its evidence class from P1 §5.1. It never upgrades a class.

| Evidence | `join.yaml` holds |
|---|---|
| Marker (forwarding `match`) | The marker seen, its declared route and rule (proven), the marker's cluster names, and the route entries that target them. More than one entry: "not unique". |
| Allowed backend set (weighted backendRefs) | The marker seen, the allowed set, the entries that target any of their clusters |
| Response signature (non-forwarding `match`) | The signature seen, the declared rule (identified by response), and the entries whose direct response or redirect matches the signature |
| `unprovable-declared` | The marker seen, every declared rule that shares it, the outcome only as proven |
| `replaced` | No marker. The entries with kgateway's replacement direct response in the request's virtual host; the declared rule, if stated, as `declared` |
| `no-match` | No marker. The virtual host the host selects, or `none` |
| `no-listener`, `tls-refused` | No marker. The port's listener and filter chains with their `server_names`, or `absent`; for `tls-refused`, the `refusal` and what §5.5 records for it |
| `misdirected` | No marker. The selected chain (proven by §5.4: Envoy's selection rule and the certificate), with its `server_names`, and the 421 virtual host the Host picks |
| Delegation chain | The chain as declared, or as proven by header (P1 §6.5) with the reflected `x-rc-via-*` headers seen. A fixture: one child reachable through two parents, the marker naming the child and the headers naming the parent |
| HTTPS | Also the presented certificate's Secret (proven), and the chain Envoy selects for the SNI by the rule of §5.4 (declared; proven when the certificate is unique to that chain's listener). No chain: `none` |

A fixture per row, including a shared marker and a signature-only match.

### 7.3 What a capture holds, by allow-list (review #9)

Captures are built by their own exporter, separate from failure diagnostics, which stay CI-only artifacts.

- `config_dump.json` keeps only an allow-listed set of Envoy config types: listeners, route configurations and clusters (static and dynamic, active and warming). The exporter drops every other dump section, `SecretsConfigDump` included.
- **Fail closed, field by field.** The exporter walks the kept resources recursively against a field allow-list per message type. A field not on the list is dropped. Every embedded typed message (`google.protobuf.Any`, wherever it sits: `typed_config`, `typed_per_filter_config`, `typed_extension_protocol_options`, metadata and others) is checked against an allow-list of extension types (such as the HTTP connection manager, the router, the TLS transport socket, and the TCP proxy). For the TCP proxy the field allow-list keeps `stat_prefix` and `cluster`, so a capture shows why a reject chain refuses and which counter proves it; the kept cluster list shows that the target cluster is absent. A round-trip fixture covers both prefix forms (2.4.9 and 2.5.3). An extension type not on the list keeps only its `@type` and gets `"redacted": true`. In allowed types, the field allow-list leaves out TLS private keys and every `inline_bytes` or `inline_string` under a TLS context, and header values matching a credential-name list (such as `authorization`) are dropped.
- `objects.yaml` holds the case objects as applied, so a capture alone resolves a route's backend Service and port. `authored` is each object as written in the corpus (already public). `generated` holds the objects the loader and runner derive from public case data: Namespaces and marker Services in full (spec, ports, selector), and the echo Pods by name and labels. Generated Secrets appear by name only. `live` is an allow-listed projection of the applied object: `metadata.creationTimestamp`, `generation`, `resourceVersion`, and `status` reduced to conditions (`type`, `status`, `reason`, `observedGeneration`) and route `parents`. The live timestamps are the ones the accepted execution checked (P1 §4.4), never the loader's synthetic ones.
- Everything dropped or redacted is named in `manifest.yaml` under `dropped`, so a consumer sees the gap.
- **P-012 inventory:** sub-phase 2.4 lists, per pinned patch, the kept config types, the allowed extension types and the kept object fields. A pin move re-checks the list.
- A test seeds a dump and objects with credentials (a private key, an `authorization` header value, a Secret payload, a token inside an unknown extension, a token in an unlisted field of an allowed extension, a token under `typed_per_filter_config`) and checks the archive holds none. A creation-order capture shows the live timestamps.

### 7.4 Identity and scope (review #17)

- A capture's key is (case, request, kgateway patch, profile, execution). Each execution of a case gets its own capture: a case with `executions: 3` has three per request. The exporter, the completeness check (§7.5) and the schema use this one rule.
- Keys are scoped to a build: the commit and corpus digest in the manifest. A source build has no tag (`devel` plus commit, P1 §9.6); publication binds the tag to that commit (§8.1). Consumers scope keys to a release, since a case can change between releases.
- Kubernetes references are `group/Kind/namespace/name`. A rule index is a position in that object's captured revision, not an id across releases.
- Envoy names, UIDs and dump entry positions are valid only within the capture's own dump (program guideline P-011).
- `manifest.yaml` has the key, the commit, corpus version and the digest of its minor, runner version, Envoy version from `/server_info`, pins and profile settings, the producing CI run id and run attempt, and `captureSchema: v1alpha1`. The bundle schema is `schema/capture/v1alpha1`, not embedded in the root module (P1 §9.7).

### 7.5 Completeness (review #6)

Each shard job runs the exporter (§7.3) on its own accepted snapshots and uploads the sanitized captures as `captures-<minor>-<profile>-<i>of<n>`, next to its report. Raw dumps never leave the shard job, except as failure diagnostics. The coverage job downloads every shard's captures and builds `captures-<sha>.tar.gz`. An empty shard uploads an empty set, so a missing upload is an error. From the corpus, matrix and accepted reports it derives the exact set of capture keys: every request of every case it lists in `coverage.yaml`. It fails if the archive misses a key, holds one twice, or holds a key of an unlisted case or another patch or profile. Every file a manifest names must exist and validate.

## 8. Publication (D-043)

### 8.1 Trust boundary (review #4)

A new workflow, `release`, runs on tags `v*`. In a read-only job it picks the source run and checks all of:

- the workflow is `.github/workflows/ci.yaml` of this repository;
- `event == push`, `head_branch == main`, `head_sha` equals the tag's commit, conclusion `success`;
- exactly one such run, taken at its latest attempt;
- the artifacts `captures-<sha>` and `reports-<minor>` for every pinned minor are present and not expired;
- every capture manifest and report names that commit, the corpus digest, the pins, that run id and **that run attempt**. An artifact left from an earlier attempt (a partial rerun) fails the check, so only a full rerun can replace a run's artifacts;
- the archive validates against `schema/capture/v1alpha1` and §7.5.

Downloaded files are data: the job never runs anything from them. A second job, which depends on the first, has `contents: write` and only creates the release with `captures-<tag>.tar.gz`, `reports-<tag>.tar.gz` and `release.yaml`. `release.yaml` binds the tag to the commit, the run and attempt, and a map from minor to corpus digest. The digest hashes the cases and one minor's effective expectations (P1 §11.3), so an override makes it differ per minor. The release job recomputes each minor's digest from the tagged checkout and checks that every report and capture of that minor carries it. A consumer can then match the archive to the module version it pins. A rehearsal fixture has an override, so its digests differ per minor. Every other workflow keeps `contents: read`.

**Expired artifacts.** GitHub allows a rerun only within 30 days of the first run, and a manual dispatch would fail the `push` check. So the pre-release check confirms the artifacts are present and at least 14 days from expiry before the owner approves the tag. If they are gone after tagging, publication for that tag is blocked; a tag is never moved. The owner then decides between a release without assets and a new patch tag on a fresh `main` commit.

Runner tags (`runner/v*`) get no assets.

### 8.2 Testing it (review #5)

1. **On a PR:** run selection is tested against recorded API responses: a same-SHA PR run, the wrong workflow, the wrong branch, a missing artifact, an older attempt, each rejected. The PR's own CI run also builds and validates its captures archive. No job on a PR has write access.
2. **After merge to `main`:** a rehearsal job (manual dispatch) runs the read-only job of `release` against `main`'s latest green commit and reports what it would publish. A test covers a partial rerun: its older artifacts are rejected.
3. **Before tagging:** that rehearsal has passed on the candidate commit, with the artifacts at least 14 days from expiry. It is part of the pre-release check.

## 9. Seed cases

**From P1 §12, unchanged in intent:** `delegation-header-query-match`, `delegation-multiple-parents`, `delegation-recursive`, `delegation-cyclic`, `delegation-invalid-child`, `delegation-route-weight` (weighted), `delegation-nested-absolute-relative`, `delegation-label-based`, `delegation-discard-invalid-child-matches`, `delegation-multiple-delegates-per-rule`, `replacement-invalid-matcher`, `replacement-invalid-policy`, `hostname-specificity`, `path-regex-order`, `sort-steps-several-differ`, `shadowed-rule`, `delegation-only-parent`, `tie-namespace-name`, `https-sni`.

**Changed or added in Phase 2:**

| Case | Shows | Notes |
|---|---|---|
| `hostname-specificity` | 2.5 orders by route hostname before path | Base expectation for 2.5; override for 2.3 and 2.4 citing `sortable_route.go` |
| `delegation-multiple-delegates-per-rule` | One parent rule with delegation refs to namespaces `b` then `a` | The fixed behaviour: `/a/1` reaches the child of `a` (D-044). `min: "2.4"`: 2.3.11 has the bug kgateway#14914 and no fix, and the `note` says so. Not `gateway-api-core`. Unique markers, and a control proving the competing child of `b` is live. Sub-phase 2.2 runs the fixture through the real gate on 2.4.9 and 2.5.3, 5 times; if the gate cannot settle or the winner is not stable, D-025 (multiple delegation refs, an authored case in Phase 2) stays open and the owner decides |
| `delegation-mixed-backendrefs` | A rule with a delegation ref and a Service ref | The Service ref is dropped and the children serve. Needs the loader change of §9.1 |
| `https-sni` | Two HTTPS listeners on one port; SNI selects the chain | §5.3 rows 1 and 4; `certificate` proven |
| `https-sni-unknown` | SNI matches no listener | Two variants: `tls-refused` with `refusal: no-chain` and a control; and with a catch-all listener, a `match` whose certificate does not name the SNI |
| `https-misdirected` | A `*.example.com` and a `b.example.com` HTTPS listener on one port; SNI `x.example.com`, Host `b.example.com`; and no SNI with a listener without a hostname | `misdirected` on 2.4 and 2.5, with `listener` and `certificate`; each listener has its own Secret; override for 2.3: the wildcard (or hostname-less) listener's route serves it, citing #15158. A control `match` on each listener |
| `https-reject-chain` | A `*.example.com` listener and an `a.example.com` listener whose Secret is absent (`absent: true`) | `tls-refused` with `refusal: reject-chain` on 2.4 and 2.5 (§5.5); override for 2.3: a `match` on the wildcard listener's route, `certificate` the wildcard's. A control `match` on the wildcard listener |
| `route-weight-standalone`, `route-weight-delegated-child` | §6 | weighted profile |
| `replacement-invalid-matcher` | An invalid matcher drops the rule | The adapted fixture adds a second, valid route on the probed port: it is the last write the gate waits for (P1 §9.4) and the `match` control that shows the listener is programmed, so a dropped rule (`no-match`) differs from an unprogrammed route. The exact fixture must pass the real gate on each pin. (inferred) kgateway detects the invalid matcher only with `KGW_VALIDATION_MODE=STRICT`; sub-phase 2.2 checks on kind first. If the drop needs a `strict` profile, adding that profile, or closing the phase without this case, is the owner's decision |
| `replacement-invalid-policy` | A rule with an invalid policy is replaced (500) | Needs a policy kind (§9.1) |
| `tie-namespace-name` | Equal timestamps; namespace/name decides | Three executions (§9.2) |

### 9.1 Loader model changes, checked before authoring (review #10)

Sub-phase 2.2 starts with a feasibility step for these, each with negative tests that keep the existing checks:

- **Mixed backendRefs.** The loader calls a rule with any Service ref "forwarding" (`resources.go`). kgateway treats a rule with any delegation ref as delegating and drops the Service refs (§3.1). The loader follows kgateway: such a rule is delegating, its Service refs get no marker, and a declared chain may pass through it.
- **Policy kinds.** `replacement-invalid-policy` attaches a kgateway policy (TrafficPolicy in the e2e file, to be confirmed at the three tags). The kind joins the allow-list with `requires` (§3.4). It must pass admission on every minor in range.
- **Markers and chain evidence** stay as in P1 §6 for every new case.

### 9.2 Repeated executions (D-045; review #2)

A case may set `executions: n` (top level; `tie-namespace-name` uses 3). The runner sets up, gates and runs the case `n` times, each from a clean namespace set, with setup retries inside each execution (P1 §4.4). The report keeps every execution's results. Coverage expects `n` results per request and counts the case only if all pass (§4.2). Each execution gets its own capture (§7.4).

**Adapting kgateway files** follows P1 §12. The sources were checked at v2.3.11, v2.4.8 and v2.5.2, and are rechecked at v2.4.9 and v2.5.3 before authoring (`test/e2e/features/route_delegation/testdata/`, `test/e2e/features/routereplacement/testdata/`, `translator/gateway/testutils/inputs/delegation/`). Each case records its source tag.

## 10. Testing of this repo

| Boundary | Adds |
|---|---|
| Loader | Fixtures for the checks of §5.1 and §9.1; `requires` checks; guards of §3.3 as tests; the `v0.1.0` loader run over the new corpus (§3.4) |
| Admission | Every case on each minor's CRDs |
| Runner, no cluster | The 421 proof negatives of §5.4 and the refusal classification of §5.5 over recorded snapshots and counters; shard assignment stable and total; coverage over shards (§4.2: wrong `shards`, misplaced case, missing shard, missing, unexpected and duplicate results); executions; TLS classification over recorded handshakes (alert, close, timeout, local verification failure, error before ClientHello, tunnel loss after ClientHello); snapshot selection after an invalidated attempt; redaction; `join.yaml` per evidence row; archive completeness (§7.5); release run selection (§8.2) |
| Runner, kind | Every case on every cell; the 14 Phase 1 cases pass on v2.5.3 and the 14 in range on v2.4.9 before `versions.yaml` drops v2.5.2 (sub-phase 2.1); a result that differs from v0.1.0 without a §3.1 reason stops the move. Negative cases, kept in CI: a known-wrong SNI expectation fails; a `tls-refused` whose control fails is not a pass; on 2.4 and 2.5 only: `refusal: reject-chain` on a fixture with no reject chain fails (§5.5 step 2); on every minor: an unknown SNI with no listener without a hostname on the port is `tls-refused`, never `no-listener`; empty versus omitted SNI; a control on another Gateway on the same port number is rejected by the loader |
| Release | `release-check` for every cell; the `release` rehearsal on `main` (§8.2) |

## 11. Program

- Consumers: the proposed edge "kgateway-route-conformance" (Snellius route prediction, xdsview route provenance). `v0.2.0` gives them 2.3 and 2.4 coverage, the `weighted` profile and the capture bundle. Snellius's Phase 9 design waits on the weighted profile and runs cases per pinned patch. xdsview needs the bundle.
- P-011: capture identity as §7.4.
- P-012: each minor's CRDs are pinned and admission runs per minor (§3.2); the CRD differences are in §3.1; the kinds and config types kept in captures are inventoried per pin (§7.3); a pin move re-checks both.
- Phase close: a `cross-repo` notice per consumer, naming the edge and `v0.2.0`, after the tag and its checks. It says that `v0.2.0` covers v2.4.9 and v2.5.3, not v2.4.8 and v2.5.2 (D-046), so a consumer moves its own pins with the corpus.

## 12. Open questions for the owner

None. D-044 and D-046 were answered on 2026-12-19: a bug with a released fix is not an expected result, and the 2.4 and 2.5 pins move to the patches that carry the fix.

## 13. Left to the builder

Flag names; shard salts; the file layout inside the tarball; the TLS client's timeouts; the credential header-name list; field names within §5.1, §7 and §9.2, provided the schema stays additive.
