# Agent planning quality verification plan

Working branch `fix/agent-planning-eval`, based on `32bbaad`. The baseline is the retained [development run](../../../tests/evaluation/README.md#development-run). Acceptance criteria come from the [Proposal](../../PROPOSAL.md), [PRD](../../PRD.md), and [test strategy](../../blueprint/test-strategy.md).

## Phase 0 — Reproduce the baseline

- [x] Replay the original tool log and plans with the published scorer. Reproduced 1/12 plans, 11 missing plans, 29/54 structurally correct calls, and p90 of 67.736 s calculated from the only exported plan.
- [x] Validate the original dev data and run the scorer's one-request example offline. Both passed.
- [x] Identify the retained model, revision, and schema provenance. The retained run used Gemini 3.5 Flash-Lite at `8c481e4`. The requested live qualification uses the configured Gemini 3.8 Flash via ckey.vn.
- [x] Confirm that the product and evaluation runner compose the same planning stages and share the tool gateway, cost calculation, and validation.
- [x] Reproduce the Windows `cmd/eval` failure in the path-leak assertion after the runner had produced its expected outcome. Replace its dependency on ancestor path resolution with a private fixture-directory name checked in stdout, stderr, and every export. The check covers case changes and JSON-escaped separators.
- [x] Reproduce the Windows input-snapshot failure in `internal/evaluation`. Directory entries can report stale modification times immediately after copying fixtures. Read current metadata with `os.Lstat` and preserve the content and timestamp checks.
- [x] Run the full backend unit suite natively on Windows and vet both evaluation packages. Cross-compile the CLI and both evaluation test binaries for macOS arm64 and amd64.
- [x] Replay all three drafts retained as `validate_plan` arguments through the backend validator and the unchanged scorer. The first `d05` draft spent 690,000 VND against a 600,000 VND cap and left 13 minutes for a 14-minute leg. Its second draft passed. The `d12` draft spent 80,000 VND and allocated zero minutes for the 13-minute first leg from the starting point. These are draft-rule results. The retained run provides no timing breakdown or provider response for the attempted `d12` repair.
- [x] Create the local branch.

### Failure order and confidence

1. **Proposal output.** Seven requests ended with `invalidModelOutput` after proposal tools. The same code covers an unusable assistant message, output schema failure, and failed proposal checks such as insufficient candidates, invalid day frames, and ungrounded rationales. Some cases are single-traveler requests, so group output size alone cannot explain the cluster. Reproduce each of these branches with a fake provider and add safe diagnostics before changing validation thresholds. Each proposal can request up to 240 score/rationale pairs at the supported group limit, which makes output size a separate boundary to exercise.
2. **Provider transport and response contract.** Four requests reported `providerUnavailable`. The adapter uses that code for several transport failures, unclassified HTTP responses, and a successful HTTP response without a usable choices envelope. Test these and normal tool continuations against synthetic Chat Completions responses. Preserve the distinction between a transport error, quota, spend cap, invalid output, and the run limit. Confirm gateway-specific behavior with the first authorized single-request run.
3. **Tool argument contract.** All 25 structurally invalid calls used declared, backend-accepted batch fields. The prompts encouraged batching. Align the shared model-facing schema and workflow with the scorer because a prompt-only change would still advertise the invalid shapes. Treat this as a distinct failure from the seven proposal output errors.
4. **Generation feasibility and latency.** The retained drafts identify budget and directed travel misses. Both travel requests included the origin and all visited places, so the requested lookup coverage alone was insufficient to produce feasible stop times. Both runs also asked for overlapping menus in proposal and generation. `d05` finished after a checked repair at 67.736 s. The retained data lacks per-turn timing, so measure proposal, generation, mandatory checks, and repairs individually before assigning latency to a specific operation.

## Phase 1 — Refactor the shared planning path

- [ ] Carry one canonical model-facing tool contract through declarations, argument validation, handlers, and docs. Prefer the published singular forms for profile, menu, directed travel, and weather. Keep the original scorer, dataset, cases, and retained logs byte for byte.
- [ ] Establish the call allocation before implementing the schema change. A normal draft consumes two mandatory checks. Two checked repairs consume four more and leave six of twelve calls for other work if all checks run. A group of twenty alone exceeds the total if it needs twenty model-issued profile calls.
- [ ] Specify a feasible call allocation for an individual, a multi-day group, and a group of twenty, including first-leg travel, weather, and at least one checked repair. Use stage-to-stage reuse of validated tool results where their scope and evidence versions still apply. A literal single-result implementation cannot fetch each of twenty member profiles within twelve attempts. Establish any required revision to the tool result semantics before implementation, checking the seven approved capabilities, FR-06, CON-01, and the limit accounting. Keep tool-derived facts within the gateway and log every actual attempt once with its original arguments.
- [ ] Derive trip eligibility from actual day-window and opening-period overlap with the pinned calendar, including overnight periods. Today a search with no date can include places closed on the trip dates, while a search at the start hour can exclude places that open later in the trip window. Use the same eligibility and authorized evidence for search, proposal verification, and the candidate-shortfall decision.
- [ ] Reduce repeated model round trips and input payloads. Scope the proposal to relevant checked candidates, keep per-member scores and grounded rationales, and give generation sufficient checked timing, options, directed routes, and forecast facts to form a feasible itinerary. Include the effective lowest group cap as a non-identifying constraint where applicable. Cover origin-to-first-stop travel for each day, later directed legs, stop coverage on all requested dates, and explicit checked options. Keep exact prices and Save validation authoritative in the backend.
- [ ] Preserve explicit confirmation in the product, the confirmed pins and removals through generation and repairs, cumulative dispatch accounting, applicable evidence across resumption, and the best available draft with a warning on limit exits. Require a valid schedule at Save.

### Debug diagnostics, before the first paid run

- [ ] Add diagnostics and synthetic failure tests before changing the model prompts or decoder behavior. Use shared events for the provider adapter and planning stages, correlated by run ID, stage and turn or repair number. Restrict failure detail to categorized HTTP or transport outcomes, categorized finish reasons, allowlisted schema rule identifiers and field paths, proposal and validation codes, counts, durations, remaining allowance, and provider-reported usage when available. Treat unknown JSON keys, tool names, and provider strings as untrusted.
- [ ] Enable detailed product logs only in explicit debug mode. Use local opt-in diagnostics in the evaluation CLI. Use the same underlying events for both entry points. Keep existing sanitized operational telemetry in release for NFR-06 and NFR-07, and keep public HTTP response schemas and the published scorer inputs intact.
- [ ] Verify the debug and release paths with a fake provider that echoes sentinel sensitive strings in the error body, headers, URL, arguments, and JSON keys. Keep credentials, raw requests and responses, prompts, rationale text, member data, and local paths out of diagnostic events in both modes. Keep CLI evaluation artifacts local in the ignored run directory. The published tool log still records actual arguments for the scorer.

## Phase 2 — Verify offline, then add single-request evaluation

- [ ] Run formatting, vet, backend tests, contract/schema drift checks, and disposable PostgreSQL integration checks for planning. Fix regressions before contacting the model.
- [ ] Run both evaluation test suites natively on Windows and macOS after the planning changes. Record cross-compilation separately from native execution.
- [ ] Add focused regressions for closed and overnight windows, low budgets, group caps, big groups, rainy hours, untrusted text, malformed provider responses, confirmation and selection, all three limits, and CLI/application parity. Replay the retained dev run and the scorer's positive and negative fixtures offline.
- [ ] Use the reproduced budget and travel misses in `d05` and `d12` to verify that repairs get usable constraints and rule codes after the refactor. Use synthetic proposal failures to prove the new evidence identifies the stage and reason before a paid run.
- [ ] After the backend refactor, wire a documented helper that selects one exact request ID from a JSONL file into a fresh ignored output directory. Reuse the current Go runner and invoke the published scorer on that same one-row file. Reject a missing or duplicate ID before starting a model run. Retain manifest, tool log, restricted evidence, and scorer report per invocation.
- [ ] Test the helper with fake or offline inputs, including failure, an absent plan, unexpected extra requests, and propagation of the scorer verdict. A successful runner exit alone does not establish a passing plan.

## Phase 3 — Qualify one live request at a time

- [ ] Verify the selected deployment profile and safe run metadata locally. Use the configured model and gateway. One request here means one planning journey from proposal through confirmation and generation. Its internal model turns and any repairs remain accounted for.
- [ ] Start with one individual case, such as `d01`. Require a completed run with a valid plan, zero violations and overspend, at least 80% structurally correct tool calls, fewer than 60 seconds active time, at most 12 calls, and at most two repair rounds. Use the manifest and restricted evidence to verify the counters, including the hard 90-second ceiling.
- [ ] After a failure, inspect the single-run evidence, reproduce the contributing behavior offline, fix it, run relevant tests, and run one case again. Record the revision/profile, outcome, timing, call and repair counts, and available usage or cost for each attempt.
- [ ] Once an attempt passes, run another four to five single requests sequentially on the same revision/profile. Repeat the anchor and cover a low-cap group such as `d08`, a multi-day trip such as `d04` or `d10`, and an origin-leg or repair case such as `d12` or `d05`. Restart the qualifying streak after a material change. Investigate intermittent failures before launching a batch.

## Phase 4 — Run the published development set

- [ ] After the single-request gate passes, run all 12 original requests once and score them with the unchanged published scorer. Require all 12 to complete and be valid, zero overspend, aggregate structure at least 80%, p90 below 60 seconds, and per-run ceilings of 12 attempted calls, 90 seconds, and two repairs.
- [ ] Report timed and failed requests from the manifest alongside the scorer's latency, which is calculated from exported plans. Preserve the complete evidence for each attempt.
- [ ] On any batch failure, identify the failing request, go back to the offline checks and sequential qualification, then rerun the full set after that gate passes.
- [ ] Once the development set passes, qualify the same version on the same inputs for the three-run PRD comparison within the approved paid-run scope. Track the project-owned and held-out evaluations as release evidence per the test strategy.

## Phase 5 — Measure time to valid Save

- [ ] Use the same ten requests in Agent Mode and Manual Mode, alternating mode order. Collect request-open and valid-Save events, including user interaction, edits, and intermediate violations.
- [ ] Compute the median of the ten per-request Agent-to-Manual time ratios and require at most 0.5. Retain paired timings as evidence. The scorer's active processing time measures a different interval.
