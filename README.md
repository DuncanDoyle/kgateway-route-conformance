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

**Phase 2 in progress.** `v0.1.0` (cases on kgateway v2.5.2) is released. On `main`, CI proves the cases on kgateway v2.3.11, v2.4.9 and v2.5.3; the next release, `v0.2.0`, adds the rest of the seed cases, HTTPS, the weighted profile and the capture bundle. `v0.2.0` no longer covers v2.4.8 or v2.5.2. See [`docs/roadmap.md`](docs/roadmap.md), [`docs/phase-status.md`](docs/phase-status.md) and [`CHANGELOG.md`](CHANGELOG.md).

## Using the cases

Go consumers add the loader as a dependency:

```bash
go get github.com/DuncanDoyle/kgateway-route-conformance@v0.1.0
```

```go
corpus, err := routeconformance.Load()            // the cases embedded in this version
cases := corpus.Select("2.5", routeconformance.DefaultProfile)
```

**What you get.**

- `Select(minor, profile)` returns only the cases that CI proved on that minor's pinned patch (`PinnedPatch`) and profile. At `v0.1.0` only 2.5 has coverage, so `Select("2.3", …)` and `Select("2.4", …)` return no cases. `Minors()` lists the minors that have a pinned patch, not the minors that have coverage. `List(minor)` returns every case in range, marked verified or not.
- A pass means every field the runner checks held (see the table above). Route and rule of a forwarding rule are proven by the echo marker. With several weighted backends, a pass proves that the backend that answered is one of the allowed set, not the weights. For a `replaced` outcome the 500 response is proven, but the rule behind it is declared. A request marked `unprovable` is checked on its outcome only, and coverage counts it as passing.
- `Load` and `LoadFS` validate with the schema and patch pins embedded in the loader. `LoadFS` on a newer checkout with an older loader can load without errors and still select zero cases, because the newer checkout's coverage names patches the older loader does not pin. Use the loader of the same tag as the cases.
- `Load` returns the embedded corpus, whose coverage CI verified for that module version. With `LoadFS`, `coverage.yaml` is your own claim: coverage is joined to cases by name, patch and profile only, so it is valid only for an unmodified snapshot of the same tag. An edited case keeps its name and still reads as verified.
- A case's objects and `resources` are in input order, not creation order. To apply a case live, follow the runner: Namespaces and marker Services first, then one echo Pod per namespace that serves the markers, and wait until those Pods are ready; then the other objects, then the HTTPRoutes, in `creationOrder` groups when the case has them. Offline, use the synthetic creation timestamps the loader sets.

**Without Go.** Read `cases/`, `schema/v1alpha1/case.schema.json`, `coverage.yaml` and `versions.yaml` from the same tag. `coverage.yaml` names exact patches; `versions.yaml` of that tag says which patch each minor pins, so count a case as proven for a minor only when its coverage lists that patch with the profile you run. The schema's `$id` is an identifier, not a URL to fetch: load the schema file from the same tag.

To contribute, see [`CONTRIBUTING.md`](CONTRIBUTING.md).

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
| 2.3 | v2.3.11 | v1.5.1 | Proven, default profile (on `main`) |
| 2.4 | v2.4.9 | v1.6.1 | Proven, default profile (on `main`) |
| 2.5 | v2.5.3 | v1.7.0 | Proven, default profile (on `main`) |

## Development notes

The runner module needs Go 1.26, and `go.work` includes it. For loader-only work on Go 1.24, run Go commands with `GOWORK=off`.

## License

Apache-2.0. See [`LICENSE`](LICENSE).
