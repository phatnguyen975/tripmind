# Spec: Member Accounts and Access

> **Status:** Approved  
> **Owner:** TripMind  
> **Revision:** 2  
> **Last Updated:** 2026-12-01

## 1. Context

FEAT-001 establishes member identity and account access for TripMind. The [feature record](feature.agenix.json) pins PRD requirements FR-01, FR-20 and CON-06, the user journeys, and the feature's NFR-04 allocation. Verified member access supports the member journeys in UJ-01 through UJ-08. This feature owns initial administrator access from UJ-09 and honors current account eligibility for UJ-10. The [Accounts and Access domain](../../blueprint/domain-model.md#4-accounts-and-access) owns the shared account states and access rules.

MUST and MUST NOT indicate mandatory behavior. FR, BR, NFR and AC identifiers below are local to FEAT-001. References to PRD requirement IDs are qualified explicitly.

## 2. Scope

### In Scope

- Email and password registration, email verification and resend, and sign-in.
- First and returning Google sign-in, verified contact address fallback, and secure linking to an eligible member account.
- Email-link password recovery for active member and business accounts with a TripMind password, and the application session lifecycle.
- Reading and updating one's own private interest tags, enforcing account eligibility and role and resource boundaries, and one-time initial administrator setup.

### Out of Scope

- Business account invitations and activation ([FEAT-009](../FEAT-009/feature.agenix.json)) and administrator account search, inspection, suspension and reactivation workflows ([FEAT-010](../FEAT-010/feature.agenix.json)). This feature enforces their resulting account eligibility and role boundaries.
- Group membership and plan access workflows, companion matching, and use of interest signals in planning. Those contexts own their resource policies and use the account identity and eligibility supplied here.

## 3. Actors and Flow

### Actors

- **Prospective member:** Registers with email and password or starts with Google. Receives a session only after activation.
- **Member:** Signs in through an established method, recovers an existing TripMind password, and manages their own interest tags.
- **Business account and administrator:** Assigned privileged roles with role-specific access. Initial administrators use credentials established during setup.
- **Authorized operator:** Runs the initial administrator setup against the intended database using protected setup inputs.
- **Google and the email provider:** Supply verified provider identity and deliver email verification or recovery messages, respectively.

### Preconditions

- Email registration, resend and password recovery require a configured mail service. Google sign-in requires the configured Google identity integration.
- Protected operations require a valid TripMind session and current account eligibility. Administrator setup requires authorized access to the deployment's initialization operation.

### Main Flow

1. A prospective member submits their name, email and password. TripMind validates the form, starts pending registration and sends an email verification code. A prospective member who chooses Google establishes their Google identity and verifies their contact address as needed.
2. TripMind activates the member when verification succeeds, then establishes a session when the flow holds the required sign-in proof. A returning account signs in through its established method.
3. The member reads or updates their interest tags. TripMind authorizes access using the current account and the resource owner. A member who forgets an existing TripMind password uses the email recovery flow and then signs in again.
4. Independently of member registration, an authorized operator establishes initial administrator access once per database initialization lifecycle.

Section 9 covers delivery interruption, retry and expiry, conflicting identities, session denial and replay, and repeated setup.

## 4. Business Rules

- **BR-001 (Public registration):** Public email and Google registration MUST produce only `Member` accounts. A canonical contact email MUST identify at most one TripMind account. A registration attempt MUST preserve an existing account's ownership, role and credentials.
  _(Source — feature record, stakeholder registration decision, Database Design under Accounts and Sign-In and Profile Rules.)_
- **BR-002 (Password acceptance):** A new TripMind member password MUST contain at least eight characters, including at least one uppercase letter, one lowercase letter, one digit and one special character. Apply this policy when registering or setting a replacement password.
  _(Source — stakeholder password and recovery decisions.)_
- **BR-003 (Activation challenge):** A pending member registration expires 24 hours after it starts. A valid fresh submission for an expired pending registration MUST start a new attempt and invalidate its previous references, codes and provisional Google proof. Resend preserves the registration deadline. An activation code MUST be bound to its pending account and contact address, usable once, and valid for 10 minutes from issuance. An account MUST wait at least 60 seconds between code issuances. Over the trailing 30 minutes, the account may receive at most four issuances (initial code plus up to three resends while the initial issuance is in the window) and make at most five failed code submissions. Count failures across challenges issued in that window so that resending cannot reset the budget. An accepted resend replaces the preceding code. Verification and resend require a current registration reference. At either expiration instant the code is invalid.
  _(Source — System Design under Access and Caching, Database Design under Member Activation Challenges, and the stakeholder's delegation of numerical limits.)_
- **BR-004 (Google identity):** TripMind MUST resolve a returning Google identity by its verified, stable provider identity. Email alone MUST NOT authorize account linking. Linking requires authentication to the existing eligible member account and proof of the Google identity. Each Google identity belongs to at most one member, and a member has at most one Google identity.
  _(Source — Database Design under Account Identities and Sign-In and Profile Rules.)_
- **BR-005 (Password recovery):** Self-service email recovery applies to active member and business accounts with an existing TripMind password. A recovery link MUST expire 30 minutes after issuance, be specific to its account and purpose, and be usable once. The backend MUST recheck eligibility when the link is used. Successful recovery MUST invalidate outstanding recovery links and existing TripMind sessions for the account and require a fresh sign-in.
  _(Source — stakeholder recovery decision.)_
- **BR-006 (Access and ownership):** Protected operations MUST use the authenticated account's current eligibility, assigned role and applicable resource authority. Only an active member acting as the owner may read or change private interest tags through the member profile. Pending or suspended accounts MUST be denied protected access. Role and owner assertions supplied by the caller MUST NOT confer authority.
  _(Source — PRD FR-01 and FR-20 and Accounts and Access domain.)_
- **BR-007 (Initial administrator setup):** An authorized setup MUST provision the configured initial administrator account or accounts only when setup has never completed and the database has no administrator. Existing administrators and their credentials MUST be preserved. The durable completion record MUST prevent reseeding after successful setup, even if no administrator remains.
  _(Source — PRD FR-01 and CON-06, Database Design under Auth Bootstrap States, and stakeholder setup decision.)_

## 5. Functional Requirements

- **FR-001 (Register by email):** The backend MUST require a nonblank name, a valid email address and a password satisfying BR-002. When it accepts registration for a fresh address or an expired pending registration, it MUST establish a current pending registration and initiate email delivery of the first code. The backend MUST establish the password only as part of successful activation. If the password is no longer available in the registration flow, the member MUST provide a valid password again to complete activation. _(Source — BR-001, BR-002, and Database Design under Member Activation Challenges.)_
- **FR-002 (Verify or resend):** TripMind MUST accept verification and resend for a pending member according to BR-003. It MUST persist the failure count for incorrect guesses against a usable challenge, explain when verification is unavailable or a retry is allowed, and keep the account pending if delivery fails. If the member did not receive the email, the flow MUST support a resend when the cooldown and issuance limit permit it. _(Source — BR-003 and Accounts and Access domain.)_
- **FR-003 (Activate and continue):** When all verification and sign-in proof for the registration method are present, TripMind MUST activate the pending member and consume the code atomically, then automatically sign the member in. Failed, expired or replayed verification MUST grant no session. _(Source — stakeholder sign-in decision, BR-003, and System Design under Access and Caching.)_
- **FR-004 (Establish Google access):** The backend MUST reject unverified Google identity responses. For a new verified Google identity, it MUST collect a contact address if Google does not supply one. If the provider establishes current control of a fresh contact address, TripMind MUST establish the member and identity together and sign the member in. Otherwise a fresh address MUST go through the pending activation flow with both a valid email code and proof of the same Google identity before access. For an address already held by an account, apply BR-004 unless an expired pending member registration can restart under BR-003. A Google restart requires fresh provider proof and the same address-control checks as first registration. Initialize the avatar from a valid Google picture on first provisioning when available, otherwise use the default. Returning sign-ins MUST preserve the TripMind contact address and current avatar. _(Source — BR-001, BR-004, and Database Design under Sign-In and Profile Rules.)_
- **FR-005 (Sign in):** The backend MUST issue a TripMind session to an eligible account after successful authentication through its established email/password or linked Google sign-in method, subject to the roles supported by that method. It MUST refuse a session when credentials or current eligibility fail. _(Source — BR-004, BR-006, and Token Lifecycle ADR.)_
- **FR-006 (Renew and sign out):** TripMind MUST honor the application session lifecycle in the Token Lifecycle ADR, including renewal rotation, family revocation on reuse, browser sign-out and return to sign-in when renewal cannot recover a lost successor. _(Source — Token Lifecycle ADR.)_
- **FR-007 (Request recovery):** TripMind MUST accept a password recovery request by email address, present the same public acknowledgement for eligible and ineligible addresses, and initiate link delivery only for accounts eligible under BR-005. A failed email delivery MUST leave credentials and sessions unchanged and allow the account holder to request another link under the applicable abuse limits. _(Source — BR-005 and Security and Operations Conventions.)_
- **FR-008 (Complete recovery):** TripMind MUST validate the recovery link and replacement password before accepting a reset. Consumption, password replacement and invalidation under BR-005 MUST take effect as one successful change. Invalid, expired or replayed links MUST leave the password unchanged. Password validation failure MUST leave an otherwise usable link available for correction. _(Source — BR-002 and BR-005.)_
- **FR-009 (Maintain interests):** The backend MUST allow the eligible owner to read and update their private interest tags, including an empty list. Accepted values MUST be available on a subsequent read. Invalid values and unauthorized reads or writes MUST be rejected, with existing tags preserved on a rejected write. _(Source — BR-006 and Database Design under Accounts.)_
- **FR-010 (Enforce access at the backend):** Direct protected requests MUST enforce BR-006, including requests that supply another account's identifier. API errors MUST follow RFC 9457 and the HTTP Interface Conventions. Where an applicable list operation exists, its contract MUST define pagination and invalid-filter errors. FEAT-001's owner profile is a single resource. _(Source — PRD FR-20 and HTTP Interface Conventions.)_
- **FR-011 (Initialize administrators):** The authorized setup operation MUST apply BR-007, commit successful provisioning and its completion record together, and tolerate repeated and concurrent invocations. A failed first setup MUST leave the database eligible for a correct retry without partial administrator provisioning. _(Source — BR-007 and Database Design under Auth Bootstrap States.)_

## 6. State Transitions

### Account access

`Pending activation` requires proof before access. `Active` permits sign-in using an established method. `Suspended` retains the account but blocks access. FEAT-010 owns entering and leaving suspension.

| From State                      | Event                           | Guard                                                         | Outcome                       | Observable Effect                                                                                                 |
| ------------------------------- | ------------------------------- | ------------------------------------------------------------- | ----------------------------- | ----------------------------------------------------------------------------------------------------------------- |
| No account                      | Email registration              | Valid form and unused canonical address                       | Accepted → Pending activation | Verification email is initiated. No session is issued.                                                            |
| No account                      | First verified Google sign-in   | Fresh contact address with proven control                     | Accepted → Active             | A member signs in with the linked identity.                                                                       |
| No account                      | First verified Google sign-in   | Fresh contact address requires proof                          | Accepted → Pending activation | The email challenge starts. No session is issued.                                                                 |
| Pending activation              | Submit verification             | Current valid code and required sign-in proof                 | Accepted → Active             | Automatic sign-in follows activation.                                                                             |
| Pending activation              | Submit verification             | Incorrect current usable code                                 | Rejected → Pending activation | The attempt counts toward BR-003. No session is issued.                                                           |
| Pending activation              | Submit verification             | Other verification guard fails                                | Rejected → Pending activation | No session is issued. The user may correct or retry when allowed.                                                 |
| Expired pending registration    | Restart registration            | Valid submission and member still pending                     | Accepted                      | Begin a fresh attempt and invalidate prior proof.                                                                 |
| Existing account                | Attempt to register again       | Account is active or suspended, or registration is still live | Rejected → Existing state     | No duplicate or credential replacement. Pending email registration may use verification resend subject to BR-003. |
| Pending activation or Suspended | Sign in or use protected access | Account is ineligible                                         | Rejected → Existing state     | No new session or protected resource access.                                                                      |
| Active                          | Complete password recovery      | BR-005 and password validation pass                           | Accepted → Active             | Replacement password takes effect and old sessions are revoked.                                                   |

### Verification and recovery proof

| From State                                     | Event                             | Guard                                      | Outcome                   | Observable Effect                                                           |
| ---------------------------------------------- | --------------------------------- | ------------------------------------------ | ------------------------- | --------------------------------------------------------------------------- |
| No code, current code or expired code          | Issue or resend verification code | Pending account and within issuance limits | Accepted → Current code   | New delivery is initiated and the preceding code, if any, is invalid.       |
| Current code or expired code                   | Request resend                    | Cooldown or issuance limit still applies   | Rejected → Existing state | No new code is issued and the previous code is not replaced.                |
| Current code                                   | Deadline reached                  | Clock is at or beyond expiration           | Invalid → Expired         | Verification requires a new code.                                           |
| Current code                                   | Successful verification           | Account and all proof pass                 | Accepted → Consumed       | The code can no longer activate an account.                                 |
| Replaced, expired or consumed code             | Submit for verification           | Code is unusable                           | Rejected → Existing state | No activation or session.                                                   |
| Usable recovery link                           | Complete recovery                 | Link, account and password checks pass     | Accepted → Consumed       | Password changes once. Previously issued links and sessions no longer work. |
| Expired, consumed or invalidated recovery link | Submit replacement password       | Link is unusable                           | Rejected → Existing state | Password and sessions remain unchanged.                                     |

Concurrent attempts share the same guards and limits. At most one activation or recovery can commit against the same starting proof. A later accepted resend supersedes any prior code even if email delivery is out of order. Other verification and recovery attempts are rejected when their guards fail. Where validation is correctable, the existing proof remains subject to its expiry and, for verification, attempt limits.

### Administrator initialization

| From State    | Event     | Guard                                              | Outcome                  | Observable Effect                                     |
| ------------- | --------- | -------------------------------------------------- | ------------------------ | ----------------------------------------------------- |
| Not completed | Run setup | No administrator and valid authorized setup inputs | Accepted → Completed     | The configured initial administrators can sign in.    |
| Not completed | Run setup | An administrator already exists                    | Skipped → Not completed  | Existing administrator access is preserved.           |
| Not completed | Run setup | Provisioning fails                                 | Rejected → Not completed | No partial setup persists and the operator can retry. |
| Completed     | Run setup | Completion is recorded                             | Skipped → Completed      | No administrator is created again.                    |

Concurrent eligible setup invocations produce one successful initialization. Requests outside the authorized setup operation cannot invoke these transitions.

## 7. Non-Functional Requirements

### NFR-001: Automated access and state verification

Unit and contract suites MUST run without external network calls and cover activation, expiry, replay, sign-in, role and ownership decisions, profile privacy, recovery and initialization. Contract checks MUST verify documented authorization and RFC 9457 responses, plus pagination and invalid filters for applicable list operations.

- **Source/Need** — PRD NFR-04, FEAT-001 quality allocation and Test Strategy TS-02, TS-03 and TS-09.
- **Assessment Basis** — Run deterministic clock and provider substitutes and isolated database contention cases. Verify direct HTTP outcomes and persistent effects for concurrent activation, code issuance, password reset and setup.

### NFR-002: Credential and profile confidentiality

Application responses, logs and traces MUST exclude secrets and raw credentials except where an authorized flow must convey a credential to its intended recipient. Shared caches MUST exclude protected profile and session responses.

- **Source/Need** — Security and Operations Conventions and System Design under Access and Caching.
- **Assessment Basis** — Inspect representative successful, denied and failed responses, cache directives and telemetry using synthetic identities. Check authorized delivery and denial paths without recording raw passwords, OTPs, recovery links or session tokens in test evidence.

### NFR-003: Real-boundary acceptance before exposure

Before public exposure, the release candidate MUST demonstrate the applicable member journeys from this spec through its browser and HTTP API with PostgreSQL and synthetic accounts, and establish authorized initial administrator access. Release evidence MUST include real Google first and returning sign-in, and external delivery of activation, resend and recovery emails in an authorized isolated environment. A path requiring OTP fallback MUST also be exercised with controlled provider evidence if a real test identity cannot produce that condition. Before release authorization, keep unfinished behavior confined to isolated development, CI or authorized release verification environments.

- **Source/Need** — Test Strategy TS-06 and TS-10, System Design FF-01 and FF-04, and Technology Stack under Hosting and External Services.
- **Assessment Basis** — Record the deployed revision, environment, journey outcomes, and which Google and email handoffs used real services. Exercise direct API denial and session revocation alongside browser journeys. Run applicable form accessibility and layout checks under TS-08.

## 8. Technical Constraints

- **Activation persistence** — Use the approved pending account and member activation challenge boundaries. Respect the single current challenge, saved failed-attempt counts and transaction rules. Compute issuance and aggregate failure limits from the account's challenge history and retain the records needed for the rolling window. _(Source — Database Design under Member Activation Challenges.)_
- **Session and credential handling** — Apply the accepted Token Lifecycle ADR to password storage, access and refresh credentials, trusted browser origins and renewal. Deploy the application over HTTPS and protect provider credentials in backend and CI configuration. _(Source — Token Lifecycle ADR and Security and Operations Conventions.)_
- **Consumer contract** — Document HTTP operations and their access, inputs, outputs, state-change semantics and applicable errors using the project's OpenAPI contract conventions before consumer reliance. _(Source — PRD FR-20 and HTTP Interface Conventions.)_

## 9. Acceptance Criteria

```gherkin
Feature: Member Accounts and Access

  @AC-001
  Scenario: Activate a member and continue in the same registration flow
    Given Linh has no account and enters her name, a fresh email and a valid password
    When she submits registration
    Then she receives an activation code by email and has no session yet
    When she submits the current code before expiry with the required password proof
    Then the member account is active and Linh is signed in as a Member

  @AC-002
  Scenario: Resume email activation after leaving the registration flow
    Given Linh has a current code but the registration flow no longer has her password
    When she supplies a compliant password and the current code
    Then she is signed in and can subsequently sign in with that password

  @AC-003
  Scenario Outline: Deny sign-in or protected access without current authority
    Given an account with <condition>
    When its requester attempts <operation>
    Then the backend denies the attempt and establishes no new session

    Examples:
      | condition                     | operation                  |
      | a wrong password              | password sign-in           |
      | pending activation            | password sign-in           |
      | pending activation            | joining a group            |
      | suspension and valid password | password sign-in           |
      | suspension and a prior token  | reading its profile by API |
      | an expired access token       | reading its profile by API |

  @AC-004
  Scenario: Sign in and continue until sign-out
    Given an active account has an established password
    When it signs in with the correct credentials and renews its session
    Then the browser stays signed in using the renewed session
    When the account signs out
    Then the browser clears its credentials and the revoked grant cannot renew

  @AC-005
  Scenario: Reuse of a consumed refresh credential revokes its family
    Given an active member has renewed a session successfully
    When the previous refresh credential is presented again
    Then renewal is rejected and the successor cannot renew the same family

  @AC-006
  Scenario: Recover from a lost renewal response
    Given renewal consumed the browser's refresh credential and its successor cannot be recovered
    When the browser next needs to renew
    Then it returns to sign-in

  Rule: BR-001 Public registration creates only members with unique contact addresses

    @AC-007
    Scenario Outline: Reject incomplete or invalid registration
      Given there is no account for the prospective member
      When the backend receives a registration with <input>
      Then it rejects the request and sends no verification code

      Examples:
        | input             |
        | no name           |
        | no email address  |
        | a malformed email |
        | no password       |

    @AC-008
    Scenario: Preserve the account that owns a canonical address
      Given an active account owns a canonical email address
      When an unauthenticated caller submits a new registration for that address
      Then the resulting account set has the same single owner and role
      And the existing account still uses its established credentials

    @AC-009
    Scenario: Public registration cannot confer a privileged role
      Given a fresh address and otherwise valid registration information
      When an unauthenticated caller submits a registration requesting the Administrator role
      Then the request establishes no privileged account or session

  Rule: BR-002 New member passwords meet the password policy

    @AC-010
    Scenario Outline: Reject a password missing any required property
      Given a valid registration name and a fresh valid email address
      When a prospective member submits <password> as the password
      Then the registration is rejected without issuing a verification code

      Examples:
        | password |
        | Abcd1!x  |
        | abcd123! |
        | ABCD123! |
        | Abcdefg! |
        | Abcd1234 |

  Rule: BR-003 Verification is time-bound, rate-limited and single-use

    @AC-011
    Scenario: Recover from a missing verification email
      Given a pending member's first code was issued 60 seconds ago and the member did not receive it
      When the member requests another code within the issuance limit
      Then TripMind initiates delivery of a replacement code
      And the previous code cannot activate the account

    @AC-012
    Scenario Outline: Reject a resend that exceeds an issuance limit
      Given a member is pending and <issuance history>
      When the member requests a resend
      Then no new code is issued and the preceding code is not replaced

      Examples:
        | issuance history                                      |
        | a code was issued 59 seconds ago                      |
        | four codes were issued within the previous 30 minutes |

    @AC-013
    Scenario: Resending does not reset failed verification attempts
      Given a member has five failed attempts on codes issued in the last 30 minutes
      And the member has obtained a replacement code within the issuance limits
      When the member submits that replacement code before the verification budget recovers
      Then verification is denied and the member remains pending without a session

    @AC-014
    Scenario: A code is invalid at its expiration instant
      Given the current code was issued at 09:00
      When the member submits the code at 09:10
      Then verification is rejected and the member can request a new code subject to the resend limits

    @AC-015
    Scenario: A wrong code consumes one attempt without activating the account
      Given a member has a current code and four failed attempts in the current window
      When the member submits a wrong code
      Then the member remains pending and no session is issued
      And the member cannot verify again until the failure budget permits it

    @AC-016
    Scenario: Concurrent verification consumes a code once
      Given a pending member with a usable code and the required sign-in proof
      When two verification submissions for that code arrive concurrently
      Then only one activates the member and establishes a session
      And another use of that code cannot establish a session

    @AC-017
    Scenario: Retry after verification email delivery fails
      Given verification email delivery fails after a member registers successfully
      When the pending member requests replacement after the cooldown and within the issuance limit
      Then another verification email is initiated and the member remains pending until verified

    @AC-018
    Scenario: Concurrent resends respect the account's issuance limit
      Given a pending member is eligible for one more issuance within the current window
      When two resend requests arrive concurrently
      Then only one replacement code is issued and only that code can activate the account

    @AC-041
    Scenario: Restart an expired pending registration
      Given an unactivated member registration started exactly 24 hours ago
      When the user submits a valid registration for the same email
      Then TripMind starts a fresh pending attempt and initiates a new code
      And the old reference cannot verify or resend
      And no session is issued before verification

    @AC-042
    Scenario: Resend preserves the registration deadline
      Given the pending registration has one minute left and resend is allowed
      When the user resends and submits the new code at the registration deadline
      Then verification is denied and the user can start a new registration

    @AC-040
    Scenario: Verify after the failed-attempt window clears
      Given the earlier challenges with five failed attempts were issued over 30 minutes ago
      And the pending member has a current replacement code and the required sign-in proof
      When the member submits the replacement code
      Then TripMind activates the account and signs the member in

  Rule: BR-004 Google account links require verified identity and account authority

    @AC-019
    Scenario Outline: Provision a new member from a verified Google identity
      Given Google proves control of a fresh contact address and provides <picture>
      When the prospective member completes Google sign-in
      Then an active Member is created and signed in with <avatar>

      Examples:
        | picture         | avatar             |
        | a valid picture | that picture       |
        | no picture      | the default avatar |

    @AC-020
    Scenario: Require email verification when Google omits the contact address
      Given a verified Google identity has no contact email
      When the prospective member supplies a fresh email address
      Then TripMind sends a verification code and issues no session
      When the member presents the current code with proof of that same Google identity
      Then TripMind activates the account and signs the member in

    @AC-021
    Scenario: Require Google identity proof when verifying a fallback code
      Given a pending member's Google sign-in did not establish control of the contact address
      When the current code is submitted with proof of a different Google identity
      Then the member remains pending and no session is issued

    @AC-022
    Scenario: Require existing account authentication before linking Google
      Given a verified Google identity supplies an email already owned by an active password member
      When the requester presents only that Google identity
      Then it confers no access to the existing account and creates no duplicate
      When the member authenticates to the existing account and proves that Google identity
      Then Google sign-in is established for the same member

    @AC-023
    Scenario: Resolve returning Google sign-in by stable identity
      Given an active member has a linked Google identity, an existing contact address and an explicitly cleared avatar
      When the same Google identity signs in with a different Google email and picture
      Then it signs in to the same member account with the original contact address and default avatar

    @AC-024
    Scenario Outline: Reject ineligible Google access
      Given a requester presents <evidence>
      When the requester attempts Google sign-in
      Then the backend issues no session and creates no account link

      Examples:
        | evidence                                           |
        | an unverified Google response                      |
        | a verified identity linked to a suspended member   |
        | a verified identity for an administrator's address |

    @AC-025
    Scenario: Concurrent first Google sign-ins preserve identity uniqueness
      Given a verified Google identity with a fresh contact address
      When two first sign-ins for that identity arrive concurrently
      Then at most one member account is created for that identity and address
      And a later sign-in resolves the same account

    @AC-026
    Scenario: Refuse to attach a Google identity already owned by another member
      Given an active member is signed in and a Google identity is linked to a different member
      When the signed-in member tries to link that identity
      Then the link is denied and the original member retains Google access

  Rule: BR-005 Email recovery replaces an existing member or business password

    @AC-027
    Scenario Outline: Replace a forgotten password and revoke prior access
      Given an active <role> account with a password has an existing signed-in session
      When the account holder requests recovery and follows the emailed link before expiry
      And submits a compliant replacement password
      Then the previous password and session no longer authorize access or renewal
      And the replacement password works after a fresh sign-in

      Examples:
        | role     |
        | member   |
        | business |

    @AC-028
    Scenario Outline: Acknowledge recovery without revealing account eligibility
      Given the submitted address <condition>
      When the requester asks for password recovery
      Then the public acknowledgement matches the eligible request acknowledgement
      And no recovery email is sent for the address

      Examples:
        | condition                       |
        | does not belong to an account   |
        | belongs to a Google-only member |
        | belongs to a pending member     |
        | belongs to a suspended member   |
        | belongs to a pending business   |
        | belongs to a suspended business |
        | belongs to an administrator     |

    @AC-029
    Scenario Outline: Reject a recovery submission that no longer qualifies
      Given a previously eligible member has a recovery link and <condition>
      When a replacement password is submitted using the link
      Then the reset is denied and the current password is preserved

      Examples:
        | condition                               |
        | the link was altered before submission  |
        | 30 minutes have elapsed since issuance  |
        | the link has already been used          |
        | the member is now suspended             |
        | a different link has completed recovery |

    @AC-030
    Scenario: Correct an invalid replacement password
      Given an active member has a usable recovery link
      When the member submits a replacement password containing no digits
      Then the password is preserved and the link remains usable until expiry

    @AC-031
    Scenario: Two concurrent submissions cannot both replace a password
      Given an active password member has a usable recovery link
      When two concurrent requests submit different compliant replacement passwords for that link
      Then only the winning password works after a fresh sign-in

    @AC-032
    Scenario: Retry when recovery email delivery fails
      Given an eligible member's first recovery email delivery fails
      When the member requests recovery again within the applicable abuse limits
      Then TripMind initiates another recovery email and the current password remains valid

  Rule: BR-006 Protected access uses current role, eligibility and ownership

    @AC-033
    Scenario: A member updates and clears their own interests
      Given an active member has a valid session
      When they save the interest tag "architecture"
      Then their next profile read includes "architecture"
      When they clear their interest tags
      Then their next profile read returns an empty list

    @AC-034
    Scenario Outline: Deny cross-account or ineligible interest access by API
      Given Linh owns a profile containing the interest tag "architecture"
      When <actor> sends a direct request to <operation> Linh's interests
      Then the backend returns a documented RFC 9457 error without disclosing or changing those interests

      Examples:
        | actor                                     | operation |
        | an unauthenticated caller                 | read      |
        | another active member                     | read      |
        | another member claiming Linh as the actor | update    |
        | an active business account                | update    |
        | an active administrator                   | read      |
        | Linh using an ineligible session          | update    |

    @AC-035
    Scenario: Reject invalid interest data before saving
      Given an active member has saved "architecture" as an interest
      When their profile update submits a numeric value as an interest tag
      Then the backend returns a documented RFC 9457 error and preserves "architecture"

  Rule: BR-007 Initial administrator setup runs once

    @AC-036
    Scenario: Provision the configured initial administrators once
      Given an uninitialized database has no administrator and setup inputs identify two administrators
      When two authorized setup invocations run concurrently
      Then the two configured administrators can sign in with their assigned role
      And subsequent setup invocations leave the administrator set and credentials unchanged

    @AC-037
    Scenario Outline: Skip administrator provisioning in an initialized or populated database
      Given <database condition>
      When an authorized operator invokes setup with a new administrator configuration
      Then no new administrator is created and existing credentials are preserved

      Examples:
        | database condition                                           |
        | an administrator already exists and completion is unrecorded |
        | setup completion is recorded and no administrator remains    |

    @AC-038
    Scenario: Retry failed first administrator provisioning
      Given a database has no administrator and setup has not completed
      When first setup fails while establishing the configured administrators
      Then no partial administrator set survives
      When the operator retries with valid inputs and setup can complete
      Then the configured administrators can sign in

    @AC-039
    Scenario: Public requests cannot invoke administrator initialization
      Given a database is eligible for initial administrator setup
      When an unauthenticated public caller attempts to initialize administrators
      Then no administrator is created
```

### Coverage

| Acceptance ID         | Covers                                         | Observable Outcome                                                                                                    |
| --------------------- | ---------------------------------------------- | --------------------------------------------------------------------------------------------------------------------- |
| AC-001, AC-002        | BR-001, BR-002, BR-003, FR-001, FR-003         | Pending registration, successful activation and automatic sign-in, including resumed registration.                    |
| AC-003                | BR-006, FR-005, FR-010                         | Failed authentication or ineligible access grants no new session.                                                     |
| AC-004–AC-006         | FR-005, FR-006                                 | Sign-in, renewal, sign-out, replay denial and return to sign-in after lost renewal.                                   |
| AC-007–AC-010         | BR-001, BR-002, FR-001                         | Required fields and password rules enforced, unique ownership preserved and privilege escalation denied.              |
| AC-011–AC-018, AC-040 | BR-003, FR-002, FR-003                         | Resend invalidation, issuance and failure limits, window recovery, expiry, replay, concurrency and delivery recovery. |
| AC-041, AC-042        | BR-003, FR-001, FR-002, FR-003                 | Expired pending registrations can restart, and resend preserves the registration deadline.                            |
| AC-019–AC-026         | BR-001, BR-004, BR-006, FR-003, FR-004, FR-005 | Google provisioning, fallback proof, secure linking, returning sign-in and invalid or competing identity decisions.   |
| AC-027–AC-032         | BR-002, BR-005, FR-007, FR-008                 | Private recovery requests, password replacement, revocation, failure and concurrency guards.                          |
| AC-033–AC-035         | BR-006, FR-009, FR-010                         | Own interests persist, invalid updates preserve data, and unauthorized API requests return problem details.           |
| AC-036–AC-039         | BR-007, FR-011                                 | One-time authorized setup, skip conditions, atomic failure and safe retry.                                            |

## 10. References

| Artifact / Section                                                                                                                                                                                                                                                                              | Role                                                                                                      |
| ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------- |
| [FEAT-001 feature record](feature.agenix.json) and [PRD Accounts and Discovery](../../PRD.md#accounts-and-discovery)                                                                                                                                                                            | Scope, pinned source revisions, FR-01 and the NFR-04 allocation.                                          |
| [PRD Social and Administrative Controls](../../PRD.md#social-and-administrative-controls), [Agent and Data Constraints](../../PRD.md#6-agent-and-data-constraints), [User Journeys](../../PRD.md#4-user-journeys) and [Verification and Operations](../../PRD.md#7-verification-and-operations) | FR-20, CON-06, related role journeys and automated verification.                                          |
| [Domain Model Accounts and Access](../../blueprint/domain-model.md#4-accounts-and-access)                                                                                                                                                                                                       | Account states, eligibility and ownership rules.                                                          |
| [System Design Authentication and Authorization](../../blueprint/system-design.md#authentication-and-authorization) and [Access and Caching](../../blueprint/system-design.md#access-and-caching)                                                                                               | Backend authorization, activation, session and trust boundaries.                                          |
| [Database Design Accounts and Authentication](../../blueprint/database-design.md#accounts-and-authentication)                                                                                                                                                                                   | Contact email and identity uniqueness, initialization completion, verification history and account state. |
| [Token Lifecycle ADR](../../blueprint/decisions/0010-jwt-access-and-refresh-rotation.md#decision-outcome)                                                                                                                                                                                       | Application sign-in, renewal, revocation and password handling.                                           |
| [HTTP Interface Conventions](../../blueprint/conventions/interfaces.convention.md#rules) and [Security and Operations Conventions](../../blueprint/conventions/security.convention.md#rules)                                                                                                    | API semantics, authorization, caching and sensitive-data handling.                                        |
| [Test Strategy](../../blueprint/test-strategy.md) and [Technology Stack Hosting and External Services](../../blueprint/tech-stack.md#5-hosting-and-external-services)                                                                                                                           | Isolated checks, real-boundary evidence and release verification.                                         |
