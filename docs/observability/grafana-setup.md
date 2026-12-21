# How the Grafana dashboard and alerts were built

This note records how the PA5 observability views were added to Grafana Cloud on 2026-12-21. Use it to rebuild or change them. The JSON files in [grafana/](grafana/) are the exact payloads that were sent.

## Where things are

| Item | Location |
| --- | --- |
| Grafana stack | `https://loyalswamp1545.grafana.net` (Grafana Cloud trial on 2026-12-21, 14 days left) |
| Dashboard | Folder **TripMind** → **TripMind — Agent planner (PA5)**, UID `tripmind-planner`, `/d/tripmind-planner` |
| SLO alert rule | Folder **TripMind**, group `tripmind-slo` (evaluated every 1 m), UID `tripmind-plan-slo` |
| Supporting alert rules | Folder **TripMind**, group `tripmind-planner` (every 1 m): `tripmind-limit-exits`, `tripmind-model-errors`, `tripmind-spend-cap` |
| Data sources | `grafanacloud-prom` (metrics), `grafanacloud-logs` (Loki), `grafanacloud-traces` (Tempo) |
| Telemetry source | Backend service `tripmind-backend`, exported over OTLP/HTTP (`OTEL_EXPORTER_OTLP_ENDPOINT` and `OTEL_EXPORTER_OTLP_HEADERS` in the backend environment) |

The backend sends telemetry by itself. Nothing in Grafana had to be configured for data to arrive. Only the dashboard, the folder and the alert rule were added by hand.

## Signals the backend exports

Metric names as Prometheus stores them (from `apps/backend/internal/bootstrap/planning_metrics.go`):

| Rubric item | Metric | Labels |
| --- | --- | --- |
| Plans per hour | `tripmind_planning_runs_finished_total` | `state` |
| Plan time p50 / p90 | `tripmind_planning_run_active_processing_seconds_bucket` (buckets 5…90 s) | `le` |
| Tool calls with correct structure | `tripmind_planning_tool_attempts_total` | `operation`, `arguments_valid` |
| Repair rounds | `tripmind_planning_repair_rounds_total` | — |
| Violations the validator blocked | `tripmind_planning_violations_blocked_total` | — |
| Runs stopped by the 12-call or 90 s limit | `tripmind_planning_run_limit_exits_total` | `limit` |
| Model errors | `tripmind_planning_model_errors_total` | `failure_kind` |
| Timeouts | `tripmind_planning_dispatch_timeouts_total` | `operation` |
| Agent allowance rejections | `tripmind_planning_quota_events_total` | `event_type`, `scope` |
| Queue wait | `tripmind_planning_run_queue_delay_seconds_bucket` | `le` |
| Model spend and cap | `tripmind_planning_model_spend_total`, `tripmind_planning_model_spend_cap` (both micro-USD) | `period` on the cap |
| Tokens | `tripmind_planning_model_tokens_total` | `kind` (`input`, `output`) |

Up to this deployment, a counter appeared in Prometheus only after it was first incremented, so `..._limit_exits_total`, `..._model_errors_total` and `..._dispatch_timeouts_total` did not exist until a run hit one. The panels add `or vector(0)` so they show 0 rather than "No data". Commit `757f034` starts every bounded counter series at 0 when the backend starts.

Logs (Loki, `service_name="tripmind-backend"`) carry `severity_text`, the timestamp, `service_name`, `service_version` and, for agent runs, `run_id`, `trace_id`, `span_id`, `kind`, `operation`, `tool`, `arguments_valid`, `duration_ms`, `model`, `input_tokens`, `output_tokens` and `cost_micros`.

Traces (Tempo) use the run ID without dashes as the trace ID. Each tool attempt (`planning.tool_attempt`), model call (`planning.model_call`), repair (`planning.repair`), checkpoint and the final `validate_plan` is its own span with the same attributes.

## Steps

All calls were made from a browser tab signed in to the stack. The tab's session cookie authorises same-origin `fetch` calls to the Grafana HTTP API, so no service-account token was created. A service-account token with the Editor role works the same way with `Authorization: Bearer <token>`.

1. **Checked what already existed.** `GET /api/search?type=dash-db`, `GET /api/v1/provisioning/alert-rules`, `GET /api/datasources` and `GET /api/v1/provisioning/contact-points` showed only the Grafana Cloud default dashboards and rules. There was no TripMind dashboard or SLO rule, and the only contact point was `grafana-insight-processor` (webhook). The default notification policy's receiver was `empty`.
2. **Checked the data arrived.** Prometheus label values (`/api/v1/label/__name__/values`) listed the `tripmind_planning_*` metrics. Loki `service_name` values listed `tripmind-backend`. Tempo returned the trace of a known run.
3. **Generated traffic.** [scripts/generate-runs.sh](scripts/generate-runs.sh) does not sign in by itself. It reads an access token from `$S/tok` (obtained with `POST /accounts/session` for the public `pa3-leader@tripmind.test` demo account), then for one run: creates a group Agent Mode planning session for `PA3 Demo Group` with `POST /planning-sessions`, starts a run with `POST /planning-sessions/{id}/agent-runs`, confirms the selection when `actions.confirmSelection` turns true, and polls until the state is `completed`, `limited`, `failed` or `cancelled`. Ten runs were made between 12:50 and 13:06 UTC, listed in [evidence/runs.txt](evidence/runs.txt). The access token lasts about 15 minutes; sign in again between batches.
4. **Created the folder.** `POST /api/folders` with `{"uid":"tripmind","title":"TripMind"}`.
5. **Created the dashboard.** `POST /api/dashboards/db` with `{"dashboard": <grafana/dashboard-tripmind-planner.json>, "folderUid": "tripmind", "overwrite": true}`. The dashboard has a `run_id` text-box variable. The bottom row shows every Loki line of that run (`{service_name="tripmind-backend"} | run_id="$run_id"`) and a Tempo span table (`{ span.run_id = "$run_id" }`).
6. **Created the SLO alert rule.** `POST /api/v1/provisioning/alert-rules` with header `X-Disable-Provenance: true`, so it stays editable in the UI, and body [grafana/alert-rule-plan-slo.json](grafana/alert-rule-plan-slo.json). Grafana requires `__dashboardUid__` and `__panelId__` together, so the dashboard panels were given IDs and the rule points at panel 5 (the SLO stat).

7. **Added supporting alerts and panels.** Three more rules were created the same way in group `tripmind-planner`. Each fires when its 15-minute (or 24-hour) query passes the threshold, and treats no data as 0:
   - [grafana/alert-rule-limit-exits.json](grafana/alert-rule-limit-exits.json): any run ended by the 12-call or 90-second limit.
   - [grafana/alert-rule-model-errors.json](grafana/alert-rule-model-errors.json): any model error or dispatch timeout.
   - [grafana/alert-rule-spend-cap.json](grafana/alert-rule-spend-cap.json): spend over the last 24 hours above 80% of the daily cap.

   The dashboard got a last row, **Allowance and queue**: allowance rejections by scope (the raw counter since the backend started, because `increase()` hides a counter's first sample) and queue wait p50 and p90.
8. **Generated more traffic.** Eight more runs used `SCOPE=individual`, because the group had used its 10 runs for the day. Three ran as `pa3-leader` and five as `pa3-member1` (`TOKFILE` pointing at that account's token, `CANCEL=1` to cancel each session after its run). The fifth argument sets the number of consecutive days (1–3 were used).

To rebuild after a change, edit the JSON file and send the same request again (`overwrite: true` for the dashboard; `PUT /api/v1/provisioning/alert-rules/tripmind-plan-slo` for the rule).

## SLO and alert definition

- **SLO:** at least 90% of agent runs finish active processing within 60 seconds, measured over a rolling hour.
- **Query (A):** `sum(increase(tripmind_planning_run_active_processing_seconds_bucket{service_name="tripmind-backend",le="60"}[1h])) / sum(increase(tripmind_planning_run_active_processing_seconds_count{service_name="tripmind-backend"}[1h]))`
- **Reduce (B):** last value, dropping non-numeric values.
- **Condition (C):** B below 0.9, pending for 1 m.
- **No data:** OK (no runs in the hour means nothing to page about). **Error:** Error.
- **Labels:** `team=tripmind`, `severity=page`, `slo=plan-latency`.

## Limits met while generating traffic

- 10 group Agent Mode runs per group per day, and 5 individual runs per account per day. Both reset at 00:00 Asia/Ho_Chi_Minh.
- 20 open planning sessions per account. A run refused for allowance still leaves its new session open; cancel it with `POST /planning-sessions/{id}/cancellation`.
- The access token expires after about 15 minutes. A run whose poller lost its token waits in `awaitingConfirmation` until it is confirmed.

## Notifications and the alert drill

9. **Added a notification target.** Grafana Cloud sends email only to members of the stack, so the team address was first invited as a **Viewer** (Administration → Users and access → Invite) and accepted. Then `POST /api/v1/provisioning/contact-points` created `TripMind email` (type `email`), and `PUT /api/v1/provisioning/policies` added a route for `team=tripmind` to it (group by `alertname`, group wait 30 s, repeat 4 h), ahead of the default `empty` receiver.
10. **Rehearsed the alert.** `PUT /api/v1/provisioning/alert-rules/tripmind-plan-slo` with [grafana/alert-rule-plan-slo-drill.json](grafana/alert-rule-plan-slo-drill.json) (the 30-second bucket, title prefix `[DRILL]`, label `drill=true`). After the firing notification, the same call with [grafana/alert-rule-plan-slo.json](grafana/alert-rule-plan-slo.json) restored the real rule. Timeline: [README.md](README.md#alert-drill).

## Still open

- **Check the timed spans on a real run.** The telemetry fixes (PR #923, see [README.md](README.md#span-fix)) run on Render since 2026-12-21 14:24 UTC, and the counters were seen starting at 0. The first run after the deploy should show `planning.run` with its steps nested and timed; retake screenshot 03 from it.
- **No environment label.** `service_version` is `dev` and there is no `deployment.environment`. A backend run locally with the same OTLP settings would mix into the production panels.
- **Histograms still start missing.** Commit `757f034` starts the counters at 0, but the plan-time and queue-wait histograms cannot be started without a fake observation. After a restart, `increase()` misses the first run in p50, p90 and the SLO ratio.
