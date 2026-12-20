# Contributing

The design of the case format, the runner and the release flow is in [`docs/phases/phase-1/design.md`](docs/phases/phase-1/design.md). Section numbers below point there.

## Add a case

1. Make a directory `cases/<name>/` with `case.yaml` and the Kubernetes files it lists (format: `schema/v1alpha1/case.schema.json`, §4).
2. Give every forwarding rule its own backend Service. The loader turns these Services into markers, and the runner serves each one from an echo Pod (§6).
3. Run the loader tests and `runner admission` (below), then run the case on kind with `runner run -case <name>`.
4. Add the case to `coverage.yaml` only from a passing runner report of the same commit: `runner coverage` rebuilds the file, and CI fails if it differs. A report from another corpus (its `corpusDigest` differs) is rejected.

Rules a case must follow:

- **The last write must change the route config of a port the case sends to.** The runner writes the HTTPRoutes last and waits until the proxy serves a new route config for a sent-to port (§9.4 step 4). A last write that changes none of them makes the gate time out. A case must also not end with a write that restores an earlier config.
- **Do not send to the echo's own paths.** echo-basic v0.1.0 answers `/health`, `/status/`, `/retry/` and `/ws` itself, also after `//` is collapsed to `/`, and redirects `/status` and `/retry`. The loader rejects these paths (§4.5 check 10).
- Set `gateway-api-core` only when a spec-only predictor must give the same answer (§4.1).
- **Ages come from `creationOrder`, not from file order.** A case that depends on which object is older lists groups of objects as `Kind/namespace/name`, oldest first, and must list every HTTPRoute of the case. The runner creates the groups at least one second apart. `v1alpha1` orders only HTTPRoute entries; another kind makes the loader skip the case, and this repo allows no skipped cases (§4.4).

## Adapt a kgateway test file

Keep the routes and matches as they are. Point each forwarding rule at its own marker Service. Define the case's own Gateway with `gatewayClassName: kgateway` and rewrite `parentRefs` to it. Record `source` with the kgateway tag, and keep a header comment that names the source file and tag. The case must pass admission (§12, "Adapting a kgateway file").

## Change an expectation

A change needs a reason and a runner report from the pinned release that shows the new result. List it in `CHANGELOG.md` with the case, request, minors, old and new result, reason and CI run (§11.2). Expectations are never edited to make a consumer pass. The owner reviews every change to `cases/`, `schema/` and `coverage.yaml` (`.github/CODEOWNERS`).

## Run the tests

```bash
# Loader (root module). Go 1.24 is enough with GOWORK=off.
GOWORK=off go test ./...
GOWORK=off go vet ./...

# Runner unit tests (Go 1.26; go.work joins the root module).
go -C runner test ./...
go -C runner vet ./...

# Runner kind end-to-end tests: need docker, kind and helm, and take several minutes.
# KRC_E2E_WORKDIR keeps the kubeconfig and reports; KRC_E2E_KEEP=1 keeps the cluster.
KRC_E2E=1 go -C runner test ./internal/kind/ -run TestKindE2E -timeout 30m
```

## Run the runner locally

The runner needs docker, kind (the version in `runner/versions/<minor>.yaml`) and helm. It creates its own kind cluster with its own kubeconfig file in `-workdir`, and deletes the cluster at the end. `bin/` is ignored by git.

```bash
go -C runner build -o "$PWD/bin/runner" ./cmd/runner

# Every case in range through a server-side dry run on the pinned CRDs (about 30 s).
bin/runner admission -minor 2.5 -workdir "$PWD/bin/work"

# All cases on kind for one minor and profile (about 13 minutes); writes a report.
mkdir -p bin/reports
bin/runner run -minor 2.5 -profile default -out bin/reports/report-2.5-default.yaml -workdir "$PWD/bin/work"

# One shard of a cell: only the cases that hash to shard 0 of 2 (as CI does for a cell with "shards": 2).
bin/runner run -minor 2.5 -profile default -shard 0 -shards 2 -out bin/reports/report-2.5-default-0of2.yaml -workdir "$PWD/bin/work"

# Rebuild coverage.yaml from the reports of this commit: one per shard of each cell in
# .github/runner-matrix.json. A cell with shards is written minor/profile/shards, such as 2.5/default/2.
bin/runner coverage -reports bin/reports -expect 2.3/default -expect 2.4/default -expect 2.5/default -out coverage.yaml
```

## Releases

The root module and the runner module are tagged separately (§11.4). A tag goes only on a commit of `main` where every workflow passed, including `release-check` on that push (`gh run list --commit <sha>`), and the owner approves each tag. `release-check` on a push to `main` is the pre-tag gate: it checks that `runner/go.mod` has no `replace`, and runs a clean consumer module against this commit's root module: for every pinned minor and profile, `Select(minor, profile)` must return exactly what `coverage.yaml` lists. Every PR runs the same consumer check.

1. Tag the root module `v0.y.z` on such a commit. After the tag, `release-check` loads the cases from a clean module that imports the published tag.
2. Open the release PR: set `runner/go.mod` to require root `v0.y.z`, and change nothing outside `runner/`, `docs/`, `.github/`, `README.md`, `CHANGELOG.md` and `CONTRIBUTING.md`. A release PR is any PR that changes `runner/go.mod` or `runner/go.sum`; `release-check` finds them from the full PR diff. On a release PR it checks that the root module equals the tag `v0.y.z` (so kind CI on the PR ran the corpus the runner embeds), builds the runner from its own `go.mod` with `GOWORK=off`, checks that it reports corpus `v0.y.z`, and runs the runner's tests.
3. After the merge, the push to `main` runs the same runner checks on the merge commit. Tag `runner/v0.y.z` on that commit. After the tag, `release-check` installs `github.com/DuncanDoyle/kgateway-route-conformance/runner/cmd/runner@v0.y.z` and checks the versions it reports.

`runner/go.mod` never has a `replace`, for any module: Go refuses `go install` of a tagged module with one. Source builds use `go.work`. `runner/v0.y.z` must require root `v0.y.z`. The CI matrix of (minor, profile) cells is `.github/runner-matrix.json`; a cell may set `shards` to split its cases over several runner jobs (Phase 2 design §4.1). CI keeps each shard's report (`report-<minor>-<profile>-<i>of<n>`) and each minor's reports (`reports-<minor>`) for 90 days. The checks are in `.github/scripts/release-check.sh`.
