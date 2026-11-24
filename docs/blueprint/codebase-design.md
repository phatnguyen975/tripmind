# TripMind — Codebase Design

## 1. Scope and Design Forces

The baseline contains product records, the architecture blueprint, a static UI demo and artifact validation. Application source roots and application test harnesses are proposed below.

| Release or Distribution Unit | Build Ownership                                         | Consumers and Public Surface                                                             |
| ---------------------------- | ------------------------------------------------------- | ---------------------------------------------------------------------------------------- |
| Web client                   | `web/`, one Node package and Vite build                 | Browser users through routes and UI. Consumes the HTTP contract.                         |
| Backend Runtime              | `backend/`, one Go module, `cmd/server`                 | Web and HTTP clients through OpenAPI. Runs the API and bounded worker in one process.    |
| Evaluation CLI               | Same Go module, separate `cmd/eval` build and execution | Evaluators and CI through the CLI input/output interface and official scoring artifacts. |

PostgreSQL is managed infrastructure. Migrations are backend-owned release inputs executed separately from process startup. Shared verification and the contract source are repository concerns.

The main forces are independent web/backend releases, transactional ownership, parity between production and evaluation, and changes that stay close to the capability and its tests.

| Proposed Choice                                   | Alternative and Trade-off                                                                                                                                                                                                         |
| ------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| One repository with distinct build roots          | A repository per unit adds coordination for shared contracts and integration. A global JS workspace adds package management overhead while there is one web package and no shared JS production library.                          |
| One Go module for server and CLI                  | A Go module per executable adds versioning and dependency coordination to shared planning code. Revisit if the CLI needs separately maintained consumers or dependency isolation.                                                 |
| Capability modules with selective internal layers | Global handler/service/repository trees spread business changes across the repo. A uniform clean architecture template gives small modules unused layers. Planning benefits from explicit rules, workflow and adapter boundaries. |
| Local tests plus repository suites                | A fully mirrored test tree hides ownership of fast tests. Colocating all tests would put cross-unit setup under one participant and blur the boundary exercised.                                                                  |
| OpenAPI entry plus feature fragments              | One large document simplifies single-file tools but concentrates unrelated edits. Separate complete specs would split the public contract and its shared security metadata. Use a derived bundle where a tool needs one file.     |

## 2. Repository Layout

```text
tripmind/
├── .github/workflows/            # Artifact validation and application CI workflows
├── backend/                      # Go module for API, worker and evaluation CLI
├── web/                          # React SPA and component test harness
├── docs/                         # Project records and authored contracts
│   ├── blueprint/                # Approved architecture, conventions and UI demo
│   ├── contracts/                # Consumer-visible HTTP contract sources
│   └── features/                 # Product and feature records
└── tests/                        # Repository-level verification across public boundaries
```

Toolchain pins, commands and lockfiles belong to their consuming build roots, with shared CI and hooks kept at repo scope. The UI demo remains under the blueprint. Move only adopted assets into the web build with their attribution and ownership.

## 3. Code Organization Strategy

### 3.1 Web Client

Use feature-first organization below the app shell. Route screens compose feature exports and shared UI. Feature HTTP operations and query keys live together.

```text
web/
├── public/                       # Assets served at stable URLs
├── src/                          # Browser application source
│   ├── main.tsx                  # Browser entry, mounts the application
│   ├── app/                      # Application-wide composition
│   │   ├── App.tsx               # Root component assembling providers and router
│   │   ├── routes/               # Route definitions and multi-feature route screens
│   │   ├── layouts/              # Application shells and navigation layouts
│   │   ├── providers/            # Query, locale, theme and other app-wide providers
│   │   ├── config/               # Validated public runtime and routing configuration
│   │   └── locales/              # English and Vietnamese app-owned screen messages
│   ├── features/                 # Capability-owned UI and client behavior
│   │   ├── account/              # Member access, profile and business activation
│   │   ├── place/                # Discovery, saved places, check-ins and reviews
│   │   ├── group/                # Membership, invitations and spending limits
│   │   ├── planning/             # Manual and agent planning, saved and shared itineraries
│   │   ├── feedback/             # Scheduled stop reports
│   │   ├── community/            # Moments, reactions and promotional posts
│   │   ├── matching/             # Consent, matches, blocks and reports
│   │   └── admin/                # Accounts, business invitations, moderation and quotas
│   └── shared/                   # Feature-neutral browser capabilities
│       ├── api/                  # HTTP transport, errors and refresh coordination
│       │   └── generated/        # Derived contract types if generation is adopted
│       ├── ui/                   # Accessible primitives and shared feedback
│       ├── i18n/                 # Locale setup, formatting and shared messages
│       │   └── locales/          # Common vocabulary only
│       │       ├── en.json       # Common English messages
│       │       └── vi.json       # Common Vietnamese messages
│       ├── styles/               # Theme tokens, fonts and global styles
│       ├── assets/               # Bundled assets shared across features
│       ├── hooks/                # Reusable feature-neutral browser hooks
│       └── lib/                  # Cohesive feature-neutral utilities when needed
└── tests/                        # Web-owned automated test support
    ├── setup/                    # Vitest setup and shared render providers
    ├── mocks/                    # Test-only network doubles and configuration
    └── fixtures/                 # Synthetic data owned by web tests
```

**Feature Structure**

```text
features/<feature-name>/          # One capability and its client-owned behavior
├── index.ts                      # Intentional exports for routes and other consumers
├── pages/                        # Screens owned entirely by the feature
├── ui/                           # Feature-specific forms and components
├── api/                          # Endpoint calls, query keys and mutation options
├── model/                        # Client state, form schemas and view transformations
├── locales/                      # Feature-owned message namespace
│   ├── en.json                   # English feature messages
│   └── vi.json                   # Vietnamese feature messages
└── assets/                       # Feature-only assets when required
```

- Create feature directories when needed. Colocate component and unit tests with their subject; keep reusable web fixtures in `web/tests/fixtures/`.
- Place feature-only screens in `pages/` and compose multi-feature screens in `app/routes/` through feature exports.
- Each feature owns `en.json` and `vi.json`. Common vocabulary belongs in shared locales; app-owned screen copy belongs in app locales. Composed screens use the relevant namespaces. Vietnamese is the default; persist the selection and update the document language.
- Develop against the contract-backed Scalar mock. Use the same HTTP transport and contract shapes for mock and API, switching the configured base URL as endpoints become available. `web/tests/mocks/` contains test-only doubles.
- Use TanStack Query for server state and React or Zustand for client-owned state. Serialize token refresh and clear account-scoped queries on identity changes. Backend operations remain authoritative for validation and acceptance.

### 3.2 Backend Runtime and Evaluation CLI

Use one module root with executable composition at the edge. Domain-heavy packages keep pure rules close to the application that owns them. Outbound adapters implement ports defined at the point of use.

```text
backend/
├── go.mod                        # Go module and direct dependency versions
├── go.sum                        # Dependency integrity checksums
├── sqlc.yaml                     # sqlc inputs and per-owner output configuration
├── cmd/                          # Executable entry points
│   ├── server/                   # API and worker entry point
│   └── eval/                     # Evaluation CLI entry point
├── internal/                     # Private Go implementation
│   ├── bootstrap/                # Server and evaluation composition packages
│   ├── httpapi/                  # Gin routes, middleware, wire mapping and error translation
│   ├── worker/                   # Polling, bounded execution and graceful shutdown
│   ├── modules/                  # Business capabilities and their application contracts
│   │   ├── account/              # Identity, access, invitations and interests
│   │   ├── place/                # Checked releases, discovery, activity and reviews
│   │   ├── group/                # Membership, budgets and their revisions
│   │   ├── planning/             # Drafts, schedules, agent workflow and acceptance
│   │   ├── feedback/             # Stop reports and authorized provenance
│   │   ├── community/            # Posts, promotions, moderation and visibility
│   │   └── matching/             # Consent, scoring, blocking and reporting
│   ├── evaluation/               # CLI input parsing, isolated runtime and artifact writers
│   ├── adapters/                 # Concrete implementations of application ports
│   │   ├── postgres/             # Pool, transaction coordination and owner repositories
│   │   │   └── internal/         # Adapter-private sqlc output grouped by data owner
│   │   ├── gemini/               # Provider messages and structured model responses
│   │   ├── weather/              # Forecast retrieval and evidence translation
│   │   ├── holidays/             # Calendar coverage and evidence translation
│   │   ├── mail/                 # Invitation delivery adapter
│   │   └── media/                # Object storage adapter
│   ├── config/                   # Validated process configuration
│   └── telemetry/                # OpenTelemetry setup, correlation and redaction
├── db/                           # Authored SQL and generation inputs
│   ├── migrations/               # One ordered Goose history for the database
│   └── queries/                  # Authored sqlc queries grouped by owning capability
└── tests/                        # Go suites spanning packages through real seams
    ├── integration/              # Database, transactions, concurrency and composition
    ├── parity/                   # HTTP and CLI workflows with deterministic inputs
    ├── fixtures/                 # Backend-owned synthetic data for cross-package suites
    └── testsupport/              # Disposable DB and shared test setup
```

**Capability Module Structure**

```text
internal/modules/<module-name>/   # Capability application package and public operations
├── <capability>.go               # Use cases, application types and required ports
├── <capability>_test.go          # Unit tests beside the behavior under test
├── testdata/                     # Package-local synthetic fixtures when needed
├── domain/                       # Domain types and rules when a separate package is justified
│   └── <domain>_test.go          # Unit tests for domain behavior
└── internal/                     # Capability-private subpackages when justified
    └── workflow/                 # Complex orchestration using domain types and its own ports
```

- Small modules can keep domain types and rules in their root package. Extract `domain/` or private workflow packages when justified. Application and workflow depend on domain; domain does not depend on application or infrastructure. Avoid import cycles.
- Define ports beside their consumers. Adapters implement those ports; bootstrap composes them with application operations.
- `planning` owns acceptance, agent stages, quotas and run state. The worker schedules execution; the CLI uses the same workflow with supplied inputs and isolated state.
- Group authored SQL and generated queries by owner. Keep one migration history and coordinate cross-module acceptance through one transaction and version checks. Domain code does not import generated SQL.

## 4. Module Catalog

The allowed edges below describe direct static imports or intended build dependencies. Runtime calls may cross to an injected implementation. Ownership follows the named capability.

| Boundary                      | Intentional Surface                                                        | Allowed Project Dependencies                                                                                 |
| ----------------------------- | -------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------ |
| Web app                       | Bootstrap and routes                                                       | Feature public entries and shared web packages                                                               |
| Web features                  | Components and actions used by routes                                      | Own implementation and shared web packages. Compose separate features at app level.                          |
| Web shared                    | HTTP, common UI, locale and style primitives                               | Other narrowly scoped shared modules with acyclic imports                                                    |
| Account, place, group         | Authorized account, place and group facts or operations                    | Own implementation and narrowly owned platform primitives where needed                                       |
| Planning                      | Planning session, stage, execution, Save/Update and authorized projections | Own rules and ports. Required account, place, group and evidence reads go through purpose-specific ports.    |
| Feedback, Community, Matching | Reports, publication and moderation, or matching operations                | Own implementation and consumer ports for required facts, such as planning provenance or account eligibility |
| HTTP, worker and evaluation   | Gin transport, worker loop and CLI I/O                                     | Public application operations and process support. Worker and CLI do not call Gin handlers.                  |
| Adapters                      | Port implementations and transaction bindings                              | Owning application contracts, generated SQL within the adapter, and applicable SDKs                          |
| Bootstrap                     | Executable composition                                                     | Inbound interfaces, concrete adapters, config, telemetry and application services                            |

Wire cross-capability ports against owning public operations in composition. Keep module-internal types and repositories private. Matching owns its scoring policy separately from the planning agent.

## 5. Dependency Rules

| Rule  | Proposed Constraint                                                                                                                                                              | Enforcement            |
| ----- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------- |
| DR-01 | Web source imports follow the app, features and shared direction in §4. Deep cross-feature imports and cycles are disallowed.                                                    | Review                 |
| DR-02 | Go application modules do not import Gin, bootstrap, database implementations or provider SDKs. Keep the direct graph acyclic and business internals private.                    | Review and Go compiler |
| DR-03 | Cross-capability state access uses owning application operations or sanctioned projections. Only PostgreSQL adapters consume generated query types.                              | Review and EN-03       |
| DR-04 | The web and backend exchange HTTP wire data. Server and CLI share Go application code through public operations inside the module. Production code does not import test helpers. | Review, EN-04, EN-05   |

## 6. Shared Code and Contract Policy

### 6.1 HTTP contract layout

```text
docs/contracts/                   # Authored HTTP contract and contributor guidance
├── README.md                     # Ownership, fragment conventions and validation entry
├── openapi.yaml                  # Sole entry document with metadata, paths and component refs
├── paths/                        # Path Item YAML organized by API capability
│   ├── account/                  # Identity, account and invitation operations
│   ├── place/                    # Discovery and place activity operations
│   ├── group/                    # Membership and budgets
│   ├── planning/                 # Drafts, schedules and agent operations
│   ├── feedback/                 # Stop-report operations
│   ├── community/                # Publishing and moderation
│   └── matching/                 # Companion matching operations
└── components/                   # Reusable OpenAPI objects organized by kind
    ├── schemas/                  # Schema fragments grouped by owning capability
    │   ├── shared/               # Wire shapes with stable cross-capability semantics
    │   └── <capability>/         # Schema objects owned by one capability
    ├── parameters/               # Reusable request parameters
    ├── request-bodies/           # Reusable request body objects
    ├── responses/                # Reusable response objects
    ├── headers/                  # Reusable response headers
    ├── security-schemes/         # Public authentication schemes
    └── examples/                 # Reusable synthetic examples
```

- Use one file per actual URL template in `paths/<capability>/`. Its document root is the Path Item containing all applicable methods. The entry maps each URL to a local file via `$ref`. A whole Paths map is not a Path Item.
- Reference named reusable objects from `openapi.yaml` under their component kind. Organize schema files by owner and keep one object per reusable file by default. Keep a small operation-local shape inline when it has only one consumer. Give each operation a unique stable `operationId`.
- Use relative local references based on the referring YAML and keep references within the contract tree. A path fragment resolves schema and response references from its own location. Use its actual target file or a valid JSON Pointer into it. Place shared security scheme names and tag definitions in the entry document with their references where applicable. See the [OpenAPI description and URI rules](https://spec.openapis.org/oas/v3.1.1.html#openapi-description-structure).
- Keep fragment files authoritative. Validate the entry and its complete reference graph. A mock, compatibility checker or generator that needs a single input consumes a reproducible bundle built from the same revision. Generated output lives with its consumer or in build artifacts. Confirm the OpenAPI version, resolver and bundle flow in scaffold with the chosen tools.

### 6.2 Ownership and compatibility

| Policy                      | Owner and Consumers                                                                                                                         | Change Rule                                                                                                                                                                                             | Enforcement   |
| --------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------- |
| CV-01 HTTP                  | Backend owns provider behavior. Web and shared HTTP test maintainers review consumer impact.                                                | Evolve from the entry document. Review operation IDs, fields, status, authorization and compatibility with independently deployed consumers. Use an overlap for incompatible transitions.               | EN-04         |
| CV-02 Shared implementation | Planning owns rules, workflow and evidence semantics used by server, worker and CLI. Web shared owners maintain feature-neutral primitives. | Use public surfaces inside their build root. Extract only coherent code with named consumers. There is no cross-language production package.                                                            | Review, EN-05 |
| CV-03 Evaluation            | CLI adapter owns input/output mapping. Evaluators and the official scorer consume the formats defined by the evaluation specification.      | Retain actual model/tool evidence and scorer compatibility. Check shared behavior and exported records through parity fixtures. Provider/tool schemas and CLI files live with their owning Go boundary. | EN-05         |
| CV-04 Persistence           | Backend data owners maintain migrations, authored queries and derived sqlc output.                                                          | Review owner, transaction and compatibility effects across overlapping releases. Regenerate from the checked-in inputs.                                                                                 | EN-03         |

## 7. Structural Conventions and Instruction Scopes

Use idiomatic Go package names, explicit composition and narrow ports. Map transport errors at the HTTP edge and provider errors at adapters. In React, colocate feature implementation, let routes compose features, and keep generated wire types distinct from view and form models. Add reserved directories only when they have a concrete consumer.

| Instruction File           | Parent           | Responsibility and Links                                                                                                                                                                                              |
| -------------------------- | ---------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `web/AGENTS.md`            | Root `AGENTS.md` | App/feature import direction, state ownership, localization, accessibility and UI tests. [Frontend conventions](conventions/frontend.convention.md), [UI design](ui-design/README.md).                                |
| `backend/AGENTS.md`        | Root `AGENTS.md` | Module ownership, entry points, Go TDD, transactions and parity. [Backend](conventions/backend.convention.md), [data](conventions/data.convention.md) and [security](conventions/security.convention.md) conventions. |
| `docs/contracts/AGENTS.md` | Root `AGENTS.md` | OpenAPI fragments, compatibility and runtime evidence. [Interface conventions](conventions/interfaces.convention.md).                                                                                                 |
| `tests/AGENTS.md`          | Root `AGENTS.md` | Public boundaries, fixtures, credentials and execution stages. [Test strategy](test-strategy.md), [security conventions](conventions/security.convention.md).                                                         |

Finalize scoped instructions in the scaffold instructions step.

## 8. Test Layout

```text
tests/                            # Suites shared across release or contract boundaries
├── contract/                     # OpenAPI validation, compatibility and provider conformance
├── api/                          # Postman collections and public API behavior scenarios
├── e2e/                          # Playwright journeys and automated accessibility checks
│   ├── journeys/                 # User-facing scenarios across web and API
│   └── support/                  # Browser setup and helpers owned by this suite
├── evaluation/                   # Evaluation orchestration and owned scorer inputs
├── operations/                   # Isolated recovery, migration and telemetry exercises
└── fixtures/                     # Synthetic inputs shared only by repository-level suites
```

| Strategy Checks     | Location and Seam                                                                                                                                                                                                                                                                                          |
| ------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| TS-01, TS-14        | Colocated Go `*_test.go` files in capability packages, including domain subpackages. Exercise application operations and deterministic rules.                                                                                                                                                              |
| TS-02, TS-03        | `backend/tests/integration/` exercises real PostgreSQL, migrations and cross-module transactions. `tests/api/` exercises public auth and resource scenarios with Postman. Use the Go race detector for relevant Go concurrency; database race scenarios also assert persisted outcomes.                    |
| TS-04               | `backend/tests/parity/` drives HTTP and CLI inputs through the shared workflow with deterministic model and supplied evidence. Assert transitions, limits and artifacts.                                                                                                                                   |
| TS-05               | `tests/evaluation/` runs the CLI and official scorer with authorized real-model access and fresh isolated outputs. Preserve the strategy's PR, protected main and release gates.                                                                                                                           |
| TS-06, TS-08, TS-11 | `tests/e2e/` drives browsers through real web and API plus disposable PostgreSQL. Keep axe checks beside browser journeys, and store manual accessibility/comparison procedures with the suite. Local Chromium, CI Chromium/Firefox/WebKit.                                                                |
| TS-07               | Colocated React component tests with Vitest and Testing Library. Test user interaction, loading, error and recovery. Use targeted unit tests for meaningful pure transformations or state transitions. Collect V8 coverage through the web harness.                                                        |
| TS-09               | `tests/contract/` validates fragments and compatibility, then verifies representative success and rejection exchanges against the running provider. `tests/api/` covers HTTP behavior and authorization. Reuse exchanges where practical to avoid duplicate scenarios. A Scalar mock supports development. |
| TS-10               | Backend integration covers migration and recovery mechanics. `tests/operations/` covers isolated upgrade, interruption, restore and telemetry exercises.                                                                                                                                                   |
| TS-12, TS-13        | Root CI and unit-local tooling check builds, structure and quality. Each harness has discovery, deliberate assertion failure and restored-pass evidence when established or materially changed.                                                                                                            |

- During Build, use TDD for Go unit and relevant integration tests in the same behavior change. Use disposable PostgreSQL for SQL, transaction and concurrency behavior.
- Use component tests for frontend behavior and unit tests for meaningful pure logic. Runtime conformance and browser journeys use real application entry points.
- Keep fixtures within their unit or owning suite. Root fixtures serve repository suites only. Isolate identities and databases, and keep reports and secrets outside tracked sources.

## 9. Enforcement

All controls are planned. Scaffold verifies each control when its owning harness or CI step is invoked.

| ID    | Planned Check or Review                                                                                                                                          |
| ----- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| EN-03 | Verify sqlc generation consistency, ordered migrations and real database tests. Review SQL owner and transaction scope.                                          |
| EN-04 | Validate the OpenAPI graph, check a compatible baseline and run provider conformance. Review generated artifacts with consumer changes if generation is adopted. |
| EN-05 | Exercise shared workflow parity and evidence outputs. Keep real-model quality verification separate and follow approved test gates.                              |
