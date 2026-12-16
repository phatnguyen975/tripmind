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

- [x] Adopt the published singular forms for profile, menu, directed travel, and weather in the model declaration and gateway. Preserve the original scorer, dataset, cases, and retained logs.
- [x] Allocate three proposal tools, three generation tools, and two mandatory checks. One scoped profile call covers the selected party, including a group of twenty. Each of two checked repairs can use two further calls when earlier results suffice. This is an allocation within the existing ceiling, and actual calls remain recorded one-to-one.
- [x] Apply the approved scoped-result contract through the shared product and evaluation gateway. The single argument anchors a checked result scoped to the selected party, searched or confirmed candidates, or trip dates.
- [x] Carry checked proposal menus in the persisted proposal and supply only menus for confirmed candidates during generation. A generation menu call remains available when evidence is missing. Repairs reuse applicable reads within a claim and can rebuild forecasts or routes after resumption under the same limits.
- [x] Use trip-window and opening-period overlap with the pinned calendar for search eligibility, proposal confirmation and shortfall. Include overnight periods and allow a proposal search spanning the trip windows.
- [x] Bound menu, route, and weather reads to the current candidates and dates. Include the effective lowest group cap as a non-identifying constraint and instruct generation to account for daily departure from the origin, directed travel between stops, all requested dates, and checked options. Backend cost and validation remain authoritative.
- [x] Keep the confirmation, pin and removal checks, dispatch accounting, limit fallback, and Save validation in the shared workflow.

### Debug diagnostics, before the first paid run

The owner confirmed that `get_profile` uses run-local participant references in place of account identity. It exports no account name or email fields. Interest tags remain free text and are passed as data, so text entered into a tag can still reach the provider.

- [x] Add shared diagnostics and offline failure tests. Correlate provider and planner events by run, stage, turn and repair. Report categorized HTTP, transport and finish outcomes, restricted schema locations, proposal and validation codes, time, remaining allowance after reservation, and provider usage when available. Treat unknown JSON keys, tool names, and provider strings as untrusted.
- [x] Wire shared diagnostics to explicit `GIN_MODE=debug` in the product and `--debug` in the evaluation CLI. Preserve release telemetry, public HTTP response schemas, and published scorer inputs.
- [x] Add offline tests for debug opt-in and provider error-body redaction, plus redaction of unknown JSON keys in schema diagnostics. CLI evaluation artifacts stay local in the ignored run directory. The published tool log still records actual arguments for the scorer.

Phase 1 preserves the original 12-attempt, two-repair and 90-second ceilings. The quality targets remain at least 80% structurally correct tool calls, p90 under 60 seconds, zero invalid or overspending dev-set plans, and a median Agent-to-Manual valid-Save ratio of at most 0.5. Real-model qualification and the paired valid-Save study supply these measurements.

Phase 1 verification on Windows passed the backend unit tests, Go vet, and all 275 planning integration test cases with disposable PostgreSQL 18. The integration result was reconciled by test name across the main run and a separate final group of tests because the sequential run exceeded the local test harness timeout. Local evidence is under `.agenix/phase-1/`.

## Phase 2 — Verify offline, then add single-request evaluation

- [x] Verify Go formatting, vet, backend unit tests, generated schema drift, OpenAPI validation, and the isolated live-contract harness on Windows. All 275 planning integration tests passed across three disposable PostgreSQL 18 shards, including CLI/application parity. Logs are in `.agenix/phase-2/`. Optional Postman scenarios were outside this run.
- [x] Verify redaction of response headers, provider URLs and rejected arguments with a loopback provider. Verify the composed product release mode, its debug mode, and the CLI default and debug modes.
- [x] Run both evaluation test suites natively on Windows and macOS after the planning changes. Windows passed. Both suites cross-compiled for macOS arm64 and amd64. Native macOS execution remains unverified because the available host is Windows.
- [x] Verify the existing focused cases for closed and overnight windows, low budgets, group caps, big groups, rainy hours, untrusted text, malformed provider responses, confirmation and selection, and all three limits in the backend unit suite. Replay the retained dev run and scorer reference and violation fixtures. Keep PostgreSQL CLI/application parity in the integration run above.
- [x] Replay the retained `d05` and `d12` drafts through the current planner with a fake model. Verify one repair receives the checked draft, origin, budget and applicable rule codes, then produces a plan that passes the unchanged scorer. Exercise a synthetic proposal schema failure through the built CLI and verify its diagnostic stage, field and rule.
- [x] Add the documented `tests/evaluation/run-one.mjs` helper. It selects one exact ID into a fresh ignored run directory, invokes the Go runner and published scorer on the same row, and retains the runner artifacts and score report.
- [x] Verify helper behavior offline, including zero or duplicate matches, runner failures, missing plans, unexpected extra requests, scorer rejection, and a limited run with a passing plan.

## Phase 3 — Qualify one live request at a time

- [x] Verify the configured Gemini 3.8 Flash bundle. The owner corrected the model ID after attempt 1. Stop and report any new HTTP 404 before another paid request.
- [x] Establish the individual anchor. Attempts 7 and 8 passed on the same bundle. Recheck this anchor on each subsequent build.
- [ ] After every behavior change, run relevant offline tests and build once. Run `d01` and `d08` as separate sequential invocations against that same build and profile. Record both results, including failures. Complete these regression checks before qualifying a new request.
- [ ] When introducing another case such as `d04` or `d12`, first rerun `d01`, `d08`, and any other previously qualified case individually. Then run the new case. A failure blocks promotion of that build and restarts qualification after the next fix. On HTTP 404, stop immediately, even if another required case is pending.
- [ ] Once the latest build passes the required cases, complete four to five follow-up single-request runs on the same bundle. Cover the individual anchor, low-cap group, multi-day trip, and origin-leg or repair case before Phase 4.

Each pass requires a completed plan, zero scorer violations and overspend, at least 80% structurally correct calls, and active time below 60 s. Verify the hard limits of 90 s, 12 tool attempts, and two repairs separately. Use the manifest for active time even when there is no plan.

### Attempts

Attempts 1–12 used base revision `6d08281` with a modified worktree. Attempts 13–30 used `6ef7c33`, with a clean worktree for 13–14 and a modified one for 15–30. Attempts 13–22 used `phamhuyhoang28072005/gemini-3.8-flash` and 23–30 used `devdoclang/gemini-3.8-flash`. Bundle IDs below are suffixes of `agent-planning-gemini-v2-ckey+`. Tokens are provider-reported input / output, including reported zeros. The provider reported no cost for any attempt. Evidence directory names are relative to `.agenix/evaluation/single/`.

|   # | Case  | Prompt revisions           | Bundle suffix      | Verdict and primary finding                                      | Active s | Correct / attempted | Repairs | Input / output tokens | Evidence         |
| --: | ----- | -------------------------- | ------------------ | ---------------------------------------------------------------- | -------: | ------------------: | ------: | --------------------: | ---------------- |
|   1 | `d01` | proposal-4 / generation-4  | `78f526f6048d8bdc` | Fail — HTTP 404 on first proposal turn; missing plan             |    0.887 |               0 / 0 |       0 |                     — | `request-zWqAqR` |
|   2 | `d01` | proposal-4 / generation-4  | `d1a3cf97a0454984` | Fail — ungrounded rationale; missing plan                        |   27.351 |               3 / 3 |       0 |         1,549 / 2,855 | `request-jBCuT3` |
|   3 | `d01` | proposal-5 / generation-4  | `4aac68941b488a4a` | Pass                                                             |   49.471 |               9 / 9 |       0 |        19,644 / 2,951 | `request-Cqw8Ty` |
|   4 | `d01` | proposal-5 / generation-4  | `4aac68941b488a4a` | Fail — ungrounded rationale; missing plan                        |   21.446 |               3 / 3 |       0 |             0 / 1,583 | `request-2bgRTP` |
|   5 | `d01` | proposal-6 / generation-4  | `2e760ce0abbd5d85` | Pass                                                             |   29.635 |               7 / 7 |       0 |        23,611 / 1,423 | `request-Tb5Ypk` |
|   6 | `d01` | proposal-6 / generation-4  | `2e760ce0abbd5d85` | Fail — unsupported number in rationale; missing plan             |   10.385 |               3 / 3 |       0 |               0 / 849 | `request-hjBCng` |
|   7 | `d01` | proposal-7 / generation-4  | `e5157d19f1f62dc2` | Pass — opening-period violation repaired                         |   51.186 |               9 / 9 |       1 |        33,657 / 5,317 | `request-iXlBpY` |
|   8 | `d01` | proposal-7 / generation-4  | `e5157d19f1f62dc2` | Pass                                                             |   41.498 |               9 / 9 |       0 |        20,403 / 3,981 | `request-y4zB91` |
|   9 | `d08` | proposal-7 / generation-4  | `e5157d19f1f62dc2` | Fail — processing limit; missing plan                            |   89.996 |             10 / 10 |       0 |        17,177 / 2,587 | `request-6ZnRAh` |
|  10 | `d08` | proposal-8 / generation-5  | `032a03d8e51a4c1f` | Fail — tool limit; missing plan                                  |   48.238 |               9 / 9 |       0 |             0 / 2,406 | `request-2wqDuT` |
|  11 | `d08` | proposal-9 / generation-5  | `6fddfa0e8bbdd013` | Fail — valid plan; 77.8% tool structure and latency above target |   66.592 |               7 / 9 |       0 |             0 / 4,833 | `request-SOWeBy` |
|  12 | `d08` | proposal-10 / generation-5 | `843485d5d5363927` | Fail — valid plan; latency above target                          |   68.105 |               7 / 7 |       0 |        11,828 / 4,413 | `request-Kwsd8I` |
|  13 | `d01` | proposal-10 / generation-5 | `592c1e3ec2cbec57` | Pass — one repair                                                |   16.088 |               9 / 9 |       1 |        38,075 / 1,699 | `request-TeavGT` |
|  14 | `d08` | proposal-10 / generation-5 | `592c1e3ec2cbec57` | Fail — tool limit after three calls; missing plan                |   11.384 |               3 / 3 |       0 |        14,251 / 2,178 | `request-rF1gZq` |
|  15 | `d01` | proposal-11 / generation-5 | `b9946c241b905e3f` | Fail — invalid model output; missing plan                        |   24.957 |               3 / 3 |       0 |           4,678 / 829 | `request-xk8Cyl` |
|  16 | `d08` | proposal-11 / generation-5 | `b9946c241b905e3f` | Fail — processing limit; missing plan                            |   60.003 |               3 / 3 |       0 |                     — | `request-lVdpqZ` |
|  17 | `d01` | proposal-11 / generation-5 | `b9946c241b905e3f` | Pass — one repair                                                |   14.250 |             10 / 10 |       1 |        30,063 / 2,403 | `request-XjLkDc` |
|  18 | `d08` | proposal-11 / generation-5 | `b9946c241b905e3f` | Fail — processing limit; two stops end before they start         |   89.973 |               6 / 8 |       1 |        26,887 / 1,504 | `request-as7WZL` |
|  19 | `d01` | proposal-11 / generation-5 | `b9946c241b905e3f` | Pass — one repair                                                |   11.625 |               6 / 6 |       1 |        24,067 / 1,538 | `request-MAx8LA` |
|  20 | `d08` | proposal-11 / generation-5 | `b9946c241b905e3f` | Fail — repair limit; closed place and short travel gap           |   44.977 |             12 / 12 |       2 |        49,157 / 1,931 | `request-RW2Y16` |
|  21 | `d01` | proposal-11 / generation-6 | `98edf3e86a92a224` | Fail — repair limit; first stop ignores the 9-minute origin leg  |   11.441 |               7 / 7 |       2 |        27,994 / 1,894 | `request-FHHXul` |
|  22 | `d08` | proposal-11 / generation-6 | `98edf3e86a92a224` | Fail — processing limit in proposal; missing plan                |   60.003 |               3 / 3 |       0 |                     — | `request-PSoKbh` |
|  23 | `d01` | proposal-11 / generation-6 | `a0b25adffab06775` | Pass                                                             |   17.521 |               7 / 7 |       0 |               0 / 679 | `request-scjXnx` |
|  24 | `d08` | proposal-11 / generation-6 | `a0b25adffab06775` | Pass — two stops, ending at 14:30 of a 19:00 window              |   21.944 |               7 / 7 |       0 |             0 / 1,459 | `request-6tokNI` |
|  25 | `d01` | proposal-11 / generation-6 | `a0b25adffab06775` | Pass                                                             |   18.486 |               7 / 7 |       0 |               0 / 762 | `request-vv7djQ` |
|  26 | `d08` | proposal-11 / generation-6 | `a0b25adffab06775` | Pass — two stops, ending at 15:00 of a 19:00 window              |   20.064 |               7 / 7 |       0 |             0 / 1,427 | `request-xZmXF6` |
|  27 | `d01` | proposal-11 / generation-6 | `a0b25adffab06775` | Pass                                                             |   44.741 |               7 / 7 |       0 |             0 / 2,288 | `request-xaGo97` |
|  28 | `d08` | proposal-11 / generation-6 | `a0b25adffab06775` | Pass — two stops, ending at 15:00 of a 19:00 window              |   19.802 |               7 / 7 |       0 |             0 / 1,464 | `request-2VoAoq` |
|  29 | `d01` | proposal-11 / generation-6 | `a0b25adffab06775` | Pass                                                             |   24.162 |               7 / 7 |       0 |               0 / 779 | `request-TPMrZC` |
|  30 | `d08` | proposal-11 / generation-6 | `a0b25adffab06775` | Pass — two stops, ending at 13:18 of a 19:00 window              |   26.936 |               7 / 7 |       0 |             0 / 1,449 | `request-ra6RRr` |

### Proposal tool order and latency

The 11 attempts that reached the model all called `get_profile`, `search_places`, and `get_menu` during proposal. The exact order of the first three logged attempts was profile, search, menu in eight runs (2–8 and 12). Attempts 9–11 inserted extra search calls before the menu call, including two rejected argument shapes in attempt 11. Attempt 1 never reached a tool call.

Attempt 12 spent 44.30 s on proposal and 23.81 s on generation. Proposal used two model turns to request data, then one to score it. The owner approved having the backend dispatch the three fixed reads through the gateway before asking the model to score. Preserve gateway authorization, real dispatch accounting, proposal grounding, confirmation and schedule validation. The approved prefetch is implemented in the current candidate below; attempts 15–30 measure it.

### Current candidate check

The candidate adds two changes to the proposal prefetch. The backend reads the travel legs and the trip weather through the scoped gateway before the first draft. A draft with a stop that does not end after it starts goes to repair as `endNotAfterStart` before the mandatory checks.

| Check                                  | Result                                                                                                  |
| -------------------------------------- | ------------------------------------------------------------------------------------------------------- |
| Offline tests of the affected packages | Pass                                                                                                    |
| Agent integration tests, PostgreSQL 18 | Pass — full Agent group on the final code                                                               |
| Candidate binary SHA-256               | `c22c0803835c438c637fe1d620d4d107f3049c907255f5e726963f8dea85795e`                                      |
| Source revision                        | `6ef7c33` with a modified worktree                                                                      |
| `d01` live regression                  | 0 of 1 on the earlier model ID (attempt 21), 4 of 4 on the current one (23, 25, 27, 29)                 |
| `d08` live regression                  | 0 of 1 on the earlier model ID (attempt 22), 4 of 4 on the current one (24, 26, 28, 30)                 |

Attempts 27–30 ran on this binary after a hash check. Attempts 21–26 started after it was built at the same path, and their manifests do not record the binary hash. The current model ID is `devdoclang/gemini-3.8-flash`. Its eight runs each used no repair and no redundant tool call. Attempts 27–30 ran with `--debug` and show one model turn per stage, with 12.0–20.3 s on proposal and 5.1–25.8 s on generation. Three limits apply to this result:

- **Model ID:** both cases failed on the earlier model ID with the same prompts, and both passed every time on the current one. The results therefore depend on the model ID, and the effect of the code change alone is not established.
- **Sample:** four passes per case on one model ID are encouraging but do not show long-term stability.
- **Sparse `d08` plans:** all four passing plans visit only `p005` and `p012`, and end between 13:18 and 15:00 of a 10:00–19:00 window. In attempts 24, 26, 28 and 30, each traveler spends 50,000 VND against a lowest cap of 100,000 VND. The scorer requires at least one stop per day and does not measure how full a day is. The generation-6 instruction to leave out a stop that does not fit is a possible cause and remains untested.

## Phase 4 — Run the published development set

- [ ] After the single-request gate passes, run all 12 original requests once and score them with the unchanged published scorer. Require all 12 to complete and be valid, zero overspend, aggregate structure at least 80%, p90 below 60 seconds, and per-run ceilings of 12 attempted calls, 90 seconds, and two repairs.
- [ ] Report timed and failed requests from the manifest alongside the scorer's latency, which is calculated from exported plans. Preserve the complete evidence for each attempt.
- [ ] On any batch failure, identify the failing request, go back to the offline checks and sequential qualification, then rerun the full set after that gate passes.
- [ ] Once the development set passes, qualify the same version on the same inputs for the three-run PRD comparison within the approved paid-run scope. Track the project-owned and held-out evaluations as release evidence per the test strategy.

## Phase 5 — Measure time to valid Save

- [ ] Use the same ten requests in Agent Mode and Manual Mode, alternating mode order. Collect request-open and valid-Save events, including user interaction, edits, and intermediate violations.
- [ ] Compute the median of the ten per-request Agent-to-Manual time ratios and require at most 0.5. Retain paired timings as evidence. The scorer's active processing time measures a different interval.
