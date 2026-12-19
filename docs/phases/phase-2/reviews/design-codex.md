Cross-model: YES (author: anthropic/claude-opus-5-5, reviewer: openai/gpt-6.3-astra, command: codex)
Scope: design
Dimensions: architecture
Diff: n/a (design review of the draft at `00c935a`)
Timing: on time
cli: codex · resolved_model: gpt-6.3-astra · status: ok

# Phase 2 design and implementation plan review

**Recommendation: revise before approval.** The overall direction fits the roadmap. The main blockers are the proof of TLS refusal, the repeatability requirement for timestamp ties, and the integrity of the capture publication process.

I found **2 P1, 10 P2, 4 P3 and 1 P4 findings**. D-044 is sound in principle. I would retain it.

References below use `design.md` and `implementation-plan.md` for the files under `docs/phases/phase-2/`.

## P1 — Bugs or unreachable requirements

### 1. P1 · correctness — TLS client failures can prove an incorrect routing expectation

`design.md:125,134,139–140,148–151`

The design classifies a handshake failure as `tls-refused`. That includes failures caused by the runner itself.

Two concrete examples:

- In Go, a TLS client with an empty `ServerName` and normal certificate verification cannot perform the intended no-SNI handshake without additional verification logic.
- A catch-all listener can accept an unknown SNI but present a certificate whose SANs do not include that name. Normal client verification fails even though the proxy selected the correct filter chain.

The same-port control does not eliminate either problem. It can succeed with a different server name.

Consequently, a broken client configuration can produce a passing `tls-refused` case, and the catch-all case can fail despite correct kgateway behaviour.

**Required change:** Define certificate verification independently of SNI selection. For example, authenticate the peer against the generated case certificates while allowing an explicit no-SNI connection. Distinguish peer rejection from local verification errors, timeouts, cancellation and tunnel failures. Require negative tests for each, including an accepted handshake with a certificate-name mismatch.

### 2. P1 · correctness — The timestamp-tie case lacks its required three independent runs

`design.md:216`, `implementation-plan.md:31`, `docs/phases/phase-1/design.md:186,419,490`

Phase 1 requires `tie-namespace-name` to run three times consecutively in CI, with every run passing.

Phase 2 substitutes a different operation: retrying setup when timestamps differ. That operation already exists in `runner/internal/kind/caseenv.go:71–90`. It establishes the timestamp precondition but provides no evidence that kgateway selects the same winner across three successful setups.

Simply emitting three reports would also conflict with the exactly-once coverage rule in `runner/internal/coverage/coverage.go:89–97,155–167` and proposed §4.2.

**Required change:** Define three independent successful case setups and executions, with setup retries inside each execution. Aggregate them into one coverage result per request, retain the individual observations for diagnosis, and fail the case if any execution fails. Specify which execution supplies the published capture.

## P2 — Architecture and requirement gaps

### 3. P2 · architecture — Shard completeness is inferred from reports instead of the configured matrix

`design.md:100–106`, `implementation-plan.md:16–17`

Coverage requires shards `0..n-1`, but the design does not establish that `n` comes from the matrix independently of the reports.

A matrix configured for four shards could receive one report claiming `0/1`. Checking consistency among submitted headers would accept that shard set. Similarly, a report can contain cases assigned to a different shard.

The current coverage implementation tracks expected cells, then counts reported requests. It does not derive the complete expected execution set from the corpus. See `runner/internal/coverage/coverage.go:53–115`.

**Required change:** Have coverage derive expected `(minor, profile, shard, case, request)` membership from the matrix and corpus. Reject incorrect shard counts, misplaced cases, missing applicable cases, unexpected cases and duplicate results. Preserve D-021’s independent digest and pin checks.

This also makes the matrix guard meaningful when a case disappears from both reports and a regenerated `coverage.yaml`.

### 4. P2 · architecture — Release artifact provenance needs an enforceable trust boundary

`design.md:196–198`, `implementation-plan.md:53–54`

D-043 specifies the right source in prose: the successful CI push to `main` for the tagged commit. The acceptance criterion only requires finding a main run by SHA.

The current CI workflow handles both `pull_request` and `push` events (`.github/workflows/ci.yaml:4–8`). A SHA alone does not establish workflow identity, event, repository, branch or the particular run attempt that produced the accepted artifacts.

This matters because the new workflow has `contents: write` and publishes downloaded content as official release assets.

**Required change:** Require all of the following before publishing:

- The exact trusted CI workflow ID or path in this repository.
- `event == push`, `head_branch == main`, exact resolved tag commit and successful conclusion.
- An unambiguous run and artifact set, including handling reruns and expired artifacts.
- A bundle manifest identifying the commit, corpus digest, pins and producing run.
- Read-only artifact retrieval and validation before the narrowly scoped publication step. Downloaded artifacts must remain data throughout.

Add rejection tests for a same-SHA PR run, wrong workflow, wrong branch, incomplete artifact set and stale attempt.

### 5. P2 · correctness — The required PR release dry-run cannot find its own successful main run

`implementation-plan.md:54,60`, `design.md:197,228`

The PR changing the release workflow must pass a dry-run that finds the `main` run by SHA. Ordinarily, its head or synthetic merge commit has never been pushed to `main`.

The two acceptance conditions therefore cannot generally hold together.

Using an existing successful main SHA also leaves the first deployment problem: before 2.4 merges, main CI produces no capture bundle.

**Required change:** Separate the tests:

1. On PRs, test run selection against controlled API responses and package/validate artifacts from the PR’s own unprivileged CI execution.
2. After merge, run the real read-only lookup against the exact successful main run and download its assets.
3. Require that successful rehearsal before tagging.

The PR path should have no release-write permission.

### 6. P2 · architecture — Capture coverage is checked in only one direction

`design.md:177,196`, `implementation-plan.md:50–53`

The coverage job keeps captures of proven cases. The plan requires every existing capture to validate and the archive to exist.

An archive containing only one valid capture could satisfy both checks. A missing request, duplicate capture, or capture belonging to a different patch/profile could survive too.

That defeats the Phase 3 consumer contract. A config viewer cannot distinguish deliberately unsupported input from an accidentally incomplete release.

**Required change:** Derive the exact capture key set from the accepted reports and coverage. Require a bijection between eligible results and manifests, keyed by case, request, exact patch and profile. Validate the referenced files, reject duplicate keys and fail publication on omissions.

### 7. P2 · architecture — Capture joins omit supported evidence classes

`design.md:177–184`, `implementation-plan.md:50`, `docs/phases/phase-1/design.md:229–235,273–277`

The `match` row assumes that a marker was seen and that it identifies a declared rule.

Phase 1 also supports:

- Non-forwarding matches identified by response signatures.
- `unprovable-declared` results where the marker cannot uniquely prove a rule.
- Multiple allowed backend markers.

The proposed join cannot represent these consistently without overstating the evidence or inventing a marker.

**Required change:** Define capture joins by evidence type as well as outcome. Carry the observed signature or marker, candidate entries, declared references and their evidence classes separately. Require a fixture for each supported combination, including an ambiguous marker and a signature-only match.

### 8. P2 · architecture — The snapshot contract permits combining observations that do not describe the same configuration

`design.md:173,188–191`, `implementation-plan.md:49`

The design says the capture uses the gate dump plus the settled snapshot when fingerprints match.

The current fingerprint covers Pod UID, restart count, and selected listener and route versions (`runner/internal/gate/gate.go:145–173`). It does not establish equality of clusters, all listeners, live Kubernetes object status or the complete admin dump.

Additionally, `runGate` currently returns only a fingerprint (`runner/internal/run/engine.go:296–314`), and probe invalidation can discard an entire attempt (`engine.go:259–280`).

**Required change:** Define one authoritative gate snapshot per successful attempt. Bind the dump, server information and object observations to their source and Pod incarnation. Use the settled fingerprint to accept or discard the attempt. If post-settlement information is included, label it separately.

Require a test where an initial passing probe is invalidated and the second gate produces a different dump. Only the final accepted attempt may appear in the bundle.

### 9. P2 · architecture — Redaction and version-interface review are too narrow for a public capture format

`design.md:188–192,233–234`, `implementation-plan.md:51–52`

The design removes `SecretsConfigDump` and inline private keys. It then publishes live objects and retained Envoy configuration.

That is insufficient as a general publication boundary. Credential-bearing values can also occur in typed configuration, headers, annotations and policy fields. The new policy replacement case makes the supported object inventory relevant immediately.

The existing diagnostic path writes a raw dump and live objects (`runner/internal/kind/caseenv.go:571–602`). It is a poor foundation for a public release exporter without an explicit separation.

P-012 also requires reviewing consumed versioned interfaces, including kind lists, credential fields and non-CRD mappings. §10 currently reduces that obligation to admission and CRD differences.

**Required change:** Specify an allow-listed capture projection, an inventory of retained object and Envoy types for the three pins, and handling of unknown credential-bearing structures. Validate the final archive, including `objects.yaml`, with seeded credential fixtures. Keep failure diagnostics outside the public packaging path.

### 10. P2 · correctness — The HTTP implementation step overlooks loader and resource-model changes

`design.md:203,211`, `implementation-plan.md:27–30`

The plan treats the HTTP additions primarily as case authoring.

The current loader has two relevant constraints:

- `resources.go:24–33,207–210` permits a small fixed set of resource kinds. The policy replacement fixture needs its resource shape checked against that allow-list.
- `resources.go:291–296` classifies a rule containing a Service as forwarding before considering delegation. `build.go:628–645` requires delegating rules when validating a declared chain.

Consequently, the mixed-backend case cannot declare its actual delegation link through the current chain validator. Omitting that chain would weaken the evidence for the behaviour the case is intended to document.

**Required change:** Add an explicit fixture feasibility and loader-model step before authoring the full HTTP group. Resolve supported policy kinds, admission, mixed-rule delegation links, marker derivation and chain evidence. Include negative tests preserving the existing validation guarantees.

### 11. P2 · correctness — The schema compatibility claim needs an actual old-loader integration test

`design.md:127,224`, `implementation-plan.md:39`

The additive approach is plausible. The existing schema uses closed enums for scheme and outcome, and `load.go:128–160` handles unknown schema values before semantic building.

However, a simulated `v0.1.0` view of individual unknown fields cannot establish that the released loader reads the complete new corpus. D-023 and D-036 deliberately allow other validation errors to take precedence over a skip.

The real compatibility boundary includes new resource kinds, new HTTP cases, coverage and existing cases alongside the HTTPS additions. A new accepted resource kind used without a new schema field can cause an older loader to reject the whole load.

**Required change:** Run the actual tagged `v0.1.0` loader through `LoadFS` against the proposed Phase 2 corpus. Assert the exact loaded and skipped case sets, preservation of existing cases and absence of unexpected errors. Retain the individual schema fixtures to diagnose failures.

If a newly supported resource kind breaks that test, provide a recognizable additive capability field or a documented schema-version transition.

### 12. P2 · correctness — The minor and profile acceptance criteria contradict selection semantics

`design.md:36,71,75,78,159–165,227`, `implementation-plan.md:20`

There are three inconsistencies:

- Goal 1 says every case runs with `default`, while weighted cases belong to their own profile. The existing engine explicitly skips other profiles (`runner/internal/run/engine.go:93–105`).
- Step 2.1 requires all 14 cases on 2.3 even though `same-port-wildcard-listener` has `min: "2.4"`. Only 13 existing cases apply to 2.3.
- §3.2 says repeating a rule name passes admission only on 2.5. §3.1 says 2.5 adds the uniqueness requirement, implying the opposite direction.

**Required change:** State one invariant across goals, tests, coverage and the plan: every applicable case runs on every pinned minor in its range under its declared profile. Correct the 2.3 count and the rule-name example.

## P3 — Test gaps and unnecessary complexity

### 13. P3 · correctness — HTTPS integration acceptance omits several promised negative checks

`design.md:134,150–153,227`, `implementation-plan.md:38–42`

The design calls for a known-wrong HTTPS case to fail. The implementation plan only requires the positive cases to be green and the five inferred behaviours to be noted in the brief.

The existing runtime control check explicitly handles `OutcomeNoMatch` only (`runner/internal/run/engine.go:225–245`). The loader similarly specializes its control logic (`build.go:703–735`).

Add executable acceptance tests for:

- A failed or unprovable TLS control invalidating `tls-refused`.
- A control using another Gateway on the same numeric port.
- A known-wrong SNI/Host expectation.
- Explicit empty SNI versus omitted SNI.
- A tunnel disconnection after ClientHello.
- Unknown SNI with and without a catch-all listener.

Carry these checks into CI where practical. The initial kind investigation alone does not protect subsequent changes.

### 14. P3 · correctness — The matrix integration work is implicit and misses existing failure paths

`implementation-plan.md:15–19`, `design.md:100,110`

`.github/scripts/matrix-cells.sh:8–14` currently rejects keys other than `minor` and `profile`. The workflow also names both reports and diagnostics by cell, and publishes the unexpanded matrix directly to the runner job.

Adding `shards` therefore requires coordinated changes across validation, expansion, expected coverage arguments, report filenames and diagnostics artifact names.

The current plan tests assignment and coverage but has no end-to-end acceptance criterion for that coordination.

Add a workflow fixture with a multi-shard default cell, an unsharded weighted cell, an empty shard and two failing shard jobs. Verify unique artifacts, exact coverage expectations and admission once per minor. Use an artifact-safe shard identifier because `i/n` contains `/`.

### 15. P3 · architecture — Shard tuning has no measured acceptance criterion

`design.md:98–102`, `implementation-plan.md:73`

The 31-minute estimate treats all 37 cases as belonging to one cell. Three are weighted, and applicability differs by minor. Other runtime costs include installation, timestamp repetitions and potentially uneven FNV assignment.

The existing workflow permits 45 minutes. The proposal targets 30, but increasing the shard count does not guarantee a balanced split or a shorter slowest job.

Keep isolated cases. Before committing to the initial shard counts, measure per-cell elapsed time and the slowest shard including startup and teardown. Define an acceptance threshold and keep `shards: 1` where it meets the target. No more elaborate scheduler is justified yet.

### 16. P3 · correctness — The initial kind investigations cover too few feasibility risks

`implementation-plan.md:7,13,27,38,45–54`

The early checks are useful, particularly for release-specific listener behaviour. They do not cover the riskiest capture assumptions before the exporter is designed.

Add an initial 2.4 feasibility check using one real passing case from each minor. Establish:

- Which dump entries and cluster names support joins, particularly on 2.3 without route source metadata.
- Whether the redacted dump remains usable by a config viewer.
- Whether a replacement, a no-match and an ambiguous match can be represented honestly.
- Whether the generated archive can be read using only its public schema and documented layout.

Sub-phase 2.4 also combines the public capture contract with privileged release automation. Splitting those into separate reviewable PRs would let the capture contract prove itself before publication permissions are introduced.

## P4 — Phase 3 integration risk

### 17. P4 · architecture — Capture identity needs explicit scope and revision semantics

`design.md:190–192,233`

The proposed primary key of case, request, patch and profile is appropriate within a single corpus release. It does not distinguish revisions of the same case across releases.

Also, Envoy-generated names are correctly restricted to a dump, but the join contract does not explicitly scope Kubernetes references or unnamed rule indices. P-011 requires stable logical identities to use scoped names and excludes ordinal positions from durable identity.

Specify that:

- Consumers scope capture keys to a corpus release or digest.
- Kubernetes identities include group, kind, namespace and name.
- Rule indices identify positions within the captured object revision.
- Envoy names and UIDs are local references within the recorded incarnation.

This prevents a Phase 3 viewer from accidentally treating a reordered rule or regenerated proxy entry as a stable cross-release identity.

## D-044 — Record the known kgateway bug

I recommend **accepting D-044**.

It follows D-002 and the existing Phase 1 contract in `docs/phases/phase-1/design.md:406–415,481`. The corpus describes pinned releases. Removing a known discrepancy would give consumers an incomplete account of those releases.

The important distinction is between released behaviour and Gateway API conformance. The case should:

- Identify the upstream issue and affected patches.
- Avoid `gateway-api-core` classification.
- Demonstrate the unexpected winner with unique markers and a control showing the competing child is live.
- Establish that the observed result is repeatable before recording it as a deterministic expectation.
- Change through the existing evidence and changelog process when a fixed patch is pinned.

If the defect produces nondeterministic winners, a single expected winner would be unsound. That would require a separate decision about representability.

## Phase 1 carry-over audit

All eight carry-over items are mentioned in the proposal. Several still lack sufficient acceptance criteria.

| Carry-over | Assessment |
|---|---|
| 2.3 and 2.4 in CI | Covered, subject to findings 3 and 12 |
| HTTPS with SNI and weighted precedence | Covered, subject to findings 1, 12 and 13 |
| Capture bundle for config viewers | Covered in scope, incomplete contract and publication checks |
| Multiple delegation backendRefs | Covered by D-044, pending owner decision |
| Gate-validated serving Pod snapshot | Partially covered, finding 8 |
| Passing requests without markers | Partially covered, finding 7 |
| Matrix coverage for pinned minor/profile combinations | Guards proposed, execution completeness needs finding 3 |
| Allow-listed settings produce valid profile names | Covered by §3.3 and step 2.1 |

## Suggested approval conditions

Before implementation begins, I would resolve the two P1 findings and amend the design around three architectural contracts:

1. **Proof completeness.** Derive expected execution and capture membership independently from the corpus and matrix.
2. **Capture integrity.** Specify the authoritative snapshot, evidence classes, redaction boundary and consumer-visible identities.
3. **Publication provenance.** Bind release assets to the trusted successful main execution, with a working rehearsal before tagging.

The four-stage sequence otherwise makes sense. Keep the early kind checks, add the missing feasibility checks, and separate publication permissions from capture production.

**Review limitations:** This was a read-only document and code review. I did not rerun tests or kind experiments. The author’s green baseline establishes the current implementation's health. It does not exercise the proposed changes. The sandbox blocked the GitHub API source check, and the escalation request failed, so I could not independently verify the upstream fixture or the three-tag source claims. Finding 10 identifies the local loader constraint and leaves the exact upstream policy resource shape for verification. No files were edited.

## Triage
| # | Finding | Dimension | Source | Decision | Note |
|---|---|---|---|---|---|
| 1 | TLS client errors can pass as `tls-refused`; catch-all fails on name check | correctness | reviewer | accept | §5.2: chain-only check, positive refusal proof, `certificate` evidence (D-040) |
| 2 | `tie-namespace-name` lacks its three executions | correctness | reviewer | accept | §9.2 `executions` (D-045) |
| 3 | Shard completeness inferred from reports | architecture | reviewer | accept | §4.2 derives the expected set (D-039) |
| 4 | Release trust boundary not enforceable | architecture | reviewer | accept | §8.1 (D-043) |
| 5 | PR dry-run cannot find a `main` run | correctness | reviewer | accept | §8.2: recorded responses on PRs, rehearsal on `main` |
| 6 | Capture completeness checked one way | architecture | reviewer | accept | §7.5 |
| 7 | Joins omit evidence classes | architecture | reviewer | accept | §7.2 table by evidence |
| 8 | Snapshot may mix observations | architecture | reviewer | accept | §7.1 |
| 9 | Redaction and P-012 inventory too narrow | architecture | reviewer | accept | §7.3 allow-list exporter, inventory per pin |
| 10 | Loader model changes overlooked | correctness | reviewer | accept | §9.1, feasibility first in 2.2 |
| 11 | No real old-loader test | correctness | reviewer | accept | §3.4 `requires` and the `v0.1.0` loader test |
| 12 | Goal, count and rule-name inconsistencies | correctness | reviewer | accept | §2 invariant; 13 cases on 2.3; rule names never repeated |
| 13 | HTTPS negative checks missing from the plan | correctness | reviewer | accept | §10, plan 2.3 |
| 14 | Matrix integration implicit | correctness | reviewer | accept | §4.3, workflow fixture |
| 15 | Shard tuning unmeasured | architecture | reviewer | accept | §4.1 measured target |
| 16 | Feasibility checks too few; publication mixed with capture | correctness | reviewer | accept | plan 2.4 feasibility; 2.5 split off |
| 17 | Capture identity scope | architecture | reviewer | accept | §7.4 |
| — | D-044: record the known bug | architecture | reviewer | accept as recommendation | still the owner's question 1; stability check added |
