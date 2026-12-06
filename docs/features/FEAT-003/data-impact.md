# FEAT-003 — Data Impact

> **Status:** Approved  
> **Owner:** TripMind  
> **Revision:** 1  
> **Last Updated:** 2026-12-06

## Scope and Baseline

FEAT-003 is the first feature to write travel group data. It creates and writes `travel_groups`, `group_memberships` and `group_invitations`, and adds `group_invitation_attempt_windows` for invitation rate limits. It reads `accounts` for eligibility and display names and writes nothing there. The browser stores nothing new; the invitation token travels in the shareable link and is never persisted by the client.

| Evidence               | Revision                                   | Finding                                                                                                                                                                                                                                                                                                                    |
| ---------------------- | ------------------------------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Integrated Repository  | `06f734e907854e34df8c6f4d6f69cbc3d9c8ea7a` | Migrations `00001`–`00006` create checked planning data and account tables only. No group table exists. `accounts` has `role`, `status` and a nonblank `display_name`. [Migrations](../../../apps/backend/db/migrations/) · [Accounts Migration](../../../apps/backend/db/migrations/00002_account_sessions.sql)           |
| Behavior Baseline      | `cdab47bd51ea649348cb955e7225cfee0498763a` | BR-001–BR-010 and FR-001–FR-012 define eligibility, organizer authority, names, links, membership, limit values, self-only caps, cap confidentiality, eligible participants and serialized changes. [Behavior](spec.md)                                                                                                    |
| API Baseline           | `4ce13d2b54376d5ad4f10bb8264cc0159519ed8a` | Defines the Groups operations without an idempotency key, the group list order and the invitation rate-limit responses. [API Notes](api-contract.md)                                                                                                                                                                       |
| Shared Database Design | `06f734e907854e34df8c6f4d6f69cbc3d9c8ea7a` | [Groups and Membership](../../blueprint/database-design.md#groups-and-membership) defines the three group tables. Expiry was nullable, value ranges and the one-open-link rule were unstated, and no attempt store existed. This candidate amends the design; see [Model Changes and Rollout](#model-changes-and-rollout). |
| Parallel Work          | `origin` at the integrated revision        | No open pull request. The only other remote branch, `feat/FEAT-002-T06-credit-open-data-sources`, changes web files only. No competing group migration exists.                                                                                                                                                             |

The Agenix Artifacts and CI Orchestration runs passed on the integrated revision.

**Limits:** The constraint probes below ran on a disposable PostgreSQL 18.7 container (`postgres@sha256:64c8b0d31e4ab6ea665e8426ea406a94bf52de3c05b3a4a8bf713704eefa9328`) with a sketch of the proposed tables, not a migration. They did not cover Neon, role privileges, concurrent sessions or query plans.

## Data Impact

| Requirement / Source                    | Operation and Data                                                                                                                                                                                                                                                         | Disposition                                                                                                                    |
| --------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------ |
| FR-001, BR-002, BR-003 · Create         | Insert `travel_groups` with the trimmed name and a null budget, and the organizer's `group_memberships` row, in one transaction.                                                                                                                                           | Supported by the deferred organizer FK. Name CHECK added in [D-01](#d-01-value-constraints).                                   |
| FR-002, FR-008, BR-006 · Group updates  | Update `travel_groups.name` and `budget_vnd` under the group row lock.                                                                                                                                                                                                     | Range CHECK added in D-01. The backend never writes a null budget; the API rejects `null`.                                     |
| FR-009, BR-007 · Own cap                | Lock the group row, then update the requester's `group_memberships.personal_cap_vnd` by `(group_id, account_id)`.                                                                                                                                                          | Range CHECK added in D-01. The owner comes from the session, never from input.                                                 |
| FR-003, FR-010, BR-008, BR-009 · Reads  | Read memberships joined with `accounts` for `display_name`, eligibility (`role = 'member'` and `status = 'active'`) and caps. Derive the effective cap as the minimum `personal_cap_vnd` over eligible members. Return only the requester's own cap.                       | Supported as is. Order members with the organizer first, then by `joined_at`, then `account_id`.                               |
| FR-003, FR-011 · Group list             | Page the requester's memberships by `joined_at DESC, group_id` with a keyset cursor, then read each group's name and member count.                                                                                                                                         | Index changed to `(account_id, joined_at DESC, group_id)` in [D-03](#d-03-group-list-index).                                   |
| FR-004, FR-005, BR-004 · Links          | Issue: under the group lock, set `revoked_at` on the group's open link, including an expired one, then insert a link with a 32-byte token digest and `expires_at` 1, 7 or 30 days after `created_at`. Revoke: set `revoked_at`. Status: read the open link if not expired. | Required expiry and one-open-link key added in [D-02](#d-02-invitation-links). Only the SHA-256 digest of the token is stored. |
| FR-006, FR-007, BR-004, BR-005 · Join   | Preview reads the link by digest and the group's name and member count. Join locks the group row, rechecks the link, the requester's and the organizer's eligibility, returns an existing membership unchanged, checks that fewer than 20 members exist, then inserts.     | Supported by the existing keys and the group row lock. Capacity and organizer eligibility are backend rules under that lock.   |
| FR-012 · Concurrency                    | Serialize joins, link issue and revocation, renames, budget and cap changes on the `travel_groups` row, as the shared design requires.                                                                                                                                     | Supported as is. The one-open-link key also rejects a second open link if a code path skips the lock.                          |
| Spec Technical Constraints · Rate limit | For each authenticated preview or join, upsert-increment `group_invitation_attempt_windows` for `(account_id, action, window_started_at)` and reject past the configured threshold.                                                                                        | New table in [D-04](#d-04-invitation-attempt-windows).                                                                         |
| NFR-002, BR-008 · Privacy               | Caps are restricted data. Tokens are never stored or logged in raw form. Attempt windows hold account IDs and counts only.                                                                                                                                                 | Supported. Attempt windows are purged after they end.                                                                          |

Groups and memberships have no delete path in FEAT-003. Suspension changes only `accounts.status`; memberships and caps are retained and reappear in eligibility and the effective cap on reactivation.

## Model Changes and Rollout

The stakeholder approved amending the shared Database Design on this branch on 2026-12-06, as FEAT-001 did. All changes are part of FEAT-003's first group migration, so no existing data needs conversion.

### D-01 Value Constraints

- **Before and After:** `travel_groups.name` had no rule; now it must equal its trimmed value and contain 1–60 characters. `budget_vnd` and `personal_cap_vnd` had no range; now each is 1,000–1,000,000,000 when present.
- **Consumers and Compatibility:** FEAT-004 reads budgets and caps; FEAT-008 references `travel_groups` for shared allowances. Neither writes these columns.
- **Owner and Prerequisites:** FEAT-003 creates the tables with the constraints.
- **Rollout and Recovery:** Created with the tables.
- **Decision and Integration:** Approved in this candidate. Probe P3 and P4 passed.

### D-02 Invitation Links

- **Before and After:** `group_invitations.expires_at` was nullable; now it is required and later than `created_at`. `token_digest` must be 32 bytes. A partial unique key on `group_id` where `revoked_at` is null allows one open link per group, so issuing revokes the open link, expired or not, before inserting.
- **Consumers and Compatibility:** Only FEAT-003 writes links. Expired links remain rows with `revoked_at` set when replaced, and stay unusable either way.
- **Owner and Prerequisites:** FEAT-003.
- **Rollout and Recovery:** Created with the table.
- **Decision and Integration:** Approved in this candidate. Probes P5 and P6 passed.

### D-03 Group List Index

- **Before and After:** `group_memberships(account_id, group_id)` becomes `group_memberships(account_id, joined_at DESC, group_id)`, matching the approved list order and keyset cursor. It still serves lookups by account.
- **Consumers and Compatibility:** FEAT-004 and FEAT-014 find groups by member through the same index.
- **Owner and Prerequisites:** FEAT-003.
- **Rollout and Recovery:** Created with the table. Review the real plan once representative data exists.
- **Decision and Integration:** Approved in this candidate.

### D-04 Invitation Attempt Windows

- **Before and After:** New `group_invitation_attempt_windows(account_id, action, window_started_at, attempt_count)` with primary key on the first three columns, an index on `window_started_at`, `action` limited to `preview` and `join`, and a positive count. Window length and thresholds come from operational configuration; `window_started_at` is the current time truncated to the window length.
- **Consumers and Compatibility:** Only FEAT-003 preview and join read or write it.
- **Owner and Prerequisites:** FEAT-003. Purge expired windows with a bounded background cleanup, following the FEAT-001 recovery-challenge cleanup.
- **Rollout and Recovery:** Losing rows only resets counters. A restore needs no special handling.
- **Decision and Integration:** The stakeholder chose PostgreSQL counters over in-process memory on 2026-12-06. Probe P7 passed.

**Rollout order:** one migration creates the four tables, the deferred organizer FK, the constraints and the indexes. The previous application version ignores them, so rollback of the application is safe. Dropping the tables is reversible only while they hold no group data; after the first real group exists, recovery is forward only.

## Verification and Open Decisions

**Evidence obtained (2026-12-06, disposable PostgreSQL 18.7, sketch DDL):**

| Probe | Result                                                                                                                        |
| ----- | ----------------------------------------------------------------------------------------------------------------------------- |
| P1–P2 | Group with organizer membership commits; a group without it fails the deferred FK at commit.                                  |
| P3–P4 | Untrimmed and 61-character names, budget 999 and cap 1,000,000,001 are rejected; 60 characters, 1,000 and 1,000,000,000 pass. |
| P5    | A second open link is rejected even when the first has expired; revoke-then-issue leaves one open link.                       |
| P6    | A null expiry and a 1-byte digest are rejected.                                                                               |
| P7    | The window upsert returns 1, then 2.                                                                                          |
| P8    | The effective cap excludes a suspended member's lower cap.                                                                    |

**Checks for implementation:**

- Apply the migration to an empty PostgreSQL 18 database and to one at migration `00006` with account data. Both succeed, and the previous application version still serves account operations.
- Under concurrent sessions: joins at 19 members admit exactly one (AC-018); concurrent issues leave one open link (AC-033); concurrent cap changes by different members keep both (AC-034).
- Link expiry under a controlled clock (AC-010), organizer suspension and reactivation (AC-035), repeated joins keeping the cap (AC-014).
- Attempt windows: threshold rejection with `Retry-After`, a new window resetting the count, and cleanup deleting only ended windows.
- No raw token in stored rows, logs or traces (NFR-002).

**Open decisions:** none. Window length and thresholds are operational configuration, as the spec requires.
