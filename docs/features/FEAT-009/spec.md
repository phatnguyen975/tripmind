# Spec: Business Account Invitations

> **Status:** Approved  
> **Owner:** TripMind  
> **Revision:** 1  
> **Last Updated:** 2026-12-08

## 1. Context

FEAT-009 enables active administrators to provision business accounts and invite recipients by email so each recipient activates their account and sets their own password through a secure, expiring, single-use link. The [FEAT-009 feature record](feature.agenix.json) pins PRD `FR-20`, `FR-21`, `CON-06`, user journey `UJ-09`, and the feature's `NFR-04` allocation. The [Accounts and Access domain](../../blueprint/domain-model.md#4-accounts-and-access) owns account states and activation invariants, and [Database Design](../../blueprint/database-design.md#business_invitations) owns the `accounts` and `business_invitations` model.

This feature builds on completed [FEAT-001](../FEAT-001/spec.md), which establishes administrator authentication, canonical email uniqueness (`BR-001`), password strength rules (`BR-002`), access and role checks (`BR-006`), and the application session lifecycle. Downstream features [FEAT-013](../FEAT-013/feature.agenix.json) and [FEAT-016](../FEAT-016/feature.agenix.json) depend on working activated business accounts.

The following behavioral decisions were confirmed by the stakeholder on 2026-12-08:

- Invitation links expire 72 hours after issuance. Reissuing for the same pending business account requires a 60-second cooldown and allows at most 5 issuances in any trailing 24-hour window.
- Recipients may optionally upload an avatar image (JPEG, PNG, or WebP, up to 2 MiB) during activation, stored outside the database transaction in controlled media storage; omitting it keeps the default avatar.
- Successful activation automatically signs the business account in, replacing any existing browser session.
- Administrators can create business invitations, list provisioned business accounts with their latest invitation and delivery state (paginated and filterable), reissue invitations for pending business accounts, and explicitly revoke an open invitation without issuing a replacement.
- Provisioning rejects any canonical email already held by an existing TripMind account regardless of role or status.

`MUST`, `MUST NOT`, `SHOULD`, and `MAY` follow the PRD glossary. `BR`, `FR`, `NFR`, and `AC` identifiers below are local to FEAT-009; PRD and other feature identifiers are qualified explicitly.

## 2. Scope

### In Scope

- Administrator provisioning of a `pending_activation` `business` account using a unique canonical email and required display name, issuing the initial invitation and sending the activation email.
- Paginated, filterable administrator listing of provisioned business accounts with account status, latest invitation status, expiry, delivery state, and safe delivery error code.
- Administrator reissuance (resend/retry) of an invitation for an eligible `pending_activation` business account, revoking any open prior link.
- Administrator explicit revocation of an open invitation for a pending business account without issuing a replacement.
- Non-consuming inspection of an invitation link when a recipient opens the web activation form.
- Recipient activation with a recipient-chosen password and optional avatar upload, atomic account activation and token consumption, and automatic business sign-in.
- Bilingual user interface support in Vietnamese (default) and English.

### Out of Scope

- General account search, inspection, suspension, and reactivation across member and business accounts ([FEAT-010](../FEAT-010/feature.agenix.json)); FEAT-009 enforces current suspension status on eligibility checks.
- Business promotional post creation, editing, and moderation ([FEAT-016](../FEAT-016/feature.agenix.json)).
- Public business self-registration, Google sign-in or linking for businesses, and member interest profiles.
- Business password recovery follows the shared account rules in [FEAT-001](../FEAT-001/spec.md#4-business-rules).
- Deleting provisioned accounts, editing a business account's email or display name after creation, or changing a business avatar after activation.
- Returning raw invitation tokens in API responses, logs, traces, or persistent storage.

## 3. Actors and Flow

### Actors

- **Administrator:** An active account with role `admin` authenticated through FEAT-001. Creates business accounts, inspects invitation and delivery state, reissues invitations, and revokes open invitations.
- **Business Recipient:** An unauthenticated person holding a delivered invitation link. Opens the activation form, reviews the business display name and email, optionally uploads an avatar, sets a password, and receives an authenticated `business` session.
- **Ineligible Caller:** A signed-out visitor, a `member`, a `business` account, or a pending or suspended account (including a suspended administrator) attempting an administrative operation. Denied all authority.
- **Email Provider and Media Storage:** Deliver invitation emails and store optional validated business avatar images, respectively.

### Preconditions

- At least one active `admin` account exists from FEAT-001 initial setup.
- Email delivery is configured for invitation sending, and controlled media storage is configured when optional avatar upload is used.

### Main Flow

1. An active administrator enters a fresh canonical email address and nonblank display name and submits business account provisioning.
2. TripMind creates the `business` account in `pending_activation` with no password, creates a single-use invitation expiring in 72 hours, initiates email delivery, and records whether delivery succeeded (`sent`) or failed (`failed` with a safe error code).
3. The administrator can inspect provisioned business accounts and their latest invitation and delivery state in a paginated, filterable list, reissue an invitation for any `pending_activation` business account, or explicitly revoke an open invitation.
4. The business recipient opens the activation link from the email. TripMind validates the link without consuming it and renders the activation form with the business display name and email.
5. The recipient enters a compliant password, optionally attaches an avatar image, and submits activation.
6. TripMind validates the password and optional avatar (uploading a valid avatar outside the database transaction), atomically verifies eligibility and expiry, stores the password verifier and optional avatar URL, sets the account to `active`, consumes the invitation, and signs the business account in.

Section 9 covers denial, email collisions, delivery failure recovery, rate limits, revocation, expiration, replay, concurrency, suspended pending accounts, and avatar validation or upload errors.

## 4. Business Rules

- **BR-001 (Administrator-Only Provisioning and Management):** Only an account that FEAT-001 currently treats as an active `admin` MAY create a business account, list business invitations, reissue an invitation, or revoke an invitation. Signed-out callers, `member` accounts, `business` accounts, and pending or suspended accounts MUST be denied without reading or changing data. Caller-supplied role or administrator identifiers MUST NOT confer authority.
  _(Source: PRD `FR-20`, `FR-21`, `CON-06`; FEAT-001 `BR-006`.)_
- **BR-002 (Unique Business Identity and Absence of Default Passwords):** Each canonical email address MUST identify at most one TripMind account. Provisioning a business account MUST reject any canonical email already held by an existing account regardless of role or status, leaving the existing account unchanged. Every newly provisioned business account MUST start in `pending_activation` with role `business`, no password verifier, and no activation timestamp; TripMind MUST NOT generate, assign, or share a default password.
  _(Source: PRD `FR-21`, `CON-06`; Database Design under `accounts`; FEAT-001 `BR-001`; stakeholder decision on 2026-12-08.)_
- **BR-003 (Invitation Security, Lifetime, and Issuance Limits):** Each invitation MUST use a cryptographically secure, single-use token whose raw value is never persisted. An invitation MUST expire exactly 72 hours after issuance (`clock >= expires_at` is expired). At most one open (unconsumed and unrevoked) invitation MAY exist for a business account at any time; issuing a replacement MUST revoke any open prior invitation atomically under the account lock. Reissuing for a `pending_activation` business account MUST enforce at least 60 seconds since the previous issuance for that account and at most 5 issuances for that account within the trailing 24 hours.
  _(Source: PRD `FR-21`; System Design under Capacity, Recovery and Release; Database Design under `business_invitations`; stakeholder decision on 2026-12-08.)_
- **BR-004 (Non-Consuming Inspection and Atomic Single-Use Activation):** Opening or inspecting an invitation link MUST NOT consume or revoke it. Activation MUST succeed only when the invitation is unconsumed, unrevoked, and unexpired and the target account is a `business` account in `pending_activation`. Storing the password verifier and optional avatar URL, activating the account, and consuming the invitation MUST commit atomically so at most one concurrent activation succeeds and any replay is rejected.
  _(Source: PRD `FR-21`; Domain Model Section 4; Database Design under `business_invitations`.)_
- **BR-005 (Recipient-Chosen Password and Optional Avatar):** The recipient MUST set an initial password satisfying FEAT-001 `BR-002` (8 to 128 characters, including at least one uppercase letter, one lowercase letter, one digit, and one special character). Providing an avatar is optional; when provided, it MUST be a validated JPEG, PNG, or WebP image of at most 2 MiB uploaded to controlled media storage outside the database transaction. When omitted, the account MUST keep no custom avatar URL and use the default avatar. Validation or upload failure MUST leave an otherwise live invitation usable and the account pending.
  _(Source: PRD `FR-21`; FEAT-001 `BR-002`; Database Design under `business_invitations`; stakeholder decision on 2026-12-08.)_
- **BR-006 (Invitation Confidentiality):** Raw invitation tokens MUST be delivered only to the provisioned business email address through the email provider and MUST NOT appear in API responses, structured logs, traces, or persistent storage. Rejected inspection or activation attempts for unknown, malformed, expired, revoked, consumed, or ineligible-account tokens MUST NOT disclose whether an unknown token corresponds to a suspended account or expose sensitive account data.
  _(Source: PRD `NFR-08`; Security and Operations Conventions; Database Design under `business_invitations`.)_

## 5. Functional Requirements

- **FR-001 (Create Business Account and Initial Invitation):** When an active administrator submits a valid canonical email address (up to 254 characters) and a nonblank display name (trimmed, 1 to 120 characters) unused by any existing account, the backend MUST create the `business` account in `pending_activation` with no password, create its initial 72-hour invitation with delivery state `pending`, initiate email delivery with the activation link, record the delivery outcome (`sent` or `failed` with a safe error code), and return the business account and invitation metadata without the raw token. Invalid inputs or conflicting emails MUST be rejected with an RFC 9457 problem without creating or modifying any account.
  _(Source: `BR-001`, `BR-002`, `BR-003`, `BR-006`; PRD `FR-20`, `FR-21`.)_
- **FR-002 (Record and Surface Delivery Failures):** When email delivery fails during creation or reissuance, the backend MUST preserve the `pending_activation` business account, persist `delivery_state = failed` and a safe `delivery_error_code` on the invitation, and expose that delivery failure state to administrators so they can retry via reissuance. Delivery failure MUST NOT expose provider credentials or raw tokens.
  _(Source: System Design under Access and Caching; Database Design under `business_invitations`; `FR-001`, `FR-004`.)_
- **FR-003 (List Business Invitations With Pagination and Filters):** The backend MUST allow an active administrator to retrieve a paginated list of provisioned business accounts showing account identity, display name, email, account status, latest invitation identity, effective invitation status (`open`, `expired`, `consumed`, `revoked`), expiry time, delivery state, delivery error code when failed, and next reissue eligibility time. The operation MUST support filtering by status, return an empty list when no records match, and reject unsupported filter values or invalid pagination parameters with an RFC 9457 problem.
  _(Source: `BR-001`, `BR-006`; PRD `FR-20`; HTTP Interface Conventions.)_
- **FR-004 (Reissue Business Invitation):** When an active administrator requests reissuance for a `pending_activation` `business` account and `BR-003` issuance limits permit it, the backend MUST atomically revoke any open prior invitation for that account, issue a new 72-hour invitation, initiate email delivery with the new activation link, record the delivery outcome (`sent` or `failed` with a safe error code), and return the updated invitation metadata without the raw token. If the target does not exist, is not a `business` account, is `active` or `suspended`, or exceeds the 60-second cooldown or 5-per-24-hour issuance limit, the backend MUST reject the request with an RFC 9457 problem (including retry timing on rate limits) and leave any existing open invitation unchanged.
  _(Source: `BR-001`, `BR-003`, `BR-006`; Database Design under `business_invitations`; PRD `FR-20`.)_
- **FR-005 (Revoke Open Business Invitation):** When an active administrator requests revocation of an open invitation for a `pending_activation` `business` account, the backend MUST mark that invitation `revoked` so it can no longer be inspected or used for activation, while keeping the business account in `pending_activation` eligible for future reissuance. Revoking a nonexistent, already-revoked, expired, or consumed invitation, or targeting a non-pending business account, MUST be rejected with an RFC 9457 problem without changing account status.
  _(Source: `BR-001`, `BR-003`; stakeholder decision on 2026-12-08.)_
- **FR-006 (Inspect Invitation Link):** When a recipient opens an activation link, the backend MUST validate the token without altering invitation state. If the invitation is open and unexpired and the account is a `pending_activation` `business`, the backend MUST return the business display name, canonical email, and expiry time for the activation form. Otherwise, the backend MUST reject inspection with an RFC 9457 problem distinguishing an expired link from an invalid or unusable link without leaking sensitive account state.
  _(Source: `BR-004`, `BR-006`; Database Design under `business_invitations`.)_
- **FR-007 (Activate Business Account and Sign In):** When a recipient submits a valid activation token, a compliant password, and an optional avatar image, the backend MUST validate the password and optional avatar first, uploading a valid avatar to controlled media storage outside the database transaction. The backend MUST then lock the pending account and invitation, reverify `BR-004` guards, store the Argon2id password verifier and optional avatar URL, set `status = active` and `activated_at`, mark the invitation `consumed_at`, and issue a new TripMind session (access token and refresh cookie) for the activated `business` account.
  _(Source: `BR-004`, `BR-005`; FEAT-001 `FR-005`, `FR-006`; Token Lifecycle ADR; stakeholder decision on 2026-12-08.)_
- **FR-008 (Preserve Live Invitation on Recoverable Activation Failure):** When activation fails due to a non-compliant password, invalid avatar format or size, or media upload unavailability, the backend MUST leave the account in `pending_activation` and MUST NOT consume or revoke the live invitation, enabling correction and retry before expiry. When activation fails after upload because the invitation became consumed, revoked, or expired or the account became ineligible, the backend MUST reject activation without issuing a session and MUST NOT attach the uploaded avatar to the account.
  _(Source: `BR-004`, `BR-005`; Database Design under `business_invitations`.)_
- **FR-009 (Replace Active Browser Session After Activation):** When activation succeeds in a browser holding an existing TripMind session, the web application MUST replace the prior session state with the newly activated `business` session and open the account destination showing the `business` role without member-only sections. Failed activation MUST NOT grant a `business` session.
  _(Source: FEAT-001 `FR-006` and UI Design; stakeholder decision on 2026-12-08.)_
- **FR-010 (Enforce Backend Access, Cache, and Localization Rules):** All FEAT-009 endpoints MUST enforce `BR-001` and `BR-006`, return RFC 9457 problems on errors, and exclude protected responses from shared caches. Administrator invitation management screens and the recipient activation flow MUST render in Vietnamese (default) and English with localized labels, status indicators, validation feedback, and recovery guidance.
  _(Source: `BR-001`, `BR-006`; PRD `FR-20`; HTTP Interface Conventions; Global UI Design.)_

## 6. State Transitions

### Business Account Access

`Pending Activation` holds a provisioned business account without credentials. `Active` permits email/password sign-in as a `business` account. `Suspended` is entered and exited under [FEAT-010](../FEAT-010/feature.agenix.json) and blocks all invitation and activation transitions here.

| From State                         | Event                                      | Guard                                                              | Outcome                      | Observable Effect                                                                     |
| ---------------------------------- | ------------------------------------------ | ------------------------------------------------------------------ | ---------------------------- | ------------------------------------------------------------------------------------- |
| No Account                         | Admin provisions business                  | Active `admin`, valid display name, unused canonical email         | Accepted: Pending Activation | Creates `business` account with no password and issues initial invitation.            |
| No Account                         | Admin provisions business                  | Caller ineligible or input invalid                                 | Rejected: No Account         | Returns RFC 9457 problem; no account or invitation created.                           |
| Existing Account (Any Role/Status) | Admin provisions business                  | Canonical email already exists                                     | Rejected: Unchanged          | Returns conflict problem; existing account, role, status, and credentials preserved.  |
| Pending Activation                 | Recipient submits activation               | Open unexpired invitation, compliant password, valid/absent avatar | Accepted: Active             | Stores password hash and optional avatar URL, sets `activated_at`, signs business in. |
| Pending Activation                 | Recipient submits activation               | Password/avatar invalid or avatar upload unavailable               | Rejected: Pending Activation | Returns recoverable error; live invitation remains usable and no session is issued.   |
| Pending Activation                 | Recipient submits activation               | Invitation expired, revoked, consumed, or unknown                  | Rejected: Pending Activation | Returns unusable-link problem; no password stored and no session issued.              |
| Pending Activation                 | Sign in by email/password                  | Account is not active                                              | Rejected: Pending Activation | Denied under FEAT-001; no session issued.                                             |
| Active                             | Admin reissues or revokes                  | Account is already active                                          | Rejected: Active             | Returns conflict problem; no invitation issued or altered.                            |
| Active                             | Recipient inspects/activates link          | Account is already active                                          | Rejected: Active             | Returns unusable-link problem; credentials and sessions remain unchanged.             |
| Suspended                          | Admin reissues/revokes or inspect/activate | Account is suspended                                               | Rejected: Suspended          | Denied; no invitation issued, no activation, no session.                              |

### Business Invitation Lifecycle

An invitation record has lifecycle state `Open`, `Expired`, `Revoked`, or `Consumed`, plus delivery tracking (`pending`, `sent`, or `failed`). `Expired` is determined from `clock >= expires_at` on an unconsumed, unrevoked invitation.

| From State                 | Event                           | Guard                                                               | Outcome                                                             | Observable Effect                                                                |
| -------------------------- | ------------------------------- | ------------------------------------------------------------------- | ------------------------------------------------------------------- | -------------------------------------------------------------------------------- |
| No Invitation              | Provision business account      | `BR-001`–`BR-003` pass                                              | Accepted: Open (`pending` → `sent` or `failed`)                     | Persists invitation with 72-hour deadline and records mail delivery outcome.     |
| Open                       | Recipient inspects link         | Clock < `expires_at` and account is `Pending Activation`            | Accepted: Open                                                      | Returns display name, email, and expiry; invitation remains unconsumed.          |
| Open                       | Recipient submits activation    | Clock < `expires_at`, account `Pending Activation`, `BR-005` passes | Accepted: Consumed                                                  | Atomically sets `consumed_at`, activates account, and issues business session.   |
| Open                       | Admin reissues invitation       | Account `Pending Activation` and `BR-003` limits pass               | Accepted: Prior → Revoked; New → Open (`pending` → `sent`/`failed`) | Prior link becomes unusable immediately; replacement 72-hour link sent by email. |
| Open                       | Admin reissues invitation       | Cooldown (60 s) or 24-hour cap (5 issuances) exceeded               | Rejected: Open                                                      | Returns rate-limit problem with retry time; existing open link stays usable.     |
| Open                       | Admin revokes invitation        | Active `admin` and account `Pending Activation`                     | Accepted: Revoked                                                   | Sets `revoked_at`; link cannot inspect or activate; account remains pending.     |
| Open                       | Deadline reached                | Clock >= `expires_at`                                               | Effective: Expired                                                  | Inspection and activation rejected as expired; eligible for admin reissuance.    |
| Expired or Revoked         | Admin reissues invitation       | Account `Pending Activation` and `BR-003` limits pass               | Accepted: New → Open (`pending` → `sent` or `failed`)               | Issues replacement 72-hour invitation and records delivery outcome.              |
| Expired, Revoked, Consumed | Recipient inspects or activates | Invitation is unusable                                              | Rejected: Unchanged                                                 | Returns RFC 9457 problem (expired vs unusable); no activation or session.        |
| Expired, Revoked, Consumed | Admin revokes invitation        | Invitation is not open                                              | Rejected: Unchanged                                                 | Returns conflict problem; invitation and account states remain unchanged.        |

Unlisted state/event combinations MUST be rejected without changing state. Competing operations on the same business account serialize under the account lock: at most one concurrent provisioning succeeds for a canonical email, at most one concurrent activation succeeds for a live invitation, a committed revocation or reissuance rejects a racing activation using the prior token, and a committed activation rejects a racing revocation or reissuance.

## 7. Non-Functional Requirements

### NFR-001: Automated Access, Lifecycle, and Concurrency Verification

Unit, HTTP contract, and isolated PostgreSQL integration suites MUST run without external network calls and verify administrator-only authorization, canonical email uniqueness, absence of default passwords, 72-hour expiry boundaries, non-consuming inspection, single-use activation, explicit revocation, reissuance replacement and rate limits, delivery-failure recovery, suspended-account denial, optional avatar validation, pagination and invalid-filter errors, and concurrent races.

- **Source/Need:** PRD `NFR-04`, FEAT-009 quality allocation, System Design `FF-01`, and Test Strategy `TS-02`, `TS-03`, and `TS-09`.
- **Assessment Basis:** Execute deterministic clock tests, fake email and media storage adapters, and disposable PostgreSQL 18 concurrency suites verifying HTTP RFC 9457 responses and committed state.

### NFR-002: Credential, Token, and Error Confidentiality

Persistent storage, HTTP responses, structured logs, and traces MUST NOT retain or expose raw invitation tokens, raw passwords, password hashes, or email and media provider secrets. Protected administrator and session responses MUST be excluded from shared caches.

- **Source/Need:** PRD `NFR-08`, Security and Operations Conventions, and HTTP Interface Conventions.
- **Assessment Basis:** Inspect create, list, reissue, revoke, inspect, activate, and error responses, cache directives, database rows, and telemetry emitted during synthetic test runs.

### NFR-003: Real-Boundary Acceptance and Exposure Isolation

Before public exposure, the release candidate MUST demonstrate administrator provisioning, list filtering, delivery-failure retry, reissuance, revocation, and recipient activation (with and without optional avatar) through the React web application, Go HTTP API, and PostgreSQL using synthetic accounts, together with real external invitation email delivery and controlled media storage in an authorized isolated environment. Unfinished behavior MUST remain confined to isolated development, CI, or authorized release verification environments until separate release authorization is granted.

- **Source/Need:** PRD `NFR-05`, System Design `FF-01` and `FF-04`, and Test Strategy `TS-06`, `TS-08`, `TS-10`, and `TS-15`.
- **Assessment Basis:** Record the tested revision, environment, Chromium journey results, WCAG 2.2 AA accessibility and 320–1440 CSS px responsive checks in Vietnamese and English (Light and Dark themes), direct API denial checks, and verified external email and avatar storage handoffs.

## 8. Technical Constraints

- **Shared Persistence Model:** Reuse the existing `accounts` table from FEAT-001 and add the `business_invitations` table with unique `token_digest`, mutually exclusive `consumed_at` and `revoked_at`, and at most one open invitation per account via additive Goose migrations compatible with overlapping releases. _(Source: Database Design under `accounts` and `business_invitations`; PostgreSQL Data Conventions.)_
- **Out-of-Transaction Provider I/O:** Commit invitation state before calling the email provider, and upload validated optional avatars to controlled media storage outside the database transaction; recheck eligibility and expiry inside the activation commit transaction. _(Source: Database Design under `business_invitations`; PostgreSQL Data Conventions.)_
- **Authentication and Password Reuse:** Reuse FEAT-001's Argon2id password verifier budget, short-lived HS256 JWT access tokens, and host-only `HttpOnly`/`Secure`/`SameSite=Strict` refresh cookie lifecycle. _(Source: ADR 0008; ADR 0010; FEAT-001 spec.)_
- **Contract-First HTTP Definition:** Author and validate all FEAT-009 endpoints, pagination, filter errors, and RFC 9457 problem types in `docs/contracts/openapi.yaml` before consumer implementation. _(Source: PRD `FR-20`; HTTP Interface Conventions; Codebase Design `CV-01`.)_

## 9. Acceptance Criteria

```gherkin
Feature: Business Account Invitations

  @AC-001
  Scenario: Provision a business account, inspect the link, and activate with an optional avatar
    Given Admin Minh is signed in as an active administrator
    And no TripMind account uses "hello@saigoncraft.example"
    When Admin Minh creates a business account named "Saigon Craft Coffee" for "hello@saigoncraft.example"
    Then a pending business account is created with no password
    And an invitation email with a 72-hour activation link is delivered to "hello@saigoncraft.example"
    And the invitation delivery state is recorded as sent
    When the recipient opens the activation link
    Then the activation form displays "Saigon Craft Coffee" and "hello@saigoncraft.example"
    When the recipient uploads a 500 KiB PNG avatar, enters password "Craft#2026!", and submits activation
    Then the account becomes active with the uploaded avatar URL
    And the recipient is automatically signed in as a business account
    And the business account can sign in later with "hello@saigoncraft.example" and "Craft#2026!"

  @AC-002
  Scenario: Activate a business account without providing an avatar
    Given an active administrator issued a live invitation for pending business "Ben Thanh Roastery"
    When the recipient submits activation with password "Roast#2026!" and no avatar
    Then the business account becomes active with the default avatar
    And the recipient is signed in as a business account

  @AC-003
  Scenario: Surface email delivery failure and recover by reissuing an invitation
    Given Admin Minh is signed in as an active administrator
    And the email provider is temporarily unavailable
    When Admin Minh creates a business account named "District 1 Tea" for "tea@d1.example"
    Then the business account remains in pending activation
    And the latest invitation records delivery state failed with a safe error code
    When the email provider recovers and Admin Minh reissues the invitation after the cooldown
    Then the failed invitation is revoked and a replacement 72-hour invitation is sent to "tea@d1.example"
    And the latest invitation records delivery state sent

  @AC-004
  Scenario: List, paginate, and filter business invitations
    Given Admin Minh has provisioned three business accounts with one open sent, one delivery failed, and one active consumed invitation
    When Admin Minh lists business invitations with page size 2
    Then the first page returns 2 records and a cursor for the remaining record
    When Admin Minh filters the list for failed deliveries
    Then only the delivery-failed business invitation is returned with its delivery error code
    When Admin Minh filters for revoked invitations when none exist
    Then an empty list is returned without an error

  @AC-005
  Scenario Outline: Reject invalid list filters or pagination parameters
    Given Admin Minh is signed in as an active administrator
    When Admin Minh requests the business invitations list with <parameter>
    Then the request is rejected with an RFC 9457 validation problem

    Examples:
      | parameter                   |
      | an unsupported status value |
      | a non-positive page size    |
      | a malformed cursor          |

  @AC-006
  Scenario: Replace an existing browser session upon business activation
    Given Linh is currently signed in as an active member in the browser
    And a live business invitation exists for "Saigon Craft Coffee"
    When the recipient completes activation for "Saigon Craft Coffee" in that browser
    Then the browser session is replaced by the activated business account
    And the account view displays the business role without member interest controls

  @AC-007
  Scenario: Display administrator and activation flows in Vietnamese and English
    Given Admin Minh opens the business invitations workspace and a recipient opens a live activation link
    When the user views the screens in Vietnamese and switches to English
    Then labels, status indicators, validation feedback, and recovery actions render in the selected language

  Rule: BR-001 – Administrator-Only Provisioning and Management

    @AC-008
    Scenario Outline: Deny non-administrator and ineligible callers on administrative operations
      Given a caller who is <caller>
      When the caller attempts <operation>
      Then the request is denied with an RFC 9457 authorization problem
      And no business account or invitation is read or changed

      Examples:
        | caller                                  | operation                       |
        | signed out                              | creating a business account     |
        | an active member                        | listing business invitations    |
        | an active business account              | reissuing a business invitation |
        | a suspended administrator               | revoking a business invitation  |
        | an active member asserting role "admin" | creating a business account     |

  Rule: BR-002 – Unique Business Identity and Absence of Default Passwords

    @AC-009
    Scenario Outline: Reject invalid business provisioning inputs
      Given Admin Minh is signed in as an active administrator
      When Admin Minh submits business provisioning with display name <name> and email <email>
      Then the request is rejected with an RFC 9457 validation problem
      And no account or invitation email is created

      Examples:
        | name                   | email                 |
        | ""                     | "fresh@biz.example"   |
        | "   "                  | "fresh@biz.example"   |
        | a 121-character string | "fresh@biz.example"   |
        | "Saigon Craft Coffee"  | ""                    |
        | "Saigon Craft Coffee"  | "not-an-email"        |
        | "Saigon Craft Coffee"  | a 255-character email |

    @AC-010
    Scenario Outline: Reject provisioning for any canonical email already held by an account
      Given an existing <existing_account> holds canonical email "owner@tripmind.example"
      And Admin Minh is signed in as an active administrator
      When Admin Minh provisions a business account with email "  OWNER@TripMind.Example  "
      Then the request is rejected with an RFC 9457 conflict problem
      And the existing account retains its original role, status, and credentials
      And no business invitation is created

      Examples:
        | existing_account         |
        | active member            |
        | expired pending member   |
        | suspended member         |
        | pending business account |
        | active business account  |
        | active administrator     |

    @AC-011
    Scenario: Deny sign-in before activation with no default password
      Given Admin Minh created pending business account "Saigon Craft Coffee" for "hello@saigoncraft.example"
      When a caller attempts email and password sign-in for "hello@saigoncraft.example" before activation
      Then sign-in is rejected and no session is issued

  Rule: BR-003 – Invitation Security, Lifetime, and Issuance Limits

    @AC-012
    Scenario: Expire a business invitation at the 72-hour boundary and allow reissuance
      Given Admin Minh issued an invitation for "Saigon Craft Coffee" at 2026-12-08 09:00 UTC
      When the clock reaches 2026-12-11 09:00 UTC
      Then inspecting or submitting that invitation is rejected as expired
      And the business account remains in pending activation
      When Admin Minh reissues the invitation at 2026-12-11 09:05 UTC
      Then a new invitation valid until 2026-12-14 09:05 UTC is sent and can activate the account

    @AC-013
    Scenario: Revoke the prior open invitation when reissuing a replacement
      Given pending business "Saigon Craft Coffee" has an open invitation "link-1"
      When Admin Minh reissues the invitation after the 60-second cooldown, producing "link-2"
      Then inspecting or submitting "link-1" is rejected as unusable
      And submitting "link-2" activates "Saigon Craft Coffee"

    @AC-014
    Scenario: Enforce the 60-second cooldown on invitation reissuance
      Given Admin Minh issued an invitation for pending business "Saigon Craft Coffee" 20 seconds ago
      When Admin Minh attempts to reissue immediately
      Then the request is rejected with a rate-limit problem stating when reissuance is next permitted
      And the existing open invitation remains usable

    @AC-015
    Scenario: Enforce the 5-per-24-hour issuance limit on invitation reissuance
      Given pending business "Saigon Craft Coffee" has already received 5 invitations within the trailing 24 hours
      When Admin Minh attempts a 6th issuance before the oldest issuance leaves the 24-hour window
      Then the request is rejected with a rate-limit problem stating when reissuance is next permitted
      And the 5th open invitation remains usable

    @AC-016
    Scenario: Explicitly revoke an open invitation and reject revoking non-open invitations
      Given pending business "Saigon Craft Coffee" has an open invitation "link-1"
      When Admin Minh revokes "link-1"
      Then "link-1" is rejected for inspection and activation
      And "Saigon Craft Coffee" remains in pending activation and can later receive a reissued invitation
      When Admin Minh attempts to revoke "link-1" again
      Then the request is rejected with an RFC 9457 conflict problem

    @AC-017
    Scenario Outline: Reject reissuance for ineligible target accounts
      Given Admin Minh is signed in as an active administrator
      And the target account is <target>
      When Admin Minh requests invitation reissuance for that target
      Then the request is rejected with an RFC 9457 problem
      And no invitation is issued

      Examples:
        | target                       |
        | an active business account   |
        | a suspended pending business |
        | an active member account     |
        | a nonexistent account        |

  Rule: BR-004 – Non-Consuming Inspection and Atomic Single-Use Activation

    @AC-018
    Scenario: Allow repeated inspection of a live invitation before submission
      Given pending business "Saigon Craft Coffee" has a live invitation
      When the recipient opens the activation link twice in succession
      Then both inspections return "Saigon Craft Coffee" and "hello@saigoncraft.example"
      And the recipient can still complete activation with that same link

    @AC-019
    Scenario: Permit at most one activation on replay or concurrent submission
      Given pending business "Saigon Craft Coffee" has a live invitation
      When two valid activation submissions arrive concurrently for that invitation
      Then exactly one submission activates the account and issues a business session
      And the competing submission is rejected as unusable
      When the consumed invitation is submitted again later
      Then it is rejected without altering the account password or sessions

    @AC-020
    Scenario: Reject inspection and activation when the pending business is suspended
      Given pending business "Saigon Craft Coffee" has an invitation "link-1"
      When an administrator suspends "Saigon Craft Coffee" before activation
      Then inspecting or submitting "link-1" is rejected and no session is issued

    @AC-021
    Scenario: Serialize concurrent revocation and activation on an open invitation
      Given pending business "Saigon Bistro" has an open invitation "link-2"
      When Admin Minh revokes "link-2" concurrently with an activation submission carrying an optional avatar
      Then at most one transition commits
      And if revocation commits first, activation is rejected without issuing a session or attaching the avatar

  Rule: BR-005 – Recipient-Chosen Password and Optional Avatar

    @AC-022
    Scenario Outline: Reject non-compliant passwords while preserving a live invitation
      Given pending business "Saigon Craft Coffee" has a live invitation
      When the recipient submits activation with password <password>
      Then activation is rejected with an RFC 9457 validation problem
      And the account remains in pending activation
      And submitting again with "Craft#2026!" succeeds using the same invitation

      Examples:
        | password               |
        | "Ab1!xyz"              |
        | "craft2026!"           |
        | "CRAFT2026!"           |
        | "CraftPass!"           |
        | "Craft2026"            |
        | a 129-character string |

    @AC-023
    Scenario Outline: Reject invalid avatars or storage failure while preserving a live invitation
      Given pending business "Saigon Craft Coffee" has a live invitation
      When the recipient submits activation with password "Craft#2026!" and <avatar_condition>
      Then activation is rejected with an RFC 9457 problem
      And the account remains in pending activation without a stored password or avatar
      And the recipient can retry activation with the same live invitation

      Examples:
        | avatar_condition                 |
        | an SVG image file                |
        | a 2.5 MiB PNG image file         |
        | a valid PNG while storage fails  |

  Rule: BR-006 – Invitation Confidentiality

    @AC-024
    Scenario: Exclude raw invitation tokens from administrative responses
      Given Admin Minh is signed in as an active administrator
      When Admin Minh creates a business account, lists business invitations, and reissues the invitation
      Then none of the responses contain the raw invitation token

    @AC-025
    Scenario: Return non-leaking errors for unknown or suspended-account tokens
      Given a suspended pending business account has an invitation token
      When an unauthenticated caller inspects an unknown token and inspects the suspended account's token
      Then both requests are rejected with an unusable-link problem
      And neither response discloses the account's suspension state, email address, or display name
```

### Coverage

| Acceptance ID | Covers                                                                  | Observable Outcome                                                                                               |
| ------------- | ----------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------- |
| AC-001        | FR-001, FR-006, FR-007, FR-009, Business Account & Invitation main rows | Provisioning, link inspection, activation with avatar, auto sign-in, and subsequent password sign-in succeed.    |
| AC-002        | FR-007, BR-005                                                          | Activation without an avatar succeeds and retains the default avatar.                                            |
| AC-003        | FR-001, FR-002, FR-004, Invitation Delivery Failed → Revoked / New Open | Failed email delivery stays visible on the pending business and recovers via reissuance.                         |
| AC-004        | FR-003, FR-010                                                          | Paginated, filterable listing shows latest invitation/delivery state and returns empty results without error.    |
| AC-005        | FR-003, FR-010                                                          | Unsupported filters and invalid pagination return RFC 9457 validation problems.                                  |
| AC-006        | FR-009                                                                  | Completing business activation replaces an existing browser session and opens the business account view.         |
| AC-007        | FR-010                                                                  | Admin and recipient screens localize copy, statuses, and errors in Vietnamese and English.                       |
| AC-008        | BR-001, FR-001, FR-003, FR-004, FR-005, FR-010, Ineligible Caller row   | Signed-out, member, business, suspended admin, and spoofed-role callers are denied with no data read or written. |
| AC-009        | BR-002, FR-001, Invalid Provisioning Input row                          | Blank/oversized display names and missing/malformed/oversized emails are rejected with no account created.       |
| AC-010        | BR-002, FR-001, Existing Account Conflict row                           | Existing canonical emails across all roles and statuses are rejected and preserved unchanged.                    |
| AC-011        | BR-002, FR-001, Pending Sign-In row                                     | Pending business accounts have no default password and cannot sign in before activation.                         |
| AC-012        | BR-003, FR-004, FR-006, Open → Expired → New Open                       | Invitations expire at 72 hours (`clock >= expires_at`) and can be replaced by admin reissuance.                  |
| AC-013        | BR-003, FR-004, Open → Revoked / New Open                               | Reissuance immediately revokes the prior open link while the replacement link activates the account.             |
| AC-014        | BR-003, FR-004, Rate-Limit Cooldown Rejected row                        | 60-second cooldown rejects rapid reissues with retry timing and preserves the existing open link.                |
| AC-015        | BR-003, FR-004, Rate-Limit 24-Hour Cap Rejected row                     | 5-per-24-hour cap rejects excess reissues with retry timing and preserves the existing open link.                |
| AC-016        | BR-003, FR-005, Open → Revoked and Non-Open Revoke Rejected rows        | Explicit revocation disables an open link while keeping the account pending; revoking non-open links conflicts.  |
| AC-017        | BR-003, FR-004, Active/Suspended/Invalid Reissue Rejected rows          | Reissuance is denied for active, suspended, non-business, and nonexistent accounts.                              |
| AC-018        | BR-004, FR-006, FR-007, Open Inspect row                                | Repeated link inspection does not consume the invitation before submission.                                      |
| AC-019        | BR-004, FR-007, Open → Consumed and Consumed Replay rows                | Concurrent activation allows exactly one success and later replays are rejected without altering credentials.    |
| AC-020        | BR-004, FR-006, FR-007, Suspended Account Rejected row                  | Suspended pending business accounts cannot inspect or activate an invitation and receive no session.             |
| AC-021        | BR-004, FR-007, FR-008, Concurrent Revoke vs Activate row               | Concurrent revoke and activate serialize cleanly; a revoked link neither activates nor attaches an avatar.       |
| AC-022        | BR-005, FR-007, FR-008, Recoverable Password Error row                  | Non-compliant passwords are rejected while leaving the live invitation usable for correction.                    |
| AC-023        | BR-005, FR-007, FR-008, Recoverable Avatar Error row                    | Unsupported avatar type, > 2 MiB size, or upload failure rejects activation while keeping the live link usable.  |
| AC-024        | BR-006, FR-001, FR-003, FR-004, FR-010                                  | Create, list, and reissue HTTP responses exclude raw invitation tokens.                                          |
| AC-025        | BR-006, FR-006, FR-010                                                  | Unknown and suspended-account tokens return non-leaking unusable-link errors without sensitive account details.  |

## 10. References

| Artifact / Section                                                                                                                                                                                                                                         | Role                                                                                                                   |
| ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------- |
| [FEAT-009 Feature Record](feature.agenix.json)                                                                                                                                                                                                             | Feature scope, priority, dependency on FEAT-001, pinned PRD targets, and `NFR-04` quality allocation.                  |
| [PRD User Journeys](../../PRD.md#4-user-journeys) and [Social and Administrative Controls](../../PRD.md#social-and-administrative-controls)                                                                                                                | `UJ-09`, `FR-20` API behavior, and `FR-21` business invitation requirements.                                           |
| [PRD Agent and Data Constraints](../../PRD.md#6-agent-and-data-constraints) and [Verification and Operations](../../PRD.md#7-verification-and-operations)                                                                                                  | `CON-06` privileged provisioning, `NFR-04` automated coverage, `NFR-05` delivery, and `NFR-08` secrecy.                |
| [Domain Model Context Map](../../blueprint/domain-model.md#3-context-map) and [Accounts and Access](../../blueprint/domain-model.md#4-accounts-and-access)                                                                                                 | Shared account terminology, business activation invariants, and access boundaries.                                     |
| [System Design Access and Caching](../../blueprint/system-design.md#access-and-caching) and [Capacity, Recovery and Release](../../blueprint/system-design.md#capacity-recovery-and-release)                                                               | Privileged provisioning, visible delivery failure retry, and invitation rate-limit safeguards.                         |
| [Database Design Accounts and Authentication](../../blueprint/database-design.md#accounts-and-authentication) and [`business_invitations`](../../blueprint/database-design.md#business_invitations)                                                        | Shared `accounts` constraints, `business_invitations` lifecycle, and out-of-transaction avatar upload.                 |
| [ADR 0008](../../blueprint/decisions/0008-token-authentication-and-rbac.md) and [ADR 0010](../../blueprint/decisions/0010-jwt-access-and-refresh-rotation.md)                                                                                              | Current-state RBAC verification, HS256 access tokens, opaque refresh cookies, and Argon2id hashing.                    |
| [FEAT-001 Behavior Specification](../FEAT-001/spec.md)                                                                                                                                                                                                     | Inherited email uniqueness (`BR-001`), password policy (`BR-002`), access checks (`BR-006`), and sessions.             |
| [FEAT-010](../FEAT-010/feature.agenix.json), [FEAT-013](../FEAT-013/feature.agenix.json), and [FEAT-016](../FEAT-016/feature.agenix.json) Feature Records                                                                                                  | Adjacent account suspension (`FEAT-010`) and downstream business-account consumers (`FEAT-013`, `FEAT-016`).           |
| [Codebase Design Capability Ownership](../../blueprint/codebase-design.md#capability-ownership)                                                                                                                                                            | `accounts` backend capability, web feature ownership, and OpenAPI contract boundary (`CV-01`).                         |
| [HTTP Interface](../../blueprint/conventions/interfaces.convention.md#rules), [PostgreSQL Data](../../blueprint/conventions/data.convention.md#rules), and [Security and Operations](../../blueprint/conventions/security.convention.md#rules) Conventions | RFC 9457 errors, pagination/filters, transaction locking, and credential/log confidentiality rules.                    |
| [Global UI Design](../../blueprint/ui-design/README.md) and [Test Strategy](../../blueprint/test-strategy.md)                                                                                                                                              | Bilingual localization, WCAG 2.2 AA accessibility checks, and `TS-02`/`TS-03`/`TS-06`/`TS-08`/`TS-09`/`TS-10`/`TS-15`. |
