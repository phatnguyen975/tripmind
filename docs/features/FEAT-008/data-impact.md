# Data Impact

## Scope and Baseline

- **Change and Scope:** FEAT-008 adds daily Agent Mode allowances to PostgreSQL. This covers the two administrator-managed limits and their change history, a daily counter for each account or group, and a charge on each newly admitted run. Requirements come from the [behavior spec](spec.md) and the [API notes](api-contract.md). Consumers are run admission, the session allowance read, the administrator limit operations and recovery.
- **Baseline:** `origin/main` at `ffacb77`. Goose migrations `00001`–`00017` and the planning queries under `apps/backend/db/queries/planning/` describe the repository schema. [`00013_agent_run_storage.sql`](../../../apps/backend/db/migrations/00013_agent_run_storage.sql) creates `agent_runs` without `usage_counter_id`. No quota table exists. The [Database Design](../../blueprint/database-design.md#agent-admission-and-progress) describes the target quota model, and FEAT-006 [D-01](../FEAT-006/data-impact.md#d-01-run-ownership-and-quota-sequencing) left that model to FEAT-008.
- **Limits:** This analysis uses repository state only. It does not establish what any deployed environment has applied. It has not inspected query plans.

## Data Impact

| Requirement / Source                                                              | Operation and Data                                                                                                                                           | Disposition                                         |
| --------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------ | --------------------------------------------------- |
| [Spec BR-001, FR-001](spec.md#4-business-rules)                                   | Read both rows of `agent_quota_settings`, with the value, revision, last change time and default marker.                                                     | [D-01](#d-01-limit-settings-and-change-history)     |
| [Spec FR-002, BR-005, BR-007](spec.md#5-functional-requirements)                  | Revision-checked update of one setting row, and an append-only change row in the same transaction. An unchanged value writes nothing.                        | [D-01](#d-01-limit-settings-and-change-history)     |
| [Spec FR-003](spec.md#5-functional-requirements)                                  | Newest-first change history, optionally filtered by scope, with cursor pages. The administrator's display name comes from `accounts`.                        | [D-01](#d-01-limit-settings-and-change-history)     |
| [Spec BR-002–BR-004, FR-004](spec.md#4-business-rules)                            | Inside run admission, lock the setting, create or lock the owner's counter for the Ho Chi Minh City date, increment it and reference it from the new run.    | [D-02](#d-02-daily-counters-and-run-charge)         |
| [Spec FR-005, BR-006](spec.md#4-business-rules)                                   | Read the counter and setting under their locks, and reject before counting pending work. Nothing is written on rejection.                                    | [D-02](#d-02-daily-counters-and-run-charge)         |
| [Spec FR-006](spec.md#5-functional-requirements)                                  | Replay resolves through the existing `(actor_id, start_key)` key before any quota lock. Confirmation, recovery and run outcomes never update a counter.      | Supported as-is by the existing key and transitions |
| [Spec FR-007, FR-009](spec.md#5-functional-requirements), [read](api-contract.md) | Read the setting and the owner's counter for today without locks. A missing counter means `used` is 0. `resetAt` and the date derive from the backend clock. | [D-02](#d-02-daily-counters-and-run-charge)         |
| [Spec FR-008](spec.md#5-functional-requirements)                                  | Quota telemetry is exported through OpenTelemetry and is not stored in PostgreSQL.                                                                           | No persistence impact                               |

Counter growth is bounded by the number of owners active on each day. A counter is never decremented, because a charge is never refunded. Charges can therefore exceed a lowered limit, and `remaining` is clamped at zero when read. Accounts and travel groups have no delete path, so counter and history references stay valid.

## Model Changes and Rollout

### D-01 Limit Settings and Change History

- **Before and After:** No quota table exists today. Create `agent_quota_settings` with `daily_limit` bounded to 0–100, a positive `revision` and `last_changed_at`, which is null exactly at revision 1. Seed the rows `individual` at 5 and `group` at 10, both at revision 1. Create the append-only `agent_quota_setting_changes` table with the scope, previous and new values, the resulting revision unique per scope, the administrator and the change time. Index it by `(changed_at DESC, id DESC)` and `(scope, changed_at DESC, id DESC)`. The table follows the [`account_status_actions`](../../../apps/backend/db/migrations/00011_account_status_actions.sql) precedent.
- **Consumers and Compatibility:** Only the new administrator operations write these tables. Admission and the allowance read only read the settings. The previous application version does not read them.
- **Owner and Prerequisites:** FEAT-008 owns both tables. They depend on the existing `accounts` table.
- **Rollout and Recovery:** These tables are created in the same migration as D-02. Down migration is safe only while there are no change rows and no counters. Otherwise refuse it and recover forward, as `00013` does.
- **Decision and Integration:** Proposed. The amended [shared design](../../blueprint/database-design.md#agent_quota_settings) is part of this candidate.

### D-02 Daily Counters and Run Charge

- **Before and After:** Create `agent_daily_usage_counters` as the [shared design](../../blueprint/database-design.md#agent_daily_usage_counters) defines it. Each counter has exactly one owner, plus partial unique keys on `(account_id, local_date)` and `(group_id, local_date)`. Add a nullable `agent_runs.usage_counter_id` that references the counter.
  - The admission transaction follows the existing order. After the session lock, it locks the scope's setting `FOR SHARE` and creates the owner's counter for the date if absent. It then locks the counter, evaluates the allowance before counting pending work, and increments `admitted_count` while it inserts the run with the counter reference.
  - The owner comes from the actor, or from the immutable group of the session. The date is the admission time in `Asia/Ho_Chi_Minh`.
  - An administrator change takes `FOR UPDATE` on its setting row, so every start uses the limit that was committed before its decision.
- **Consumers and Compatibility:**
  - Existing runs keep a null reference and stay uncharged. The previous application version inserts runs without a counter.
  - The reference is not enforced by a constraint for new rows, because the [rollback rule](../../blueprint/database-design.md#retention-and-recovery) requires the previous version to keep running. Runs that the previous version admits during a rollback stay uncharged.
  - The current version must charge every admission. Integration tests check that the counter belongs to the actor or the session's group.
  - Replay, confirmation, claims and cancellation queries do not change.
- **Owner and Prerequisites:** FEAT-008 owns the counters and the reference. Both depend on the run storage from FEAT-006 `00013`, which is merged. No open pull request or remote branch changes migrations or the quota sections. The only other remote branch edits an unrelated password-recovery section of the shared design.
- **Rollout and Recovery:**
  1. Apply one migration that adds D-01 and D-02 together. Use the next free Goose version at implementation time, after rebasing on the integration baseline.
  2. Deploy the application that enforces the allowance, together with the web client's handling of `429`, as the [API notes](api-contract.md#compatibility) require.
  3. Do not backfill. Earlier runs stay uncharged.

  Rolling the application back leaves the schema compatible. Rolling the schema back is safe only before any counter exists. After that, recover forward. A restore must keep counters together with their runs so that a replay keeps its original charge.

- **Decision and Integration:** Proposed. The amendment to the shared design's run constraint is part of this candidate. It replaces the database-enforced counter requirement with an application check, so that rollback stays compatible.

## Verification and Open Decisions

- **Checks and Evidence:** These checks are planned for implementation. None has run yet.
  - **Clean initialization:** apply all migrations to empty disposable PostgreSQL 18. The two settings exist at 5 and 10, revision 1, with a null `last_changed_at`.
  - **Upgrade:** upgrade a populated FEAT-006 database with queued, awaiting-confirmation and terminal runs. Existing runs keep a null counter, still progress, and their replays return the original run without a charge.
  - **Constraint rejection:** the database rejects a limit outside 0–100, a non-positive revision, a counter with zero or two owners, duplicate owner-date counters, a duplicate change revision, and a change whose previous and new values are equal.
  - **Concurrent admission:** at least five parallel starts against one remaining run for the same owner, and against the last group run from two members. Exactly the remaining number commit, each with one counter increment and reference. The rest leave no run and an unbound key.
  - **Competing limit change:** a start racing an administrator change uses one committed limit. Two stale changes against the same revision commit at most once, with one change row.
  - **Day boundary:** with a controlled clock, starts at 16:59:59.999Z and 17:00:00Z use different counters. A replay and a confirmation after midnight write no counter.
  - **Rollback:** the previous application version runs against the migrated schema. Down migration refuses once a counter or change row exists.
  - **Restore:** an isolated restore recovers the counters with their runs, as the shared [recovery check](../../blueprint/database-design.md#retention-and-recovery) requires.
- **Open Decisions:** None. Approving this candidate also approves the shared design amendment for D-01 and D-02.
