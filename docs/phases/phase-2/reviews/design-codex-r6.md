Cross-model: YES (author: anthropic/claude-opus-5-5, reviewer: openai/gpt-6.3-astra, command: codex)
Scope: design (round 6: the pin move to v2.4.9 and v2.5.3, D-044, D-046)
Dimensions: architecture, correctness
Diff: n/a (design review of the revision `7a86d06..d3eb47f`)
Timing: on time
cli: codex · resolved_model: gpt-6.3-astra · status: ok

## Round 6 review

**Recommendation: revise before approval.** The pin move and D-044 are coherent. The main blockers are in the new HTTPS proof and convergence requirements.

I found **2 P1, 4 P2 and 1 P3** findings in the HEAD change.

### P1 — Bugs or unreachable requirements

**1. P1 · correctness — The existing refusal criterion rejects every successful reject-chain proof.**  
[design.md:178](docs/phases/phase-2/design.md#L178), [design.md:214](docs/phases/phase-2/design.md#L214), [decisions.md:278](docs/decisions.md#L278)

§5.2 and D-040 require `no_filter_chain_match` to rise by exactly one and classify a close without that increase as `setup-failed`. The new §5.5 requires that same counter to remain unchanged for a reject chain.

A correct `https-reject-chain` execution cannot satisfy both requirements. Plan 2.3 also directs the runner implementer to §5.2.

Make §5.5 the single definition of proxy-side refusal evidence. Retain the common client-side and transport failure requirements in §5.2, and explicitly amend D-040.

**2. P1 · correctness — The convergence gate requires a filter chain that cannot exist on 2.3.**  
[design.md:179](docs/phases/phase-2/design.md#L179), [design.md:218](docs/phases/phase-2/design.md#L218), [design.md:322](docs/phases/phase-2/design.md#L322)

§5.2 requires every HTTPS listener's chain in the dump with its `server_names`. The new exception says the gate does not wait for the missing-Secret listener to be programmed. That removes a status requirement but leaves the filter-chain requirement intact.

On 2.3 the missing-Secret listener has neither a serving chain nor a reject chain. The wildcard fallback that the case must prove therefore cannot get through the stated gate.

Define the expected active configuration for an absent Secret per minor. Require the healthy wildcard chain on all three pins, and the exact-SNI reject chain only where supported. Explicitly exempt the failed listener from the ordinary serving-chain requirement.

### P2 — Architecture and requirement gaps

**3. P2 · architecture — The refusal mechanism is inferred from the implementation under test, allowing a regression to select its own proof.**  
[design.md:216](docs/phases/phase-2/design.md#L216), [design.md:322](docs/phases/phase-2/design.md#L322), [design.md:349](docs/phases/phase-2/design.md#L349)

§5.5 selects the proof by inspecting whether a reject chain exists in the dump. §9 specifically requires `https-reject-chain` to exercise proof 2. The expectation carries only `tls-refused`.

If the expected reject chain disappears and the proxy instead refuses because no chain matches, the generic classifier can select proof 1 and accept that result. The ordinary wildcard control establishes that the listener serves its control request, but does not independently establish the required rejection mechanism.

The negative test for the wrong counter covers inconsistent observations against a given dump. It does not cover a consistently wrong dump and counter pair.

Bind the required mechanism independently of the observed dump, either through the fixture's gate requirements or an explicit expectation discriminator. Add a negative fixture where the required reject chain is missing and proof 1 succeeds.

**4. P2 · correctness — `misdirected` has contradictory certificate rules and incomplete loader acceptance criteria.**  
[design.md:165](docs/phases/phase-2/design.md#L165), [design.md:205](docs/phases/phase-2/design.md#L205), [implementation-plan.md:45](docs/phases/phase-2/implementation-plan.md#L45)

§5.1 permits `certificate` only on `match`, `no-match` and `replaced`. §5.4 explicitly permits it on `misdirected`. The implementation plan limits its loader checks to §5.1.

The new outcome also needs executable checks for HTTPS-only use, effective minor eligibility, and forbidden routing fields including `chain`. Otherwise an HTTP request or an effective 2.3 expectation can state a result that §5.4 says is impossible.

Consolidate these rules in §5.1 and require positive and negative loader fixtures, including an override that introduces an invalid expectation on a single minor.

**5. P2 · architecture — The second-counter invariant assumes a counter with no defined identity.**  
[design.md:216](docs/phases/phase-2/design.md#L216), [design.md:253](docs/phases/phase-2/design.md#L253), [implementation-plan.md:43](docs/phases/phase-2/implementation-plan.md#L43)

The design derives the TCP counter prefix from the matching reject chain. In the no-chain case there is no matching reject chain from which to derive that prefix. On 2.3 there are no reject chains at all.

Nevertheless, §5.5 requires the other counter to remain unchanged, §7 requires both counters' before/after values, and plan 2.3 requires both checks.

Define evidence conditionally. For proof 1, record the listener counter and the absence of a matching reject chain. For proof 2, record both counters derived from the active configuration. If broader TCP counter monitoring is necessary, specify its scope and how absent statistics are represented.

**6. P2 · architecture — The 421 proof and capture require chain selection that the capture model cannot always establish.**  
[design.md:204](docs/phases/phase-2/design.md#L204), [design.md:254](docs/phases/phase-2/design.md#L254), [design.md:256](docs/phases/phase-2/design.md#L256), [design.md:321](docs/phases/phase-2/design.md#L321)

The proof requires the 421 virtual host in the chain selected by SNI. The capture promises the chain that answered, while its general HTTPS rule describes candidate chains as declared and permits ambiguous candidates. Certificate assertions remain optional.

This matters directly to the new fixture. The wildcard and hostname-less chains can both contain a 421 virtual host for the same exact hostname. A 421 response and the existence of the expected virtual host alone cannot distinguish which of those chains answered.

Require distinct certificates and explicit certificate expectations for both misdirected probes. Define the active filter-chain selection and virtual-host lookup used for the proof, including wildcard specificity and absent SNI. Require a negative test where the correct 421 exists on another chain.

### P3 — Test gap

**7. P3 · correctness — The pin migration acceptance step does not enforce the same ordering for both minors.**  
[implementation-plan.md:13](docs/phases/phase-2/implementation-plan.md#L13), [implementation-plan.md:21](docs/phases/phase-2/implementation-plan.md#L21), [design.md:349](docs/phases/phase-2/design.md#L349)

Design §10 requires all 14 Phase 1 cases to pass on both new pins before the old pins are dropped. The dedicated migration step requires this only for v2.5.3. The later 2.4 step permits overrides, without the same migration ordering or owner escalation.

Make the migration acceptance criterion symmetric across both patches. Include the existing `runner/versions/2.5.yaml` patch and chart updates explicitly alongside the two new runner files.

### Scope and verification

- I found no unintended stale old-pin references in the changed design and plan. The remaining references describe historical evidence, comparisons or the migration.
- D-044's exclusion of 2.3 from the multiple-delegates case is consistent with the decision and the case's stated range.
- I treated the supplied kgateway source observations as factual inputs. I did not independently verify them against the upstream tags.
- This was a read-only design review. No files were edited, and no builds or tests were run. The author's reported green checks cover unchanged code and do not resolve the design findings above.
## Triage

| # | Finding | Dimension | Source | Decision | Note |
|---|---|---|---|---|---|
| 1 | §5.2 still requires `no_filter_chain_match` for every refusal | correctness | reviewer | accept | §5.2 keeps the client-side facts and points to §5.5 as the only proof definition; D-040 amended by D-046 |
| 2 | Gate requires a chain for the absent-Secret listener, impossible on 2.3 | correctness | reviewer | accept | §5.2 and §5.5: that listener is exempt; the reject chain is required only where an expectation states `refusal: reject-chain` |
| 3 | The runner picks the refusal proof from the dump, so a regression can pass | architecture | reviewer | accept | §5.5: required `refusal` field (`no-chain`, `reject-chain`); a dump that does not match it is `fail`; negative test added |
| 4 | `misdirected` certificate rule contradicts §5.1; loader checks incomplete | correctness | reviewer | accept | §5.1 holds all rules, incl. HTTPS only, required `listener` and `certificate`, no `chain`, 2.4+ only; plan lists positive and negative fixtures |
| 5 | The second counter has no identity for `no-chain` | architecture | reviewer | accept | §5.5 table: evidence per `refusal`; `no-chain` reads no TCP counter |
| 6 | The 421 proof cannot tell which chain answered | architecture | reviewer | accept | §5.4: Envoy's chain selection, a required unique certificate, and the virtual-host lookup; negative test with the 421 only on another chain; capture rows updated |
| 7 | Pin move acceptance only for v2.5.3 | correctness | reviewer | accept | Plan 2.1: `2.5.yaml` moves (patch and chart), `2.4.yaml` starts at v2.4.9, both checked before v2.5.2 is dropped; design §10 matches |
