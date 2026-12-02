Cross-model: YES (author: anthropic/claude-opus-5-5, reviewer: openai/gpt-6.2-sol, command: codex)
Scope: creationOrder rename, fix round 1
Dimensions: correctness, architecture
Diff: `cbd8371..8e9378b`
Timing: on time
cli: codex · resolved_model: gpt-6.2-sol · status: ok
Local file links rewritten to public links at `8e9378b`; text otherwise verbatim.

### Original findings

| Finding | Status | Evidence |
|---|---|---|
| P1 correctness · A schema-level skip hides check 9 | **Partly resolved** | The reported `scheme: https` case now reaches `checkSettings` before the skip decision. Two new early-return paths still bypass check 9 for `v1alpha1` cases. [load.go:122](https://github.com/DuncanDoyle/kgateway-route-conformance/blob/8e9378b96bea1c713e4f7b1a2630b7d4304cc3d1/load.go#L122) · [load.go:136](https://github.com/DuncanDoyle/kgateway-route-conformance/blob/8e9378b96bea1c713e4f7b1a2630b7d4304cc3d1/load.go#L136) |
| P2 correctness · Docs omit the new skip reason | **Resolved** | The package docs and design §4.6 now list well-formed `creationOrder` entries of unsupported kinds and state that check 9 takes precedence. [doc.go:22](https://github.com/DuncanDoyle/kgateway-route-conformance/blob/8e9378b96bea1c713e4f7b1a2630b7d4304cc3d1/doc.go#L22) · [design.md:217](https://github.com/DuncanDoyle/kgateway-route-conformance/blob/8e9378b96bea1c713e4f7b1a2630b7d4304cc3d1/docs/phases/phase-1/design.md#L217) |
| P3 correctness · Fixtures cover only the skip | **Resolved** | The new tests assert rejection for an unsupported order kind paired with a malformed sibling or a forbidden setting. A third test covers the forbidden setting paired with an unknown scheme. [loader_test.go:233](https://github.com/DuncanDoyle/kgateway-route-conformance/blob/8e9378b96bea1c713e4f7b1a2630b7d4304cc3d1/loader_test.go#L233) · [loader_test.go:237](https://github.com/DuncanDoyle/kgateway-route-conformance/blob/8e9378b96bea1c713e4f7b1a2630b7d4304cc3d1/loader_test.go#L237) |

**I accept the D-029 exception for a genuinely unknown `schemaVersion`.** A newer format may change the meaning or shape of `settings`, so applying the `v1alpha1` check would risk rejecting a valid newer case. The existing schema rejection for `method: HEAD` still takes precedence, as D-029 requires. [decisions.md:185](https://github.com/DuncanDoyle/kgateway-route-conformance/blob/8e9378b96bea1c713e4f7b1a2630b7d4304cc3d1/docs/decisions.md#L185) · [schema.go:72](https://github.com/DuncanDoyle/kgateway-route-conformance/blob/8e9378b96bea1c713e4f7b1a2630b7d4304cc3d1/schema.go#L72) · [load.go:114](https://github.com/DuncanDoyle/kgateway-route-conformance/blob/8e9378b96bea1c713e4f7b1a2630b7d4304cc3d1/load.go#L114)

### New P1/P2 findings

- **P1 correctness · An unknown field can trigger the schema-version exception.** Add a top-level `"schemaVersion: extra": true` alongside `schemaVersion: v1alpha1` and the forbidden runner setting. The schema reports the additional property by name, and the prefix check treats that name as an unknown version. The case skips before check 9. Use the validator’s version classification to make this decision. [schema.go:66](https://github.com/DuncanDoyle/kgateway-route-conformance/blob/8e9378b96bea1c713e4f7b1a2630b7d4304cc3d1/schema.go#L66) · [schema.go:84](https://github.com/DuncanDoyle/kgateway-route-conformance/blob/8e9378b96bea1c713e4f7b1a2630b7d4304cc3d1/schema.go#L84) · [load.go:122](https://github.com/DuncanDoyle/kgateway-route-conformance/blob/8e9378b96bea1c713e4f7b1a2630b7d4304cc3d1/load.go#L122)
- **P1 correctness · An unrelated typed decode failure can still hide check 9.** In the base case, set `expect.rule.index` to `9223372036854775808`, add `scheme: https`, and add the forbidden runner setting. The schema accepts the index as a nonnegative integer, but it overflows the Go `int` field. The new decode-error branch sees the unknown scheme and returns a skip before checking the settings. Check 9 needs to run independently of the full typed decode. [case.schema.json:174](https://github.com/DuncanDoyle/kgateway-route-conformance/blob/8e9378b96bea1c713e4f7b1a2630b7d4304cc3d1/schema/v1alpha1/case.schema.json#L174) · [load.go:38](https://github.com/DuncanDoyle/kgateway-route-conformance/blob/8e9378b96bea1c713e4f7b1a2630b7d4304cc3d1/load.go#L38) · [load.go:125](https://github.com/DuncanDoyle/kgateway-route-conformance/blob/8e9378b96bea1c713e4f7b1a2630b7d4304cc3d1/load.go#L125)

I traced both cases statically and used the author’s test results.
## Triage

| # | Finding | Dimension | Decision |
|---|---|---|---|
| — | D-029 exception for an unknown `schemaVersion` | correctness | kept; reviewer accepts |
| 1 | A version-like extra top-level key triggers the exception | correctness | accept: `schemaVersion` and `settings` read from the document first (`33dc4cf`) |
| 2 | A typed decode failure plus an unknown scheme skips before check 9 | correctness | accept: same fix (`33dc4cf`) |
