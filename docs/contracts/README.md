# TripMind API Contracts

OpenAPI is the consumer-facing HTTP contract. It may include operations that are planned but not implemented yet; an operation's presence here does not mean the backend currently serves it.

## Set Up

Use Node.js 24.16 or newer in the 24.x line, or Node.js 26 or newer. From this directory, install the locked tools with:

```sh
npm ci
```

## Commands

Run commands from `docs/contracts/`.

| Command                           | Purpose                                    |
| --------------------------------- | ------------------------------------------ |
| `npm run format:check`            | Check formatting.                          |
| `npm run format`                  | Format editable contract files.            |
| `npm run openapi:validate`        | Validate OpenAPI and its references.       |
| `npm run openapi:lint`            | Lint the OpenAPI description.              |
| `npm run openapi:serve`           | Preview the API reference.                 |
| `npm run openapi:mock`            | Start a mock API for consumer work.        |
| `npm run --silent openapi:bundle` | Write the bundled description to stdout.   |
| `npm run contract:test`           | Check live HTTP responses against OpenAPI. |

## Find and Change a Contract

Start at [`openapi.yaml`](openapi.yaml). It points to one path-item file per HTTP path under `paths/<capability>/`; keep all methods for a path together. Use tags to find operations by capability. Reuse components when definitions are shared; keep one-operation definitions with their path when that is clearer.

Group contract tests and Postman scenarios under `tests/contract/<capability>/` and `tests/api/<capability>/`. Use `system/` for process-level operations such as health. Contract tests check documented responses; API scenarios check outcomes across requests. Run both against isolated inputs and an isolated backend.

For feature context, use the [feature catalog](../features/catalog.agenix.json) and its linked `api-contract.md`, when present. Review compatibility before changing an operation, following the [HTTP Interface Conventions](../blueprint/conventions/interfaces.convention.md).

The Agent Mode operations are registered under `/planning-sessions/{sessionId}/agent-runs` with JSON resource reads and a `text/event-stream` progress read. See the [FEAT-006 interface notes](../features/FEAT-006/api-contract.md) for internal model and tool schema entry points.

Daily Agent Mode limits are managed under `/admin/agent-usage-limits`, and a session's remaining allowance is read at `/planning-sessions/{sessionId}/agent-allowance`. See the [FEAT-008 interface notes](../features/FEAT-008/api-contract.md).

For shared itinerary editing, read and update the [saved schedule](paths/planning/schedule.yaml) and review a proposed itinerary with the [shared edit evaluation](paths/planning/shared-schedule-evaluation.yaml). The [FEAT-014 specification](../features/FEAT-014/spec.md) owns the behavior and acceptance scenarios.

For scheduled stop reports, travelers submit and list schedule-scoped reports under [schedule stop reports](paths/stop-feedback/schedule-stop-reports.yaml) and list their own accessible reports under [my stop reports](paths/stop-feedback/stop-reports.yaml). Administrators list all reports under [admin stop reports](paths/stop-feedback/admin-stop-reports.yaml) and inspect linked sanitized agent run evidence at [admin stop report detail](paths/stop-feedback/admin-stop-report.yaml). See the [FEAT-011 interface notes](../features/FEAT-011/api-contract.md) and [FEAT-011 specification](../features/FEAT-011/spec.md).

For opt-in companion matching, active members manage consent at [matching consent](paths/matching/consent.yaml), browse on-demand scored candidates at [matching candidates](paths/matching/candidates.yaml), manage outgoing blocks at [matching blocks](paths/matching/blocks.yaml) and [matching block](paths/matching/block.yaml), and submit reports at [matching reports](paths/matching/reports.yaml). Administrators list member reports read-only at [admin member reports](paths/matching/admin-member-reports.yaml). See the [FEAT-015 interface notes](../features/FEAT-015/api-contract.md) and [FEAT-015 specification](../features/FEAT-015/spec.md).

For production planner operations, process-level liveness stays at [health](paths/system/health.yaml) and the deployed backend build revision is read at [version](paths/system/version.yaml). See the [FEAT-013 interface notes](../features/FEAT-013/api-contract.md) and [FEAT-013 specification](../features/FEAT-013/spec.md).

## Run Against the Backend

Contract tests use `API_BASE_URL`, or the server URL in OpenAPI if unset. Start an isolated backend using the [backend guide](../../apps/backend/README.md), then run:

```sh
npm run contract:test
```

To run one Postman scenario, replace `<capability>` and `<scenario>` with its file path:

```sh
npm exec --no -- postman collection run "tests/api/<capability>/<scenario>.postman_collection.json" --env-var baseUrl=http://127.0.0.1:8080
```

The CI-equivalent live-contract harness also starts disposable PostgreSQL 18, applies migrations, prepares synthetic data, and runs the backend over loopback. It requires Docker with Linux containers and installed npm dependencies. From this directory, run:

```sh
go -C ../../apps/backend test -tags integration,livecontract -count=1 -v ./tests/integration/... -run '^TestLiveContracts$'
```

The Agent Planning scenario needs Agent Mode and a model it can script, so it runs against the journey harness API instead. It requires Docker with Linux containers, Go and installed npm dependencies. From this directory, run:

```sh
node tests/api/planning/agent-planning.run.mjs
```

The runner starts disposable PostgreSQL 18, the backend and the harness control server, whose model is scripted, passes their loopback addresses to the Postman CLI and stops them afterwards. The backend log of the latest run stays in `journey-logs/agent-planning.log`. Extra arguments go to `postman collection run`. It sends no request to a real model provider.

The harness provides controlled email/OTP capture where a scenario needs it. Append `-args -postman` to the Go command to run the Postman scenarios against the same isolated backends: the password-session scenario, the Travel Groups scenario, which signs in synthetic members and suspends one through a test-only control server, the Manual Itineraries scenario, which sets up its group over HTTP, and the Publishing scenario, which signs in synthetic members, a business account and an administrator. Without the flag the Travel Groups, Manual Itineraries and Publishing scenarios are skipped. The flag exists only in the packages that run a scenario, so run it for one package, for example `./tests/integration/planning/`. The Itinerary Planning live-contract test controls the Open-Meteo forecast and makes no external network call. Never use shared or production services for mutating scenarios.
