# FEAT-010 Account Administration — Manual and Release Sign-Off Record

## Automated Verification Summary

- **Ticket:** `FEAT-010-T05` (#443)
- **Branch:** `feat/FEAT-010-T05-account-admin-integration`
- **Environment:** Local workspace with Docker Desktop (PostgreSQL 18 via Testcontainers), Go HTTP API, React + Vite, and Chromium (`@playwright/test` + `@axe-core/playwright`).

| Suite / Scenario                                        | Scope                                                                                                                                       | Outcome                       | Covered ACs                                                            |
| ------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------- | ---------------------------------------------------------------------- |
| `go test ./cmd/journeyharness`                          | SMTP capture (`messageCount`, `lastBody`), Google stub, log buffer                                                                          | Passed                        | AC-007, AC-008, AC-009, AC-010, AC-012                                 |
| `TestLiveContracts` (`account-administration.test.mjs`) | List, search, filters, cursor, inspect, `400`/`401`/`403`/`404`/`422`, `Cache-Control: no-store`                                            | Passed (8/8 contract tests)   | AC-001, AC-002, AC-003, AC-005, AC-006, AC-011, AC-015                 |
| `TestAccountAdministrationLiveMutations`                | Suspend/reactivate member & pending business, token/refresh/sign-in rejection, email failure, `409` concurrency, member-only cap protection | Passed                        | AC-007, AC-008, AC-009, AC-010, AC-012, AC-013, AC-014, AC-015         |
| `account-admin-reads.spec.ts`                           | Browser search, filters, detail view, `admin` exclusion, signed-out/non-admin denials                                                       | Authored & typechecked/linted | AC-001, AC-002, AC-003, AC-005, AC-006, AC-015                         |
| `account-admin-mutations.spec.ts`                       | Browser suspend/reactivate, session rejection, email capture, delivery failure                                                              | Authored & typechecked/linted | AC-007, AC-008, AC-009, AC-010, AC-011, AC-012, AC-013, AC-014, AC-015 |
| `account-admin-confidentiality.spec.ts`                 | Page, email, and backend log redaction scan                                                                                                 | Authored & typechecked/linted | AC-003, AC-007, AC-012, AC-015                                         |
| `account-admin-a11y-layout.spec.ts`                     | WCAG 2.2 AA (`axe`), `320`–`1440` CSS px reflow, dialog focus/Escape                                                                        | Authored & typechecked/linted | AC-004                                                                 |
| `account-administration.postman_collection.json`        | Postman scenario for list, invalid query, inspect                                                                                           | Authored                      | AC-001, AC-002, AC-003                                                 |

## Known Limitations

- **Protected Progress Streams (`AC-007`):** The repository does not yet implement an SSE or protected progress stream endpoint (`text/event-stream`). Immediate rejection on suspension is verified at the access-token, refresh-grant, and sign-in boundaries. Active stream rejection must be re-verified when a protected stream ships.

## Part 1 — Engineering Manual Checks (Keyboard & Screen Reader)

1. Open `/admin/accounts` in Vietnamese (`vi`) and English (`en`), Light and Dark themes.
2. Verify keyboard-only navigation (`Tab`, `Shift+Tab`, `Enter`, `Escape`) across the filter bar, table/cards, **Show more**, and the Suspend/Reactivate confirmation dialogs.
3. Verify screen reader announcements for status chips, validation errors (`aria-invalid` / `aria-describedby`), and delivery failure alerts (`role="alert"`).

## Part 2 — Operations Release-Candidate Checklist (`FEAT-010-T05.9`)

- [ ] Deploy the release candidate to the authorized isolated environment with `FEAT-010` routes and APIs confined from public exposure.
- [ ] Verify administrator search, filtering, detail inspection, suspension (confirming immediate rejection of an existing member/business session and retention of account data and personal caps), and reactivation through the browser, Go API, and PostgreSQL using synthetic accounts.
- [ ] Verify real external suspension and reactivation email delivery to synthetic recipients with the reason and `deliveryState: "sent"` in `statusHistory`.
- [ ] Confirm `Cache-Control: no-store` on all protected Account Administration responses through any proxy or CDN.
- [ ] Confirm deployed logs and traces contain no private `interest_tags`, personal caps, password hashes, provider subjects, or tokens.
- [ ] Record the deployed revision, environment, outcomes, and exposure-boundary confirmation here and on `#443`.
