# Text to add to ACCESS.md

`ACCESS.md` sits at the repository root, goes into the submission zip, and is never committed: `.gitignore` lists it (PA5 rubric, *What you hand in*). The local copy already holds this section with the shared Viewer account (option B). This file is the template without credentials.

Paste the section below into `ACCESS.md` at the repository root. Pick one access option, fill in its TODO and delete the other option. Never write the password of an account that can change data.

---

## Monitoring (Grafana Cloud)

- **URL:** https://loyalswamp1545.grafana.net
- **Role:** Viewer (read-only). Viewers can open dashboards, Explore (logs, traces, metrics) and the alert rules with their history. They cannot change anything.

### Option A: invite each marker (recommended)

Send the team the email address of your grafana.com account. We invite it to the stack with the **Viewer** role (Administration → Users and access → Users → Invite). TODO: say who to contact and how quickly invites are sent.

### Option B: shared viewer account

| Field | Value |
| --- | --- |
| Sign-in page | https://grafana.com/auth/sign-in |
| Email | TODO |
| Password | TODO |
| Role on the stack | Viewer |

### Where to look

| What | Path |
| --- | --- |
| Dashboard | Dashboards → TripMind → **TripMind — Agent planner (PA5)** |
| Every log line of a run | Same dashboard, type the run ID in **Run ID** (bottom row) |
| A run's trace | Explore → `grafanacloud-loyalswamp1545-traces` → TraceQL: the run ID without dashes |
| SLO alert, its history and notifications | Alerting → Alert rules → folder TripMind → `TripMind SLO: under 90% of plans within 60 s (1h)` → History, Notifications |

TODO: the stack was on a Grafana Cloud trial on 2026-12-21 (14 days left). Confirm it stays reachable until the marking window closes on 2026-12-31, 22:00.
