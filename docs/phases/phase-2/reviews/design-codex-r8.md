Cross-model: YES (author: anthropic/claude-opus-5-5, reviewer: openai/gpt-6.3-astra, command: codex)
Scope: design (round 8: the round 6 and 7 fixes)
Dimensions: architecture, correctness
Diff: n/a (design review of `fa9f8d2..c338a92`)
Timing: on time
cli: codex · resolved_model: gpt-6.3-astra · status: ok

# Round 8 design review

**Recommendation: revise before approval.** The pin move and D-044 are coherent. The remaining issues concern refusal evidence, capture completeness and the feasibility of the negative HTTPS tests.

I found **three P2 and two P3 findings**. No P1 findings.

## P2 findings

### 1. P2 · architecture — The refusal classifier requires evidence the runner deliberately does not collect

[design.md:225–238](docs/phases/phase-2/design.md#L225)

Classification step 6 says that movement of the counter used by the other refusal mechanism is `fail`. The same section explicitly prohibits reading a TCP counter for `no-chain`, because there is no reject chain from which to derive its identity.

Consequently, step 6 is implementable for `reject-chain`, but not for `no-chain`. The recorded-counter test required by §5.5 could also exercise a combination of observations that the real runner cannot produce.

Make step 6 conditional on `refusal: reject-chain`. For `no-chain`, classify the absence of the required listener-counter increase using step 7. The snapshot check already handles the presence of an unexpected matching chain.

This is a remaining inconsistency in the round 7 classification fix.

### 2. P2 · architecture — The capture allow-list does not guarantee preservation of the reject-chain proof

[design.md:226–228](docs/phases/phase-2/design.md#L226), [design.md:276–279](docs/phases/phase-2/design.md#L276), [design.md:287–292](docs/phases/phase-2/design.md#L287)

The reject-chain proof depends on the TCP proxy configuration, its cluster target and its stat prefix. The capture contract promises the reject chain and its counter evidence.

The exporter, however, replaces unlisted extension configurations with a redacted stub. The specified allow-list examples cover HTTP and TLS extensions, and the acceptance criteria do not require preserving the TCP proxy fields needed by this new proof.

An exporter could satisfy the existing redaction tests while publishing a capture from which a consumer cannot establish why the chain rejects or associate its counter with the chain. This directly affects the roadmap's config-viewer use case.

Require the sanitized capture to preserve the TCP proxy extension's relevant fields, including its cluster and `stat_prefix`, and the evidence that the target cluster is absent. Add a capture round-trip fixture for both prefix forms.

### 3. P2 · correctness — The tunnel-loss acceptance criterion assumes the proxy never received the ClientHello

[implementation-plan.md:43](docs/phases/phase-2/implementation-plan.md#L43), [design.md:183](docs/phases/phase-2/design.md#L183), [design.md:229–236](docs/phases/phase-2/design.md#L229)

Plan 2.3 requires that neither counter move for a tunnel loss.

A tunnel can fail after Envoy receives and processes the ClientHello. Envoy can legitimately increment the appropriate refusal counter before the client observes the tunnel failure.

The classification order correctly gives a tunnel error precedence over counter evidence. The feasibility check imposes a stronger property that the runner cannot guarantee. A correct implementation could therefore trigger the plan's requirement to change the design.

Separate the acceptance criteria into two cases:

- A tunnel failure before delivery produces no attributable counter increase.
- A known tunnel failure after delivery is `setup-failed`, even when the expected counter increases.

The second case can use recorded observations to avoid requiring deterministic network-failure timing on kind.

## P3 findings

### 4. P3 · correctness — The 421 negative kind tests lack a way to exercise the intended proof failures

[design.md:211–215](docs/phases/phase-2/design.md#L211), [design.md:372](docs/phases/phase-2/design.md#L372), [implementation-plan.md:47](docs/phases/phase-2/implementation-plan.md#L47)

The design now requires negative kind cases with a 421 virtual host present only on another chain, and with an incorrectly broad rejection domain.

Ordinary Gateway fixtures on the fixed pins should produce the correct ownership configuration. Changing an expectation alone does not establish that the runner rejects the particular malformed configuration while the certificate and 421 response remain correct.

The plan leaves the construction of these negative cases unspecified. A test could fail on certificate identity or HTTP status before reaching the domain check and still appear to meet the acceptance criterion.

Specify recorded or deliberately mutated snapshots for these two proof-level negatives, with all preceding checks passing. Keep the genuine 421 and certificate-selection checks on kind. If malformed live configurations are required, specify how they are produced.

### 5. P3 · correctness — The schema acceptance list omits the new refusal discriminator

[implementation-plan.md:44–45](docs/phases/phase-2/implementation-plan.md#L44), [design.md:158](docs/phases/phase-2/design.md#L158), [design.md:169–172](docs/phases/phase-2/design.md#L169)

The schema row explicitly enumerates the HTTPS additions but omits `refusal`. The next row covers its loader validation.

This permits the schema work to be considered complete without testing that valid refusal expectations can be represented in the published schema. Non-Go consumers depend on that schema independently of the Go loader.

Add `refusal` to the schema row, with both accepted enum values and tests for an invalid value, a missing discriminator and a discriminator on another outcome.

## Round 6 disposition

| # | Finding | Dimension | Status | Evidence |
|---|---|---|---|---|
| 1 | Contradictory refusal criteria | correctness | **Resolved** | §5.2 delegates proxy evidence to §5.5. D-040 is amended. |
| 2 | Impossible absent-Secret gate on 2.3 | correctness | **Resolved** | §5.2 and §5.5 exempt the failed listener while retaining healthy chains. |
| 3 | Implementation selects its own refusal proof | architecture | **Resolved** | Required `refusal` discriminator and snapshot check before probing. |
| 4 | Contradictory `misdirected` certificate and loader rules | correctness | **Resolved** | §5.1 covers required evidence, forbidden fields, effective minors and overrides. |
| 5 | Undefined second counter | architecture | **Resolved** | The evidence table defines conditional reads. The subsequent classification rule needs the qualification in finding 1 above. |
| 6 | Insufficient evidence for selected 421 chain | architecture | **Resolved** | §5.4 establishes chain selection, certificate identity and the ownership domain. |
| 7 | Asymmetric pin migration acceptance | correctness | **Resolved** | Plan 2.1 and §10 require both replacement patches to pass before dropping v2.5.2. |

## Round 7 disposition

| # | Finding | Dimension | Status | Evidence |
|---|---|---|---|---|
| 1 | Broader 421 rejection domain can pass | architecture | **Resolved** | §5.4 part 3 derives the exact ownership domain from the Gateway. Negative-test feasibility remains finding 4 above. |
| 2 | Conflicting refusal classifications | correctness | **Partly resolved** | Gate and snapshot precedence are explicit, and D-040 delegates classification. Step 6 still assumes unavailable evidence. |
| 3 | Extraneous `refusal` accepted | correctness | **Resolved** | §5.1 explicitly forbids it on other outcomes. Plan 2.3 includes an override fixture. |
| 4 | Closed owner question blocks completion | correctness | **Resolved** | Plan 2.2 specifies the decided range, winner, note and five-run stability check. |
| 5 | HTTPS negatives incorrectly scoped | correctness | **Resolved** | §10 and plan 2.3 distinguish applicable minors and qualify unknown-SNI refusal. |
| 6 | Roadmap promises old patches | correctness | **Resolved** | `docs/roadmap.md:23` names v2.4.9 and v2.5.3. |

## Other conclusions

- **Pin consistency:** I found no unintended active references to v2.4.8 or v2.5.2 in the reviewed design and plan. Remaining references describe historical evidence, comparisons, migration or consumer impact.
- **D-044:** The multiple-delegates case consistently excludes 2.3 and expects the fixed winner on both replacement pins.
- **Proof architecture:** Selecting the refusal mechanism from the expectation and deriving its counter identity from the accepted configuration is sound. The remaining classifier issue can be addressed without adding another mechanism or counter.
- **Runtime feasibility:** The proposed kind checks remain necessary for listener status, TLS closure, counter behaviour and the per-minor routing table.

This was a read-only review of the requested range and supporting documents. I used the supplied upstream source observations as factual inputs. I did not independently verify the upstream tags, edit files, build or run tests. The author's reported green checks cover unchanged code and do not establish the proposed HTTPS behaviour.
## Triage

| # | Finding | Dimension | Source | Decision | Note |
|---|---|---|---|---|---|
| 1 | Classification step 6 needs a TCP counter that `no-chain` never reads | architecture | reviewer | accept | §5.5 step 6 applies to `reject-chain` only; `no-chain` falls to step 7 |
| 2 | The capture allow-list could drop the reject-chain proof | architecture | reviewer | accept | §7.3: the TCP proxy is an allowed extension, keeping `stat_prefix` and `cluster`; round-trip fixture for both prefix forms |
| 3 | The plan demands no counter change for any tunnel loss | correctness | reviewer | accept | §5.5: a tunnel error wins over counters; plan 2.3 checks only loss before delivery on kind, loss after delivery as a recorded test |
| 4 | The 421 negatives cannot be built on kind | correctness | reviewer | accept | §5.4 and §10: recorded and changed snapshots with every earlier check passing; kind runs the positive 421 cases |
| 5 | Schema row omits `refusal` | correctness | reviewer | accept | Plan 2.3 schema row adds `refusal` with its negative tests |
