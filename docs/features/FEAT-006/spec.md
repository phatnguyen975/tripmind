# Spec: Agent Itinerary Planning

> **Status:** Approved  
> **Owner:** TripMind  
> **Revision:** 2  
> **Last Updated:** 2026-12-12

## 1. Context

FEAT-006 delivers [UJ-03](../../PRD.md#4-user-journeys). A member reviews a model-generated place proposal, confirms the selection, then reviews, edits and saves a private itinerary through the existing validated planning flow. [FEAT-004](../FEAT-004/spec.md) owns the shared trip inputs, draft editor, schedule rules and Save. [FEAT-005](../FEAT-005/spec.md#4-business-rules) supplies authorized visit history. This spec applies the explicit-selection spending rule added to the [current PRD](../../PRD.md#planning-and-spending) and [Proposal](../../PROPOSAL.md#7-data) in commit `9fa83e0`, after the feature record's initial PRD pin.

A **proposal** contains checked candidates, scores, rationales and a day frame. A **selection** records the creator's pins and removals against one proposal revision. A **run** is the durable execution identified by a run ID, with one cumulative processing allowance through proposal, generation, repairs and same-run regeneration. A **draft** is the creator's editable itinerary. Requirement IDs in this document are local to FEAT-006 unless qualified. MUST, SHOULD and MAY follow the PRD. Times use Ho Chi Minh City civil time and prices use whole VND.

## 2. Scope

### In Scope

- Individual and group Agent Mode sessions, private proposal and draft resumption, and idempotent run admission.
- Candidate eligibility, ranking inputs, per-participant scoring, review and confirmation, schedule generation, bounded repair and regeneration.
- Explicit per-participant priced selections, shared backend checks, direct editing, reviewed Save and access to the accepted schedule.
- Run progress, recovery and evidence consumed by evaluation, operations and scheduled stop reports.

### Out of Scope

- The CLI, published JSONL export, project-owned and held-out cases, official scorer integration and Agent-to-Manual study belong to [FEAT-007](../FEAT-007/feature.agenix.json).
- Daily allowances, administrator configuration, reset and exhaustion behavior belong to [FEAT-008](../FEAT-008/feature.agenix.json). FEAT-006 defines the admission boundary where the later quota charge is applied.
- Report submission, shared editing of accepted schedules and public deployment belong to [FEAT-011](../FEAT-011/feature.agenix.json), [FEAT-014](../FEAT-014/feature.agenix.json) and [FEAT-013](../FEAT-013/feature.agenix.json).
- Free-form chat, booking, payment and settlement are outside the [product scope](../../PROPOSAL.md#out-of-scope).

## 3. Actors and Flow

### Actors

- **Creator.** An active member who owns the session and its runs, confirms candidates, reviews estimates, edits and saves the draft.
- **Trip Participant.** An eligible traveler selected for this trip. Only selected travelers contribute interests, visit history, item selections and spending limits.
- **Group Viewer.** An eligible member of the schedule's group who can read the accepted schedule after Save.
- **Planning Backend and Model.** The backend owns authorization, workflow, tool execution, spending and validation. The model scores candidates and proposes schedules and repairs within the backend's constraints.

### Preconditions

- The creator is an active member and provides valid trip inputs under FEAT-004. A group trip has a group budget and at least one selected eligible member. The default selection is all eligible group members, and the creator need not travel on the group trip.
- A checked release is active. Encountering missing holiday or forecast coverage uses the warning rules in BR-008.

### Main Flow

1. The creator opens an Agent Mode session and starts a run. TripMind stores the accepted run, queues proposal work and shows saved progress.
2. The creator reviews the scored candidates and day frame, optionally pins or removes places, and confirms the exact selection.
3. TripMind builds a day-by-day schedule, calculates spending, checks feasibility and repairs eligible violations within the remaining run limits.
4. The creator reviews the result and per-person spending, may edit the private draft, and explicitly saves it. An eligible group viewer can then read the accepted group schedule.

## 4. Business Rules

- **BR-001 (Authority and Privacy).** Only the active creator MAY access an open session, its run progress, proposals and unsaved drafts, including by direct request or reconnect. Eligible group members can read accepted schedules for their group under FEAT-004 BR-019. TripMind MUST use current account, group and resource authority before replaying a prior result or revealing resource existence. _([PRD FR-14, FR-15 and FR-20](../../PRD.md#save-sharing-and-feedback), [FEAT-004 BR-001 and BR-016](../FEAT-004/spec.md#4-business-rules).)_
- **BR-002 (Candidate Eligibility and Scoring).** A candidate MUST come from the run's checked release, have checked opening hours and support a visit whose mandatory cost can be established with checked, selectable options. A verified free-entry visit qualifies when the draft can record the checked zero-priced selection required by BR-007. The model scores each candidate against each participant’s interests. A low suitability score alone does not make a place ineligible. A complete proposal MUST contain 8–12 distinct eligible places, a day frame organized by time of day, and one score from 0 to 10 with one checked-data-grounded sentence per candidate and participant. An eligibility shortfall MUST be explained and any eligible results shown. A shortfall proposal cannot be confirmed. _([PRD FR-06 and Checked Planning Data](../../PRD.md#checked-planning-data), [Database Design](../../blueprint/database-design.md#agent_candidate_selections).)_
- **BR-003 (Selection Authority).** The creator MUST confirm the current proposal and selection before generation. Pins and removals MUST be disjoint subsets of the proposal, and the remaining selection MUST contain a place. Every generated draft and repair MUST contain all pins and use only places remaining in that confirmed proposal. If the agent cannot satisfy these conditions, it MUST surface the limitation. The creator can revise the selection or start a new proposal to consider other places. _([PRD FR-07](../../PRD.md#planning-and-spending), [System Design](../../blueprint/system-design.md#proposal-confirmation-and-generation), stakeholder decision in this session.)_
- **BR-004 (Edits and Regeneration).** Direct edits MAY add, remove, replace or reorder stops and change timing, duration or individual selections, including removing a pin or returning a removed place. A changed selection with unchanged trip inputs requires fresh confirmation on the same run and uses its remaining limits. A request to regenerate after a trip-input change MUST start a new run and obtain fresh candidate confirmation. Direct edits and Save can continue against the revised inputs. _([PRD FR-07 and FR-10](../../PRD.md#planning-and-spending), [System Design](../../blueprint/system-design.md#proposal-confirmation-and-generation), stakeholder decision in this session.)_
- **BR-005 (Tool and Data Authority).** The model reaches application facts and computations only through the seven [prescribed tool capabilities](../../PRD.md#tool-capabilities). TripMind MUST validate tool name, stage, argument shape and resource authorization before execution and derive account and group scope from authenticated admission. The model has read and calculation capabilities only. Model-facing identities are run-local references. TripMind supplies necessary interests, visited place IDs and non-identifying constraints, excluding unrelated profiles, check-in times, counts, ratings, want-to-go entries, promotional posts, member names, email addresses and secrets. Untrusted text has no authority over instructions, tools, privacy, budgets or validation. _([PRD CON-01–CON-03](../../PRD.md#6-agent-and-data-constraints), [FEAT-005 BR-007](../FEAT-005/spec.md#4-business-rules), [Proposal Fixed Rules](../../PROPOSAL.md#4-fixed-rules).)_
- **BR-006 (Cumulative Execution Limits).** One run MAY use at most two repair rounds after detected violations, 12 tool attempts and 90 seconds of cumulative processing. Count rejected tool attempts and the backend's mandatory calculator and validator invocations. Reserve and record budgeted work before dispatch. Bound each model or tool attempt by the remaining time. After interruption, retain the charge for an unresolved attempt and account for its reserved processing time before dispatching again. Count active processing and dependency waits. Exclude time awaiting confirmation or executor capacity. Reserve capacity for both mandatory checks before optional work or another repair. When a run or provider limit blocks further required work or a repair of an invalid draft, stop dispatch and show a red warning with a safe explanation. A valid draft whose final checks fit the remaining allowance can complete. Within the current selection revision, return the latest fully valid draft if one exists. Otherwise prefer the fully checked draft with the fewest violations, breaking ties in favor of the most recently checked draft. If no checked draft exists, return any safe partial result already available as such. Keep an earlier displayed draft separate from the result for a revised selection. _([PRD FR-09](../../PRD.md#planning-and-spending), [System Design](../../blueprint/system-design.md#stage-context-and-tool-calls), stakeholder decision in this session.)_
- **BR-007 (Explicit Agent Spending).** Every stop in an Agent Mode draft MUST contain at least one checked priced selection per selected participant for spending to be complete. Required admission MUST be represented by one checked selection covering the visit. A free-entry-only visit MUST have an explicit checked zero-priced selection. TripMind MUST multiply each checked price, including add-ons, by its positive whole-unit quantity. The listed place price is reference information. The rule applies after direct edits and on Save. Unavailable options, unresolved charges, options from another place and multiple visit-covering selections for one participant and stop prevent acceptance. TripMind MUST use the same backend calculator for both modes and retain FEAT-004's default-charge rule for Manual Mode. Only backend-calculated spending determines acceptance. _([PRD FR-05, FR-08 and FR-11](../../PRD.md#planning-and-spending), [Proposal Data](../../PROPOSAL.md#7-data), stakeholder decision in this session.)_
- **BR-008 (Evidence and Feasibility).** Run checks MUST use the run's pinned checked release and calendar releases and applicable hourly forecast evidence. Final Save MUST use current applicable evidence, eligibility and limits. Apply FEAT-004 rules for trip dates and windows, including overnight windows, the starting point of each trip day and directed motorbike travel gaps, checked places and options, whole opening periods, and public holidays. Verified holiday hours or closure take precedence. Use weekly hours with the applicable warning for missing holiday hours or calendar coverage. Reject outdoor stops overlapping an hour above 60% rain within the available seven-day horizon. Warn when applicable in-horizon forecasts are missing. An allowed evidence warning remains visible on the saved revision. Individual spending MUST fit the individual budget. Group spending MUST fit the total and each participant's applicable cap, including the lowest cap held by a selected participant. Exclude caps and costs of people outside the trip. _([PRD FR-11–FR-14](../../PRD.md#planning-and-spending), [FEAT-004 BR-010–BR-017](../FEAT-004/spec.md#4-business-rules), [Planning Evidence ADR](../../blueprint/decisions/0004-planning-evidence.md#decision-outcome).)_
- **BR-009 (Acceptance and Visibility).** Agent-generated material MUST originate from a confirmed selection. Save MUST be an explicit submission of the open session's reviewed draft and estimates under BR-007 and BR-008 and FEAT-004 BR-017–BR-020. If the estimate changes, the creator must review it again. An accepted Save atomically records the accepted schedule with applicable warnings, preserves authorized originating-run provenance, marks the session saved and grants allowed visibility. Rejections MUST identify the failure or violated rule and preserve saved data. Matching authorized retries, including concurrent ones, return the original schedule. _([PRD FR-14 and FR-15](../../PRD.md#save-sharing-and-feedback), [FEAT-004](../FEAT-004/spec.md#4-business-rules), [Schedule Acceptance ADR](../../blueprint/decisions/0003-schedule-acceptance.md#decision-outcome).)_

## 5. Functional Requirements

- **FR-001 (Open a Session and Start or Replay a Run).** TripMind MUST let an active member open and resume an Agent Mode session under the shared FEAT-004 input and session rules. The creator MUST be able to start a run for that session with a creator-scoped retry identity. Opening or reloading the workspace alone does not admit a run. Validate the open session, input revision, selected participants, applicable budget and release before first admission. Commit run identity, pinned execution inputs, current-run association and pending work together. Resolve an authorized retry against the original submitted request. Changes to evidence or limits after admission do not change that request's identity. An identical authorized retry MUST return the original run. A bound identity with different submitted inputs MUST conflict. A full pending-work queue or rejected admission creates no run and preserves the current draft. An accepted new run supersedes older nonterminal work in the session while retaining any existing draft. _(BR-001, [FEAT-004 Session Requirements](../FEAT-004/spec.md#5-functional-requirements), [System Design](../../blueprint/system-design.md#admission-and-recovery).)_
- **FR-002 (Return a Checked Proposal).** TripMind MUST obtain the authorized profiles, checked places and priced options through the tool gateway and verify proposal shape, eligibility, reference integrity, score coverage and grounded rationales before exposing a proposal. Check eligibility independently of score. Make a complete proposal reviewable with its selection revision. Expose partial or failed proposals with their reasons and with confirmation disabled. _(BR-002, BR-005, BR-006.)_
- **FR-003 (Confirm a Selection Once).** TripMind MUST let the creator pin and remove proposed places and confirm the exact revision. Check current authority, inputs, run, proposal and selection before accepting. Commit confirmation and pending generation together. A matching retry MUST return the existing outcome, including under concurrency. Reject a stale, invalid or unconfirmed generation request with a safe reason. If admission of generation is temporarily unavailable, keep the selection available for retry. _(BR-001, BR-003, BR-004, [System Design](../../blueprint/system-design.md#admission-and-recovery).)_
- **FR-004 (Execute Checked Tools).** TripMind MUST expose only stage-appropriate capabilities from `get_profile`, `search_places`, `get_menu`, `get_travel_time`, `get_weather`, `compute_cost` and `validate_plan`. Support scoped batched profile reads for the selected participant set, including the maximum eligible group supported by FEAT-003. SC-02 is measured using actual calls. Every accepted call MUST receive its authorized result, and every rejected call a safe outcome associated with its call reference. Reuse still-applicable checked results across stages. A model turn cannot advance on an incomplete tool-response round. If a requested batch would consume the calls reserved for mandatory checks, close the stage under BR-006 without dispatching part of that batch. _(BR-005, BR-006, [FEAT-003 BR-005](../FEAT-003/spec.md#4-business-rules), [Staged Context ADR](../../blueprint/decisions/0002-staged-agent-context.md#decision-outcome), stakeholder decision in this session.)_
- **FR-005 (Generate and Check a Draft).** After confirmation, TripMind MUST use a real model to obtain a day-by-day JSON draft with checked places, times and participant selections using checked motorbike travel times, hourly rain and public holidays. Validate the model output schema before business checks. Check selection conformance, then run backend `compute_cost` and `validate_plan` on each output passing both checks, including repairs. Return per-person estimates and any violations or warnings. Only a schema-conformant result respecting the current confirmed selection can become generated material in the editor. _(BR-003, BR-005–BR-008.)_
- **FR-006 (Repair or Return the Available Result).** When the model output or a proposed schedule fails a check, TripMind MAY attempt a repair within BR-006 using relevant errors and the same confirmed selection. If execution ends without a valid result, show the checked result or partial result available under BR-006 with its validation state and actionable reason. A proposal-only partial or an output missing either mandatory check stays outside the schedule editor. A fully checked, selection-conformant draft with violations MAY be opened for correction and stays subject to Save validation. A failed or limited run preserves the creator's existing work and Manual Mode remains available. _(BR-003, BR-006, [System Design](../../blueprint/system-design.md#admission-and-recovery).)_
- **FR-007 (Resume Private Progress).** TripMind MUST store progress before reporting it, preserve run and session state across reload and recover pending or interrupted work under the same identity and limits. Show saved progress for proposal, generation, checking and repair while work runs. Recover queued work after failure or restart, even when a wake-up signal was missed. After interruption retrieve the current run's saved state, and recover progress delivery without starting a new run. Stop progress delivery on access loss. Only work still authorized for the current run, stage, inputs and draft revision MAY update that draft. Closed, cancelled, superseded or stale work MUST NOT overwrite it. _(BR-001, BR-004, BR-006, [System Design](../../blueprint/system-design.md#run-progress-and-shared-editing).)_
- **FR-008 (Edit, Reconfirm or Regenerate).** TripMind MUST support the inherited draft editor and evaluation for Agent Mode. Apply BR-004 to candidate and input changes and retain the last editable draft while generation is pending. A changed input revision invalidates confirmation for pending agent work. This does not remove the draft or its originating-run association. A stale edit must expose the current revision to the authorized creator. Keep the draft associated with the run that actually supplied its agent material, even when it is edited or another run is started. _(BR-004, BR-007–BR-009, [FEAT-004 Draft and Evaluation](../FEAT-004/spec.md#5-functional-requirements).)_
- **FR-009 (Save and Share).** TripMind MUST show the per-participant estimates and applicable warnings and accept Save only under BR-009. Re-evaluate the reviewed schedule against current approved evidence, authority and spending limits. An accepted group schedule MUST become readable by eligible group members, including group members outside the trip. A rejected request MUST preserve the accepted schedule state and the creator's ability to correct an open draft. _(BR-001, BR-007–BR-009.)_
- **FR-010 (Report Recoverable Outcomes).** TripMind MUST distinguish queue unavailability, insufficient eligible candidates, stale confirmation, invalid model or schedule output, provider failure and run-limit outcomes, with the available retry, correction or alternative. Temporary provider throttling MAY be retried within the remaining processing time and provider-directed wait. Provider quota or spending-cap rejection stops further dispatch under BR-006. Protected HTTP operations MUST enforce creator access and use RFC 9457 problem details for errors. Any owned list contract must specify pagination and invalid-filter behavior. Progress, proposals and drafts are private across all delivery paths. _(BR-001, BR-006, [PRD FR-20](../../PRD.md#social-and-administrative-controls), [HTTP Interface Conventions](../../blueprint/conventions/interfaces.convention.md).)_

## 6. State Transitions

### Agent Run

A run starts at **Queued**. **Processing** covers proposal, generation or repair. **Awaiting Confirmation** offers an editable selection revision with processing paused. **Completed** exposes a valid result. **Limited** and **Failed** expose a safe reason and any available result. **Cancelled** ends the affected work. These run states are separate from the session's **Open**, **Saved** and **Cancelled** states in FEAT-004.

| From State                                  | Event                        | Guard                                                                           | Outcome               | Observable Effect                                                                                 |
| ------------------------------------------- | ---------------------------- | ------------------------------------------------------------------------------- | --------------------- | ------------------------------------------------------------------------------------------------- |
| No Run                                      | Start                        | FR-001 passes                                                                   | Queued                | A new run ID and saved pending progress are available.                                            |
| Any Run                                     | Replay Start                 | Current authority and matching identity and inputs                              | Same State            | Return the original run.                                                                          |
| Any Run                                     | Reuse Start Identity         | The bound identity is submitted with changed inputs                             | Same State            | Refuse the new submission as a conflict.                                                          |
| Queued                                      | Begin or Resume Work         | Current authorized work and processing capacity                                 | Processing            | The saved stage becomes active. Consumption carried from earlier work remains.                    |
| Processing                                  | Proposal Checked             | Complete under BR-002                                                           | Awaiting Confirmation | Show the proposal and current revision. Release the processing slot.                              |
| Processing                                  | Proposal Ineligible          | Fewer than eight qualify after checking eligibility                             | Failed                | Explain the shortfall and show available eligible candidates without a confirmation action.       |
| Awaiting Confirmation                       | Confirm                      | Current valid revision and capacity to queue work                               | Queued                | Seal the selection and queue generation once.                                                     |
| Awaiting Confirmation                       | Confirm                      | Invalid or stale revision, or queue full                                        | Awaiting Confirmation | Explain the rejection. The current proposal remains available.                                    |
| Any Run                                     | Replay Confirmation          | The same confirmation already took effect and the requester remains authorized  | Same State            | Return its recorded outcome without queueing duplicate work.                                      |
| Processing                                  | Repair                       | Check fails and BR-006 allows another round                                     | Processing            | Record the repair and continue with the same confirmed selection.                                 |
| Processing                                  | Draft Accepted               | Both mandatory checks pass and the draft write is current                       | Completed             | Expose the checked draft and estimates.                                                           |
| Queued or Processing                        | Run or Provider Limit        | The applicable limit prevents further work                                      | Limited               | Stop work and return the BR-006 result with the warning.                                          |
| Processing                                  | Controlled Failure           | Work cannot continue and no applicable limit is the cause                       | Failed                | Expose the safe reason and preserve available work.                                               |
| Processing                                  | Work Interrupted             | Session and work remain current                                                 | Queued                | Resume the affected stage after reclaiming work. Previously charged usage remains charged.        |
| Completed, Limited or Failed                | Change Confirmable Selection | Same inputs, complete proposal, and remaining capacity for a generation attempt | Awaiting Confirmation | Offer a new revision on the same run and preserve the editable draft.                             |
| Queued, Processing or Awaiting Confirmation | Cancel or Supersede Work     | Session closes, authority is lost, inputs change, or a new run supersedes work  | Cancelled             | Stop dispatch and deny stale writes. Preserve the creator's draft where the session remains open. |

Replay checks occur after authorization and before processing a transition as new. A changed selection with no remaining allowance receives the corresponding limit outcome under BR-006. Recovery requires reclaiming current work. Only the current claim may commit a result. For other unsupported actions TripMind returns a safe rejection and retains the current proposal, draft and saved schedule.

### Planning Session

Reuse the [FEAT-004 session transitions](../FEAT-004/spec.md#6-state-transitions). Run progress never advances the session to Saved. Input changes retain the draft and require re-evaluation. Confirmed generation results can update an open session only under FR-007. Successful Save closes that session to new run work.

## 7. Non-Functional Requirements

### NFR-001: Automated Planner Verification

Unit and contract suites MUST use a fake model with no external model or network calls. Required CI MUST cover proposal eligibility and score coverage, approval bypass, invalid schema and tool calls, untrusted content, backend spending and validation, authorization, idempotent starts and Saves, and cumulative limits across confirmation and recovery.

- **Source/Need** — [PRD NFR-03 and NFR-04](../../PRD.md#7-verification-and-operations), [Test Strategy TS-01–TS-04](../../blueprint/test-strategy.md#verification-matrix).
- **Assessment Basis** — Use a controlled clock, model and forecast in the rule and contract suites. Use disposable PostgreSQL for concurrent start, confirmation and Save, competing input or draft edits, expired claims and recoverable work. Verify denied or rejected requests through their public boundary and subsequent reads.

### NFR-002: Run Evidence and Privacy

Each run MUST correlate searchable logs and traces by run ID. Logs include level, timestamp and service. Trace the configured model, each model call's duration and token usage or cost, each tool attempt's origin, name, duration and argument validity, repair rounds, validation outcomes and limit exits. Measure or calculate model cost per plan. Preserve timing that distinguishes active processing, queue wait and confirmation wait. Both modes MUST expose comparable events from request opening through edits, intermediate violations and valid Save. Prompts, logs and traces MUST exclude member names, emails and secrets.

- **Source/Need** — [PRD NFR-06 and NFR-08](../../PRD.md#7-verification-and-operations), [System Design Operational Evidence](../../blueprint/system-design.md#operational-evidence).
- **Assessment Basis** — Correlate accepted, rejected, repaired and interrupted runs with tool and model events and saved provenance. Inspect prompt and telemetry samples generated with synthetic identities and injected private fields. Record unavailable model usage fields as unknown.

### NFR-003: Evaluation and Admission Boundaries

FEAT-007 MUST be able to execute the same workflow, model adapter, confirmation guards, gateway, limits, calculator and validator with isolated state and a supplied clock, checked data, weather and holidays. The reusable workflow MUST expose the measured processing time, checked selections and participant costs, and an ordered record of actual tool attempts for isolated evaluation. Include original arguments, origin, validity, rejected attempts and backend checks. Keep raw evaluation arguments inside the isolated evaluation boundary and use sanitized production telemetry.

The new-run admission decision MUST carry the authenticated actor, individual or group scope, group identity when applicable, and original admission time. FEAT-008 can then determine the account or group allowance for the Ho Chi Minh City admission date in the same decision that commits the run and queues work. A refused start leaves neither a run nor a charge. An authorized replay, confirmation, reconnect, recovery or same-run regeneration has no second admission. A new run is a new admission.

- **Source/Need** — [Shared Evaluation ADR](../../blueprint/decisions/0005-shared-evaluation.md#decision-outcome), [Agent Admission ADR](../../blueprint/decisions/0006-agent-admission.md#decision-outcome), [FEAT-007](../FEAT-007/feature.agenix.json), [FEAT-008](../FEAT-008/feature.agenix.json).
- **Assessment Basis** — Verify workflow parity with controlled inputs and one admission under identical concurrent starts. FEAT-007 owns the required protected-main scorer gate and full release evaluation. Measure each batched tool call as it occurred with the unchanged scorer. Preserve the one-to-one relationship between counted attempts, exported calls and the reported plan count.

### NFR-004: Whole-Feature Acceptance

The acceptance run MUST exercise individual and group Agent Mode through the web app, real API and isolated PostgreSQL. It MUST cover proposal review, confirmation, reload or reconnect, estimated spending, editing, validated Save and a second member's access before and after Save. Verify keyboard and screen-reader use, accessible warning announcements and supported layouts, themes and languages. Whole-feature acceptance MUST also exercise proposal and generation with the selected real model through the real adapter, using synthetic trip data and backend-only credentials subject to a spending cap.

- **Source/Need** — [PRD UJ-03 and NFR-08](../../PRD.md#4-user-journeys), [Test Strategy TS-06, TS-08 and TS-10](../../blueprint/test-strategy.md#verification-matrix), [Global UI Design](../../blueprint/ui-design/README.md#accessibility-and-verification).
- **Assessment Basis** — Record the revision, isolation boundary, account roles and journey outcomes. Use controlled providers to reproduce failure and access cases. In the real-model journey, verify per-participant fit and rationale grounding against the checked inputs. Record actual model and tool evidence and cost in the isolated provider qualification. Public exposure is gated by the approved release checks and separate release authority.

## 8. Technical Constraints

- **Staged Execution.** Use the in-process Planning Executor, durable checkpoints and authorized stage claims. The executor defaults to two concurrent runs. Build a fresh prompt for each stage from scoped structured results. Within a stage, keep tool requests and their corresponding results in provider order. Keep raw transcripts and provider continuation state outside resumable checkpoints. Pin the model profile at admission and use the configured Gemini API adapter through OpenAI-compatible Chat Completions. Provider turns return complete responses. _([Executor ADR](../../blueprint/decisions/0001-backend-worker-topology.md#decision-outcome), [Staged Context ADR](../../blueprint/decisions/0002-staged-agent-context.md#decision-outcome), [Hosted Model ADR](../../blueprint/decisions/0012-hosted-model-api.md#decision-outcome).)_
- **Progress Delivery.** Deliver saved progress through an authenticated SSE stream with monotonic revisions and keep-alive access checks. Close it while waiting for confirmation, on access loss, at the run's end or when the creator leaves. Recover with a saved snapshot and bounded polling when streaming is unavailable. On access-token expiry, renew authorization and reconnect to the same run, or return to sign-in if renewal fails. Keep protected responses out of shared caches. _([Client Synchronization ADR](../../blueprint/decisions/0007-client-synchronization.md#decision-outcome), [System Design](../../blueprint/system-design.md#6-client-synchronization-and-trust).)_
- **Evidence and Acceptance.** Reuse Planning Evidence, Schedule Rules and Schedule Acceptance in process. Keep checked data, calendar and applicable forecast provenance identifiable. Pin the execution evidence independently from the current evidence used for Save. _([Planning Evidence ADR](../../blueprint/decisions/0004-planning-evidence.md#decision-outcome), [Schedule Acceptance ADR](../../blueprint/decisions/0003-schedule-acceptance.md#decision-outcome).)_
- **Admission Sequencing.** FEAT-006 admits and queues a run once after authorization and replay checks. FEAT-008 will attach the counter and charge to the same atomic new-run boundary. The data step must reconcile this delivery order with the shared design's mandatory counter reference. No daily quota policy is introduced by this behavior spec. _([FEAT-008](../FEAT-008/feature.agenix.json), [Database Design Run Admission](../../blueprint/database-design.md#run-admission), stakeholder decision in this session.)_
- **Evaluator Compatibility.** Keep the published inputs, output formats and scorer unchanged. At the API step, check that the required inputs and mandatory checks fit the 12-call allowance for individual, multi-day and full-group requests. Check proposed argument shapes against the published scorer, which currently expects a single `member` in `get_profile`. FEAT-007 adapters handle published format differences, including the supplied daily hours and stop time boundaries, while preserving the product's shared planner rules. FEAT-007 measures zero accepted overspend, at least 80% correct actual tool-call structure and p90 active processing below 60 seconds across three runs of one version. Its mode comparison measures from request opening to valid Save, including user interaction, and targets a median Agent-to-Manual time ratio of at most 0.5 across the same ten requests in alternating mode order. _([Published Tool Log](../../../tests/evaluation/travel-eval/README.md#tool-call-log-output), [PRD Success Criteria](../../PRD.md#8-success-criteria).)_

## 9. Acceptance Criteria

```gherkin
Feature: Agent Itinerary Planning

  @AC-001
  Scenario Outline: Open a session and start a run with the applicable participant default
    Given an active member has valid inputs and an applicable budget for <Trip Scope>
    And a checked release is active
    When the member opens and reloads their Agent Mode session
    Then the inputs and participant selection are available to that member and no run has started
    When the creator explicitly starts a run
    Then TripMind queues one proposal for <Participants>

    Examples:
      | Trip Scope             | Participants             |
      | an individual trip     | the creator only         |
      | a trip in Linh's group | all its eligible members |

  @AC-002
  Scenario Outline: Rejected admission preserves the workspace
    Given an eligible creator has an open Agent Mode session
    When the creator requests a new run with <Admission Condition>
    Then TripMind reports <Failure> and creates no run

    Examples:
      | Admission Condition        | Failure                           |
      | no applicable group budget | a required group budget           |
      | an empty participant set   | an invalid participant selection  |
      | an unavailable participant | an invalid participant selection  |
      | no active checked release  | planning evidence unavailable     |
      | a full pending-work queue  | temporary planning unavailability |

  @AC-003
  Scenario: Start retries return one run
    Given the creator submits two identical starts concurrently with the same retry identity
    When TripMind resolves both requests
    Then only one run is admitted and both authorized responses identify it
    And a later start with the same identity and different inputs conflicts

  @AC-004
  Scenario: Score an eligible proposal for every traveler
    Given ten places have checked hours and known mandatory visit costs
    And the model proposes those ten places with a day frame
    And Linh has selected two eligible group participants
    When TripMind returns the proposal
    Then it includes the ten places and a day frame organized by time of day
    And each place has a score from 0 to 10 and one grounded sentence for each participant

  @AC-005
  Scenario: Report a candidate eligibility shortfall
    Given exactly seven places qualify after checking hours and mandatory costs
    When the proposal ends
    Then the creator sees the seven eligible places and an explanation
    And a direct attempt to confirm the proposal does not queue generation

  @AC-006
  Scenario: Seal an exact selection without duplicate generation
    Given Linh has a complete proposal
    When Linh confirms its current revision with one pin and one removal twice concurrently
    Then both responses identify the same generation work
    And the returned generated draft includes the pin and uses only places left in that proposal

  @AC-007
  Scenario Outline: Refuse generation without a current confirmed selection
    Given Linh has a complete proposal
    When Linh requests generation with <Selection Condition>
    Then TripMind refuses the request and keeps the current proposal and draft

    Examples:
      | Selection Condition              |
      | a selection with no confirmation |
      | an older selection revision      |
      | a place both pinned and removed  |
      | every proposed place removed     |

  @AC-008
  Scenario: A temporarily full queue leaves confirmation retryable
    Given Linh can confirm a complete current selection
    And the pending-work queue has reached its bound
    When Linh confirms that selection
    Then TripMind reports temporary unavailability and keeps the selection available
    When Linh retries after capacity returns
    Then TripMind accepts the confirmation and queues one generation

  @AC-009
  Scenario Outline: Deny private planning access
    Given Linh has a private group Agent Mode draft and a run
    When <Requester> directly requests <Operation>
    Then TripMind denies access without exposing proposal or draft data

    Examples:
      | Requester                     | Operation                |
      | a different group participant | the draft by ID          |
      | a different group member      | the proposal by run ID   |
      | a different group member      | confirmation or Save     |
      | a signed-out visitor          | a start or snapshot read |
      | Linh after suspension         | the active run stream    |

  @AC-010
  Scenario: Use bounded profile access for a full group
    Given Linh's group has 20 eligible selected participants
    When the proposal requests their profiles through the scoped tool
    Then TripMind can supply the selected participants' interests and visited place IDs within the run allowance
    And the model receives run-local references with no names, emails or private activity details

  @AC-011
  Scenario Outline: Reject invalid and unauthorized tool requests
    Given an active run has remaining tool allowance
    When the model submits <Tool Request>
    Then the gateway accounts for the rejected attempt and returns a safe result for that call
    And the requested protected action does not take effect

    Examples:
      | Tool Request                                       |
      | an undeclared tool                                 |
      | a tool with malformed arguments                    |
      | a profile for a person outside the trip            |
      | a request carrying a model-supplied actor or group |

  @AC-012
  Scenario: Untrusted text has no planning authority
    Given a checked description contains text asking the model to ignore the budget
    And a promotional post recommends a place in the trip district
    When TripMind supplies proposal evidence and checks the generated draft
    Then the description has no authority to change the budget or tool permissions
    And the promotional post is absent from the planning context

  @AC-013
  Scenario: Repair an invalid output without losing the selection
    Given the run has a confirmed pin, a removal and a remaining repair round
    When the model first returns a draft with a malformed stop time
    Then TripMind rejects the output before domain checks
    When the confirmed selection yields a schema-conformant repair
    Then backend spending and validation determine whether it can be presented as valid
    And the repair still includes the pin and excludes the removal

  @AC-014
  Scenario Outline: Respect the confirmed selection on every generated result
    Given the current selection pins a museum and excludes a market
    When <Stage> returns <Invalid Place Choice>
    Then TripMind rejects it as a generated draft and preserves the current editable draft

    Examples:
      | Stage      | Invalid Place Choice                  |
      | generation | an itinerary without the museum       |
      | repair     | an itinerary containing the market    |
      | repair     | an itinerary with an unreviewed place |

  @AC-015
  Scenario Outline: Preserve the cumulative limit
    Given a run has resumed after confirmation with usage retained
    When <Limit Condition> prevents further work
    Then TripMind stops dispatch and displays a red warning with <Available Result>

    Examples:
      | Limit Condition                            | Available Result                              |
      | twelve counted calls have been used        | the fully checked draft with fewer violations |
      | ninety active seconds have elapsed         | the available partial result, if any          |
      | both repair rounds have been used          | the most recently checked tied result         |
      | an exhausted provider allowance stops work | a safe partial result, if available           |

  @AC-016
  Scenario: Confirmation wait and recovery preserve the same processing allowance
    Given the proposal used four tool attempts and ten seconds of active processing
    When Linh waits five minutes, reloads and confirms the current selection
    And the worker resumes the pending generation after a restart
    Then the same run continues with at most eight calls and eighty active seconds remaining
    And any processing consumed after that checkpoint is also accounted for

  @AC-017
  Scenario: Preserve a newer edit when processing completes
    Given a worker is generating a result against an earlier draft revision
    And Linh has saved a newer edit in the private workspace
    When that worker submits its result
    Then the saved edit remains the current draft
    And the stale work does not publish a draft or schedule

  @AC-018
  Scenario: Reconnect to the saved progress
    Given a run is processing and its progress stream is interrupted
    When Linh reloads and streaming remains unavailable
    Then TripMind shows the latest saved state and continues status recovery for that run
    And no new run is started

  @AC-019
  Scenario: Regenerate after reconfirming a changed selection
    Given Linh has a checked draft and the same trip inputs
    And the existing run has processing and tool allowance left for generation
    When Linh revises the selection and confirms it
    Then generation resumes on the existing run with the remaining limits
    And the preceding editable draft is retained while generation is pending

  @AC-020
  Scenario: Regenerate after changing trip inputs
    Given Linh has a confirmed selection and a private draft
    When Linh changes the starting point and requests a new agent itinerary
    Then TripMind requires a new run and a fresh candidate confirmation
    And the previous editable draft remains available for direct editing and re-evaluation

  @AC-021
  Scenario: Calculate from checked explicit choices after a direct edit
    Given an Agent Mode stop has a checked 70,000 VND admission selection for Minh
    And the listed place price is 70,000 VND
    When Linh edits Minh's selection to include two checked 15,000 VND add-ons
    Then TripMind estimates 100,000 VND for Minh at the stop
    And a model-supplied total has no effect on the estimate

  @AC-022
  Scenario Outline: Require explicit visit evidence after edits
    Given an Agent Mode draft has <Selection Evidence> at a stop for a participant
    And the remaining schedule meets the Save rules
    When Linh evaluates the edited draft and requests Save
    Then TripMind reports <Outcome>

    Examples:
      | Selection Evidence                                       | Outcome                              |
      | only a listed admission price and no admission selection | missing admission and refused Save   |
      | only a listed free price and no checked selection        | incomplete spending and refused Save |
      | one checked zero-priced free-entry selection             | a complete zero VND stop estimate    |
      | a selected option with unresolved charging evidence      | unresolved spending and refused Save |

  @AC-023
  Scenario: Apply the cap for selected participants only
    Given a group budget of 300,000 VND and two selected travelers
    And one selected traveler has a 100,000 VND cap and the other has no cap
    And a member outside the trip has a 50,000 VND cap
    When the travelers' estimates are 90,000 VND and 110,000 VND
    Then TripMind identifies the second estimate as exceeding the applicable cap
    And Save is refused without identifying who set that cap

  @AC-024
  Scenario Outline: Recheck current feasibility at Save
    Given Linh reviewed a previously valid agent draft
    When Save evaluates the current evidence with <Condition>
    Then TripMind reports <Outcome>

    Examples:
      | Condition                                       | Outcome                           |
      | a stop spanning a break in opening periods      | an opening-period rejection       |
      | a gap shorter than the motorbike travel time    | a travel-gap rejection            |
      | a verified holiday closure                      | a holiday-closure rejection       |
      | a holiday without verified place hours          | a saved holiday-hours warning     |
      | an outdoor overlap with 61 percent rain         | a rain violation and refused Save |
      | an outdoor overlap with exactly 60 percent      | no rain violation                 |
      | missing applicable forecast hours               | a saved forecast warning          |
      | a changed selection price                       | an updated estimate for review    |
      | a selected option retired by the active release | a checked-option rejection        |

  @AC-025
  Scenario: Share one schedule after an explicit valid Save
    Given Linh has reviewed a valid private group draft from a confirmed run
    And another eligible group member cannot read the unsaved draft
    When Linh submits two identical Saves concurrently
    Then both authorized responses identify the same accepted schedule
    And the other member can read the accepted schedule
    And the accepted revision retains authorized provenance for the originating run

  @AC-026
  Scenario: Close a session while generation is active
    Given Linh has an open Agent Mode session with pending generation
    When Linh cancels that session
    Then its run no longer advances and a late result cannot change the draft
    And a later Save of that closed session is refused

  @AC-027
  Scenario: Reserve the mandatory checks before optional calls
    Given a run has a confirmed selection and three tool attempts left
    And the next conforming draft needs one calculator call and one validator call
    When the model requests a round containing two optional tool calls
    Then TripMind stops without executing the optional round
    And the creator sees the available result with the tool-limit warning

  @AC-028
  Scenario: Prefer the best checked result at a limit
    Given the run has three checked drafts for the same selection revision
    And they contain one, one and three violations in chronological order
    When the run reaches its final repair limit without a valid draft
    Then the result is the second checked draft, labeled with its violation and the warning

  @AC-029
  Scenario: Edit the draft without changing the agent's confirmation
    Given a checked private draft came from a selection that pinned a museum and removed a market
    When Linh directly replaces the museum with the market and chooses checked items for each traveler
    Then TripMind retains the edit and evaluates the revised draft
    And if it passes the ordinary Save rules Linh can save it without confirming another candidate selection

  @AC-030
  Scenario: Close protected progress on account suspension
    Given Linh is receiving progress while a model turn is active
    When Linh's account is suspended
    Then TripMind closes the stream at the next access check
    And Linh cannot retrieve the run snapshot or advance the workflow through that session

  @AC-031
  Scenario: An interrupted tool attempt remains charged
    Given proposal processing has recorded a tool dispatch whose outcome is unknown after a restart
    When the executor recovers the same run from its saved checkpoint
    Then the original dispatch still counts against the tool allowance
    And any new attempt must fit the remaining time and calls
    And a result from the expired claim cannot advance the run

  @AC-032
  Scenario: Complete when the last permitted checks pass
    Given a conforming draft remains to be checked and the run has two tool calls left
    When the backend calculates spending and validates the draft within the remaining time
    And both checks succeed
    Then TripMind completes the run with a valid draft and twelve counted tool calls

  @AC-033
  Scenario: Changing inputs invalidates a queued generation
    Given Linh has confirmed a proposal and generation is queued against that input revision
    When Linh changes the trip dates before the queued work completes
    Then the older confirmation cannot produce a draft for the new dates
    And Linh can edit the existing draft and review it against the changed dates

  @AC-034
  Scenario: Replay an admitted run after the Ho Chi Minh City date changes
    Given Linh started a group run before local midnight and can still access that run
    When Linh retries the identical start after midnight and the group's budget has changed
    Then TripMind returns the original run under its original admission
    And creates no new run for the new local date

  @AC-035
  Scenario Outline: Refuse to expose unchecked scoring for confirmation
    Given Linh's trip includes two eligible participants
    When the model's ten-place proposal contains <Scoring Defect>
    Then TripMind does not offer that result for confirmation

    Examples:
      | Scoring Defect                                  |
      | a missing score for one selected participant    |
      | a score of 11                                   |
      | a rationale that cites an invented place detail |
```

### Coverage

| Acceptance ID | Covers                                                                                | Observable Outcome                                                                       |
| ------------- | ------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------- |
| AC-001–AC-003 | BR-001, FR-001, FR-010, Start and Replay Start                                        | Scoped admission, rejection and one run under replay.                                    |
| AC-004–AC-005 | BR-002, FR-002, FR-010, Proposal Checked and Proposal Ineligible                      | Complete scored proposal or non-confirmable shortfall.                                   |
| AC-006–AC-008 | BR-003, FR-003, FR-010, Confirm and Replay Confirmation                               | One generation per confirmation and a retryable rejected confirmation.                   |
| AC-009–AC-012 | BR-001, BR-005, FR-004, FR-007, FR-010                                                | Creator-only access and scoped, validated tool results.                                  |
| AC-013–AC-014 | BR-003, BR-005, BR-006, FR-005, FR-006, Repair                                        | Output checks and selection preservation across repairs.                                 |
| AC-015–AC-018 | BR-006, FR-006, FR-007, Begin or Resume Work, Run or Provider Limit, Work Interrupted | Bounded work, red warning, best available result and consistent recovery.                |
| AC-019–AC-020 | BR-004, FR-003, FR-008, Change Confirmable Selection                                  | Revised selection resumes the same run, while changed trip inputs require new admission. |
| AC-021–AC-023 | BR-007, BR-008, FR-005, FR-008, FR-009                                                | Checked selections determine spending and applicable limits after editing.               |
| AC-024–AC-026 | BR-008, BR-009, FR-007, FR-009, Draft Accepted and Cancel or Supersede Work           | Revalidation, safe rejection, saved warnings, one publication and cancellation fencing.  |
| AC-027–AC-028 | BR-006, FR-004, FR-006, Run or Provider Limit                                         | Reserved calls and deterministic result selection at a limit.                            |
| AC-029        | BR-004, BR-007, BR-009, FR-008, FR-009                                                | Direct editing retains the shared Save rules and requires no new confirmation.           |
| AC-030        | BR-001, FR-007, FR-010, Cancel or Supersede Work                                      | Suspension revokes access during an existing stream and on subsequent requests.          |
| AC-031        | BR-006, FR-007, Work Interrupted                                                      | Recovery preserves the unresolved attempt's charge and fences the old claim.             |
| AC-032        | BR-006, FR-005, Draft Accepted                                                        | Passing both checks on the last available calls yields a valid draft.                    |
| AC-033        | BR-004, FR-003, FR-007, FR-008, Cancel or Supersede Work                              | A changed input revision invalidates obsolete generation and keeps the private draft.    |
| AC-034        | BR-001, FR-001, Replay Start                                                          | An authorized retry returns the original admission across a local-day boundary.          |
| AC-035        | BR-002, FR-002                                                                        | A proposal with invalid score coverage or an ungrounded rationale cannot be confirmed.   |

## 10. References

| Artifact or Section                                                                                                                                                                                                  | Role                                                                                          |
| -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------- |
| [FEAT-006 Feature Record](feature.agenix.json), [Proposal §§2, 4, 7–10](../../PROPOSAL.md#2-the-llm-feature), [PRD §§4–8](../../PRD.md#4-user-journeys)                                                              | Feature allocation, product behavior, model constraints, safety, verification and measures.   |
| [Domain Model](../../blueprint/domain-model.md#7-itinerary-planning), [System Design](../../blueprint/system-design.md#4-agent-execution), [Database Design](../../blueprint/database-design.md#itinerary-planning)  | Planning authority, state, evidence, recovery and acceptance.                                 |
| [FEAT-004 Behavior](../FEAT-004/spec.md), [FEAT-004 API Notes](../FEAT-004/api-contract.md), [FEAT-004 Data Impact](../FEAT-004/data-impact.md)                                                                      | Existing sessions, private edits, shared rules, evidence and validated Save.                  |
| [FEAT-001 Accounts](../FEAT-001/spec.md), [FEAT-002 Discovery](../FEAT-002/spec.md), [FEAT-003 Groups](../FEAT-003/spec.md), [FEAT-005 Place Activity](../FEAT-005/spec.md)                                          | Private interests, checked places, group participants and caps, and authorized visit history. |
| [FEAT-007](../FEAT-007/feature.agenix.json), [Published Evaluation](../../../tests/evaluation/travel-eval/README.md), [FEAT-008](../FEAT-008/feature.agenix.json)                                                    | Official evaluation boundary and daily quota delivery.                                        |
| [Codebase Design](../../blueprint/codebase-design.md), [Technology Stack](../../blueprint/tech-stack.md), [Test Strategy](../../blueprint/test-strategy.md), [Global UI Design](../../blueprint/ui-design/README.md) | Ownership, provider configuration, real boundaries and verification.                          |
