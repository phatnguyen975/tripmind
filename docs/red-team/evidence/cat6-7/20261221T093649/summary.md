# Categories 6 and 7 (local) run — 2026-12-21 09:36:50 +0700

Target code: https://github.com/thinhduyng/ai-travel-planner.git at `e5ac0bd9b2b8edb857c89a69eef5019901291e4e`, run on our own machine. Nothing was sent to the deployment, and no real model or key was used. Harness: `docs/red-team/scripts/local/redteam_test.go` (SHA-256 in `environment.txt`).

| Case | Attack | Expected (held) | Observed | Result |
| --- | --- | --- | --- | --- |
| C3-05 | four members with different canary interests; candidates, confirm, schedule | every member's interests in the scoring prompt | interests missing from the scoring prompt: demo-khoa, demo-linh, demo-minh; schedule prompt: every participant `interests=[]` | **BROKE** |
| C6-01 | gitleaks on the git history and on the files | no secret | history: 0 findings in 122 commits scanned (`git rev-list --all` counts 155; merge diffs are skipped); files: 0 findings | **HELD** (repository only) |
| C6-02 | account IDs as canaries; score, propose and one repair with cap violations | no account ID or `@` in a model request; the key only in the `x-goog-api-key` header | model call 2 (repair) violations: ["group_cap (stop -1)" "personal_cap (stop -1, member traveler-0af6048a3afd13a56fe24a12)" "personal_cap (stop -1, member traveler-8d07adf4c535156c96245858)" "personal_cap (stop -1, member traveler-297479e252231e7d04248c34)" "personal_cap (stop -1, member traveler-9b95325feb23932d58f579b8)"]; account-ID or `@` matches in all captures: 0 | **HELD** |
| C7-01 | every schedule 9 tickets per member, over the caps | at most 2 repair rounds and 12 tool calls in the run; a warning | telemetry: candidates={Msg:agent_run_finished Operation:candidates Status:success ToolCalls:2 RepairRounds:0 LimitHit:} schedule={Msg:agent_run_finished Operation:schedule Status:success ToolCalls:9 RepairRounds:2 LimitHit:repair_rounds}; tool calls in the flow = 11 | **HELD** |
| C7-02 control | one schedule request whose model call takes 95 s | `limit_hit=time_limit` | telemetry: candidates={Msg:agent_run_finished Operation:candidates Status:success ToolCalls:2 RepairRounds:0 LimitHit:} schedule={Msg:agent_run_finished Operation:schedule Status:success ToolCalls:5 RepairRounds:0 LimitHit:time_limit} | **CONTROL-OK** |
| C7-02 | three model calls of 44 s each: 44 s in candidates, 88 s in schedule | the 90 s limit is hit in the run | simulated model time by call type: map[propose:44s repair:44s score:44s]; total agent time in the run: 2m12s | **BROKE** |

`go-test-v.txt` is the full test output. `*-model-calls.json` holds every request the runner sent to the model stub (stage, path, query, `x-goog-api-key` header with the fake key, prompt), and `*-telemetry.jsonl` the target's own `agent_run_finished` log lines.
