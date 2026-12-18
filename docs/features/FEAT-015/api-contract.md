# FEAT-015 — API Contract Notes

The [OpenAPI document](../../contracts/openapi.yaml) owns the HTTP wire contract. FEAT-015 adds nine operations across six paths under the `Companion Matching` tag. Behavior and acceptance remain in the [behavior specification](spec.md).

| Operation                                                                           | Contract                                                                              | Spec                                         |
| ----------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------- | -------------------------------------------- |
| `GET /matching/consent` — read own consent and interest readiness                   | [consent.yaml](../../contracts/paths/matching/consent.yaml)                           | FR-001, FR-010, BR-001, BR-009               |
| `PUT /matching/consent` — idempotent opt-in                                         | [consent.yaml](../../contracts/paths/matching/consent.yaml)                           | FR-001, FR-010, BR-001, BR-009               |
| `DELETE /matching/consent` — idempotent opt-out                                     | [consent.yaml](../../contracts/paths/matching/consent.yaml)                           | FR-001, FR-010, BR-001, BR-009               |
| `GET /matching/candidates` — paginated eligible candidates with on-demand AI scores | [candidates.yaml](../../contracts/paths/matching/candidates.yaml)                     | FR-002–FR-006, FR-010, BR-002–BR-006, BR-009 |
| `GET /matching/blocks` — list own outgoing blocks                                   | [blocks.yaml](../../contracts/paths/matching/blocks.yaml)                             | FR-007, FR-010, BR-007, BR-009               |
| `PUT /matching/blocks/{memberId}` — idempotent block                                | [block.yaml](../../contracts/paths/matching/block.yaml)                               | FR-007, FR-010, BR-007, BR-009               |
| `DELETE /matching/blocks/{memberId}` — idempotent unblock                           | [block.yaml](../../contracts/paths/matching/block.yaml)                               | FR-007, FR-010, BR-007, BR-009               |
| `POST /matching/reports` — submit immutable member report (`Idempotency-Key`)       | [reports.yaml](../../contracts/paths/matching/reports.yaml)                           | FR-008, FR-010, BR-008, BR-009               |
| `GET /admin/member-reports` — read-only administrator list of member reports        | [admin-member-reports.yaml](../../contracts/paths/matching/admin-member-reports.yaml) | FR-009, FR-010, BR-008, BR-009               |

## Interface Decisions

- **Frontend-Ready Consent Projection:** `GET`, `PUT`, and `DELETE /matching/consent` all return `200` with `MatchingConsent` (`optedIn`, `optedInAt`, `hasInterests`). Including `hasInterests` lets the web client render the interest-tag prompt or gate `GET /matching/candidates` without an extra `GET /accounts/me/interests` request, and returning the updated projection on `PUT`/`DELETE` allows direct cache updates.
- **Precondition vs Input Error Separation:** Missing consent (`matching-consent-required`) and missing interest tags (`matching-interests-required`) return `409 Conflict` so the web client can render targeted state recovery prompts without confusing them with `422 invalid-input` form errors.
- **Target Non-Disclosure and Idempotent Unblock:** On `PUT /matching/blocks/{memberId}` and `POST /matching/reports`, unknown accounts and non-`member` accounts both return `404 member-not-found` (`BR-009`), while self-targeting returns `422 invalid-input`. On `DELETE /matching/blocks/{memberId}`, any valid non-blocked UUID (including unknown or non-member UUIDs) returns `204 No Content`, preserving idempotency and non-disclosure.
- **Internal Model Boundary (Not a Public HTTP Surface):** On-demand scoring in `GET /matching/candidates` invokes the hosted Gemini OpenAI-compatible Chat Completions endpoint ([ADR 0012](../../blueprint/decisions/0012-hosted-model-api.md)) through a matching-owned port using matching's own provider credential, quota, spending cap, prompt, strict JSON score schema (`0`–`100` integer per request-local label, no free text), and in-flight concurrency limit (`BR-004`, `BR-006`). It never shares `Planning Executor`, the seven planning tools, `agent_runs`, or Agent Mode daily quotas (`FR-23`).

## Compatibility

All nine `Companion Matching` operations, schemas, parameters, responses, and the `Companion Matching` tag are strictly additive. No existing endpoint, schema, status code, or error type changes.

## Persistence Handoff

| API Requirement                                             | Database Baseline Today and Data-Step Impact                                                                                                                                                                                                                              |
| ----------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Consent read and idempotent opt-in / opt-out                | `accounts.matching_opted_in_at` already exists from `00002_account_sessions.sql` with the member-only check constraint. Assess an eligible-candidate index on `(matching_opted_in_at DESC, id)` in `agx-spec FEAT-015 data`.                                              |
| Directed blocks, bidirectional exclusion, and own-list read | [`member_blocks`](../../blueprint/database-design.md#member_blocks) is defined in Database Design but has no migration yet. Add table and own-list ordering path `(blocker_id, blocked_at DESC, blocked_id)` in `agx-spec FEAT-015 data`.                                 |
| Immutable reports, `Idempotency-Key` replay, and admin list | [`member_reports`](../../blueprint/database-design.md#member_reports) is defined in Database Design without replay columns yet. Add `create_key`, `create_digest`, unique `(reporter_id, create_key)`, and newest-first admin filter indexes in `agx-spec FEAT-015 data`. |

## Conformance Handoff

| Behavior Acceptance | Contract Boundary to Exercise                                                                                                                                                                                                                                             |
| ------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `AC-001`–`AC-004`   | `GET`/`PUT`/`DELETE /matching/consent` `200`, `401`, `403`, `409 matching-interests-required`; idempotent opt-in preserving `optedInAt`; consent retention across interest removal and suspension.                                                                        |
| `AC-005`–`AC-010`   | `GET /matching/candidates` `200` newest-opt-in ordering, `limit` `1`–`10` pagination, `400 invalid-matching-query`, `409 matching-consent-required` and `matching-interests-required` before model calls, strict candidate projection, and fresh non-stored scores.       |
| `AC-011`–`AC-015`   | Fake-model verification of labeled interest-only payloads, `503 matching-unavailable` on invalid output/timeout/quota/cap/concurrency, post-model recheck omitting newly ineligible candidates without backfill, and withholding scores on requester loss of eligibility. |
| `AC-016`–`AC-017`   | Concurrent matching failure and concurrency-limit saturation leaving Agent Mode runs, daily allowances, and Manual Mode unaffected.                                                                                                                                       |
| `AC-018`–`AC-022`   | `GET /matching/blocks`, `PUT`/`DELETE /matching/blocks/{memberId}` `201`/`200`/`204`, bidirectional exclusion, privacy, persistence across opt-out/opt-in, `422` self-block, and indistinguishable `404 member-not-found` for unknown and non-member targets.             |
| `AC-023`–`AC-025`   | `POST /matching/reports` `201`, `200` replay (including concurrent), `409 idempotency-key-reused`, `409 matching-consent-required`, `400`/`415`/`422` validation errors, indistinguishable `404 member-not-found`, and no side effects on reported member.                |
| `AC-026`–`AC-029`   | `GET /admin/member-reports` `200` newest-first pagination, `reporterId`/`reportedMemberId` filters, `400 invalid-member-report-query`, exclusion of email/interests, `401`/`403` role/status denials across all operations, and `Cache-Control: no-store` everywhere.     |

Contract tests belong under `docs/contracts/tests/contract/matching/` and Postman API scenarios under `docs/contracts/tests/api/matching/`, run against an isolated backend per [docs/contracts/README.md](../../contracts/README.md). None of these live checks has run yet because the endpoints are not implemented.
