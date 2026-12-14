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

| Field                                         | Source                                                                                                                                    | Value                                                                                          |
| --------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------- |
| Tested revision (commit and branch)           | `git rev-parse --short HEAD` and the branch, with a clean worktree                                                                        | _pending_                                                                                      |
| Run date and time (Asia/Ho_Chi_Minh)          | The start of the run                                                                                                                      | _pending_                                                                                      |
| Checked release and digest                    | The harness ready line, and `published` in the `migration status` attachment                                                              | `hcm-r9`, digest _pending_                                                                     |
| Holiday calendar versions                     | `calendars` in the `migration status` attachment                                                                                          | _pending_                                                                                      |
| Resolved model profile version                | `profileVersion` in the settings file. The harness configures it, and each run pins it at admission. The session state does not report it | _pending_                                                                                      |
| Configured model ID                           | `modelId` in the settings file                                                                                                            | _pending_                                                                                      |
| Model request shape                           | The prompt revisions in the resolved profile version. See [Request Shape](#request-shape)                                                 | `json_object` with the output schema stated after the instructions (`proposal-3+generation-3`) |
| Model ID reported by the provider             | `model` of each metered call in the `model calls of <run ID>` attachments. Record every distinct value                                    | _pending_                                                                                      |
| Endpoint host (no path or key)                | `endpoint` in the settings file                                                                                                           | _pending_                                                                                      |
| Browser and Playwright version                | `npx playwright --version` and the Chromium version it installs                                                                           | _pending_                                                                                      |
| Harness ceilings (`maxRequests`, `maxTokens`) | `ceilings` in the `meter ceilings` attachment                                                                                             | _pending_                                                                                      |
| Ceiling reached, if any                       | `reached` in the `meter ceilings` attachment, and any call with the outcome `refused`                                                     | _pending_                                                                                      |
| Account cap, scope and tier                   | The provider account settings                                                                                                             | _pending_                                                                                      |
| Person who set or approved the account cap    | The cap owner                                                                                                                             | _pending_                                                                                      |
| Pricing page URL, date read and prices        | The provider's pricing page on the run date                                                                                               | _pending_                                                                                      |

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

| Model ID  | Result (accepted, overloaded or refused) | Time      |
| --------- | ---------------------------------------- | --------- |
| _pending_ | _pending_                                | _pending_ |

## Superseded Attempts

These attempts ran on an earlier bundle. They do not count toward the acceptance criteria, and their evidence is kept on #709.

| Date       | Candidate | Bundle                    | Model              | Result                                                                     |
| ---------- | --------- | ------------------------- | ------------------ | -------------------------------------------------------------------------- |
| 2026-12-14 | `7ffbeb9` | `proposal-2+generation-3` | `gemini-3.7-flash` | `01-individual-probe` failed. The run ended `limited` (`processingLimit`). |

The model followed the instruction to change the filters to see other places. It called `search_places` seven times and used 9 of the 12 tool attempts, all with valid arguments. Its input grew from 1,377 to 10,602 tokens per turn, and the proposal answer then exceeded the 30-second model window. The eight successful turns used 50,473 input and 338 output tokens. Usage of the failed turn is unknown. Journeys 02–06 did not run. FEAT-006-T13.6 changed the proposal instructions in response.

## Run Outcome

| Journey                  | Acceptance                          | Outcome   | Stop reason, if any |
| ------------------------ | ----------------------------------- | --------- | ------------------- |
| `01-individual-probe`    | T13.2-AC-01                         | _pending_ | _pending_           |
| `02-group-of-two`        | T13.2-AC-01, AC-03, AC-06 and AC-07 | _pending_ | _pending_           |
| `03-shortfall`           | T13.2-AC-02                         | _pending_ | _pending_           |
| `04-injected-repair`     | T13.2-AC-05                         | _pending_ | _pending_           |
| `05-twenty-participants` | T13.2-AC-04                         | _pending_ | _pending_           |
| `06-exposure-evidence`   | Exposure record                     | _pending_ | _pending_           |

## Run Evidence

Fill in one table for each run, from the `model calls of <run ID>` attachment, the run state and the run's `Agent run evidence` log lines.

### Run: Individual Probe

`01-individual-probe`. Proposal stage only.

| Measure                                            | Value     |
| -------------------------------------------------- | --------- |
| Run ID                                             | _pending_ |
| Model calls (metered and recorded)                 | _pending_ |
| Input tokens                                       | _pending_ |
| Output tokens                                      | _pending_ |
| Tool attempts by name and origin                   | _pending_ |
| Tool attempts with invalid arguments               | _pending_ |
| Counted tool calls (at most 12)                    | _pending_ |
| Repair rounds                                      | _pending_ |
| Limit exits (limit named, or none)                 | _pending_ |
| End state and result (valid, limited or shortfall) | _pending_ |
| Active processing time                             | _pending_ |
| Queue wait                                         | _pending_ |
| Confirmation wait                                  | _pending_ |
| Cost per plan (billed and list-price equivalent)   | _pending_ |
| Request scan (name, email, access token, key)      | _pending_ |

### Run: Group of Two

`02-group-of-two`. One run with a proposal stage and a generation stage: record both stages in this table.

| Measure                                            | Value     |
| -------------------------------------------------- | --------- |
| Run ID                                             | _pending_ |
| Model calls (metered and recorded)                 | _pending_ |
| Input tokens                                       | _pending_ |
| Output tokens                                      | _pending_ |
| Tool attempts by name and origin                   | _pending_ |
| Tool attempts with invalid arguments               | _pending_ |
| Counted tool calls (at most 12)                    | _pending_ |
| Repair rounds                                      | _pending_ |
| Limit exits (limit named, or none)                 | _pending_ |
| End state and result (valid, limited or shortfall) | _pending_ |
| Active processing time                             | _pending_ |
| Queue wait                                         | _pending_ |
| Confirmation wait                                  | _pending_ |
| Cost per plan (billed and list-price equivalent)   | _pending_ |
| Request scan (name, email, access token, key)      | _pending_ |

### Run: Shortfall

`03-shortfall`. Proposal stage only, ending with `candidateShortfall`.

| Measure                                            | Value     |
| -------------------------------------------------- | --------- |
| Run ID                                             | _pending_ |
| Model calls (metered and recorded)                 | _pending_ |
| Input tokens                                       | _pending_ |
| Output tokens                                      | _pending_ |
| Tool attempts by name and origin                   | _pending_ |
| Tool attempts with invalid arguments               | _pending_ |
| Counted tool calls (at most 12)                    | _pending_ |
| Repair rounds                                      | _pending_ |
| Limit exits (limit named, or none)                 | _pending_ |
| End state and result (valid, limited or shortfall) | _pending_ |
| Active processing time                             | _pending_ |
| Queue wait                                         | _pending_ |
| Confirmation wait                                  | _pending_ |
| Cost per plan (billed and list-price equivalent)   | _pending_ |
| Request scan (name, email, access token, key)      | _pending_ |

### Run: Injected Repair

`04-injected-repair`. The meter answers the first draft request itself with the outcome `injected`, and the request never reaches the provider. Count it as a model call, record its token usage as not applicable and leave it out of the cost.

| Measure                                            | Value     |
| -------------------------------------------------- | --------- |
| Run ID                                             | _pending_ |
| Model calls (metered and recorded)                 | _pending_ |
| Input tokens                                       | _pending_ |
| Output tokens                                      | _pending_ |
| Tool attempts by name and origin                   | _pending_ |
| Tool attempts with invalid arguments               | _pending_ |
| Counted tool calls (at most 12)                    | _pending_ |
| Repair rounds                                      | _pending_ |
| Limit exits (limit named, or none)                 | _pending_ |
| End state and result (valid, limited or shortfall) | _pending_ |
| Active processing time                             | _pending_ |
| Queue wait                                         | _pending_ |
| Confirmation wait                                  | _pending_ |
| Cost per plan (billed and list-price equivalent)   | _pending_ |
| Request scan (name, email, access token, key)      | _pending_ |

### Run: Twenty Participants

`05-twenty-participants`. Proposal stage only.

| Measure                                            | Value     |
| -------------------------------------------------- | --------- |
| Run ID                                             | _pending_ |
| Model calls (metered and recorded)                 | _pending_ |
| Input tokens                                       | _pending_ |
| Output tokens                                      | _pending_ |
| Tool attempts by name and origin                   | _pending_ |
| Tool attempts with invalid arguments               | _pending_ |
| Counted tool calls (at most 12)                    | _pending_ |
| Repair rounds                                      | _pending_ |
| Limit exits (limit named, or none)                 | _pending_ |
| End state and result (valid, limited or shortfall) | _pending_ |
| Active processing time                             | _pending_ |
| Queue wait                                         | _pending_ |
| Confirmation wait                                  | _pending_ |
| Cost per plan (billed and list-price equivalent)   | _pending_ |
| Request scan (name, email, access token, key)      | _pending_ |

## Grounding Judgment

| Run       | Place ID  | Participant reference | Score     | Rationale grounded in the checked inputs | Reason if not |
| --------- | --------- | --------------------- | --------- | ---------------------------------------- | ------------- |
| _pending_ | _pending_ | _pending_             | _pending_ | _pending_                                | _pending_     |

## Exposure

| Check                                      | Source                                                                                                                                                                                          | Observed  |
| ------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------- |
| Applied additive schema (migration status) | `06-exposure-evidence`, attachment `migration status`                                                                                                                                           | _pending_ |
| No-store headers on protected responses    | `01-individual-probe`, attachment `no-store headers` (session, evaluation, run and proposal)                                                                                                    | _pending_ |
| Progress access loss on suspension         | `06-exposure-evidence`, attachment `stream on suspension`. The closure is asserted in the controlled journey T12.4-AC-04 ("Suspending Linh closes the open stream and refuses the run to her"). | _pending_ |

## Acceptance Coverage

Each acceptance ID is observed with the real model in this run or covered by reused controlled evidence. The reused evidence runs in required CI with the scripted provider or fixed inputs, and it covers rows that a real model cannot be made to produce on demand.

| Acceptance ID | Observed with the Real Model                                                                                                      | Reused Controlled Evidence                                                                                                                                                                                                                                                                                                             | Result    |
| ------------- | --------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------- |
| AC-004        | `01-individual-probe` and `02-group-of-two`: complete proposal of 8–12 eligible places, scores and a day frame (T13.2-AC-01)      | None                                                                                                                                                                                                                                                                                                                                   | _pending_ |
| AC-005        | `03-shortfall`: seven eligible places, an explanation and no confirmation (T13.2-AC-02)                                           | None                                                                                                                                                                                                                                                                                                                                   | _pending_ |
| AC-006        | `02-group-of-two`: two concurrent confirmations, one generation, the pin kept and the removal excluded (T13.2-AC-03)              | None                                                                                                                                                                                                                                                                                                                                   | _pending_ |
| AC-010        | `05-twenty-participants`: proposal within the allowance and no personal data in the model requests (T13.2-AC-04)                  | None                                                                                                                                                                                                                                                                                                                                   | _pending_ |
| AC-013        | `04-injected-repair`: repair after the injected malformed stop time, the pin kept and the removal excluded (T13.2-AC-05)          | None                                                                                                                                                                                                                                                                                                                                   | _pending_ |
| AC-015        | `02-group-of-two`: counted calls at most twelve, and a valid end or a red warning that names the limit (T13.2-AC-03)              | The four limit rows: T12.6 journeys in `plans/agent-limits-and-shortfalls.spec.ts` (T12.6-AC-03: twelve counted calls, both repair rounds, exhausted provider allowance, ninety active seconds)                                                                                                                                        | _pending_ |
| AC-021        | `02-group-of-two`: the edited estimate equals the backend sum of the checked selections (T13.2-AC-06)                             | T12.7-AC-01 in `plans/agent-spending-and-save-rules.spec.ts`, when the real edit lands on a free option and leaves the estimate unchanged                                                                                                                                                                                              | _pending_ |
| AC-024        | `02-group-of-two`: the missing-forecast warning and the retired-option rejection (T13.2-AC-06)                                    | Break, travel gap, holiday closure, unverified holiday hours and changed price: T12.7-AC-04 journeys in `plans/agent-spending-and-save-rules.spec.ts`. The two rain rows: TS-01 `TestCheckFeasibilityRainAboveSixtyPercent`, where an overlap with a 70 percent hour is a rain violation and an overlap with exactly 60 percent is not | _pending_ |
| AC-025        | `02-group-of-two`: two concurrent Saves, one schedule, the other member denied before and reading after, provenance (T13.2-AC-07) | None                                                                                                                                                                                                                                                                                                                                   | _pending_ |
| AC-032        | `02-group-of-two`: spending and validation checks dispatched within the counted calls (T13.2-AC-03)                               | The twelve-call boundary: `TestAgentGenerationStageCompletesOnTheLastTwoAttempts` and `TestAgentAllowanceAllowsTheLastRequiredChecks`                                                                                                                                                                                                  | _pending_ |
| AC-035        | [Grounding Judgment](#grounding-judgment) of the completed proposals                                                              | The three refusals (missing score, score of 11, invented place detail): T12.6-AC-02 in `plans/agent-limits-and-shortfalls.spec.ts`                                                                                                                                                                                                     | _pending_ |

## Sign-Off

| Role        | Name      | Date      | Decision  |
| ----------- | --------- | --------- | --------- |
| Engineering | _pending_ | _pending_ | _pending_ |
| Operations  | _pending_ | _pending_ | _pending_ |

Feature sign-off and public enablement are separate decisions. FEAT-007 owns the official scorer and the CLI quality gate.
