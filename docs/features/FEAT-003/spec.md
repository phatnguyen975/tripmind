# Spec: Travel Groups and Spending Limits

> **Status:** Approved  
> **Owner:** TripMind  
> **Revision:** 1  
> **Last Updated:** 2026-12-06

## 1. Context

FEAT-003 establishes travel groups for TripMind. The [feature record](feature.agenix.json) pins PRD requirements FR-04, FR-05, FR-12 and FR-20, the user journeys, and the feature's NFR-04 allocation. This feature delivers the membership and limit parts of UJ-02: members join a group by invitation link, the organizer sets the group budget, and each member manages only their own optional personal cap. The [Travel Groups domain](../../blueprint/domain-model.md#6-travel-groups) owns membership, invitations, group budgets and personal caps.

Travel Groups supplies membership, the eligible participant set with its all-members default, and the current limits to Itinerary Planning. Itinerary Planning records a trip's participant selection, applies the limits to spending, and shows a saved schedule as over budget when a later limit change makes it exceed a limit. The [FEAT-004 feature record](../FEAT-004/feature.agenix.json) owns those planning outcomes, including the over-budget clause of PRD FR-04.

The PRD's "group planner" who sets the group budget is the **organizer** in this specification: the member who created the group. Account eligibility, sessions and roles come from [FEAT-001](../FEAT-001/spec.md). An **eligible member** is a group member whose TripMind account is a currently active Member account.

MUST and MUST NOT indicate mandatory behavior, and MAY indicates permitted behavior. FR, BR, NFR and AC identifiers below are local to FEAT-003. References to PRD requirement IDs are qualified explicitly.

## 2. Scope

### In Scope

- Creating a group, renaming it, and listing and viewing the groups the requester belongs to.
- Issuing, viewing the status of, revoking and replacing the group's invitation link, previewing a link and joining through it.
- Setting and changing the group budget, and setting, changing and clearing one's own personal cap.
- Showing each member their own cap and the group's effective cap without attributing other members' caps.
- Supplying the eligible participant set, with all eligible members selected by default, and the current group limits to Itinerary Planning.
- Enforcing group access, organizer authority and self-only cap control at the backend.

### Out of Scope

- Recording a trip's participant selection, requiring at least one participant, calculating spending against the limits, and showing saved schedules as over budget. Itinerary Planning owns these outcomes, and [FEAT-004](../FEAT-004/feature.agenix.json) delivers them.
- Leaving a group, removing a member, transferring the organizer role and deleting a group. Membership in FEAT-003 lasts for the life of the group.
- Shared schedule access and editing ([FEAT-004](../FEAT-004/feature.agenix.json), [FEAT-014](../FEAT-014/feature.agenix.json)) and the shared daily group Agent Mode allowance ([FEAT-008](../FEAT-008/feature.agenix.json)). Those features use group identity and membership supplied here.
- Account suspension and reactivation workflows ([FEAT-010](../FEAT-010/feature.agenix.json)). This feature honors the resulting account eligibility.
- Delivering invitation links by email or other channels. The organizer shares the link themselves.

## 3. Actors and Flow

### Actors

- **Organizer:** The active member who created the group. Renames the group, sets the group budget and manages the invitation link. Also a member with their own optional cap.
- **Member:** An active member who belongs to the group. Views the group, its limits and eligible participants, and manages only their own personal cap.
- **Invitee:** An active member who holds an invitation link and is not yet in the group.
- **Ineligible requester:** A signed-out visitor, a pending or suspended account, a business account, an administrator or a member outside the group. Receives no group authority.

### Preconditions

- Every group operation requires a valid TripMind session for an account eligible under BR-001.
- Joining requires a live invitation link for the group. Organizer operations require the organizer's current eligibility.

### Main Flow

1. Linh creates a group and becomes its organizer and only member.
2. Linh sets the group budget and issues an invitation link, then shares it outside TripMind.
3. Minh opens the link, reviews the group preview and explicitly joins. TripMind adds him as a member.
4. Minh optionally sets his personal cap. Each member sees their own cap and the group's effective cap.
5. A member viewing the group sees the eligible participants, all selected by default, and the current group budget for use in group planning.

Section 9 covers invalid input, organizer-only and self-only denials, link expiry, revocation and replacement, group capacity, repeated and concurrent joins, cap privacy and ineligible accounts.

## 4. Business Rules

- **BR-001 (Group eligibility):** Only an account that FEAT-001 currently treats as an active `Member` MAY create a group, join a group or use group operations. Signed-out visitors, pending and suspended accounts, business accounts and administrators MUST be denied. Role or membership assertions supplied by the caller MUST NOT confer authority.
  _(Source — PRD FR-04 and FR-20, Domain Model under Accounts and Access and Travel Groups, and FEAT-001 BR-006.)_
- **BR-002 (Organizer authority):** The member who creates a group MUST become its organizer. Only the organizer MAY rename the group, set or change the group budget, and issue, view or revoke the invitation link. The organizer role cannot be transferred in FEAT-003. While the organizer is not an eligible member, no one can perform these operations, and the group keeps its current name, budget and link.
  _(Source — Database Design under Groups and Membership and stakeholder decision on leaving and removal.)_
- **BR-003 (Group name):** A group name MUST contain 1–60 characters after leading and trailing whitespace is removed. TripMind stores the trimmed name. Names need not be unique.
  _(Source — stakeholder group-name decision.)_
- **BR-004 (Invitation link):** A group MUST have at most one live invitation link. The organizer chooses an expiry of 1, 7 or 30 days from issuance, defaulting to 7 days. Issuing a link MUST revoke any previously live link for that group. A live link MAY be used by any number of eligible members until it expires or is revoked. A link becomes unusable at its expiry instant. A live link MUST NOT be usable while the organizer is not an eligible member. It becomes usable again if the organizer regains eligibility before the link expires. TripMind MUST present the usable link only in the response that issues it.
  _(Source — Database Design under Group Invitations, stakeholder link and organizer-eligibility decisions, and the stored token digest.)_
- **BR-005 (Membership):** Joining requires an explicit join submission by an eligible invitee with a live link. A member already in the group who submits a join MUST keep the existing membership and cap. A group MUST have at most 20 members, including the organizer. Membership lasts for the life of the group.
  _(Source — Database Design under Groups and Membership, and stakeholder group-size and leaving decisions.)_
- **BR-006 (Limit values):** A group budget and a personal cap MUST each be a whole number of VND from 1,000 to 1,000,000,000 inclusive. A new group has no group budget. Once set, the group budget can be changed but MUST NOT be cleared. A personal cap is optional and MAY exceed the group budget.
  _(Source — PRD FR-04 and FR-12, and stakeholder value-range and budget-clearing decisions.)_
- **BR-007 (Self-only caps):** Only the member who owns a personal cap MAY set, change or clear it. The organizer, other members and administrators MUST NOT change another member's cap.
  _(Source — PRD FR-04 and FR-22, and Database Design under Group Memberships.)_
- **BR-008 (Cap confidentiality):** A member MUST see their own cap. Other members' caps MUST be visible only as the group's effective cap: the lowest cap set among the group's eligible members, without identifying who set it. When no eligible member has set a cap, TripMind MUST indicate that no cap is set. The effective cap can disclose a member's cap by inference, for example when only one member has set a cap. The stakeholder accepted this consequence of applying the lowest cap to every participant under PRD FR-12.
  _(Source — Database Design under Retention and Recovery and stakeholder cap-visibility decision.)_
- **BR-009 (Eligible participants):** The eligible participant set for a group MUST contain exactly its eligible members. Its default selection MUST include every eligible member. A member who is not eligible MUST remain a member and be shown as unavailable for trips without stating the reason. That member regains eligibility when their account becomes active again.
  _(Source — PRD FR-05, Domain Model under Travel Groups, and Database Design under Schedule Participants.)_
- **BR-010 (Group access):** Only an eligible member of a group MAY read that group's details, members, limits and eligible participants. Requests for a group by a non-member MUST NOT reveal whether the group exists or any of its details.
  _(Source — PRD FR-20 and Domain Model under Travel Groups.)_

## 5. Functional Requirements

- **FR-001 (Create a group):** The backend MUST let an eligible requester create a group with a name satisfying BR-003. The group and the organizer's membership MUST be created together. The new group has no group budget, no invitation link and no cap for the organizer. A rejected request MUST create no group. _(Source — BR-001, BR-002, BR-003 and Database Design under Travel Groups.)_
- **FR-002 (Rename a group):** The backend MUST let the organizer replace the group name with one satisfying BR-003. A rejected rename MUST preserve the current name. _(Source — BR-002 and BR-003.)_
- **FR-003 (List and view groups):** TripMind MUST let a member list the groups they belong to, with pagination. A group view MUST show the name, whether the requester is the organizer, the members' display names with the organizer identified, the member count, the group budget or its absence, the requester's own cap and the effective cap under BR-008. _(Source — BR-008, BR-010 and PRD FR-20.)_
- **FR-004 (Issue an invitation link):** The backend MUST let the organizer issue an invitation link with an expiry choice under BR-004. The response MUST return the usable link and its expiry instant. Any previously live link MUST stop working when the new link is issued. _(Source — BR-002 and BR-004.)_
- **FR-005 (View and revoke the link):** The backend MUST let the organizer see whether the group has a live link and, if so, its expiry instant, without returning the usable link again. The organizer MUST be able to revoke the live link, after which the group has no live link. _(Source — BR-002 and BR-004.)_
- **FR-006 (Preview an invitation):** TripMind MUST let an eligible requester holding a live link see the group name and member count before joining. Viewing a preview MUST NOT change membership. For an expired, revoked, replaced or unknown link, or a link that BR-004 suspends because the organizer is ineligible, TripMind MUST report that the link cannot be used and reveal no group details. _(Source — BR-004, BR-010 and Database Design under Groups and Membership.)_
- **FR-007 (Join a group):** The backend MUST add an eligible invitee to the group when they submit a join with a live link and the group has fewer than 20 members. It MUST reject the join with an identifiable reason when the link is unusable, the requester is ineligible or the group is full. A repeated join by a current member MUST return that membership unchanged. _(Source — BR-001, BR-004 and BR-005.)_
- **FR-008 (Set the group budget):** The backend MUST let the organizer set or change the group budget to a value satisfying BR-006. It MUST reject an attempt to clear a set budget or to use an invalid value, preserving the current budget. _(Source — BR-002 and BR-006.)_
- **FR-009 (Manage one's own cap):** The backend MUST let a member set, change or clear their own personal cap with a value satisfying BR-006. It MUST reject an invalid value and any attempt to change another member's cap, preserving the existing cap. _(Source — BR-006 and BR-007.)_
- **FR-010 (Supply eligible participants and limits):** TripMind MUST let a member obtain the group's eligible participant set with the default selection under BR-009, together with the current group budget, the requester's own cap and the effective cap under BR-008. Itinerary Planning MUST be able to read the current group budget and each eligible member's personal cap through the Travel Groups module so it can apply PRD FR-12 to the participants selected for a trip. Those individual caps MUST NOT appear in member responses. _(Source — BR-008, BR-009, PRD FR-05 and FR-12, and System Design under Backend Component View.)_
- **FR-011 (Enforce access at the backend):** Direct group requests MUST enforce BR-001, BR-002, BR-007 and BR-010, including requests that supply another group's or member's identifier. API errors MUST follow RFC 9457 and the HTTP Interface Conventions. The group list MUST define pagination and invalid pagination or filter errors. _(Source — PRD FR-20 and HTTP Interface Conventions.)_
- **FR-012 (Apply concurrent changes consistently):** TripMind MUST apply concurrent joins, link issues and revocations, renames, budget changes and cap changes for the same group one at a time. Concurrent joins MUST NOT exceed 20 members. Concurrent link issues MUST leave exactly one live link. Each accepted change MUST be visible to later reads. _(Source — BR-004, BR-005 and Database Design under Groups and Membership.)_

## 6. State Transitions

### Invitation link

A link is `Live` from issuance until its expiry instant or revocation. `Expired` and `Revoked` are terminal. A link replaced by a newer issue is `Revoked`.

| From State         | Event                 | Guard                                                | Outcome                   | Observable Effect                                                                                                         |
| ------------------ | --------------------- | ---------------------------------------------------- | ------------------------- | ------------------------------------------------------------------------------------------------------------------------- |
| None               | Organizer issues link | Expiry choice is 1, 7 or 30 days                     | Accepted → Live           | The organizer receives the link and its expiry instant.                                                                   |
| Live               | Organizer issues link | Expiry choice is 1, 7 or 30 days                     | Accepted → Revoked        | The prior link stops working and the new link becomes the group's live link.                                              |
| None or Live       | Issue link            | Requester is not the organizer or expiry is invalid  | Rejected → Existing state | No link is issued and any live link keeps working.                                                                        |
| Live               | Organizer revokes     | Unconditional                                        | Accepted → Revoked        | The link stops working and the group has no live link.                                                                    |
| Live               | Expiry instant passes | Clock is at or beyond the expiry instant             | Invalid → Expired         | The link can no longer be previewed or used to join.                                                                      |
| Live               | Invitee joins         | BR-001 and BR-005 hold and the organizer is eligible | Accepted → Live           | The invitee becomes a member. The link remains usable by others.                                                          |
| Expired or Revoked | Preview or join       | Link is unusable                                     | Rejected → Existing state | The requester sees that the link cannot be used. No group details are revealed.                                           |
| Live               | Preview or join       | Organizer is not an eligible member                  | Rejected → Live           | The requester sees that the link cannot be used. The link works again if the organizer regains eligibility before expiry. |

### Membership

| From State | Event       | Guard                                                       | Outcome               | Observable Effect                                             |
| ---------- | ----------- | ----------------------------------------------------------- | --------------------- | ------------------------------------------------------------- |
| Not member | Create      | Requester is eligible and the name is valid                 | Accepted → Organizer  | The group exists with the requester as its only member.       |
| Not member | Submit join | Live link, eligible requester and fewer than 20 members     | Accepted → Member     | The requester joins with no personal cap.                     |
| Not member | Submit join | Link unusable, requester ineligible or group has 20 members | Rejected → Not member | The rejection identifies the reason. Membership is unchanged. |
| Member     | Submit join | Live link and requester is already a member                 | Accepted → Member     | The existing membership and cap are returned unchanged.       |

No event removes a membership in FEAT-003. Concurrent joins are applied one at a time under FR-012, so a full group rejects later joins.

### Group budget and personal cap

| From State | Event                       | Guard                                                                 | Outcome                   | Observable Effect                                     |
| ---------- | --------------------------- | --------------------------------------------------------------------- | ------------------------- | ----------------------------------------------------- |
| Unset      | Organizer sets budget       | Value satisfies BR-006                                                | Accepted → Set            | Members see the group budget.                         |
| Set        | Organizer changes budget    | Value satisfies BR-006                                                | Accepted → Set            | Members see the new group budget.                     |
| Set        | Organizer clears budget     | Unconditional                                                         | Rejected → Set            | The current budget is preserved.                      |
| Unset      | Owner sets cap              | Value satisfies BR-006                                                | Accepted → Set            | The owner sees the cap. The effective cap updates.    |
| Set        | Owner changes or clears cap | Value satisfies BR-006, or clear request                              | Accepted → Set or Unset   | The owner sees the result. The effective cap updates. |
| Any        | Change budget or cap        | Requester lacks authority under BR-002 or BR-007, or value is invalid | Rejected → Existing state | The current value is preserved.                       |

## 7. Non-Functional Requirements

### NFR-001: Automated membership and limit verification

Unit and contract suites MUST run without external network calls and cover group creation, organizer-only operations, link issue, expiry, revocation, replacement and reuse, membership capacity and idempotent joins, participant defaults and eligibility, self-only cap changes, cap confidentiality and limit value bounds. Contract checks MUST verify documented authorization, RFC 9457 responses, pagination and invalid pagination or filter errors.

- **Source/Need** — PRD NFR-04, FEAT-003 quality allocation, and Test Strategy TS-02, TS-03 and TS-09.
- **Assessment Basis** — Use a controlled clock for link expiry and isolated PostgreSQL contention cases for concurrent joins, link issues and cap changes. Verify direct HTTP outcomes and the resulting persistent state.

### NFR-002: Cap and link confidentiality

Group responses MUST NOT include another member's personal cap or identify which member holds the effective cap. Responses after issuance, logs and traces MUST NOT contain usable invitation links. Shared caches MUST exclude protected group responses.

- **Source/Need** — BR-004, BR-008, Database Design under Retention and Recovery, Security and Operations Conventions, and System Design under Access and Caching.
- **Assessment Basis** — Inspect representative member, organizer and denied responses, cache directives and telemetry using synthetic identities and caps. Confirm that later link status reads and logs carry no usable link.

### NFR-003: Real-boundary acceptance before exposure

Before public exposure, the release candidate MUST demonstrate the group journeys in this spec through its browser and HTTP API with PostgreSQL and synthetic accounts. These journeys include creating a group, issuing, sharing and joining through a link across separate member sessions, setting the budget and caps, and seeing eligible participants. Before release authorization, keep unfinished behavior confined to isolated development, CI or authorized release verification environments.

- **Source/Need** — Test Strategy TS-06 and TS-08, System Design FF-01, and PRD SC-05.
- **Assessment Basis** — Record the tested revision, environment and journey outcomes. Exercise direct API denials for non-members, non-organizers and cap changes on another member alongside the browser journeys. Run applicable form accessibility and layout checks under TS-08.

## 8. Technical Constraints

- **Group persistence** — Use the approved `travel_groups`, `group_memberships` and `group_invitations` boundaries. Create the group and organizer membership in one transaction, store only the invitation token digest, and serialize membership, link revocation, group budget, cap updates and schedule acceptance on the same group row. _(Source — Database Design under Groups and Membership.)_
- **Planning consumers** — Expose membership, eligibility and current limits to Itinerary Planning through the Travel Groups module's narrow operations. Itinerary Planning reads them at decision time rather than copying them. _(Source — System Design under Backend Component View and Validated Save and Shared Updates.)_
- **Invitation abuse safeguards** — Apply independent rate limits to invitation preview and join attempts, with thresholds set in operational configuration under the Security and Operations Conventions. _(Source — System Design under Capacity, Recovery and Release.)_
- **Consumer contract** — Document HTTP operations with their access, inputs, outputs, state-change semantics and applicable errors in the project's OpenAPI contract before any consumer relies on them. _(Source — PRD FR-20 and HTTP Interface Conventions.)_

## 9. Acceptance Criteria

```gherkin
Feature: Travel Groups and Spending Limits

  Background:
    Given Linh, Minh, An and Bao are active members

  @AC-001
  Scenario: Create a group as its organizer
    When Linh creates a group named "  Saigon Weekend  "
    Then the group "Saigon Weekend" exists with Linh as its organizer and only member
    And the group has no group budget, no live invitation link and no cap for Linh

  Rule: BR-003 Group name

    @AC-002
    Scenario Outline: Reject an invalid group name
      Given Linh organizes a group named "Saigon Weekend"
      When Linh <operation> with the name <name>
      Then the request is rejected as an invalid group name
      And <result>

      Examples:
        | operation         | name                | result                                    |
        | creates a group   | "   "               | no group is created                       |
        | creates a group   | a 61-character name | no group is created                       |
        | renames her group | ""                  | the group is still named "Saigon Weekend" |
        | renames her group | a 61-character name | the group is still named "Saigon Weekend" |

    @AC-003
    Scenario Outline: Accept group names at the length bounds
      Given Linh organizes a group named "Saigon Weekend"
      When Linh renames her group to <name>
      Then members see the group named <stored>

      Examples:
        | name                | stored                     |
        | "  Q "              | "Q"                        |
        | a 60-character name | the same 60-character name |

  Rule: BR-002 Organizer authority

    @AC-004
    Scenario Outline: Deny organizer operations to other members
      Given Linh organizes a group with a group budget of 4,000,000 VND
      And Minh is a member of that group
      When Minh attempts to <operation>
      Then the backend denies the request with problem details
      And the group's name, budget and invitation link are unchanged

      Examples:
        | operation                                |
        | rename the group                         |
        | change the group budget to 5,000,000 VND |
        | issue an invitation link                 |
        | view the invitation link status          |
        | revoke the invitation link               |

  Rule: BR-001 Group eligibility

    @AC-005
    Scenario Outline: Deny group creation to ineligible requesters
      Given a requester who is <requester>
      When the requester attempts to create a group named "Trip"
      Then the backend denies the request
      And no group is created

      Examples:
        | requester          |
        | signed out         |
        | a pending member   |
        | a suspended member |
        | a business account |
        | an administrator   |

  Rule: BR-004 Invitation link

    @AC-006
    Scenario: Issue a link with the default expiry
      Given Linh organizes a group with no live invitation link
      When Linh issues an invitation link without choosing an expiry
      Then Linh receives a usable link that expires 7 days after issuance

    @AC-007
    Scenario Outline: Accept only the allowed expiry choices
      Given Linh organizes a group
      When Linh issues an invitation link expiring after <days> days
      Then <result>

      Examples:
        | days | result                                        |
        | 1    | the link expires 1 day after issuance         |
        | 30   | the link expires 30 days after issuance       |
        | 2    | the request is rejected and no link is issued |

    @AC-008
    Scenario: Issuing a new link replaces the live link
      Given Linh's group has a live invitation link L1
      When Linh issues a new invitation link L2
      Then An cannot use L1 to preview or join the group
      And An can join the group with L2

    @AC-009
    Scenario: Revoke the live link
      Given Linh's group has a live invitation link
      When Linh revokes the link
      Then Minh cannot use the link to preview or join the group
      And Linh sees that the group has no live invitation link

    @AC-010
    Scenario: A link stops working at its expiry instant
      Given Linh issued a 1-day invitation link at 2026-12-06T09:00:00+07:00
      When Minh submits a join at 2026-12-07T09:00:00+07:00
      Then the join is rejected because the link cannot be used
      And Minh is not a member of the group

    @AC-011
    Scenario: The usable link is shown only when issued
      Given Linh issued a 7-day invitation link
      When Linh later views the invitation link status
      Then she sees that a live link exists and its expiry instant
      And the response does not contain the usable link

    @AC-012
    Scenario: Several members join with the same link
      Given Linh's group has a live invitation link
      When Minh and then An submit a join with that link
      Then both are members of the group
      And the link remains live

  Rule: BR-005 Membership

    @AC-013
    Scenario: Preview before explicitly joining
      Given Linh's group "Saigon Weekend" has 3 members and a live invitation link
      When Minh opens the link
      Then he sees the group name "Saigon Weekend" and 3 members
      And Minh is not yet a member of the group
      When Minh submits a join
      Then Minh is a member of the group with no personal cap

    @AC-014
    Scenario: A repeated join keeps the existing membership
      Given Minh is a member of Linh's group with a personal cap of 800,000 VND
      When Minh submits a join with the group's live link again
      Then Minh remains a single member of the group
      And Minh's personal cap is still 800,000 VND

    @AC-015
    Scenario Outline: An unusable link reveals no group details
      Given Minh holds <link>
      When Minh opens the link or submits a join
      Then TripMind reports that the link cannot be used
      And no group name, member count or member is shown
      And Minh is not a member of the group

      Examples:
        | link                            |
        | a revoked link                  |
        | a link replaced by a newer link |
        | an expired link                 |
        | a link that was never issued    |

    @AC-016
    Scenario Outline: Deny joining to ineligible requesters
      Given Linh's group has a live invitation link
      And a requester who is <requester> holds the link
      When the requester submits a join
      Then the backend denies the join
      And the group's membership is unchanged

      Examples:
        | requester          |
        | signed out         |
        | a suspended member |
        | a business account |
        | an administrator   |

    @AC-017
    Scenario: Reject a join when the group is full
      Given Linh's group has 20 members and a live invitation link
      When Bao submits a join with the link
      Then the join is rejected because the group is full
      And the group still has 20 members

    @AC-018
    Scenario: Concurrent joins do not exceed the group capacity
      Given Linh's group has 19 members and a live invitation link
      When An and Bao submit joins at the same time
      Then exactly one of them becomes a member
      And the other join is rejected because the group is full

  Rule: BR-006 Limit values

    @AC-019
    Scenario: The organizer sets and changes the group budget
      Given Linh's group has no group budget and Minh is a member
      When Linh sets the group budget to 4,000,000 VND
      And Linh changes the group budget to 3,500,000 VND
      Then Minh sees a group budget of 3,500,000 VND

    @AC-020
    Scenario Outline: Reject limit values outside the allowed range
      Given Linh's group has a group budget of 4,000,000 VND
      And Minh's personal cap is 800,000 VND
      When <actor> sets the <limit> to <value>
      Then the request is rejected as an invalid amount
      And the <limit> is unchanged

      Examples:
        | actor | limit        | value         |
        | Linh  | group budget | 999           |
        | Linh  | group budget | 1,000,000,001 |
        | Linh  | group budget | 0             |
        | Minh  | personal cap | -5,000        |
        | Minh  | personal cap | 1,500.5       |
        | Minh  | personal cap | 1,000,000,001 |

    @AC-021
    Scenario Outline: Accept limit values at the range bounds
      Given Linh organizes a group and Minh is a member
      When <actor> sets the <limit> to <value>
      Then <actor> sees the <limit> as <value>

      Examples:
        | actor | limit        | value         |
        | Linh  | group budget | 1,000         |
        | Linh  | group budget | 1,000,000,000 |
        | Minh  | personal cap | 1,000         |
        | Minh  | personal cap | 1,000,000,000 |

    @AC-022
    Scenario: A set group budget cannot be cleared
      Given Linh's group has a group budget of 4,000,000 VND
      When Linh attempts to clear the group budget
      Then the request is rejected
      And the group budget is still 4,000,000 VND

  Rule: BR-007 Self-only caps

    @AC-023
    Scenario: A member sets, changes and clears their own cap
      Given Minh is a member of Linh's group with no personal cap
      When Minh sets his personal cap to 900,000 VND
      And Minh changes his personal cap to 700,000 VND
      Then Minh sees his personal cap as 700,000 VND
      When Minh clears his personal cap
      Then Minh sees that he has no personal cap

    @AC-024
    Scenario: A personal cap may exceed the group budget
      Given Linh's group has a group budget of 2,000,000 VND
      When Minh sets his personal cap to 3,000,000 VND
      Then Minh sees his personal cap as 3,000,000 VND

    @AC-025
    Scenario Outline: Nobody else can change a member's cap
      Given Minh is a member of Linh's group with a personal cap of 800,000 VND
      When <requester> attempts to set Minh's personal cap to 2,000,000 VND
      Then the backend denies the request
      And Minh's personal cap is still 800,000 VND

      Examples:
        | requester             |
        | Linh as the organizer |
        | An as another member  |
        | an administrator      |

  Rule: BR-008 Cap confidentiality

    @AC-026
    Scenario: Members see their own cap and an unattributed effective cap
      Given Linh, Minh and An are members of Linh's group
      And Minh's personal cap is 800,000 VND and An's is 600,000 VND
      And Linh has no personal cap
      When Linh views the group
      Then Linh sees that she has no personal cap
      And Linh sees an effective cap of 600,000 VND without the member who set it
      And no group response to Linh contains Minh's or An's personal cap

    @AC-027
    Scenario Outline: The effective cap uses eligible members only
      Given Linh, Minh and An are members of Linh's group
      And <caps>
      When Linh views the group
      Then Linh sees <effective>

      Examples:
        | caps                                                                 | effective                       |
        | no member has set a personal cap                                     | that no cap is set              |
        | Minh's cap is 500,000 VND, An's is 900,000 VND and Minh is suspended | an effective cap of 900,000 VND |

  Rule: BR-009 Eligible participants

    @AC-028
    Scenario: All eligible members are selected by default
      Given Linh, Minh and An are members of Linh's group with a group budget of 3,000,000 VND
      When Minh obtains the group's eligible participants
      Then the eligible participants are Linh, Minh and An
      And all three are selected by default
      And the group budget is 3,000,000 VND
      And Minh sees his own cap and the effective cap, without other members' caps

    @AC-029
    Scenario: A suspended member is unavailable until reactivated
      Given Linh, Minh and An are members of Linh's group
      And An's account is suspended
      When Linh obtains the group's eligible participants
      Then the eligible participants are Linh and Minh, both selected by default
      And An is listed as a member who is unavailable for trips, without a reason
      When An's account is reactivated
      Then the eligible participants include An again, selected by default

  Rule: BR-010 Group access

    @AC-030
    Scenario Outline: Deny group data to requesters outside the group
      Given Linh's group exists and Bao is not a member
      When <requester> requests the group's <resource> by its identifier
      Then the backend denies the request with problem details
      And the response does not reveal whether the group exists or any of its details

      Examples:
        | requester             | resource               |
        | Bao                   | details                |
        | Bao                   | eligible participants  |
        | Bao                   | invitation link status |
        | Minh after suspension | details                |

    @AC-031
    Scenario: List only one's own groups with pagination
      Given Minh belongs to 3 groups and Bao belongs to a different group
      When Minh lists his groups with a page size of 2
      Then the first page contains 2 of Minh's groups and a way to request the next page
      And the next page contains Minh's remaining group
      And no page contains Bao's group

    @AC-032
    Scenario: Reject invalid group list pagination
      When Minh lists his groups with a page size of 0
      Then the request is rejected with problem details identifying the invalid parameter

  @AC-033
  Scenario: Concurrent link issues leave one live link
    Given Linh's group has no live invitation link
    When Linh submits two link issues at the same time
    Then exactly one of the issued links is live
    And the other issued link cannot be used to preview or join

  @AC-034
  Scenario: Concurrent cap changes by different members are all kept
    Given Minh and An are members of Linh's group with no personal caps
    When Minh sets his cap to 700,000 VND while An sets hers to 900,000 VND
    Then Minh sees his cap as 700,000 VND
    And An sees her cap as 900,000 VND
    And members see an effective cap of 700,000 VND

  @AC-035
  Scenario: A link is unusable while the organizer is suspended
    Given Linh's group has a live 30-day invitation link
    And Linh's account is suspended
    When Minh opens the link or submits a join
    Then TripMind reports that the link cannot be used
    And Minh is not a member of the group
    When Linh's account is reactivated before the link expires
    And Minh submits a join with the link
    Then Minh is a member of the group
```

### Coverage

| Acceptance ID          | Covers                                                         | Observable Outcome                                                                                                     |
| ---------------------- | -------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------- |
| AC-001                 | BR-002, FR-001, Membership: Not member → Organizer             | A created group has its creator as organizer and only member, with no budget, link or cap.                             |
| AC-002, AC-003         | BR-003, FR-001, FR-002                                         | Invalid names are rejected without change, and trimmed names at the bounds are accepted.                               |
| AC-004                 | BR-002, FR-002, FR-004, FR-005, FR-008, FR-011                 | Non-organizers cannot rename, change the budget or manage the link.                                                    |
| AC-005, AC-016         | BR-001, FR-001, FR-007, FR-011, Membership rejection row       | Ineligible requesters cannot create or join a group.                                                                   |
| AC-006, AC-007         | BR-004, FR-004, Link: None → Live and rejected issue row       | Links default to 7 days, accept 1 or 30 days, and reject other expiries.                                               |
| AC-008, AC-009, AC-033 | BR-004, FR-004, FR-005, FR-012, Link: Live → Revoked rows      | Replacement and revocation make prior links unusable and leave at most one live link.                                  |
| AC-010                 | BR-004, FR-007, Link: Live → Expired                           | A link is unusable at its expiry instant.                                                                              |
| AC-011                 | BR-004, FR-005, NFR-002                                        | Status reads show expiry but never the usable link.                                                                    |
| AC-012, AC-013         | BR-004, BR-005, FR-006, FR-007, Membership: join accepted      | Preview changes nothing, explicit join adds the member, and the link stays reusable.                                   |
| AC-014                 | BR-005, FR-007, Membership: Member → Member                    | A repeated join keeps the membership and cap.                                                                          |
| AC-015                 | BR-004, BR-010, FR-006, FR-007, Link: unusable row             | Unusable links reveal no group details and add no member.                                                              |
| AC-035                 | BR-002, BR-004, FR-006, FR-007, Link: organizer-ineligible row | A link cannot be used while the organizer is suspended and works again after reactivation before expiry.               |
| AC-017, AC-018         | BR-005, FR-007, FR-012                                         | Groups never exceed 20 members, including under concurrent joins.                                                      |
| AC-019–AC-022          | BR-006, FR-008, FR-009, Budget and cap rows                    | Budgets and caps accept values in range, reject other values, and a set budget cannot be cleared.                      |
| AC-023–AC-025, AC-034  | BR-006, BR-007, FR-009, FR-012, Cap rows                       | Members fully control only their own caps, including under concurrent changes.                                         |
| AC-026, AC-027         | BR-008, FR-003, NFR-002                                        | Members see their own cap and an unattributed effective cap from eligible members only.                                |
| AC-028, AC-029         | BR-008, BR-009, FR-010                                         | Eligible participants default to all eligible members with the current limits, and ineligible members are unavailable. |
| AC-030–AC-032          | BR-010, FR-003, FR-011                                         | Non-members get no group data, and the paginated group list shows only the requester's groups.                         |

## 10. References

| Artifact / Section                                                                                                                                                                                                                                                                     | Role                                                                                          |
| -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------- |
| [FEAT-003 feature record](feature.agenix.json) and [PRD Accounts and Discovery](../../PRD.md#accounts-and-discovery)                                                                                                                                                                   | Scope, pinned source revisions, FR-04 and the NFR-04 allocation.                              |
| [PRD Planning and Spending](../../PRD.md#planning-and-spending), [Social and Administrative Controls](../../PRD.md#social-and-administrative-controls) and [User Journeys](../../PRD.md#4-user-journeys)                                                                               | FR-05, FR-12, FR-20, FR-22 and UJ-02.                                                         |
| [PRD Verification and Operations](../../PRD.md#7-verification-and-operations) and [Success Criteria](../../PRD.md#8-success-criteria)                                                                                                                                                  | NFR-04 automated verification and SC-05 journey acceptance.                                   |
| [Domain Model Travel Groups](../../blueprint/domain-model.md#6-travel-groups) and [Context Relationships](../../blueprint/domain-model.md#context-relationships)                                                                                                                       | Membership, limits and the boundary with Itinerary Planning.                                  |
| [System Design Backend Component View](../../blueprint/system-design.md#backend-component-view), [Validated Save and Shared Updates](../../blueprint/system-design.md#validated-save-and-shared-updates) and [Access and Caching](../../blueprint/system-design.md#access-and-caching) | Travel Groups responsibilities, consumers of current limits, and protected response handling. |
| [System Design Capacity, Recovery and Release](../../blueprint/system-design.md#capacity-recovery-and-release)                                                                                                                                                                         | Independent safeguards for invitation attempts.                                               |
| [Database Design Groups and Membership](../../blueprint/database-design.md#groups-and-membership)                                                                                                                                                                                      | Organizer, membership, invitation link and serialization rules.                               |
| [FEAT-001 specification](../FEAT-001/spec.md)                                                                                                                                                                                                                                          | Account eligibility, roles and sessions used by every group operation.                        |
| [HTTP Interface Conventions](../../blueprint/conventions/interfaces.convention.md#rules) and [Security and Operations Conventions](../../blueprint/conventions/security.convention.md#rules)                                                                                           | API semantics, authorization, caching and sensitive-data handling.                            |
| [Test Strategy](../../blueprint/test-strategy.md)                                                                                                                                                                                                                                      | Isolated checks, browser journeys and real-boundary evidence.                                 |
