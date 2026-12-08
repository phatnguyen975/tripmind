# Spec: Account Administration

> **Status:** Approved  
> **Owner:** TripMind  
> **Revision:** 1  
> **Last Updated:** 2026-12-09

## 1. Context

FEAT-010 enables active administrators to find, inspect, suspend, and reactivate `member` and `business` accounts. Suspension preserves all account data while immediately blocking new sign-ins and revoking existing sessions, and reactivation restores prior access eligibility. The [FEAT-010 Feature Record](feature.agenix.json) pins PRD `FR-20`, `FR-22`, user journey `UJ-10`, and the feature's `NFR-04` allocation. The [Accounts and Access Domain](../../blueprint/domain-model.md#4-accounts-and-access) owns account states and administration invariants, and [Database Design](../../blueprint/database-design.md#accounts) owns the `accounts` and `refresh_grants` persistence baseline.

This feature builds on completed [FEAT-001](../FEAT-001/spec.md) (authentication, role boundaries, `auth_version` session invalidation, and member-owned profile privacy) and coordinates with completed [FEAT-009](../FEAT-009/spec.md) (business invitations and pending business accounts).

The following behavioral decisions were confirmed by the stakeholder on 2026-12-09:

- Administrator account management targets `member` and `business` accounts only; `admin` accounts are excluded from listing, inspection, suspension, and reactivation.
- Both `active` and `pending_activation` accounts may be suspended. Suspending a `pending_activation` account revokes any open business invitation or active member activation challenge. Reactivating a suspended account returns it to `active` if `activated_at` is set, or to `pending_activation` if `activated_at` is null.
- Suspending an account requires a nonblank reason (trimmed, 1 to 500 characters) and triggers a suspension notification email containing that reason. Reactivating an account accepts an optional reason (trimmed, up to 500 characters) and triggers a reactivation notification email.
- Administrative suspension and reactivation records (action, reason, actor, timestamp, and email delivery outcome) are persisted so administrators can inspect them on the account detail view.
- State transitions commit before sending notification email. If email delivery fails, the committed account state remains in effect and the failure (`failed` delivery state with a safe error code) is recorded and surfaced to administrators without a separate resend workflow in this feature.
- Attempting to suspend an already `suspended` account or reactivate a non-`suspended` account is rejected with a conflict error (`409` RFC 9457) rather than succeeding as a no-op.
- Account inspection exposes administrative metadata and action history only; private member `interest_tags` and personal spending caps remain excluded and under the sole control of the owning member.

`MUST`, `MUST NOT`, `SHOULD`, and `MAY` follow the PRD glossary (adapted from RFC 2119 and RFC 8174). `BR`, `FR`, `NFR`, and `AC` identifiers below are local to FEAT-010; PRD and other feature identifiers are qualified explicitly.

## 2. Scope

### In Scope

- Paginated, searchable, and filterable administrator listing of `member` and `business` accounts by keyword (display name or email tokens), exact canonical email, `role`, and `status`.
- Administrator inspection of a `member` or `business` account showing non-private administrative metadata, sign-in method summary, active session count, and persisted suspension/reactivation history (including notification email delivery state).
- Administrator suspension of an `active` or `pending_activation` `member` or `business` account with a mandatory reason, immediate session and token revocation, open invitation/challenge revocation, data retention, and post-commit email notification.
- Administrator reactivation of a `suspended` `member` or `business` account with an optional reason, restoring `active` or `pending_activation` based on prior activation state, and post-commit email notification.
- Bilingual web UI support in Vietnamese (default) and English with explicit confirmation for suspension and reactivation actions.

### Out of Scope

- Creating, suspending, reactivating, listing, or inspecting `admin` accounts (initial administrator setup is owned by [FEAT-001](../FEAT-001/spec.md)).
- Viewing or modifying a member's private `interest_tags` or personal spending caps (solely owned by the member under PRD `FR-04`, `FR-20`, `FR-22`).
- Provisioning business accounts or issuing, reissuing, and revoking business invitations independently of suspension ([FEAT-009](../FEAT-009/spec.md)).
- Deleting accounts or purging account data, saved places, check-ins, ratings, schedules, or promotional history.
- Resending failed suspension or reactivation notification emails.
- Self-service suspension appeals or automated scheduled/temporary suspensions.

## 3. Actors and Flow

### Actors

- **Administrator:** An active account with role `admin` authenticated through FEAT-001. Searches, filters, inspects, suspends, and reactivates `member` and `business` accounts.
- **Managed Account Holder:** A `member` or `business` account subject to inspection, suspension, or reactivation. Loses all protected access and existing sessions while suspended; receives email notification on suspension or reactivation; retains sole control over personal caps and private interests.
- **Ineligible Caller:** A signed-out visitor, `member`, `business` account, or pending/suspended account (including a suspended administrator) attempting an administrative operation. Denied all authority.
- **Email Provider:** Delivers suspension and reactivation notification emails after state transitions commit.

### Preconditions

- At least one active `admin` account exists from FEAT-001 initial setup.
- Email delivery is configured for account status notifications.

### Main Flow

1. An active administrator opens Account Administration and searches or filters `member` and `business` accounts by keyword, exact email, role, or status.
2. TripMind returns a paginated list of matching managed accounts without exposing `admin` accounts or private member profile data.
3. The administrator selects an account to inspect its administrative metadata, sign-in method summary, active session count, and persisted suspension/reactivation history.
4. To suspend an `active` or `pending_activation` account, the administrator enters a mandatory reason, confirms the action, and submits suspension.
5. TripMind atomically locks the target account, transitions its status to `suspended`, increments `auth_version`, revokes all active `refresh_grants`, revokes any open business invitation or member activation challenge, records the administrative action with its reason, and commits. TripMind then sends the suspension notification email containing the reason and records the delivery outcome (`sent` or `failed` with a safe error code).
6. To restore a `suspended` account, the administrator optionally enters a reason, confirms the action, and submits reactivation.
7. TripMind atomically locks the target account, restores its status to `active` (when `activated_at` is present) or `pending_activation` (when `activated_at` is null), records the administrative action, commits, sends the reactivation notification email, and records the delivery outcome.

Section 9 covers denial paths, `admin` target exclusions, conflict errors, concurrent races, session and stream revocation, data retention, member-only cap protection, and email delivery failures.

## 4. Business Rules

- **BR-001 (Administrator-Only Access):** Only an account that FEAT-001 currently treats as an active `admin` MAY list, inspect, suspend, or reactivate accounts. Signed-out callers, `member` accounts, `business` accounts, and pending or suspended accounts MUST be denied without reading or modifying data. Caller-supplied role or administrator identifiers MUST NOT confer authority.
  _(Source: PRD `FR-20`, `FR-22`; FEAT-001 `BR-006`.)_
- **BR-002 (Managed Account Boundary):** FEAT-010 operations MUST apply exclusively to `member` and `business` accounts. `admin` accounts MUST NOT appear in list results and MUST be rejected if targeted directly for inspection, suspension, or reactivation, preventing self-suspension or peer-administrator suspension.
  _(Source: PRD `FR-22`; Database Design under `accounts` and Search Index; stakeholder decision on 2026-12-09.)_
- **BR-003 (Immediate Access Revocation and Data Retention on Suspension):** Suspending a managed account MUST block all new sign-ins (email/password and Google provider) and immediately invalidate existing access tokens (`auth_version` increment), active refresh grants (`revoked_at`), and active protected streams (such as SSE progress streams). If the account was `pending_activation`, suspension MUST also revoke any open business invitation or active member activation challenge. Suspension MUST retain all account data, including profile fields, `interest_tags`, `avatar_url`, linked `account_identities`, saved places, check-ins, ratings, group memberships, personal caps, schedules, and promotional history.
  _(Source: PRD `FR-22`; System Design under Access and Caching; Database Design under `accounts` and Data Retention; ADR 0010; stakeholder decision on 2026-12-09.)_
- **BR-004 (Activation-Preserving Reactivation):** Reactivating a `suspended` account MUST restore `status` to `active` if `activated_at` is set, or to `pending_activation` if `activated_at` is null. Reactivation MUST NOT fabricate a password verifier, set `activated_at`, or automatically revive previously revoked invitations, challenges, or refresh grants; an activated account must sign in again and a pending account requires a fresh activation challenge or reissued business invitation.
  _(Source: Database Design under `accounts` table-level constraint `Account activation`; FEAT-009 `BR-004`; stakeholder decision on 2026-12-09.)_
- **BR-005 (Mandatory Suspension Reason, Optional Reactivation Reason, and Post-Commit Notification):** Suspension MUST require a nonblank trimmed reason of 1 to 500 characters; reactivation MAY include a trimmed reason of up to 500 characters. Every committed suspension or reactivation MUST persist an administrative action record (action type, reason, acting administrator, timestamp, and email delivery outcome). Notification email delivery MUST execute after the database transaction commits; delivery failure MUST NOT roll back the committed status change and MUST record `delivery_state = failed` with a safe error code.
  _(Source: PostgreSQL Data Conventions; stakeholder decision on 2026-12-09.)_
- **BR-006 (Privacy and Member-Only Cap Protection):** Account listing and inspection MUST NOT expose a member's private `interest_tags`, personal spending caps, password hashes, raw tokens, or external provider subject identifiers. Personal caps MUST remain modifiable solely by the owning member; administrators MUST NOT have any operation to view or change another member's personal caps or private interest profile.
  _(Source: PRD `FR-04`, `FR-20`, `FR-22`, `NFR-04` allocation; FEAT-001 `BR-006`; stakeholder decision on 2026-12-09.)_

## 5. Functional Requirements

- **FR-001 (Search, Filter, and List Managed Accounts):** The backend MUST allow an active administrator to retrieve a paginated list of `member` and `business` accounts ordered deterministically, supporting optional keyword search across display name and searchable email tokens (`accounts.search_document`), exact canonical email lookup, and filtering by `role` (`member`, `business`) and `status` (`pending_activation`, `active`, `suspended`). Each list item MUST include account identity, display name, canonical email, avatar URL, role, status, creation timestamp, and activation timestamp (when present). The operation MUST exclude `admin` accounts, return an empty list when no records match, and reject unsupported filter values or invalid pagination parameters with an RFC 9457 problem.
  _(Source: `BR-001`, `BR-002`, `BR-006`; PRD `FR-20`, `FR-22`; Database Design under Search Index.)_
- **FR-002 (Inspect Managed Account Details):** The backend MUST allow an active administrator to inspect a single `member` or `business` account by identifier, returning administrative metadata (identity, display name, canonical email, avatar URL, role, status, `created_at`, `activated_at`), a non-sensitive sign-in method summary (whether a local password is set and whether external provider identities are linked, without provider subject values), active refresh-grant session count, and persisted suspension/reactivation history ordered newest first (action type, reason, acting administrator summary, timestamp, email delivery state, and safe delivery error code when failed). Targeting a nonexistent account or an `admin` account MUST be rejected with an RFC 9457 problem without exposing private data.
  _(Source: `BR-001`, `BR-002`, `BR-005`, `BR-006`; PRD `FR-20`, `FR-22`; stakeholder decision on 2026-12-09.)_
- **FR-003 (Suspend Managed Account):** When an active administrator submits a valid suspension reason (trimmed, 1 to 500 characters) for an `active` or `pending_activation` `member` or `business` account, the backend MUST lock the account row and atomically set `status = suspended`, increment `auth_version`, revoke all unrevoked `refresh_grants`, revoke any open business invitation or active member activation challenge, and persist the suspension action record with initial notification delivery state `pending`. After commit, the backend MUST initiate the suspension notification email containing the reason, record the outcome (`sent` or `failed` with a safe error code), and return the updated account detail. Invalid reasons, nonexistent targets, `admin` targets, or already-`suspended` accounts MUST be rejected with an RFC 9457 problem (including `409` conflict for already-`suspended` accounts) without altering account state.
  _(Source: `BR-001`, `BR-002`, `BR-003`, `BR-005`; PRD `FR-20`, `FR-22`; stakeholder decision on 2026-12-09.)_
- **FR-004 (Reactivate Suspended Account):** When an active administrator submits reactivation (with an optional trimmed reason up to 500 characters) for a `suspended` `member` or `business` account, the backend MUST lock the account row and atomically restore `status` to `active` when `activated_at` is non-null or `pending_activation` when `activated_at` is null, and persist the reactivation action record with initial notification delivery state `pending`. After commit, the backend MUST initiate the reactivation notification email, record the outcome (`sent` or `failed` with a safe error code), and return the updated account detail. Invalid reasons, nonexistent targets, `admin` targets, or accounts not currently `suspended` MUST be rejected with an RFC 9457 problem (including `409` conflict for non-`suspended` accounts) without altering account state.
  _(Source: `BR-001`, `BR-002`, `BR-004`, `BR-005`; PRD `FR-20`, `FR-22`; stakeholder decision on 2026-12-09.)_
- **FR-005 (Enforce Immediate Suspension Across Protected Surfaces):** Once suspension commits, any subsequent sign-in attempt, token refresh, protected HTTP request using a previously issued access token, or active SSE/progress stream for that account MUST be rejected under FEAT-001 and ADR 0010 current-state checks. After reactivation to `active`, the account MUST be able to sign in again with its retained credentials or linked provider identity and access its retained data.
  _(Source: `BR-003`, `BR-004`; PRD `FR-22`; System Design under Access and Caching; ADR 0010.)_
- **FR-006 (Enforce Backend Access, Cache, Confirmation, and Localization Rules):** All FEAT-010 endpoints MUST enforce `BR-001`, `BR-002`, and `BR-006`, return RFC 9457 problems on errors, and exclude protected responses from shared caches. The web interface MUST render account search, filtering, detail inspection, suspension/reactivation confirmation dialogs, status chips, email delivery failure indicators, and validation feedback in Vietnamese (default) and English.
  _(Source: `BR-001`, `BR-002`, `BR-006`; PRD `FR-20`; HTTP Interface Conventions; Global UI Design.)_

## 6. State Transitions

### Managed Account Access

A managed account (`member` or `business`) is in `Pending Activation` (`activated_at` is null), `Active` (`activated_at` is non-null), or `Suspended` (`activated_at` preserves its prior value). `admin` accounts are excluded from all transitions below.

| From State         | Event                                           | Guard                                                                  | Outcome                      | Observable Effect                                                                                                                                       |
| ------------------ | ----------------------------------------------- | ---------------------------------------------------------------------- | ---------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Active             | Admin suspends account                          | Active `admin`, managed role, valid reason (1–500 chars)               | Accepted: Suspended          | Increments `auth_version`, revokes all `refresh_grants`, preserves data, records action, sends suspension email with reason (`sent`/`failed`).          |
| Pending Activation | Admin suspends account                          | Active `admin`, managed role, valid reason (1–500 chars)               | Accepted: Suspended          | Keeps `activated_at` null, increments `auth_version`, revokes open invitation/challenge, records action, sends suspension email (`sent`/`failed`).      |
| Active or Pending  | Admin suspends account                          | Missing, blank, or >500-char reason                                    | Rejected: Unchanged          | Returns RFC 9457 validation problem; account status, sessions, and invitations remain unchanged.                                                        |
| Suspended          | Admin suspends account                          | Account is already `suspended`                                         | Rejected: Suspended          | Returns RFC 9457 conflict (`409`); no `auth_version` increment, no duplicate action record, no email sent.                                              |
| Suspended          | Admin reactivates account                       | Active `admin`, managed role, `activated_at` is non-null, valid reason | Accepted: Active             | Restores `active`, preserves all data, records action, sends reactivation email (`sent`/`failed`); prior revoked grants stay revoked.                   |
| Suspended          | Admin reactivates account                       | Active `admin`, managed role, `activated_at` is null, valid reason     | Accepted: Pending Activation | Restores `pending_activation`, keeps `activated_at` null, records action, sends reactivation email (`sent`/`failed`); prior revoked links stay revoked. |
| Suspended          | Admin reactivates account                       | Reason exceeds 500 chars                                               | Rejected: Suspended          | Returns RFC 9457 validation problem; account remains `suspended` and no email is sent.                                                                  |
| Active or Pending  | Admin reactivates account                       | Account is not `suspended`                                             | Rejected: Unchanged          | Returns RFC 9457 conflict (`409`); no action record created and no email sent.                                                                          |
| Any State          | Ineligible caller requests list/inspect/mutate  | Caller is not an active `admin` (`BR-001`)                             | Rejected: Unchanged          | Returns RFC 9457 `401`/`403` problem; no data read or modified.                                                                                         |
| Admin Account      | Active admin inspects, suspends, or reactivates | Target role is `admin` (`BR-002`)                                      | Rejected: Unchanged          | Returns RFC 9457 rejection; target `admin` account and sessions remain unchanged.                                                                       |

Unlisted state/event combinations MUST be rejected without changing state. Competing operations on the same managed account serialize under the account row lock: when two administrators concurrently submit suspension on an `active` account, at most one succeeds and the second receives a `409` conflict; when suspension races with an activation or refresh rotation, the committed order determines whether activation/refresh succeeds or is rejected as `suspended`.

## 7. Non-Functional Requirements

### NFR-001: Automated Access, Revocation, Retention, and Concurrency Verification

Unit, HTTP contract, and isolated PostgreSQL integration suites MUST run without external network calls and verify administrator-only access, `admin`-target exclusion, search and filter pagination and invalid-filter errors, mandatory suspension reason and optional reactivation reason validation, `active` and `pending_activation` suspension and reactivation paths, immediate access-token and refresh-grant revocation, open invitation/challenge revocation, data retention (including saved places, linked identities, and member-only personal caps), post-commit email delivery failure handling, `409` conflict on stale/concurrent mutations, and RFC 9457 error shapes.

- **Source/Need:** PRD `NFR-04`, FEAT-010 quality allocation, System Design `FF-01` and `FF-02`, and Test Strategy `TS-02`, `TS-03`, and `TS-09`.
- **Assessment Basis:** Execute deterministic clock tests, fake email adapter tests (success and failure modes), and disposable PostgreSQL 18 concurrency suites verifying direct HTTP outcomes, SSE/session revocation, and committed database state.

### NFR-002: Privacy, Telemetry, and Cache Confidentiality

HTTP responses, structured logs, and traces MUST NOT expose private member `interest_tags`, personal spending caps, password hashes, raw session tokens, provider subject identifiers, or email provider secrets. Protected administrator responses MUST be excluded from shared caches (`Cache-Control: no-store`).

- **Source/Need:** PRD `FR-20`, `FR-22`, `NFR-08`, Security and Operations Conventions, and HTTP Interface Conventions.
- **Assessment Basis:** Inspect list, detail, suspend, reactivate, and error responses, cache headers, persisted audit rows, and emitted telemetry during synthetic test runs.

### NFR-003: Real-Boundary Acceptance and Exposure Isolation

Before public exposure, the release candidate MUST demonstrate administrator account search, filtering, detail inspection, suspension (verifying immediate rejection of an existing member or business session and retention of account data and personal caps), and reactivation through the React web application, Go HTTP API, and PostgreSQL using synthetic accounts, together with real external suspension/reactivation email delivery in an authorized isolated environment. Unfinished behavior MUST remain confined to isolated development, CI, or authorized release verification environments until separate release authorization is granted.

- **Source/Need:** PRD `NFR-05`, System Design `FF-01`, `FF-02`, and `FF-04`, and Test Strategy `TS-06`, `TS-08`, `TS-10`, and `TS-15`.
- **Assessment Basis:** Record the tested revision, environment, Chromium journey outcomes, WCAG 2.2 AA accessibility and 320–1440 CSS px responsive checks in Vietnamese and English (Light and Dark themes), direct API denial and member-only cap protection checks, and verified external email delivery.

## 8. Technical Constraints

- **Persistence Extension Compatibility:** Reuse `accounts`, `refresh_grants`, `business_invitations`, and `member_activation_challenges`, and introduce additive Goose persistence for administrative account status actions (action, reason, actor, timestamp, and email delivery tracking) compatible with overlapping releases. _(Source: Database Design under `accounts`; PostgreSQL Data Conventions; stakeholder decision on 2026-12-09.)_
- **Out-of-Transaction Email Delivery:** Commit status transitions, `auth_version` increments, session/invitation revocations, and the pending action record before invoking the email provider; record delivery outcome (`sent` or `failed` with a safe error code) after the provider call returns. _(Source: PostgreSQL Data Conventions; System Design under Capacity, Recovery and Release.)_
- **Existing Search and Auth Infrastructure:** Use `accounts.search_document` (GIN-indexed) for keyword search, the unique canonical email index for exact lookup, and FEAT-001's `auth_version` and `refresh_grants` revocation mechanism for immediate session invalidation. _(Source: Database Design under `accounts` and Search Index; ADR 0010.)_
- **Contract-First HTTP Definition:** Author and validate all FEAT-010 endpoints, pagination, filter errors, and RFC 9457 problem types in `docs/contracts/openapi.yaml` before consumer implementation. _(Source: PRD `FR-20`; HTTP Interface Conventions; Codebase Design `CV-01`.)_

## 9. Acceptance Criteria

```gherkin
Feature: Account Administration

  @AC-001
  Scenario: Search, filter, and paginate managed accounts while excluding administrators
    Given Admin Minh is signed in as an active administrator
    And the system has active member "Linh Tran" ("linh@example.com"), pending business "Saigon Craft" ("hello@saigoncraft.example"), suspended member "Nam Le" ("nam@example.com"), and active administrator "Admin Lan" ("lan@tripmind.example")
    When Admin Minh searches managed accounts with keyword "Saigon"
    Then only "Saigon Craft" is returned
    When Admin Minh lists managed accounts with page size 2 and no filters
    Then the first page returns 2 managed accounts with a next-page cursor and excludes "Admin Lan"
    When Admin Minh filters managed accounts by role "member" and status "suspended"
    Then only "Nam Le" is returned
    When Admin Minh filters managed accounts by role "business" and status "active"
    Then an empty list is returned without an error

  @AC-002
  Scenario Outline: Reject invalid list filters or pagination parameters
    Given Admin Minh is signed in as an active administrator
    When Admin Minh requests the managed accounts list with <parameter>
    Then the request is rejected with an RFC 9457 validation problem

    Examples:
      | parameter                   |
      | role "admin"                |
      | an unsupported status value |
      | a non-positive page size    |
      | a malformed cursor          |

  @AC-003
  Scenario: Inspect a managed account without exposing private member data
    Given Admin Minh is signed in as an active administrator
    And active member "Linh Tran" has private interest tags, a personal group spending cap, a local password, a linked Google identity, and 1 active session
    When Admin Minh inspects "Linh Tran"'s account details
    Then the response shows "Linh Tran"'s display name, email, role, status, timestamps, sign-in method summary, active session count of 1, and status action history
    And the response excludes "Linh Tran"'s private interest tags, personal spending cap, password hash, and external provider subject

  @AC-004
  Scenario: Display account administration flows in Vietnamese and English
    Given Admin Minh opens the account administration workspace and an account detail view
    When Admin Minh views the screens in Vietnamese and switches to English
    Then labels, status chips, confirmation dialogs, delivery failure indicators, and validation messages render in the selected language

  Rule: BR-001 – Administrator-Only Access

    @AC-005
    Scenario Outline: Deny account administration operations to ineligible callers
      Given a caller who is <caller>
      When the caller attempts to <operation>
      Then the backend rejects the request with an RFC 9457 authorization problem
      And no account data is disclosed or modified

      Examples:
        | caller             | operation                      |
        | signed out         | list managed accounts          |
        | an active member   | inspect a member account       |
        | an active business | suspend a member account       |
        | a suspended admin  | reactivate a suspended account |

  Rule: BR-002 – Managed Account Boundary

    @AC-006
    Scenario Outline: Reject direct administration operations targeting an administrator account
      Given Admin Minh is signed in as an active administrator
      And active administrator "Admin Lan" exists
      When Admin Minh attempts to <operation> targeting <target>
      Then the backend rejects the request with an RFC 9457 problem
      And the target administrator account and its sessions remain unchanged

      Examples:
        | operation  | target     |
        | inspect    | Admin Lan  |
        | suspend    | Admin Lan  |
        | suspend    | Admin Minh |
        | reactivate | Admin Lan  |

  Rule: BR-003 – Immediate Access Revocation and Data Retention on Suspension

    @AC-007
    Scenario: Suspend an active member, revoke existing sessions immediately, retain data, and send notification email
      Given Admin Minh is signed in as an active administrator
      And active member "Linh Tran" ("linh@example.com") holds an active access token, a refresh grant, an active progress stream, saved places, a linked Google identity, and a personal group cap
      When Admin Minh suspends "Linh Tran" with reason "Repeated spam reports verified by moderation"
      Then "Linh Tran"'s account status becomes "suspended"
      And a suspension email containing "Repeated spam reports verified by moderation" is delivered to "linh@example.com" with delivery state "sent"
      And "Linh Tran"'s existing access token, refresh grant, active progress stream, password sign-in, and Google sign-in are immediately rejected
      And "Linh Tran"'s saved places, linked Google identity, private interests, and personal group cap remain intact

    @AC-008
    Scenario: Suspend a pending business account and revoke its open invitation
      Given Admin Minh is signed in as an active administrator
      And pending business "Saigon Craft" ("hello@saigoncraft.example") has an open activation invitation
      When Admin Minh suspends "Saigon Craft" with reason "Unverified business registration"
      Then "Saigon Craft"'s account status becomes "suspended" with no activation timestamp
      And the open business invitation is revoked and cannot be inspected or activated
      And a suspension email containing "Unverified business registration" is delivered to "hello@saigoncraft.example"

  Rule: BR-004 – Activation-Preserving Reactivation

    @AC-009
    Scenario: Reactivate a previously active member and restore sign-in with retained data
      Given Admin Minh is signed in as an active administrator
      And member "Linh Tran" ("linh@example.com") was previously activated and is currently "suspended" with retained saved places and personal cap
      When Admin Minh reactivates "Linh Tran" with reason "Appeal reviewed and approved"
      Then "Linh Tran"'s account status becomes "active"
      And a reactivation email is delivered to "linh@example.com" with delivery state "sent"
      And previously revoked refresh grants remain unusable
      And "Linh Tran" can sign in again and access her retained saved places and personal cap

    @AC-010
    Scenario: Reactivate a suspended unactivated business account back to pending activation
      Given Admin Minh is signed in as an active administrator
      And business "Saigon Craft" ("hello@saigoncraft.example") was suspended while in "pending_activation" with no activation timestamp
      When Admin Minh reactivates "Saigon Craft" with no reason
      Then "Saigon Craft"'s account status becomes "pending_activation" with no activation timestamp and no password
      And a reactivation email is delivered to "hello@saigoncraft.example" with delivery state "sent"
      And the prior revoked invitation remains unusable until an administrator reissues a new invitation

  Rule: BR-005 – Mandatory Suspension Reason, Optional Reactivation Reason, and Post-Commit Notification

    @AC-011
    Scenario Outline: Reject invalid suspension or reactivation reasons
      Given Admin Minh is signed in as an active administrator
      And managed account "Linh Tran" is in status "<status>"
      When Admin Minh submits "<action>" with reason <reason>
      Then the request is rejected with an RFC 9457 validation problem
      And "Linh Tran" remains in status "<status>" and no notification email is sent

      Examples:
        | status    | action     | reason              |
        | active    | suspend    | "" (blank)          |
        | active    | suspend    | 501 characters long |
        | suspended | reactivate | 501 characters long |

    @AC-012
    Scenario: Keep committed suspension when notification email delivery fails
      Given Admin Minh is signed in as an active administrator
      And active member "Linh Tran" ("linh@example.com") has an active session
      And the email provider is temporarily unavailable
      When Admin Minh suspends "Linh Tran" with reason "Terms violation"
      Then "Linh Tran"'s account status remains "suspended" and her existing session is revoked
      And the suspension action record persists delivery state "failed" with a safe error code visible on account inspection

    @AC-013
    Scenario Outline: Reject stale or conflicting status transitions with conflict error
      Given Admin Minh is signed in as an active administrator
      And managed account "Linh Tran" is currently "<status>"
      When Admin Minh submits "<action>" for "Linh Tran"
      Then the request is rejected with an RFC 9457 conflict problem
      And "Linh Tran" remains "<status>" with no new action record and no notification email

      Examples:
        | status             | action     |
        | suspended          | suspend    |
        | active             | reactivate |
        | pending_activation | reactivate |

    @AC-014
    Scenario: Serialize concurrent suspension attempts so only one commits
      Given Admin Minh and Admin Lan are both signed in as active administrators
      And member "Linh Tran" is currently "active"
      When Admin Minh and Admin Lan concurrently submit suspension for "Linh Tran" with valid reasons
      Then exactly one request succeeds and transitions "Linh Tran" to "suspended"
      And the competing request is rejected with an RFC 9457 conflict problem
      And only one suspension action record and notification email are produced

  Rule: BR-006 – Privacy and Member-Only Cap Protection

    @AC-015
    Scenario: Prevent administrators from modifying a member's personal spending cap
      Given Admin Minh is signed in as an active administrator
      And member "Linh Tran" belongs to a travel group with a personal spending cap of 1500000 VND
      When Admin Minh attempts to access or modify "Linh Tran"'s personal spending cap
      Then the backend denies the request
      And "Linh Tran"'s personal spending cap remains 1500000 VND
```

### Coverage

| Acceptance ID | Covers                                                                                   | Observable Outcome                                                                                                |
| ------------- | ---------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------- |
| AC-001        | `FR-001`, `BR-002`                                                                       | Keyword search, role/status filters, pagination cursor, empty result, and exclusion of `admin` accounts.          |
| AC-002        | `FR-001`, `FR-006`                                                                       | Unsupported filters (including role `admin`), non-positive page size, and malformed cursor return RFC 9457 error. |
| AC-003        | `FR-002`, `BR-006`                                                                       | Account inspection returns administrative metadata and history while excluding private interests, caps, secrets.  |
| AC-004        | `FR-006`                                                                                 | Vietnamese (default) and English rendering of labels, status chips, dialogs, delivery failures, and errors.       |
| AC-005        | `BR-001`, `FR-001`, `FR-002`, `FR-003`, `FR-004`, `FR-006`, Ineligible Caller row        | Signed-out, `member`, `business`, and suspended `admin` callers are denied without reading or modifying data.     |
| AC-006        | `BR-002`, `FR-002`, `FR-003`, `FR-004`, Admin Account row                                | Direct inspect, suspend (including self-suspend), and reactivate targeting an `admin` account are rejected.       |
| AC-007        | `BR-003`, `FR-003`, `FR-005`, Active → Suspend row                                       | Active member suspended with reason, sessions/tokens/streams revoked immediately, data retained, email sent.      |
| AC-008        | `BR-003`, `FR-003`, Pending Activation → Suspend row                                     | Pending business suspended with reason, `activated_at` stays null, open invitation revoked, email sent.           |
| AC-009        | `BR-004`, `FR-004`, `FR-005`, Suspended (`activated_at` non-null) → Reactivate row       | Previously active member restored to `active`, email sent, old grants stay revoked, new sign-in accesses data.    |
| AC-010        | `BR-004`, `FR-004`, Suspended (`activated_at` null) → Reactivate row                     | Unactivated business restored to `pending_activation`, email sent, prior revoked invitation remains unusable.     |
| AC-011        | `BR-005`, `FR-003`, `FR-004`, Invalid Reason rejection rows                              | Blank or >500-char suspension reason and >500-char reactivation reason rejected without state change or email.    |
| AC-012        | `BR-005`, `FR-003`, Post-Commit Email Failure                                            | Committed suspension and session revocation persist when email fails; `failed` delivery state and code recorded.  |
| AC-013        | `FR-003`, `FR-004`, Conflict rows (`Suspended → Suspend`, `Active/Pending → Reactivate`) | Stale or invalid status transitions return `409` RFC 9457 conflict without duplicate action records or emails.    |
| AC-014        | `FR-003`, Concurrency serialization rule                                                 | Concurrent suspensions on the same account commit once and reject the competing request with `409` conflict.      |
| AC-015        | `BR-006`, `FR-006`, PRD `FR-22` & `NFR-04`                                               | Administrators cannot view or alter a member's personal spending cap; cap remains solely member-controlled.       |

## 10. References

| Artifact / Section                                                                                                                                                                                                  | Role                                                                                                               |
| ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------ |
| [FEAT-010 Feature Record](feature.agenix.json)                                                                                                                                                                      | Owns feature ID, dependency on `FEAT-001`, pinned PRD requirements, and `NFR-04` allocation.                       |
| [PRD User Journeys](../../PRD.md#4-user-journeys), [Social and Administrative Controls](../../PRD.md#social-and-administrative-controls), [Verification and Operations](../../PRD.md#7-verification-and-operations) | Authoritative product requirements for `UJ-10`, `FR-20`, `FR-22`, and `NFR-04`.                                    |
| [Accounts and Access Domain](../../blueprint/domain-model.md#4-accounts-and-access)                                                                                                                                 | Owns account states, access eligibility, and account administration domain invariants.                             |
| [System Design](../../blueprint/system-design.md)                                                                                                                                                                   | Defines access revocation (including SSE streams), caching, and fitness functions `FF-01`/`FF-02`.                 |
| [Database Design (`accounts`, `refresh_grants`, Search Index, Data Retention)](../../blueprint/database-design.md#accounts)                                                                                         | Defines `accounts`, `auth_version`, `search_document`, `Account activation` invariant, and retention rules.        |
| [Token Lifecycle ADR (0010)](../../blueprint/decisions/0010-jwt-access-and-refresh-rotation.md)                                                                                                                     | Defines JWT access verification, refresh rotation/revocation, and suspension enforcement.                          |
| [HTTP Interface Conventions](../../blueprint/conventions/interfaces.convention.md)                                                                                                                                  | Defines OpenAPI contract-first, pagination, invalid-filter errors, RFC 9457, and cache rules.                      |
| [Security and Operations Conventions](../../blueprint/conventions/security.convention.md)                                                                                                                           | Defines access control, telemetry redaction, and secret protection rules.                                          |
| [Test Strategy](../../blueprint/test-strategy.md)                                                                                                                                                                   | Defines automated (`TS-02`, `TS-03`, `TS-09`) and real-boundary (`TS-06`, `TS-08`, `TS-10`, `TS-15`) verification. |
| [Global UI Design](../../blueprint/ui-design/README.md)                                                                                                                                                             | Defines bilingual localization, themes, status chips, confirmation dialogs, and WCAG 2.2 AA.                       |
| [FEAT-001 Specification](../FEAT-001/spec.md)                                                                                                                                                                       | Upstream dependency owning authentication, role boundaries (`BR-006`), and session lifecycle.                      |
| [FEAT-009 Specification](../FEAT-009/spec.md)                                                                                                                                                                       | Adjacent feature owning business invitation lifecycle and suspended-account eligibility checks.                    |
