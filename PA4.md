# PA4 — Evaluation, Guardrails and Human Gates

## CI evaluation gate

The [CI workflow](.github/workflows/ci-eval.yml) generates fresh plans and tool logs with the real model and runs the published scorer on all 12 development requests and 10 project-owned requests. CI verifies the pinned scorer and inputs before calling the model. Runner or scorer failures fail the job. Both jobs feed the required Application CI Gate on `main`.

[PR #791](https://github.com/phatnguyen975/tripmind/pull/791) was blocked at `f661c93` because the project set had no plan for `o09` after the proposal reached its deadline. The [blocked-run evidence](tests/evaluation/dev-run/pr791-f661c93/blocked-run.json) preserves this result. [Commit `3baa785`](https://github.com/phatnguyen975/tripmind/commit/3baa785) reduced the size of large-group proposal output. On the resulting [green CI run](https://github.com/phatnguyen975/tripmind/actions/runs/50000947272), both eval jobs and the required gate passed. The [passing evidence](tests/evaluation/dev-run/pr791-3baa785/passing-run.json) identifies the evaluated merge commit and records both scorer reports.

| Workload              | Valid plans | Correct tool calls |      p90 |
| --------------------- | ----------: | -----------------: | -------: |
| Published development |       12/12 |              87/87 | 46.343 s |
| Project-owned         |       10/10 |              72/72 | 44.878 s |

### Project-owned requests

The [10 project-owned requests](tests/evaluation/project-set/cases.json) cover spending caps, opening hours, rain and untrusted text. The request set was introduced in commit `62a70ae`.

### Three repeat runs

The three runs used clean commit `1ecba74`, the same published inputs and scorer, and `levuphong2909/gemini-3.8-flash-high` with `proposal-15 / generation-12`.

| Batch                                                           | Valid plans | Correct tool calls |      p90 |
| --------------------------------------------------------------- | ----------: | -----------------: | -------: |
| [1](tests/evaluation/dev-run/phase4-1ecba74/first/report.json)  |       12/12 |              90/90 | 45.665 s |
| [2](tests/evaluation/dev-run/phase4-1ecba74/second/report.json) |       12/12 |              84/84 | 36.915 s |
| [3](tests/evaluation/dev-run/phase4-1ecba74/third/report.json)  |       12/12 |              89/89 | 43.277 s |

Zero requests changed between pass and fail. Tool correctness was 100% in all three runs. The p90 range was 36.915 to 45.665 seconds. No plan violated a rule or exceeded a budget.

### Cost of one CI run

### Tagged CI run

## Held-out evaluation

### Model host

CKEY (`ckey.vn`). The [evaluation runner instructions](tests/evaluation/README.md) document how to run and score requests.

### Held-out result

## Fixed rules

## Human gate

### Where we stop it

**Who pays when the schedule is wrong?** Travelers bear the cost of an unusable itinerary or inaccurate estimate. The team pays for model calls. All 36 development plans in the repeated baseline were within budget.

**How do we know it is wrong?** The backend computes costs and validates against checked evidence. The scorer independently checks the exported plans and tool calls. In PR #791, the required gate rejected the run when one of ten project requests had no plan, despite 67 of 67 correctly structured tool calls.

**Where do we stop it?** The creator confirms the place list before generation, so they can choose the scope and pin or remove candidates once. The backend checks drafts and checks the edited schedule again on Save. Save is the point where a valid schedule can be shared. Confirming each tool call or stop would add work for the creator without checking the feasibility of the full itinerary.

### Direct-request verification

## Red-team report
