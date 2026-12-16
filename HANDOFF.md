# Handoff: agent planning quality (FEAT-007)

Resume checkpoint for a new session, recorded December 16, 2026.

| Item         | Value                                                                                                    |
| ------------ | -------------------------------------------------------------------------------------------------------- |
| Branch       | `fix/agent-planning-prefetch`, started from `fix/agent-planning-eval` at `6ef7c33`                       |
| Plan         | [planning-quality-plan.md](docs/features/FEAT-007/planning-quality-plan.md), Phase 3                     |
| State        | `d01` and `d08` pass on one model ID. The build is not qualified because the `d08` plans are too sparse  |
| Next action  | Change the generation prompt to `generation-7`, then run one `d01` and `d08` pair                        |

## Start a session

Check out the branch, then paste this into the new session:

```text
Use the context-priming skill with HANDOFF.md as the resume checkpoint. Read the
files under "Read first", check the branch and the latest commit, and summarize
the current state, open problems and next action. Then start with step 1 under
"Run next". Ask me before any paid live run.
```

## Read first

1. [AGENTS.md](AGENTS.md): project rules.
2. [planning-quality-plan.md](docs/features/FEAT-007/planning-quality-plan.md): Phase 3, the Attempts table, and "Current candidate check".
3. [agent_generation_stage.go](apps/backend/internal/modules/planning/agent_generation_stage.go): the generation prompt, the backend reads, and the repair loop.
4. [agent_draft_check.go](apps/backend/internal/modules/planning/agent_draft_check.go): the checks that run before any cost or validation call.
5. [agent_proposal_stage.go](apps/backend/internal/modules/planning/agent_proposal_stage.go): the proposal prompt and its backend reads.
6. [Evaluation README](tests/evaluation/README.md): the runner and scorer.

## Results so far

| Attempts | Prompts                    | Model ID                                | `d01`       | `d08`       |
| -------- | -------------------------- | --------------------------------------- | ----------- | ----------- |
| 13–14    | proposal-10 / generation-5 | `phamhuyhoang28072005/gemini-3.8-flash` | 1 of 1 pass | 0 of 1 pass |
| 15–20    | proposal-11 / generation-5 | `phamhuyhoang28072005/gemini-3.8-flash` | 2 of 3 pass | 0 of 3 pass |
| 21–22    | proposal-11 / generation-6 | `phamhuyhoang28072005/gemini-3.8-flash` | 0 of 1 pass | 0 of 1 pass |
| 23–30    | proposal-11 / generation-6 | `devdoclang/gemini-3.8-flash`           | 4 of 4 pass | 4 of 4 pass |

In attempts 23–30, every run had 7 of 7 correct tool calls, no repair and no violation. `d01` took 17.5–44.7 s with 6 or 7 stops. `d08` took 19.8–26.9 s with 2 stops.

### What the results show

- **The model ID matters.** With the same prompts, both cases failed on the earlier model ID and passed on the current one. Do not credit the improvement to the code alone.
- **`d08` plans are too sparse.** All four visit only `p005` and `p012` and end between 13:18 and 15:00, in a 10:00–19:00 window. Each traveler spends 50,000 VND against a lowest cap of 100,000 VND. The scorer accepts one stop per day, so it does not report this.
- **The cause is not confirmed.** The `generation-6` line "Leave out a stop that does not fit" is a suspect.

## What changed on this branch

- **`proposal-11`:** the backend reads the profile, places and menus before the first model turn. The model gets no tools in this stage.
- **`generation-6`:** the backend reads all travel legs and the trip weather before the first draft. It skips this when too few tool calls remain, or when a run resumes at a repair. The model can still call the generation tools.
- **Reversed stops:** a stop that does not end after it starts goes to repair as `endNotAfterStart`, before `compute_cost` and `validate_plan`. The repair prompt gives the code and stop number, but not the rejected draft.
- **Tests:** unit and PostgreSQL integration tests follow the new call order and counts.

## Evidence

- **In Git:** the Attempts table in the plan lists every run with its timing, calls, repairs, tokens and evidence directory.
- **Raw files, not in Git:** attempts 13–30 are in `.agenix/evaluation/single/request-*/` on the machine that ran them. Ask its owner for `evidence-attempts-13-30.tar.gz`, and extract it into `.agenix/evaluation/`.
- **Inside each directory:** `report.json` has the scorer verdict, `out/manifest.json` the model, prompts, time and outcome, `out/plans.jsonl` the plan, `out/tool-log.jsonl` the calls, and `out/run-evidence.jsonl` the repairs.
- **Useful starting points:** `request-ra6RRr` is a sparse `d08` pass, `request-FHHXul` a `d01` travel-time failure, and `request-as7WZL` a draft with reversed stops.
- **Not retained:** the manifests do not record the binary hash, and the debug output of these runs is not in the directories. Save both for new runs.

## Run next

1. Change the generation prompt so that stops fill the day while open places and budget remain, and a stop is dropped only when it cannot fit. Set the revision to `generation-7`, and update the two assertions in [planning_agent_proposal_test.go](apps/backend/internal/bootstrap/planning_agent_proposal_test.go).
2. Run the offline tests, commit, and build once.
3. With approval for paid calls, run `d01` once, then `d08` once, on that build. Keep the model ID `devdoclang/gemini-3.8-flash` so the results compare with attempts 23–30. Stop on HTTP 404.
4. Add both runs to the Attempts table, including failures, with the number of stops and the last end time.
5. Choose the next step from the result:
   - **Both pass with fuller plans:** continue the Phase 3 checklist with `d04` or `d12`.
   - **`CLOSED` or `TRAVEL_TIME` returns:** consider letting the backend calculate stop times. This is a design change, so agree on it first.

### Commands

Set your own `AGENT_MODEL_*` values in `apps/backend/.env`, which Git ignores. The bundle suffix also depends on the endpoint, so it can differ from `a0b25adffab06775`. From `apps/backend`:

```bash
# Offline tests. The second command needs Docker.
go test ./internal/modules/planning/... ./internal/evaluation ./cmd/eval ./internal/bootstrap ./internal/adapters/model
go test -tags integration -count=1 -timeout 20m ./tests/integration/planning/ -run Agent

# Build. On Windows, use bin/tripmind-eval.exe here and below.
go build -o bin/tripmind-eval ./cmd/eval

# One paid live run. Use d08 for the second.
node ../../tests/evaluation/run-one.mjs bin/tripmind-eval d01 ../../tests/evaluation/travel-eval/dev-set/requests.jsonl ../../tests/evaluation/dev-data ../../data/vn-public-holidays/2026/holidays-VN-2026-r1.json --debug
```

[environment.agenix.json](environment.agenix.json) prohibits agents from calling external providers, so a session needs explicit approval for each paid run.

## Checks on this code

- **Unit tests:** the affected packages passed.
- **Integration tests:** the full Agent group passed on PostgreSQL 18.
- **Lint:** one `errcheck` finding in `cmd/eval/dev_repair_test.go` (`defer log.Close()`) predates this branch.
