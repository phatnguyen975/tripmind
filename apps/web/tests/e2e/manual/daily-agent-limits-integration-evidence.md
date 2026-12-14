# Daily Agent Mode Usage Limits — Integration Evidence Record (FEAT-008-T06)

This record supports **FEAT-008-T06.5** under parent ticket [#721](https://github.com/phatnguyen975/tripmind/issues/721).

> **Confidentiality Rule:** Never record passwords, access tokens, refresh cookies, or credentials in this file. Use synthetic accounts only.

## Candidate

- **Branch:** `feat/FEAT-008-T06-daily-limits-integration`
- **Date:** 2026-12-15
- **Isolation Boundary:** Disposable PostgreSQL 18 (Testcontainers), isolated loopback Go API (`journeyharness` with controlled backend clock and scripted model provider), real FEAT-001 sessions with synthetic `admin`, `member`, and `business` accounts, and Chromium via Playwright.
- **Exposure Boundary:** Public exposure remains withheld under `FEAT-013` (`AGENT_MODE_ENABLED` / `VITE_AGENT_MODE` opt-in only).

## Verified Automated Checks

- **Controlled Backend Clock (`FEAT-008-T06.1`, #746):** `go -C apps/backend test -race ./cmd/journeyharness/... ./internal/bootstrap/...`, `go -C apps/backend vet -tags integration ./...`, `go -C apps/backend build ./...` — **PASS**.
- **Live OpenAPI Conformance (`FEAT-008-T06.3`, #748):** `go -C apps/backend test -tags integration,livecontract -count=1 -v ./tests/integration/planning/ -run "^TestLiveContractsAdminAgentUsageLimits$"` — **PASS**.
- **Postman CLI (`FEAT-008-T06.3`, #748, `TS-15`):** `node docs/contracts/tests/api/planning/daily-agent-limits.run.mjs` — **PASS** (16 requests, 27 assertions, 0 failed across all 5 FEAT-008 operations, `401`/`403`/`404`/`409`/`422`/`429`, and `Cache-Control: no-store`).
- **NFR-003 Browser Journeys (`FEAT-008-T06.2`, #747):** `npm --prefix apps/web run e2e:journeys -- tests/e2e/journeys/plans/daily-agent-limits.spec.ts` — **PASS** (3/3 journeys: admin limit change & history, creator exhaustion with reset time/Manual Mode & midnight recovery, shared group allowance, and member/business denials).
- **TS-08 Chromium Accessibility, Localization, Theme & Layout (`FEAT-008-T06.4`, #749):** `npm --prefix apps/web run e2e:journeys -- tests/e2e/journeys/plans/daily-agent-limits-a11y-and-layout.spec.ts` — **PASS** (2/2 tests: axe-core WCAG 2.2 AA, `vi`/`en`, `light`/`dark`, `320`–`1440` CSS px + `200%` text).
- **Web Unit, Typecheck, Lint & Build:** `npm --prefix apps/web run typecheck`, `lint`, `test` (162 files / 1,870 tests), and `build` — **PASS**.

## Manual Checks & Sign-Off (`FEAT-008-T06.5`, #750)

- **Manual Keyboard & Screen-Reader Checks:** **APPROVED** (admin limit form + pause confirmation, Agent Mode allowance display, exhausted/disabled rejection alert).
- **NFR-002 Telemetry & History Privacy Inspection:** **APPROVED** (no synthetic names, emails, or secrets in captured telemetry or persisted change history).
- **Responsible Verifier:** Fullstack Maintainer (`phatnguyen975`) — **APPROVED** on `2026-12-15`.
