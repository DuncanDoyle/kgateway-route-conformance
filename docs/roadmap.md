# kgateway-route-conformance — Roadmap

**Last updated:** 2026-11-29
Program: [kgateway-tooling](https://github.com/DuncanDoyle/kgateway-tooling/blob/main/program.md) (this repo is the provider of a proposed edge, not yet registered)
Advisor: none

## Goal

A neutral, versioned set of request-level cases that states how kgateway composes and orders HTTP routes, per supported minor. Each case is proven against a real kgateway release on kind by a reference runner. Tools that predict or explain routing load the cases at a pinned tag and test their own logic against them. The project is written so that kgateway can adopt it later without a rewrite.

## Phases

### Phase 1 — Schema, loader, runner and first cases on one minor
**Status:** Design awaiting approval
**Docs:** `docs/phases/phase-1/`

The `v1alpha1` case schema, the Go loader with the corpus embedded, the reference runner, and about 12 seed cases. CI proves every seed case on kgateway v2.5.2 on kind. The first tag, `v0.1.0`, lets a consumer load the cases and run them against its own predictor.

### Phase 2 — All supported minors and the full seed corpus
**Status:** Not started
**Docs:** `docs/phases/phase-2/`

CI runs every case on v2.3.11, v2.4.8 and v2.5.2, with per-minor overrides where the minors differ. The rest of the seed list (design §9 of Phase 1) is added, including the weighted-precedence settings profile and HTTPS listeners with SNI. Reports per minor are published as CI artifacts.

### Phase 3 — Consumer integration and upstream offer
**Status:** Not started
**Docs:** `docs/phases/phase-3/`

Consumers pin a tag and run the cases in their own tests (first: Snellius route prediction and xdsview route provenance; a kgateway CLI later). A check reports when a new kgateway patch or minor is released. A short proposal invites kgateway maintainers to review the expectations and, if they want, to run the corpus in kgateway's own CI.

## Deferred / out of roadmap

- GRPCRoute, TLSRoute and TCPRoute cases: HTTPRoute first; the schema leaves room.
- Policy effects (rewrite, redirect chains, auth, ext-proc): this corpus covers which rule wins, not what the rule then does.
- Which weighted backend serves one request: out of scope; a rule's backends are one marker set.
- Any route predictor in this repo: predictors belong to consumers.
