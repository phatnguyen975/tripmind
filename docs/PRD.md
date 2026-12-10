# TripMind — Product Requirements Document

> **Status:** Approved  
> **Owner:** TripMind  
> **Revision:** 4  
> **Last Updated:** 2026-11-27  
> **Product Baseline:** [Product Proposal](PROPOSAL.md)

## 1. Product Overview

TripMind is a web application for planning individual and group trips in Ho Chi Minh City. Travelers can build a schedule manually or ask an AI agent to propose places and build a schedule. Both modes use checked place data and the same backend spending calculator and validator.

Linh, a student visiting the city with friends, spends an evening turning videos and map pins into a weekend schedule on about 1,000,000 VND per person, excluding accommodation. The group risks arriving at closed places, losing time in transit, getting caught in rain or overspending. A useful plan must be feasible, show each person's estimated spending and reach the group only after the creator saves a valid schedule.

## 2. Goals and Users

- **G-01.** Reduce time to a valid saved schedule and prevent spending above applicable limits (SC-01, SC-04).
- **G-02.** Produce reliable agent drafts within a useful response time (SC-02, SC-03).
- **G-03.** Help travelers discover places, collaborate on saved plans and report problems while protecting personal and draft data (SC-05).
- **G-04.** Support travel posts and opt-in companion discovery with moderation and user controls (SC-05).

Members can plan alone or with a group. Group members can plan and collaborate within the access rules for their group. Business accounts manage their own promotional posts, and administrators manage accounts, promotional moderation and Agent Mode usage limits.

## 3. Scope

The journeys and requirements below define the committed product. If time is short, consider reducing scope in this order: promotional posts, AI companion scoring, then shared editing. Removing any committed capability requires explicit product-owner approval.

Excluded capabilities are booking, payments, bill splitting, paid advertising, private messages, chat, real-time location, personalized feeds, places outside Ho Chi Minh City, native mobile apps and a free-form chatbot. The product excludes live places API calls during schedule building, Google Places photos and reviews, turn-by-turn directions and estimates of ride-hailing or fuel costs.

## 4. User Journeys

- **UJ-01. Discover and Revisit Places (G-03).** A traveler filters checked places and views details. A member saves places for later, checks in, views visited places on a map and rates a place after checking in.
- **UJ-02. Prepare a Group Trip (G-01, G-03).** Members join by invitation link and manage their own optional caps. The planner sets the group budget and selects who will attend, with all members selected by default. Members can see when a budget change makes a saved schedule exceed a limit.
- **UJ-03. Plan With the Agent (G-01, G-02).** The creator enters the trip constraints, reviews the suggested places, pins or removes places and confirms the selection. The agent generates a schedule, and the creator reviews estimated spending, edits the schedule if needed and saves it. A warning, usage limit or validation error explains why progress stopped or what needs attention.
- **UJ-04. Plan Manually (G-01).** The creator selects places and items, arranges and times the stops, reviews estimated spending and saves. If validation fails, the creator can correct the schedule and retry.
- **UJ-05. Revise a Saved Schedule (G-01, G-03).** A traveler opens their saved individual schedule or a member opens a saved schedule shared with their group. When an edit conflicts or fails validation, the previously saved version remains available.
- **UJ-06. Report a Planning Problem (G-03).** A traveler reports a problematic stop and can see the report in a list. A report from an agent schedule can be traced to the corresponding run.
- **UJ-07. Publish and Moderate Posts (G-04).** Members publish moment posts and interact with posts. Business accounts submit promotional posts for review and maintain their own submissions. Administrators decide which promotions can be displayed.
- **UJ-08. Discover Travel Companions (G-04).** A member opts in, sees AI match scores and can block or report another member.
- **UJ-09. Provision Privileged Accounts (G-03, G-04).** Initial setup establishes administrator access. An administrator invites a business by email, and the recipient activates their account through the invitation.
- **UJ-10. Manage Account Access (G-03, G-04).** An administrator finds and reviews an account, suspends access when needed and can restore it.

## 5. Functional Requirements

Requirement references identify the relevant journey or goal and, where directly applicable, the section of the Product Proposal. Sections 1–10 in parenthetical references refer to the Product Proposal.

### Accounts and Discovery

- **FR-01. Accounts and Roles (UJ-01–UJ-10, §5, §9).** TripMind MUST support sign-in, interest profiles and member, business-account and administrator roles. Initial setup MUST establish one or more administrator accounts once.
- **FR-02. Checked Place Search (UJ-01, §5, §7).** Search MUST support filters for type, district, price level and opening at a selected weekday and time, accounting for breaks. Place details MUST show a description, map location, available priced options and approved photos. The UI MUST show a default image when no approved photo is available.
- **FR-03. Personal Place History (UJ-01, §5).** Members MUST be able to maintain a want-to-go list, check in and view their visited places on a map. A member MUST be able to submit a 1–5 star review only after checking in at that place.
- **FR-04. Group Membership and Budgets (UJ-02, §5, §9).** Groups MUST support invitation links, a group budget and optional personal caps that each member can set or change only for themselves. If a budget or cap change makes a saved schedule exceed an applicable limit, the product MUST show it as over budget.

### Planning and Spending

- **FR-05. Trip Inputs and Spending (UJ-02–UJ-04, §2, §5).** Both modes MUST support dates, hours, a starting point and an individual or group budget. A group trip MUST support selecting at least one participant from the group and default to all members. Both modes MUST use the same checked data, calculator and validator.
  - The system MUST show estimated spending per participant and support different priced selections for different people. In Manual Mode, costs use checked prices and include the applicable visit charge once, plus selected add-ons. A checked ticket or activity package that covers the visit replaces the default visit charge. Agent-generated estimates use the explicit selections defined in FR-08.
  - Only trip participants receive spending allocations. Spending is an estimate.
- **FR-06. Candidate Proposal (UJ-03, §2, §6).** Agent Mode MUST obtain interests and visit history, checked places and priced options through the prescribed tools. The model MUST score each candidate from 0 to 10 against each participant's interests and give a one-sentence rationale grounded in checked data for each score.
  - The system MUST propose 8–12 eligible places and a frame organized by time of day when enough eligible places are available. When fewer than eight qualify, it MUST explain the shortfall and show any eligible places as a partial result. A partial result from an eligibility shortfall cannot be confirmed for schedule generation.
- **FR-07. Candidate Confirmation (UJ-03, §2, §4, §9).** The creator MUST be able to pin or remove suggested places before confirming. The backend MUST require that confirmation before the agent generates a schedule. Every agent-generated schedule, including repairs, MUST include confirmed pins and exclude removed places.
  - The creator MUST confirm a changed candidate selection before asking the agent to regenerate the schedule. Direct edits by the creator follow FR-10.
- **FR-08. Agent Schedule (UJ-03, §2, §4, §5).** Agent Mode MUST produce a day-by-day draft in schema-conformant JSON containing checked places, stop times and selected items. Planning MUST use motorbike travel times, hourly rain and public holidays so relevant conditions affect the plan. The backend MUST validate model output against its schema before domain validation.
  - For every agent-generated stop, the draft MUST record at least one checked selection per participant, including a zero-priced option when the participant selects only free entry. Required admission MUST be represented by a selected option that covers the visit. The backend MUST calculate the agent-generated estimate from the checked prices and quantities of the recorded selections, including selected add-ons. The listed place price adds no separate charge to this estimate.
- **FR-09. Per-Run Limits (UJ-03, §2, §4).** The backend MUST run `compute_cost` and `validate_plan` on the generated draft. It MUST allow at most two repair rounds after detecting violations and enforce a combined maximum of 12 tool calls and 90 seconds of processing across proposal, generation and repairs in one run.
  - Count rejected tool-call attempts toward the call limit. Exclude time spent waiting for candidate confirmation and retain consumed limits when the same run resumes.
  - At a limit, return the best available draft or any partial result already produced, with a red warning. An incomplete or invalid schedule remains subject to final Save validation.
- **FR-10. Manual Schedule Editing (UJ-03–UJ-05, §2, §5).** Manual Mode MUST let the creator choose places and items, drag and drop stops and adjust stop times. Before Save, creators in both modes MUST be able to add, remove, replace and reorder stops, change times and durations, and change each participant's priced selections using checked data.
  - Direct edits to an agent draft may remove pinned places or restore removed places without a second candidate confirmation. Changes to dates, hours, origin, participants or budgets belong to the planning request. The schedule and costs MUST be evaluated against the revised inputs before Save.
- **FR-11. Schedule Validation (UJ-03–UJ-05, §2, §5, §7, §9).** The backend MUST validate the final schedule on every Save and shared update, including user edits. Every place and item MUST exist in the checked data, each item MUST belong to its stop's place, each stop MUST fit inside one applicable opening period, and every gap between consecutive stops MUST cover the motorbike travel time.
  - The backend MUST reject a Save or shared update when a mandatory visit charge cannot be calculated or a selected option has an unresolved relationship to that charge. Discovery MAY show unavailable options with their recorded prices and a clear indication that they cannot be used for planning.
  - On a public holiday, apply verified holiday hours or closures when available. Otherwise apply regular weekly hours and disclose that holiday hours are unverified. A schedule that passes validation may be saved with this warning, which remains visible to viewers of the saved schedule.
- **FR-12. Spending Validation (UJ-02–UJ-05, §2, §3, §5).** Both modes MUST require an applicable budget before planning starts. For an individual trip, spending MUST stay within the individual's budget. For a group trip, the sum MUST stay within the group budget, each participant MUST stay within their own cap if set, and the lowest cap set among participants MUST apply to every participant.
  - If no participant has set a cap, only the group budget applies. The caps and spending of members outside the trip are excluded.
- **FR-13. Rain Validation (UJ-03–UJ-05, §2, §5).** The backend MUST reject an outdoor stop that overlaps an hour with rain probability above 60% within the available seven-day forecast.

### Save, Sharing and Feedback

- **FR-14. Draft Privacy and Save (UJ-03–UJ-05, §2, §5, §9).** Planning sessions and drafts MUST persist across page reloads. Only the creator may retrieve or save an unsaved draft, including through the API.
  - The creator MUST explicitly Save after reviewing the schedule and per-person spending. A valid Save makes a group schedule available to authorized group members.
- **FR-15. Rejections and Retries (UJ-03–UJ-05, §2, §9).** The backend MUST reject unauthorized requests, invalid or missing sessions, agent generation without candidate confirmation and invalid schedules. Rejections MUST identify the failure or violated rule and leave saved data unchanged.
  - Retries of the same start or Save request MUST NOT create duplicate runs or schedules or repeat sharing, including when requests arrive concurrently.
- **FR-16. Shared Editing (UJ-05, §5, §9).** Group members MUST be able to edit saved group schedules. The backend MUST validate every update and detect conflicting concurrent edits so an accepted edit cannot be silently overwritten.
- **FR-17. Stop Reports (UJ-06, §5, §10).** Travelers MUST be able to report a scheduled stop as closed, wrongly priced, too far or a poor fit and see reports in a list. Reports on agent plans MUST link to the corresponding run evidence, including tool calls, repair rounds and blocked violations.

### Social and Administrative Controls

- **FR-18. Posts and Moderation (UJ-07, §5, §9).** Members MUST be able to publish moment posts without prior approval. Users MUST be able to like and comment on posts.
  - Business accounts MUST be able to create, edit and withdraw their own promotional posts. Only administrator-approved versions may be displayed. Editing an approved promotion MUST hide it until the revised version is approved.
  - Administrators MUST be able to approve or reject promotional posts and remove an approved post from display. Removal MUST preserve the post and its moderation history.
- **FR-19. Companion Discovery (UJ-08, §5).** TripMind MUST provide AI match scores only among members who opt in and MUST provide block and report controls.
- **FR-20. API Behavior (G-03, §9).** Backend APIs MUST enforce authentication, roles and resource ownership and prevent members from accessing other members' profiles or another group's plans. Contracts MUST define access, request and response fields, error types, HTTP statuses and state changes. List endpoints MUST support pagination and defined invalid-filter errors, and API errors MUST use RFC 9457 Problem Details.
- **FR-21. Business Invitations (UJ-09).** Only administrators may create business accounts and invite them to activate by email. The link MUST be secure, expire and work once. The recipient MUST set their own password during activation, with no generated or shared default password.
- **FR-22. Account Suspension (UJ-10).** Administrators MUST be able to find, view, suspend and reactivate member and business accounts. Suspension MUST block sign-in and product use, including through existing sessions, while retaining account data. Personal caps remain under the sole control of the member who owns them.
- **FR-23. Daily Agent Mode Usage (UJ-03, G-02).** Only administrators may configure the daily limits for starting new Agent Mode runs. The defaults are five individual runs per account and ten group runs per group. The group allowance is shared by its members and independent of their individual allowances.
  - The allowances reset at the start of each calendar day in Ho Chi Minh City time. Each newly accepted run uses one slot, including under concurrent requests. Retrying or resuming the same run uses no additional slot. A run that fails or is cancelled after processing starts still uses its slot.
  - When the allowance is exhausted, TripMind MUST reject new runs and tell the requester when the allowance resets. These allowances govern Agent Mode starts. Manual planning and the per-run limits in FR-09 remain independently available or enforced as applicable.

## 6. Agent and Data Constraints

- **CON-01. Model Access (§2, §4).** The agent MUST use a real language model. Application data and computations reach it only through the seven JSON tool capabilities.
  - Each tool MUST have a defined JSON contract. The backend MUST validate every requested tool name and its arguments against the applicable contract, execute accepted calls and return their results to the model. Acting user and group identity MUST come from the authenticated session.
  - The model MUST NOT access the database, receive the complete place dataset as prompt input or use tools to write, share, book or pay.
- **CON-02. Backend Authority (§2, §4).** The backend MUST enforce confirmations, calculate spending in ordinary code and validate plans. Model-generated totals MUST NOT determine acceptance.
- **CON-03. Privacy and Untrusted Content (§4, §5).** Model inputs MUST limit personal data to necessary places and interests and use non-identifying planning constraints. User and third-party text MUST be treated as data and cannot override authorization, tools, budgets or validation. Promotional posts MUST stay outside the planning context and MUST NOT influence recommendations.
- **CON-04. Technology Choices (§6).** The technology stack, interface design, model and model provider are flexible.
- **CON-05. Attribution (§7).** TripMind MUST credit OpenStreetMap, Wikimedia and Open-Meteo.
- **CON-06. Privileged Account Provisioning.** Initial admin access and business account creation MUST follow FR-01 and FR-21.

### Checked Planning Data

Search, both planning modes, cost calculation and validation MUST use one shared, versioned set of 150 checked places. Record the dataset version used for each plan or evaluation.

- **Places.** Include stable IDs, names, types, districts, descriptions, map locations, indoor or outdoor classification, listed visit prices, sources and check dates. Include approved photos when available. Support price levels and preserve every opening period by weekday, including breaks.
- **Priced Options.** Include available checked menus, tickets and activity packages with stable IDs, prices and explicit place associations. The number of options may vary by place. An agent candidate MUST have checked opening hours and at least one way to establish the mandatory costs of the intended visit for its participants, including verified free entry.
- **Travel, Weather and Holidays.** Use a precomputed motorbike travel-time matrix covering supported origins and stop pairs. Use applicable hourly forecasts and public holidays in the product and supplied weather for reproducible evaluation.

### Tool Capabilities

| Tool              | Result                                                                  |
| ----------------- | ----------------------------------------------------------------------- |
| `get_profile`     | Interests and places already visited                                    |
| `search_places`   | Checked places filtered by type, district, opening time and price level |
| `get_menu`        | Checked options eligible for planning                                   |
| `get_travel_time` | Precomputed motorbike travel times                                      |
| `get_weather`     | Hourly rain forecasts and public holidays                               |
| `compute_cost`    | Spending calculated by backend code                                     |
| `validate_plan`   | Validation results calculated by backend code                           |

## 7. Verification and Operations

- **NFR-01. Evaluation Coverage (§3, §8).** Evaluate validity, tool-call structure, latency and cost on development and separate held-out requests. Maintain at least ten additional project-owned cases covering different group caps, closed places, outdoor weather and attempts to inject instructions through untrusted text. Compare three runs of the same version on the same requests for changes in pass or fail results, tool-call structure and p90 latency.
- **NFR-02. Reproducible Runner (§7, §8).** Provide a CLI that accepts a data folder and a requests file and produces fresh `plans.jsonl` and `tool-log.jsonl` in the published formats. The tool log MUST reflect actual calls.
  - Use supplied weather without depending on the deployed application or live forecasts. Use the published dataset, request formats and `eval.mjs` scorer without modifying them to improve scores.
- **NFR-03. Merge and Release Checks (§8, §10).** Protected main MUST require passing checks, including a real-model evaluation with the official scorer on development and project-owned requests and contract, validator and security regression tests. A representative subset MAY run on pull requests when model cost limits apply, and the full evaluation MUST run for release. Document consistent commands for linting, formatting, applicable type checks and tests locally and in CI.
- **NFR-04. Automated Verification (§8, §9).** Unit and contract tests MUST use a fake model without external model or network calls. Tests MUST cover these outcomes:
  - Malformed output and calls are rejected. Backend calculations override model-supplied totals. All validator rules apply, including participant caps, visit charges counted once, unresolved cost rejection, holiday closures and saved warnings.
  - Direct API requests cannot generate a schedule before candidate confirmation, retrieve another creator's draft by ID, or Save with insufficient authority, without a valid session or after an invalid edit. Rejected requests leave saved data unchanged.
  - Contract cases cover success and rejection, ownership, invalid filters, pagination, idempotent starts and saves, and per-run limits across confirmation and resumption.
  - Business invitation activation, authorization, expiration, reuse and absence of default passwords are covered, as are promotional submission, approval, rejection, editing, withdrawal, reapproval and removal.
  - Daily quota cases cover admin-only configuration, independent individual and shared group allowances, concurrent admission, retries and resumption, failure or cancellation after start, exhaustion and reset.
- **NFR-05. Delivery (§10).** Provide public HTTPS deployment with working member, business and admin roles and visible deployment version or commit. Support secure environment configuration, repeatable deployment and rollback.
- **NFR-06. Run Evidence (§3, §5, §10).** Each run MUST have an ID that links searchable structured logs and traces. Logs MUST include level, time, service and run ID. Traces MUST show model and token usage or cost per model call, tool name, duration and argument validity per call, repair rounds and final validation.
  - Record planning-start and Save events in both modes, along with intermediate violations and edits, for time-to-save comparisons.
- **NFR-07. Operational Monitoring (§10).** Track plans per hour, p50 and p90 plan latency, valid tool-call rate, repair rounds, blocked violations, runs stopped by call or time limits, model errors and timeouts, and model spending against its cap. Record changes to daily limits and quota rejections. Define at least one measurable operational SLO with an alert and verifiable alert history.
- **NFR-08. Model Cost and Secrets (§4, §6, §10).** Identify the model, measure or calculate cost per plan and cap spending on the provider credentials. The deployed application MUST keep credentials and other secrets on the backend, and CI and evaluation MUST protect their credentials.
  - Secrets MUST stay out of browser code, prompts, logs and source control. Prompts and logs MUST exclude member names and email addresses.

## 8. Success Criteria

| ID    | Goal       | Target and Measurement                                                                                                                                                                                                                                                                               |
| ----- | ---------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| SC-01 | G-01       | Zero accepted schedules exceed the individual budget, an applicable cap or the group total. Verify different participant caps, a participant without a cap, a trip with no caps and a lower cap held by a member who is outside the trip. Verify that a group request without a budget cannot start. |
| SC-02 | G-02       | At least 80% of actual agent tool calls have the correct structure, measured from fresh evaluation tool logs.                                                                                                                                                                                        |
| SC-03 | G-02       | Agent planning latency p90 is below 60 seconds on evaluation requests. Measure cumulative processing time from run start to its schedule result across both phases, including repairs and excluding time waiting for confirmation. Report results across three runs of the same version.             |
| SC-04 | G-01       | Median per-request ratio of Agent Mode time to Manual Mode time is at most 0.5. Use the same ten requests, alternate mode order and measure from request opening to valid Save using application events. Include user interaction and record intermediate violations and edits.                      |
| SC-05 | G-03, G-04 | Acceptance checks cover each applicable journey's success, access restrictions and recovery. Include draft privacy, shared edit conflicts, review eligibility, promotional approval and opt-in matching.                                                                                             |

SC-04 uses observed Manual Mode times as the comparison baseline and establishes whether planning time improves on the evaluated requests.

## 9. Dependencies

- **D-01. Checked Place and Travel Data.** Provide a versioned dataset with coverage for supported trip origins before planning acceptance. Apply candidate eligibility using the required checked data.
- **D-02. Forecast and Holiday Data.** Provide time-relevant inputs for deployment and reproducible inputs for evaluation. Apply the seven-day forecast availability window.
- **D-03. Real Model and Credentials.** Select and identify a model, protect credentials, set a spending cap and verify real model runs before release.
- **D-04. Evaluation and Deployment Assets.** Obtain the published dataset, request formats and scorer. Provide the public HTTPS deployment and operational evidence required for verification.

## 10. Glossary

- **Agent Mode.** The agent proposes candidate places and a schedule for creator review.
- **Manual Mode.** The creator builds a schedule directly with checked places and priced options.
- **Trip Participant.** A traveler included in a specific trip, with all group members selected by default for a group trip.
- **Personal Cap.** An optional spending limit set by a member for themselves. The lowest cap among participants in a group trip applies to every participant.
- **Agent Run.** One execution of Agent Mode from the start request through the proposal and schedule phases, including any repairs.
- **Save.** The creator's explicit submission of a complete schedule for final backend validation and, for a group schedule, sharing after successful validation.
- **MUST, MUST NOT, MAY.** Required, prohibited and permitted behavior, respectively.
