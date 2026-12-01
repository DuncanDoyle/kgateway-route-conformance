# kgateway-route-conformance

Request-level test cases that state how [kgateway](https://github.com/kgateway-dev/kgateway) composes and orders HTTP routes. Each case says: given these Kubernetes resources, this request reaches this route and rule (and, as declared, this listener and delegation chain), or nothing. A reference runner checks the expectations against real kgateway releases on kind, per supported minor version.

## What the runner proves

Not every part of an expectation can be proven by sending a request. Each checked field carries one of these evidence classes, and the loader exposes it.

| Field | Evidence |
|---|---|
| Outcome (`match`, `no-match`, `replaced`, `no-listener`) | Proven by the response |
| Route and rule that forward traffic | Proven: each rule sends to its own echo backend, which names itself |
| Backend Service | Proven, the same way |
| Route and rule that redirect or answer directly | Identified by a distinct response |
| Rule behind kgateway's replacement response (500) | Declared only: the response is the same for every replaced rule |
| Listener | Declared only: kgateway can merge listeners on one port, so no response shows which listener contributed the route |
| Delegation chain | Declared only, unless the case adds a header per parent rule that the backend reflects |

Declared fields are reviewed against kgateway's source when a case is written, but no run proves them. A case also says where it applies (a kgateway minor range); `coverage.yaml` says where CI actually proved it, per exact patch. By default the loader returns only proven cases.

## Why

Tools that explain routing (UIs, CLIs, config viewers) need to predict which rule handles a request. kgateway's answer depends on route delegation, matcher inheritance, its route order and the occasional change to that order in a new minor. Unit tests in each tool can drift from the controller without anyone noticing. A shared, versioned set of cases, proven against the controller itself, gives every tool the same reference.

The model is the [Gateway API conformance suite](https://gateway-api.sigs.k8s.io/docs/conformance/): shared manifests, a reference runner, and reports per implementation version. This repo does the same for kgateway-specific routing behaviour.

## Status

**Phase 1, step 1.4 (CI and first tag).** The schema, the loader, the runner and 14 seed cases are in place, and all cases pass on kgateway v2.5.2. The first tag, `v0.1.0`, covers kgateway 2.5 only; 2.3 and 2.4 follow in Phase 2. See [`docs/roadmap.md`](docs/roadmap.md), [`docs/phase-status.md`](docs/phase-status.md) and [`CHANGELOG.md`](CHANGELOG.md).

## Using the cases

Go consumers add the loader as a dependency and load the cases proven on a minor:

```bash
go get github.com/DuncanDoyle/kgateway-route-conformance@v0.1.0
```

Non-Go consumers read `cases/`, `schema/` and `coverage.yaml` at the tag. To contribute, see [`CONTRIBUTING.md`](CONTRIBUTING.md).

## Layout

| Path | What |
|---|---|
| `schema/` | Case format as JSON Schema, versioned (`v1alpha1`) |
| `cases/` | One directory per case: Kubernetes YAML plus `case.yaml` |
| `coverage.yaml` | Where each case was proven: exact kgateway patch and settings profile |
| `*.go` (root module) | Loader: decodes and validates cases, embeds the corpus. No route predictor. |
| `runner/` | Reference runner (separate Go module): applies a case on kind, sends the requests, checks the result |
| `docs/` | Roadmap, decisions, phase designs and plans |

## Supported kgateway versions

| Minor | Pinned patch | Gateway API CRDs | Status |
|---|---|---|---|
| 2.3 | v2.3.11 | v1.5.1 | Planned (Phase 2) |
| 2.4 | v2.4.8 | v1.6.1 | Planned (Phase 2) |
| 2.5 | v2.5.2 | v1.7.0 | Proven, default profile |

## Development notes

The runner module needs Go 1.26, and `go.work` includes it. For loader-only work on Go 1.24, run Go commands with `GOWORK=off`.

## License

Apache-2.0. See [`LICENSE`](LICENSE).
