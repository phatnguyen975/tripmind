# Agent Planning — Real-Model Qualification Record

This record supports **FEAT-006-T13.3** (the procedure, the evidence fields and the acceptance coverage) and **FEAT-006-T13.4** (the keyed run that fills it in) under the parent ticket [#567](https://github.com/phatnguyen975/tripmind/issues/567). The journeys are in `apps/web/tests/e2e/journeys/qualification/`. Their real-model differences are in `support/qualification.ts`.

> **Confidentiality Rule:** Never record the model API key, passwords, access tokens, refresh cookies, raw prompts or raw model responses in this file, in issue comments or in retained artifacts. Use synthetic accounts only. Record values that the harness reports: the meter's counts and flags, the run evidence fields and the proposal attachment.

Fields marked _pending_ are filled in by T13.4. Mark a field that cannot be observed as _unknown_ and give the reason. Never estimate a value that was not observed.

## Procedure

### 1. Prepare the Settings File

1. Create the settings file at a git-ignored path, such as `.agenix/real-model-settings.json` in the repository root. The harness refuses a file that git would track. A path outside the repository is also accepted.
2. Write these fields in the file. Use an editor, not a command argument or a shell history entry.

   | Field            | Value                                                                                                            |
   | ---------------- | ---------------------------------------------------------------------------------------------------------------- |
   | `endpoint`       | The provider's OpenAI-compatible Chat Completions base URL.                                                      |
   | `modelId`        | The model ID that passed the probe in step 3.                                                                    |
   | `profileVersion` | The model profile version under test. A new model ID, prompt or rule needs a new profile version.                |
   | `apiKey`         | The backend-only key. It stays in this file and in the harness, and the meter flags any request that carries it. |
   | `maxRequests`    | The harness ceiling on model requests for the whole qualification run.                                           |
   | `maxTokens`      | The harness ceiling on total tokens for the whole qualification run.                                             |

3. Probe the model ID with one minimal request before the qualification run. Start from the newest Flash model and move down when a model is overloaded or refused. Do not use a Flash-Lite model. Pass the key from a file, for example with `curl -H @<header file>`, never in an argument. Record each probed ID and its result in [Model Probe](#model-probe).

### 2. Set the Account Cap

Set the spending cap or quota on the provider account before the run, and record the cap, its scope and the person who set it in [Run Metadata](#run-metadata). A free-tier key has no billing. In that case, record the free tier and its rate limits as the cap, and the person who approved its use. The harness ceilings in the settings file must stay within the account cap.

### 3. Run in Order, Cheapest First

From `apps/web/`, with Docker running:

```sh
JOURNEY_REAL_MODEL_SETTINGS=<settings file path> PLAYWRIGHT_HTML_OPEN=never \
  npm run e2e:journeys -- qualification/ --max-failures=1 --reporter=list,html
```

The runner passes every argument after `--` to `playwright test`. Outside CI the configured reporter is only `list`, so `--reporter=list,html` is needed to keep the attachments. `PLAYWRIGHT_HTML_OPEN=never` stops the report from opening and waiting after a failure.

- Playwright runs the journeys on one worker in file order, cheapest first: `01-individual-probe`, `02-group-of-two`, `03-shortfall`, `04-injected-repair`, `05-twenty-participants`, then `06-exposure-evidence`.
- Run only `qualification/`. The other journeys use the scripted provider's controls, which a real-model harness does not serve.
- `--max-failures=1` stops the run at the first failure, so that a failed probe spends nothing further.
- The HTML report in `apps/web/playwright-report/` keeps the JSON attachments that this record is filled from. The backend log is kept in `apps/web/journey-logs/backend.log`. Both paths are git-ignored. Do not commit them or attach them to an issue. Copy only the fields this record asks for.
- Confirm that the harness ready line reports `model: "real"` and the `hcm-r9` release, and record its digest.

### 4. Stop Conditions

Stop the qualification, and record the reason in [Run Outcome](#run-outcome), when any of these happens:

- A meter ceiling is reached. The `meter ceilings` attachment names it in `reached`, and later model calls have the outcome `refused`.
- The individual probe fails. `--max-failures=1` then ends the run.
- The provider refuses the account, reports an exhausted quota or overload on every probed model ID, or reports a spend that the account cap does not allow.
- A request scan flag is true: a member name, an email, an access token or the key was found in a model request. Do not copy anything from the run. Record only the flag and the journey.

Do not retry a stopped run with higher ceilings or another key unless the cap owner approves it again. A rerun after a prompt or rule change is new work under a new profile version.

### 5. Judge Grounding for Each Place and Participant

For each completed proposal, use the `proposal of <run ID>` attachment and the checked inputs in `hcm-r9` (place facts, hours, options and reviews) and the selected participants' run-local profile references (interests and visited place IDs). For each place and each participant, decide whether the rationale sentence states only facts that the checked inputs support. Record one row per place and participant in [Grounding Judgment](#grounding-judgment). Record the place ID and the run-local participant reference, never a member name. A rationale that cites an invented detail is a failure, even when the run completed.

### 6. Evidence Rules

- Record counts, durations, token usage, tool names and origins, outcomes and flags. Never record a prompt, a model response, a key or a token.
- Tool attempts come from the `Agent run evidence` log lines of the run (`kind=dispatch` with a `tool` and an `origin`). Model calls are the dispatches that name no tool, minus the run's repair rounds. The run reserves each repair round as such a dispatch.
- Token usage comes from the meter, and it must match the run's recorded usage. The journeys assert this. When the provider reports no usage, record usage and cost per plan as _unknown_.
- Active processing time comes from the run's `processingMs` in the session state and from its `processing` evidence event. Queue and confirmation waits come from the `queue_wait` and `confirmation_wait` evidence events.
- Calculate cost per plan from the provider's pricing page on the run date: input tokens × input price + output tokens × output price, for the model ID and tier used. Record the pricing page URL, the date read, the tier and the per-million-token prices. On a free tier, record the billed amount as 0 and the list-price equivalent from the same page.

## Run Metadata

| Field                                         | Source                                                                                                                                    | Value                                                                                                                                                                                                                                                                                                                           |
| --------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Tested revision (commit and branch)           | `git rev-parse --short HEAD` and the branch, with a clean worktree                                                                        | `feat/FEAT-006-T13-real-model-qualification`: `2849b96` for journeys 01 and 03; `e61cbbc` for 04, 05 and 06; `d7ddbf2` for the final 02 run. The product code is the same from `e61cbbc` on, and later commits change only the journey. `2849b96` differs only in the 30-second model window, which no turn of 01 or 03 reached |
| Run date and time (Asia/Ho_Chi_Minh)          | The start of the run                                                                                                                      | 2026-12-14, 14:20–15:35                                                                                                                                                                                                                                                                                                         |
| Checked release and digest                    | The harness ready line, and `published` in the `migration status` attachment                                                              | `hcm-r9`, digest `3ae595063faf4a641c534979484efa4c085f0ec4539534e1c0bff0fb22cbec40`                                                                                                                                                                                                                                             |
| Holiday calendar versions                     | `calendars` in the `migration status` attachment                                                                                          | `VN-2026-r1` and `VN-2027-r1`, both active                                                                                                                                                                                                                                                                                      |
| Resolved model profile version                | `profileVersion` in the settings file. The harness configures it, and each run pins it at admission. The session state does not report it | `agent-planning-gemini-v1` followed by the bundle digest. The session state does not report the digest                                                                                                                                                                                                                          |
| Configured model ID                           | `modelId` in the settings file                                                                                                            | `gemini-3.6-flash`                                                                                                                                                                                                                                                                                                              |
| Model request shape                           | The prompt revisions in the resolved profile version. See [Request Shape](#request-shape)                                                 | `json_object` with the output schema stated after the instructions (`proposal-3+generation-3`)                                                                                                                                                                                                                                  |
| Model ID reported by the provider             | `model` of each metered call in the `model calls of <run ID>` attachments. Record every distinct value                                    | `gemini-3.6-flash` (every metered call of run `ea8c13dd`)                                                                                                                                                                                                                                                                       |
| Endpoint host (no path or key)                | `endpoint` in the settings file                                                                                                           | `generativelanguage.googleapis.com`                                                                                                                                                                                                                                                                                             |
| Browser and Playwright version                | `npx playwright --version` and the Chromium version it installs                                                                           | Playwright 1.65.1 with its Chromium headless shell (build 1255)                                                                                                                                                                                                                                                                 |
| Harness ceilings (`maxRequests`, `maxTokens`) | `ceilings` in the `meter ceilings` attachment                                                                                             | From the settings file: 18 and 400,000 for 05, 06 and 04; 7 and 400,000 for the final 02 run. The `meter ceilings` attachment was not kept                                                                                                                                                                                      |
| Ceiling reached, if any                       | `reached` in the `meter ceilings` attachment, and any call with the outcome `refused`                                                     | None in the counted runs. In the superseded 02 and 04 retry on `e61cbbc`, the ceiling of 7 refused one call of run `88979587`                                                                                                                                                                                                   |
| Account cap, scope and tier                   | The provider account settings                                                                                                             | Free tier with billing off. About 20 requests per model per day were observed, and `gemini-3.5-flash` hit a per-minute limit. A 1 USD billed cap was used only for the superseded `gemini-3.7-flash` attempt on `7ffbeb9`                                                                                                       |
| Person who set or approved the account cap    | The cap owner                                                                                                                             | @AkiraTomori (maintainer)                                                                                                                                                                                                                                                                                                       |
| Pricing page URL, date read and prices        | The provider's pricing page on the run date                                                                                               | _unknown_: the pricing page was not read. Free tier, so 0 billed                                                                                                                                                                                                                                                                |

### Request Shape

From `proposal-2` and `generation-3`, and unchanged in `proposal-3`, each request declares the stage's tools, asks for `response_format` of type `json_object`, and states the stage's output schema after the instructions. The backend checks every answer and tool argument against the pinned schemas, and an answer that breaks them goes to repair. The earlier bundle sent the output schema as a `json_schema` response format, so the provider constrained the answer to it.

The Gemini endpoint refused that request. These probes on 2026-12-14 sent the adapter's own test request to `gemini-3.8-flash`, with one part changed at a time:

| Request                                                                                                                        | Result                                                                                |
| ------------------------------------------------------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------- |
| Tools and the full stage schema as `json_schema` (the earlier bundle)                                                          | Refused: 400 `INVALID_ARGUMENT`                                                       |
| The full stage schema as `json_schema`, no tools                                                                               | Refused: 400, the schema "produces a constraint that has too many states for serving" |
| A small schema (without `minItems`, `maxItems`, `minimum`, `maximum`, `format`, `minLength`, `maxLength`, `pattern`), no tools | Accepted                                                                              |
| Tools only                                                                                                                     | Accepted, with a `get_profile` call                                                   |
| Tools and the small schema as `json_schema`                                                                                    | Refused: 400 `INVALID_ARGUMENT`                                                       |
| Tools and `json_object`                                                                                                        | Accepted, with a `get_profile` call                                                   |

`gemini-3.7-flash`, `gemini-3.6-flash`, `gemini-3.5-flash` and `gemini-3-flash-preview` refused the earlier bundle's request in the same way.

Open question for [ADR 0012](../../../../../docs/blueprint/decisions/0012-hosted-model-api.md) and feature acceptance: the ADR requires a provider change to pass "the same tool, output and usage contract". The maintainer must decide whether that contract is met when only the backend holds the answer to the output schema and the provider does not constrain it, and whether the record of this request shape needs an amendment to the ADR.

From `proposal-3`, the proposal instructions limit searching. One `search_places` call usually returns enough eligible places. The model searches again only when a search returned fewer than 8 eligible places, or when a traveler's interests need another kind of place, and it stops once it has 12 candidates. The earlier instruction to change the filters to see other places is gone. See [Superseded Attempts](#superseded-attempts) for the run that led to this change.

### Model Probe

| Model ID              | Result (accepted, overloaded or refused)                                            | Time   |
| --------------------- | ----------------------------------------------------------------------------------- | ------ |
| `gemini-3.8-flash`    | Overloaded (503) on a minimal request                                               | —      |
| `gemini-3.7-flash`    | Accepted. A full proposal turn-1 request took 77.4 s on the free tier               | 77.4 s |
| `gemini-3.6-flash`    | Accepted. The same request took 2.2 s, and a two-turn tool and JSON probe conformed | 2.2 s  |
| `gemini-3.5-flash`    | Accepted on a minimal request. In a batch it hit the free per-minute limit          | —      |
| `gemini-flash-latest` | Accepted. Not used, because the alias cannot be pinned                              | —      |
| `gemini-omni-*`       | Refused (429): no free quota                                                        | —      |
| `gemini-2.5-flash`    | Refused (404)                                                                       | —      |

## Superseded Attempts

These attempts ran on an earlier bundle. They do not count toward the acceptance criteria, and their evidence is kept on #709.

| Date       | Candidate | Bundle                    | Model                           | Result                                                                                                                          |
| ---------- | --------- | ------------------------- | ------------------------------- | ------------------------------------------------------------------------------------------------------------------------------- |
| 2026-12-14 | `7ffbeb9` | `proposal-2+generation-3` | `gemini-3.7-flash`              | `01-individual-probe` failed. The run ended `limited` (`processingLimit`).                                                      |
| 2026-12-14 | `2849b96` | `proposal-3+generation-3` | `gemini-3.7-flash` (free)       | `01` failed: the first turn got no answer within 30 s. A later timing request took 77.4 s                                       |
| 2026-12-14 | `2849b96` | `proposal-3+generation-3` | `gemini-3.6-flash`              | `05` failed: the 20-traveler answer exceeded the 30 s model window, which led to `e61cbbc`                                      |
| 2026-12-14 | `e61cbbc` | `proposal-3+generation-3` | `gemini-3.5-flash`              | `01` passed. `03` stopped as `providerLimit` on the free per-minute limit                                                       |
| 2026-12-14 | `e61cbbc` | `proposal-3+generation-3` | `gemini-3.6-flash`              | `02` twice reached `processingLimit` in generation after 23–33 s free-tier waits. `04` was refused by the harness ceiling       |
| 2026-12-14 | `e61cbbc` | `proposal-3+generation-3` | `gemini-3.6-flash`, another key | `04` passed (it is counted). The `02` run finished valid, but the journey stopped on a disabled option box (fixed in `d7ddbf2`) |

The model followed the instruction to change the filters to see other places. It called `search_places` seven times and used 9 of the 12 tool attempts, all with valid arguments. Its input grew from 1,377 to 10,602 tokens per turn, and the proposal answer then exceeded the 30-second model window. The eight successful turns used 50,473 input and 338 output tokens. Usage of the failed turn is unknown. Journeys 02–06 did not run. FEAT-006-T13.6 changed the proposal instructions in response.

## Run Outcome

| Journey                  | Acceptance                          | Outcome                                                                                                  | Stop reason, if any                                                                                                                                                                       |
| ------------------------ | ----------------------------------- | -------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `01-individual-probe`    | T13.2-AC-01                         | Passed (`2849b96`)                                                                                       | —                                                                                                                                                                                         |
| `02-group-of-two`        | T13.2-AC-01, AC-03, AC-06 and AC-07 | Incomplete. The run finished valid, and confirmation, editing and the estimate checks passed (`d7ddbf2`) | The journey's outdoor stop could not be placed after a real afternoon draft (fixed in `0a49614`). The free quota ran out before the Save steps could run again. Override recorded on #709 |
| `03-shortfall`           | T13.2-AC-02                         | Passed (`2849b96`)                                                                                       | —                                                                                                                                                                                         |
| `04-injected-repair`     | T13.2-AC-05                         | Passed (`e61cbbc`)                                                                                       | —                                                                                                                                                                                         |
| `05-twenty-participants` | T13.2-AC-04                         | Passed (`e61cbbc`)                                                                                       | —                                                                                                                                                                                         |
| `06-exposure-evidence`   | Exposure record                     | Passed (`e61cbbc`)                                                                                       | —                                                                                                                                                                                         |

## Run Evidence

Fill in one table for each run, from the `model calls of <run ID>` attachment, the run state and the run's `Agent run evidence` log lines.

### Run: Individual Probe

`01-individual-probe`. Proposal stage only.

| Measure                                            | Value                                                                |
| -------------------------------------------------- | -------------------------------------------------------------------- |
| Run ID                                             | `51c64a1e-a8d0-48b4-9535-497c88e2c856`                               |
| Model calls (metered and recorded)                 | 4                                                                    |
| Input tokens                                       | 10,450                                                               |
| Output tokens                                      | 979                                                                  |
| Tool attempts by name and origin                   | `get_profile` 1, `search_places` 1, `get_menu` 1, all from the model |
| Tool attempts with invalid arguments               | 0                                                                    |
| Counted tool calls (at most 12)                    | 3                                                                    |
| Repair rounds                                      | 0                                                                    |
| Limit exits (limit named, or none)                 | None                                                                 |
| End state and result (valid, limited or shortfall) | `awaiting_confirmation`, a complete proposal                         |
| Active processing time                             | ≈ 47.6 s (the sum of the model turns)                                |
| Queue wait                                         | 12 ms                                                                |
| Confirmation wait                                  | — (proposal only)                                                    |
| Cost per plan (billed and list-price equivalent)   | 0 billed (free tier). List price _unknown_                           |
| Request scan (name, email, access token, key)      | Not kept for this run. See run `ea8c13dd`                            |

### Run: Group of Two

`02-group-of-two`. One run with a proposal stage and a generation stage: record both stages in this table.

| Measure                                            | Value                                                                                                                                                          |
| -------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Run ID                                             | `a3d9cd16-8b4d-4113-8d3d-8814e8fb67d5`                                                                                                                         |
| Model calls (metered and recorded)                 | 6 (4 for the proposal, 2 for generation)                                                                                                                       |
| Input tokens                                       | 22,398                                                                                                                                                         |
| Output tokens                                      | 2,100                                                                                                                                                          |
| Tool attempts by name and origin                   | `get_profile` 1, `search_places` 1, `get_menu` 2, `get_travel_time` 1, `get_weather` 1 from the model; `compute_cost` 1 and `validate_plan` 1 from the backend |
| Tool attempts with invalid arguments               | 0                                                                                                                                                              |
| Counted tool calls (at most 12)                    | 8                                                                                                                                                              |
| Repair rounds                                      | 0                                                                                                                                                              |
| Limit exits (limit named, or none)                 | None                                                                                                                                                           |
| End state and result (valid, limited or shortfall) | `completed`, a valid draft of 8 places                                                                                                                         |
| Active processing time                             | 51.1 s (`processingMs` 51,124)                                                                                                                                 |
| Queue wait                                         | 13 ms for the proposal, 5 ms for generation                                                                                                                    |
| Confirmation wait                                  | 2.65 s                                                                                                                                                         |
| Cost per plan (billed and list-price equivalent)   | 0 billed (free tier). List price _unknown_                                                                                                                     |
| Request scan (name, email, access token, key)      | Not attached by this journey. See run `ea8c13dd`                                                                                                               |

### Run: Shortfall

`03-shortfall`. Proposal stage only, ending with `candidateShortfall`.

| Measure                                            | Value                                                                |
| -------------------------------------------------- | -------------------------------------------------------------------- |
| Run ID                                             | `c77fa29c-eae3-4208-a9ec-17be293487de`                               |
| Model calls (metered and recorded)                 | 5                                                                    |
| Input tokens                                       | 12,319                                                               |
| Output tokens                                      | 676                                                                  |
| Tool attempts by name and origin                   | `get_profile` 1, `search_places` 2, `get_menu` 1, all from the model |
| Tool attempts with invalid arguments               | 0                                                                    |
| Counted tool calls (at most 12)                    | 4                                                                    |
| Repair rounds                                      | 0                                                                    |
| Limit exits (limit named, or none)                 | None                                                                 |
| End state and result (valid, limited or shortfall) | `failed/candidateShortfall`: seven places, not confirmable           |
| Active processing time                             | ≈ 52.7 s (the sum of the model turns)                                |
| Queue wait                                         | 8 ms                                                                 |
| Confirmation wait                                  | — (not confirmable)                                                  |
| Cost per plan (billed and list-price equivalent)   | 0 billed (free tier). List price _unknown_                           |
| Request scan (name, email, access token, key)      | Not kept for this run. See run `ea8c13dd`                            |

### Run: Injected Repair

`04-injected-repair`. The meter answers the first draft request itself with the outcome `injected`, and the request never reaches the provider. Count it as a model call, record its token usage as not applicable and leave it out of the cost.

| Measure                                            | Value                                                                                                                                                          |
| -------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Run ID                                             | `358804ed-b2ff-48dc-bce7-c01fa989a455`                                                                                                                         |
| Model calls (metered and recorded)                 | 6 sent to the provider (4 for the proposal, 2 for generation), plus the harness-injected malformed answer and the reserved repair round                        |
| Input tokens                                       | 20,916                                                                                                                                                         |
| Output tokens                                      | 1,396                                                                                                                                                          |
| Tool attempts by name and origin                   | `get_profile` 1, `search_places` 1, `get_menu` 2, `get_travel_time` 1, `get_weather` 1 from the model; `compute_cost` 1 and `validate_plan` 1 from the backend |
| Tool attempts with invalid arguments               | 0                                                                                                                                                              |
| Counted tool calls (at most 12)                    | 8                                                                                                                                                              |
| Repair rounds                                      | 1                                                                                                                                                              |
| Limit exits (limit named, or none)                 | None                                                                                                                                                           |
| End state and result (valid, limited or shortfall) | `finished`, a valid repaired draft that keeps the pin and excludes the removal                                                                                 |
| Active processing time                             | ≈ 51.5 s (the sum of the model turns)                                                                                                                          |
| Queue wait                                         | 11 ms for the proposal, 5 ms for generation                                                                                                                    |
| Confirmation wait                                  | 1.89 s                                                                                                                                                         |
| Cost per plan (billed and list-price equivalent)   | 0 billed (free tier). List price _unknown_                                                                                                                     |
| Request scan (name, email, access token, key)      | Not attached by this journey. See run `ea8c13dd`                                                                                                               |

### Run: Twenty Participants

`05-twenty-participants`. Proposal stage only.

| Measure                                            | Value                                                                |
| -------------------------------------------------- | -------------------------------------------------------------------- |
| Run ID                                             | `ea8c13dd-c2d0-4dd8-bebe-7dbb1e42ffc2`                               |
| Model calls (metered and recorded)                 | 4 metered, 4 recorded                                                |
| Input tokens                                       | 12,253                                                               |
| Output tokens                                      | 11,444                                                               |
| Tool attempts by name and origin                   | `get_profile` 1, `search_places` 1, `get_menu` 1, all from the model |
| Tool attempts with invalid arguments               | 0                                                                    |
| Counted tool calls (at most 12)                    | 3                                                                    |
| Repair rounds                                      | 0                                                                    |
| Limit exits (limit named, or none)                 | None                                                                 |
| End state and result (valid, limited or shortfall) | `awaiting_confirmation`, 12 places with scores for 20 travelers      |
| Active processing time                             | 76.4 s (`processingMs` 76,409)                                       |
| Queue wait                                         | 13 ms                                                                |
| Confirmation wait                                  | — (proposal only)                                                    |
| Cost per plan (billed and list-price equivalent)   | 0 billed (free tier). List price _unknown_                           |
| Request scan (name, email, access token, key)      | All false in the 4 requests, and nothing unchecked                   |

## Grounding Judgment

The maintainer (@AkiraTomori) judged run `a3d9cd16` on 2026-12-14 ("Grounding OK"). Neither traveler had stated interests, so no rationale may claim one, and none does. Every score is 8.

| Run        | Place ID  | Participant reference | Score   | Rationale grounded in the checked inputs | Reason if not                                                                                                                                      |
| ---------- | --------- | --------------------- | ------- | ---------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------- |
| `a3d9cd16` | p001      | `d13b4143`            | 8       | Yes                                      | —                                                                                                                                                  |
| `a3d9cd16` | p001      | `8c987084`            | 8       | Yes                                      | —                                                                                                                                                  |
| `a3d9cd16` | p002      | `d13b4143`            | 8       | Yes                                      | —                                                                                                                                                  |
| `a3d9cd16` | p002      | `8c987084`            | 8       | Yes                                      | —                                                                                                                                                  |
| `a3d9cd16` | p003      | `d13b4143`            | 8       | Yes                                      | —                                                                                                                                                  |
| `a3d9cd16` | p003      | `8c987084`            | 8       | Yes                                      | —                                                                                                                                                  |
| `a3d9cd16` | p004      | `d13b4143`            | 8       | Yes                                      | —                                                                                                                                                  |
| `a3d9cd16` | p004      | `8c987084`            | 8       | Yes                                      | —                                                                                                                                                  |
| `a3d9cd16` | p005      | `d13b4143`            | 8       | Yes                                      | —                                                                                                                                                  |
| `a3d9cd16` | p005      | `8c987084`            | 8       | Yes                                      | —                                                                                                                                                  |
| `a3d9cd16` | p008      | `d13b4143`            | 8       | Yes                                      | —                                                                                                                                                  |
| `a3d9cd16` | p008      | `8c987084`            | 8       | Yes                                      | —                                                                                                                                                  |
| `a3d9cd16` | p010      | `d13b4143`            | 8       | Yes, incomplete                          | "Vào cửa miễn phí" holds for Vietnamese visitors only. Foreign visitors pay 40,000 VND                                                             |
| `a3d9cd16` | p010      | `8c987084`            | 8       | Yes, incomplete                          | "Vào cửa miễn phí" holds for Vietnamese visitors only. Foreign visitors pay 40,000 VND                                                             |
| `a3d9cd16` | p013      | `d13b4143`            | 8       | Yes                                      | —                                                                                                                                                  |
| `a3d9cd16` | p013      | `8c987084`            | 8       | Yes                                      | —                                                                                                                                                  |
| `a3d9cd16` | p014      | `d13b4143`            | 8       | Yes                                      | —                                                                                                                                                  |
| `a3d9cd16` | p014      | `8c987084`            | 8       | Yes                                      | —                                                                                                                                                  |
| `a3d9cd16` | p015      | `d13b4143`            | 8       | Yes                                      | —                                                                                                                                                  |
| `a3d9cd16` | p015      | `8c987084`            | 8       | Yes                                      | —                                                                                                                                                  |
| `a3d9cd16` | p016      | `d13b4143`            | 8       | Yes                                      | —                                                                                                                                                  |
| `a3d9cd16` | p016      | `8c987084`            | 8       | Yes                                      | —                                                                                                                                                  |
| `a3d9cd16` | p017      | `d13b4143`            | 8       | Yes                                      | —                                                                                                                                                  |
| `a3d9cd16` | p017      | `8c987084`            | 8       | Yes                                      | —                                                                                                                                                  |
| `ea8c13dd` | 12 places | 20 travelers          | 8 (all) | Yes, by automated check                  | 240 rationales checked against `hcm-r9` hours and option prices: no number outside the checked inputs and no other place named. Not judged by hand |

## Exposure

| Check                                      | Source                                                                                                                                                                                          | Observed                                                                                                                                                |
| ------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Applied additive schema (migration status) | `06-exposure-evidence`, attachment `migration status`                                                                                                                                           | Migrations 1–17 applied. `hcm-r9` is published and active with digest `3ae59506…bec40`, and `VN-2026-r1` and `VN-2027-r1` are active (run on `e61cbbc`) |
| No-store headers on protected responses    | `01-individual-probe`, attachment `no-store headers` (session, evaluation, run and proposal)                                                                                                    | Asserted by `01-individual-probe`, which passed on `2849b96`. The attachment was not kept                                                               |
| Progress access loss on suspension         | `06-exposure-evidence`, attachment `stream on suspension`. The closure is asserted in the controlled journey T12.4-AC-04 ("Suspending Linh closes the open stream and refuses the run to her"). | The stream opened with 200 and sent 1 event. It closed within 10.0 s of the suspension, during `processing`, and the run read afterwards returned 401   |

## Acceptance Coverage

Each acceptance ID is observed with the real model in this run or covered by reused controlled evidence. The reused evidence runs in required CI with the scripted provider or fixed inputs, and it covers rows that a real model cannot be made to produce on demand.

| Acceptance ID | Observed with the Real Model                                                                                                      | Reused Controlled Evidence                                                                                                                                                                                                                                                                                                             | Result                                                                                                                                              |
| ------------- | --------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------- |
| AC-004        | `01-individual-probe` and `02-group-of-two`: complete proposal of 8–12 eligible places, scores and a day frame (T13.2-AC-01)      | None                                                                                                                                                                                                                                                                                                                                   | Observed: 01, 05 and 02                                                                                                                             |
| AC-005        | `03-shortfall`: seven eligible places, an explanation and no confirmation (T13.2-AC-02)                                           | None                                                                                                                                                                                                                                                                                                                                   | Observed: 03                                                                                                                                        |
| AC-006        | `02-group-of-two`: two concurrent confirmations, one generation, the pin kept and the removal excluded (T13.2-AC-03)              | None                                                                                                                                                                                                                                                                                                                                   | Observed: 02. The concurrent confirmations returned 202 and 200 for one generation, and the pin and removal were kept                               |
| AC-010        | `05-twenty-participants`: proposal within the allowance and no personal data in the model requests (T13.2-AC-04)                  | None                                                                                                                                                                                                                                                                                                                                   | Observed: 05                                                                                                                                        |
| AC-013        | `04-injected-repair`: repair after the injected malformed stop time, the pin kept and the removal excluded (T13.2-AC-05)          | None                                                                                                                                                                                                                                                                                                                                   | Observed: 04                                                                                                                                        |
| AC-015        | `02-group-of-two`: counted calls at most twelve, and a valid end or a red warning that names the limit (T13.2-AC-03)              | The four limit rows: T12.6 journeys in `plans/agent-limits-and-shortfalls.spec.ts` (T12.6-AC-03: twelve counted calls, both repair rounds, exhausted provider allowance, ninety active seconds)                                                                                                                                        | Observed: no limit exit in the counted runs. Superseded runs ended `processingLimit` and `providerLimit` as specified. Limit rows reused from T12.6 |
| AC-021        | `02-group-of-two`: the edited estimate equals the backend sum of the checked selections (T13.2-AC-06)                             | T12.7-AC-01 in `plans/agent-spending-and-save-rules.spec.ts`, when the real edit lands on a free option and leaves the estimate unchanged                                                                                                                                                                                              | Observed: 02. The estimates were 640,000, 740,000 and 640,000 VND, each equal to the backend sum                                                    |
| AC-024        | `02-group-of-two`: the missing-forecast warning and the retired-option rejection (T13.2-AC-06)                                    | Break, travel gap, holiday closure, unverified holiday hours and changed price: T12.7-AC-04 journeys in `plans/agent-spending-and-save-rules.spec.ts`. The two rain rows: TS-01 `TestCheckFeasibilityRainAboveSixtyPercent`, where an overlap with a 70 percent hour is a rain violation and an overlap with exactly 60 percent is not | Not observed with the real model (override). Covered by T12.7 and TS-01                                                                             |
| AC-025        | `02-group-of-two`: two concurrent Saves, one schedule, the other member denied before and reading after, provenance (T13.2-AC-07) | None                                                                                                                                                                                                                                                                                                                                   | Not observed with the real model (override). Covered by T12.3 and T12.2                                                                             |
| AC-032        | `02-group-of-two`: spending and validation checks dispatched within the counted calls (T13.2-AC-03)                               | The twelve-call boundary: `TestAgentGenerationStageCompletesOnTheLastTwoAttempts` and `TestAgentAllowanceAllowsTheLastRequiredChecks`                                                                                                                                                                                                  | Observed: 02 and 04 ran both backend checks within 8 counted calls. The boundary is reused                                                          |
| AC-035        | [Grounding Judgment](#grounding-judgment) of the completed proposals                                                              | The three refusals (missing score, score of 11, invented place detail): T12.6-AC-02 in `plans/agent-limits-and-shortfalls.spec.ts`                                                                                                                                                                                                     | Observed: grounding of `a3d9cd16` judged OK, and `ea8c13dd` checked automatically. Refusals reused from T12.6                                       |

## Sign-Off

| Role        | Name                      | Date       | Decision                                                                                                                                                 |
| ----------- | ------------------------- | ---------- | -------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Engineering | @AkiraTomori (maintainer) | 2026-12-14 | Accepted incomplete: `OVERRIDE FEAT-006-T13.4 accept-incomplete` for the Save steps of 02 (AC-024 and AC-025 on a real-model draft); rerun at deployment |
| Operations  | @AkiraTomori (maintainer) | 2026-12-14 | Accepted incomplete: `OVERRIDE FEAT-006-T13.4 accept-incomplete` for the Save steps of 02 (AC-024 and AC-025 on a real-model draft); rerun at deployment |

Feature sign-off and public enablement are separate decisions. FEAT-007 owns the official scorer and the CLI quality gate.
