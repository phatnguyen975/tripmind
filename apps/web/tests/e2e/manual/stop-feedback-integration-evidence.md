# Stop Feedback Integration — NFR-004 Evidence Record (FEAT-011-T05.7)

This record supports **FEAT-011-T05.7** ([#864](https://github.com/phatnguyen975/tripmind/issues/864)) under parent ticket [#809](https://github.com/phatnguyen975/tripmind/issues/809).

> **Confidentiality Rule:** Never record passwords, access tokens, refresh cookies or credentials in this file. Use synthetic accounts only.

**Status:** the automated and manual checks passed, and the maintainer signed off.

## Candidate

- **Tested revision:** the content of the commit that adds the administrator paging step, on `feat/FEAT-011-T05-stop-reports-integration`. It includes `02b1925`, which changed how the lists refuse a UUID filter, so the automated checks below ran again. The manual checks ran on `1331bd0`, the commit that added this record and `stop-feedback-manual-setup.mjs`, and were not repeated.
- **Date:** 2026-12-19.

## Environment

| Item       | Value                                                          |
| ---------- | -------------------------------------------------------------- |
| System     | macOS 26.4.1 (arm64), Docker 29.9.2                            |
| Toolchain  | Go 1.26.5, Node.js 26.6.0                                      |
| Database   | Disposable `postgres:18` containers, server 18.7               |
| Browser    | Chromium 159.0.8154.6, headless, Playwright 1.65.1, one worker |
| Postman    | Postman CLI 1.93.1                                             |
| Manual run | Microsoft Edge 159.0.4402.55 with VoiceOver on macOS 26.4.1    |

**Checked data.**

- Journeys: release `hcm-r1` with calendars `VN-2026-r1` and `VN-2027-r1`. The journey harness imports it with review files that it generates itself, not with a human review of the release.
- Live contracts and Postman: release `hcm-r9` with the same calendars.

**Boundaries.** The journeys use the scripted model provider, so no hosted model is called. The journey harness forwards forecast requests to Open-Meteo. No hosted environment was used.

## Automated Results

| Check                | Command                                                                                                                                          | Result                                                  |
| -------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------ | ------------------------------------------------------- |
| `api-contract-tests` | `go -C apps/backend test -tags integration,livecontract -count=1 -v ./tests/integration/stopfeedback/ -run '^TestLiveContracts$' -args -postman` | **PASS**: `node` subtest; its two files declare 9 tests |
| `postman-scenario`   | The `postman` subtest of the same command                                                                                                        | **PASS**: 31 requests, 102 assertions, 0 failed         |
| `e2e-journey-tests`  | `npm --prefix apps/web run e2e:journeys -- tests/e2e/journeys/stop-feedback/`                                                                    | **PASS**: 23 of 23 in 1.4 minutes                       |
| `web-format-check`   | `npm --prefix apps/web run format:check`                                                                                                         | **PASS**                                                |
| Backend integration  | `go -C apps/backend test -tags integration -count=1 ./tests/integration/stopfeedback/`                                                           | **PASS**                                                |
| `openapi-validate`   | `npm --prefix docs/contracts run openapi:validate`                                                                                               | **PASS**                                                |
| `openapi-lint`       | `npm --prefix docs/contracts run openapi:lint`                                                                                                   | **PASS**: 0 errors, 0 warnings                          |

The contract harness fails when a test is skipped, when a response does not match the OpenAPI document, or when a documented status of an operation was not observed.

### Not run for this record

The full web unit suite, the full mocked and journey end-to-end suites, the other backend PostgreSQL integration packages and CI, which starts once the ticket pull request exists.

## Journey Results

All rows passed. A fresh read is a new request or page load after the action.

| Journey                 | What it covers                                                        | Fresh-read assertions                                                                                        |
| ----------------------- | --------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------ |
| T05.1-AC-1              | Backdating control                                                    | Schedule and reports re-read after each move; another schedule and its reports unchanged                     |
| T05.1-AC-2              | Membership removal control                                            | Each member re-reads the group schedule                                                                      |
| T05.1-AC-3              | Report dialog and the four report pages                               | Report list re-read after the dialog                                                                         |
| T05.3-AC-1              | Creator reports on an individual Manual Mode schedule                 | Schedule page reloaded, My Stop Reports and administrator list hold one report, no run evidence              |
| T05.3-AC-2              | Non-participant member reports after the creator is suspended         | A fellow member's new session sees it; administrator list holds one                                          |
| T05.3-AC-3              | Outside member, business, administrator, suspended, signed out, draft | Administrator list still holds only the control report                                                       |
| T05.3-AC-4              | Four reasons on a past trip with no active release                    | List shows the accepted revision's date, times and place                                                     |
| T05.3-AC-5              | Stale revision after a shared update                                  | Only the earlier report after the refusal; revisions 2 and 1 after reporting again                           |
| T05.3-AC-6              | Duplicate, other reason, other member                                 | One report after the duplicate; three at the end                                                             |
| T05.3-AC-7              | Non-mutation                                                          | Place price and hours, schedule body and persisted revisions unchanged                                       |
| T05.4-AC-1              | My Stop Reports pages, order and reason filter                        | 20 then 24 cards newest first; no run provenance in the traveler reads                                       |
| T05.4-AC-2              | Member removed from the group                                         | Reloaded list drops the group's report; same not-found as an unknown schedule; the organizer still sees both |
| T05.4-AC-3              | Business account                                                      | Denied on both pages; the API answers 403 on both lists                                                      |
| T05.5-AC-1              | Agent run evidence after a shared update, filtered by mode and run    | Page matches the API row by row, and again after an API restart                                              |
| T05.5-AC-2              | Privacy of page, response and log                                     | No email, model instruction text or cap; the detail read is logged with its `runId`                          |
| T05.5-AC-3              | Malformed `runId` filter                                              | 400 naming `runId`, alert shown, no report                                                                   |
| T05.5-AC-4              | Manual Mode detail                                                    | API answers `originatingRunId: null`                                                                         |
| T05.5-AC-5              | Administrator pages denied                                            | 403 for reporter, fellow member, business and suspended administrator; 401 signed out                        |
| T05.6-AC-1 (`vi`, `en`) | axe WCAG 2.2 A and AA, Light and Dark                                 | No violation, including the duplicate and stale states                                                       |
| T05.6-AC-2 (`vi`, `en`) | Reflow, 200% text, target sizes, Tool Calls layout, queue Show more   | No sideways scroll, targets at least 44 px; the next administrator page is appended without repeats          |
| T05.6-AC-3              | Reporting by keyboard alone                                           | The list holds the new report                                                                                |

## NFR-004 Coverage

| NFR-004 asks for                     | Browser journey          | Postman CLI            |
| ------------------------------------ | ------------------------ | ---------------------- |
| Submission                           | Yes                      | Yes                    |
| Traveler lists, paginated, filtered  | Yes                      | Yes                    |
| Administrator list, filtered         | Yes                      | Yes                    |
| Administrator list, paginated        | Yes                      | Yes                    |
| Stale revision and duplicate refused | Yes                      | Yes                    |
| Invalid filter refused               | Yes (administrator only) | Yes                    |
| Unauthorized refused                 | Yes                      | Yes (401, 403 and 404) |
| Linked agent run evidence            | Yes                      | Yes                    |

The traveler pages offer no way to send an invalid filter, so the browser shows that refusal for the administrator only.

Six requests were added to the Postman scenario for NFR-004, beyond AC-T05.2-2 and AC-T05.2-3: a refused traveler reason and administrator mode, signed-out reads of both queues and two pages of the administrator list. Each failed on its own assertions while still a stub.

## Defects Found and Fixed During FEAT-011-T05

| Commit    | Defect                                                                          |
| --------- | ------------------------------------------------------------------------------- |
| `2aaa299` | Refused list queries did not name the invalid parameters                        |
| `ad50b97` | The contract of the report detail could not be satisfied with `runEvidence`     |
| `1c5f636` | The dialog lost keyboard focus after a duplicate, and scrolled sideways in `en` |
| `02b1925` | A UUID filter in a non-canonical form was refused as a bad `cursor`             |

## Manual Checks

### Setup

1. From `apps/backend/`, start the harness and leave it running: `go run ./cmd/journeyharness --web-origin http://127.0.0.1:4173 --log-file <a path outside the repository>`. It prints one JSON line with `apiUrl`, `controlUrl` and `googleClientId`.
2. From `apps/web/`, start the web app: `VITE_API_BASE_URL=<apiUrl> VITE_GOOGLE_CLIENT_ID=<googleClientId> npm run dev -- --host 127.0.0.1 --port 4173 --strictPort`.
3. From `apps/web/`, seed the data: `node tests/e2e/manual/stop-feedback-manual-setup.mjs <apiUrl> <controlUrl>`. It prints the page addresses, the Agent run ID and the path of a file with the three accounts and their password.
4. Open Microsoft Edge and turn VoiceOver on (Command+F5). Change language and theme with the header controls.

Linh (member) has a group schedule, on which Minh reported `closed`, more than 20 reports of their own, and an Agent Mode schedule with one report. Admin is the administrator.

**To get a duplicate:** open the same schedule in two tabs as Linh, open the dialog in the second tab, report that reason in the first, then submit in the second.

**To get a stale revision:** with Linh's dialog open, sign in as Minh in another browser, edit the group itinerary and save it, then submit in Linh's dialog. Do the duplicate first.

The plan named Safari. In a WebKit view, the engine Safari uses, sign-in succeeded and the next session renewal answered 401: the refresh cookie is `Secure` and this local stack is plain HTTP, so a page load signs the member out. The checks therefore ran in Microsoft Edge, which keeps the session, and the Safari application was not tried. Reloading again before a page has finished loading can sign a member out (seen during T05.6), so let each page finish.

### Keyboard Only

Mark each cell **Pass**, **Fail** or **Partial**.

| ID  | Check                                                                                                                          | `vi` | `en` | Notes |
| --- | ------------------------------------------------------------------------------------------------------------------------------ | ---- | ---- | ----- |
| K1  | Open the dialog from a stop, choose a reason, submit; focus returns to that stop's report button                               | Pass | Pass |       |
| K2  | `Escape` and Cancel close the dialog and return focus to the button                                                            | Pass | Pass |       |
| K3  | After a duplicate and after a stale error, focus is on the message and Tab stays usable                                        | Pass | Pass |       |
| K4  | Reload the latest schedule from the stale error; focus lands on a visible control or the page heading                          | Pass | Pass |       |
| K5  | A schedule's reports: both filters, Clear filters, My Stop Reports link                                                        | Pass | Pass |       |
| K6  | My Stop Reports: reason filter, Show more, links back to schedules                                                             | Pass | Pass |       |
| K7  | Administrator queue: reason and mode, schedule and run fields, Apply, Show more, open a report                                 | Pass | Pass |       |
| K8  | Report detail: back link, and the Tool Calls table is reachable and scrolls with the arrow keys when narrow enough to overflow | Pass | Pass |       |
| K9  | Focus is visible at every position on the five surfaces                                                                        | Pass | Pass |       |

### VoiceOver

| ID  | Announced correctly                                                                        | `vi` | `en` | Notes                |
| --- | ------------------------------------------------------------------------------------------ | ---- | ---- | -------------------- |
| V1  | The report dialog's name                                                                   | Pass | Pass |                      |
| V2  | The reason choices: name, description, selected state, and "Reported" on a disabled choice | Pass | Pass |                      |
| V3  | The submission status after a report is recorded                                           | Pass | Pass |                      |
| V4  | The stale-revision error (note whether it is read twice)                                   | Pass | Pass | Read twice; accepted |
| V5  | The duplicate error (note whether it is read twice)                                        | Pass | Pass | Read twice; accepted |
| V6  | The result count of the schedule's reports                                                 | Pass | Pass |                      |
| V7  | The result count of My Stop Reports, before and after Show more and the filter             | Pass | Pass |                      |
| V8  | The result count of the administrator queue                                                | Pass | Pass |                      |
| V9  | The queue filters: each name and its current value                                         | Pass | Pass |                      |
| V10 | The `Agent Run` badge                                                                      | Pass | Pass |                      |
| V11 | The run evidence sections: summary, blocked violations, repair rounds, Tool Calls          | Pass | Pass |                      |
| V12 | The Manual Mode notice that no run evidence applies                                        | Pass | Pass |                      |

The dialog's error message is both an alert and focused, which some screen readers read twice. VoiceOver did so in V4 and V5, and the maintainer accepted it.

### Exposure Boundary

- [x] No hosted environment serves the stop-feedback routes or controls without the separate release authorization NFR-004 requires. Confirmed by the maintainer on 2026-12-19; this record did not check any hosted environment itself.

## Sign-Off

- **Outcome:** Pass
- **Administrator List Paginated in the Browser (K7):** Pass
- **Verifier:** _Fullstack Maintainer_
- **Date:** 2026-12-19
