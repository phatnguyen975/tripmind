# FEAT-008 — API Contract Notes

The [OpenAPI document](../../contracts/openapi.yaml) owns the browser contract. FEAT-008 adds the following operations and changes one existing operation. Behavior and acceptance stay in the [behavior spec](spec.md).

| Operation                                                                      | Contract                                                                                                    | Spec                  |
| ------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------- | --------------------- |
| `GET /admin/agent-usage-limits` — read both daily limits                       | [admin-agent-usage-limits.yaml](../../contracts/paths/planning/admin-agent-usage-limits.yaml)               | FR-001                |
| `PUT /admin/agent-usage-limits/{scope}` — change one limit with its revision   | [admin-agent-usage-limit.yaml](../../contracts/paths/planning/admin-agent-usage-limit.yaml)                 | FR-002                |
| `GET /admin/agent-usage-limit-changes` — paginated change history              | [admin-agent-usage-limit-changes.yaml](../../contracts/paths/planning/admin-agent-usage-limit-changes.yaml) | FR-003                |
| `GET /planning-sessions/{sessionId}/agent-allowance` — the session's allowance | [agent-allowance.yaml](../../contracts/paths/planning/agent-allowance.yaml)                                 | FR-007, FR-009        |
| `POST /planning-sessions/{sessionId}/agent-runs` — start (changed)             | [agent-runs.yaml](../../contracts/paths/planning/agent-runs.yaml)                                           | FR-004–FR-006, BR-006 |

## Interface Decisions

- **Session-scoped allowance read.** The owner comes from the session, so only its creator can read it, and a group session also requires current group membership. Any other requester receives `planning-session-not-found`. There is no account or group allowance endpoint.
- **Two problem types for a refused start.**
  - Exhausted allowance: `429 agent-daily-allowance-exhausted`, with `Retry-After` and `resetAt`.
  - Zero limit: `429 agent-daily-allowance-disabled`, with no `Retry-After`.

  Both carry `scope`, `dailyLimit`, `accountingDate` and `resetAt`. The [allowance problem](../../contracts/components/schemas/planning/agent-allowance-problem.yaml) defines them. The read's `status` uses the same `exhausted` and `disabled` distinction.

- **Revision-checked limit changes.** A changed value advances the revision and records history. The current value with the current revision returns `200` and records nothing. A stale revision returns `409 agent-usage-limit-revision-stale` with `currentLimit`. A retry after a lost response therefore receives `409`, and the client compares values.
- **Default marker.** `isDefault` stays true until an administrator change is recorded. `defaultLimit` and the nullable `lastChangedAt` let the settings view show both facts.

Each change record shows the administrator's account ID and display name, and never an email address. Quota telemetry for spec FR-008 is an operational event, not an HTTP interface.

## Compatibility

All new operations, schemas, the `Agent Usage Limits` tag and the planning-scoped `admin-forbidden` and `retry-after` components are additive. `startAgentRun` gains a `429` response and a documented order of checks. This is a consumer-visible error change, and the in-repo web client is its only consumer. Until it learns the two types, it shows its generic planning problem. The web client update must ship in the same delivery that enforces the allowance. The `200`, `202`, `409` and `503` responses are unchanged, apart from the `503` description now stating where each type is checked.

## Persistence Handoff

| API Requirement                   | Database Design Today and Data-Step Impact                                                                                                                                                                                                                                |
| --------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Limit `revision`, `lastChangedAt` | [`agent_quota_settings`](../../blueprint/database-design.md#agent_quota_settings) holds `scope` and `daily_limit` only. Add revision and last change time, seeded at revision 1 for the defaults, and bound `daily_limit` to 0–100.                                       |
| Change history                    | No table exists. Add an append-only change record with scope, previous and new values, resulting revision, administrator and time, written in the same transaction as the setting. Index it for newest-first scope pages with a stable `changeId` tie-break.              |
| Allowance read and `429` fields   | [`agent_daily_usage_counters`](../../blueprint/database-design.md#agent_daily_usage_counters) supplies `used` for the owner and local date. The absence of a counter means `used: 0`. `resetAt` and `accountingDate` derive from the backend clock in `Asia/Ho_Chi_Minh`. |
| Start charge                      | Use the existing [Run Admission](../../blueprint/database-design.md#run-admission) locks and `usage_counter_id`, as phased by [FEAT-006 D-01](../FEAT-006/data-impact.md#d-01-run-ownership-and-quota-sequencing).                                                        |

The first two rows change the shared database design. Approve them through the data step and the amendment route of the owning design.

## Conformance Handoff

| Behavior Acceptance           | Contract Boundary To Exercise                                                                                                                                              |
| ----------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| AC-001–AC-008                 | Admin read defaults, revision-checked `PUT` (`200`, unchanged `200`, `409`, `422`), history pages and `invalid-planning-query`, and `401`/`403` for every admin operation. |
| AC-009–AC-011, AC-016         | Allowance read per scope and owner. Non-creators and former group members get `404`. After a competing start, a stale read is followed by a `429` start.                   |
| AC-012–AC-013, AC-024, AC-027 | `429` fields and `Retry-After` at the Ho Chi Minh City boundary with a controlled clock. Same-run actions across midnight. A rejected key is admitted after the reset.     |
| AC-014–AC-015, AC-017–AC-021  | Start `202` and its charge, parallel starts against the remaining runs, `200` replay without a charge, and charges kept for every run outcome and supersession.            |
| AC-022–AC-023                 | Lower and higher limits apply on the same date. A zero limit gives `429 agent-daily-allowance-disabled` with no `Retry-After` and the read reports `status: disabled`.     |
| AC-025–AC-026, AC-028         | `429` precedes `503 agent-queue-unavailable`. A queue-full `503` uses no allowance. Per-run limits are unchanged.                                                          |

Contract tests belong under `docs/contracts/tests/contract/planning/` and API scenarios under `docs/contracts/tests/api/planning/`. Run both against an isolated backend, following the [contracts guide](../../contracts/README.md). None of these checks has run yet, because the operations are not implemented.
