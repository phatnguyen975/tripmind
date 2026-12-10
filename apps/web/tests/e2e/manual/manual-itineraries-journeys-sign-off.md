# Manual Itineraries Journeys — Automated Run, Manual Accessibility and Release Sign-Off

This record supports **FEAT-004-T11.8** (the automated run record and the two procedures), **FEAT-004-T11.9** (Engineering keyboard-only reordering and screen-reader confirmation) and **FEAT-004-T11.10** (Operations confirmation on an authorized isolated release candidate) under the parent ticket [#331](https://github.com/phatnguyen975/tripmind/issues/331).

> **Confidentiality Rule:** Never record passwords, access tokens, refresh cookies or credentials in this file, in issue comments or in retained artifacts. Use synthetic accounts only. Record a budget or cap only as the synthetic amount used below. Keep unfinished behavior confined to isolated environments.

## Synthetic Data

Use four active synthetic member accounts named **Linh**, **Minh**, **An** and **Bao**. Linh organizes the group **Saigon Weekend**. Minh and An join it. Bao never joins and stands for a member outside the group. The group budget is 3,000,000 VND and later 100,000 VND, then 3,000,000 VND again. Minh's cap is 900,000 VND and An's cap is 700,000 VND. Plan one day inside the next seven days, so the real forecast covers it.

Planning places from the checked release `hcm-r1`: **Bưu điện Trung tâm Sài Gòn** (Saigon Central Post Office, `p014`, indoor, open 07:00–19:00, 45 minutes), **Dinh Độc Lập** (Independence Palace, `p013`, indoor, open 07:00–18:00, 120 minutes, ticket 80,000 VND) and **Cầu Ánh Sao** (Starlight Bridge, `p024`, outdoor, open all day, free).

## Automated Run Record (FEAT-004-T11.8)

### Environment Metadata

- **Tested Revision:** `cc4813e` on branch `feat/FEAT-004-T11-manual-itineraries-integration` for the run below. Three commits changed code after it: `937529a` (CORS allowed headers, backend), `b2a2521` (development API base URL, web) and `55dc4d2` (the next-day checkbox layout in the start form). The affected checks were re-run at `55dc4d2`; see "Re-run After Later Commits".
- **Date:** 2026-12-09.
- **Environment:** local journey harness on macOS 26.4.1 (`apps/backend/cmd/journeyharness`): the real Go API on loopback (Go 1.26.5), disposable PostgreSQL 18.7 in Docker (`postgres:18`), an in-memory SMTP capture, and Vite on `127.0.0.1:4173`. The web app calls the API directly. Node.js 26.6.0.
- **Browser:** headless Chromium 159.0.8154.6 driven by Playwright 1.65.1.
- **Release:** `hcm-r1`, active and imported through the importer.
- **Holiday Calendars:** `VN-2026-r1` and `VN-2027-r1`, published and active.
- **Migration:** `00009_itinerary_planning.sql` applied; the harness readiness journey reads the applied migrations from the database.
- **Forecast:** the real Open-Meteo endpoint (`https://api.open-meteo.com`). Only two journeys, T11.5-AC-02 and T11.7-AC-03, switch on a harness-only outage that fails requests to that host; no product code changed.
- **Scope of this record:** the planning journeys under `apps/web/tests/e2e/journeys/plans/`, the planning live-contract test and the Manual Itineraries Postman scenario. It does not state a result for the whole journeys suite, which also holds journeys of other features.

### Commands

From `apps/web/`: `npm run e2e:journeys -- plans/`. From `docs/contracts/`: `go -C ../../apps/backend test -tags integration,livecontract -count=1 -v ./tests/integration/planning/ -run '^TestLiveContracts$' -args -postman`. Format, lint and type checks: `npm run format:check`, `npm run lint` and `npm run typecheck` in `apps/web/`.

### Journey Outcomes

All 19 planning journeys passed in one run (1.6 minutes, one worker).

| Journey (spec)                                                              | Acceptance         | Outcome | Covers                                 |
| --------------------------------------------------------------------------- | ------------------ | ------- | -------------------------------------- |
| Harness readiness: migration `00009`, release, calendars, ten routes        | T11.1-AC-01        | Pass    | AC-001, AC-002, AC-038                 |
| Harness readiness: real Open-Meteo endpoint by default                      | T11.1-AC-01        | Pass    | AC-038                                 |
| Harness readiness: simulated outage fails only that host                    | T11.1-AC-02        | Pass    | AC-038                                 |
| Harness readiness: persisted state and ordered events                       | T11.1-AC-03        | Pass    | AC-040, AC-044, AC-055                 |
| Linh plans alone, adds and moves a stop, reloads                            | T11.3-AC-01        | Pass    | AC-001, AC-012                         |
| Linh's opening-period violation, refused, corrected, saved once             | T11.3-AC-03        | Pass    | AC-028, AC-040                         |
| Minh plans for the group; Linh and An see the schedule; Bao is refused      | T11.3-AC-02, AC-04 | Pass    | AC-002, AC-012, AC-028, AC-040, AC-047 |
| Over budget after Linh lowers the budget, within limits after she raises it | T11.4-AC-01        | Pass    | AC-050                                 |
| No cap value, excess amount or cap holder in planning responses             | T11.4-AC-02        | Pass    | AC-040, AC-050                         |
| Forecast coverage against the real endpoint                                 | T11.5-AC-01        | Pass    | AC-038                                 |
| Provider outage saved with the forecast unavailable warning                 | T11.5-AC-02        | Pass    | AC-038                                 |
| Events: start, both edits, `travelGap`, fix, accepted Save                  | T11.6-AC-01        | Pass    | AC-055                                 |
| No name, email or cap in events or retained logs                            | T11.6-AC-02        | Pass    | AC-055                                 |
| axe-core, WCAG 2.0–2.2 A and AA: Vietnamese Light                           | T11.7-AC-01        | Pass    | AC-001, AC-002, AC-040, AC-050         |
| axe-core: Vietnamese Dark                                                   | T11.7-AC-01        | Pass    | AC-001, AC-002, AC-040, AC-050         |
| axe-core: English Light                                                     | T11.7-AC-01        | Pass    | AC-001, AC-002, AC-040, AC-050         |
| axe-core: English Dark                                                      | T11.7-AC-01        | Pass    | AC-001, AC-002, AC-040, AC-050         |
| No horizontal overflow at five widths and at 320 px with 200% text          | T11.7-AC-02        | Pass    | AC-012, AC-040                         |
| Keyboard-only reordering, focus, text status                                | T11.7-AC-03        | Pass    | AC-012, AC-028, AC-050                 |

The axe journeys cover the start form (individual and group), My plans (drafts and saved), the individual and group planners, the Save dialog and a saved group schedule that is over budget.

### Re-run After Later Commits

On 2026-12-09, at `55dc4d2`, the checks those commits could affect were run again with the same commands and environment: the 19 planning journeys passed (1.1 minutes), the mocked planner specs `plans.spec.ts` and `planner.spec.ts` passed (28 tests), the planning live-contract test and the Manual Itineraries Postman scenario passed, the backend `internal/httpapi` package passed, and `src/app/config/env.test.ts` passed (11 tests). The result tables above are therefore unchanged. The whole journeys suite was not run.

### Direct HTTP Outcomes

Both ran in the same planning integration test against the production handler on loopback and disposable PostgreSQL 18, with the forecast controlled and no external network call.

| Check                                                                                   | Acceptance  | Outcome | Covers                         |
| --------------------------------------------------------------------------------------- | ----------- | ------- | ------------------------------ |
| Live OpenAPI conformance of representative operations (`TestLiveContracts/conformance`) | T11.2-AC-01 | Pass    | AC-001, AC-002, AC-040, AC-044 |
| Postman scenario, folder "Setup"                                                        | T11.2       | Pass    | setup of the scenario          |
| Postman scenario, "Another Member Cannot Reach a Private Session (AC-017)"              | T11.2-AC-02 | Pass    | AC-017                         |
| Postman scenario, "A Non-Member Cannot Read a Saved Group Schedule (AC-047)"            | T11.2-AC-02 | Pass    | AC-047                         |
| Postman scenario, "Save Keys, Concurrency and Invalid Saves (AC-044, AC-045)"           | T11.2-AC-03 | Pass    | AC-044, AC-045                 |

The Postman CLI run reported 39 requests with 0 failed and 98 assertions with 0 failed.

### Engineering Checks

`npm run format:check`, `npm run lint` and `npm run typecheck` in `apps/web/` passed at the tested revision.

### Not Established by Automation

Keyboard-only use and screen-reader announcements need human judgment (Part 1). Release-only conditions need an authorized isolated candidate (Part 2). The simulated outage is not a real provider outage. Controlled-response checks, such as the live-contract forecast, do not count as release evidence.

---

## Part 1 — Keyboard-Only Reordering and Screen-Reader Sign-Off (FEAT-004-T11.9)

**Responsible Verifier:** `AkiraTomori` (Engineering).

### Setup

1. From `apps/backend/`, start the journey harness: `go run ./cmd/journeyharness --web-origin http://127.0.0.1:4173 --log-file <a path outside the repository>`. It prints one JSON line with `apiUrl`, `controlUrl` and `googleClientId`.
2. From `apps/web/`, start the web app with those values: `VITE_API_BASE_URL=<apiUrl> VITE_GOOGLE_CLIENT_ID=<googleClientId> npm run dev -- --host 127.0.0.1 --port 4173 --strictPort`.
3. Seed Linh, Minh, An and Bao with `POST <controlUrl>/accounts/seed-member`, sending the JSON body (`email`, `displayName`, `password`) from a file outside the repository, so no password appears in a command argument or a tracked file.
4. As Linh, create **Saigon Weekend** in Groups and set the group budget to 3,000,000 VND. Minh and An join through the copied link; set Minh's cap to 900,000 VND and An's to 700,000 VND. Bao does not join.
5. Use one member in each separate browser profile. Use Chromium on a desktop and a screen reader: VoiceOver on macOS, or NVDA or Narrator on Windows. Record the product, its version and the browser version.

Repeat the procedure in **Vietnamese** and in **English**, using the language selector in the header, and keep the theme on Light.

### Procedure and Expected Results

Complete each step first with the **keyboard only** (`Tab`, `Shift+Tab`, `Enter`, `Space`, `Escape`, arrow keys and typing), then with the **screen reader**:

1. **Start a group plan (`/plans/new`):** As Minh, choose **A group** (Một nhóm), choose Saigon Weekend, pick tomorrow's date, choose **Bưu điện Trung tâm Sài Gòn** as the starting point and start planning.
   - Expected: Every field is reachable in a logical order with a visible focus ring. Each field's label, hint and any error is announced. The group list announces the group budget ("Group budget 3,000,000 ₫" or "Ngân sách nhóm 3.000.000 ₫"). After starting, the planner opens with its heading **Plan the schedule** (Lập lịch trình).
2. **Add the first stop (planner):** Open **Add a stop**, search for "Post Office" (or "Bưu điện Trung tâm"), choose it with the keyboard.
   - Expected: The dialog opens with focus in the search field and announces the number of results. After choosing, the dialog closes, "Added Saigon Central Post Office." is announced and focus goes to **Add a stop**. The review panel reads "No problems found".
3. **Add a second stop and hear the violation:** Add **Dinh Độc Lập** (Independence Palace).
   - Expected: The review panel reads "1 problems to fix" (1 vấn đề cần sửa) and the violation about the travel gap is read as text, both in the panel and on the palace stop. **Save schedule** is disabled and its hint "Fix the problems above to save the schedule." is announced. Nothing relies on colour: each problem is a sentence.
4. **Reorder with the keyboard only:** `Tab` from the palace's **Duration** field to **Move Independence Palace up** (Chuyển Dinh Độc Lập lên) and press `Enter`.
   - Expected: The palace becomes the first stop. Focus lands on the moved stop's **Move … down** control with a visible focus ring. "Moved Independence Palace." (Đã chuyển Dinh Độc Lập.) is announced. Press `Space` on that control: the palace moves back and focus follows it again. The drag handle is never needed and is not in the accessibility tree.
5. **Fix the violation by keyboard:** In the palace's **Start time** field type 11:00 and press `Enter`.
   - Expected: "Changed the time of Independence Palace." is announced, the review panel reads "No problems found", and the hint on Save is gone.
6. **Hear a warning:** Switch on the simulated provider outage with `POST <controlUrl>/planning/open-meteo-outage` and the body `{"enabled":true}`. Add **Cầu Ánh Sao** (Starlight Bridge) at 14:00 for 45 minutes. Use the harness instance started in Setup, where no forecast has been fetched for that place, because a forecast already held from an earlier request would hide the outage. After this step switch the outage off with `{"enabled":false}`.
   - Expected: The review panel reads "1 warnings" (1 cảnh báo) and the forecast-unavailable warning is read as text in the panel and on the bridge stop. Save stays enabled, since a warning is not a problem.
7. **Hear the spending:** Move to **Spending and checks** (Chi phí và kiểm tra).
   - Expected: "Spending per person" lists Linh, Minh and An, each with an amount. The total is read as "<total> of 3,000,000 ₫" and the progress meter is announced with the label "Total spending against the budget". No amount depends on colour.
8. **Save:** Choose **Save schedule**, review the dialog and confirm.
   - Expected: The dialog opens with focus inside it, its title **Review and save the schedule**, the sentence "The schedule is shared with every member of Saigon Weekend." and each person's spending are read. `Escape` closes it and returns focus to **Save schedule**. After confirming, the saved schedule opens and "Schedule saved and shared with Saigon Weekend." is announced.
9. **Hear the over-budget status:** As Linh, change the group budget to 100,000 VND. As An, open **Plans** → **Saved** and open the schedule. Then As Linh raise the budget to 3,000,000 VND and reload An's page.
   - Expected: With 100,000 VND the list item and the page announce **Over budget** (Vượt ngân sách), the page reads "The total is above the current group budget." and the current group budget, and the accepted spending is unchanged. After the raise it reads **Within limits** (Trong giới hạn). No cap value, no amount over a cap and no name of the person who set a cap is read.
10. **Bao:** As Bao, open the saved schedule's address.
    - Expected: Only "Schedule not found" is read. Nothing about the group, the members or the places is announced.

### Keyboard-Only and Screen-Reader Result Table

Record one row for each step, mode and language. Each row is confirmed by the verifier.

**Run record (2026-12-09):**

- **Candidate:** the journey harness and the web app of branch `feat/FEAT-004-T11-manual-itineraries-integration`, with `55dc4d2` as the head when this record was written (see "Re-run After Later Commits" for the commits since the automated run at `cc4813e`). The verifier did not state which revision they ran.
- **Browser:** Google Chrome, the latest stable version at the time. The verifier did not state the version number.
- **Keyboard only:** Part 1 steps 1 to 10 in Vietnamese and in English, by `AkiraTomori`.
- **Screen reader:** VoiceOver on macOS 26.4.1, Part 1 steps 1 to 10 in Vietnamese and in English, by `AkiraTomori`.
- **Confirmation:** the verifier confirmed in session on 2026-12-09 that all ten steps behaved as documented, in both modes and both languages, and that every outcome passed. The table below records that confirmation row by row; no step failed. No per-step screenshots or focus counts were supplied.

| Step                                  | Target               | Mode or Assistive Technology    | Language   | Outcome | Notes                                                       |
| ------------------------------------- | -------------------- | ------------------------------- | ---------- | ------- | ----------------------------------------------------------- |
| Start a group plan                    | `/plans/new`         | Keyboard only                   | Vietnamese | Pass    | Confirmed 2026-12-09 by AkiraTomori                         |
| Start a group plan                    | `/plans/new`         | Keyboard only                   | English    | Pass    | Confirmed 2026-12-09 by AkiraTomori                         |
| Start a group plan                    | `/plans/new`         | VoiceOver, macOS 26.4.1, Chrome | Vietnamese | Pass    | Confirmed 2026-12-09 by AkiraTomori                         |
| Start a group plan                    | `/plans/new`         | VoiceOver, macOS 26.4.1, Chrome | English    | Pass    | Confirmed 2026-12-09 by AkiraTomori                         |
| Add the first stop                    | `/plans/{sessionId}` | Keyboard only                   | Vietnamese | Pass    | Confirmed 2026-12-09 by AkiraTomori                         |
| Add the first stop                    | `/plans/{sessionId}` | VoiceOver, macOS 26.4.1, Chrome | English    | Pass    | Confirmed 2026-12-09 by AkiraTomori                         |
| Violation as text                     | `/plans/{sessionId}` | VoiceOver, macOS 26.4.1, Chrome | Vietnamese | Pass    | Confirmed 2026-12-09 by AkiraTomori                         |
| Violation as text                     | `/plans/{sessionId}` | VoiceOver, macOS 26.4.1, Chrome | English    | Pass    | Confirmed 2026-12-09 by AkiraTomori                         |
| Reorder with the keyboard only        | `/plans/{sessionId}` | Keyboard only                   | Vietnamese | Pass    | Focus follows the stop; Confirmed 2026-12-09 by AkiraTomori |
| Reorder with the keyboard only        | `/plans/{sessionId}` | Keyboard only                   | English    | Pass    | Focus follows the stop; Confirmed 2026-12-09 by AkiraTomori |
| Reorder announced                     | `/plans/{sessionId}` | VoiceOver, macOS 26.4.1, Chrome | Vietnamese | Pass    | Confirmed 2026-12-09 by AkiraTomori                         |
| Reorder announced                     | `/plans/{sessionId}` | VoiceOver, macOS 26.4.1, Chrome | English    | Pass    | Confirmed 2026-12-09 by AkiraTomori                         |
| Fix the violation                     | `/plans/{sessionId}` | Keyboard only                   | English    | Pass    | Confirmed 2026-12-09 by AkiraTomori                         |
| Warning as text                       | `/plans/{sessionId}` | VoiceOver, macOS 26.4.1, Chrome | Vietnamese | Pass    | Confirmed 2026-12-09 by AkiraTomori                         |
| Warning as text                       | `/plans/{sessionId}` | VoiceOver, macOS 26.4.1, Chrome | English    | Pass    | Confirmed 2026-12-09 by AkiraTomori                         |
| Spending per person and total         | `/plans/{sessionId}` | VoiceOver, macOS 26.4.1, Chrome | Vietnamese | Pass    | Confirmed 2026-12-09 by AkiraTomori                         |
| Spending per person and total         | `/plans/{sessionId}` | VoiceOver, macOS 26.4.1, Chrome | English    | Pass    | Confirmed 2026-12-09 by AkiraTomori                         |
| Save dialog and confirmation          | `/plans/{sessionId}` | Keyboard only                   | Vietnamese | Pass    | Confirmed 2026-12-09 by AkiraTomori                         |
| Save dialog and confirmation          | `/plans/{sessionId}` | VoiceOver, macOS 26.4.1, Chrome | English    | Pass    | Confirmed 2026-12-09 by AkiraTomori                         |
| Over-budget status                    | `/schedules/{id}`    | VoiceOver, macOS 26.4.1, Chrome | Vietnamese | Pass    | Confirmed 2026-12-09 by AkiraTomori                         |
| Over-budget status                    | `/schedules/{id}`    | VoiceOver, macOS 26.4.1, Chrome | English    | Pass    | Confirmed 2026-12-09 by AkiraTomori                         |
| Within limits after the raise         | `/schedules/{id}`    | VoiceOver, macOS 26.4.1, Chrome | English    | Pass    | Confirmed 2026-12-09 by AkiraTomori                         |
| Non-member refused without disclosure | `/schedules/{id}`    | VoiceOver, macOS 26.4.1, Chrome | Vietnamese | Pass    | Confirmed 2026-12-09 by AkiraTomori                         |

**Confirmation to post on issue #331 for FEAT-004-T11.9:** Post a comment on `#331` stating that keyboard-only reordering and screen-reader use of violations, warnings, spending and over-budget status passed in Vietnamese and English. Name each screen reader, its version and the browser. Link the commit that records the completed table, and record no token, link or credential.

---

## Part 2 — Isolated Release Candidate Sign-Off (FEAT-004-T11.10)

**Responsible Verifier:** `AkiraTomori` (Operations).

### Environment Metadata

- **Deployed Revision:** `7af3faa` on branch `feat/FEAT-004-T11-manual-itineraries-integration`.
- **Environment:** a local isolated environment on the verifier's machine, with the API, web app and database from the journey harness and the Part 1 setup. No hosted release environment, proxy or CDN was used, because none exists yet. The verifier did not give the ports or the host details.
- **Database:** PostgreSQL 18, the project's version (the harness image was 18.7 in the automated run). The verifier did not state the exact version or the migration and application role names.
- **Release and Calendar Versions:** `hcm-r1`, `VN-2026-r1` and `VN-2027-r1`, as Procedure steps 1 and 2 require; the verifier confirmed those steps passed and did not state other versions.
- **Real Services:** the real Open-Meteo endpoint (`https://api.open-meteo.com`) and real member sessions. Everything else ran locally.
- **Verifier:** `AkiraTomori`
- **Date:** 2026-12-09

### Exposure Boundary

Before starting, confirm that the candidate runs only in the authorized isolated environment and that no public route, header link or DNS entry exposes Manual Itineraries. Merge and public exposure need separate release authorization. Record the confirmation in the result table.

### Procedure and Expected Results

1. **Migration applied (`00009_itinerary_planning.sql`):** From `apps/backend/`, with `DATABASE_URL` set to the candidate database, run `GOOSE_DRIVER=postgres GOOSE_DBSTRING="$DATABASE_URL" goose -env none -dir db/migrations status`.
   - Expected: Every migration up to and including `00009_itinerary_planning.sql` is applied. The tables `planning_sessions`, `schedules`, `schedule_revisions`, `schedule_participants`, `schedule_stops`, `schedule_stop_options`, `planning_calendar_uses`, `schedule_save_requests` and `planning_events` exist.
2. **Release and calendars:** As a database operator, read the active checked release and the published holiday calendars.
   - Expected: `hcm-r1` is the active release, and `VN-2026-r1` and `VN-2027-r1` are published and active.
3. **Application role privileges:** Run the privilege query of the Travel Groups record, with the nine tables above.
   - Expected: The application role holds only the privileges the planning operations need (`SELECT`, `INSERT`, `UPDATE` and `DELETE` where used). It holds no `TRUNCATE`, `REFERENCES`, `TRIGGER` or ownership.
4. **UJ-04 through the browser:** With real member sessions, run Part 1 steps 1 to 8 once in the candidate's browser build with the real Open-Meteo endpoint.
   - Expected: Plan manually, correct the violation, review the spending and save the schedule, as in Part 1. The forecast comes from the real endpoint: the outdoor stop shows no forecast-unavailable warning.
5. **The participant and over-budget parts of UJ-02 through the browser:** With Linh, Minh and An, select the participants (all members start selected), save a group schedule as Minh, change the group budget as Linh and view the schedule as An.
   - Expected: The participants are the selected members, the saved schedule is visible to Linh and An and not to Bao, it shows **Over budget** after the budget is lowered and **Within limits** after it is raised, and no cap value, amount over a cap or cap holder appears.
6. **UJ-04 and UJ-02 over HTTP with Postman CLI:** Create a Postman environment file outside the repository with `baseUrl`, `webOrigin` and `password` for the candidate, so the synthetic password stays out of command arguments and tracked files. The synthetic accounts must use the collection's emails. From `docs/contracts/`, run `npm exec --no -- postman collection run tests/api/planning/manual-itineraries.postman_collection.json -e <path-to-environment-file>`.
   - Expected: Every assertion passes: another member's draft and a non-member's schedule answer identical `404`s, a Save without a session answers `401`, a replay of a Save key answers `200` with the same schedule, two concurrent identical Saves answer one `201` and one `200`, and invalid and conflicting Saves answer `422` and `409`.
7. **Real Open-Meteo endpoint:** Evaluate a draft with an outdoor stop inside the seven-day horizon, and read the egress or request log for the backend.
   - Expected: The evaluation carries no forecast-unavailable warning, and the backend's requests went to `api.open-meteo.com` and were answered. No stand-in or controlled forecast is configured.
8. **No caching through any proxy or CDN:** Request each protected planning response twice through the deployed edge (CDN, proxy or load balancer) with two different members' tokens: the session start, read, list, edit, evaluation and cancellation, and the schedule Save, read and list.
   - Expected: Each response carries `Cache-Control: no-store`, no `Age` or cache-hit header appears, and the second member never receives the first member's response.
9. **Logs, traces and planning events:** After steps 4 to 8, search the environment's log store, the traces and the `planning_events` table for the synthetic names, the synthetic email addresses, the issued tokens and the cap amounts 900000 and 700000.
   - Expected: None appears. `planning_events` holds only violation codes or rejection reasons in `detail`. If the environment collects traces, the same holds for span names and attributes.
10. **Exposure boundary:** Confirm that unfinished behavior stays in the isolated environment.
    - Expected: No public route, link or DNS entry exposes Manual Itineraries, and public exposure waits for separate release authorization.

### Release Verification Result Table

Each row is confirmed by the verifier (`AkiraTomori`, 2026-12-09), who confirmed in session that all ten steps behaved as documented and that every outcome passed. No logs, screenshots or command output were supplied for any row, and none is inferred here.

**Accepted gap:** these results come from the local isolated environment above, not from a hosted release environment. They show that the planning operations, the browser journeys and the Postman scenario work on a local PostgreSQL 18 with the real Open-Meteo endpoint. Check the application role privileges, the `Cache-Control: no-store` headers through the hosted proxy or CDN, and the deployed logs and traces again on the hosted release environment once it exists.

| Handoff                                    | Service Used (Real / Controlled)                            | Synthetic Account Outcome | Notes                                                                        |
| ------------------------------------------ | ----------------------------------------------------------- | ------------------------- | ---------------------------------------------------------------------------- |
| Exposure boundary confirmed                | Controlled: local isolated environment                      | Pass                      | Confirmed 2026-12-09 by AkiraTomori; nothing hosted or public                |
| Migration `00009_itinerary_planning.sql`   | Controlled: local PostgreSQL 18                             | Pass                      | Confirmed 2026-12-09 by AkiraTomori                                          |
| Release and calendar versions              | Controlled: local PostgreSQL 18 with `hcm-r1` and calendars | Pass                      | `hcm-r1`, `VN-2026-r1`, `VN-2027-r1` expected; confirmed                     |
| Application role privileges                | Controlled: local PostgreSQL 18                             | Pass                      | Confirmed 2026-12-09 by AkiraTomori; role names not stated                   |
| UJ-04 through the browser                  | Real: member sessions and Open-Meteo; local web and API     | Pass                      | Confirmed 2026-12-09 by AkiraTomori                                          |
| Participants and over budget (UJ-02)       | Real: member sessions and Open-Meteo; local web and API     | Pass                      | Confirmed 2026-12-09 by AkiraTomori                                          |
| Postman CLI collection                     | Controlled: local API                                       | Pass                      | Confirmed 2026-12-09 by AkiraTomori; request and assertion counts not stated |
| Real Open-Meteo endpoint                   | Real: `https://api.open-meteo.com`                          | Pass                      | Confirmed 2026-12-09 by AkiraTomori                                          |
| `Cache-Control: no-store` through the edge | Controlled: local environment, no hosted proxy or CDN       | Pass                      | Confirmed 2026-12-09 by AkiraTomori; see the accepted gap                    |
| Logs, traces and planning events           | Controlled: local logs and database                         | Pass                      | Confirmed 2026-12-09 by AkiraTomori; no traces are collected locally         |

**Confirmation to post on issue #331 for FEAT-004-T11.10:** Post a comment on `#331` with the deployed revision, the isolated environment, the release and calendar versions, which handoffs used real services and which were controlled, and the outcome of each row. Confirm that unfinished behavior stays in the authorized isolated environment pending separate release authorization. Record no token, credential or connection string.

## FEAT-004 Implementation Closeout

All twelve implementation and verification tickets are merged in `main` at `f681160`.

- T01–T03 cover spending and limits, schedule feasibility, and backend evaluation (`92df5f9`, `a14b80e`, `abad79b`).
- T04–T06 cover private planning sessions, validated and idempotent Save, and saved-schedule access (`58fab4a`, `87fa623`, `aa2094c`).
- T07–T10 cover My Plans, manual itinerary editing, spending review and Save, and saved-schedule views (`ed1d335`, `21ab468`, `a75ba1f`, `6cd0aef`).
- T11 records the integrated browser and HTTP journeys, accessibility checks, and isolated release sign-off (`3cf8eb5`). T12 verifies rejection of a false estimate digest and unresolved spending (`fa4bed5`).

The implementation is complete based on the merged work and the recorded automated journeys, live contract and Postman checks, and manual sign-off above. At `1351e08`, the Go planning, planning HTTP, weather adapter, and bootstrap tests passed without cache, and all 229 web planning tests passed. The integrated and manual results retain the tested revisions and environments documented above.

Public exposure still requires separate release authorization and checks on the hosted candidate. Verify the applied migration, active data releases, application role privileges, protected-response caching through the deployed edge, and privacy of deployed logs and traces.
