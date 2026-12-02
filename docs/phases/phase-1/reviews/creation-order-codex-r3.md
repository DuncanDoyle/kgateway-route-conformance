Cross-model: YES (author: anthropic/claude-opus-5-5, reviewer: openai/gpt-6.2-sol, command: codex)
Scope: creationOrder rename, fix round 2
Dimensions: correctness, architecture
Diff: `8e9378b..33dc4cf`
Timing: on time
cli: codex · resolved_model: gpt-6.2-sol · status: ok
Local file links rewritten to public links at `33dc4cf`; text otherwise verbatim.

- **Resolved — version-like extra top-level key.** The loader reads the exact `schemaVersion` key from the decoded document. With `schemaVersion: v1alpha1`, an extra `"schemaVersion: extra"` key cannot trigger the D-029 exception. Check 9 records the forbidden setting before the loader considers the unknown field. [load.go:113](https://github.com/DuncanDoyle/kgateway-route-conformance/blob/33dc4cfb81fd030660698fb6ffd586a0ed5fcb02/load.go#L113) · [load.go:141](https://github.com/DuncanDoyle/kgateway-route-conformance/blob/33dc4cfb81fd030660698fb6ffd586a0ed5fcb02/load.go#L141) · [load.go:251](https://github.com/DuncanDoyle/kgateway-route-conformance/blob/33dc4cfb81fd030660698fb6ffd586a0ed5fcb02/load.go#L251)
- **Resolved — typed decode failure plus unknown scheme.** Check 9 records the rejection before typed decoding. If decoding fails, the unknown-scheme skip requires `!rejected`, so the loader returns the check 9 error together with the decode error. [load.go:113](https://github.com/DuncanDoyle/kgateway-route-conformance/blob/33dc4cfb81fd030660698fb6ffd586a0ed5fcb02/load.go#L113) · [load.go:132](https://github.com/DuncanDoyle/kgateway-route-conformance/blob/33dc4cfb81fd030660698fb6ffd586a0ed5fcb02/load.go#L132)

**New P1/P2 findings: none.** I traced all three loader skip returns. For `v1alpha1`, both reachable skip paths require check 9 to have recorded no rejection. Non-string setting values omitted by the early check are rejected by the schema before either path. [load.go:123](https://github.com/DuncanDoyle/kgateway-route-conformance/blob/33dc4cfb81fd030660698fb6ffd586a0ed5fcb02/load.go#L123) · [schema/v1alpha1/case.schema.json:66](https://github.com/DuncanDoyle/kgateway-route-conformance/blob/33dc4cfb81fd030660698fb6ffd586a0ed5fcb02/schema/v1alpha1/case.schema.json#L66)

I reviewed the code statically and relied on the author’s test results.
## Triage

No findings. Both bypasses resolved; no other skip path found for a `v1alpha1` case with a forbidden setting.
