# Text to add to PA5.md

Paste the section below into `PA5.md`, which sits at the repository root. Links are written relative to the root. Resolve the two **Before submission** notes, then delete them.

---

## Logs, metrics and traces

The backend exports structured logs, traces and metrics through OpenTelemetry (OTLP/HTTP) to Grafana Cloud. Read-only access is described in [ACCESS.md](ACCESS.md#monitoring-grafana-cloud). How the dashboard and alerts were built, with their JSON definitions, is in [docs/observability/grafana-setup.md](docs/observability/grafana-setup.md).

| Signal | Where in Grafana (`https://loyalswamp1545.grafana.net`) | Store |
| --- | --- | --- |
| Logs | Explore → `grafanacloud-loyalswamp1545-logs`, or the bottom row of the dashboard | Loki |
| Traces | Explore → `grafanacloud-loyalswamp1545-traces`, or the span table on the dashboard | Tempo |
| Metrics | Dashboards → TripMind → **TripMind — Agent planner (PA5)** (`/d/tripmind-planner`) | Prometheus |
| SLO and alerts | Alerting → Alert rules → folder **TripMind** | Grafana-managed alerting |

### Finding one run

Every agent run has one run ID: the `runId` returned when a run starts.

1. **Logs.** On the dashboard, type the run ID in **Run ID**. The panel **Every log line of run …** lists every line for that run. In Explore the query is `{service_name="tripmind-backend"} | run_id="<run ID>"`. Each line is structured. It carries the level (`severity_text`), the time, the service (`service_name`), `run_id` and `trace_id`, plus the step's fields: `kind`, `operation`, `tool`, `arguments_valid`, `duration_ms`, `model`, `input_tokens`, `output_tokens` and `cost_micros`.
2. **Trace.** The trace ID is the run ID without dashes. Enter it in Explore → Tempo, or open **Logs for this trace** from any of the run's log lines. Under the root span `planning.run`, the trace has one span per step:
   - **`planning.tool_attempt`**: one per tool call (`get_profile`, `search_places`, `get_menu`, `get_weather`, `get_travel_time`, `compute_cost`, `validate_plan`), with its duration and `arguments_valid` (whether the call's structure was correct).
   - **`planning.model_call`**: one per model call, with the model, `input_tokens`, `output_tokens`, `cost_micros` and its duration.
   - **`planning.repair`**: one per repair round.
   - **`validate_plan`**: the final run of the validator in the backend, followed by `planning.run.finished` with the run's final state and its queue, confirmation and processing times.

> **Before submission:** the nested, timed spans were merged in PR #923 (`04a251b`) and have run on Render since 2026-12-21 14:24 UTC. Runs from before that time have zero-length spans with no parent; their step durations are only in `duration_ms`. Check one run's trace after the deploy and retake the trace screenshot, then delete this note.

### Dashboard

**TripMind — Agent planner (PA5)** reads the production service `tripmind-backend` and shows, for the selected time range:

- plans per hour, by final state;
- plan time p50 and p90 (active processing over a 1-hour window);
- the share of tool calls with the correct structure;
- repair rounds, and violations the validator blocked;
- runs stopped by the 12-call or 90-second limit;
- model errors and timeouts;
- model spend against the daily cap of 1 USD, with tokens and cost per plan;
- agent allowance rejections, and queue wait p50 and p90.

Measured on 2026-12-21 over 30 agent runs on the deployment: median active processing 25.5 s, slowest 46.8 s. 100% of tool calls had the correct structure. There were 6 repair rounds and 28 blocked violations, and no limit exits, model errors or timeouts. One plan cost about 0.0003 USD with `levuphong2909/gemini-3.8-flash-high`. Details: [docs/observability/README.md](docs/observability/README.md).

### Service level objective

> **SLO — plan latency.** At least **90% of agent planning runs finish active processing within 60 seconds**, measured over a rolling hour.

- **Indicator:** the histogram `tripmind_planning_run_active_processing_seconds`. The SLO is the bucket `le="60"` divided by the count, both over `[1h]`.
- **Alert:** `TripMind SLO: under 90% of plans within 60 s (1h)`, in folder TripMind, group `tripmind-slo`. It is evaluated every minute and fires when the ratio stays below 0.9 for one minute. It has labels `team=tripmind` and `severity=page`.
- **Notification:** the notification policy routes `team=tripmind` to the email contact point `TripMind email`.
- **Fired:** in a declared rehearsal on 2026-12-21. The objective was tightened to 30 seconds over the 18 runs above. The alert went Pending at 13:33:30 UTC and Firing at 13:34:30 UTC, and the email notification was sent at 13:37:02 UTC. The rule was restored to 60 seconds at 13:38:42 UTC. See Alerting → the rule → History and Notifications, and the timeline in [docs/observability/README.md](docs/observability/README.md#alert-drill).

> **Before submission:** if a real breach fires the alert, add its time and run IDs here as well.

Supporting alerts in group `tripmind-planner`, each evaluated every minute and routed to the same email:

| Alert | Fires when |
| --- | --- |
| TripMind: agent run stopped by the 12-call or 90 s limit | any limit exit in the last 15 minutes |
| TripMind: model errors or timeouts | any model error or dispatch timeout in the last 15 minutes |
| TripMind: model spend above 80% of the daily cap | spend over the last 24 hours exceeds 80% of the cap |

### What is never logged

No log line, span or metric holds the model API key, prompts or responses, or a member's name or email address. Only places and interests reach the model, as section 3 of the brief requires. Run IDs are never metric labels.

On 2026-12-21 we scanned all 1,241 `tripmind-backend` log lines from the previous 24 hours. None contained `@`, `tripmind.test`, `bearer`, `authorization`, an API key or `password`, and none contained the display names of the demo group's members.
