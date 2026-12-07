# Spec: Manual Itineraries and Validated Save

> **Status:** Approved  
> **Owner:** TripMind  
> **Revision:** 2  
> **Last Updated:** 2026-12-07

## 1. Context

FEAT-004 lets a creator build an individual or group schedule by hand, see its checked spending per participant and save it after backend validation. The [feature record](feature.agenix.json) pins PRD requirements FR-04 (over-budget status), FR-05, FR-10–FR-15, FR-20 and CON-02, the user journeys, and the feature's NFR-03, NFR-04 and NFR-06 allocations. This feature delivers UJ-04, the participant selection and over-budget parts of UJ-02, and the review and Save steps shared by UJ-03. The [Itinerary Planning domain](../../blueprint/domain-model.md#7-itinerary-planning) owns trip participation, spending and schedule acceptance. [Database Design](../../blueprint/database-design.md#itinerary-planning) owns the stored session, draft and accepted schedule model.

This feature builds on three features that are already merged.

- [FEAT-001](../FEAT-001/spec.md) supplies member identity, sessions and account eligibility.
- [FEAT-002](../FEAT-002/spec.md) supplies checked places, opening periods, priced options, travel times and the Open-Meteo credit from the active release.
- [FEAT-003](../FEAT-003/spec.md) supplies group membership, the eligible participant set with its all-members default, the group budget and each eligible member's personal cap. FEAT-003 FR-010 and the `GroupPlanning` operation expose these to Itinerary Planning. FEAT-003 assigns participant selection and over-budget status to this feature.

FEAT-004 builds the schedule rules, planning evidence, private drafts and Save that [FEAT-006](../FEAT-006/feature.agenix.json) reuses for Agent Mode and [FEAT-014](../FEAT-014/feature.agenix.json) reuses for shared updates. Visit history from [FEAT-005](../FEAT-005/spec.md) is supplied only for agent run participants, so Manual Mode does not read it.

A **creator** is the member who starts a planning session. A **trip participant** is a traveler included in that trip. The **applicable cap** of a group trip is the lowest personal cap set among its trip participants who are currently eligible members. It differs from the FEAT-003 **effective cap**, which is the lowest cap among all eligible members of the group. An **evaluation** is the backend's calculation of spending, violations and warnings for a draft against the current evidence. A **violation** prevents Save. A **warning** discloses uncertain evidence and does not prevent Save.

All dates and times are local to Ho Chi Minh City (`Asia/Ho_Chi_Minh`, UTC+7, no daylight saving). Amounts are whole VND. MUST and MUST NOT indicate mandatory behavior, and MAY indicates permitted behavior. FR, BR, NFR and AC identifiers below are local to FEAT-004. References to PRD requirement IDs are qualified explicitly.

## 2. Scope

### In Scope

- Starting a Manual Mode planning session for an individual trip or a group trip, with dates, daily hours, a starting point and the applicable budget.
- Selecting group trip participants, with all eligible members selected by default and at least one required.
- Editing a private draft that persists across reloads. The creator can add, remove, replace and reorder stops, change times and durations, and change each participant's priced selections.
- Changing trip inputs during planning and evaluating the draft against the revised inputs.
- Listing, resuming and cancelling the creator's open planning sessions.
- Evaluating a draft with the shared backend calculator and validator. This covers spending per participant, each visit charge counted once, unresolved costs, budgets and caps, checked references, opening periods, travel gaps, public holidays and rain.
- Explicit, idempotent Save that stores the accepted schedule with its evidence and warnings and, for a group trip, publishes it to the group's members.
- Listing and viewing saved schedules, including saved warnings and current over-budget status.
- Recording Manual Mode planning starts, edits, intermediate violations and Saves for time-to-save measurement.
- Retrieving hourly rain forecasts from Open-Meteo as planning evidence.

### Out of Scope

- Agent Mode runs, candidate proposal and confirmation, and agent schedule generation and repair ([FEAT-006](../FEAT-006/feature.agenix.json)). FEAT-006 reuses the rules, drafts and Save defined here.
- Daily Agent Mode allowances ([FEAT-008](../FEAT-008/feature.agenix.json)) and the Evaluation Runner ([FEAT-007](../FEAT-007/feature.agenix.json)).
- Editing a saved group schedule and detecting conflicting shared updates ([FEAT-014](../FEAT-014/feature.agenix.json)).
- Revising a saved individual schedule. UJ-05 covers it, but no catalog feature delivers it yet. The stakeholder decided to keep it out of FEAT-004 and record it as a catalog gap. Until a feature delivers it, a saved schedule is read-only.
- Reporting scheduled stops ([FEAT-011](../FEAT-011/feature.agenix.json)).
- Setting the group budget and personal caps. FEAT-003 owns these, and this feature reads their current values.
- Deleting a saved schedule, sharing an individual schedule and copying a schedule into a new session.
- Using a member's visit history, interests or ratings in Manual Mode.
- Per-stop participant subsets, quantities above one of an option, a return leg to the starting point, a different starting point per day, and live place, routing or ride-hailing data.

## 3. Actors and Flow

### Actors

- **Creator:** An active member who starts a planning session. Only the creator can read, edit, cancel or save its draft. For a group trip, the creator is any eligible member of the group and need not be a trip participant.
- **Group member:** An eligible member of the group of a saved group schedule. Can list and view that schedule and its over-budget status.
- **Organizer:** The FEAT-003 group organizer. Has no extra planning authority. Their group budget changes can change over-budget status.
- **Ineligible requester:** A signed-out visitor, a pending or suspended account, a business account, an administrator, or a member without the required ownership or membership. Receives no planning authority.

### Preconditions

- Every planning operation requires a valid TripMind session for an account eligible under BR-001.
- A checked release MUST be active for operations that evaluate or change a trip, as FR-015 defines. A group trip requires a group whose group budget is set.

### Main Flow

1. Linh starts a Manual Mode session for her group "Saigon Weekend". She enters 12–13 December 2026 with daily hours of 08:00–21:00 and a starting point. TripMind selects all eligible members and shows the current group budget.
2. Linh deselects An, adds stops and arranges them by day. She sets each stop's time and duration and chooses priced options for herself and Minh. TripMind keeps the draft after every change, including across a reload.
3. TripMind evaluates the draft. It shows estimated spending for Linh and Minh, the total against the group budget, whether any participant exceeds the applicable cap, and every violation and warning.
4. Linh corrects a stop that overlaps a lunch break, reviews the spending and presses Save.
5. TripMind revalidates the exact submission with current data and limits. It stores the accepted schedule with any warnings and shows it to every eligible member of the group.
6. The organizer later lowers the group budget below the accepted total. Members viewing the saved schedule see it marked over budget.

An individual trip follows the same flow with Linh as the only participant and her own budget. Section 9 covers invalid inputs, unresolved costs, every schedule rule, draft privacy, rejected and repeated Saves, concurrent changes and over-budget status.

## 4. Business Rules

- **BR-001 (Planning eligibility):** Only an account that FEAT-001 currently treats as an active `Member` MAY start, read, edit, evaluate, cancel or save a planning session or read saved schedules. Signed-out visitors, pending and suspended accounts, business accounts and administrators MUST be denied. An account, role, group membership or participant assertion supplied by the caller MUST NOT confer authority.
  _(Source: PRD FR-14, FR-20, FEAT-001 account eligibility and FEAT-003 BR-001.)_
- **BR-002 (Trip scope):** A session's scope is fixed when it starts. It is either individual or group, and a group session names one group. An individual trip has exactly one participant, its creator. Any eligible member of a group MAY start a group session for that group. Each creator's sessions are independent.
  _(Source: PRD FR-05, Database Design under `planning_sessions`, and stakeholder decision on group creators.)_
- **BR-003 (Trip dates and daily hours):**
  - **Dates:** A trip MUST cover 1–7 consecutive local dates. The first date MUST be no earlier than the current local date and no later than 365 days after it. The current-date rule applies when a session starts, when the dates change, at each evaluation and at Save.
  - **Daily windows:** Each trip date MUST have exactly one daily window with an opening time from 00:00 to 23:59 in whole minutes and a later closing time. A window MAY extend past midnight into the next local date, but it MUST NOT exceed 24 hours or overlap the next date's window.
  - **Stops:** Every stop of a date MUST lie within that date's window.
  - **Civil time:** A trip date owns its window and its 12-stop limit. Opening periods, holiday status, the holiday calendar year and forecast hours use the civil date and time at which each part of a stop occurs, including after midnight in an overnight window.
    _(Source: PRD FR-05, Database Design under `schedule_revisions.day_windows`, and stakeholder bounds decision.)_
- **BR-004 (Starting point):** The starting point MUST be a place in the active checked release, because the travel-time matrix covers only those places. Each trip date begins at the starting point. No return leg is required.
  _(Source: PRD Checked Planning Data and Database Design under `travel_legs`.)_
- **BR-005 (Applicable budget):** Planning MUST NOT start without an applicable budget.
  - **Individual trip:** The creator enters a budget, which MUST be a whole number of VND from 1,000 to 1,000,000,000 inclusive.
  - **Group trip:** The budget is the group's current FEAT-003 group budget. TripMind reads it at each evaluation and at Save and never takes it from the creator. A group without a group budget MUST NOT start a session.
    _(Source: PRD FR-05, FR-12, SC-01, FEAT-003 BR-006 and stakeholder bounds decision.)_
- **BR-006 (Trip participants):**
  - **Selection:** The participants of a group trip MUST be a non-empty set of distinct members of the group. Each member added to the selection MUST be an eligible member under FEAT-003 BR-009 when added. A selected participant who later becomes ineligible is reported at evaluation and prevents Save until removed.
  - **Default:** A new group session MUST select every eligible member.
  - **Creator:** The creator MAY deselect themselves.
  - **Unavailable members:** A member shown as unavailable for trips MUST NOT be selectable.
  - **Privacy:** Selecting a participant gives the creator no access to that member's profile or personal cap.
    _(Source: PRD FR-05, Domain Model under Planning Request and Schedule, FEAT-003 BR-009, and stakeholder creator-participation decision.)_
- **BR-007 (Stops and selections):**
  - **Stops:** A stop visits one checked place on one trip date, with a start and end in whole local minutes and an end later than its start. A date MUST have at most 12 stops, and its stops MUST be in chronological order without overlap. The same place MAY appear at more than one stop.
  - **Attendance:** Every trip participant attends every stop.
  - **Selections:** For each participant and stop, the creator MAY select priced options of the stop's place. Each option is selected at most once per participant and stop, and at most one selected option may cover the visit.
  - **Draft state:** A draft MAY be incomplete, including empty. Evaluation reports a draft without stops as a violation under BR-017. It MAY also break the order and overlap rules above or BR-008–BR-015, and evaluation reports those breaks. FR-003 lists the structural conditions that reject an edit instead.
    _(Source: PRD FR-05, FR-10, Domain Model under Spending and Feasibility Rules, Database Design under `schedule_stop_options`, and stakeholder bounds decision.)_
- **BR-008 (Spending calculation):** The backend MUST calculate each participant's spending at each stop from the active release.
  - **Visit charge:** Use the price of the participant's selected option that covers the visit. If none is selected, use the place's established default visit charge, which may be verified free entry at 0 VND.
  - **Add-ons:** Add the price of every selected add-on.
  - **Totals:** A participant's estimate is the sum over all stops. A group trip's total is the sum of its participants' estimates.
  - **Authority:** Totals, prices or estimates supplied by the client MUST NOT determine any result.
    _(Source: PRD FR-05, CON-02, Database Design under `priced_options` and Schedule Review and Save.)_
- **BR-009 (Unresolved costs):** A stop has an unresolved cost for a participant when any of these holds:
  - the place has no established default visit charge and the participant has selected no option that covers the visit;
  - the participant has selected an option whose relationship to the visit charge is unresolved;
  - the participant has selected more than one option that covers the visit.

  Each case is a violation. The evaluation MUST still report the costs that can be calculated, and it MUST identify the unresolved stop and participant.
  _(Source: PRD FR-11, Domain Model under Unresolved costs, and Database Design under `priced_options`.)_

- **BR-010 (Spending limits):**
  - **Individual trip:** The participant's estimate MUST NOT exceed the individual budget.
  - **Group trip:** The total MUST NOT exceed the group budget. When an applicable cap exists, every participant's estimate MUST NOT exceed it, including participants without a cap of their own. When no participant has a cap, only the group budget applies.
  - **Members outside the trip:** Their caps and spending MUST NOT affect the calculation.
    _(Source: PRD FR-12, SC-01, Domain Model under Group budget and caps.)_
- **BR-011 (Checked references):** Every stop's place and every selected option MUST exist in the active release. Every selected option MUST belong to its stop's place. The starting point follows BR-004.
  _(Source: PRD FR-11.)_
- **BR-012 (Opening periods):** Each stop MUST fit entirely within one applicable opening period of its place on its date.
  - **Applicable periods:** These are the weekly periods for the civil weekday on which the stop occurs, plus any period from the previous civil date that extends past midnight. BR-014 modifies them on a public holiday.
  - **Breaks:** A stop MUST NOT span a break between periods.
  - **Closed days:** A weekday without periods is closed.
    _(Source: PRD FR-02, FR-11, Database Design under `place_opening_periods` and Schedule Review and Save.)_
- **BR-013 (Travel gaps):**
  - **First stop:** The time from a date's window opening to its first stop's start MUST cover the motorbike travel time from the starting point to that stop's place.
  - **Later stops:** The time from each stop's end to the next stop's start MUST cover the motorbike travel time between their places.
  - **Travel times:** These come from the active release's directed matrix. A gap equal to the travel time is sufficient.
    _(Source: PRD FR-11, Database Design under `travel_legs` and Schedule Review and Save.)_
- **BR-014 (Public holidays):** For each civil date on which a stop occurs, TripMind MUST use the active holiday calendar release for that date's year.
  - **Holiday with a verified exception:** A verified place-specific exception replaces the weekly periods for that place and date, including periods carried over from the previous day. An empty exception is a verified closure.
  - **Holiday without an exception:** Weekly periods apply with a **holiday hours unverified** warning for each affected stop.
  - **Date outside calendar coverage:** Weekly periods apply with a **holiday calendar unavailable** warning for that date.
  - **Date inside coverage that is not listed:** The date is not a holiday.
    _(Source: PRD FR-11, Database Design under Holiday Calendar Releases.)_
- **BR-015 (Rain):** The forecast horizon is the seven days after the evaluation instant.
  - **Rejection:** An outdoor stop MUST NOT overlap any clock hour within the horizon whose forecast rain probability is above 60% at the stop's place. A probability of exactly 60% is allowed. Stops and hours are half-open intervals, so a stop ending at 15:00 does not overlap the hour that starts at 15:00.
  - **Missing forecast:** When an outdoor stop overlaps an hour within the horizon with no forecast, including when the provider is unavailable, the stop is not rejected for that hour. It receives a **forecast unavailable** warning.
  - **Outside the horizon:** An outdoor stop entirely after the horizon has no rain check and no warning.
  - **Indoor stops:** They are not rain-checked.
    _(Source: PRD FR-13, System Design under Inputs and Rules, and Database Design under `schedule_revisions.weather_evidence`.)_
- **BR-016 (Draft privacy):** Only the creator MAY retrieve, list, edit, evaluate, cancel or save a planning session and its draft. For any other eligible member, including members of the same group, a request naming the session MUST be refused in the same way as a request for a session that does not exist. Requesters that BR-001 denies, including administrators, MUST be denied before any session lookup, so the denial reveals nothing about the session.
  _(Source: PRD FR-14, FR-20, NFR-04, and Domain Model under Save and Schedule Updates.)_
- **BR-017 (Save acceptance):** Save is the creator's explicit submission of the reviewed draft, inputs and estimates. TripMind MUST accept it only when all of these hold at the decision:
  - the session is open;
  - the draft has at least one stop, because Save submits a complete schedule;
  - the draft and inputs are the revisions the creator reviewed;
  - every participant is eligible;
  - every rule in BR-003–BR-015 passes against current evidence, limits and eligibility;
  - the recalculated estimates equal the reviewed estimates.

  Warnings do not prevent acceptance. They MUST be stored with the accepted schedule.
  _(Source: PRD FR-11, FR-14, FR-15, System Design under Validated Save and Shared Updates.)_

- **BR-018 (Save idempotency):** Each Save carries a creator-chosen Save key. A key is scoped to the creator across all of their sessions. A key is bound only when a Save with it is accepted. A rejected Save binds nothing, so the creator MAY reuse its key after correcting the draft.
  - **Same key, same submission:** A repeated Save of an accepted submission returns the original accepted schedule. It MUST NOT create another schedule or repeat sharing.
  - **Concurrent identical Saves:** They MUST commit at most one schedule, and each request that is not rejected returns that schedule.
  - **Same key, different submission:** When the key is bound to an accepted Save, a Save with a different submission MUST be rejected as a conflict.
  - **One Save per session:** A session MUST be saved at most once. A Save with a different key for an already saved session MUST be rejected and identify the saved schedule to the creator.
  - **Authorization first:** Every Save MUST be authorized before its key is resolved.
    _(Source: PRD FR-15, Database Design under `schedule_save_requests` and `schedules.session_id`, and System Design under Validated Save and Shared Updates.)_
- **BR-019 (Saved schedule access):**
  - **Individual schedule:** Only its creator MAY read it.
  - **Group schedule:** Only current eligible members of its group MAY read it, whether or not they are trip participants.
  - **Other requesters:** A request MUST be refused without revealing whether the schedule exists.
  - **Suspension:** A suspended creator's saved group schedule remains visible to eligible group members.
    _(Source: PRD FR-14, FR-20, Domain Model under Travel Groups.)_
- **BR-020 (Over-budget status):** A saved group schedule is **over budget** when either of these holds:
  - its accepted total exceeds the current group budget;
  - an accepted participant estimate exceeds the current applicable cap of its recorded participants.

  Otherwise it is within limits.
  - **Current values:** The applicable cap uses the current caps of recorded participants who are currently eligible members. A suspended participant's cap does not apply while they are suspended, as in FEAT-003 BR-008, and their accepted estimate still counts in the total.
  - **Individual schedules:** These have no over-budget status, because their budget changes only through a revision.
  - **Accepted revision:** A status change MUST NOT alter it.
    _(Source: PRD FR-04, FR-12, Domain Model under Travel Groups, System Design under Validated Save and Shared Updates, FEAT-003 BR-008.)_

- **BR-021 (Cap confidentiality):** No planning response, violation, warning, over-budget status, log or trace MAY return any of these:
  - a member's personal cap;
  - the applicable cap's value;
  - the amount by which an estimate exceeds the applicable cap;
  - which member holds the applicable cap.

  A cap violation or over-budget status MUST identify only the participants whose estimates exceed the applicable cap. Group views continue to show the FEAT-003 effective cap. Repeated evaluations with different participant selections can still narrow down a member's cap. The stakeholder accepted that remaining inference and decided not to show the applicable cap's value.
  _(Source: FEAT-003 BR-008 and NFR-002, Database Design under `schedule_participants`, PRD NFR-08, and stakeholder cap-visibility decision for FEAT-004.)_

- **BR-022 (Open sessions):** A creator MUST have at most 20 open planning sessions. Saved and cancelled sessions do not count toward this limit.
  _(Source: stakeholder bounds decision.)_

## 5. Functional Requirements

- **FR-001 (Start a session):** The backend MUST let an eligible creator start a Manual Mode session with a scope, trip dates, daily windows and a starting point. An individual trip also requires an individual budget, and a group trip requires its group.
  - **Group default:** A group session starts with every eligible member selected.
  - **Response:** It MUST return the session, its draft and input revisions, and the participant choices. The choices include eligible members with their default selection and unavailable members, as in FEAT-003 FR-010. The response MUST also return the applicable budget.
  - **Rejection:** The backend MUST reject the start, creating nothing, when an input violates BR-002–BR-006, the group has no budget or the creator has 20 open sessions.
  - **Group access:** A requester that BR-001 denies MUST be denied before any group lookup. An eligible member who names a group they do not belong to MUST be refused exactly as for a group that does not exist, as FEAT-003 BR-010 requires.

  _(Source: PRD FR-05, FR-12, BR-002–BR-006, BR-022.)_

- **FR-002 (Change trip inputs):** The creator MUST be able to change the dates, daily windows, starting point, individual budget and group participants of an open session under BR-003–BR-006. Scope and group MUST NOT change.
  - **Stops:** A change keeps existing stops, including stops that now fall outside the trip. The next evaluation reports those as violations.
  - **Removed participant:** Removing a participant discards their selections.
  - **Added participant:** An added participant starts with no selections.
  - **Validation scope:** A change validates only the values it changes, such as new dates or newly added participants. A previously accepted value that later fails is reported at evaluation and prevents Save until corrected. Examples are a first date that has passed or a participant who has been suspended.
  - **Rejection:** A rejected change MUST leave the inputs unchanged.

  _(Source: PRD FR-05, FR-10, Domain Model under Agent Run and Candidate Confirmation.)_

- **FR-003 (Edit the draft):** The creator MUST be able to add, remove, replace and reorder stops on any trip date. They MUST also be able to move stops between dates, change start times and durations, and change each participant's option selections. The UI supports reordering by drag and drop.
  - **Persistence:** Each accepted edit MUST be stored before it is acknowledged and MUST survive a reload.
  - **Stale revision:** An edit MUST name the draft revision it builds on. An edit based on a stale revision MUST be rejected with the current draft, so changes from another tab are not silently overwritten.
  - **Stop identity:** Moving a stop keeps its identity. Replacing a stop's place gives it a new identity and discards its selections.
  - **Rejected edits:** The backend MUST reject an edit and leave the draft unchanged when the edit would:
    - put more than 12 stops on a date;
    - place a stop on a date outside the session;
    - give a stop a time that is not a whole local minute, or an end that is not later than its start;
    - introduce a place or option ID that is not in the active release;
    - give selections to someone who is not a trip participant;
    - select the same option twice for one participant and stop.
  - **Stored violations:** Every other edit MUST be stored, and evaluation reports its violations. These include stops out of order or overlapping, stops outside a daily window, options of another place, unresolved costs, limits, opening periods, travel gaps, holidays and rain.
  - **Out-of-trip stops:** A stop outside the trip dates arises only when FR-002 changes the dates. It is kept and reported.
  - **Retired references:** A place or option already in the draft that a newly active release no longer contains is kept and reported under BR-011. It does not block unrelated edits.

  _(Source: PRD FR-10, FR-14, Database Design under `planning_sessions`.)_

- **FR-004 (Resume, list and cancel sessions):** The creator MUST be able to list their open sessions with pagination, most recently updated first. Each entry shows the scope, the group name for a group trip, the dates and the last update.
  - **Resume:** The creator MUST be able to reopen a session with its inputs, draft and a current evaluation. While no checked release is active, the read returns the inputs and draft and reports the evaluation as unavailable under FR-015.
  - **Cancel:** The creator MUST be able to cancel an open session. A cancelled session leaves the list, can no longer be edited or saved, and frees a slot under BR-022.

  _(Source: PRD FR-14, FR-20, Database Design under `planning_sessions`.)_

- **FR-005 (Evaluate the draft):** TripMind MUST evaluate an open session's current draft and inputs on request and after each accepted edit. The evaluation uses BR-008–BR-015, the active release, the active holiday calendars, the current forecast, current eligibility and the current limits.
  - **Contents:**
    - each participant's estimate per stop and in total, and the group total;
    - the applicable budget, and no cap value under BR-021;
    - each violation with its rule and the affected date, stop or participant;
    - each warning with its affected date or stop;
    - the release version used.
  - **Read-only:** Evaluation MUST NOT change saved schedules or limits.

  _(Source: PRD FR-05, FR-11–FR-13, CON-02, BR-008–BR-015.)_

- **FR-006 (Save):** The backend MUST accept a Save under BR-017. On acceptance it MUST, in one atomic step:
  - store the accepted schedule with its inputs, stops and selections;
  - store each participant's estimate and personal cap at acceptance, the applicable budget and the warnings;
  - store the checked release, holiday calendar releases and forecast evidence it used;
  - mark the session saved;
  - record the Save key result;
  - for a group trip, make the schedule visible to the group's eligible members.

  The response MUST return the saved schedule and its warnings. _(Source: PRD FR-11, FR-14, FR-15, Database Design under Schedule Review and Save.)_

- **FR-007 (Reject a Save):** The backend MUST reject a Save and leave saved data, limits and the session's inputs and draft unchanged in each of these cases:
  - **Access and session:** The requester is not eligible or not the creator. The session is missing or cancelled, or it was saved with a different Save key.
  - **Stale submission:** The submitted draft or input revision is stale.
  - **Participants:** A participant is no longer eligible.
  - **Rules:** Any rule is violated.
  - **Changed estimates:** The recalculated estimates differ from the reviewed estimates, for example after a price change in a newly active release. The rejection MUST return the revised evaluation for review.

  Each rejection MUST identify the failure or every violated rule. _(Source: PRD FR-15, BR-016–BR-018, System Design under Validated Save and Shared Updates.)_

- **FR-008 (Repeat a Save safely):** Repeated and concurrent Saves MUST follow BR-018. They MUST produce exactly one saved schedule and one publication per session. _(Source: PRD FR-15, BR-018.)_
- **FR-009 (List and view saved schedules):** TripMind MUST let a member list, with pagination, the saved schedules they can read under BR-019. The list contains their individual schedules and the group schedules of groups where they are currently eligible members, most recently saved first, and can be filtered by group. A filter naming a group where the requester is not an eligible member MUST return an empty page, the same as for a group that does not exist. A malformed group identifier MUST be rejected as an invalid filter.
  - **List entry:** Each entry shows the scope, the group name, the dates, the creator's display name and, for a group schedule, its over-budget status.
  - **Schedule view:**
    - the dates, daily windows, starting point, and each date's stops with places, times and every participant's selections;
    - each participant's display name and accepted estimate, and the total;
    - the budget at acceptance and the saved warnings;
    - the checked release version and the mode.
    - for a group schedule, the current group budget and the over-budget status.
  - **Excluded:** It MUST NOT show a personal cap stored at acceptance.

  _(Source: PRD FR-04, FR-11, FR-14, FR-20, BR-019–BR-021.)_

- **FR-010 (Show over-budget status):** Each read of a saved group schedule MUST derive its over-budget status from current values under BR-020. When the schedule is over budget, the response MUST identify which limit kinds are exceeded and which participants exceed the applicable cap, without its value or holder. These limit kinds are the group budget and the applicable cap. _(Source: PRD FR-04, FR-12, BR-020, BR-021.)_
- **FR-011 (Share one calculator and validator):** Evaluation, Save and FEAT-006's `compute_cost` and `validate_plan` tools MUST use one backend implementation of BR-008–BR-015, and so MUST the Evaluation Runner. The implementation receives its evidence as explicit inputs. Manual Mode MUST NOT have mode-specific spending or validation rules. _(Source: PRD FR-05, CON-02, System Design under Backend Component View.)_
- **FR-012 (Enforce access at the backend):** Direct requests MUST enforce BR-001, BR-016 and BR-019, including requests that supply another creator's session, another group or another member's identifier.
  - **Errors:** API errors MUST follow RFC 9457 and the HTTP Interface Conventions. A rule rejection MUST list every violation.
  - **Lists:** List operations MUST define pagination and invalid pagination or filter errors.

  _(Source: PRD FR-15, FR-20, HTTP Interface Conventions.)_

- **FR-013 (Apply concurrent changes consistently):** The backend MUST serialize each Save with concurrent changes to the same group's budget, caps and membership and to its participants' account eligibility. A Save accepted before such a change keeps its accepted revision and later reads show the resulting status under BR-020. A Save decided after such a change MUST be validated against the changed values. Concurrent edits to the same draft MUST be applied one at a time under FR-003. _(Source: PRD FR-04, FR-15, Domain Model under Save and Schedule Updates, FEAT-003 FR-012 and Technical Constraints.)_
- **FR-014 (Record planning events):** TripMind MUST record the Manual Mode events required by NFR-003. _(Source: PRD NFR-06, SC-04.)_
- **FR-015 (Unavailable release):** When no checked release is active, each of these MUST return a service-unavailable problem and change nothing: session start, an input change that sets a new starting point, a draft edit that introduces a place or option, evaluation and Save. Session lists, session reads and saved schedule lists and views MUST keep working, and a session read reports its evaluation as unavailable. A saved schedule is shown with its own accepted release. _(Source: FEAT-002 FR-007, Database Design under Release Publication and `schedule_revisions.checked_release_id`.)_

## 6. State Transitions

### Planning session

A session is `Open` from its start until it is saved or cancelled. `Saved` and `Cancelled` are terminal. Access rejections under FR-012 precede these guards and leave the state unchanged.

| From State         | Event                         | Guard                                                                               | Outcome                   | Observable Effect                                                                       |
| ------------------ | ----------------------------- | ----------------------------------------------------------------------------------- | ------------------------- | --------------------------------------------------------------------------------------- |
| None               | Creator starts a session      | Inputs satisfy BR-002–BR-006 and the creator has fewer than 20 open sessions        | Accepted → Open           | The session exists with an empty draft and, for a group, all eligible members selected. |
| None               | Creator starts a session      | An input is invalid, the group has no budget or 20 sessions are open                | Rejected → None           | The rejection identifies the reason. No session is created.                             |
| Open               | Creator edits the draft       | The edit names the current draft revision and is structurally valid                 | Accepted → Open           | The draft revision advances and the draft survives a reload.                            |
| Open               | Creator edits the draft       | The draft revision is stale                                                         | Rejected → Open           | The creator receives the current draft. Nothing is overwritten.                         |
| Open               | Creator changes inputs        | Inputs satisfy BR-003–BR-006                                                        | Accepted → Open           | The input revision advances. Stops are kept and re-evaluated.                           |
| Open               | Creator saves                 | BR-017 holds                                                                        | Accepted → Saved          | The schedule is stored and, for a group, visible to its eligible members.               |
| Open               | Creator saves                 | A rule fails, revisions are stale, estimates changed or a participant is ineligible | Rejected → Open           | The rejection identifies the failure or violations. Saved data is unchanged.            |
| Open               | Creator cancels               | Unconditional                                                                       | Accepted → Cancelled      | The session leaves the open list and frees a slot.                                      |
| Saved              | Save with the same key        | Same submission                                                                     | Accepted → Saved          | The original saved schedule is returned. Nothing is created or shared again.            |
| Saved              | Save                          | Different key, or the same key with a different submission                          | Rejected → Saved          | A conflict identifies the saved schedule. Nothing changes.                              |
| Saved or Cancelled | Edit, change inputs or cancel | Unconditional                                                                       | Rejected → Existing state | The session cannot be changed.                                                          |
| Cancelled          | Save                          | Unconditional                                                                       | Rejected → Cancelled      | The Save is rejected because the session is cancelled.                                  |

### Saved group schedule budget status

The status is derived on each read and has no stored transition. The accepted revision does not change.

| From State    | Event                                                                         | Guard                                                                           | Outcome          | Observable Effect                                                   |
| ------------- | ----------------------------------------------------------------------------- | ------------------------------------------------------------------------------- | ---------------- | ------------------------------------------------------------------- |
| Within limits | Group budget lowered, cap set or lowered, or a capped participant reactivated | The accepted total exceeds the budget or an estimate exceeds the applicable cap | → Over budget    | Viewers see the schedule over budget with the limit kinds exceeded. |
| Over budget   | Group budget raised, cap raised or cleared, or a capped participant suspended | No limit is exceeded                                                            | → Within limits  | Viewers see the schedule within limits.                             |
| Either        | A cap of a member outside the trip changes                                    | Unconditional                                                                   | → Existing state | The status is unchanged.                                            |

## 7. Non-Functional Requirements

### NFR-001: Automated planning verification

Automated suites MUST cover the FEAT-004 NFR-04 allocation:

- spending per participant;
- visit-charge replacement and add-ons;
- rejection of unresolved required or selected costs;
- every schedule rule in BR-011–BR-015, including holiday closures and every warning;
- manual edits and stale draft revisions;
- draft privacy;
- rejected Saves and repeated and concurrent Saves;
- participant defaults and eligibility;
- over-budget status after group budget and cap changes, including caps held outside the trip.

Unit and contract suites MUST run without external network calls. The NFR-03 allocation requires these validator, authorization and contract checks in required CI.

- **Source/Need:** PRD NFR-03, NFR-04, SC-01, the FEAT-004 quality allocations, Test Strategy TS-01, TS-02, TS-03, TS-09 and TS-13.
- **Assessment Basis:**
  - **Schedule rules:** Run TS-01 unit tests with fixed evidence and a controlled clock.
  - **Persistence:** Run TS-02 tests against disposable PostgreSQL 18 with a release imported from `hcm-r1` and controlled fixture releases.
  - **Concurrency:** Cover Save against budget, cap and eligibility changes, and concurrent identical Saves.
  - **Contract:** Run in-process HTTP contract tests for documented successes and RFC 9457 rejections, and validate the OpenAPI definition. Replace Open-Meteo with a controlled forecast.

### NFR-002: Draft, cap and schedule confidentiality

Draft, session and saved schedule responses MUST be excluded from shared caches. No response, log or trace MAY contain another member's personal cap or the applicable cap's value or holder. Logs, traces and planning events MUST exclude member names and email addresses. PRD NFR-08 applies unchanged.

- **Source/Need:** PRD FR-14, NFR-08, BR-016, BR-021, System Design under Access and Caching.
- **Assessment Basis:**
  - **Responses:** Inspect cache directives and representative creator, member and denied responses in contract tests with synthetic identities and caps.
  - **Telemetry:** Inspect retained logs, traces and events from the TS-03 suite.

### NFR-003: Manual Mode planning measurement

TripMind MUST record these Manual Mode events, each with its session, scope, mode and server time:

- **Planning start:** session creation, which is the start of the SC-04 measurement.
- **Edits:** each accepted draft edit and input change.
- **Violations:** each evaluation with violations, including the violated rules.
- **Save attempts:** each rejected Save, with its reason.
- **Accepted Save:** each accepted Save.

Events MUST carry no names, email addresses, caps or free text. They MUST be retrievable for the FEAT-007 time-to-save comparison.

- **Source/Need:** PRD NFR-06, SC-04, the FEAT-004 NFR-06 allocation, Domain Model under Context Relationships.
- **Assessment Basis:** Run a scripted Manual Mode journey in the TS-06 environment and confirm the recorded sequence, timing and absence of personal fields.

### NFR-004: Accessible, localized planner

The trip input form, the schedule editor, the spending review and saved schedule views MUST meet the applicable WCAG 2.2 AA criteria and the Global UI Design checks. This applies in Vietnamese and English and in both themes.

- **Reordering:** Drag-and-drop reordering MUST have an equivalent keyboard-operable control.
- **Status:** Violations, warnings and over-budget status MUST be announced as text, not by color alone.

- **Source/Need:** Test Strategy TS-07 and TS-08, [Global UI Design](../../blueprint/ui-design/README.md#accessibility-and-verification).
- **Assessment Basis:**
  - **Automated:** Run Chromium and axe checks at the widths, zoom and preferences in the Test Strategy.
  - **Manual:** Check keyboard-only reordering and screen-reader use of violations and spending manually.

### NFR-005: Real-boundary acceptance before exposure

Before public exposure, the release candidate MUST demonstrate UJ-04 and the participant and over-budget parts of UJ-02 through the browser and the HTTP API. It MUST use PostgreSQL seeded with `hcm-r1` and the published holiday calendars, real member sessions and the real Open-Meteo endpoint. The journeys are:

- an individual trip and a group trip planned, reloaded, corrected after a violation and saved;
- the saved group schedule seen by another member's session;
- a later budget change shown as over budget.

Before release authorization, unfinished behavior MUST stay confined to isolated development, CI or authorized release verification environments.

- **Source/Need:** PRD SC-01, SC-05, Test Strategy TS-06, TS-10 and TS-15, System Design FF-01.
- **Assessment Basis:**
  - **Record:** Record the tested revision, environment, release and calendar versions, and journey outcomes.
  - **Direct HTTP:** Exercise draft access by another member, Save without a session, repeated and concurrent Saves, and invalid Saves directly over HTTP with Postman CLI.
  - **Forecast:** Verify forecast coverage and the warning under a simulated provider outage.

## 8. Technical Constraints

- **Ownership:** Implement planning in a backend Itinerary Planning capability with the components named in System Design: Schedule Rules, Planning Evidence, Schedule Acceptance and Planning Persistence. Read peers only through their narrow operations:
  - group membership, eligibility, budget and caps through `groups.GroupPlanning` and the participant set through `groups.GroupTripParticipants`;
  - checked facts through the Place Discovery and Activity module.

  Do not read `places.VisitHistoryReader`. _(Source: System Design under Backend Component View, Codebase Design, FEAT-003 Technical Constraints.)_

- **Pure rules:** Schedule Rules MUST take explicit inputs and perform no database, network or clock access. The inputs are the draft, the trip inputs, release facts, calendar facts, forecast hours, limits and the evaluation instant. This lets Agent Mode tools and the Evaluation Runner reuse them with supplied evidence. _(Source: System Design under Backend Component View and Evaluation and Architecture Checks.)_
- **Persistence:** Use the approved `planning_sessions`, `schedules`, `schedule_revisions`, `schedule_participants`, `schedule_stops`, `schedule_stop_options`, `planning_calendar_uses` and `schedule_save_requests` boundaries. The data step MUST assess these:
  - the open-session limit;
  - the draft document version;
  - planning event storage;
  - whether `schedule_participants.personal_cap_vnd` needs protection beyond application rules;
  - the account-row lock order that serializes Save with suspension, consistent with FEAT-001 and FEAT-003 writers.

  _(Source: Database Design under Itinerary Planning.)_

- **Save transaction:** Validate outside the write transaction. Then, in one transaction:
  - reauthorize the creator;
  - resolve any Save replay;
  - lock the session and, for a group, the group row that serializes budget, cap and membership writes;
  - share-lock the creator's and participants' account rows in a consistent order, so a concurrent suspension is serialized with the Save;
  - recheck participant eligibility, budget, caps, the active releases and forecast freshness;
  - commit the schedule, first revision, participants, stops, options, evidence, Save replay result and session state together.

  `GroupPlanning` values MUST be rechecked under that lock. _(Source: System Design under Validated Save and Shared Updates, Database Design under Schedule Review and Save, FEAT-003 Technical Constraints under Group persistence, and the `GroupPlanning` operation contract.)_

- **Planning evidence:** Resolve the active checked release, one active holiday calendar release per covered year and hourly Open-Meteo forecasts at stop locations. A forecast MAY be reused while its freshness and coverage match. The data step MUST define the freshness window and the forecast location granularity. Hold the shared publication locks during acceptance. _(Source: System Design under Inputs and Rules and Release Publication.)_
- **Evaluation alignment:** The published evaluation request format and `eval.mjs` scorer are not in the repository. FEAT-007 MUST reconcile its validity definitions with BR-008–BR-015 before evaluation. A difference requires a change to this spec, not a runner-specific rule. _(Source: PRD NFR-02, FR-05.)_
- **Consumer contract:** Before consumers rely on them, document the planning operations in OpenAPI. They are:
  - session start, read, list and cancel;
  - input change;
  - draft edit;
  - evaluation;
  - Save;
  - saved schedule list and view.

  The contract covers creator-only access, draft revisions, the Save key, the revised-estimate rejection, violation and warning codes, pagination, cache behavior and RFC 9457 errors. _(Source: PRD FR-20 and HTTP Interface Conventions.)_

## 9. Acceptance Criteria

Times are local Ho Chi Minh City times. Unless a scenario states otherwise, the controlled clock reads 2026-12-07 10:00, a Monday, so the forecast horizon ends 2026-12-14 10:00. The rules use the following test facts. Opening hours, indoor or outdoor classification and travel times come from `hcm-r1`. Price classifications and the options marked as fixtures are controlled test facts, because the reviewed price evidence is not stored in the repository. The listed hours of p001, p002 and p015 are the same on Friday 2027-01-01 and Monday 2028-01-03, except that p002 is closed on Mondays. p017 is open 00:00–24:00 every day.

| Place | Name                                 | Indoor or Outdoor | Saturday Hours           | Default Visit Charge |
| ----- | ------------------------------------ | ----------------- | ------------------------ | -------------------- |
| p001  | War Remnants Museum                  | Indoor            | 07:30–17:30              | 60,000 VND           |
| p002  | Museum of Vietnamese History         | Indoor            | 08:00–11:30, 13:00–17:00 | 60,000 VND           |
| p015  | Saigon Notre-Dame Cathedral Basilica | Outdoor           | 08:00–11:00, 14:00–16:00 | Verified free, 0 VND |
| p017  | Nguyen Hue Walking Street            | Outdoor           | 00:00–24:00              | Verified free, 0 VND |
| p023  | Cu Chi Tunnels (Ben Dinh)            | Outdoor           | 07:00–17:00              | Not established      |

| Option  | Place | Price       | Visit Price Effect         |
| ------- | ----- | ----------- | -------------------------- |
| p002-m1 | p002  | 60,000 VND  | Covers the visit           |
| p002-m2 | p002  | 30,000 VND  | Covers the visit           |
| p015-m2 | p015  | 5,000 VND   | Add-on                     |
| p001-d1 | p001  | 25,000 VND  | Add-on (fixture)           |
| p023-k1 | p023  | 250,000 VND | Covers the visit (fixture) |
| p023-k2 | p023  | 35,000 VND  | Unresolved (fixture)       |

Motorbike travel times: p017 to p001 takes 8 minutes, p001 to p017 takes 8 minutes, p001 to p002 takes 8 minutes, p002 to p015 takes 7 minutes and p001 to p015 takes 7 minutes.

```gherkin
Feature: Manual Itineraries and Validated Save
  Creators build individual or group schedules by hand, review checked spending per participant and save only valid schedules.

  Background:
    Given Linh, Minh, An and Bao are active members
    And Linh organizes the group "Saigon Weekend" with members Linh, Minh and An and a group budget of 3,000,000 VND
    And Bao is not a member of that group

  Rule: BR-001 and BR-002 Planning eligibility and scope

    @AC-001
    Scenario: Start an individual session
      When Linh starts an individual Manual Mode session for 2026-12-12 to 2026-12-13 with daily hours 08:00–21:00, starting point p017 and a budget of 1,000,000 VND
      Then the session is open with an empty draft
      And Linh is its only participant with an applicable budget of 1,000,000 VND

    @AC-002
    Scenario: Any group member starts a group session with every eligible member selected
      When Minh starts a group Manual Mode session for "Saigon Weekend"
      Then the session is open with Linh, Minh and An selected as participants
      And the applicable budget is the group budget of 3,000,000 VND

    @AC-003
    Scenario Outline: Deny session starts to ineligible requesters
      Given a requester who is <requester>
      When the requester attempts to start a group Manual Mode session for <group>
      Then <outcome>
      And no session is created

      Examples:
        | requester              | group                       | outcome                                                       |
        | signed out             | "Saigon Weekend"            | the request is denied for its role before any group lookup    |
        | a suspended member     | "Saigon Weekend"            | the request is denied for its role before any group lookup    |
        | a business account     | "Saigon Weekend"            | the request is denied for its role before any group lookup    |
        | an administrator       | "Saigon Weekend"            | the request is denied for its role before any group lookup    |
        | Bao, outside the group | "Saigon Weekend"            | the request is refused exactly as for an unknown group        |
        | Bao, outside the group | a group that does not exist | the request is refused exactly as for an unknown group        |

    @AC-004
    Scenario: A group without a budget cannot start a session
      Given Minh organizes the group "No Budget" with no group budget
      When Minh attempts to start a group Manual Mode session for "No Budget"
      Then the request is rejected because the group has no budget
      And no session is created

  Rule: BR-003 and BR-005 Trip inputs and budget

    @AC-005
    Scenario Outline: Reject invalid trip inputs
      When Linh attempts to start an individual session with <input>
      Then the request is rejected with problem details identifying the invalid input
      And no session is created

      Examples:
        | input                                                       |
        | dates 2026-12-06 to 2026-12-07, starting before today       |
        | dates 2026-12-12 to 2026-12-19, covering 8 dates            |
        | a first date of 2027-12-08, more than 365 days ahead        |
        | a daily window that opens at 21:00 and closes at 08:00 on the same date |
        | a daily window of 08:00–08:01 the next day, longer than 24 hours |
        | dates 2026-12-12 to 2026-12-13 with a window of 18:00–03:00 the next day on 2026-12-12 and a window opening at 02:00 on 2026-12-13 |
        | a budget of 999 VND                                         |
        | a budget of 1,000,000,001 VND                               |
        | a starting point that is not in the active release          |

    @AC-006
    Scenario Outline: Accept trip inputs at their bounds
      When Linh starts an individual session with <input>
      Then the session is open with that input

      Examples:
        | input                                               |
        | dates 2026-12-07 to 2026-12-07, starting today      |
        | dates 2026-12-12 to 2026-12-18, covering 7 dates    |
        | a first date of 2027-12-07, 365 days ahead          |
        | a daily window of 18:00 to 02:00 the next day       |
        | a budget of 1,000 VND                               |
        | a budget of 1,000,000,000 VND                       |

    @AC-007
    Scenario: The group budget is read at each evaluation, not entered
      Given Minh has an open group session for "Saigon Weekend"
      When Linh changes the group budget to 2,500,000 VND
      And Minh's draft is evaluated
      Then the applicable budget is 2,500,000 VND
      And a group session start or input change that supplies a budget is rejected

    @AC-008
    Scenario: Change trip inputs and keep the draft
      Given Linh's individual session for 2026-12-12 to 2026-12-13 has a stop at p001 on 2026-12-13
      When Linh changes the dates to 2026-12-12 only
      Then the stop on 2026-12-13 is kept in the draft
      And the evaluation reports an outside-trip-dates violation for it

  Rule: BR-006 Trip participants

    @AC-009
    Scenario: The creator may deselect themselves
      Given Minh has an open group session for "Saigon Weekend"
      When Minh deselects himself
      Then the participants are Linh and An
      And Minh's spending and cap are excluded from the evaluation

    @AC-010
    Scenario Outline: Reject an invalid participant selection
      Given An's account was suspended before Linh started her group session for "Saigon Weekend", so An is unavailable and not selected
      When Linh selects <participants>
      Then the change is rejected with problem details
      And the participants are unchanged

      Examples:
        | participants        |
        | no one              |
        | Linh and Bao        |
        | Linh and An         |
        | Linh and Linh       |

    @AC-011
    Scenario: A participant removed from the trip loses their selections
      Given Linh's group session selects p002-m2 for Minh at a stop at p002
      When Linh removes Minh from the participants
      And later adds Minh again
      Then Minh has no selections at that stop
      And Minh is charged the default visit charge of 60,000 VND there

    @AC-059
    Scenario: A participant suspended during planning is reported, not a blocker for other input changes
      Given Linh's open group session for "Saigon Weekend" selects Linh, Minh and An
      And An's account is then suspended
      When Linh changes the daily window of 2026-12-12 to 09:00–20:00
      Then the change is accepted
      And the evaluation reports An as an ineligible participant
      And a Save of the draft is rejected identifying the ineligible participant
      When Linh removes An from the participants
      And Linh saves the otherwise valid draft
      Then the schedule is saved

  Rule: BR-007, BR-016 and FR-003 Draft editing and privacy

    @AC-012
    Scenario: Edits persist across a reload
      Given Linh has an open individual session
      When Linh adds a stop at p001 from 09:00 to 10:30 on 2026-12-12
      And moves it to start at 09:30
      And reloads the planner
      Then her draft shows the stop at p001 from 09:30 to 11:00 on 2026-12-12

    @AC-013
    Scenario: An edit based on a stale draft revision is rejected
      Given Linh's draft is at revision 4
      And Linh stored an edit from another tab, so the draft is at revision 5
      When Linh submits an edit based on revision 4
      Then the edit is rejected as stale
      And Linh receives the draft at revision 5 unchanged

    @AC-014
    Scenario: Add, replace, reorder and remove stops
      Given Linh's draft on 2026-12-12 has stops at p001 and then p002
      When Linh reorders them so p002 comes first
      And replaces the place of the p001 stop with p015
      And removes the p002 stop
      Then the draft on 2026-12-12 has one stop, at p015, with a new stop identity and no selections

    @AC-015
    Scenario: A draft that violates rules is still kept
      Given Linh has an open individual session
      When Linh adds a stop at p002 from 11:00 to 12:00 on 2026-12-12
      Then the draft keeps the stop
      And the evaluation reports an opening period violation

    @AC-016
    Scenario: A date accepts at most 12 stops
      Given Linh's draft has 12 stops on 2026-12-12
      When Linh adds a 13th stop on 2026-12-12
      Then the edit is rejected
      And the draft still has 12 stops on that date

    @AC-017
    Scenario Outline: Nobody else can reach a draft
      Given Linh has an open group session for "Saigon Weekend"
      When <requester> requests that session's <operation> by its identifier
      Then <outcome>
      And the draft is unchanged

      Examples:
        | requester            | operation | outcome                                                          |
        | Minh, a group member | draft     | the request is refused as if the session does not exist          |
        | Minh, a group member | edit      | the request is refused as if the session does not exist          |
        | Minh, a group member | Save      | the request is refused as if the session does not exist          |
        | Bao                  | draft     | the request is refused as if the session does not exist          |
        | an administrator     | draft     | the request is denied for its role before any session lookup     |

    @AC-018
    Scenario: List, resume and cancel open sessions
      Given Linh has open sessions S1, updated yesterday, and S2, updated today
      When Linh lists her open sessions with a page size of 1
      Then the first page contains S2 and a way to request the next page
      When Linh resumes S1
      Then she sees S1's inputs, draft and a current evaluation
      When Linh cancels S2
      Then S2 no longer appears in her open sessions
      And an edit or Save of S2 is rejected because it is cancelled

    @AC-019
    Scenario: A creator can have at most 20 open sessions
      Given Linh has 20 open sessions
      When Linh starts another session
      Then the request is rejected because the open session limit is reached
      When Linh cancels one open session
      And Linh starts another session
      Then the new session is open

  Rule: BR-008 Spending calculation

    @AC-020
    Scenario: Charge the default visit charge once and add selected add-ons
      Given Linh's individual draft on 2026-12-12 has a stop at p001 with p001-d1 selected and a stop at p015 with p015-m2 selected
      When the draft is evaluated
      Then Linh's estimate is 60,000 + 25,000 + 0 + 5,000 = 90,000 VND

    @AC-021
    Scenario: An option that covers the visit replaces the default charge
      Given Linh's group draft has a stop at p002 with participants Linh and Minh
      And Minh selects p002-m2 and Linh selects nothing
      When the draft is evaluated
      Then Linh's estimate for that stop is 60,000 VND
      And Minh's estimate for that stop is 30,000 VND, not 90,000 VND
      And the group total for that stop is 90,000 VND

    @AC-022
    Scenario: A place without a default charge is calculable through an option that covers the visit
      Given Linh's individual draft has a stop at p023 with p023-k1 selected
      When the draft is evaluated
      Then Linh's estimate for that stop is 250,000 VND
      And there is no unresolved cost violation

    @AC-023
    Scenario: Client-supplied totals do not affect the result
      Given Linh's individual draft whose estimate is 90,000 VND
      When Linh submits a Save whose reviewed estimate claims 50,000 VND
      Then the Save is rejected with the revised evaluation showing 90,000 VND
      And no schedule is saved

  Rule: BR-009 Unresolved costs

    @AC-024
    Scenario Outline: Reject unresolved costs
      Given Linh's individual draft has a stop at <place> with <selection>
      When the draft is evaluated
      Then the evaluation reports an unresolved cost for Linh at that stop
      And a Save of the draft is rejected with that violation

      Examples:
        | place | selection                  |
        | p023  | no options                 |
        | p023  | p023-k1 and p023-k2        |
        | p002  | p002-m1 and p002-m2        |

  Rule: BR-010 Spending limits

    @AC-025
    Scenario Outline: Apply individual and group limits
      Given <setup>
      When the draft is evaluated
      Then <result>

      Examples:
        | setup                                                                                                   | result                                                         |
        | Linh's individual budget is 100,000 VND and her estimate is 100,000 VND                                 | there is no spending violation                                 |
        | Linh's individual budget is 100,000 VND and her estimate is 100,001 VND                                 | the individual budget is exceeded                              |
        | the group total of Linh, Minh and An is 3,000,001 VND and no one has a cap                              | the group budget is exceeded                                   |
        | Minh's cap is 800,000 VND, Linh has no cap and Linh's estimate is 850,000 VND                           | Linh's estimate exceeds the applicable cap |
        | Minh's cap is 800,000 VND and An's is 600,000 VND, and every estimate is at most 600,000 VND            | there is no spending violation                                 |

    @AC-026
    Scenario: A lower cap held by a member outside the trip is ignored
      Given An's cap is 300,000 VND and Minh's cap is 900,000 VND
      And Linh's group draft has participants Linh and Minh, each with an estimate of 850,000 VND
      When the draft is evaluated
      Then there is no spending violation
      And the evaluation shows no cap value

    @AC-027
    Scenario: Spending violations never attribute a cap
      Given Minh's cap is 800,000 VND and Linh's estimate is 850,000 VND in Linh's group draft
      When Linh evaluates the draft
      Then the response reports that Linh's estimate exceeds the applicable cap
      And no response to Linh contains the cap value, the excess amount or the member who set the cap

  Rule: BR-011, BR-012 and BR-013 Feasibility

    @AC-028
    Scenario Outline: A stop must fit one opening period of its place
      Given Linh's individual draft has a stop at <place> from <start> to <end> on Saturday 2026-12-12
      When the draft is evaluated
      Then <result>

      Examples:
        | place | start | end   | result                                    |
        | p002  | 08:15 | 11:30 | there is no opening period violation      |
        | p002  | 11:00 | 12:00 | an opening period violation is reported   |
        | p002  | 13:00 | 14:00 | there is no opening period violation      |
        | p015  | 10:30 | 11:15 | an opening period violation is reported   |
        | p001  | 17:00 | 17:45 | an opening period violation is reported   |

    @AC-029
    Scenario Outline: Gaps must cover motorbike travel time
      Given Linh's individual draft has starting point p017 and a daily window of 08:00–21:00 on 2026-12-12
      And the draft on 2026-12-12 has a stop at p001 from <first start> to 09:30 and then a stop at p002 starting at <second start>
      When the draft is evaluated
      Then <result>

      Examples:
        | first start | second start | result                                                       |
        | 08:08       | 09:38        | there is no travel gap violation                             |
        | 08:05       | 09:38        | a travel gap violation from the starting point is reported   |
        | 08:08       | 09:35        | a travel gap violation between p001 and p002 is reported     |

    @AC-030
    Scenario Outline: Stops must stay inside the trip and its daily windows
      Given Linh's individual session covers 2026-12-12 with a daily window of 08:00–17:00
      And the draft has <stop>
      When the draft is evaluated
      Then the evaluation reports <violation>

      Examples:
        | stop                                                                 | violation                                 |
        | a stop at p001 from 16:30 to 17:15                                   | an outside-daily-window violation         |
        | a stop at p017 from 07:00 to 07:30                                   | an outside-daily-window violation         |
        | a stop kept on 2026-12-13 after the dates changed to 2026-12-12 only | an outside-trip-dates violation           |

    @AC-031
    Scenario: An option retired by a newly active release is reported
      Given Linh's draft was built on release R1
      And release R2 becomes active without p002-m2
      When Linh's draft that selects p002-m2 is evaluated
      Then the evaluation reports that p002-m2 is not in the active release
      And a Save of the draft is rejected

    @AC-032
    Scenario: An option must belong to its stop's place
      When Linh submits a draft that selects p015-m2 at a stop at p001
      Then the evaluation reports that the option does not belong to the stop's place

  Rule: BR-014 Public holidays

    @AC-033
    Scenario: A verified holiday closure rejects the stop
      Given 2027-01-01 is a public holiday in the active calendar
      And p002 has a verified closure on 2027-01-01
      When Linh's draft with a stop at p002 on 2027-01-01 is evaluated
      Then an opening period violation reports that p002 is closed for the holiday

    @AC-034
    Scenario: Verified holiday hours replace weekly hours
      Given 2027-01-01 is a public holiday in the active calendar
      And p001 has verified holiday hours of 08:00–12:00 on 2027-01-01
      When Linh's draft has a stop at p001 from 13:00 to 14:00 on 2027-01-01
      Then an opening period violation is reported
      When Linh moves the stop to 09:00–10:00
      Then there is no opening period violation and no holiday warning for that stop

    @AC-035
    Scenario: Unverified holiday hours are saved with a warning that group members see
      Given 2027-01-01 is a public holiday in the active calendar
      And p015 has no verified holiday hours for 2027-01-01
      And Minh's valid group draft for "Saigon Weekend" with participants Linh and Minh has a stop at p015 from 09:00 to 10:00 on 2027-01-01
      When Minh saves the draft
      Then the schedule is saved with a holiday hours unverified warning for that stop
      And An, a group member who is not a participant, sees the warning when viewing the saved schedule

    @AC-036
    Scenario: A date outside calendar coverage is saved with a warning
      Given the controlled clock reads 2027-12-20 10:00
      And no holiday calendar release covers 2028
      And Linh's valid individual draft has a stop at p001 on 2028-01-03
      When Linh saves the draft
      Then the schedule is saved with a holiday calendar unavailable warning for 2028-01-03

    @AC-056
    Scenario: A stop after midnight uses the civil date for holiday rules
      Given Linh's valid individual draft covers 2026-12-31 with starting point p001 and a daily window of 18:00 to 02:00 the next day
      And the draft has a stop at p017 from 00:30 to 01:00 in that window
      And 2027-01-01 is a public holiday in the active calendar release VN-2027-r1
      And p017 has no verified holiday hours for 2027-01-01
      When Linh saves the draft
      Then the schedule is saved with a holiday hours unverified warning for that stop on 2027-01-01
      And the acceptance evidence records VN-2027-r1

  Rule: BR-015 Rain

    @AC-037
    Scenario Outline: Reject outdoor stops in rainy forecast hours
      Given the forecast for 2026-12-12 at the relevant place is 70% from 14:00 to 15:00 and 60% from 15:00 to 16:00
      And Linh's individual draft has a stop at <place> from <start> to <end> on 2026-12-12
      When the draft is evaluated
      Then <result>

      Examples:
        | place | start | end   | result                         |
        | p015  | 14:30 | 15:00 | a rain violation is reported   |
        | p015  | 15:00 | 15:45 | there is no rain violation     |
        | p001  | 14:00 | 15:00 | there is no rain violation     |

    @AC-038
    Scenario: A missing in-horizon forecast is a warning, not a rejection
      Given the forecast provider is unavailable
      And Linh's otherwise valid individual draft has a stop at p017 from 18:00 to 19:00 on 2026-12-12
      When Linh saves the draft
      Then the schedule is saved with a forecast unavailable warning for that stop

    @AC-039
    Scenario: Stops beyond the forecast horizon are not rain-checked
      Given Linh's otherwise valid individual draft has a stop at p017 on 2026-12-20
      When the draft is evaluated
      Then there is no rain violation and no forecast warning for that stop

  Rule: BR-017 Save acceptance

    @AC-040
    Scenario: Save a valid group schedule and publish it to the group
      Given Minh's group draft for "Saigon Weekend" with participants Linh and Minh passes every rule
      When Minh saves the draft after reviewing its estimates
      Then the schedule is saved with Linh's and Minh's accepted estimates
      And Linh, Minh and An can each view the saved schedule
      And Bao cannot view it
      And Minh's session is saved and can no longer be edited

    @AC-041
    Scenario: A changed price requires review before Save
      Given Linh's individual draft on 2026-12-12 has a stop at p001 with p001-d1 selected and a stop at p015 with p015-m2 selected
      And Linh reviewed an estimate of 90,000 VND on release R1
      And release R2 becomes active with p001-d1 at 30,000 VND
      When Linh saves with the reviewed estimate of 90,000 VND
      Then the Save is rejected with a revised estimate of 95,000 VND
      And no schedule is saved
      When Linh saves again with the reviewed estimate of 95,000 VND
      Then the schedule is saved

    @AC-042
    Scenario Outline: Reject a Save and leave saved data unchanged
      Given <setup>
      When Linh submits the Save
      Then the Save is rejected identifying <reason>
      And no schedule is saved and the session's draft is unchanged

      Examples:
        | setup                                                                     | reason                       |
        | the Save names a session that does not exist                              | the missing session          |
        | Linh's draft has a travel gap violation and an unresolved cost            | both violated rules          |
        | Linh's Save names draft revision 4 while the draft is at revision 5       | the stale draft revision     |
        | Minh, a selected participant, was suspended after the draft was evaluated | the ineligible participant   |

    @AC-043
    Scenario: A budget lowered before Save is applied at Save
      Given Minh's group draft has a total of 2,800,000 VND and passed evaluation under a group budget of 3,000,000 VND
      When Linh lowers the group budget to 2,500,000 VND
      And Minh saves the draft
      Then the Save is rejected because the group budget is exceeded
      And no schedule is saved

    @AC-060
    Scenario: A draft without stops cannot be saved
      Given Linh has an open individual session with no stops
      When the draft is evaluated
      Then the evaluation reports that the schedule has no stops
      And a Save of the draft is rejected with that violation
      And no schedule is saved

  Rule: BR-018 Save idempotency

    @AC-044
    Scenario: Repeating a Save returns the original result
      Given Linh saved her valid group draft for "Saigon Weekend" with Save key K1
      When Linh repeats the same Save with key K1
      Then she receives the same saved schedule
      And exactly one schedule exists for the session
      And the group sees it once

    @AC-045
    Scenario: Concurrent identical Saves create one schedule
      Given Linh's group draft is valid
      When Linh submits the same Save with key K1 twice at the same time
      Then both requests return the same saved schedule
      And exactly one schedule exists for the session

    @AC-046
    Scenario Outline: Reject conflicting Saves
      Given Linh saved her draft with Save key K1
      When Linh submits <save>
      Then the Save is rejected as a conflict
      And the saved schedule is unchanged

      Examples:
        | save                                              |
        | key K1 with a different submission                |
        | key K2 for the same, already saved session        |
        | key K1 for a different session of Linh's          |

    @AC-057
    Scenario: A key used by a rejected Save can be reused after a correction
      Given Linh's individual draft has a travel gap violation
      When Linh submits a Save with key K1
      Then the Save is rejected with the travel gap violation
      When Linh fixes the travel gap
      And Linh submits a Save of the corrected draft with key K1
      Then the schedule is saved

  Rule: BR-019 Saved schedule access

    @AC-047
    Scenario Outline: Deny saved schedules to requesters without access
      Given Linh saved an individual schedule I and Minh saved a group schedule G for "Saigon Weekend"
      When <requester> requests <schedule> by its identifier
      Then the request is refused without revealing whether the schedule exists

      Examples:
        | requester            | schedule |
        | Minh                 | I        |
        | Bao                  | G        |
        | An after suspension  | G        |
        | an administrator     | G        |

    @AC-048
    Scenario: List readable saved schedules with pagination
      Given Linh has two individual schedules and "Saigon Weekend" has one saved group schedule
      And Bao has an individual schedule
      When Linh lists her saved schedules with a page size of 2
      Then the first page contains 2 schedules and a way to request the next page
      And the pages together contain exactly Linh's 2 individual schedules and the group schedule
      And no page contains Bao's schedule

    @AC-049
    Scenario Outline: Handle invalid and inaccessible saved schedule list input
      When Linh lists her saved schedules with <input>
      Then <result>

      Examples:
        | input                                       | result                                                                     |
        | a page size of 0                            | the request is rejected with problem details identifying the invalid parameter |
        | a malformed group filter                    | the request is rejected with problem details identifying the invalid filter    |
        | a filter naming Bao's group                 | the response is an empty page                                              |
        | a filter naming a group that does not exist | the response is an empty page                                              |

  Rule: BR-020 and BR-021 Over-budget status

    @AC-050
    Scenario: A lower group budget shows the schedule as over budget
      Given a saved group schedule for "Saigon Weekend" has participants Linh, Minh and An with accepted estimates of 900,000 VND each
      When Linh lowers the group budget to 2,500,000 VND
      Then members viewing the schedule see it over budget because the group budget is exceeded
      And the accepted estimates and the budget at acceptance are unchanged
      When Linh raises the group budget to 3,000,000 VND
      Then members see the schedule within limits

    @AC-051
    Scenario: A new participant cap shows the schedule as over budget without attribution
      Given a saved group schedule for "Saigon Weekend" has participants Linh, Minh and An with accepted estimates of 900,000 VND each
      When Minh sets his cap to 800,000 VND
      Then members see the schedule over budget because Linh, Minh and An exceed the applicable cap
      And no response contains the cap value or names Minh as the member who set it

    @AC-052
    Scenario Outline: Some limit changes do not make a schedule over budget
      Given a saved group schedule for "Saigon Weekend" has participants Linh and Minh with accepted estimates of 900,000 VND each
      And An's cap is 2,000,000 VND
      When <change>
      Then members see the schedule within limits

      Examples:
        | change                                                    |
        | An, who is outside the trip, lowers her cap to 300,000 VND |
        | Minh sets his cap to 900,000 VND                          |

    @AC-053
    Scenario: A suspended participant's cap does not apply while they are suspended
      Given a saved group schedule has participants Linh, Minh and An with accepted estimates of 900,000 VND each
      And An's cap is 800,000 VND, so members see the schedule over budget
      When An's account is suspended
      Then Linh and Minh see the schedule within limits
      And the accepted total still includes An's estimate
      When An's account is reactivated
      Then members see the schedule over budget again

    @AC-054
    Scenario: A Save and a concurrent budget change are applied one at a time
      Given Minh's valid group draft has a total of 2,800,000 VND under a group budget of 3,000,000 VND
      When Minh saves while Linh lowers the group budget to 2,500,000 VND at the same time
      Then the outcome is either a Save rejected because the group budget is exceeded or a saved schedule that members see over budget
      And no saved schedule is shown within limits under a group budget of 2,500,000 VND

  Rule: FR-015 Unavailable release

    @AC-058
    Scenario: Planning writes pause while no checked release is active
      Given Linh has an open individual session and a saved individual schedule
      And no checked release is active
      When Linh starts a session, evaluates her draft or saves it
      Then each request returns a service-unavailable problem and changes nothing
      And Linh can still list and read her open sessions and view her saved schedule with its accepted release

  Rule: FR-014 Planning events

    @AC-055
    Scenario: Record the Manual Mode events for time-to-save measurement
      When Linh starts a session, adds two stops, evaluates a draft with a travel gap violation, fixes it and saves
      Then events record the planning start, both edits and the fix, the evaluation with its violated rule, and the accepted Save in order with server times
      And no event contains a name, email address or cap
```

### Coverage

| Acceptance ID         | Covers                                                          | Observable Outcome                                                                                                                              |
| --------------------- | --------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------- |
| AC-001, AC-002        | BR-002, BR-005, BR-006, FR-001, Session: None → Open            | Individual and group sessions start with the right participants and applicable budget.                                                          |
| AC-003, AC-004        | BR-001, BR-002, BR-005, FR-001, FR-012, Session: rejected start | Role-ineligible requesters are denied before lookup, non-members see an unknown group, and groups without a budget cannot start planning.       |
| AC-005, AC-006        | BR-003, BR-004, BR-005, FR-001                                  | Invalid dates, windows, budgets and starting points are rejected, and values at the bounds are accepted.                                        |
| AC-007                | BR-005, FR-005                                                  | The group budget is read live, not entered.                                                                                                     |
| AC-008                | BR-003, FR-002, Session: input change                           | Input changes keep the draft and re-evaluate it against the revised inputs.                                                                     |
| AC-009–AC-011, AC-059 | BR-006, FR-002                                                  | Participant selection defaults, eligibility, self-deselection and discarded selections behave as specified.                                     |
| AC-012–AC-016         | BR-007, FR-003, Session: edit rows                              | Manual edits persist, stale revisions are rejected, invalid drafts are kept and the stop limit holds.                                           |
| AC-017                | BR-001, BR-016, FR-012                                          | Other members get a not-found refusal and role-ineligible requesters are denied before lookup.                                                  |
| AC-018, AC-019        | BR-022, FR-004, Session: Open → Cancelled                       | Open sessions are listed, resumed and cancelled, with at most 20 open per creator.                                                              |
| AC-020–AC-023         | BR-008, FR-005, FR-011                                          | Spending uses the visit charge once, replacement options and add-ons, and ignores client totals.                                                |
| AC-024                | BR-009, FR-007                                                  | Missing visit charges, unresolved options and multiple visit-covering options prevent Save.                                                     |
| AC-025–AC-027         | BR-010, BR-021, FR-005                                          | Individual, group and applicable cap limits apply to participants only, without revealing cap values or holders.                                |
| AC-028–AC-032         | BR-003, BR-011, BR-012, BR-013, FR-005                          | Opening periods, breaks, travel gaps from the starting point, daily windows and checked references are enforced.                                |
| AC-033–AC-036, AC-056 | BR-003, BR-014, BR-017, FR-006, FR-009                          | Holiday closures and hours apply, and unverified holiday hours or calendar gaps are saved as visible warnings.                                  |
| AC-037–AC-039         | BR-015, FR-005, FR-006                                          | Outdoor stops in rain above 60% are rejected, missing forecasts warn and out-of-horizon dates are not rain-checked.                             |
| AC-040                | BR-017, BR-019, FR-006, Session: Open → Saved                   | A valid Save stores the schedule and publishes it to every eligible group member.                                                               |
| AC-041–AC-043, AC-060 | BR-017, FR-007, FR-013, Session: rejected Save row              | Changed prices require review, invalid or stale Saves are rejected, and limits are rechecked at Save.                                           |
| AC-044–AC-046, AC-057 | BR-018, FR-008, Session: Saved rows                             | Repeated and concurrent Saves create one schedule, and conflicting keys are rejected.                                                           |
| AC-047–AC-049         | BR-019, FR-009, FR-012                                          | Saved schedules are readable only by their creator or group members, with paginated lists and filters that reveal no other group.               |
| AC-050–AC-053         | BR-020, BR-021, FR-010, Budget status rows                      | Budget and cap changes change over-budget status without attribution, caps outside the trip are ignored and suspended participants' caps lapse. |
| AC-054                | FR-013                                                          | Concurrent Save and budget changes never leave an unflagged over-budget schedule.                                                               |
| AC-055                | FR-014, NFR-003                                                 | Manual Mode events are recorded for time-to-save measurement without personal data.                                                             |
| AC-058                | FR-015                                                          | Without an active release, planning writes return service unavailable while reads and saved views keep working.                                 |

## 10. References

| Artifact / Section                                                                                                                                                                                                                                                                                                                                            | Role                                                                                                          |
| ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------- |
| [FEAT-004 feature record](feature.agenix.json)                                                                                                                                                                                                                                                                                                                | Scope, pinned source revisions and quality allocations.                                                       |
| [PRD Planning and Spending](../../PRD.md#planning-and-spending), [Save, Sharing and Feedback](../../PRD.md#save-sharing-and-feedback), [Accounts and Discovery](../../PRD.md#accounts-and-discovery) and [Social and Administrative Controls](../../PRD.md#social-and-administrative-controls)                                                                | FR-04, FR-05, FR-10–FR-15 and FR-20.                                                                          |
| [PRD User Journeys](../../PRD.md#4-user-journeys), [Agent and Data Constraints](../../PRD.md#6-agent-and-data-constraints) and [Checked Planning Data](../../PRD.md#checked-planning-data)                                                                                                                                                                    | UJ-02, UJ-04, UJ-05, CON-02 and the shared checked dataset.                                                   |
| [PRD Verification and Operations](../../PRD.md#7-verification-and-operations) and [Success Criteria](../../PRD.md#8-success-criteria)                                                                                                                                                                                                                         | NFR-03, NFR-04, NFR-06, SC-01, SC-04 and SC-05.                                                               |
| [Domain Model Itinerary Planning](../../blueprint/domain-model.md#7-itinerary-planning) and [Travel Groups](../../blueprint/domain-model.md#6-travel-groups)                                                                                                                                                                                                  | Planning request, draft, spending and feasibility rules, Save and over-budget terms.                          |
| [System Design Backend Component View](../../blueprint/system-design.md#backend-component-view), [Inputs and Rules](../../blueprint/system-design.md#inputs-and-rules), [Validated Save and Shared Updates](../../blueprint/system-design.md#validated-save-and-shared-updates) and [Access and Caching](../../blueprint/system-design.md#access-and-caching) | Component boundaries, evidence resolution, Save sequence and protected response handling.                     |
| [Database Design Itinerary Planning](../../blueprint/database-design.md#itinerary-planning) and [Checked Places and Public Holidays](../../blueprint/database-design.md#checked-places-and-public-holidays)                                                                                                                                                   | Session, schedule, evidence and replay tables, price effects, opening periods, holiday hours and travel legs. |
| [FEAT-001 specification](../FEAT-001/spec.md)                                                                                                                                                                                                                                                                                                                 | Account eligibility, roles and sessions.                                                                      |
| [FEAT-002 specification](../FEAT-002/spec.md)                                                                                                                                                                                                                                                                                                                 | Active release facts, priced option presentation and Open-Meteo credit.                                       |
| [FEAT-003 specification](../FEAT-003/spec.md)                                                                                                                                                                                                                                                                                                                 | Eligible participants, group budget, caps, effective cap confidentiality and group-row serialization.         |
| [FEAT-005 specification](../FEAT-005/spec.md)                                                                                                                                                                                                                                                                                                                 | Visit history is limited to agent run participants and is not used here.                                      |
| [FEAT-006](../FEAT-006/feature.agenix.json), [FEAT-007](../FEAT-007/feature.agenix.json) and [FEAT-014](../FEAT-014/feature.agenix.json) feature records                                                                                                                                                                                                      | Consumers of the shared rules, drafts, Save and planning events.                                              |
| [HTTP Interface Conventions](../../blueprint/conventions/interfaces.convention.md#rules) and [Security and Operations Conventions](../../blueprint/conventions/security.convention.md#rules)                                                                                                                                                                  | API semantics, authorization, caching and sensitive-data handling.                                            |
| [Test Strategy](../../blueprint/test-strategy.md)                                                                                                                                                                                                                                                                                                             | TS-01, TS-02, TS-03, TS-06–TS-10, TS-13 and TS-15 evidence.                                                   |
| [Checked Planning Data formats](../../../data/checked-data/README.md) and [Vietnam public holidays](../../../data/vn-public-holidays/README.md)                                                                                                                                                                                                               | `hcm-r1` place facts and the 2026 and 2027 holiday dates used in examples.                                    |
