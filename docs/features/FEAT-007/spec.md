# Spec: Reproducible Agent Evaluation

> **Status:** Approved  
> **Owner:** TripMind  
> **Revision:** 2  
> **Last Updated:** 2026-12-15

## Context

FEAT-007 lets evaluators run TripMind's Agent Mode on fixed inputs, score fresh results, and compare Agent Mode with Manual Mode through valid Save. The [PRD verification and success criteria](../../PRD.md#7-verification-and-operations) define the measures. [FEAT-004](../FEAT-004/spec.md) owns Schedule Rules and Save. [FEAT-006](../FEAT-006/spec.md) owns Agent Mode behavior. The [Shared Planning Core ADR](../../blueprint/decisions/0005-shared-evaluation.md#decision-outcome) requires the CLI to exercise that same planner through isolated adapters.

Requirement IDs are local unless qualified. MUST denotes an obligation and MAY denotes a permitted choice. Money is measured in whole VND. Trip dates and hours use Ho Chi Minh City civil time.

## Scope

### In Scope

- A documented CLI for development, held-out, and project-owned requests, with fresh outputs compatible with the unchanged published scorer.
- Real-model scoring, three-run comparison, model-cost evidence, a reproducible development evidence set, and required merge and release qualification.
- Verification of the existing Agent Mode tools, run limits, confirmations, draft privacy, and backend Save validation. A paired application study measures time to valid Save in both modes.

### Out of Scope

- New planning UI, public endpoints, production persistence, or changes to the rules for planning, spending, or sharing. FEAT-004 and FEAT-006 own those contracts. [FEAT-008](../FEAT-008/spec.md) owns member daily allowance and its administration.
- Subjective scoring of interest fit, variety, or itinerary fullness. The [published scorer](../../../tests/evaluation/travel-eval/README.md#what-a-pass-does-not-mean) measures validity and execution metrics. Candidate grounding is verified against FEAT-006 separately.

## Actors and Flow

### Actors

- **Evaluator.** Supplies versioned inputs, runs the CLI and scorer, and reviews evidence. CI runs the same qualification path for the candidate revision.
- **Creator and Group Member.** Use separate synthetic member accounts to verify the real browser and HTTP flow. The creator confirms and saves. The other member verifies group visibility.
- **Comparison Participant.** Plans the same requests in both modes. The evaluator pairs and verifies their application events.

### Preconditions

- The evaluator has immutable published assets or identified project-owned fixtures, with the applicable checked data, weather, and calendar evidence. Held-out inputs are available only to authorized evaluators.
- Real-model runs use authorized credentials with an enforced provider spending cap. Application acceptance uses isolated state, synthetic accounts, and the candidate revision.

### Main Flow

1. The evaluator supplies a data folder and requests file, and selects a fresh output location. The CLI checks the inputs and begins an isolated batch.
2. For each request, the planner produces a proposal and, after confirmation under BR-002, generates and checks a draft. The CLI exports the actual attempts and available result under FR-003 and FR-004.
3. The evaluator scores the outputs, records the report and run identity, and compares three fresh runs. Input errors, incomplete execution, and score failures follow the [evaluation transitions](#state-transitions).
4. On the same candidate, the evaluator verifies the application journeys and records the paired time-to-Save comparison. Merge and release use the evidence required by NFR-004 and NFR-006.

## Business Rules

- **BR-001 (Fixed Run Evidence).** An evaluation uses the request's `asOf`, dates, daily hours, starting point, participants, budgets, caps, and interests with the supplied releases and frozen weather. The batch uses isolated state outside member daily allowances. The official evidence preserves the published scorer and published inputs byte for byte. _(Sources: [PRD NFR-02](../../PRD.md#7-verification-and-operations), [Evaluation Guide](../../../tests/evaluation/README.md#prepare-a-development-run), [FEAT-008 Scope](../FEAT-008/spec.md#2-scope).)_
- **BR-002 (Candidate Confirmation).** For a complete and confirmable proposal, the CLI MUST confirm the current selection through the shared transition with every proposed candidate still selected and no pins or removals. A shortfall or rejected confirmation cannot start generation. The CLI confirmation authorizes generation in isolated state only. The product creator's confirmation and explicit Save remain separate acts under FEAT-006. _(Sources: stakeholder decision, [Shared Planning Core ADR](../../blueprint/decisions/0005-shared-evaluation.md#decision-outcome), [FEAT-006 Business Rules](../FEAT-006/spec.md#4-business-rules).)_
- **BR-003 (Shared Authority and Limits).** The CLI and product limit model access to the same seven tools. The gateway takes authority from the run session, checks tool arguments, and treats untrusted content as data. Both entry points use the same stage schema checks, calculator, and validator. Each run allows at most two repair rounds, 12 tool attempts, and 90 seconds of processing across proposal, generation, and repair. Rejected attempts and mandatory backend checks count. Processing includes dependency waits and excludes queue and confirmation waits. At a limit, use FEAT-006's best available result and show a red warning in the product. _(Sources: [PRD FR-05–FR-09](../../PRD.md#planning-and-spending), [FEAT-006 BR-005–BR-008](../FEAT-006/spec.md#4-business-rules).)_
- **BR-004 (Independent Score and Save).** Official scoring uses the scorer's default lowest-cap policy. Schedule acceptance remains the shared backend Save decision on current applicable evidence. The product applies the lowest cap held by an eligible trip participant to every participant, and excludes the caps of people outside the trip. A trip with no caps uses its group total. A group request without a budget cannot start planning. _(Sources: [Published Spending Rules](../../../tests/evaluation/travel-eval/README.md#spending), [PRD SC-01](../../PRD.md#8-success-criteria), [FEAT-004 BR-010 and BR-017](../FEAT-004/spec.md#4-business-rules).)_

## Functional Requirements

- **FR-001 (Start an Evaluation).** The CLI MUST expose one documented command that takes a data folder and requests file and identifies its output location. Validate the published input structure, request identities, and required evidence coverage before invoking the model. Reject invalid input with an actionable diagnostic. Supply the planner with the request's fixed planning date and evidence under BR-001, without reading production state or calling a live forecast. _(BR-001, [Published Inputs](../../../tests/evaluation/travel-eval/README.md#requests-input).)_
- **FR-002 (Run the Shared Planner).** For each accepted request in a scored batch, the CLI MUST run the selected real model through the shared proposal, confirmation, generation, and checking workflow. Preserve request identity through the workflow. Confirm only under BR-002 and surface terminal outcomes, including shortfall, limited result, failed run, and interruption, with safe reasons. _(BR-002, BR-003, [FEAT-006 Evaluation Boundary](../FEAT-006/spec.md#nfr-003-evaluation-and-admission-boundaries).)_
- **FR-003 (Export Actual Tool Attempts).** Write fresh `tool-log.jsonl` with one row for every counted attempt, in execution order per request. Preserve tool name and original arguments before validation or correction. Represent malformed arguments as strings per the published format. Include rejected calls and backend checks. Retain attempt origin and validity in correlated, isolated evidence. The export MUST preserve batched calls as they occurred. _(BR-003, [Published Tool Log Format](../../../tests/evaluation/travel-eval/README.md#tool-call-log-output).)_
- **FR-004 (Export Actual Plan Results).** Write fresh `plans.jsonl` with at most one plan per request. For each representable result, export the actual stops, checked selections and quantities, backend participant costs, matching tool-attempt count, and measured processing seconds. A representable limited result retains its actual plan and its limited status in the run evidence. When there is no representable result, retain the request and its failure reason in the evidence so the scorer reports a missing plan. An interrupted or inconsistent export cannot serve as a completed run. _(BR-003, [Published Plan Format](../../../tests/evaluation/travel-eval/README.md#plans-output).)_
- **FR-005 (Score and Reproduce).** Document how to score fresh outputs with `eval.mjs` and rescore saved outputs without model access. Retain the actual report and verdict, including failures for missing plans. Keep exactly one reviewed real-model development evidence set under `tests/evaluation/` with the original `plans.jsonl`, `tool-log.jsonl`, scorer report, and a manifest identifying the code revision, model, configuration, input and scorer versions, and checksums. Keep routine outputs outside source control and held-out evidence access-restricted. _(BR-001, [Scorer Exit Codes](../../../tests/evaluation/travel-eval/README.md#output-and-exit-code), stakeholder decision on evidence retention.)_
- **FR-006 (Compare Real-Model Runs).** On the same revision, inputs, selected model, and effective configuration, record three fresh runs and compare request validity and overall verdicts, tool-call structure, p90 processing time, and model cost. Retain failures and missing results with the measured population. Development uses the complete published dev set. Qualification also covers the separate held-out set and at least ten project-owned cases spanning different caps, closures, outdoor weather, and untrusted instructions. _(NFR-002, NFR-003, [PRD NFR-01](../../PRD.md#7-verification-and-operations).)_
- **FR-007 (Measure Time to Valid Save).** Use the same ten requests in Agent and Manual Mode and alternate which mode runs first across the requests. Pair sessions by request. Measure elapsed server time from `planning_started` to the first `save_accepted` in each session, including user interaction and time spent reviewing and confirming. Retain edits, intermediate violations, rejected Saves, and failed or incomplete attempts. Report an incomplete comparison if any of the ten pairs lacks a valid elapsed time in either mode. _(NFR-005, [FEAT-004 Planning Events](../FEAT-004/spec.md#nfr-003-manual-mode-planning-measurement), [Test Strategy](../../blueprint/test-strategy.md#agent-and-manual-comparison).)_

## State Transitions

These states describe one evaluation batch. The planner and the product session retain the states defined by FEAT-006 and FEAT-004.

| From State                  | Event                    | Guard                                                                     | Outcome                     | Observable Effect                                                                             |
| --------------------------- | ------------------------ | ------------------------------------------------------------------------- | --------------------------- | --------------------------------------------------------------------------------------------- |
| Prepared                    | Start                    | Inputs valid and fresh output location available                          | Running                     | Start the shared planner for the identified requests.                                         |
| Prepared                    | Start                    | Invalid inputs or output location unavailable                             | Rejected                    | Report the problem before any model call.                                                     |
| Running                     | Finish Export            | Every request has a recorded outcome and available evidence is consistent | Ready to Score              | Expose fresh outputs and account for missing plans.                                           |
| Running                     | Interrupt or Fail Export | Batch stops or evidence cannot be accounted for                           | Incomplete                  | Identify the interrupted or incomplete batch. A retry is a fresh batch with separate outputs. |
| Ready to Score              | Score                    | Scorer exits `0` or `1`                                                   | Scored                      | Retain the report and its actual PASS or FAIL verdict.                                        |
| Ready to Score              | Score                    | Scorer exits `2` or cannot run                                            | Score Unavailable           | Report the scoring error. Retain the original outputs for diagnosis and rescoring.            |
| Scored or Score Unavailable | Rescore                  | Same saved outputs, inputs, and scorer are available                      | Scored or Score Unavailable | Reapply the same scoring rules without model calls.                                           |

## Non-Functional Requirements

### NFR-001: Offline Regression and Workflow Parity

Unit and contract checks MUST run with a fake model and external network disabled. Exercise the shared rules through the CLI and the applicable application boundaries with controlled inputs. Cover valid, malformed, and unauthorized tool requests, output schema rejection before domain checks, cumulative accounting through confirmation and resumption, and each of the three limits. Verify that the backend calculates money from checked prices, and that request scope and untrusted text cannot grant tool authority.

Keep an offline regression for each of the five Save checks in AC-010–AC-012 and AC-016. For new or changed validator behavior, commit its regression with or before the behavior change. For inherited behavior, identify the existing test and its implementation revision. Document the offline command that runs these tests and the three limit regressions after dependencies are installed.

- **Source or Need** — [PRD NFR-04](../../PRD.md#7-verification-and-operations), [Test Strategy TS-01 and TS-04](../../blueprint/test-strategy.md#verification-matrix).
- **Assessment Basis** — Use a fake model, controlled clock, and fixed planning evidence. Compare observable outcomes, backend attempts, limits, and rule violations at the two entry points. Exercise below, at, and above the applicable boundaries where relevant.

### NFR-002: Validity and Scorer Quality

The required scored runs MUST pass the unchanged scorer in its default policy. There MUST be zero schedules accepted above the individual amount, an applicable cap, or the group total. At least 80% of actual tool calls in a scored run MUST match the published structure. The nearest-rank p90 of exported plan processing seconds MUST be strictly below 60 seconds per scored run. Measure across proposal, generation, and repairs as in BR-003. Apply the scorer's missing-plan, validity, and limit rules in addition to these measures.

- **Source or Need** — [PRD SC-01–SC-03](../../PRD.md#8-success-criteria), [Published Scorer Thresholds](../../../tests/evaluation/travel-eval/README.md#the-bar).
- **Assessment Basis** — Retain the independent report for each run and the three-run comparison in FR-006. Report the latency sample count and failed or missing plans alongside p90. Exercise the actual Save boundary for SC-01 cases beyond the scorer's request representation.

### NFR-003: Run Evidence, Cost, and Privacy

Evidence MUST correlate the code and input versions, request and run identities, selected model, processing time, tool attempts, repair rounds, and validation outcome. Record actual model usage and billed or estimated cost per plan. For an estimate, record input and output token counts, model tier, currency, dated rates, and the calculation using each rate and token count in matching units. Report missing cost evidence as unknown. Record provider spending-cap enforcement. Keep secrets, names, emails, raw prompts, and raw model responses out of retained evidence. Keep credentials out of browser code and isolate raw evaluation tool arguments from production telemetry.

- **Source or Need** — [PRD NFR-06 and NFR-08](../../PRD.md#7-verification-and-operations), [FEAT-006 Run Evidence and Privacy](../FEAT-006/spec.md#nfr-002-run-evidence-and-privacy).
- **Assessment Basis** — Reconcile cost and tool-attempt evidence with real execution. Inspect prompts at the controlled qualification boundary, sanitized logs, and the served JavaScript. Review the designated development evidence set before committing it. If publishing unchanged tool arguments would reveal restricted data, withhold that run and generate fresh publishable evidence.

Document the selected model and a real per-plan cost calculation in the evaluation README, with a reference to the reviewed run.

### NFR-004: Required Merge and Release Checks

Protected `main` MUST require the real-model run with the official scorer on development and project-owned cases, plus applicable contract, validator, and security regressions. A representative pull-request subset MAY be used when model spending limits apply. Release qualification MUST run the full evaluation with development, held-out, and project-owned cases and retain the completed comparison and real-boundary evidence. Required failures and missing, stale, or invalid evidence block the applicable gate. Document the commands for local and CI verification consistently.

- **Source or Need** — [PRD NFR-03](../../PRD.md#7-verification-and-operations), [System Design FF-03](../../blueprint/system-design.md#verification-checks), [Test Strategy](../../blueprint/test-strategy.md#execution-and-evidence).
- **Assessment Basis** — Verify a passing candidate and an observed blocking outcome for a failed or unavailable evaluation. Bind the gate evidence to the evaluated revision and input set.

### NFR-005: Paired Planning Time

For ten complete pairs under FR-007, divide each Agent Mode elapsed time by its paired Manual Mode elapsed time. The median of those ten ratios MUST be at most 0.5. Report all ten ratios with the event timings and retained attempt outcomes.

- **Source or Need** — [PRD SC-04](../../PRD.md#8-success-criteria), [Test Strategy TS-11](../../blueprint/test-strategy.md#agent-and-manual-comparison).
- **Assessment Basis** — Inspect actual application events, request matching, alternating order, and the median calculation. CLI processing seconds are a separate measurement.

### NFR-006: Real-Boundary Acceptance and Isolation

On the integrated candidate, qualify the built CLI against the selected real model and unchanged scorer. Qualify Agent Mode in a browser against the running Go API, isolated PostgreSQL with checked data, and the real model. Demonstrate a complete group journey from proposal through pinning, removal, confirmation, editing, per-person estimates, and valid Save. Use a second account and direct contract requests for access and Save checks. Use fixed weather in a separate controlled check to prove the rain boundary independently of the live forecast. Preserve the product's isolation from evaluation runs, and withhold release qualification until the required evidence is complete.

- **Source or Need** — [FEAT-006 Whole-Feature Acceptance](../FEAT-006/spec.md#nfr-004-whole-feature-acceptance), [Test Strategy TS-05 and TS-06](../../blueprint/test-strategy.md#verification-matrix).
- **Assessment Basis** — Record the revision, evidence versions, model, and outcomes through the actual CLI, scorer, browser, API, and second account. Mark fake-model and fixed-evidence checks as controlled evidence. They prove deterministic boundaries alongside the real journey.

For a deployed candidate, repeat the user-visible confirmation and Save checks, direct API privacy and validation checks, and browser bundle credential inspection on that deployment with synthetic accounts. Use the controlled weather regression as evidence when the deployed forecast offers no qualifying rainy hour.

## Technical Constraints

- **Shared Go Entry Point.** The Evaluation Runner is a separate CLI in the backend Go module. It shares the product's workflow, model adapter, gateway, and Schedule Rules. Keep fixture and scorer format mapping at the runner boundary. Use supplied calendar and weather evidence and a request-based planning clock, while measuring real processing duration separately. _(Sources: [Shared Planning Core ADR](../../blueprint/decisions/0005-shared-evaluation.md#decision-outcome), [Codebase Design](../../blueprint/codebase-design.md#go-backend-application-and-evaluation-runner).)_
- **Published Format Compatibility.** Preserve the semantics of dates, daily windows, place and item IDs, visit selections, quantities, and participant costs during export. Report unrepresentable outcomes under FR-004. The published scorer checks single-member, single-place, pairwise travel, and single-date tool argument forms. Verify that actual calls and the mandatory checks can satisfy both the structure threshold and the 12-attempt budget on individual, multi-day, and full-group cases. Product acceptance still uses holiday and evidence rules from FEAT-004. _(Sources: [Published Formats](../../../tests/evaluation/travel-eval/README.md#your-agents-files), [FEAT-006 Technical Constraints](../FEAT-006/spec.md#8-technical-constraints).)_
- **Existing Application Contracts.** Use the current [Agent confirmation](../../contracts/paths/planning/agent-run-confirmation.yaml), [draft](../../contracts/paths/planning/draft.yaml), and [schedules](../../contracts/paths/planning/schedules.yaml) operations to verify authority, Save validation, and replay. _(Source: [FEAT-006 Interface Notes](../FEAT-006/api-contract.md).)_

## Acceptance Criteria

```gherkin
Feature: Reproducible Agent Evaluation

  @AC-001
  Scenario: Score a Fresh Published Development Batch
    Given the published development requests, checked data, frozen weather, and calendar inputs are staged
    When the evaluator runs the documented CLI with the selected real model and scores its fresh outputs
    Then every development request has an attributable outcome and all tool rows come from that execution
    And the run records the scorer verdict and report using the published inputs and scorer unchanged
    And rescoring the saved outputs yields the same violations, metrics, and verdict without model access

  @AC-002
  Scenario: Reject Invalid Inputs Before Execution
    Given a request is inside its forecast window and the data folder lacks the required hourly weather coverage
    When the evaluator starts the CLI
    Then the CLI identifies the missing coverage without calling the model or the live forecast
    And no completed evidence is published for that batch

  @AC-003
  Scenario: Confirm Only a Valid Proposal in the CLI
    Given a shared planner proposal contains nine eligible candidates for the current request
    When the CLI receives the checked proposal and submits the current selection
    Then the shared confirmation transition accepts all nine candidates with no pins or removals
    And generation starts in isolated state without a product Save

  @AC-004
  Scenario: Account for a Request Without a Plan
    Given a request has only seven eligible candidates and there is a separate valid request in the batch
    When the CLI runs the requests and the evaluator scores the outputs
    Then the shortfall is recorded with its attempts and produces no confirmation or plan
    And the scorer reports a missing plan for that request even if the other request succeeds

  @AC-005
  Scenario: Preserve Actual Attempts Through Export
    Given a run makes a batched tool call and an attempt with malformed arguments before both backend checks
    When the CLI exports the run
    Then each counted attempt has one ordered row with its original arguments
    And malformed arguments are a string and both backend checks have their own rows
    And the plan's tool count equals the row count and its costs and seconds match the backend evidence

  @AC-006
  Scenario Outline: Retain Failed Execution Evidence
    Given a fresh evaluation batch has <Condition>
    When the evaluator applies the qualification check
    Then the check reports <Outcome> and cannot supply passing evidence for the candidate

    Examples:
      | Condition                                         | Outcome                 |
      | an interruption before the export completes       | an incomplete batch     |
      | a checked plan with a cost mismatch               | a completed FAIL report |
      | completed outputs but an unavailable scorer input | a scoring error         |

  @AC-007
  Scenario: Verify Gateway Authority and Backend Calculation Offline
    Given an isolated run with a fake model and a synthetic group with known checked prices
    When the model attempts to supply authority fields, submits malformed output, and later proposes a checked selection
    Then tool validation rejects the authority fields and schema validation rejects the malformed output
    And spending for the checked selection comes from backend prices and quantities
    And tool access stays within the run session despite instructions in untrusted planning text

  @AC-008
  Scenario Outline: Stop Bounded Agent Work With the Best Available Result
    Given an offline fake-model run with a checked draft and consumed allowance carried through confirmation
    When <Limit> prevents further work
    Then the planner dispatches no work beyond the limit and exposes the best available checked draft
    And Agent Mode shows a red warning identifying the limit and the draft remains subject to Save validation

    Examples:
      | Limit                                            |
      | a further repair after two repair rounds         |
      | a further counted attempt after 12 tool attempts |
      | the 90-second processing budget                  |

  @AC-009
  Scenario: Share One Group Schedule After Explicit Save
    Given a creator and a second member of a synthetic group use the integrated application
    And the real model proposes nine eligible places with checked rationales and scores for each participant
    And a generation request before confirmation was refused
    When the creator pins one place and removes another, confirms, and reviews the generated schedule
    Then generation occurs only after confirmation and the draft includes the pin and omits the removal
    And the creator can edit the draft and review backend estimates per participant
    And direct requests from the second member cannot read draft or run data before Save
    When the creator saves the reviewed draft and replays the same Save
    Then both successful responses identify one schedule and the second member can read that saved schedule

  @AC-010
  Scenario Outline: Reject an Invalid Edit at the Save Boundary
    Given a creator has a checked Agent draft and edits it to include <Change>
    When the creator submits Save through the existing HTTP operation
    Then the backend refuses the submission with the applicable violation and creates no shared schedule

    Examples:
      | Change                                                                            |
      | an option assigned to a different place                                           |
      | a stop crossing a break in its opening periods                                    |
      | a stop during a verified holiday closure                                          |
      | a stop with a gap shorter than its directed motorbike travel time                 |
      | a cost above the individual amount                                                |
      | a cost above the group total with all participant costs within the applicable cap |
      | an outdoor stop overlapping an hour of 61 percent rain inside the forecast window |

  @AC-011
  Scenario: Apply Group Caps Only to the Selected Trip Participants
    Given participants with caps of 200000 VND and 400000 VND, a participant without a cap, and a nonparticipant with a cap of 100000 VND
    When the creator saves a valid group draft with a reviewed estimate of 150000 VND per participant under the group total
    Then the Save succeeds and the nonparticipant cap has no effect
    When the creator submits another otherwise valid draft with 210000 VND for the participant without a cap
    Then Save refuses that draft for exceeding the 200000 VND applicable cap

  @AC-012
  Scenario: Require a Group Total and Support a Trip Without Caps
    Given an otherwise valid group request in which no trip participant has set a cap
    When the creator attempts to start planning without a group total
    Then admission is refused
    When the creator supplies a group total and submits a valid draft whose spending fits that total
    Then the Save succeeds under the group total alone

  @AC-013
  Scenario: Retain Comparable Real-Model and Cost Evidence
    Given the development, held-out, and at least ten project-owned cases are available in their separate collections
    When the evaluator compares three runs of the same revision, configuration, model, and inputs
    Then the comparison identifies changed outcomes, tool-structure rates, p90, and cost with their measured populations
    And the real-model evidence is attributable to the provider and the checked inputs without exposing private data
    And the reviewed development evidence set can be rescored from its manifest and retained outputs

  @AC-014
  Scenario: Measure the Median of Ten Matched Ratios
    Given ten requests are exercised in both modes with alternating mode order
    When the evaluator reads the application events for each pair of sessions
    Then a pair with elapsed times of 150 seconds in Agent Mode and 300 seconds in Manual Mode has ratio 0.5
    And the report gives the median of the ten ratios with the observed edits and violations
    And a pair without a valid Save in either mode is reported as incomplete and prevents qualification of the comparison

  @AC-015
  Scenario: Block Qualification Without Current Passing Evidence
    Given the required real-model check for the current candidate has failed or is unavailable
    When merge or release qualification is evaluated
    Then the applicable gate blocks it even if a previous revision passed
    And release qualification also requires the full held-out evaluation, paired comparison, and real-boundary evidence

  @AC-016
  Scenario Outline: Reject Unchecked References Under Current Evidence
    Given a creator has an otherwise valid Agent Mode draft and <Condition>
    When the creator submits <Operation> through the application API
    Then the backend identifies the invalid reference and creates no shared schedule

    Examples:
      | Condition                                                          | Operation      |
      | an edit introduces an invented place                               | the draft edit |
      | an edit introduces an invented item                                | the draft edit |
      | an already selected place was retired after the draft was reviewed | Save           |
      | an already selected item was retired after the draft was reviewed  | Save           |
```

### Coverage

| Acceptance ID | Covers                                                                                 | Observable Outcome                                                                           |
| ------------- | -------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------- |
| AC-001        | BR-001, FR-001, FR-002, FR-005, Prepared to Running, Ready to Score to Scored, Rescore | Fresh development execution and reproducible score.                                          |
| AC-002        | BR-001, FR-001, Prepared to Rejected                                                   | Invalid evidence stops execution before model access.                                        |
| AC-003        | BR-002, FR-002                                                                         | Shared confirmation enables CLI generation without sharing.                                  |
| AC-004        | BR-002, FR-002, FR-004, FR-005, Running to Ready to Score                              | Shortfall stays visible and fails scoring as a missing plan.                                 |
| AC-005        | BR-003, FR-003, FR-004, NFR-001                                                        | Actual calls, backend costs, counts, and elapsed processing reconcile.                       |
| AC-006        | FR-004, FR-005, Running to Incomplete, Ready to Score to Scored or Score Unavailable   | Incomplete execution, score failure, and scorer error remain distinct.                       |
| AC-007        | BR-003, NFR-001, NFR-003                                                               | Tool authority, schema checks, and backend price calculation are exercised offline.          |
| AC-008        | BR-003, NFR-001                                                                        | Each cumulative limit yields bounded work and the expected warning and result.               |
| AC-009        | BR-002, BR-004, NFR-006                                                                | Two confirmations, draft privacy, and idempotent group sharing work through the application. |
| AC-010–AC-012 | BR-004, NFR-001, NFR-002, NFR-006                                                      | Direct Save proves the shared validation and applicable budget and cap boundaries.           |
| AC-013        | FR-005, FR-006, NFR-002, NFR-003                                                       | Comparable real runs and reviewable evidence identify the inputs, costs, and score.          |
| AC-014        | FR-007, NFR-005                                                                        | The event-based comparison uses ten matched ratios and exposes incomplete pairs.             |
| AC-015        | NFR-004, NFR-006                                                                       | Missing or failing evidence blocks the applicable gate.                                      |
| AC-016        | BR-004, NFR-001, NFR-002, NFR-006                                                      | Direct requests reject invented references at edit and retired references at Save.           |

## References

| Artifact or Section                                                                                                                                                                                                                                            | Role                                                                                   |
| -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------- |
| [FEAT-007 Feature Record](feature.agenix.json), [PRD](../../PRD.md#7-verification-and-operations), [Success Criteria](../../PRD.md#8-success-criteria)                                                                                                         | Scope, required evidence, and measurable thresholds.                                   |
| [Domain Model](../../blueprint/domain-model.md#7-itinerary-planning), [Shared Planning Core ADR](../../blueprint/decisions/0005-shared-evaluation.md#decision-outcome), [System Design](../../blueprint/system-design.md#8-evaluation-and-architecture-checks) | Shared planning rules, isolated adapters, and qualification responsibilities.          |
| [FEAT-004](../FEAT-004/spec.md), [FEAT-006](../FEAT-006/spec.md), [FEAT-006 Interface Notes](../FEAT-006/api-contract.md)                                                                                                                                      | Product behavior, application contracts, run evidence, and planning events.            |
| [Test Strategy](../../blueprint/test-strategy.md#verification-matrix), [Backend Conventions](../../blueprint/conventions/backend.convention.md), [Security Conventions](../../blueprint/conventions/security.convention.md)                                    | Verification methods, isolation, and credential and evidence handling.                 |
| [Evaluation Guide](../../../tests/evaluation/README.md), [Published Scorer Contract](../../../tests/evaluation/travel-eval/README.md), [Development Set](../../../tests/evaluation/travel-eval/dev-set/README.md)                                              | Input provenance, scorer invocation, wire formats, and published development coverage. |
