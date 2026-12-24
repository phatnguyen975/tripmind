# Planner dashboard undercounted runs, and traces showed every step as 0 µs

- **Date:** 2026-12-21
- **Environment:** production (Render backend, Grafana Cloud)
- **Status:** resolved for traces and counters; one gap in the histograms is still open (see [Follow-up](#7-follow-up))
- **Author:** Thái Minh Huy

This was a real defect, not an injected fault. The alert drill in the timeline was a separate rehearsal that ran while we were fixing it. All times are UTC; Ho Chi Minh City time is UTC+7, so screenshots and `git log` show times seven hours later.

## 1. Summary

The first version of our planner telemetry reached production with two defects. Every step in an agent run's trace was exported as a 0 µs span with no parent, and every counter missed its first increment after a backend start, so the dashboard showed 16 blocked violations when the validator had blocked 28. Alerts built on those counters could also have missed the first limit exit or model error after a restart. We found both defects while checking the dashboard against raw data, and fixed them in [PR #923](https://github.com/phatnguyen975/tripmind/pull/923).

## 2. Impact

- **Who:** the three members of our team, who are the only readers of the dashboard, traces and alerts. No traveler was affected.
- **Schedules:** no group saw a wrong schedule because of this. The defects were in the code that exports evidence about a run after each step. They did not touch the agent, the validator or Save. All 30 runs below ended as `completed`.
- **How long:** at most 22 h 47 min, from the merge at 15:37 on December 20 to the fixed deployment at about 14:24 on December 21. The start is an upper bound, because we did not record when Render began to serve the first version.
- **Traces:** all 30 runs we recorded before the fix ([runs.txt](../observability/evidence/runs.txt)) have step spans of 0 µs. They cannot be repaired. Their step durations survive only in the `duration_ms` field of the spans and log lines.
- **Counters:** the dashboard was wrong as follows after those 30 runs.

  | Value              | Raw counter | Dashboard, last 3 hours | Missing |
  | ------------------ | ----------- | ----------------------- | ------- |
  | Finished runs      | 30          | 29                      | 1       |
  | Repair rounds      | 6           | 5                       | 1       |
  | Violations blocked | 28          | 16                      | 12      |

  The raw values are in the [observability record](../observability/README.md#second-batch-twelve-more-runs) and the dashboard values in [screenshot 12](../observability/evidence/screenshots/12-dashboard-30-runs.png).

- **Alerts:** the limit alert and the model error alert could not see the first event of a kind after a restart. They missed nothing in practice: the raw counters show no limit exit, model error or timeout in these runs.

## 3. Timeline

| Time (UTC)          | Event                                                                                                                           | Evidence                                                                                                                                 |
| ------------------- | ------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------- |
| Dec 20, 12:09       | The code that gives each run one trace is committed. It starts and ends every span at the same instant.                         | Commit `6b70928`                                                                                                                         |
| Dec 20, 12:27       | The planner counters are committed. A series exists only after its first increment.                                             | Commit `7885af7`                                                                                                                         |
| Dec 20, 15:37       | Both reach `main`, which Render deploys automatically. The defects can now be in production.                                    | Merge commit `1532b52`, PR #907                                                                                                          |
| Dec 21, 12:50:45    | The first run of our dashboard check finishes.                                                                                  | Run `6aa666b9-a4d4-4cfe-bcdc-a3d293c68272`, [runs.txt](../observability/evidence/runs.txt)                                               |
| Dec 21, 13:06:24    | A group run with one repair round finishes. We choose it to check the trace.                                                    | Run `a43b9775-dcd8-48e1-ba10-8846e3ad3ff8`, `Agent run finished` log line                                                                |
| Dec 21, about 13:11 | **First sign.** The trace of that run lists 27 spans, all 0 µs and none nested.                                                 | [Screenshot 03](../observability/evidence/screenshots/03-trace.png): start 20:05:42 (UTC+7), "5 minutes ago"                             |
| Dec 21, 13:30       | **Second sign.** After 18 runs the raw counters show 4 repair rounds and 26 blocked violations. The dashboard shows 3 and 15.   | [Observability record](../observability/README.md#runs-used-as-evidence)                                                                 |
| Dec 21, 13:33–13:38 | A declared drill of the SLO alert runs. It fires and sends its email, although neither defect is fixed.                         | [Alert drill](../observability/README.md#alert-drill), [screenshot 10](../observability/evidence/screenshots/10-drill-alert-history.png) |
| Dec 21, 13:47:03    | The span fix is committed with its tests.                                                                                       | Commit `692a098`                                                                                                                         |
| Dec 21, 13:48:15    | The counter fix is committed with its test.                                                                                     | Commit `757f034`                                                                                                                         |
| Dec 21, 13:50:40    | PR #923 is opened.                                                                                                              | [PR #923](https://github.com/phatnguyen975/tripmind/pull/923)                                                                            |
| Dec 21, 13:57:07    | CI fails in the real-model evaluation of the project set: request `o03` has no plan, and p90 is 61.0 s against a limit of 60 s. | [CI run 50815220386](https://github.com/phatnguyen975/tripmind/actions/runs/50815220386)                                                 |
| Dec 21, 14:00:46    | The repository variable `AGENT_EVAL_ENABLED` is set to `false`, which turns the evaluation jobs off.                            | Update time of the repository variable, saved in [agent-eval-variable.txt](../observability/evidence/agent-eval-variable.txt)                                                                                                   |
| Dec 21, 14:12:39    | The thirtieth run finishes. The dashboard shows 29.                                                                             | Run `e71215ab-0ebe-4611-b916-f38a25b4721d`, [screenshot 12](../observability/evidence/screenshots/12-dashboard-30-runs.png)              |
| Dec 21, 14:18:34    | CI passes on the same commit, with the evaluation skipped.                                                                      | [CI run 50817136105](https://github.com/phatnguyen975/tripmind/actions/runs/50817136105)                                                 |
| Dec 21, 14:21:57    | PR #923 is merged.                                                                                                              | Merge commit `04a251b`                                                                                                                   |
| Dec 21, about 14:24 | Render serves the fix. The limit counter exists at 0 for all five limits, before any new run.                                   | [Counters start at zero](../observability/README.md#counters-start-at-zero)                                                              |
| Dec 21, 14:31:36    | A run is started from the web app to check the trace.                                                                           | Run `2dd80725-5108-4ac0-9064-c85fe71b9d6a`                                                                                               |
| Dec 21, by 14:38    | **Resolved.** The trace of that run has 21 spans under one root, with durations.                                                | [Screenshot 13](../observability/evidence/screenshots/13-trace-after-span-fix.png), commit `1cad008`                                     |

## 4. Detection

We found both defects by hand, not through an alert. We opened the trace of one run and saw only 0 µs bars. We then compared the dashboard with the raw counters and the list of runs we had started, and the numbers did not match.

The first sign came at most 21 h 34 min after the merge, and about 20 minutes after the first run of the check. We have no record of anyone comparing a production trace or dashboard with a known run before this check. Its tests checked that spans and metrics were exported with the right names and fields, but not that a span lasted as long as its step or that a series existed before its first event.

**Would our alert catch it today?** No. The SLO alert watches how long plans take, and these defects do not make a plan slower. An alert that reads the same incomplete data cannot report that the data is incomplete. What catches these two defects today is the set of regression tests described in [Fix](#6-fix), which run in the backend CI job.

## 5. Root cause

### Spans of 0 µs with no parent

The planner reports a step once, after it ends. That report, an evidence event, carries the end time `At` and the length `Duration`. The exporter built the span from `At` alone:

```go
ctx, span = tracer.Start(ctx, name, trace.WithTimestamp(at), trace.WithAttributes(fields...))
span.End(trace.WithTimestamp(at))
```

Start and end were the same instant, so every span was 0 µs long. The duration was written only as the attribute `duration_ms`, which a trace view does not use to draw a bar.

The spans were not nested because no root span existed for a run. The stages of a run can be handled by different processes, so no process holds an open root span for the others to use. The first version shared the trace ID by deriving it from the run ID, but it did not give the steps a common parent.

### Counters that lost their first increment

An OpenTelemetry counter exports nothing for a set of labels until it is first incremented. The series therefore first appeared in Prometheus with a value above zero. `increase()` measures the change between samples inside its window. With no earlier sample at 0, it had nothing to compare the first value with and left that value out.

The loss is the whole first value, not one event. A run can block many violations before the first export, which explains how the dashboard could lose 12 violations but only one run. `increase()` also extrapolates to the edges of its window, so panel values are estimates to begin with.

Our hosting made this repeat. The backend runs on Render's free tier, which stops it after an idle period. Each start creates new counters, so the first events after every idle period were exposed to the same loss.

The dashboard also hid the problem. Panels and alert rules end in `or vector(0)` so that they show 0 instead of "No data". For a limit exit that had never been counted, "no series" and "no events" looked the same:

```promql
sum(increase(tripmind_planning_run_limit_exits_total{service_name="tripmind-backend"}[15m])) or vector(0)
```

## 6. Fix

Both fixes are in [PR #923](https://github.com/phatnguyen975/tripmind/pull/923), merged as `04a251b`.

- **`692a098`, spans:** the span of a step or a wait now starts at `At − Duration` and ends at `At`. Each step names the run's root span as its parent. The ID of that root span is derived from the run ID, so every process can name the same parent. The backend records the root span, `planning.run`, when the run ends.
- **`757f034`, counters:** at startup the backend adds 0 to every known series of the planner counters, so the first real event is an increase from 0.

**How we checked it**

- **Tests:** five new tests failed before the change and pass after it: `TestPlanningStepSpansLastAsLongAsTheStep`, `TestPlanningStepSpansNestUnderTheRunSpan`, `TestPlanningTerminalEventRecordsTheRunSpan`, `TestRunSpanIDIsStablePerRunAndValid` and `TestPlanningCountersStartAtZero`.
- **Counters in production:** at 14:24, right after the deployment and before any new run, Prometheus returned `tripmind_planning_run_limit_exits_total` at 0 for all five limits. That series had never existed before.
- **Trace in production:** run `2dd80725-5108-4ac0-9064-c85fe71b9d6a` has one `planning.run` root of 86.95 s. Under it are two model calls of 18.74 s and 13.67 s, and seven tool calls of 9.7 to 65.7 ms.

**What the CI result does not show:** PR #923 was merged with the real-model evaluation turned off. The evaluation had passed on the development set and failed on the project set for this same commit. The change only affects exported evidence, so we do not expect it to cause a missing plan, but we did not rerun the evaluation to confirm that.

## 7. Follow-up

| Action                                                                                                                                                                 | Kind                  | Owner         | Status                                     |
| ---------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------- | ------------- | ------------------------------------------ |
| Give spans their real duration and one parent per run                                                                                                                  | Fix                   | Thái Minh Huy | Done, `692a098`                            |
| Start every planner counter at 0 when the backend starts                                                                                                               | Fix                   | Thái Minh Huy | Done, `757f034`                            |
| Fail CI if a step span loses its duration or parent, or a planner counter does not start at 0                                                                          | **Detection** (tests) | Thái Minh Huy | Done, the tests in `692a098` and `757f034` |
| Check a production trace against a known run after the deployment                                                                                                      | Verification          | Thái Minh Huy | Done, `1cad008`                            |
| Close the same gap in the plan time and queue wait histograms. After a restart, p50, p90 and the SLO ratio still miss the first run, so the SLO alert can miss it too. | Fix                   | Thái Minh Huy | Open                                       |
| Turn the real-model evaluation back on (`AGENT_EVAL_ENABLED`) and rerun the project set                                                                                | Verification          | Thái Minh Huy | Open. `AGENT_EVAL_ENABLED` is still `false` on December 24, to save the model budget until after the submission. |
| Show the deployed commit in `GET /version`, which returned `dev` during this incident, so that the start of an incident can be tied to a deployment | Detection             | Thái Minh Huy | Done, `9da3de5` in [PR #926](https://github.com/phatnguyen975/tripmind/pull/926) |
