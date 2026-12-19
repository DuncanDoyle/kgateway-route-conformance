Cross-model: YES (author: anthropic/claude-opus-5-5, reviewer: openai/gpt-6.3-astra, command: codex)
Scope: design (round 7: the round 6 fixes)
Dimensions: architecture, correctness
Diff: n/a (design review of the revision `fa9f8d2..` the round 6 fixes, on branch `duncandoyle/phase2Design`)
Timing: on time
cli: codex · resolved_model: gpt-6.3-astra · status: ok

# Round 7 design review

**Recommendation: revise before approval.** The round 6 fixes substantially improve the HTTPS design. Five findings are resolved and two are partly resolved. I found **four P2 and two P3 findings** in the revised scope.

## Round 6 disposition

| # | Finding | Dimension | Status | Evidence |
|---|---|---|---|---|
| 1 | Contradictory refusal criteria | correctness | **Partly resolved** | §5.2 delegates counter selection to §5.5 and D-040 is amended. Failure classification still conflicts with §5.5. |
| 2 | Impossible absent-Secret gate on 2.3 | correctness | **Resolved** | `design.md:184,233` explicitly exempts the failed listener and retains the healthy chains. |
| 3 | Implementation selects its own refusal proof | architecture | **Resolved** | `design.md:221–229,364` binds the mechanism to the expectation and adds the wrong-mechanism negative test. |
| 4 | Contradictory `misdirected` certificate and loader rules | correctness | **Resolved** | `design.md:168–172` and `implementation-plan.md:45` cover the outcome, required fields, effective minors and overrides. |
| 5 | Undefined second counter | architecture | **Resolved** | `design.md:223–230` defines conditional evidence and explicitly excludes TCP counter reads for `no-chain`. |
| 6 | Insufficient evidence for the selected 421 chain | architecture | **Partly resolved** | `design.md:211–215,269,336` establishes chain selection and certificate identity. The virtual-host proof still permits a different 421 configuration. |
| 7 | Asymmetric pin migration acceptance | correctness | **Resolved** | `implementation-plan.md:13` and `design.md:364` require both patches to pass before dropping v2.5.2. |

## P2 findings

### 1. P2 · architecture — The 421 proof does not establish hostname isolation at the required specificity

[design.md:79–80](docs/phases/phase-2/design.md#L79), [design.md:211–215](docs/phases/phase-2/design.md#L211), [design.md:336](docs/phases/phase-2/design.md#L336)

The source-derived contract describes a separate 421 virtual host for each more specific listener hostname. The proof requires only that the selected virtual host return an empty 421.

Consider a regression that installs a broader wildcard 421 virtual host instead of the exact `b.example.com` rejection on the hostname-less chain. The no-SNI probe for `b.example.com` can still satisfy all three proof steps. A control on an unrelated hostname can also pass. Other hosts covered by that wildcard would now be incorrectly rejected.

This matters to the capture consumer as well. The published capture could certify a configuration that implements broader isolation than the case describes.

Require the selected 421 virtual host to contain the expected ownership domain derived from the more specific listener. Add a negative fixture with the correct chain, certificate and response but an incorrectly broad rejection domain.

### 2. P2 · correctness — Refusal evidence has conflicting failure classifications

[design.md:183–184](docs/phases/phase-2/design.md#L183), [design.md:225–230](docs/phases/phase-2/design.md#L225), [decisions.md:278](docs/decisions.md#L278)

§5.2 and D-040 classify everything outside the required refusal proof as `setup-failed`. §5.5 explicitly classifies a configuration that contradicts the expected mechanism as `fail`.

The new negative case exposes the conflict directly. A request expects `reject-chain`, the dump contains no reject chain, and the listener counter rises. The configuration is wrong under §5.5, while the required proof is absent under D-040.

There is also a sequencing problem. The gate waits for the required reject chain, so the negative case may terminate at the gate before observing the counter increase described in §10.

Define precedence between configuration mismatch, convergence timeout, transport failure and counter mismatch. Specify which layer exercises the negative counter fixture. The distinction affects whether CI reports a kgateway regression or a failed test setup.

### 3. P2 · correctness — The loader does not forbid `refusal` on other outcomes

[design.md:158](docs/phases/phase-2/design.md#L158), [design.md:165–172](docs/phases/phase-2/design.md#L165), [implementation-plan.md:44–45](docs/phases/phase-2/implementation-plan.md#L44)

The new field is required with `tls-refused`. The loader rules do not state the converse.

For example, the following expectation is not explicitly rejected on 2.5.

```yaml
outcome: misdirected
listener: wildcard
certificate:
  namespace: example
  name: wildcard-cert
refusal: reject-chain
```

It claims both a completed TLS handshake with an HTTP response and a refusal before ServerHello. The current plan tests a missing discriminator but omits an extraneous one.

Require `refusal` if and only if the effective outcome is `tls-refused`. Include a negative fixture for another outcome and an override that introduces the contradiction.

### 4. P2 · correctness — The multiple-delegates acceptance step still depends on a closed owner question

[implementation-plan.md:29–34](docs/phases/phase-2/implementation-plan.md#L29), [design.md:332](docs/phases/phase-2/design.md#L332), [design.md:374–376](docs/phases/phase-2/design.md#L374), [decisions.md:300](docs/decisions.md#L300)

D-044 resolves the owner decision. The design specifies the fixed winner, the minimum minor and the condition for returning to the owner.

The implementation plan still makes completion depend on “the owner's answer to open question 1”. The design now contains no open questions.

Replace that completion criterion with the decided range, fixed winner, explanatory note and successful stability check on both patches. Preserve escalation only for the failed feasibility check described in §9.

## P3 findings

### 5. P3 · correctness — The negative HTTPS acceptance criteria are not scoped to applicable configurations

[design.md:194–198](docs/phases/phase-2/design.md#L194), [design.md:335](docs/phases/phase-2/design.md#L335), [design.md:364](docs/phases/phase-2/design.md#L364), [implementation-plan.md:47](docs/phases/phase-2/implementation-plan.md#L47)

§10 says an unknown SNI is `tls-refused`, never `no-listener`. §5.3 and §9 correctly require a successful handshake when a hostname-less listener exists.

The plan also requires the negative kind cases to be green on every minor, although the reject-chain and 421 expectations are loader errors on 2.3.

Qualify the unknown-SNI assertion with the absence of a catch-all listener. Specify that rejection-mechanism and 421 runner negatives execute on 2.4 and 2.5, while 2.3 exercises loader rejection and the positive fallback overrides.

### 6. P3 · correctness — The roadmap still promises coverage on the superseded patches

[roadmap.md:23](docs/roadmap.md#L23), [design.md:59](docs/phases/phase-2/design.md#L59), [decisions.md:315](docs/decisions.md#L315)

The roadmap is outside the requested diff, but its active Phase 2 scope still promises CI coverage on v2.4.8 and v2.5.2. D-046 explicitly removes verified coverage for those patches from `v0.2.0`.

Update the Phase 2 roadmap pins alongside the decision. Historical Phase 1 references should remain unchanged.

## Other conclusions

- **D-044 is coherent.** Excluding 2.3 from the multiple-delegates case while retaining genuine per-minor HTTPS differences follows the distinction between released bug fixes and version-specific behaviour.
- **The pin migration is internally consistent in the changed design and plan.** Remaining old-pin references there describe historical evidence, comparisons or migration steps.
- **The refusal architecture is substantially improved.** An expectation-selected mechanism, dump-derived stat prefix and mechanism-specific counter evidence address the principal round 6 concern about a regression selecting its own proof.
- **Runtime feasibility remains unverified.** The proposed kind checks are appropriate for the inferred listener status, TLS closure and Envoy counter behaviour.

This was a read-only review of `fa9f8d2..HEAD`. I used the supplied upstream source observations as factual inputs. I did not independently verify the upstream tags, edit files, build anything or run tests. The author's reported green checks cover unchanged code and do not establish the proposed HTTPS behaviour.
## Triage

| # | Finding | Dimension | Source | Decision | Note |
|---|---|---|---|---|---|
| 1 | The 421 proof allows a broader rejection domain | architecture | reviewer | accept | §5.4 part 3: the 421 virtual host's domains are exactly the owning listener's hostname, derived from the case's Gateway; negative test with a broader domain |
| 2 | Refusal failures classified two ways; the gate would stop the negative case | correctness | reviewer | accept | §5.5 classification order (gate, snapshot check, transport, ServerHello, counters); the gate no longer waits for reject chains; D-040 points to §5.5 |
| 3 | `refusal` not forbidden on other outcomes | correctness | reviewer | accept | §5.1: `refusal` only with `tls-refused`; plan fixtures include an override |
| 4 | Plan still waits on the closed owner question | correctness | reviewer | accept | Plan 2.2 row: D-044's range, winner and note; owner only if feasibility fails |
| 5 | HTTPS negatives not scoped per minor | correctness | reviewer | accept | §10 and plan 2.3: 421 and reject-chain negatives on 2.4 and 2.5; unknown-SNI rule only without a hostname-less listener |
| 6 | Roadmap still names v2.4.8 and v2.5.2 | correctness | reviewer | accept | Roadmap Phase 2 now names v2.4.9 and v2.5.3 (D-046) |
