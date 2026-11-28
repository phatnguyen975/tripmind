# TripMind — Technology Stack

## 1. Design Basis

The [System Design](system-design.md) defines a browser application, one backend process for the API and Planning Executor, a transactional store and an isolated Evaluation Runner. The technologies below support those boundaries and the free-tier deployment target. Capacity, provider terms and runtime behavior are verified before public release.

## 2. Application Dependencies

### Web Application

| Area                        | Dependencies                                        | Responsibility                                                                  |
| --------------------------- | --------------------------------------------------- | ------------------------------------------------------------------------------- |
| Runtime and build           | React, React DOM, TypeScript, Vite and Tailwind CSS | Browser application and versioned static bundle.                                |
| Navigation and server state | React Router and TanStack Query                     | Routes, API reads and invalidation on progress or schedule changes.             |
| Forms and schedule editing  | React Hook Form, Zod and dnd-kit                    | Input feedback and keyboard-accessible stop reordering.                         |
| Post editing                | Tiptap React and StarterKit                         | Rich-text editing for moment posts and promotional posts.                       |
| Accessible controls         | Radix UI                                            | Accessible primitives for interactive controls.                                 |
| Maps                        | React Leaflet and Leaflet                           | Render checked places and coordinates on maps.                                  |
| Icons and notifications     | lucide-react and react-hot-toast                    | Shared iconography and short operation acknowledgments.                         |
| Run progress                | Fetch API and eventsource-parser                    | Consume authenticated Server-Sent Events (SSE) and reconnect from saved status. |

Use React state for local interactions and TanStack Query for server data. Validate post content against the supported rich-text schema on the backend and render it safely. Keep validation errors, run progress and actions that need attention visible in context.

### Backend Application and Evaluation Runner

| Area                  | Dependencies                                                                   | Responsibility                                                                                              |
| --------------------- | ------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------- |
| Runtime and HTTP      | Go, Gin, `net/http` and `encoding/json`                                        | Serve the API and SSE, call external APIs, and run the evaluation CLI in isolation.                         |
| Database access       | PostgreSQL and pgx                                                             | Transactional reads and writes, revision checks, durable work and quota accounting.                         |
| SQL and migrations    | sqlc and Goose                                                                 | Generate typed SQL bindings and run versioned migrations.                                                   |
| Authentication        | `github.com/golang-jwt/jwt/v5`, `crypto/rand` and `golang.org/x/crypto/argon2` | Sign and validate short-lived access JWTs, generate opaque refresh tokens and hash passwords with Argon2id. |
| Structured validation | `github.com/santhosh-tekuri/jsonschema/v6`                                     | Validate tool arguments and model output against their schemas.                                             |
| Object storage        | AWS SDK for Go v2 S3 client                                                    | Manage checked image objects through the R2 S3-compatible API.                                              |
| Instrumentation       | Go structured logging and OpenTelemetry Go                                     | Correlate logs, metrics and traces by run ID.                                                               |

The backend and evaluation CLI share the Model Adapter, planning workflow and validators. The evaluation CLI uses supplied datasets and fixtures.

## 3. Authentication and Progress Delivery

Use `github.com/golang-jwt/jwt/v5` for short-lived HS256 access tokens. Use Go's cryptographic random source for opaque refresh tokens, PostgreSQL for refresh-family state and `golang.org/x/crypto/argon2` for new password hashes. See [JWT Access and Opaque Refresh Tokens](decisions/0010-jwt-access-and-refresh-rotation.md).

The browser uses authenticated fetch to consume SSE directly from the Gin backend. Retain the access credential in memory, use the authorization header on API and progress requests, and renew through a protected refresh cookie.

The production browser and API origins use sibling HTTPS subdomains of a controlled site. The API allows only configured browser origins, and the browser includes the refresh cookie on the renewal request. Require a trusted origin on cookie-authenticated actions.

SSE uses Go's HTTP response flushing through Gin. Verify progress through the deployed proxies, including account suspension, interruption and recovery from the latest saved status. Browser tests exercise reload, concurrent tabs and access expiry.

## 4. Model Integration

**Provider and client.** Gemini API is the sole configured provider. The Go Model Adapter uses the OpenAI-compatible Chat Completions endpoint with `net/http` and `encoding/json`, using one JSON response per turn (`stream: false`). An endpoint that meets the same contract can be selected through configuration. [Gemini Compatibility API](https://aistudio.google.com/docs/openai)

**Evaluation and release.** The Evaluation Runner uses the same adapter and model profile with isolated credentials and test inputs. Verify the exact model's multi-turn tool calling, structured output, cancellation, token and cache reporting where available, and cost. The evaluation and public release must meet Gemini's age and audience requirements, free-tier data terms, quotas and spending controls. [Gemini API Terms](https://aistudio.google.com/docs/terms) · [Gemini API Pricing](https://ai.google.dev/gemini-api/docs/pricing)

## 5. Hosting and External Services

| Service                    | Placement or Provider                         | Deployment Check                                                                                                                                                                                                                                                                                        |
| -------------------------- | --------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Static browser application | Cloudflare Pages                              | Verify custom-domain HTTPS, SPA routes, build quotas and rollback. [Pages Limits](https://developers.cloudflare.com/pages/platform/limits/)                                                                                                                                                             |
| API and Planning Executor  | Render deployment candidate                   | Verify cold starts, resource limits, SSE flushing, normal request capacity and work recovery. [Render Free Services](https://render.com/docs/free)                                                                                                                                                      |
| PostgreSQL                 | Neon                                          | Separate release and development credentials. Verify connection limits, wake-up behavior and the usable backup and restore window. [Neon Plans](https://neon.com/docs/introduction/plans)                                                                                                               |
| Checked images             | Cloudflare R2                                 | Use a controlled public origin for approved assets. Verify storage and request quotas and retain source and per-file license attribution. [R2 Pricing](https://developers.cloudflare.com/r2/pricing/)                                                                                                   |
| Base maps                  | OpenStreetMap standard tiles                  | Use only within the public tile service policy and verify expected interactive volume. Keep the tile endpoint configurable and retain visible attribution. [OSM Tile Policy](https://operations.osmfoundation.org/policies/tiles/)                                                                      |
| Hourly forecasts           | Open-Meteo                                    | Verify the applicable seven-day coverage, non-commercial terms, quota and attribution. [Open-Meteo Pricing](https://open-meteo.com/en/pricing)                                                                                                                                                          |
| Public holidays            | Vietnamese announcements and Calendarific API | Publish versioned calendar releases from official announcements with sources and coverage. Use Calendarific for temporary reference drafts. [Holiday Tooling](../../scripts/holidays/README.md) · [Calendarific Terms](https://calendarific.com/terms)                                                  |
| Business activation email  | Resend                                        | Verify a sender domain and real delivery to external addresses, and check the applicable send quota. [Resend Domains](https://resend.com/docs/dashboard/domains/introduction)                                                                                                                           |
| Operational evidence       | OpenTelemetry and Grafana Cloud               | Verify correlation, independent HTTPS checks, ingestion limits, alert delivery and retrievable alert history. Retain stop-report provenance in PostgreSQL across telemetry expiry. [Grafana Synthetic Monitoring](https://grafana.com/docs/grafana-cloud/observe-and-act/testing/synthetic-monitoring/) |

Keep an explicit budget for provider quotas and any domain or service costs. Release readiness depends on measured traffic, compatible terms and usable recovery. Trial or free allowances do not establish long-term capacity.

## 6. Verification Toolchain

| Scope                     | Scaffold Tools                                                                                                                  | Coverage                                                                                                                                   |
| ------------------------- | ------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------ |
| Web unit and component    | Vitest, `@vitest/coverage-v8`, jsdom, React Testing Library, `@testing-library/user-event`, `@testing-library/jest-dom` and MSW | State and UI behavior with controlled API responses.                                                                                       |
| Browser and accessibility | `@playwright/test`, Chromium, `@axe-core/playwright` and Playwright CLI                                                         | Trip editing, keyboard use, SSE recovery, session renewal and accessibility regression checks.                                             |
| Backend unit and HTTP     | Go testing, `httptest` and the race detector                                                                                    | Domain rules, provider adapter, authorization and concurrent operations with fake external services.                                       |
| PostgreSQL integration    | Testcontainers for Go PostgreSQL and Docker                                                                                     | Testcontainers manages disposable PostgreSQL for Go tests of Goose migrations, quotas, work claims, refresh rotation and competing writes. |
| HTTP contracts            | OpenAPI, Scalar CLI and Postman CLI                                                                                             | Contract validation and reproducible API requests against the running backend.                                                             |
| Real-model evaluation     | Go Evaluation Runner, official JavaScript scorer and GitHub Actions                                                             | Shared workflow, fresh JSONL evidence and required protected-main and release checks.                                                      |

## 7. Developer and CI Tools

- **Web checks.** ESLint, Prettier, TypeScript and Vite support formatting, linting, type checking and builds.
- **Backend checks.** Use gofmt, goimports, golangci-lint, go vet and govulncheck.
- **Shared checks.** Use Lefthook for local hooks, Gitleaks for secret scanning and GitHub Actions for CI.

Pin compatible Go, Node.js and dependency versions in the manifests and lockfiles.

The application and verification libraries are open-source tooling. Hosted services have separate terms and quotas, and a local Docker distribution can have its own license conditions. Use disposable test services and synthetic fixtures as the default verification environment.

## 8. Architecture Decisions

### Technology Decisions

- [ADR 0009 — Go, React and PostgreSQL for TripMind](decisions/0009-application-technology-stack.md)
- [ADR 0010 — JWT Access and Opaque Refresh Tokens](decisions/0010-jwt-access-and-refresh-rotation.md)
- [ADR 0011 — Managed Hosting and Provider Boundaries](decisions/0011-managed-service-placement.md)
- [ADR 0012 — Hosted Model API Integration](decisions/0012-hosted-model-api.md)

### System Design References

- **Backend and data.** [ADR 0001 — Backend Worker Topology](decisions/0001-backend-worker-topology.md) · [ADR 0003 — Transactional Schedule Acceptance](decisions/0003-schedule-acceptance.md) · [ADR 0004 — Planning Evidence](decisions/0004-planning-evidence.md) · [ADR 0006 — Agent Admission](decisions/0006-agent-admission.md)
- **Agent and evaluation.** [ADR 0002 — Staged Agent Context](decisions/0002-staged-agent-context.md) · [ADR 0005 — Shared Planning Core](decisions/0005-shared-evaluation.md)
- **Client progress and access.** [ADR 0007 — SSE Progress and Versioned Schedule Writes](decisions/0007-client-synchronization.md) · [ADR 0008 — Token Authentication and Resource Authorization](decisions/0008-token-authentication-and-rbac.md)
