# Spec: Saved Places, Check-ins and Reviews

> **Status:** Approved  
> **Owner:** TripMind  
> **Revision:** 1  
> **Last Updated:** 2026-12-07

## 1. Context

FEAT-005 lets members keep a personal record of places: a want-to-go list, check-ins, a map of visited places and a 1–5 star rating after a check-in. It also supplies a member's visit history to Itinerary Planning. The [feature record](feature.agenix.json) pins PRD FR-03, the visit-history input of FR-06, FR-20, user journey UJ-01 and the feature's NFR-04 allocation. The [Place Discovery and Activity domain](../../blueprint/domain-model.md#5-place-discovery-and-activity) owns review eligibility and personal place activity. [Database Design](../../blueprint/database-design.md#personal-place-activity) owns the stored saved-place, check-in and rating model.

This feature builds on two completed features. [FEAT-001](../FEAT-001/spec.md) supplies member identity, sessions and account eligibility. [FEAT-002](../FEAT-002/spec.md) supplies checked place facts from the active release. FEAT-002 BR-005 keeps discovery public and free of account data. FEAT-005 therefore serves a member's own activity through separate member-only reads that the web application combines with discovery views. It does not change discovery responses.

In this feature, a **review** is a whole-star rating from 1 to 5. It has no text or photos. A **visit** is one recorded check-in. A place is **visited** by a member once that member has at least one check-in there.

The following decisions were confirmed by the stakeholder on 2026-12-07:

- Ratings are private to the member.
- Check-ins cannot be deleted, and ratings can be changed but not removed.
- A member can record at most one check-in per place per calendar day in Ho Chi Minh City time.
- Checking in does not change the want-to-go list.

MUST, MUST NOT, SHOULD and MAY follow the PRD glossary. FR, BR, NFR and AC identifiers below are local to FEAT-005. PRD and other feature identifiers are qualified explicitly.

## 2. Scope

### In Scope

- Saving a place in the active release to the member's want-to-go list, removing it and listing the list.
- Self-declared check-ins at places in the active release, limited to one per place per local calendar day.
- A list and map of the member's visited places, with visit count, latest visit and the member's current rating.
- Rating a place from 1 to 5 stars after checking in there, and changing that rating.
- The member's own activity for one place, shown alongside FEAT-002 place details.
- Personal lists that keep places retired from the active release.
- Supplying visit history to Itinerary Planning for authorized run participants.
- Use in Vietnamese and English.

### Out of Scope

- Location verification of check-ins, backdated check-ins, and deleting or editing check-ins. PRD Section 3 excludes real-time location.
- Removing a rating, written reviews, review photos, and public or aggregate ratings.
- Showing personal activity inside FEAT-002 search, filter-value or details responses, which stay public under FEAT-002 BR-005.
- The `get_profile` tool contract, interest profiles, candidate scoring and run authorization. [FEAT-006](../FEAT-006/feature.agenix.json) owns the tool and scoring, and [FEAT-001](../FEAT-001/spec.md) owns interest tags.
- Administrator inspection of a member's activity ([FEAT-010](../FEAT-010/feature.agenix.json)), and sharing lists with groups or other members.
- Importing, activating or retiring checked releases. Existing operator tooling owns these.

## 3. Actors and Flow

### Actors

- **Member:** An active account with the member role, signed in through FEAT-001. Maintains their own want-to-go list, check-ins and ratings, and sees only their own activity.
- **Signed-out traveler:** Uses FEAT-002 discovery. Is asked to sign in before any FEAT-005 action.
- **Itinerary Planning:** The backend planning context ([FEAT-006](../FEAT-006/feature.agenix.json)). Requests the visit history of the participants of a run it is authorized to serve.
- **Media service and base map tile service:** Serve place images and OpenStreetMap tiles for lists and the visited map.

### Preconditions

- A checked release is active. The `hcm-r1` release contains 150 places.
- The member is signed in with a valid session for an active member account.

### Main Flow

1. The member opens a place's details in discovery. TripMind shows the FEAT-002 details together with the member's own activity for that place.
2. The member saves the place. It appears at the top of their want-to-go list.
3. At the place, the member checks in. TripMind records the visit at the server's current time, and the place appears on the member's visited map.
4. The member rates the place from 1 to 5 stars. The rating appears with the place in their visited list and map.
5. The member later opens the want-to-go list or the visited map, removes places from the want-to-go list or changes a rating.
6. When the member plans with the agent, Itinerary Planning obtains the visited place IDs of each run participant.

Section 9 covers repeated check-ins, rating without a check-in, invalid input, unknown and retired places, unavailable releases, and denied access.

## 4. Business Rules

- **BR-001 (Own activity only):** Only an active account with the member role MAY save places, check in, rate, or read want-to-go and visit activity. A member's want-to-go list, check-ins and rating MUST be readable and changeable only by that member, except for the visit history supplied under BR-007. Signed-out requests, pending or suspended accounts, business accounts and administrators MUST be denied. An account identifier, role or owner supplied by the caller MUST NOT grant authority.
  _(Source: PRD FR-03 and FR-20, FEAT-001 BR-006, and the stakeholder rating-visibility decision on 2026-12-07.)_
- **BR-002 (Active-release actions):** A member MAY save, check in at or rate only a place that is in the active checked release when the request is served. While a release is active, a place outside it is treated as not found for these actions. When no release is active, these actions are unavailable under FR-011. Removing a want-to-go entry and reading personal lists are allowed for any place, with or without an active release, and use the facts defined in BR-006.
  _(Source: FEAT-002 BR-001, and Database Design under `place_check_ins`.)_
- **BR-003 (Check-in recording):** A check-in is self-declared and has no location check. TripMind records it at the server's current time. Client-supplied times are ignored. A member MUST have at most one check-in per place per calendar day in Ho Chi Minh City time (`Asia/Ho_Chi_Minh`). A repeated check-in on the same day, including concurrent requests, MUST return the existing check-in and MUST NOT add a visit. Check-ins cannot be edited or deleted.
  _(Source: PRD FR-03 and Section 3, and stakeholder check-in decisions on 2026-12-07.)_
- **BR-004 (Rating eligibility and value):** A member MAY rate a place only after recording at least one check-in at that place. A rating is a whole number of stars from 1 to 5. Each member has at most one current rating per place. Rating again replaces the value and its rating time. A rating cannot be removed. Ratings are private to the member. They MUST NOT appear to other users, in discovery or as an aggregate.
  _(Source: PRD FR-03, Domain Model under Personal activity, Database Design under `place_reviews`, and stakeholder decisions on 2026-12-07.)_
- **BR-005 (Want-to-go list):** A place appears at most once in a member's want-to-go list. Saving a place that is already saved MUST keep its original saved time. Removing a place that is not saved MUST leave the list unchanged and MUST NOT be reported as an error. The list is independent of check-ins and ratings. Checking in or rating MUST NOT add a place to the list or remove it.
  _(Source: PRD FR-03, Database Design under `saved_places`, and the stakeholder want-to-go decision on 2026-12-07.)_
- **BR-006 (Retired places in personal lists):** A want-to-go entry, check-in or rating for a place that is not in the active release MUST be kept. Lists MUST show such a place with its latest published facts and mark it as unavailable for new saves, check-ins and ratings. This also applies to every listed place while no release is active. The place's existing visits and rating stay visible.
  _(Source: Database Design under `place_check_ins` Visited map rule.)_
- **BR-007 (Visit history for planning):** A member's visit history is the set of distinct place IDs where that member has at least one check-in. TripMind MUST supply it only to Itinerary Planning, and only for the participants of a run that Itinerary Planning is authorized to serve. The history MUST NOT include check-in times, visit counts, ratings or want-to-go entries. No member-facing operation MAY return another member's visit history.
  _(Source: PRD FR-06, FR-20 and CON-03, and Domain Model under Context Relationships.)_
- **BR-008 (Separation from public discovery):** FEAT-002 search, filter-value and details responses MUST stay unchanged by FEAT-005 data and by any supplied session. The member's activity for a place MUST be provided by a separate member-only read.
  _(Source: FEAT-002 BR-005.)_

## 5. Functional Requirements

- **FR-001 (Save a place):** The backend MUST let a member save a place to their want-to-go list under BR-002 and BR-005. The response MUST identify the saved place and its saved time. _(Source: PRD FR-03, BR-002, BR-005.)_
- **FR-002 (Remove a saved place):** The backend MUST let a member remove a place from their want-to-go list under BR-005. After removal, the place MUST NOT appear in the list. _(Source: PRD FR-03, BR-005.)_
- **FR-003 (List the want-to-go list):** The backend MUST return the member's want-to-go list in pages. The order is most recently saved first, then by place ID. Each entry MUST include the place ID, display name, type, district, the first approved image or an indication that the default image applies, the saved time and whether the place is still available under BR-006. An empty list MUST return an empty result, not an error. _(Source: PRD FR-03 and FR-20, Database Design under Initial Access Paths.)_
- **FR-004 (Check in):** The backend MUST let a member check in at a place under BR-002 and BR-003. The response MUST include the check-in time, whether a new visit was recorded or an existing one returned, and the member's visit count at that place. _(Source: PRD FR-03, BR-003.)_
- **FR-005 (List visited places and show the map):** The backend MUST return the member's visited places in pages, one entry per place. The order is most recent check-in first, then by place ID. Each entry MUST include the place ID, display name, map location, whether that location is approximate, visit count, latest check-in time, current rating if any, and availability under BR-006. The browser MUST show every visited place on a map with OpenStreetMap attribution, and the same places as a text list. An empty history MUST return an empty result. _(Source: PRD FR-03 and FR-20, FEAT-002 BR-008.)_
- **FR-006 (Rate a place):** The backend MUST accept a rating under BR-002 and BR-004. The response MUST include the current stars and rating time. A rating without a prior check-in MUST be rejected with a problem stating that a check-in is required, and any existing rating MUST stay unchanged. _(Source: PRD FR-03, BR-004.)_
- **FR-007 (Show own activity for a place):** For a signed-in member viewing a place's details, TripMind MUST show the member's own activity for that place:
  - whether the place is saved;
  - the visit count and latest check-in time;
  - whether the member has already checked in that day;
  - the current rating;
  - whether the member can rate the place.

  The browser MUST enable rating only when the member has checked in, and MUST otherwise explain that a check-in is required. _(Source: PRD UJ-01, BR-004, BR-008.)_

- **FR-008 (Supply visit history to planning):** TripMind MUST provide Itinerary Planning with the visit history of each requested run participant under BR-007. A participant without check-ins has an empty history. _(Source: PRD FR-06, BR-007.)_
- **FR-009 (Reject invalid input):** The backend MUST reject a rating that is missing, not a whole number, or outside 1 to 5, and it MUST reject invalid pagination input. Each rejection MUST be an RFC 9457 problem that identifies the invalid parameter and MUST leave stored activity unchanged. _(Source: PRD FR-20, HTTP Interface Conventions.)_
- **FR-010 (Unknown place):** A save, check-in or rating request for a place ID that is not in the active release MUST return a not-found problem and MUST leave stored activity unchanged. _(Source: BR-002, FEAT-002 FR-006.)_
- **FR-011 (Unavailable release):** When no checked release is active, save, check-in and rating requests MUST return a service-unavailable problem, distinct from not found, and MUST leave stored activity unchanged. The browser MUST explain that these actions are temporarily unavailable and offer a retry. Personal list reads, place activity reads and want-to-go removal remain available under BR-002. _(Source: BR-002, FEAT-002 FR-007.)_
- **FR-012 (Enforce access):** The backend MUST enforce BR-001 for every direct request, including requests that supply another account's identifier. A missing, invalid or expired session MUST be rejected as unauthenticated. A pending or suspended account MUST be denied as FEAT-001 defines. An active business or administrator account MUST be rejected as forbidden. Rejections MUST use RFC 9457 and leave stored activity unchanged. _(Source: PRD FR-15 and FR-20, FEAT-001 BR-006.)_
- **FR-013 (Prompt signed-out travelers):** When a signed-out traveler chooses to save, check in or rate from place details, the browser MUST offer sign-in, and the traveler's discovery view MUST remain usable. Where the traveler lands after sign-in is left to the UI step. _(Source: PRD UJ-01, BR-008.)_
- **FR-014 (Localize personal views):** TripMind MUST present personal lists, the visited map and place activity in Vietnamese and English. Display names follow FEAT-002 FR-008. Times are shown in Ho Chi Minh City time. _(Source: FEAT-002 FR-008, Global UI Design under Theme and Localization.)_

## 6. State Transitions

The states below apply to one member and one place. Check-ins have no state. Each check-in is an immutable record governed by BR-003.

### Want-to-go entry

| From State | Event  | Guard                              | Outcome             | Observable Effect                                    |
| ---------- | ------ | ---------------------------------- | ------------------- | ---------------------------------------------------- |
| Not saved  | Save   | Place is in the active release     | Accepted: Saved     | Entry appears first in the list with its saved time. |
| Not saved  | Save   | Place is not in the active release | Rejected: Not saved | Not-found problem (FR-010).                          |
| Saved      | Save   | Unconditional                      | Accepted: Saved     | Same entry and original saved time (BR-005).         |
| Saved      | Remove | Unconditional                      | Accepted: Not saved | Entry no longer listed.                              |
| Not saved  | Remove | Unconditional                      | Accepted: Not saved | List unchanged, no error (BR-005).                   |

### Rating

| From State | Event | Guard                                                                      | Outcome             | Observable Effect                            |
| ---------- | ----- | -------------------------------------------------------------------------- | ------------------- | -------------------------------------------- |
| Unrated    | Rate  | Place is in the active release, member has a check-in, and stars are valid | Accepted: Rated     | Current stars and rating time are returned.  |
| Unrated    | Rate  | Member has no check-in at the place                                        | Rejected: Unrated   | Check-in-required problem (FR-006).          |
| Rated      | Rate  | Place is in the active release and stars are valid                         | Accepted: Rated     | Stars and rating time are replaced (BR-004). |
| Any        | Rate  | Place is not in the active release                                         | Rejected: unchanged | Not-found problem (FR-010).                  |
| Any        | Rate  | Stars are invalid                                                          | Rejected: unchanged | Invalid-parameter problem (FR-009).          |

Access rejections under FR-012 and unavailability under FR-011 apply before these guards and leave the state unchanged. Rating guards are then evaluated in this order: place in the active release, valid stars, existing check-in. The first failed guard determines the rejection. There is no event to remove a rating or a check-in. Concurrent saves of the same place produce one entry. Concurrent ratings leave exactly one of the submitted values as the current rating.

## 7. Non-Functional Requirements

### NFR-001: Automated activity verification

Automated suites MUST cover the FEAT-005 NFR-04 allocation:

- saving, repeated saving, removal and list order;
- check-ins, including the same-day limit at the local midnight boundary, concurrent same-day check-ins, and ignored client times;
- rating eligibility, rejected before a check-in and accepted after one, re-rating and every invalid-rating case in FR-009;
- denial for signed-out, pending, suspended, business and administrator accounts, and for requests naming another member;
- the visit history returned to Itinerary Planning, its participant scope and its excluded fields;
- retired places in lists, not-found and unavailable-release problems, and pagination.

Unit and contract suites MUST run without external network calls.

- **Source/Need:** PRD NFR-04 and the FEAT-005 quality allocation, Test Strategy TS-02, TS-03, TS-07, TS-09, TS-13 and TS-15.
- **Assessment Basis:** Run persistence tests against disposable PostgreSQL 18, with a release imported from `hcm-r1` and a controlled fixture release for retired places. Run in-process HTTP contract tests for documented successes and RFC 9457 rejections. Run concurrency cases with a controlled clock. Validate the OpenAPI definition. Run component tests with controlled API responses for empty, error, retry and rating-disabled states.

### NFR-002: Accessible, localized personal views

Save, check-in and rating controls, the want-to-go list and the visited map MUST meet the applicable WCAG 2.2 AA criteria and the Global UI Design checks in Vietnamese and English and in both themes. The star rating MUST be operable by keyboard and announce the selected value. The visited map MUST have the equivalent text list required by FR-005.

- **Source/Need:** Test Strategy TS-08 and [Global UI Design](../../blueprint/ui-design/README.md#accessibility-and-verification).
- **Assessment Basis:** Run automated Chromium and axe checks at the widths, zoom and preferences listed in the Test Strategy. Check keyboard and screen-reader use manually for saving, checking in, rating and moving between the map and its list.

### NFR-003: Confidentiality of personal activity

Responses containing a member's activity MUST be excluded from shared caches. PRD NFR-08 applies unchanged to logs and traces of FEAT-005 operations.

- **Source/Need:** PRD NFR-08, FR-20, HTTP Interface Conventions under Errors and Progress, and BR-001.
- **Assessment Basis:** Inspect response cache headers in contract tests. Inspect retained logs and traces from the TS-03 suite for personal fields.

### NFR-004: Real-boundary acceptance before exposure

Before public exposure, the release candidate MUST demonstrate the member part of UJ-01 through the browser and HTTP API: save, check in, view the visited map, rate after a check-in, and be refused a rating before one. It MUST use PostgreSQL seeded with `hcm-r1` through the Planning Data Importer, real member sessions from FEAT-001, and real OpenStreetMap tiles in an authorized isolated environment. Component tests may use controlled API responses, but they do not count as real-boundary evidence.

The visit-history handoff to Itinerary Planning is a planned integration. FEAT-005 verifies it at the module boundary with contract-level tests. End-to-end evidence through the `get_profile` tool belongs to FEAT-006 acceptance and has not been demonstrated yet. Before release authorization, unfinished behavior MUST stay confined to isolated development, CI or authorized release verification environments.

- **Source/Need:** Test Strategy TS-06 and TS-10, PRD SC-05 review eligibility.
- **Assessment Basis:** Record the deployed revision, environment, checked release version and journey outcomes. Note which handoffs used real services: API, PostgreSQL, sessions and tiles. Exercise the same operations directly over HTTP with Postman CLI (TS-15).

## 8. Technical Constraints

- **Ownership and persistence:** Implement the operations in the backend `places` capability using `saved_places`, `place_check_ins` and `place_reviews`, with references to the stable place identity. _(Source: Codebase Design under capability ownership, and Database Design under Personal Place Activity.)_
- **Same-day check-in limit:** The current Database Design does not enforce one check-in per member, place and local day. The data step MUST assess how to enforce BR-003 under concurrent requests and record the result in `data-impact.md`. _(Source: BR-003, Data Conventions.)_
- **Planning handoff:** Expose visit history to Itinerary Planning only through a narrow backend operation, not as a member-facing HTTP endpoint. _(Source: System Design, which says modules own their writes and expose narrow operations to peers.)_
- **Consumer contract:** Before consumers rely on them, document the save, remove, list, check-in, visited-places, rating and place-activity operations in OpenAPI. Include member-only access, pagination, the check-in result, cache behavior and RFC 9457 errors. _(Source: PRD FR-20 and HTTP Interface Conventions.)_
- **Maps:** Render the visited map with React Leaflet on the configurable OpenStreetMap tile endpoint, following FEAT-002. _(Source: Technology Stack and FEAT-002 Technical Constraints.)_

## 9. Acceptance Criteria

Examples use the `hcm-r1` release unless a scenario states a fixture. Times are local Ho Chi Minh City times. Lan and Minh are active members.

```gherkin
Feature: Saved Places, Check-ins and Reviews
  Members keep a want-to-go list, record visits, see visited places on a map and rate places they have visited.

  @AC-001
  Scenario: Save a place and see it in the want-to-go list
    Given Lan has saved place "p079" at 2026-12-08 09:00
    When Lan saves place "p002" at 2026-12-08 10:00
    Then Lan's want-to-go list shows "p002" first and "p079" second
    And each entry shows its display name, type, district, image and saved time

  @AC-002
  Scenario: Remove a place from the want-to-go list
    Given Lan has saved places "p002" and "p079"
    When Lan removes "p002"
    Then Lan's want-to-go list contains only "p079"

  @AC-003
  Scenario: Check in and see the place on the visited map
    Given Lan has no check-ins
    When Lan checks in at place "p079" at 2026-12-08 11:00
    Then the response reports a new visit at 2026-12-08 11:00 and a visit count of 1
    And Lan's visited map shows "p079" with OpenStreetMap attribution
    And the visited list shows "p079" with 1 visit and latest check-in 2026-12-08 11:00

  @AC-004
  Scenario: Rate a place after checking in
    Given Lan checked in at place "p079" on 2026-12-08
    When Lan rates "p079" with 4 stars
    Then the response shows 4 stars and the rating time
    And Lan's activity on the "p079" details shows 4 stars
    And Lan's visited list shows "p079" with 4 stars

  @AC-005
  Scenario: Show the member's own activity on place details
    Given Lan saved place "p002" and checked in there on 2026-12-06 and 2026-12-08
    When Lan opens the details of "p002" on 2026-12-08
    Then the details show that "p002" is saved
    And they show 2 visits with the latest on 2026-12-08
    And they show that Lan has already checked in today
    And the rating control is enabled

  @AC-006
  Scenario Outline: Reject invalid input
    Given Lan checked in at place "p079"
    When Lan sends <input>
    Then the request is rejected with a problem identifying "<parameter>"
    And Lan's stored activity is unchanged

    Examples:
      | input                                 | parameter    |
      | a rating of 0 stars for "p079"        | stars        |
      | a rating of 6 stars for "p079"        | stars        |
      | a rating of 3.5 stars for "p079"      | stars        |
      | a rating for "p079" without stars     | stars        |
      | a want-to-go list request with page size 0 | page size |
      | a visited list request with a malformed continuation | continuation |

  @AC-007
  Scenario: Refuse new activity but keep personal lists when no release is active
    Given Lan has saved place "p079"
    And no checked release is active
    When Lan tries to check in at "p079"
    Then the request is rejected with a service-unavailable problem
    And the browser explains that check-ins are temporarily unavailable and offers a retry
    And Lan's want-to-go list still shows "p079" with its latest published facts

  @AC-008
  Scenario: Ask a signed-out traveler to sign in before saving
    Given the traveler is not signed in
    And the traveler is viewing the details of place "p002"
    When the traveler chooses to save "p002"
    Then the browser offers sign-in
    And the details of "p002" remain usable without signing in

  @AC-009
  Scenario: Show a Vietnamese name in English when no English name exists
    Given Lan has saved place "p109", which has no English name in "hcm-r1"
    When Lan views the want-to-go list in English
    Then "p109" is shown as "Bún riêu Gánh Bến Thành - Lê Thánh Tôn"

  @AC-010
  Scenario: Return empty personal lists for a new member
    Given Minh has no saved places and no check-ins
    When Minh opens the want-to-go list and the visited map
    Then both show an empty state
    And no error is reported

  Rule: BR-001 Own activity only

    @AC-011
    Scenario Outline: Deny personal activity to accounts that are not active members
      Given the request comes from <requester>
      When it attempts to save place "p002"
      Then the request is <rejection>
      And no want-to-go entry is created

      Examples:
        | requester | rejection |
        | a traveler without a session | rejected as unauthenticated |
        | an expired session | rejected as unauthenticated |
        | a prior session of a suspended member | denied as FEAT-001 defines for suspended accounts |
        | a session of a business account | rejected as forbidden |
        | a session of an administrator | rejected as forbidden |

    @AC-012
    Scenario: Refuse access to another member's activity
      Given Minh has saved place "p079", checked in there and rated it 2 stars
      When Lan requests Minh's want-to-go list, visited places or rating by supplying Minh's account identifier
      And Lan tries to rate "p079" on Minh's behalf by supplying Minh's account identifier
      Then no response contains Minh's saved places, check-ins or rating
      And Minh's activity is unchanged

  Rule: BR-002 Active-release actions

    @AC-013
    Scenario Outline: Treat places outside the active release as not found
      Given "hcm-r1" is the active checked release
      And fixture place "p151" exists in release "hcm-r2" only
      When Lan tries to <action> place "<place>"
      Then the request is rejected with a not-found problem
      And Lan's stored activity is unchanged

      Examples:
        | action      | place |
        | save        | p999  |
        | check in at | p999  |
        | rate        | p999  |
        | save        | p151  |
        | check in at | p151  |

  Rule: BR-003 Check-in recording

    @AC-014
    Scenario: Return the existing check-in for a repeat on the same day
      Given Lan checked in at place "p079" at 2026-12-08 09:00
      When Lan checks in at "p079" again at 2026-12-08 18:00
      Then the response returns the existing check-in at 2026-12-08 09:00
      And the response reports that no new visit was recorded
      And Lan's visit count at "p079" stays 1

    @AC-015
    Scenario: Record a new visit after local midnight
      Given Lan checked in at place "p079" at 2026-12-08 23:50
      When Lan checks in at "p079" at 2026-12-09 00:05
      Then a new visit is recorded at 2026-12-09 00:05
      And Lan's visit count at "p079" is 2

    @AC-016
    Scenario: Record one visit for concurrent same-day check-ins
      Given Lan has no check-in at place "p002" on 2026-12-08
      When two check-in requests from Lan for "p002" arrive at the same time on 2026-12-08
      Then both responses return the same check-in
      And Lan's visit count at "p002" is 1

    @AC-017
    Scenario: Ignore a client-supplied check-in time
      Given the server time is 2026-12-08 14:00
      When Lan checks in at place "p079" with a requested time of 2026-11-01 09:00
      Then the check-in is recorded at 2026-12-08 14:00

  Rule: BR-004 Rating eligibility and value

    @AC-018
    Scenario: Refuse a rating before a check-in
      Given Lan has never checked in at place "p002"
      When Lan rates "p002" with 5 stars
      Then the request is rejected with a problem stating that a check-in is required
      And "p002" has no rating from Lan
      And the "p002" details explain that a check-in is required before rating

    @AC-019
    Scenario: Replace an earlier rating
      Given Lan rated place "p079" with 4 stars on 2026-12-08
      When Lan rates "p079" with 2 stars on 2026-12-10
      Then Lan's current rating for "p079" is 2 stars with rating time 2026-12-10
      And Lan has one rating for "p079"

    @AC-020
    Scenario: Keep ratings private
      Given Lan rated place "p079" with 4 stars
      When Minh and a signed-out traveler open the details of "p079"
      Then neither sees Lan's rating
      And no average rating or rating count is shown

  Rule: BR-005 Want-to-go list

    @AC-021
    Scenario: Keep the original saved time when saving again
      Given Lan saved place "p002" at 2026-12-01 08:00
      When Lan saves "p002" again at 2026-12-08 08:00
      Then "p002" appears once in Lan's want-to-go list with saved time 2026-12-01 08:00

    @AC-022
    Scenario: Accept removing a place that is not saved
      Given Lan has saved only place "p079"
      When Lan removes place "p002"
      Then no error is reported
      And Lan's want-to-go list still contains only "p079"

    @AC-023
    Scenario: Keep the want-to-go list independent of check-ins and ratings
      Given Lan has saved place "p079"
      And Lan has checked in at place "p002" without saving it
      When Lan checks in at "p079" and rates it with 5 stars
      Then "p079" is still in Lan's want-to-go list
      And place "p002", which Lan checked in at without saving, is not in the list

  Rule: BR-006 Retired places in personal lists

    @AC-024
    Scenario: Keep a retired place in personal lists
      Given Lan saved place "p019", checked in there and rated it 3 stars under release "hcm-r1"
      And fixture release "hcm-r2", which omits "p019", has become active
      When Lan opens the want-to-go list and the visited map
      Then "p019" appears in both with its latest published facts from "hcm-r1"
      And it is marked as no longer available, with 1 visit and 3 stars
      And Lan can remove it from the want-to-go list
      But Lan's new check-in or rating for "p019" is rejected with a not-found problem

  Rule: BR-007 Visit history for planning

    @AC-025
    Scenario: Supply only visited place IDs for run participants
      Given Lan checked in at "p079" twice and at "p002" once, rated "p079" and saved "p019"
      And Minh has no check-ins
      When Itinerary Planning requests the visit history of Lan and Minh for a run it is authorized to serve
      Then Lan's history is exactly "p002" and "p079"
      And Minh's history is empty
      And neither history contains check-in times, visit counts, ratings or saved places

  Rule: BR-008 Separation from public discovery

    @AC-026
    Scenario: Leave discovery responses unchanged by personal activity
      Given Lan saved place "p079", checked in there and rated it 4 stars
      When Lan filters by type "market" and opens the details of "p079" with Lan's session
      Then the discovery results and details equal those returned without a session
      And Lan's activity for "p079" comes from a separate member-only read
```

### Coverage

| Acceptance ID  | Covers                                       | Observable Outcome                                                                                                    |
| -------------- | -------------------------------------------- | --------------------------------------------------------------------------------------------------------------------- |
| AC-001         | FR-001, FR-003, Want-to-go Not saved → Saved | A saved place is listed first with its facts and saved time.                                                          |
| AC-002         | FR-002, Want-to-go Saved → Not saved         | A removed place leaves the list.                                                                                      |
| AC-003         | FR-004, FR-005                               | A check-in is recorded and the place appears on the map and list with its visit data.                                 |
| AC-004         | FR-006, FR-007, Rating Unrated → Rated       | A checked-in member's rating is stored and shown in details and the visited list.                                     |
| AC-005         | FR-007                                       | Place details show the member's saved state, visits, today's check-in and rating eligibility.                         |
| AC-006         | FR-009, Rating invalid-stars row             | Invalid ratings and pagination are rejected with RFC 9457 problems and no change.                                     |
| AC-007         | FR-011, BR-002, BR-006                       | New activity is unavailable with a retry while no release is active, and personal lists remain readable.              |
| AC-008         | FR-013, FR-012                               | Signed-out travelers are offered sign-in, and discovery stays usable.                                                 |
| AC-009         | FR-014                                       | Personal lists use FEAT-002 language fallback.                                                                        |
| AC-010         | FR-003, FR-005                               | Empty personal lists return empty results, not errors.                                                                |
| AC-011, AC-012 | BR-001, FR-012                               | Non-members are denied, and supplied identifiers do not reveal or change another member's data.                       |
| AC-013         | BR-002, FR-010, Not-in-release rows          | Unknown and inactive-only places cannot be saved, checked in at or rated.                                             |
| AC-014–AC-017  | BR-003, FR-004                               | One visit per place per local day, concurrent safety, the midnight boundary and server time.                          |
| AC-018–AC-020  | BR-004, FR-006, FR-007, Rating rows          | Ratings require a check-in, replace earlier values and stay private.                                                  |
| AC-021–AC-023  | BR-005, FR-001, FR-002, Want-to-go rows      | Repeat saves keep the original time, removing an unsaved place is accepted, and the list is independent of check-ins. |
| AC-024         | BR-006, BR-002, FR-003, FR-005               | Retired places remain listed with their latest facts but accept no new visits or ratings.                             |
| AC-025         | BR-007, FR-008                               | Planning receives distinct visited place IDs only, for the requested participants.                                    |
| AC-026         | BR-008                                       | Discovery responses are unchanged, and personal activity comes from a separate read.                                  |

## 10. References

| Artifact / Section                                                                                                                                                                                       | Role                                                                                                                  |
| -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------- |
| [FEAT-005 feature record](feature.agenix.json) and [PRD Accounts and Discovery](../../PRD.md#accounts-and-discovery)                                                                                     | Scope, pinned source revisions, PRD FR-03 and the NFR-04 allocation.                                                  |
| [PRD User Journeys](../../PRD.md#4-user-journeys), [Planning and Spending](../../PRD.md#planning-and-spending) and [Social and Administrative Controls](../../PRD.md#social-and-administrative-controls) | UJ-01, FR-06 visit history input and FR-20 API behavior.                                                              |
| [PRD Agent and Data Constraints](../../PRD.md#6-agent-and-data-constraints) and [Verification and Operations](../../PRD.md#7-verification-and-operations)                                                | CON-03 personal data limits, NFR-04 verification and NFR-08 log privacy.                                              |
| [Domain Model Place Discovery and Activity](../../blueprint/domain-model.md#5-place-discovery-and-activity) and [Context Map](../../blueprint/domain-model.md#3-context-map)                             | Check-in and review eligibility terms, and visit history supplied to planning.                                        |
| [System Design](../../blueprint/system-design.md)                                                                                                                                                        | Place Discovery and Activity responsibilities and narrow peer operations.                                             |
| [Database Design Personal Place Activity](../../blueprint/database-design.md#personal-place-activity) and [Initial Access Paths](../../blueprint/database-design.md#initial-access-paths)                | Saved place, check-in and rating storage, retired-place display and list ordering.                                    |
| [FEAT-001 spec](../FEAT-001/spec.md)                                                                                                                                                                     | Member sessions, account eligibility and BR-006 access rules.                                                         |
| [FEAT-002 spec](../FEAT-002/spec.md)                                                                                                                                                                     | Active release, public discovery (BR-005), not-found and unavailable patterns, language fallback and map attribution. |
| [FEAT-006 feature record](../FEAT-006/feature.agenix.json)                                                                                                                                               | Consumer of visit history through the `get_profile` tool.                                                             |
| [Codebase Design](../../blueprint/codebase-design.md)                                                                                                                                                    | `places` capability ownership.                                                                                        |
| [HTTP Interface Conventions](../../blueprint/conventions/interfaces.convention.md#rules)                                                                                                                 | Pagination, cache behavior and RFC 9457 obligations.                                                                  |
| [Global UI Design](../../blueprint/ui-design/README.md) and [Test Strategy](../../blueprint/test-strategy.md)                                                                                            | Localization, accessibility checks and verification boundaries.                                                       |
| [Checked Planning Data formats](../../../data/checked-data/README.md)                                                                                                                                    | `hcm-r1` place IDs and names used in examples.                                                                        |
