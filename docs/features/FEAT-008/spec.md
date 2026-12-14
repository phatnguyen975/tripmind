# Spec: Daily Agent Mode Usage Limits

> **Status:** Approved  
> **Owner:** TripMind  
> **Revision:** 1  
> **Last Updated:** 2026-12-14

## 1. Context

FEAT-008 delivers the daily Agent Mode allowance in [PRD FR-23](../../PRD.md#social-and-administrative-controls), with the rejection and retry rules of [FR-15](../../PRD.md#save-sharing-and-feedback), the API rules of [FR-20](../../PRD.md#social-and-administrative-controls) and the quality responsibilities assigned from [NFR-04 and NFR-07](../../PRD.md#7-verification-and-operations). It supports the usage-limit outcome in [UJ-03](../../PRD.md#4-user-journeys). The [Domain Model](../../blueprint/domain-model.md#daily-run-allowances), [System Design](../../blueprint/system-design.md#admission-and-recovery) and [Agent Admission ADR](../../blueprint/decisions/0006-agent-admission.md#decision-outcome) already define the allowance model. This spec makes it observable and testable.

[FEAT-006](../FEAT-006/spec.md) owns Agent Mode sessions, run admission, the run lifecycle and the per-run limits. Its [NFR-003](../FEAT-006/spec.md#nfr-003-evaluation-and-admission-boundaries) defines the new-run admission boundary to which FEAT-008 attaches the daily charge. [FEAT-010](../FEAT-010/spec.md) provides the administrator workspace and role checks that FEAT-008 extends.

The following terms are used in this spec:

- **Daily run allowance.** The number of new Agent Mode runs an owner may have admitted on one accounting date. It is distinct from FEAT-006's per-run limits on tool attempts, repair rounds and processing time, which that feature also calls an allowance.
- **Owner.** The account for an individual session or the travel group for a group session.
- **Daily limit.** The administrator-configured maximum for one scope, either `individual` or `group`.
- **Accounting date.** The Ho Chi Minh City calendar date of a run's original admission time.
- **Charge.** The one slot an admitted run uses on its owner's counter for that date.
- **Remaining allowance.** The daily limit minus the charges for the current accounting date, with a minimum of zero.

On 2026-12-14 the stakeholder confirmed the following decisions in this session:

- A charge is never refunded, including when a run is cancelled or superseded before processing starts.
- A limit change takes effect immediately. Limits are whole numbers from 0 to 100, and 0 suspends new Agent Mode starts for that scope.
- Before a start, the Agent Mode workspace shows the remaining allowance and the reset time.
- Each effective limit change is persisted as history that administrators can view. Quota rejections are recorded as telemetry only.

Requirement IDs are local to FEAT-008 unless qualified. MUST, SHOULD and MAY follow the PRD. Times use Ho Chi Minh City civil time (`Asia/Ho_Chi_Minh`, UTC+07:00, with no daylight saving).

## 2. Scope

### In Scope

- Administrator viewing and updating of the individual and group daily limits, with validation, defaults and change history.
- An atomic charge on each newly admitted Agent Mode run against the applicable account or group allowance for its accounting date.
- Rejection of a new start when the allowance is exhausted, with the scope and the local reset time.
- Preserving the original charge through replay, confirmation, recovery, same-run regeneration, failure, limits, cancellation and supersession.
- Showing the remaining allowance and the reset time in the Agent Mode workspace before a start.
- Telemetry for limit changes and quota rejections.

### Out of Scope

- Per-account or per-group overrides, additional scopes, weekly or monthly allowances, purchased runs and exemptions. The two global daily limits are the only settings.
- Administrator views of member or group usage counts, and manual adjustment or reset of counters.
- FEAT-006's per-run limits, proposal and generation behavior, and Manual Mode. These remain unchanged and independent of the daily allowance.
- Isolated runs of the [FEAT-007](../FEAT-007/feature.agenix.json) evaluation runner. They use isolated state outside member allowances.
- Provider spending caps, the pending-work bound and executor concurrency, which are owned by the [System Design](../../blueprint/system-design.md#admission-and-recovery). Dashboards, alerts and public deployment belong to [FEAT-013](../FEAT-013/feature.agenix.json).

## 3. Actors and Flow

### Actors

- **Administrator.** An active `admin` account. Administrators view and change the daily limits and their change history. They have no extra authority over individual runs.
- **Creator.** An active member who owns an Agent Mode session under FEAT-006. The creator sees the applicable remaining allowance and starts runs.
- **Group Member.** An eligible member of a travel group. Each member who creates a group session draws on the same shared group allowance.
- **Planning Backend.** Owns authorization, the admission decision, charging and the clock that determines the accounting date.

### Preconditions

- Daily accounting is active. Runs admitted before activation remain uncharged under BR-004.
- For a start, the creator satisfies FEAT-006's session, input and authorization requirements for admission.

### Main Flow

1. An administrator opens the daily limit settings, sees the current individual and group limits and their change history, and optionally saves a new value (FR-001–FR-003).
2. A creator opens an Agent Mode session. The workspace shows the remaining allowance for the session's owner and the next reset time (FR-007).
3. The creator starts a run. TripMind admits the run and charges one slot in the same decision (FR-004).
4. Further actions on the same run use no additional slot (FR-006).
5. When the allowance is exhausted, a new start is rejected with the scope and the reset time. Manual Mode and existing work remain available (FR-005).
6. At the next local midnight a new accounting date begins with no charges (BR-003).

Section 9 covers the alternative, denial and concurrency paths.

## 4. Business Rules

- **BR-001 (Configuration Authority and Values).** Only an active administrator MAY change the daily limits or use the daily limit settings and change history. A member learns only the limit and remaining allowance that apply to their own session, under FR-005 and FR-007. TripMind keeps exactly two global daily limits, `individual` and `group`. Until an administrator changes them, they are 5 and 10. Each limit MUST be a whole number from 0 to 100. A limit of 0 suspends new Agent Mode starts for that scope. _([PRD FR-23](../../PRD.md#social-and-administrative-controls), [Database Design](../../blueprint/database-design.md#agent-admission-and-progress), stakeholder decision in this session.)_
- **BR-002 (Allowance Ownership).** Each admitted run is charged to exactly one owner. An individual session charges its creator's account. A group session charges the session's group, which is fixed when the session is created. All members of a group share the group allowance. Group runs never consume a member's individual allowance, and individual runs never consume a group allowance. _([PRD FR-23](../../PRD.md#social-and-administrative-controls), [Agent Admission ADR](../../blueprint/decisions/0006-agent-admission.md#consequences), [Database Design Run Admission](../../blueprint/database-design.md#run-admission).)_
- **BR-003 (Accounting Date and Reset).** A run's accounting date is the Ho Chi Minh City calendar date of its original admission time. Each owner's charges count only toward that date. A new date starts with no charges at 00:00 Ho Chi Minh City time. The reset time reported for a date is 00:00 on the following date. _([PRD FR-23](../../PRD.md#social-and-administrative-controls), [Domain Model](../../blueprint/domain-model.md#daily-run-allowances).)_
- **BR-004 (One Charge Per Admitted Run).** A new start MAY be admitted only while the owner's charges for the accounting date are below the current daily limit. The admitted run and its charge MUST take effect together. Concurrent starts MUST NOT exceed the limit.
  - A charge is final. Completion, a limited result, failure and cancellation retain it, whether they happen before or after processing starts. So does supersession by a newer run.
  - Replay, confirmation, reconnect, recovery and same-run regeneration create no new admission and no charge.
  - A new run, including one required after a change to trip inputs, is a new admission.
  - Runs admitted before daily accounting was activated stay uncharged, and so do their replays.

  _([PRD FR-15](../../PRD.md#save-sharing-and-feedback), [PRD FR-23](../../PRD.md#social-and-administrative-controls), [Agent Admission ADR](../../blueprint/decisions/0006-agent-admission.md#decision-outcome), [FEAT-006 NFR-003](../FEAT-006/spec.md#nfr-003-evaluation-and-admission-boundaries), stakeholder decision in this session.)_

- **BR-005 (Immediate Limit Changes).** A changed limit applies to every admission decision made after the change commits, including those for the current accounting date. Existing charges and runs already admitted are unaffected. A limit at or below the day's charges leaves no remaining allowance. A higher limit makes the difference available on the same date. _(Stakeholder decision in this session, [Database Design Run Admission](../../blueprint/database-design.md#run-admission).)_
- **BR-006 (Independent Controls and Precedence).** The daily allowance governs only the admission of new Agent Mode runs. Manual Mode, Save, the per-run limits in [FEAT-006 BR-006](../FEAT-006/spec.md#4-business-rules) and the pending-work bound remain independently available or enforced. A start rejected for any reason creates no run and no charge, and leaves its start key unbound. A new start is evaluated in this order, and the first failing check determines the response:
  1. Authorization.
  2. Replay of a bound start key.
  3. FEAT-006 session and input checks.
  4. The daily allowance.
  5. Pending-work capacity.

  _([PRD FR-09](../../PRD.md#planning-and-spending), [PRD FR-15](../../PRD.md#save-sharing-and-feedback), [PRD FR-23](../../PRD.md#social-and-administrative-controls), [System Design](../../blueprint/system-design.md#admission-and-recovery), [Database Design Run Admission](../../blueprint/database-design.md#run-admission).)_

- **BR-007 (Change Accountability).** Each effective limit change MUST record the scope, previous value, new value, acting administrator and change time. The record MUST be committed together with the new value. A request that leaves the value unchanged records nothing. Change history is retained and visible only to administrators. _([PRD NFR-07](../../PRD.md#7-verification-and-operations), stakeholder decision in this session.)_

## 5. Functional Requirements

- **FR-001 (View Daily Limits).** TripMind MUST let an active administrator view the current individual and group daily limits. Each limit shows its current revision, its last change time and whether it is still the default. _(BR-001, BR-007.)_
- **FR-002 (Change a Daily Limit).** TripMind MUST let an active administrator change one scope's limit to a valid value under BR-001, given the revision the administrator last saw.
  - Reject a missing, fractional, negative or out-of-range value and keep the current limit.
  - Reject a stale revision as a conflict and return the current limit and revision.
  - Apply an accepted change under BR-005 and record it under BR-007.
  - A request with the current value and revision MUST succeed without creating history.

  _(BR-001, BR-005, BR-007.)_

- **FR-003 (View Change History).** TripMind MUST let an active administrator list limit changes, newest first, filterable by scope. The list MUST support pagination and reject invalid filters. The history MUST NOT be available to members or business accounts. _(BR-001, BR-007, [PRD FR-20](../../PRD.md#social-and-administrative-controls).)_
- **FR-004 (Charge a New Admission).** When FEAT-006 admits a new run while daily accounting is active, TripMind MUST charge one slot to the owner under BR-002. The charge applies to the accounting date under BR-003, uses the limit in effect at the decision under BR-004 and BR-005, and is committed atomically with the run, its current-run association and its pending work. _(BR-002–BR-005, [FEAT-006 FR-001](../FEAT-006/spec.md#5-functional-requirements).)_
- **FR-005 (Reject an Exhausted Start).** When the owner has no remaining allowance, TripMind MUST reject a new start under BR-006's precedence. The rejection MUST state whether the individual or group allowance is exhausted, the current daily limit and the next reset time.
  - When the limit is 0, the rejection MUST state that new Agent Mode starts are currently unavailable for that scope rather than implying that the reset restores them.
  - The creator's session, draft, existing runs, saved schedules and Manual Mode MUST remain available.

  _(BR-003, BR-004, BR-006, [PRD FR-15](../../PRD.md#save-sharing-and-feedback).)_

- **FR-006 (Preserve the Original Charge).** An authorized replay of an admitted start MUST return the original run without a charge. This holds after exhaustion, after a limit change and after the next reset. Confirmation, reconnect, recovery and same-run regeneration MUST NOT charge or consult the daily allowance. Completion, limited and failed outcomes, cancellation and supersession MUST NOT change the charge on the run's accounting date. _(BR-004, [FEAT-006 State Transitions](../FEAT-006/spec.md#6-state-transitions).)_
- **FR-007 (Show the Remaining Allowance).** In an Agent Mode workspace, TripMind MUST show the creator the remaining allowance for the session's owner under BR-002, the current daily limit and the next reset time. The creator MUST be able to refresh these values. A group workspace MUST label the allowance as shared by the group. When the remaining allowance is 0, the workspace MUST state why starting is unavailable and keep Manual Mode reachable. The displayed values are informational, and only the admission decision under FR-004 and FR-005 determines whether a start is admitted. _(BR-002, BR-003, BR-005, stakeholder decision in this session.)_
- **FR-008 (Record Quota Telemetry).** TripMind MUST emit an operational event for each committed limit change and each start rejected for an exhausted allowance. A limit-change event records the scope, previous and new values and time. A rejection event records the scope, the limit in effect, the accounting date and time. Events MUST carry the request's trace correlation, plus the run ID when one exists, and MUST exclude member names, email addresses and secrets. _(BR-007, [PRD NFR-07 and NFR-08](../../PRD.md#7-verification-and-operations), [System Design Operational Evidence](../../blueprint/system-design.md#operational-evidence).)_
- **FR-009 (Protect the Interfaces).** All FEAT-008 operations MUST authenticate the caller and enforce current role and resource access. A member MUST NOT read another account's allowance or the allowance of a group they do not belong to. Errors MUST use RFC 9457 Problem Details. Protected responses MUST be excluded from shared caches. _(BR-001, BR-002, [PRD FR-20](../../PRD.md#social-and-administrative-controls), [HTTP Interface Conventions](../../blueprint/conventions/interfaces.convention.md#errors-and-progress).)_

## 6. State Transitions

### Daily Run Allowance

Each owner and accounting date has one allowance. It is **Available** while its charges are below the current daily limit and **Exhausted** otherwise. An owner with no charges on a date is Available unless the limit is 0. Run states remain those of [FEAT-006](../FEAT-006/spec.md#6-state-transitions). This table defines only their effect on the allowance.

| From State             | Event                                                                | Guard                                              | Outcome                                          | Observable Effect                                                          |
| ---------------------- | -------------------------------------------------------------------- | -------------------------------------------------- | ------------------------------------------------ | -------------------------------------------------------------------------- |
| Available              | New start admitted                                                   | Earlier BR-006 checks pass and charges + 1 < limit | Available                                        | Run admitted. Remaining allowance decreases by one.                        |
| Available              | New start admitted                                                   | Earlier BR-006 checks pass and charges + 1 = limit | Exhausted                                        | Run admitted. Remaining allowance becomes 0.                               |
| Exhausted              | New start                                                            | Earlier BR-006 checks pass                         | Rejected: Exhausted                              | FR-005 rejection. No run, no charge, start key unbound.                    |
| Available              | New start rejected                                                   | Pending-work capacity is full                      | Rejected: Available                              | Queue-full rejection from FEAT-006. No run, no charge.                     |
| Available or Exhausted | Replay, confirmation, recovery or same-run regeneration              | Authorized under FEAT-006                          | Same state                                       | Original run returned or continued. No charge.                             |
| Available or Exhausted | Run completes, becomes limited, fails, is cancelled or is superseded | Any                                                | Same state                                       | Charge retained on the run's accounting date.                              |
| Available or Exhausted | Administrator changes the limit                                      | FR-002 accepts the change                          | Available if charges < new limit, else Exhausted | New limit applies to later decisions. History and event recorded.          |
| Any                    | Local midnight                                                       | Unconditional                                      | New date: Available, or Exhausted if limit is 0  | Previous date's charges no longer count. Next reset time advances one day. |

Concurrent starts for the same owner are decided one at a time against the current charges and limit. At most the remaining number are admitted, and each of the others is rejected under BR-006. A start and a limit change that compete are ordered by their commits. The start uses the limit that committed before its decision. Any other operation on the allowance is rejected safely and changes no limit, charge or run.

### Daily Limit Setting

Each scope's setting holds one current value and revision.

| From State     | Event                                 | Guard                                | Outcome              | Observable Effect                             |
| -------------- | ------------------------------------- | ------------------------------------ | -------------------- | --------------------------------------------- |
| Value v, rev r | Change to w with revision r           | Active administrator, w valid, w ≠ v | Value w, rev r + 1   | History entry and telemetry event recorded.   |
| Value v, rev r | Change to v with revision r           | Active administrator                 | Same state           | Success. No history entry.                    |
| Value v, rev r | Change with revision ≠ r              | Active administrator                 | Rejected: same state | Conflict with the current value and revision. |
| Value v, rev r | Change with an invalid value          | Active administrator                 | Rejected: same state | Validation problem naming the field.          |
| Value v, rev r | Change, settings view or history view | Not an active administrator          | Rejected: same state | Authentication or authorization problem.      |

## 7. Non-Functional Requirements

### NFR-001: Automated Quota Verification

Required CI MUST cover administrator-only configuration and history, defaults and value validation, independent individual and shared group allowances, Ho Chi Minh City day boundaries, concurrent admission, uncharged replay, confirmation, recovery and regeneration, and charge retention on failure, limits, cancellation and supersession. It MUST also cover immediate limit changes, exhaustion, the zero limit, queue-full precedence, reset and uncharged pre-activation runs. These suites use a fake model with no external model or network calls.

- **Source/Need:** [PRD NFR-04](../../PRD.md#7-verification-and-operations), [Test Strategy TS-01–TS-04](../../blueprint/test-strategy.md#verification-matrix), [System Design FF-02](../../blueprint/system-design.md#verification-checks).
- **Assessment Basis:** Use a controlled clock at UTC instants either side of 17:00:00Z, which is 00:00 in Ho Chi Minh City, in the rule, contract and persistence suites. Use disposable PostgreSQL to run at least five parallel starts against one remaining slot for the same owner. Each trial must admit exactly one of the parallel starts and record exactly one charge. Verify denied and rejected requests through their public boundary and later reads of runs, charges and settings.

### NFR-002: Quota Accountability and Privacy

Every committed limit change MUST have one matching history entry and one telemetry event. Every exhausted-allowance rejection MUST have one telemetry event. Change records and events MUST NOT contain member names, email addresses or secrets.

- **Source/Need:** [PRD NFR-07 and NFR-08](../../PRD.md#7-verification-and-operations), [System Design Operational Evidence](../../blueprint/system-design.md#operational-evidence).
- **Assessment Basis:** Compare history entries and captured telemetry against the changes and rejections produced in synthetic test runs. Inspect the captured payloads for synthetic names, emails and secret values. FEAT-013 owns production dashboards and alert history.

### NFR-003: Whole-Feature Acceptance and Exposure

The acceptance run MUST exercise the feature through the web app, the real API and isolated PostgreSQL. It covers the following:

- An administrator changes a limit and views its history.
- A creator sees the remaining allowance, exhausts it and receives the reset time with Manual Mode still available.
- Two members share one group allowance.
- Another account is denied access to the settings.

The new administrator form, the allowance display and the rejection announcement MUST meet the [Global UI Design](../../blueprint/ui-design/README.md#accessibility-and-verification) checks for keyboard and screen-reader use, layouts, themes and languages.

- **Source/Need:** [Test Strategy TS-06, TS-08 and TS-15](../../blueprint/test-strategy.md#verification-matrix), [PRD UJ-03](../../PRD.md#4-user-journeys).
- **Assessment Basis:**
  - Record the revision, isolation boundary, account roles and journey outcomes.
  - Use a controlled backend clock in the isolated environment to cross the reset boundary, and a controlled model provider for admitted runs. This evidence is mock-backed for the model. FEAT-006 already qualified the real model, and the daily allowance does not depend on model output.
  - No public deployment exists. Production exposure is withheld until [FEAT-013](../FEAT-013/feature.agenix.json) and separate release authority.
  - Each ticket merged to `main` MUST leave admission consistent. Required charging and exhaustion rejection must ship together, and the defaults apply until the administrator settings are delivered.

## 8. Technical Constraints

- **Atomic Admission.** Lock the applicable quota setting and the owner's daily counter, then commit the charge in the same transaction as the run, its current-run pointer and its queued work. Follow the existing lock order. A rejected start binds no start key and changes no counter. _([Agent Admission ADR](../../blueprint/decisions/0006-agent-admission.md#decision-outcome), [Database Design Run Admission](../../blueprint/database-design.md#run-admission).)_
- **Phased Quota Schema.** FEAT-008 owns `agent_quota_settings`, `agent_daily_usage_counters` and the run's `usage_counter_id`. Each run admitted after activation MUST reference one counter. Earlier runs keep a null reference. The data step defines the persistent change history and its revision, which the current database design does not yet include. _([Database Design](../../blueprint/database-design.md#agent-admission-and-progress), [FEAT-006 Data Impact D-01](../FEAT-006/data-impact.md#d-01-run-ownership-and-quota-sequencing).)_
- **Time Zone.** Derive accounting dates and reset times from the backend's authoritative clock in `Asia/Ho_Chi_Minh`. Client clocks are not used. _([Database Design](../../blueprint/database-design.md), [Domain Model](../../blueprint/domain-model.md#daily-run-allowances).)_
- **Distinct Problem Types.** The API step MUST give the exhausted daily allowance its own problem type. It must be distinct from FEAT-006's per-run `Run allowance exhausted` problem and from `Agent planning is busy`, and carry the scope, limit and reset time. The start contract in [`agent-runs.yaml`](../../contracts/paths/planning/agent-runs.yaml) is extended at the API step. _([HTTP Interface Conventions](../../blueprint/conventions/interfaces.convention.md#errors-and-progress), [OpenAPI Source](../../contracts/README.md).)_
- **Administrator Workspace.** Place the daily-limit settings and history inside the administrator area established by FEAT-010, under its role checks and cache rules. _([FEAT-010](../FEAT-010/spec.md#5-functional-requirements).)_

## 9. Acceptance Criteria

```gherkin
Feature: Daily Agent Mode Usage Limits

  Rule: BR-001 Configuration authority and values

    @AC-001
    Scenario: Defaults apply before any administrator change
      Given daily accounting is active and no administrator has changed a daily limit
      When an active administrator views the daily limit settings
      Then the individual limit is 5 and the group limit is 10
      And both limits are marked as defaults

    @AC-002
    Scenario: An administrator changes a limit and sees it in the history
      Given the individual limit is 5 at revision 1
      When an active administrator changes the individual limit to 8 with revision 1
      Then the individual limit is 8 at revision 2
      And the history lists, newest first, a change from 5 to 8 by that administrator with its time
      And a limit-change telemetry event records the individual scope, 5, 8 and the time

    @AC-003
    Scenario Outline: Non-administrators cannot use the daily limit settings or history
      Given the individual limit is 5
      When <Caller> tries to <Action>
      Then the request is rejected with <Problem>
      And the individual limit remains 5 and no history entry is added

      Examples:
        | Caller                  | Action                        | Problem                   |
        | an unauthenticated user | view the daily limit settings | an authentication problem |
        | an active member        | change the individual limit   | an authorization problem  |
        | a business account      | list the limit change history | an authorization problem  |

    @AC-004
    Scenario Outline: Invalid limit values are rejected
      Given the group limit is 10 at revision 3
      When an active administrator changes the group limit to <Value> with revision 3
      Then the request is rejected with a validation problem naming the limit
      And the group limit remains 10 at revision 3

      Examples:
        | Value   |
        | -1      |
        | 101     |
        | 2.5     |
        | missing |

    @AC-005
    Scenario: A change based on a stale revision conflicts
      Given the group limit is 12 at revision 4
      When an active administrator changes the group limit to 15 with revision 3
      Then the request is rejected as a conflict that reports 12 at revision 4
      And the group limit remains 12 and no history entry is added

    @AC-006
    Scenario: Submitting the current value records nothing
      Given the group limit is 12 at revision 4
      When an active administrator submits a group limit of 12 with revision 4
      Then the request succeeds with the group limit still 12 at revision 4
      And no history entry or limit-change telemetry event is added

    @AC-007
    Scenario: The change history is paginated and filterable by scope
      Given there are 25 individual and 5 group limit changes
      When an active administrator lists the history filtered to the group scope with a page size of 2
      Then the first page shows the 2 newest group changes
      And the response references the next page

    @AC-008
    Scenario: An unsupported history filter is rejected
      Given there are limit changes for both scopes
      When an active administrator lists the history filtered to the scope "weekly"
      Then the request is rejected with an invalid-filter problem

  Rule: BR-002 Allowance ownership

    @AC-009
    Scenario Outline: Individual and group allowances are independent
      Given the individual limit is 5 and the group limit is 10
      And member Lan has used 2 individual runs today and her group has used 4 group runs today
      When Lan starts a run that is admitted in <Session>
      Then Lan's individual remaining allowance is <Individual Remaining>
      And the group's remaining allowance is <Group Remaining>

      Examples:
        | Session                       | Individual Remaining | Group Remaining |
        | her individual session        | 2                    | 6               |
        | a group session for her group | 3                    | 5               |

    @AC-010
    Scenario: Group members share one group allowance
      Given the group limit is 2
      And member An's group run for the group was admitted today
      And member Binh has 5 remaining individual runs
      When Binh starts a run in another group session for the same group
      Then the run is admitted and the group's remaining allowance is 0
      And Binh's group workspace shows the shared allowance as exhausted with the next reset time
      And Binh still has 5 remaining individual runs

    @AC-011
    Scenario Outline: Members cannot read allowances they do not own
      Given member Lan does not belong to group G
      When Lan requests the remaining allowance of <Owner>
      Then the request is rejected without revealing that allowance

      Examples:
        | Owner                    |
        | group G                  |
        | another member's account |

  Rule: BR-003 Accounting date and reset

    @AC-012
    Scenario Outline: Admission time decides the accounting date
      Given the individual limit is 1 and member Lan used her only individual run on 2026-12-20
      When Lan starts a new individual run at <Instant>
      Then the start is <Outcome>

      Examples:
        | Instant                       | Outcome                                         |
        | 2026-12-20T23:59:59.999+07:00 | rejected with reset time 2026-12-21T00:00+07:00 |
        | 2026-12-21T00:00:00+07:00     | admitted and charged to 2026-12-21              |

    @AC-013
    Scenario: A run admitted before midnight stays charged to its admission date
      Given the individual limit is 1
      And Lan's only run was admitted at 2026-12-20T23:58:00+07:00 and is awaiting confirmation
      When Lan confirms that run's selection at 2026-12-21T00:05:00+07:00
      Then generation proceeds without a charge
      And Lan's remaining individual allowance for 2026-12-21 is 1

  Rule: BR-004 One charge per admitted run

    @AC-014
    Scenario: An admitted start uses one slot
      Given the individual limit is 5 and member Lan has used 3 individual runs today
      When Lan starts a run that passes FEAT-006 admission
      Then one run is admitted and charged to today
      And Lan's remaining individual allowance becomes 1

    @AC-015
    Scenario Outline: Concurrent starts never exceed the remaining allowance
      Given the group limit is 10 and the group has used <Used> runs today
      When <Requests> group sessions for that group start new runs at the same time
      Then exactly <Admitted> runs are admitted and charged
      And each other start is rejected for an exhausted group allowance and creates no run

      Examples:
        | Used | Requests | Admitted |
        | 9    | 5        | 1        |
        | 8    | 6        | 2        |

    @AC-016
    Scenario: The admission decision governs a start, not the displayed allowance
      Given members An and Binh last saw 1 shared group run remaining
      And An's group run was admitted after that, using the last slot
      When Binh starts a group run without refreshing his workspace
      Then Binh's start is rejected for the exhausted group allowance with the next reset time
      And Binh's workspace shows 0 remaining

    @AC-017
    Scenario Outline: Replaying an admitted start does not charge again
      Given the individual limit is 2
      And Lan's start with key K admitted run R on 2026-12-20, using her last slot
      When Lan retries the same start with key K and the same inputs <Timing>
      Then TripMind returns run R
      And no charge is added on any date

      Examples:
        | Timing                        |
        | on 2026-12-20                 |
        | on 2026-12-21 after the reset |

    @AC-018
    Scenario Outline: Later actions on the same run use no slot
      Given Lan has an admitted run R and 1 remaining individual run
      When <Action>
      Then run R continues under FEAT-006
      And Lan still has 1 remaining individual run

      Examples:
        | Action                                                               |
        | Lan confirms the proposal for run R                                  |
        | Lan reconnects to run R's progress after reloading                   |
        | the executor recovers run R's work after a restart                   |
        | Lan changes the selection and reconfirms run R with unchanged inputs |

    @AC-019
    Scenario Outline: A charge is kept whatever the run's outcome
      Given Lan's run R was admitted today with one charge
      When run R <Outcome>
      Then Lan's charges for today still include run R

      Examples:
        | Outcome                                                   |
        | completes with a valid draft                              |
        | stops at a per-run limit as Limited                       |
        | fails after processing has started                        |
        | is cancelled after processing has started                 |
        | is superseded by a new run while still queued             |
        | is cancelled because the session closes before processing |

    @AC-020
    Scenario: A new run after an input change is a new admission
      Given Lan's run R used one slot today and she has 1 remaining individual run
      When Lan changes the trip inputs and starts a new run
      Then a new run is admitted and charged, and run R is superseded and keeps its charge
      And Lan has 0 remaining individual runs

    @AC-021
    Scenario: Runs admitted before activation stay uncharged
      Given run P was admitted before daily accounting was activated and has no charge
      And daily accounting is now active
      When Lan replays P's original start
      Then TripMind returns run P without a charge
      And Lan's remaining individual allowance today is unchanged

  Rule: BR-005 Immediate limit changes

    @AC-022
    Scenario Outline: A limit change applies to the current day
      Given member Lan has used 4 individual runs today and the individual limit is 5
      And an active administrator has just changed the individual limit to <New Limit>
      When Lan starts a new individual run
      Then the start is <Outcome>
      And Lan's 4 existing runs continue unaffected

      Examples:
        | New Limit | Outcome                                        |
        | 3         | rejected for an exhausted individual allowance |
        | 4         | rejected for an exhausted individual allowance |
        | 6         | admitted, leaving 1 remaining                  |

    @AC-023
    Scenario: A zero limit suspends new starts for that scope
      Given the group limit has been changed to 0
      And member An has remaining individual runs
      When An opens a group Agent Mode workspace and starts a group run
      Then the workspace states that new group Agent Mode starts are currently unavailable
      And the start is rejected for the group scope with limit 0 and creates no run
      And Manual Mode and An's individual Agent Mode allowance remain available

  Rule: BR-006 Independent controls and precedence

    @AC-024
    Scenario: An exhausted start explains the reset and preserves work
      Given the individual limit is 5 and Lan has used 5 individual runs today
      And Lan has an open individual session with an edited draft
      When Lan starts a new run at 2026-12-20T15:30:00+07:00
      Then the start is rejected for the individual scope with limit 5 and reset time 2026-12-21T00:00+07:00
      And no run is created, the start key remains unbound and the draft is unchanged
      And Lan can continue in Manual Mode and save a valid schedule
      And a quota-rejection telemetry event records the individual scope, limit 5 and accounting date 2026-12-20

    @AC-025
    Scenario: An exhausted allowance is reported ahead of a full queue
      Given the pending-work queue is full
      And Lan's individual allowance is exhausted today
      When Lan starts a new run
      Then the start is rejected for the exhausted individual allowance with the next reset time

    @AC-026
    Scenario: A full queue rejects a start without a charge
      Given the pending-work queue is full
      And member Minh has 3 remaining individual runs
      When Minh starts a new run
      Then the start is rejected because Agent planning is busy and no run is created
      And Minh still has 3 remaining individual runs

    @AC-027
    Scenario: A rejected start key can be used after the reset
      Given Lan's start with key K was rejected on 2026-12-20 for an exhausted individual allowance
      When Lan submits the same start with key K on 2026-12-21 after the reset
      Then a new run is admitted and charged to 2026-12-21

    @AC-028
    Scenario: Per-run limits are unchanged by the daily allowance
      Given the individual limit is 100 and Lan has used no individual runs today
      When Lan starts a run that is admitted
      And the run reaches 12 tool attempts
      Then the run stops under FEAT-006's per-run limit with its warning
      And Lan has 99 remaining individual runs
```

### Coverage

| Acceptance ID | Covers                                                                                  | Observable Outcome                                                             |
| ------------- | --------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------ |
| AC-001        | BR-001, FR-001                                                                          | Defaults 5 and 10 are shown as defaults.                                       |
| AC-002        | BR-005, BR-007, FR-002, FR-003, FR-008; Setting row "Change to w"                       | New value, revision, history entry and telemetry event.                        |
| AC-003        | BR-001, FR-001–FR-003, FR-009; Setting row "Not an active administrator"                | Denied without change.                                                         |
| AC-004        | BR-001, FR-002; Setting row "Invalid value"                                             | Validation problem and unchanged value.                                        |
| AC-005        | FR-002; Setting row "Revision ≠ r"                                                      | Conflict reporting the current value and revision.                             |
| AC-006        | BR-007, FR-002; Setting row "Change to v"                                               | Success without history or event.                                              |
| AC-007        | BR-007, FR-003                                                                          | Newest-first, scope-filtered pages.                                            |
| AC-008        | FR-003, FR-009                                                                          | Invalid-filter problem.                                                        |
| AC-009        | BR-002, FR-004, FR-007                                                                  | Each run reduces only its owner's allowance.                                   |
| AC-010        | BR-002, FR-004, FR-007; Allowance row "charges + 1 = limit"                             | Shared group exhaustion with the individual allowance intact.                  |
| AC-011        | BR-002, FR-009                                                                          | Allowance data is scoped to its owner.                                         |
| AC-012        | BR-003, FR-004, FR-005; Allowance rows "Exhausted, New start" and "Local midnight"      | Boundary instants select the accounting date and reset time.                   |
| AC-013        | BR-003, BR-004, FR-006                                                                  | Same-run actions after midnight stay on the original date.                     |
| AC-014        | BR-004, FR-004; Allowance row "charges + 1 < limit"                                     | One run and one charge.                                                        |
| AC-015        | BR-004, FR-004, FR-005, NFR-001; concurrency rule                                       | Exactly the remaining number of starts is admitted.                            |
| AC-016        | BR-004, FR-005, FR-007                                                                  | The admission decision, not the display, governs the start.                    |
| AC-017        | BR-004, FR-006; Allowance row "Replay"                                                  | Replay returns the original run on the same day and after reset.               |
| AC-018        | BR-004, FR-006; Allowance row "Replay, confirmation, recovery or same-run regeneration" | No charge for same-run actions.                                                |
| AC-019        | BR-004, FR-006; Allowance row "Run completes … superseded"                              | Charge retained for every outcome, including before processing.                |
| AC-020        | BR-004, FR-004, FR-006                                                                  | A new run is charged and the superseded run keeps its charge.                  |
| AC-021        | BR-004, FR-006                                                                          | Pre-activation runs and their replays stay uncharged.                          |
| AC-022        | BR-005, FR-002, FR-004, FR-005; Allowance row "Administrator changes the limit"         | Lower and higher limits take effect the same day.                              |
| AC-023        | BR-001, BR-005, FR-005, FR-007                                                          | A zero limit states unavailability and leaves Manual Mode and the other scope. |
| AC-024        | BR-003, BR-006, FR-005, FR-008; Allowance row "Exhausted, New start"                    | Scope, limit, reset time, unchanged work and a telemetry event.                |
| AC-025        | BR-006, FR-005                                                                          | Exhaustion is reported before queue-full.                                      |
| AC-026        | BR-006; Allowance row "Pending-work capacity is full"                                   | Queue-full rejection without a run or charge.                                  |
| AC-027        | BR-003, BR-006, FR-004                                                                  | A rejected key stays unbound and can be admitted after reset.                  |
| AC-028        | BR-006, FR-004                                                                          | Per-run limits stay independent of the daily allowance.                        |

NFR-001–NFR-003 keep their criteria and assessment bases in Section 7.

## 10. References

| Artifact / Section                                                                                                                                                                   | Role                                                                                        |
| ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------- |
| [PRD FR-20 and FR-23](../../PRD.md#social-and-administrative-controls), [FR-15](../../PRD.md#save-sharing-and-feedback)                                                              | Pinned product requirements for allowances, rejections, retries and API behavior.           |
| [PRD UJ-03](../../PRD.md#4-user-journeys), [NFR-04, NFR-07 and NFR-08](../../PRD.md#7-verification-and-operations)                                                                   | Journey and quality responsibilities allocated to this feature.                             |
| [Domain Model — Daily Run Allowances](../../blueprint/domain-model.md#daily-run-allowances)                                                                                          | Allowance language, defaults, reset and retry semantics.                                    |
| [System Design — Admission and Recovery](../../blueprint/system-design.md#admission-and-recovery)                                                                                    | Admission, pending-work bound, reset reporting and independence from Manual Mode.           |
| [ADR 0006 — Atomic Agent Admission and Usage Accounting](../../blueprint/decisions/0006-agent-admission.md#decision-outcome)                                                         | Atomic charge, ownership and pre-quota decision.                                            |
| [Database Design — Agent Admission and Progress](../../blueprint/database-design.md#agent-admission-and-progress), [Run Admission](../../blueprint/database-design.md#run-admission) | Quota tables, counter reference, lock order and reset derivation.                           |
| [FEAT-006 Spec](../FEAT-006/spec.md), [FEAT-006 Data Impact D-01](../FEAT-006/data-impact.md#d-01-run-ownership-and-quota-sequencing)                                                | Run lifecycle, admission boundary, per-run limits and phased quota schema.                  |
| [FEAT-010 Spec](../FEAT-010/spec.md)                                                                                                                                                 | Administrator workspace, role checks and the precedent for persisted action history.        |
| [Start Run Contract](../../contracts/paths/planning/agent-runs.yaml)                                                                                                                 | Existing start responses to extend with the daily-allowance problem at the API step.        |
| [HTTP Interface Conventions](../../blueprint/conventions/interfaces.convention.md#errors-and-progress)                                                                               | Problem Details, pagination and cache rules.                                                |
| [Test Strategy — Verification Matrix](../../blueprint/test-strategy.md#verification-matrix)                                                                                          | Test levels for rule, contract, persistence, journey, accessibility and running-API checks. |
| [Global UI Design — Accessibility and Verification](../../blueprint/ui-design/README.md#accessibility-and-verification)                                                              | Shared UI checks for the new administrator and workspace UI.                                |
