# Manual vs. Agent Mode — Paired Time-to-Valid-Save Study

> **Status:** Template (pending 10-request study execution on the deployed candidate)
> **Deployment URL:** `<https://your-deployment-url>`
> **Revision / Tag:** `<commit-hash or tag>`
> **Participant:** `<Full Name>` — Prior exposure to these requests: `<No / Yes — explain>`
> **Study Date:** `<YYYY-MM-DD>`

## 1. Ten Requests

Source: `<e.g., Adapted from tests/evaluation/travel-eval/dev-set/requests.jsonl (d01–d10) with upcoming trip dates, or custom requests>`

| ID    | Dates          | Daily Hours   | Starting Point   | Budget / Caps          | Group                     |
| ----- | -------------- | ------------- | ---------------- | ---------------------- | ------------------------- |
| `r01` | `<YYYY-MM-DD>` | `09:00–17:00` | `<Place ID/Name>` | `<Total / Per-person>` | `<Solo or N travelers>`   |
| `r02` | `<YYYY-MM-DD>` | `09:00–17:00` | `<Place ID/Name>` | `<Total / Per-person>` | `<Solo or N travelers>`   |
| `r03` | `<YYYY-MM-DD>` | `09:00–17:00` | `<Place ID/Name>` | `<Total / Per-person>` | `<Solo or N travelers>`   |
| `r04` | `<YYYY-MM-DD>` | `09:00–17:00` | `<Place ID/Name>` | `<Total / Per-person>` | `<Solo or N travelers>`   |
| `r05` | `<YYYY-MM-DD>` | `09:00–17:00` | `<Place ID/Name>` | `<Total / Per-person>` | `<Solo or N travelers>`   |
| `r06` | `<YYYY-MM-DD>` | `09:00–17:00` | `<Place ID/Name>` | `<Total / Per-person>` | `<Solo or N travelers>`   |
| `r07` | `<YYYY-MM-DD>` | `09:00–17:00` | `<Place ID/Name>` | `<Total / Per-person>` | `<Solo or N travelers>`   |
| `r08` | `<YYYY-MM-DD>` | `09:00–17:00` | `<Place ID/Name>` | `<Total / Per-person>` | `<Solo or N travelers>`   |
| `r09` | `<YYYY-MM-DD>` | `09:00–17:00` | `<Place ID/Name>` | `<Total / Per-person>` | `<Solo or N travelers>`   |
| `r10` | `<YYYY-MM-DD>` | `09:00–17:00` | `<Place ID/Name>` | `<Total / Per-person>` | `<Solo or N travelers>`   |

## 2. Paired Results

All elapsed times are computed from server-recorded `planning_started` to the first `save_accepted` event (never from a stopwatch).

| Request | Order            | Agent (s) | Manual (s) | Ratio (`Agent / Manual`) | Violations Blocked (Agent / Manual) | Edits in Agent Before Save | Status     |
| ------- | ---------------- | --------: | ---------: | -----------------------: | ----------------------------------: | -------------------------: | ---------- |
| `r01`   | `Agent → Manual` |       `—` |        `—` |                      `—` |                               `0 / 0` |                        `0` | `pending`  |
| `r02`   | `Manual → Agent` |       `—` |        `—` |                      `—` |                               `0 / 0` |                        `0` | `pending`  |
| `r03`   | `Agent → Manual` |       `—` |        `—` |                      `—` |                               `0 / 0` |                        `0` | `pending`  |
| `r04`   | `Manual → Agent` |       `—` |        `—` |                      `—` |                               `0 / 0` |                        `0` | `pending`  |
| `r05`   | `Agent → Manual` |       `—` |        `—` |                      `—` |                               `0 / 0` |                        `0` | `pending`  |
| `r06`   | `Manual → Agent` |       `—` |        `—` |                      `—` |                               `0 / 0` |                        `0` | `pending`  |
| `r07`   | `Agent → Manual` |       `—` |        `—` |                      `—` |                               `0 / 0` |                        `0` | `pending`  |
| `r08`   | `Manual → Agent` |       `—` |        `—` |                      `—` |                               `0 / 0` |                        `0` | `pending`  |
| `r09`   | `Agent → Manual` |       `—` |        `—` |                      `—` |                               `0 / 0` |                        `0` | `pending`  |
| `r10`   | `Manual → Agent` |       `—` |        `—` |                      `—` |                               `0 / 0` |                        `0` | `pending`  |

## 3. Summary and Verdict

- **Complete pairs:** `<0 / 10>`
- **Median ratio (`Agent / Manual`):** `<pending>`
- **Target (`<= 0.5`):** `<PASS / FAIL — report honestly>`
- **Verifier command:** `node apps/web/tests/e2e/manual/paired-planning-time.mjs <path-to-study.json>`

## 4. Where the Agent Lost

Document at least one request where Agent Mode was slower than Manual Mode or required more user edits before Save, and explain why (e.g., proposal confirmation/repair latency, post-generation edits to fix a missed preference or opening window, etc.).

- **Request `<rXX>`:** `<Explanation of why Agent Mode took longer or needed more edits, with observed timings and edit/violation counts.>`

## 5. Raw Server Event Lines

Paste the raw server `planning_events` / log lines (`planning_started`, `draft_edited`, `inputs_changed`, `violations_observed`, `save_rejected`, `save_accepted`) for each run below, keeping personal data (names, emails, personal caps, free text) excluded.

### `r01`

- **Agent Mode (`sessionId: <id>`):**
  ```text
  <raw event / log lines from planning_started to first save_accepted>
  ```
- **Manual Mode (`sessionId: <id>`):**
  ```text
  <raw event / log lines from planning_started to first save_accepted>
  ```

*(Repeat `r02`–`r10` in the same format.)*
