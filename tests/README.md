# TripMind — Tests

Test tooling is split between the repository root, `web/`, and `backend/`. Install root and web dependencies separately.

## Setup

From the repository root:

```sh
npm ci
npm --prefix web ci
npm run e2e:install
```

- Use a Node.js version supported by both root and web `package.json` files.
- `e2e:install` installs Chromium for Playwright Test.
- `npm run browser:install` installs the browser used by the AI Playwright CLI.
- Docker Compose is only needed for backend PostgreSQL integration tests.

## Repository Checks

| Command                    | Purpose                                                              |
| -------------------------- | -------------------------------------------------------------------- |
| `npm run openapi:validate` | Validate the OpenAPI document.                                       |
| `npm run openapi:lint`     | Lint the OpenAPI document.                                           |
| `npm run contract:test`    | Run contract tests under `tests/contract/` against a live backend.   |
| `npm run e2e:test`         | Run browser tests in Chromium; Playwright starts the web dev server. |

Postman API scenarios are stored as collections in `tests/api/`. Run a selected collection from the repository root:

```sh
npm exec -- postman collection run path/to/collection.json --env-var baseUrl=http://127.0.0.1:8080
```

## Backend-backed Tests

Start the backend in one terminal:

```sh
cd backend
go run ./cmd/server
```

In another terminal, run `npm run contract:test` or the Postman command above. Set `API_BASE_URL` to target another backend URL for contract tests. The health endpoint checks the HTTP process only; it does not indicate database readiness.

## Web Unit Tests and AI Browser

Run web checks from the repository root:

```sh
npm --prefix web run test
npm --prefix web run lint
npm --prefix web run typecheck
```

For interactive AI browser use, start the web app and then run:

```sh
npm run browser -- open http://127.0.0.1:5173
```

Backend Go checks and the isolated PostgreSQL integration test are documented in `backend/README.md`.
