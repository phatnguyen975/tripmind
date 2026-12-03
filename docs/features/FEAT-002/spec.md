# Spec: Checked Place Discovery

> **Status:** Approved  
> **Owner:** TripMind  
> **Revision:** 2  
> **Last Updated:** 2026-12-03

## 1. Context

FEAT-002 lets travelers find and inspect the checked places that both planning modes use. The [feature record](feature.agenix.json) pins PRD FR-02, the [Checked Planning Data](../../PRD.md#checked-planning-data) constraints, CON-05, user journey UJ-01 and the feature's NFR-04 allocation. The [Place Discovery and Activity domain](../../blueprint/domain-model.md#5-place-discovery-and-activity) owns checked place facts. [Database Design](../../blueprint/database-design.md#checked-places-and-public-holidays) owns the stored release, opening-period, image and priced-option model and the [bilingual place search surface](../../blueprint/database-design.md#bilingual-full-text-search).

Operators already publish checked releases with the Planning Data Importer ([Planning Data Operations](../../../data/README.md) and [Release Publication](../../blueprint/database-design.md#release-publication)). This feature reads the active release. It does not change how releases are imported, validated or activated.

The opening-time match in BR-003 is the single definition of "open at a selected weekday and time" for checked places. Later planning features can reference it. It uses weekly hours only, because the discovery filter selects a weekday, not a calendar date. Date-specific holiday hours remain a schedule-validation concern under PRD FR-11.

MUST, MUST NOT, SHOULD and MAY follow the PRD glossary. FR, BR, NFR and AC identifiers below are local to FEAT-002. PRD requirement IDs are qualified explicitly.

## 2. Scope

### In Scope

- Browsing and searching the places in the active checked release, with an optional bilingual keyword and filters for type, district, price level, and opening at a selected weekday and time, including breaks and overnight periods.
- Paginated results in a stable order, and explicit rejection of invalid filters and pagination input.
- Place details: description, address, map location, weekly opening hours, listed visit price, price level, priced options, approved photos with attribution or a default image, sources and check date.
- Product-wide credits for OpenStreetMap, Wikimedia and Open-Meteo, and visible attribution on base maps.
- Use without sign-in, in Vietnamese and English.

### Out of Scope

- Want-to-go lists, check-ins, the visited-places map and reviews ([FEAT-005](../FEAT-005/feature.agenix.json)). Those member actions require sign-in under that feature.
- Importing, validating, activating or rolling back checked releases and publishing media. Existing operator tooling owns these.
- The `search_places` and `get_menu` agent tools, candidate eligibility, spending calculation and schedule validation, including date-specific holiday hours ([FEAT-004](../FEAT-004/feature.agenix.json) and [FEAT-006](../FEAT-006/feature.agenix.json)).
- A map view of search results, distance or nearby search, fuzzy or substring keyword matching, and personalized ranking.
- Places outside the active checked release, live places API calls, Google Places photos and reviews, and user-contributed place data (PRD Section 3).

## 3. Actors and Flow

### Actors

- **Traveler:** Any visitor, signed in or not. Browses, searches and filters checked places, and opens place details and credits.
- **Media service and base map tile service:** Serve approved place images and OpenStreetMap base map tiles to the browser.
- **Operator:** Publishes the checked release that discovery reads, through the existing importer. Takes no action in this feature's flows.

### Preconditions

- A checked release is active. The `hcm-r1` release contains 150 places.
- Approved images referenced by the active release are published on the media service. The base map tile service is reachable from the browser for the map view.

### Main Flow

1. The traveler opens place discovery. TripMind lists places from the active checked release in browse order, one page at a time.
2. The traveler enters a keyword or selects filters. TripMind returns the matching places, or an empty result when nothing matches.
3. The traveler moves to further pages of the same result in a consistent order.
4. The traveler opens a place. TripMind shows its details, including photos or the default image, its map location, opening hours, priced options, sources and check date.
5. From any discovery view, the traveler can reach the product credits.

Section 9 covers invalid filters and pagination, empty results, unknown places, missing or failed images, unavailable releases, and pagination that continues across a release change.

## 4. Business Rules

- **BR-001 (Active release):** A new search and every place details request MUST read places, opening periods, images and priced options only from the checked release that is active when the request is served. A later page of a search MUST read from the release of its first page, as FR-002 defines. One response MUST NOT mix facts from different releases, and it MUST identify that release's version. Places that exist only in inactive releases cannot be found by a new search or opened in details.
  _(Source: PRD Checked Planning Data, System Design under Inputs and Rules, and Database Design under Checked Releases and Release Publication.)_
- **BR-002 (Filter combination):** Each structured filter accepts one or more values and matches a place that has any of them. Filters of different kinds, the keyword and the opening-time condition MUST all hold for a place to match. Price level filters select an exact set of levels from 1 to 4, not a maximum. An omitted filter does not restrict the result.
  _(Source: stakeholder filter decision, 2026-12-03, and PRD FR-02.)_
- **BR-003 (Open at a weekday and time):** A selected weekday and local time, with the time given in whole minutes from 00:00 to 23:59, match a place in either of these cases:
  - one of the place's opening periods on that weekday starts at or before the time and closes after it; or
  - an opening period on the previous weekday closes after 24:00 and extends past the selected time on the following day. Sunday is the previous weekday for Monday.

  The opening minute is inside the period and the closing minute is outside it, so a break between two periods does not match. A weekday with no periods is closed all day. A weekday without a time matches a place that is open at any minute of that weekday under these cases. A time without a weekday matches a place that is open at that time on at least one weekday. Either value may be supplied without the other. The match uses weekly hours only. It does not apply date-specific holiday hours.
  _(Source: PRD FR-02, Database Design under `place_opening_periods`, and Checked Planning Data format.)_
- **BR-004 (Search ordering and keyword):** A nonblank keyword MUST match places through the [bilingual place search document](../../blueprint/database-design.md#bilingual-full-text-search). Matching is token-based and ignores Vietnamese diacritics. A place matches only when its search document contains every searchable token of the keyword. Keyword results are ordered by relevance, then by stable place ID. Without a keyword, results are ordered by the place's display name in the traveler's language, then by stable place ID. A blank keyword browses. A nonblank keyword without searchable tokens matches no place.
  _(Source: Database Design under Bilingual Full-Text Search, and stakeholder keyword decision, 2026-12-03.)_
- **BR-005 (Public discovery):** Place search, place details and credits MUST be available without sign-in. A supplied session credential MUST NOT be required and MUST NOT change discovery results or details, including when it is invalid, expired or belongs to a suspended account. Discovery responses MUST NOT contain account data.
  _(Source: stakeholder access decision, 2026-12-03, PRD UJ-01 and System Design under Access and Caching.)_
- **BR-006 (Images and fallback):** A place's details MUST show only the approved images published with the active release, in their recorded order, each with its author, license and source page. A place with no published image MUST show the default image. An image that cannot be loaded MUST also be replaced by the default image.
  _(Source: PRD FR-02, Database Design under `place_images`, and Global UI Design under Design Intent.)_
- **BR-007 (Priced option presentation):** A place's details MUST list every priced option associated with that place in the active release, with its name, kind and checked price in VND. An option whose relationship to the visit charge is unresolved MUST be shown with its recorded price and a clear indication that it cannot be used for planning. Options associated with other places MUST NOT appear.
  _(Source: stakeholder option decision, 2026-12-03, PRD FR-02 and FR-11, and Database Design under `priced_options`.)_
- **BR-008 (Attribution):** TripMind MUST credit OpenStreetMap, Wikimedia and Open-Meteo on a credits view that can be reached from every discovery view without sign-in. Every base map MUST show OpenStreetMap attribution on the map.
  _(Source: PRD CON-05 and Technology Stack under Hosting and External Services.)_

## 5. Functional Requirements

- **FR-001 (Search places):** The backend MUST return the places of the active release that match the supplied keyword and filters under BR-002, BR-003 and BR-004. Each result MUST include the stable place ID, display name, type, district, price level and the first approved image or an indication that the default image applies. A valid query with no matches MUST return an empty result, not an error. _(Source: PRD FR-02, BR-001 to BR-005.)_
- **FR-002 (Paginate results):** The backend MUST return search results in pages, in the order defined by BR-004. A continuation MUST stay bound to the release of the first page, including after another release becomes active, so that following it returns each matching place of that release exactly once across pages. Only if that release is no longer retained MUST the continuation be rejected as stale, so the traveler can restart from the first page. The API contract defines page size limits and continuation format. _(Source: PRD FR-20, HTTP Interface Conventions, BR-001.)_
- **FR-003 (Reject invalid input):** The backend MUST reject a search request that contains an unknown type or district, a price level outside 1–4, an unknown weekday, a malformed or out-of-range time, a keyword longer than the contract limit, or invalid pagination input. Each rejection MUST be an RFC 9457 problem that identifies the invalid parameter. _(Source: PRD FR-20, HTTP Interface Conventions.)_
- **FR-004 (Provide filter values):** TripMind MUST offer the traveler the types and districts present in the active release and the four price levels. Vietnamese type labels come from the release. English type labels come from the web application's localized messages for each type code. Districts are shown as recorded in the release. _(Source: PRD FR-02, BR-001, Checked Planning Data formats.)_
- **FR-005 (Show place details):** For a place in the active release, TripMind MUST show its display name, type, district, address, description, map location, weekly opening periods for each weekday including breaks and closed days, any opening-hours note, listed visit price, price level, priced options under BR-007, images under BR-006, sources with the topics each supports, and check date. A location recorded at street precision MUST be indicated as approximate. _(Source: PRD FR-02, Checked Planning Data, Database Design under `checked_places`.)_
- **FR-006 (Unknown place):** A details request for a place ID that is not in the active release MUST return a not-found problem. The browser MUST show a not-found state with a way back to discovery. _(Source: BR-001, PRD FR-20.)_
- **FR-007 (Unavailable release):** When no checked release is active, search and details MUST return a service-unavailable problem, distinct from an empty result. The browser MUST explain that places are temporarily unavailable and offer a retry. _(Source: BR-001, Database Design under Release Publication.)_
- **FR-008 (Localize discovery):** TripMind MUST present discovery in Vietnamese and English. In English, a place without an English name MUST show its Vietnamese name, and type labels follow FR-004. Vietnamese diacritics in place data MUST be preserved for display. _(Source: Database Design under Bilingual Full-Text Search, Global UI Design under Theme and Localization.)_
- **FR-009 (Show credits):** TripMind MUST provide the credits and map attribution required by BR-008, with links to each credited source. _(Source: BR-008.)_

## 6. State Transitions

This section does not apply. Discovery is read-only, and the active release is an operator-published input whose activation is owned by the importer. BR-001 and FR-002 define how discovery behaves when the active release changes between requests.

## 7. Non-Functional Requirements

### NFR-001: Automated discovery verification

Automated suites MUST cover the FEAT-002 NFR-04 allocation:

- each filter, the keyword, and their combinations;
- opening matches at period starts and ends, inside breaks, on closed days, and in overnight periods, including from Sunday into Monday;
- pagination order and completeness, continuation bound to its release across a release change, and stale continuation for a release that is no longer retained;
- every invalid-filter and invalid-pagination case in FR-003;
- not-found and unavailable-release problems;
- approved image order, attribution and default-image fallback;
- option association to its place, including unresolved options.

Unit and contract suites MUST run without external network calls.

- **Source/Need:** PRD NFR-04 and the FEAT-002 quality allocation, Test Strategy TS-02, TS-03, TS-07, TS-09, TS-13 and TS-15.
- **Assessment Basis:** Run search queries against disposable PostgreSQL 18 with a release imported from `hcm-r1` and a controlled fixture release for cases the real data does not contain, such as unresolved options or a second release. Run in-process HTTP contract tests for documented successes and RFC 9457 rejections. Validate the OpenAPI definition. Run component tests with controlled API responses for empty, error, retry and image-failure states.

### NFR-002: Accessible, localized discovery

Search, filters, results, place details, the map and credits MUST meet the applicable WCAG 2.2 AA criteria and the Global UI Design checks in Vietnamese and English and in both themes. The map MUST have an equivalent text representation of the place's location.

- **Source/Need:** Test Strategy TS-08 and [Global UI Design](../../blueprint/ui-design/README.md#accessibility-and-verification).
- **Assessment Basis:** Run automated Chromium and axe checks at the widths, zoom and preferences listed in the Test Strategy. Check keyboard and screen-reader use manually for filtering, paging, opening details, image fallback and reaching the credits.

### NFR-003: Real-boundary acceptance before exposure

Before public exposure, the release candidate MUST demonstrate the discovery journey of UJ-01 without sign-in through the browser and HTTP API. The candidate MUST use PostgreSQL seeded with `hcm-r1` through the Planning Data Importer, real images from the media service, and real OpenStreetMap tiles in an authorized isolated environment. Component tests may use controlled API responses, but that does not count as real-boundary evidence. Before release authorization, unfinished behavior MUST stay confined to isolated development, CI or authorized release verification environments.

- **Source/Need:** Test Strategy TS-06 and TS-10, Technology Stack under Hosting and External Services.
- **Assessment Basis:** Record the deployed revision, environment, checked release version and journey outcomes. Note which handoffs used real services: API, PostgreSQL, media service and tiles. Exercise the same searches directly over HTTP with Postman CLI (TS-15).

## 8. Technical Constraints

- **Release-scoped reads:** Read only the active `checked_releases` row and its scoped place, opening-period, image and option records. Apply structured filters before pagination. Use opening-period keys for the time filter without duplicating rows. _(Source: Database Design under Checked Places and Public Holidays and Initial Access Paths.)_
- **Bilingual search configuration:** Use the stored place search document and the shared unaccent text-search configuration with bounded `plainto_tsquery` input. _(Source: Database Design under Bilingual Full-Text Search.)_
- **Media and maps:** Derive image URLs from published object keys on the media domain, and render maps with React Leaflet on the configurable OpenStreetMap tile endpoint under its tile policy. _(Source: Database Design under `place_images` and Technology Stack.)_
- **Consumer contract:** Document the search, filter-value and details operations, their unauthenticated access, parameters, pagination, cache behavior and RFC 9457 errors in OpenAPI before consumers rely on them. _(Source: PRD FR-20 and HTTP Interface Conventions.)_

## 9. Acceptance Criteria

Examples use the `hcm-r1` release unless a scenario states a fixture. Times are local Ho Chi Minh City times.

```gherkin
Feature: Checked Place Discovery
  Travelers find checked places in Ho Chi Minh City and inspect the facts that planning relies on.

  @AC-001
  Scenario: Browse places without signing in
    Given "hcm-r1" is the active checked release
    And the traveler is not signed in
    When the traveler opens place discovery in English without a keyword or filters
    Then the first page lists places ordered by English display name, then by place ID
    And the response identifies release "hcm-r1"
    And following every continuation returns all 150 places exactly once

  @AC-002
  Scenario: Return an empty result for filters with no match
    Given "hcm-r1" is the active checked release
    When the traveler filters by type "nightlife" and district "Củ Chi"
    Then the result contains no places
    And no error is reported

  @AC-003
  Scenario Outline: Reject invalid search input
    When the traveler searches with <input>
    Then the request is rejected with a problem identifying "<parameter>"
    And no search results are returned

    Examples:
      | input                                  | parameter   |
      | type "beach"                    | type         |
      | district "Quận 99"              | district     |
      | price level 5                   | price level  |
      | weekday "funday"                | weekday      |
      | time "10:75"                    | time         |
      | weekday "tue" and time "24:30"  | time         |
      | a keyword longer than the limit | keyword      |
      | a malformed continuation        | continuation |

  @AC-004
  Scenario: Continue pagination in the release of the first page
    Given the traveler holds a continuation issued under release "hcm-r1"
    And fixture release "hcm-r2" has since become active
    When the traveler follows every remaining continuation
    Then each page identifies release "hcm-r1"
    And every place matching in "hcm-r1" is returned exactly once across all pages
    And a new search identifies release "hcm-r2"

  @AC-027
  Scenario: Reject a continuation whose release is no longer retained
    Given the traveler holds a continuation issued under fixture release "hcm-r0"
    And release "hcm-r0" is no longer retained
    When the traveler requests the next page with that continuation
    Then the request is rejected as a stale continuation
    And a new search returns the first page from the active release

  @AC-005
  Scenario: Offer the filter values of the active release
    Given "hcm-r1" is the active checked release
    When the traveler opens the filters in Vietnamese
    Then the type filter offers the 12 types in the release with their Vietnamese labels from the release
    And the district filter offers the districts present in the release, including "Quận 1" and "Củ Chi"
    And the price level filter offers levels 1, 2, 3 and 4

  @AC-006
  Scenario: Show the details of a place with breaks and photos
    Given "hcm-r1" is the active checked release
    When the traveler opens place "p002"
    Then the details show "Museum of Vietnamese History - Ho Chi Minh City" in district "Quận 1"
    And the description, address, map location, listed visit price and price level 2 are shown
    And Tuesday shows the periods 08:00–11:30 and 13:00–17:00
    And Monday is shown as closed
    And the sources and the check date 2026-11-24 are shown

  @AC-007
  Scenario: Show a Vietnamese name when no English name exists
    Given place "p109" has no English name in "hcm-r1"
    When the traveler views it in English
    Then the place is shown as "Bún riêu Gánh Bến Thành - Lê Thánh Tôn"

  @AC-008
  Scenario: Report an unknown place as not found
    Given "hcm-r1" is the active checked release
    When the traveler opens place "p999"
    Then the request is rejected with a not-found problem
    And the browser shows that the place was not found with a link back to discovery

  @AC-009
  Scenario: Explain that places are unavailable when no release is active
    Given no checked release is active
    When the traveler opens place discovery
    Then the request is rejected with a service-unavailable problem
    And the browser explains that places are temporarily unavailable and offers a retry

  @AC-010
  Scenario: Indicate an approximate map location
    Given place "p054" Inside Xcape Room is recorded at street precision in "hcm-r1"
    When the traveler opens its details
    Then the map shows its location marked as approximate

  Rule: BR-001 Active release

    @AC-011
    Scenario: Hide a place that exists only in an inactive release
      Given fixture place "p151" exists in release "hcm-r2" only
      And "hcm-r1" is the active checked release
      When the traveler opens place "p151"
      Then the request is rejected with a not-found problem
      And searching for its name returns no place

  Rule: BR-002 Filter combination

    @AC-012
    Scenario: Combine type, district and several price levels
      Given "hcm-r1" is the active checked release
      When the traveler filters by type "museum", district "Quận 1" and price levels 1 and 2
      Then the result contains exactly "p002", "p003", "p004" and "p008"
      And "p006" at price level 4 is not included

    @AC-013
    Scenario: Combine filters with an opening time
      Given "hcm-r1" is the active checked release
      When the traveler filters by type "museum", district "Quận 1", price levels 1 and 2, weekday "mon" and time "10:00"
      Then the result contains exactly "p003" and "p004"

  Rule: BR-003 Open at a weekday and time

    @AC-014
    Scenario Outline: Match opening periods with breaks
      Given place "p002" opens on Tuesday from 08:00 to 11:30 and from 13:00 to 17:00
      When the traveler filters by weekday "tue" and time "<time>"
      Then "p002" <outcome> in the result

      Examples:
        | time  | outcome      |
        | 08:00 | is included  |
        | 11:29 | is included  |
        | 11:30 | is excluded  |
        | 12:00 | is excluded  |
        | 13:00 | is included  |
        | 17:00 | is excluded  |

    @AC-015
    Scenario: Exclude a place on its closed weekday
      Given place "p008" has no opening periods on Monday
      When the traveler filters by weekday "mon" and time "10:00"
      Then "p008" is excluded from the result

    @AC-016
    Scenario Outline: Match an overnight period on the following weekday
      Given place "p144" opens on Sunday from 19:00 to 26:00
      When the traveler filters by weekday "mon" and time "<time>"
      Then "p144" <outcome> in the result

      Examples:
        | time  | outcome      |
        | 01:59 | is included  |
        | 02:00 | is excluded  |
        | 19:00 | is included  |

    @AC-028
    Scenario Outline: Match a weekday or a time on its own
      Given "hcm-r1" is the active checked release
      When the traveler filters by type "museum", district "Quận 1" and <opening condition>
      Then the result contains exactly <places>

      Examples:
        | opening condition              | places                    |
        | weekday "mon" without a time   | "p003", "p004" and "p006" |
        | time "20:00" without a weekday | "p006"                    |

  Rule: BR-004 Search ordering and keyword

    @AC-017
    Scenario: Match a keyword without diacritics
      Given "hcm-r1" is the active checked release
      When the traveler searches for "ben thanh"
      Then the result includes "p079" Chợ Bến Thành and "p080" Chợ đêm Bến Thành
      And the result excludes "p043" Công viên Bến Bạch Đằng, which matches "ben" but not "thanh"
      And results are ordered by relevance, then by place ID

    @AC-018
    Scenario: Treat a keyword without searchable tokens as no match
      Given "hcm-r1" is the active checked release
      When the traveler searches for "!!!"
      Then the result contains no places
      And no error is reported

    @AC-019
    Scenario: Browse when the keyword is blank
      Given "hcm-r1" is the active checked release
      When the traveler searches for "   " with type "museum"
      Then the result lists the museums ordered by display name, then by place ID

  Rule: BR-005 Public discovery

    @AC-020
    Scenario Outline: Ignore any supplied session credential
      Given the traveler sends <credential>
      When the traveler filters by type "market" and opens place "p079"
      Then the results and details equal those returned without a credential
      And no account data appears in either response

      Examples:
        | credential                                   |
        | a valid session of an active member          |
        | an expired session                           |
        | a session of a suspended account             |

  Rule: BR-006 Images and fallback

    @AC-021
    Scenario: Show approved images in order with attribution
      Given place "p002" has 2 approved images in "hcm-r1"
      When the traveler opens its details
      Then both images are shown in their recorded order
      And each image shows its author, license and source page

    @AC-022
    Scenario: Show the default image when a place has no approved image
      Given place "p019" has no approved image in "hcm-r1"
      When the traveler finds it in search results and opens its details
      Then the default image is shown in both places
      And no image attribution is shown for the default image

    @AC-023
    Scenario: Replace an image that fails to load
      Given place "p002" has an approved image that the media service cannot deliver
      When the traveler opens its details
      Then that image is replaced by the default image
      And the remaining details stay usable

  Rule: BR-007 Priced option presentation

    @AC-024
    Scenario: List a place's options and mark unresolved ones
      Given fixture place "p900" has these priced options:
        | option | kind    | price (VND) | relation to visit charge |
        | m901   | ticket  | 50000       | covers the visit         |
        | m902   | drink   | 30000       | separate add-on          |
        | m903   | service | 120000      | unresolved               |
      And option "m904" belongs to place "p901"
      When the traveler opens the details of "p900"
      Then options "m901", "m902" and "m903" are listed with their kinds and prices in VND
      And "m903" is marked as unavailable for planning
      And "m904" is not listed

  Rule: BR-008 Attribution

    @AC-025
    Scenario: Reach the credits from discovery without signing in
      Given the traveler is not signed in
      When the traveler opens the credits from place discovery
      Then OpenStreetMap, Wikimedia and Open-Meteo are credited with links to each source

    @AC-026
    Scenario: Attribute the base map
      When the traveler opens the details of place "p002"
      Then the map shows OpenStreetMap attribution on the map
```

### Coverage

| Acceptance ID          | Covers                         | Observable Outcome                                                                                                                               |
| ---------------------- | ------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------ |
| AC-001                 | FR-001, FR-002, BR-001, BR-004 | Public browse of the active release in stable order with complete pagination.                                                                    |
| AC-002                 | FR-001, BR-002                 | A valid query without matches returns an empty result.                                                                                           |
| AC-003                 | FR-003                         | Invalid filters, weekday and time values, keyword length and continuation are rejected with RFC 9457 problems.                                   |
| AC-004, AC-027         | FR-002, BR-001                 | A continuation stays in the first page's release across a release change, and is rejected as stale only when that release is no longer retained. |
| AC-005                 | FR-004, FR-008                 | Types, districts and price levels come from the active release, with localized labels.                                                           |
| AC-006, AC-007, AC-010 | FR-005, FR-008                 | Details show the required facts, opening periods with breaks, sources, language fallback and precision.                                          |
| AC-008, AC-011         | FR-006, BR-001                 | Unknown and inactive-only places are not found and are not searchable.                                                                           |
| AC-009                 | FR-007                         | A missing active release is reported as unavailable with a retry.                                                                                |
| AC-012, AC-013         | FR-001, BR-002, BR-003         | Values within a filter are alternatives; different filters and opening time must all hold.                                                       |
| AC-014–AC-016, AC-028  | FR-001, BR-003                 | Period starts, ends, breaks, closed days, overnight periods, and a weekday or time on its own match as defined.                                  |
| AC-017–AC-019          | FR-001, BR-004                 | Diacritic-insensitive keyword matching on every token, no-token queries and blank-keyword browsing.                                              |
| AC-020                 | BR-005                         | Supplied credentials neither change nor are needed for discovery, and no account data is returned.                                               |
| AC-021–AC-023          | FR-001, FR-005, BR-006         | Approved images in order with attribution, and default-image fallback for missing or failed images.                                              |
| AC-024                 | FR-005, BR-007                 | Only the place's options are listed, with unresolved options marked unavailable for planning.                                                    |
| AC-025, AC-026         | FR-009, BR-008                 | Credits are publicly reachable, and maps carry OpenStreetMap attribution.                                                                        |

## 10. References

| Artifact / Section                                                                                                                                                                                                                                                                                           | Role                                                                                      |
| ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------------- |
| [FEAT-002 feature record](feature.agenix.json) and [PRD Accounts and Discovery](../../PRD.md#accounts-and-discovery)                                                                                                                                                                                         | Scope, pinned source revisions, PRD FR-02 and the NFR-04 allocation.                      |
| [PRD User Journeys](../../PRD.md#4-user-journeys), [Agent and Data Constraints](../../PRD.md#6-agent-and-data-constraints) and [Checked Planning Data](../../PRD.md#checked-planning-data)                                                                                                                   | UJ-01, CON-05 and the checked data content.                                               |
| [PRD Planning and Spending](../../PRD.md#planning-and-spending), [Social and Administrative Controls](../../PRD.md#social-and-administrative-controls) and [Verification and Operations](../../PRD.md#7-verification-and-operations)                                                                         | FR-11 display of unavailable options, FR-20 API behavior and NFR-04 verification.         |
| [Domain Model Place Discovery and Activity](../../blueprint/domain-model.md#5-place-discovery-and-activity)                                                                                                                                                                                                  | Checked place, priced option and opening period terms, and the FEAT-005 boundary.         |
| [System Design Inputs and Rules](../../blueprint/system-design.md#inputs-and-rules) and [Access and Caching](../../blueprint/system-design.md#access-and-caching)                                                                                                                                            | Active release use, published images and public checked assets.                           |
| [Database Design Checked Places and Public Holidays](../../blueprint/database-design.md#checked-places-and-public-holidays), [Bilingual Full-Text Search](../../blueprint/database-design.md#bilingual-full-text-search) and [Initial Access Paths](../../blueprint/database-design.md#initial-access-paths) | Release, opening-period, image and option model, search ordering and filter access paths. |
| [Planning Data Operations](../../../data/README.md) and [Checked Planning Data formats](../../../data/checked-data/README.md)                                                                                                                                                                                | Release publication preconditions and `hcm-r1` source formats used in examples.           |
| [HTTP Interface Conventions](../../blueprint/conventions/interfaces.convention.md#rules)                                                                                                                                                                                                                     | Pagination, invalid-filter, cache and RFC 9457 obligations.                               |
| [Technology Stack Hosting and External Services](../../blueprint/tech-stack.md#5-hosting-and-external-services)                                                                                                                                                                                              | Media service, OpenStreetMap tiles and Open-Meteo attribution.                            |
| [Global UI Design](../../blueprint/ui-design/README.md) and [Test Strategy](../../blueprint/test-strategy.md)                                                                                                                                                                                                | Image fallback, localization and accessibility checks, and verification boundaries.       |
