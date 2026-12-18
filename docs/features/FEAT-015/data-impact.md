# Data Impact: Opt-In Companion Matching

> **Status:** Approved  
> **Baseline:** `eab43864292951261861497cd3a55ec1af14ead0`  
> **Last Updated:** 2026-12-19

## 1. Scope and Baseline

- **Change and Scope:** Companion Matching (`matching`) owns consent transitions on `accounts.matching_opted_in_at` (via an authorized `accounts` operation/projection), directed `member_blocks`, immutable `member_reports` with idempotency replay keys, and read-only eligibility queries in PostgreSQL. Match Scores are transient, computed on demand through the Model Adapter, and never persisted (`BR-003`). Accounts (`accounts`) retains ownership of `role`, `status`, `display_name`, `avatar_url`, and `interest_tags`. Itinerary Planning tables (`planning_sessions`, `agent_runs`, `agent_run_events`, `agent_daily_usage_counters`, `schedules`) remain completely untouched (`BR-006`). Governed by [spec.md](spec.md) and [api-contract.md](api-contract.md).
- **Baseline:** Refreshed `origin/main` at `eab43864292951261861497cd3a55ec1af14ead0`. Repository schema is established by [migration 00002](../../../apps/backend/db/migrations/00002_account_sessions.sql) (`accounts` with `interest_tags`, `matching_opted_in_at`, and `accounts_member_profile` check constraint) through latest [migration 00019](../../../apps/backend/db/migrations/00019_stop_reports.sql). The [Database Design](../../blueprint/database-design.md#matching-eligibility-and-reports) already defines `member_blocks` and `member_reports`, but neither table nor a `matching` sqlc package exists yet in the repository.
- **Parallel Work and Limits:** No competing `member_blocks`, `member_reports`, or `matching_opted_in_at` migrations exist on `origin/main`. FEAT-001 (`accounts` and `interest_tags`) and FEAT-010 (account suspension/reactivation) are merged on `main`. This assessment reflects repository migrations, [sqlc.yaml](../../../apps/backend/sqlc.yaml), and blueprint definitions; hosted database state, runtime role privileges, and `EXPLAIN` query plans remain implementation verification obligations.

## 2. Data Impact

| Requirement / Source                            | Operation and Data                                                                                                                                                                                                                                                                                           | Disposition                                                                                                                                                                                                                               |
| ----------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `BR-001`, `FR-001`, `AC-001`–`AC-004`           | Read `matching_opted_in_at` and `cardinality(interest_tags) > 0` for the authenticated active `member`; idempotently set `matching_opted_in_at = COALESCE(matching_opted_in_at, now())` on opt-in (requiring `cardinality(interest_tags) > 0` when opted out) or clear it to `NULL` on opt-out.              | Supported by existing `accounts.matching_opted_in_at`, `accounts.interest_tags`, and `accounts_member_profile` constraint in `00002_account_sessions.sql`. No column changes required.                                                    |
| `BR-002`, `BR-003`, `FR-002`, `AC-005`–`AC-010` | Pre-model read: verify requester eligibility and fetch up to `limit` (`1`–`10`) distinct active opted-in members with `cardinality(interest_tags) > 0` and no block in either direction, ordered by `(matching_opted_in_at DESC, id DESC)` with keyset cursor. Match Scores are transient and never written. | Requires partial candidate index on `accounts` (**D-01**) and bidirectional lookup support on `member_blocks` (**D-02**).                                                                                                                 |
| `BR-005`, `FR-004`, `AC-013`, `AC-014`          | Post-model recheck read (in a separate short read after the external model call completes; no DB transaction held across the model call): re-verify requester and returned candidate `status`, `matching_opted_in_at`, `interest_tags`, and bidirectional `member_blocks`.                                   | Supported by `accounts` PK lookup and `member_blocks` PK / reverse index (**D-02**). Suppresses newly ineligible candidates without backfilling or withholds all scores if the requester lost eligibility.                                |
| `BR-006`, `FR-006`, `AC-016`, `AC-017`          | Isolate matching scoring from planning persistence and quotas.                                                                                                                                                                                                                                               | No reads or writes to `planning_sessions`, `agent_runs`, `agent_run_events`, or `agent_daily_usage_counters`. Matching concurrency limit is process-local/in-memory, not persisted in planning tables.                                    |
| `BR-007`, `FR-007`, `AC-018`–`AC-022`           | Insert directed `(blocker_id, blocked_id, blocked_at)` idempotently (`ON CONFLICT DO NOTHING`), delete caller's outgoing block, and list caller's outgoing blocks ordered by `(blocked_at DESC, blocked_id DESC)` with keyset cursor (`limit` `1`–`50`).                                                     | Requires new `member_blocks` table, `blocker_id <> blocked_id` check, reverse lookup index, and own-list index (**D-02**). Retained across opt-out/opt-in and suspension.                                                                 |
| `BR-008`, `FR-008`, `AC-023`–`AC-025`           | Insert immutable report `(id, reporter_id, reported_account_id, reason, reported_at, create_key, create_digest)` with trimmed `reason` (`1`–`500` chars) and atomic replay/conflict detection on `(reporter_id, create_key)`.                                                                                | Requires new `member_reports` table with `create_key`, `create_digest`, unique `(reporter_id, create_key)`, and length/distinct-account checks (**D-03**), following the `post_comments` replay pattern in `00012_moment_publishing.sql`. |
| `BR-009`, `FR-009`, `AC-026`–`AC-028`           | Administrator read-only list of member reports (`GET /admin/member-reports`) ordered by `(reported_at DESC, id DESC)` with optional `reporter_id` and `reported_account_id` filters, joining `accounts` for `display_name` only (excluding `email` and `interest_tags`).                                     | Requires newest-first and filter-scoped indexes on `member_reports` (**D-03**). Retained across consent changes, blocks, and account suspension.                                                                                          |

### Schema Fit Against Database Design

| Baseline Structure | Database Design Status                                                                                                                                                                | Gap / Delta for FEAT-015                                                                                                                                                                                                                         |
| ------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `accounts`         | Migrated (`00002`). Already includes `matching_opted_in_at`, `interest_tags`, and `accounts_member_profile` (`role = 'member'` guard). No matching candidate index yet.               | Columns and constraints suffice. Add partial index `accounts_matching_eligible_idx` on `(matching_opted_in_at DESC, id DESC)` for eligible candidate pagination (**D-01**).                                                                      |
| `member_blocks`    | Defined in [Database Design](../../blueprint/database-design.md#member_blocks) with PK `(blocker_id, blocked_id)`, `blocked_at`, and distinct-account check.                          | Not yet migrated. Create table in additive migration (`00020_companion_matching.sql`) plus reverse-direction index `(blocked_id, blocker_id)` and own-list index `(blocker_id, blocked_at DESC, blocked_id DESC)` (**D-02**).                    |
| `member_reports`   | Defined in [Database Design](../../blueprint/database-design.md#member_reports) with `id`, `reporter_id`, `reported_account_id`, `reason`, `reported_at`, and distinct-account check. | Not yet migrated, and Database Design predates `BR-008` idempotency replay and `FR-009` admin filtering. Add `reason` trim/length check, `create_key`, `create_digest`, `UNIQUE (reporter_id, create_key)`, and 3 admin read indexes (**D-03**). |

## 3. Model Changes and Rollout

### D-01: Eligible Candidate Index on `accounts`

- **Before and After:** `accounts` has no index ordered by `matching_opted_in_at`. In the additive migration (`00020_companion_matching.sql` or next sequential number), add:
  - `CREATE INDEX accounts_matching_eligible_idx ON accounts (matching_opted_in_at DESC, id DESC) WHERE role = 'member' AND status = 'active' AND matching_opted_in_at IS NOT NULL AND cardinality(interest_tags) > 0;`
- **Consumers and Compatibility:** Read-only index addition used by `matching` candidate discovery. Existing `accounts` writers (`FEAT-001`, `FEAT-009`, `FEAT-010`) remain unaffected; index maintenance applies only to active opted-in members with non-empty `interest_tags`. 100% backward-compatible with overlapping backend releases.
- **Owner and Prerequisites:** `accounts` owns the table; `matching` consumes eligible projections through its port. Requires `00002_account_sessions.sql` (satisfied on `main`).
- **Rollout and Recovery:** Additive index creation; no backfill required. Safe to drop if rolled back before matching traffic relies on it.

### D-02: `member_blocks` Table and Bidirectional / List Indexes

- **Before and After:** No `member_blocks` table exists in `apps/backend/db/migrations/`. In the same additive migration (`00020_companion_matching.sql`), create `member_blocks`:
  - Columns: `blocker_id uuid NOT NULL REFERENCES accounts (id)`, `blocked_id uuid NOT NULL REFERENCES accounts (id)`, `blocked_at timestamptz NOT NULL`.
  - Constraints: `PRIMARY KEY (blocker_id, blocked_id)`, `CONSTRAINT member_blocks_distinct_accounts CHECK (blocker_id <> blocked_id)`.
  - Indexes:
    - `member_blocks_blocked_blocker_idx ON member_blocks (blocked_id, blocker_id)` for fast reverse-direction exclusion during candidate selection and post-model recheck.
    - `member_blocks_blocker_blocked_at_idx ON member_blocks (blocker_id, blocked_at DESC, blocked_id DESC)` for `GET /matching/blocks` keyset pagination.
  - Member-only role enforcement and consent checks run inside the write transaction (`FOR SHARE` on ordered account IDs to avoid deadlocks) before inserting.
- **Consumers and Compatibility:** Exclusive to `matching`. Additive and backward-compatible with overlapping releases; down migration refuses to drop a non-empty `member_blocks` table (matching `00019_stop_reports.sql`).
- **Owner and Prerequisites:** Owned by `matching`. Requires `00002_account_sessions.sql` (`accounts`).
- **Rollout and Recovery:** Apply migration before deploying `matching` routes. Table starts empty; no backfill needed.

### D-03: `member_reports` Table, Replay Keys, and Admin Indexes

- **Before and After:** No `member_reports` table exists in `apps/backend/db/migrations/`. In `00020_companion_matching.sql`, create `member_reports`:
  - Columns: `id uuid PRIMARY KEY`, `reporter_id uuid NOT NULL REFERENCES accounts (id)`, `reported_account_id uuid NOT NULL REFERENCES accounts (id)`, `reason text NOT NULL`, `reported_at timestamptz NOT NULL`, `create_key text NOT NULL`, `create_digest bytea NOT NULL`.
  - Constraints:
    - `CONSTRAINT member_reports_distinct_accounts CHECK (reporter_id <> reported_account_id)`
    - `CONSTRAINT member_reports_reason_length CHECK (reason = btrim(reason) AND char_length(reason) BETWEEN 1 AND 500)`
    - `CONSTRAINT member_reports_creation_key_length CHECK (char_length(create_key) BETWEEN 16 AND 128)`
    - `CONSTRAINT member_reports_creation_digest_length CHECK (octet_length(create_digest) = 32)`
    - `CONSTRAINT member_reports_creation_key_key UNIQUE (reporter_id, create_key)`
  - Indexes:
    - `member_reports_admin_reported_idx ON member_reports (reported_at DESC, id DESC)` (unfiltered admin list)
    - `member_reports_reporter_reported_idx ON member_reports (reporter_id, reported_at DESC, id DESC)` (`reporterId` filter)
    - `member_reports_reported_account_reported_idx ON member_reports (reported_account_id, reported_at DESC, id DESC)` (`reportedMemberId` filter)
  - Write flow for `POST /matching/reports`: compute `create_digest = SHA-256(reported_account_id || ':' || trimmed_reason)` (canonical encoding), verify caller eligibility/consent and target `role = 'member'`, then `INSERT ... ON CONFLICT (reporter_id, create_key) DO NOTHING`. When no row is returned, read the existing row by `(reporter_id, create_key)` in a separate statement and compare `create_digest` (`200` replay if equal; `409 idempotency-key-reused` if different).
  - Add a `matching` sqlc entry in [sqlc.yaml](../../../apps/backend/sqlc.yaml) (`db/queries/matching` -> `internal/adapters/postgres/internal/matchingsql`) per [Codebase Design CV-04](../../blueprint/codebase-design.md#shared-persistence).
- **Consumers and Compatibility:** Exclusive to `matching` (member submission and admin read-only list). Additive and backward-compatible; down migration refuses to drop a non-empty `member_reports` table.
- **Owner and Prerequisites:** Owned by `matching`. Requires `00002_account_sessions.sql` (`accounts`).
- **Rollout and Recovery:** Apply migration before deploying `matching` routes. No backfill required; replay keys have no expiry yet (consistent with `posts` and `post_comments` in [Database Design: Retention and Recovery](../../blueprint/database-design.md#retention-and-recovery)).

## 4. Verification and Open Decisions

### Implementation Checks

| Check                                       | Expected Evidence                                                                                                                                                                                                                                                                                                                             |
| ------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Clean Init and Upgrade Migration            | Apply migrations `00001` through `00020+` on a clean disposable PostgreSQL 18 instance and as an upgrade from `00019` with existing `accounts` rows (members with/without interests, business, admin, suspended). Verify `goose validate` and `sqlc vet` pass.                                                                                |
| Consent Idempotency and Retention           | Verify repeated opt-in preserves `matching_opted_in_at`, opt-in without `interest_tags` is rejected, clearing `interest_tags` or suspending the account retains `matching_opted_in_at` while excluding the row from `accounts_matching_eligible_idx`.                                                                                         |
| Bidirectional Blocks and Concurrency        | Verify `member_blocks` rejects `blocker_id = blocked_id`, concurrent duplicate inserts yield one row with original `blocked_at`, either block direction excludes the pair in candidate selection and post-model recheck, and blocks persist across opt-out/opt-in.                                                                            |
| Report Idempotency and Concurrent Replay    | Execute concurrent `POST /matching/reports` with the same `(reporter_id, create_key)` against PostgreSQL 18 (`TS-02`). Verify exactly one row commits, identical replay returns the original report, mismatched `create_digest` fails with conflict, and new keys insert distinct reports.                                                    |
| Pagination, Privacy, and Planning Isolation | Verify keyset cursor stability on `GET /matching/candidates`, `GET /matching/blocks`, and `GET /admin/member-reports` (with `reporterId`/`reportedMemberId` filters). Inspect `EXPLAIN` plans for index use, verify `email`/`interest_tags` never appear in admin or candidate projections, and confirm zero writes to planning/agent tables. |

### Open Decisions

None. All behavioral, API, and persistence decisions for FEAT-015 are resolved; migration authoring, sqlc generation, and PostgreSQL 18 verification execute during implementation (`agx-build`).
