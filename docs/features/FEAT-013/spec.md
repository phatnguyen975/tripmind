# Spec: Production Planner Operations

> **Status:** Approved  
> **Owner:** TripMind  
> **Revision:** 1  
> **Last Updated:** 2026-12-19

## 1. Context

FEAT-013 lets operators deliver TripMind on public HTTPS and run its planner with evidence. The [feature record](feature.agenix.json) pins [PRD NFR-03, NFR-05, NFR-07 and NFR-08](../../PRD.md#7-verification-and-operations) and depends on [FEAT-007](../FEAT-007/spec.md) (evaluation and merge gates), [FEAT-008](../FEAT-008/spec.md) (daily allowance and quota telemetry) and [FEAT-009](../FEAT-009/spec.md) (business accounts). The [System Design](../../blueprint/system-design.md#7-deployment-and-operations), [ADR 0011](../../blueprint/decisions/0011-managed-service-placement.md#decision-outcome) and [Test Strategy TS-10](../../blueprint/test-strategy.md#delivery-and-operational-evidence) already define the topology, the planning objective and the evidence. This spec makes them observable and testable on a release candidate.

[FEAT-006](../FEAT-006/spec.md) owns run behavior and the run events. [FEAT-007](../FEAT-007/spec.md) owns the evaluation runner and its gate logic. [FEAT-008](../FEAT-008/spec.md) owns allowance rules and emits the quota events. FEAT-013 owns how these are deployed, exported, monitored, alerted on and released.

The following terms are used in this spec:

- **Release Candidate.** One commit built into a backend artifact and a web bundle.
- **Release Revision.** The commit identifying a Release Candidate.
- **Operator.** A person authorized to deploy, monitor and recover TripMind.
- **Active Processing Time.** The run's recorded processing time, excluding queue wait and confirmation wait.
- **Qualifying Run.** A run that reached `completed`, `limited`, `failed` or `cancelled` and has a first-processing time.
- **Qualifying Window.** A rolling 24-hour window containing at least ten Qualifying Runs that finished in it.
- **Monitoring Service.** The external service that receives telemetry, evaluates alert rules, probes HTTPS and keeps alert history.

On 2026-12-19 the stakeholder confirmed the following decisions in this session:

- The Release Revision is shown by an unauthenticated backend read and in the web application, and both match.
- FEAT-013 owns consistent local and CI commands and verifies that protected `main` requires the application gate with the real-model evaluation enabled. FEAT-007 keeps the evaluation logic.
- One planning-latency objective carries the SLO. A separate independent HTTPS probe has its own alert. The objective is evaluated every 15 minutes and alerts by email to operators. A window below ten Qualifying Runs is recorded as insufficient and never alerts.
- Model spending alerts at 80% of the provider cap.
- Release verification uses dedicated synthetic accounts that are suspended afterwards.
- Release verification loads the candidate to its configured bounds. Public Agent Mode enablement needs separate human authorization.
- The availability probe runs every five minutes and alerts after three consecutive failures. An Insufficient Sample keeps the current alert state.

Requirement IDs are local to FEAT-013 unless qualified. MUST, MUST NOT and MAY carry the meanings adapted from [RFC 2119, Sections 1–5](https://www.rfc-editor.org/rfc/rfc2119.html#section-1) and [RFC 8174, Section 2](https://www.rfc-editor.org/rfc/rfc8174.html#section-2). A p90 is the nearest-rank 90th percentile, as in [FEAT-007 NFR-002](../FEAT-007/spec.md#nfr-002-validity-and-scorer-quality). Times use Ho Chi Minh City civil time unless stated as UTC.

## 2. Scope

### In Scope

- Public HTTPS delivery of the web application and backend API with a visible Release Revision, validated configuration and protected credentials.
- A documented, repeatable deployment, rollback, forward recovery and restart recovery.
- Working member, business and administrator access on the deployed candidate.
- Qualification of external providers, and provider-enforced model spending with defined behavior at the cap.
- Export of correlated logs, traces and metrics for planner reliability, quota events and model spending.
- One planning-latency SLO, a spending alert and an availability alert, each with verifiable history.
- Consistent documented commands, required merge checks, and a release readiness decision bound to one Release Revision.
- The default-off exposure boundary for Agent Mode and the authorization required to expose a candidate.

### Out of Scope

- The evaluation runner, scorer, qualification thresholds and the paired Agent and Manual comparison. [FEAT-007](../FEAT-007/spec.md) owns them. FEAT-013 consumes their evidence.
- Run behavior, run events, daily allowance rules and administrator limit pages. FEAT-006 and FEAT-008 own them.
- New product journeys, API operations or UI screens beyond the revision display.
- Browser-side measurement of the delay between a saved status change and its display. The PRD does not require it for NFR-07.
- Paid scaling, additional environments beyond the candidate and production, and multi-region operation.

## 3. Actors and Flow

### Actors

- **Operator.** Deploys, rolls back, monitors, receives alerts and records readiness evidence.
- **Release Approver.** The human who separately authorizes public exposure of an exact Release Revision. Merge authority is also separate.
- **Verification Accounts.** Synthetic member, business and administrator accounts used on the candidate and suspended afterwards.
- **Planning Backend.** Serves the API, runs the executor and emits telemetry.
- **Monitoring Service.** Receives telemetry, evaluates alert rules and probes HTTPS from outside the backend.
- **Model Provider.** Hosts the model and enforces the spending cap on its credential.

### Preconditions

- FEAT-007, FEAT-008 and FEAT-009 are done on `main`.
- A controlled domain provides sibling HTTPS hostnames for the web application and the API.
- A model is selected and its credential has a provider-enforced spending cap.
- Hosting, database, media, email and monitoring accounts exist for the candidate and production, with separate credentials.

### Main Flow

1. An Operator builds a Release Candidate from a revision whose required checks passed (FR-019) and deploys it to the candidate environment (FR-005).
2. The deployment shows its Release Revision on both public surfaces (FR-002). Operators verify HTTPS, configuration and credential protection (FR-001, FR-003, FR-004).
3. Operators complete role journeys, provider qualification, capacity, restart recovery and rollback checks (FR-006–FR-009, NFR-004).
4. Telemetry, the SLO, the spending alert and the availability alert are exercised and their history is retrieved (FR-010–FR-018).
5. The release readiness decision lists each check and its evidence for that revision (FR-020).
6. A Release Approver separately authorizes exposure of that revision. Agent Mode stays off until its own authorization (FR-021).
7. After exposure, operators monitor the SLO and recover by rollback or forward recovery when needed.

Section 9 covers the alternative, denial and failure paths.

## 4. Business Rules

- **BR-001 (Release Revision Identity).** One Release Revision identifies a verified artifact and the evidence collected for it. The revision shown publicly MUST equal the commit SHA that was built and verified. When the web bundle and backend deploy independently, compatibility parity compares the semantic `apiVersion` (`major.minor.patch`) while both commit SHAs remain visible for deployment tracing. Operators also record the checked-data release, holiday calendar release, model profile version and migration state for each deployment. _(Sources: [PRD NFR-05](../../PRD.md#7-verification-and-operations), [Security Conventions](../../blueprint/conventions/security.convention.md#telemetry-and-release).)_
- **BR-002 (Current Evidence Only).** Readiness evidence counts only when it was produced for the exact Release Revision under decision. A skipped, empty, stale, failed or unavailable required check is insufficient, and evidence for an earlier revision is not carried forward. _(Sources: [Test Strategy Execution and Evidence](../../blueprint/test-strategy.md#execution-and-evidence), [FEAT-007 NFR-004](../FEAT-007/spec.md#nfr-004-required-merge-and-release-checks).)_
- **BR-003 (Exposure Authority).** Public exposure of a Release Revision and public enablement of Agent Mode each require separate human authorization naming the exact revision and target. Verification, merge approval and a passing readiness decision do not grant it. Agent Mode stays off in public builds until authorized. _(Sources: stakeholder decision, [AGENTS.md Operating Guardrails](../../../AGENTS.md), [FEAT-008 exposure boundary](../FEAT-008/feature.agenix.json), [FEAT-009 exposure boundary](../FEAT-009/feature.agenix.json).)_
- **BR-004 (Credential Boundaries).** Credentials, tokens and other secrets exist only in protected runtime and CI configuration, with separate values for each environment and the least privilege each service or job needs. They MUST NOT appear in browser code, source control, prompts, logs, traces, metrics or CI output. _(Sources: [PRD NFR-08](../../PRD.md#7-verification-and-operations), [Security Conventions](../../blueprint/conventions/security.convention.md#access-and-secrets).)_
- **BR-005 (Provider Spending Control).** The provider enforces a spending cap on the model credential. The application is never the only control. When the provider reports quota or cap exhaustion, the planner stops model dispatch, preserves the best available Agent Mode result with an explanation, and Manual Mode remains available. _(Sources: [System Design Access and Caching](../../blueprint/system-design.md#access-and-caching), [PRD NFR-08](../../PRD.md#7-verification-and-operations).)_
- **BR-006 (Planning Objective).** The objective is met when the p90 of Active Processing Time over a Qualifying Window is strictly below 60 seconds. It is breached when that p90 is 60 seconds or more. Failed, timed-out and cancelled runs count with their measured time, and their rates are reported separately. Queue wait, confirmation wait and cold-start time do not count as Active Processing Time and are retained for diagnosis. A window with fewer than ten Qualifying Runs is an Insufficient Sample and is neither met nor breached. _(Sources: [System Design Operational Evidence](../../blueprint/system-design.md#operational-evidence), [PRD SC-03](../../PRD.md#8-success-criteria).)_
- **BR-007 (Telemetry Boundaries).** Telemetry correlates a run by run ID in logs and traces only. Metric labels are bounded, and run IDs, account identifiers and free text MUST NOT be labels. Telemetry excludes secrets, raw prompts and responses, member names and email addresses. _(Sources: [Security Conventions](../../blueprint/conventions/security.convention.md#telemetry-and-release), [PRD NFR-06 and NFR-08](../../PRD.md#7-verification-and-operations).)_
- **BR-008 (Recovery Compatibility).** A rollback is allowed only to a previously verified revision that is compatible with the schema currently applied. Otherwise recovery moves forward from a restore that was rehearsed beforehand. _(Sources: [System Design Capacity, Recovery and Release](../../blueprint/system-design.md#capacity-recovery-and-release).)_
- **BR-009 (Provider Fitness).** An external provider supports the public release only when its terms, limits and coverage fit the expected use. A provider that does not fit blocks exposure until the operators obtain suitable terms or replace it. _(Sources: [Technology Stack Hosting and External Services](../../blueprint/tech-stack.md#5-hosting-and-external-services), [FEAT-004 Data Impact](../FEAT-004/data-impact.md) on Open-Meteo terms.)_

## 5. Functional Requirements

- **FR-001 (Public HTTPS Entry Points).** The web application and the backend API MUST be reachable over valid HTTPS at the controlled sibling hostnames, and the API MUST accept browser requests only from the configured web origin. _([Technology Stack §3](../../blueprint/tech-stack.md#3-authentication-and-progress-delivery), [PRD NFR-05](../../PRD.md#7-verification-and-operations).)_
- **FR-002 (Visible Release Revision).** The deployment MUST show its build commit revision and semantic `apiVersion` through an unauthenticated backend read and in the web application. Compatibility status compares `apiVersion`, both commit SHAs remain visible for tracing, and each service MUST report its new revision after a deployment or rollback. _(BR-001, stakeholder decision.)_
- **FR-003 (Validated Configuration).** The backend MUST validate its required settings before accepting work. For a missing or invalid setting it MUST refuse to start and name the setting without its value. _(BR-004, [Shared Conventions](../../blueprint/conventions/shared.convention.md#ownership-and-dependencies).)_
- **FR-004 (Credential Protection).** Deployed and CI credentials MUST remain within the BR-004 boundaries. A CI evaluation job that lacks a model credential MUST fail and name only the missing setting. _(BR-004, [PRD NFR-08](../../PRD.md#7-verification-and-operations).)_
- **FR-005 (Repeatable Deployment).** An Operator MUST be able to deploy a named verified revision of the backend and the web application by a documented procedure. The procedure applies schema migrations before the backend serves that revision, publishes the checked-data and calendar releases needed for planning, and records the BR-001 versions. A deployment whose migration precondition fails MUST leave the running revision unchanged. _(BR-001, BR-008, [PRD NFR-05](../../PRD.md#7-verification-and-operations).)_
- **FR-006 (Rollback and Forward Recovery).** An Operator MUST be able to return the backend and the web application independently to a previously verified revision under BR-008. After a rollback the revision read reports the restored revision and the role journeys remain usable. When BR-008 forbids a rollback, the documented forward-recovery procedure MUST apply. _(BR-008, [System Design FF-04](../../blueprint/system-design.md#verification-checks).)_
- **FR-007 (Restart Recovery).** After a backend restart or cold start, pending Agent Mode work MUST resume from the application store, and a browser MUST recover progress from the latest saved status without starting another run. _(FF-04, [System Design Capacity, Recovery and Release](../../blueprint/system-design.md#capacity-recovery-and-release).)_
- **FR-008 (Role Journeys on the Deployment).** On the deployed candidate a member, an activated business account and an administrator MUST each complete their supported journeys, and each role MUST be denied the protected operations of the others. Protected responses MUST NOT be stored by shared caches, and invitation tokens MUST NOT appear in logs or traces. Operators MUST suspend the Verification Accounts after verification. _(Stakeholder decision, [PRD NFR-05](../../PRD.md#7-verification-and-operations), [FEAT-009 exposure boundary](../FEAT-009/feature.agenix.json).)_
- **FR-009 (Provider Qualification).** Before exposure, Operators MUST record a qualification decision with evidence under BR-009 for the model provider, weather source, database, backend host, static host, media storage, account email, map tiles and monitoring service. The evidence includes external delivery of a real business invitation and retrieval of an approved image from media storage. _(BR-009, [Technology Stack §5](../../blueprint/tech-stack.md#5-hosting-and-external-services).)_
- **FR-010 (Spending Cap).** Operators MUST record the amount and enforcement period of the provider spending cap on the model credential. When the provider reports exhaustion, the planner MUST behave as BR-005 requires. _(BR-005, [PRD NFR-08](../../PRD.md#7-verification-and-operations).)_
- **FR-011 (Correlated Telemetry Export).** The backend MUST export structured logs and traces, with level, time, service and run ID, to the Monitoring Service. An Operator MUST be able to retrieve a run's logs and trace by run ID, including each model call with usage or cost, each tool attempt with name, duration and argument validity, repair rounds and final validation. _(BR-007, [PRD NFR-06](../../PRD.md#7-verification-and-operations), [FEAT-006 NFR-002](../FEAT-006/spec.md#nfr-002-run-evidence-and-privacy).)_
- **FR-012 (Planner Metrics).** The backend MUST export metrics over time for plans per hour, p50 and p90 plan latency, queue delay, valid tool-call rate, repair rounds, blocked violations, limit exits by limit type, model errors, timeouts, token usage and cache reads or writes where reported, concurrent streams, stream reconnects and fallback status reads. _(BR-007, [PRD NFR-07](../../PRD.md#7-verification-and-operations), [System Design Operational Evidence](../../blueprint/system-design.md#operational-evidence).)_
- **FR-013 (Quota Event Monitoring).** Operators MUST be able to query the daily-limit changes and exhausted-allowance rejections that FEAT-008 emits by event type, scope and time, and to see their counts over time. The records contain no member names or email addresses. _(BR-007, [FEAT-008 FR-008](../FEAT-008/spec.md#5-functional-requirements).)_
- **FR-014 (Spending Monitoring and Alert).** The backend MUST report model spend, summed from recorded per-call costs, against the cap recorded under FR-010, and MUST report calls with unknown cost separately. An alert MUST fire when spend reaches 80% of the cap and stay active while spend remains at or above 80%, including after the cap is reached. _(BR-005, stakeholder decision, [PRD NFR-07](../../PRD.md#7-verification-and-operations).)_
- **FR-015 (Planning Objective Evaluation).** The Monitoring Service MUST evaluate the planning objective every 15 minutes. Each evaluation records the window bounds, the Qualifying Run count, the p90, the failed, timed-out and cancelled rates, and a result of Met, Breached or Insufficient Sample. _(BR-006, stakeholder decision.)_
- **FR-016 (Planning Objective Alert).** A Breached evaluation MUST put the alert in Firing and send an email notification to the Operators, and the alert MUST follow the [Planning Objective Alert transitions](#planning-objective-alert). _(BR-006, stakeholder decision.)_
- **FR-017 (Availability Alert).** An HTTPS probe that runs outside the backend MUST check the backend `/health` and the web application every five minutes. Three consecutive failures MUST fire an alert by email to the Operators, and the first later success resolves it. A cold start is a failure only when the probe times out. _(Stakeholder decision, [System Design Free-Tier Topology](../../blueprint/system-design.md#free-tier-topology).)_
- **FR-018 (Alert History).** Each alert state change MUST be retained with the rule, time, window, sample count, measured value and notification outcome, and Operators MUST be able to retrieve it. Each release records an exported snapshot of this history with its readiness evidence. _(BR-006, [PRD NFR-07](../../PRD.md#7-verification-and-operations).)_
- **FR-019 (Commands and Merge Checks).** One documented command per lint, format, type, build and test check MUST be the same locally and in CI, and protected `main` MUST require the `Application CI Gate` with the real-model evaluation jobs enabled. A change that fails a required check MUST NOT merge. _(Stakeholder decision, [PRD NFR-03](../../PRD.md#7-verification-and-operations), [FEAT-007 NFR-004](../FEAT-007/spec.md#nfr-004-required-merge-and-release-checks).)_
- **FR-020 (Release Readiness Decision).** For a Release Candidate, Operators MUST produce a readiness record listing each of the following with its result and evidence for that revision. The candidate is ready only when every item passes.
  - Required CI checks (FR-019).
  - The FEAT-007 full release evaluation evidence.
  - The visible revision (FR-002).
  - Credential inspection (FR-004).
  - Role journeys (FR-008).
  - Provider qualification (FR-009).
  - Spending cap and its alert (FR-010, FR-014).
  - Restart recovery and rollback rehearsal with restore (FR-006, FR-007).
  - Capacity (NFR-004).
  - Objective and availability alerts with retrieved history (FR-015–FR-018).

  _(BR-002, [Test Strategy TS-10](../../blueprint/test-strategy.md#verification-matrix).)_

- **FR-021 (Exposure Control).** Public builds MUST keep Agent Mode off until BR-003 authorization, and enabling or disabling it MUST need only configuration changes. While it is off, Manual Mode and the other features remain usable. _(BR-003, [Backend README Deploy](../../../apps/backend/README.md), [FEAT-008 exposure boundary](../FEAT-008/feature.agenix.json).)_

## 6. State Transitions

### Planning Objective Alert

| From State | Event    | Guard                                              | Outcome             | Observable Effect                                                      |
| ---------- | -------- | -------------------------------------------------- | ------------------- | ---------------------------------------------------------------------- |
| Normal     | Evaluate | Qualifying Window with p90 of 60 seconds or more   | Accepted: Firing    | Email sent to Operators. A history entry records the window and value. |
| Normal     | Evaluate | Qualifying Window with p90 below 60 seconds        | Accepted: Normal    | Result Met is recorded.                                                |
| Normal     | Evaluate | Fewer than ten Qualifying Runs                     | Accepted: Normal    | Result Insufficient Sample is recorded. No notification is sent.       |
| Firing     | Evaluate | Qualifying Window with p90 of 60 seconds or more   | Accepted: Firing    | The evaluation is recorded. No repeat notification is sent.            |
| Firing     | Evaluate | Qualifying Window with p90 below 60 seconds        | Accepted: Normal    | The resolution is recorded in the history.                             |
| Firing     | Evaluate | Fewer than ten Qualifying Runs                     | Accepted: Firing    | Insufficient Sample is recorded. The alert stays Firing.               |
| Any        | Evaluate | Telemetry or the Monitoring Service is unavailable | Rejected: Unchanged | An evaluation error is recorded. No result is inferred.                |

### Release Candidate

| From State | Event                       | Guard                                                        | Outcome               | Observable Effect                                                          |
| ---------- | --------------------------- | ------------------------------------------------------------ | --------------------- | -------------------------------------------------------------------------- |
| Built      | Deploy to candidate         | Migration preconditions satisfied                            | Accepted: Deployed    | The revision is visible and the BR-001 versions are recorded.              |
| Built      | Deploy to candidate         | A migration precondition fails                               | Rejected: Built       | The running revision is unchanged and the failing precondition is named.   |
| Deployed   | Complete readiness checks   | Every FR-020 item passes with evidence for this revision     | Accepted: Verified    | The readiness record lists each check, result and evidence.                |
| Deployed   | Complete readiness checks   | Any item failed, missing, skipped or stale                   | Rejected: Deployed    | The record names each blocking item.                                       |
| Verified   | Authorize exposure          | The authorization names the exact revision and target        | Accepted: Exposed     | The revision serves the public hostnames. Agent Mode follows FR-021.       |
| Verified   | Request exposure            | No authorization names the exact revision and target         | Rejected: Verified    | The public hostnames are unchanged.                                        |
| Verified   | Deploy a different revision | Unconditional                                                | Accepted: Deployed    | Evidence for the earlier revision is not carried forward.                  |
| Exposed    | Roll back                   | The previous verified revision is compatible with the schema | Accepted: Rolled Back | The previous revision is served and the revision read reports it.          |
| Exposed    | Roll back                   | The previous revision is incompatible with the schema        | Rejected: Exposed     | The current revision keeps serving. Forward recovery applies under FR-006. |

Every other state and event combination is rejected and changes nothing. A Rolled Back candidate follows the Built rows for its next deployment. The alerts for spending and availability follow the same Normal and Firing semantics, without the Insufficient Sample rows. A repeated deployment or rollback request for the revision already in progress changes nothing. A request for a different revision on the same component while one is in progress is refused.

## 7. Non-Functional Requirements

### NFR-001: Planning Latency Objective

On every Qualifying Window, the p90 of Active Processing Time MUST be strictly below 60 seconds. A p90 of 60 seconds or more is a breach under BR-006.

- **Source/Need:** [PRD NFR-07 and SC-03](../../PRD.md#7-verification-and-operations), [System Design Operational Evidence](../../blueprint/system-design.md#operational-evidence).
- **Assessment Basis:** Recompute the p90 from the retained Qualifying Run times for the window in each history entry and compare it with the recorded value. Exercise the 59.9, 60 and nine-run boundaries on controlled data. Production attainment is monitored after release.

### NFR-002: Alert Detection and Delivery

A breach MUST fire the alert at the first evaluation after a Qualifying Window reaches 60 seconds, so detection takes at most one 15-minute interval after the window qualifies. Every Firing transition MUST have one delivery outcome in its history entry.

- **Source/Need:** [PRD NFR-07](../../PRD.md#7-verification-and-operations), [Test Strategy TS-10](../../blueprint/test-strategy.md#delivery-and-operational-evidence).
- **Assessment Basis:** Exercise each alert rule on the candidate with a controlled threshold through the same rule, notification policy and history. Verify the received email, the recorded outcome and retrieval of the entry.

### NFR-003: Telemetry Privacy and Label Safety

Exported logs, traces and metrics MUST contain no secrets, raw prompts or responses, member names or email addresses. Metric labels MUST come from bounded sets and MUST NOT include run IDs, account identifiers or free text.

- **Source/Need:** BR-007, [PRD NFR-08](../../PRD.md#7-verification-and-operations).
- **Assessment Basis:** Run synthetic accounts with canary names, emails and secret values through planning, quota rejection and invitation flows. Inspect captured and exported telemetry for the canaries. List each metric's label set and verify that its values come from bounded sets.

### NFR-004: Capacity at Configured Bounds

On the deployed candidate, with `AGENT_PROCESSING_LIMIT` concurrent runs (default 2), the queue filled to `AGENT_PENDING_LIMIT` and server streams filled to the backend's stream capacity, admitted runs MUST reach a safe terminal outcome and a start beyond the pending bound MUST be refused without consuming daily allowance. A stream beyond capacity MUST be refused with a retry hint, ordinary requests MUST keep succeeding, and fallback status reads MUST return the latest saved status.

- **Source/Need:** [System Design FF-04](../../blueprint/system-design.md#verification-checks), [Test Strategy TS-10](../../blueprint/test-strategy.md#delivery-and-operational-evidence), [FEAT-008 BR-006](../FEAT-008/spec.md#4-business-rules).
- **Assessment Basis:** Drive the bounds with synthetic accounts and a controlled model. Record queue delay, Active Processing Time, error counts and the refusal responses. Include a cold start and a restart during the run.

### NFR-005: Whole-Feature Acceptance and Exposure

The acceptance run MUST exercise the Release Candidate through the real hosts, the running database, the real model under its provider-enforced cap, real email and media delivery and the Monitoring Service. It MUST use Verification Accounts, separate candidate credentials and synthetic data, and MUST record the revision, the environment and each outcome.

- **Source/Need:** [Test Strategy TS-06 and TS-10](../../blueprint/test-strategy.md#verification-matrix), [System Design FF-04](../../blueprint/system-design.md#verification-checks).
- **Assessment Basis:** Provider exhaustion and throttling, the controlled alert thresholds and the capacity model are controlled evidence and prove deterministic boundaries. The role journeys, real email delivery, media retrieval, telemetry export and alert delivery are real-boundary evidence. Public hostnames and public Agent Mode stay unexposed until BR-003 authorization.

## 8. Technical Constraints

- **Hosting Topology.** Serve the static web application from Cloudflare Pages, run the API and Planning Executor as one Render service and keep state in Neon PostgreSQL, with Gemini as the model provider. Free-tier capacity is verified before release. _(Sources: [ADR 0011](../../blueprint/decisions/0011-managed-service-placement.md#decision-outcome), [Technology Stack §5](../../blueprint/tech-stack.md#5-hosting-and-external-services).)_
- **Independent Monitoring.** Export telemetry through OpenTelemetry to Grafana Cloud and probe from outside the backend, because a sleeping service cannot monitor its own reachability. _(Sources: [System Design Free-Tier Topology](../../blueprint/system-design.md#free-tier-topology), [Database Design Operational Telemetry](../../blueprint/database-design.md#operational-telemetry).)_
- **Existing Events and Settings.** Reuse the run, quota-rejection and limit-change events already emitted by the backend. Use the existing settings `AGENT_PROCESSING_LIMIT` (default 2), `AGENT_PENDING_LIMIT`, `AGENT_MODE_ENABLED` and `VITE_AGENT_MODE` for executor concurrency, queue bound and exposure. _(Sources: [Backend config](../../../apps/backend/internal/config/server.go), [Backend environment example](../../../apps/backend/.env.example).)_
- **Health Path.** Keep `/health` as the platform and probe health path. The API step defines the revision read separately, and the UI step defines its display in the web application. _(Sources: [Backend README Deploy](../../../apps/backend/README.md), [Interface Conventions](../../blueprint/conventions/interfaces.convention.md).)_
- **One Model Bundle per Deployment.** A deployment serves one model profile version, and runs admitted under another end as `profileUnavailable`. _(Source: [Backend README](../../../apps/backend/README.md).)_
- **Evidence Location.** Keep cross-unit release, recovery and telemetry procedures and their retained evidence under `tests/operations/`, without secrets or restricted personal data. _(Sources: [Codebase Design TS-10](../../blueprint/codebase-design.md), [Test Strategy Execution and Evidence](../../blueprint/test-strategy.md#execution-and-evidence).)_

## 9. Acceptance Criteria

```gherkin
Feature: Production Planner Operations

  @AC-001
  Scenario: Serve both applications over HTTPS and restrict API origins
    Given the web application is deployed at "https://app.tripmind.example" and the API at "https://api.tripmind.example"
    And the configured web origin is "https://app.tripmind.example"
    When a visitor opens the web application and a browser at "https://other.example" calls the API
    Then the web application loads over a valid certificate
    And the API accepts the first browser request and refuses the second origin

  @AC-002
  Scenario Outline: Refuse to start with invalid configuration
    Given the backend starts with Agent Mode enabled and <Setting> set to <Value>
    When the backend validates its configuration
    Then it refuses to start and names <Setting> without printing <Value>
    And it accepts no work

    Examples:
      | Setting                | Value           |
      | AGENT_PROCESSING_LIMIT | 0               |
      | AGENT_PENDING_LIMIT    | abc             |
      | WEB_ORIGIN             | app.example.com |

  @AC-003
  Scenario: Deploy a named verified revision
    Given revision "a1b2c3d4" is built and its migration preconditions are satisfied
    When an Operator deploys it to the candidate environment by the documented procedure
    Then the backend applies the migrations before serving it
    And the deployment record lists the revision, the checked-data release, the calendar release, the model profile version and the migration state

  @AC-004
  Scenario: Keep the running revision when a migration precondition fails
    Given revision "e5f6a7b8" is running and revision "a1b2c3d4" has a failing migration precondition
    When an Operator deploys "a1b2c3d4"
    Then the deployment is refused and names the failing precondition
    And the revision read still reports "e5f6a7b8"

  @AC-005
  Scenario: Resume pending work after a restart
    Given an Agent Mode run is pending and a browser is showing its progress
    When the backend restarts
    Then the run is claimed and continues from the application store
    And the browser recovers the latest saved status and no second run exists

  @AC-006
  Scenario: Complete role journeys and deny cross-role access on the candidate
    Given Verification Accounts exist for a member, a business account activated from a real invitation and an administrator
    When each account completes its supported journeys on the candidate
    Then each journey succeeds
    And the member and the business account are refused the administrator operations
    And protected responses are not stored by shared caches
    And no invitation token appears in the logs or traces
    And the Operators suspend the Verification Accounts afterwards

  @AC-007
  Scenario: Retrieve one run's evidence by run ID
    Given an Agent Mode run with a repair round produced telemetry on the candidate
    When an Operator searches the Monitoring Service for the run ID
    Then the logs show level, time, service and run ID
    And the trace shows each model call with usage or cost, each tool attempt with name, duration and argument validity, the repair round and the final validation

  @AC-008
  Scenario: Report the planner metrics
    Given the candidate handled completed, limited, failed and timed-out runs
    When an Operator opens the planner metrics for the last hour
    Then plans per hour, p50 and p90 latency, queue delay and valid tool-call rate are shown
    And repair rounds, blocked violations, limit exits by type, model errors, timeouts, token usage, concurrent streams, reconnects and fallback reads are shown

  @AC-009
  Scenario: Monitor quota events
    Given an administrator changed the individual limit from 5 to 8 and a member's start was rejected for an exhausted allowance
    When an Operator queries the quota events for the day
    Then one limit-change event and one rejection event are listed with scope and time
    And neither event contains a member name or email address

  @AC-010
  Scenario: Alert when model spend reaches 80 percent of the cap
    Given the recorded provider cap is 100 USD for the current period and 79 USD is spent
    When recorded calls raise the spend to 80 USD
    Then the spending alert fires and an email reaches the Operators
    And the alert stays active at 100 USD and after the cap is reached
    And calls with unknown cost are shown in a separate count

  @AC-011
  Scenario: Fire and resolve the planning objective alert
    Given the alert is Normal and a Qualifying Window has a p90 of 58 seconds
    When a later evaluation finds a Qualifying Window with a p90 of 63 seconds
    Then the alert fires, the Operators receive an email and the history records the window, the sample count and 63 seconds
    When a later evaluation finds a p90 of 52 seconds
    Then the alert resolves and the history records the resolution

  @AC-012
  Scenario: Keep the alert Firing on an Insufficient Sample
    Given the planning objective alert is Firing
    When an evaluation finds only seven Qualifying Runs in the window
    Then the history records Insufficient Sample with a count of seven
    And the alert remains Firing and no new notification is sent

  @AC-013
  Scenario: Alert on three consecutive failed probes
    Given the independent probe checks the backend and the web application every five minutes
    When three consecutive probes of the backend fail
    Then an availability alert fires and the Operators receive an email
    And the first later successful probe resolves it
    And a cold start that answers within the probe timeout is not counted as a failure

  @AC-014
  Scenario: Prove alert history on the candidate
    Given each alert rule on the candidate has a controlled threshold that its current data crosses
    When the Operators exercise the planning objective, spending and availability alerts
    Then each alert reaches the Operators by email
    And the history shows the rule, time, window, sample count, measured value and delivery outcome
    And an exported snapshot is stored with the readiness evidence

  @AC-015
  Scenario: Block a change that fails a required check
    Given the repository documents one command per check that is the same locally and in CI
    And a pull request fails the backend vet check
    When the author tries to merge into protected "main"
    Then the Application CI Gate fails and the merge is refused
    And the required checks of protected "main" include that gate with the real-model evaluation jobs enabled

  @AC-016
  Scenario: Fail a CI evaluation without a model credential
    Given the repository secret "AGENT_MODEL_API_KEY" is not set
    When the CI evaluation job starts
    Then the job fails and names "AGENT_MODEL_API_KEY"
    And no credential value is printed

  @AC-017
  Scenario: Hold up at the configured bounds
    Given the candidate runs two concurrent runs, a full pending queue and streams at server capacity
    When another start and another stream are requested and a restart occurs mid-run
    Then admitted runs reach a safe terminal outcome and the start is refused without consuming daily allowance
    And the extra stream is refused with a retry hint while ordinary requests succeed
    And a fallback status read returns the latest saved status

  @AC-018
  Scenario: Qualify the integrated candidate end to end
    Given revision "a1b2c3d4" is deployed to the candidate with Verification Accounts and separate credentials
    When the Operators complete every readiness check against that revision
    Then the readiness record lists each check with its result and evidence
    And the public hostnames and public Agent Mode are unchanged

  Rule: BR-001 Release Revision Identity

    @AC-019
    Scenario: Show the same revision on both surfaces and block a mismatch
      Given revision "a1b2c3d4" was built and verified
      When a visitor opens the web footer and reads the backend revision
      Then both show "a1b2c3d4"
      When the backend is redeployed from "e5f6a7b8" without the web bundle
      Then the readiness decision for "a1b2c3d4" is refused until both surfaces match

  Rule: BR-002 Current Evidence Only

    @AC-020
    Scenario Outline: Refuse readiness without current evidence
      Given revision "a1b2c3d4" is Deployed and all other evidence is current
      And <Condition>
      When the Operators complete the readiness checks
      Then the candidate stays Deployed and the record names <Blocking Item>

      Examples:
        | Condition                                               | Blocking Item                      |
        | the real-model evaluation jobs are skipped by the pause | the required CI checks             |
        | the full release evaluation ran for revision "e5f6a7b8" | the FEAT-007 release evaluation    |
        | the rollback rehearsal has not run                      | the rollback and restore rehearsal |
        | the spending alert was never exercised                  | the spending cap and its alert     |

  @AC-021
  Scenario: Do not carry evidence to a different revision
    Given revision "a1b2c3d4" is Verified
    When an Operator deploys revision "e5f6a7b8" to the candidate
    Then the candidate is Deployed as "e5f6a7b8"
    And no evidence recorded for "a1b2c3d4" counts toward its readiness

  Rule: BR-003 Exposure Authority

    @AC-022
    Scenario: Refuse exposure without an authorization naming the revision
      Given revision "a1b2c3d4" is Verified
      When an Operator requests public exposure and only a merge approval exists
      Then the request is refused and the public hostnames are unchanged

    @AC-023
    Scenario: Expose a verified revision and keep Agent Mode off
      Given revision "a1b2c3d4" is Verified and the Release Approver authorizes it for the production hostnames
      When the Operator exposes it
      Then the production hostnames serve "a1b2c3d4"
      And Agent Mode is not offered and Manual Mode is usable
      And enabling Agent Mode later needs only configuration and a separate authorization

  Rule: BR-004 Credential Boundaries

    @AC-024
    Scenario: Keep credentials out of every public and retained surface
      Given the candidate runs with canary secret values for the model, email, database and storage credentials
      When an Operator inspects the served JavaScript, the source tree, the logs, the traces, the metrics and the CI output
      Then no canary value appears in any of them
      And candidate and production use different credential values

  Rule: BR-005 Provider Spending Control

    @AC-025
    Scenario: Preserve the best result when the provider cap is exhausted
      Given the model credential has a recorded cap and a controlled provider reports exhaustion mid-run
      When the run requests its next model turn
      Then the planner dispatches no further model call and shows the best available draft with an explanation
      And Manual Mode remains available

  Rule: BR-006 Planning Objective

    @AC-026
    Scenario Outline: Classify a window against the objective
      Given a rolling window has <Runs> Qualifying Runs including <Failed> failed or timed-out runs
      When the evaluation computes the p90 of Active Processing Time as <P90> seconds
      Then the result is <Result>

      Examples:
        | Runs | Failed | P90  | Result              |
        | 10   | 2      | 59.9 | Met                 |
        | 10   | 2      | 60   | Breached            |
        | 25   | 0      | 41   | Met                 |
        | 9    | 1      | 75   | Insufficient Sample |

  Rule: BR-007 Telemetry Boundaries

    @AC-027
    Scenario: Keep names and identifiers out of telemetry and metric labels
      Given a synthetic member named "Linh Tran" with email "linh@example.com" completes a planning run
      When an Operator inspects the exported logs, traces and metrics
      Then no name or email appears
      And the run ID appears only in logs and traces and never as a metric label

  Rule: BR-008 Recovery Compatibility

    @AC-028
    Scenario: Roll back to a compatible verified revision
      Given revision "e5f6a7b8" is Exposed and the previous verified revision "c9d0e1f2" is compatible with the schema
      When an Operator rolls the backend back to "c9d0e1f2"
      Then the revision read reports "c9d0e1f2" and the role journeys still succeed

    @AC-029
    Scenario: Refuse an incompatible rollback and recover forward
      Given revision "e5f6a7b8" applied a migration that "c9d0e1f2" cannot run on
      When an Operator requests a rollback to "c9d0e1f2"
      Then the rollback is refused and "e5f6a7b8" keeps serving
      And the documented forward-recovery procedure restores service from the rehearsed restore

  Rule: BR-009 Provider Fitness

    @AC-030
    Scenario Outline: Qualify an external provider
      Given the Operators assess <Provider> for the public release
      When <Finding> is the recorded evidence
      Then the decision is <Decision>

      Examples:
        | Provider           | Finding                                                      | Decision                              |
        | the weather source | the free tier is non-commercial and no commercial key exists | Not qualified and exposure is blocked |
        | the account email  | a real business invitation reached an external inbox         | Qualified                             |
        | the media storage  | an approved image loads from the public media origin         | Qualified                             |
```

### Coverage

| Acceptance ID | Covers                                                  | Observable Outcome                                                                  |
| ------------- | ------------------------------------------------------- | ----------------------------------------------------------------------------------- |
| AC-001        | FR-001                                                  | The public HTTPS surfaces load and the API refuses another browser origin.          |
| AC-002        | FR-003, BR-004                                          | An invalid setting stops startup and only its name is shown.                        |
| AC-003        | FR-005, BR-001; Built to Deployed                       | A named revision deploys with migrations first and a complete version record.       |
| AC-004        | FR-005, BR-008; Built to Built                          | A failed precondition leaves the running revision unchanged.                        |
| AC-005        | FR-007                                                  | Pending work resumes and the browser recovers without a second run.                 |
| AC-006        | FR-008, BR-004                                          | Each role succeeds, is denied across roles, and responses and logs stay protected.  |
| AC-007        | FR-011, BR-007                                          | A run's logs and trace are retrievable by run ID.                                   |
| AC-008        | FR-012                                                  | The required planner metrics are visible over time.                                 |
| AC-009        | FR-013, BR-007                                          | Limit changes and rejections are queryable and free of personal data.               |
| AC-010        | FR-014, BR-005                                          | The spend alert fires at 80% and stays active with unknown cost shown apart.        |
| AC-011        | FR-016, FR-018; Normal to Firing, Firing to Normal      | The alert fires with an email and resolves with a history record.                   |
| AC-012        | FR-015, FR-016, BR-006; Firing with fewer than ten runs | An Insufficient Sample keeps the alert Firing without a new notification.           |
| AC-013        | FR-017                                                  | Three consecutive failed probes alert and a success resolves.                       |
| AC-014        | FR-018, NFR-002                                         | Each alert is delivered and its history and snapshot are retrievable.               |
| AC-015        | FR-019                                                  | A failing required check blocks the merge and the gate expects the evaluation jobs. |
| AC-016        | FR-004                                                  | A missing evaluation credential fails CI and prints only its name.                  |
| AC-017        | NFR-004, FR-007                                         | The candidate holds at its configured bounds and refuses beyond them.               |
| AC-018        | FR-020, NFR-005; Deployed to Verified                   | The readiness record lists every check and the candidate stays unexposed.           |
| AC-019        | BR-001, FR-002                                          | Both surfaces report one revision and a mismatch blocks readiness.                  |
| AC-020        | BR-002, FR-019, FR-020; Deployed to Deployed            | Missing or stale evidence blocks readiness and is named.                            |
| AC-021        | BR-002; Verified to Deployed                            | Evidence for the earlier revision is not carried forward.                           |
| AC-022        | BR-003, FR-021; Verified to Verified                    | Exposure without an exact authorization is refused.                                 |
| AC-023        | BR-003, FR-021; Verified to Exposed                     | An authorized revision is exposed with Agent Mode off.                              |
| AC-024        | BR-004, FR-004                                          | No credential appears in any public or retained surface.                            |
| AC-025        | BR-005, FR-010                                          | The best result is preserved and Manual Mode remains available.                     |
| AC-026        | BR-006, FR-015, NFR-001                                 | Boundary windows classify as Met, Breached or Insufficient Sample.                  |
| AC-027        | BR-007, NFR-003                                         | Telemetry has no names or emails and metric labels have no run ID.                  |
| AC-028        | BR-008, FR-006; Exposed to Rolled Back                  | A compatible rollback restores the previous revision.                               |
| AC-029        | BR-008, FR-006; Exposed to Exposed                      | An incompatible rollback is refused and forward recovery applies.                   |
| AC-030        | BR-009, FR-009                                          | Each provider receives a recorded decision and a misfit blocks exposure.            |

## 10. References

| Artifact / Section                                                                                                                                                                                                                                             | Role                                                                                    |
| -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------- |
| [FEAT-013 Feature Record](feature.agenix.json), [PRD NFR-03, NFR-05, NFR-07 and NFR-08](../../PRD.md#7-verification-and-operations), [PRD SC-03](../../PRD.md#8-success-criteria), [Proposal §10](../../PROPOSAL.md#10-reliability-observability-and-delivery) | Scope, quality allocations and measurable targets.                                      |
| [System Design Deployment and Operations](../../blueprint/system-design.md#7-deployment-and-operations), [Verification Checks](../../blueprint/system-design.md#verification-checks)                                                                           | Topology, recovery, operational evidence, SLO definition and FF-04.                     |
| [Technology Stack §3 and §5](../../blueprint/tech-stack.md#5-hosting-and-external-services), [ADR 0011](../../blueprint/decisions/0011-managed-service-placement.md)                                                                                           | Hosts, providers and their deployment checks.                                           |
| [Test Strategy](../../blueprint/test-strategy.md#delivery-and-operational-evidence), [Security Conventions](../../blueprint/conventions/security.convention.md), [Shared Conventions](../../blueprint/conventions/shared.convention.md)                        | Operational evidence, credential and telemetry rules, and configuration validation.     |
| [Database Design Operational Telemetry](../../blueprint/database-design.md#operational-telemetry), [Codebase Design](../../blueprint/codebase-design.md)                                                                                                       | Telemetry export boundary and operations evidence location.                             |
| [FEAT-006 Spec](../FEAT-006/spec.md#nfr-002-run-evidence-and-privacy), [FEAT-007 Spec](../FEAT-007/spec.md#nfr-004-required-merge-and-release-checks), [FEAT-008 Spec](../FEAT-008/spec.md)                                                                    | Run evidence, merge and release gates, and quota telemetry consumed by this feature.    |
| [FEAT-009 Spec](../FEAT-009/spec.md), [FEAT-004 Data Impact](../FEAT-004/data-impact.md)                                                                                                                                                                       | Business account activation and the Open-Meteo terms to confirm before public release.  |
| [Backend README](../../../apps/backend/README.md), [Backend Environment Example](../../../apps/backend/.env.example), [CI Orchestration](../../../.github/workflows/ci-orchestration.yml), [CI Agent Evaluation](../../../.github/workflows/ci-eval.yml)       | Current settings, deployment notes, the paused evaluation gate and credential handling. |
