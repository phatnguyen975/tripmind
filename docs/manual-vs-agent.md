# Agent mode against manual mode, on 10 requests

> **Result:** the target is **missed**. The median of agent time ÷ manual time is **1.08**, against a target of at most 0.5. Two requests never reached a saved schedule in their first agent session. With their later reruns counted instead, the median is 0.64, which also misses.

| | |
| --- | --- |
| Deployment | <https://tripmind-5bn.pages.dev> |
| Revision | `dc22e7f6feb962246cd143048bb9945479d8510c` (`service_version` on every line in section 5), place data `hcm-r1` |
| Participant | Nguyễn Thành Tiến (23127128), signed in as `pa3-leader` |
| Had seen the requests before | No, not before December 24, 2026. The second run of each request follows the first, so the request was known by then. |
| Date of the runs | 2026-12-24, 12:59 to 15:39 (Asia/Ho_Chi_Minh, UTC+7) |

## 1. The ten requests

The requests are `d01` to `d10` of the [development set](../tests/evaluation/travel-eval/dev-set/requests.jsonl). The table shows them as written, and _Differences from the requests_ below lists what the runs changed. The dates moved by whole weeks, so each trip keeps its weekdays and its opening hours, and every date is inside the backend's eight-day forecast on December 24, 2026.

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

### Differences from the requests

- **`d08` had 4 travelers, not 5.** The demo group has four members, so m5 (shopping, no cap) was left out in both modes. This was decided before either run.
- **Personal caps of m2 to m4 were not set.** Only the leader's own cap could be changed. The lowest cap in the group applies to everyone, so `d04` ran under a 500,000 VND cap that the request does not have.
- **Only the leader's interests were entered** for the group requests (m1). Those of the other members were not.
- The group budget and the leader's cap were set for each group request, and put back afterwards.

## 2. Method

- One named person plans each request in both modes on the deployment. The plan was to alternate: odd requests start with the agent, even requests start by hand. **That was not fully kept.** From about 13:40 to 15:00 the agent kept failing, so `d03`, `d07` and `d09` were planned by hand first instead. As run, two requests start with the agent (`d01`, `d05`) and eight start by hand. In those eight, the agent run had the benefit of coming second.
- The times come from the backend, not from a stopwatch. Each event of a planning session is logged when it is committed, in both modes. A run lasts from `planning_started`, when the backend opens the session, to the first `save_accepted`. Filling in the request form happens before `planning_started` and is the same in both modes, so it is not counted.
- The time includes everything the person does in between: reading and confirming the agent's proposal, editing, fixing violations and repeating a refused Save.
- **Violations** are the `violations_observed` events of the session, plus, for the agent, the violations the validator blocked during the run (the `violations` count on the run's `validate_plan` log lines). **Edits** are the `draft_edited` events that the person made. The event written when a generated result is adopted into the draft is not a user edit.
- **A first session that never reached Save counts as not completed.** Its ratio is treated as larger than any other when the median is taken. A rerun in a new session is reported separately. This rule was fixed before the rerun of `d04`. A retry inside the same session stays in that session's time.
- **Help during the study.** An AI assistant (Claude Code) filled in most of the request forms, before `planning_started`, set the leader's interests and the group's limits, and read the logs. The participant did everything from the start of a session to Save. The assistant also explained violations during the manual run of `d05`, diagnosed failures during the agent runs of `d05`, `d04` and `d09`, suggested how many stops to pick in several runs, and asked the participant to change child tickets to adult ones.
- The daily limit of individual agent runs was raised from 5 to 20 during the study, because failed runs had used up the allowance.
- To read a session in Grafana, take the session ID from the address `/plans/<session ID>` and type it in **Session ID** on the dashboard. The panel **Planning session events** lists its lines.

## 3. Results

| Request | First mode | Agent (s) | Manual (s) | Agent ÷ manual | Violations, agent / manual | Edits to the agent's schedule | Edits by hand in manual mode |
| --- | --- | --- | --- | --- | --- | --- | --- |
| `d01` | Agent | 110.1 | 190.9 | 0.58 | 0 / 18 | 0 | 23 |
| `d02` | Manual | not completed | 182.2 | — | — / 11 | — | 15 |
| `d03` | Manual | 55.9 | 79.5 | 0.70 | 0 / 4 | 0 | 9 |
| `d04` | Manual | not completed | 100.7 | — | — / 11 | — | 19 |
| `d05` | Agent | 847.2 | 363.2 | 2.33 | 0 / 24 | 0 | 30 |
| `d06` | Manual | 95.9 | 65.9 | 1.46 | 0 / 5 | 0 | 7 |
| `d07` | Manual | 32.4 | 61.1 | 0.53 | 0 / 5 | 0 | 7 |
| `d08` | Manual | 57.6 | 158.7 | 0.36 | 0 / 20 | 0 | 26 |
| `d09` | Manual | 192.9 | 69.7 | 2.77 | 1 / 4 | 0 | 7 |
| `d10` | Manual | 47.4 | 143.2 | 0.33 | 0 / 9 | 0 | 17 |

For the agent, the violations are those the validator blocked during the completed run. For manual mode they are the `violations_observed` lines, each of which reports a draft with at least one violation.

**Verdict: missed.** With `d02` and `d04` ranked last, the middle two ratios are 0.70 (`d03`) and 1.46 (`d06`), so the median is **1.08**. The target is at most 0.5.

### Reruns of the two requests that failed

Both requests failed again in a second session. The third session, after the model provider had recovered, was saved:

| Request | Third session (s) | Manual (s) | Agent ÷ manual | Violations blocked | Edits to the agent's schedule |
| --- | --- | --- | --- | --- | --- |
| `d02` | 39.9 | 182.2 | 0.22 | 1 | 0 |
| `d04` | 124.6 | 100.7 | 1.24 | 0 | 0 |

Counting these instead, the median of the ten ratios is **0.64**. That still misses the target. Four of the ten ratios are then above 1 (`d04`, `d05`, `d06`, `d09`) and three are at most 0.5 (`d02`, `d08`, `d10`).

### What the times do not show

- **The agent chose the wrong tickets.** In eight of the ten saved agent schedules (all but `d05` and `d07`), at least one stop uses a child, school-pupil or student ticket for an adult. The participant saved them unchanged, so the zero edits do not mean the schedules were right. The costs of these schedules are too low, and correcting them would have added time to the agent's side. The manual schedules of `d05` and `d10` have the same mistake at the Pho Museum. The validator does not check who a ticket is for.
- **Many schedules ignore the interests, in both modes.** The agent mostly proposed museums, also for food, nature and cafe. The manual schedules often have one or two stops that do not match either. A shorter, looser schedule is faster to make by hand, so the manual times are lower than they would be for a schedule that meets the whole request.
- **`d06` was generated for four people.** The participant reduced the group to two only after the agent had finished, 3 seconds before Save.

## 4. Where the agent lost

| Request | Why it was slower |
| --- | --- |
| `d05` (2.33) | Two runs failed before the third one worked. The second, `70f447e9-9de4-4aaf-ab2d-86d4d11bf173`, ended with `invalidModelOutput`. About 6.5 minutes passed between its end and the third run while the failure was looked into. The third run needed 21.7 s of processing and waited 59.9 s for the participant to confirm the places. |
| `d09` (2.77) | The model did not answer: run `fcfe0280-9ea9-48cf-9b69-b1c02dc93982` waited 59,994 ms for one call and stopped with `processingLimit`. The time also includes looking into the failure and a second run, which needed 23.1 s. |
| `d06` (1.46) | One model call in the proposal stage took 52,993 ms. In the seven other completed runs where we read that line, the call took 7 to 13 s. The manual plan was also short: two stops in a five-hour window. |
| `d02`, `d04` (not completed) | All runs in their first two sessions failed. In the last run of the first `d04` session, `fe8802ea-daac-4b2d-8e7a-e39709aa64a0`, a model call hung for 60 s after one repair round. |
| `d04`, third session (1.24) | The model call that writes the schedule took 51,157 ms, and confirming the places took 42.7 s. |

**The common cause is the model provider, not the planning steps.** The tool calls and the validator take milliseconds. The failures we inspected during the outage were `invalidModelOutput`: the model returned prose, once in Chinese, instead of the JSON the request asks for. We repeated two requests with the evaluation runner, on the same code and model. `d01` failed at 14:36 and passed at 15:15, and `d04` failed at 14:30 and passed at 15:15. The first request to the model had the same size in bytes each time, but the provider counted about twice as many input tokens when it passed (`d01` 5,478 and 10,901; `d04` 6,281 and 11,654). So the provider handled the same input differently. We do not know why.

When the provider answered normally, the agent was faster in most cases: `d01`, `d03`, `d07`, `d08` and `d10` have ratios from 0.33 to 0.70. Much of the remaining time is the participant reading and confirming the proposal.

### Agent runs that produced the saved schedules

| Request | Run ID | Active processing (s) | Waiting for confirmation (s) | Violations blocked |
| --- | --- | --- | --- | --- |
| `d01` | `337f2670-f76b-4636-b94c-ad16af83532e` | 31.1 | 69.5 | 0 |
| `d02`, third session | `c6ce7b66-c30c-4560-b64b-5882fc17a511` | 17.7 | 5.0 | 1 |
| `d03` | `2c47d4e9-ab25-4ed3-a821-7dcce7005b16` | 21.5 | 17.8 | 0 |
| `d04`, third session | `71543ec6-c265-44ea-bae9-6df04ff396aa` | 62.8 | 42.7 | 0 |
| `d05` | `636c2925-7039-4994-972f-6339dd179169` | 21.7 | 59.9 | 0 |
| `d06` | `e11c9cb4-c296-43b6-b61d-8ead7d37c3a2` | 64.7 | 12.7 | 0 |
| `d07` | `ea9edbf3-f1af-480f-8967-1daa0a5820ee` | 17.7 | 5.8 | 0 |
| `d08` | `b564f0df-8761-4f13-8be8-334af992ba44` | 24.3 | 22.2 | 0 |
| `d09` | `47a58d47-9bbd-450c-9796-994cd3caeba8` | 23.1 | 9.3 | 1 |
| `d10` | `457e9d84-2f4b-4943-a0de-d20065d7e4da` | 18.2 | 21.2 | 0 |

## 5. Raw event lines

Every line that the backend logged for the study's sessions, exported from the dashboard panel **Planning session events** on December 24, 2026. Times are UTC+7. The attributes are unchanged. `scope_name` (`github.com/phatnguyen975/tripmind/backend` on every line) is left out. Four other sessions in the same export belong to other accounts and are not part of the study: `089187cd…`, `7262ae95…`, `a8feb3df…` and `8fe6ee77…`.

<details>
<summary><code>d01</code>, agent: 110.1 s</summary>

```text
2026-12-24 13:30:09.592 INFO Planning session event draft_revision=1 input_revision=1 kind=planning_started mode=agent session_id=df140e47-64e3-4571-b9c8-8f6c8692bd66
2026-12-24 13:31:59.664 INFO Planning session event draft_revision=2 input_revision=1 kind=save_accepted mode=agent session_id=df140e47-64e3-4571-b9c8-8f6c8692bd66
```

</details>

<details>
<summary><code>d01</code>, manual: 190.9 s</summary>

```text
2026-12-24 13:33:39.536 INFO Planning session event draft_revision=1 input_revision=1 kind=planning_started mode=manual session_id=638d267f-bff5-4c34-910f-f883669985cf
2026-12-24 13:33:46.105 INFO Planning session event draft_revision=2 input_revision=1 kind=violations_observed mode=manual session_id=638d267f-bff5-4c34-910f-f883669985cf violation_codes=openingPeriod,travelGap,visitChargeUnresolved
2026-12-24 13:33:46.105 INFO Planning session event draft_revision=2 input_revision=1 kind=draft_edited mode=manual session_id=638d267f-bff5-4c34-910f-f883669985cf
2026-12-24 13:33:51.368 INFO Planning session event draft_revision=3 input_revision=1 kind=violations_observed mode=manual session_id=638d267f-bff5-4c34-910f-f883669985cf violation_codes=openingPeriod,visitChargeUnresolved
2026-12-24 13:33:51.368 INFO Planning session event draft_revision=3 input_revision=1 kind=draft_edited mode=manual session_id=638d267f-bff5-4c34-910f-f883669985cf
2026-12-24 13:33:57.634 INFO Planning session event draft_revision=4 input_revision=1 kind=draft_edited mode=manual session_id=638d267f-bff5-4c34-910f-f883669985cf
2026-12-24 13:34:02.222 INFO Planning session event draft_revision=5 input_revision=1 kind=violations_observed mode=manual session_id=638d267f-bff5-4c34-910f-f883669985cf violation_codes=openingPeriod,travelGap,visitChargeUnresolved
2026-12-24 13:34:02.222 INFO Planning session event draft_revision=5 input_revision=1 kind=draft_edited mode=manual session_id=638d267f-bff5-4c34-910f-f883669985cf
2026-12-24 13:34:09.977 INFO Planning session event draft_revision=6 input_revision=1 kind=violations_observed mode=manual session_id=638d267f-bff5-4c34-910f-f883669985cf violation_codes=openingPeriod,travelGap,visitChargeUnresolved
2026-12-24 13:34:09.977 INFO Planning session event draft_revision=6 input_revision=1 kind=draft_edited mode=manual session_id=638d267f-bff5-4c34-910f-f883669985cf
2026-12-24 13:34:12.471 INFO Planning session event draft_revision=7 input_revision=1 kind=violations_observed mode=manual session_id=638d267f-bff5-4c34-910f-f883669985cf violation_codes=openingPeriod,travelGap
2026-12-24 13:34:12.471 INFO Planning session event draft_revision=7 input_revision=1 kind=draft_edited mode=manual session_id=638d267f-bff5-4c34-910f-f883669985cf
2026-12-24 13:34:31.351 INFO Planning session event draft_revision=8 input_revision=1 kind=draft_edited mode=manual session_id=638d267f-bff5-4c34-910f-f883669985cf
2026-12-24 13:34:38.276 INFO Planning session event draft_revision=9 input_revision=1 kind=violations_observed mode=manual session_id=638d267f-bff5-4c34-910f-f883669985cf violation_codes=openingPeriod,travelGap
2026-12-24 13:34:38.276 INFO Planning session event draft_revision=9 input_revision=1 kind=draft_edited mode=manual session_id=638d267f-bff5-4c34-910f-f883669985cf
2026-12-24 13:34:44.897 INFO Planning session event draft_revision=10 input_revision=1 kind=violations_observed mode=manual session_id=638d267f-bff5-4c34-910f-f883669985cf violation_codes=openingPeriod,travelGap
2026-12-24 13:34:44.897 INFO Planning session event draft_revision=10 input_revision=1 kind=draft_edited mode=manual session_id=638d267f-bff5-4c34-910f-f883669985cf
2026-12-24 13:34:53.815 INFO Planning session event draft_revision=11 input_revision=1 kind=violations_observed mode=manual session_id=638d267f-bff5-4c34-910f-f883669985cf violation_codes=openingPeriod
2026-12-24 13:34:53.815 INFO Planning session event draft_revision=11 input_revision=1 kind=draft_edited mode=manual session_id=638d267f-bff5-4c34-910f-f883669985cf
2026-12-24 13:35:06.404 INFO Planning session event draft_revision=12 input_revision=1 kind=violations_observed mode=manual session_id=638d267f-bff5-4c34-910f-f883669985cf violation_codes=openingPeriod
2026-12-24 13:35:06.404 INFO Planning session event draft_revision=12 input_revision=1 kind=draft_edited mode=manual session_id=638d267f-bff5-4c34-910f-f883669985cf
2026-12-24 13:35:16.936 INFO Planning session event draft_revision=13 input_revision=1 kind=violations_observed mode=manual session_id=638d267f-bff5-4c34-910f-f883669985cf violation_codes=openingPeriod
2026-12-24 13:35:16.936 INFO Planning session event draft_revision=13 input_revision=1 kind=draft_edited mode=manual session_id=638d267f-bff5-4c34-910f-f883669985cf
2026-12-24 13:35:21.273 INFO Planning session event draft_revision=14 input_revision=1 kind=draft_edited mode=manual session_id=638d267f-bff5-4c34-910f-f883669985cf
2026-12-24 13:35:26.290 INFO Planning session event draft_revision=15 input_revision=1 kind=violations_observed mode=manual session_id=638d267f-bff5-4c34-910f-f883669985cf violation_codes=openingPeriod,travelGap
2026-12-24 13:35:26.290 INFO Planning session event draft_revision=15 input_revision=1 kind=draft_edited mode=manual session_id=638d267f-bff5-4c34-910f-f883669985cf
2026-12-24 13:35:38.827 INFO Planning session event draft_revision=16 input_revision=1 kind=violations_observed mode=manual session_id=638d267f-bff5-4c34-910f-f883669985cf violation_codes=openingPeriod,travelGap,visitChargeUnresolved
2026-12-24 13:35:38.827 INFO Planning session event draft_revision=16 input_revision=1 kind=draft_edited mode=manual session_id=638d267f-bff5-4c34-910f-f883669985cf
2026-12-24 13:35:52.460 INFO Planning session event draft_revision=17 input_revision=1 kind=violations_observed mode=manual session_id=638d267f-bff5-4c34-910f-f883669985cf violation_codes=openingPeriod,visitChargeUnresolved
2026-12-24 13:35:52.460 INFO Planning session event draft_revision=17 input_revision=1 kind=draft_edited mode=manual session_id=638d267f-bff5-4c34-910f-f883669985cf
2026-12-24 13:36:00.699 INFO Planning session event draft_revision=18 input_revision=1 kind=violations_observed mode=manual session_id=638d267f-bff5-4c34-910f-f883669985cf violation_codes=openingPeriod,stopOrder,visitChargeUnresolved
2026-12-24 13:36:00.699 INFO Planning session event draft_revision=18 input_revision=1 kind=draft_edited mode=manual session_id=638d267f-bff5-4c34-910f-f883669985cf
2026-12-24 13:36:09.756 INFO Planning session event draft_revision=19 input_revision=1 kind=violations_observed mode=manual session_id=638d267f-bff5-4c34-910f-f883669985cf violation_codes=openingPeriod,visitChargeUnresolved
2026-12-24 13:36:09.756 INFO Planning session event draft_revision=19 input_revision=1 kind=draft_edited mode=manual session_id=638d267f-bff5-4c34-910f-f883669985cf
2026-12-24 13:36:18.481 INFO Planning session event draft_revision=20 input_revision=1 kind=draft_edited mode=manual session_id=638d267f-bff5-4c34-910f-f883669985cf
2026-12-24 13:36:21.964 INFO Planning session event draft_revision=21 input_revision=1 kind=violations_observed mode=manual session_id=638d267f-bff5-4c34-910f-f883669985cf violation_codes=openingPeriod,travelGap,visitChargeUnresolved
2026-12-24 13:36:21.964 INFO Planning session event draft_revision=21 input_revision=1 kind=draft_edited mode=manual session_id=638d267f-bff5-4c34-910f-f883669985cf
2026-12-24 13:36:35.862 INFO Planning session event draft_revision=22 input_revision=1 kind=violations_observed mode=manual session_id=638d267f-bff5-4c34-910f-f883669985cf violation_codes=outsideDailyWindow,stopOrder,openingPeriod,visitChargeUnresolved
2026-12-24 13:36:35.862 INFO Planning session event draft_revision=22 input_revision=1 kind=draft_edited mode=manual session_id=638d267f-bff5-4c34-910f-f883669985cf
2026-12-24 13:36:39.576 INFO Planning session event draft_revision=23 input_revision=1 kind=violations_observed mode=manual session_id=638d267f-bff5-4c34-910f-f883669985cf violation_codes=outsideDailyWindow,stopOrder,openingPeriod,visitChargeUnresolved
2026-12-24 13:36:39.576 INFO Planning session event draft_revision=23 input_revision=1 kind=draft_edited mode=manual session_id=638d267f-bff5-4c34-910f-f883669985cf
2026-12-24 13:36:43.438 INFO Planning session event draft_revision=24 input_revision=1 kind=draft_edited mode=manual session_id=638d267f-bff5-4c34-910f-f883669985cf
2026-12-24 13:36:50.429 INFO Planning session event draft_revision=24 input_revision=1 kind=save_accepted mode=manual session_id=638d267f-bff5-4c34-910f-f883669985cf
```

</details>

<details>
<summary><code>d02</code>, agent, first session: not saved</summary>

```text
2026-12-24 13:41:46.288 INFO Planning session event draft_revision=1 input_revision=1 kind=planning_started mode=agent session_id=ffef4990-3ec6-4012-993e-607a278ebe2b
```

</details>

<details>
<summary><code>d02</code>, agent, second session: not saved</summary>

```text
2026-12-24 14:00:17.765 INFO Planning session event draft_revision=1 input_revision=1 kind=planning_started mode=agent session_id=2bf12e8b-3482-493d-8d00-7aa1b74671a8
```

</details>

<details>
<summary><code>d02</code>, agent, third session: 39.9 s</summary>

```text
2026-12-24 15:29:51.221 INFO Planning session event draft_revision=1 input_revision=1 kind=planning_started mode=agent session_id=6a6e6259-cc80-40f3-8b6c-8893f6d0c2b2
2026-12-24 15:30:31.171 INFO Planning session event draft_revision=2 input_revision=1 kind=save_accepted mode=agent session_id=6a6e6259-cc80-40f3-8b6c-8893f6d0c2b2
```

</details>

<details>
<summary><code>d02</code>, manual: 182.2 s</summary>

```text
2026-12-24 13:38:33.493 INFO Planning session event draft_revision=1 input_revision=1 kind=planning_started mode=manual session_id=bd3d8c95-5eb9-4bef-95bb-cc8e265eab8c
2026-12-24 13:38:39.104 INFO Planning session event draft_revision=2 input_revision=1 kind=violations_observed mode=manual session_id=bd3d8c95-5eb9-4bef-95bb-cc8e265eab8c violation_codes=openingPeriod,travelGap,visitChargeUnresolved
2026-12-24 13:38:39.104 INFO Planning session event draft_revision=2 input_revision=1 kind=draft_edited mode=manual session_id=bd3d8c95-5eb9-4bef-95bb-cc8e265eab8c
2026-12-24 13:38:47.799 INFO Planning session event draft_revision=3 input_revision=1 kind=violations_observed mode=manual session_id=bd3d8c95-5eb9-4bef-95bb-cc8e265eab8c violation_codes=openingPeriod,visitChargeUnresolved
2026-12-24 13:38:47.799 INFO Planning session event draft_revision=3 input_revision=1 kind=draft_edited mode=manual session_id=bd3d8c95-5eb9-4bef-95bb-cc8e265eab8c
2026-12-24 13:38:49.941 INFO Planning session event draft_revision=4 input_revision=1 kind=violations_observed mode=manual session_id=bd3d8c95-5eb9-4bef-95bb-cc8e265eab8c violation_codes=openingPeriod
2026-12-24 13:38:49.941 INFO Planning session event draft_revision=4 input_revision=1 kind=draft_edited mode=manual session_id=bd3d8c95-5eb9-4bef-95bb-cc8e265eab8c
2026-12-24 13:39:14.616 INFO Planning session event draft_revision=5 input_revision=1 kind=draft_edited mode=manual session_id=bd3d8c95-5eb9-4bef-95bb-cc8e265eab8c
2026-12-24 13:39:19.049 INFO Planning session event draft_revision=6 input_revision=1 kind=violations_observed mode=manual session_id=bd3d8c95-5eb9-4bef-95bb-cc8e265eab8c violation_codes=travelGap,visitChargeUnresolved
2026-12-24 13:39:19.049 INFO Planning session event draft_revision=6 input_revision=1 kind=draft_edited mode=manual session_id=bd3d8c95-5eb9-4bef-95bb-cc8e265eab8c
2026-12-24 13:39:49.677 INFO Planning session event draft_revision=7 input_revision=1 kind=violations_observed mode=manual session_id=bd3d8c95-5eb9-4bef-95bb-cc8e265eab8c violation_codes=stopOrder,visitChargeUnresolved
2026-12-24 13:39:49.677 INFO Planning session event draft_revision=7 input_revision=1 kind=draft_edited mode=manual session_id=bd3d8c95-5eb9-4bef-95bb-cc8e265eab8c
2026-12-24 13:40:09.037 INFO Planning session event draft_revision=8 input_revision=1 kind=violations_observed mode=manual session_id=bd3d8c95-5eb9-4bef-95bb-cc8e265eab8c violation_codes=visitChargeUnresolved
2026-12-24 13:40:09.037 INFO Planning session event draft_revision=8 input_revision=1 kind=draft_edited mode=manual session_id=bd3d8c95-5eb9-4bef-95bb-cc8e265eab8c
2026-12-24 13:40:13.164 INFO Planning session event draft_revision=9 input_revision=1 kind=violations_observed mode=manual session_id=bd3d8c95-5eb9-4bef-95bb-cc8e265eab8c violation_codes=visitChargeUnresolved
2026-12-24 13:40:13.164 INFO Planning session event draft_revision=9 input_revision=1 kind=draft_edited mode=manual session_id=bd3d8c95-5eb9-4bef-95bb-cc8e265eab8c
2026-12-24 13:40:17.622 INFO Planning session event draft_revision=10 input_revision=1 kind=violations_observed mode=manual session_id=bd3d8c95-5eb9-4bef-95bb-cc8e265eab8c violation_codes=visitChargeUnresolved
2026-12-24 13:40:17.622 INFO Planning session event draft_revision=10 input_revision=1 kind=draft_edited mode=manual session_id=bd3d8c95-5eb9-4bef-95bb-cc8e265eab8c
2026-12-24 13:40:27.696 INFO Planning session event draft_revision=11 input_revision=1 kind=draft_edited mode=manual session_id=bd3d8c95-5eb9-4bef-95bb-cc8e265eab8c
2026-12-24 13:40:34.759 INFO Planning session event draft_revision=12 input_revision=1 kind=violations_observed mode=manual session_id=bd3d8c95-5eb9-4bef-95bb-cc8e265eab8c violation_codes=travelGap,visitChargeUnresolved
2026-12-24 13:40:34.759 INFO Planning session event draft_revision=12 input_revision=1 kind=draft_edited mode=manual session_id=bd3d8c95-5eb9-4bef-95bb-cc8e265eab8c
2026-12-24 13:40:48.102 INFO Planning session event draft_revision=13 input_revision=1 kind=violations_observed mode=manual session_id=bd3d8c95-5eb9-4bef-95bb-cc8e265eab8c violation_codes=travelGap,visitChargeUnresolved
2026-12-24 13:40:48.102 INFO Planning session event draft_revision=13 input_revision=1 kind=draft_edited mode=manual session_id=bd3d8c95-5eb9-4bef-95bb-cc8e265eab8c
2026-12-24 13:40:53.350 INFO Planning session event draft_revision=14 input_revision=1 kind=draft_edited mode=manual session_id=bd3d8c95-5eb9-4bef-95bb-cc8e265eab8c
2026-12-24 13:41:03.266 INFO Planning session event draft_revision=15 input_revision=1 kind=violations_observed mode=manual session_id=bd3d8c95-5eb9-4bef-95bb-cc8e265eab8c violation_codes=openingPeriod,travelGap,visitChargeUnresolved
2026-12-24 13:41:03.266 INFO Planning session event draft_revision=15 input_revision=1 kind=draft_edited mode=manual session_id=bd3d8c95-5eb9-4bef-95bb-cc8e265eab8c
2026-12-24 13:41:31.488 INFO Planning session event draft_revision=16 input_revision=1 kind=draft_edited mode=manual session_id=bd3d8c95-5eb9-4bef-95bb-cc8e265eab8c
2026-12-24 13:41:35.714 INFO Planning session event draft_revision=16 input_revision=1 kind=save_accepted mode=manual session_id=bd3d8c95-5eb9-4bef-95bb-cc8e265eab8c
```

</details>

<details>
<summary><code>d03</code>, agent: 55.9 s</summary>

```text
2026-12-24 15:17:29.183 INFO Planning session event draft_revision=1 input_revision=1 kind=planning_started mode=agent session_id=295b7b40-9cd1-49d2-9b9d-da3097c230d7
2026-12-24 15:17:35.120 INFO Planning session event draft_revision=2 input_revision=2 kind=inputs_changed mode=agent session_id=295b7b40-9cd1-49d2-9b9d-da3097c230d7
2026-12-24 15:18:25.098 INFO Planning session event draft_revision=3 input_revision=2 kind=save_accepted mode=agent session_id=295b7b40-9cd1-49d2-9b9d-da3097c230d7
```

</details>

<details>
<summary><code>d03</code>, manual: 79.5 s</summary>

```text
2026-12-24 15:12:46.598 INFO Planning session event draft_revision=1 input_revision=1 kind=planning_started mode=manual session_id=375a64e3-2f59-497a-8418-2af4f9f46cea
2026-12-24 15:12:50.592 INFO Planning session event draft_revision=2 input_revision=2 kind=inputs_changed mode=manual session_id=375a64e3-2f59-497a-8418-2af4f9f46cea
2026-12-24 15:12:57.326 INFO Planning session event draft_revision=3 input_revision=2 kind=draft_edited mode=manual session_id=375a64e3-2f59-497a-8418-2af4f9f46cea
2026-12-24 15:12:57.326 INFO Planning session event draft_revision=3 input_revision=2 kind=violations_observed mode=manual session_id=375a64e3-2f59-497a-8418-2af4f9f46cea violation_codes=travelGap,visitChargeUnresolved
2026-12-24 15:13:05.693 INFO Planning session event draft_revision=4 input_revision=2 kind=draft_edited mode=manual session_id=375a64e3-2f59-497a-8418-2af4f9f46cea
2026-12-24 15:13:05.693 INFO Planning session event draft_revision=4 input_revision=2 kind=violations_observed mode=manual session_id=375a64e3-2f59-497a-8418-2af4f9f46cea violation_codes=visitChargeUnresolved
2026-12-24 15:13:32.548 INFO Planning session event draft_revision=5 input_revision=2 kind=draft_edited mode=manual session_id=375a64e3-2f59-497a-8418-2af4f9f46cea
2026-12-24 15:13:37.495 INFO Planning session event draft_revision=6 input_revision=2 kind=draft_edited mode=manual session_id=375a64e3-2f59-497a-8418-2af4f9f46cea
2026-12-24 15:13:37.495 INFO Planning session event draft_revision=6 input_revision=2 kind=violations_observed mode=manual session_id=375a64e3-2f59-497a-8418-2af4f9f46cea violation_codes=travelGap
2026-12-24 15:13:45.436 INFO Planning session event draft_revision=7 input_revision=2 kind=draft_edited mode=manual session_id=375a64e3-2f59-497a-8418-2af4f9f46cea
2026-12-24 15:13:47.759 INFO Planning session event draft_revision=8 input_revision=2 kind=draft_edited mode=manual session_id=375a64e3-2f59-497a-8418-2af4f9f46cea
2026-12-24 15:13:57.701 INFO Planning session event draft_revision=9 input_revision=2 kind=draft_edited mode=manual session_id=375a64e3-2f59-497a-8418-2af4f9f46cea
2026-12-24 15:13:57.701 INFO Planning session event draft_revision=9 input_revision=2 kind=violations_observed mode=manual session_id=375a64e3-2f59-497a-8418-2af4f9f46cea violation_codes=travelGap
2026-12-24 15:14:00.904 INFO Planning session event draft_revision=10 input_revision=2 kind=draft_edited mode=manual session_id=375a64e3-2f59-497a-8418-2af4f9f46cea
2026-12-24 15:14:02.586 INFO Planning session event draft_revision=11 input_revision=2 kind=draft_edited mode=manual session_id=375a64e3-2f59-497a-8418-2af4f9f46cea
2026-12-24 15:14:06.108 INFO Planning session event draft_revision=11 input_revision=2 kind=save_accepted mode=manual session_id=375a64e3-2f59-497a-8418-2af4f9f46cea
```

</details>

<details>
<summary><code>d04</code>, agent, first session: not saved</summary>

```text
2026-12-24 14:28:50.537 INFO Planning session event draft_revision=1 input_revision=1 kind=planning_started mode=agent session_id=7e455d5e-af19-4cd5-a800-8b1f1a6170e5
```

</details>

<details>
<summary><code>d04</code>, agent, second session: not saved</summary>

```text
2026-12-24 14:50:55.323 INFO Planning session event draft_revision=1 input_revision=1 kind=planning_started mode=agent session_id=cacd909b-c04e-4b70-8800-5e8efd154c7b
```

</details>

<details>
<summary><code>d04</code>, agent, third session: 124.6 s</summary>

```text
2026-12-24 15:26:18.636 INFO Planning session event draft_revision=1 input_revision=1 kind=planning_started mode=agent session_id=0325dba4-6ac9-4f44-9396-a2d462719b8e
2026-12-24 15:28:23.246 INFO Planning session event draft_revision=2 input_revision=1 kind=save_accepted mode=agent session_id=0325dba4-6ac9-4f44-9396-a2d462719b8e
```

</details>

<details>
<summary><code>d04</code>, manual: 100.7 s</summary>

```text
2026-12-24 14:24:47.448 INFO Planning session event draft_revision=1 input_revision=1 kind=planning_started mode=manual session_id=a2d88a32-a70f-458f-b598-44d1e03afff6
2026-12-24 14:25:00.377 INFO Planning session event draft_revision=2 input_revision=1 kind=draft_edited mode=manual session_id=a2d88a32-a70f-458f-b598-44d1e03afff6
2026-12-24 14:25:00.377 INFO Planning session event draft_revision=2 input_revision=1 kind=violations_observed mode=manual session_id=a2d88a32-a70f-458f-b598-44d1e03afff6 violation_codes=openingPeriod,travelGap,visitChargeUnresolved
2026-12-24 14:25:10.136 INFO Planning session event draft_revision=3 input_revision=1 kind=draft_edited mode=manual session_id=a2d88a32-a70f-458f-b598-44d1e03afff6
2026-12-24 14:25:10.136 INFO Planning session event draft_revision=3 input_revision=1 kind=violations_observed mode=manual session_id=a2d88a32-a70f-458f-b598-44d1e03afff6 violation_codes=openingPeriod,visitChargeUnresolved
2026-12-24 14:25:14.103 INFO Planning session event draft_revision=4 input_revision=1 kind=draft_edited mode=manual session_id=a2d88a32-a70f-458f-b598-44d1e03afff6
2026-12-24 14:25:14.103 INFO Planning session event draft_revision=4 input_revision=1 kind=violations_observed mode=manual session_id=a2d88a32-a70f-458f-b598-44d1e03afff6 violation_codes=openingPeriod,visitChargeUnresolved
2026-12-24 14:25:16.097 INFO Planning session event draft_revision=5 input_revision=1 kind=draft_edited mode=manual session_id=a2d88a32-a70f-458f-b598-44d1e03afff6
2026-12-24 14:25:16.097 INFO Planning session event draft_revision=5 input_revision=1 kind=violations_observed mode=manual session_id=a2d88a32-a70f-458f-b598-44d1e03afff6 violation_codes=openingPeriod,groupBudgetExceeded,participantCapExceeded
2026-12-24 14:25:17.922 INFO Planning session event draft_revision=6 input_revision=1 kind=draft_edited mode=manual session_id=a2d88a32-a70f-458f-b598-44d1e03afff6
2026-12-24 14:25:17.922 INFO Planning session event draft_revision=6 input_revision=1 kind=violations_observed mode=manual session_id=a2d88a32-a70f-458f-b598-44d1e03afff6 violation_codes=openingPeriod,visitChargeUnresolved
2026-12-24 14:25:24.644 INFO Planning session event draft_revision=7 input_revision=1 kind=draft_edited mode=manual session_id=a2d88a32-a70f-458f-b598-44d1e03afff6
2026-12-24 14:25:32.085 INFO Planning session event draft_revision=8 input_revision=1 kind=draft_edited mode=manual session_id=a2d88a32-a70f-458f-b598-44d1e03afff6
2026-12-24 14:25:36.021 INFO Planning session event draft_revision=9 input_revision=1 kind=draft_edited mode=manual session_id=a2d88a32-a70f-458f-b598-44d1e03afff6
2026-12-24 14:25:37.533 INFO Planning session event draft_revision=10 input_revision=1 kind=draft_edited mode=manual session_id=a2d88a32-a70f-458f-b598-44d1e03afff6
2026-12-24 14:25:42.966 INFO Planning session event draft_revision=11 input_revision=1 kind=draft_edited mode=manual session_id=a2d88a32-a70f-458f-b598-44d1e03afff6
2026-12-24 14:25:42.966 INFO Planning session event draft_revision=11 input_revision=1 kind=violations_observed mode=manual session_id=a2d88a32-a70f-458f-b598-44d1e03afff6 violation_codes=travelGap
2026-12-24 14:25:48.217 INFO Planning session event draft_revision=12 input_revision=1 kind=draft_edited mode=manual session_id=a2d88a32-a70f-458f-b598-44d1e03afff6
2026-12-24 14:25:48.217 INFO Planning session event draft_revision=12 input_revision=1 kind=violations_observed mode=manual session_id=a2d88a32-a70f-458f-b598-44d1e03afff6 violation_codes=outsideDailyWindow,stopOrder,openingPeriod
2026-12-24 14:25:50.614 INFO Planning session event draft_revision=13 input_revision=1 kind=draft_edited mode=manual session_id=a2d88a32-a70f-458f-b598-44d1e03afff6
2026-12-24 14:25:53.201 INFO Planning session event draft_revision=14 input_revision=1 kind=draft_edited mode=manual session_id=a2d88a32-a70f-458f-b598-44d1e03afff6
2026-12-24 14:25:59.267 INFO Planning session event draft_revision=15 input_revision=1 kind=draft_edited mode=manual session_id=a2d88a32-a70f-458f-b598-44d1e03afff6
2026-12-24 14:25:59.267 INFO Planning session event draft_revision=15 input_revision=1 kind=violations_observed mode=manual session_id=a2d88a32-a70f-458f-b598-44d1e03afff6 violation_codes=travelGap,visitChargeUnresolved
2026-12-24 14:26:02.772 INFO Planning session event draft_revision=16 input_revision=1 kind=draft_edited mode=manual session_id=a2d88a32-a70f-458f-b598-44d1e03afff6
2026-12-24 14:26:02.772 INFO Planning session event draft_revision=16 input_revision=1 kind=violations_observed mode=manual session_id=a2d88a32-a70f-458f-b598-44d1e03afff6 violation_codes=visitChargeUnresolved
2026-12-24 14:26:06.467 INFO Planning session event draft_revision=17 input_revision=1 kind=draft_edited mode=manual session_id=a2d88a32-a70f-458f-b598-44d1e03afff6
2026-12-24 14:26:12.609 INFO Planning session event draft_revision=18 input_revision=1 kind=draft_edited mode=manual session_id=a2d88a32-a70f-458f-b598-44d1e03afff6
2026-12-24 14:26:12.609 INFO Planning session event draft_revision=18 input_revision=1 kind=violations_observed mode=manual session_id=a2d88a32-a70f-458f-b598-44d1e03afff6 violation_codes=travelGap,visitChargeUnresolved
2026-12-24 14:26:18.589 INFO Planning session event draft_revision=19 input_revision=1 kind=draft_edited mode=manual session_id=a2d88a32-a70f-458f-b598-44d1e03afff6
2026-12-24 14:26:18.589 INFO Planning session event draft_revision=19 input_revision=1 kind=violations_observed mode=manual session_id=a2d88a32-a70f-458f-b598-44d1e03afff6 violation_codes=visitChargeUnresolved
2026-12-24 14:26:20.925 INFO Planning session event draft_revision=20 input_revision=1 kind=draft_edited mode=manual session_id=a2d88a32-a70f-458f-b598-44d1e03afff6
2026-12-24 14:26:28.195 INFO Planning session event draft_revision=20 input_revision=1 kind=save_accepted mode=manual session_id=a2d88a32-a70f-458f-b598-44d1e03afff6
```

</details>

<details>
<summary><code>d05</code>, agent: 847.2 s</summary>

```text
2026-12-24 12:59:52.732 INFO Planning session event draft_revision=1 input_revision=1 kind=planning_started mode=agent session_id=847ca271-dce7-4aab-afd4-b4501760662f
2026-12-24 13:13:59.958 INFO Planning session event draft_revision=2 input_revision=1 kind=save_accepted mode=agent session_id=847ca271-dce7-4aab-afd4-b4501760662f
```

</details>

<details>
<summary><code>d05</code>, manual: 363.2 s</summary>

```text
2026-12-24 13:21:46.995 INFO Planning session event draft_revision=1 input_revision=1 kind=planning_started mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e
2026-12-24 13:21:54.511 INFO Planning session event draft_revision=2 input_revision=1 kind=violations_observed mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e violation_codes=openingPeriod,travelGap,visitChargeUnresolved
2026-12-24 13:21:54.511 INFO Planning session event draft_revision=2 input_revision=1 kind=draft_edited mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e
2026-12-24 13:22:10.162 INFO Planning session event draft_revision=3 input_revision=1 kind=violations_observed mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e violation_codes=openingPeriod,travelGap,visitChargeUnresolved
2026-12-24 13:22:10.162 INFO Planning session event draft_revision=3 input_revision=1 kind=draft_edited mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e
2026-12-24 13:22:14.528 INFO Planning session event draft_revision=4 input_revision=1 kind=violations_observed mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e violation_codes=openingPeriod,travelGap,visitChargeUnresolved
2026-12-24 13:22:14.528 INFO Planning session event draft_revision=4 input_revision=1 kind=draft_edited mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e
2026-12-24 13:22:21.746 INFO Planning session event draft_revision=5 input_revision=1 kind=violations_observed mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e violation_codes=openingPeriod,travelGap,visitChargeUnresolved,individualBudgetExceeded
2026-12-24 13:22:21.746 INFO Planning session event draft_revision=5 input_revision=1 kind=draft_edited mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e
2026-12-24 13:22:32.195 INFO Planning session event draft_revision=6 input_revision=1 kind=violations_observed mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e violation_codes=openingPeriod,travelGap,visitChargeUnresolved
2026-12-24 13:22:32.195 INFO Planning session event draft_revision=6 input_revision=1 kind=draft_edited mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e
2026-12-24 13:22:32.706 INFO Planning session event draft_revision=7 input_revision=1 kind=violations_observed mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e violation_codes=openingPeriod
2026-12-24 13:22:32.706 INFO Planning session event draft_revision=7 input_revision=1 kind=draft_edited mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e
2026-12-24 13:22:33.113 INFO Planning session event draft_revision=8 input_revision=1 kind=draft_edited mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e
2026-12-24 13:23:00.715 INFO Planning session event draft_revision=9 input_revision=1 kind=violations_observed mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e violation_codes=openingPeriod,travelGap,visitChargeUnresolved
2026-12-24 13:23:00.715 INFO Planning session event draft_revision=9 input_revision=1 kind=draft_edited mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e
2026-12-24 13:23:05.945 INFO Planning session event draft_revision=10 input_revision=1 kind=violations_observed mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e violation_codes=openingPeriod,travelGap,visitChargeUnresolved
2026-12-24 13:23:05.945 INFO Planning session event draft_revision=10 input_revision=1 kind=draft_edited mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e
2026-12-24 13:23:11.968 INFO Planning session event draft_revision=11 input_revision=1 kind=draft_edited mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e
2026-12-24 13:23:14.262 INFO Planning session event draft_revision=12 input_revision=1 kind=violations_observed mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e violation_codes=travelGap
2026-12-24 13:23:14.262 INFO Planning session event draft_revision=12 input_revision=1 kind=draft_edited mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e
2026-12-24 13:23:24.638 INFO Planning session event draft_revision=13 input_revision=1 kind=violations_observed mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e violation_codes=travelGap
2026-12-24 13:23:24.638 INFO Planning session event draft_revision=13 input_revision=1 kind=draft_edited mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e
2026-12-24 13:23:27.310 INFO Planning session event draft_revision=14 input_revision=1 kind=violations_observed mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e violation_codes=travelGap
2026-12-24 13:23:27.310 INFO Planning session event draft_revision=14 input_revision=1 kind=draft_edited mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e
2026-12-24 13:23:58.783 INFO Planning session event draft_revision=15 input_revision=1 kind=violations_observed mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e violation_codes=travelGap
2026-12-24 13:23:58.783 INFO Planning session event draft_revision=15 input_revision=1 kind=draft_edited mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e
2026-12-24 13:24:05.444 INFO Planning session event draft_revision=16 input_revision=1 kind=violations_observed mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e violation_codes=travelGap
2026-12-24 13:24:05.444 INFO Planning session event draft_revision=16 input_revision=1 kind=draft_edited mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e
2026-12-24 13:24:29.592 INFO Planning session event draft_revision=17 input_revision=1 kind=draft_edited mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e
2026-12-24 13:24:34.164 INFO Planning session event draft_revision=18 input_revision=1 kind=violations_observed mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e violation_codes=openingPeriod,travelGap,rain,visitChargeUnresolved
2026-12-24 13:24:34.164 INFO Planning session event draft_revision=18 input_revision=1 kind=draft_edited mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e
2026-12-24 13:24:41.145 INFO Planning session event draft_revision=19 input_revision=1 kind=violations_observed mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e violation_codes=openingPeriod,rain,visitChargeUnresolved
2026-12-24 13:24:41.145 INFO Planning session event draft_revision=19 input_revision=1 kind=draft_edited mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e
2026-12-24 13:24:44.388 INFO Planning session event draft_revision=20 input_revision=1 kind=violations_observed mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e violation_codes=openingPeriod,rain
2026-12-24 13:24:44.388 INFO Planning session event draft_revision=20 input_revision=1 kind=draft_edited mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e
2026-12-24 13:25:34.176 INFO Planning session event draft_revision=21 input_revision=1 kind=draft_edited mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e
2026-12-24 13:25:40.125 INFO Planning session event draft_revision=22 input_revision=1 kind=violations_observed mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e violation_codes=openingPeriod,travelGap
2026-12-24 13:25:40.125 INFO Planning session event draft_revision=22 input_revision=1 kind=draft_edited mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e
2026-12-24 13:26:14.278 INFO Planning session event draft_revision=23 input_revision=1 kind=violations_observed mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e violation_codes=openingPeriod
2026-12-24 13:26:14.278 INFO Planning session event draft_revision=23 input_revision=1 kind=draft_edited mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e
2026-12-24 13:26:18.476 INFO Planning session event draft_revision=24 input_revision=1 kind=violations_observed mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e violation_codes=openingPeriod
2026-12-24 13:26:18.476 INFO Planning session event draft_revision=24 input_revision=1 kind=draft_edited mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e
2026-12-24 13:26:22.537 INFO Planning session event draft_revision=25 input_revision=1 kind=violations_observed mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e violation_codes=openingPeriod
2026-12-24 13:26:22.537 INFO Planning session event draft_revision=25 input_revision=1 kind=draft_edited mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e
2026-12-24 13:26:40.962 INFO Planning session event draft_revision=26 input_revision=1 kind=violations_observed mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e violation_codes=visitChargeUnresolved
2026-12-24 13:26:40.962 INFO Planning session event draft_revision=26 input_revision=1 kind=draft_edited mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e
2026-12-24 13:26:47.396 INFO Planning session event draft_revision=27 input_revision=1 kind=draft_edited mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e
2026-12-24 13:26:53.091 INFO Planning session event draft_revision=28 input_revision=1 kind=violations_observed mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e violation_codes=travelGap
2026-12-24 13:26:53.091 INFO Planning session event draft_revision=28 input_revision=1 kind=draft_edited mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e
2026-12-24 13:27:01.819 INFO Planning session event draft_revision=29 input_revision=1 kind=violations_observed mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e violation_codes=travelGap
2026-12-24 13:27:01.819 INFO Planning session event draft_revision=29 input_revision=1 kind=draft_edited mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e
2026-12-24 13:27:09.961 INFO Planning session event draft_revision=30 input_revision=1 kind=violations_observed mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e violation_codes=travelGap
2026-12-24 13:27:09.961 INFO Planning session event draft_revision=30 input_revision=1 kind=draft_edited mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e
2026-12-24 13:27:22.143 INFO Planning session event draft_revision=31 input_revision=1 kind=draft_edited mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e
2026-12-24 13:27:50.176 INFO Planning session event draft_revision=31 input_revision=1 kind=save_accepted mode=manual session_id=41322479-c265-4971-86ce-58cdfc2aaf8e
```

</details>

<details>
<summary><code>d06</code>, agent: 95.9 s</summary>

```text
2026-12-24 15:20:18.676 INFO Planning session event draft_revision=1 input_revision=1 kind=planning_started mode=agent session_id=04207eaa-0f42-4a6a-9e49-e02791ae1bc0
2026-12-24 15:21:51.851 INFO Planning session event draft_revision=3 input_revision=2 kind=inputs_changed mode=agent session_id=04207eaa-0f42-4a6a-9e49-e02791ae1bc0
2026-12-24 15:21:54.625 INFO Planning session event draft_revision=3 input_revision=2 kind=save_accepted mode=agent session_id=04207eaa-0f42-4a6a-9e49-e02791ae1bc0
```

</details>

<details>
<summary><code>d06</code>, manual: 65.9 s</summary>

```text
2026-12-24 15:01:09.440 INFO Planning session event draft_revision=1 input_revision=1 kind=planning_started mode=manual session_id=41b54917-43d2-4fe9-82d1-dba4b7192857
2026-12-24 15:01:25.083 INFO Planning session event draft_revision=2 input_revision=2 kind=inputs_changed mode=manual session_id=41b54917-43d2-4fe9-82d1-dba4b7192857
2026-12-24 15:01:32.829 INFO Planning session event draft_revision=3 input_revision=2 kind=draft_edited mode=manual session_id=41b54917-43d2-4fe9-82d1-dba4b7192857
2026-12-24 15:01:32.829 INFO Planning session event draft_revision=3 input_revision=2 kind=violations_observed mode=manual session_id=41b54917-43d2-4fe9-82d1-dba4b7192857 violation_codes=travelGap,visitChargeUnresolved
2026-12-24 15:01:38.777 INFO Planning session event draft_revision=4 input_revision=2 kind=draft_edited mode=manual session_id=41b54917-43d2-4fe9-82d1-dba4b7192857
2026-12-24 15:01:38.777 INFO Planning session event draft_revision=4 input_revision=2 kind=violations_observed mode=manual session_id=41b54917-43d2-4fe9-82d1-dba4b7192857 violation_codes=visitChargeUnresolved
2026-12-24 15:01:43.359 INFO Planning session event draft_revision=5 input_revision=2 kind=draft_edited mode=manual session_id=41b54917-43d2-4fe9-82d1-dba4b7192857
2026-12-24 15:01:50.811 INFO Planning session event draft_revision=6 input_revision=2 kind=draft_edited mode=manual session_id=41b54917-43d2-4fe9-82d1-dba4b7192857
2026-12-24 15:01:50.811 INFO Planning session event draft_revision=6 input_revision=2 kind=violations_observed mode=manual session_id=41b54917-43d2-4fe9-82d1-dba4b7192857 violation_codes=openingPeriod,travelGap
2026-12-24 15:01:54.412 INFO Planning session event draft_revision=7 input_revision=2 kind=draft_edited mode=manual session_id=41b54917-43d2-4fe9-82d1-dba4b7192857
2026-12-24 15:01:54.412 INFO Planning session event draft_revision=7 input_revision=2 kind=violations_observed mode=manual session_id=41b54917-43d2-4fe9-82d1-dba4b7192857 violation_codes=outsideDailyWindow
2026-12-24 15:01:57.771 INFO Planning session event draft_revision=8 input_revision=2 kind=draft_edited mode=manual session_id=41b54917-43d2-4fe9-82d1-dba4b7192857
2026-12-24 15:01:57.771 INFO Planning session event draft_revision=8 input_revision=2 kind=violations_observed mode=manual session_id=41b54917-43d2-4fe9-82d1-dba4b7192857 violation_codes=outsideDailyWindow
2026-12-24 15:02:07.508 INFO Planning session event draft_revision=9 input_revision=2 kind=draft_edited mode=manual session_id=41b54917-43d2-4fe9-82d1-dba4b7192857
2026-12-24 15:02:15.296 INFO Planning session event draft_revision=9 input_revision=2 kind=save_accepted mode=manual session_id=41b54917-43d2-4fe9-82d1-dba4b7192857
```

</details>

<details>
<summary><code>d07</code>, agent: 32.4 s</summary>

```text
2026-12-24 15:31:48.986 INFO Planning session event draft_revision=1 input_revision=1 kind=planning_started mode=agent session_id=df9e91d8-ab24-4b27-b0d3-8a490adbc8ca
2026-12-24 15:32:21.364 INFO Planning session event draft_revision=2 input_revision=1 kind=save_accepted mode=agent session_id=df9e91d8-ab24-4b27-b0d3-8a490adbc8ca
```

</details>

<details>
<summary><code>d07</code>, manual: 61.1 s</summary>

```text
2026-12-24 14:17:09.015 INFO Planning session event draft_revision=1 input_revision=1 kind=planning_started mode=manual session_id=0746c8f3-0a5e-4fc2-92d4-fc9ac8a8f511
2026-12-24 14:17:23.954 INFO Planning session event draft_revision=2 input_revision=1 kind=violations_observed mode=manual session_id=0746c8f3-0a5e-4fc2-92d4-fc9ac8a8f511 violation_codes=travelGap,visitChargeUnresolved
2026-12-24 14:17:23.954 INFO Planning session event draft_revision=2 input_revision=1 kind=draft_edited mode=manual session_id=0746c8f3-0a5e-4fc2-92d4-fc9ac8a8f511
2026-12-24 14:17:31.947 INFO Planning session event draft_revision=3 input_revision=1 kind=violations_observed mode=manual session_id=0746c8f3-0a5e-4fc2-92d4-fc9ac8a8f511 violation_codes=visitChargeUnresolved
2026-12-24 14:17:31.947 INFO Planning session event draft_revision=3 input_revision=1 kind=draft_edited mode=manual session_id=0746c8f3-0a5e-4fc2-92d4-fc9ac8a8f511
2026-12-24 14:17:35.245 INFO Planning session event draft_revision=4 input_revision=1 kind=draft_edited mode=manual session_id=0746c8f3-0a5e-4fc2-92d4-fc9ac8a8f511
2026-12-24 14:17:40.443 INFO Planning session event draft_revision=5 input_revision=1 kind=violations_observed mode=manual session_id=0746c8f3-0a5e-4fc2-92d4-fc9ac8a8f511 violation_codes=openingPeriod,travelGap,visitChargeUnresolved
2026-12-24 14:17:40.443 INFO Planning session event draft_revision=5 input_revision=1 kind=draft_edited mode=manual session_id=0746c8f3-0a5e-4fc2-92d4-fc9ac8a8f511
2026-12-24 14:17:49.143 INFO Planning session event draft_revision=6 input_revision=1 kind=violations_observed mode=manual session_id=0746c8f3-0a5e-4fc2-92d4-fc9ac8a8f511 violation_codes=openingPeriod,travelGap,visitChargeUnresolved
2026-12-24 14:17:49.143 INFO Planning session event draft_revision=6 input_revision=1 kind=draft_edited mode=manual session_id=0746c8f3-0a5e-4fc2-92d4-fc9ac8a8f511
2026-12-24 14:18:04.854 INFO Planning session event draft_revision=7 input_revision=1 kind=violations_observed mode=manual session_id=0746c8f3-0a5e-4fc2-92d4-fc9ac8a8f511 violation_codes=visitChargeUnresolved
2026-12-24 14:18:04.854 INFO Planning session event draft_revision=7 input_revision=1 kind=draft_edited mode=manual session_id=0746c8f3-0a5e-4fc2-92d4-fc9ac8a8f511
2026-12-24 14:18:07.007 INFO Planning session event draft_revision=8 input_revision=1 kind=draft_edited mode=manual session_id=0746c8f3-0a5e-4fc2-92d4-fc9ac8a8f511
2026-12-24 14:18:10.160 INFO Planning session event draft_revision=8 input_revision=1 kind=save_accepted mode=manual session_id=0746c8f3-0a5e-4fc2-92d4-fc9ac8a8f511
```

</details>

<details>
<summary><code>d08</code>, agent: 57.6 s</summary>

```text
2026-12-24 15:23:51.268 INFO Planning session event draft_revision=1 input_revision=1 kind=planning_started mode=agent session_id=da832f28-8734-4692-94d2-d9397d72a65a
2026-12-24 15:24:48.838 INFO Planning session event draft_revision=2 input_revision=1 kind=save_accepted mode=agent session_id=da832f28-8734-4692-94d2-d9397d72a65a
```

</details>

<details>
<summary><code>d08</code>, manual: 158.7 s</summary>

```text
2026-12-24 15:04:36.117 INFO Planning session event draft_revision=1 input_revision=1 kind=planning_started mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d
2026-12-24 15:04:41.559 INFO Planning session event draft_revision=2 input_revision=1 kind=draft_edited mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d
2026-12-24 15:04:41.559 INFO Planning session event draft_revision=2 input_revision=1 kind=violations_observed mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d violation_codes=openingPeriod,travelGap,visitChargeUnresolved
2026-12-24 15:04:53.055 INFO Planning session event draft_revision=3 input_revision=1 kind=draft_edited mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d
2026-12-24 15:04:53.055 INFO Planning session event draft_revision=3 input_revision=1 kind=violations_observed mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d violation_codes=openingPeriod,visitChargeUnresolved
2026-12-24 15:04:55.412 INFO Planning session event draft_revision=4 input_revision=1 kind=draft_edited mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d
2026-12-24 15:04:55.412 INFO Planning session event draft_revision=4 input_revision=1 kind=violations_observed mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d violation_codes=openingPeriod,visitChargeUnresolved
2026-12-24 15:04:57.423 INFO Planning session event draft_revision=5 input_revision=1 kind=draft_edited mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d
2026-12-24 15:04:57.423 INFO Planning session event draft_revision=5 input_revision=1 kind=violations_observed mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d violation_codes=openingPeriod
2026-12-24 15:05:21.112 INFO Planning session event draft_revision=6 input_revision=1 kind=draft_edited mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d
2026-12-24 15:05:21.112 INFO Planning session event draft_revision=6 input_revision=1 kind=violations_observed mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d violation_codes=openingPeriod,visitChargeUnresolved
2026-12-24 15:05:25.365 INFO Planning session event draft_revision=7 input_revision=1 kind=draft_edited mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d
2026-12-24 15:05:28.714 INFO Planning session event draft_revision=8 input_revision=1 kind=draft_edited mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d
2026-12-24 15:05:28.714 INFO Planning session event draft_revision=8 input_revision=1 kind=violations_observed mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d violation_codes=openingPeriod,travelGap,visitChargeUnresolved
2026-12-24 15:05:30.810 INFO Planning session event draft_revision=9 input_revision=1 kind=draft_edited mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d
2026-12-24 15:05:35.389 INFO Planning session event draft_revision=10 input_revision=1 kind=draft_edited mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d
2026-12-24 15:05:35.389 INFO Planning session event draft_revision=10 input_revision=1 kind=violations_observed mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d violation_codes=travelGap,visitChargeUnresolved
2026-12-24 15:05:46.440 INFO Planning session event draft_revision=11 input_revision=1 kind=draft_edited mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d
2026-12-24 15:05:46.440 INFO Planning session event draft_revision=11 input_revision=1 kind=violations_observed mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d violation_codes=travelGap,visitChargeUnresolved
2026-12-24 15:05:50.597 INFO Planning session event draft_revision=12 input_revision=1 kind=draft_edited mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d
2026-12-24 15:05:50.597 INFO Planning session event draft_revision=12 input_revision=1 kind=violations_observed mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d violation_codes=visitChargeUnresolved
2026-12-24 15:05:53.023 INFO Planning session event draft_revision=13 input_revision=1 kind=draft_edited mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d
2026-12-24 15:05:53.023 INFO Planning session event draft_revision=13 input_revision=1 kind=violations_observed mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d violation_codes=participantCapExceeded
2026-12-24 15:05:58.657 INFO Planning session event draft_revision=14 input_revision=1 kind=draft_edited mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d
2026-12-24 15:05:58.657 INFO Planning session event draft_revision=14 input_revision=1 kind=violations_observed mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d violation_codes=participantCapExceeded
2026-12-24 15:06:00.205 INFO Planning session event draft_revision=15 input_revision=1 kind=draft_edited mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d
2026-12-24 15:06:00.205 INFO Planning session event draft_revision=15 input_revision=1 kind=violations_observed mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d violation_codes=visitChargeUnresolved
2026-12-24 15:06:10.436 INFO Planning session event draft_revision=16 input_revision=1 kind=draft_edited mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d
2026-12-24 15:06:10.436 INFO Planning session event draft_revision=16 input_revision=1 kind=violations_observed mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d violation_codes=visitChargeUnresolved
2026-12-24 15:06:11.118 INFO Planning session event draft_revision=17 input_revision=1 kind=draft_edited mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d
2026-12-24 15:06:11.118 INFO Planning session event draft_revision=17 input_revision=1 kind=violations_observed mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d violation_codes=visitChargeUnresolved
2026-12-24 15:06:24.862 INFO Planning session event draft_revision=18 input_revision=1 kind=draft_edited mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d
2026-12-24 15:06:24.862 INFO Planning session event draft_revision=18 input_revision=1 kind=violations_observed mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d violation_codes=visitChargeUnresolved
2026-12-24 15:06:28.235 INFO Planning session event draft_revision=19 input_revision=1 kind=draft_edited mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d
2026-12-24 15:06:30.838 INFO Planning session event draft_revision=20 input_revision=1 kind=draft_edited mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d
2026-12-24 15:06:30.838 INFO Planning session event draft_revision=20 input_revision=1 kind=violations_observed mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d violation_codes=travelGap,visitChargeUnresolved
2026-12-24 15:06:33.112 INFO Planning session event draft_revision=21 input_revision=1 kind=draft_edited mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d
2026-12-24 15:06:33.112 INFO Planning session event draft_revision=21 input_revision=1 kind=violations_observed mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d violation_codes=travelGap
2026-12-24 15:06:38.053 INFO Planning session event draft_revision=22 input_revision=1 kind=draft_edited mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d
2026-12-24 15:06:38.053 INFO Planning session event draft_revision=22 input_revision=1 kind=violations_observed mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d violation_codes=travelGap
2026-12-24 15:06:46.077 INFO Planning session event draft_revision=23 input_revision=1 kind=draft_edited mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d
2026-12-24 15:06:46.077 INFO Planning session event draft_revision=23 input_revision=1 kind=violations_observed mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d violation_codes=travelGap
2026-12-24 15:06:51.925 INFO Planning session event draft_revision=24 input_revision=1 kind=draft_edited mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d
2026-12-24 15:06:55.706 INFO Planning session event draft_revision=25 input_revision=1 kind=draft_edited mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d
2026-12-24 15:06:55.706 INFO Planning session event draft_revision=25 input_revision=1 kind=violations_observed mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d violation_codes=travelGap
2026-12-24 15:07:00.969 INFO Planning session event draft_revision=26 input_revision=1 kind=draft_edited mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d
2026-12-24 15:07:03.224 INFO Planning session event draft_revision=27 input_revision=1 kind=draft_edited mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d
2026-12-24 15:07:14.850 INFO Planning session event draft_revision=27 input_revision=1 kind=save_accepted mode=manual session_id=b35fd87e-c42a-4f58-8e04-81d10b0ba94d
```

</details>

<details>
<summary><code>d09</code>, agent: 192.9 s</summary>

```text
2026-12-24 15:33:27.850 INFO Planning session event draft_revision=1 input_revision=1 kind=planning_started mode=agent session_id=0b8776b9-3bb7-4f53-802d-2c51f5159dde
2026-12-24 15:36:40.728 INFO Planning session event draft_revision=2 input_revision=1 kind=save_accepted mode=agent session_id=0b8776b9-3bb7-4f53-802d-2c51f5159dde
```

</details>

<details>
<summary><code>d09</code>, manual: 69.7 s</summary>

```text
2026-12-24 14:15:51.089 INFO Planning session event draft_revision=1 input_revision=1 kind=planning_started mode=manual session_id=f2d43c39-354f-4661-b230-2dc26144c13b
2026-12-24 14:16:02.832 INFO Planning session event draft_revision=2 input_revision=1 kind=violations_observed mode=manual session_id=f2d43c39-354f-4661-b230-2dc26144c13b violation_codes=travelGap
2026-12-24 14:16:02.832 INFO Planning session event draft_revision=2 input_revision=1 kind=draft_edited mode=manual session_id=f2d43c39-354f-4661-b230-2dc26144c13b
2026-12-24 14:16:10.847 INFO Planning session event draft_revision=3 input_revision=1 kind=draft_edited mode=manual session_id=f2d43c39-354f-4661-b230-2dc26144c13b
2026-12-24 14:16:15.237 INFO Planning session event draft_revision=4 input_revision=1 kind=draft_edited mode=manual session_id=f2d43c39-354f-4661-b230-2dc26144c13b
2026-12-24 14:16:21.999 INFO Planning session event draft_revision=5 input_revision=1 kind=violations_observed mode=manual session_id=f2d43c39-354f-4661-b230-2dc26144c13b violation_codes=travelGap,visitChargeUnresolved
2026-12-24 14:16:21.999 INFO Planning session event draft_revision=5 input_revision=1 kind=draft_edited mode=manual session_id=f2d43c39-354f-4661-b230-2dc26144c13b
2026-12-24 14:16:26.361 INFO Planning session event draft_revision=6 input_revision=1 kind=violations_observed mode=manual session_id=f2d43c39-354f-4661-b230-2dc26144c13b violation_codes=travelGap
2026-12-24 14:16:26.361 INFO Planning session event draft_revision=6 input_revision=1 kind=draft_edited mode=manual session_id=f2d43c39-354f-4661-b230-2dc26144c13b
2026-12-24 14:16:31.756 INFO Planning session event draft_revision=7 input_revision=1 kind=violations_observed mode=manual session_id=f2d43c39-354f-4661-b230-2dc26144c13b violation_codes=openingPeriod
2026-12-24 14:16:31.756 INFO Planning session event draft_revision=7 input_revision=1 kind=draft_edited mode=manual session_id=f2d43c39-354f-4661-b230-2dc26144c13b
2026-12-24 14:16:57.014 INFO Planning session event draft_revision=8 input_revision=1 kind=draft_edited mode=manual session_id=f2d43c39-354f-4661-b230-2dc26144c13b
2026-12-24 14:17:00.763 INFO Planning session event draft_revision=8 input_revision=1 kind=save_accepted mode=manual session_id=f2d43c39-354f-4661-b230-2dc26144c13b
```

</details>

<details>
<summary><code>d10</code>, agent: 47.4 s</summary>

```text
2026-12-24 15:38:02.999 INFO Planning session event draft_revision=1 input_revision=1 kind=planning_started mode=agent session_id=fbe88f80-dbe9-4561-a07e-1d98b04f275f
2026-12-24 15:38:50.378 INFO Planning session event draft_revision=2 input_revision=1 kind=save_accepted mode=agent session_id=fbe88f80-dbe9-4561-a07e-1d98b04f275f
```

</details>

<details>
<summary><code>d10</code>, manual: 143.2 s</summary>

```text
2026-12-24 14:04:03.191 INFO Planning session event draft_revision=1 input_revision=1 kind=planning_started mode=manual session_id=decffc12-591e-437a-97ad-7f0d9fff9d8d
2026-12-24 14:04:15.538 INFO Planning session event draft_revision=2 input_revision=1 kind=violations_observed mode=manual session_id=decffc12-591e-437a-97ad-7f0d9fff9d8d violation_codes=openingPeriod,travelGap,visitChargeUnresolved
2026-12-24 14:04:15.538 INFO Planning session event draft_revision=2 input_revision=1 kind=draft_edited mode=manual session_id=decffc12-591e-437a-97ad-7f0d9fff9d8d
2026-12-24 14:04:25.672 INFO Planning session event draft_revision=3 input_revision=1 kind=violations_observed mode=manual session_id=decffc12-591e-437a-97ad-7f0d9fff9d8d violation_codes=openingPeriod,visitChargeUnresolved
2026-12-24 14:04:25.672 INFO Planning session event draft_revision=3 input_revision=1 kind=draft_edited mode=manual session_id=decffc12-591e-437a-97ad-7f0d9fff9d8d
2026-12-24 14:04:55.774 INFO Planning session event draft_revision=4 input_revision=1 kind=draft_edited mode=manual session_id=decffc12-591e-437a-97ad-7f0d9fff9d8d
2026-12-24 14:05:05.171 INFO Planning session event draft_revision=5 input_revision=1 kind=violations_observed mode=manual session_id=decffc12-591e-437a-97ad-7f0d9fff9d8d violation_codes=travelGap
2026-12-24 14:05:05.171 INFO Planning session event draft_revision=5 input_revision=1 kind=draft_edited mode=manual session_id=decffc12-591e-437a-97ad-7f0d9fff9d8d
2026-12-24 14:05:10.935 INFO Planning session event draft_revision=6 input_revision=1 kind=violations_observed mode=manual session_id=decffc12-591e-437a-97ad-7f0d9fff9d8d violation_codes=travelGap
2026-12-24 14:05:10.935 INFO Planning session event draft_revision=6 input_revision=1 kind=draft_edited mode=manual session_id=decffc12-591e-437a-97ad-7f0d9fff9d8d
2026-12-24 14:05:13.969 INFO Planning session event draft_revision=7 input_revision=1 kind=violations_observed mode=manual session_id=decffc12-591e-437a-97ad-7f0d9fff9d8d violation_codes=travelGap
2026-12-24 14:05:13.969 INFO Planning session event draft_revision=7 input_revision=1 kind=draft_edited mode=manual session_id=decffc12-591e-437a-97ad-7f0d9fff9d8d
2026-12-24 14:05:26.023 INFO Planning session event draft_revision=8 input_revision=1 kind=draft_edited mode=manual session_id=decffc12-591e-437a-97ad-7f0d9fff9d8d
2026-12-24 14:05:30.734 INFO Planning session event draft_revision=9 input_revision=1 kind=violations_observed mode=manual session_id=decffc12-591e-437a-97ad-7f0d9fff9d8d violation_codes=travelGap,visitChargeUnresolved
2026-12-24 14:05:30.734 INFO Planning session event draft_revision=9 input_revision=1 kind=draft_edited mode=manual session_id=decffc12-591e-437a-97ad-7f0d9fff9d8d
2026-12-24 14:05:35.531 INFO Planning session event draft_revision=10 input_revision=1 kind=violations_observed mode=manual session_id=decffc12-591e-437a-97ad-7f0d9fff9d8d violation_codes=visitChargeUnresolved
2026-12-24 14:05:35.531 INFO Planning session event draft_revision=10 input_revision=1 kind=draft_edited mode=manual session_id=decffc12-591e-437a-97ad-7f0d9fff9d8d
2026-12-24 14:05:39.465 INFO Planning session event draft_revision=11 input_revision=1 kind=draft_edited mode=manual session_id=decffc12-591e-437a-97ad-7f0d9fff9d8d
2026-12-24 14:05:46.000 INFO Planning session event draft_revision=12 input_revision=1 kind=violations_observed mode=manual session_id=decffc12-591e-437a-97ad-7f0d9fff9d8d violation_codes=openingPeriod,travelGap
2026-12-24 14:05:46.000 INFO Planning session event draft_revision=12 input_revision=1 kind=draft_edited mode=manual session_id=decffc12-591e-437a-97ad-7f0d9fff9d8d
2026-12-24 14:05:50.881 INFO Planning session event draft_revision=13 input_revision=1 kind=draft_edited mode=manual session_id=decffc12-591e-437a-97ad-7f0d9fff9d8d
2026-12-24 14:05:53.973 INFO Planning session event draft_revision=14 input_revision=1 kind=draft_edited mode=manual session_id=decffc12-591e-437a-97ad-7f0d9fff9d8d
2026-12-24 14:05:54.395 INFO Planning session event draft_revision=15 input_revision=1 kind=draft_edited mode=manual session_id=decffc12-591e-437a-97ad-7f0d9fff9d8d
2026-12-24 14:05:54.671 INFO Planning session event draft_revision=16 input_revision=1 kind=draft_edited mode=manual session_id=decffc12-591e-437a-97ad-7f0d9fff9d8d
2026-12-24 14:06:02.739 INFO Planning session event draft_revision=17 input_revision=1 kind=violations_observed mode=manual session_id=decffc12-591e-437a-97ad-7f0d9fff9d8d violation_codes=travelGap
2026-12-24 14:06:02.739 INFO Planning session event draft_revision=17 input_revision=1 kind=draft_edited mode=manual session_id=decffc12-591e-437a-97ad-7f0d9fff9d8d
2026-12-24 14:06:06.862 INFO Planning session event draft_revision=18 input_revision=1 kind=draft_edited mode=manual session_id=decffc12-591e-437a-97ad-7f0d9fff9d8d
2026-12-24 14:06:26.414 INFO Planning session event draft_revision=18 input_revision=1 kind=save_accepted mode=manual session_id=decffc12-591e-437a-97ad-7f0d9fff9d8d
```

</details>
