# Agent Planning Journeys — Automated Run and Manual Accessibility Sign-Off

This record supports **FEAT-006-T12.10** (the automated run record and the manual procedure) and **FEAT-006-T12.11** (Engineering keyboard-only and screen-reader confirmation) under the parent ticket [#566](https://github.com/phatnguyen975/tripmind/issues/566). **FEAT-006-T13** can reuse the scripted-provider scenarios below.

> **Confidentiality Rule:** Never record passwords, access tokens, refresh cookies, credentials or model API keys in this file, in issue comments or in retained artifacts. Use synthetic accounts only.

## Automated Run Record

### Environment Metadata

- **Tested Revision:** `cdcfa56` on branch `feat/FEAT-006-T12-agent-integration`, which includes the review fixes of 2026-12-14.
- **Date:** 2026-12-14.
- **Environment:** local journey harness on macOS 26.4.1 (`apps/backend/cmd/journeyharness`): the real Go API on loopback (Go 1.26.5), disposable PostgreSQL 18.7 in Docker (`postgres:18`), an in-memory SMTP capture and Vite on `127.0.0.1:4173`. Node.js 26.6.0.
- **Browser:** headless Chromium 159.0.8154.6 driven by Playwright 1.65.1.
- **API scenario client:** Postman CLI 1.93.1.
- **Model:** the harness's scripted provider under model profile version `journey-1` (model ID `journey-scripted`). No request reaches a real model provider.
- **Checked Releases:** `hcm-r1`, seeded and active. The harness derives these further releases from it: `hcm-r2` (an unchanged copy), `hcm-r3` (seven eligible places) and `hcm-r4` to `hcm-r8` (priced, repriced, unresolved add-on, retired add-on and holiday closure). No Agent journey or Agent Planning Postman request activates `hcm-r2`; the changed-price and retired-option conditions use `hcm-r5` and `hcm-r7`.
- **Holiday Calendars:** `VN-2026-r1` and `VN-2027-r1`, published and active.
- **Forecast:** the real Open-Meteo endpoint. T12.7-AC-04 switches on a harness-only outage for one journey.
- **Actor Roles:** synthetic active members (Linh, Minh, An), with Linh as group organizer; other synthetic members that occupy the run workers or stand outside a session; an administrator who suspends a member (T12.4-AC-04).

### Commands

From `apps/web/`: `npm run e2e:journeys -- plans/agent-`. From `docs/contracts/`: `node tests/api/planning/agent-planning.run.mjs`. Both ran at the tested revision.

### Journey Outcomes

All 36 Agent journeys passed in one run (4.9 minutes, one worker, no retry). The processing-limit journey takes 1.6 minutes of it because it spends 90 active seconds on the real clock.

| Journey                                                                                      | Acceptance           | Covers                                                 | Outcome |
| -------------------------------------------------------------------------------------------- | -------------------- | ------------------------------------------------------ | ------- |
| Every Agent screen passes axe in both languages and themes and fits every width              | T12.9-AC-01 & AC-02  | UI-AC-003, UI-AC-006                                   | Pass    |
| Route changes focus the heading, and candidates are controlled by keyboard                   | T12.9-AC-03          | UI-AC-001, UI-AC-002                                   | Pass    |
| Progress is announced, waits are held still and adoption and warnings are explained          | T12.9-AC-04          | UI-AC-004, UI-AC-005                                   | Pass    |
| An Agent and a Manual session record the same events from opening to a valid Save            | T12.8-AC-01          | AC-001, AC-025                                         | Pass    |
| Run evidence correlates by run ID and holds no personal data or credential                   | T12.8-AC-02 & AC-03  | AC-009, AC-025                                         | Pass    |
| A browser start reaches a proposal from the scripted provider                                | T12.1-AC-01          | AC-001, AC-004                                         | Pass    |
| A held run resumes on the same run after an API restart                                      | T12.1-AC-03          | AC-018, AC-034                                         | Pass    |
| A released generation turn repairs a malformed output into a draft                           | T12.1-AC-02          | AC-005, AC-015, AC-035                                 | Pass    |
| A provider failure and an exhausted allowance end the run                                    | T12.1-AC-02          | AC-005, AC-015, AC-035                                 | Pass    |
| A shortfall proposal is reported as a shortfall                                              | T12.1-AC-02          | AC-005, AC-015, AC-035                                 | Pass    |
| Seven eligible places are explained and cannot be confirmed                                  | T12.6-AC-01          | AC-005                                                 | Pass    |
| A proposal with defective scoring is never offered                                           | T12.6-AC-02          | AC-035                                                 | Pass    |
| At twelve counted calls the checked draft with fewer violations is offered                   | T12.6-AC-03          | AC-015                                                 | Pass    |
| After both repair rounds the most recently checked tied draft is offered                     | T12.6-AC-03          | AC-015                                                 | Pass    |
| An exhausted provider allowance offers the checked partial result                            | T12.6-AC-03          | AC-015                                                 | Pass    |
| Ninety active seconds on the real clock offer the available result                           | T12.6-AC-03          | AC-015                                                 | Pass    |
| A provider failure before any checked draft keeps the editable draft                         | T12.6-AC-04          | AC-015                                                 | Pass    |
| Linh reloads her individual Agent session, then starts a run for herself                     | T12.3-AC-01 & AC-02  | AC-001, AC-004                                         | Pass    |
| Minh plans with AI for the group, saves explicitly and An reads the schedule                 | T12.3-AC-01 to AC-04 | AC-001, AC-004, AC-006, AC-009, AC-021, AC-025, AC-029 | Pass    |
| Without a stream, Linh reloads to the saved progress and polls the same run to its result    | T12.4-AC-01          | AC-018                                                 | Pass    |
| Linh's access token expires while she watches, and the same run resumes after renewal        | T12.4-AC-02          | AC-018                                                 | Pass    |
| After an API restart the held generation resumes on the same run and shows its result        | T12.4-AC-03          | AC-018                                                 | Pass    |
| Suspending Linh closes the open stream and refuses the run to her                            | T12.4-AC-04          | AC-009, AC-030                                         | Pass    |
| Linh's edit during a held generation stays, and the stale result changes nothing             | T12.5-AC-01          | AC-017                                                 | Pass    |
| A revised selection regenerates on the same run while the draft stays editable               | T12.5-AC-02          | AC-019                                                 | Pass    |
| A changed starting point needs a new run and a new confirmation                              | T12.5-AC-03          | AC-020                                                 | Pass    |
| Changing the date while generation is queued cancels it and keeps the draft                  | T12.5-AC-04          | AC-033                                                 | Pass    |
| Cancelling during a held generation stops the run and refuses a later Save                   | T12.5-AC-05          | AC-026                                                 | Pass    |
| The estimate comes from the checked selections, not from a total the model supplies          | T12.7-AC-01          | AC-021                                                 | Pass    |
| A stop without a checked explicit selection is not saved, and a free-entry one costs nothing | T12.7-AC-02          | AC-022                                                 | Pass    |
| The lowest cap of a selected traveler applies to each of them, and no cap is shown           | T12.7-AC-03          | AC-023                                                 | Pass    |
| Save refuses a stop across a break and a travel gap that is too short                        | T12.7-AC-04          | AC-024                                                 | Pass    |
| A holiday closure is refused at Save, and unverified holiday hours are a saved warning       | T12.7-AC-04          | AC-024                                                 | Pass    |
| Missing forecast hours under an outage are a saved warning                                   | T12.7-AC-04          | AC-024                                                 | Pass    |
| A changed price is shown for review, and a retired option is refused                         | T12.7-AC-04          | AC-024                                                 | Pass    |
| Linh swaps the pinned museum for the removed market and saves without confirming again       | T12.7-AC-05          | AC-029                                                 | Pass    |

### Postman Outcomes

The Agent Planning scenario reported 141 requests with 0 failed and 205 assertions with 0 failed.

| Folder                               | Acceptance         | Covers                 | Outcome |
| ------------------------------------ | ------------------ | ---------------------- | ------- |
| Setup                                | T12.2              | setup of the scenario  | Pass    |
| Rejected Admission Creates No Run    | T12.2-AC-01        | AC-002                 | Pass    |
| Start Retries Return One Run         | T12.2-AC-02        | AC-003, AC-034         | Pass    |
| Confirmations That Are Refused       | T12.2-AC-03        | AC-006, AC-007, AC-008 | Pass    |
| A Full Queue Refuses New Work        | T12.2-AC-01, AC-03 | AC-002, AC-006         | Pass    |
| One Generation and One Save          | T12.2-AC-03, AC-05 | AC-006, AC-025, AC-026 | Pass    |
| Private Group Planning Stays Private | T12.2-AC-04        | AC-009                 | Pass    |
| A Cancelled Session Cannot Be Saved  | T12.2-AC-05        | AC-025, AC-026         | Pass    |

### Scripted-Provider Scenarios and Retained Evidence

| Scenario                        | Scripted turns                                                           | Outcome asserted on persisted state                                                      | Journey                  |
| ------------------------------- | ------------------------------------------------------------------------ | ---------------------------------------------------------------------------------------- | ------------------------ |
| Proposal of ten places          | Tool round, then proposal                                                | `awaiting_confirmation`                                                                  | T12.1-AC-01, T12.8-AC-02 |
| Checked draft                   | Draft                                                                    | `completed`; Save records the originating run                                            | T12.3                    |
| Malformed draft                 | Invalid output, then draft                                               | `completed` after a repair                                                               | T12.1-AC-02              |
| Model-supplied total            | Draft with a total, then draft                                           | One repair round; no total stored                                                        | T12.7-AC-01              |
| Defective scoring               | Proposal with scoring defects                                            | `failed/invalidModelOutput`; nothing to confirm                                          | T12.6-AC-02              |
| Shortfall (`hcm-r3`)            | Proposal of seven places                                                 | `failed/candidateShortfall`                                                              | T12.1-AC-02, T12.6-AC-01 |
| Tool limit                      | Drafts and tool calls                                                    | Stops at 12 attempts; best checked draft offered                                         | T12.6-AC-03              |
| Repair limit                    | Three drafts with violations                                             | `limited/repairLimit`; latest tied draft offered                                         | T12.6-AC-03, T12.9       |
| Processing limit                | Held turns released late                                                 | `limited/processingLimit`                                                                | T12.6-AC-03              |
| Provider quota and spending cap | `quotaExhausted`, `spendCapReached`                                      | `limited/providerLimit`                                                                  | T12.6-AC-03, T12.1-AC-02 |
| Provider unavailable            | `unavailable`                                                            | `failed/providerUnavailable`; draft kept                                                 | T12.6-AC-04, T12.1-AC-02 |
| Interrupted work                | Held turn across an API restart, token expiry, lost stream or suspension | The same run resumes, or access ends                                                     | T12.1-AC-03, T12.4       |
| Stale or cancelled work         | Held turn across an edit, reselection, input change or cancellation      | The draft is kept; `cancelled/inputsChanged` or `cancelled/cancelled` where the run ends | T12.5                    |

A throttled provider answer is not scripted by any journey.

**What is retained.** The backend log of each run is kept: `apps/web/journey-logs/agent-journeys.log` (a copy of that run's `backend.log`, which the next run replaces) and `docs/contracts/journey-logs/agent-planning.log` (the Postman scenario). Both stay on the machine that ran them and are not committed. gitleaks finds no leak in them, and neither holds an email address or a token. The harness keeps model request bodies in memory only and empties them between journeys, so no request body is retained. Playwright keeps traces and screenshots only for failures, and there were none. T12.8 asserts during the run that model requests and logs hold no synthetic name, email, access token or model API key.

### Review Follow-Up (2026-12-14)

- At `90eaa6c`, T12.9-AC-02 was recorded as passing although the adoption and Save dialogs scrolled sideways at 320 px with 200% text in English, and the Save dialog's close button was out of view. The width check measured only the document, which an open modal never widens. It now measures the open dialog too; it failed on each of the two dialogs before its header was fixed and passes now.
- The maintainer directed that every review finding be fixed. That covers this product change and the earlier traveler picker change (`8d12b0c`), for which no separate decision had been recorded.
- The other journeys under `plans/` passed (19). The accounts, groups, places, publishing and harness smoke journeys gave 63 passes and 12 failures. The same 12 fail on the base `53a0da9`: ten under `accounts/` and the two image tests of `places/details-media-credits`. These journeys ran before the run setup helpers were shared, which changed only the Agent specs and `agentHarness.ts`.
- The mocked browser specs that open the two dialogs passed (54), as did the unit tests related to them (737).
- The headers of `8ce2985` and `89efdca` exceed 72 characters. Both are published, so they are not rewritten.

### Not Established by Automation

- The AC-024 rain rows, an outdoor overlap with 61 percent rain (violation, refused Save) and with exactly 60 percent (no violation), are not exercised here. They stay with **TS-01** (Go unit tests with fixed inputs).
- Keyboard-only use and screen-reader announcements need human judgment (Part 1).
- The journeys run locally; no workflow under `.github/workflows/` runs them.
- A scripted provider does not show the behavior or cost of a real model.

---

## Part 1 — Keyboard-Only and Screen-Reader Procedure (FEAT-006-T12.11)

**Responsible Verifier:** Engineering.

### Setup

1. From `apps/backend/`, start the harness: `go run ./cmd/journeyharness --web-origin http://127.0.0.1:4173 --log-file <a path outside the repository>`. It prints one JSON line with `apiUrl`, `controlUrl` and `googleClientId`.
2. From `apps/web/`, start the web app: `VITE_API_BASE_URL=<apiUrl> VITE_GOOGLE_CLIENT_ID=<googleClientId> npm run dev -- --host 127.0.0.1 --port 4173 --strictPort`.
3. Seed one member, Linh, with `POST <controlUrl>/accounts/seed-member`, sending `email`, `displayName` and `password` from a file outside the repository.
4. Choose `<date>`: the first date in `data/vn-public-holidays/` more than a week ahead. A holiday gives the schedule a warning without a real forecast.
5. Create the scripted turns outside the repository:

```sh
node -e '
const date = process.argv[1], dir = process.argv[2];
const places = ["p005","p008","p009","p010","p014","p015","p016","p018","p020","p024"];
const proposal = { hold: "proposal", output: {
  candidates: places.map((place) => ({ place, scores: [{ member: "traveler-1", score: 8, rationale: "Địa điểm phù hợp với chuyến đi." }] })),
  dayFrame: [{ date, period: "morning", placeIds: ["p005"] }] } };
const visit = (place, start, end) => ({ date, place, start, end, items: [{ item: place + "-m1", qty: 1, for: ["traveler-1"] }] });
const draft = (hold) => ({ ...(hold && { hold }), output: { stops: [visit("p014","09:00","09:45"), visit("p005","11:00","12:00")] } });
const fs = require("fs");
fs.writeFileSync(dir + "/proposal.json", JSON.stringify({ turns: [proposal] }));
fs.writeFileSync(dir + "/drafts.json", JSON.stringify({ turns: [draft("building"), draft("repairing"), draft()] }));
' <date> <directory outside the repository>
```

Queue a file with `curl -s -X POST <controlUrl>/agent/model/turns -H "Content-Type: application/json" --data @<file>`. Let a held turn answer with `curl -s -X POST <controlUrl>/agent/model/release -H "Content-Type: application/json" --data '{"hold":"<name>"}'`. **Release a held turn within 30 seconds**, or the run ends at its processing limit. To start over, post to `<controlUrl>/agent/model/reset` and make a new plan.

Use Chromium on a desktop and a screen reader: VoiceOver on macOS, or NVDA or Narrator on Windows. Record the product, its version and the browser version.

### Procedure and Expected Results

Do all steps with the **keyboard only** (`Tab`, `Shift+Tab`, `Enter`, `Space`, `Escape`, arrow keys and typing), then again with the **screen reader** on. Do both in **Vietnamese** and in **English**. Labels are given as English (Vietnamese).

1. **Open the workspace.** As Linh, create a plan at `/plans/new` with **Plan with AI** (Lập lịch với AI), alone, on `<date>`, starting at Nguyễn Huệ walking street. Then open My plans and choose **Resume** (Tiếp tục).
   - Expected: each field has a visible focus ring and an announced label. The same workspace opens, focus is on the heading **Plan the schedule** (Lập lịch trình) and the browser title matches it. **Review:** UI-AC-001.
2. **Start and follow progress.** Queue `proposal.json`, choose **Find places** (Tìm địa điểm), then **View run** (Xem lượt chạy).
   - Expected: focus is on **Assistant run** (Lượt lập lịch với AI). The progress bar is named **Run progress** (Tiến độ lượt chạy) and does not move when the system asks for reduced motion. After releasing `proposal`, **Waiting for your confirmation** (Chờ bạn xác nhận) is announced without moving focus. **Review:** UI-AC-004.
3. **Review candidates.** On one place, use **Pin** (Ghim), **Remove** (Loại), **Restore** (Khôi phục) and **Details** (Chi tiết).
   - Expected: each control is named with its place, the pinned and removed states are read as text and counted, focus stays on the chosen control, and `Escape` closes the details dialog and returns focus to **Details**. The rationale is pronounced in the run's language. **Review:** UI-AC-002, UI-AC-003.
4. **Confirm.** Queue `drafts.json`, throttle the network to a slow profile in the developer tools so that the pending state lasts, and choose **Confirm and build itinerary** (Xác nhận và tạo lịch).
   - Expected: while it is pending the button reads **Confirming…** (Đang xác nhận…), stays focusable and cannot send again. **Selection confirmed** (Đã gửi xác nhận) is announced. **Review:** UI-AC-004.
5. **Hear the milestones.** Release `building`, then `repairing`.
   - Expected: **Building your itinerary** (Đang tạo lịch trình), **Adjusting the itinerary** (Đang điều chỉnh lịch) and **Planning limit reached** (Đã chạm giới hạn lập lịch) are announced, the last with its reason. **Review:** UI-AC-004.
6. **Read the warnings and estimates.** Read the result.
   - Expected: violations and warnings sit under the headings **Violations** (Vi phạm) and **Warnings** (Cảnh báo) and each is a sentence. Each traveler's estimate and the total are read as text, and the red limit warning is read with its title. No meaning depends on color. **Review:** UI-AC-005.
7. **Adopt the result.** Choose **Use this result** (Dùng kết quả này), press `Escape`, choose it again and confirm with **Replace with this result** (Thay bằng kết quả này).
   - Expected: the dialog is named **Replace the draft with this result?** (Thay bản nháp bằng kết quả này?) and says that the draft's stops are replaced. `Escape` returns focus to the trigger. The replacement is announced. **Review:** UI-AC-005.
8. **Reorder, correct and Save.** Return to the planner. Move the museum up with **Move {place} up** (Chuyển {place} lên), then down again with **Move {place} down** (Chuyển {place} xuống). Then set the museum's **Start time** (Giờ bắt đầu) to 10:15, then choose **Save schedule** (Lưu lịch trình) and confirm.
   - Expected: each move is announced as **Moved {place}** (Đã chuyển {place}) and focus follows the moved stop. Save is disabled, with its reason announced, until the violation is gone. The dialog **Review and save the schedule** (Xem lại và lưu lịch trình) traps focus and lists the estimate and warnings. The saved schedule opens and **Schedule saved** (Đã lưu lịch trình) is announced. **Review:** UI-AC-005.
9. **Narrow layout.** At 320 CSS px, repeat step 3 on the proposal of a new plan.
   - Expected: trip details, candidates, selection and day outline stack in reading order, a link jumps to the confirmation region and nothing scrolls sideways. **Review:** UI-AC-006.

### Result

Recorded 2026-12-14 at revision `2503d55`, on the harness with a script that released each held turn after 15 seconds. The verifier reported the steps as passed in both languages. The harness log of the session corroborates only part of that report, so this record does **not** evidence all of FEAT-006-T12.11. The verifier states that English behaves the same as Vietnamese and directed that the task be closed on this report.

| Steps                                                          | Verifier report, both languages | Harness log                                                           |
| -------------------------------------------------------------- | ------------------------------- | --------------------------------------------------------------------- |
| 1–5: workspace, progress, candidates, confirmation, milestones | Passed                          | Requests for one Vietnamese run; no English run                       |
| 6: warnings and estimates                                      | Passed                          | The Vietnamese run reached its repair limit; reading sends no request |
| 7: adopt the result                                            | Passed                          | No adoption request                                                   |
| 8: reorder, correct and Save                                   | Passed                          | No draft edit and no Save request                                     |
| 9: narrow layout                                               | Passed                          | Layout sends no request                                               |
| Rationale read in the run's language (step 3)                  | Not reported                    | Not applicable                                                        |

| Verifier     | Screen reader and version | Keyboard and screen reader | Browser and version | Date       |
| ------------ | ------------------------- | -------------------------- | ------------------- | ---------- |
| Not reported | Not reported              | Not reported               | Not reported        | 2026-12-14 |

### Open After Closure

- Adoption and Save, and every step in English, have no trace in the harness log. No screen-reader result is evidenced for them.
- The verifier's name, the screen reader and browser with their versions, and the reading language of the rationale were not reported.
- Automation covers part of this and is not a screen-reader check: T12.9-AC-01 runs axe on the Agent screens in both languages, including the adoption and Save dialogs, and T12.9-AC-03 and AC-04 drive candidate keyboard use, announcements and adoption focus in Vietnamese only.
