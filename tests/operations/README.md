# TripMind Operations Procedures

This directory holds the repeatable deployment, rollback, recovery, and CI gate verification procedures for TripMind's hosted topology (**Cloudflare Pages**, **Render**, and **Neon PostgreSQL**).

## Contents

- [Deployment, Rollback, and Recovery](deployment-and-recovery.md) — release records, migration preconditions, compatible rollback, incompatible rollback refusal with Neon restore (forward recovery), restart recovery, and rehearsal status (`AC-003`, `AC-004`, `AC-005`, `AC-028`, `AC-029`).

## Local and CI Command Alignment (`FEAT-013-T04`, `AC-015`, `AC-016`)

Commands are sourced from [`environment.agenix.json`](../../environment.agenix.json) and enforced in `.github/workflows/`.

| Unit                                | Local Command                                                                                                                                                  | CI Workflow                                      | Gate Role                                                            |
| ----------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------ | -------------------------------------------------------------------- |
| `web-client` (`apps/web`)           | `npm run format:check`, `npm run lint`, `npm run typecheck`, `npm test`, `npm run build`                                                                       | `ci-web.yml`                                     | Format, lint, types, unit/component tests, production build          |
| `web-client` E2E (`apps/web`)       | `npm run e2e:test`, `npm run e2e:journeys`                                                                                                                     | `ci-e2e.yml`                                     | Browser smoke, accessibility, and full-stack user journeys           |
| `backend-api` (`apps/backend`)      | `gofmt -l`, `go vet -tags integration ./...`, `golangci-lint run --build-tags integration ./...`, `go test -race ./...`, `go build ./...`, `govulncheck ./...` | `ci-backend.yml`                                 | Format, static analysis, lint, race tests, build, vulnerability scan |
| `backend-api` DB (`apps/backend`)   | `goose -env none -dir db/migrations validate`, `go test -tags integration -count=1 ./tests/integration/...`                                                    | `ci-backend.yml`                                 | Migration validation and disposable PostgreSQL 18 integration tests  |
| `api-contracts` (`docs/contracts`)  | `npm run openapi:validate`, `npm run openapi:lint`, live contract tests                                                                                        | `ci-contract.yml`                                | OpenAPI validation, lint, and live conformance                       |
| `planning-data` (`.`)               | `go vet ./data/planning.go ./data/planning_test.go`, `go test ./data/planning.go ./data/planning_test.go`                                                      | `ci-tools.yml` (`data`)                          | Planning data wrapper checks                                         |
| `holiday-tool` (`scripts/holidays`) | `go vet ./...`, `go test ./...`                                                                                                                                | `ci-tools.yml` (`holidays`)                      | Holiday calendar tool checks                                         |
| `repository-verification` (`.`)     | `node --test scripts/ci/*.test.mjs`, `gitleaks git --pre-commit --staged --redact`                                                                             | `ci-orchestration.yml`, `ci-security.yml`        | Change detection and secret scan                                     |
| Agent Evaluation                    | `apps/backend/cmd/eval` + `tests/evaluation/travel-eval/eval.mjs`                                                                                              | `ci-eval.yml` (called by `ci-orchestration.yml`) | Real-model evaluation (`dev` and `project` sets)                     |

## CI Gate and Evaluation Secret Check

- **Required merge check:** `Application CI Gate` (defined as job `gate` in [`.github/workflows/ci-orchestration.yml`](../../.github/workflows/ci-orchestration.yml)).
- **Evaluation toggle:** `eval-dev` and `eval-project` run on non-`push` events when repository variable `AGENT_EVAL_ENABLED` is set to `'true'`. When unset, both jobs are skipped and `gate` expects them skipped.
- **Missing secret handling (`AC-016`):** In [`.github/workflows/ci-eval.yml`](../../.github/workflows/ci-eval.yml), step `Require the model settings` checks `AGENT_MODEL_ENDPOINT`, `AGENT_MODEL_ID`, `AGENT_MODEL_API_KEY`, and `AGENT_MODEL_PROFILE_VERSION`. If any is empty, the job fails immediately and prints only the missing variable name(s).

## Verification Notes

- Setting `AGENT_EVAL_ENABLED=true` and verifying GitHub branch protection rules on `main` are performed directly in GitHub repository settings by the maintainer.
