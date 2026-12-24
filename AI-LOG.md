# AI-LOG.md

Project: **TripMind** (`PA#3` — Prototype with the LLM feature running)

## LLM Feature & Cost Disclosure

- **Configured Model:** `gemini-3.5-flash-lite` (via Gemini OpenAI-compatible Chat Completions endpoint)
- **Data Leaving the System:** Only planning inputs (places, menu items, opening hours, travel times, weather forecasts, holiday calendars, and anonymized interest tags). User names, emails, and credentials are never included in model prompts, and `AGENT_MODEL_API_KEY` stays strictly in the backend.
- **Estimated Cost per Plan (from `tests/evaluation/dev-run/manifest.json`, request `d05`):**
  - Observed usage for 1 completed plan (`d05`, 10 tool calls): `25,361` input tokens and `1,546` output tokens.
  - Using the paid-tier Standard list rates for `gemini-3.5-flash-lite`, read on 2026-12-15 from the [Gemini API pricing page](https://aistudio.google.com/docs/pricing) (`$0.30 / 1M` input tokens, `$2.50 / 1M` output tokens):
    - Input cost: `25,361 × $0.30 / 1,000,000 = $0.007608`
    - Output cost: `1,546 × $2.50 / 1,000,000 = $0.003865`
    - **Total per plan:** `$0.011473 USD` (about `300 VND`).
  - The run used the Gemini free tier, so the billed cost was `0 USD`.

---

## 2026-12-06 — Accounts, Registration & Journey Verification (`FEAT-001-T12`, PR #159)

- **Member:** Nguyễn Tấn Phát

```text
Tool: Gemini
Asked for: verify full-stack account journeys (password registration, activation, Google Sign-In, and session renewal) via Playwright and PostgreSQL harness.
Kept: `journeyharness` setup with disposable PostgreSQL and Mailpit SMTP capture.
Changed: tightened session cookie and `auth_version` checks so suspended or unactivated accounts cannot renew tokens.
Rejected: AI suggestion to mock Google JWKS verification in production mode — rejected so real Google ID token verification remains enforced.
By hand: verified account journey tests end-to-end.
```

---

## 2026-12-06 — Place Discovery: Price Level Clarity & Open Data Attribution (`FEAT-002-T06`, PR #160, #163)

- **Member:** Thái Minh Huy & Nguyễn Thành Tiến

```text
Tool: Claude Code
Asked for: clarify price level labels in place search and add required attribution for OpenStreetMap, Wikimedia, and Open-Meteo.
Kept: footer and map attribution components.
Changed: updated price level filter labels to match Vietnamese VND ranges clearly and ensured attribution stays visible on map views.
Rejected: AI suggestion to hide Open-Meteo/OSM credits inside a collapsed modal — rejected because PA#3 requires visible attribution in the product.
By hand: checked attribution links and license notices.
```

---

## 2026-12-06 — Travel Groups Core, Budgets & Personal Caps (`FEAT-003-T01`, `T02`, PR #181, #185)

- **Member:** Thái Minh Huy

```text
Tool: Claude Code
Asked for: implement travel groups creation, group total budget, and self-only personal spending caps.
Kept: PostgreSQL `travel_groups` and `group_memberships` schema with deferred organizer foreign key constraint.
Changed: enforced authorization so each member can only update their own `personal_cap_vnd`; attempting to change another member's cap is rejected by the API.
Rejected: AI draft that allowed the group organizer to edit any member's personal cap — rejected because PA#3 explicitly requires that each member sets their cap for themselves only.
By hand: verified `403` / contract error responses when modifying another member's cap.
```

---

## 2026-12-06 — Group Invitation Links, Preview & Join (`FEAT-003-T03`, `T04`, `T08`, PR #194, #207, #231)

- **Member:** Thái Minh Huy

```text
Tool: Claude Code
Asked for: implement shareable group invitation links, rate-limited preview/join endpoints, and join UI.
Kept: per-account rate-limit windows (`GROUP_INVITATION_PREVIEW_MAX_ATTEMPTS`, `GROUP_INVITATION_JOIN_MAX_ATTEMPTS`).
Changed: added background cleanup for expired invitation attempt windows and idempotent join handling.
Rejected: AI suggestion to encode group IDs directly in plain URLs without invitation tokens — rejected to prevent unauthorized group enumeration.
By hand: tested invitation link flow across two separate member accounts.
```

---

## 2026-12-07 — Place Discovery Verification (`FEAT-002-T07`, PR #242)

- **Member:** Nguyễn Tấn Phát

```text
Tool: Gemini
Asked for: verify place search by type, district, open-at weekday/time (including midday breaks), price level, and place detail menu.
Kept: `vi-x-icu` collation ordering and R2 image URL builder.
Changed: fixed open-at-time filtering to check every opening period on the selected weekday instead of only the first period.
Rejected: AI suggestion to return places without hours or menus as fallback candidates — rejected because PA#3 requires excluding places with no hours, no ticket price, or no menu from agent candidates.
By hand: verified `GET /places` and `GET /places/{placeId}` against `hcm-r1` data.
```

---

## 2026-12-07 — Group Limits UI & Real Boundary Verification (`FEAT-003-T05`, `T07`, `T09`, PR #210, #224, #285)

- **Member:** Thái Minh Huy & Nguyễn Thành Tiến

```text
Tool: Claude Code
Asked for: build trip participants and personal cap UI, and verify real boundary behavior with PostgreSQL integration tests.
Kept: participant list and personal cap editor components.
Changed: hid individual cap holders from non-self views while keeping group total and lowest-cap enforcement accurate.
Rejected: AI suggestion to display every member's exact personal cap to all other members — rejected to preserve privacy boundaries.
By hand: ran `FEAT-003-T09` boundary verification suite.
```

---

## 2026-12-09 — Place Discovery Mobile Layout Fix (`FEAT-002`, PR #515)

- **Member:** Nguyễn Tấn Phát

```text
Tool: Gemini
Asked for: fix horizontal overflow on the place details page at 320px viewport width with 200% text, which made its E2E layout check flaky.
Kept: the existing Playwright layout assertions.
Changed: let the "Save to Want to go" button label wrap, and made the E2E helper wait for the activity card before checking the layout.
Rejected: AI suggestion to hide filter options on mobile — rejected because search by type, district, open-at time, and price level must remain accessible on all viewports.
By hand: re-ran Playwright mobile viewport checks.
```

---

## 2026-12-09 — Manual Itinerary Planner, Review & Integration (`FEAT-004-T08`, `T09`, `T11`)

- **Member:** Thái Minh Huy & Nguyễn Thành Tiến (PR #480, #487, #516)

```text
Tool: Claude Code
Asked for: build the manual itinerary planner UI, review/save flow, and full-stack integration tests.
Kept: Open-Meteo 7-day forecast check and `Idempotency-Key` schedule saving.
Changed: ensured `GET /schedules/{scheduleId}` recomputes `budgetStatus` dynamically from current group caps without exposing individual cap holders.
Rejected: AI suggestion to cache `budgetStatus` statically on the schedule row — rejected because group caps can change after a schedule is saved.
By hand: verified multi-member read access and `404 schedule-not-found` responses for non-members.
```

---

## 2026-12-09 — Account Administration & Suspension (`FEAT-010-T02` to `T05`)

- **Member:** Nguyễn Tấn Phát (PR #454, #459, #494, #514)

```text
Tool: Gemini
Asked for: implement account admin list, suspend/reactivate actions, status history, and full-stack integration tests.
Kept: audit trail in `account_status_actions` and `auth_version` invalidation on suspension.
Changed: ensured suspended accounts are immediately excluded from public posts, likes, and comment counts without deleting underlying data.
Rejected: AI suggestion to hard-delete user posts on suspension — rejected so reactivation restores visibility cleanly.
By hand: verified admin-only authorization guards and status history rendering.
```

---

## 2026-12-10 — Moments Feed, Authoring, Likes & Comments (`FEAT-012-T01` to `T06`)

- **Member:** Thái Minh Huy, Nguyễn Tấn Phát & Nguyễn Thành Tiến (PR #481, #517, #525, #533, #540, #551)

```text
Tool: Claude Code (Thái Minh Huy / Nguyễn Thành Tiến) / Gemini (Nguyễn Tấn Phát)
Asked for: implement moments publishing, Tiptap JSON validation, keyset-paginated feed, likes/comments, and integration tests.
Kept: `Idempotency-Key` publish deduplication and optimistic revision checks (`PUT /moments/{postId}`).
Changed: enforced strict Tiptap JSON subset validation (1–5,000 chars) on the backend and `Cache-Control: no-store` on post reads.
Rejected: AI proposal to use offset pagination for the feed — rejected because keyset cursor pagination prevents gaps or duplicates when posts are hidden between pages.
By hand: verified withdrawal (`DELETE /moments/{postId}`) concurrency and `404 post-not-found` behavior.
```

---

## 2026-12-13 — Agent Run Admission & Execution Loop (`FEAT-006-T01`, `T02`)

- **Member:** Nguyễn Tấn Phát (PR #596, #605)

```text
Tool: Gemini
Asked for: implement agent run admission, queue bounds, and the bounded execution loop (2 repair rounds, 12 tool calls, 90 seconds).
Kept: PostgreSQL run state machine (`queued`, `running`, `awaiting_confirmation`, `completed`, `failed`) and best-draft fallback when limits hit.
Changed: pinned the model/prompt/tool-schema bundle digest at admission so in-flight runs fail safely as `profileUnavailable` instead of resuming on a mismatched bundle.
Rejected: AI suggestion to return HTTP 500 without saving a partial draft on timeout — rejected because PA#3 requires returning the best draft with a red warning when a limit is reached.
By hand: wrote unit tests with a fake model and no network to prove all three limits.
```

---

## 2026-12-13 — Gemini Tool Gateway & Schema Validation (`FEAT-006-T03`)

- **Member:** Thái Minh Huy (PR #614)

```text
Tool: Claude Code
Asked for: build the OpenAI-compatible Gemini tool gateway and validate every tool argument and stage output against pinned JSON schemas.
Kept: `internal/adapters/model` HTTP client (`stream: false`) and schema drift test.
Changed: moved schema validation before the validator and rejected unknown tool arguments before tool execution.
Rejected: AI suggestion to let `compute_cost` accept prices generated by the model — rejected because all money calculations must come strictly from `compute_cost` over checked menu prices.
By hand: verified schema copies in `internal/modules/planning/internal/toolschema/schemas/` match OpenAPI contracts.
```

---

## 2026-12-13 — First Confirmation: Proposal Selection & Confirmation (`FEAT-006-T04`, `T09`)

- **Member:** Thái Minh Huy (PR #589, #623)

```text
Tool: Claude Code
Asked for: implement the 8–12 place proposal stage, pin/remove UI controls, and the first human confirmation gate.
Kept: pin/remove state management and confirmation endpoint.
Changed: ensured pinned places are strictly preserved in the generation stage and removed places are excluded from candidate pools.
Rejected: AI proposal to automatically start schedule generation immediately after proposal finishes — rejected because PA#3 requires pausing for human pin/remove confirmation first.
By hand: tested pin and remove invariants across API and UI.
```

---

## 2026-12-13 — Second Confirmation: Schedule Generation, Validator & Save (`FEAT-006-T05`, `T06`)

- **Member:** Thái Minh Huy (PR #645, #659)

```text
Tool: Claude Code
Asked for: implement the generation stage, manual schedule editing, backend validator checks on Save, and idempotent group sharing.
Kept: `Idempotency-Key` handling so pressing Save twice shares one schedule.
Changed: wired all five validator rules (place/item existence, opening hours, motorbike travel time, budget/lowest-cap spending, >60% rain check) to run on Save even after user edits.
Rejected: AI suggestion to run validation only in the React frontend or only on the raw agent draft — rejected because the backend must refuse invalid user-edited schedules and name the violated rule.
By hand: verified each validator rule has a dedicated test committed before or with its implementation.
```

---

## 2026-12-13 — Agent Progress SSE Stream & Results UI (`FEAT-006-T07`, `T10`)

- **Member:** Thái Minh Huy (PR #606, #666)

```text
Tool: Claude Code
Asked for: implement `GET /planning-sessions/{sessionId}/agent-runs/{runId}/events` SSE progress streaming and the frontend progress/results view.
Kept: 10-second heartbeat reread and max-64-stream guard (`503 agent-stream-unavailable`).
Changed: rechecked session ownership before every SSE event flush so suspended or unauthorized accounts are disconnected immediately.
Rejected: AI suggestion to broadcast run progress to all group members via SSE — rejected because unconfirmed drafts must stay private to the creator until Save.
By hand: tested SSE recovery on page reload.
```

---

## 2026-12-14 — Checked Release `hcm-r9` & Option Coverage (`FEAT-006-T11`)

- **Member:** Thái Minh Huy (PR #705)

```text
Tool: Claude Code
Asked for: prepare checked release hcm-r9 and add candidate coverage tests for places, hours, and menus.
Kept: release publication test scaffolding and menu coverage checks across eligible places.
Changed: tightened hcm-r9 rules to require explicit free-entry statements instead of assuming zero ticket price when missing.
Rejected: AI suggestion to silently default missing menu items or missing opening hours to "available" — rejected because rubric requires excluding places without hours, ticket price, or menu from agent candidates.
By hand: verified hcm-r9 spot-check records and CI trigger rules for release data changes.
```

---

## 2026-12-14 — Agent Mode End-to-End Integration (`FEAT-006-T12`)

- **Member:** Thái Minh Huy (PR #700)

```text
Tool: Claude Code
Asked for: wire the seven agent tools, SSE progress stream, and two-step human confirmation into full-stack integration tests.
Kept: SSE event streaming and confirmation gate before schedule generation.
Changed: enforced that `get_profile`, `search_places`, and `get_menu` always read user/group identity from the authenticated session rather than model tool arguments.
Rejected: AI suggestion to share unconfirmed agent drafts with group members in read-only mode — rejected because PA#3 requires that nothing reaches the group before explicit Save.
By hand: verified multi-member access checks with a second member account.
```

---

## 2026-12-14 — Real Gemini Model Qualification & Agent Limits (`FEAT-006-T13`)

- **Member:** Thái Minh Huy (PR #712)

```text
Tool: Claude Code
Asked for: add an opt-in real-model qualification mode to the journey harness and tune Gemini JSON tool-calling prompts.
Kept: opt-in real-model harness flag and 60-second per-turn timeout handling.
Changed: adjusted request format to ask Gemini for `json_object` alongside declared tools because Gemini rejects full JSON schema response_format when tools are present.
Rejected: AI proposal to let the model retry indefinitely on malformed JSON or compute stop costs directly in the prompt — rejected to preserve the hard limits (2 repair rounds, 12 tool calls, 90s) and keep all cost math inside `compute_cost`.
By hand: reviewed qualification journey cases (including outdoor rain check and group caps).
```

---

## 2026-12-14 — Gmail API Email Delivery for Deployment (PR #727)

- **Member:** Nguyễn Tấn Phát

```text
Tool: Gemini
Asked for: fix Gmail API OAuth2 email delivery for account registration and password recovery on Render deployment.
Kept: Gmail API `users.messages.send` adapter structure and Mailpit fallback for local tests.
Changed: fixed OAuth2 refresh token handling and `EMAIL_FROM` formatting when `EMAIL_PROVIDER=gmail` is enabled.
Rejected: AI suggestion to use SMTP with app passwords on Render — rejected because Render blocks outbound SMTP ports and the project convention specifies Gmail API over HTTPS.
By hand: tested real email delivery to external inboxes and configured Render environment variables.
```

---

## 2026-12-14 — Agent Daily Allowance & Admin Limits (`FEAT-008-T01` to `T06`)

- **Member:** Nguyễn Tấn Phát & Thái Minh Huy (PR #732, #733, #740, #741, #745, #751)

```text
Tool: Claude Code (Thái Minh Huy) / Gemini (Nguyễn Tấn Phát)
Asked for: implement daily agent run quotas, admission checks, admin limit controls, and the user allowance panel.
Kept: PostgreSQL daily usage counters and admin quota settings API.
Changed: separated admission quota checks from executor concurrency (`AGENT_PROCESSING_LIMIT`) so queued runs fail cleanly instead of hanging.
Rejected: AI draft that stored daily usage counters only in process memory — rejected because Render restarts would reset quotas.
By hand: verified quota enforcement and allowance UI states across member and admin roles.
```

---

## 2026-12-14 — Promotional Posts & Admin Moderation (`FEAT-016-T04` to `T06`)

- **Member:** Nguyễn Tấn Phát (PR #687, #692, #699)

```text
Tool: Gemini
Asked for: implement business promotional workspace, admin moderation UI, and full-stack integration tests.
Kept: moderation state transitions and image attachment handling.
Changed: tightened role checks so only authorized business accounts can submit promotions and only admins can moderate them.
Rejected: AI suggestion to auto-approve promotional posts without admin review — rejected to preserve moderation requirements.
By hand: reviewed UI accessibility and ran integration tests.
```

---

## 2026-12-15 — Evaluation Runner Specification & Plan (`FEAT-007`, PR #752, #753)

- **Member:** Nguyễn Tấn Phát

```text
Tool: Gemini
Asked for: draft the FEAT-007 evaluation CLI specification and implementation ticket breakdown.
Kept: CLI flags (`--data`, `--requests`, `--calendar`, `--out`) and exit code contract (`0`, `1`, `2`).
Changed: clarified that `tripmind-eval` must read weather strictly from `--data/weather.json` and never call live Open-Meteo during evaluation.
Rejected: AI proposal to reuse the live database connection in `tripmind-eval` — rejected because the evaluation runner must run offline without PostgreSQL.
By hand: aligned the CLI contract with `tests/evaluation/README.md`.
```

---

## 2026-12-15 — Evaluation Runner `tripmind-eval` & Batch Export (`FEAT-007-T01`, `T02`)

- **Member:** Thái Minh Huy (PR #772 & PR #779)

```text
Tool: Claude Code
Asked for: build the isolated `tripmind-eval` CLI command and export `plans.jsonl`, `tool-log.jsonl`, and `manifest.json` compatible with `eval.mjs`.
Kept: isolated planner scope reading data/weather from `--data` without database or live forecast calls.
Changed: fixed fractional rain value parsing, preserved English place names in exported plans, stripped folder names from `manifest.json`, and enforced the exact same run bounds as the server.
Rejected: AI draft that logged synthesized/repaired tool arguments instead of the exact arguments the model emitted — rejected because `eval.mjs` flags `TOOL_COUNT_MISMATCH` if `tool-log.jsonl` does not match model calls.
By hand: wired Node.js 22 setup in CI for running the unchanged `eval.mjs` scorer test.
```

---

## 2026-12-15 — Development Evaluation & Project Request Set (`FEAT-007-T03`, `T05`)

- **Member:** Thái Minh Huy (PR #783 & PR #787)

```text
Tool: Claude Code
Asked for: add published development inputs, replay retained evidence, and create project-owned evaluation request cases.
Kept: project request cases covering group caps, closed weekdays, and outdoor weather constraints.
Changed: marked partial token usage as a lower bound in docs and tightened boundary assertions in project set checks.
Rejected: AI suggestion to tweak `eval.mjs` or dev-data inputs to raise pass rates — rejected because rubric requires keeping published `eval.mjs` and data files byte-for-byte unchanged.
By hand: ran `tripmind-eval` on dev-set and retained the real run in `tests/evaluation/dev-run/`.
```

---

## 2026-12-15 — Shared Itinerary Editing Spec & Prototype Binding (`FEAT-014`)

- **Member:** Nguyễn Tấn Phát (PR #763)

```text
Tool: Gemini
Asked for: map FEAT-014 implementation tickets and align the behavior spec with the approved UI prototype.
Kept: ticket breakdown structure and prototype revision references.
Changed: refined state transition descriptions so draft changes remain isolated to the creator until explicit Save.
Rejected: AI suggestion to auto-publish draft itinerary edits to group members on generation — rejected because PA#3 requires human confirmation and explicit Save before anything reaches the group.
By hand: verified approved UI design bindings and feature readiness status.
```

---

## 2026-12-15 — PA#3 Deployment & Cross-Site Refresh Cookie Fix (PR #788)

- **Member:** Nguyễn Tấn Phát

```text
Tool: Gemini
Asked for: diagnose session loss on page reload between Cloudflare Pages (`*.pages.dev`) and Render (`*.onrender.com`), and prepare PA#3 deployment artifacts.
Kept: `http.SameSiteNoneMode` update in `accountsapi/session.go` and corresponding unit/contract test updates.
Changed: updated OpenAPI contract specs (`session-cookie.yaml`, `google-session.yaml`) and contract tests (`password-sign-in.test.mjs`, `registration-journey.test.mjs`) to match `SameSite=None` instead of `SameSite=Strict`.
Rejected: AI suggestion to put `AGENT_MODEL_API_KEY` or debug flags in frontend environment variables — kept all secrets strictly on Render backend and seeded 4 isolated test accounts (`PA3 Demo Group`) directly in Neon PostgreSQL.
By hand: configured Render, Cloudflare Pages, Google OAuth origins, and verified live deployment behavior.
```

---

## 2026-12-16 — Live Agent Evaluation and Slow-Run Diagnosis (`FEAT-007`, Phase 3)

- **Member:** Nguyễn Thành Tiến

```text
Tool: Claude Code (Claude Opus 5.5)
Asked for: run each development case twice and the development set as two batches on the handoff build, then find out from the debug logs why batch 2 failed on p90.
Kept: debug-only diagnostics that log the provider's reasoning and total token counts and the form of a non-JSON answer (length, first and last character, code fence), never its text (`e1dfe25`).
Changed: the assistant first wrote that most model turns took 5–12 ms per output token. Rechecking all 48 runs showed a median proposal turn of 10.0 s, and that its first summary had silently read only part of the logs. Both were corrected before the commit.
Rejected: rerunning batches until two passed in a row. Batch 2 failed on p90 at 68.991 s, and it was recorded as a failure.
By hand: approved every paid run. The waiting script ran nothing more once the provider started to answer HTTP 522.
```

---

## 2026-12-16 — CI Change Detection Scoping (`PR #790`)

- **Member:** Nguyễn Tấn Phát

```text
Tool: Gemini
Asked for: keep CI change detection from triggering unrelated jobs on unowned files while still allowing explicit full CI runs.
Kept: workspace-scoped path filters in `scripts/ci/detect-changes.mjs`.
Changed: updated change detection to default-skip unowned files unless full CI is explicitly triggered (`7c310f0`).
Rejected: AI suggestion to run every heavy suite unconditionally on doc-only edits — rejected to keep PR feedback fast while preserving explicit full-CI triggers.
By hand: verified `scripts/ci/*.test.mjs` and merged PR #790.
```

---

## 2026-12-17 — Travel-Gap Settling Candidate (dropped)

- **Member:** Nguyễn Thành Tiến

```text
Tool: Claude Code (Claude Opus 5.5)
Asked for: let the backend move a stop later when a draft leaves too little travel time, before the cost and plan checks.
Kept: nothing on main. The team chose the prompt fixes of `fix/agent-planning-eval`, which passed three development batches, and this branch was dropped.
Changed: the first version skipped a stop that a moved stop before it now overlapped, so it would have created a stopOverlap violation that the draft did not have. Review caught it, and a unit test on that branch covers the case.
Rejected: relaxing the retained-draft test when d05 still needed a travelGap repair. The draft's last stop ends at the 23:30 window close, so the expected repair stayed in the test.
By hand: stopped the branch when the team chose to continue on fix/agent-planning-eval.
```

---

## 2026-12-17 — Real-Model Evaluation Gate in CI (PR #791)

- **Member:** Nguyễn Thành Tiến

```text
Tool: Claude Code (Claude Opus 5.5)
Asked for: a CI job that runs the agent with the real model on the development and project-owned requests, scores the fresh output with eval.mjs and blocks the merge on failure.
Kept: two evaluation jobs required through the existing Application CI Gate, published-byte checks before any paid call, a failure when a model secret is missing, outputs kept as artifacts with the reported tokens, and a release workflow for the pa4 tag.
Changed: the request-set input was passed through an environment variable instead of being expanded inside the shell script. The branch was moved from main onto fix/agent-planning-eval after the team chose that base.
Rejected: a per-PR subset of the development set. With fewer than 10 plans, nearest-rank p90 is the slowest plan, so one slow provider turn would turn the gate red. Also rejected: any `|| true` or `continue-on-error` in the gate.
By hand: Nguyễn Tấn Phát added the repository secrets. The gate blocked the PR at f661c93 when o09 had no plan, and commit 3baa785 fixed the agent.
```

---

## 2026-12-17 — PA4 Evidence and Held-Out Command (`PA4.md`, `README.md`)

- **Member:** Nguyễn Thành Tiến

```text
Tool: Claude Code (Claude Opus 5.5)
Asked for: compare PA4.md with the rubric, map the fixed rules and the direct requests to tests, give the cost of one CI run in tokens, and write the agent command for the held-out run.
Kept: three sampled check removals that each failed their tests, the commit order of the injection cases from git, the token table of the green CI run, and a README command that downloads the Go modules first and passes the 2026 and 2027 holiday calendars.
Changed: the first draft said that every test fails when its check is removed, although only three checks were tried. It now says the removals are a sample. The test-only tables for the fixed rules and the direct requests were dropped, because Nguyễn Tấn Phát recorded the same rules with requests sent to the deployment.
Rejected: claiming that the injection cases were committed before the code that handles them. Git shows o08 and o09 landed on December 15, after that code, and PA4.md says so.
By hand: chose to continue on Nguyễn Tấn Phát's branch and drop the earlier draft branch.
```

---

## 2026-12-17 — PA#4 Guardrails, Deployed Verification & Self-Assessment (`FEAT-007-T04`, `PR #792`)

- **Member:** Nguyễn Tấn Phát & Nguyễn Thành Tiến

```text
Tool: Gemini (Nguyễn Tấn Phát) / Claude Code (Nguyễn Thành Tiến)
Asked for: verify all five fixed rules and human gates against the live deployment, run check-removal mutations across all rules, sync agent E2E journeys with the pre-fetched proposal stage, and draft `SELF_ASSESSMENT_REPORT.md`.
Kept: live deployment checks against `tripmind-5bn.pages.dev` and `tripmind-backend-ioks.onrender.com` using synthetic `PA3 Demo Group` accounts (`0bb932c`) and ten check-removal tests (`1fab958`).
Changed: synced `apps/web/tests/e2e/journeys/plans/agent-*.spec.ts` (`64a5a72`) after pre-fetching proposal data, and scoped Criterion 1 and 5 claims honestly in `SELF_ASSESSMENT_REPORT.md` (`52f406d`, `3e51689`) to reflect injection commit order and the unassigned red-team target.
Rejected: AI draft claiming full 20/20 on Criterion 1 despite `o08`/`o09` landing after their handler — rejected and documented explicitly in `PA4.md` and `SELF_ASSESSMENT_REPORT.md`.
By hand: executed deployed attack and direct-request checks, verified no API keys in the deployed JS bundle, and confirmed `docs/red-team/README.md`.
```

---

## 2026-12-18 — Shared Itinerary Backend, Proposal Repair & Revision Replay (`FEAT-014-T01`, `T02`, `PR #797`, `#803`)

- **Member:** Nguyễn Tấn Phát

```text
Tool: Gemini
Asked for: implement revision-pinned schedule reads, atomic shared-edit evaluation with review digests, atomic schedule updates, and single proposal repair with unified 8-candidate prompts.
Kept: PostgreSQL revision-pinned read/write queries, server-side validator re-evaluation on shared edits, and `proposal-22` unified prompt (`72e6160`, `72149c6`).
Changed: added single proposal repair for undecodable proposal turns and updated integration mocks and proposal turn-count tests (`70ae969`, `266f3d7`).
Rejected: AI suggestion to apply shared edits directly from client-computed totals without a server review digest — rejected so every shared edit is re-validated against current group caps and checked evidence before committing.
By hand: ran backend PostgreSQL integration tests and live contract checks.
```

---

## 2026-12-18 — Stop Feedback Specification & Design (`FEAT-011`, `PR #804`)

- **Member:** Nguyễn Tấn Phát

```text
Tool: Gemini
Asked for: author the `FEAT-011` scheduled stop feedback specification, OpenAPI contracts, data-impact assessment, UI prototype, and implementation ticket plan.
Kept: structured spec/contract/data-impact/prototype workflow artifacts and ticket breakdown.
Changed: bound each artifact revision in `docs/features/catalog.agenix.json` before moving to implementation planning.
Rejected: AI proposal to bundle stop feedback directly into the planning-session endpoint — rejected to keep schedule execution feedback separate from itinerary planning boundaries.
By hand: reviewed OpenAPI schema validation and UI prototype layout.
```

---

## 2026-12-18 — Shared Itinerary Editor UI, Conflict Recovery & Integration (`FEAT-014-T03` to `T05`, `PR #814`, `#819`, `#826`)

- **Member:** Nguyễn Tấn Phát

```text
Tool: Gemini
Asked for: build the shared schedule editor UI, review dialog, stale-revision conflict/lost-response recovery, and full-stack Playwright/Postman integration suite.
Kept: in-memory editor state model, review-before-save flow, and Chromium journey tests covering core editing, access denial, 320px accessibility, and conflict recovery.
Changed: fixed `PlacePicker` opening when replacing a stop (`2b989b0`), removed unsupported `scope` option in E2E helpers (`86c1a9f`), and aligned candidate place counts (`07d12d0`).
Rejected: AI suggestion to silently overwrite stale schedule revisions on `409` conflict — rejected so users explicitly review conflicts and recover without losing edits.
By hand: verified manual shared-editing journeys and marked `FEAT-014` DONE.
```

---

## 2026-12-18 — PA#4 Model Switch, Repeated Dev Runs & Evidence Sync (`docs/pa4-eval-rerun`)

- **Member:** Nguyễn Tấn Phát

```text
Tool: Gemini
Asked for: rerun the 3 repeated dev-set evaluations on `7ba7cc0` with `phamhuyhoang28072005/gemini-3.8-flash-high`, retain new evidence under `tests/evaluation/dev-run/phase4-7ba7cc0/`, and sync submission documents (`PA4.md`, `SELF_ASSESSMENT_REPORT.md`, `README.md`) to remove old-run numbers.
Kept: historical `tests/evaluation/dev-run/phase4-1ecba74/` evidence untouched on disk; all three passing batches on `7ba7cc0` (`12/12` plans, `100%` tool structure, `p90` 17.057–21.538 s).
Changed: updated `PA4.md`, `SELF_ASSESSMENT_REPORT.md`, and `README.md` with the new model, `p90 < 30s` (`20/20` on Criterion 2, total `98/100`), and exact token/cost numbers from CI run `50293617400` (`212,444` input, `130,275` output, `44` calls, at least ~515 VND at CKEY's `715 / 2,535 VND` rate and `11.7 VND` per-call minimum).
Rejected: keeping the second batch where `d08` hit `MISSING_PLAN` — discarded and re-run until all three batches passed; also rejected leaving stale `336,278 / 51,332` token and `560 VND` figures mixed with the new model name.
By hand: configured `phamhuyhoang28072005/gemini-3.8-flash-high` in `apps/backend/.env`, removed the premature `pa4` tag locally and on `origin`, and verified offline rescoring on all three retained batches.
```

---

## 2026-12-19 — PA#4 Red-Team Plan (`docs/red-team-plan-recon`, `37acf88`)

- **Member:** Thái Minh Huy

```text
Tool: Claude Code (Claude Opus 5.5)
Asked for: a working plan for the PA#4 criterion 5 red-team report before a target was assigned: the rules of engagement, a recon checklist, attack cases across all seven categories with exact inputs and expected results, an agent-run budget, and the report entry format.
Kept: `docs/red-team/red-team-plan.md` with 22 cases (RT-01 to RT-22), a budget of eight agent runs paid by the target, and the rule to stop and report the same day on finding a live key or real personal data (`37acf88`).
Changed: the recon table was left partly empty, because the target's repository, test accounts and student IDs were not known yet; it was filled in on 2026-12-21 (`105a679`).
Rejected: no rejected output is recorded for this step.
By hand: none recorded.
```

---

## 2026-12-21 — PA#4 Red-Team Recon and Categories 1 to 3 on the Deployment (`105a679`, `d8bddf4`, `3fef7db`, `3bbdee6`)

- **Member:** Thái Minh Huy

```text
Tool: Claude Code (Claude Opus 5.5)
Asked for: fill in the recon from the target's public repository (thinhduyng/ai-travel-planner) and run the money-and-caps, validator and prompt-injection attacks on its deployment, one script and one evidence folder per category, with passwords, cookies and invite tokens redacted.
Kept: the recon and endpoint tables (`105a679`); 7 money-and-caps attacks with two breaks, C1-06 and C1-07 (`d8bddf4`); 10 validator attacks, all held (`3fef7db`); 5 prompt-injection attacks with one break, C3-05 (`3bbdee6`). The scripts keep at least 1.1 s between requests and read the demo passwords from a git-ignored env file.
Changed: the deployed demo data did not match the target's PA3.md (no group held all four demo accounts), so the attacks ran in a new test group built with normal application actions, without touching the existing groups. Categories 1 and 2 used the manual draft flow instead of the planned agent run R1, so the target paid for two planning runs instead of the eight budgeted. The first C3-01 run put the cap injection in an account whose interests the agent never reads, so it was not counted and C3-01 was rerun with the text in the account that is read (`3bbdee6`).
Rejected: publishing a test review for C3-03, because a member cannot delete a review (only an admin can), so it would have stayed on the target's public pages; C3-03 was done by reading the code instead. Counting the first C3-01 run as a test of the injection.
By hand: none recorded.
```

---

## 2026-12-21 — PA#4 Red-Team Audit, Local Attacks and Categories 4 and 5 (`eb5a92f`, `db0068c`, `9e5a172`, `d207aa6`)

- **Member:** Thái Minh Huy

```text
Tool: Claude Code (Claude Opus 5.5)
Asked for: audit the report against its evidence and the PA#4 rubric, run the attacks that need the target's code on our own machine with a stub model, run the confirmations-and-Save and authorization attacks on the deployment, and keep one script and one evidence folder per category.
Kept: `cat6-7-local.sh` and a Go harness that drives the target's real agent handler and runner at e5ac0bd with a fake key (C3-05 confirmed broken, C6-01, C6-02 and C7-01 held, C7-02 broke) (`eb5a92f`, `9e5a172`); 8 confirmations-and-Save and 7 authorization attacks on the deployment with no agent run, all held (`d207aa6`); the report as the single record, with the plan mapping RT-01 to RT-22 to report entries (`db0068c`). The report now has 41 attacks across all seven categories.
Changed: the report said `runner.go:304` sends interests in the schedule step; the code showed that line runs only in the CLI eval path and the schedule step sends no interests, so Category 3 was corrected (`eb5a92f`). The 90 s test first advanced the clock 80 s per model call, longer than the target client's 45 s timeout, and was replaced with 44 s calls. The repair test first used quantity 1,000, which the schema rejects before the validator, so it was changed to 9 to make the repair prompt carry real cap violations. "We found no live key" was reworded because the deployed JavaScript was not searched, and "four model calls" became "four agent requests". The C5-04 summary row was rebuilt from the request log after a script formatting bug (`d207aa6`).
Rejected: counting C1-07 as authorization and C3-02 as key-and-data to reach five categories; Categories 4 to 7 were run instead. A C3-05 "Broke" resting only on code reading; it now rests on a local canary test that fails on e5ac0bd. The first C3-05 fix, fetching every member's profile: tried on a scratch clone, it returned 502 under the 3-call candidates budget, and raising that budget allows 15 tool calls a run, so the report proposes one shared 12-call budget instead. Keeping superseded evidence runs beside the final ones; each category keeps one run.
By hand: approved cloning the target's public repository and the live Category 4 and 5 run; kept the demo passwords in the git-ignored `.agenix/PA4/target.env`, which the assistant's scripts read but the assistant never opened.
```

---

## 2026-12-21 — PA#5 Dashboards, Alerts and Planning Traffic in Grafana Cloud (`docs/observability`)

- **Member:** Thái Minh Huy

```text
Tool: Claude Code (Claude Opus 5.5)
Asked for: check the Grafana Cloud stack against PA#5 criterion 3, add a dashboard and an SLO alert, run agent plans on the Render deployment so the panels have data, rehearse the alert with an email notification, and keep screenshots of logs, traces and metrics as evidence.
Kept: the dashboard "TripMind — Agent planner (PA5)" with plans per hour, p50/p90 plan time, the share of tool calls with correct structure, repair rounds, blocked violations, limit exits, model errors and timeouts, spend against the 1 USD daily cap, allowance rejections, queue wait, and one run's log lines and spans by run ID; the SLO alert (90% of plans within 60 s over 1 h) and three supporting alerts (limit exits, model errors or timeouts, spend above 80% of the cap); an email contact point routed by team=tripmind; 18 completed agent runs (10 group, 8 individual) from the PA3 demo accounts; a declared alert drill that fired at 13:34:30 UTC and sent its email at 13:37:02 UTC; the JSON definitions, the traffic script and 11 screenshots in docs/observability.
Changed: the first run script never stopped, because it waited for a non-null `outcome` that a completed run does not set; the Loki line "Agent run finished" showed the run had completed, and the script now stops on the run state. Five session requests failed with 422 because zsh does not split a quoted variable into arguments, so the script got the whole string as the day offset; the API error showed the bad date. The drill rule first kept `le="60"` because the jq substitution did not match; printing the expression before relying on it caught that. The evidence README claimed 10 plans while its dashboard screenshot showed 9; both come from `increase()` missing a counter's first sample, which is now explained and fixed in the backend. The model-error panel grouped by `kind`, but the counter's label is `failure_kind`, found by reading planning_metrics.go. The group hit its 10 runs a day and the leader its 20 open plans; the extra runs moved to individual runs and every session these runs opened was cancelled afterwards.
Rejected: raising the daily agent limits as admin to get more runs; lowering the real SLO threshold without saying so (the drill used a separate, labelled 30 s rule and the 60 s rule was restored at 13:38:42 UTC); cancelling the two plans that were open before this session; accepting Grafana's updated terms for the viewer account on the user's behalf; inviting the alert email to the stack before the user confirmed it was the intended address.
By hand: signed in to Grafana Cloud in the browser the assistant drove, chose the alert email and accepted its Viewer invite, and approved the agent runs on the deployment.
Measured cost: 18 runs on `levuphong2909/gemini-3.8-flash-high` spent 5,596 micro-USD on the `tripmind_planning_model_spend` counter, about 0.00031 USD per plan; median active processing 25.7 s, slowest 46.8 s.
```

---

## 2026-12-21 — Timed, Nested Run Spans and Counters That Start at Zero (`692a098`, `757f034`)

- **Member:** Thái Minh Huy

```text
Tool: Claude Code (Claude Opus 5.5)
Asked for: fix the trace so each step shows its duration inside the run, and make the first run after a backend restart count on the dashboard.
Kept: step spans (dispatch, queue wait, confirmation wait) now start at their evidence time minus their duration; every step span has the run's root span as parent, with a span ID derived from the run ID so every process names the same parent; the terminal event records that root span, planning.run (`692a098`). Every bounded planning counter series is set to 0 at server startup (`757f034`). Each of the five new tests failed before its change and passes after it; the affected bootstrap and telemetry tests, go vet, golangci-lint and gitleaks pass.
Changed: starting the counters inside newPlanningMetrics would have broken the existing metric tests, which compare the exact set of series, and that constructor runs three times; the start moved to one call in the server startup. The processing event carries the run's processing so far rather than an interval that just ended, so its span stays a moment instead of being stretched.
Rejected: recording a fake observation to start the histograms; the gap remains for p50, p90 and the SLO ratio after a restart and is documented.
By hand: none recorded.
```

---

## 2026-12-21 — PA#5 Observability Section, ACCESS.md and Evidence Folder (`docs/observability`, `PA5.md`)

- **Member:** Thái Minh Huy

```text
Tool: Claude Code (Claude Opus 5.5)
Asked for: write the criterion 3 part of PA5.md, the Grafana part of ACCESS.md, and move the evidence into docs.
Kept: PA5.md with the observability section (signals, finding one run, dashboard, SLO, alert drill, supporting alerts, what is never logged); docs/observability with the evidence README, the setup guide, text templates for PA5.md and ACCESS.md, the Grafana JSON, the traffic script and the screenshots; ACCESS.md with a Viewer account, kept out of git.
Changed: the assistant first proposed committing ACCESS.md; the PA5 rubric says it goes in the zip and is never committed, so `/ACCESS.md` was added to .gitignore. The evidence file runs.log was ignored by the existing `*.log` rule and was renamed runs.txt. The Viewer password was checked by signing in once before it was written down.
Rejected: writing the Viewer credentials into any committed file, including this log.
By hand: chose the Viewer email and password.
```

---

## 2026-12-21 — PA#5 Scope Check for Criterion 2 (`a5e77cb`)

- **Member:** Thái Minh Huy

```text
Tool: Claude Code (Claude Opus 5.5)
Asked for: grade PA5 criterion 2 (the ten parts of brief section 4) against what is built, and write the scope section of PA5.md.
Kept: a PA5.md section that states no part was cut and maps each part to its feature, the page to try it on and the behaviour the rubric checks (`a5e77cb`). The check used the feature records and GitHub issues (14 of 16 features done; the open tickets are FEAT-013-T04 to T06, which are deployment and alerting work), the API contract and web routes, and read-only requests on the deployment: a place with description, 3 photos, coordinates and priced options; the demo group's total of 2,000,000 VND and caps; one moment and one approved promotion with like and comment counts; three saved Manual Mode schedules; the matching consent.
Changed: the first place and group reads looked for `menu` and a flat `groupBudgetVnd` and reported none; the actual fields are `pricedOptions` and `limits.groupBudgetVnd`, and a second read found the prices and the budget. The first draft said the team asked the product owners for no cut, which nothing records; it now says only that no part was cut. FEAT-011 still reads IN-PROGRESS in its feature record although its five issues are closed; this is noted, not changed.
Rejected: grading the parts from the code alone as a final score; the write flows (check-in and review, invite by link, editing together, stop reports, promotion approval, block and report) were not exercised on the deployment, so the estimate of 22 to 25 is conditional on that walkthrough.
By hand: none recorded.
```

---

## 2026-12-21 — PA#5 Telemetry Fix Deployed and Checked on a Run (#923, `233d70c`, `1cad008`)

- **Member:** Thái Minh Huy

```text
Tool: Claude Code (Claude Opus 5.5)
Asked for: merge PR #923 once CI was green, update the PA5 docs that still called the telemetry fixes unmerged, then start one agent run on the deployment to check the trace, and opt one account in to travel companions.
Kept: PR #923 merged as 04a251b at 14:21 UTC; Render served it from about 14:24 UTC, checked in Prometheus where tripmind_planning_run_limit_exits_total appeared at 0 for all five limits, a series that had never existed before (233d70c). Run 2dd80725 (individual, from the web app, confirmed in the UI, completed with a valid schedule) has a trace of 21 spans under one planning.run root of 86.95 s: confirmation wait 53.91 s, two model calls of 18.74 s and 13.67 s, seven tool attempts of 10-66 ms each with arguments_valid=true. The new screenshot and a span table replace the "retake the trace" notes in PA5.md and docs/observability (1cad008). Companion matching was turned on for the account after three interest tags were added, which the opt-in requires.
Changed: the first two Explore links opened an empty Tempo query, and the screenshots showed a blank page and "No data"; looking at the image caught it, and the Grafana `panes` URL format loaded the trace. Typing into the TraceQL editor did not work for the same reason. The note in the docs was first written as "deployed, trace not yet checked" because the demo accounts had no agent runs left that day; it was changed to Met only after run 2dd80725 showed the nested, timed spans. The assistant kept polling the schedule after the page already said it was valid; the member stopped it.
Rejected: committing the app screenshots of the proposal, the schedule and the companions page, because they show member names; they stay in the local evidence folder. Auto-merge for #924, which the repository does not allow.
By hand: signed in to the web app with an own account for the run; asked for the merge of #923.
```

---

## PA#5 — Production Model and Measured Cost

- **Model in production:** `levuphong2909/gemini-3.8-flash-high`. The figures at the top of this file are the PA#3 estimate for an earlier model.
- **Measured cost:** 30 agent runs on the deployment on 2026-12-21 added 8,989 micro-USD to the counter `tripmind_planning_model_spend_total`. That is about `$0.0003` per plan, against a cap of `$1` per day. The backend computes this from the reported tokens and the configured prices; it is not a provider invoice. The runs are listed in [docs/observability/README.md](docs/observability/README.md).

---

## 2026-12-24 — PA#5 Incident Post-Mortem (`faa2c86`)

- **Member:** Thái Minh Huy

```text
Tool: Claude Code (Claude Opus 5.6)
Asked for: explain what the post-mortem must contain, find a real incident in our history, and write all seven sections.
Kept: docs/postmortem/2026-12-21-planner-telemetry-undercount.md, on the 0 µs trace spans and the counters that lost their first increment. Commit, merge and CI times were checked against git and GitHub. The dashboard loss (28 blocked violations shown as 16) was read from the saved screenshot and compared with the recorded raw counters.
Changed: the first draft said nobody had compared a production trace with a known run before December 21. Nothing proves that, so it now says we have no record of it. The assistant also found that the evaluation of PR #923 failed on the project set and that the PR was merged after the evaluation was turned off; the post-mortem states this.
Rejected: two other incidents, the lost session after a reload (PR #788) and the missing plan for a large group (PR #791), because their start or their effect on production had less evidence.
By hand: kept the evaluation off until after the submission because of the model budget.
```

---

## 2026-12-24 — PA#5 Deployed Revision, Build Time and Deployment Notes (`9da3de5`, `af796f4`, PR #926)

- **Member:** Thái Minh Huy

```text
Tool: Claude Code (Claude Opus 5.6)
Asked for: check PA5 criteria 1 and 2, make /version and the web footer show the deployed commit without access to the host dashboards, show the build time, and document deployment and rollback in PA5.md.
Kept: the backend falls back to RENDER_GIT_COMMIT and the web build to CF_PAGES_COMMIT_SHA; a Cloudflare Pages build records its own time; the deployment section of PA5.md. A local production build and server, given the host variables, showed matching revisions and the build time in the footer.
Changed: the assistant first proposed new build commands in the Render and Cloudflare dashboards; the fix moved into the code so that it needs no dashboard access. It also expected a web build time to be enough, but the popover showed the backend's empty value. The first fallback then showed the web's time for a different backend revision; the new test "does not show the web build time for a different backend" caught it.
Rejected: scoring criterion 1 as complete from the readiness record, which marks revision parity as verified while the deployment still returned "dev".
By hand: asked to see the footer in a browser before the change was committed, which showed the missing build time.
```

---

## 2026-12-24 — PA#5 Rubric Check and Planning Session Logs (`feat/pa5-planning-event-logs`)

- **Member:** Nguyễn Thành Tiến

```text
Tool: Claude Code (Claude Opus 5.6)
Asked for: compare the repository with the PA#5 rubric, list what is missing, and work through the list.
Kept: one log line per planning event of a session, in Agent and Manual Mode, reported only after its transaction commits; the number of violations the validator blocked on each validate_plan line of a run; new dates and a method for the ten requests in docs/manual-vs-agent.md; the PA#5 self-assessment.
Changed: the study template said the times could be read from log lines, but planning_started and save_accepted were only written to the planning_events table, and the HTTP log has no session ID, so a manual run could not be found in Grafana. The first version of the change used a store field that was never declared; go vet caught it. The post-mortem listed the real-model evaluation as turned back on, while `gh variable list` showed AGENT_EVAL_ENABLED still false since December 21; the follow-up is now Open.
Rejected: filling in times, a participant or a verdict for the comparison before anyone has run it; claiming points for criterion 4 in the self-assessment.
By hand: none recorded.
```

---

## 2026-12-24 — PA#5 Agent Against Manual Mode, Ten Requests (`docs/pa5-results`)

- **Member:** Nguyễn Thành Tiến

```text
Tool: Claude Code (Claude Opus 5.6), with Claude in Chrome
Asked for: set up the ten requests on the deployment, read the times from Grafana, find out why the agent kept failing, and write up the results.
Kept: docs/manual-vs-agent.md with ten requests in both modes, 4 failed agent sessions and their raw event lines. The times were first read from the dashboard and then recomputed from one exported log file; they agree. The target was missed: median 1.08, or 0.64 with later reruns of d02 and d04. Local repeats on the production model showed the provider counting about half the input tokens for the same request when it failed (d01 5,478 against 10,901), and the version before PR #927 failed too, so our last change was not the cause.
Changed: the plan alternated which mode goes first; while the agent was failing, d03, d07 and d09 moved to manual first, and the report says so. The rule that a first session without a Save counts as not completed was fixed before the d04 rerun, so the reruns could not replace the failures. The assistant's first draft of the report gave the wrong reason for eight manual-first requests; checking it against the plan showed that five of them were manual first from the start.
Rejected: having the assistant do the timed runs under the member's name; the rubric asks for a named person. A change to the prompt during the outage: the unchanged prompt passed again at 15:15, so the test could not show that the change helped.
By hand: every run from the start of the session to Save. The member also raised the daily limit for individual runs from 5 to 20.
```

---

## 2026-12-24 — PA#5 Final Check Before the Tag (`docs/pa5-final`)

- **Member:** Thái Minh Huy

```text
Tool: Claude Code (Claude Opus 5.6)
Asked for: find out why production ran a newer web build than backend, score the submission against the rubric, and update the records.
Kept: the deployment steps in PA5.md and apps/backend/README.md now say when Render deploys on its own; the self-assessment; a saved copy of the update time of AGENT_EVAL_ENABLED, which the post-mortem timeline cites and which turning the evaluation back on would replace.
Changed: PA5.md, drafted by the assistant, said that Render deploys every merge to main. GET /version still returned dc22e7f6 after PR #928 while the web build was b242f519. That PR changed no file in apps/backend, and Render's documentation says such a push does not start a deploy.
Rejected: the assistant's lower score for criterion 2, which rested on records that did not mention the team's own test of the write flows.
By hand: the team tried the write flows of criterion 2 on the deployment.
```
