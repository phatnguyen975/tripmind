# TripMind — Technology Stack

## Design Basis

The Modular Monolith runs its API and bounded planning worker in one process. The evaluation CLI composes the same application services in an isolated process. Correct validation, transactional schedule acceptance, real-model evaluation, run evidence and operational monitoring are required. The initial environment targets free or free-tier services.

## Release Units and Shared Technologies

### Web Client

| Component and Responsibility    | Selected Technology                     | Version and Pin       | Driver, Rationale or ADR                                                                                              |
| ------------------------------- | --------------------------------------- | --------------------- | --------------------------------------------------------------------------------------------------------------------- |
| Language, UI and build          | TypeScript, React, Vite, Tailwind CSS   | Determine in scaffold | [ADR-0007](decisions/0007-technology-stack.md). Client-rendered single-page application.                              |
| Routing                         | React Router                            | Determine in scaffold | Handles application routes and navigation.                                                                            |
| Server state                    | TanStack Query                          | Determine in scaffold | Coordinates API reads, invalidation and polling while a planning stage is active.                                     |
| Local state                     | React, Zustand                          | Determine in scaffold | Keep server data under the query cache.                                                                               |
| Forms and validation            | React Hook Form, Zod                    | Determine in scaffold | Client feedback complements authoritative backend checks.                                                             |
| Schedule editing                | dnd-kit                                 | Determine in scaffold | Accessible drag-and-drop for manual schedule editing.                                                                 |
| Maps                            | React Leaflet, Leaflet                  | Determine in scaffold | Render maps and place markers in the browser.                                                                         |
| Map tiles                       | OpenStreetMap Tile API                  | Determine in scaffold | Supplies map tiles. Follow tile usage policy and attribution; production provider remains subject to capacity review. |
| Charts, icons and notifications | Recharts, lucide-react, react-hot-toast | Determine in scaffold | Use where product screens require them.                                                                               |
| Component accessibility         | Radix UI                                | Determine in scaffold | Accessible primitives for interactive controls.                                                                       |
| Rich text editing               | Tiptap                                  | Determine in scaffold | Open-source editor for formatted posts. Validate and sanitize content on the backend before rendering.                |

### Backend and Evaluation CLI

| Component and Responsibility | Selected Technology           | Version and Pin       | Driver, Rationale or ADR                                                                                                                                                                                        |
| ---------------------------- | ----------------------------- | --------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Runtime and HTTP             | Go, Gin                       | Determine in scaffold | [ADR-0007](decisions/0007-technology-stack.md). API and worker share one backend process and release.                                                                                                           |
| Authentication tokens        | github.com/golang-jwt/jwt/v5  | Determine in scaffold | [ADR-0008](decisions/0008-jwt-access-refresh.md). HS256 access and refresh JWTs use distinct validation profiles and one backend signing secret.                                                                |
| Password hashing             | golang.org/x/crypto/bcrypt    | Determine in scaffold | [ADR-0008](decisions/0008-jwt-access-refresh.md). Hash and verify local passwords with bcrypt in the backend.                                                                                                   |
| PostgreSQL access            | pgx, sqlc                     | Determine in scaffold | Typed queries and explicit SQL for transactional rules.                                                                                                                                                         |
| Database migrations          | Goose                         | Determine in scaffold | Versioned SQL migrations executed as a controlled release operation.                                                                                                                                            |
| Model integration            | Gemini API, Google Gen AI SDK | Determine in scaffold | Supports model-directed tools through the backend adapter. Select the model by evaluation results.                                                                                                              |
| Media                        | Cloudflare R2                 | Determine in scaffold | S3-compatible object storage with free monthly usage and no egress charge.                                                                                                                                      |
| Weather                      | Open-Meteo Forecast API       | Determine in scaffold | Provides hourly precipitation probability for the required seven-day planning horizon.                                                                                                                          |
| Holiday calendar             | Calendarific API              | Determine in scaffold | Provides Vietnam holiday dates. Verify annual coverage against official announcements before treating dates as covered.                                                                                         |
| Email                        | Resend API                    | Determine in scaffold | Sends invitations over HTTPS without SMTP.                                                                                                                                                                      |
| Evaluation                   | Go, Gemini API                | Determine in scaffold | CLI uses shared workflow, tools and rules, records actual calls and emits the two official JSONL outputs.                                                                                                       |
| Observability                | OpenTelemetry, Grafana Cloud  | Determine in scaffold | Record structured logs, traces, metrics and alert evidence with run correlation and redaction. Free telemetry retention is 14 days. Verify alert history and export behavior against the SLO before acceptance. |
| Cache and durable work       | PostgreSQL                    | Determine in scaffold | Stores durable work and authoritative shared state. In-process cache serves versioned or freshness-bounded evidence.                                                                                            |

### Developer Tooling

| Component and Responsibility  | Selected Technology                                       | Version and Pin       | Driver, Rationale or ADR                                                      |
| ----------------------------- | --------------------------------------------------------- | --------------------- | ----------------------------------------------------------------------------- |
| API contract                  | OpenAPI, Scalar CLI                                       | Determine in scaffold | Defines and validates the HTTP API contract and local mock.                   |
| API exploration               | Postman CLI                                               | Determine in scaffold | Runs repeatable API request collections locally and in CI.                    |
| Code navigation               | CodeGraph CLI                                             | Determine in scaffold | Builds a local code graph for repository exploration and impact analysis.     |
| Git hooks and secret scanning | Lefthook, Gitleaks                                        | Determine in scaffold | Runs shared local hooks and detects secrets before changes are committed.     |
| Frontend tests                | Vitest, React Testing Library, Playwright, Playwright CLI | Determine in scaffold | Covers UI units, components and browser journeys.                             |
| Integration tests             | Docker, PostgreSQL                                        | Determine in scaffold | Runs integration tests against isolated PostgreSQL.                           |
| Frontend quality              | ESLint, Prettier, TypeScript, Vite                        | Determine in scaffold | Enforces shared lint, formatting, type checking and production builds.        |
| Backend quality               | gofmt, goimports, golangci-lint, go vet, govulncheck      | Determine in scaffold | Enforces shared formatting, static analysis, vulnerability checks and builds. |

## Service Placement

| Component          | Environment                | Hosting and Provider | Version or Compatibility                     | Constraints                                                                                                                             |
| ------------------ | -------------------------- | -------------------- | -------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------- |
| Web client         | Development                | Local Vite           | Determine in scaffold                        | Connect to local backend.                                                                                                               |
| Backend and worker | Development                | Local Go process     | Determine in scaffold                        | Connect to shared cloud services using isolated development data and credentials.                                                       |
| Web client         | Production                 | Vercel               | Determine in scaffold                        | Hobby is for personal, non-commercial use.                                                                                              |
| Backend and worker | Production                 | Render               | Determine in scaffold                        | Free web service sleeps after idle, can restart, has one instance and ephemeral local storage. Recovery uses persisted work and leases. |
| PostgreSQL         | Development and Production | Neon PostgreSQL      | PostgreSQL compatibility managed by provider | Separate environments and credentials. Monitor compute and storage limits, backups and restore capability.                              |
| Media              | Development and Production | Cloudflare R2        | S3-compatible API                            | Separate buckets or isolation boundaries and credentials.                                                                               |
| Observability      | Development and Production | Grafana Cloud        | OpenTelemetry protocols                      | Separate labels and credentials. Free retention and ingestion limits apply.                                                             |
| Evaluation         | Local and CI               | Go CLI process       | Determine in scaffold                        | Isolated state and supplied evidence; real model for scored evaluation.                                                                 |

## Compatibility and Verification

- Determine compatible Go, Node.js, frontend package and CLI versions in scaffold. Record them consistently in toolchain files, manifests and lockfiles. Verify Windows and Linux support.
- Run migrations against a disposable database and verify rollback or forward recovery. Check transaction, revision, quota and lease concurrency using PostgreSQL.
- Validate the OpenAPI contract and exercise real API success and rejection paths. Mocks do not prove server compliance.
- Verify Gemini function calling, schema handling, tool-result correlation, latency, rate limits and cost with the actual evaluation requests. Provider selection does not guarantee the quality targets.
- Send only necessary participant interests, visited-place signals and planning constraints to the model. Map participants to non-identifying labels such as A and B. Exclude names, email addresses, credentials and other sensitive data from model context and logs. Gemini Free may use submitted content to improve its products.
- Verify holiday coverage against official announcements for each relevant year. Verify map attribution and tile-provider usage terms. Store media and dataset attribution with the applicable content.
- Validate Grafana ingestion, correlation, the p90 alert, alert history and the operational effect of free-tier limits. Observe Render and Neon cold starts separately from active execution and evaluation measurements.

## Decisions and Revisit Conditions

- [ADR-0001](decisions/0001-modular-monolith.md) governs the Modular Monolith and worker. Introduce a separate worker or broker only when measured needs justify it.
- [ADR-0002](decisions/0002-agent-orchestration.md) governs model-directed orchestration.
- [ADR-0003](decisions/0003-schedule-acceptance.md) and [ADR-0004](decisions/0004-planning-evidence.md) govern acceptance and data evidence.
- [ADR-0005](decisions/0005-shared-evaluation.md) governs evaluation parity.
- [ADR-0006](decisions/0006-agent-admission.md) governs quotas.
- [ADR-0007](decisions/0007-technology-stack.md) records the proposed language and framework selection.
- [ADR-0008](decisions/0008-jwt-access-refresh.md) governs access and refresh JWT validation and local password hashing.
- In-process caching avoids a separate network dependency for immutable, version-keyed facts and explicitly fresh forecasts. PostgreSQL remains authoritative for quotas, leases and shared state. Revisit Redis on Upstash if measured multi-instance cache duplication, invalidation or shared throughput warrants it.
- Reassess free service suitability before commercial use, higher traffic, longer retention or stronger availability is required. Open-Meteo free and Vercel Hobby are limited to non-commercial use.
- The OSM public tile service is best-effort and subject to usage policy. Select and verify a production tile provider before deployment. Wikimedia images require per-file license and attribution verification.
- Calendar coverage, exact model, version pins, observability alert history and tile provider require verification. Tiptap is proposed for review.
