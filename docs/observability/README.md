# Observability evidence (PA5 criterion 3)

Collected on 2026-12-21 against the Render deployment (`https://tripmind-backend-ioks.onrender.com`) and the Grafana Cloud stack `https://loyalswamp1545.grafana.net`. How the dashboard and alerts were built: [grafana-setup.md](grafana-setup.md). Text for `PA5.md` and `ACCESS.md`: [pa5-additions.md](pa5-additions.md) and [access-additions.md](access-additions.md).

## Runs used as evidence

Eighteen Agent Mode runs on 2026-12-21, all `completed`, started with [scripts/generate-runs.sh](scripts/generate-runs.sh) from the public demo accounts in `PA3.md`. Times are UTC, read from the `Agent run finished` log lines in Loki. Raw script output: [evidence/runs.txt](evidence/runs.txt).

| Finished (UTC) | Run ID | Scope (account) | First date | Days | Start | Window | Budget (VND) | Active processing |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 12:50:45 | `6aa666b9-a4d4-4cfe-bcdc-a3d293c68272` | group (leader) | 2026-12-24 | 1 | p017 | 08:00–21:00 | group caps | 24.8 s |
| 12:55:07 | `a59ad5b7-e25e-4cf6-95ad-a6d2deb4ad94` | group (leader) | 2026-12-25 | 1 | p001 | 08:00–18:00 | group caps | 25.9 s |
| 12:55:42 | `6b81ac23-6527-4695-80c6-d0fa439d5ebf` | group (leader) | 2026-12-26 | 1 | p010 | 09:00–15:00 | group caps | 32.5 s |
| 12:56:11 | `84dd7573-e710-4a3e-a4c7-4d070a80e865` | group (leader) | 2026-12-27 | 1 | p020 | 10:00–22:00 | group caps | 25.5 s |
| 12:56:50 | `372c47ae-7923-4f3d-9895-c32091b41550` | group (leader) | 2026-12-28 | 1 | p005 | 08:00–12:00 | group caps | 32.3 s |
| 12:57:33 | `58d9342d-9170-460c-9886-370a19481345` | group (leader) | 2026-12-29 | 1 | p017 | 14:00–21:00 | group caps | 39.2 s |
| 12:58:12 | `e545ac02-c27d-479a-a47f-7b8394c69cbf` | group (leader) | 2026-12-30 | 1 | p024 | 17:00–19:00 | group caps | 31.1 s |
| 13:05:10 | `519202da-4d57-47fa-a9cd-d9a234f2ea61` | group (leader) | 2026-12-31 | 1 | p009 | 06:00–08:00 | group caps | 24.3 s (confirmed 6.5 min late, after the script's token expired) |
| 13:05:40 | `d0124edf-8f16-4acf-8902-da19e0f1e69d` | group (leader) | 2027-01-01 (holiday) | 1 | p015 | 12:00–14:00 | group caps | 24.8 s |
| 13:06:24 | `a43b9775-dcd8-48e1-ba10-8846e3ad3ff8` | group (leader) | 2027-01-02 | 1 | p018 | 08:00–21:00 | group caps | 41.2 s, 1 repair round |
| 13:18:34 | `5656f073-8c69-4c6c-bb9a-8c2b36c9384d` | individual (leader) | 2027-01-04 | 2 | p003 | 08:00–21:00 | 800,000 | 34.4 s |
| 13:19:18 | `8a14e107-b5c1-4e68-9bbd-67dd2cb53668` | individual (leader) | 2027-01-06 | 1 | p012 | 09:00–20:00 | 300,000 | 24.7 s |
| 13:20:08 | `598247c2-5bf5-4294-bd85-a6688243a508` | individual (leader) | 2027-01-08 | 3 | p007 | 08:00–22:00 | 1,500,000 | 46.8 s |
| 13:22:02 | `ff39175f-63d8-4403-b233-342b4c77b807` | individual (member1) | 2027-01-10 | 1 | p022 | 10:00–18:00 | 150,000 | 24.8 s |
| 13:22:30 | `cc458fed-103d-4762-a478-5d691b98c647` | individual (member1) | 2027-01-12 | 2 | p011 | 08:00–21:00 | 600,000 | 25.0 s |
| 13:22:56 | `6d74e1ef-9148-426a-ab36-2dd17a7fb0da` | individual (member1) | 2027-01-14 | 1 | p004 | 07:00–15:00 | 400,000 | 25.0 s |
| 13:23:23 | `1fb82f68-b58c-4b9b-b1ea-6564342e7bd4` | individual (member1) | 2027-01-16 | 2 | p019 | 13:00–22:00 | 1,000,000 | 24.7 s |
| 13:24:13 | `5d0eb561-b7f3-425d-829b-75364594b088` | individual (member1) | 2027-01-18 | 3 | p002 | 08:00–20:00 | 2,000,000 | 46.3 s |

Raw counters at 13:30 UTC: 18 finished runs, 4 repair rounds, 26 blocked violations, 100% of tool attempts with valid arguments, no limit exits, model errors or timeouts, and 6 allowance rejections (5 group, 1 individual). The dashboard's `increase()` panels show slightly less (for example 3 repairs and 15 violations over 2 h) because `increase()` cannot count a counter's first sample after it appears (see the risk below). Active processing: median 25.7 s, slowest 46.8 s (three-day trips take about 46 s). Spend: 5,596 micro-USD ≈ 0.0056 USD in total, ≈ 0.00031 USD per plan, against a cap of 1 USD per day. Model: `levuphong2909/gemini-3.8-flash-high`.

### Side effects on the demo accounts

- `PA3 Demo Group` reached its **10 group runs per day**, and `pa3-member1` its **5 individual runs per day**. Both reset at 00:00 Asia/Ho_Chi_Minh. A marker trying a group run on the same day gets `429 agent-daily-allowance-exhausted`.
- `pa3-leader` reached the **20 open plans** limit. All 18 sessions these runs opened were cancelled afterwards (13:39 UTC), leaving the leader's 2 older open plans. Cancelling does not remove runs, logs, traces or metrics.

## Check against the rubric (18–20 band)

| Requirement | Status | Evidence |
| --- | --- | --- |
| Log lines structured with level, time, service and ID | Met | `severity_text`, timestamp, `service_name=tripmind-backend`, `run_id` and `trace_id` on every agent run line |
| All log lines of a run found by one ID | Met | `run_id` filter, screenshot 02 |
| Trace shows each tool call as its own step with name and structure | Met | `planning.tool_attempt` spans with `tool` and `arguments_valid` |
| Tool call and repair durations visible in the trace | **Fixed in code, not deployed** | Up to this deployment every span was a zero-length root span (screenshot 03); the real duration was only in `duration_ms`. Branch `fix/telemetry-span-durations` makes each step span last as long as the step and nests it under a `planning.run` root span (see [Span fix](#span-fix)). Retake screenshot 03 after it is deployed. |
| Model calls show the model and tokens or cost | Met | `model`, `input_tokens`, `output_tokens`, `cost_micros` (screenshot 04) |
| Repair rounds and the final validator run in the trace | Met | `planning.repair` span and `validate_plan` tool spans in run `a43b9775…` |
| Dashboard: plans per hour, p50/p90, correct-structure share, repair rounds, blocked violations, limit exits, model errors and timeouts, spend against cap | Met | Screenshots 01 and 06 |
| One SLO written in `PA5.md` | **Text ready** | Paste from [pa5-additions.md](pa5-additions.md). |
| Alert on the SLO | Met | Rule `tripmind-plan-slo` (screenshot 05), plus alerts for limit exits, model errors or timeouts, and spend above 80% of the cap (screenshot 08) |
| Alert has fired at least once, with a notification or history time that matches the logs | Met (rehearsal) | Declared drill on 2026-12-21: firing 13:34:30 UTC, email notification 13:37:02 UTC, restored 13:38:42 UTC, over the runs listed above (see [Alert drill](#alert-drill), screenshots 09–11). |
| No API key, member name or email in readable logs | Met | 24 h Loki scan on 2026-12-21: 0 of 1,241 lines matched `@`, `tripmind.test`, `bearer`, `authorization`, `api key`, `glsa_`, `sk-` or `password`, or the display names of the four `PA3 Demo Group` members |
| Read-only access in `ACCESS.md` | **Text ready** | Paste from [access-additions.md](access-additions.md); a Viewer invite or account is still needed for the markers. |

## Other risks for the marking window

- **The Grafana Cloud stack is a trial with 14 days left on 2026-12-21.** It ends around 2027-01-04, after the marking window closes on 2026-12-31. Check what the stack keeps after the trial and whether retention covers the marking window.
- **`/version` on Render reports `revision: "dev"`**, and telemetry reports `service_version="dev"`. Criterion 1 wants the `pa5` commit hash shown.
- **First sample after an idle gap is under-counted.** Render's free tier sleeps. After a restart each counter starts again, and `increase()` misses its first increment, so the marker's own run can be missing from the dashboard totals. Fixed for counters by commit `757f034` once deployed (see [Counters start at zero](#counters-start-at-zero)). The histograms behind p50, p90 and the SLO keep this gap.
- **No environment label** separates production from a local backend that uses the same OTLP settings.

## Alert drill

**This was a rehearsal, injected on purpose.** No real run breached the 60-second objective, so on 2026-12-21 the SLO rule was tightened for five minutes to prove that the alert fires and notifies. Payload: [grafana/alert-rule-plan-slo-drill.json](grafana/alert-rule-plan-slo-drill.json).

| Time (UTC) | Event | Evidence |
| --- | --- | --- |
| 12:50–13:24 | 18 agent runs finish in 24–47 s | `Agent run finished` lines in Loki, table above |
| 13:30 | Email contact point `TripMind email` created; notification policy routes `team=tripmind` to it | Alerting → Contact points |
| 13:33:02 | Rule changed to `[DRILL] … within 30 s (1h)`: bucket `le="30"` in place of `le="60"`, label `drill=true` | Rule → Versions |
| 13:33:30 | Normal → Pending; ratio 0.529 (about 9.5 of 18 runs within 30 s, as interpolated by `increase()`) | Rule → History, screenshot 10 |
| 13:34:30 | Pending → Alerting (after the 1-minute pending period) | Screenshot 10 |
| 13:37:02 | Firing notification sent to `TripMind email` | Rule → Notifications, screenshot 11 |
| 13:38:42 | Rule restored to the real objective (60 s) | Rule → Versions |

The drill exercised the whole path: metric → rule → pending → firing → notification policy → email. The real rule is unchanged, so it fires only when fewer than 90% of plans finish within 60 seconds.

## Span fix

Branch `fix/telemetry-span-durations` (not yet merged or deployed). Commit `692a098` changes how run evidence becomes spans:

- A dispatch (tool, model call, repair, validation, cost check), a queue wait and a confirmation wait now start at `At − Duration` and end at `At`, so the waterfall shows how long each step took. Processing (cumulative) and checkpoints stay instantaneous.
- Each step span has the run's root span as its parent. The root span ID is derived from the run ID (`telemetry.RunSpanID`), so every process that handles a stage names the same parent.
- When the run ends, the backend records that root span, `planning.run`, from the start of its waits and processing to the end of the run, with the final state and timings.

Tests: `TestPlanningStepSpansLastAsLongAsTheStep`, `TestPlanningStepSpansNestUnderTheRunSpan`, `TestPlanningTerminalEventRecordsTheRunSpan` (`internal/bootstrap`) and `TestRunSpanIDIsStablePerRunAndValid` (`internal/adapters/telemetry`). Each failed before the change and passes after it.

## Counters start at zero

Commit `757f034` on the same branch adds 0 to every bounded series of the planning counters when the backend starts. Before it, a series appeared only with its first increment, which `increase()` cannot count. Render's free tier restarts the backend after each idle period, so the first run after a restart was missing from the dashboard totals and from the alerts. Test: `TestPlanningCountersStartAtZero`. The plan-time and queue-wait histograms are not started this way, because that would need a fake observation.
