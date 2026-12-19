# kgateway-route-conformance — Roadmap

**Last updated:** 2026-12-19
Program: [kgateway-tooling](https://github.com/DuncanDoyle/kgateway-tooling/blob/main/program.md) (this repo is the provider of a proposed edge, not yet registered)
Advisor: none

## Goal

A neutral, versioned set of request-level cases that states how kgateway composes and orders HTTP routes, per supported minor. Each case is proven against a real kgateway release on kind by a reference runner. Tools that predict or explain routing load the cases at a pinned tag and test their own logic against them. The project is written so that kgateway can adopt it later without a rewrite.

## Phases

### Phase 1 — Schema, loader, runner and first cases on one minor
**Status:** Complete (2026-12-19). Released as root `v0.1.0` (2026-12-17) and `runner/v0.1.0` (2026-12-19). Record: `docs/phases/phase-1/phase-1-complete.md`.
**Docs:** `docs/phases/phase-1/`

The `v1alpha1` case schema, the Go loader with the corpus embedded, the reference runner, and 14 seed cases. CI proves every seed case on kgateway v2.5.2 on kind, and publishes verified coverage per patch. The first tag, `v0.1.0`, lets a consumer load the cases verified for 2.5 and run them against its own predictor. The capture contract for config viewers is defined but not built.

### Phase 2 — All supported minors and the full seed corpus
**Status:** In progress. Design and plan approved (2026-12-19); pins v2.3.11, v2.4.9, v2.5.3 (D-037, D-046). Next: sub-phase 2.1.
**Docs:** `docs/phases/phase-2/`

CI runs every case on v2.3.11, v2.4.9 and v2.5.3 (D-046), with per-minor overrides where the minors differ. The rest of the seed list (Phase 1 design §12) is added, including the weighted-precedence profile, HTTPS listeners with SNI and multiple delegation backendRefs on one rule. The runner builds the capture bundle (Phase 1 design §9.7) and each tag publishes it as a release asset, so config viewers get runtime input. Reports per minor are published as CI artifacts.

### Phase 3 — Consumer integration and upstream offer
**Status:** Not started
**Docs:** `docs/phases/phase-3/`

Consumers pin a tag and run the cases in their own tests (first: Snellius route prediction and xdsview route provenance; a kgateway CLI later). A check reports when a new kgateway patch or minor is released. A short proposal invites kgateway maintainers to review the expectations and, if they want, to run the corpus in kgateway's own CI.

## Deferred / out of roadmap

- GRPCRoute, TLSRoute and TCPRoute cases: HTTPRoute first; the schema leaves room.
- Policy effects (rewrite, redirect chains, auth, ext-proc): this corpus covers which rule wins, not what the rule then does.
- Which weighted backend serves one request: out of scope; a case can only state the allowed set of backends.
- Any route predictor in this repo: predictors belong to consumers.
- Moving the Go module to a neutral organisation: only on upstream adoption; it is a new major module path (D-026).
