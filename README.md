# kgateway-route-conformance

Request-level test cases that state how [kgateway](https://github.com/kgateway-dev/kgateway) composes and orders HTTP routes. Each case says: given these Kubernetes resources, this request reaches this listener, route and rule, or nothing. The expectations are checked against real kgateway releases on kind, per supported minor version.

## Why

Tools that explain routing (UIs, CLIs, config viewers) need to predict which rule handles a request. kgateway's answer depends on route delegation, matcher inheritance, its route order and per-minor changes to that order. Unit tests in each tool can drift from the controller without anyone noticing. A shared, versioned set of cases, proven against the controller itself, gives every tool the same reference.

The model is the [Gateway API conformance suite](https://gateway-api.sigs.k8s.io/docs/conformance/): shared manifests, a reference runner, and reports per implementation version. This repo does the same for kgateway-specific routing behaviour.

## Status

**Design.** Phase 1 design and plan are written and wait for approval. There is no code yet. See [`docs/roadmap.md`](docs/roadmap.md) and [`docs/phase-status.md`](docs/phase-status.md).

## Layout (planned)

| Path | What |
|---|---|
| `schema/` | Case format as JSON Schema, versioned (`v1alpha1`) |
| `cases/` | One directory per case: Kubernetes YAML plus `case.yaml` |
| `*.go` (root module) | Loader: decodes and validates cases, embeds the corpus. No route predictor. |
| `runner/` | Reference runner (separate Go module): applies a case on kind, sends the requests, checks the result |
| `docs/` | Roadmap, decisions, phase designs and plans |

## Supported kgateway versions (planned)

| Minor | Pinned patch | Gateway API CRDs |
|---|---|---|
| 2.3 | v2.3.11 | v1.5.1 |
| 2.4 | v2.4.8 | v1.6.1 |
| 2.5 | v2.5.2 | v1.7.0 |

## License

Apache-2.0. See [`LICENSE`](LICENSE).
