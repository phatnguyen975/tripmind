# TripMind — Codebase Design

## Scope and Release Units

This document defines the target repository structure, ownership, and import boundaries. It follows the [Domain Model](domain-model.md), [System Design](system-design.md), [Technology Stack](tech-stack.md), and [Test Strategy](test-strategy.md). The layout and enforcement checks describe the scaffold target.

| Unit                | Build Root     | Boundary and Ownership                                                                                                                                      |
| ------------------- | -------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Web Application     | `apps/web`     | The web maintainer owns the React application and its Vite build. The browser consumes the backend through HTTP and server-sent events (SSE).               |
| Backend Application | `apps/backend` | The backend maintainer owns the Go server, its in-process Planning Executor, and the PostgreSQL schema and migration inputs.                                |
| Evaluation Runner   | `apps/backend` | The backend maintainer owns the separate CLI executable and its input and output adapters. The CLI uses the same Go module and planning code as the server. |

The monorepo keeps changes to the API and its consumers reviewable together. The web bundle and backend release independently, so contract changes must account for overlapping versions. The Planning Data Importer is a backend-owned operator command, and database migrations run separately from server startup.

## Repository Layout

```text
tripmind/
├── .github/workflows/           # Artifact validation and application CI workflows
├── apps/
│   ├── backend/                 # Go module, server and Evaluation Runner
│   └── web/                     # React package, Vite and browser checks
├── data/                        # Versioned releases and seed, sync and media commands
├── docs/
│   ├── blueprint/               # Architecture, conventions and static UI demo
│   ├── contracts/               # OpenAPI source and its verification tooling
│   └── features/                # Feature catalog and records
├── scripts/
│   ├── ci/                      # Shared CI tooling and tests of that tooling
│   └── holidays/                # Maintainer tooling for calendar preparation
└── tests/                       # Verification owned across release boundaries
    ├── evaluation/              # Published scoring and real-model qualification
    └── operations/              # Combined release and recovery checks
```

Each tool runs from the root of its owning application or suite. `apps/web` and `docs/contracts` own separate Node manifests, lockfiles, and commands so maintainers install only the tools their work needs. `apps/backend` owns its Go module, database tooling, and test commands.

Repository workflows may invoke those commands with explicit working directories. Shared suites declare any tooling they need at the suite boundary. Add directories when a source file, test, or configuration has a clear owner for them.

## HTTP Contract Ownership

```text
docs/contracts/
├── openapi.yaml                 # Canonical description entry
├── paths/                       # Path Item fragments grouped by capability
├── components/                  # Reusable schemas, responses and security metadata
├── tests/
│   ├── contract/                # HTTP conformance tests based on OpenAPI
│   └── api/                     # API behavior scenarios and Postman collections
├── package.json                 # Scalar, Postman and contract commands
└── package-lock.json
```

- **CV-01.** The backend maintainer owns the API behavior and OpenAPI description. The web maintainer reviews consumer impact. Changes to fields, authorization, status, or stream semantics must account for released consumers and support an overlap when compatibility requires it. [HTTP Interface Conventions](conventions/interfaces.convention.md)
- Keep one OpenAPI entry with relative references to authored fragments. Validate the complete graph, including examples and referenced components. When tooling requires a single file, produce a reproducible bundle from the same revision and treat it as derived output. [OpenAPI Description Structure](https://spec.openapis.org/oas/v3.1.2.html#openapi-description-structure)
- Use OpenAPI to design both suites. Contract tests exercise representative exchanges against the running API and compare status codes, headers, media types, and response bodies with the published description. API scenarios use those operations to check outcomes such as authorization, replay, or a state change across requests.
- Wire models belong at the Go HTTP and React API boundaries. If contract generation is adopted, place its output with each consumer and regenerate from the OpenAPI description. Keep domain models and React form models independent of generated wire types.

## Go Backend Application and Evaluation Runner

### Application Layout

The Go backend is a modular monolith. Group code by business capability and apply Clean Architecture dependency direction inside each capability. Use Go's `cmd/` for entry points and `internal/` for non-public implementation. [Organizing a Go Module](https://go.dev/doc/modules/layout)

```text
apps/backend/
├── cmd/
│   ├── server/                  # API and Planning Executor entry point
│   ├── eval/                    # Evaluation CLI entry point
│   └── dataimport/              # Planning Data Importer entry point
├── internal/
│   ├── bootstrap/               # Wire dependencies for each executable
│   ├── config/                  # Load and validate process settings
│   ├── httpapi/                 # Shared Gin router, middleware, wire primitives and error mapping
│   │   └── <capability>/        # Capability routes, wire types and HTTP tests
│   ├── executor/                # Concurrency, claims and cancellation loop
│   ├── evaluation/              # CLI input adapters and scorer output mapping
│   ├── dataimport/              # Decode and publish versioned place and calendar inputs
│   ├── modules/                 # Business capabilities and their operations
│   └── adapters/
│       ├── postgres/            # pgx stores and transaction implementations
│       │   └── internal/        # sqlc packages private to the PostgreSQL adapter
│       ├── model/               # Provider protocol used by planning and matching
│       ├── weather/             # Forecast retrieval and mapping
│       ├── identity/            # External sign-in provider integration
│       ├── mail/                # Activation and invitation delivery
│       ├── media/               # Object storage access
│       └── telemetry/           # Logging, metrics and tracing
├── db/
│   ├── migrations/              # One ordered Goose history
│   └── queries/                 # Authored SQL grouped by owning capability
├── tests/
│   ├── integration/             # Real PostgreSQL and cross-module transactions
│   └── parity/                  # Shared workflow through server and CLI adapters
├── go.mod                       # Go module and dependency requirements
├── go.sum                       # Go dependency integrity checksums
└── sqlc.yaml                    # sqlc inputs and per-owner output configuration
```

### Capability Ownership

Each capability exposes only the operations and data its callers need. Names below identify Go packages under `internal/modules/`.

| Capability     | Owned Decisions and Public Operations                                                                                                                   |
| -------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `accounts`     | Sign-in, activation, refresh, business invitations, account roles and suspension, and protected profile access.                                         |
| `places`       | Checked place facts and versioned publication, discovery, saved places, check-ins, reviews, and authorized visit history.                               |
| `groups`       | Membership, invitations, group budgets, and ownership of personal caps.                                                                                 |
| `planning`     | Planning sessions, drafts, run admission and quotas, stage progression, tool access, evidence selection, spending, validation, and schedule acceptance. |
| `stopfeedback` | Report creation and access, including the authorized link to planning provenance.                                                                       |
| `publishing`   | Moment posts and reactions, promotion submission, review, revisions, and visibility.                                                                    |
| `matching`     | Consent, eligibility, scores, blocks, and member reports.                                                                                               |

**CV-02.** The executor drives durable work through planning operations. Planning owns run transitions, calculation and validation rules, and agent tool schemas. The model adapter owns provider payloads and protocol details.

**CV-03.** The Evaluation Runner supplies isolated inputs to the same workflow. Its adapter maps actual results and tool attempts to the published formats used by the scorer. Evaluation input and output types stay at that boundary.

### HTTP Capability Structure

Keep cross-capability HTTP primitives in `internal/httpapi/`: the router, problem responses, bounded request decoding, origin checks, rate limits, and the shared authorization middleware. Put each capability's routes, wire types, request validation, response mapping, and `httptest` cases in `internal/httpapi/<capability>/`. Bootstrap composes those route packages. Shared primitives must not import capability route packages, so new capabilities add a package instead of growing the shared root.

### Capability Structure

Start with a package named for the capability. Group exported operations, consumer-owned ports, and their tests by behavior within the package. Extract a subpackage when it has a coherent responsibility and a clear import direction.

Capability grouping keeps a business change close to its rules and tests. The inward dependency rule gives complex areas such as planning a place for isolated rules and workflows while small capabilities can stay in one package.

```text
internal/modules/<capability>/
├── <operation>.go               # Application operation and its input and result
├── <operation>_test.go          # Behavior test in the owning package
├── testdata/                    # Files consumed by this package's tests
└── internal/                    # Optional, compiler-restricted private packages
    ├── domain/                  # Rules and values reused within the capability
    └── workflow/                # Multistage coordination, when needed
```

- Keep small capabilities flat. Place independent rule sets or multistage workflows in private packages when separation improves cohesion.
- The capability package calls its private packages. A private workflow may import its private domain package and declare narrow ports beside the operations it needs. Private packages stay independent of the parent package to avoid cycles.
- Bootstrap supplies concrete stores and providers. When one capability needs another's facts, composition binds a consumer-owned port to the owning capability's authorized operation or projection.
- Keep Gin types, pgx transactions, sqlc types, and provider SDK types at their respective boundaries. SQL and schema changes retain their capability owner. Use the [Go Backend Conventions](conventions/backend.convention.md) and [PostgreSQL Data Conventions](conventions/data.convention.md).

### Shared Persistence

Planning owns the acceptance and admission decisions. Its PostgreSQL adapter coordinates the required atomic writes and reads current account, group, and published data facts through scoped transaction-bound projections. Query ownership, lock scopes, and compatibility follow the [Database Design](database-design.md).

**CV-04.** Keep one migration history and generate capability-specific sqlc packages under the PostgreSQL adapter's private directory. Edit SQL and generation inputs at their source. Migrations account for overlapping backend releases.

Seed and sync commands under `data/` invoke the same Planning Data Importer. Its input adapter preserves the supplied JSON and delegates validation and activation to the owning operations. Publish approved media before activating a release that references it. [Data Import and Publication](system-design.md#data-import-and-publication)

## React Web Application

### Application Layout

Group browser behavior by feature. The app layer owns composition, each feature owns its screens and behavior, and shared code serves multiple features. Components keep transient state close to the interaction that uses it. [Thinking in React](https://react.dev/learn/thinking-in-react)

```text
apps/web/
├── public/                      # Unbundled assets that need stable URLs
├── src/
│   ├── main.tsx                 # Browser entry and startup
│   ├── app/                     # Route composition, providers and public config
│   ├── features/
│   │   ├── accounts/            # Account access, activation and profiles
│   │   ├── places/              # Discovery, details and personal activity
│   │   ├── groups/              # Membership, budgets and personal caps
│   │   ├── planning/            # Itineraries and agent planning workflows
│   │   ├── stop-feedback/       # Scheduled stop reports
│   │   ├── publishing/          # Travel posts and the promotion lifecycle
│   │   └── matching/            # Consent, matches, blocks and member reports
│   └── shared/                  # Feature-neutral browser code
├── tests/
│   ├── setup/                   # Vitest initialization
│   ├── support/                 # Reused render helpers and MSW handlers
│   └── e2e/                     # Chromium journeys, axe and E2E-owned fixtures
├── package.json
├── vite.config.ts
├── vitest.config.ts
└── playwright.config.ts
```

### App Composition

```text
src/app/
├── App.tsx                      # Root composition
├── routes/                      # Route definitions and cross-feature screens
├── layouts/                     # Application shells, headers and navigation
├── providers/                   # Query client, session bootstrap, theme and locale
├── config/                      # Validated public build settings
└── locales/                     # Shell, navigation and route-level messages
```

Route code reads URL inputs, applies navigation rules and composes exported feature screens. When a route preloads data, it calls the owning feature's query. The app owns the Query Client and startup configuration, including applying the selected theme before the first render. [React Router Routing](https://reactrouter.com/start/declarative/routing) · [Vite Environment Variables](https://vite.dev/guide/env-and-mode)

Group related routes around their navigation and layout needs. A route guard controls browser navigation, and the backend authorizes protected requests. The feature that owns the resource provides its screens, API calls, query keys, and messages.

### Shared Code and Localization

```text
src/shared/
├── api/                         # HTTP client, error decoding and renewal coordination
├── ui/                          # Radix-based controls, dialogs and feedback primitives
├── i18n/
│   ├── locale.ts                # Supported locales, default and preference handling
│   ├── format.ts                # Locale-aware date, number and currency formatting
│   └── locales/                 # Vietnamese and English messages for shared controls
├── styles/                      # Semantic tokens, theme styles and global CSS
└── assets/                      # Bundled assets with shared consumers
```

- **Transport and session.** Shared transport owns access tokens in memory, authenticated requests and refresh coordination. App providers handle session bootstrap and clear account-scoped query state on sign-out or identity change. Profile and sign-in operations belong to accounts, and run progress belongs to planning.
- **Localization.** Shared i18n defines locale selection and formatting, with Vietnamese as the default. The app registers shell messages from `app/locales/`, and each feature supplies its own namespace from `locales/`. Set the document language and provide both `vi` and `en` for visible copy and accessible names.
- **Reuse.** Promote code to `shared/` when two or more consumers need the same behavior or when it is an application-wide primitive. Place a reusable hook or type with its purpose, such as UI or transport. Add a named shared package only when it has a cohesive responsibility and identifiable consumers.

### Feature Structure

```text
src/features/<feature>/
├── index.ts                     # Small public surface for route composition
├── pages/                       # Complete feature screens that routes compose
├── ui/                          # Feature controls, panels and forms
├── api/                         # Endpoint calls, query keys and mutation options
├── model/                       # Form schemas, state transitions and view mappings
├── locales/                     # Vietnamese and English messages for the feature
└── assets/                      # Bundled assets used by this feature
```

- Start a small feature with a few files. Add folders as the responsibilities shown above appear. Group related screens or controls by workflow when a feature grows.
- Keep server state and its query keys with the owning feature. Map response types to view or form values where the UI needs a different shape. Put form and editor state next to the component that owns it. [TanStack Query Keys](https://tanstack.com/query/latest/docs/framework/react/guides/query-keys)
- Keep query and mutation hooks with their API operations and interaction hooks with their screens or controls. Place hooks that coordinate feature state in `model/`.
- Keep exports narrow and compose multiple features from `app/routes/`. Import feature-owned internals locally. Follow the [React Frontend Conventions](conventions/frontend.convention.md) for rendering, state and accessibility.
- Colocate unit and component tests with the behavior they exercise. Keep feature-specific fixtures alongside those tests. Use `tests/support/` for reused test helpers, and keep E2E fixtures and browser helpers in `tests/e2e/`.

## Dependency Rules and Enforcement

The rules below govern direct source imports. Runtime calls can reach dependencies supplied through ports. Automated enforcement and scaffold verification are planned.

| Rule  | Constraint                                                                                                                                                                                      | Check                      |
| ----- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------- |
| DR-01 | Web app code imports feature entry points and shared code. Features import their own files and shared code. Shared code stays independent of features and app composition.                      | EN-01                      |
| DR-02 | Go capability packages depend on their own private code and required stable dependencies. Inbound and outbound adapters depend on capability operations or ports, and bootstrap wires both.     | EN-02                      |
| DR-03 | Capability state is accessed through the owner or a scoped transactional projection. Generated query types stay private to PostgreSQL adapters.                                                 | EN-03                      |
| DR-04 | Web and backend share an HTTP wire contract. The server and CLI share planning through Go application operations. Production code stays independent of test support.                            | EN-01, EN-02, EN-04, EN-05 |
| DR-05 | HTTP capability packages depend on shared `httpapi` primitives and their owning capability. Shared primitives stay independent of capability route packages, and bootstrap composes the routes. | EN-02                      |

- **EN-01 — Web Boundaries.** Use ESLint import restrictions for alias and relative imports across app, feature, shared, and test-support boundaries. Review feature exports for a clear consumer and a bounded surface.
- **EN-02 — Go Boundaries.** Use the compiler to enforce nested `internal/` visibility and reject import cycles. Inspect direct imports with `go list` to catch imports between capability packages and dependencies on concrete adapters. Review how composition binds consumer ports to owning operations or projections.
- **EN-03 — Persistence.** Check sqlc regeneration, migration ordering, and real PostgreSQL outcomes. Review query ownership and lock and transaction scopes for cross-capability changes. Covers CV-04.
- **EN-04 — Contract.** Validate OpenAPI and its reference graph, review compatibility with released consumers, and separate contract artifact evidence from running API results. Covers CV-01.
- **EN-05 — Planner and Test Isolation.** Check API and CLI parity with isolated inputs, keep real-model scoring at its dedicated gate, and verify that production builds exclude test support. Covers CV-02 and CV-03.

## Test Layout

The [Test Strategy](test-strategy.md) defines triggers, required gates, and evidence. This layout assigns each check to its owning suite.

| Check                                               | Location and Owner                                                                                                                                                                                                                                                                                         |
| --------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| TS-01, TS-14 — Go Unit and Application              | Backend. Colocate `*_test.go` with the rule or operation. Prefer the external test package when the public package surface is sufficient.                                                                                                                                                                  |
| TS-02 — PostgreSQL Integration                      | Backend. Keep Testcontainers and real database cases under `apps/backend/tests/integration/<capability>/`. Share container lifecycle helpers through `apps/backend/tests/internal/`. Run database-required tests with an explicit `integration` build tag so ordinary `go test ./...` runs without Docker. |
| TS-03 — Go HTTP Contract                            | Backend. Colocate `httptest` cases in `apps/backend/internal/httpapi/<capability>/` to exercise the application router with controlled dependencies.                                                                                                                                                       |
| TS-04 — Workflow and Adapter Parity                 | Backend. Keep cross-entry parity in `apps/backend/tests/parity/`. Colocate focused provider protocol tests with the owning adapter and run them with fakes.                                                                                                                                                |
| TS-05 — Real-Model Evaluation                       | Repository. Keep orchestration and project-owned scoring inputs in `tests/evaluation/`. Invoke the built Evaluation Runner and use the unchanged scorer.                                                                                                                                                   |
| TS-06, TS-08, TS-11 — Browser and Manual Acceptance | Web. Keep Chromium E2E and axe checks in `apps/web/tests/e2e/`. Store manual accessibility and paired mode-comparison procedures with browser verification.                                                                                                                                                |
| TS-07 — React Unit and Component                    | Web. Colocate Vitest tests beside components, hooks, and pure functions under `apps/web/src/`. Use Testing Library for rendered behavior and MSW for controlled HTTP responses.                                                                                                                            |
| TS-09 — OpenAPI Verification                        | Contract. Run Scalar CLI validation and lint from `docs/contracts/`. Keep example or compatibility assertions with the contract suite when they require custom checks.                                                                                                                                     |
| TS-10 — Operations                                  | Repository. Keep cross-unit release, recovery, and telemetry procedures in `tests/operations/`. Backend integration retains database-specific assertions.                                                                                                                                                  |
| TS-12, TS-13 — Quality and Harness Readiness        | Each workspace owns its checks and runner setup. Repository orchestration runs the owning commands and verifies expected discovery and results.                                                                                                                                                            |
| TS-15 — Running API                                 | Contract. Keep OpenAPI conformance checks in `docs/contracts/tests/contract/` and Postman behavior scenarios in `docs/contracts/tests/api/`. Both target an isolated running backend.                                                                                                                      |

- Backend fixtures use package-local `testdata/`. Group integration cases by capability and share builders or database lifecycle helpers under `apps/backend/tests/internal/` only among suites that need them. Keep fakes specific to the seam they exercise. [Go Test Documentation](https://pkg.go.dev/cmd/go#hdr-Test_packages)
- Web unit and component support belongs to Vitest, and Playwright fixtures belong beside their E2E suite. Keep Vitest discovery under `src/` and Playwright discovery under `tests/e2e/`. Install Playwright Test, Playwright CLI, and axe as web development dependencies. [Playwright Configuration](https://playwright.dev/docs/test-configuration)
- Browser and Postman suites use an isolated application through documented entry points. Keep per-run configuration, browser auth state, screenshots, reports, and generated scorer output untracked. Protect evaluation credentials and held-out inputs according to the Test Strategy.
