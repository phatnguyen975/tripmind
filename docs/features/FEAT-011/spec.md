# Spec: Scheduled Stop Reports

> **Status:** Approved  
> **Owner:** TripMind  
> **Revision:** 1  
> **Last Updated:** 2026-12-18

## 1. Context

FEAT-011 delivers the scheduled stop reporting capability of [PRD UJ-06](../../PRD.md#4-user-journeys). Authorized travelers report problematic stops on saved individual or group itineraries using standardized problem reasons and review reports in authorized lists. When a report targets a stop on an Agent Mode itinerary, TripMind links the report to the originating agent run so administrators can inspect sanitized run evidence covering tool calls, repair rounds, and blocked violations without exposing privileged logs or restricted personal data.

The [feature record](feature.agenix.json) pins [PRD FR-17](../../PRD.md#save-sharing-and-feedback) and [PRD FR-20](../../PRD.md#social-and-administrative-controls), depends on [FEAT-004](../FEAT-004/feature.agenix.json) (saved schedules and schedule read access) and [FEAT-006](../FEAT-006/feature.agenix.json) (originating agent runs and retained run evidence), and allocates [PRD NFR-04 and NFR-06](../../PRD.md#7-verification-and-operations). Shared updates under [FEAT-014](../FEAT-014/feature.agenix.json) advance a saved group schedule's revision while preserving `originating_run_id` and prior accepted stops; FEAT-011 binds each report to its exact accepted `(schedule, revision, stop)` target.

Requirement IDs are local unless qualified by an owning document. `MUST`, `MUST NOT`, and `MAY` carry the meanings adapted from [RFC 2119, Sections 1–5](https://www.rfc-editor.org/rfc/rfc2119.html#section-1) and [RFC 8174, Section 2](https://www.rfc-editor.org/rfc/rfc8174.html#section-2). A **stop report** is an immutable traveler observation about one accepted stop on a saved schedule revision. **Run evidence** is the sanitized structured execution record retained for an originating agent run.

## 2. Scope

### In Scope

- Submit an immutable stop report for an accepted stop on the current revision of an accessible saved individual or group schedule using one of four reasons: `closed`, `wrong_price`, `too_far`, or `poor_fit`.
- List paginated, filterable stop reports for active members: the member's own reports across currently accessible schedules, and reports belonging to a specific currently accessible saved schedule (including fellow group members' reports on a shared group schedule).
- List, filter, and inspect all stop reports across individual and group schedules for active administrators, including the linked `runId` and sanitized run evidence (tool calls, repair rounds, and blocked validation violations) for Agent Mode schedules.
- Preserve accepted reports and their agent run provenance across subsequent shared schedule revisions, past trip dates, inactive checked releases, and telemetry expiration.

### Out of Scope

- Reporting stops in unsaved private planning drafts, editing or deleting submitted reports, free-text report notes or attachments, and post-submission triage or resolution workflows (such as marking reports resolved or dismissed).
- Automatic modification of checked place data, place visibility, opening hours, prices, or saved schedules in response to a report.
- Member-to-member companion reports ([FEAT-015](../FEAT-015/feature.agenix.json)), promotional moderation ([FEAT-016](../FEAT-016/feature.agenix.json)), and operational dashboards, metrics, or public deployment ([FEAT-013](../FEAT-013/feature.agenix.json)).

## 3. Actors and Flow

### Actors

- **Traveler (Active Member):** An active member account with current read access to a saved schedule (the creator for an individual schedule; any currently eligible member of the schedule's group for a group schedule, regardless of whether they are in the saved participant set or whether the creator remains active). Submits stop reports on current revisions and views authorized reports without internal run evidence.
- **Administrator:** An active administrator account acting as the product operator. Lists and filters all stop reports and inspects linked sanitized agent run evidence. Cannot submit traveler stop reports.
- **Ineligible Requester:** A signed-out caller, a pending or suspended account, a business account, or an active member lacking current read access to the targeted schedule or report. Denied under the applicable access rules.

### Preconditions

- The targeted itinerary is an accepted saved schedule with at least one accepted stop on its current revision.
- The acting account is authenticated and satisfies the current role and resource authority rules in BR-001 or BR-004.

### Main Flow

1. A traveler opens an accessible saved schedule and selects a stop on its current revision to report, choosing one of `closed`, `wrong_price`, `too_far`, or `poor_fit`.
2. TripMind verifies current actor authority, confirms the submitted revision matches the schedule's current revision and contains the stop, validates the reason, and verifies no duplicate report exists for the same `(reporter, schedule, revision, stop, reason)`.
3. TripMind stores the immutable stop report with its server submission timestamp (`reportedAt`) and returns the created report projection without exposing internal run evidence.
4. Authorized travelers retrieve paginated lists of their own reports (across currently accessible schedules) or reports on an accessible schedule, ordered newest first.
5. An active administrator lists and filters stop reports across schedules and opens a report to inspect its context and, when the schedule revision has an `originating_run_id`, its linked sanitized agent run evidence (`runId`, tool calls, repair rounds, and blocked violations).

Material rejection, stale-revision, duplicate, access-revocation, and privacy paths are governed by BR-001–BR-005 and illustrated in [Section 9](#9-acceptance-criteria).

## 4. Business Rules

- **BR-001 (Submission and Schedule Authority):** Only an active member with current read access to a saved schedule MAY submit a stop report for that schedule: the creator for an individual schedule, or any currently eligible member of the group for a group schedule (including non-participants and when the original creator is suspended). Business accounts, administrators, pending or suspended accounts, and signed-out callers MUST NOT submit stop reports. Unsaved private planning drafts MUST NOT accept stop reports. Authority MUST be rechecked by the backend at submission time.  
  _(Source: [PRD FR-14, FR-17, and FR-20](../../PRD.md#save-sharing-and-feedback), [System Design: Stop Reports and Companion Matching](../../blueprint/system-design.md#stop-reports-and-companion-matching), and [FEAT-004 BR-016 and BR-019](../FEAT-004/spec.md#4-business-rules))_
- **BR-002 (Current Revision, Reason, and Availability):** A new stop report MUST target an accepted stop belonging to the schedule's current revision (`current_revision_no`) and carry exactly one supported reason: `closed`, `wrong_price`, `too_far`, or `poor_fit`, with no free-text note field. Stop reporting MUST remain available for past, ongoing, and future saved schedules and MUST NOT require an active checked release. Submissions targeting a stale revision, a nonexistent stop, or an unsupported reason MUST be rejected without writing a report. Previously accepted reports against earlier revisions MUST remain preserved after later shared updates.  
  _(Source: [PRD FR-17](../../PRD.md#save-sharing-and-feedback), [Database Design: `stop_reports`](../../blueprint/database-design.md#stop_reports), and confirmed FEAT-011 product decisions)_
- **BR-003 (Uniqueness, Immutability, and Non-Mutation):** A traveler MUST have at most one stop report for the same `(reporter, schedule, revision, stop, reason)` combination, including under concurrent duplicate requests. The same traveler MAY report the same stop and revision with a different supported reason, and different eligible group members MAY report the same stop and revision with the same reason. Once recorded, a stop report is immutable (cannot be edited, deleted, or transitioned through a triage workflow) and MUST NOT modify checked place data, place availability, or any saved schedule revision.  
  _(Source: [Domain Model: Stop Feedback](../../blueprint/domain-model.md#8-stop-feedback) and confirmed FEAT-011 product decisions)_
- **BR-004 (Authorized Report Visibility):** Every report read MUST enforce current actor eligibility, role, and schedule read authority at read time. An active member MAY list only: (a) their own reports whose schedules they currently have read access to, and (b) reports belonging to a specific saved schedule they currently have read access to (including fellow group members' reports on an accessible group schedule across its revisions). If a member loses access to a group schedule, reports on that schedule MUST be excluded from their lists and direct reads; an unknown or inaccessible schedule or report MUST be indistinguishable to an eligible member. Business accounts, suspended accounts, and signed-out callers MUST be denied report access. An active administrator MAY list and inspect all stop reports across individual and group schedules.  
  _(Source: [PRD FR-17 and FR-20](../../PRD.md#save-sharing-and-feedback), [System Design: Stop Reports and Companion Matching](../../blueprint/system-design.md#stop-reports-and-companion-matching), and confirmed FEAT-011 product decisions)_
- **BR-005 (Agent Run Provenance and Evidence Privacy):** Every stop report on a schedule revision carrying an `originating_run_id` MUST link to that originating agent run, even if the draft was manually edited before initial Save or later updated through shared editing. Reports on Manual Mode schedules carry no agent run provenance. Linked run evidence MUST be accessible only to active administrators and MUST present only sanitized durable run facts: `runId`, tool call attempts (tool name, call origin, argument validity, outcome, and timing), repair rounds, and blocked validation violations (stable rule codes and affected stop references where recorded). Linked run evidence MUST exclude raw model prompts and responses, provider credentials, privileged operational logs, personal caps, member names, and email addresses, and MUST remain readable after short-lived telemetry expires.  
  _(Source: [PRD FR-17, CON-03, NFR-06, and NFR-08](../../PRD.md#save-sharing-and-feedback), [System Design: Operational Evidence](../../blueprint/system-design.md#operational-evidence), [Database Design: `agent_run_events` and Retention](../../blueprint/database-design.md#agent_run_events), and confirmed FEAT-011 product decisions)_

## 5. Functional Requirements

- **FR-001 (Submit a Stop Report):** TripMind MUST allow an active member authorized under BR-001 to submit one immutable stop report for a stop on a saved schedule's current revision with one supported reason (`closed`, `wrong_price`, `too_far`, or `poor_fit`). TripMind MUST reject ineligible actors, unsaved drafts, inaccessible or unknown schedules and stops (indistinguishable to an eligible member), stale revisions, unsupported reasons, unexpected note fields, and duplicate `(reporter, schedule, revision, stop, reason)` submissions under BR-001–BR-003. Every rejection MUST return a documented RFC 9457 Problem Details error and leave existing reports, schedules, and checked place data unchanged.  
  _(Source: BR-001, BR-002, BR-003, and [PRD FR-17 and FR-20](../../PRD.md#save-sharing-and-feedback))_
- **FR-002 (List Authorized Traveler Reports):** TripMind MUST allow an active member to retrieve paginated stop reports ordered newest first (`reportedAt` descending with a deterministic `reportId` tie-breaker) across: (a) their own reports on currently accessible schedules, and (b) reports for a specific currently accessible saved schedule (including fellow group members' reports across revisions of an accessible group schedule). List operations MUST support filtering by `reason` (and stop within a schedule-scoped list), reject unsupported or malformed filter or pagination parameters with RFC 9457 Problem Details, exclude reports from schedules the member can no longer access, and omit internal agent run evidence and privileged logs. Each traveler report item MUST identify the report, reason, submission timestamp, schedule and revision reference, stop and place summary from the reported revision, planning mode, and (on group schedules) the reporter's display name without exposing email addresses or personal caps.  
  _(Source: BR-004, BR-005, and [PRD FR-17 and FR-20](../../PRD.md#save-sharing-and-feedback))_
- **FR-003 (List and Filter All Reports for Administrators):** TripMind MUST allow an active administrator to retrieve a paginated list of all stop reports across individual and group schedules ordered newest first (`reportedAt` descending with a deterministic `reportId` tie-breaker). The administrator list MUST support filtering by `reason`, original planning `mode`, `scheduleId`, and `runId`, and MUST reject unsupported or malformed filter or pagination parameters with RFC 9457 Problem Details. Each item MUST indicate whether agent run provenance exists (`originatingRunId` when present; absent for Manual Mode).  
  _(Source: BR-004, BR-005, and [PRD FR-17 and FR-20](../../PRD.md#save-sharing-and-feedback))_
- **FR-004 (Inspect Linked Agent Run Evidence):** TripMind MUST allow an active administrator to open a stop report's detail view and, for reports on Agent Mode schedules, inspect the linked sanitized run evidence under BR-005: `runId`, recorded tool call attempts (tool name, call origin, argument validity, outcome, and timing), repair rounds, and blocked validation violations (stable rule codes and affected stop references where recorded). For Manual Mode reports, TripMind MUST clearly indicate that no agent run provenance applies. Non-administrators (including the reporting member, fellow group members, business accounts, suspended accounts, and signed-out callers) MUST be denied access to the administrator report list and run-evidence detail view.  
  _(Source: BR-004, BR-005, and [PRD FR-17 and NFR-06](../../PRD.md#save-sharing-and-feedback))_
- **FR-005 (Preserve Reports and Provenance Across Revisions and Release States):** TripMind MUST keep accepted stop reports bound to their original `(schedule_id, revision_no, stop_id)` and preserve `originating_run_id` linkage when later shared schedule updates advance `current_revision_no` or remove or replace the reported stop, when the trip dates are in the past, or when no checked release is currently active. Submitting and reading stop reports MUST resolve stop facts from the accepted schedule revision and MUST NOT depend on an active checked release or external providers.  
  _(Source: BR-002, BR-003, BR-005, and [Database Design: `schedule_revisions` and `stop_reports`](../../blueprint/database-design.md#schedule_revisions))_

## 6. State Transitions

Not applicable. A stop report is a stateless, immutable observation record: a submission either creates one permanent report or is rejected before creation with no stored state change (BR-003, FR-001). Stop reports have no draft, review, resolution, edit, or deletion states.

## 7. Non-Functional Requirements

### NFR-001: Automated Access, Rule, and Provenance Verification

Deterministic unit, application, HTTP contract, and disposable PostgreSQL 18 integration tests MUST verify all four report reasons, rejection of invalid reasons, stale revisions, unsaved drafts, malformed filters, and malformed pagination, concurrent duplicate-submission prevention, role and group-access enforcement (including access loss), non-mutation of checked places and saved schedules, and durable linkage to sanitized agent run evidence without external model or network calls.

- **Source / Need:** FEAT-011's [PRD NFR-04 and NFR-06 allocations](feature.agenix.json) and [Test Strategy TS-02, TS-03, TS-14, and FF-01](../../blueprint/test-strategy.md#verification-matrix).
- **Assessment Basis:** Run Go application tests (`TS-14`), in-process `httptest` contract tests (`TS-03`), and Testcontainers PostgreSQL 18 integration tests (`TS-02`) using fixed fixtures and synthetic accounts. Assert exact RFC 9457 error responses, single-row commit under concurrent identical submissions, revoked-access exclusion on fresh reads, and presence of `runId`, tool calls, repair rounds, and blocked violations in administrator responses.

### NFR-002: Privacy, Run Correlation, and Cache Isolation

Every protected stop-report and run-evidence HTTP response MUST include `Cache-Control: no-store`. Structured backend logs and traces for agent stop-report inspection MUST correlate by `runId` while excluding credentials, raw model prompts and responses, personal caps, member names, email addresses, and privileged operational logs from traveler responses and telemetry. Durable PostgreSQL run evidence linked to stop reports MUST remain readable independently of telemetry retention expiry.

- **Source / Need:** [PRD NFR-06, NFR-08, and CON-03](../../PRD.md#7-verification-and-operations), [HTTP Interface Conventions: Errors and Progress](../../blueprint/conventions/interfaces.convention.md#errors-and-progress), and [Security and Operations Conventions: Telemetry and Release](../../blueprint/conventions/security.convention.md#telemetry-and-release).
- **Assessment Basis:** Inspect HTTP response headers and payloads across traveler and administrator roles in contract and integration tests (`TS-02`, `TS-03`, `TS-14`), verify `runId` correlation and absence of restricted fields in captured structured logs, and confirm run evidence reads succeed using PostgreSQL storage alone without telemetry backends.

### NFR-003: Accessible and Bilingual Web Experience

The stop-reporting action and dialog/form, traveler report lists, and administrator report list and run-evidence inspection views MUST satisfy applicable WCAG 2.2 AA and [Global UI Design](../../blueprint/ui-design/README.md#accessibility-and-verification) requirements in Vietnamese and English and in light and dark themes.

- **Source / Need:** [Global UI Design: Accessibility and Verification](../../blueprint/ui-design/README.md#accessibility-and-verification) and [Test Strategy TS-07 and TS-08](../../blueprint/test-strategy.md#browser-journeys-and-accessibility).
- **Assessment Basis:** Verify React component states with controlled API responses (`TS-07`) and Chromium automated axe plus manual keyboard and screen-reader checks (`TS-08`) across 320, 390, 768, 1024, and 1440 CSS px viewports, short viewports, touch, reduced motion, and 200% text enlargement, recording focus return, accessible names, status/error announcements, and contrast.

### NFR-004: Integrated Acceptance and Exposure Boundary

Before public exposure, the release candidate MUST demonstrate [PRD UJ-06](../../PRD.md#4-user-journeys) end-to-end through Chromium, the running Go HTTP API, and isolated PostgreSQL seeded with checked data, using separate synthetic accounts (an active member, a fellow group member, an outside member, a business account, and an administrator) across both a Manual Mode schedule and an Agent Mode schedule (including after a shared revision update). Verification MUST exercise report submission, paginated/filtered traveler and administrator lists, stale-revision, duplicate, invalid-filter, and unauthorized rejections (through the browser and Postman CLI), and administrator inspection of linked agent run evidence (`runId`, tool calls, repair rounds, and blocked violations). Unfinished stop-feedback routes, UI controls, and HTTP operations MUST remain confined to isolated development, CI, or authorized release verification until integrated checks pass and separate release authorization is obtained.

- **Source / Need:** [PRD UJ-06 and SC-05](../../PRD.md#4-user-journeys) and [Test Strategy TS-06, TS-08, and TS-15](../../blueprint/test-strategy.md#verification-matrix).
- **Assessment Basis:** Record candidate revision, environment, checked release version, browser version, Postman CLI scenario results (`TS-15`), and fresh-read assertions for each journey step (`TS-06`). Stubbed browser-to-API checks (`TS-07`) do not satisfy integrated acceptance.

## 8. Technical Constraints

- **Capability Ownership and Dependency Boundaries:** Backend stop-feedback rules and operations MUST reside in `apps/backend/internal/modules/stopfeedback` with HTTP routes in `apps/backend/internal/httpapi/stopfeedback`, reading saved-schedule and agent-run projections through consumer-owned ports bound at bootstrap rather than directly importing `planning` internals or generated SQL packages. Web screens, queries, and localization MUST reside in `apps/web/src/features/stop-feedback`.  
  _(Source: [Codebase Design: Capability Ownership and Dependency Rules](../../blueprint/codebase-design.md#capability-ownership) — DR-01, DR-02, DR-03, DR-05)_
- **Persistence and Provenance Baseline:** Stop reports MUST persist in `stop_reports` with a scoped foreign key `(schedule_id, revision_no, stop_id)` referencing `schedule_stops`, and agent run evidence MUST be read from `schedule_revisions.originating_run_id`, `agent_runs`, and `agent_run_events` through additive, backward-compatible migrations. Any uniqueness index on `stop_reports` and any additive event metadata needed to preserve historical blocked violation codes across repair rounds are finalized in `agx-spec FEAT-011 data`.  
  _(Source: [Database Design: `stop_reports` and `agent_run_events`](../../blueprint/database-design.md#stop_reports) and [Codebase Design: Shared Persistence](../../blueprint/codebase-design.md#shared-persistence) — CV-04)_
- **Contract-First HTTP Boundary:** All stop-report and administrator run-evidence HTTP operations, pagination parameters, filter rules, invalid-filter errors, `Cache-Control: no-store` headers, and RFC 9457 Problem Details MUST be defined in `docs/contracts/` under `agx-spec FEAT-011 api` before consumers depend on them.  
  _(Source: [PRD FR-20](../../PRD.md#social-and-administrative-controls) and [HTTP Interface Conventions](../../blueprint/conventions/interfaces.convention.md#contract-and-compatibility))_

## 9. Acceptance Criteria

```gherkin
Feature: Scheduled Stop Reports
  Travelers report problematic stops on saved itineraries and view authorized report lists,
  while administrators inspect all reports and trace Agent Mode reports to sanitized run evidence.

  Rule: BR-001 – Submission and Schedule Authority

    @AC-001
    Scenario: Creator Reports a Stop on a Saved Individual Schedule
      Given Linh is an active member who saved an individual Manual Mode itinerary at revision 1
      And revision 1 includes stop "S1" at "Dinh Độc Lập"
      When Linh submits a stop report for stop "S1" at revision 1 with reason "closed"
      Then TripMind records an immutable stop report for Linh with reason "closed" and a server timestamp
      And Linh sees the report in her report list without internal agent run evidence

    @AC-002
    Scenario: Non-Participant Group Member Reports a Stop on a Shared Group Schedule
      Given An saved a group itinerary at revision 1 and An's account is later suspended
      And Linh is a currently eligible member of that group outside the saved participant set
      And revision 1 includes stop "S2" at "Chợ Bến Thành"
      When Linh submits a stop report for stop "S2" at revision 1 with reason "wrong_price"
      Then TripMind accepts the stop report
      And another eligible member of the same group sees Linh's report when listing reports for that schedule

    @AC-003
    Scenario Outline: Deny Stop Report Submission Outside Authority
      Given a saved schedule exists at revision 1 with stop "S1"
      And Linh also has an unsaved private planning draft containing a stop
      When <Requester> attempts to submit a stop report for <Target>
      Then TripMind rejects the request with <Outcome>
      And no new stop report is recorded

      Examples:
        | Requester                           | Target                        | Outcome                                           |
        | a signed-out requester              | stop "S1" at revision 1       | a sign-in requirement                             |
        | a suspended member of the group     | stop "S1" at revision 1       | an account access denial                          |
        | a business account                  | stop "S1" at revision 1       | an account access denial                          |
        | an administrator                    | stop "S1" at revision 1       | an account access denial                          |
        | an active member from another group | stop "S1" at revision 1       | the same outcome as for an unknown schedule       |
        | Linh as the draft creator           | the stop in her unsaved draft | a rejection because unsaved drafts are ineligible |

  Rule: BR-002 – Current Revision, Reason, and Availability

    @AC-004
    Scenario Outline: Accept Every Supported Reason Including Past Schedules Without an Active Release
      Given Linh owns a saved schedule at revision 1 whose trip date is in the past
      And no checked place release is currently active
      And revision 1 includes stop "S1" at "Bảo tàng Chứng tích Chiến tranh"
      When Linh submits a stop report for stop "S1" at revision 1 with reason "<Reason>"
      Then TripMind accepts the report with reason "<Reason>" using the accepted revision's stop facts

      Examples:
        | Reason      |
        | closed      |
        | wrong_price |
        | too_far     |
        | poor_fit    |

    @AC-005
    Scenario Outline: Reject Unsupported Reasons, Free-Text Notes, and Nonexistent Stops
      Given Linh has read access to a saved schedule at revision 1 containing stop "S1"
      When Linh submits a stop report with <Invalid Input>
      Then TripMind rejects the request with an RFC 9457 validation error
      And no stop report is recorded

      Examples:
        | Invalid Input                                           |
        | unsupported reason "crowded" for stop "S1"              |
        | reason "closed" plus an unsupported free-text note      |
        | reason "closed" for a stop ID not present in revision 1 |

    @AC-006
    Scenario: Reject a Report Against a Stale Revision While Preserving Prior Reports
      Given a saved group itinerary was reported at revision 1 on stop "S1" with reason "closed"
      And a group member later updated the itinerary to revision 2 replacing stop "S1" with stop "S2"
      When Linh submits a new report targeting stop "S1" at stale revision 1
      Then TripMind rejects the submission with a stale-revision conflict and writes no new report
      And the earlier revision 1 report remains intact in the schedule's report list
      And after loading revision 2, Linh can submit a valid report for stop "S2" at revision 2

  Rule: BR-003 – Uniqueness, Immutability, and Non-Mutation

    @AC-007
    Scenario: Prevent Duplicate Reports for the Same Stop, Revision, and Reason Including Concurrent Retries
      Given Linh and Minh are eligible members of a group with a saved schedule at revision 1 containing stop "S1"
      When Linh submits two concurrent stop reports for stop "S1" at revision 1 with reason "too_far"
      Then exactly one report is recorded for Linh with reason "too_far" and the duplicate attempt is rejected
      And Linh can still submit a separate report for stop "S1" at revision 1 with reason "poor_fit"
      And Minh can still submit a report for stop "S1" at revision 1 with reason "too_far"

    @AC-008
    Scenario: Preserve Checked Place Data and Saved Schedule Content After Reporting
      Given Linh owns a saved schedule at revision 1 with stop "S1" at "Phố đi bộ Nguyễn Huệ"
      When Linh submits a stop report for stop "S1" at revision 1 with reason "wrong_price"
      Then the checked place's listed price, opening hours, and availability remain unchanged
      And a fresh read of the saved schedule returns the same revision 1 stops and accepted spending

  Rule: BR-004 – Authorized Report Visibility

    @AC-009
    Scenario: List Paginated Traveler Reports Newest First and Filter by Reason
      Given Linh submitted reports R1, R2, and R3 in chronological order on accessible schedules
      And R2 has reason "too_far" while R1 and R3 have reason "closed"
      When Linh lists her reports with page size 2 and then filters by reason "too_far"
      Then the paginated list returns R3 then R2 on page 1 and R1 on page 2
      And the filtered list returns only R2 without internal agent run evidence

    @AC-010
    Scenario Outline: Reject Unsupported Filters or Malformed Pagination on Report Lists
      Given an authorized caller requests <List Scope>
      When the request supplies <Invalid Query>
      Then TripMind rejects the request with an RFC 9457 invalid-filter error

      Examples:
        | List Scope               | Invalid Query                                         |
        | the traveler report list | unsupported reason "expensive"                        |
        | a schedule report list   | a malformed pagination cursor or non-positive limit   |
        | the administrator list   | unsupported planning mode "hybrid" or malformed runId |

    @AC-011
    Scenario: Exclude Group Schedule Reports After Access Loss and Deny Business Accounts
      Given Linh submitted a report on a saved group schedule while she was an eligible member
      When Linh is no longer an eligible member of that group
      Then that group schedule's reports no longer appear in Linh's report list
      And Linh's direct request for that group schedule's reports returns the same outcome as an unknown schedule
      And a business account requesting any stop-report list is denied

  Rule: BR-005 – Agent Run Provenance and Evidence Privacy

    @AC-012
    Scenario: Administrator Filters Reports and Inspects Linked Agent Run Evidence
      Given an Agent Mode group schedule originated from run "RUN-42" with recorded tool calls, 1 repair round, and a blocked rain violation
      And the schedule was manually edited before Save and later updated to revision 2 through shared editing
      And Linh submitted a stop report on revision 2 with reason "too_far"
      When an active administrator filters all reports by mode "agent" and run "RUN-42" and opens Linh's report
      Then TripMind returns the report linked to "RUN-42" with sanitized run evidence containing tool call attempts (tool name, origin, argument validity, outcome, and timing), repair round count, and blocked violation codes
      And the response excludes raw model prompts, credentials, member email addresses, and personal caps
      And the same run evidence remains readable after short-lived telemetry expires

    @AC-013
    Scenario: Administrator Inspects a Manual Mode Report Without Agent Provenance
      Given a Manual Mode schedule at revision 1 has accepted stop report "RM-1"
      When an active administrator opens report "RM-1"
      Then TripMind returns the report details and indicates that no agent run provenance applies

    @AC-014
    Scenario Outline: Deny Non-Administrators Access to Administrator Reports and Run Evidence
      Given an Agent Mode schedule has stop report "RA-1" submitted by Linh and linked to run "RUN-42"
      When <Requester> requests the administrator report list or the run-evidence detail view for "RA-1"
      Then TripMind rejects the request with <Outcome>

      Examples:
        | Requester                            | Outcome                  |
        | a signed-out requester               | a sign-in requirement    |
        | Linh as the reporting active member  | an account access denial |
        | another eligible member of the group | an account access denial |
        | a business account                   | an account access denial |
        | a suspended administrator            | an account access denial |
```

### Coverage

| Acceptance ID | Covers                                 | Observable Outcome                                                                                                            |
| ------------- | -------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------- |
| AC-001        | BR-001, BR-003, BR-005, FR-001, FR-002 | Creator submits an immutable report on an individual schedule and sees it without run evidence.                               |
| AC-002        | BR-001, BR-004, FR-001, FR-002         | Eligible non-participant group member submits a report visible to fellow group members even after creator suspension.         |
| AC-003        | BR-001, FR-001                         | Ineligible roles, outside members, and unsaved draft targets are rejected without writing reports.                            |
| AC-004        | BR-002, FR-001, FR-005                 | All four supported reasons succeed on past schedules and without an active checked release.                                   |
| AC-005        | BR-002, FR-001                         | Unsupported reasons, free-text notes, and unknown stops fail with RFC 9457 validation errors.                                 |
| AC-006        | BR-002, FR-001, FR-005                 | Stale-revision submission is rejected, prior-revision reports persist, and reloading the current revision enables reporting.  |
| AC-007        | BR-003, FR-001                         | Concurrent duplicate `(reporter, schedule, revision, stop, reason)` yields one report; distinct reasons or reporters succeed. |
| AC-008        | BR-003, FR-001                         | Submitting a report never alters checked place facts or saved schedule revisions.                                             |
| AC-009        | BR-004, BR-005, FR-002                 | Traveler report lists paginate newest first, filter by reason, and omit internal run evidence.                                |
| AC-010        | BR-004, FR-002, FR-003                 | Unsupported filters and malformed pagination fail with RFC 9457 errors on traveler and administrator lists.                   |
| AC-011        | BR-004, FR-002                         | Losing group access removes group reports from member lists and direct reads; business accounts are denied.                   |
| AC-012        | BR-004, BR-005, FR-003, FR-004, FR-005 | Administrator filters by mode/run and inspects durable sanitized run evidence preserved across edits and telemetry expiry.    |
| AC-013        | BR-005, FR-004                         | Manual Mode reports display clearly with no linked agent run provenance.                                                      |
| AC-014        | BR-004, BR-005, FR-003, FR-004         | Non-administrators and suspended or signed-out callers are denied administrator list and run-evidence access.                 |

## 10. References

| Artifact / Section                                                                                                                                                               | Role                                                                                                                       |
| -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------- |
| [FEAT-011 Feature Record](feature.agenix.json)                                                                                                                                   | Approved feature scope, dependencies (`FEAT-004`, `FEAT-006`), pinned PRD targets, and `NFR-04`/`NFR-06` allocations.      |
| [PRD: User Journeys, Functional Requirements, and Verification](../../PRD.md#4-user-journeys)                                                                                    | Product obligations for `UJ-06`, `FR-17`, `FR-20`, `CON-03`, `NFR-04`, `NFR-06`, `NFR-08`, and `SC-05`.                    |
| [Domain Model: Stop Feedback](../../blueprint/domain-model.md#8-stop-feedback)                                                                                                   | Authoritative stop-report language, run provenance rule, and non-mutation of checked place data.                           |
| [System Design: Stop Reports and Operational Evidence](../../blueprint/system-design.md#stop-reports-and-companion-matching)                                                     | Authorization boundary, operator run-evidence access, `runId` correlation, and `FF-01` verification check.                 |
| [Database Design: `stop_reports`, `schedule_revisions`, and `agent_run_events`](../../blueprint/database-design.md#stop_reports)                                                 | Scoped `(schedule_id, revision_no, stop_id)` reference, `originating_run_id`, durable sanitized run events, and retention. |
| [Codebase Design: Capability Ownership and Dependency Rules](../../blueprint/codebase-design.md#capability-ownership)                                                            | `stopfeedback` backend module, `stop-feedback` web feature, and cross-module port boundaries.                              |
| [FEAT-004 Spec](../FEAT-004/spec.md#4-business-rules), [FEAT-006 Spec](../FEAT-006/spec.md#4-business-rules), and [FEAT-014 Spec](../FEAT-014/spec.md#business-rules)            | Upstream saved-schedule access, originating agent run provenance, and multi-revision shared editing rules.                 |
| [HTTP Interface Conventions](../../blueprint/conventions/interfaces.convention.md) and [Security and Operations Conventions](../../blueprint/conventions/security.convention.md) | Pagination, invalid-filter RFC 9457 errors, `Cache-Control: no-store`, redaction, and correlation rules.                   |
| [Test Strategy](../../blueprint/test-strategy.md#verification-matrix) and [Global UI Design](../../blueprint/ui-design/README.md#accessibility-and-verification)                 | Verification boundaries (`TS-02`, `TS-03`, `TS-06`–`TS-08`, `TS-14`, `TS-15`) and WCAG 2.2 AA bilingual/theme checks.      |
