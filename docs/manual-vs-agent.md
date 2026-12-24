# Agent mode against manual mode, on 10 requests

> **Status:** not run yet. No timing below has been measured.

| | |
| --- | --- |
| Deployment | <https://tripmind-5bn.pages.dev> |
| Revision | not recorded yet |
| Participant | not recorded yet |
| Had seen the requests before | not recorded yet |
| Date of the runs | not recorded yet |

## 1. The ten requests

The requests are `d01` to `d10` of the [development set](../tests/evaluation/travel-eval/dev-set/requests.jsonl). Hours, starting point, budget, caps, group size and interests are unchanged. The dates moved by whole weeks, so each trip keeps its weekdays and its opening hours, and every date is inside the backend's eight-day forecast on December 24, 2026.

| ID | Dates | Hours | Start | Budget and caps | Travelers | Interests |
| --- | --- | --- | --- | --- | --- | --- |
| `d01` | 2026-12-28 (Mon) | 08:00–18:00 | `p014` | 300,000 VND individual | Solo | history, culture |
| `d02` | 2026-12-26 (Sat) | 09:00–21:00 | `p079` | 150,000 VND individual | Solo | food, street_food |
| `d03` | 2026-12-29 (Tue) | 09:00–20:00 | `p017` | 900,000 VND group; m1 200,000, m2 400,000, m3 no cap | 3 | m1 art; m2 food; m3 shopping, entertainment |
| `d04` | 2026-12-26 to 2026-12-27 (Sat–Sun) | 08:30–21:00 | `p013` | 1,600,000 VND group; no personal caps | 4 | m1 nature; m2 family; m3 food; m4 nature, photography |
| `d05` | 2026-12-25 (Fri) | 17:00–23:30 | `p017` | 600,000 VND individual | Solo | nightlife, view |
| `d06` | 2026-12-30 (Wed) | 07:00–12:00 | `p020` | 500,000 VND group; m1 250,000, m2 250,000 | 2 | m1 cafe; m2 religion |
| `d07` | 2026-12-31 (Thu) | 09:00–17:00 | `p016` | 500,000 VND individual | Solo | nature, photography |
| `d08` | 2026-12-27 (Sun) | 10:00–19:00 | `p079` | 1,000,000 VND group; m1 100,000, m2 150,000, m3–m5 no cap | 5 | m1 food; m2 shopping; m3 food; m4 local_life; m5 shopping |
| `d09` | 2026-12-31 (Thu) | 13:00–22:00 | `p099` | 350,000 VND individual | Solo | street_food, local_life |
| `d10` | 2026-12-28 to 2026-12-29 (Mon–Tue) | 08:00–17:00 | `p004` | 700,000 VND individual | Solo | art, history |

## 2. Method

- One named person plans each request in both modes on the deployment. Odd requests start with the agent and even requests start by hand, so the second run does not always benefit from the first.
- The times come from the backend, not from a stopwatch. Each event of a planning session is logged when it is committed, in both modes. A run lasts from `planning_started`, when the backend opens the session, to the first `save_accepted`. Filling in the request form happens before `planning_started` and is the same in both modes, so it is not counted.
- The time includes everything the person does in between: reading and confirming the agent's proposal, editing, fixing violations and repeating a refused Save.
- **Violations** are the `violations_observed` events of the session, plus, for the agent, the violations the validator blocked during the run (the `violations` count on the run's `validate_plan` log lines). **Edits** are the `draft_edited` events that the person made. The event written when a generated result is adopted into the draft is not a user edit.
- To read a session in Grafana, take the session ID from the address `/plans/<session ID>` and query `{service_name="tripmind-backend"} |= "Planning session event" | session_id="<session ID>"`.

## 3. Results

| Request | First mode | Agent (s) | Manual (s) | Agent ÷ manual | Violations, agent / manual | Edits to the agent's schedule |
| --- | --- | --- | --- | --- | --- | --- |
| `d01` | Agent | not run | not run | — | — | — |
| `d02` | Manual | not run | not run | — | — | — |
| `d03` | Agent | not run | not run | — | — | — |
| `d04` | Manual | not run | not run | — | — | — |
| `d05` | Agent | not run | not run | — | — | — |
| `d06` | Manual | not run | not run | — | — | — |
| `d07` | Agent | not run | not run | — | — | — |
| `d08` | Manual | not run | not run | — | — | — |
| `d09` | Agent | not run | not run | — | — | — |
| `d10` | Manual | not run | not run | — | — | — |

The target is a median of agent time ÷ manual time of at most 0.5. There is no verdict until all ten pairs have been run.

## 4. Where the agent lost

Not analysed yet. This section needs the results above.

## 5. Raw event lines

None yet. Each run needs its session ID and its log lines from `planning_started` to `save_accepted`.
