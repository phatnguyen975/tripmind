# FEAT-010 Account Administration — Manual and Release Sign-Off Record

## Final Sign-Off

- **Status:** Pass
- **Feature:** `FEAT-010` (marked `DONE`)
- **Verified revision:** `f99eeea` on `feat/FEAT-010-T05-account-admin-integration`
- **Verified on:** 2026-12-09
- **Verified by:** `phatnguyen975` (owner and responsible verifier)
- **Environment:** Authorized isolated candidate with the Go HTTP API, React + Vite web application, disposable PostgreSQL 18.7, and Chromium 159.0.8154.6 driven by Playwright 1.65.1.
- **Outcome:** All `FEAT-010-T05` acceptance criteria were confirmed. The automated journeys, live-contract scenarios and Postman scenarios passed, and the manual keyboard, screen-reader and release-candidate checks passed.
- **UI review:** At rest the account search field and reason textarea keep their border. On focus the border is removed and replaced by a 1px focus ring. The search field's native clear control shows a pointer cursor.

## Automated Verification Summary

- **Ticket:** `FEAT-010-T05` (#443)
- **Branch:** `feat/FEAT-010-T05-account-admin-integration`
- **Environment:** Local workspace with Docker Desktop (PostgreSQL 18 via Testcontainers), Go HTTP API, React + Vite, and Chromium (`@playwright/test` + `@axe-core/playwright`).

Outcomes below were confirmed by the responsible verifier on 2026-12-09 against revision `f99eeea`.

| Suite / Scenario                                        | Scope                                                                                                                                       | Outcome                     | Covered ACs                                                            |
| ------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------- | ---------------------------------------------------------------------- |
| `go test ./cmd/journeyharness`                          | SMTP capture (`messageCount`, `lastBody`), Google stub, log buffer                                                                          | Passed                      | AC-007, AC-008, AC-009, AC-010, AC-012                                 |
| `TestLiveContracts` (`account-administration.test.mjs`) | List, search, filters, cursor, inspect, `400`/`401`/`403`/`404`/`422`, `Cache-Control: no-store`                                            | Passed (8/8 contract tests) | AC-001, AC-002, AC-003, AC-005, AC-006, AC-011, AC-015                 |
| `TestAccountAdministrationLiveMutations`                | Suspend/reactivate member & pending business, token/refresh/sign-in rejection, email failure, `409` concurrency, member-only cap protection | Passed                      | AC-007, AC-008, AC-009, AC-010, AC-012, AC-013, AC-014, AC-015         |
| `account-admin-reads.spec.ts`                           | Browser search, filters, detail view, `admin` exclusion, signed-out/non-admin denials                                                       | Passed                      | AC-001, AC-002, AC-003, AC-005, AC-006, AC-015                         |
| `account-admin-mutations.spec.ts`                       | Browser suspend/reactivate, session rejection, email capture, delivery failure                                                              | Passed                      | AC-007, AC-008, AC-009, AC-010, AC-011, AC-012, AC-013, AC-014, AC-015 |
| `account-admin-confidentiality.spec.ts`                 | Page, email, and backend log redaction scan                                                                                                 | Passed                      | AC-003, AC-007, AC-012, AC-015                                         |
| `account-admin-a11y-layout.spec.ts`                     | WCAG 2.2 AA (`axe`), `320`–`1440` CSS px reflow, dialog focus/Escape                                                                        | Passed                      | AC-004                                                                 |
| `account-administration.postman_collection.json`        | Postman scenario for list, invalid query, inspect                                                                                           | Passed                      | AC-001, AC-002, AC-003                                                 |

## Known Limitations

- **Protected Progress Streams (`AC-007`):** The repository does not yet implement an SSE or protected progress stream endpoint (`text/event-stream`). Immediate rejection on suspension is verified at the access-token, refresh-grant, and sign-in boundaries. Active stream rejection must be re-verified when a protected stream ships.

## Part 1 — Engineering Manual Checks (Keyboard & Screen Reader)

1. Open `/admin/accounts` in Vietnamese (`vi`) and English (`en`), Light and Dark themes.
2. Verify keyboard-only navigation (`Tab`, `Shift+Tab`, `Enter`, `Escape`) across the filter bar, table/cards, **Show more**, and the Suspend/Reactivate confirmation dialogs.
3. Verify screen reader announcements for status chips, validation errors (`aria-invalid` / `aria-describedby`), and delivery failure alerts (`role="alert"`).

**Result (2026-12-09):** Pass, confirmed by `phatnguyen975` in Vietnamese and English, in Light and Dark themes.

## Part 2 — Operations Release-Candidate Checklist (`FEAT-010-T05.9`)

- [x] Deploy the release candidate to the authorized isolated environment with `FEAT-010` routes and APIs confined from public exposure.
- [x] Verify administrator search, filtering, detail inspection, suspension (confirming immediate rejection of an existing member/business session and retention of account data and personal caps), and reactivation through the browser, Go API, and PostgreSQL using synthetic accounts.
- [x] Verify real external suspension and reactivation email delivery to synthetic recipients with the reason and `deliveryState: "sent"` in `statusHistory`.
- [x] Confirm `Cache-Control: no-store` on all protected Account Administration responses through any proxy or CDN.
- [x] Confirm deployed logs and traces contain no private `interest_tags`, personal caps, password hashes, provider subjects, or tokens.
- [x] Record the deployed revision, environment, outcomes, and exposure-boundary confirmation here and on `#443`.

## Release Record (Part 2)

- **Verified Revision:** `f99eeea` on `feat/FEAT-010-T05-account-admin-integration`
- **Environment:** Authorized isolated candidate used by the responsible verifier, with the Go HTTP API, React + Vite web application, disposable PostgreSQL 18.7, and Chromium 159.0.8154.6 driven by Playwright 1.65.1.
- **Real Services Used:** Go HTTP API, PostgreSQL 18, configured email delivery, and synthetic member, business and administrator accounts.
- **Exposure Boundary:** `FEAT-010` routes, the Account administration header link and all four Account Administration API operations remain confined to isolated or authorized environments pending separate release authorization.
- **Outcome:** Pass, confirmed 2026-12-09 by `phatnguyen975`.
