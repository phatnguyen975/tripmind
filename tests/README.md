# TripMind Tests

Shared repository tooling is installed at the repository root. `package.json` and `package-lock.json` pin the tools; downloaded packages and browsers are ignored local artifacts.

## Requirements and setup

- Node.js 24.16+ or 26.x.
- Go version specified in `backend/go.mod` for backend-backed tests.
- Docker Compose only for PostgreSQL integration tests.

From the repository root:

```sh
npm ci
npm --prefix web ci
npm run e2e:install
```

`e2e:install` installs Playwright Test's Chromium build. `browser:install` installs the separate browser used by the AI Playwright CLI.

## Checks

| Command                    | What it checks                                                                                                     |
| -------------------------- | ------------------------------------------------------------------------------------------------------------------ |
| `npm run openapi:validate` | OpenAPI syntax and specification conformance.                                                                      |
| `npm run openapi:lint`     | OpenAPI conventions and lint rules.                                                                                |
| `npm run contract:test`    | JavaScript contract tests against the live backend; checks runtime responses against documented OpenAPI responses. |
| `npm run e2e:test`         | Starts the web dev server and tests the browser UI in Chromium.                                                    |

OpenAPI validation and lint inspect the document only. Each operation gets a code-based contract test under `tests/contract/` against the live API; add response schema assertions when that operation returns a body. Postman collections under `tests/api/` cover API scenarios separately. The local Postman collection needs no account or API key.

## Backend tests

Start the backend in one terminal:

```sh
cd backend
go run ./cmd/server
```

From a second terminal at the repository root, run `npm run contract:test` to execute all contract tests discovered under `tests/contract/`. Set `API_BASE_URL` to target another local backend URL.

Run a Postman collection by passing its file path to the local CLI:

```sh
npm exec -- postman collection run path/to/collection.json --env-var baseUrl=http://127.0.0.1:8080
```

Replace the path with the collection you want to run. Postman CLI runs one collection file per invocation.

The health endpoint checks only the HTTP process; it does not assert database readiness.

## Browser tests and AI browser use

`npm run e2e:test` starts Vite automatically, checks the page title and centered `TripMind` heading, and runs an automated accessibility scan.

Use the AI browser CLI from the repository root, for example:

```sh
npm run browser -- open http://127.0.0.1:4173
```

For other checks, use the commands documented by the owning unit, such as `npm --prefix web run test` and `go test ./...` from `backend/`.


