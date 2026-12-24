# PA5 — Final build, running and observed

## Deployment

| Item | Value |
| --- | --- |
| Web app | <https://tripmind-5bn.pages.dev> (Cloudflare Pages) |
| Backend | <https://tripmind-backend-ioks.onrender.com> (Render) |
| Version endpoint | <https://tripmind-backend-ioks.onrender.com/version> |
| Submitted revision | The commit tagged `pa5` |

`revision` in `GET /version` is the full hash of the commit that the backend runs. The web footer shows the hash of the web build. Select it to compare the two. Both should equal the output of `git rev-parse 'pa5^{commit}'`.

The backend is on Render's free tier. After an idle period, the first request can take up to about 60 seconds.

### How to deploy

1. Merge a pull request into `main` after its _Application CI Gate_ check passes.
2. If the change adds a database migration, apply it to Neon **before** the merge. From `apps/backend`, with `GOOSE_DRIVER` and `GOOSE_DBSTRING` set for the target database:

   ```sh
   goose -env none -dir db/migrations status
   goose -env none -dir db/migrations up
   ```

3. Cloudflare Pages builds and deploys every push to `main`. Render deploys on its own only when the push changes a file in `apps/backend`, its root directory. After any other merge, open the backend service in the Render dashboard and select **Manual Deploy → Deploy latest commit**, or `GET /version` keeps the older commit. Render builds `apps/backend` with `go build -o server ./cmd/server` and starts `./server`. Cloudflare Pages builds `apps/web` with `npm run build` and serves `dist`.
4. Check that `GET /version` and the web footer show the new commit.

### Where each environment is configured

| Environment | Backend | Web |
| --- | --- | --- |
| Local | `apps/backend/.env`, copied from [`.env.example`](apps/backend/.env.example) | `apps/web/.env`, copied from [`.env.example`](apps/web/.env.example) |
| CI | [`.github/workflows/`](.github/workflows). The model settings for the evaluation are GitHub Actions secrets, and the repository variable `AGENT_EVAL_ENABLED` turns the evaluation on or off. | [`.github/workflows/`](.github/workflows) |
| Production | Render → the backend service → Environment | Cloudflare Pages → the project → Settings → Variables |

The model keys, the database URL and every other secret exist only in the backend's settings. A `VITE_*` value is public, because it becomes part of the web build. The `.env` files are not committed.

### How to go back to the previous release

1. Check whether the current release added a migration that the previous one cannot run on. If it did, do not roll back: fix forward or restore the database, as described in [Incompatible Rollback Refusal & Forward Recovery](tests/operations/deployment-and-recovery.md#4-incompatible-rollback-refusal--forward-recovery-ac-029).
2. In the Render dashboard, open the backend service, choose the previous successful deploy and select **Rollback**.
3. In the Cloudflare Pages dashboard, open **Deployments** and roll back to the deployment of the same commit.
4. Check that `GET /version` and the web footer show the previous commit, then sign in and open a place and a group.

We have not rehearsed a rollback on production. The full procedure is in [deployment-and-recovery.md](tests/operations/deployment-and-recovery.md).

## Walkthrough recording

The recording is in this folder: <https://drive.google.com/drive/folders/1tvYayG1Sj2MoUaIN1F5hGGvQ1vWIssJ5?usp=sharing>. Anyone with the link can view it. It is recorded after the commit is tagged `pa5`.

## The rest of the scope

No part of brief section 4 was cut, so no product-owner decision is listed. Every part below is built and deployed. The frontend is `https://tripmind-5bn.pages.dev` and the backend `https://tripmind-backend-ioks.onrender.com`. The accounts are in `ACCESS.md`.

| Part (brief section 4) | Feature | Where to try it | Behaviour the rubric checks |
| --- | --- | --- | --- |
| 1. Places | [FEAT-002](docs/features/FEAT-002/spec.md) | Places → a place (`/places/:placeId`) | Description, photos, map pin from the place's coordinates, and priced options (menu items or tickets) with VND prices. |
| 2. Accounts | [FEAT-001](docs/features/FEAT-001/spec.md) | Sign in (`/signin`), Account (`/account`) | Email or Google sign-in; a profile of interest tags (`/accounts/me/interests`). |
| 3. Your places | [FEAT-005](docs/features/FEAT-005/spec.md) | A place page, My places (`/my-places`) | Want-to-go list, check-in, a map of visited places; a 1–5 star review is refused with `409 check-in-required` until the member has checked in there. |
| 4. Groups | [FEAT-003](docs/features/FEAT-003/spec.md) | Groups (`/groups/:groupId`), invite link (`/join`) | An invite link that a second account accepts; a group total set by the organizer and a cap each member sets for themselves. |
| 5. Weather and holidays | [FEAT-004](docs/features/FEAT-004/spec.md), [FEAT-006](docs/features/FEAT-006/spec.md) | A plan for a rainy afternoon or a public holiday | The validator rejects an outdoor stop in an hour with rain probability above 60% and applies holiday hours or closures; the agent reads `get_weather` and holiday data before it schedules. |
| 6. Both modes | [FEAT-004](docs/features/FEAT-004/spec.md) | Plans → New (`/plans/new`), Manual Mode | A schedule built by hand, checked by the same backend evaluation and validator as Agent Mode before Save. |
| 7. Editing together | [FEAT-014](docs/features/FEAT-014/spec.md) | A saved group schedule → Edit (`/schedules/:scheduleId/edit`) | Each edit names the revision it started from. A second editor on an older revision gets `409 shared-schedule-revision-stale`, keeps their changes locally and reapplies them on the new revision, so no change is lost silently. |
| 8. Report a problem | [FEAT-011](docs/features/FEAT-011/spec.md) | A saved schedule → report a stop; My stop reports (`/stop-reports`); admin queue (`/admin/stop-reports`) | A stop reported as closed or wrongly priced appears in the report lists. For an Agent Mode schedule, the admin detail links the originating run ID with its tool calls, repairs and blocked violations, and the same run ID finds the run's logs and trace. |
| 9. Posts | [FEAT-012](docs/features/FEAT-012/spec.md), [FEAT-016](docs/features/FEAT-016/spec.md), [FEAT-009](docs/features/FEAT-009/spec.md) | Moments (`/moments`), Promotions (`/promotions`), admin (`/admin/promotions`) | Moment posts with likes and comments; a promotional post from a business account is shown only after an administrator approves it. |
| 10. Travel companions | [FEAT-015](docs/features/FEAT-015/spec.md) | Companions (`/companions`) | Opt in, see an AI match score for each candidate, block a member and report a member to the administrators (`/admin/member-reports`). |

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

### Finding one planning session, in either mode

Every plan, by hand or with the agent, is a planning session. The backend logs each event of the session with the message `Planning session event`: `planning_started`, `inputs_changed`, `draft_edited`, `violations_observed`, `save_rejected` and `save_accepted`. A line carries the time, `session_id`, `kind`, `input_revision` and `draft_revision`, plus `mode`, `reason` and `violation_codes` where they apply. A rejected Save has no `mode`.

On the dashboard, the panel **Planning session events** lists every session in the time range. Type the session ID, which is in the address `/plans/<session ID>`, in **Session ID** to see one session. The time to a saved schedule is the time of `save_accepted` minus the time of `planning_started`.

### Trace limits before the span fix

Runs that finished before 2026-12-21 14:24 UTC, when PR #923 was deployed, have zero-length step spans with no parent; their step durations are only in `duration_ms`.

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
- **Fired on a real breach:** twice on 2026-12-24, during the ten-request comparison, with no change to the rule. Pending at 06:05:30 UTC, Firing at 06:06:30 UTC and email at 06:07:11 UTC; then Pending at 07:46:30 UTC, Firing at 07:47:30 UTC (ratio 88.2%) and email at 07:48:14 UTC. The model provider was failing or slow that afternoon ([where the agent lost](docs/manual-vs-agent.md#4-where-the-agent-lost)). Screenshot: [14-slo-alert-real-breach.jpg](docs/observability/evidence/screenshots/14-slo-alert-real-breach.jpg), in UTC+7.
- **Fired in a rehearsal:** in a declared rehearsal on 2026-12-21. The objective was tightened to 30 seconds over the 18 runs finished by then. The alert went Pending at 13:33:30 UTC and Firing at 13:34:30 UTC, and the email notification was sent at 13:37:02 UTC. The rule was restored to 60 seconds at 13:38:42 UTC. See Alerting → the rule → History and Notifications, and the timeline in [docs/observability/README.md](docs/observability/README.md#alert-drill).

Supporting alerts in group `tripmind-planner`, each evaluated every minute and routed to the same email:

| Alert | Fires when |
| --- | --- |
| TripMind: agent run stopped by the 12-call or 90 s limit | any limit exit in the last 15 minutes |
| TripMind: model errors or timeouts | any model error or dispatch timeout in the last 15 minutes |
| TripMind: model spend above 80% of the daily cap | spend over the last 24 hours exceeds 80% of the cap |

### What is never logged

No log line, span or metric holds the model API key, prompts or responses, or a member's name or email address. Only places and interests reach the model, as section 3 of the brief requires. Run IDs are never metric labels.

On 2026-12-21 we scanned all 1,241 `tripmind-backend` log lines from the previous 24 hours. None contained `@`, `tripmind.test`, `bearer`, `authorization`, an API key or `password`, and none contained the display names of the demo group's members.

## Agent against manual mode

Ten requests were planned in both modes on the deployment on December 24, 2026. The target of at most half the manual time was **missed**: the median of agent time ÷ manual time is 1.08, with two requests that the agent did not complete in their first session, or 0.64 with their later reruns. The method, the reasons and the raw event lines are in [docs/manual-vs-agent.md](docs/manual-vs-agent.md).

## Incident post-mortem

[Planner dashboard undercounted runs, and traces showed every step as 0 µs](docs/postmortem/2026-12-21-planner-telemetry-undercount.md): a real defect in production on 2026-12-21, fixed in [PR #923](https://github.com/phatnguyen975/tripmind/pull/923).
