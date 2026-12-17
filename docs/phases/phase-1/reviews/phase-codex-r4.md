Cross-model: YES (author: anthropic/claude-opus-5-5, reviewer: openai/gpt-6.2-sol, command: codex)
Scope: phase 1, fix round 3
Dimensions: correctness, architecture
Diff: `7f758e6..2f8254f`
Timing: on time
cli: codex · resolved_model: gpt-6.2-sol · status: ok
Local file links rewritten to public links at `2f8254f`; text otherwise verbatim.

### Previous findings

1. **P1 — Resolved.** The fallback checks `requests[*].request.method` before JSON conversion and can inspect request maps with numeric keys. The new tests cover both reported cases: a header named `method` is skipped with the newer case, and a request method of `HEAD` beside a numeric key is rejected at `requests[1].request.method`. [schema.go:45](https://github.com/DuncanDoyle/kgateway-route-conformance/blob/2f8254f815697f62e8d87a7ede0e794781a9e2c7/schema.go#L45) · [schema.go:91](https://github.com/DuncanDoyle/kgateway-route-conformance/blob/2f8254f815697f62e8d87a7ede0e794781a9e2c7/schema.go#L91) · [load.go:108](https://github.com/DuncanDoyle/kgateway-route-conformance/blob/2f8254f815697f62e8d87a7ede0e794781a9e2c7/load.go#L108) · [loader_test.go:173](https://github.com/DuncanDoyle/kgateway-route-conformance/blob/2f8254f815697f62e8d87a7ede0e794781a9e2c7/loader_test.go#L173)
2. **P2 — Resolved.** The README now tells live consumers to start the marker echo Pods and wait for readiness before applying the other objects, matching the runner. [README.md:50](https://github.com/DuncanDoyle/kgateway-route-conformance/blob/2f8254f815697f62e8d87a7ede0e794781a9e2c7/README.md#L50) · [caseenv.go:126](https://github.com/DuncanDoyle/kgateway-route-conformance/blob/2f8254f815697f62e8d87a7ede0e794781a9e2c7/runner/internal/kind/caseenv.go#L126) · [caseenv.go:325](https://github.com/DuncanDoyle/kgateway-route-conformance/blob/2f8254f815697f62e8d87a7ede0e794781a9e2c7/runner/internal/kind/caseenv.go#L325)
3. **P2 — Resolved.** The changelog correctly says `LoadFS` reads the caller’s filesystem and includes the pre-tag `release-check` on every push to `main`. [CHANGELOG.md:24](https://github.com/DuncanDoyle/kgateway-route-conformance/blob/2f8254f815697f62e8d87a7ede0e794781a9e2c7/CHANGELOG.md#L24) · [CHANGELOG.md:28](https://github.com/DuncanDoyle/kgateway-route-conformance/blob/2f8254f815697f62e8d87a7ede0e794781a9e2c7/CHANGELOG.md#L28) · [corpus.go:72](https://github.com/DuncanDoyle/kgateway-route-conformance/blob/2f8254f815697f62e8d87a7ede0e794781a9e2c7/corpus.go#L72) · [release-check.yaml:43](https://github.com/DuncanDoyle/kgateway-route-conformance/blob/2f8254f815697f62e8d87a7ede0e794781a9e2c7/.github/workflows/release-check.yaml#L43)

### New P1/P2 findings

- **P1 — YAML aliases and merge keys can hide a forbidden request method.** In the existing `v1alpha2` fixture with an unquoted date, define `head: &verb HEAD` before `requests` and use `method: *verb` in the request. The old fallback saw the decoded string `HEAD`. The new fallback sees an alias node where it requires a string scalar, so the date causes `LoadFS` to skip the case. A request that inherits `method: HEAD` through a YAML merge has the same regression because the walker only follows literal keys. D-029 requires both cases to be rejected. [schema.go:82](https://github.com/DuncanDoyle/kgateway-route-conformance/blob/2f8254f815697f62e8d87a7ede0e794781a9e2c7/schema.go#L82) · [schema.go:101](https://github.com/DuncanDoyle/kgateway-route-conformance/blob/2f8254f815697f62e8d87a7ede0e794781a9e2c7/schema.go#L101) · [load.go:109](https://github.com/DuncanDoyle/kgateway-route-conformance/blob/2f8254f815697f62e8d87a7ede0e794781a9e2c7/load.go#L109) · [decisions.md:187](https://github.com/DuncanDoyle/kgateway-route-conformance/blob/2f8254f815697f62e8d87a7ede0e794781a9e2c7/docs/decisions.md#L187)

`git diff --check` passed. I relied on the author’s test results and identified the new regression by source inspection. No files were edited.

**Hold root `v0.1.0`.** The P1 still blocks tagging the merge commit even if `ci` and `release-check` pass on that exact SHA and the owner approves.
## Triage

| # | Finding | Dimension | Decision |
|---|---|---|---|
| 1 | YAML aliases and merge keys hide a forbidden method | correctness | accept: the check now runs on the decoded YAML value, which resolves both (`df8f0b1`); the hand-written node walker is removed |
