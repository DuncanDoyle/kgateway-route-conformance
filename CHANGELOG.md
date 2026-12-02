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

To be released as `v0.1.0` and `runner/v0.1.0`.

### Added

- Case format `v1alpha1` as JSON Schema (`schema/v1alpha1/case.schema.json`). Tie cases set object ages with `creationOrder`: groups of `Kind/namespace/name` entries, created oldest first, at least one second apart. This loader orders only HTTPRoute entries; a case that orders another kind is skipped as needing a newer loader.
- Go loader (root module): validates the cases, embeds the corpus, and gives each request one effective expectation per minor, with an evidence class per field.
- Reference runner (`runner/`, its own Go module): runs the cases on kind for one kgateway minor and profile and writes a report. Commands: `run`, `admission`, `coverage`, `version`.
- 14 seed cases, all proven on kgateway v2.5.2 with the default profile.
- `coverage.yaml` for kgateway 2.5 only. 2.3 and 2.4 follow in Phase 2.
- CI: loader, admission, runner unit tests, the runner on kind, the coverage check and release checks.

### Changed expectations

None. This is the first release.
