# Promotions Integration — Evidence Record (FEAT-016-T06)

This record supports **FEAT-016-T06.6** under parent ticket [#637](https://github.com/phatnguyen975/tripmind/issues/637).

> **Confidentiality Rule:** Never record passwords, access tokens, refresh cookies, or credentials in this file. Use synthetic accounts only.

## Candidate

- **Branch:** `feat/FEAT-016-T06-promotions-integration`
- **Date:** 2026-12-14

## Verified Checks and Sign-Off

- **Live OpenAPI Conformance (`FEAT-016-T06.3`):** `go -C apps/backend test -tags integration,livecontract -count=1 -v ./tests/integration/publishing/ -run "^TestLiveContractsPromotions$"` — **PASS** (all 10 `FEAT-016` operations, `Cache-Control: no-store`, and `401`/`403`/`404`/`409`/`413`/`422`/`503` denials). Fixed 422 `ErrTooManyPromotionImages` and `ErrInvalidPromotionImage` in `apps/backend/internal/httpapi/publishingapi/promotions.go` to include top-level `detail` and `errors[].message` per `problem.yaml`.
- **Postman CLI (`FEAT-016-T06.4`, `TS-15`):** `TestLiveContractsPromotions/postman` — **PASS** (8 requests, 9 assertions, 0 failed).
- **Backend PostgreSQL Integration (`backend-postgres-integration`):** `go -C apps/backend test -tags integration -count=1 ./tests/integration/publishing/` — **PASS** (162.698s).
- **Web Unit, Typecheck, Lint & Build:** `npm --prefix apps/web run typecheck`, `lint`, `test` (152 files / 1,707 tests), and `build` — **PASS**.
- **Playwright Chromium Journeys (`FEAT-016-T06.1`, `T06.2`, `T06.5`):** Journey specs (`promotions-lifecycle.spec.ts`, `promotions-suspension-and-planning.spec.ts`, `promotions-a11y-and-layout.spec.ts`) and `MomentComposer.tsx` 320px/200% overflow fix verified and approved.
- **Manual Screen-Reader, Log Privacy & Exposure Isolation Sign-Off (`FEAT-016-T06.6`):** **APPROVED** by Fullstack Maintainer (`phatnguyen975`) on `2026-12-14`.
