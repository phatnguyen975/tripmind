# TripMind — System Design

## 1. Goals and Constraints

TripMind helps travelers discover checked places in Ho Chi Minh City and create individual or shared schedules in Manual Mode or Agent Mode. This document describes the target architecture for the approved [Product Proposal](../PROPOSAL.md), [PRD](../PRD.md), [Feature Catalog](../features/catalog.agenix.json) and [Domain Model](domain-model.md).

The design assumes up to about 1,000 users in total. Size the service using measured concurrent demand and free-tier quotas.

| Driver | Architectural Requirement                                                                                                                               | Source                                         |
| ------ | ------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------- |
| FUN-01 | Share checked facts, spending calculation and schedule validation across modes. Preserve private drafts and accept shared changes without lost updates. | FR-02, FR-04–FR-05, FR-10–FR-16                |
| FUN-02 | Run a real model with two creator decisions, bounded processing, idempotent start and recoverable drafts.                                               | FR-06–FR-10, FR-14–FR-15, FR-23, CON-01–CON-03 |
| FUN-03 | Scope account access, discovery, groups, stop reports, publishing and companion matching to their business owners.                                      | FR-01–FR-04, FR-17–FR-22, CON-06               |
| QUA-01 | Preserve spending, schedule validity and privacy under invalid input, retries and concurrent changes.                                                   | SC-01, SC-05, NFR-04                           |
| QUA-02 | Reproduce evaluation inputs and measure tool quality, latency, cost and time to a valid Save.                                                           | SC-02–SC-04, NFR-01–NFR-03, NFR-06, NFR-08     |
| QUA-03 | Deliver a repeatable public HTTPS release on free tiers with recovery, protected credentials and verifiable operational evidence.                       | NFR-03, NFR-05–NFR-08                          |

The architecture requires an HTTPS backend that can run bounded background work, durable storage that supports transactions and conditional writes, and external services whose terms and limits support the workload (CON-04).

## 2. System Context

**C4 System Context — TripMind.** Rounded boxes represent people, blue represents the system under design, and gray represents external software systems. Each arrow names the interaction initiated at its source.

```mermaid
flowchart TB
    member(["Travelers and Members<br/>[Person]<br/>Discover places, plan trips and post"])
    business(["Business Users<br/>[Person]<br/>Maintain promotional posts"])
    admin(["Administrators<br/>[Person]<br/>Manage accounts and moderation"])
    ops(["Operators and Evaluators<br/>[Person]<br/>Evaluate and operate releases"])
    trip["TripMind<br/>[Software System]<br/>Individual and group travel planning"]
    model["Model Provider<br/>[External Software System]<br/>Proposes plans and companion scores"]
    weather["Weather Source<br/>[External Software System]<br/>Supplies hourly rain forecasts"]
    calendar["Holiday Source<br/>[External Software System]<br/>Supplies public-holiday dates"]
    email["Email Service<br/>[External Software System]<br/>Delivers member verification codes and business invitations"]
    maps["Base Map Tile Service<br/>[External Software System]<br/>Serves map tiles"]
    media["Media Service<br/>[External Software System]<br/>Hosts approved image assets"]
    monitor["Monitoring Service<br/>[External Software System]<br/>Checks release health and delivers alerts"]

    member -->|"Discover, plan, save and collaborate"| trip
    business -->|"Activate account and manage promotions"| trip
    admin -->|"Provision accounts and enforce product controls"| trip
    ops -->|"Publish data releases, evaluate plans and inspect evidence"| trip
    trip -->|"Request proposals and scores"| model
    trip -->|"Retrieve hourly rain forecasts"| weather
    ops -->|"Retrieve holiday dates to prepare a calendar release"| calendar
    trip -->|"Send activation emails"| email
    trip -->|"Load base map tiles"| maps
    trip -->|"Retrieve published images"| media
    trip -->|"Export logs, metrics and traces"| monitor
    monitor -->|"Probe HTTPS health"| trip
    monitor -->|"Deliver alerts and expose history"| ops

    classDef owned fill:#075985,color:#fff,stroke:#0c4a6e
    classDef external fill:#e2e8f0,color:#0f172a,stroke:#64748b
    classDef person fill:#1e3a5f,color:#fff,stroke:#172554
    class trip owned
    class model,weather,calendar,email,maps,media,monitor external
    class member,business,admin,ops person
```

Operators publish the checked dataset and the holiday calendar from separate, independently versioned JSON inputs. TripMind reads both published releases from its datastore and retrieves hourly rain forecasts as needed. The product credits OpenStreetMap, Wikimedia and Open-Meteo (CON-05).

## 3. Building Blocks

### Container View

**C4 Container View — TripMind.** The shaded boundary contains the owned containers. Rounded boxes represent people, blue boxes represent applications or the evaluation executable, the cylinder is a datastore, and gray boxes are external systems. Arrow labels give the interaction and transport or execution boundary.

```mermaid
flowchart TB
    users(["Product Users<br/>[Person]<br/>Travelers, businesses and administrators"])
    operators(["Operators and Evaluators<br/>[Person]<br/>Manage releases and measure planning quality"])
    subgraph trip["TripMind [Software System Boundary]"]
        web["Web Application<br/>[Container: Browser Application]<br/>Discovery, planning and account workflows"]
        api["Backend Application<br/>[Container: Server Application]<br/>HTTP API, rules and executor"]
        db[("Application Store<br/>[Container: Transactional Datastore]<br/>State, checked releases and work")]
        cli["Evaluation Runner<br/>[Container: Command-Line Application]<br/>Runs isolated evaluation cases"]
        importer["Planning Data Importer<br/>[Container: Command-Line Application]<br/>Validates and publishes data releases"]
    end
    model["Model Provider<br/>[External Software System]<br/>Real model inference"]
    weather["Weather Source<br/>[External Software System]<br/>Hourly rain forecasts"]
    calendar["Holiday Source<br/>[External Software System]<br/>Public-holiday dates"]
    email["Email Service<br/>[External Software System]<br/>Activation email delivery"]
    maps["Base Map Tile Service<br/>[External Software System]<br/>Serves map tiles"]
    media["Media Service<br/>[External Software System]<br/>Approved images"]
    monitor["Monitoring Service<br/>[External Software System]<br/>Health checks and alert history"]

    users -->|"Use product workflows [Browser]"| web
    web -->|"Read resources and subscribe to run progress [HTTPS]"| api
    web -->|"Load base map tiles [HTTPS]"| maps
    web -->|"Fetch public checked images [HTTPS]"| media
    api -->|"Commit state [Datastore protocol]"| db
    api -->|"Request model outputs [HTTPS]"| model
    api -->|"Fetch relevant forecasts [HTTPS]"| weather
    operators -->|"Collect holiday dates [HTTPS]"| calendar
    operators -->|"Import checked data or holiday calendar [CLI / Versioned JSON]"| importer
    importer -->|"Publish each dataset version independently [Datastore protocol]"| db
    api -->|"Send verification codes and business invitations [HTTPS]"| email
    operators -->|"Invoke cases with supplied fixtures [CLI / local files]"| cli
    cli -->|"Request scored model responses [HTTPS]"| model
    operators -->|"Inspect evidence and revision [HTTPS]"| api
    api -->|"Export logs, metrics and traces"| monitor
    monitor -->|"Probe health [HTTPS]"| api
    monitor -->|"Deliver alerts and expose history"| operators

    classDef owned fill:#075985,color:#fff,stroke:#0c4a6e
    classDef external fill:#e2e8f0,color:#0f172a,stroke:#64748b
    classDef person fill:#1e3a5f,color:#fff,stroke:#172554
    class web,api,db,cli,importer owned
    class model,weather,calendar,email,maps,media,monitor external
    class users,operators person
    style trip fill:#eff6ff,stroke:#2563eb,stroke-width:2px,stroke-dasharray:5 3,color:#172554
```

The Web Application uses HTTPS for product actions and a one-way event stream for active runs. The Backend Application runs the HTTP API and a bounded planning executor in one process.

The Evaluation Runner uses the shared planning workflow with isolated inputs and credentials. The Planning Data Importer runs as an operator command.

### Backend Component View

**C4 Component View — Backend Application.** The shaded boundary encloses components in the backend process. Light-blue boxes are components, dark-blue boxes and the cylinder are collaborating containers, and gray boxes are external systems. Edges inside the boundary are in-process dependencies, and each cross-boundary edge names its communication mechanism.

```mermaid
flowchart TB
    web["Web Application<br/>[Container: Browser Application]<br/>Submits and reloads work"]
    db[("Application Store<br/>[Container: Transactional Datastore]<br/>Persists state, durable work and evidence")]
    model["Model Provider<br/>[External Software System]<br/>Real model inference"]
    weather["Weather Source<br/>[External Software System]<br/>Hourly rain forecasts"]
    email["Email Service<br/>[External Software System]<br/>Delivers member verification codes and business invitations"]
    monitor["Monitoring Service<br/>[External Software System]<br/>Checks release health and receives telemetry"]
    subgraph api["Backend Application [Container Boundary]"]
        http["HTTP API<br/>[Component]<br/>Authenticates requests and serves resource operations"]
        access["Accounts and Access<br/>[Component]<br/>Manages account lifecycle and resolves access"]
        groups["Travel Groups<br/>[Component]<br/>Supplies membership, group budgets and personal caps"]
        workflow["Agent Workflow<br/>[Component]<br/>Owns run transitions and confirmations"]
        executor["Planning Executor<br/>[Component]<br/>Claims work and runs model and tool loops"]
        adapter["Model Adapter<br/>[Component]<br/>Translates model requests, results and usage"]
        gateway["Agent Tool Gateway<br/>[Component]<br/>Enforces tool contracts, authorization and call budgets"]
        rules["Schedule Rules<br/>[Component]<br/>Calculates spending and validates feasibility"]
        inputs["Planning Evidence<br/>[Component]<br/>Resolves checked releases, forecasts and holidays"]
        acceptance["Schedule Acceptance<br/>[Component]<br/>Validates and commits private draft saves and shared schedule updates"]
        state["Planning Persistence<br/>[Component]<br/>Coordinates atomic planning writes and evidence"]
    end

    monitor -->|"Probes health [HTTPS]"| http
    web -->|"Submits actions and subscribes to progress [HTTPS]"| http
    http -->|"Resolves access and account status"| access
    http -->|"Starts, confirms and reads own runs"| workflow
    http -->|"Edits drafts and accepts schedules"| acceptance
    workflow -->|"Checks account access"| access
    workflow -->|"Checks group membership"| groups
    workflow -->|"Admits runs and commits confirmation"| state
    executor -->|"Claims stages and records outcomes"| state
    executor -->|"Submits tool requests and runs mandatory checks"| gateway
    executor -->|"Runs a model turn"| adapter
    adapter -->|"Requests structured results [HTTPS]"| model
    gateway -->|"Obtains authorized interest signals"| access
    gateway -->|"Resolves place, travel and trip conditions"| inputs
    gateway -->|"Runs cost and validation tools"| rules
    inputs -->|"Retrieves forecasts [HTTPS]"| weather
    inputs -->|"Reads published dataset and holiday versions [Datastore protocol]"| db
    acceptance -->|"Rechecks account eligibility"| access
    acceptance -->|"Checks current group budgets and personal caps"| groups
    acceptance -->|"Obtains applicable evidence"| inputs
    acceptance -->|"Validates submitted revision"| rules
    acceptance -->|"Commits conditional Save and Update"| state
    access -->|"Requests business invitation delivery [HTTPS]"| email
    access -->|"Reads eligibility [Datastore protocol]"| db
    state -->|"Commits planning state [Datastore protocol]"| db

    api -->|"Exports logs, metrics and traces [Telemetry export]"| monitor

    classDef owned fill:#075985,color:#fff,stroke:#0c4a6e
    classDef component fill:#dbeafe,color:#172554,stroke:#3b82f6
    classDef external fill:#e2e8f0,color:#0f172a,stroke:#64748b
    class web,db owned
    class model,weather,email,monitor external
    class http,access,groups,workflow,executor,adapter,gateway,rules,inputs,acceptance,state component
    style api fill:#eff6ff,stroke:#2563eb,stroke-width:2px,stroke-dasharray:5 3,color:#172554
```

The diagram shows the planning execution and acceptance path. Place Discovery and Activity owns checked place and travel facts used by Planning Evidence. Companion Matching uses the Model Adapter for scoring.

| Owner                                               | Responsibilities and Interfaces                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 | Features                       | Requirements                                    |
| --------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------ | ----------------------------------------------- |
| Accounts and Access                                 | Supports sign-in, private interest profiles, member, business and administrator roles, and one-time administrator setup. Administrators invite business accounts by email using expiring, single-use links that let recipients set their passwords. Administrators can find, inspect, suspend and reactivate member and business accounts, and suspension blocks new and existing access while retaining account data.                                                                                          | FEAT-001, FEAT-009, FEAT-010   | FR-01, FR-20–FR-22, CON-06                      |
| Place Discovery and Activity                        | Publishes a shared, attributed dataset of 150 checked places, priced options and motorbike travel times. Filters by type, district, price level and opening time, including breaks, and shows descriptions, approved photos or a default image, map locations and available prices. Supports want-to-go lists, check-ins, a visited map and post-check-in star ratings, and supplies authorized visit history to planning.                                                                                      | FEAT-002, FEAT-005             | FR-02, FR-03, FR-06, FR-20, CON-05              |
| Travel Groups                                       | Manages invitation links, membership, group budgets and optional personal caps editable only by their owners. Supplies eligible participants and current limits to planning, and supports showing saved schedules as over budget when limits change.                                                                                                                                                                                                                                                            | FEAT-003                       | FR-04, FR-05, FR-12, FR-20, FR-22               |
| Itinerary Planning — Manual and Shared Editing      | Supports individual and group trip inputs, with all group members selected by default and at least one eligible participant required for group trips. Persists creator-only sessions and drafts across reloads and lets creators edit stops, times, durations and per-participant priced options in either mode. Publishes a group schedule to authorized members only after explicit, idempotent Save, and rejects conflicting shared edits without overwriting the saved revision.                            | FEAT-004, FEAT-014             | FR-05, FR-10–FR-16, FR-20, CON-02               |
| Itinerary Planning — Evidence and Acceptance        | Resolves the checked data release and independently versioned holiday calendar from the Application Store, plus applicable hourly forecasts. Both modes use the same backend calculator and validator for estimated spending per participant, each visit charge counted once, applicable budgets and caps, checked places and items, opening periods, travel gaps and outdoor rain. Revalidates every Save and shared update, preserves applicable evidence warnings and leaves saved data intact on rejection. | FEAT-004, FEAT-006, FEAT-014   | FR-04, FR-05, FR-08–FR-16, CON-02               |
| Itinerary Planning — Agent Mode                     | Uses the seven backend tools to supply authorized, non-identifying planning data and calculations to a real model, excluding promotions and treating untrusted text as data. Proposes 8–12 eligible candidates where available, with per-participant scores, checked rationales and a day frame. Requires creator confirmation before generation, preserves pins and exclusions through repairs, validates output, and enforces cumulative run limits with a warning and the best available result at a limit.  | FEAT-006                       | FR-05–FR-11, FR-14, FR-15, FR-20, CON-01–CON-04 |
| Itinerary Planning — Run Admission                  | Enforces administrator-configured daily individual and shared group allowances independently of per-run limits. Charges newly admitted runs once, preserves the charge on retries and resumption, and reports the local reset time when an allowance is exhausted.                                                                                                                                                                                                                                              | FEAT-008                       | FR-15, FR-20, FR-23                             |
| Stop Feedback                                       | Lets authorized travelers report and list scheduled-stop problems involving closure, price, distance or poor fit. Links reports on agent schedules to protected run evidence covering tool calls, repairs and blocked violations.                                                                                                                                                                                                                                                                               | FEAT-011                       | FR-17, FR-20, NFR-06                            |
| Community Publishing                                | Lets members publish moment posts directly and users like and comment. Businesses create, edit or withdraw their own promotions, and only the current administrator-approved version is visible. Administrators can approve, reject or remove promotions while retaining moderation history, and promotional content stays outside planning and recommendations.                                                                                                                                                | FEAT-012, FEAT-016             | FR-18, FR-20, CON-03                            |
| Companion Matching                                  | Provides AI match scores only for eligible members who have both opted in. Enforces blocks before scoring or returning a match and supports member reports.                                                                                                                                                                                                                                                                                                                                                     | FEAT-015                       | FR-19, FR-20                                    |
| HTTP API and Domain Owners                          | Enforce authentication, current role permissions and resource access, including private profiles, drafts and group plans. Define request and response fields, state changes, HTTP statuses, pagination, invalid-filter errors and RFC 9457 Problem Details.                                                                                                                                                                                                                                                     | Shared across product features | FR-20                                           |
| Evaluation and Operations — Verification            | Runs the shared planner with supplied data, requests and weather, exporting actual calls and plans for the unchanged published scorer. Measures validity, tool-call structure, latency and cost across repeated runs, and compares time to valid Save between modes using application events. Gates merges and releases with real-model evaluation and automated regression checks, including network-free tests with a fake model.                                                                             | FEAT-007, FEAT-013             | NFR-01–NFR-04, NFR-06, NFR-08, SC-01–SC-05      |
| Evaluation and Operations — Delivery and Monitoring | Operates public HTTPS with working roles, a visible revision and repeatable deployment and rollback. Correlates logs and traces by run ID and tracks planning throughput, latency, tool validity, repairs, violations, limit exits, model failures, quota events and spending. Protects credentials, caps provider spending and monitors a measurable SLO with alerts and verifiable delivery history.                                                                                                          | FEAT-013                       | NFR-03, NFR-05–NFR-08                           |

Modules own their writes and expose narrow operations to peers. Schedule Acceptance can coordinate a commit with account and group authority checks through those operations. Schedule Rules take explicit inputs and serve both planning modes, Agent Mode tools and the Evaluation Runner.

## 4. Agent Execution

### Orchestration and Model Boundary

Agent Workflow owns the run state and enforces transitions for Start, candidate confirmation and resumption. Planning Executor claims persisted work and runs one stage at a time, applying the workflow's transition and budget rules. The executor records progress when work changes phase and commits each stage outcome under the current work claim.

The Model Adapter translates model requests, structured outputs, tool requests, errors and usage into TripMind's internal format. It uses a common hosted API contract with an endpoint and model supplied by deployment configuration. The Agent Tool Gateway authorizes and executes tools, while Schedule Rules determine spending and validity.

Keep provider-specific continuation data inside the current stage. Each run uses the provider and model selected at admission, and the Evaluation Runner uses the same workflow and adapter boundary. The executor owns retry decisions and accounts for each provider attempt under the run deadline and spending controls.

### Admission and Recovery

The creator opens a workspace with dates, available hours, a starting point and an applicable budget. A group workspace selects all eligible members by default and requires at least one. A separate Start request supplies the session's input revision, an optional language and a retry key. The backend checks the authenticated actor and workspace and uses the workspace's trip inputs and participants for admission.

A start retry is scoped to the actor and the original request. An authorized retry with the same request returns the existing run, while reuse of the same start identity for different inputs is refused. Admission commits the run, the current-run pointer and pending proposal work atomically. When daily allowance accounting is active, the same transaction records one charge for the new run.

Administrators configure independent daily allowances, defaulting to 5 individual runs per account and 10 shared runs per group. They reset at midnight in Ho Chi Minh City, and a start rejected for an exhausted allowance returns the reset time. Retries and resumption retain any original charge, including after failure or cancellation. Pre-quota runs remain uncharged. Manual Mode remains independent.

A successful start or confirmation commits pending work before the API signals the in-process Planning Executor. The API returns a run reference and current progress. The executor also checks the durable work list on startup and periodically to recover missed signals or expired claims.

Admitted work stays pending in the Application Store until a processing slot is available. A full work list rejects new starts without binding their replay keys or consuming any daily allowance. A rejected confirmation leaves the proposal available for retry.

The executor claims a stage for a limited time. A result can be saved only while that claim is current and the stage version still matches. Confirming a proposal binds the selection to its current revision, and repeating that confirmation cannot enqueue the same generation twice.

A run releases its processing slot while it awaits candidate confirmation. Successful confirmation queues schedule generation for the same run.

Reserve budget and record model and tool attempts before dispatch, including tool attempts refused by the gateway. Bound each dispatch by the remaining processing time and record its outcome and elapsed time.

After an interruption, rebuild context from completed checkpoints while the stage and authorization still hold. For an interrupted dispatch with an unknown outcome, retain its existing charge and account conservatively for unobserved processing before considering a new, separately budgeted attempt.

Timeout and cancellation stop further dispatch. A late result cannot advance a cancelled or superseded run or replace a newer creator edit.

If useful processing cannot continue, surface a controlled failure and retain the creator's work. At a limit, show a red warning with the best draft or partial result already available. A provider call may outlive local cancellation, so its recorded attempt still counts toward capacity and spending controls.

### Stage Context and Tool Calls

Build a fresh prompt for candidate proposal, schedule generation and each repair from saved stage results, such as the confirmed selection or the latest validation outcome. Within a stage, retain the tool requests and matching responses the model needs for follow-up calls, in the order required by the provider. Between stages, pass only the confirmed choices, validated results and authorized facts needed for the new prompt.

| Stage               | Context and Carry-Forward                                                                                                                                                                                                                              |
| ------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Candidate proposal  | Trip constraints, participant references local to the run, and authorized tool results for interests, visited places, checked places and priced options. Persist candidate IDs, per-participant scores and grounded rationales, and the day frame.     |
| Schedule generation | Trip constraints, confirmed pins and removals, the day frame, and scoped tool results for eligible places, options, motorbike travel times, hourly rain and public holidays. Persist the best usable draft, its input evidence and validation outcome. |
| Repair              | Confirmed pins and removals, the latest draft or structural errors, rule violations and applicable tool results. Reuse checked facts while their version and coverage still apply.                                                                     |

A stage begins with instructions, allowed tool contracts and relevant structured state. Application facts and calculations in that state originate in validated results from the prescribed tools. Keep raw transcripts, provider reasoning and operational logs outside the checkpoints used to build future prompts.

On the first model turn, the executor supplies the relevant [tool definitions](../PRD.md#tool-capabilities) with their argument schemas. The Model Adapter receives one complete response per model turn and maps any tool requests to their names, arguments and call references. The executor validates a stage result before making it available to the browser.

The Agent Tool Gateway derives actor and group context from the authenticated admission. It checks the remaining budget, stage permission, tool name, argument schema and resource access before execution. The executor returns each permitted result or a safe rejection tied to the call reference, then asks the model to continue using those results.

The loop ends when the model produces a stage result, the remaining budget cannot support another turn, or a failure ends the stage. Keep provider-native tools outside the declared list disabled. A model request cannot publish content, query the datastore directly or bypass the gateway.

The complete checked place dataset stays behind the gateway. Model tools can read permitted data and perform calculations. Writes and sharing require an authorized application action.

The combined run allows up to 12 tool calls, 90 seconds of cumulative processing and two repair rounds. Count each model tool attempt, including rejected attempts, and each backend-invoked cost or validation tool call within the run. Reserve capacity for the mandatory checks before dispatching optional work or another repair.

Reuse applicable tool results and batch lookups where the tool contracts allow. Each draft check consumes one cost call and one validation call. Extra lookups or rejected calls can reduce the number of available repair rounds.

If the requested batch cannot fit within the remaining tool allowance, stop the stage and return the best available result with the limit warning. A follow-up model turn requires results for all requests in the preceding tool round.

The processing clock includes proposal, generation and repair work and waiting on their dependencies. It pauses while waiting for candidate confirmation or executor capacity, and usage persists across resumption. Track queue delay and end-to-end delay separately so scheduling or cold starts remain visible.

### Prompt Caching and Usage

Within a stage, keep fixed instructions and tool definitions stable and in a consistent order. Place changing trip inputs after the stable prefix and append new tool requests and results without rewriting earlier turns. Keep the history short and start each new stage from its structured checkpoint.

The Model Adapter may use provider caching when the model supports it and data handling permits it. Prefer automatic reuse of the unchanged prefix, and use explicit cache entries only for shared, non-personal instructions and tool definitions when measurement shows a benefit. A cache miss follows the same execution path and remains subject to the same limits.

Scope any provider continuation reference or run-specific cache key to the current run and phase. Favor smaller prompts over adding tokens to meet a provider's caching threshold.

Record token usage and cost by model call and stage. Where the provider reports them, distinguish total input, output, cached input reads and cache writes, using the provider's billing semantics. Treat unavailable fields as unknown and compare cost per run and latency alongside cache usage.

### Proposal, Confirmation and Generation

The model scores checked candidates from 0 to 10 against each participant's interests, with one sentence grounded in checked data per score. Return 8–12 eligible candidates and a frame by time of day when enough candidates qualify. Verify references and eligibility before accepting a selection for confirmation.

Only the creator can confirm the candidate selection, and changes to that selection require confirmation before generation. Check that each generated schedule or repair includes confirmed pins and excludes removed places. If the agent cannot meet those requirements, report the limitation and identify any incomplete result as partial.

Check the model's JSON output against its schema before sending it to the shared calculator and validator. Backend `compute_cost` and `validate_plan` results determine per-participant spending and schedule validity. Every returned draft goes through the same Save rules.

```mermaid
sequenceDiagram
    participant W as Web Application
    participant A as Backend Application
    participant D as Application Store
    participant E as Planning Executor
    participant M as Model Adapter

    W->>A: Start with input revision, optional language and retry key
    A->>A: Check creator access and workspace
    alt New start admitted
        A->>D: Commit run, current pointer and pending proposal with quota charge when enabled
        A-->>E: Signal pending work
    else Authorized retry of the same request
        A->>D: Read existing run with its original admission
    else Start rejected
        A-->>W: Return reason and reset time if allowance exhausted
    end
    opt Start admitted or existing run returned
        A-->>W: Return run reference and current status
    end

    Note over W,E: Successful new run. Open SSE while work is active.
    W->>A: Subscribe to authorized progress
    E->>D: Claim pending proposal when a slot is available
    E-->>A: Notify saved candidate search milestone
    A-->>W: Send progress over SSE
    E->>M: Run proposal tool loop
    E->>E: Check candidate references, eligibility and completeness
    E->>D: Commit proposal outcome under current claim and release slot
    E-->>A: Notify saved status
    A-->>W: Send saved status over SSE and close stream
    alt Checked proposal ready
        W->>A: Fetch checked proposal
        A-->>W: Return candidates, rationales, day frame and revision
        W->>A: Confirm pins and removals for that revision
        A->>A: Check creator access, selection and proposal revision
        Note over W,A: Rejected confirmations leave the proposal available for retry
        Note over A,E: Generation below follows successful confirmation
        A->>D: Commit confirmation and pending generation once for this run
        A-->>E: Signal committed work
        A-->>W: Return current progress
        W->>A: Subscribe to authorized progress
        E->>D: Claim generation when a slot is available
        E-->>A: Notify saved generation and validation milestones as they occur
        A-->>W: Send progress over SSE
        E->>M: Generate draft from confirmed selection and remaining budget
        E->>E: Check schema and confirmed choices, then compute cost and validate
        loop Up to two repairs while eligible and budget remains
            E->>M: Request repair with current draft or errors
            E->>E: Recheck structure, confirmed choices, cost and validity
        end
        E->>D: Commit draft, partial result or failure under current claim
        E-->>A: Notify saved terminal status
        A-->>W: Send terminal status over SSE and close stream
        W->>A: Fetch draft, partial result with warning or safe failure
    else Proposal ended without a checked selection
        W->>A: Fetch partial result with warning or safe failure
    end
```

A model turn can produce tool requests. The executor returns their results in the following turn of the same stage.

```mermaid
sequenceDiagram
    participant E as Planning Executor
    participant M as Model Adapter
    participant P as Model Provider
    participant G as Agent Tool Gateway

    loop While the stage is active and budget remains
        E->>E: Reserve dispatch budget and record model attempt
        E->>M: Send prompt, allowed tools and current stage history
        M->>P: Request model turn within remaining time
        P-->>M: Return full response or provider error
        M-->>E: Return tool requests, stage output or error with usage when available
        alt Tool requests and batch fits remaining allowance
            loop Each requested tool
                E->>E: Reserve and record tool attempt
                E->>G: Check tool name, stage permission, arguments and access
                alt Valid and authorized
                    G->>G: Execute with trusted run context
                    G-->>E: Return checked result for call reference
                else Invalid or unauthorized
                    G-->>E: Return safe rejection for call reference
                end
            end
            E->>E: Append complete tool round to stage history
        else Tool batch exceeds allowance
            break Stop at run limit
                E->>E: Keep best available result and attach limit warning
            end
        else Stage output
            break End the tool loop
                E->>E: Validate stage output before using it
            end
        else Error, interruption or cancellation
            break End this attempt
                E->>E: Record outcome and apply bounded recovery rules
            end
        end
    end
```

A creator can directly revise a private draft, including pins or removals. Changing trip inputs permits direct editing and Save after validation against the revised inputs. Asking the agent to regenerate using revised trip inputs starts a new run and requires new candidate confirmation.

## 5. Schedule Evidence and Acceptance

### Data Import and Publication

Store independently versioned releases of the checked dataset and the Vietnam public holiday calendar in the Application Store. Each calendar release records its sources and coverage. Planning records the versions used in its run and acceptance evidence.

The Planning Data Importer accepts versioned JSON for either dataset. Run it after schema initialization to publish the first versions before enabling planning, and use the same command for later releases. Each input declares its dataset and version.

Operators prepare the calendar JSON from official announcements and record the verified coverage. A holiday source can supply reference dates during preparation. Planning reads the published calendar from the Application Store.

Validate the input and its references before activation. Preserve supplied files and use reproducible interpretation of checked evidence for planning eligibility. Unresolved charges and missing approved photos may remain in a published release. Reimporting identical content under the same version returns the existing release and leaves activation unchanged. Reusing a version with different content is rejected.

Activate the validated release atomically so readers see only a complete version and an import failure leaves the active version in use.

Keep earlier releases while planning runs or accepted schedules reference them. Activate each dataset independently so a holiday update leaves the checked dataset version in use.

### Inputs and Rules

The Place Discovery and Activity module publishes immutable releases of the checked dataset. Each release includes the following data.

- **Checked Places.** Include 150 places with stable IDs, names, types, districts, descriptions, map locations, indoor or outdoor classification, price levels, listed visit prices, sources and check dates. Publish only approved image references and show a default image where no approved image is available.
- **Opening Hours.** Preserve every opening period by weekday, including breaks. Include verified place-specific holiday hours or closures when available.
- **Priced Options.** Import available menu items, tickets and activity packages with stable IDs, prices and place associations. Discovery may show listed prices that are ineligible for planning. The tool gateway supplies options whose effect on visit spending can be established.
- **Motorbike Travel Times.** Include the precomputed matrix, the identities of its locations and the durations for supported starting points and pairs of stops.

Search uses the active checked dataset. Agent runs use a consistent checked release across stages and record the holiday and forecast inputs used. Save and shared Update use the current applicable evidence and record it with the accepted revision.

Planning Evidence reads the published holiday calendar and obtains hourly forecasts on demand. It can reuse a forecast while its freshness and coverage match the trip.

- **Spending.** Use the shared backend calculator. In Manual Mode, use the established default charge, including free entry, or one checked option that covers the visit. Add checked separate charges. In Agent Mode, require explicit checked priced selections for each participant at every stop and total checked unit prices times quantities, including add-ons. Require a single checked covering selection at quantity one for a mandatory visit charge and an explicit checked zero-priced selection for free-entry-only visits. Apply the same Agent Mode rules to generated drafts, direct edits and Save. Reject unresolved or ambiguous charges, invalid quantities and results outside the public numeric contract.
- **Budgets.** Apply the individual budget or the group total and the lowest personal cap set by a trip participant. Apply that cap to every trip participant when one exists, and exclude people outside the trip from the calculation.
- **Feasibility.** Each priced option must belong to its checked place, each stop must fit within an applicable opening period, and each gap must cover the checked motorbike travel time.
- **Public holidays.** Apply verified hours or closure information for the place. Use weekly hours with a warning when a known holiday lacks verified hours or when the calendar lacks coverage for the date.
- **Rain.** Reject outdoor stops that overlap any applicable hour with rain probability above 60% within the available seven-day forecast. Warn when applicable in-horizon hours are missing, and validate dates outside that horizon using the other applicable rules.

An otherwise valid schedule can be saved with warnings. Store the warnings with the accepted revision and show them to its viewers.

### Validated Save and Shared Updates

Only the creator can retrieve or save a private draft. Save requires a valid planning session and the creator's explicit submission after reviewing the schedule and spending. Agent-generated material originates from a confirmed candidate selection; direct edits follow the same final validation rules.

An authorized group member's shared Update targets the expected saved revision and uses the same validation rules.

```mermaid
sequenceDiagram
    participant W as Web Application
    participant H as HTTP API
    participant A as Schedule Acceptance
    participant P as Planning Evidence
    participant D as Application Store

    W->>H: Submit reviewed schedule and expected revision, with Save identity for Save
    H->>A: Pass authenticated actor and submission
    A->>D: Read current access, session or schedule state, and applicable limits
    alt Access denied or invalid planning session for Save
        A-->>H: Refuse with reason
    else Authorized
        A->>D: Check Save identity when applicable
        alt Same Save identity and submission
            A-->>H: Return existing saved result
        else Conflicting Save identity or stale revision
            A-->>H: Return conflict
        else New write against current revision
            A->>P: Resolve published checked data, holiday calendar and applicable forecast
            P-->>A: Return versioned evidence and coverage
            A->>A: Recalculate spending and validate exact submission
            alt Schedule violates a rule
                A-->>H: Return violations
            else Displayed spending has changed
                A-->>H: Return revised estimate for review
            else Valid, with or without evidence warnings
                A->>D: Recheck current access, revisions, dataset versions and limits in write transaction
                alt Authorized identical Save committed concurrently
                    D-->>A: Return existing saved result
                    A-->>H: Return existing saved result
                else Preconditions still hold
                    D-->>A: Commit revision, warnings, visibility and Save replay result where applicable
                    A-->>H: Return accepted revision and warnings
                else Access, identity, revision or constraints conflict
                    D-->>A: Leave saved state intact
                    A-->>H: Refuse or require full revalidation
                end
            end
        end
    end
    H-->>W: Return outcome
```

Recheck the dataset and calendar versions, draft or saved revision, current access and applicable group constraints at commit. A concurrent change requires complete revalidation or refusal of the pending write. The accepted revision, warnings, Save replay result and group visibility take effect together.

Accept only the schedule and inputs the user reviewed. If refreshed checked prices change the displayed spending, present the new estimate before accepting the change.

Authorization precedes replay and the same Save identity with different submitted content conflicts. Rejected attempts preserve the last accepted version.

After a budget or cap change, assess the saved spending estimates against the current group budget and personal caps of the recorded participants. Show over-budget status when a limit is exceeded. Retain the saved revision and its acceptance evidence until a valid update succeeds.

## 6. Client Synchronization and Trust

### Run Progress and Shared Editing

The Web Application shows the status returned by Start or candidate confirmation, then opens one authenticated Server-Sent Events (SSE) stream for the active run. The backend publishes saved milestones such as finding candidates, building the schedule, checking the schedule and repairing the draft. These statuses come from the Planning Executor.

The executor signals the stream after saving a progress change. The backend subscribes before reading the latest status so a change during connection setup is visible. Each status carries a revision so the browser can ignore duplicates.

Recheck creator access before status and keep-alive events, and close the stream when access no longer holds. Bound concurrent streams and close stalled connections. The browser recovers the stream if status and keep-alive events stop arriving.

When a proposal is ready, the browser fetches the checked candidates and their one-sentence rationales and prompts for confirmation. When generation ends, it fetches the checked draft, partial result or safe failure reason. Close the stream while waiting for confirmation, after completion or when the creator leaves the run view.

On reload or reconnect, retrieve the latest saved status for the same run. If streaming is temporarily unavailable, use bounded status polling with backoff while work is active. Neither delivery path starts another run.

Shared schedules refresh on open and after writes. Schedule Acceptance rejects edits based on an obsolete revision, and the browser retrieves the current schedule to help the editor resolve the conflict.

### Authentication and Authorization

The backend issues short-lived signed access credentials and revocable refresh grants. For each protected request, the backend verifies the access credential locally, then reads the account's current eligibility and role. Sign-in, refresh rotation and revocation use durable authentication state.

Role-based access control determines which actions a member, business account or administrator can perform. Resource checks separately enforce ownership, group membership, creator-only draft access and operation-specific permissions. A suspended account loses protected access, including through an existing progress stream, while retaining its data.

The browser renews access through the protected refresh operation. If an access credential expires during progress delivery, renew it and reconnect to the same run. If renewal fails, return to sign-in while the creator's saved planning state remains intact.

### Access and Caching

Cache immutable client assets and approved public checked images by version. A process-local copy of immutable checked facts may be added if profiling shows value, keyed by release.

Read access decisions, budgets, drafts and saved schedules from their authoritative owners and keep protected responses out of shared caches. Reuse provider evidence only within its valid time and coverage.

- **API contracts.** Specify inputs, outputs, pagination, filter errors and RFC 9457 Problem Details (FR-20). Protect run evidence, member-only cap updates and administrator actions with their resource permissions.
- **Member activation.** Email an expiring, single-use verification code during email registration or when a sign-in provider cannot establish current control of the contact address. Limit verification attempts and resend frequency. Consume the code and activate the account in one transaction before issuing a session.
- **Privileged provisioning.** Provision initial administrator access once. Create business invitations through authorized actions and deliver them through the email provider, with expiring, single-use activation and a recipient-set password. Persist consumption and activation together and make delivery failure visible for retry.
- **Account email delivery.** Use Gmail API on Render for activation, password recovery, business invitations, and account status notifications. Authorize the sending Gmail account with the `gmail.send` scope and offline access. Keep the refresh token in backend configuration alongside the OAuth client credentials. Use Mailpit for local delivery.
- **Publishing.** Members can publish moment posts, while promotional posts require approval of the exact revision. Editing a promotion hides it pending review, and administrator removal preserves moderation history. Validate supported rich-text content before storage and render it safely.
- **Provider boundary.** Keep credentials in protected backend and CI configuration. Build model inputs from allowed fields and run-local participant references, and remove names and emails from any permitted free-text signals. Log structured execution metadata without raw prompts, response bodies or credentials.

Use provider-enforced quotas and enforce the spending cap at the provider credential or project level. Retry temporary throttling only within the remaining execution deadline and after any provider-directed wait. When provider quota or the spending cap is exhausted, stop dispatch and preserve the best available Agent Mode result with an explanation. Manual Mode remains available.

Treat user and third-party text as data, exclude promotions from Agent Mode and route tool access through the gateway regardless of model output.

### Stop Reports and Companion Matching

- **Stop reports.** Stop Feedback authorizes access to the scheduled stop before accepting or listing a report. For an agent schedule, the report retains the stop and schedule revision reference and links to the originating run. Operators can inspect authorized run evidence, while travelers see the report without privileged logs.
- **Companion matching.** Companion Matching checks both members' opt-in, account eligibility and blocks before requesting a score through the Model Adapter. The request uses only permitted matching inputs and runs under a bounded model timeout and provider-enforced limits. Recheck eligibility before returning the score so an opt-out, block or suspension during the call suppresses the result.

If a provider limit prevents scoring, return a temporary unavailable result.

## 7. Deployment and Operations

### Free-Tier Topology

Serve the browser application as versioned static assets via public HTTPS. Deploy the Backend Application as one HTTPS service with the bounded executor in the same process, and use a durable managed datastore that survives restart and redeploy. The Evaluation Runner runs in CI or locally with isolated inputs and credentials.

| Capability           | Deployment Constraints and Checks                                                                                                                                                                                                                                                                                                           |
| -------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Backend compute      | A sleeping service can delay the first request and pause pending work. Verify cold starts, background execution support, request limits and memory under representative load. Check that HTTPS streaming delivers events promptly through hosting proxies and that idle limits and concurrent streams leave capacity for ordinary requests. |
| Durable datastore    | Idle suspension, connection limits, storage quotas, backup retention and expiry can undermine recovery. Verify that application and run state survive restarts, that transactions and conditional writes hold under load, and that a restore is possible.                                                                                   |
| Real model           | Rate, token and usage caps can bottleneck production and CI, and provider terms can affect how request data is handled. Verify permitted data handling, structured output, tool support, timeouts, evaluation throughput and a spending cap the provider can enforce.                                                                       |
| Weather and holidays | Forecast freshness, coverage and request limits affect validation. Verify geographic and hourly coverage, terms and attribution, and exercise warning behavior under partial or unavailable responses.                                                                                                                                      |
| Email and media      | Sender policies, delivery quotas, storage, bandwidth and asset access vary by provider. Verify external business invitation delivery, rights and attribution for checked assets and durable retrieval of approved images.                                                                                                                   |
| Monitoring           | A sleeping backend cannot reliably monitor its own reachability. Use an independent probe and alert history from a hosting or monitoring capability, and verify its polling, log retention and alert delivery quotas.                                                                                                                       |

Verify deployment capacity against representative concurrent demand, including cold starts, restarts and provider throttling. User allowances govern access to Agent Mode, while admission and spending controls enforce shared service limits.

### Capacity, Recovery and Release

The Planning Executor reads `PLANNING_EXECUTOR_CONCURRENCY` at startup and defaults to **2 concurrent runs**. Operators apply changes by restarting the backend with the updated environment. Pending work stays in the Application Store across restarts.

Keep the pending-work bound and provider spending controls independent of the pool size. Rate-limit costly actions across a single actor's groups and apply independent safeguards to sign-in and invitation attempts. A model outage or exhausted model allowance leaves Manual Mode available.

Increase the pool size using measured concurrent demand and queue wait, p90 processing latency, backend resource and datastore headroom, and provider throttling and quota usage. Verify the higher setting under representative load before increasing capacity.

If model work is shown to degrade API responsiveness after tuning, move the executor to a separate process using the same application code and durable work protocol. The API writes work to the store, and the worker claims it and records results there. A separate broker becomes relevant only if the shared work list demonstrably cannot meet throughput, isolation or delivery needs.

Expose the deployed revision, keep state outside the service filesystem and verify that pending work can resume after restart. Build reproducible artifacts and deploy compatible data changes so a previous application release can resume safely where rollback is supported. Rehearse restore or forward recovery before deploying an incompatible change.

### Operational Evidence

Use the run ID to correlate searchable structured logs and traces. Record level, timestamp and service, model and usage or cost per model call, tool name, duration and argument validity per attempt, repair rounds and validation outcomes. Link stop reports to the originating run evidence without exposing privileged logs to travelers.

Report plans per hour, p50 and p90 processing latency, queue delays, valid tool-call rate, repairs, blocked violations, limit exits, model failures and timeouts, quota changes and rejections, and model spend versus its cap. Track model token usage and cache reads or writes where reported, plus the delay from a saved status change to display in an active browser.

Track concurrent streams, reconnects and fallback reads. Record both modes' start and Save events, edits and intermediate violations. Distinguish cold start and queue time from processing while retaining both for operational diagnosis.

The production planning SLO is p90 active Agent Mode processing below 60 seconds over a rolling 24-hour period with at least ten terminal runs that started processing. Include failed, timed-out and cancelled runs with measured processing time and report their rates separately. Alert when a qualifying window reaches 60 seconds and retain window, sample count, measured value and delivery history.

## 8. Evaluation and Architecture Checks

The Evaluation Runner accepts a data folder and a requests file in the published formats. It uses supplied checked data, forecast and calendar inputs with isolated state. It runs the same workflow, confirmation transition, tool gateway and schedule rules as the product.

Scored runs use a real model and the supplied fixtures without depending on a deployed application or live forecasts.

Export fresh `plans.jsonl` and `tool-log.jsonl` in the published formats and run the published `eval.mjs` unchanged. Record actual tool attempts, including their origin and validity, so result and usage metrics can be traced to execution.

Evaluate on development and separate held-out requests plus at least ten project-owned cases covering varied caps, closures, weather and untrusted text. Compare three runs of the same code version on the same requests for pass or fail outcomes, tool-call structure and p90 processing latency. Record the revision, input versions, model and estimated cost per plan.

Use the same ten requests for the mode comparison, alternate mode order and measure from request opening to valid Save with application events. A representative evaluation subset may run on pull requests when cost requires it.

### Verification Checks

- **FF-01 — Authority and Consistency.** In required CI, verify account and resource access, invitation expiry and replay, moderation, companion eligibility, pagination, invalid filters and stop-report access. Use fake dependencies to check schedule rules, saved warnings, private drafts, idempotent Save and competing writes. Verify that failed imports and version conflicts preserve the active release.
- **FF-02 — Run Limits and Recovery.** In required CI, exercise shared workflow parity, single-charge admission, local-day reset, confirmation, invalid tool and model output, cumulative limits, stale claims, SSE access revocation and reconnect after interruption. Check the default and environment override, two overlapping runs at the default, and release of pending work when a slot frees up. Use fake endpoints to check configuration-only model switching, tool result pairing and usage accounting.
- **FF-03 — Measured Planning Quality.** Qualify the selected model with actual tool calls and the unchanged scorer. Require zero accepted overspend, at least 80% correct tool-call structure, p90 processing below 60 seconds and a median per-request Agent-to-Manual time ratio of at most 0.5. Run the required real-model check on protected main with development and project-owned cases, and the full evaluation before release.
- **FF-04 — Delivery and Operations.** Before rollout, verify public HTTPS, deployed revision, role journeys, restoration, provider spend limits, SSE delivery and fallback reads under load. Exercise restart recovery, throttling, cold starts, compatible rollback or forward recovery and alert delivery. Monitor the planning SLO after release.

Engineering owns FF-01 through FF-03. Operations owns FF-04. A failed required check blocks its merge or release gate.

Local development and CI use the same documented commands for linting, formatting, type checking where applicable, and tests. Acceptance checks cover success, access restrictions and recovery for the applicable journeys in SC-05.

## 9. Architecture Decisions

| Decision                                                                                                      | Drivers                        |
| ------------------------------------------------------------------------------------------------------------- | ------------------------------ |
| [ADR 0001 — Modular Backend With an In-Process Planning Executor](decisions/0001-backend-worker-topology.md)  | FUN-01, FUN-02, QUA-01, QUA-03 |
| [ADR 0002 — Staged Agent Context With Scoped Tool History](decisions/0002-staged-agent-context.md)            | FUN-02, QUA-01, QUA-02         |
| [ADR 0003 — Transactional Schedule Acceptance](decisions/0003-schedule-acceptance.md)                         | FUN-01, QUA-01                 |
| [ADR 0004 — Versioned Checked Data and Time-Dependent Evidence](decisions/0004-planning-evidence.md)          | FUN-01, QUA-01, QUA-02         |
| [ADR 0005 — Shared Planning Core for Product and Evaluation](decisions/0005-shared-evaluation.md)             | FUN-02, QUA-02                 |
| [ADR 0006 — Atomic Agent Admission and Usage Accounting](decisions/0006-agent-admission.md)                   | FUN-02, QUA-03                 |
| [ADR 0007 — SSE Progress and Versioned Schedule Writes](decisions/0007-client-synchronization.md)             | FUN-01, FUN-02, QUA-03         |
| [ADR 0008 — Token Authentication and Resource Authorization](decisions/0008-token-authentication-and-rbac.md) | FUN-03, QUA-01, QUA-03         |
