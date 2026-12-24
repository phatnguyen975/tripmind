# Self-assessment — PA#5

**Submitted by:**

- `23127128` — Nguyễn Thành Tiến
- `23127379` — Thái Minh Huy
- `23127449` — Nguyễn Tấn Phát

**Total I claim:** 73/100

| Criterion | Max | I claim | Evidence |
| --- | --- | --- | --- |
| 1. A public deployment of pa5 | 10 | 9 | The web app and backend answer over HTTPS. `GET /version` and the web footer show the deployed commit (PR #926). On December 24, 2026 both showed `9a5dbe2f`, the head of `main` at that time. `PA5.md`, _Deployment_, covers deployment, the configuration of each environment and the way back to the previous release. We have not rehearsed a rollback on production. |
| 2. The rest of the scope | 25 | 20 | `PA5.md`, _The rest of the scope_, maps the ten parts to their pages; none was cut. The reads were checked on the deployment on December 21, 2026 (`AI-LOG.md`, _PA#5 Scope Check for Criterion 2_). Check-in and review, the invite link, editing together, stop reports, promotion approval, and block and report have automated tests, but we have no record of a full pass of these on the deployment. |
| 3. Logs, metrics and traces | 20 | 18 | `PA5.md`, _Logs, metrics and traces_, and `docs/observability/README.md`: structured logs by run ID, a trace with timed and nested steps (run `2dd80725`, screenshot 13), the dashboard (screenshots 01, 06, 07 and 12), and an SLO with an alert. The alert fired in a declared rehearsal at 13:34:30 UTC on December 21, 2026 (screenshots 09 to 11), not in a real breach. After a restart, p50, p90 and the SLO ratio miss the first run. |
| 4. Agent against manual mode, on 10 requests | 15 | 0 | Not run. `docs/manual-vs-agent.md` holds the ten requests and the method, but no timing. |
| 5. One incident post-mortem | 20 | 18 | `docs/postmortem/2026-12-21-planner-telemetry-undercount.md`: a real production defect with all seven sections and evidence for each timeline entry. PR #923 fixed it (`692a098`, `757f034`), and run `2dd80725` and the regression tests show that the fix works. Two follow-ups are open. |
| 6. AI-LOG.md | 10 | 8 | `AI-LOG.md`, the entries marked PA#5: scope, deployment, dashboards and alerts, and the post-mortem, with real Changed and Rejected lines, the production model and the measured cost of about 0.0003 USD per plan over 30 runs. No comparison was run, so no entry records its results. |

### What we did not manage

- The ten paired runs of criterion 4 have not been done.
- The write flows of criterion 2 have not been walked through on the deployment as a whole.
- The histograms behind p50, p90 and the SLO still miss the first run after a backend restart.
- The real-model evaluation in CI has been off since December 21, 2026 to save the model budget (`AGENT_EVAL_ENABLED` is `false`).
