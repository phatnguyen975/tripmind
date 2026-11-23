# TripMind — Domain Model

## 1. Domain Overview

TripMind helps travelers create and share feasible itineraries in Ho Chi Minh City. Planning Mode (Manual or Agent) determines how a draft is created. Planning Scope (Individual or Group) independently determines the participants and spending constraints. Both modes use the same checked data, spending calculation, validation and Save rules.

This model covers accounts and access, checked places and visits, travel groups, planning, stop reports, community posts and companion matching. Evaluation and production operations consume planning evidence. Booking, payments, bill splitting, paid advertising, private messaging, real-time location and places outside Ho Chi Minh City are excluded.

A member can act as a traveler, group organizer, draft creator or shared itinerary editor. An organizer manages a group; an authorized group member can create a group plan and select its participants. These are responsibilities within a journey. Member, business account and admin are account roles. Weather and holiday sources provide planning facts. A real language model proposes candidates and draft schedules. TripMind owns spending, validation, access and publication decisions.

## 2. Subdomains

| Subdomain                                   | Classification | Business Outcome                                                                             |
| ------------------------------------------- | -------------- | -------------------------------------------------------------------------------------------- |
| Itinerary planning                          | Core           | Produce and share a feasible schedule with transparent estimated spending.                   |
| Checked places and travel facts             | Supporting     | Supply versioned facts for discovery and consistent planning decisions.                      |
| Travel groups                               | Supporting     | Establish who can collaborate and which spending limits apply.                               |
| Place activity and itinerary feedback       | Supporting     | Record travel history and expose problems with scheduled stops.                              |
| Community publishing and companion matching | Supporting     | Publish travel content under the applicable rules and help opted-in members find companions. |
| Accounts and access                         | Generic        | Identify actors and govern account activation, roles and suspension.                         |

## 3. Context Map

| Bounded Context              | Owns                                                                                                | Feature Coverage             |
| ---------------------------- | --------------------------------------------------------------------------------------------------- | ---------------------------- |
| Accounts and Access          | Account role and eligibility, invitation activation and profile access                              | FEAT-001, FEAT-008, FEAT-009 |
| Place Discovery and Activity | Checked places, priced options, opening information, want-to-go lists, visits and reviews           | FEAT-002, FEAT-005           |
| Travel Groups                | Group membership, invite links, group total, personal caps and group access eligibility             | FEAT-003                     |
| Itinerary Planning           | Trip participants, agent runs, private drafts, spending, schedule validation, Save and shared edits | FEAT-004, FEAT-006, FEAT-013 |
| Stop Feedback                | Scheduled stop reports and links to planning evidence                                               | FEAT-010                     |
| Community Publishing         | Moments, promotions, moderation, likes and comments                                                 | FEAT-011, FEAT-015           |
| Companion Matching           | Matching consent, match scores, blocks and reports                                                  | FEAT-014                     |

| Upstream → Downstream                             | Business Facts or Decisions Used                                                                                                                                                                                           |
| ------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Accounts and Access → Member-facing contexts      | The actor's role and account eligibility inform each context's own resource authorization. Planning receives only the authorized interest data needed for the trip.                                                        |
| Place Discovery and Activity → Itinerary Planning | Stable place and option identities, opening periods, checked prices and authorized visit history inform scheduling and recommendations.                                                                                    |
| Travel Groups → Itinerary Planning                | Group membership determines eligible participants and shared access. The group total and selected members' caps determine spending constraints. A budget change can trigger an over-budget assessment of a saved schedule. |
| Travel and forecast sources → Itinerary Planning  | Precomputed motorbike durations, hourly rain probabilities and holiday dates constrain applicable stops. Verified holiday-specific opening information belongs to checked place data.                                      |
| Itinerary Planning ↔ Language model               | Planning supplies permitted facts and deterministic results through backend tools. The model supplies scores, rationales and draft proposals.                                                                              |
| Itinerary Planning → Stop Feedback                | A report identifies the scheduled stop it concerns. Agent-generated stops carry provenance to the corresponding run evidence.                                                                                              |
| Itinerary Planning → Evaluation and Operations    | Evaluators and operators use run identity, actual tool calls, repairs, validation results, costs, and planning-start and Save milestones.                                                                                  |

Evaluation (FEAT-007) and Production Planner Operations (FEAT-012) use this evidence for reproducibility, quality measurement and operational monitoring under NFR-01–NFR-08 and SC-01–SC-04. Their release gates, deployment and SLO design belong to later blueprint steps.

## 4. Bounded Contexts

### 4.1 Accounts and Access

An **Account** has a role and an access status. A **Member Profile** holds the member's interests. Place Discovery and Activity owns the member's visit history. An **Activation Invitation** lets the intended business invitee activate a provisioned account.

| Action or Trigger            | Decision and Outcome                                                                                                                                                                                                 | Source               |
| ---------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------- |
| Initial setup and sign-in    | Establish initial admin access once. Enforce role, account eligibility and resource ownership on product actions. Members cannot access another member's private profile.                                            | FR-01, FR-20, CON-06 |
| Provision a business account | An admin provisions the account and sends a time-limited, single-use invitation to the business email. The invitee sets their own password on activation. Expired or consumed invitations fail. No default password. | FR-21, UJ-09         |
| Suspend or reactivate        | An admin can find and view member and business accounts, suspend sign-in and product use while retaining data, and reactivate access. Personal spending caps remain under each member's control.                     | FR-22, UJ-10         |

Invitation consumption and activation must agree so concurrent attempts cannot activate twice. Resource contexts apply their own membership, ownership and visibility rules using the authenticated actor.

### 4.2 Place Discovery and Activity

A **Checked Place** is a place with a stable identity and facts recorded in a versioned dataset, including its indoor or outdoor classification, admission price, source and date checked. A **Priced Option** is a checked menu item or ticket belonging to a particular place. An **Opening Period** is a continuous interval in which the place admits a scheduled stop. A **Check-in** records that a member visited a particular place.

| Action or Trigger         | Decision and Outcome                                                                                                                                                                                                                           | Source         |
| ------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------- |
| Search or view a place    | Use the shared set of 150 checked places. Filter by type, district, price level and open weekday/time, respecting breaks. Show descriptions, photos, map locations and applicable checked options. Preserve source and check-date information. | FR-02, PRD §10 |
| Maintain place activity   | Members maintain a want-to-go list, check in and view visited places on a map. A member may give a 1–5 star review only after checking in at that place.                                                                                       | FR-03, UJ-01   |
| Supply an agent candidate | Require checked opening hours, admission pricing and applicable priced options. The dataset provides 3–8 options per place. Candidate eligibility checks the required facts without applying another item-count filter.                        | FR-06, PRD §10 |

An immutable checked release contains place facts, priced options and the precomputed motorbike travel-time matrix. An Agent Run retains its release for reproducibility. Save and Update use the current checked release, and each accepted schedule revision records the release used for validation. Product credits include OpenStreetMap, Wikimedia and Open-Meteo (CON-05).

### 4.3 Travel Groups

A **Travel Group** establishes membership and the **Group Total**. A **Personal Cap** is an optional spending limit controlled by the member who sets it. An eligible group member may be selected as a **Trip Participant** by the planning flow. Group membership also governs access to a saved shared schedule.

| Action or Trigger                     | Decision and Outcome                                                                                                                                                                 | Source              |
| ------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ------------------- |
| Invite and set a group total          | An organizer invites members by link and establishes the group total. A group total is required before either mode starts a group plan.                                              | FR-04, FR-12, UJ-02 |
| Set or change a personal cap          | Only the member whose cap it is can change it. This includes refusals when requested by an organizer or admin on someone else's behalf.                                              | FR-04, FR-22        |
| Change an applicable limit after Save | Planning reassesses spending against the new applicable limit and identifies the saved schedule as over budget when exceeded. A nonparticipant's cap does not enter the calculation. | FR-04, FR-12        |

Travel Groups is authoritative for membership and budget facts. Itinerary Planning owns the participant set on each itinerary. A group member outside that set incurs no trip cost. Their access to a shared itinerary follows the group access rules.

### 4.4 Itinerary Planning

This context covers candidate review and Agent Mode (UJ-03), Manual Mode (UJ-04), and shared schedule updates (UJ-05). In Agent Mode, the creator first confirms the candidate selection before a schedule can be generated. The creator later reviews and explicitly saves the schedule. Manual Mode proceeds directly from editing to validated Save.

| Term                | Meaning                                                                                                                                                               |
| ------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Planning Session    | Persistent planning work for a creator, including mode, ownership and the current draft.                                                                              |
| Trip Participant    | A traveler included in recommendations, spending and applicable caps for this trip. A group trip defaults to all group members and can use a nonempty subset of them. |
| Agent Run           | One identified attempt spanning candidate proposal, candidate confirmation, generation and any repairs.                                                               |
| Confirmed Selection | The creator's candidate decisions, including pinned and removed places, that constrain all agent generation and repairs.                                              |
| Private Draft       | A private schedule the creator may review and edit. It can contain violations awaiting correction.                                                                    |
| Saved Schedule      | A schedule accepted at Save. Authorized group members can access a saved group itinerary.                                                                             |
| Scheduled Stop      | A particular visit within a schedule, with a checked place, time interval and participant option selections.                                                          |

#### Planning and Publication

| Action or Trigger              | Decision and Outcome                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    | Source              |
| ------------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------- |
| Start planning                 | Establish mode, dates, hours, origin and applicable budget. A group request needs a group total and an eligible participant set. The authorized creator selects participants for a group trip. A repeated agent start must yield no duplicate run.                                                                                                                                                                                                                                                                                      | FR-05, FR-12, FR-15 |
| Propose candidates             | Score each eligible candidate from 0 to 10 against each participant's interests using permitted interest and visit signals and give a one-sentence rationale grounded in checked data. Propose 8–12 places and a frame by time of day.                                                                                                                                                                                                                                                                                                  | FR-06               |
| Confirm and generate           | Only confirmation of the current candidate proposal permits generation. Changing original trip inputs after confirmation requires a new run and confirmation. Agent schedules and repairs include every pinned place and exclude every removed place. Use travel durations, hourly forecast and public holidays. Model output must pass schema validation before domain validation. Stop at the first valid schedule. Repairs address structural errors or domain violations in the generation stage and preserve confirmed selections. | FR-07–FR-09         |
| Reach a run limit              | Across proposal, generation and repair, permit at most 12 tool calls and 90 seconds of processing. Waiting for confirmation adds no processing time. Resume retains consumed limits. The call limit counts model-requested attempts, including rejected or failed calls, and cost and validation calls initiated by the backend during the run. At most two repair rounds follow generation. A limit produces a red warning. If a checkable draft exists, return the best one for review. Any draft still needs valid Save.             | FR-09               |
| Edit or resume a private draft | The creator can resume after reload, set times, reorder stops and select options. A manual edit to an Agent Mode draft may override Pin or Remove. Only the creator may retrieve an unsaved draft.                                                                                                                                                                                                                                                                                                                                      | FR-07, FR-10, FR-14 |
| Save                           | Require the authorized creator, valid session, explicit Save, and prior candidate confirmation where applicable. Recalculate and validate the submitted schedule before publication. Return the violated rule on rejection and preserve saved data. Repeating Save must not create or publish duplicates.                                                                                                                                                                                                                               | FR-10–FR-15, FR-20  |
| Edit a saved group schedule    | Validate the proposed update with the same domain rules as Save and check the editor's group authorization. A conflicting or invalid update must preserve the current saved version.                                                                                                                                                                                                                                                                                                                                                    | FR-16, FR-20        |

Agent Mode admission uses separate daily quotas. The defaults are 5 Individual runs per account and 10 Group runs shared by each group, based on the Asia/Ho_Chi_Minh calendar day. An administrator can configure both limits. A newly admitted run consumes one slot. A retry or resume of the same run consumes no additional slot. Failure or cancellation after processing starts does not restore it.

#### Calculation and Validation Policies

1. **Verified cost.** Calculate each participant's estimated spending from checked prices. At each applicable stop, charge admission once and add their selected extras. A selected ticket covering admission replaces the default admission charge. Participants can choose different priced options. Nonparticipants receive no allocation. Model totals have no authority (FR-05, CON-02).
2. **Budget.** For solo planning, enforce the individual budget. For a group, enforce the group total against the sum and the lowest set personal cap among participants against every participant's total, even for participants without a cap. When no participant has a cap, only the group total applies. Nonparticipant caps are excluded. For example, caps of 600,000 VND and 900,000 VND apply a 600,000 VND limit to every participant, including one without a cap. Their combined cost must also fit the group total (FR-12).
3. **Place, time and travel.** Each place and selected option must exist; each option must belong to its stop's place. Each stop must fit fully within one applicable opening period and each consecutive gap must cover the motorbike duration (FR-11).
4. **Holidays and rain.** For a confirmed public holiday, use verified holiday hours or closures when available. With no verified holiday hours, apply weekly hours and disclose that holiday hours are unverified. If calendar coverage cannot establish whether a stop date is a holiday, preserve the draft or saved schedule and block Save or Update. Within the seven-day forecast horizon, outdoor stops require usable hourly forecasts and must avoid hours with rain probability above 60%. Missing or stale evidence within that horizon blocks acceptance until it can be checked or the affected stop is changed. Dates beyond the horizon are eligible for acceptance without a forecast (FR-11, FR-13 and confirmed evidence policies).
5. **Model boundary.** The backend validates tool names and arguments and supplies authorized application facts through the seven tool capabilities listed in PRD §10. It derives the acting user and group from the authenticated session. It does not send member names or email addresses to the model. The backend checks current membership, participant eligibility and field permissions and supplies only permitted, non-identifying interests, visit facts and planning constraints. Selecting a participant grants the creator no profile access. Scores and rationales must preserve private inputs, and unavailable signals stay unknown. Untrusted text cannot override the rules, promotions are excluded, and the model has no write or share authority (CON-01–CON-04).

#### Consistency Boundaries

- **Agent Run.** Candidate confirmation and the generation transition must agree. The same run keeps its identity, confirmed selection and consumed limits through resumption. Run identity links generated stops to actual planner evidence.
- **Planning Session and Draft.** A draft remains private until an authorized Save establishes a saved schedule. An authorized retry of a successful Save or Update with the same request identity and payload returns the accepted result. Reuse of that request identity for a changed payload conflicts. The schedule accepted at Save is the schedule validated, with current account eligibility, participant eligibility, spending constraints and checked facts. If refreshed checked facts change displayed costs or warnings, require review and explicit resubmission. If validation fails, preserve the draft or current saved schedule.
- **Saved Schedule.** An edit is evaluated against the saved revision the editor used. Committing a valid update and checking for a competing update must agree so stale edits cannot overwrite a later revision. A later applicable budget change can mark a previously accepted schedule over budget. Save records acceptance at that time; it does not guarantee that a schedule stays within later budgets.

### 4.5 Stop Feedback

A **Stop Report** records an authorized traveler's issue with a scheduled stop. The traveler can report a stop as closed, wrongly priced, too far or a poor fit and view submitted reports subject to access rules. For an agent-generated stop, the report links to the run evidence for that stop. Recording a report preserves the distinction between a reported observation and a checked place fact (FR-17, FR-20, UJ-06).

### 4.6 Community Publishing

A **Moment** is a member post that can be published without admin approval. A **Promotion** belongs to its business account and requires admin approval for the current content to appear. Users can like and comment on posts under the applicable access rules (FR-18, FR-20, UJ-07).

| Action or Trigger          | Decision and Outcome                                                                                                                                                                        |
| -------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Submit or edit a promotion | The owning business account may submit and edit its promotions. New and edited content is hidden while awaiting approval, including edits to an approved promotion.                         |
| Approve or reject          | Only an admin may approve or reject a promotion. Moderation applies to the revision the admin reviewed. A newer edit requires its own review. Rejection leaves the reviewed content hidden. |
| Withdraw or remove         | The owner may withdraw its promotion. An admin may remove an approved promotion from display while retaining the post and moderation history.                                               |

Promotional content stays outside planner recommendations regardless of publication outcome (CON-03).

### 4.7 Companion Matching

**Matching Consent** is a member's explicit opt-in to receive AI companion match scores. The context governs matching eligibility, the **Match Score**, and member block and report actions. Generating and displaying a score both require current eligibility under opt-in, block, privacy and account access rules (FR-19, FR-20, UJ-08).
