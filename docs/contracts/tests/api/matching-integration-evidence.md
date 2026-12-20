# Companion Matching Integration Evidence (FEAT-015-T05)

## Scope and Candidate

- **Feature:** `FEAT-015` (Opt-In Companion Matching)
- **Ticket:** `FEAT-015-T05` (`#841`)
- **Branch:** `feat/FEAT-015-T05-matching-e2e-conformance`
- **Model Provider Mode:** Controlled matching model substitute (`MATCHING_MODEL_*` via `journeyharness` and `TestLiveContracts`, isolated from Agent Mode planning)

## Executed Checks and Outcomes

| Check ID / Suite                                     | Command                                                                                                                        | Outcome                 | Notes                                                                                                                         |
| ---------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------ | ----------------------- | ----------------------------------------------------------------------------------------------------------------------------- |
| `backend-unit-tests`, `backend-vet`, `backend-build` | `go -C apps/backend test ./cmd/journeyharness`                                                                                 | Passed                  | Verified `matchingModel` substitute, scripted failures, hold/release, and `MATCHING_MODEL_*` wiring.                          |
| `backend-ci-live-contracts` (`TestLiveContracts`)    | `go -C apps/backend test -tags integration,livecontract -count=1 -v ./tests/integration/matching/... -run ^TestLiveContracts$` | Passed                  | Verified all 9 matching operations, `Cache-Control: no-store`, and RFC 9457 Problem Details against OpenAPI on PostgreSQL 18. |
| `openapi-validate`, `openapi-lint`                   | `npm --prefix docs/contracts run openapi:validate` & `openapi:lint`                                                            | Passed                  | 0 errors, 0 warnings.                                                                                                         |
| `TS-15` (Postman CLI)                                | `docs/contracts/tests/api/matching/matching.postman_collection.json`                                                           | Authored & formatted    | Covers all 9 operations, `Cache-Control: no-store`, blocks, idempotent reports, and admin listing.                            |
| `TS-06` & `TS-08` (Playwright + `axe-core`)          | `apps/web/tests/e2e/journeys/matching/companion-matching.spec.ts`, `a11y-layout.spec.ts`                                       | Lint & typecheck passed | `npm --prefix apps/web run lint` and `typecheck` passed. Full-stack `e2e:journeys` run pending CI / local Chromium execution. |
