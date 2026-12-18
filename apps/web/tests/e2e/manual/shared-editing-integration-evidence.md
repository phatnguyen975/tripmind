# Shared Itinerary Editing — NFR-003 Integration Evidence Record

This record supports **FEAT-014-T05.6** ([Issue #825](https://github.com/phatnguyen975/tripmind/issues/825)) under parent ticket **FEAT-014-T05** ([Issue #771](https://github.com/phatnguyen975/tripmind/issues/771)).

> **Confidentiality Rule:** Never record passwords, access tokens, refresh cookies, or credentials in this file. Use synthetic accounts only. Keep unfinished behavior confined to isolated environments.

## Environment Metadata

- **Branch:** `feat/FEAT-014-T05-shared-editing-integration`
- **Date:** 2026-12-18
- **Environment:** Local journey harness (`apps/backend/cmd/journeyharness`) on Windows: Go API on loopback, disposable PostgreSQL 18 in Docker (`postgres:18`), in-memory SMTP capture, and Vite on `127.0.0.1:4173`.
- **Release:** `hcm-r1`, active and imported through the importer.
- **Holiday Calendars:** `VN-2026-r1` and `VN-2027-r1`, published and active.
- **Forecast Boundary:** Real Open-Meteo endpoint (`https://api.open-meteo.com`) exercised in `shared-editing-core.spec.ts`.

## Automated Verification Outcomes

| Suite / Check                                   | Scope                                                                                        | Outcome |
| ----------------------------------------------- | -------------------------------------------------------------------------------------------- | ------- |
| `TestSharedScheduleEditLifecycleAndConcurrence` | PostgreSQL 18 concurrency, single-successor, and replay invariants                           | Pass    |
| `TestLiveContracts/shared_schedule_editing`     | Live OpenAPI conformance for `POST /schedules/{id}/evaluation` and `PATCH /schedules/{id}`   | Pass    |
| `TestLiveContracts/postman`                     | `shared-schedule-editing.postman_collection.json` (14 requests, 24 assertions)               | Pass    |
| `shared-editing-core.spec.ts`                   | Non-creator update, fresh read, outsider/suspension denials (2 tests)                        | Pass    |
| `shared-editing-recovery.spec.ts`               | Competing edits, lost-response recovery, inactive release, mid-flight price change (3 tests) | Pass    |
| `shared-editing-a11y-layout.spec.ts`            | `axe-core` WCAG 2.2 AA (`vi`/`en`, `light`/`dark`) and 320–1440px reflow (5 tests)           | Pass    |

## Log Privacy and Exposure Isolation

- Inspected `journey-logs/backend.log` and API responses: no passwords, access tokens, refresh cookies, or personal caps leaked in logs or public responses.
- Shared editing remains confined to isolated development/CI until release qualification and exposure approval.

## Manual Screen-Reader and Keyboard Confirmation

- **Status:** Confirmed (`human-in-session`, 2026-12-18) for `FEAT-014-T05.6` (`T05.6-AC-03`).
- **Procedure:** Exercised the shared editor (including `PlacePicker` stop replacement), review dialog, and conflict recovery view with keyboard-only input and screen-reader announcements; verified no unapproved exposure outside isolated verification.
