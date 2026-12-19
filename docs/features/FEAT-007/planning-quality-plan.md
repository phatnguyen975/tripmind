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
- [x] Run the relevant offline checks and build once, then verify `d01` and `d08` in separate runs on the same build and profile. Attempts 31–32 verified this build. Repeat after code changes.
- [x] Carry forward the anchor results on the unchanged build. `d04` passed three consecutive runs in attempts 35, 38, and 40. Stop immediately on HTTP 404.
- [x] Complete the follow-up coverage on the same bundle for the individual anchor, low-cap group, multi-day trip and origin-leg case. Attempts 33–36 and 39 cover these cases.
- [x] Record at least one passing single-request run for every published development case on the current build. Attempts 70–81 passed all 12 cases in sequence on `generation-10`.

Attempts 70–81 took 12.597–32.226 s per request. Every case had 7/7 correctly structured calls, zero repairs, no violations and no overspend. `d08` still had two stops and ended at 15:00. The run sequence verifies the single-request gates; Phase 4 batch and held-out checks are separate.

All 12 cases have now run individually on the same binary. Eight have a passing result. `d03`, `d06`, and `d10` reached a generation deadline without a schedule. `d07` produced a valid schedule at 61.852 s and missed the latency target. Keep the all-case pass item open.

Attempts 43, 44, and 47 spent 60.000, 50.390, and 60.001 s waiting for generation without receiving HTTP headers. Attempt 45 spent 37.644 s on proposal and 24.197 s on generation. Among the passes over 50 s, proposal dominated attempt 42 (40.907 s), generation dominated attempt 41 (41.114 s), and both stages contributed in attempts 38 and 48. These observations locate the delay in provider requests. They do not isolate network, gateway or inference time.

The next candidate omits free-text place descriptions for every generation request and measures encoded request bytes in debug mode. It retains checked openings, suitability scores, menus, travel, weather and budgets. Qualify only `d03`, `d06`, `d07` and `d10` first. Wait for owner confirmation before running the other eight regression cases.

Attempts 49–52 passed the full backend test gate before live evaluation. `d06` and `d07` passed. `d03` and `d10` still received no generation response before the 60 s request deadline. The `d03` and `d07` generation requests were nearly equal in size (17,532 and 17,565 bytes) but had very different response times. Reducing prompt size alone did not clear qualification. The other eight regression cases remain pending.

`generation-8` sends prepared route evidence as a lookup indexed by origin and destination. It preserves all directed values and nulls while removing repeated field names. The tool result contract, gateway accounting and validators stay unchanged. Debug events show connection acquisition, request write completion and first response byte without recording endpoint or payload content. Check `d03` and `d10` before resuming the wider evaluation.

Attempts 53–54 both passed after the full backend test suite. Generation payloads were 14,937 bytes for `d03` and 14,894 bytes for `d10`, compared with 17,532 and 23,241 on the preceding build. Both reused their connections and wrote the requests in under 1 ms. First response bytes arrived after 5.706 s and 5.805 s respectively. The comparison shows lower request sizes and successful live runs. Candidate selections and provider timing can vary, so it does not establish the sole cause of the earlier timeouts. `d06` and `d07` passed on the preceding revision and still need verification on this binary with the remaining regressions.

Attempts 55–66 ran all twelve cases individually once on the same `generation-8` binary. Ten passed, including all four previous latency failures (`d03`, `d06`, `d07`, `d10`). `d04` failed proposal grounding with the `setting` rule. `d12` wrote its 14,059-byte generation request in under 1 ms on a reused connection and received no first response byte before the 60 s deadline. The qualification item remains open.

The route and description changes apply across all requests in generation. They do not change proposal evidence or grounding. `proposal-12` spells out the existing setting constraint in both supported languages. `generation-9` removes repeated prompt prose while retaining the checked evidence and schedule constraints. Backend tests passed. Attempts 67–68 ran only the two requested cases. `d12` passed. `d04` passed proposal grounding and returned a valid repaired schedule, but its first generation answer failed JSON parsing and repair consumed about 26.4 s. The provider marked the first response as stopped and reported 4,096 output tokens, which does not prove truncation. The full regression round waits for owner confirmation.

Each pass requires a completed plan, zero scorer violations and overspend, at least 80% structurally correct calls, and active time below 60 s. Verify the hard limits of 90 s, 12 tool attempts, and two repairs separately. Use the manifest for active time even when there is no plan.

`generation-10` asks for compact JSON and groups travelers sharing the same checked item and per-person quantity in one existing item entry. Attempt 69 passed `d04` in 34.599 s with no repair. Its first generation reply reported 339 output tokens. Full regression on this binary is pending owner confirmation.

### Attempts

Attempts 1–12 used base revision `6d08281` with a modified worktree. Attempts 13–30 used `6ef7c33`, with a clean worktree for 13–14 and a modified one for 15–30. Attempts 13–22 used `phamhuyhoang28072005/gemini-3.8-flash` and 23–30 used `devdoclang/gemini-3.8-flash`. Bundle IDs below are suffixes of `agent-planning-gemini-v2-ckey+`. Tokens are provider-reported input / output, including reported zeros. The provider reported no cost for any attempt. Evidence directory names are relative to `.agenix/evaluation/single/`.

|   # | Case  | Prompt revisions            | Bundle suffix      | Verdict and primary finding                                                | Active s | Correct / attempted | Repairs | Input / output tokens | Evidence         |
| --: | ----- | --------------------------- | ------------------ | -------------------------------------------------------------------------- | -------: | ------------------: | ------: | --------------------: | ---------------- |
|   1 | `d01` | proposal-4 / generation-4   | `78f526f6048d8bdc` | Fail — HTTP 404 on first proposal turn; missing plan                       |    0.887 |               0 / 0 |       0 |                     — | `request-zWqAqR` |
|   2 | `d01` | proposal-4 / generation-4   | `d1a3cf97a0454984` | Fail — ungrounded rationale; missing plan                                  |   27.351 |               3 / 3 |       0 |         1,549 / 2,855 | `request-jBCuT3` |
|   3 | `d01` | proposal-5 / generation-4   | `4aac68941b488a4a` | Pass                                                                       |   49.471 |               9 / 9 |       0 |        19,644 / 2,951 | `request-Cqw8Ty` |
|   4 | `d01` | proposal-5 / generation-4   | `4aac68941b488a4a` | Fail — ungrounded rationale; missing plan                                  |   21.446 |               3 / 3 |       0 |             0 / 1,583 | `request-2bgRTP` |
|   5 | `d01` | proposal-6 / generation-4   | `2e760ce0abbd5d85` | Pass                                                                       |   29.635 |               7 / 7 |       0 |        23,611 / 1,423 | `request-Tb5Ypk` |
|   6 | `d01` | proposal-6 / generation-4   | `2e760ce0abbd5d85` | Fail — unsupported number in rationale; missing plan                       |   10.385 |               3 / 3 |       0 |               0 / 849 | `request-hjBCng` |
|   7 | `d01` | proposal-7 / generation-4   | `e5157d19f1f62dc2` | Pass — opening-period violation repaired                                   |   51.186 |               9 / 9 |       1 |        33,657 / 5,317 | `request-iXlBpY` |
|   8 | `d01` | proposal-7 / generation-4   | `e5157d19f1f62dc2` | Pass                                                                       |   41.498 |               9 / 9 |       0 |        20,403 / 3,981 | `request-y4zB91` |
|   9 | `d08` | proposal-7 / generation-4   | `e5157d19f1f62dc2` | Fail — processing limit; missing plan                                      |   89.996 |             10 / 10 |       0 |        17,177 / 2,587 | `request-6ZnRAh` |
|  10 | `d08` | proposal-8 / generation-5   | `032a03d8e51a4c1f` | Fail — tool limit; missing plan                                            |   48.238 |               9 / 9 |       0 |             0 / 2,406 | `request-2wqDuT` |
|  11 | `d08` | proposal-9 / generation-5   | `6fddfa0e8bbdd013` | Fail — valid plan; 77.8% tool structure and latency above target           |   66.592 |               7 / 9 |       0 |             0 / 4,833 | `request-SOWeBy` |
|  12 | `d08` | proposal-10 / generation-5  | `843485d5d5363927` | Fail — valid plan; latency above target                                    |   68.105 |               7 / 7 |       0 |        11,828 / 4,413 | `request-Kwsd8I` |
|  13 | `d01` | proposal-10 / generation-5  | `592c1e3ec2cbec57` | Pass — one repair                                                          |   16.088 |               9 / 9 |       1 |        38,075 / 1,699 | `request-TeavGT` |
|  14 | `d08` | proposal-10 / generation-5  | `592c1e3ec2cbec57` | Fail — tool limit after three calls; missing plan                          |   11.384 |               3 / 3 |       0 |        14,251 / 2,178 | `request-rF1gZq` |
|  15 | `d01` | proposal-11 / generation-5  | `b9946c241b905e3f` | Fail — invalid model output; missing plan                                  |   24.957 |               3 / 3 |       0 |           4,678 / 829 | `request-xk8Cyl` |
|  16 | `d08` | proposal-11 / generation-5  | `b9946c241b905e3f` | Fail — processing limit; missing plan                                      |   60.003 |               3 / 3 |       0 |                     — | `request-lVdpqZ` |
|  17 | `d01` | proposal-11 / generation-5  | `b9946c241b905e3f` | Pass — one repair                                                          |   14.250 |             10 / 10 |       1 |        30,063 / 2,403 | `request-XjLkDc` |
|  18 | `d08` | proposal-11 / generation-5  | `b9946c241b905e3f` | Fail — processing limit; two stops end before they start                   |   89.973 |               6 / 8 |       1 |        26,887 / 1,504 | `request-as7WZL` |
|  19 | `d01` | proposal-11 / generation-5  | `b9946c241b905e3f` | Pass — one repair                                                          |   11.625 |               6 / 6 |       1 |        24,067 / 1,538 | `request-MAx8LA` |
|  20 | `d08` | proposal-11 / generation-5  | `b9946c241b905e3f` | Fail — repair limit; closed place and short travel gap                     |   44.977 |             12 / 12 |       2 |        49,157 / 1,931 | `request-RW2Y16` |
|  21 | `d01` | proposal-11 / generation-6  | `98edf3e86a92a224` | Fail — repair limit; first stop ignores the 9-minute origin leg            |   11.441 |               7 / 7 |       2 |        27,994 / 1,894 | `request-FHHXul` |
|  22 | `d08` | proposal-11 / generation-6  | `98edf3e86a92a224` | Fail — processing limit in proposal; missing plan                          |   60.003 |               3 / 3 |       0 |                     — | `request-PSoKbh` |
|  23 | `d01` | proposal-11 / generation-6  | `a0b25adffab06775` | Pass                                                                       |   17.521 |               7 / 7 |       0 |               0 / 679 | `request-scjXnx` |
|  24 | `d08` | proposal-11 / generation-6  | `a0b25adffab06775` | Pass — two stops, ending at 14:30 of a 19:00 window                        |   21.944 |               7 / 7 |       0 |             0 / 1,459 | `request-6tokNI` |
|  25 | `d01` | proposal-11 / generation-6  | `a0b25adffab06775` | Pass                                                                       |   18.486 |               7 / 7 |       0 |               0 / 762 | `request-vv7djQ` |
|  26 | `d08` | proposal-11 / generation-6  | `a0b25adffab06775` | Pass — two stops, ending at 15:00 of a 19:00 window                        |   20.064 |               7 / 7 |       0 |             0 / 1,427 | `request-xZmXF6` |
|  27 | `d01` | proposal-11 / generation-6  | `a0b25adffab06775` | Pass                                                                       |   44.741 |               7 / 7 |       0 |             0 / 2,288 | `request-xaGo97` |
|  28 | `d08` | proposal-11 / generation-6  | `a0b25adffab06775` | Pass — two stops, ending at 15:00 of a 19:00 window                        |   19.802 |               7 / 7 |       0 |             0 / 1,464 | `request-2VoAoq` |
|  29 | `d01` | proposal-11 / generation-6  | `a0b25adffab06775` | Pass                                                                       |   24.162 |               7 / 7 |       0 |               0 / 779 | `request-TPMrZC` |
|  30 | `d08` | proposal-11 / generation-6  | `a0b25adffab06775` | Pass — two stops, ending at 13:18 of a 19:00 window                        |   26.936 |               7 / 7 |       0 |             0 / 1,449 | `request-ra6RRr` |
|  31 | `d01` | proposal-11 / generation-6  | `a0b25adffab06775` | Pass — seven stops, ending at 16:55                                        |   44.615 |               7 / 7 |       0 |               0 / 674 | `request-j7bO5H` |
|  32 | `d08` | proposal-11 / generation-6  | `a0b25adffab06775` | Pass — two stops, ending at 14:30 of a 19:00 window                        |   23.012 |               7 / 7 |       0 |             0 / 1,476 | `request-xq04J7` |
|  33 | `d01` | proposal-11 / generation-6  | `a0b25adffab06775` | Pass — six stops, ending at 16:45                                          |   40.919 |               7 / 7 |       0 |               0 / 645 | `request-yzTUma` |
|  34 | `d08` | proposal-11 / generation-6  | `a0b25adffab06775` | Pass — two stops, ending at 14:30                                          |   33.102 |               7 / 7 |       0 |             0 / 1,672 | `request-Ids4lk` |
|  35 | `d04` | proposal-11 / generation-6  | `a0b25adffab06775` | Pass — five stops across two days, ending at 14:30 each day                |   29.911 |               7 / 7 |       0 |             0 / 1,640 | `request-bTfcfp` |
|  36 | `d01` | proposal-11 / generation-6  | `a0b25adffab06775` | PASS — 7 stops, ending at 17:00                                            |   31.985 |               7 / 7 |       0 |               0 / 678 | `request-5UhDvp` |
|  37 | `d08` | proposal-11 / generation-6  | `a0b25adffab06775` | PASS — 2 stops, ending at 15:00                                            |   39.870 |               7 / 7 |       0 |              0 / 1419 | `request-VXXCoV` |
|  38 | `d04` | proposal-11 / generation-6  | `a0b25adffab06775` | PASS — 6 stops, ending at 16:30                                            |   50.705 |               7 / 7 |       0 |              0 / 1488 | `request-8wGSep` |
|  39 | `d12` | proposal-11 / generation-6  | `a0b25adffab06775` | PASS — 3 stops, ending at 11:27                                            |   47.522 |               7 / 7 |       0 |               0 / 553 | `request-h96y5d` |
|  40 | `d04` | proposal-11 / generation-6  | `a0b25adffab06775` | PASS — 5 stops, ending at 15:00                                            |   34.921 |               7 / 7 |       0 |              0 / 1443 | `request-AfFyJN` |
|  41 | `d05` | proposal-11 / generation-6  | `a0b25adffab06775` | PASS — 7 stops, ending at 23:10                                            |   56.443 |               7 / 7 |       0 |               0 / 679 | `request-ZaBK3y` |
|  42 | `d02` | proposal-11 / generation-6  | `a0b25adffab06775` | PASS — 3 stops, ending at 14:30                                            |   55.170 |               7 / 7 |       0 |               0 / 578 | `request-DxnyHQ` |
|  43 | `d03` | proposal-11 / generation-6  | `a0b25adffab06775` | FAIL (1 plan(s) with violations: MISSING_PLAN x1)                          |   77.958 |               5 / 5 |       0 |               0 / 914 | `request-qyKVhm` |
|  44 | `d06` | proposal-11 / generation-6  | `a0b25adffab06775` | FAIL (1 plan(s) with violations: MISSING_PLAN x1)                          |   89.998 |               5 / 5 |       0 |           5760 / 2336 | `request-r6KIL9` |
|  45 | `d07` | proposal-11 / generation-6  | `a0b25adffab06775` | FAIL (P90_TIME: 61.8523121 s is not below 60 s) — 4 stops, ending at 16:45 |   61.852 |               7 / 7 |       0 |          12228 / 1828 | `request-unFyhF` |
|  46 | `d09` | proposal-11 / generation-6  | `a0b25adffab06775` | PASS — 3 stops, ending at 16:45                                            |   42.592 |               7 / 7 |       0 |          12023 / 3581 | `request-TAQuRO` |
|  47 | `d10` | proposal-11 / generation-6  | `a0b25adffab06775` | FAIL (1 plan(s) with violations: MISSING_PLAN x1)                          |   82.480 |               5 / 5 |       0 |           6154 / 2483 | `request-wqFemx` |
|  48 | `d11` | proposal-11 / generation-6  | `a0b25adffab06775` | PASS — 5 stops, ending at 21:00                                            |   54.200 |               7 / 7 |       0 |          11713 / 4309 | `request-0XVzwU` |
|  49 | `d03` | proposal-11 / generation-7  | `5fab1888bd290180` | FAIL (1 plan(s) with violations: MISSING_PLAN x1)                          |   78.501 |               5 / 5 |       0 |               0 / 862 | `request-K1Yypi` |
|  50 | `d06` | proposal-11 / generation-7  | `5fab1888bd290180` | PASS — 3 stops, ending at 11:45                                            |   43.470 |               7 / 7 |       0 |          11264 / 3496 | `request-wdcx6X` |
|  51 | `d07` | proposal-11 / generation-7  | `5fab1888bd290180` | PASS — 3 stops, ending at 16:00                                            |   48.980 |               7 / 7 |       0 |          11350 / 3092 | `request-DVb3BM` |
|  52 | `d10` | proposal-11 / generation-7  | `5fab1888bd290180` | FAIL (1 plan(s) with violations: MISSING_PLAN x1)                          |   70.593 |               5 / 5 |       0 |            6154 / 724 | `request-u7qPuU` |
|  53 | `d03` | proposal-11 / generation-8  | `85649bc9251763d9` | PASS — 4 stops, ending at 16:40                                            |   22.609 |               7 / 7 |       0 |              0 / 1111 | `request-Zss1j1` |
|  54 | `d10` | proposal-11 / generation-8  | `85649bc9251763d9` | PASS — 8 stops, ending at 16:50                                            |   15.274 |               7 / 7 |       0 |               0 / 763 | `request-XCYaGd` |
|  55 | `d01` | proposal-11 / generation-8  | `85649bc9251763d9` | PASS — 6 stops, ending at 15:39                                            |   18.963 |               7 / 7 |       0 |              0 / 1716 | `request-JsMjeW` |
|  56 | `d02` | proposal-11 / generation-8  | `85649bc9251763d9` | PASS — 4 stops, ending at 16:00                                            |   14.283 |               7 / 7 |       0 |              0 / 1000 | `request-5JZ3E3` |
|  57 | `d03` | proposal-11 / generation-8  | `85649bc9251763d9` | PASS — 4 stops, ending at 16:40                                            |   24.713 |               7 / 7 |       0 |              0 / 2355 | `request-mqWTrf` |
|  58 | `d04` | proposal-11 / generation-8  | `85649bc9251763d9` | FAIL (1 plan(s) with violations: MISSING_PLAN x1)                          |   25.766 |               3 / 3 |       0 |              0 / 2794 | `request-NVHqsf` |
|  59 | `d05` | proposal-11 / generation-8  | `85649bc9251763d9` | PASS — 7 stops, ending at 23:10                                            |   20.028 |               7 / 7 |       0 |              0 / 1155 | `request-oD7M7x` |
|  60 | `d06` | proposal-11 / generation-8  | `85649bc9251763d9` | PASS — 6 stops, ending at 12:00                                            |   16.656 |               7 / 7 |       0 |              0 / 1552 | `request-02jje0` |
|  61 | `d07` | proposal-11 / generation-8  | `85649bc9251763d9` | PASS — 5 stops, ending at 16:50                                            |   13.527 |               7 / 7 |       0 |               0 / 588 | `request-7yxs8Z` |
|  62 | `d08` | proposal-11 / generation-8  | `85649bc9251763d9` | PASS — 2 stops, ending at 13:10                                            |   42.066 |               7 / 7 |       0 |              0 / 2959 | `request-4vIFqJ` |
|  63 | `d09` | proposal-11 / generation-8  | `85649bc9251763d9` | PASS — 4 stops, ending at 17:00                                            |   17.037 |               7 / 7 |       0 |               0 / 616 | `request-wC0dFr` |
|  64 | `d10` | proposal-11 / generation-8  | `85649bc9251763d9` | PASS — 8 stops, ending at 14:30                                            |   20.329 |               7 / 7 |       0 |              0 / 3004 | `request-8wDu0r` |
|  65 | `d11` | proposal-11 / generation-8  | `85649bc9251763d9` | PASS — 6 stops, ending at 21:00                                            |   33.977 |               7 / 7 |       0 |              0 / 4718 | `request-a91XH0` |
|  66 | `d12` | proposal-11 / generation-8  | `85649bc9251763d9` | FAIL (1 plan(s) with violations: MISSING_PLAN x1)                          |   68.686 |               5 / 5 |       0 |               0 / 377 | `request-wj4pXh` |
|  67 | `d04` | proposal-12 / generation-9  | `4080edcafe1848a2` | FAIL (P90_TIME: 74.8720076 s is not below 60 s) — 6 stops, ending at 13:11 |   74.872 |               7 / 7 |       1 |             0 / 10185 | `request-vCTubV` |
|  68 | `d12` | proposal-12 / generation-9  | `4080edcafe1848a2` | PASS — 3 stops, ending at 11:30                                            |   15.230 |               7 / 7 |       0 |               0 / 854 | `request-snAWk8` |
|  69 | `d04` | proposal-12 / generation-10 | `e94a31239823e364` | PASS — 6 stops, ending at 12:00                                            |   34.599 |               7 / 7 |       0 |              0 / 2525 | `request-Q5lOC8` |
|  70 | `d01` | proposal-12 / generation-10 | `e94a31239823e364` | PASS — 7 stops, ending at 16:50                                            |   13.208 |               7 / 7 |       0 |              0 / 1074 | `request-ge6bfA` |
|  71 | `d02` | proposal-12 / generation-10 | `e94a31239823e364` | PASS — 2 stops, ending at 15:00                                            |   14.007 |               7 / 7 |       0 |              0 / 1115 | `request-8Abe4r` |
|  72 | `d03` | proposal-12 / generation-10 | `e94a31239823e364` | PASS — 3 stops, ending at 15:30                                            |   21.843 |               7 / 7 |       0 |              0 / 2161 | `request-LZFSBs` |
|  73 | `d04` | proposal-12 / generation-10 | `e94a31239823e364` | PASS — 5 stops, ending at 15:00                                            |   28.210 |               7 / 7 |       0 |              0 / 3269 | `request-Z1poHH` |
|  74 | `d05` | proposal-12 / generation-10 | `e94a31239823e364` | PASS — 7 stops, ending at 22:30                                            |   21.294 |               7 / 7 |       0 |              0 / 2784 | `request-rQtNea` |
|  75 | `d06` | proposal-12 / generation-10 | `e94a31239823e364` | PASS — 5 stops, ending at 12:00                                            |   21.009 |               7 / 7 |       0 |              0 / 1741 | `request-UW6fuT` |
|  76 | `d07` | proposal-12 / generation-10 | `e94a31239823e364` | PASS — 5 stops, ending at 16:30                                            |   32.226 |               7 / 7 |       0 |              0 / 3438 | `request-lbY206` |
|  77 | `d08` | proposal-12 / generation-10 | `e94a31239823e364` | PASS — 2 stops, ending at 15:00                                            |   23.219 |               7 / 7 |       0 |              0 / 3170 | `request-klxNqQ` |
|  78 | `d09` | proposal-12 / generation-10 | `e94a31239823e364` | PASS — 4 stops, ending at 17:00                                            |   12.597 |               7 / 7 |       0 |               0 / 565 | `request-xX3ETf` |
|  79 | `d10` | proposal-12 / generation-10 | `e94a31239823e364` | PASS — 8 stops, ending at 17:00                                            |   14.461 |               7 / 7 |       0 |               0 / 789 | `request-9X0LNV` |
|  80 | `d11` | proposal-12 / generation-10 | `e94a31239823e364` | PASS — 5 stops, ending at 22:00                                            |   17.853 |               7 / 7 |       0 |              0 / 1914 | `request-UBCYK4` |
|  81 | `d12` | proposal-12 / generation-10 | `e94a31239823e364` | PASS — 3 stops, ending at 11:30                                            |   20.214 |               7 / 7 |       0 |              0 / 1499 | `request-mQoIsO` |
|  82 | `d01` | proposal-12 / generation-10 | `db71eaa571a1287b` | PASS — 5 stops after opening-hours repair                                  |   10.462 |               9 / 9 |       1 |          15,398 / 942 | `request-skdoXA` |
|  83 | `d08` | proposal-12 / generation-10 | `db71eaa571a1287b` | FAIL — per-person cap exceeded after two repairs                           |   14.723 |             11 / 11 |       2 |        19,072 / 2,004 | `request-tHug9J` |
|  84 | `d01` | proposal-13 / generation-11 | `7b79c5c6eb848991` | PASS — 6 stops after two opening-hours repairs                             |   12.659 |             11 / 11 |       2 |        16,735 / 1,270 | `request-2WyxI2` |
|  85 | `d01` | proposal-13 / generation-12 | `3ae718f93d9eb655` | FAIL — opening-hours violation after two repairs                           |   11.719 |             11 / 11 |       2 |        19,747 / 1,327 | `request-ebEvkp` |
|  86 | `d01` | proposal-13 / generation-12 | `4c78ea6b495ce183` | PASS — 4 stops; valid first draft                                          |   22.318 |               7 / 7 |       0 |        12,119 / 1,540 | `request-bjjFC1` |
|  87 | `d08` | proposal-13 / generation-12 | `4c78ea6b495ce183` | PASS — 2 stops; valid first draft ending at 14:30                          |   41.574 |               7 / 7 |       0 |        12,647 / 3,129 | `request-AxrAz3` |
|  88 | `d01` | proposal-13 / generation-12 | `d25757ce65b09dea` | FAIL - invalid generation JSON after two repairs; missing plan             |   11.176 |               5 / 5 |       2 |        17,746 / 1,803 | `request-o7vHAD` |
|  89 | `d08` | proposal-13 / generation-12 | `d25757ce65b09dea` | FAIL - invalid generation JSON after two repairs; missing plan             |   13.460 |               5 / 5 |       2 |        18,367 / 2,687 | `request-p4HmSf` |
|  90 | `d01` | proposal-13 / generation-12 | `d25757ce65b09dea` | PASS — 4 stops; valid first draft                                          |   13.523 |               7 / 7 |       0 |         8,590 / 5,023 | `request-3CseNh` |
|  91 | `d08` | proposal-13 / generation-12 | `d25757ce65b09dea` | PASS — 2 stops; valid first draft ending at 15:00                          |   17.570 |               7 / 7 |       0 |         8,805 / 6,306 | `request-4XT7Ot` |
|  92 | `d04` | proposal-13 / generation-12 | `d25757ce65b09dea` | FAIL — ungrounded proposal rationale; missing plan                         |    6.581 |               3 / 3 |       0 |         4,666 / 2,280 | `request-iTTKe1` |
|  93 | `d04` | proposal-14 / generation-12 | `d7a0b222ff3d131a` | FAIL — ungrounded proposal rationale; missing plan                         |    6.526 |               3 / 3 |       0 |         4,767 / 1,665 | `request-vtYfoU` |
|  94 | `d04` | proposal-14 / generation-12 | `a054304d83e95f9e` | PASS — 5 stops over two days; valid first draft                            |   50.302 |               7 / 7 |       0 |        14,491 / 3,842 | `request-7c4nZb` |
|  95 | `d10` | proposal-14 / generation-12 | `a054304d83e95f9e` | PASS — 4 stops over two days; valid first draft                            |   32.214 |               7 / 7 |       0 |        15,344 / 2,105 | `request-v65nH6` |
|  96 | `d01` | proposal-14 / generation-12 | `a054304d83e95f9e` | PASS                                                                       |   25.296 |               7 / 7 |       0 |        12,499 / 1,733 | `request-dHzhFl` |
|  97 | `d02` | proposal-14 / generation-12 | `a054304d83e95f9e` | FAIL — insufficient proposal candidates                                    |    9.704 |               3 / 3 |       0 |           6,171 / 629 | `request-a0Dt2s` |
|  98 | `d03` | proposal-14 / generation-12 | `a054304d83e95f9e` | PASS                                                                       |   42.391 |               7 / 7 |       0 |        12,588 / 3,189 | `request-U3ZFR1` |
|  99 | `d04` | proposal-14 / generation-12 | `a054304d83e95f9e` | PASS                                                                       |   47.657 |               7 / 7 |       0 |        14,044 / 3,635 | `request-WylM5k` |
| 100 | `d05` | proposal-14 / generation-12 | `a054304d83e95f9e` | PASS                                                                       |   23.388 |               7 / 7 |       0 |        12,149 / 1,646 | `request-rX9O7M` |
| 101 | `d06` | proposal-14 / generation-12 | `a054304d83e95f9e` | PASS                                                                       |   24.929 |               7 / 7 |       0 |        12,365 / 1,763 | `request-TUJBtd` |
| 102 | `d07` | proposal-14 / generation-12 | `a054304d83e95f9e` | PASS                                                                       |   29.810 |               7 / 7 |       0 |        12,747 / 1,954 | `request-uyDsjf` |
| 103 | `d08` | proposal-14 / generation-12 | `a054304d83e95f9e` | PASS                                                                       |   48.770 |               7 / 7 |       0 |        12,848 / 3,727 | `request-VEXLU8` |
| 104 | `d09` | proposal-14 / generation-12 | `a054304d83e95f9e` | PASS                                                                       |   21.746 |               7 / 7 |       0 |        12,204 / 1,513 | `request-n8rA44` |
| 105 | `d10` | proposal-14 / generation-12 | `a054304d83e95f9e` | PASS                                                                       |   28.038 |               7 / 7 |       0 |        15,470 / 1,999 | `request-ouVy67` |
| 106 | `d11` | proposal-14 / generation-12 | `a054304d83e95f9e` | PASS                                                                       |   45.828 |               7 / 7 |       0 |        12,204 / 3,390 | `request-OG8hCt` |
| 107 | `d12` | proposal-14 / generation-12 | `a054304d83e95f9e` | PASS                                                                       |   32.895 |               7 / 7 |       0 |        12,237 / 1,268 | `request-GMTaUm` |
| 108 | `d02` | proposal-15 / generation-12 | `e17868d9f119a55a` | PASS; 8 candidates and valid first draft                                   |   28.459 |               7 / 7 |       0 |        12,322 / 1,993 | `request-bidhdy` |
| 109 | `d01` | proposal-15 / generation-12 | `e17868d9f119a55a` | PASS                                                                       |   27.505 |               7 / 7 |       0 |        14,355 / 1,789 | `request-bQy9U4` |
| 110 | `d02` | proposal-15 / generation-12 | `e17868d9f119a55a` | PASS                                                                       |   23.678 |               7 / 7 |       0 |        12,322 / 1,652 | `request-1aEc3e` |
| 111 | `d03` | proposal-15 / generation-12 | `e17868d9f119a55a` | PASS                                                                       |   35.094 |               7 / 7 |       0 |        12,662 / 2,601 | `request-1GRoxp` |
| 112 | `d04` | proposal-15 / generation-12 | `e17868d9f119a55a` | PASS                                                                       |   52.207 |               7 / 7 |       0 |        14,547 / 3,956 | `request-JrdHAO` |
| 113 | `d05` | proposal-15 / generation-12 | `e17868d9f119a55a` | PASS                                                                       |   26.562 |               7 / 7 |       0 |        12,128 / 1,867 | `request-l1qRoK` |
| 114 | `d06` | proposal-15 / generation-12 | `e17868d9f119a55a` | PASS                                                                       |   30.056 |               8 / 8 |       0 |        19,641 / 2,015 | `request-zavxlJ` |
| 115 | `d07` | proposal-15 / generation-12 | `e17868d9f119a55a` | PASS                                                                       |   25.405 |               7 / 7 |       0 |        12,509 / 1,554 | `request-DUe4bU` |
| 116 | `d08` | proposal-15 / generation-12 | `e17868d9f119a55a` | PASS                                                                       |   47.965 |               9 / 9 |       0 |        30,535 / 3,394 | `request-mflfWh` |
| 117 | `d09` | proposal-15 / generation-12 | `e17868d9f119a55a` | PASS                                                                       |   28.114 |               7 / 7 |       0 |        12,289 / 2,015 | `request-fXg0dM` |
| 118 | `d10` | proposal-15 / generation-12 | `e17868d9f119a55a` | PASS                                                                       |   28.394 |               7 / 7 |       0 |        13,150 / 2,020 | `request-2of3CH` |
| 119 | `d11` | proposal-15 / generation-12 | `e17868d9f119a55a` | PASS                                                                       |   37.936 |               7 / 7 |       0 |        12,247 / 2,837 | `request-CQ4YNe` |
| 120 | `d12` | proposal-15 / generation-12 | `e17868d9f119a55a` | PASS                                                                       |   17.164 |               7 / 7 |       0 |        12,367 / 1,094 | `request-qBmQ0T` |

**Model and request settings for attempts 82-120**

All these attempts ran outside the sandbox. The model IDs below are from the run manifests. An explicit reasoning override means the backend included `reasoning_effort` in the request. The provider did not report the effective upstream reasoning level.

- **82-85** used `deepseek-v4.1-flash` with no explicit reasoning override. Attempts 82-83 used the clean `1acc470` binary. Attempts 84-85 used builds with uncommitted prompt changes.
- **86-87 and 94-120** used `levuphong2909/gemini-3.8-flash-high` with no explicit reasoning override. The `-high` suffix is part of the provider model ID. Attempts 86-87 used proposal-13. Attempts 94-107 used proposal-14. Attempts 108-120 used proposal-15.
- **88-89** used `phamhuyhoang28072005/gemini-3.8-flash` with no explicit reasoning override. Both proposals completed, but all generation responses, including both repairs, failed JSON decoding.
- **90-93** used `phamhuyhoang28072005/gemini-3.8-flash` with an explicit `reasoning_effort: high` from a temporary binary. Attempts 90-92 used proposal-13. Attempt 93 used proposal-14. The adapter source was restored and each temporary binary was removed.

**Stage timings and validation notes**

- **84-85:** Attempt 84 proposed eight candidates and needed two opening-hours repairs. In attempt 85, the first draft and first repair placed a stop during a midday closure. The second repair fixed that stop but moved a later stop past closing.
- **86-87:** Proposal and generation took 12.375 s and 9.941 s for d01, and 30.397 s and 11.176 s for d08.
- **88-89:** Proposal took 4.736 s for d01 and 5.257 s for d08.
- **90-91:** Proposal and generation took 3.218 s and 10.303 s for d01, and 6.882 s and 10.686 s for d08.
- **92-94:** Attempts 92 and 93 returned 12 and eight candidates respectively and failed rationale grounding before generation. Attempt 94 returned eight candidates in 35.081 s and completed generation in 15.220 s.
- **95:** d10 returned 12 candidates in 19.622 s and completed generation in 12.590 s.
- **96-107:** Ran d01 through d12 sequentially on the same binary and model as attempt 95, without a reasoning override. Eleven passed. d02 returned one candidate and failed proposal validation with insufficientCandidates.
- **108:** Repeated d02 with proposal-15. Of 87 eligible places, the model proposed eight and passed proposal validation in 17.000 s. Generation took 11.457 s.
- **109-120:** Ran d01 through d12 sequentially with the same model and binary as attempt 108. All twelve passed, including d02. All eleven cases that passed attempts 96-107 passed again.

### Proposal tool order and latency

The 11 attempts that reached the model all called `get_profile`, `search_places`, and `get_menu` during proposal. The exact order of the first three logged attempts was profile, search, menu in eight runs (2–8 and 12). Attempts 9–11 inserted extra search calls before the menu call, including two rejected argument shapes in attempt 11. Attempt 1 never reached a tool call.

Attempt 12 spent 44.30 s on proposal and 23.81 s on generation. Proposal used two model turns to request data, then one to score it. The owner approved having the backend dispatch the three fixed reads through the gateway before asking the model to score. Preserve gateway authorization, real dispatch accounting, proposal grounding, confirmation and schedule validation. The approved prefetch is implemented in the current candidate below; attempts 15–30 measure it.

### Current candidate check

Attempts 31–32 repeated the handoff checks on Windows from clean commit `e7c1372` using the same eval binary (SHA-256 `0333adfdefe2430b0ebeb6405507f0b8fb3525f34243deb6d8f9ea2337ea0fa2`). The affected Go packages passed before the build. Both scorer runs passed. The group itinerary still visited only `p005` and `p012`, ending at 14:30. The open itinerary-quality issue remains.

The candidate adds two changes to the proposal prefetch. The backend reads the travel legs and the trip weather through the scoped gateway before the first draft. A draft with a stop that does not end after it starts goes to repair as `endNotAfterStart` before the mandatory checks.

| Check                                  | Result                                                                                  |
| -------------------------------------- | --------------------------------------------------------------------------------------- |
| Offline tests of the affected packages | Pass                                                                                    |
| Agent integration tests, PostgreSQL 18 | Pass — full Agent group on the final code                                               |
| Candidate binary SHA-256               | `c22c0803835c438c637fe1d620d4d107f3049c907255f5e726963f8dea85795e`                      |
| Source revision                        | `6ef7c33` with a modified worktree                                                      |
| `d01` live regression                  | 0 of 1 on the earlier model ID (attempt 21), 4 of 4 on the current one (23, 25, 27, 29) |
| `d08` live regression                  | 0 of 1 on the earlier model ID (attempt 22), 4 of 4 on the current one (24, 26, 28, 30) |

Attempts 27–30 ran on this binary after a hash check. Attempts 21–26 started after it was built at the same path, and their manifests do not record the binary hash. The current model ID is `devdoclang/gemini-3.8-flash`. Its eight runs each used no repair and no redundant tool call. Attempts 27–30 ran with `--debug` and show one model turn per stage, with 12.0–20.3 s on proposal and 5.1–25.8 s on generation. Three limits apply to this result:

- **Model ID:** both cases failed on the earlier model ID with the same prompts, and both passed every time on the current one. The results therefore depend on the model ID, and the effect of the code change alone is not established.
- **Sample:** four passes per case on one model ID are encouraging but do not show long-term stability.
- **Sparse `d08` plans:** all four passing plans visit only `p005` and `p012`, and end between 13:18 and 15:00 of a 10:00–19:00 window. In attempts 24, 26, 28 and 30, each traveler spends 50,000 VND against a lowest cap of 100,000 VND. The scorer requires at least one stop per day and does not measure how full a day is. The generation-6 instruction to leave out a stop that does not fit is a possible cause and remains untested.

## Phase 4 — Run the published development set

Use `levuphong2909/gemini-3.8-flash-high` with `proposal-15 / generation-12` and no explicit reasoning override as the Phase 4 baseline. Attempts 109-120 passed the twelve single-request checks. All three published dev-set batches passed.

### Batch 1 on commit `1ecba74`

**PASS.** The unchanged published scorer accepted all 12 plans. The batch had no missing plans, violations, or overspend.

| Metric                            |         Result |     Required |
| --------------------------------- | -------------: | -----------: |
| Valid plans                       |        12 / 12 |      12 / 12 |
| Correctly structured tool calls   | 90 / 90 (100%) | At least 80% |
| Scorer p90                        |       45.665 s |   Below 60 s |
| Slowest request                   | 47.476 s (d08) | At most 90 s |
| Maximum calls per request         |       10 (d10) |   At most 12 |
| Maximum repair rounds per request |        1 (d10) |    At most 2 |

| Case  | Active time (s) | Tool calls | Repairs | Stops |
| ----- | --------------: | ---------: | ------: | ----: |
| `d01` |          24.024 |          7 |       0 |     2 |
| `d02` |          31.965 |          8 |       0 |     3 |
| `d03` |          37.907 |          9 |       0 |     2 |
| `d04` |          45.665 |          7 |       0 |     3 |
| `d05` |          28.177 |          7 |       0 |     2 |
| `d06` |          31.102 |          7 |       0 |     1 |
| `d07` |          19.157 |          7 |       0 |     1 |
| `d08` |          47.476 |          7 |       0 |     2 |
| `d09` |          23.818 |          7 |       0 |     2 |
| `d10` |          33.892 |         10 |       1 |     4 |
| `d11` |          38.537 |          7 |       0 |     4 |
| `d12` |          20.503 |          7 |       0 |     1 |

d02 passed with eight candidates from 87 eligible places. Eleven requests produced a valid first draft. d10 completed after one repair. The scorer checks validity and does not score itinerary density. d06, d07 and d12 each returned one stop.

Evidence: `tests/evaluation/dev-run/phase4-1ecba74/first/` contains the runner log, manifest, plan and tool logs, and scorer report.

### Batch 2 on commit `1ecba74`

**PASS.** The unchanged published scorer accepted all 12 plans. All requests completed with no violations or overspend.

| Metric                            |         Result |     Required |
| --------------------------------- | -------------: | -----------: |
| Valid plans                       |        12 / 12 |      12 / 12 |
| Correctly structured tool calls   | 84 / 84 (100%) | At least 80% |
| Scorer p90                        |       36.915 s |   Below 60 s |
| Slowest request                   | 40.912 s (d04) | At most 90 s |
| Maximum calls per request         |              7 |   At most 12 |
| Maximum repair rounds per request |              0 |    At most 2 |

| Case  | Active time (s) | Tool calls | Repairs | Stops |
| ----- | --------------: | ---------: | ------: | ----: |
| `d01` |          23.558 |          7 |       0 |     3 |
| `d02` |          19.390 |          7 |       0 |     2 |
| `d03` |          32.184 |          7 |       0 |     2 |
| `d04` |          40.912 |          7 |       0 |     3 |
| `d05` |          31.665 |          7 |       0 |     2 |
| `d06` |          30.825 |          7 |       0 |     2 |
| `d07` |          31.434 |          7 |       0 |     3 |
| `d08` |          36.915 |          7 |       0 |     2 |
| `d09` |          24.157 |          7 |       0 |     2 |
| `d10` |          27.060 |          7 |       0 |     4 |
| `d11` |          36.000 |          7 |       0 |     1 |
| `d12` |          22.496 |          7 |       0 |     2 |

All 12 schedules passed on the first draft. d11 returned one stop.

Evidence: `tests/evaluation/dev-run/phase4-1ecba74/second/` contains the runner log, manifest, plan and tool logs, and scorer report.

### Batch 3 on commit `1ecba74`

**PASS.** The unchanged published scorer accepted all 12 plans. All requests completed with no violations or overspend.

| Metric                            |         Result |     Required |
| --------------------------------- | -------------: | -----------: |
| Valid plans                       |        12 / 12 |      12 / 12 |
| Correctly structured tool calls   | 89 / 89 (100%) | At least 80% |
| Scorer p90                        |       43.277 s |   Below 60 s |
| Slowest request                   | 48.856 s (d11) | At most 90 s |
| Maximum calls per request         |        9 (d09) |   At most 12 |
| Maximum repair rounds per request |        1 (d09) |    At most 2 |

| Case  | Active time (s) | Tool calls | Repairs | Stops |
| ----- | --------------: | ---------: | ------: | ----: |
| `d01` |          34.365 |          8 |       0 |     4 |
| `d02` |          25.833 |          8 |       0 |     2 |
| `d03` |          39.092 |          7 |       0 |     2 |
| `d04` |          43.277 |          7 |       0 |     2 |
| `d05` |          21.333 |          7 |       0 |     2 |
| `d06` |          31.438 |          7 |       0 |     3 |
| `d07` |          22.784 |          7 |       0 |     1 |
| `d08` |          43.125 |          7 |       0 |     2 |
| `d09` |          30.684 |          9 |       1 |     2 |
| `d10` |          28.217 |          8 |       0 |     4 |
| `d11` |          48.856 |          7 |       0 |     2 |
| `d12` |          17.853 |          7 |       0 |     1 |

Eleven schedules passed on the first draft. d09 completed after one repair. d07 and d12 each returned one stop.

Evidence: `tests/evaluation/dev-run/phase4-1ecba74/third/` contains the runner log, manifest, plan and tool logs, and scorer report.

### Three-batch PRD comparison

All three manifests match on clean commit `1ecba74`, model, profile, prompt revisions, and input hashes, including the scorer and holiday calendar. All three batches passed.

| Batch | Valid plans | Violating / over-budget plans | Correct tool calls | Scorer p90 (s) | Slowest request (s) | Max calls |   Repairs | Evidence                                          |
| ----- | ----------: | ----------------------------: | -----------------: | -------------: | ------------------: | --------: | --------: | ------------------------------------------------- |
| 1     |     12 / 12 |                         0 / 0 |     90 / 90 (100%) |         45.665 |      47.476 (`d08`) |        10 | 1 (`d10`) | `tests/evaluation/dev-run/phase4-1ecba74/first/`  |
| 2     |     12 / 12 |                         0 / 0 |     84 / 84 (100%) |         36.915 |      40.912 (`d04`) |         7 |         0 | `tests/evaluation/dev-run/phase4-1ecba74/second/` |
| 3     |     12 / 12 |                         0 / 0 |     89 / 89 (100%) |         43.277 |      48.856 (`d11`) |         9 | 1 (`d09`) | `tests/evaluation/dev-run/phase4-1ecba74/third/`  |

Every request passed in all three batches. Across the 36 requests, 263 of 263 tool calls had the correct structure. Two requests needed one repair each. Batch p90 ranged from 36.915 to 45.665 s, with an 8.750 s spread. The slowest request was d11 in batch 3 at 48.856 s. Each evidence directory contains the runner log, manifest, plans, tool log, and scorer report.

Plans varied in length across batches. The published scorer measures validity. It does not measure itinerary density or interest fit. The provider did not report model cost in the manifests.

- [x] After the single-request gate passes, run all 12 original requests once and score them with the unchanged published scorer. Require all 12 to complete and be valid, zero overspend, aggregate structure at least 80%, p90 below 60 seconds, and per-run ceilings of 12 attempted calls, 90 seconds, and two repairs.
- [x] Report timed and failed requests from the manifest alongside the scorer's latency, which is calculated from exported plans. Preserve the complete evidence for each attempt.
- Batch failure recovery was unnecessary for batch 1 because all 12 requests completed and passed.
- [x] Complete the PRD three-run comparison on the same commit, model, and published inputs.
- [x] Record the passing project-owned CI result separately from the development baseline.
- [x] Record held-out results as separate release evidence under the test strategy.

### PR 791 evaluation gate

The required Application CI Gate blocked PR 791 at head `f661c93`. The project scorer reported a missing plan for o09 after the proposal reached its processing limit. The [blocked run snapshot](../../../tests/evaluation/dev-run/pr791-f661c93/blocked-run.json) preserves the verdict.

Commit `3baa785` compacted proposal scoring for groups above eight travelers. Its [CI run](https://github.com/phatnguyen975/tripmind/actions/runs/50000947272) evaluated merge revision `0241a11` with `proposal-20 / generation-12` and `levuphong2909/gemini-3.8-flash-high`. The backend check and required gate both passed.

| Workload | Valid plans | Correct calls | p90 (s) | Slowest (s) | Max calls |
| --- | ---: | ---: | ---: | ---: | ---: |
| Published development | 12 / 12 | 87 / 87 | 46.343 | 50.066 | 9 |
| Project-owned | 10 / 10 | 72 / 72 | 44.878 | 50.657 | 9 |

Both sets had zero violations and zero over-budget plans. o09 completed in 50.657 s with seven tool calls. See the [passing run snapshot](../../../tests/evaluation/dev-run/pr791-3baa785/passing-run.json). This CI result covers the newer planner revision. The earlier three-batch comparison remains attributed to `1ecba74`.

## Phase 5 — Measure time to valid Save

- [ ] Use the same ten requests in Agent Mode and Manual Mode, alternating mode order. Collect request-open and valid-Save events, including user interaction, edits, and intermediate violations.
- [ ] Compute the median of the ten per-request Agent-to-Manual time ratios and require at most 0.5. Retain paired timings as evidence. The scorer's active processing time measures a different interval.

### Execution Guide and Mapping to `docs/manual-vs-agent.md`

1. **Select 10 requests and record them first:** Choose 10 requests (for example, `d01`–`d10` from `tests/evaluation/travel-eval/dev-set/requests.jsonl` with upcoming trip dates if needed, or custom requests). Record each request's ID, dates, daily hours, starting point, budget/caps, group, and source in **`docs/manual-vs-agent.md` → Section 1 (Ten Requests)**.
2. **Record participant metadata:** Before starting, record the deployment URL, submitted revision/tag, the named human participant, and whether they had seen the requests before in the header of **`docs/manual-vs-agent.md`**.
3. **Run all 10 requests in alternating order on the live deployment:**
   - Odd requests (`r01`, `r03`, `r05`, `r07`, `r09`): run **Agent Mode first**, then **Manual Mode**.
   - Even requests (`r02`, `r04`, `r06`, `r08`, `r10`): run **Manual Mode first**, then **Agent Mode**.
   - In each session, operate the deployed UI normally (including proposal confirmation, schedule edits, fixing validator violations, and retrying rejected Saves) until the first valid Save succeeds. Note the `sessionId` of each run.
4. **Extract raw server events (never use a stopwatch):** For each of the 20 sessions, retrieve the server-recorded `planning_events` / structured log lines from `planning_started` through the first `save_accepted` (including `draft_edited`, `inputs_changed`, `violations_observed`, `save_rejected`, and any failed attempts). Paste the sanitized raw lines under **`docs/manual-vs-agent.md` → Section 5 (Raw Server Event Lines)**.
5. **Run the verifier (`apps/web/tests/e2e/manual/paired-planning-time.mjs`):** Save the 10 pairs in `.agenix/paired-study.json` (following the schema in `apps/web/tests/e2e/manual/paired-planning-time-study.md`) and run:
   ```text
   node apps/web/tests/e2e/manual/paired-planning-time.mjs .agenix/paired-study.json
   ```
   Copy each pair's `agent.elapsedSeconds`, `manual.elapsedSeconds`, `ratio`, `violations`, and `agent.edits` into **`docs/manual-vs-agent.md` → Section 2 (Paired Results)**, and record the `medianRatio` and `qualified` verdict in **Section 3 (Summary and Verdict)**.
6. **Explain where the agent lost:** Identify at least one request where Agent Mode was slower or required more user edits than Manual Mode, and document why in **`docs/manual-vs-agent.md` → Section 4 (Where the Agent Lost)**.
