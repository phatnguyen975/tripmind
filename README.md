# TripMind

AI-powered travel planning for individual and group trips, with personalized itineraries and budget-aware recommendations.

## Prerequisites

- Node.js 24.16.x or 26.x.
- The Go version declared in `backend/go.mod` (currently 1.27.4).
- Docker Compose v2 for the isolated PostgreSQL integration test only.

## Setup

Run from the repository root:

```sh
npm ci --audit=false
npm ci --prefix web --audit=false
```

## Run Locally

Start the web development server from the repository root:

```sh
npm --prefix web run dev -- --host 127.0.0.1 --port 4173 --strictPort
```

Start the backend in a second terminal:

```sh
cd backend
go run ./cmd/server
```

The backend currently exposes the health endpoint. It does not connect to PostgreSQL during startup.

## Verify Changes

Run web checks from the repository root:

```sh
npm --prefix web run format:check
npm --prefix web run lint
npm --prefix web run typecheck
npm --prefix web run test
npm --prefix web run build
```

Run backend checks from `backend/`:

```sh
go test ./...
go build ./cmd/server ./cmd/eval
go vet ./...
golangci-lint run ./...
govulncheck ./...
go test -count=1 -tags=integration -v ./tests/integration
```

The integration test starts and removes a unique PostgreSQL 16 container. It does not use Neon or local `.env` credentials.

Run OpenAPI and live API contract checks from the repository root:

```sh
npm run openapi:validate
npm run openapi:lint
npm run contract:test
```

The contract test requires the backend to be running. Playwright starts the configured web server for browser tests. See `tests/README.md` for local browser setup.

## Project Records

- [Product Proposal](docs/PROPOSAL.md)
- [Product Requirements](docs/PRD.md)
- [Feature Catalog](docs/features/catalog.agenix.json)
- [System Design](docs/blueprint/system-design.md)
- [Technology Stack](docs/blueprint/tech-stack.md)
- [Database Design](docs/blueprint/database-design.md)
- [Codebase Design](docs/blueprint/codebase-design.md)
- [Test Strategy](docs/blueprint/test-strategy.md)
- [API Contract Guide](docs/contracts/README.md)
- [Test Guide](tests/README.md)
- [Backend Guide](backend/README.md)
- [Verified Commands and Environment](environment.agenix.json)
