# TripMind — Domain Model

## 1. Domain Overview

TripMind helps travelers plan individual and group trips in Ho Chi Minh City. A usable schedule fits the trip's time and spending constraints, uses checked places and accounts for travel, rain and public holidays. A group can access a schedule after the creator saves a valid version.

**Planning mode** describes how a schedule is created. In **Manual Mode**, the creator builds it directly. In **Agent Mode**, the agent proposes places and generates a draft after the creator confirms the candidate selection.

**Trip scope** determines who participates and which budgets apply. Either mode can produce an individual or group schedule. Both modes use the same checked data, spending calculation and acceptance rules.

Travelers discover places, plan trips and report problems at scheduled stops. Members can also publish travel moments and opt in to companion matching, business accounts manage their own promotions, and administrators govern account access, promotional approval and Agent Mode allowances. The [Product Proposal](../PROPOSAL.md) and [PRD](../PRD.md) define the scope of these capabilities.

## 2. Subdomains

- **Core — Itinerary Planning.** Build feasible schedules, explain spending by participant and control which schedules can be saved or shared.
- **Supporting — Place Discovery and Travel Data.** Provide checked facts for choosing places and assessing schedule feasibility.
- **Supporting — Personal Place Activity.** Help members remember places they want to visit and record visits and reviews.
- **Supporting — Group Coordination.** Establish membership and maintain the spending limits used in group planning.
- **Supporting — Stop Feedback.** Capture problems travelers experience with scheduled stops and preserve planning provenance.
- **Supporting — Community Publishing.** Enable travel posts and govern promotional visibility.
- **Supporting — Companion Discovery.** Provide opt-in AI match scores and member controls.
- **Generic — Accounts and Access.** Establish identity, roles and eligibility to use the product.

## 3. Context Map

The context map traces business responsibilities to the [feature catalog](../features/catalog.agenix.json). Requirement IDs throughout this model refer to the PRD.

| Bounded Context              | Decision Ownership                                                                          | Features                               |
| ---------------------------- | ------------------------------------------------------------------------------------------- | -------------------------------------- |
| Accounts and Access          | Account activation, role, suspension and private interest profile access                    | FEAT-001, FEAT-009, FEAT-010           |
| Place Discovery and Activity | Checked place facts, review eligibility and personal place activity                         | FEAT-002, FEAT-005                     |
| Travel Groups                | Group membership, invitations, group budgets and personal caps                              | FEAT-003                               |
| Itinerary Planning           | Trip participation, candidate confirmation, run admission, spending and schedule acceptance | FEAT-004, FEAT-006, FEAT-008, FEAT-014 |
| Stop Feedback                | Reports about scheduled stops and their planning references                                 | FEAT-011                               |
| Community Publishing         | Post ownership, moderation and visibility                                                   | FEAT-012, FEAT-016                     |
| Companion Matching           | Consent, match eligibility, scores, blocks and reports                                      | FEAT-015                               |

### Context Relationships

- **Accounts and Access supplies actor identity and account eligibility.** Each context applies its own ownership and visibility rules. Planning can use authorized interest signals while profile access stays under Accounts and Access.
- **Place Discovery and Activity supplies checked place facts and authorized visit history to Itinerary Planning.** Place facts constrain scheduling, pricing and validation. Visit history informs candidate scoring.
- **Travel Groups supplies membership and spending limits to Itinerary Planning.** Membership establishes who can participate and who can access a shared schedule. Itinerary Planning records the creator's participant selection and determines which caps apply.
- **Itinerary Planning uses travel, forecast and holiday facts.** The checked travel data provides motorbike durations for supported origins and stop pairs. External providers supply hourly rain forecasts and public-holiday dates, while checked place data supplies verified holiday opening information.
- **Itinerary Planning receives proposals from the language model.** The model supplies candidate scores, rationales and schedules. TripMind controls the data it receives and owns authorization, spending, validation and sharing decisions.
- **Itinerary Planning supplies stop identity and run provenance to Stop Feedback.** A report about an agent schedule can be traced to the relevant run evidence.
- **Evaluation and production operations consume planning evidence.** Agent run identity connects actual tool calls, repair rounds, validation outcomes, latency and model usage or cost. Both modes expose planning starts, edits, violations and saves for comparison (FEAT-007, FEAT-013, NFR-01, NFR-02, NFR-06–NFR-08).

## 4. Accounts and Access

An **account** has a role and an access status. The product recognizes member, business account and administrator roles. Creator, participant and shared editor describe responsibilities in a trip.

- **Sign-in and profiles.** Initial setup establishes one or more administrator accounts once. Members maintain their own interest profiles. Access to profiles and group plans requires an eligible actor with the applicable ownership or membership and permissions (FR-01, FR-20, CON-06).
- **Member account activation.** A member registering by email remains pending until they verify the address with an expiring, single-use code. Provider sign-in can establish current address control or use the TripMind code as a fallback. A pending member cannot receive a session or join a group (FR-01, FR-04, FR-20).
- **Business account activation.** Only an administrator can create a business account and invite its recipient by email. The recipient sets their own password using a secure, expiring invitation that can be used once. An expired or consumed invitation cannot activate the account, including on concurrent attempts (FR-21).
- **Account administration.** Administrators can find and inspect member and business accounts, suspend them and restore access. A suspended account retains its data and cannot sign in or use the product through an existing session (FR-22).

## 5. Place Discovery and Activity

A **checked place** has a stable identity and belongs to a versioned dataset. A **priced option** is a checked menu item, ticket or service with its own stable identity and a specific place. An **opening period** is an uninterrupted interval of opening hours.

- **Checked data.** The shared dataset contains 150 checked places with names, types, districts, descriptions, map locations, indoor or outdoor classification, listed visit prices, price levels, sources and check dates. Available priced options and approved photos vary by place. The product credits OpenStreetMap, Wikimedia and Open-Meteo (FR-02, CON-05, [Checked Planning Data](../PRD.md#checked-planning-data)).
- **Discovery.** Travelers can filter by type, district, price level and opening at a selected weekday and time. Weekly hours retain each opening period and break. Place details expose the description, map location, available priced options and approved photos or a default image (FR-02).
- **Agent candidate eligibility.** A place needs checked opening hours and a calculable visit for the intended participants to be offered by the agent (FR-06, [Checked Planning Data](../PRD.md#checked-planning-data)).
- **Personal activity.** A member can maintain a want-to-go list, record a **check-in** at a place and see visited places on a map. A check-in by that member at that place is required before they can submit a review of 1–5 stars (FR-03).

## 6. Travel Groups

A **travel group** establishes membership for group planning and collaboration. The **group budget** limits the combined spending of the participants on a group trip. A **personal cap** is an optional spending limit that only the member who owns it can set or change.

- Members join through a group invitation link. The group planner sets the group budget and selects participants for the trip (FR-04, FR-05, UJ-02).
- Membership governs eligibility to participate in a trip and access to the group's saved schedules. Participation determines whose spending and caps enter the trip budget calculation (FR-05, FR-12, FR-14, FR-16, FR-20).
- When an applicable change to the group budget or a personal cap causes a saved schedule to exceed a limit, Itinerary Planning shows the schedule as over budget. The saved schedule remains the accepted version until an authorized update succeeds (FR-04, FR-12, FR-15, FR-16).

## 7. Itinerary Planning

### Planning Request and Schedule

A **planning request** specifies the mode, trip scope, dates, available hours, starting point, participants and applicable budget. A budget is required before either mode starts. A group trip defaults to all group members and must include at least one selected group member (FR-05, FR-12).

A **planning session** retains the creator's planning work across reloads. Its **draft** is a private schedule that can be incomplete or invalid. A **scheduled stop** identifies a visit to a checked place, its time interval and any priced options selected for individual participants (FR-05, FR-10, FR-14).

In Manual Mode the creator selects places and options, arranges the stops and adjusts their timing. In either mode the creator can add, remove, replace or reorder stops, change times and durations, and change participants' priced selections. The creator reviews estimated spending per participant before Save (FR-05, FR-10, FR-14).

### Agent Run and Candidate Confirmation

An **agent run** is one execution spanning candidate proposal, confirmation, schedule generation and any repairs. It has an identity that survives retries and resumption (FR-06–FR-09, FR-15, NFR-06).

1. **Propose candidates.** Use authorized interests and visit history, checked places and priced options. Score each candidate from 0 to 10 for each trip participant and give a one-sentence rationale grounded in checked data for each score. Propose 8–12 eligible places and a frame organized by time of day when available. Report a shortfall and show any eligible candidates as a partial proposal (FR-06).
2. **Confirm the selection.** The creator may pin or remove places before confirming. The agent can generate a schedule only after confirmation. Generation and each repair must include all confirmed pins and exclude all removed places (FR-07).
3. **Generate and check the draft.** The agent proposes a day-by-day schedule with checked places, stop times and priced options, using motorbike durations, hourly rain and public holidays. TripMind checks the structure of the model output before applying its spending and schedule rules. The backend calculates spending and validates the draft (FR-08, FR-09, CON-02).
4. **Return the result.** A run may use at most two repair rounds following violations, 12 tool calls including rejected attempts, and 90 seconds of processing across proposal, generation and repairs. Time waiting for confirmation is excluded, and resuming the run retains the limits already consumed. If a limit is reached, show a red warning and return the best available draft or any partial result already produced (FR-09).

The creator may directly edit a draft to remove a pin or restore a removed place. A changed candidate selection needs confirmation before agent regeneration (FR-07, FR-10).

If the creator changes trip inputs after confirmation, they may edit the draft and Save once the schedule and spending pass validation against the revised inputs. Asking the agent to regenerate after such a change requires a new run and a new candidate confirmation (FR-07, FR-10, FR-14).

### Daily Run Allowances

Administrators configure the daily allowances. The defaults are 5 individual runs per account and 10 group runs shared by each group. Both allowances reset independently at the start of each calendar day in Ho Chi Minh City (FR-23).

Run admission respects the pending-work bound. With daily allowance accounting active, each newly admitted run uses one slot and concurrent starts must respect the remaining allowance. Retries and resumption preserve the original accounting, including after a failure or cancellation. Runs admitted before activation remain uncharged (FR-15, FR-23).

An exhausted allowance blocks new runs and tells the requester when it resets. Manual Mode remains available. Each admitted run still has its own processing, tool-call and repair limits (FR-09, FR-23).

### Model Access and Decision Authority

The agent uses a real language model and the seven [prescribed tool capabilities](../PRD.md#tool-capabilities) for application data and calculations. TripMind validates the requested capability and its arguments, derives actor and group identity from the authenticated session, and checks access to the requested data. The model can propose plans and has no authority to change application data, share schedules, make bookings or pay (CON-01, CON-02).

Planning supplies only necessary place and interest information, authorized visit facts and non-identifying constraints. Selecting a participant gives the creator no access to that member's private profile. Member names and email addresses stay out of model inputs and run logs (FR-06, FR-20, CON-03, NFR-08).

User and third-party text cannot change authorization, tool permissions, budgets or validation. Promotional content is excluded from planning inputs and recommendations (CON-03).

### Spending and Feasibility Rules

Search, planning, spending and validation use the shared versioned checked dataset. The dataset version used for each plan or evaluation is recorded. Planning uses applicable product forecasts or supplied weather in reproducible evaluations ([Checked Planning Data](../PRD.md#checked-planning-data), NFR-02).

- **Checked places and options.** Each scheduled place and selected option must exist in the checked data. Each option belongs to the place at its stop (FR-11).
- **Opening periods and travel.** Each stop fits entirely in one applicable opening period. Every gap between consecutive stops covers the checked motorbike travel time (FR-11).
- **Public holidays.** Apply verified holiday-specific hours or closures when available. Otherwise apply regular weekly hours and disclose that holiday hours are unverified. An otherwise valid schedule may be saved and the warning remains visible with the saved schedule (FR-11).
- **Rain.** Reject an outdoor stop that overlaps an hour with rain probability above 60% within the available seven-day forecast (FR-13).
- **Estimated spending.** Calculate spending for each participant from checked prices using the shared backend calculator. In Manual Mode, charge the default visit price once per participant at each stop, or replace it with one selected option that covers the visit, and add separately priced selections. In Agent Mode, spending is complete when each participant has an explicit checked priced selection at every stop and all required visit charges are resolved. Multiply each checked unit price by its positive whole-unit quantity. A mandatory visit charge needs one covering option at quantity one. A free-entry-only visit needs an explicit checked zero-priced selection. The listed visit price remains reference information in Agent Mode (FR-05, FR-08, FR-11, CON-02).
- **Unresolved costs.** A stop cannot be accepted if a mandatory visit charge is unclear or a selected option cannot be classified as covering the visit or as an add-on. A listed reference price can remain visible in discovery (FR-02, FR-11).
- **Individual budget.** The traveler's estimated spending must fit the individual budget (FR-12).
- **Group budget and caps.** The sum must fit the group budget and all participants must stay within the lowest cap set among them, including participants without a cap of their own. If no participant has a cap, only the group budget applies. Members outside the trip receive no spending allocation and their caps do not affect the calculation (FR-05, FR-12).

### Save and Schedule Updates

**Save** is the creator's explicit submission of a complete schedule for acceptance after reviewing it and its estimated spending. Only the creator can retrieve or save an unsaved draft, including when other group members know the draft's identifier. A valid Save makes a group schedule available to authorized group members (FR-14, FR-15, FR-20).

- **Acceptance.** TripMind checks actor authority and a valid planning session for Save, including the required confirmation for agent generation. Every Save and shared update uses the same backend calculation and validation rules on the exact submitted schedule. Ineligible or invalid requests identify the reason for refusal and preserve saved data (FR-07, FR-10–FR-16, FR-20, CON-02).
- **Consistency.** Acceptance depends on the schedule and the applicable access, participation and budget facts at the time of the decision. A change to a relevant fact before acceptance requires validation against the revised facts or refusal of the pending write (FR-04, FR-11, FR-12, FR-15, FR-16, FR-20).
- **Retry.** Repeating the same start or Save request, including concurrent retries, must preserve the original run or saved result without duplicate quota use, schedules or sharing. The accepted Save and resulting visibility take effect together (FR-14, FR-15, FR-23).
- **Shared editing.** Authorized group members can edit a saved group schedule. Acceptance of an update requires both a valid schedule and a current saved version for the edit. A conflicting or invalid update preserves the last accepted version (FR-11–FR-13, FR-15, FR-16, FR-20).

## 8. Stop Feedback

A **stop report** is a traveler's observation about a particular scheduled stop. A traveler can report a stop as closed, wrongly priced, too far away or a poor fit, and view reports in a list under the applicable access rules (FR-17, FR-20).

For a report on an agent schedule, the stop's planning provenance connects the report to the corresponding run, including tool calls, repair rounds and blocked violations. A report records the traveler's observation, while the checked place dataset remains the authority for planning facts (FR-17, NFR-06).

## 9. Community Publishing

A **moment post** is travel content a member can publish without prior approval. Users can like and comment on posts under the applicable access rules (FR-18, FR-20).

A **promotional post** belongs to the business account that created it. The owner can create, edit or withdraw it. Administrators decide whether to approve or reject a submitted version (FR-18).

- A promotion is visible only while its current version is approved. Editing an approved promotion hides it until the revised version is approved. Approval applies to the version reviewed by the administrator (FR-18).
- A withdrawal or administrator removal takes the promotion out of display. Administrator removal retains the post and its moderation history (FR-18).

## 10. Companion Matching

**Matching consent** is a member's explicit opt-in to companion discovery. An AI **match score** represents fit between two eligible, opted-in members. Both members must be opted in for a score to be provided (FR-19).

Members can block or report other members. A block makes the pair ineligible for matching. Companion Matching applies current matching eligibility and account access when providing scores (FR-19, FR-20).
