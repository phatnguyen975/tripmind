# FEAT-011 — Feature UI Design

> **Status:** Approved  
> **Owner:** TripMind  
> **Revision:** 1  
> **Last Updated:** 2026-12-18

## Scope and Foundations

This UI design covers scheduled stop reporting and administrator run-evidence inspection for `FEAT-011`: in-context stop reporting and schedule-scoped reports on the existing Saved Schedule page (`/schedules/:scheduleId`), the member's **My Stop Reports** list (`/stop-reports`), and the administrator **Stop Reports** queue (`/admin/stop-reports`) and **Run Evidence Detail** view (`/admin/stop-reports/:reportId`). It inherits the [Global UI Design](../../../blueprint/ui-design/README.md) and tokens in [styles.css](../../../blueprint/ui-design/styles.css), and aligns with [spec.md](../spec.md), [api-contract.md](../api-contract.md), and [data-impact.md](../data-impact.md).

Confirmed feature-specific UI decisions:

- **Member Navigation & Saved Schedule Integration:** Keep `AppShell` member navigation compact without adding a new top-level link. Expose **My Stop Reports** (`/stop-reports`) from a link/tab in `/plans` (`PlansPage`) and from `/schedules/:scheduleId` (`SchedulePage`). Add a **Report** action on each stop card and a **Reports on This Schedule** section directly on `/schedules/:scheduleId`.
- **Admin Navigation (`AppShell`):** Add **Stop reports** (**Báo cáo điểm dừng**, `/admin/stop-reports`) to `AppShell` for active `admin` accounts after **Agent limits**, linking into `/admin/stop-reports/:reportId`.
- **Report Modal & Duplicate / Stale Handling:** Clicking **Report** on a stop opens an accessible modal `<dialog>` with 4 radio cards (`closed`, `wrong_price`, `too_far`, `poor_fit`). Reasons already reported by the current member on the current revision are marked `Reported` and disabled. On `409 stop-report-revision-stale`, show an inline alert with **Reload latest schedule**.
- **Admin Run Evidence Layout:** Single-column `48rem` layout showing the report summary card followed by **Sanitized Agent Run Evidence** (`runId`, status, `toolAttemptCount`, `repairRoundsUsed`, `processingMs`, **Blocked Violations**, **Repair Rounds**, and **Tool Calls** — keyboard-scrollable table at `>= 640px` and stacked cards below `640px`), or an explicit non-applicable notice for Manual Mode reports.

## Screens and Navigation

| Screen                          | Route and Entry                                                                           | Layout and Exit                                                                                                                                                                                                  |
| ------------------------------- | ----------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Saved Schedule (Stop Reporting) | `/schedules/:scheduleId` (extends FEAT-004/FEAT-014 `SchedulePage`).                      | Route timeline with **Report** button (`>= 44×44` CSS px) on each stop card, `Reported: <reason>` status chips, and **Reports on This Schedule** filterable by `reason` and `stopId`. Links to `/stop-reports`.  |
| Report Stop Modal               | Modal `<dialog>` triggered from any stop's **Report** button on `/schedules/:scheduleId`. | 4 radio cards with label + description, inline `role="alert"` error slot for `409`/`422`, **Submit report**, and **Cancel**. Restores focus to the triggering button on close or `Escape`.                       |
| My Stop Reports                 | `/stop-reports` (entered from `/plans` or `/schedules/:scheduleId`).                      | Centered `48rem` column with `reason` filter, newest-first report cards (`Current revision` / `Prior revision` chips, schedule link, no `originatingRunId`), and **Clear filters** empty state.                  |
| Admin Stop Reports              | `/admin/stop-reports` (entered from `AppShell` admin nav).                                | Centered `48rem` column with `reason`, `mode`, `runId` (and `scheduleId`) filters, `400 invalid-stop-report-query` error banner, and summary cards showing `Agent Run` badge when `originatingRunId` is present. |
| Admin Run Evidence Detail       | `/admin/stop-reports/:reportId` (entered from `/admin/stop-reports`).                     | Centered `48rem` column with back link, report summary card, and **Sanitized Agent Run Evidence** block (metrics grid, violation chips, repair round chips, and responsive **Tool Calls** table).                |

## Flows and States

| Flow                           | States and Outcomes                                                                                                                                                                                                                                                                   | Acceptance and Boundary                 |
| ------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------- |
| Submit Stop Report             | Member opens modal, selects an unreported reason, submits `POST /schedules/{scheduleId}/stop-reports`. Shows confirmation banner + live-region announcement and updates stop badge and schedule report list.                                                                          | `AC-001`, `AC-002`, `AC-004`, `AC-008`. |
| Stale Revision & Duplicate     | On `409 stop-report-revision-stale`, modal displays alert + **Reload latest schedule** button; reloading updates revision and closes modal cleanly. Already-reported reasons are disabled; `409 stop-report-duplicate` renders `role="alert"`.                                        | `AC-006`, `AC-007`.                     |
| Traveler Lists & Access Loss   | Schedule-scoped list filters by `reason`/`stopId` (`GET /schedules/{scheduleId}/stop-reports`); `/stop-reports` filters by `reason` (`GET /stop-reports`). Leaving a group immediately hides that group's reports from `/stop-reports` and returns `404` on `/schedules/:scheduleId`. | `AC-009`, `AC-010`, `AC-011`.           |
| Admin Inspection & Role Guards | Admin filters by `mode=agent` / `runId` and inspects sanitized `toolCalls`, `repairs`, and `blockedViolations`. Manual Mode reports display `null` provenance notice. Non-admins and signed-out callers receive `403` / `401`.                                                        | `AC-003`, `AC-012`, `AC-013`, `AC-014`. |
| Bilingual & Theme Support      | Live switching between Vietnamese (default) and English, and System / Light / Dark themes; timestamps formatted in `Asia/Ho_Chi_Minh`.                                                                                                                                                | `NFR-003`.                              |

## Feature Interaction Criteria

- **UI-AC-001 (Modal Focus & Keyboard):** Opening **Report** moves focus into `#report-dialog`; `Escape` or **Cancel** closes the modal and restores focus to the triggering **Report** button.
- **UI-AC-002 (Responsive Reflow & Table Stacking):** Zero horizontal overflow at `320`, `390`, `768`, `1024`, and `1440` CSS px; **Tool Calls** table switches to labeled stacked cards below `640px` and uses a `tabindex="0"` scrollable container at `>= 640px`.
- **UI-AC-003 (Status Chips & Contrast):** All reason, revision, and violation chips pair semantic surface/foreground tokens from `styles.css` with text labels (`>= 4.5:1` contrast in both Light and Dark themes).
- **UI-AC-004 (Production React + Tailwind Alignment):** Production code places owned screens, API queries, and locales in `apps/web/src/features/stop-feedback/`, integrates **Report** + schedule reports into `apps/web/src/features/plans/pages/SchedulePage.tsx`, registers `/stop-reports`, `/admin/stop-reports`, and `/admin/stop-reports/:reportId` in `apps/web/src/app/App.tsx`, and adds the admin link in `apps/web/src/app/layouts/AppShell.tsx`.

## Demonstration and Replay

From the repository root, run:

```sh
python -m http.server 4191 --bind 127.0.0.1 --directory docs
```

Open `http://127.0.0.1:4191/features/FEAT-011/ui-prototype/`. Use **Kịch bản mẫu / Prototype Controls** at the bottom right to switch simulated accounts, inject `409` / `400` server modes, toggle group membership, or reset sample data.

| Scenario                | Replay                                                                                                        | Expected Result                                                                                          | Acceptance     |
| ----------------------- | ------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------- | -------------- |
| Submit Report           | As `Linh`, click **Report** on stop 1 (`Nhà thờ Đức Bà Sài Gòn`), submit `closed`.                            | Modal closes, success banner appears, stop shows `Reported: Đã đóng cửa`, and report appears in list.    | AC-001, AC-004 |
| Stale Revision Recovery | Select `409 stop-report-revision-stale`, open **Report** on stop 3, submit, click **Reload latest schedule**. | Inline `409` alert appears; clicking **Reload latest schedule** advances schedule to revision 3.         | AC-006         |
| Group Access Loss       | Open `#/stop-reports`, click **Leave Saigon Weekend group**.                                                  | Group schedule reports disappear from **My Stop Reports**; individual schedule report remains visible.   | AC-011         |
| Admin Run Evidence      | Switch to `Admin An`, switch to `English` + `Dark`, open first Agent report.                                  | Shows `RUN-42` metrics, `outdoorRain` / `travelGap` violations, repair round `#1`, and tool calls table. | AC-012, AC-014 |

**Browser Verification (2026-12-18, headless Chromium via Playwright + `@axe-core/playwright`):**

- Replayed all scenarios above across `#/schedules/:scheduleId`, `#/stop-reports`, `#/admin/stop-reports`, and `#/admin/stop-reports/:reportId`: **0 page errors, 0 console errors**.
- Ran `axe-core` (`wcag2a`, `wcag2aa`, `wcag21a`, `wcag21aa`, `wcag22aa`) on Schedule View (VI/Light), Report Modal (VI/Light), My Reports (VI/Light), Admin Reports List (EN/Dark), and Admin Run Evidence Detail (EN/Dark): **0 violations**.
- Verified responsive widths `320`, `390`, `768`, `1024`, and `1440` CSS px: **0 horizontal overflow**.

**Limitations:** Automated checks do not replace manual screen-reader testing, physical touch testing, or 200% text-zoom verification; production React + Tailwind integration and real API/PostgreSQL conformance run during `FEAT-011` build (`TS-06`–`TS-08`).
