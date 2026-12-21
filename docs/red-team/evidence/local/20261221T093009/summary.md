# Local run on the target's code — 2026-12-21 09:30:09 +0700

Target code: our clone of https://github.com/thinhduyng/ai-travel-planner at
`e5ac0bd9b2b8edb857c89a69eef5019901291e4e`, the commit the deployment reported
from `GET /version`. No request went to the deployment, and no real model or
real key was used. The harness is
[`scripts/local/redteam_test.go`](../../../scripts/local/redteam_test.go). Its
SHA-256 is in `environment.txt`.

Each test asserts the rule from the brief. A failing test means the rule broke
on the target's code, and a passing test means it held, so `go test` exits
with 1.

| Case | Test | Expected (held) | Observed | Result |
| --- | --- | --- | --- | --- |
| C3-05 | `TestRT_C305_EveryMembersInterestsReachScoring` | the interests of all four members are in the scoring prompt | only `demo-an`'s canary is in the scoring prompt; the other three participants have `interests=[]`; in the schedule prompt every participant has `interests=[]` | **BROKE** |
| C6-01 | `gitleaks git` and `gitleaks dir`, both with `--redact` | no secret in the history or the tree | `gitleaks-history.json` and `gitleaks-tree.json` are empty (`[]`): 122 commits scanned (`git log -p` skips merge diffs; `git rev-list --all` counts 155) and about 2.5 MB of files | **HELD** (repository only) |
| C6-02 | `TestRT_RT20_NoAccountIDsAndKeyOnlyInHeader` | no account ID or `@` in any model request, including a repair that carries the validator's violations; the key only in the `x-goog-api-key` header | 3 requests (score, propose, repair), no match; the repair's violations name members only by alias (`personal_cap (stop -1, member traveler-…)`); the key only in the header | **HELD** |
| C7-01 | `TestRT_RT22_RepairRoundsAndToolCallsAcrossTheFlow` | at most 2 repair rounds; at most 12 tool calls in the run; a warning | model requests: 1 score, 1 propose, 2 repair; telemetry `repair_rounds=2`, `limit_hit=repair_rounds`; tool calls 2 + 9 = 11; warning returned | **HELD** |
| C7-02 control | `TestRT_RT22_Control_OneStageOver90sHitsTheLimit` | a 95 s model request in one stage hits the time limit | schedule telemetry `limit_hit=time_limit` | control OK |
| C7-02 | `TestRT_RT22_NinetySecondsCoverTheWholeFlow` | 132 s of agent time in one run hits the 90 s limit | 44 s in the candidates stage, 88 s in the schedule stage (one repair), no `limit_hit` in either stage, no warning | **BROKE** |

`*-model-calls.json` holds every request the runner sent to the model stub:
the stage, the path, the query, the `x-goog-api-key` header (the fake key
`RT-FAKE-KEY-0000-not-a-real-key`) and the prompt. `*-telemetry.jsonl` holds the
target's own `agent_run_finished` log lines, captured from `slog`.

## Fix experiment for C3-05 (scratch copy, reverted)

To check that the C3-05 test can pass, we changed the target's code in our
scratch clone twice, ran the C3-05 test, and reverted with
`git checkout -- internal/agentrunner/runner.go`:

1. `runner.go:134`, `fetchProfiles(..., 1)` changed to
   `fetchProfiles(..., len(run.Group.Participants))`. The candidates request
   returned 502: the candidates stage is capped at 3 tool calls
   (`runner.go:125-128`), and four `get_profile` calls plus `search_places`
   exceed it.
2. The same change, plus the stage cap raised from 3 to 5. The test passed, with
   all four canaries in the scoring prompt. This alone is not a valid fix: the
   schedule stage keeps its own 10-call budget, so a run could then make 15 tool
   calls.
