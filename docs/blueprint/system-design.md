# TripMind — System Design

## 1. Introduction and Goals

### 1.1 Requirements Overview

TripMind is a web application for creating and sharing feasible itineraries in Ho Chi Minh City. Travelers can assemble a schedule themselves or ask an agent for recommendations and a draft. The backend calculates estimated spending, checks feasibility and decides whether a schedule can be saved. It also supports accounts, place discovery and activity, groups, stop reports, community publishing and companion matching.

### 1.2 Quality Goals

| Priority | Quality Goal             | Observable Outcome                                                                                   |
| -------- | ------------------------ | ---------------------------------------------------------------------------------------------------- |
| Critical | Correctness and security | Only authorized, validated schedules are saved; private data and confirmed choices remain protected. |
| Critical | Agent quality            | Measure validity, tool-call structure, latency and cost against the PRD targets.                     |
| High     | Reliability              | Recover planning work safely and preserve saved data during conflicts.                               |
| High     | Maintainability          | Share and test domain rules; replace integrations and scale when warranted.                          |
| High     | Operational control      | Bound usage and cost, and make failures and deployment state observable.                             |

Section 10 defines quality scenarios and planned verification.

### 1.3 Stakeholders and Concerns

Stakeholders describe interests in the system. They do not define application account roles. The PRD specifies Member, Business and Admin access; group organizer is a responsibility of a member.

| Stakeholder                 | Concern                                                                        |
| --------------------------- | ------------------------------------------------------------------------------ |
| Travelers and group members | Find places, understand costs and warnings, and plan or edit safely.           |
| Group organizers            | Manage membership and group budget while members control their own caps.       |
| Business accounts           | Manage promotions and understand moderation status.                            |
| Administrators              | Manage accounts, moderate promotions and configure Agent Mode quotas.          |
| Product owners              | Assess outcomes, scope, quality and operating costs.                           |
| Evaluators                  | Run comparable evaluations with supplied inputs and actual tool-call evidence. |
| Operators                   | Deploy, recover, monitor failures and control model spending.                  |
| Developers and maintainers  | Understand ownership, change shared rules and replace integrations safely.     |

### 1.4 Architectural Drivers

| Driver | Priority | Requirement and Architectural Response                                                                                                                                                   |
| ------ | -------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| FUN-01 | Critical | Manual and Agent Mode work for Individual and Group trips. Share the planning rules and schedule write boundary across all four combinations (FR-04–FR-16).                              |
| FUN-02 | Critical | Agent Mode grounds recommendations in checked data. Enforce candidate confirmation, bounded generation and explicit Save through persisted application state (FR-06–FR-09, FR-14–FR-15). |
| QUA-01 | Critical | Preserve authorization, privacy and accepted schedule integrity across retries, concurrent edits and budget changes (FR-04, FR-14–FR-16, FR-20–FR-22, SC-01).                            |
| QUA-02 | Critical | Demonstrate model usefulness, validity, latency and cost using faithful evaluation and operational evidence (NFR-01–NFR-08, SC-02–SC-04).                                                |
| QUA-03 | High     | Keep product operation and change manageable, with repeatable deployment, verified recovery and independently testable business rules (NFR-03–NFR-08).                                   |
| QUA-04 | High     | Bound resource consumption and automated abuse across admission, external dependencies and account endpoints (FR-09, NFR-07–NFR-08).                                                     |

## 2. Architecture Constraints

- Use a real model for Agent Mode. Application facts and calculations exposed to that model pass through seven backend-controlled tool capabilities. The model cannot access storage, publish schedules or perform business writes (CON-01).
- Candidate confirmation authorizes generation in Agent Mode. Explicit Save authorizes a publication attempt. The backend independently checks both authorization and validity (CON-02).
- Interests, reviews and third-party text are untrusted. Send only necessary non-identifying interests, visit facts and planning constraints. Exclude promotions, direct member identifiers and secrets from model context, and member names and emails from logs (CON-03, NFR-08).
- Use the versioned checked dataset, precomputed motorbike travel times and applicable weather and holiday facts. Credit OpenStreetMap, Wikimedia and Open-Meteo (CON-05, PRD §10).
- Agent Mode uses model-directed tool calling within backend-controlled stages.

## 3. Context and Scope

### 3.1 Business Context

**System Context.** People and external systems interact with TripMind through the capabilities shown below. The diagram represents logical relationships, not deployment nodes.

```mermaid
flowchart LR
    member(["Member<br/>[Person]<br/>Discovers and plans"])
    business(["Business Account<br/>[Person]<br/>Manages promotions"])
    admin(["Administrator<br/>[Person]<br/>Manages accounts and moderation"])
    evaluator(["Evaluator<br/>[Person]<br/>Runs planning evaluation"])
    operator(["Operator<br/>[Person]<br/>Deploys and monitors"])
    system["TripMind<br/>[Software System]<br/>Plans and shares travel schedules"]
    model["Model Provider<br/>[External System]<br/>Generates proposals"]
    forecast["Weather and Holiday Sources<br/>[External Systems]<br/>Supply planning facts"]
    mail["Email Delivery<br/>[External System]<br/>Delivers invitations"]
    member -->|"Discovers places and plans trips"| system
    business -->|"Submits promotions"| system
    admin -->|"Manages access, moderation and quotas"| system
    evaluator -->|"Runs evaluation"| system
    operator -->|"Deploys and observes"| system
    system -->|"Requests model output"| model
    system -->|"Obtains forecast and holidays"| forecast
    system -->|"Sends invitation"| mail
```

**Legend:** Rounded shapes are people, rectangles are software systems, and arrows show the purpose of interaction.

Members use the web client to discover places, plan trips and interact with groups and community content. Business accounts manage their own promotions. Admins provision and suspend accounts and moderate promotions. Evaluation runs through a CLI. Operators deploy releases and inspect protected operational evidence.

### 3.2 Technical Context

| Boundary                                           | Interaction and Responsibility                                                                                                                                                                                    |
| -------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Browser → TripMind                                 | HTTPS product actions. The browser manages presentation and input. The backend authenticates actors, enforces resource permissions and owns durable state.                                                        |
| Backend → Model provider                           | Submit scoped requests and receive structured proposals or tool requests. The provider has no application credentials or direct tool access. Companion Matching uses its own scoring boundary and consent checks. |
| Backend → Weather and holiday sources              | Obtain date- and location-scoped evidence. Checked holiday-specific opening hours and closures come from the place dataset.                                                                                       |
| Backend → Email delivery                           | Send business activation invitations issued by Accounts and Access. Delivery status has no authority to activate an account.                                                                                      |
| Evaluation CLI → Supplied inputs, model and scorer | Run planning with isolated inputs, export actual results and tool activity, and invoke the published scorer as a separate evaluation step.                                                                        |

Booking, payments, bill splitting, real-time location and private messaging are outside the system boundary.

## 4. Solution Strategy

### 4.1 Architecture Style and Partitioning

Use a **Modular Monolith** with one backend codebase, one application release and a transactional application store. Initially run the HTTP API and a bounded background worker in the same backend process. The worker claims durable planning work from the application store. This avoids holding an HTTP request open during model execution, supports recovery after reload and avoids an additional broker. The worker uses the same application services as the API and can later run as a separate process from the same codebase when operational needs justify it.

Domain modules own business rules and state. Application use cases coordinate them through explicit operations. Provider adapters and persistence implement those operations at the edges. The Web API and evaluation CLI adapters invoke application use cases; the browser communicates through the API. The domain rules never depend on them.

Organize the monolith around the business modules in §5.2. Within each module, use a pragmatic **Clean Architecture** boundary:

- **Domain:** business concepts and rules, independent of HTTP, model providers and storage technology.
- **Application:** use cases and orchestration coordinating domain rules through contracts. The Agent Workflow is owned here.
- **Adapters:** Inbound Web API and evaluation CLI adapters translate requests into use-case calls. Outbound persistence and integration adapters implement ports required by application use cases.
- **Composition:** the runtime supplies concrete adapters and configuration for the web process or evaluation process.

**Source dependencies point inward:** adapters depend on application contracts and ports, application use cases depend on domain rules, and domain code depends on neither adapters nor runtime. Runtime calls to external systems pass outward through ports implemented by adapters. The browser is a separate client. A module invokes another module through an explicit application contract, not its private storage or domain internals. Module-owned data has one authoritative writer. Shared calculation and validation belong to Itinerary Planning and serve all schedule acceptance paths.

This boundary makes replacement and testing easier. It also adds interfaces, so introduce them at actual boundaries instead of wrapping every internal function. A future separate worker runs the same use cases with a different composition and remains subject to lease, idempotency and version checks.

### 4.2 Key Technology Decisions

The application store must support transactions across the authoritative records used by Save, uniqueness for admission and idempotency, and conditional writes for concurrent updates and worker ownership. It also needs durable leases with a recoverable work list. Use direct application calls for cross-module decisions. The durable planning work list handles background execution. Tool and model adapters must support structured messages, identifiable invocation outcomes, timeouts and cancellation signals. A cancel signal can stop local work even when a provider cannot guarantee cancellation of an in-flight call.

### 4.3 Evolution Strategy

Scale stateless web entry points and bound model-work concurrency before adding infrastructure. Separate worker deployment or introduce a broker only when observed contention, scheduling limits or scaling needs justify it. Preserve the run transition, quota and commit contracts during that change. Replace models and input providers through adapters and re-run the same real-model and deterministic checks. Keep a version boundary at dataset publication and use compatible storage changes before new releases rely on them.

## 5. Building Block View

### 5.1 Container View

**Container Viewt.** This view shows logical applications and the authoritative store. CLI execution and deployed product execution are separate environments using the same backend application code.

```mermaid
flowchart TD
    user(["Member / Business / Admin<br/>[Person]"])
    evaluator(["Evaluator<br/>[Person]"])
    model["Model Provider<br/>[External System]"]
    forecast["Weather and Holiday Sources<br/>[External Systems]"]
    mail["Email Delivery<br/>[External System]"]
    supplied["Supplied Evaluation Inputs<br/>[Files]"]
    output["Plans and Tool Logs<br/>[Files]"]
    subgraph tripmind["TripMind"]
        web["Web Client<br/>[Browser Application]<br/>Presents product workflows"]
        backend["Backend Application<br/>[Server Application]<br/>Enforces rules and runs planning"]
        store[("Application Store<br/>[Data Store]<br/>Persists product state")]
        cli["Evaluation CLI<br/>[Command-line Application]<br/>Runs backend planning code"]
    end
    user -->|"Uses"| web
    web -->|"Product actions [HTTPS]"| backend
    backend -->|"PostgreSQL wire protocol over TLS"| store
    backend -->|"Provider HTTPS API"| model
    backend -->|"HTTPS APIs"| forecast
    backend -->|"HTTPS API"| mail
    evaluator -->|"Runs"| cli
    supplied -->|"Supplies inputs"| cli
    cli -->|"Writes"| output
```

**Legend:** The system boundary contains owned logical containers. The Web API and CLI compose the same application code in their own processes. Model calls for evaluation occur through the shared backend model adapter. Cylinders denote stores.

The CLI uses isolated application state, input and evidence adapters. It does not call the production backend or use production accounts, data, quotas or credentials.

### 5.2 Component View: Backend Application

**Component View — Backend Module Overview**

```mermaid
flowchart TD
    web["Web Client<br/>[Container]"]
    subgraph backend["Backend Application"]
        api["Web API<br/>[Inbound Adapter]"]
        accounts["Accounts and Access<br/>[Module]"]
        places["Place Discovery and Activity<br/>[Module]"]
        groups["Travel Groups<br/>[Module]"]
        planning["Itinerary Planning<br/>[Module]"]
        feedback["Stop Feedback<br/>[Module]"]
        posts["Community Publishing<br/>[Module]"]
        matching["Companion Matching<br/>[Module]"]
    end
    web -->|"Product actions [HTTPS]"| api
    api -->|"Accounts and actor identity"| accounts
    api -->|"Discovery and activity"| places
    api -->|"Membership and budgets"| groups
    api -->|"Drafts, runs and schedules"| planning
    api -->|"Stop reports"| feedback
    api -->|"Posts and moderation"| posts
    api -->|"Scores and safety controls"| matching
    planning -->|"Participant profile and actor eligibility"| accounts
    planning -->|"Checked place and travel facts, permitted visits"| places
    planning -->|"Membership and participant constraints"| groups
    feedback -->|"Authorized stop and optional run provenance"| planning
    matching -->|"Permitted scoring inputs and eligibility"| accounts
```

**Legend.** Arrows show use of public module contracts. Resource authorization remains with the receiving module. The API supplies authenticated actor context to its use cases.

**Component View — Itinerary Planning Detail**

```mermaid
flowchart TD
    web["Web Client<br/>[Container]"]
    db[("Application Store<br/>[Container]")]
    model["Model Provider<br/>[External System]"]
    forecast["Weather and Holiday Sources<br/>[External Systems]"]
    subgraph backend["Backend Application — Itinerary Planning"]
        places["Place Discovery and Activity<br/>[Peer Module]<br/>Owns checked releases"]
        api["Web API<br/>[Component]<br/>Accepts planning actions"]
        planning["Planning Use Cases<br/>[Component]<br/>Owns draft and schedule actions"]
        worker["Planning Worker<br/>[Component]<br/>Processes durable work"]
        agent["Agent Coordinator<br/>[Component]<br/>Controls stage transitions"]
        gateway["Tool Gateway<br/>[Component]<br/>Checks and dispatches tools"]
        rules["Shared Planning Rules<br/>[Component]<br/>Calculates and validates"]
        inputs["Planning Input Adapters<br/>[Component]<br/>Resolve checked and external facts"]
        provider["Model Adapter<br/>[Component]<br/>Translates model requests"]
        persistence["Persistence Adapters<br/>[Component]<br/>Apply transactional writes"]
    end
    web -->|"Submits actions [HTTPS]"| api
    api -->|"Invokes use cases"| planning
    planning -->|"Stages durable work and commits"| persistence
    worker -->|"Claims durable work"| persistence
    worker -->|"Runs stage"| agent
    agent -->|"Requests model turn"| provider
    provider -->|"Calls model"| model
    agent -->|"Dispatches permitted requests"| gateway
    gateway -->|"Reads planning facts"| inputs
    gateway -->|"Runs calculations and checks"| rules
    planning -->|"Resolves validation inputs"| inputs
    planning -->|"Validates before acceptance"| rules
    agent -->|"Checks each generated candidate"| rules
    agent -->|"Persists checkpoints"| persistence
    inputs -->|"Reads checked facts via public contract"| places
    inputs -->|"HTTPS APIs"| forecast
    persistence -->|"Accesses Planning-owned records"| db
    places -->|"Accesses its own records through its adapter"| db
```

**Worker trigger.** After Submit or Confirm commits a new work item, the Web API signals the Planning Worker in the same process. The worker claims work immediately when capacity is available. It also checks the durable work list at startup and polls periodically to recover missed signals or expired leases.

**Legend.** Boxes inside the backend boundary are in-process components. The table also lists the other domain modules and their responsibilities.

| Module or Boundary                                | Authority and Dependencies                                                                                                                                                                                                                                                      | Feature Coverage             |
| ------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------- |
| Accounts and Access                               | Owns identities, roles, access status, business invitations and interest profiles. Other modules apply their own resource permissions against the authenticated actor.                                                                                                          | FEAT-001, FEAT-008, FEAT-009 |
| Place Discovery and Activity                      | Owns checked place releases, place search, priced options, opening facts, want-to-go lists, check-ins and review eligibility.                                                                                                                                                   | FEAT-002, FEAT-005           |
| Travel Groups                                     | Owns membership, invites, group total and member-controlled caps. Exposes authoritative membership and budget revisions.                                                                                                                                                        | FEAT-003                     |
| Itinerary Planning                                | Owns sessions, participant sets, private drafts, shared schedule revisions and acceptance results. Uses checked inputs and group facts. Its rules calculate costs and validate without remote calls.                                                                            | FEAT-004, FEAT-006, FEAT-013 |
| Agent Coordinator, Tool Gateway and Model Adapter | Components inside the planning application. Coordinator owns stage transitions, execution and quota accounting. Gateway enforces capability and data access policies. Adapter handles provider messages. Shared planning rules also serve the calculation and validation tools. | FEAT-006                     |
| Stop Feedback                                     | Owns stop reports. Reads authorized stop identity and agent-run provenance, with protected access to diagnostic evidence.                                                                                                                                                       | FEAT-010                     |
| Community Publishing                              | Owns moments, promotions, moderation history, likes and comments. Controls visibility for the current promotion revision.                                                                                                                                                       | FEAT-011, FEAT-015           |
| Companion Matching                                | Owns opt-in, match scores, blocks and reports. Checks eligibility and privacy before scoring or disclosing a result.                                                                                                                                                            | FEAT-014                     |
| Evaluation and Operations                         | CLI and telemetry consume the same structured evidence contracts. Deployment and operational controls are separate from planning decisions.                                                                                                                                     | FEAT-007, FEAT-012           |

Each owner mediates writes to its state. Transactional collaboration across modules uses explicit calls and version checks. Cross-module reads for views and planning use purpose-specific projections.

## 6. Runtime View

### 6.1 Start or Resume Planning

Mode and scope are independent. Mode selects how to build a draft. Scope selects its participants, budget and eventual visibility. Manual Mode creates or resumes a private draft without a model run. Both modes use the same trip inputs, cost and validation operations.

On start, the backend resolves the actor and validates dates, hours, origin, ownership and applicable budget. A group trip requires a group total and a nonempty selection of eligible members, defaulting to the full group. Agent admission records a run, initial work and one quota use atomically. Both scopes execute the same agent stages. A retry of the same authorized intent returns its existing run. Reuse of the same idempotency key with different inputs is a conflict. An over-quota or invalid admission creates no run.

On reload, the creator reads the private checkpoint. The UI shows active work, awaits confirmation, or presents a draft, failure or cancellation. Group membership provides no access to another member's unsaved work. Authorization is reapplied on resume and for actions that advance or publish state.

**Admission and resume.** FR-05, FR-12, FR-14–FR-15.

```mermaid
sequenceDiagram
    actor U as Creator
    participant P as Planning Use Cases
    participant D as Application Store
    U->>P: Start or reopen a planning session
    P->>D: Check actor, current access and required group constraints
    alt Unauthorized or invalid input
        P-->>U: Return problem without creating work
    else Reopen an authorized session
        P->>D: Read latest private checkpoint
        P-->>U: Return current stage or draft
    else New Manual Mode request
        P->>D: Create private draft
        P-->>U: Return editable draft
    else Agent Mode start
        P->>D: Resolve replay or atomically admit run, work and quota debit
        alt Accepted or authorized replay
            P-->>U: Return private run status
        else Quota exhausted or conflicting key
            P-->>U: Refuse admission
        end
    end
```

### 6.2 Recommend and Confirm

```mermaid
sequenceDiagram
    actor U as Trip Creator
    participant A as Planning Use Cases
    participant R as Run Store
    participant C as Agent Coordinator
    participant M as Model
    participant T as Tool Gateway

    U->>A: Start Agent Mode
    A->>R: Admit run and persist recommendation work
    A-->>U: Private run reference
    C->>R: Claim recommendation work
    loop While recommendation needs another model turn and budget remains
        C->>M: Recommendation objective and allowed tools
        M-->>C: Tool requests or structured proposal
        opt Model asks for a tool
            C->>R: Reserve tool attempt under current lease and budget
            C->>T: Dispatch with trusted run and actor context
            T-->>C: Checked result or controlled error
            C->>M: Return tool result to the model
        end
    end
    alt No usable proposal or execution limit
        C->>R: Record failed stage and limit warning when applicable
    else Usable proposal
        C->>R: Store checked proposal and revision
        U->>A: Confirm proposal revision and pin or remove choices
        alt Current authorized proposal and new confirmation
            A->>R: Persist selection and one scheduling item atomically
            A-->>U: Private scheduling status
        else Exact confirmation replay
            A-->>U: Current private run status
        else Stale revision or conflicting choices
            A-->>U: Reject confirmation
        end
    end
```

The model directs tool requests within each stage. For recommendations the backend mediates profile, place search and priced options. It checks the structure and references of the returned proposal, requires 8–12 eligible places and a time-of-day outline, and verifies participant coverage, score bounds and the presence of rationales tied to checked evidence. Grounded rationale quality is assessed in evaluation. Missing checked evidence or an incomplete proposal prevents the transition to confirmation.

The creator confirms a specific proposal revision with pins and removals. The backend checks ownership, current revision, the allowed candidate set and a nonconflicting selection. Confirming again cannot dispatch a second generation task. A stale confirmation conflicts. Scheduling work becomes eligible only after the confirmation is durable.

### 6.3 Generate, Validate and Repair

The coordinator rebuilds stage context from the stored trip inputs and confirmed selection plus relevant, authorized results obtained through tools. Generation uses travel, weather, holiday and priced-option evidence. The coordinator makes the required tool capabilities available by stage, and each model request is validated independently for name, arguments, permission and bounded result size. Tool execution also checks that the run revision is current and that the actor still has access to the relevant resources. The seven capabilities are:

| Capability                      | Authoritative Source or Operation                                                                                        |
| ------------------------------- | ------------------------------------------------------------------------------------------------------------------------ |
| `get_profile`                   | Minimal, permitted interests and visit signals for current Trip Participants, keyed by run-local participant references. |
| `search_places`, `get_menu`     | Checked places and their eligible, verified offerings.                                                                   |
| `get_travel_time`               | Precomputed motorbike durations for supported locations.                                                                 |
| `get_weather`                   | Applicable hourly rain probabilities and public holidays.                                                                |
| `compute_cost`, `validate_plan` | Deterministic calculations and domain checks from Itinerary Planning.                                                    |

Accounts and Access and Place Discovery and Activity provide only the fields permitted for trip planning through their public contracts. The backend checks current group membership, participant eligibility and field access. Selection does not let the creator read a participant's private profile. The model receives permitted signals without account identifiers. Creator-facing scores and rationales use checked place facts and do not quote or reveal another participant's private inputs. Missing authorized signals remain unavailable; the agent must not invent them.

For every generated or repaired candidate:

1. Check model output against the structured schedule format. Reject malformed output before passing it to the business validator.
2. Enforce pinned and removed places against the persisted confirmation. Discard any agent draft that changes a confirmed choice. Repair feedback can identify the conflict and restate the original selection.
3. Reserve the required call budget, then calculate spending and validate any structurally checkable draft that preserves the selection. Run the checks even if the model did not request the calculator or validator. Missing evidence is not a successful validation.
4. Stop on the first valid candidate. If the result is invalid, repair the current generation stage from the latest usable draft and actionable violations. Schema failures can be repaired from structural feedback when no draft exists. Prefer a valid draft, then a checkable draft with fewer blocking violations, keeping the previous draft on a tie. A replacement attempt after initial generation consumes a repair round, including a correction of malformed output. Allow at most two rounds.
5. Return the best available checkable draft privately. A limit stops further execution and shows the required red warning. If no draft exists, return the failed stage and reason, and show a limit warning when applicable. A draft with unresolved violations remains editable and cannot bypass Save validation.

An unavailable tool returns a controlled error. Continue only when remaining time and evidence permit. A retry or correction must use the same run budget. Skip futile retries for permanent failures and report infeasible selections without relaxing pins or removals. The user may make explicit stop, hour or offering edits before Save. Changing original Agent Mode inputs such as trip dates or participants after confirmation requires a new run and a new confirmation.

**Generation and repair.** FR-07–FR-09.

```mermaid
sequenceDiagram
    participant C as Agent Coordinator
    participant D as Application Store
    participant M as Model Provider
    participant T as Tool Gateway
    participant V as Shared Planning Rules
    C->>D: Claim scheduling work and load confirmation and budgets
    C->>C: Initialize generation with confirmed pins and removals
    loop Initial generation then up to two repairs while useful and within budget
        alt Initial generation
            C->>M: Request itinerary with confirmed pins and removals
        else Repair round
            C->>M: Send structural errors or validation violations and confirmed choices
        end
        loop Each requested tool while budget remains
            M-->>C: Tool request
            C->>D: Reserve attempt under current lease and budget
            C->>T: Validate and execute authorized request
            T-->>C: Scoped evidence or controlled failure
            C->>M: Return tool result within stage budget
        end
        M-->>C: Candidate output or model failure
        C->>C: Check schema and confirmed pinned and removed choices
        opt Candidate passes structural and selection checks
            C->>V: Calculate spending and validate candidate
            V-->>C: Rule results and actionable violations
            C->>D: Keep best usable draft while lease and revision match
        end
        alt Valid candidate
            C->>C: Finish generation without further repair
        else Repair possible within remaining limits
            C->>C: Retain draft and prepare actionable feedback
        else Limit, unrecoverable failure or no useful repair
            C->>C: Stop generation and retain best checkable draft if available
        end
    end
    C->>D: Store draft outcome, limit warning or failure
```

### 6.4 Run Limits, State and Recovery

The Agent Run moves from `Recommending` through `Awaiting Confirmation` and `Scheduling`. It ends when a private draft is available, no usable result can be produced, or the run is cancelled. Draft review and Save belong to the Planning Session. A successful run does not publish a schedule. Failed and cancelled runs are terminal. Manual Mode enters Draft Review directly. A refused Save leaves the editable draft available. Persist the actor, trip inputs, dataset version, stage and revision, proposal, confirmed choices, request identities, tool outcomes needed for continuation, execution accounting, best checkable draft, and validation results. Persist a state transition and its next work item in the same transaction. A retry after a stage commits reads that committed state, including when the response was lost. Store the minimum data needed to restore the run. Model conversation history cannot control the stage or publication.

Each run has a cumulative limit of **12 tool calls and 90 seconds of active processing**, with at most two repair rounds. Count each model-requested call, including rejected or failed attempts, and each backend-initiated invocation of the cost or validation capabilities during the run. Reserve budget before dispatch, keeping capacity for mandatory backend checks before attempting a candidate. Save and Update validate separately. Active time includes model and tool waits during processing and excludes the human confirmation pause. Persist consumed calls and time so resume cannot restore them.

Record every attempt at execution with origin, tool name, stage, status and budget debit. Model-requested calls, rejected or failed calls and backend checks remain distinguishable. Use the official evaluation specification for exported records and metric denominators. It may define reporting differently from the runtime cap.

The worker runs work items from different Agent Runs concurrently, up to a configurable limit. When all slots are occupied, new items remain pending in the application store. The worker checks for pending work as soon as a slot frees up. Persisting a proposal releases its slot while the run awaits confirmation. Track queue delay separately from active processing time.

Claim work with a lease and revision fence. Persist dispatch identities and recorded outcomes so completed calls are not repeated on recovery. For interrupted I/O with an unknown outcome, keep the recorded attempt and its processing reservation. An expired lease enables a new claim but does not reset execution accounting. A run is recoverable only while its stage and confirmation remain current and budget allows useful work. Continue only from trusted evidence and only within the remaining limits. An explicit retry is a newly budgeted attempt. Ignore late completions when their lease, stage or revision is stale. Cancellation stops new dispatches and invalidates in-flight results; it cannot undo a previously committed Save or guarantee that provider-side work was stopped. Release ownership on completion, preserve diagnostic evidence and resume from the latest valid checkpoint after worker failure. Mark stale inputs as conflicts and preserve the user's selections.

**Run state.** FR-07, FR-09, FR-14–FR-15.

```mermaid
stateDiagram-v2
    [*] --> Recommending: Agent run admitted
    Recommending --> AwaitingConfirmation: Proposal persisted
    AwaitingConfirmation --> Scheduling: Confirmation and next work persisted
    Scheduling --> DraftReady: Agent computation complete and private draft persisted
    Recommending --> Failed: No usable proposal
    Scheduling --> Failed: No usable draft
    Recommending --> Cancelled: Cancel
    AwaitingConfirmation --> Cancelled: Cancel
    Scheduling --> Cancelled: Cancel
    DraftReady --> [*]
    Failed --> [*]
    Cancelled --> [*]
```

The state machine shows Agent Run execution. A Planning Session owns trip inputs and the creator-only Private Draft. An Agent Run holds model work and execution accounting. A Work Item is one durable scheduling or recommendation task for the run. A Saved Schedule is a separately versioned result of successful acceptance. Manual Mode creates a draft without an Agent Run. Recoverable interruptions keep the current run stage and remaining limits. A budget stop with a checkable draft ends the run and leaves the draft reviewable.

### 6.5 Save and Update

```mermaid
sequenceDiagram
    actor U as Creator or Authorized Editor
    participant S as Schedule Use Cases
    participant D as Application Store
    participant I as Planning Input Adapters
    participant R as Shared Planning Rules
    U->>S: Submit draft Save or saved revision Update
    S->>S: Authenticate request and normalize submitted payload
    S->>D: Read current access and scoped replay facts
    alt Authentication or current authorization fails
        S-->>U: Reject without changing saved state
    else Same key with changed payload
        S-->>U: Return idempotency conflict
    else Authorized replay of a successful Save
        S-->>U: Return previously committed result
    else New authorized attempt
        S->>D: Read current revision, confirmation and constraints
        alt Stale expected revision or missing confirmation
            S-->>U: Reject without changing saved state
        else Preconditions pass
            S->>I: Resolve required evidence outside transaction
            I-->>S: Evidence or missing-input reason
            opt Required evidence is usable
                S->>R: Calculate and validate submitted schedule
                R-->>S: Spending, warnings or violations
            end
            alt Missing evidence or validation failure
                S-->>U: Return problems and preserve saved state
            else Valid candidate
                S->>D: Check current versions and evidence, commit acceptance atomically
                alt Concurrent Save for the same replay key
                    S->>D: Resolve committed result and recheck authorization
                    S-->>U: Return authorized result or reject mismatched replay
                else Stale revision, constraints or evidence
                    S-->>U: Conflict or retry after revalidation
                else Commit succeeded
                    S-->>U: Saved revision, spending and warnings
                end
            end
        end
    end
```

Save requires the authorized creator, a valid private draft revision and an explicit Save command. Agent Mode also requires the persisted confirmation for that run. Updating a saved schedule requires group edit authorization and the saved revision the editor viewed. Both paths call the same authoritative domain validation. Model output, previously calculated totals and browser state cannot authorize the write.

Read a consistent validation input set. Use the pinned release to reproduce the draft and prior results. For a new Save or Update, resolve the candidate against the current checked release, including prices, opening hours and place availability. If relevant changes alter the displayed cost or warnings, return the recalculated result for user review and explicit resubmission. Bind that resubmission to the displayed cost and warning version. If either changes again, require review again. If the candidate is invalid, preserve the draft or saved schedule and report the violations. Commit the validated release with the accepted revision and recheck its identity at commit so a concurrent publication cannot make the check stale. Re-read authoritative membership, account eligibility, group total and participant caps. Obtain applicable forecast and holiday-calendar evidence before the write transaction and record their provenance. Check evidence coverage and validity for the candidate at commit time. If a new lookup is needed, release the transaction and revalidate. A newer forecast received after commit is outside that acceptance decision. The transaction rechecks relevant local versions, then records the accepted schedule revision, validation result and successful idempotency outcome together. It does not hold locks across provider requests. A conflicting edit or changed relevant constraint rejects that write or requires complete revalidation against the newer state. No intermediate write grants group visibility.

Authenticate and check current resource access first. Resolve the Save key and submitted payload before testing the expected revision or current draft state. An authorized replay returns the committed result even if the draft was consumed or a later update advanced the schedule version. A new write checks the expected revision and, for Agent Save, the persisted confirmation. If two commits race for the same replay key, resolve against the committed result after rechecking authorization. A changed payload under the same key fails. A saved individual itinerary remains scoped to its owner. After a valid group Save, authorized group members can see the schedule independently of trip participation. A removed member loses group access. If a selected participant is no longer eligible, a new Save or Update requires corrected participants and revalidation. The committed revision remains the record of the earlier decision. On later budget changes, compare a saved schedule's accepted spending to the current applicable limits and surface over-budget status while preserving the saved revision. A subsequent Update must validate again.

### 6.6 Checked Inputs and Deterministic Rules

- **Dataset release.** One immutable, versioned release groups checked place and offering facts with the precomputed motorbike travel-time matrix. Search uses the current release and each run pins the release used for its evidence. Save and Update verify against the current release as described in §6.5. Use stable place and option identities, source and date verified, indoor or outdoor classification, checked admission and offerings, and complete weekday opening intervals including breaks. A candidate requires hours, admission information and applicable offerings. The dataset provides 3–8 options per place, without an extra item-count eligibility filter.
- **Time and travel.** A stop must fit within one applicable opening interval and belong to a valid place. Validate the motorbike gaps between consecutive stops using precomputed durations. Supported origins come from the same checked inputs. A verified holiday exception overrides weekly hours. If holiday-specific hours are unverified, check the regular hours and disclose the uncertainty. Missing required place or travel facts yield a validation issue rather than a fabricated fact.
- **Weather.** Within the seven-day forecast scope, reject an outdoor stop overlapping an hour above 60% rain probability. If the needed forecast cannot be fetched and no still-usable evidence covers the stop, retain the draft and block Save or Update until weather can be checked or the schedule is edited to remove the dependency. Expired or incomplete forecast evidence cannot satisfy an in-horizon check. Identify outdoor dates outside the forecast horizon without rejecting them solely for lacking a forecast. Apply the same policy regardless of mode.
- **Cost.** Verify every selected option belongs to its place. Use checked prices, count applicable admission once per participant and add their chosen extras. An option covering admission replaces the default admission charge. Options may differ by participant. For an Individual trip use the individual budget. For a Group trip use the group total and the lowest set cap among participants, including its application to every participating member without a cap. With no participant caps, only the group total applies. Ignore nonparticipant caps and allocate them no spending.

**External input resolution.** FR-08, FR-11, FR-13.

```mermaid
sequenceDiagram
    participant P as Planning Use Cases
    participant D as Place Discovery and Activity
    participant R as Planning Input Adapters
    participant H as Public Holiday Source
    participant W as Weather Source
    P->>D: Read checked facts through Place Discovery public contract
    P->>R: Resolve evidence for trip dates and locations
    opt Holiday calendar lacks usable date coverage
        R->>H: Fetch applicable calendar
        H-->>R: Covered calendar dates or controlled failure
    end
    opt Outdoor hours in forecast scope lack usable evidence
        R->>W: Fetch applicable hourly forecast
        W-->>R: Forecast hours and timestamp or controlled failure
    end
    R-->>P: Covered dates and hours, provenance and missing facts
    alt Required holiday dates or forecast hours unresolved
        P->>P: Block Save or Update and preserve existing data
    else Required evidence available
        P->>P: Apply verified holiday hours or disclose weekly fallback
        P->>P: Reject outdoor stops above the rain threshold
    end
```

Use trip-local dates and stop hours to resolve calendar coverage and forecast evidence. A covered calendar date can be evaluated as a holiday or a regular day. An unavailable or incomplete calendar does not establish that a date is a regular day. The holiday calendar and forecast are independently replaceable sources. Evaluation adapters provide supplied evidence through the same boundary.

### 6.7 Accounts, Business Activation and Suspension

**Proposed runtime.** FR-01, FR-20–FR-22, UJ-09–UJ-10.

```mermaid
sequenceDiagram
    actor A as Administrator
    actor I as Invitee
    participant B as Accounts and Access
    participant D as Application Store
    participant E as Email Delivery
    A->>B: Provision business account
    B->>D: Check admin and store inactive account and expiring invitation
    B->>E: Send activation link after commit
    alt Delivery fails
        E-->>B: Delivery failure
        B-->>A: Report delivery failure, account remains inactive
    end
    I->>B: Redeem invitation and choose password
    B->>D: Atomically verify and consume invitation and activate account
    alt Expired, invalid or already used
        B-->>I: Refuse activation
    else Activation accepted
        B-->>I: Account can sign in
    end
    A->>B: Search accounts, suspend or reactivate
    B->>D: Check admin and apply account status change
```

Bootstrap admin access once. Normal sign-in and interest profile operations use Accounts and Access. Suspension prevents protected operations immediately, including requests carrying a previously issued access JWT, and preserves owned records. Refresh-token families are revoked on suspension. Retry delivery against the same pending invitation while it remains usable. Reissue an expired invitation through an authorized account operation. Delivery does not activate an account or create a default password. Administrators cannot change members' personal caps.

### 6.8 Places, Groups and Budget Changes

**Proposed runtime.** FR-02–FR-05, FR-12, UJ-01–UJ-02.

| Flow                         | Runtime Behavior                                                                                                                                                                                                                                                                                                              |
| ---------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Discover and inspect a place | Validate filters and pagination; query checked data by type, district, price level and open-at time. Respect breaks and weekday intervals. Return descriptions, photos, map coordinates and priced options from the same release.                                                                                             |
| Record place activity        | Authorize membership and maintain the member's want-to-go list and check-ins. The visited map uses the member's check-ins. A 1–5 star review requires the same member's check-in at that place.                                                                                                                               |
| Invite and join a group      | Travel Groups validates organizer authority to issue links and validates the invitation and member identity on join. Membership belongs to the group, while the trip selects its participants separately.                                                                                                                     |
| Change a budget              | The organizer sets the group total. Members can change only their own caps. Travel Groups commits the value and its version together. The schedule read compares accepted spending with current limits for that schedule's participants and displays over-budget status where applicable. A later acceptance must revalidate. |

### 6.9 Stop Reports and Run Evidence

**Proposed runtime.** FR-17, FR-20, NFR-06, UJ-06.

```mermaid
sequenceDiagram
    actor U as Traveler
    participant F as Stop Feedback
    participant P as Itinerary Planning
    participant D as Application Store
    U->>F: Report a stop on a schedule
    F->>P: Resolve stop access and trusted origin
    alt Stop missing or inaccessible
        P-->>F: Access refused
        F-->>U: Reject report
    else Authorized stop
        P-->>F: Stop identity and agent run ID when applicable
        F->>D: Store closed, wrongly priced, too far or poor fit report
        F-->>U: Return report
    end
    U->>F: List accessible reports
    F->>D: Read authorized page
    F-->>U: Reports and permitted status
```

A report preserves the reference to the reported stop and its server-resolved run evidence, even if a later schedule revision changes the stop. Manual stops have no agent run ID. Reports remain associated with the schedule and stop they describe, without altering checked facts. Raw diagnostics remain available only through protected operational access.

### 6.10 Community Publishing and Moderation

**Proposed runtime.** FR-18, FR-20, UJ-07.

```mermaid
sequenceDiagram
    actor M as Member
    actor O as Business Account
    actor A as Administrator
    participant C as Community Publishing
    participant D as Application Store
    M->>C: Publish moment
    C->>D: Verify member and publish
    O->>C: Submit or edit own promotion
    C->>D: Verify ownership and store hidden revision
    A->>C: Approve or reject reviewed revision
    alt Revision still current
        C->>D: Commit moderation outcome and history
    else Concurrent edit
        C-->>A: Conflict, review current revision
    end
    O->>C: Withdraw own promotion
    A->>C: Remove approved promotion
    C->>D: Authorize action and update visibility
```

Editing an approved promotion hides it until reapproval. Removal retains moderation history and content. Reactions and comments follow post visibility. Promotions do not enter recommendation inputs.

### 6.11 Companion Matching

**Proposed runtime.** FR-19, FR-20, UJ-08.

```mermaid
sequenceDiagram
    actor U as Member
    participant M as Companion Matching
    participant D as Application Store
    participant A as Model Provider
    U->>M: Opt in
    M->>D: Record member consent
    U->>M: Request matches
    M->>D: Resolve eligible opted-in candidates and blocks
    M->>A: Request scores for eligible candidates with minimized inputs
    alt Model scores available
        A-->>M: Proposed scores
        M->>M: Validate score output and candidate references
        M->>D: Recheck current consent and block rules
        M-->>U: Show only still-eligible results
    else Provider failure or invalid result
        M-->>U: Return matching unavailable
    end
    U->>M: Block or report
    M->>D: Authorize and persist matching action
```

Matching has a separate model adapter boundary and grants no access to the itinerary tools or another member's private profile. Blocks apply to later matching even when scores were previously computed. The feature contract owns the score scale and presentation.

### 6.12 Evaluation Run and Production Evidence

The Agent CLI Runner is a backend codebase entry point. It accepts the supplied dataset and requests and invokes the same Agent Workflow, tools, calculator, validator and run limits as the Web API through application services, with isolated evaluation state. Inject the supplied weather, holiday inputs, checked place release, travel facts and controlled scenario clock through adapters. Apply confirmation through the same application transition. The official evaluation specification determines how the CLI supplies it and how the input and output records are serialized. It uses isolated identities, a real model and evaluation credentials for scored runs. No production quota or publish permissions apply.

Export freshly generated `plans.jsonl` and `tool-log.jsonl` in the published formats, using actual execution records. The published `eval.mjs` scores those outputs unchanged. Record run identity, dataset and input versions, model and configuration, code revision and outcomes to compare three runs of the same version; real-model responses can still vary. Evaluate development, held-out and at least ten project-owned requests. Use fake-model adapters without external calls for repeatable unit and contract verification. Required CI runs real-model evaluation and scoring on development and project-owned requests under the PRD's PR-subset and full-release policy.

**Evaluation CLI.** NFR-01–NFR-04.

```mermaid
sequenceDiagram
    actor E as Evaluator or CI
    participant C as Agent CLI Runner
    participant P as Shared Agent Workflow
    participant T as Tool Gateway
    participant R as Model Provider
    participant V as Shared Planning Rules
    participant F as Evaluation Files
    E->>C: Run official supplied inputs
    C->>P: Start recommendation with isolated state and input adapters
    P->>R: Request recommendation turn through model adapter
    loop Model requests tools within stage budget
        R-->>P: Tool request
        P->>T: Authorize and execute against supplied inputs
        T-->>P: Tool result and captured attempt evidence
        P->>R: Return tool result
    end
    R-->>P: Proposal or failure
    alt Usable proposal and confirmation available under official specification
        P-->>C: Current proposal revision
        C->>P: Apply confirmation through shared transition
        loop Initial generation and bounded repairs while needed
            P->>R: Request itinerary or repair with confirmed choices and feedback
            Note over P,T: Repeat the same tool cycle and capture evidence as calls occur
            R-->>P: Candidate or failure
            P->>P: Check structure and confirmed choices
            opt Candidate is checkable
                P->>V: Reserve and run required calculation and validation
                V-->>P: Costs and validation findings
            end
        end
    else No proposal or no valid confirmation
        P->>P: Preserve outcome without starting generation
    end
    P-->>C: Planning outcome and captured tool evidence
    C->>F: Write plans.jsonl and tool-log.jsonl using official formats
```

## 7. Deployment View

**Deployment View — Initial Product and Evaluation Environments.**

```mermaid
flowchart LR
    subgraph product["Product Environment"]
        subgraph delivery["Frontend Delivery"]
            assets["Web Client Delivery<br/>[Serves client assets]"]
        end
        subgraph device["User Device"]
            web["Web Client<br/>[Browser Application]"]
        end
        subgraph host["Public HTTPS Application"]
            app["Backend Application<br/>[API and Worker]"]
        end
        subgraph data["Managed Persistence"]
            db[("Application Store<br/>[Data Store]")]
        end
        web -->|"Loads client [HTTPS]"| assets
        web -->|"Product requests [HTTPS]"| app
        app -->|"Reads and writes application state"| db
    end
    subgraph eval["Isolated Evaluation Environment"]
        cli["Agent CLI Runner<br/>[Command-line Application]"]
        files["Supplied inputs and generated files<br/>[Files]"]
        cli -->|"Reads inputs and writes JSONL"| files
    end
    ext["External Providers<br/>[External Systems]"]
    app -->|"Uses configured production providers"| ext
    cli -->|"Uses real model with evaluation credentials"| ext
```

**Legend.** Nested groups indicate deployment locations. Product and evaluation use separate state and credentials. The web client is served over HTTPS.

| Proposed Runtime Location                                | Responsibilities and Isolation                                                                                                                                                                                                                                                                             |
| -------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| User browser and public HTTPS entry                      | Serve the web client and protected application actions. Display the deployed version and recover state by reading authorized backend resources.                                                                                                                                                            |
| TripMind runtime                                         | The API and bounded worker initially run in one process and share a release artifact. A free web service can sleep or restart; pending work resumes after an incoming request wakes the service. Scale worker capacity separately when justified. Auth state and run progress survive process replacement. |
| Transactional data store                                 | Keep product state private to authorized backend roles. Hold durable job state, immutable dataset versions, revision controls, quotas and idempotency outcomes. Back up and verify restore.                                                                                                                |
| External integrations                                    | Keep separate credentials and bounded concurrency for model and email, use scoped evidence from weather and holiday providers, and track model spend against its cap.                                                                                                                                      |
| Development, test, staging, production and CI evaluation | Separate state, credentials and budgets. Use fake adapters for deterministic checks and isolated real-model credentials for authorized evaluation.                                                                                                                                                         |

CI verifies artifact and application checks and real-model evaluation as applicable. Document consistent local and CI commands for linting, formatting, applicable type checks and tests. Build a versioned artifact and record which artifact, dataset version and configuration run in each environment. Roll out schema changes with compatible expand/backfill/contract phases when old and new releases overlap. Validate backups and migration preconditions, monitor after rollout and keep the previous compatible release deployable. When storage changes break rollback compatibility, require verified forward recovery before rollout. No secrets or environment-specific data are embedded in builds.

## 8. Crosscutting Concepts

### 8.1 Authorization, Isolation and Untrusted Inputs

Authenticate API requests with short-lived access JWTs and authorize each operation against current account status, roles, group membership and resource ownership. The backend issues access and refresh JWTs using HS256 and one high-entropy server-side signing secret. Give each token type distinct validation rules, including type, audience, issuer and expiration. Store only refresh-token digests and rotation state in PostgreSQL. Rotate refresh tokens on use, detect reuse and revoke the token family. Check current account eligibility on protected requests so suspension takes effect immediately. Apply role and resource checks to lists and item reads. Use defined pagination and filter errors, and expose safe failure reasons in RFC 9457 Problem Details. Protect refresh-token transport and cookie-authenticated writes with applicable CSRF controls, keep secrets server-side, constrain inputs and output rendering, and redact sensitive evidence before export. Hash local passwords with bcrypt. Read-only model capabilities and downstream checks are the security boundary. Prompt instructions do not grant access.

### 8.2 Admission, Rate Limits and Cost

Agent Mode defaults to **5 Individual runs per account per day** and **10 Group runs per group per day**, using the `Asia/Ho_Chi_Minh` calendar day. An administrator can configure both daily limits. The Group quota is shared across eligible group members and independent of Individual quotas, so it does not multiply by group size. Charge once when a new run is durably admitted. A same-run retry or resume consumes no new daily slot. Cancellation or failure after processing starts does not restore a slot. Return a retry time when admission is over quota. Run daily quota, concurrent work limits, execution limits and provider spend controls enforce distinct budgets.

Use configurable layered rate controls for sign-in, registration where exposed, invitation issuance and redemption, and sensitive or costly endpoints. Set their initial thresholds before exposure and tune them from observed traffic and failures. Combine account, group where applicable, and coarse request-source signals to limit distributed abuse without treating a shared network as an identity. Apply actor-scoped admission throttling across all groups, including starts with different request keys. Check replay by key and request identity, and enforce the shared group quota atomically on new admissions. Bound worker concurrency and provider spend independently because creating or joining more groups expands the available group quota. Publish safe retry guidance and avoid account enumeration.

### 8.3 Latency, Cost and Evidence

Use stage-specific contexts, scoped queries, bounded tool-result sets, and stable per-run reuse of checked results. Batch related facts inside the authorized capabilities without inflating returned data. Keep pricing and validation close to checked data and avoid repeated storage reads per stop or participant. Cache immutable checked inputs by dataset version and weather by location and applicable forecast provenance and freshness. Authoritative permissions, cap changes and optimistic revisions remain enforced on writes. Measure model latency, tokens and cost before introducing additional orchestration layers.

Correlate each run with searchable structured logs and traces spanning admission, stages, actual model and tool attempts, repairs, validation, cancellation and terminal outcome. Record log level, time and service. Track model identity, tokens or cost, tool name, duration, argument validity and execution outcome. Keep model requests and backend checks distinguishable and apply the official metric denominator. Emit planning-start, intermediate violations, edit and successful Save events for both modes using an end-to-end correlation ID. Record latency at distinct boundaries. The 90-second execution budget counts active backend processing and model/tool waits. Queue delay and human confirmation wait are separate measurements. Measure per-request evaluation latency separately. Follow the official timing boundaries where specified and capture request entry, stage transitions and terminal outcome so the runner can apply that contract. Report failures and timeouts alongside latency. End-to-end time to valid Save in the web comparison runs from opening the planning request to successful Save, including queueing, user wait and editing. Track provider token limits and per-environment spend separately from daily admission.

Monitor plans per hour, p50/p90 planning latency, valid tool-call rate, repairs, blocked violations, call/time-limit exits, model failures and timeouts, daily quota rejections and model spending against its cap. The operational SLO is p90 active Agent Mode processing under 60 seconds over a rolling 24-hour window with at least 10 terminal runs that started processing. Include completed, failed, timed-out and cancelled runs with measured processing time. Alert when p90 reaches 60 seconds or higher in a qualifying window. Record the window, sample count, measured value and alert delivery history. Report failed and timed-out runs separately and show insufficient sample volume as such. Restrict evidence access and omit personal names, emails and secrets from logs and prompts.

### 8.4 Media and Cache Boundaries

Place discovery presents checked photos. A media storage adapter provides stable references to approved image assets, with durable external object storage or a managed media service as the intended deployment capability. Place records own metadata and provenance; media storage serves the referenced bytes. Access to any nonpublic media must be authorized before delivery. Exact provider, upload lifecycle, transformations, retention and whether community posts accept uploads require their owning stack and feature decisions. Public sources and licensing constraints remain applicable.

No independent distributed cache is required for the initial architecture. Use bounded in-process caching only for immutable checked facts keyed by dataset version and, where useful, forecast results keyed by location and coverage with explicit freshness. A miss or process restart reads the authoritative source. Never use a stale cache as authority for permissions, membership, spending caps, idempotency, run budgets or schedule revisions. The transactional store remains authoritative for concurrent rate limits and quotas. Read the effective quota and record its use in the same admission transaction. Changing a limit affects new admissions without resetting usage for that day. A distributed cache can be introduced behind the same read boundaries if measurements justify shared cache capacity or repeated provider access; a cache failure must not bypass validation or access checks.

## 9. Architecture Decisions

| ADR                                                                                                  | Status   |
| ---------------------------------------------------------------------------------------------------- | -------- |
| [0001 — Modular Monolith with an In-Process Planning Worker](decisions/0001-modular-monolith.md)     | Accepted |
| [0002 — Stage-Controlled Agent with Model-Directed Tools](decisions/0002-agent-orchestration.md)     | Accepted |
| [0003 — Transactional Schedule Acceptance](decisions/0003-schedule-acceptance.md)                    | Accepted |
| [0004 — Versioned Planning Data and External Planning Inputs](decisions/0004-planning-evidence.md)   | Accepted |
| [0005 — Shared Agent Workflow for Web and Evaluation](decisions/0005-shared-evaluation.md)           | Accepted |
| [0006 — Agent Run Admission and Daily Quotas](decisions/0006-agent-admission.md)                     | Accepted |
| [0008 — JWT Access and Refresh Tokens with One Signing Secret](decisions/0008-jwt-access-refresh.md) | Accepted |

## 10. Quality Requirements

### 10.1 Quality Requirements Overview

- QUA-01 protects acceptance, authorization and data consistency.
- QUA-02 covers agent quality, evaluation and the time-to-Save comparison.
- QUA-03 covers deployment, recovery and operational evidence.
- QUA-04 bounds run admission, execution and cost.

### 10.2 Quality Scenarios

#### QUA-01 — Schedule integrity

- **Requirement source:** FR-04, FR-11–FR-16, FR-20, SC-01.
- **Stimulus source:** A second editor, cap owner or unauthorized reader.
- **Stimulus:** Race a Save/Update or request another member’s private draft.
- **Environment:** Active planning with shared schedule and current group constraints.
- **Artifact:** Schedule Use Cases and Application Store.
- **Response:** Reject unauthorized or stale access and writes. Revalidate on current state before accepting a retried write.
- **Response measure:** No changes from rejected writes. At most one competing write for the same revision succeeds. Zero accepted budget violations across SC-01 cases.
- **Evidence and coverage:** Proposed design in §6.5, §6.8 and FF-01. Runtime verification is planned.

#### QUA-02 — Measured agent quality

- **Requirement source:** SC-02–SC-04, NFR-01–NFR-04.
- **Stimulus source:** Evaluator or traveler.
- **Stimulus:** Run the evaluator or complete paired Agent and Manual requests.
- **Environment:** Development, held-out and owned evaluation sets, plus the paired user comparison.
- **Artifact:** Agent Workflow, CLI and planning evidence.
- **Response:** Generate and score fresh outputs and compare real runs. Use application events for the paired comparison.
- **Response measure:** At least 80% structurally correct tool calls and p90 planning latency under 60 seconds across the prescribed evaluation. Compare three runs of one version. Median per-request Agent/Manual valid-Save ratio at most 0.5 across ten requests with alternating mode order.
- **Evidence and coverage:** Proposed design in §6.12 and FF-02–FF-03. Runtime verification is planned.

#### QUA-03 — Operational recovery

- **Requirement source:** NFR-05–NFR-08.
- **Stimulus source:** Operator or runtime interruption.
- **Stimulus:** Deploy, interrupt processing, or trigger the configured alert.
- **Environment:** Production-like environment.
- **Artifact:** Backend process, Application Store and operational telemetry.
- **Response:** Identify the deployed revision and affected run. Resume eligible work from durable state or recover the release.
- **Response measure:** Verify deployed identity, recovery without duplicate acceptance, spending against its cap and alert history.
- **Evidence and coverage:** Proposed design in §7, §8.3 and FF-04. Runtime verification is planned.

#### QUA-04 — Bounded execution

- **Requirement source:** FR-09, FR-15 and approved quota.
- **Stimulus source:** Concurrent clients, model or worker interruption.
- **Stimulus:** Replay admission, issue many tool requests or resume interrupted work.
- **Environment:** Agent runs across confirmation and recovery.
- **Artifact:** Admission and Agent Coordinator.
- **Response:** Reuse an admitted attempt on replay, enforce durable counters and reject stale results.
- **Response measure:** No duplicate run or quota debit on replay. Stay within the configured daily quota, 12 tool calls, 90 seconds of active processing and two repair rounds.
- **Evidence and coverage:** Proposed design in §6.1, §6.4, §8.2 and FF-02. Runtime verification is planned.

### 10.3 Fitness Functions

| ID    | Guards | Execution State | Check                     |
| ----- | ------ | --------------- | ------------------------- |
| FF-01 | QUA-01 | Planned         | Authority and consistency |
| FF-02 | QUA-04 | Planned         | Run and evidence parity   |
| FF-03 | QUA-02 | Planned         | Measured planning quality |
| FF-04 | QUA-03 | Planned         | Deployment and monitoring |

#### FF-01 — Authority and consistency

- **Method and data:** Use deterministic tests for access, candidate gates, Save replay, cap races, invitation and promotion revision conflicts.
- **Criterion:** Reject invalid writes and preserve the accepted state. Verify authorization and validation cases in NFR-04 and journeys in SC-05.
- **Cadence, owner and failure response:** Backend owner runs on PRs and blocks regressions.
- **Last result:** Not run. This step reviewed design scenarios only.

#### FF-02 — Run and evidence parity

- **Method and data:** Compare CLI and server behavior with shared fixtures and fake adapters. Exercise valid, rejected and timed-out tool calls, quota configuration authorization, quota races and recovery.
- **Criterion:** Match workflow decisions and limits. Log actual attempts and redact sensitive values. Exercise required forecast and holiday outages.
- **Cadence, owner and failure response:** Planning and evaluation owners run on PRs and block divergence.
- **Last result:** Not run. This step reviewed design scenarios only.

#### FF-03 — Measured planning quality

- **Method and data:** Use the published scorer on fresh CLI outputs from real-model runs. Measure both planning modes with web events separately.
- **Criterion:** Use the SC-01–SC-04 criteria, with the required development and project-owned checks on protected main and full evaluation at release.
- **Cadence, owner and failure response:** Evaluation owner blocks required gates on regression and investigates failed cases.
- **Last result:** Not run. This step reviewed design scenarios only.

#### FF-04 — Deployment and monitoring

- **Method and data:** Exercise release identity, resume after interruption, compatible rollback or forward recovery, spend monitoring and alert delivery.
- **Criterion:** Verify HTTPS, working roles and recovery. Verify the confirmed SLO against qualifying samples and retain alert delivery history.
- **Cadence, owner and failure response:** Operations owner runs before exposure and after material runtime changes and resolves failed checks.
- **Last result:** Not run. This step reviewed design scenarios only.

### 10.4 Requirements Traceability

| Product Coverage                        | Design and Verification          |
| --------------------------------------- | -------------------------------- |
| FR-01, FR-20–FR-22, UJ-09–UJ-10, CON-06 | §6.7 and §8.1, FF-01, FF-04.     |
| FR-02–FR-04, UJ-01–UJ-02, CON-05        | §6.8 and §8.4, FF-01.            |
| FR-05–FR-16, UJ-03–UJ-05, CON-01–CON-04 | §6.1–§6.6 and §8.2, FF-01–FF-03. |
| FR-17, UJ-06                            | §6.9, FF-01.                     |
| FR-18, UJ-07                            | §6.10, FF-01.                    |
| FR-19, UJ-08                            | §6.11, FF-01.                    |
| NFR-01–NFR-04, SC-01–SC-05              | §6.12, §7 and §10, FF-01–FF-03.  |
| NFR-05–NFR-08                           | §7 and §8, FF-02, FF-04.         |

## 11. Risks and Technical Debt

| Risk                                                                     | Mitigation and Revisit Signal                                                                                                                                                                                 |
| ------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| A model may exhaust its run allowance before it produces a usable draft. | Inspect stage timings and actual tool counts, tighten context, batch bounded evidence, and compare models. Use run evidence to refine stage context and tool contracts before re-evaluating measured quality. |
| Provider timeout can leave ambiguous external execution or spend.        | Reserve attempts, fence stale results, avoid blind replay, reconcile provider usage where available and alert on spend drift.                                                                                 |
| Missing or stale external facts reduce availability.                     | Preserve the draft, use only still-usable evidence and distinguish a weather outage from an unverified holiday schedule.                                                                                      |
| Durable work and interactive writes can contend for the same store.      | Keep transactions short, bound workers and observe contention before separating deployment or introducing a broker.                                                                                           |
| Long-lived drafts depend on older checked releases.                      | Preserve releases needed by active references and design an explicit refresh and revalidation path before retiring data.                                                                                      |

## 12. Glossary

| Term                    | Meaning                                                                                                                                                        |
| ----------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Planning Mode and Scope | Manual or Agent describes how a draft is created. Individual or Group describes participation, spending limits and sharing.                                    |
| Trip Participant        | A traveler included in a specific planning request. Group membership also controls shared access independently of participation.                               |
| Agent Run               | One persisted execution across recommendation, confirmation, generation and repair with cumulative limits.                                                     |
| Confirmation and Save   | Candidate confirmation authorizes generation. Save authorizes an attempt to publish the validated final draft.                                                 |
| Checked Dataset Release | Immutable version of the checked inputs used consistently for one planning execution and the resulting plan.                                                   |
| Checkable Draft         | Structurally usable schedule that preserves confirmed agent choices where applicable and can be evaluated by the backend. It can still fail domain validation. |
| Run Evidence            | Correlated execution and decision records for diagnostics and evaluation.                                                                                      |
