# Manual vs. Agent Mode — Paired Time-to-Valid-Save Study

> **Status:** In progress (10-request study execution on the deployed candidate)
> **Deployment URL:** https://tripmind-5bn.pages.dev
> **Revision / Tag:** `e0f10a7` (`main`)
> **Participant:** `<Participant Name>` — Prior exposure to these requests: Yes (previously saw `d01`–`d10` while running the dev-set evaluation)
> **Study Date:** 2026-12-19

## 1. Ten Requests

**Source:** Adapted from [`tests/evaluation/travel-eval/dev-set/requests.jsonl`](../tests/evaluation/travel-eval/dev-set/requests.jsonl) (`d01`–`d10`), using upcoming trip dates on the live deployment while preserving the original daily hours, starting points, budgets/caps, and group sizes.

| ID    | Dates                     | Daily Hours   | Starting Point | Budget / Caps                                                  | Group       |
| ----- | ------------------------- | ------------- | -------------- | -------------------------------------------------------------- | ----------- |
| `d01` | `2026-12-20`              | `08:00–18:00` | `p014`         | `300,000 VND` individual                                       | Solo        |
| `d02` | `2026-12-19`              | `09:00–21:00` | `p079`         | `150,000 VND` individual                                       | Solo        |
| `d03` | `2026-12-21`              | `09:00–20:00` | `p017`         | `900,000 VND` group (`m1`: `200k`, `m2`: `400k`, `m3`: no cap) | 3 travelers |
| `d04` | `2026-12-19`–`2026-12-20` | `08:30–21:00` | `p013`         | `1,600,000 VND` group (no personal caps)                       | 4 travelers |
| `d05` | `2026-12-22`              | `17:00–23:30` | `p017`         | `600,000 VND` individual                                       | Solo        |
| `d06` | `2026-12-23`              | `07:00–12:00` | `p020`         | `500,000 VND` group (`m1`: `250k`, `m2`: `250k`)               | 2 travelers |
| `d07` | `2026-12-24`              | `09:00–17:00` | `p016`         | `500,000 VND` individual                                       | Solo        |
| `d08` | `2026-12-20`              | `10:00–19:00` | `p079`         | `1,000,000 VND` group (`m1`: `100k`, `m2`: `150k`, `m3–m5`: —) | 5 travelers |
| `d09` | `2026-12-25`              | `13:00–22:00` | `p099`         | `350,000 VND` individual                                       | Solo        |
| `d10` | `2026-12-21`–`2026-12-22` | `08:00–17:00` | `p004`         | `700,000 VND` individual                                       | Solo        |

## 2. Paired Results

All elapsed times are computed from server-recorded `planning_started` to the first `save_accepted` event (never from a stopwatch).

| Request | Order            | Agent (s) | Manual (s) | Ratio (`Agent / Manual`) | Violations Blocked (Agent / Manual) | Edits in Agent Before Save | Status    |
| ------- | ---------------- | --------: | ---------: | -----------------------: | ----------------------------------: | -------------------------: | --------- |
| `r01`   | `Agent → Manual` |       `—` |        `—` |                      `—` |                             `0 / 0` |                        `0` | `pending` |
| `r02`   | `Manual → Agent` |       `—` |        `—` |                      `—` |                             `0 / 0` |                        `0` | `pending` |
| `r03`   | `Agent → Manual` |       `—` |        `—` |                      `—` |                             `0 / 0` |                        `0` | `pending` |
| `r04`   | `Manual → Agent` |       `—` |        `—` |                      `—` |                             `0 / 0` |                        `0` | `pending` |
| `r05`   | `Agent → Manual` |       `—` |        `—` |                      `—` |                             `0 / 0` |                        `0` | `pending` |
| `r06`   | `Manual → Agent` |       `—` |        `—` |                      `—` |                             `0 / 0` |                        `0` | `pending` |
| `r07`   | `Agent → Manual` |       `—` |        `—` |                      `—` |                             `0 / 0` |                        `0` | `pending` |
| `r08`   | `Manual → Agent` |       `—` |        `—` |                      `—` |                             `0 / 0` |                        `0` | `pending` |
| `r09`   | `Agent → Manual` |       `—` |        `—` |                      `—` |                             `0 / 0` |                        `0` | `pending` |
| `r10`   | `Manual → Agent` |       `—` |        `—` |                      `—` |                             `0 / 0` |                        `0` | `pending` |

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

_(Repeat `r02`–`r10` in the same format.)_
