# TripMind — Database Design

The Application Store uses PostgreSQL 18 on Neon. Use the same major version for integration tests. This design follows the [Product Proposal](../PROPOSAL.md), [PRD](../PRD.md), [Feature Catalog](../features/catalog.agenix.json), [Domain Model](domain-model.md), [System Design](system-design.md), and [Technology Stack](tech-stack.md).

## Data Conventions

- Use plural snake_case table names and snake_case columns. The column tables specify which fields allow nulls. Use named checks for closed sets and nonnegative `bigint` values for all VND amounts.
- Unannotated `*_at` timestamps use `timestamptz`. Revision counters and event sequence numbers are positive `bigint` values and start at `1`.
- Require nonblank IDs, codes, and display labels. Validate application-owned JSON against its documented shape, and reject null elements in arrays of IDs, tags, and labels.
- Standalone product identifiers are opaque `uuid` values. Dependent rows use the parent key plus a local discriminator when that combination expresses their identity.
- `PK part` marks a column in a composite primary key, in the order shown. Table-level constraints specify composite foreign keys and scoped uniqueness.
- Use `date` for civil dates, `timestamptz` for instants, and `Asia/Ho_Chi_Minh` for planning dates, day windows, and quota resets. Intervals are start-inclusive and end-exclusive except explicitly inclusive calendar coverage and trip date bounds.
- The backend owns role and resource checks. Groups are shared resources with explicit membership and personal caps. Use distinct application, importer, and migration privileges.
- Restrict historical references on deletion. Purge exclusively owned dependents with their parent only when the retention rules permit it.

Use separate rows for data with independent references, ordered lists, or their own write lifecycle. Keep bounded values such as interest tags, source annotations, and warning details with their owner. Private drafts can be incomplete and are stored as documents, while accepted schedules use relational stops and selections to enforce references and support reporting.

## Accounts and Travel Groups

### Accounts and Authentication

FR-01, FR-20–FR-22, CON-06, FEAT-001, FEAT-009, FEAT-010.

#### `accounts`

Stores the account, its access state, and its profile.

| Column                 | Type          | Nullable | Default / Generation | Constraint / Rule                              | Meaning                                                                                            |
| ---------------------- | ------------- | -------- | -------------------- | ---------------------------------------------- | -------------------------------------------------------------------------------------------------- |
| `id`                   | `uuid`        | No       | —                    | PK                                             | Stable account identity.                                                                           |
| `email`                | `text`        | No       | —                    | Unique canonical address                       | Contact address, password sign-in identifier, and administrator lookup key.                        |
| `display_name`         | `text`        | No       | —                    | —                                              | Account label for authorized display.                                                              |
| `avatar_url`           | `text`        | Yes      | —                    | Validated HTTPS URL when present               | Current profile image URL. A null value displays the default avatar.                               |
| `role`                 | `text`        | No       | —                    | `member`, `business`, or `admin`               | Role used for operation permissions.                                                               |
| `status`               | `text`        | No       | —                    | `pending_activation`, `active`, or `suspended` | Current access state.                                                                              |
| `password_hash`        | `text`        | Yes      | —                    | Argon2id when present                          | Local password verifier. A member established through provider sign-in can have no local password. |
| `activated_at`         | `timestamptz` | Yes      | —                    | Null only before activation                    | Time the account became eligible for sign-in through an established method.                        |
| `interest_tags`        | `text[]`      | No       | Empty array          | Bounded; member-only profile data              | Private interest tags.                                                                             |
| `matching_opted_in_at` | `timestamptz` | Yes      | —                    | Member only                                    | Current opt-in timestamp.                                                                          |
| `auth_version`         | `bigint`      | No       | 1                    | Positive                                       | Access-token generation, advanced on suspension and password recovery.                             |
| `created_at`           | `timestamptz` | No       | —                    | —                                              | Account creation time.                                                                             |
| `search_document`      | `tsvector`    | No       | Write trigger        | —                                              | Administrator search representation.                                                               |

| Table-Level Constraint | Definition                                                                                                                                                                                                                   |
| ---------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Account activation     | Members and businesses may be pending activation. An unactivated account has neither a password verifier nor an activation timestamp, including when suspended. Activated businesses and administrators require both fields. |
| Member sign-in method  | An activated member must retain a local password verifier or at least one linked provider identity. The backend enforces this across tables in the same transaction as account creation or a change to sign-in methods.      |

#### `account_identities`

An identity linked to a pending member reserves its provider subject. Access requires account activation. A registration restart can release or replace this provisional link under the account lock.

Links a verified external sign-in identity to one member account.

| Column             | Type          | Nullable | Default / Generation | Constraint / Rule                      | Meaning                                                                                                                                                     |
| ------------------ | ------------- | -------- | -------------------- | -------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `provider_key`     | `text`        | No       | —                    | PK part; configured identity namespace | Trusted namespace such as `google`. For providers with app-scoped identifiers, the namespace identifies the configured application as well as the provider. |
| `provider_subject` | `text`        | No       | —                    | PK part; nonempty and compared exactly | Stable user identifier returned by the verified provider. For Google, this is the `sub` claim.                                                              |
| `account_id`       | `uuid`        | No       | —                    | FK to `accounts`; member only          | TripMind account that owns the link.                                                                                                                        |
| `linked_at`        | `timestamptz` | No       | —                    | —                                      | Time the verified identity was linked.                                                                                                                      |

| Table-Level Constraint     | Definition                                                                                                         |
| -------------------------- | ------------------------------------------------------------------------------------------------------------------ |
| One identity per namespace | Unique `(account_id, provider_key)`. This key also supports listing an account's linked identities.                |
| Link ownership             | A provider subject belongs to at most one account in its namespace. Suspension retains the link and its ownership. |

#### Sign-In and Profile Rules

- **Returning sign-in.** Validate the provider response and resolve the identity by `(provider_key, provider_subject)`. Check the TripMind account's current eligibility and issue the same application access and refresh credentials used by password sign-in. Provider emails and tokens are excluded from the identity record. [Google ID Token Verification](https://developers.google.com/identity/gsi/web/guides/verify-google-id-token)
- **First sign-in and linking.** A verified provider sign-in can provision a new member with a verified contact address. Create the account and identity atomically, resolving concurrent attempts through the identity and email uniqueness constraints. When the canonical email already belongs to a TripMind account, link only after the member authenticates to that existing account and proves control of the provider identity.
- **Contact address.** Collect the required contact address before creating a pending account if the provider omits it. Use a TripMind activation challenge if the provider cannot establish current control of the address. Provider profile changes leave the TripMind contact address and link ownership intact.
- **Profile image.** Initialize `avatar_url` from a validated provider picture URL when available on account creation. The TripMind profile owns the current URL after creation, including an explicit null value. Later provider sign-ins preserve it. [Google OpenID Connect Claims](https://developers.google.com/identity/openid-connect/openid-connect)
- **Privileged accounts.** Administrator bootstrap and business activation remain separate entry points. Provider sign-in only provisions and links members.

#### `auth_bootstrap_states`

Records completion of initial administrator setup.

| Column         | Type          | Nullable | Default / Generation | Constraint / Rule            | Meaning                               |
| -------------- | ------------- | -------- | -------------------- | ---------------------------- | ------------------------------------- |
| `scope`        | `text`        | No       | —                    | PK; fixed initialization key | Single administrator setup operation. |
| `completed_at` | `timestamptz` | No       | —                    | —                            | Successful setup time.                |

#### `refresh_grants`

Owns one refresh family per sign-in.

| Column       | Type          | Nullable | Default / Generation | Constraint / Rule | Meaning                                                                |
| ------------ | ------------- | -------- | -------------------- | ----------------- | ---------------------------------------------------------------------- |
| `id`         | `uuid`        | No       | —                    | PK                | Refresh family identity.                                               |
| `account_id` | `uuid`        | No       | —                    | FK to `accounts`  | Account that owns the grant.                                           |
| `expires_at` | `timestamptz` | No       | —                    | —                 | Family lifetime limit.                                                 |
| `revoked_at` | `timestamptz` | Yes      | —                    | —                 | Revocation time after logout, suspension, reuse, or password recovery. |

#### `refresh_tokens`

Holds the current and consumed token digests for a grant.

| Column         | Type          | Nullable | Default / Generation | Constraint / Rule      | Meaning                                    |
| -------------- | ------------- | -------- | -------------------- | ---------------------- | ------------------------------------------ |
| `token_digest` | `bytea`       | No       | —                    | PK                     | Digest of the opaque refresh token.        |
| `grant_id`     | `uuid`        | No       | —                    | FK to `refresh_grants` | Refresh family.                            |
| `expires_at`   | `timestamptz` | No       | —                    | Within family expiry   | Token lifetime limit.                      |
| `consumed_at`  | `timestamptz` | Yes      | —                    | —                      | Rotation time; null for the current token. |

| Table-Level Constraint | Definition                                                                                                            |
| ---------------------- | --------------------------------------------------------------------------------------------------------------------- |
| Partial uniqueness     | Unique `grant_id` where `consumed_at` is null. Retain consumed digests for replay detection until the family expires. |

#### `member_activation_challenges`

Stores email verification challenges for pending members.

| Column            | Type          | Nullable | Default / Generation | Constraint / Rule                     | Meaning                                                         |
| ----------------- | ------------- | -------- | -------------------- | ------------------------------------- | --------------------------------------------------------------- |
| `id`              | `uuid`        | No       | —                    | PK                                    | Challenge identity.                                             |
| `account_id`      | `uuid`        | No       | —                    | FK to `accounts`                      | Pending member.                                                 |
| `email`           | `text`        | No       | —                    | Canonical address                     | Recipient address verified by this challenge.                   |
| `code_digest`     | `bytea`       | No       | —                    | Keyed digest                          | Verifier bound to the challenge, account and recipient address. |
| `failed_attempts` | `integer`     | No       | 0                    | Nonnegative                           | Failed verification attempts.                                   |
| `created_at`      | `timestamptz` | No       | —                    | —                                     | Issuance time used for resend limits.                           |
| `expires_at`      | `timestamptz` | No       | —                    | Later than `created_at`               | Exclusive end of validity.                                      |
| `consumed_at`     | `timestamptz` | Yes      | —                    | Mutually exclusive with `revoked_at`  | Successful activation time.                                     |
| `revoked_at`      | `timestamptz` | Yes      | —                    | Mutually exclusive with `consumed_at` | Time the challenge was replaced or closed.                      |

| Table-Level Constraint | Definition                                                                                                                                                                                                       |
| ---------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Current challenge      | A partial unique index permits one unclosed challenge per account. Resend closes the previous challenge and respects send and verification rate limits across challenges.                                        |
| Atomic activation      | Lock the account and challenge. Check pending status, recipient address, validity and attempt limits before consuming the code and activating the account. Persist failed attempts before returning a rejection. |

Collect the required display name when creating the pending member. Set the email member's password in the activation transaction after verifying the code. Provider fallback also requires proof of the linked provider identity in the same registration flow.

Keep the digest key outside the database and purge expired or closed challenges according to the credential retention policy.

#### Pending Member Registration

| Column                             | Type          | Nullable | Default / Generation                          | Meaning                                                                               |
| ---------------------------------- | ------------- | -------- | --------------------------------------------- | ------------------------------------------------------------------------------------- |
| `accounts.registration_started_at` | `timestamptz` | Yes      | Set on pending member registration or restart | Start and generation of the current 24-hour registration window. Clear on activation. |

Bind the signed registration reference to the account, generation and deadline. Store the reference in browser session storage. Serialize restart, resend and activation through the account row. Restart applies to expired pending members only. It invalidates prior proof, closes previous challenges and preserves recent throttle history. Index challenge history by `(account_id, created_at)` and retain it through the 30-minute limits window. OTP validity ends at the earlier of its 10-minute expiry and the registration deadline.

#### `google_sign_in_attempts`

| Column           | Type          | Nullable | Constraint / Rule                   | Meaning                            |
| ---------------- | ------------- | -------- | ----------------------------------- | ---------------------------------- |
| `attempt_digest` | `bytea`       | No       | PK                                  | Digest of the popup reference.     |
| `nonce_digest`   | `bytea`       | No       | Matches the verified provider nonce | Binds Google proof to the attempt. |
| `created_at`     | `timestamptz` | No       | Set on issuance                     | Attempt start.                     |
| `expires_at`     | `timestamptz` | No       | Later than `created_at`             | Exclusive exchange deadline.       |
| `consumed_at`    | `timestamptz` | Yes      | Set once by successful exchange     | Prevents replay across instances.  |

Consume the attempt atomically with any local exchange writes. Index expiry for cleanup. Keep provider credentials transient and bind any continuation to its purpose and intended account or registration generation where applicable.

#### `member_password_recovery_challenges`

| Column         | Type          | Nullable | Constraint / Rule                     | Meaning                        |
| -------------- | ------------- | -------- | ------------------------------------- | ------------------------------ |
| `token_digest` | `bytea`       | No       | PK                                    | Digest of the recovery token.  |
| `account_id`   | `uuid`        | No       | FK to `accounts`                      | Account eligible for recovery.  |
| `created_at`   | `timestamptz` | No       | Set on issuance                       | Link issuance time.            |
| `expires_at`   | `timestamptz` | No       | 30 minutes after issuance             | Exclusive recovery deadline.   |
| `consumed_at`  | `timestamptz` | Yes      | Mutually exclusive with `revoked_at`  | Successful reset time.         |
| `revoked_at`   | `timestamptz` | Yes      | Mutually exclusive with `consumed_at` | Time the link was invalidated. |

Index recovery challenges by account for invalidation and by expiry for cleanup. Index refresh grants by account for account-wide revocation. Under the account lock, recheck the eligible member or business role, active status, existing password and link validity. Consume the link, replace the password verifier, revoke remaining links and refresh grants, and increment `auth_version` in one transaction. A failed input validation leaves a live link usable. Retain terminal credential data only for the applicable rejection or retention window.

#### `business_invitations`

Tracks activation links and delivery.

| Column                | Type          | Nullable | Default / Generation | Constraint / Rule                                         | Meaning                                                  |
| --------------------- | ------------- | -------- | -------------------- | --------------------------------------------------------- | -------------------------------------------------------- |
| `id`                  | `uuid`        | No       | —                    | PK                                                        | Invitation identity.                                     |
| `account_id`          | `uuid`        | No       | —                    | FK to `accounts`                                          | Business account to activate.                            |
| `admin_id`            | `uuid`        | No       | —                    | FK to `accounts`                                          | Administrator who issued the invitation.                 |
| `token_digest`        | `bytea`       | No       | —                    | Unique; 32 bytes                                          | Digest of the one-time activation token.                 |
| `created_at`          | `timestamptz` | No       | `now()`              | —                                                         | Issuance time used for cooldown and 24-hour limits.      |
| `expires_at`          | `timestamptz` | No       | —                    | Later than `created_at` (72 hours after issuance)         | Exclusive end of invitation validity.                    |
| `consumed_at`         | `timestamptz` | Yes      | —                    | —                                                         | Successful activation time.                              |
| `revoked_at`          | `timestamptz` | Yes      | —                    | —                                                         | Time a superseded or revoked invitation became unusable. |
| `delivery_state`      | `text`        | No       | —                    | `pending`, `sent`, or `failed`                            | Email delivery state.                                    |
| `delivery_error_code` | `text`        | Yes      | —                    | Nonblank when `delivery_state = 'failed'`; null otherwise | Safe failure classification for retry.                   |

| Table-Level Constraint | Definition                                                                                                                                                                              |
| ---------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Invitation lifetime    | `consumed_at` and `revoked_at` are mutually exclusive. Activation requires a live, unconsumed, unrevoked invitation and an eligible pending business.                                   |
| One open invitation    | Partial unique key on `account_id` where `consumed_at` is null and `revoked_at` is null. Reissuing revokes any open invitation under the account lock before inserting the replacement. |

#### `account_status_actions`

Records administrator suspension and reactivation decisions and their notification email delivery state for `member` and `business` accounts.

| Column                | Type          | Nullable | Default / Generation | Constraint / Rule                                                                | Meaning                                                |
| --------------------- | ------------- | -------- | -------------------- | -------------------------------------------------------------------------------- | ------------------------------------------------------ |
| `id`                  | `uuid`        | No       | —                    | PK                                                                               | Status action identity.                                |
| `account_id`          | `uuid`        | No       | —                    | FK to `accounts`                                                                 | Target managed `member` or `business` account.         |
| `admin_id`            | `uuid`        | No       | —                    | FK to `accounts`                                                                 | Administrator who performed the action.                |
| `action`              | `text`        | No       | —                    | `suspend` or `reactivate`                                                        | Administrative transition applied.                     |
| `reason`              | `text`        | Yes      | —                    | Nonblank 1–500 chars for `suspend`; null or nonblank ≤500 chars for `reactivate` | Recorded explanation; included in suspension email.    |
| `acted_at`            | `timestamptz` | No       | `now()`              | —                                                                                | Commit timestamp of the status transition.             |
| `delivery_state`      | `text`        | No       | —                    | `pending`, `sent`, or `failed`                                                   | Notification email delivery state.                     |
| `delivery_error_code` | `text`        | Yes      | —                    | Nonblank ≤64 chars when `delivery_state = 'failed'`; null otherwise              | Safe failure classification when email delivery fails. |

Only authorized administrators provision businesses or change access for member and business accounts. When provisioning a business, the administrator supplies its email address and required display name. The invitation opens the web activation form, where the recipient optionally provides an avatar and chooses their initial password.

Opening the form leaves the invitation available for submission.

On submission, the backend validates the input, locks the pending account and invitation, and rechecks eligibility and expiry. It stores the password hash and optional avatar URL, activates the account, and consumes the invitation in one database transaction. Any avatar upload takes place outside the database transaction.

Delivery retries can issue a replacement invitation, revoke superseded links while the account is locked, and record the new delivery outcome without storing raw tokens.

Refresh checks the current account and locks the grant before consuming a token and inserting its successor. Reuse of a consumed token revokes that family.

Suspension updates account state, increments `auth_version`, revokes active refresh grants and any open business invitation or member activation challenge, and inserts an `account_status_actions` row in one transaction. Notification email delivery runs after commit and records `sent` or `failed` with a safe error code without rolling back suspension. Operational telemetry records the administrative action.

Access tokens carry the account's `auth_version` at issuance. Protected requests and SSE require an active account and a matching token version. Reactivation preserves the incremented version and restores the applicable active or pending state.

### Groups and Membership

FR-04, FR-05, FR-12, FR-14, FR-16, FR-20, FEAT-003.

#### `travel_groups`

Owns the shared trip scope.

| Column                 | Type          | Nullable | Default / Generation | Constraint / Rule                | Meaning                                             |
| ---------------------- | ------------- | -------- | -------------------- | -------------------------------- | --------------------------------------------------- |
| `id`                   | `uuid`        | No       | —                    | PK                               | Shared planning scope.                              |
| `name`                 | `text`        | No       | —                    | Trimmed; 1–60 characters         | Group display label.                                |
| `organizer_account_id` | `uuid`        | No       | —                    | Scoped FK to `group_memberships` | Member responsible for group budget and join links. |
| `budget_vnd`           | `bigint`      | Yes      | —                    | 1,000–1,000,000,000 when present | Current group spending limit. Null until first set. |
| `created_at`           | `timestamptz` | No       | —                    | —                                | Group creation time.                                |

| Table-Level Constraint | Definition                                                                                                                                                                |
| ---------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Organizer membership   | The FK from `(id, organizer_account_id)` to `group_memberships(group_id, account_id)` is deferred for group creation. The group and organizer membership commit together. |

#### `group_memberships`

Associates accounts with groups.

| Column             | Type          | Nullable | Default / Generation | Constraint / Rule                                              | Meaning                               |
| ------------------ | ------------- | -------- | -------------------- | -------------------------------------------------------------- | ------------------------------------- |
| `group_id`         | `uuid`        | No       | —                    | PK part; FK to `travel_groups`                                 | Group joined by the member.           |
| `account_id`       | `uuid`        | No       | —                    | PK part; FK to `accounts`                                      | Member and owner of the personal cap. |
| `joined_at`        | `timestamptz` | No       | —                    | —                                                              | Membership admission time.            |
| `personal_cap_vnd` | `bigint`      | Yes      | —                    | Writable by this member only; 1,000–1,000,000,000 when present | Optional member spending limit.       |

#### `group_invitations`

Holds shareable join links.

| Column         | Type          | Nullable | Default / Generation | Constraint / Rule       | Meaning                          |
| -------------- | ------------- | -------- | -------------------- | ----------------------- | -------------------------------- |
| `id`           | `uuid`        | No       | —                    | PK                      | Join-link identity.              |
| `group_id`     | `uuid`        | No       | —                    | FK to `travel_groups`   | Destination group.               |
| `created_by`   | `uuid`        | No       | —                    | FK to `accounts`        | Authorized issuer.               |
| `token_digest` | `bytea`       | No       | —                    | Unique; 32 bytes        | Digest used to resolve the link. |
| `created_at`   | `timestamptz` | No       | —                    | —                       | Issuance time.                   |
| `expires_at`   | `timestamptz` | No       | —                    | Later than `created_at` | End of link validity.            |
| `revoked_at`   | `timestamptz` | Yes      | —                    | —                       | Time the link was revoked.       |

| Table-Level Constraint | Definition                                                                                                                                                          |
| ---------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| One open link          | Partial unique key on `group_id` where `revoked_at` is null. Issuing a link revokes the group's open link, including an expired one, before inserting the new link. |

#### `group_invitation_attempt_windows`

Counts invitation preview and join attempts for rate limiting.

| Column              | Type          | Nullable | Default / Generation | Constraint / Rule            | Meaning                                |
| ------------------- | ------------- | -------- | -------------------- | ---------------------------- | -------------------------------------- |
| `account_id`        | `uuid`        | No       | —                    | PK part; FK to `accounts`    | Signed-in account making the attempts. |
| `action`            | `text`        | No       | —                    | PK part; `preview` or `join` | Rate-limited operation.                |
| `window_started_at` | `timestamptz` | No       | —                    | PK part                      | Start of the fixed counting window.    |
| `attempt_count`     | `integer`     | No       | —                    | Positive                     | Attempts recorded in the window.       |

Record each authenticated attempt with one atomic upsert that increments `attempt_count`, and reject the attempt when the count exceeds the configured threshold. Window length and thresholds come from operational configuration. Index `window_started_at` for cleanup, and purge windows after they end.

The backend creates a group and its organizer membership atomically. The organizer manages join links and the group budget, while members manage their own caps.

An eligible member is an account with role `member` and status `active`. Derive the effective cap as the lowest `personal_cap_vnd` among eligible members. A group budget can change but never returns to null.

Joining requires an active member's explicit submission. Lock the group and recheck the invitation, the requester's account and the organizer's eligibility before inserting membership. A reusable link permits eligible members to join until expiry or revocation, and a group has at most 20 members. Invitation links expire 1, 7 or 30 days after issuance, and a link cannot be used while the organizer is not eligible.

A repeated join returns the existing membership and preserves its cap. Serialize membership, invitation revocation, group budget, cap updates, and schedule acceptance on the same group row.

## Checked Places and Public Holidays

FR-02, FR-03, FR-05, FR-06, FR-08, FR-11, FR-13, CON-05, FEAT-002, FEAT-005.

### Checked Releases

#### `checked_releases`

Identifies each immutable version.

| Column               | Type          | Nullable | Default / Generation | Constraint / Rule                               | Meaning                                                      |
| -------------------- | ------------- | -------- | -------------------- | ----------------------------------------------- | ------------------------------------------------------------ |
| `id`                 | `uuid`        | No       | —                    | PK                                              | Internal key for a checked dataset version.                  |
| `version`            | `text`        | No       | —                    | Unique                                          | External release identifier, such as `hcm-r1`.               |
| `content_digest`     | `bytea`       | No       | —                    | —                                               | Fingerprint of release facts and published media identities. |
| `published_at`       | `timestamptz` | No       | —                    | —                                               | Initial publication time.                                    |
| `is_active`          | `boolean`     | No       | —                    | At most one active row via partial unique index | Current discovery and acceptance release.                    |
| `travel_method`      | `text`        | No       | —                    | —                                               | Method used to produce the estimates.                        |
| `travel_source`      | `text`        | No       | —                    | —                                               | Routing source and attribution.                              |
| `travel_computed_on` | `date`        | No       | —                    | —                                               | Date the estimates were calculated.                          |

| Table-Level Constraint | Definition                                                                    |
| ---------------------- | ----------------------------------------------------------------------------- |
| Matrix metadata        | Importer validates motorbike mode and the source units of minutes and metres. |

#### `places`

Stores stable place identities across releases.

| Column | Type   | Nullable | Default / Generation | Constraint / Rule          | Meaning                            |
| ------ | ------ | -------- | -------------------- | -------------------------- | ---------------------------------- |
| `id`   | `text` | No       | —                    | PK; stable across releases | Source place code, such as `p001`. |

#### `checked_places`

Stores one version of a place under primary key `(release_id, place_id)`, referencing the release and stable place.

| Column                    | Type               | Nullable | Default / Generation | Constraint / Rule                 | Meaning                                                                                                |
| ------------------------- | ------------------ | -------- | -------------------- | --------------------------------- | ------------------------------------------------------------------------------------------------------ |
| `release_id`              | `uuid`             | No       | —                    | PK part; FK to `checked_releases` | Version that owns these facts.                                                                         |
| `place_id`                | `text`             | No       | —                    | PK part; FK to `places`           | Stable place identity.                                                                                 |
| `name`                    | `text`             | Yes      | —                    | —                                 | English place name from source `name_en`.                                                              |
| `name_vi`                 | `text`             | No       | —                    | —                                 | Vietnamese place name from source `name`.                                                              |
| `category`                | `text`             | No       | —                    | —                                 | English category code from source `category`, used for filtering.                                      |
| `category_vi`             | `text`             | No       | —                    | —                                 | Vietnamese category label from source `category_vi`.                                                   |
| `district`                | `text`             | No       | —                    | —                                 | District label used for display and filtering.                                                         |
| `address`                 | `text`             | No       | —                    | —                                 | Full place address.                                                                                    |
| `description`             | `text`             | No       | —                    | —                                 | Place detail description.                                                                              |
| `latitude`                | `double precision` | No       | —                    | −90 to 90                         | WGS 84 latitude from `lat`.                                                                            |
| `longitude`               | `double precision` | No       | —                    | −180 to 180                       | WGS 84 longitude from `lon`.                                                                           |
| `coord_precision`         | `text`             | No       | —                    | `poi` or `street`                 | Coordinate accuracy.                                                                                   |
| `indoor_outdoor`          | `text`             | No       | —                    | `indoor` or `outdoor`             | Classification used by rain validation.                                                                |
| `listed_visit_price_vnd`  | `bigint`           | No       | —                    | Nonnegative                       | Value supplied as `ticket_price_vnd`, for discovery and source traceability.                           |
| `has_default_visit_price` | `boolean`          | No       | —                    | Requires checked evidence         | Whether the listed amount establishes the default visit charge, including verified free entry at zero. |
| `price_level`             | `smallint`         | No       | —                    | 1–4                               | Spending band used in discovery.                                                                       |
| `typical_duration_min`    | `integer`          | No       | —                    | Positive                          | Suggested visit duration in minutes.                                                                   |
| `interests`               | `text[]`           | No       | —                    | Bounded                           | Tags used to identify candidate fit.                                                                   |
| `opening_hours_note`      | `text`             | Yes      | —                    | —                                 | Display notes about opening hours.                                                                     |
| `checked_at`              | `date`             | No       | —                    | —                                 | Source-check date.                                                                                     |
| `sources`                 | `jsonb`            | No       | —                    | Bounded array                     | Source URLs and the topics each supports.                                                              |
| `search_document`         | `tsvector`         | No       | Write trigger        | —                                 | Place discovery search representation.                                                                 |

The importer uses the original source notes and verification details when assessing the release. Those preparation fields remain in the versioned input. The application stores the facts needed for discovery, provenance and planning.

#### `place_opening_periods`

Stores weekly intervals queried for search and stop validation.

| Column             | Type       | Nullable | Default / Generation | Constraint / Rule                      | Meaning                                                          |
| ------------------ | ---------- | -------- | -------------------- | -------------------------------------- | ---------------------------------------------------------------- |
| `release_id`       | `uuid`     | No       | —                    | PK part; scoped FK to `checked_places` | Version of the place.                                            |
| `place_id`         | `text`     | No       | —                    | PK part; scoped FK to `checked_places` | Stable place identity.                                           |
| `weekday`          | `smallint` | No       | —                    | PK part; ISO Monday 1 to Sunday 7      | Local opening weekday.                                           |
| `opens_at_minute`  | `smallint` | No       | —                    | PK part; 0–1439                        | Minutes from the opening day's midnight.                         |
| `closes_at_minute` | `smallint` | No       | —                    | Greater than opening and at most 2880  | Closing offset; values above 1440 extend into the following day. |

| Table-Level Constraint     | Definition                                                                                                                          |
| -------------------------- | ----------------------------------------------------------------------------------------------------------------------------------- |
| Checked place FK           | `(release_id, place_id)` references `checked_places`.                                                                               |
| Weekly interval validation | Require all seven input weekday keys, with empty lists representing closure. Reject overlaps across midnight and the week boundary. |

#### `place_holiday_hours`

Stores verified date-specific exceptions for a checked place.

| Column       | Type    | Nullable | Default / Generation | Constraint / Rule                      | Meaning                                           |
| ------------ | ------- | -------- | -------------------- | -------------------------------------- | ------------------------------------------------- |
| `release_id` | `uuid`  | No       | —                    | PK part; scoped FK to `checked_places` | Version of the place.                             |
| `place_id`   | `text`  | No       | —                    | PK part; scoped FK to `checked_places` | Place with a verified exception.                  |
| `local_date` | `date`  | No       | —                    | PK part                                | Date the exception applies to.                    |
| `periods`    | `jsonb` | No       | —                    | Validated minute pairs                 | Verified intervals; empty means verified closure. |
| `source_url` | `text`  | No       | —                    | —                                      | Source of the exception.                          |
| `checked_at` | `date`  | No       | —                    | —                                      | Date the exception was verified.                  |

| Table-Level Constraint | Definition                                                                                                                                          |
| ---------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------- |
| Checked place FK       | `(release_id, place_id)` references `checked_places`.                                                                                               |
| Override scope         | Store approved exceptions by local date for the checked release. The importer reads the release-specific seed list and preserves the supplied JSON. |

#### `place_images`

Records image order, publication, and attribution per checked place.

| Column            | Type       | Nullable | Default / Generation | Constraint / Rule                      | Meaning                                          |
| ----------------- | ---------- | -------- | -------------------- | -------------------------------------- | ------------------------------------------------ |
| `release_id`      | `uuid`     | No       | —                    | PK part; scoped FK to `checked_places` | Version that owns the image reference.           |
| `place_id`        | `text`     | No       | —                    | PK part; scoped FK to `checked_places` | Place the image depicts.                         |
| `position`        | `smallint` | No       | —                    | PK part; positive                      | Display order.                                   |
| `object_key`      | `text`     | No       | —                    | Approved and available objects only    | Versioned R2 key used to derive the display URL. |
| `source_page_url` | `text`     | No       | —                    | —                                      | Original source and attribution page.            |
| `author`          | `text`     | No       | —                    | —                                      | Image creator or attributed author.              |
| `license`         | `text`     | No       | —                    | —                                      | Declared license or rights status.               |
| `license_url`     | `text`     | Yes      | —                    | —                                      | Link to license terms when available.            |

| Table-Level Constraint | Definition                                                                                                                                                        |
| ---------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Checked place FK       | `(release_id, place_id)` references `checked_places`.                                                                                                             |
| Public projection      | Store only approved, published image references. Derive display URLs from the media domain and show the default image when the place has no published image rows. |

#### `priced_options`

Stores versioned menu items, tickets, drinks, and services.

| Column               | Type     | Nullable | Default / Generation | Constraint / Rule                         | Meaning                                                                                                                     |
| -------------------- | -------- | -------- | -------------------- | ----------------------------------------- | --------------------------------------------------------------------------------------------------------------------------- |
| `release_id`         | `uuid`   | No       | —                    | PK part; scoped FK to `checked_places`    | Version that owns the price.                                                                                                |
| `place_id`           | `text`   | No       | —                    | PK part; scoped FK to `checked_places`    | Place offering the option.                                                                                                  |
| `option_id`          | `text`   | No       | —                    | PK part; unique per release               | Stable `item_id` from the source.                                                                                           |
| `name`               | `text`   | No       | —                    | —                                         | Display name of the ticket, item, or service.                                                                               |
| `kind`               | `text`   | No       | —                    | `ticket`, `food`, `drink`, or `service`   | Option classification.                                                                                                      |
| `price_vnd`          | `bigint` | No       | —                    | —                                         | Checked item price; zero permits a free option.                                                                             |
| `visit_price_effect` | `text`   | No       | —                    | `covers_visit`, `add_on`, or `unresolved` | Whether the option establishes the visit charge, is charged separately, or has an unknown relationship to the visit charge. |

| Table-Level Constraint | Definition                                                                                                   |
| ---------------------- | ------------------------------------------------------------------------------------------------------------ |
| Checked place FK       | `(release_id, place_id)` references `checked_places`.                                                        |
| Stable option identity | Unique `(release_id, option_id)`. Import preserves each option's original place association across releases. |

The importer classifies each option from checked evidence about what its price covers. Item type and a matching price alone do not establish the classification. Set `has_default_visit_price` only when the evidence establishes the listed amount as the default.

| `visit_price_effect` | Meaning                                                                                                                                 | Spending Rule                                                                                                                                                     |
| -------------------- | --------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `covers_visit`       | The option includes the mandatory charge for the visit, such as an admission ticket or an activity package that includes participation. | Allow at most one per participant and stop. In Manual Mode it replaces the default charge. In Agent Mode it satisfies the mandatory visit charge at quantity one. |
| `add_on`             | The option is a separate charge, such as a drink sold separately from admission.                                                        | Add the checked price in Manual Mode, or the checked unit price times quantity in Agent Mode. A separate mandatory visit charge still needs to be resolved.       |
| `unresolved`         | The evidence does not establish whether the option covers the visit or is charged separately.                                           | Discovery may show the listed price. Reject schedule acceptance if this option is selected.                                                                       |

#### `travel_legs`

Stores directed motorbike estimates.

| Column                 | Type      | Nullable | Default / Generation | Constraint / Rule                      | Meaning                           |
| ---------------------- | --------- | -------- | -------------------- | -------------------------------------- | --------------------------------- |
| `release_id`           | `uuid`    | No       | —                    | PK part                                | Version of the directed matrix.   |
| `origin_place_id`      | `text`    | No       | —                    | PK part; scoped FK to `checked_places` | Row place ID from `place_ids`.    |
| `destination_place_id` | `text`    | No       | —                    | PK part; scoped FK to `checked_places` | Column place ID from `place_ids`. |
| `duration_minutes`     | `integer` | No       | —                    | Nonnegative; zero on the diagonal      | Source `minutes` cell.            |
| `distance_metres`      | `integer` | No       | —                    | Nonnegative; zero on the diagonal      | Source `distance_m` cell.         |

| Table-Level Constraint | Definition                                                                                                                                                                                                                     |
| ---------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Endpoint FKs           | `(release_id, origin_place_id)` and `(release_id, destination_place_id)` each reference the checked place in this release.                                                                                                     |
| Matrix validation      | The importer uses `place_ids` for both axes, verifies that the axes match the checked places, and checks both matrices for complete directed coverage and zero diagonals. Both modes restrict starting points to those places. |

The importer receives the dataset identifier `checked-data` and an explicit release version for the three files as a bundle. The version must match the release directory, such as `hcm-r1`. Preserve stable identities across releases and validate values, associations, supported travel pairs, source structure and publication readiness before activation.

### Holiday Calendar Releases

#### `holiday_calendar_releases`

Owns the verified national calendar snapshot for one year.

| Column           | Type          | Nullable | Default / Generation | Constraint / Rule                                 | Meaning                                                  |
| ---------------- | ------------- | -------- | -------------------- | ------------------------------------------------- | -------------------------------------------------------- |
| `id`             | `uuid`        | No       | —                    | PK                                                | Internal calendar release key.                           |
| `calendar_year`  | `integer`     | No       | —                    | Positive                                          | Calendar year covered by the release.                    |
| `version`        | `text`        | No       | —                    | Unique; agrees with `calendar_year`               | External identifier, such as `VN-2027-r1`.               |
| `coverage_start` | `date`        | No       | —                    | In the release year; no later than `coverage_end` | Inclusive start of verified coverage.                    |
| `coverage_end`   | `date`        | No       | —                    | In the release year                               | Inclusive end of verified coverage.                      |
| `sources`        | `jsonb`       | No       | —                    | —                                                 | Official announcement URLs and optional retrieval dates. |
| `content_digest` | `bytea`       | No       | —                    | —                                                 | Fingerprint for import replay and conflict checks.       |
| `published_at`   | `timestamptz` | No       | —                    | —                                                 | Initial publication time.                                |
| `is_active`      | `boolean`     | No       | —                    | At most one active row per year                   | Current calendar release for that scope.                 |

| Table-Level Constraint    | Definition                                                                                                                                                                        |
| ------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Calendar release identity | Use the full `VN-<year>-r<revision>` version and verify it against the source year and revision. Declare `UNIQUE (id, calendar_year)` for scoped evidence links.                  |
| Active release            | Partial unique key on `calendar_year` for active rows.                                                                                                                            |
| Source validation         | Validate the supported schema version, `public-holidays` dataset, `VN` country, `verified` status and official source kind at import. Store the holiday dates under this release. |

#### `public_holidays`

Stores dated calendar entries.

| Column         | Type     | Nullable | Default / Generation | Constraint / Rule                          | Meaning                                |
| -------------- | -------- | -------- | -------------------- | ------------------------------------------ | -------------------------------------- |
| `release_id`   | `uuid`   | No       | —                    | PK part; FK to `holiday_calendar_releases` | Calendar snapshot that owns the dates. |
| `holiday_date` | `date`   | No       | —                    | PK part; within verified coverage          | Local civil date of the holiday.       |
| `names`        | `text[]` | No       | —                    | Nonempty; labels are unique and nonblank   | Names that apply on this date.         |

Holiday coverage is resolved by date. An omitted date inside coverage is a non-holiday. A date outside verified coverage has unknown status.

- On an ordinary date within coverage, the backend derives the local weekday and uses `place_opening_periods`.
- On a known holiday, an exact-date row in `place_holiday_hours` replaces weekly hours for that date, including hours carried over from the previous day. Empty `periods` means verified closure.
- On a known holiday without an exception, use weekly hours with a holiday-hours warning. Outside calendar coverage, use weekly hours with a calendar coverage warning.

A trip spanning years can use one active release for each year. Preserve official source references and the verified date range for each yearly release.

### Release Publication

- An import validates a complete release before activation. An identical version and digest returns the previous result without changing the active release. A different digest under the same version conflicts.
- Insert the validated snapshot and switch activation in one transaction. Check that every included media reference is approved and retrievable.
- For checked data, include imported price classifications, approved date-specific hours, and published media identity in the digest along with the source facts. Publish changed media under a new release key so old references remain stable. Acquire the exclusive transaction-level publication lock for checked data or the affected calendar year.
- Run admission and schedule acceptance take the corresponding shared locks, including calendar years without a release.

### Personal Place Activity

#### `saved_places`

Stores places a member wants to visit.

| Column       | Type          | Nullable | Default / Generation | Constraint / Rule         | Meaning                                |
| ------------ | ------------- | -------- | -------------------- | ------------------------- | -------------------------------------- |
| `account_id` | `uuid`        | No       | —                    | PK part; FK to `accounts` | Member who saved the place.            |
| `place_id`   | `text`        | No       | —                    | PK part; FK to `places`   | Stable place identity.                 |
| `saved_at`   | `timestamptz` | No       | —                    | —                         | Time used to sort the want-to-go list. |

#### `place_check_ins`

Records visits independently of place versions.

| Column          | Type          | Nullable | Default / Generation                                         | Constraint / Rule | Meaning                                     |
| --------------- | ------------- | -------- | ------------------------------------------------------------ | ----------------- | ------------------------------------------- |
| `id`            | `uuid`        | No       | —                                                            | PK                | Visit identity.                             |
| `account_id`    | `uuid`        | No       | —                                                            | FK to `accounts`  | Member who visited.                         |
| `place_id`      | `text`        | No       | —                                                            | FK to `places`    | Stable place visited.                       |
| `checked_in_at` | `timestamptz` | No       | —                                                            | —                 | Recorded visit time.                        |
| `local_date`    | `date`        | No       | Generated, stored from `checked_in_at` in `Asia/Ho_Chi_Minh` | —                 | Ho Chi Minh City calendar day of the visit. |

| Table-Level Constraint | Definition                                                                                                                                                                                                                                            |
| ---------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Rating eligibility key | Unique `(account_id, place_id, id)` supports the scoped review FK.                                                                                                                                                                                    |
| Daily check-in key     | Unique `(account_id, place_id, local_date)` allows one visit per member, place and local day. Insert with `ON CONFLICT DO NOTHING`; when no row is returned, read the day's existing visit in a separate statement so a concurrent winner is visible. |
| Visited map            | Accept check-ins for places in the active release. Group recorded visits by place and use active display facts, falling back to the facts of the most recently published release that contains a retired place.                                       |

#### `place_reviews`

Stores the member's current rating for a place.

| Column        | Type          | Nullable | Default / Generation | Constraint / Rule              | Meaning                                 |
| ------------- | ------------- | -------- | -------------------- | ------------------------------ | --------------------------------------- |
| `account_id`  | `uuid`        | No       | —                    | PK part; FK to `accounts`      | Member who rated the place.             |
| `place_id`    | `text`        | No       | —                    | PK part; FK to `places`        | Stable place being rated.               |
| `check_in_id` | `uuid`        | No       | —                    | Scoped FK to `place_check_ins` | Visit by the same member at this place. |
| `stars`       | `smallint`    | No       | —                    | 1–5                            | Current rating.                         |
| `rated_at`    | `timestamptz` | No       | —                    | —                              | Latest rating time.                     |

| Table-Level Constraint  | Definition                                                                                                                                                                                |
| ----------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Check-in eligibility FK | `(account_id, place_id, check_in_id)` references `place_check_ins(account_id, place_id, id)`.                                                                                             |
| Rating write            | Upsert by `(account_id, place_id)` with the member's latest check-in at that place. Without a check-in, no row is written. A later rating replaces `stars`, `rated_at` and `check_in_id`. |

Saved places, check-ins and ratings have no delete path other than removing a saved place. Check-ins are immutable.

## Itinerary Planning

FR-04–FR-17, FR-20, FR-23, CON-01–CON-03, NFR-01, NFR-02, NFR-06–NFR-08, FEAT-004, FEAT-006–FEAT-008, FEAT-011, FEAT-013, FEAT-014.

### Requests and Private Drafts

#### `planning_sessions`

Stores the creator's private planning workspace.

| Column           | Type          | Nullable | Default / Generation | Constraint / Rule                          | Meaning                                                                                            |
| ---------------- | ------------- | -------- | -------------------- | ------------------------------------------ | -------------------------------------------------------------------------------------------------- |
| `id`             | `uuid`        | No       | —                    | PK                                         | Private workspace identity.                                                                        |
| `creator_id`     | `uuid`        | No       | —                    | FK to `accounts`                           | Sole reader and writer of the private draft.                                                       |
| `group_id`       | `uuid`        | Yes      | —                    | FK to `travel_groups`                      | Group scope; null for individual planning.                                                         |
| `mode`           | `text`        | No       | —                    | `manual` or `agent`                        | Planning mode.                                                                                     |
| `state`          | `text`        | No       | —                    | `open`, `saved`, or `cancelled`            | Workspace lifecycle.                                                                               |
| `input_revision` | `bigint`      | No       | —                    | Positive                                   | Version of the current planning inputs.                                                            |
| `draft_revision` | `bigint`      | No       | —                    | Positive                                   | Version of the current editable draft.                                                             |
| `request`        | `jsonb`       | No       | —                    | Application-validated shape                | Current trip inputs.                                                                               |
| `draft`          | `jsonb`       | Yes      | —                    | Versioned application schema               | Editable work, including incomplete or invalid drafts.                                             |
| `current_run_id` | `uuid`        | Yes      | —                    | Scoped FK to `agent_runs`; Agent Mode only | Run resumed by the UI, including when awaiting confirmation or showing the latest terminal result. |
| `draft_run_id`   | `uuid`        | Yes      | —                    | Scoped FK to `agent_runs`; Agent Mode only | Run that supplied the agent material in the current draft.                                         |
| `created_at`     | `timestamptz` | No       | —                    | —                                          | Planning start, from which time-to-save is measured.                                               |
| `updated_at`     | `timestamptz` | No       | —                    | —                                          | Latest workspace update for resume ordering.                                                       |

| Table-Level Constraint | Definition                                                                                                                                                                                                  |
| ---------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Creator scope          | Declare `UNIQUE (id, creator_id)` for run admission.                                                                                                                                                        |
| Run scope              | Each run pointer, when present, must reference `(id, session_id)` in `agent_runs` using the current session ID. Admitting a new run replaces only `current_run_id` and cancels superseded nonterminal work. |
| Draft provenance       | `draft_run_id` requires a draft. It changes when new agent material is applied and is cleared when the draft is cleared.                                                                                    |

| Planning Document | Shape and Write Rules                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| ----------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `request`         | Version `1`: ordered local dates and time windows in the format used by `schedule_revisions.day_windows`, a stable origin ID, and an individual budget or group participant IDs. An individual trip has one participant, its creator. A group trip defaults to all eligible members and requires at least one eligible participant.                                                                                                                                                                                                        |
| `draft`           | Version `1`: an itinerary of the dates that have stops, each with stop IDs, place IDs, start and end minutes from the trip date's local midnight, and option IDs per participant. Evaluations are computed on demand, so the draft stores no warnings or preview release. Conditional writes match `draft_revision` to protect edits, and input changes match `input_revision`. A place or option that the active release no longer contains is kept and described with the facts of the most recently published release that contains it. |

Require an applicable budget before either mode starts. Resolve the current group budget and selected members' caps for group planning.

A creator has at most 20 open sessions. A start takes the creator's account row `FOR SHARE`, then `pg_advisory_xact_lock(hashtextextended('planning-open:' || creator_id, 0))`, counts open sessions and inserts only below the limit. The run pointers and `UNIQUE (id, creator_id)` are needed for Agent Mode; the first planning migration declares the uniqueness and leaves the run pointers to the feature that adds `agent_runs`.

Advance `input_revision` when the effective inputs change, including applicable group limits when preparing a new agent execution. The current request governs the editable draft.

Manual Mode writes version `1` drafts. Read their option IDs as unit selections without rewriting existing rows. Agent Mode uses a versioned draft with ordered, unique `{optionId, quantity}` selections per participant and stop. Normalize the Agent Mode API's legacy `optionIds` shape to quantity one before persisting it.

### Agent Admission and Progress

Run, candidate selection, event and queue persistence can be deployed independently of daily allowance accounting. The migration that introduces daily accounting creates the quota settings, their change history and the daily counters, and adds the nullable counter reference to existing runs.

#### `agent_quota_settings`

Stores the two administrator-managed limits. The migration seeds both rows at revision 1.

| Column            | Type          | Nullable | Default / Generation   | Constraint / Rule                   | Meaning                                     |
| ----------------- | ------------- | -------- | ---------------------- | ----------------------------------- | ------------------------------------------- |
| `scope`           | `text`        | No       | —                      | PK; `individual` or `group`         | Quota type.                                 |
| `daily_limit`     | `integer`     | No       | 5 individual, 10 group | 0–100; administrator writes only    | Daily run allowance. 0 suspends new starts. |
| `revision`        | `bigint`      | No       | 1                      | Positive; advances with each change | Expected revision for administrator writes. |
| `last_changed_at` | `timestamptz` | Yes      | —                      | Null exactly when `revision` is 1   | Time of the latest administrator change.    |

#### `agent_quota_setting_changes`

Append-only history of administrator limit changes. An unchanged value records no row.

| Column           | Type          | Nullable | Default / Generation | Constraint / Rule                                | Meaning                                  |
| ---------------- | ------------- | -------- | -------------------- | ------------------------------------------------ | ---------------------------------------- |
| `id`             | `uuid`        | No       | —                    | PK                                               | Change identity and list tie-breaker.    |
| `scope`          | `text`        | No       | —                    | FK to `agent_quota_settings`                     | Changed setting.                         |
| `previous_limit` | `integer`     | No       | —                    | 0–100; differs from `new_limit`                  | Value before the change.                 |
| `new_limit`      | `integer`     | No       | —                    | 0–100                                            | Value after the change.                  |
| `revision`       | `bigint`      | No       | —                    | Greater than 1; unique with `scope`              | Setting revision produced by the change. |
| `admin_id`       | `uuid`        | No       | —                    | FK to `accounts`                                 | Administrator who made the change.       |
| `changed_at`     | `timestamptz` | No       | —                    | Equals the setting's `last_changed_at` at commit | Commit time of the change.               |

#### `agent_daily_usage_counters`

Tracks admitted starts.

| Column           | Type      | Nullable | Default / Generation | Constraint / Rule     | Meaning                                 |
| ---------------- | --------- | -------- | -------------------- | --------------------- | --------------------------------------- |
| `id`             | `uuid`    | No       | —                    | PK                    | Identity of the daily counter.          |
| `account_id`     | `uuid`    | Yes      | —                    | FK to `accounts`      | Owner of an individual counter.         |
| `group_id`       | `uuid`    | Yes      | —                    | FK to `travel_groups` | Owner of a shared counter.              |
| `local_date`     | `date`    | No       | —                    | —                     | Ho Chi Minh City accounting date.       |
| `admitted_count` | `integer` | No       | 0                    | Nonnegative           | Number of runs charged to this counter. |

| Table-Level Constraint | Definition                                                                                                    |
| ---------------------- | ------------------------------------------------------------------------------------------------------------- |
| Owner check            | Exactly one of `account_id` and `group_id` is present.                                                        |
| Daily uniqueness       | Use partial unique keys on `(account_id, local_date)` and `(group_id, local_date)` for the respective owners. |

#### `agent_runs`

Holds each execution and its current durable work state.

| Column                  | Type          | Nullable | Default / Generation | Constraint / Rule                                                                                 | Meaning                                                                                                      |
| ----------------------- | ------------- | -------- | -------------------- | ------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------ |
| `id`                    | `uuid`        | No       | —                    | PK                                                                                                | Execution and telemetry correlation ID.                                                                      |
| `session_id`            | `uuid`        | No       | —                    | Scoped FK to `planning_sessions`                                                                  | Workspace that owns the run.                                                                                 |
| `actor_id`              | `uuid`        | No       | —                    | Scoped FK to `planning_sessions`                                                                  | Session creator and replay scope.                                                                            |
| `start_key`             | `text`        | No       | —                    | Unique with `actor_id`                                                                            | Idempotency key supplied for the start request.                                                              |
| `start_digest`          | `bytea`       | No       | —                    | —                                                                                                 | Canonical fingerprint of the start inputs.                                                                   |
| `usage_counter_id`      | `uuid`        | Yes      | —                    | FK to `agent_daily_usage_counters`, added with the quota tables                                   | Daily counter charged on admission. Null for pre-quota runs.                                                 |
| `input_revision`        | `bigint`      | No       | —                    | —                                                                                                 | Workspace input revision used to admit the run.                                                              |
| `input_snapshot`        | `jsonb`       | No       | —                    | —                                                                                                 | Exact request, applied limits, and mapping of run-local participants to account IDs.                         |
| `checked_release_id`    | `uuid`        | No       | —                    | FK to `checked_releases`                                                                          | Checked release pinned for execution.                                                                        |
| `model_profile_version` | `text`        | No       | —                    | Identifies a retained configuration version                                                       | Provider and model selection pinned at admission.                                                            |
| `weather_evidence`      | `jsonb`       | Yes      | —                    | Validated evidence shape                                                                          | Forecast coverage and values used so far.                                                                    |
| `stage`                 | `text`        | No       | —                    | `proposal`, `generation`, or `repair`                                                             | Current execution stage.                                                                                     |
| `state`                 | `text`        | No       | —                    | `queued`, `processing`, `awaiting_confirmation`, `completed`, `limited`, `failed`, or `cancelled` | Current lifecycle and queue state.                                                                           |
| `stage_revision`        | `bigint`      | No       | —                    | —                                                                                                 | Execution version used to reject stale results.                                                              |
| `progress_revision`     | `bigint`      | No       | —                    | —                                                                                                 | Monotonic version of browser-facing progress.                                                                |
| `progress_code`         | `text`        | Yes      | —                    | —                                                                                                 | Last saved UI milestone.                                                                                     |
| `outcome_code`          | `text`        | Yes      | —                    | —                                                                                                 | Safe reason for a terminal or limited result.                                                                |
| `queued_at`             | `timestamptz` | No       | —                    | —                                                                                                 | Most recent queue entry time, used to claim work.                                                            |
| `claim_token`           | `uuid`        | Yes      | —                    | —                                                                                                 | Identity of the active lease.                                                                                |
| `claim_expires_at`      | `timestamptz` | Yes      | —                    | —                                                                                                 | Time when the lease becomes reclaimable.                                                                     |
| `tool_attempt_count`    | `integer`     | No       | 0                    | 0–12                                                                                              | Cumulative counted tool attempts.                                                                            |
| `repair_rounds_used`    | `integer`     | No       | 0                    | 0–2                                                                                               | Cumulative repair rounds started.                                                                            |
| `processing_ms`         | `integer`     | No       | 0                    | 0–90,000                                                                                          | Charged active time, including unreconciled reservations.                                                    |
| `admitted_at`           | `timestamptz` | No       | —                    | —                                                                                                 | Original admission time, also used for quota accounting once enabled.                                        |
| `first_processing_at`   | `timestamptz` | Yes      | —                    | —                                                                                                 | First execution start. Null identifies a run that never began processing.                                    |
| `finished_at`           | `timestamptz` | Yes      | —                    | Required exactly in terminal states                                                               | End of the run for recovery and retention.                                                                   |
| `checkpoint`            | `jsonb`       | Yes      | —                    | Versioned application schema                                                                      | Stage outputs, scoped recovery context, and best draft or partial result with warnings and validation state. |
| `selection_revision`    | `bigint`      | Yes      | —                    | Scoped FK to `agent_candidate_selections`                                                         | Current selection revision within the run.                                                                   |

| Table-Level Constraint  | Definition                                                                                                                                                                                                                                                                                                                                                                                                                      |
| ----------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Start idempotency       | Unique `(actor_id, start_key)`. The digest covers the submitted inputs and excludes later changes to budgets, caps, or published releases. Authorize the request before replay.                                                                                                                                                                                                                                                 |
| Session and quota scope | `(session_id, actor_id)` references `planning_sessions(id, creator_id)`. Declare `UNIQUE (id, session_id)` for session pointers. After quota activation, the application charges each new admission and checks in the admission transaction that the counter belongs to the actor or the session's group. The column stays nullable so the previous application version can run during rollback; runs it admits stay uncharged. |
| State and lease         | Both lease fields are present exactly when `state` is `processing`. `finished_at` is present exactly when the state is `completed`, `limited`, `failed`, or `cancelled`. A transition out of `processing` clears the lease.                                                                                                                                                                                                     |
| Pinned configuration    | Retain the non-secret model profile while the run can resume. Resolve credentials from deployment configuration. If the profile is unavailable, end the run with a safe reason and preserve the draft.                                                                                                                                                                                                                          |
| Selection scope         | `(id, selection_revision)` references `agent_candidate_selections(run_id, selection_revision)`.                                                                                                                                                                                                                                                                                                                                 |
| Private context         | Only run-local references, authorized non-identifying inputs, and scoped structured tool results are available to the model. Keep raw transcripts and private reasoning out of checkpoints.                                                                                                                                                                                                                                     |

#### `agent_candidate_selections`

Preserves immutable selection versions after confirmation while retaining the currently editable selection.

| Column                | Type          | Nullable | Default / Generation | Constraint / Rule                         | Meaning                                                                                          |
| --------------------- | ------------- | -------- | -------------------- | ----------------------------------------- | ------------------------------------------------------------------------------------------------ |
| `run_id`              | `uuid`        | No       | —                    | PK part; FK to `agent_runs`               | Owning execution.                                                                                |
| `selection_revision`  | `bigint`      | No       | —                    | PK part                                   | Version of the editable or confirmed selection.                                                  |
| `proposal`            | `jsonb`       | No       | —                    | 8–12 eligible candidates for confirmation | Place IDs, participant scores from 0 to 10, one grounded rationale per score, and the day frame. |
| `pinned_place_ids`    | `text[]`      | No       | —                    | Subset of candidates                      | Places the agent must retain after confirmation.                                                 |
| `removed_place_ids`   | `text[]`      | No       | —                    | Subset of candidates; disjoint from pins  | Places the agent must exclude after confirmation.                                                |
| `confirmed_at`        | `timestamptz` | Yes      | —                    | —                                         | Time the creator sealed the selection.                                                           |
| `confirmation_digest` | `bytea`       | Yes      | —                    | —                                         | Fingerprint of the sealed selection.                                                             |

| Table-Level Constraint | Definition                                                                                                                                                                                                                                     |
| ---------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Confirmation rules     | Validate candidate eligibility and score coverage against the run snapshot. The confirmation time and digest are either both present or both absent. Confirmed rows are immutable, so an edit to a confirmed selection creates a new revision. |
| Candidate scores       | Scores range from 0 to 10 for each participant and express suitability. Eligibility does not depend on a minimum score.                                                                                                                        |
| Eligibility shortfall  | Store any partial result and its reason in the run checkpoint. Only a complete proposal can enter the confirmation state.                                                                                                                      |

#### `agent_run_events`

Preserves structured evidence for recovery and stop reports.

| Column           | Type          | Nullable | Default / Generation | Constraint / Rule                                               | Meaning                                                           |
| ---------------- | ------------- | -------- | -------------------- | --------------------------------------------------------------- | ----------------------------------------------------------------- |
| `run_id`         | `uuid`        | No       | —                    | PK part; FK to `agent_runs`                                     | Execution whose structured evidence is recorded.                  |
| `event_no`       | `bigint`      | No       | —                    | PK part                                                         | Stable event sequence within the run.                             |
| `stage_revision` | `bigint`      | No       | —                    | —                                                               | Execution version for this event.                                 |
| `event_type`     | `text`        | No       | —                    | `model_dispatch`, `tool_attempt`, `repair`, or `validation`     | Event detail shape.                                               |
| `recorded_at`    | `timestamptz` | No       | —                    | —                                                               | Time of the event or durable dispatch reservation.                |
| `outcome`        | `text`        | No       | —                    | `reserved`, `succeeded`, `rejected`, `interrupted`, or `failed` | Current event or dispatch outcome.                                |
| `details`        | `jsonb`       | No       | —                    | Versioned per event type                                        | Sanitized metadata needed for recovery or stop-report provenance. |

| Table-Level Constraint   | Definition                                                                                                                                                                          |
| ------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Pending dispatch details | Model or tool dispatch records the reserved execution time and safe attempt reference for recovery. Reconcile the reservation once under the current claim.                         |
| Stop-report evidence     | Keep tool name, call origin, argument validity, repair number, and validation rule or outcome as applicable. Record stable rule codes and affected stop references where available. |

### Accepted Schedules and Reports

#### `schedules`

Identifies a saved itinerary.

| Column                | Type          | Nullable | Default / Generation | Constraint / Rule                                     | Meaning                                          |
| --------------------- | ------------- | -------- | -------------------- | ----------------------------------------------------- | ------------------------------------------------ |
| `id`                  | `uuid`        | No       | —                    | PK                                                    | Saved itinerary identity.                        |
| `session_id`          | `uuid`        | No       | —                    | Unique; FK to `planning_sessions`                     | Source workspace, with at most one initial Save. |
| `creator_id`          | `uuid`        | No       | —                    | FK to `accounts`; matches session                     | Owner of the itinerary.                          |
| `group_id`            | `uuid`        | Yes      | —                    | FK to `travel_groups`; matches session                | Group scope when shared.                         |
| `mode`                | `text`        | No       | —                    | `manual` or `agent`; matches `planning_sessions.mode` | Original planning mode.                          |
| `current_revision_no` | `bigint`      | No       | —                    | Scoped FK to `schedule_revisions`                     | Current accepted revision of this itinerary.     |
| `created_at`          | `timestamptz` | No       | —                    | —                                                     | Initial publication time.                        |
| `updated_at`          | `timestamptz` | No       | —                    | —                                                     | Latest accepted update time for schedule lists.  |

| Table-Level Constraint | Definition                                                                                                                                                                              |
| ---------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Current revision FK    | `(id, current_revision_no)` references `schedule_revisions(schedule_id, revision_no)`. Defer this constraint during initial Save to allow the schedule and revision to commit together. |
| Scope invariant        | Copy immutable creator, group, and mode from the linked workspace in the initial Save transaction.                                                                                      |

#### `schedule_revisions`

Stores immutable accepted content.

| Column               | Type          | Nullable | Default / Generation | Constraint / Rule                                         | Meaning                                                                              |
| -------------------- | ------------- | -------- | -------------------- | --------------------------------------------------------- | ------------------------------------------------------------------------------------ |
| `schedule_id`        | `uuid`        | No       | —                    | PK part; FK to `schedules`                                | Itinerary being revised.                                                             |
| `revision_no`        | `bigint`      | No       | —                    | PK part                                                   | Immutable acceptance revision number.                                                |
| `accepted_by`        | `uuid`        | No       | —                    | FK to `accounts`                                          | Creator or authorized editor who submitted it.                                       |
| `accepted_at`        | `timestamptz` | No       | —                    | —                                                         | Commit time of acceptance.                                                           |
| `checked_release_id` | `uuid`        | No       | —                    | FK to `checked_releases`                                  | Checked version used in acceptance.                                                  |
| `originating_run_id` | `uuid`        | Yes      | —                    | FK to `agent_runs`; workspace scope checked at acceptance | Agent run of this session that supplied the original material, even when edited.     |
| `origin_place_id`    | `text`        | No       | —                    | Scoped FK to `checked_places`                             | Starting location in this checked release.                                           |
| `start_date`         | `date`        | No       | —                    | —                                                         | First local trip date.                                                               |
| `end_date`           | `date`        | No       | —                    | No earlier than `start_date`                              | Last local trip date, inclusive.                                                     |
| `day_windows`        | `jsonb`       | No       | —                    | Application-validated shape                               | Accepted local-hour windows by date.                                                 |
| `budget_vnd`         | `bigint`      | No       | —                    | —                                                         | Applicable individual or total group spending limit at acceptance.                   |
| `warnings`           | `jsonb`       | No       | —                    | Application-validated shape                               | Saved warnings as `{code, date, civilDate, stopId}`; messages are generated on read. |
| `weather_evidence`   | `jsonb`       | No       | —                    | Validated evidence shape                                  | Forecast evidence used at acceptance, including evaluated coverage and gaps.         |

| Table-Level Constraint | Definition                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| ---------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Origin FK              | `(checked_release_id, origin_place_id)` references `checked_places`. Declare `UNIQUE (schedule_id, revision_no, checked_release_id)` for stop references.                                                                                                                                                                                                                                                                                                              |
| Day windows            | Store each local date with its opening and closing minute offsets from local midnight. The dates are within the trip, windows are ordered and nonoverlapping, and an overnight close can extend into the next local date.                                                                                                                                                                                                                                              |
| Weather evidence       | Record forecast location and hourly valid instant, with the provider, issue or retrieval time, and probability on a 0–100 scale when available. Record the requested rounded coordinates and the provider's grid coordinates. Open-Meteo values describe the preceding hour, so store each against the clock hour it covers. Distinguish missing in-horizon hours from dates outside the forecast horizon and from an observed zero. Use the same shape in agent runs. |
| Run provenance         | The originating run, when present, must belong to the schedule's source workspace. Preserve it when the accepted draft is manually edited or shared updates follow.                                                                                                                                                                                                                                                                                                    |

#### `schedule_participants`

Records the accepted participant snapshot.

| Column                | Type     | Nullable | Default / Generation | Constraint / Rule                          | Meaning                                           |
| --------------------- | -------- | -------- | -------------------- | ------------------------------------------ | ------------------------------------------------- |
| `schedule_id`         | `uuid`   | No       | —                    | PK part; scoped FK to `schedule_revisions` | Itinerary with the selected participant.          |
| `revision_no`         | `bigint` | No       | —                    | PK part; scoped FK to `schedule_revisions` | Accepted participant snapshot revision.           |
| `account_id`          | `uuid`   | No       | —                    | PK part; FK to `accounts`                  | Selected traveler.                                |
| `personal_cap_vnd`    | `bigint` | Yes      | —                    | —                                          | Traveler's own group cap at acceptance, when set. |
| `estimated_spend_vnd` | `bigint` | No       | —                    | —                                          | Accepted estimate for this traveler.              |

| Table-Level Constraint | Definition                                                                                                                                                                                   |
| ---------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Revision FK            | `(schedule_id, revision_no)` references `schedule_revisions`.                                                                                                                                |
| Total estimate         | Save exactly the creator for an individual itinerary and at least one currently eligible group member for a group itinerary. Derive the group total from the accepted participant estimates. |

#### `schedule_stops`

Stores each accepted visit.

| Column               | Type          | Nullable | Default / Generation | Constraint / Rule                                        | Meaning                                                                                               |
| -------------------- | ------------- | -------- | -------------------- | -------------------------------------------------------- | ----------------------------------------------------------------------------------------------------- |
| `schedule_id`        | `uuid`        | No       | —                    | PK part; scoped FK to `schedule_revisions`               | Itinerary of the stop.                                                                                |
| `revision_no`        | `bigint`      | No       | —                    | PK part; scoped FK to `schedule_revisions`               | Accepted stop revision.                                                                               |
| `stop_id`            | `uuid`        | No       | —                    | PK part                                                  | Workspace-local identity of the scheduled visit.                                                      |
| `day_date`           | `date`        | No       | —                    | —                                                        | Local date that owns the planning window, including stops after midnight within its overnight window. |
| `position`           | `integer`     | No       | —                    | Positive; unique per day and revision                    | Visit order within the day.                                                                           |
| `starts_at`          | `timestamptz` | No       | —                    | —                                                        | Accepted visit start.                                                                                 |
| `ends_at`            | `timestamptz` | No       | —                    | Later than `starts_at`                                   | Accepted visit end.                                                                                   |
| `checked_release_id` | `uuid`        | No       | —                    | Matches schedule revision; scoped FK to `checked_places` | Checked version for the stop's place.                                                                 |
| `place_id`           | `text`        | No       | —                    | Scoped FK to `checked_places`                            | Place visited at this stop.                                                                           |

| Table-Level Constraint | Definition                                                                                                                                                                                                                                  |
| ---------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Order and release      | Declare `UNIQUE (schedule_id, revision_no, day_date, position)` and `UNIQUE (schedule_id, revision_no, stop_id, checked_release_id, place_id)`. The FK from `(schedule_id, revision_no, checked_release_id)` targets the accepted revision. |
| Checked place FK       | `(checked_release_id, place_id)` references `checked_places`. Preserve the stop ID when moving the stop. Replacing the visit allocates a new stop ID.                                                                                       |

#### `schedule_stop_options`

Records priced options selected by a participant for an accepted stop.

| Column               | Type     | Nullable | Default / Generation | Constraint / Rule                             | Meaning                                 |
| -------------------- | -------- | -------- | -------------------- | --------------------------------------------- | --------------------------------------- |
| `schedule_id`        | `uuid`   | No       | —                    | PK part; scoped FK to stop and participant    | Itinerary owning the selection.         |
| `revision_no`        | `bigint` | No       | —                    | PK part; scoped FK to stop and participant    | Accepted revision owning the selection. |
| `stop_id`            | `uuid`   | No       | —                    | PK part; scoped FK to `schedule_stops`        | Stop to which the option applies.       |
| `account_id`         | `uuid`   | No       | —                    | PK part; scoped FK to `schedule_participants` | Traveler who selected the option.       |
| `option_id`          | `text`   | No       | —                    | PK part; scoped FK to `priced_options`        | Checked option selected.                |
| `quantity`           | `bigint` | No       | 1                    | From 1 through 9007199254740991               | Whole units of the selected option.     |
| `checked_release_id` | `uuid`   | No       | —                    | Matches stop; scoped FK to `priced_options`   | Checked release for the option.         |
| `place_id`           | `text`   | No       | —                    | Matches stop; scoped FK to `priced_options`   | Place that offers the option.           |

| Table-Level Constraint     | Definition                                                                                                                                                                                 |
| -------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Stop and participant scope | The stop FK uses `schedule_stops(schedule_id, revision_no, stop_id, checked_release_id, place_id)`. The participant FK uses `schedule_participants(schedule_id, revision_no, account_id)`. |
| Checked option FK          | `(checked_release_id, place_id, option_id)` references `priced_options`.                                                                                                                   |

Add `quantity` with a constant default of one so existing accepted selections remain valid without a data rewrite. Keep legacy and Manual Mode selections at one. Check the migration lock and constraint-validation cost on a populated PostgreSQL 18 baseline.

#### `planning_calendar_uses`

Holds typed references to the immutable holiday releases used for agent processing or schedule acceptance.

| Column                | Type      | Nullable | Default / Generation | Constraint / Rule                        | Meaning                                     |
| --------------------- | --------- | -------- | -------------------- | ---------------------------------------- | ------------------------------------------- |
| `id`                  | `uuid`    | No       | —                    | PK                                       | Identity for a calendar evidence reference. |
| `run_id`              | `uuid`    | Yes      | —                    | FK to `agent_runs`                       | Owning run for execution evidence.          |
| `schedule_id`         | `uuid`    | Yes      | —                    | Scoped FK to `schedule_revisions`        | Owning itinerary for acceptance evidence.   |
| `revision_no`         | `bigint`  | Yes      | —                    | Scoped FK to `schedule_revisions`        | Owning acceptance revision.                 |
| `calendar_release_id` | `uuid`    | No       | —                    | Scoped FK to `holiday_calendar_releases` | Exact calendar version used.                |
| `calendar_year`       | `integer` | No       | —                    | Agrees with release                      | Calendar year this evidence covers.         |

| Table-Level Constraint | Definition                                                                                                                                                                                                                                         |
| ---------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Owner check            | A run-owned row requires `run_id` and a null `schedule_id` and `revision_no`. A revision-owned row requires both revision fields and a null `run_id`. The composite revision FK uses `MATCH FULL`.                                                 |
| Year and uniqueness    | `(calendar_release_id, calendar_year)` references `holiday_calendar_releases(id, calendar_year)`. Use partial unique keys on `(run_id, calendar_year)` for run-owned rows and `(schedule_id, revision_no, calendar_year)` for revision-owned rows. |
| Missing coverage       | Derive coverage for the recorded trip dates from the pinned releases and their inclusive ranges. A year without a pinned release and dates outside its range remain uncovered for that owner.                                                      |

#### `schedule_save_requests`

Holds successful initial Save replay mappings.

| Column           | Type     | Nullable | Default / Generation | Constraint / Rule                 | Meaning                                                |
| ---------------- | -------- | -------- | -------------------- | --------------------------------- | ------------------------------------------------------ |
| `actor_id`       | `uuid`   | No       | —                    | PK part; FK to `accounts`         | Creator's replay scope.                                |
| `save_key`       | `text`   | No       | —                    | PK part                           | Idempotency key of successful initial Save.            |
| `request_digest` | `bytea`  | No       | —                    | —                                 | Fingerprint of the reviewed submission.                |
| `schedule_id`    | `uuid`   | No       | —                    | Scoped FK to `schedule_revisions` | Committed itinerary.                                   |
| `revision_no`    | `bigint` | No       | —                    | Scoped FK to `schedule_revisions` | Exact accepted revision returned on authorized replay. |

| Table-Level Constraint | Definition                                                                                                                                                                                               |
| ---------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Acceptance FK          | `(schedule_id, revision_no)` references the first accepted revision. Replays require current authorization and the original digest. A reused key with different submitted content conflicts.             |
| Key binding            | Insert with `ON CONFLICT DO NOTHING` after the replay check. When no row returns, roll back and retry the whole Save once, which then resolves to replay or conflict. A rejected Save writes no mapping. |

#### `planning_events`

Records planning interactions in both modes for time-to-save measurement.

| Column           | Type          | Nullable | Default / Generation | Constraint / Rule                                                                                                | Meaning                                       |
| ---------------- | ------------- | -------- | -------------------- | ---------------------------------------------------------------------------------------------------------------- | --------------------------------------------- |
| `session_id`     | `uuid`        | No       | —                    | PK part; FK to `planning_sessions`                                                                               | Session the event belongs to.                 |
| `sequence_no`    | `bigint`      | No       | —                    | PK part; positive, increasing within the session                                                                 | Event order.                                  |
| `kind`           | `text`        | No       | —                    | `planning_started`, `inputs_changed`, `draft_edited`, `violations_observed`, `save_rejected`, or `save_accepted` | Interaction recorded.                         |
| `occurred_at`    | `timestamptz` | No       | —                    | —                                                                                                                | Server time of the interaction.               |
| `input_revision` | `bigint`      | No       | —                    | Positive                                                                                                         | Input revision the event refers to.           |
| `draft_revision` | `bigint`      | No       | —                    | Positive                                                                                                         | Draft revision the event refers to.           |
| `detail`         | `jsonb`       | No       | `'{}'`               | Application-validated shape                                                                                      | Violation codes or the rejection reason only. |

| Table-Level Constraint | Definition                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| ---------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Violations once        | Partial unique index on `(session_id, input_revision, draft_revision)` where `kind = 'violations_observed'`.                                                                                                                                                                                                                                                                                                                                                                                                        |
| Write rules            | Write start, input change, draft edit and accepted Save events in the same transaction as the change. Write a rejected Save, with its violations, in its own transaction after the decision, only while the session is open; a replay writes nothing. Allocate `sequence_no` while holding the session row lock. Only evaluations produced by writes and Save attempts record violations, without `scheduleEmpty`. Mode and scope come from the session. Events carry no names, email addresses, caps or free text. |

#### `stop_reports`

Stores feedback about an accepted stop.

| Column        | Type          | Nullable | Default / Generation | Constraint / Rule                                 | Meaning                                         |
| ------------- | ------------- | -------- | -------------------- | ------------------------------------------------- | ----------------------------------------------- |
| `id`          | `uuid`        | No       | —                    | PK                                                | Feedback report identity.                       |
| `reporter_id` | `uuid`        | No       | —                    | FK to `accounts`                                  | Traveler who submitted it.                      |
| `schedule_id` | `uuid`        | No       | —                    | Scoped FK to `schedule_stops`                     | Itinerary of the reported visit.                |
| `revision_no` | `bigint`      | No       | —                    | Scoped FK to `schedule_stops`                     | Exact revision on which the report was made.    |
| `stop_id`     | `uuid`        | No       | —                    | Scoped FK to `schedule_stops`                     | Visit being reported.                           |
| `reason`      | `text`        | No       | —                    | `closed`, `wrong_price`, `too_far`, or `poor_fit` | Traveler's classification of the problem.       |
| `reported_at` | `timestamptz` | No       | —                    | —                                                 | Submission time for the authorized report list. |

| Table-Level Constraint | Definition                                                                                                                                               |
| ---------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Stop scope             | `(schedule_id, revision_no, stop_id)` references the exact row in `schedule_stops`.                                                                      |
| Report access          | Travelers see an authorized report projection. Operators with access to the originating run can inspect its tool calls, repairs, and blocked violations. |

### Admission, Execution, and Acceptance

#### Run Admission

- Authorize Start against the session and group before resolving the idempotency key. A matching retry returns the original run. A reused key with different submitted inputs conflicts.
- When applicable, take publication locks first, then lock ordered account rows, the group, queue capacity, the session and run rows in sequence. Use the transaction-scoped queue-capacity lock for transitions that add pending work and check the pending-work bound under that lock. Recheck authorization, input revision and admission facts under their owning locks. A rejected start leaves its key unbound.
- Under the publication locks, pin the checked release and available calendar releases for all civil years covered by the planning windows, including overnight spillover. Commit the run, the session's current run pointer, queued proposal work and cancellation of any superseded nonterminal run together.
- With daily accounting active, lock the applicable quota setting with `FOR SHARE` after the session lock, then create or lock the owner's counter for the date, and commit one charge in the same transaction as the new run. Evaluate the allowance before counting pending work. An administrator change locks its setting row `FOR UPDATE`, checks the expected revision, and updates the setting with its change row in one transaction, so a start uses the limit committed before its decision. Derive the owner from the actor or the session's immutable group scope and the accounting date from the new admission time in Ho Chi Minh City. Report the next local midnight when the allowance is exhausted. Pre-quota runs stay uncharged. Retries, recovery and same-run regeneration preserve the original mapping, including after cancellation or failure.

#### Selection and Execution

- Seal the exact selection revision after checking the current run, session inputs, and proposal. Queue generation in the same transaction and treat matching confirmation retries as the same transition. Reconfirm a changed selection, and start a new run when the creator requests regeneration after changing trip inputs.
- Claim queued work or work with an expired lease in a short transaction, skipping locked candidates and assigning a fresh lease token. Before committing a result, require an open session and match the claim, stage revision, current run, current permissions, and applicable input and draft revisions.
- Reserve processing time and record dispatch before calling a model or tool. Count rejected tool attempts and backend-issued calculator and validator calls. Reserve capacity for the mandatory pair before optional calls or repairs.
- Charge active stage time and dependency waits. Pause while waiting for creator confirmation or executor capacity. After interruption, retain the charge for unresolved dispatches and recheck remaining limits before a new attempt.
- Persist each milestone before notifying SSE. Verify confirmed pins and removals on generated drafts and repairs. Direct edits to agent material remain subject to the ordinary acceptance rules for the revised inputs.
- Bound temporary throttling retries by the remaining run time and respect any provider-directed wait. On exhausted provider quota, spending cap rejection, cancellation, or a run limit, stop dispatch and preserve the best available result. Fence late results and release the claim.
- Record a safe reason for the UI. Use a red warning when a run or provider limit prevents progress, and require the ordinary Save checks for any partial draft.

#### Schedule Review and Save

- Authorize the exact submission before resolving any Save replay. Validate the payload shape before applying scheduling rules. Check the reviewed inputs, stop and item references, opening periods, travel gaps, public holidays, and applicable forecasts outside the write transaction.
- Evaluate opening times in local civil time, including dates reached by overnight windows. A stop must fit its trip window and one applicable opening period. Resolve weekday or holiday hours using the calendar and place exceptions described under Checked Places and Public Holidays.
- Validate stop order and motorbike travel gaps against the accepted release. Use the chosen origin for the first leg where applicable.
- Reject an outdoor stop if it overlaps an applicable hour with rain probability above 60%. Persist warnings for missing applicable in-horizon forecast hours.
- Calculate spending per stop and participant using the listed visit price when `has_default_visit_price` is true or the price of one selected `covers_visit` option. Add the selected `add_on` charges. Reject unresolved selections, multiple options covering the visit, and missing required costs.
- For an individual trip, check the traveler's estimate against their budget. For a group trip, compare the sum with the group budget and each estimate with the lowest cap set among the selected participants, if any. Only selected participants contribute spending or caps.
- Bind the reviewed draft or edit to its input and schedule revisions and per-participant estimates. If current prices change an estimate, present the new estimate for review before accepting the submission.
- Before validating a Save, read the creator's session and resolve any replay mapping; return the original schedule or a conflict without validation, and refuse a session that is not open. Only then check the active release, refresh the forecast and validate.
- In the write transaction, reauthorize, resolve any replay, and lock or compare the relevant draft or saved revision. Recheck actor and participant eligibility, membership, budgets, caps, active releases, and forecast freshness. Use the same lock scopes as their writers and a consistent lock order. Take the locks in this order:
  1. the shared publication locks for checked data and every covered calendar year, including years without a release, in ascending order;
  2. the creator's and participants' account rows `FOR SHARE`, ordered by ID;
  3. the group row `FOR UPDATE`, through a Travel Groups operation that returns the budget and eligible members' caps from the same snapshot;
  4. the session or schedule row `FOR UPDATE`.

  Resolve the replay again after the session lock.

- On initial Save, insert the schedule and first revision, mark the session saved, and record the replay result and visibility in the same transaction. For a shared update, require the expected saved revision, insert its successor, and advance the current revision atomically. A stale or rejected write leaves the previous saved revision intact.
- Show current group budget status by comparing the accepted participants' estimates against current limits. Preserve the accepted costs and evidence for the saved revision.

Draft and run access is scoped to the creator, with privileged access to retained report evidence. Profile access is owner-scoped. Group viewers receive the accepted schedule and authorized participant spending fields.

#### Operational Telemetry

Export latency, token and cache usage, model cost, queue delays, quota changes and rejections, and planning interaction events through OpenTelemetry to Grafana Cloud. PostgreSQL keeps the workflow state, limit accounting, scoped evidence required for recovery and stop reports, and `planning_events` for time-to-save comparisons. The evaluation runner uses isolated inputs and produces fresh plan and tool-log files.

## Community Publishing and Companion Matching

FR-18–FR-20, CON-03, FEAT-012, FEAT-015, FEAT-016.

### Posts and Moderation

#### `posts`

Gives moment and promotional posts a shared interaction target.

| Column                | Type          | Nullable | Default / Generation | Constraint / Rule                                                    | Meaning                                                                                                                                     |
| --------------------- | ------------- | -------- | -------------------- | -------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------- |
| `id`                  | `uuid`        | No       | —                    | PK                                                                   | Common interaction target for moments and promotions.                                                                                       |
| `author_id`           | `uuid`        | No       | —                    | FK to `accounts`                                                     | Member or business account that owns the post.                                                                                              |
| `kind`                | `text`        | No       | —                    | `moment` or `promotion`                                              | Publication workflow.                                                                                                                       |
| `current_revision_no` | `bigint`      | No       | —                    | Scoped FK to `post_revisions`                                        | Current submitted content.                                                                                                                  |
| `state`               | `text`        | No       | —                    | `pending_review`, `published`, `rejected`, `withdrawn`, or `removed` | Current moderation and display state.                                                                                                       |
| `created_at`          | `timestamptz` | No       | —                    | —                                                                    | Creation time used for the owner's list.                                                                                                    |
| `visible_since`       | `timestamptz` | Yes      | —                    | —                                                                    | Publication time used for the public list. A moment keeps its original publication time across edits; a promotion sets it on each approval. |
| `create_key`          | `text`        | Yes      | —                    | 16–128 chars                                                         | Author's idempotency key for the creating request. Required for moments and promotions.                                                     |
| `create_digest`       | `bytea`       | Yes      | —                    | 32 bytes                                                             | SHA-256 of the canonical creating request, compared on replay.                                                                              |

| Table-Level Constraint | Definition                                                                                                                                                                                        |
| ---------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Current revision FK    | `(id, current_revision_no)` references `post_revisions(post_id, revision_no)`, deferred for the initial insert.                                                                                   |
| Public visibility      | `visible_since` is present exactly when `state` is `published`. Likes and comments follow the current post visibility.                                                                            |
| Moment states          | A `moment` is `published` or `withdrawn`. A `promotion` moves across `pending_review`, `published`, `rejected`, `withdrawn`, and `removed` (FEAT-016).                                            |
| Creation key           | `create_key` and `create_digest` are both present or both null, and present for every `moment` and `promotion`. Partial unique key `(author_id, kind, create_key)` where `create_key` is present. |

#### `post_revisions`

Stores the immutable content of each submission.

| Column         | Type          | Nullable | Default / Generation | Constraint / Rule             | Meaning                       |
| -------------- | ------------- | -------- | -------------------- | ----------------------------- | ----------------------------- |
| `post_id`      | `uuid`        | No       | —                    | PK part; FK to `posts`        | Post that owns the content.   |
| `revision_no`  | `bigint`      | No       | —                    | PK part                       | Immutable submission version. |
| `content`      | `jsonb`       | No       | —                    | Validated rich-text structure | Submitted post body.          |
| `submitted_at` | `timestamptz` | No       | —                    | —                             | Submission time.              |

#### `post_revision_images`

Stores the immutable ordered gallery of optional images attached to a promotional post revision.

| Column        | Type       | Nullable | Default / Generation | Constraint / Rule                             | Meaning                                                                            |
| ------------- | ---------- | -------- | -------------------- | --------------------------------------------- | ---------------------------------------------------------------------------------- |
| `post_id`     | `uuid`     | No       | —                    | PK part; scoped FK to `post_revisions`        | Promotional post owning the revision.                                              |
| `revision_no` | `bigint`   | No       | —                    | PK part; scoped FK to `post_revisions`        | Immutable revision owning this image gallery.                                      |
| `position`    | `smallint` | No       | —                    | PK part; `0` to `3`                           | Zero-based display order (at most 4 images per revision).                          |
| `image_id`    | `uuid`     | No       | —                    | Unique per `(post_id, revision_no, image_id)` | Stable image identity reused across revisions when retained during edits.          |
| `url`         | `text`     | No       | —                    | Nonblank validated HTTPS URL                  | Controlled media storage URL for the validated JPEG, PNG, or WebP image (≤ 2 MiB). |

| Table-Level Constraint | Definition                                                                                                                                                                             |
| ---------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Revision FK            | `(post_id, revision_no)` references `post_revisions(post_id, revision_no)`. R2 objects referenced by any committed revision are retained for moderation history inspection (FEAT-016). |

#### `post_moderation_events`

Records administrator decisions on exact promotional revisions.

| Column        | Type          | Nullable | Default / Generation | Constraint / Rule                                                                                   | Meaning                                   |
| ------------- | ------------- | -------- | -------------------- | --------------------------------------------------------------------------------------------------- | ----------------------------------------- |
| `id`          | `uuid`        | No       | —                    | PK                                                                                                  | Moderation decision identity.             |
| `post_id`     | `uuid`        | No       | —                    | Scoped FK to `post_revisions`                                                                       | Post being moderated.                     |
| `revision_no` | `bigint`      | No       | —                    | Scoped FK to `post_revisions`                                                                       | Exact content version that was reviewed.  |
| `admin_id`    | `uuid`        | No       | —                    | FK to `accounts`                                                                                    | Reviewer making the decision.             |
| `decision`    | `text`        | No       | —                    | `approve`, `reject`, or `remove`                                                                    | Administrator action.                     |
| `recorded_at` | `timestamptz` | No       | —                    | —                                                                                                   | Decision time for the moderation history. |
| `reason`      | `text`        | Yes      | —                    | Required nonblank `1`–`500` chars for `reject` and `remove`; optional `1`–`500` chars for `approve` | Explanation recorded by the reviewer.     |

| Table-Level Constraint | Definition                                                                            |
| ---------------------- | ------------------------------------------------------------------------------------- |
| Moderated version FK   | `(post_id, revision_no)` references the exact submitted revision in `post_revisions`. |

#### `post_likes`

Uses primary key `(post_id, account_id)` to represent one active like by an eligible user.

| Column       | Type   | Nullable | Default / Generation | Constraint / Rule         | Meaning                               |
| ------------ | ------ | -------- | -------------------- | ------------------------- | ------------------------------------- |
| `post_id`    | `uuid` | No       | —                    | PK part; FK to `posts`    | Post receiving the like.              |
| `account_id` | `uuid` | No       | —                    | PK part; FK to `accounts` | Eligible account that added the like. |

#### `post_comments`

Holds each independently listed comment.

| Column          | Type          | Nullable | Default / Generation | Constraint / Rule | Meaning                                                      |
| --------------- | ------------- | -------- | -------------------- | ----------------- | ------------------------------------------------------------ |
| `id`            | `uuid`        | No       | —                    | PK                | Comment identity.                                            |
| `post_id`       | `uuid`        | No       | —                    | FK to `posts`     | Post receiving the comment.                                  |
| `author_id`     | `uuid`        | No       | —                    | FK to `accounts`  | Account that wrote the comment.                              |
| `body`          | `text`        | Yes      | —                    | 1–1,000 chars     | Trimmed comment text. Null after deletion.                   |
| `created_at`    | `timestamptz` | No       | —                    | —                 | Creation time used for discussion order.                     |
| `deleted_at`    | `timestamptz` | Yes      | —                    | —                 | Deletion time by the comment's author.                       |
| `create_key`    | `text`        | No       | —                    | 16–128 chars      | Author's idempotency key for the creating request.           |
| `create_digest` | `bytea`       | No       | —                    | 32 bytes          | SHA-256 of the post ID and trimmed text, compared on replay. |

| Table-Level Constraint | Definition                                                                                     |
| ---------------------- | ---------------------------------------------------------------------------------------------- |
| Comment tombstone      | `body` is null exactly when `deleted_at` is present. A deleted comment keeps its other fields. |
| Creation key           | Unique `(author_id, create_key)`.                                                              |

Moment posts start published under member ownership. Business accounts submit their own promotions and may edit or withdraw them. For promotional edits, insert a new revision, mark it pending and clear public visibility in one transaction.

Publish a moment by inserting the post with `ON CONFLICT (author_id, kind, create_key) DO NOTHING` and its first revision in one transaction, relying on the deferred revision FK. When no row is returned, read the existing post in a **separate statement** and compare `create_digest` for a replay or a reused key. Add comments the same way on `(author_id, create_key)`.

A moment edit locks the post, checks the author, `published` state and expected `current_revision_no`, inserts the next revision and advances `current_revision_no` in one transaction. It leaves `visible_since` unchanged. The last edit time is the current revision's `submitted_at` when `current_revision_no` is above 1. Withdrawal sets `state` to `withdrawn` and clears `visible_since`. Deleting a comment sets `deleted_at` and clears `body`.

Public reads, lists and counts show a post, like or comment only when its writer's account is `active`, by joining `accounts.status` at read time. Count likes and visible comments on read rather than storing counters, so suspension and reactivation change them without rewriting rows.

Moderation locks the post (`FOR UPDATE`) and, on approval, locks the owning business account (`FOR SHARE`) to confirm `status = 'active'`, checks the expected revision and permitted transition, then commits the decision history and visibility together. Withdrawal and removal preserve submitted text, attached revision images, interactions, and earlier decisions. Promotional image uploads happen outside the database transaction with best-effort cleanup of orphaned uploads only when the write fails. Require current post visibility and actor eligibility before adding a like or comment.

Lock the post for that check, using a shared row lock for likes and comments, so moderation, withdrawal or edits cannot change visibility during the write. Hide interactions with the post when it is withdrawn, removed or pending.

### Matching Eligibility and Reports

#### `member_blocks`

Stores a directed block under primary key `(blocker_id, blocked_id)`.

| Column       | Type          | Nullable | Default / Generation | Constraint / Rule                      | Meaning                                 |
| ------------ | ------------- | -------- | -------------------- | -------------------------------------- | --------------------------------------- |
| `blocker_id` | `uuid`        | No       | —                    | PK part; FK to `accounts`; member only | Member who blocked another member.      |
| `blocked_id` | `uuid`        | No       | —                    | PK part; FK to `accounts`; member only | Member excluded by this directed block. |
| `blocked_at` | `timestamptz` | No       | —                    | —                                      | Time the block took effect.             |

| Table-Level Constraint | Definition                                                                      |
| ---------------------- | ------------------------------------------------------------------------------- |
| Distinct accounts      | `blocker_id` and `blocked_id` differ. Either block direction excludes the pair. |

#### `member_reports`

Stores independently submitted reports.

| Column                | Type          | Nullable | Default / Generation | Constraint / Rule             | Meaning                            |
| --------------------- | ------------- | -------- | -------------------- | ----------------------------- | ---------------------------------- |
| `id`                  | `uuid`        | No       | —                    | PK                            | Member report identity.            |
| `reporter_id`         | `uuid`        | No       | —                    | FK to `accounts`; member only | Member who made the report.        |
| `reported_account_id` | `uuid`        | No       | —                    | FK to `accounts`; member only | Other member being reported.       |
| `reason`              | `text`        | No       | —                    | —                             | Concern submitted by the reporter. |
| `reported_at`         | `timestamptz` | No       | —                    | —                             | Report submission time.            |

| Table-Level Constraint | Definition                                      |
| ---------------------- | ----------------------------------------------- |
| Distinct accounts      | `reporter_id` and `reported_account_id` differ. |

Read current consent, eligible account states and blocks in both directions before requesting a score and again before returning it. Scores are computed on demand through the Model Adapter. The matching view exposes only permitted display fields and the score.

Interest profiles, emails, blocks and reports remain restricted.

## Search and Initial Indexes

### Bilingual Full-Text Search

Create an explicit UTF-8 text-search configuration derived from `pg_catalog.simple`, with `unaccent` followed by `simple` on word token types. Normalize document and query input to NFC and use the same configuration on both sides. This keeps Vietnamese and English tokens without English stemming or English stop-word removal.

The PostgreSQL 18 rules fold diacritics including `đ` to `d`. Original text remains available for display.

| Surface                      | Search Document                                                                                                                                                                               | Lookup and Ordering                                                                                                                                                                                                                                                                                                    |
| ---------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Place discovery              | `checked_places.search_document` gives priority to `name_vi` and `name`, with category, district, address, and description as secondary terms. Omit a missing English name from the document. | Filter to the active checked release and apply structured filters, including matching opening periods without duplicating rows. Order text matches by rank and stable place ID. Browse without terms uses the localized display name and stable place ID. English display falls back to `name_vi` when `name` is null. |
| Administrator account lookup | `accounts.search_document` includes display names and searchable email tokens.                                                                                                                | Restrict to authorized administrator searches of member and business accounts and apply role or status filters when requested. Use the unique email key for exact canonical email lookup. Order search results by rank and ID.                                                                                         |

Store each `tsvector` and maintain it in the same write as its source fields through a database trigger. Use a GIN index on each document. Build queries with bounded input and `plainto_tsquery` using the same configuration. Use structured browsing for a blank query and return no text matches for nonblank input that yields no tokens.

Full-text search matches tokens. Substring, fuzzy matching, and language-specific ranking can be evaluated against observed queries.

Recompute stored vectors and rebuild affected indexes if the search configuration changes.

[PostgreSQL 18 Text Search Indexes](https://www.postgresql.org/docs/18/textsearch-indexes.html) · [Unaccent](https://www.postgresql.org/docs/18/unaccent.html) · [PostgreSQL 18 Unaccent Rules](https://github.com/postgres/postgres/blob/REL_18_STABLE/contrib/unaccent/unaccent.rules)

### Initial Access Paths

Primary and unique keys already support exact identity, replay, versioned detail, travel direction, option and token lookups. PostgreSQL creates indexes for those keys. The following additional paths serve frequent lists, operational queries or recovery.

| Read or Write Path                                     | Initial Index                                                                                                                                                                                                                                     |
| ------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Place keyword and administrator keyword search         | GIN on `checked_places.search_document` and `accounts.search_document`.                                                                                                                                                                           |
| Find a member's groups                                 | B-tree on `group_memberships(account_id, joined_at DESC, group_id)`.                                                                                                                                                                              |
| Revoke an account's grants and clean up expired tokens | B-tree on `refresh_grants(account_id)` for revocation, and on `refresh_tokens(grant_id)` to find both consumed and current tokens in an expired family.                                                                                           |
| List business accounts and check invitation limits     | Partial B-tree on `accounts(created_at DESC, id DESC)` where `role = 'business'`, and B-tree on `business_invitations(account_id, created_at DESC, id DESC)` for latest invitation lookup and 24-hour issuance-limit accounting.                  |
| List managed accounts and inspect status history       | Partial B-tree on `accounts(created_at DESC, id DESC)` where `role IN ('member', 'business')`, and B-tree on `account_status_actions(account_id, acted_at DESC, id DESC)` for account detail history.                                             |
| Resume the creator's latest open planning work         | Partial B-tree on `planning_sessions(creator_id, updated_at DESC, id)` for open sessions.                                                                                                                                                         |
| Read an owner's daily allowance                        | Partial unique keys on `agent_daily_usage_counters(account_id, local_date)` and `(group_id, local_date)`.                                                                                                                                         |
| List daily limit changes                               | B-tree on `agent_quota_setting_changes(changed_at DESC, id DESC)` and `(scope, changed_at DESC, id DESC)`.                                                                                                                                        |
| Claim pending or expired agent work                    | Partial B-trees on `agent_runs(queued_at, id)` for queued work and `agent_runs(claim_expires_at, id)` for processing work. Use the unique start key for replay. The run event primary key supports ordered evidence retrieval.                    |
| List personal or shared saved schedules                | Partial B-tree on `schedules(creator_id, created_at DESC, id)` for individual scope and on `schedules(group_id, created_at DESC, id)` for group scope, in Save order.                                                                             |
| List saved places and view visits                      | B-tree on `saved_places(account_id, saved_at DESC, place_id)`. Use the daily check-in key to group a member's visits by place, then order by latest check-in and place ID after grouping. Planning reads distinct place IDs through the same key. |
| Find reports for an authorized reporter or exact stop  | B-tree on `stop_reports(reporter_id, reported_at DESC, id)` and `stop_reports(schedule_id, revision_no, stop_id, reported_at DESC, id)`.                                                                                                          |
| Browse visible posts                                   | Partial B-tree on `posts(visible_since DESC, id)` for published rows.                                                                                                                                                                             |
| Open the moderation queue and list admin promotions    | Partial B-tree on `posts(created_at ASC, id ASC)` where `kind = 'promotion' AND state = 'pending_review'` for the queue, and partial B-tree on `posts(created_at DESC, id DESC)` where `kind = 'promotion'` for filtered/all admin lists.         |
| List a business's submissions                          | Partial B-tree on `posts(author_id, created_at DESC, id DESC)` where `kind = 'promotion'`.                                                                                                                                                        |
| View post comments and moderation history              | B-tree on `post_comments(post_id, created_at, id)` and `post_moderation_events(post_id, recorded_at DESC, id DESC)`.                                                                                                                              |

Read lists with stable ordering and an ID tie-breaker. Apply authorization and structured filters before pagination. At launch, scan the 150 checked rows in the selected release for district, category, price, and opening-time filters, using scoped opening-period keys.

Avoid separate indexes on these low-cardinality filters, generic JSONB indexes, and automatic indexes on every foreign key. Match candidate block checks use both orientations of the existing key.

Each added B-tree increases index maintenance, WAL and storage. GIN adds term-entry maintenance and still requires ranking and sorting matched rows. Immutable checked releases mainly pay this cost at import, while account updates and frequent planning progress writes benefit from keeping their indexed fields narrow.

Review real execution plans and write costs before adding new indexes for secondary filters or maintenance scans.

## Retention and Recovery

| Data                                                                         | Retention and Recovery Rule                                                                                                                                                                                                                                                                                                                                                                                                                |
| ---------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Checked and holiday releases, R2 media, accepted revisions, and run evidence | Keep them while a run, schedule, or report depends on them. Restrict deletion of referenced history and verify that referenced R2 objects remain reachable after a database restore.                                                                                                                                                                                                                                                       |
| Agent quota settings, daily counters and limit changes                       | Retain them without a purge path. Runs restrict deletion of the counters they reference. Recovery must restore counters with their runs so a replay keeps its original charge.                                                                                                                                                                                                                                                             |
| Suspended accounts and hidden promotions                                     | Retain account data, promotional revisions, and moderation history. Current access and visibility are determined by their respective states.                                                                                                                                                                                                                                                                                               |
| Activation, invitation, and refresh state                                    | Enforce expiry from stored timestamps. Keep consumed refresh digests until the family expires for reuse detection, then purge expired credential state separately from account data. Purge invitation attempt windows after they end. Keep the latest business invitation per business account and all business invitations within the trailing 24-hour issuance window; older superseded rows may be purged separately from account data. |
| Save replay and private drafts                                               | Keep replay mappings while the original operation can still be validly retried; a session is saved only once, so mappings have no expiry yet. The session-to-schedule uniqueness guard remains after mappings expire. Clear mutable draft content after publication once no active work depends on it; until a cleanup job exists, drafts remain after Save.                                                                               |
| Moment posts, likes and comments                                             | Retain withdrawn moments with their revisions, likes and comments, and keep suspended accounts' posts, likes and comments. Unliking deletes the like row. A deleted comment keeps a tombstone without its text, for replay and repeated deletion. Creation keys have no expiry yet.                                                                                                                                                        |
| Saved places, check-ins and ratings                                          | Retain them with the account, including while it is suspended. Removing a saved place deletes its row; check-ins and ratings have no delete path. Keep referenced `places` rows.                                                                                                                                                                                                                                                           |
| Abandoned drafts and unreferenced evidence                                   | Cleanup periods are unspecified. Establish replay windows, dependency checks, and recovery requirements before scheduling purge.                                                                                                                                                                                                                                                                                                           |

Treat email, credentials, provider subjects, private interests, personal place activity, plans, planning events, caps, feedback, and match controls as restricted data. Return them through authorized projections, keep credentials and raw prompts out of telemetry, and preserve sanitized run evidence separately so stop reports remain usable after telemetry expires. Caps recorded at acceptance support acceptance evidence only and are never returned.

Deploy compatible schema changes so the previous application version can run during rollback. Backfill and verify before requiring a new representation or retiring the previous one. Verify an isolated restore that recovers expired work claims, quota counters, replay identity, and publication pointers.

## Implementation Checks

- Import the actual checked and holiday formats into disposable PostgreSQL 18. Verify scoped references, asymmetric travel, overnight intervals, covered visits, add-ons, unresolved cost rejection, image fallback, calendar gaps, version conflicts and publication rollback.
- Exercise group cap ownership, suspension during protected reads or writes, invitation and refresh replay, concurrent quota admission, changed confirmations, expired claims and competing draft or schedule writes. Verify that held work resumes with its pinned model profile, late results are fenced, and rejected writes preserve the last accepted revision.
- Exercise temporary throttling and provider quota or spending-cap rejection. Verify the resulting run status, preserved partial result, and Manual Mode availability.
- Verify member code expiry, resend invalidation, bounded attempts, concurrent replay, and pending account restrictions. Exercise provider fallback before session issuance.
- Verify first and returning Google sign-in, concurrent identity creation, same-email collisions, and suspension of linked accounts. Verify that later sign-ins preserve profile avatar changes and that a null avatar displays the default.
- Walk the first-use UI paths with authorized and unauthorized views. Cover discovery and place detail, trip spending and persistent warnings, creator-only draft resume, shared edit conflict, report history, promotion reapproval, and matching eligibility changes during scoring.
- Check accented and unaccented Vietnamese names, decomposed Unicode, English names and administrator exact-email lookup with the actual PostgreSQL configuration. Verify index use with representative data and confirm backup and restore behavior before deployment.
