# Spec: Shared Itinerary Editing

> **Status:** Approved  
> **Owner:** TripMind  
> **Revision:** 1  
> **Last Updated:** 2026-12-15

## Context

FEAT-014 delivers the saved group schedule path of PRD UJ-05. An eligible group member can revise an accepted itinerary. TripMind publishes the update only after checking current authority, the expected saved revision, and the exact proposed schedule. A rejected update leaves the last accepted revision available. The [feature record](feature.agenix.json) pins PRD FR-11–FR-13, FR-15, FR-16, FR-20, and CON-02 and allocates NFR-04.

FEAT-004 owns private drafts, initial Save, saved schedule access, and the shared schedule rules. FEAT-006 defines Agent Mode spending and its application to direct edits under the PRD spending clarification in `9fa83e0`. FEAT-014 applies the rules of the saved schedule's original mode.

Requirement IDs are local unless qualified. MUST and MUST NOT denote obligations. MAY denotes a permitted choice. Dates and times use Ho Chi Minh City civil time (`Asia/Ho_Chi_Minh`). Amounts use whole VND. A **revision** is an accepted version of one saved schedule. An **edit** is a proposed change based on one such revision. A **violation** blocks acceptance. A **warning** describes incomplete evidence and permits acceptance if all applicable checks pass.

## Scope

### In Scope

- Edit the stops of saved group schedules originally created in Manual or Agent Mode. Add, remove, replace, or reorder stops, change their times and durations within the saved trip windows, and change the priced selections and quantities for each saved participant.
- Review backend-calculated spending, submit an update against the reviewed revision, and show the latest accepted content after success.
- Explain authorization, conflict, validation, and evidence failures. Let an eligible editor recover from a conflict using the latest accepted schedule and the edits still available in the open editing session.

### Out of Scope

- Editing saved individual schedules or changing the saved group, creator, planning mode, dates, daily windows, starting point, or participant set. Travel Groups continues to own group budgets and personal caps.
- Reopening a private planning session, running or reconfirming the agent, persisting shared edit drafts across page loads, live co-editing, automatic merging of edits, and revision history or rollback controls.
- Stop feedback and public deployment. Those outcomes belong to [FEAT-011](../FEAT-011/feature.agenix.json) and [FEAT-013](../FEAT-013/feature.agenix.json).

## Actors and Flow

### Actors

- **Shared Editor.** A currently eligible member of the schedule's group. The creator, organizer, and members who are outside the saved participant set use the same editing policy.
- **Group Viewer.** Another eligible member who reads the accepted schedule while an editor works and sees the accepted update on the next refresh or open.
- **Ineligible Requester.** A signed-out requester, an account that is not an active member, or an active member outside the schedule's group. The backend applies the applicable access denial.

### Preconditions

- The schedule was accepted and shared with a group through initial Save.
- The editor is authorized under BR-001 and starts from a fresh read of the current revision. The saved first date is today or later when the proposed schedule is evaluated and accepted.

### Main Flow

1. The editor opens the saved group schedule. TripMind retrieves its current revision and offers editing when the actor and schedule are eligible.
2. The editor changes stops or priced selections. TripMind presents the proposed schedule, backend estimates per participant and for the group, and any violations or evidence warnings.
3. The editor explicitly submits the reviewed edit. TripMind checks current access and revision, recalculates spending, and validates the exact submitted schedule using current evidence and limits.
4. TripMind accepts the successor revision under the same schedule identity. The editor sees the accepted schedule, and other eligible members see it when they next open or refresh the schedule.

The [acceptance scenarios](#acceptance-criteria) cover access denial, a changed estimate, invalid schedules, missing evidence, stale edits, and retry after an uncertain result.

## Business Rules

- **BR-001 (Current Group Authority).** Only a currently active member of the schedule's group MAY preview or submit an edit. Actor eligibility and membership are checked by the backend at the decision. The saved participant list and creator account status confer no additional editing authority. Private sessions and drafts retain FEAT-004 creator-only access.  
  _Sources: [PRD FR-15, FR-16, and FR-20](../../PRD.md#save-sharing-and-feedback) and [FEAT-004 BR-016 and BR-019](../FEAT-004/spec.md#4-business-rules)._
- **BR-002 (Allowed Changes).** An update MAY change only the stop content listed in scope. The schedule identity and saved trip inputs remain fixed. The first saved local date MUST be today or later when the edit is evaluated and accepted. A schedule with an earlier first date remains readable under the existing access rules.  
  _Sources: FEAT-014 product decisions and [FEAT-004 BR-003 and BR-006–BR-007](../FEAT-004/spec.md#4-business-rules)._
- **BR-003 (Current Schedule Rules and Evidence).** TripMind MUST validate the complete proposed schedule, including unchanged stops, against the active checked release, applicable holiday calendars and forecast, saved trip windows and origin, and current participant eligibility. Apply FEAT-004 completeness, checked place and option eligibility, stop timing and ordering, opening periods, and motorbike travel rules. Verified holiday hours or closures take precedence. Reject outdoor stops overlapping any available forecast hour above 60% rain probability within the seven-day forecast. Missing applicable holiday or forecast evidence follows the existing warning rules.  
  _Sources: [PRD FR-11 and FR-13](../../PRD.md#planning-and-spending), [FEAT-004 BR-003–BR-017](../FEAT-004/spec.md#4-business-rules), and [Versioned Planning Evidence ADR](../../blueprint/decisions/0004-planning-evidence.md#decision-outcome)._
- **BR-004 (Current Spending and Limits).** TripMind MUST calculate participant and group totals from checked prices using the original planning mode. Manual Mode applies the default visit charge once or replaces it with one checked covering selection, then adds separate charges. Agent Mode uses checked unit prices and quantities for every participant at every stop. It requires a single covering selection at quantity one for mandatory admission and an explicit checked zero-priced selection for a free-entry-only visit. In either mode, unresolved mandatory charges, unresolved selected costs, and invalid selections prevent acceptance. The total MUST fit the current group budget, and each saved participant MUST fit the lowest cap set among those participants, when one exists. Caps of other group members are excluded.  
  _Sources: [PRD FR-05, FR-08, FR-11, and FR-12](../../PRD.md#planning-and-spending), [FEAT-004 BR-008–BR-010](../FEAT-004/spec.md#4-business-rules), and [FEAT-006 BR-007](../FEAT-006/spec.md#4-business-rules)._
- **BR-005 (Acceptance Against the Expected Revision).** Each submission MUST target the revision the editor used. TripMind MUST accept at most one successor to that expected revision, and only while the submission satisfies current authority, applicable facts, and review and validation requirements. Acceptance retains the previous revision's evidence and any original Agent Mode run provenance. Rejections create no accepted revision and leave saved content unchanged.  
  _Sources: [PRD FR-15 and FR-16](../../PRD.md#save-sharing-and-feedback) and [Transactional Schedule Acceptance ADR](../../blueprint/decisions/0003-schedule-acceptance.md#decision-outcome)._

## Functional Requirements

- **FR-001 (Open and Authorize an Edit).** TripMind MUST read the latest accepted group revision on open and restrict edit actions and requests under BR-001 and BR-002. For direct requests, an unknown schedule and an inaccessible schedule MUST be indistinguishable to an otherwise eligible account. A requester lacking an active member account MUST be denied before schedule lookup.  
  _Sources: BR-001, BR-002, and the [Saved Schedule Read Contract](../../contracts/paths/planning/schedule.yaml)._
- **FR-002 (Edit and Review).** TripMind MUST let an eligible editor make the changes in BR-002 and review backend-calculated per-participant and total spending, violations, and warnings before explicit submission. In-progress changes MUST be visible only in the editor's own open editing session. Requests attempting to change saved trip inputs MUST be rejected.  
  _Sources: BR-002, BR-004, and [System Design: Validated Save and Shared Updates](../../blueprint/system-design.md#validated-save-and-shared-updates)._
- **FR-003 (Accept and Refresh).** TripMind MUST validate the exact submission under BR-001–BR-005, record the accepted editor, spending, evidence and warnings with the successor revision, and make it current in one atomic change. The editor MUST see the accepted result after success. Eligible viewers MUST receive the current accepted revision on a fresh read. Existing reads continue to show current over-budget status separately from the accepted estimates.  
  _Sources: BR-005, [FEAT-004 FR-009–FR-010](../FEAT-004/spec.md#5-functional-requirements), and [Database Design: Schedule Review and Save](../../blueprint/database-design.md#schedule-review-and-save)._
- **FR-004 (Explain Validation and Evidence Failures).** TripMind MUST identify blocking violations and let an authorized editor correct and reevaluate the proposal. If the proposal is valid but the reviewed estimate has changed, show the revised backend estimate and require another explicit review and submission. If no checked release is active, decline preview and update as unavailable and keep the accepted revision readable under its original evidence. Missing calendar or forecast coverage follows BR-003.  
  _Sources: BR-003, BR-004, [FEAT-004 FR-015](../FEAT-004/spec.md#5-functional-requirements), and [Transactional Schedule Acceptance ADR](../../blueprint/decisions/0003-schedule-acceptance.md#consequences)._
- **FR-005 (Resolve Conflicts and Uncertain Results).** When an authorized editor submits against a stale revision, TripMind MUST explain the conflict and retrieve the current accepted schedule. While editing remains authorized, the browser MUST keep the attempted changes in the open editing session so the editor can inspect and manually reapply them against the current revision. A new submission requires review. After a lost response, the browser MUST refresh the accepted schedule before any further submission. Retrying the same expected revision MUST either commit once while that revision is current or be rejected as stale after it advances. If access has been lost, show the access outcome and stop displaying protected schedule and edit content.  
  _Sources: BR-001, BR-005, the FEAT-014 conflict recovery decision, and [System Design: Run Progress and Shared Editing](../../blueprint/system-design.md#run-progress-and-shared-editing)._

## State Transitions

The saved group schedule is always **Accepted** at a current revision `n`. A proposal in an editing session does not change this state. Assess current authority before returning a schedule-specific result, then check the expected revision before adjudicating the proposed schedule. If a relevant fact changes before commit, recheck it and apply the corresponding guard. Applicable warnings do not block the success transition.

| From State      | Event                  | Guard                                                                                              | Outcome                   | Observable Effect                                                                                             |
| --------------- | ---------------------- | -------------------------------------------------------------------------------------------------- | ------------------------- | ------------------------------------------------------------------------------------------------------------- |
| Accepted at `n` | Submit update          | Authority, revision, validation and reviewed estimate are current                                  | Accepted at `n + 1`       | The same schedule exposes the accepted successor on a fresh read (FR-003).                                    |
| Accepted at `n` | Submit update          | Actor lacks current authority                                                                      | Rejected, accepted at `n` | Return the applicable access denial (FR-001).                                                                 |
| Accepted at `n` | Submit or retry update | Expected revision differs from `n`                                                                 | Rejected, accepted at `n` | Report the conflict and retrieve the latest accepted schedule for an authorized editor (FR-005).              |
| Accepted at `n` | Submit update          | Edit is outside allowed scope, a rule blocks acceptance, or active checked evidence is unavailable | Rejected, accepted at `n` | Identify the applicable failure. The accepted schedule remains readable to eligible members (FR-002, FR-004). |
| Accepted at `n` | Submit update          | Validation passes and spending differs from the reviewed estimate                                  | Rejected, accepted at `n` | Present the revised estimate for review before resubmission (FR-004).                                         |

## Non-Functional Requirements

### NFR-001: Automated Verification

Deterministic unit and contract checks MUST cover access, exact-submission validation, conflicts, changed estimates, and preservation of the last accepted revision on rejection. Transaction tests on isolated PostgreSQL MUST exercise competing submissions against one revision and changes to eligibility, evidence or limits before acceptance.

- **Source or Need.** FEAT-014's PRD NFR-04 allocation and [Test Strategy TS-01–TS-03](../../blueprint/test-strategy.md#deterministic-coverage).
- **Assessment Basis.** Use fixed inputs and controlled evidence with no external calls in unit or contract suites. Assert denial and conflict responses, the full accepted projection on a fresh read, and exactly one successor after two valid competing updates.

### NFR-002: Accessible and Private Editing

The edit, review, validation and conflict flows MUST meet applicable WCAG 2.2 AA and Global UI Design checks in Vietnamese and English and in both themes. Protected responses MUST stay out of shared caches. Planning responses and telemetry MUST follow existing cap confidentiality and personal-data restrictions.

- **Source or Need.** [Global UI Design](../../blueprint/ui-design/README.md#accessibility-and-verification), [FEAT-004 NFR-002 and NFR-004](../FEAT-004/spec.md#7-non-functional-requirements), and [HTTP Interface Conventions](../../blueprint/conventions/interfaces.convention.md#errors-and-progress).
- **Assessment Basis.** Verify keyboard use, announcements, focus after rejection and recovery, supported viewports and text enlargement under TS-08. Inspect responses, cache headers and telemetry for protected data and cap leakage.

### NFR-003: Integrated Acceptance Before Exposure

The release candidate MUST demonstrate UJ-05 through Chromium, the running HTTP API, and isolated PostgreSQL seeded with checked data and published holiday calendars. Use separate synthetic active accounts to exercise a successful edit by a non-creator, a conflicting edit and recovery between two group members, rejection of an invalid edit, and a direct request denied outside the group. Verify a fresh read after each write or refusal. Exercise the actual forecast provider boundary for an in-horizon update and use controlled evidence for reproducible rule, outage and contention cases.

- **Source or Need.** [PRD UJ-05 and SC-05](../../PRD.md#4-user-journeys), [FEAT-004 NFR-005](../FEAT-004/spec.md#7-non-functional-requirements), and [Test Strategy TS-06, TS-08 and TS-15](../../blueprint/test-strategy.md).
- **Assessment Basis.** Record the candidate revision, environment, data and calendar versions, provider usage, and journey results. A stubbed browser-to-API path does not satisfy integrated acceptance. Keep unfinished behavior confined to isolated development, CI, or authorized release verification. Public exposure requires the approved release checks and separate authorization.

## Technical Constraints

The API definitions are [saved schedule read and update](../../contracts/paths/planning/schedule.yaml) and [shared edit evaluation](../../contracts/paths/planning/shared-schedule-evaluation.yaml).

- **Acceptance Boundary.** Use the shared backend calculator, validator, and Schedule Acceptance policy. Client-provided totals cannot determine acceptance. Resolve evidence and apply the conditional write and short-transaction rules at the existing ownership boundary.  
  _Sources: [PRD CON-02](../../PRD.md#6-agent-and-data-constraints), [Transactional Schedule Acceptance ADR](../../blueprint/decisions/0003-schedule-acceptance.md#decision-outcome), and [PostgreSQL Data Conventions](../../blueprint/conventions/data.convention.md#transactions-and-migrations)._
- **Saved Schedule Boundary.** Use the saved schedule resource for revision-checked writes. Initial Save and creator-only planning sessions retain their existing contracts. Use documented RFC 9457 problems and the existing protected-response policy.  
  _Sources: [FEAT-004 API Notes: Planning Consumers](../FEAT-004/api-contract.md#planning-consumers) and [HTTP Interface Conventions](../../blueprint/conventions/interfaces.convention.md)._

## Acceptance Criteria

```gherkin
Feature: Shared Itinerary Editing

  @AC-001
  Scenario: A Non-Creator Updates a Shared Itinerary
    Given An saved a group itinerary at revision 1 without joining the trip and is no longer an active member
    And Linh is an eligible member of the group outside the saved participant set
    When Linh changes the stops and submits a valid update after reviewing the backend estimate
    Then the same itinerary is available at revision 2 with the reviewed changes and the accepted spending
    And another eligible group member sees revision 2 when reopening the itinerary

  @AC-002
  Scenario Outline: Deny an Edit Outside Its Authority
    Given a saved itinerary exists at revision 1
    When <Requester> requests an edit preview or submits an update
    Then TripMind returns <Outcome>
    And the accepted revision is unchanged

    Examples:
      | Requester                                 | Outcome                                      |
      | a signed-out requester                    | a sign-in requirement                        |
      | a suspended member of the itinerary group | an account access denial                     |
      | a business account or administrator       | an account access denial                     |
      | an active member from another group       | the same outcome as for an unknown itinerary |
      | the creator of a saved individual trip    | an edit denial for that individual itinerary |

  @AC-003
  Scenario: Recheck Authority After the Editor Opens the Schedule
    Given Linh has reviewed an edit while authorized
    When Linh's account is suspended before the update is accepted
    Then the request is denied and the editor no longer displays protected itinerary content
    And another eligible member reads the same accepted revision and content as before

  @AC-004
  Scenario Outline: Reject Changes to Saved Trip Inputs
    Given Linh can edit a group itinerary at revision 1
    When Linh submits a direct update that also changes <Trip Input>
    Then TripMind refuses the change
    And a fresh read returns revision 1 with its original content

    Examples:
      | Trip Input                               |
      | the group, creator, or planning mode     |
      | the trip dates, daily windows, or origin |
      | the saved participant set                |

  @AC-005
  Scenario: The First Trip Date Has Passed
    Given the first date of an authorized group itinerary is December 15 in Ho Chi Minh City
    When an editor submits an update at 00:01 local time on December 16
    Then TripMind explains that the first date has passed
    And an eligible viewer can still read the accepted itinerary

  @AC-006
  Scenario Outline: Validate the Whole Proposed Schedule
    Given Linh edits a group itinerary at its current revision
    And the exact proposal has <Blocking Condition>
    When Linh submits the change
    Then TripMind identifies the blocking rule
    And the accepted revision, stops, spending and warnings are unchanged

    Examples:
      | Blocking Condition                                                      |
      | no stops, overlapping stops, or a stop outside its saved daily window   |
      | an unknown or retired checked place or an unavailable priced option     |
      | a priced option belonging to a different place                          |
      | a stop outside one opening period or during a verified holiday closure  |
      | too little time for the checked motorbike leg from the origin or a stop |
      | an outdoor stop overlapping an available forecast hour at 61% rain      |
      | an unresolved mandatory visit charge or unresolved selected charge      |
      | a saved trip participant who is no longer eligible                      |
      | a total above the current group budget                                  |
      | a participant estimate above the lowest cap among saved participants    |

  @AC-007
  Scenario Outline: Price an Edit Using the Original Planning Mode
    Given a valid group itinerary was saved in <Planning Mode>
    When Linh edits a stop and submits after reviewing its checked selections and spending
    Then the accepted estimate uses <Pricing Basis>
    And TripMind preserves the original planning mode and any originating agent run

    Examples:
      | Planning Mode | Pricing Basis                                                              |
      | Manual        | one default or covering visit charge plus separate checked charges         |
      | Agent         | checked prices times the explicit quantities selected for each participant |

  @AC-008
  Scenario: Require an Explicit Free-Entry Selection for an Agent Itinerary
    Given an Agent Mode itinerary includes a free-entry-only visit
    When Linh submits a change that leaves one participant with no checked selection for the visit
    Then TripMind reports incomplete spending
    And the previously accepted itinerary remains current

  @AC-009
  Scenario: Ignore a Lower Cap Held Outside the Trip
    Given two saved participants have no caps and a non-participating group member has a 50,000 VND cap
    When Linh confirms a valid edit totaling 180,000 VND within the current 200,000 VND group budget
    Then the itinerary is updated with the accepted estimate
    And the response exposes neither the non-participant's cap nor who set it

  @AC-010
  Scenario: Review an Estimate That Changed Before Submission
    Given Linh reviewed 120,000 VND in spending and the current checked prices now yield 135,000 VND
    When Linh submits against the current revision and the proposal otherwise passes validation
    Then TripMind presents 135,000 VND for review and keeps the current revision
    And the update takes effect only after Linh reviews and explicitly resubmits the revised estimate

  @AC-011
  Scenario: Accept Applicable Evidence Warnings
    Given an otherwise valid proposal has a holiday with unverified hours and missing in-horizon forecast hours
    And the stop fits weekly hours and overlaps one available forecast hour at 60% rain probability
    When Linh reviews the estimate and submits the update
    Then TripMind accepts the new revision and shows the applicable warnings
    And another eligible member sees those warnings on a fresh read

  @AC-012
  Scenario: Preserve the Accepted Schedule Without an Active Checked Release
    Given a saved itinerary has accepted evidence and no checked release is currently active
    When an authorized member requests a preview or submits an update
    Then TripMind reports that evaluation or update is unavailable
    And the member can still read the same accepted schedule with its accepted evidence

  @AC-013
  Scenario: Recover From Competing Updates Without Overwriting the Winner
    Given Linh and An each review a valid edit based on revision 3
    When they submit their different proposals concurrently
    Then exactly one proposal becomes revision 4
    And the other editor sees a conflict, can retrieve revision 4, and retains their proposal in the open editing session
    And the other editor can manually reapply changes to revision 4 and review them before submitting again

  @AC-014
  Scenario: Recover After an Accepted Update Loses Its Response
    Given an update based on revision 3 was accepted as revision 4 but the editor did not receive the response
    When the editor recovers the latest saved state
    Then the editor sees revision 4 and its accepted content
    And a repeated submission based on revision 3 is rejected without creating another revision

  @AC-015
  Scenario: Recheck a Relevant Fact Before Committing
    Given a reviewed proposal fits the current group budget at evaluation
    When the organizer lowers the budget below the proposed total before acceptance
    Then the update is refused under the current limit
    And a fresh read retains the prior revision and derives its current budget status from the lowered limit

  @AC-016
  Scenario: Leave the Editor Without Publishing
    Given Linh has edited stops but has not submitted the proposed update
    When another group member opens the itinerary and Linh leaves the editing session
    Then the other member sees only the current accepted itinerary
    And Linh sees the same accepted itinerary on reopening it

  @AC-017
  Scenario: Validate the Submitted Schedule After a Valid Preview
    Given a preview for the current revision passed its schedule and spending checks
    When an authorized editor submits a different proposal with a stop during a known closure
    Then TripMind rejects the submitted proposal for the closure
    And a fresh read returns the same accepted itinerary and revision
```

### Coverage

| Acceptance ID | Covers                                  | Observable Outcome                                                                               |
| ------------- | --------------------------------------- | ------------------------------------------------------------------------------------------------ |
| AC-001        | BR-001, BR-002, BR-005, FR-001–FR-003   | An eligible non-creator publishes one successor, visible on fresh read.                          |
| AC-002–AC-003 | BR-001, BR-002, FR-001, FR-005          | Ineligible requests are denied, including when authority changes during editing.                 |
| AC-004–AC-005 | BR-002, BR-005, FR-001, FR-002, FR-004  | Input changes and past-date updates are refused.                                                 |
| AC-006        | BR-003–BR-005, FR-003, FR-004           | Invalid content or current constraints block acceptance and preserve stored content.             |
| AC-007–AC-009 | BR-003, BR-004, FR-002, FR-003, NFR-002 | Spending follows the original mode and participant limits, with cap confidentiality.             |
| AC-010–AC-012 | BR-003–BR-005, FR-003, FR-004           | Review changed estimates, preserve applicable warnings, and refuse unavailable checked evidence. |
| AC-013–AC-014 | BR-005, FR-003, FR-005                  | Competing or repeated submissions cannot overwrite or duplicate an accepted revision.            |
| AC-015        | BR-004, BR-005, FR-003, FR-004          | Current limits govern acceptance while saved estimates remain available.                         |
| AC-016        | BR-005, FR-002                          | A proposal stays private and the saved revision remains current until acceptance.                |
| AC-017        | BR-003–BR-005, FR-003, FR-004           | A valid preview does not authorize an invalid submission.                                        |

## References

| Artifact / Section                                                                                                                                                                                                           | Role                                                                             |
| ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------- |
| [FEAT-014 Feature Record](feature.agenix.json), [PRD at the Pinned Revision](https://github.com/phatnguyen975/tripmind/blob/e2fd6718ed51f41cda32e58a534179932442c4d0/docs/PRD.md)                                            | Approved scope, pinned UJ-05 and requirements, and NFR-04 allocation.            |
| [Current PRD Spending Rules](../../PRD.md#planning-and-spending), [FEAT-006 Business Rules](../FEAT-006/spec.md#4-business-rules)                                                                                            | Original-mode cost calculation, including explicit Agent Mode selections.        |
| [FEAT-004 Business Rules](../FEAT-004/spec.md#4-business-rules), [FEAT-003 Group Rules](../FEAT-003/spec.md#4-business-rules)                                                                                                | Shared validator, existing saved access, group eligibility and cap rules.        |
| [Domain Model: Save and Schedule Updates](../../blueprint/domain-model.md#save-and-schedule-updates), [System Design: Validated Save and Shared Updates](../../blueprint/system-design.md#validated-save-and-shared-updates) | Current authority, exact-submission validation, review and conflict behavior.    |
| [Database Design: Schedule Review and Save](../../blueprint/database-design.md#schedule-review-and-save)                                                                                                                     | Atomic successor revisions and preservation of accepted evidence and provenance. |
| [Saved Schedule Read Contract](../../contracts/paths/planning/schedule.yaml), [FEAT-004 API Notes](../FEAT-004/api-contract.md#planning-consumers)                                                                           | Existing schedule resource and extension boundary for shared updates.            |
| [Test Strategy](../../blueprint/test-strategy.md), [Global UI Design](../../blueprint/ui-design/README.md#accessibility-and-verification)                                                                                    | Deterministic checks, integrated acceptance and accessibility evidence.          |
