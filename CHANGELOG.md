# Changelog

All notable changes to this repository. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/). The root module (`vX.Y.Z`) and the runner module (`runner/vX.Y.Z`) are tagged separately; see design §11.4 in [`docs/phases/phase-1/design.md`](docs/phases/phase-1/design.md).

## How expectation changes are listed

Every changed expectation gets an entry under "Changed expectations" of its release (design §11.2). Each entry lists:

1. the case and the request
2. the minors it applies to
3. the old and the new result
4. the reason, with a link to the upstream issue when the behaviour is a kgateway bug
5. the CI run whose runner report shows the new result

Expectations are never edited to make a consumer pass.

## [Unreleased]

### Changed

- **Pinned patches** are now v2.3.11, v2.4.9 and v2.5.3 (D-046). `coverage.yaml` lists results on these patches only, so v2.4.8 and v2.5.2 are no longer covered.
- **`runner coverage`** derives the expected results from the corpus and the matrix. It rejects a report with the wrong `shards`, a case in the wrong shard, a missing shard, and a missing, unexpected or duplicate result. `-expect` takes `minor/profile[/shards]`. Reports without `shards` (from `runner/v0.1.0`) are rejected.
- **`release-check`** compares `Select(minor, profile)` with `coverage.yaml` for every pinned minor and profile, and runs that consumer check on every PR.

### Added

- **kgateway 2.3 and 2.4**: the runner installs both minors, and CI proves every case in range on them in the default profile.
- **Shards**: `runner run -shard i -shards n` runs the cases whose FNV-1a name hash mod `n` is `i`; the report header holds `shard` and `shards`. A matrix cell may set `shards`.

## [0.1.0] - 2026-12-17

Released as root `v0.1.0`; `runner/v0.1.0` follows once `runner/go.mod` requires it. This release covers kgateway 2.5 only; 2.3 and 2.4 follow in Phase 2.

### Added

- **Case format `v1alpha1`** as JSON Schema (`schema/v1alpha1/case.schema.json`): resources, requests and the expected outcome per kgateway minor, with per-minor overrides. Tie cases set object ages with `creationOrder`: groups of `Kind/namespace/name` entries, created oldest first, at least one second apart. This loader orders only HTTPRoute entries; a case that orders another kind is skipped as needing a newer loader.
- **Go loader** (root module, `github.com/DuncanDoyle/kgateway-route-conformance`): `Load` reads the corpus embedded in the module; `LoadFS` reads one from the caller's filesystem. Both validate the cases with the embedded schema. `Select(minor, profile)` returns the cases proven on a minor's pinned patch, and `List(minor)` returns every case in range, marked verified or not. Each request has one effective expectation per minor, with an evidence class per field. Cases that need a newer loader are reported by `Skipped()`, not loaded in part.
- **Reference runner** (`runner/`, its own Go module): `run` runs the cases on kind for one minor and profile and writes a report; `admission` dry-runs every case against the pinned CRDs; `coverage` rebuilds `coverage.yaml` from reports; `version` prints the runner and corpus versions.
- **14 seed cases**, all proven on kgateway v2.5.2 with the default profile: path, method, header and query precedence, creation-time ties, delegation, replaced rules, listener isolation, no fall-through and closed ports.
- **`coverage.yaml`** for kgateway 2.5 (v2.5.2, default profile) only. `versions.yaml` pins v2.3.11, v2.4.8 and v2.5.2.
- **CI and release flow**: loader, admission, runner unit tests, the runner on kind and the coverage check on every PR; release checks with `GOWORK=off` on every push to `main` (the pre-tag gate on the exact commit), on release PRs, and on the `v*` and `runner/v*` tags.

### Changed expectations

None. This is the first release.
