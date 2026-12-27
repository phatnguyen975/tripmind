# TripMind — Backend Application

Go HTTP API for TripMind. It owns account and session operations, exposes validated data to the web application, and composes concrete PostgreSQL and provider adapters at startup. Run commands from `apps/backend/` with the Go version in [go.mod](go.mod).

Before changing behavior or structure, read the project foundations:

- [Product Requirements](../../docs/PRD.md)
- [Domain Model](../../docs/blueprint/domain-model.md)
- [System Design](../../docs/blueprint/system-design.md)
- [Backend Conventions](../../docs/blueprint/conventions/backend.convention.md)
- [HTTP Interface Conventions](../../docs/blueprint/conventions/interfaces.convention.md)
- [PostgreSQL Data Conventions](../../docs/blueprint/conventions/data.convention.md)
- [Codebase Design](../../docs/blueprint/codebase-design.md)
- [API Contracts](../../docs/contracts/README.md)

## Run Locally

The server reads process environment variables first, then `.env` in the working directory, then application defaults. Copy [`.env.example`](.env.example) for local settings.

```sh
go mod download
go run ./cmd/server
```

`GET /health` returns `204 No Content` when the HTTP process responds. It does not check PostgreSQL, email delivery, or object storage.

Without `DATABASE_URL`, the server exposes health only. Account routes are enabled when `ACCESS_TOKEN_SIGNING_KEY` is set. Enabling them also requires `WEB_ORIGIN`, both registration keys, and email delivery settings. Travel group routes are enabled together with the account routes and need no setting of their own; their optional invitation limits are listed under Configuration and are validated when the account routes are. Registering them also starts a background cleanup that deletes ended invitation attempt windows at startup and every 15 minutes, in at most 10 batches of 100 rows, and stops with the server.

The Place Activity routes (`GET /saved-places`, `PUT /saved-places/{placeId}`, `DELETE /saved-places/{placeId}`, `POST /places/{placeId}/check-ins`, `GET /visited-places`, `PUT /places/{placeId}/my-rating` and `GET /places/{placeId}/my-activity`) are registered together with the account routes, when `DATABASE_URL` and the account settings are configured, and need no setting of their own. `R2_PUBLIC_BASE_URL` builds the image URLs in the want-to-go list responses; without it entries have a null `primaryImage`.

The Itinerary Planning route `POST /planning-sessions` starts a Manual Mode session, for the requester alone or for a group they belong to. Group membership, names and the budget come only from the group operations. Like the group and place activity routes, it is registered together with the account routes and needs no setting of its own. It reads the active checked release from PostgreSQL, and evaluating an outdoor stop makes the server call Open-Meteo (`https://api.open-meteo.com`) for the rain forecast, with a five-second request timeout and no API key. A failed forecast request is reported as a `forecastUnavailable` warning, not as an error. `POST /schedules` saves a reviewed session as a schedule under the creator's `Idempotency-Key`; it refreshes forecasts older than 60 minutes before its transaction and makes no network call inside it. `GET /schedules/{scheduleId}` returns a saved schedule from the release it was accepted with, so it keeps working while no release is active. An individual schedule is read only by its creator; a group schedule by the current eligible members of its group, whether or not they took part, with a `budgetStatus` computed on each read from the group's current budget and caps and never showing a cap or its holder. Every other reader, an unknown schedule and a malformed identifier get the same `404 schedule-not-found`. `GET /schedules` lists the saved schedules the requester can read, newest saved first, with an opaque cursor, a `limit` of 1 to 50 (default 20) and an optional `groupId` filter: their individual schedules and the group schedules of the groups Travel Groups says they currently belong to, each group entry with its current `budgetStatus`. A group the requester does not belong to gives an empty page, exactly like a group that does not exist, and the list never needs an active release. The free Open-Meteo tier is for non-commercial use; confirm the terms before a public deployment.

Moments publishing (`POST /moments`) is registered together with the account routes, when `DATABASE_URL` and the account settings are configured, and needs no setting of its own. Only active member accounts publish; business accounts and administrators receive `403`. The moment is visible at once. `Idempotency-Key` (16 to 128 letters, digits, hyphens or underscores) is scoped to the member: a retry with the same content returns `200` with the moment as it is now, and the same key with different content returns `409`. Content is a Tiptap JSON document in the supported subset, 1 to 5,000 characters, and is never changed silently: it is returned as it was accepted, though its key order and whitespace may differ.

A single post is read through `GET /posts/{postId}`, which is public and registered with the same routes. A post is visible while it is published and its author's account is active; anything else, including a malformed identifier, a withdrawn moment and a post by a suspended author, returns `404 post-not-found`, even to the author. `likeCount` and `commentCount` are computed on each read and count only likes and visible comments of active accounts, so a suspension hides content and lowers counts, and reactivation restores both, without any publishing write. `viewer` is present only for an active session of any role; a missing, invalid or expired token, or the token of a pending or suspended account, is served as signed out and never rejected. Every response carries `Cache-Control: no-store`.

The feed (`GET /posts`) is public and lists visible posts newest first by `publishedAt`, then by `postId`, in pages of `limit` 1 to 50 (default 20). `nextCursor` is opaque, names a position rather than an offset, is bound to this list and is null on the last page; follow it unchanged, though `limit` may change. A post published after the first page appears only when the feed is read again from the start, and a post that becomes hidden between pages leaves no gap. An invalid `limit`, a malformed, altered or foreign cursor, and an unknown or repeated parameter return `400 invalid-post-list-query`.

A member edits their own moment through `PUT /moments/{postId}`, naming the `revision` they are replacing. An accepted edit adds a revision without approval and keeps `publishedAt`, the feed position, the likes and the comments; `editedAt` is the edit time. The revision is checked in the same statement that writes, so of two concurrent edits naming one revision exactly one is accepted, and the other receives `409 post-revision-stale` with `currentPost`. Checks run in the contract order, so an unknown, hidden or withdrawn moment is `404`, another member's moment is `403 not-author`, a stale revision is `409` even with invalid content, and only then do an invalid body or content return `422`. A rejected edit changes nothing.

A member withdraws their own moment through `DELETE /moments/{postId}`, which takes no body and no query: neither is read, so neither can name another author. Withdrawal sets the moment's state to `withdrawn` and clears `visible_since` in one statement, and keeps its revisions, likes and comments in storage. Afterwards every read, edit and publish replay of the moment returns `404 post-not-found`, even to its author, and it leaves the feed. A withdrawal cannot be undone. Checks run in the contract order: access (`401`, then `403 access-denied`), a moment the requester already withdrew (`204` again, with no change), the moment (`404 post-not-found` for an unknown, malformed, hidden or other member's withdrawn moment, or one whose author is suspended), then the author (`403 not-author`). Of two concurrent withdrawals the loser finds the moment withdrawn by the same author and is answered `204`. A rejected withdrawal changes nothing.

Any active account of any role (`member`, `business`, or `admin`) likes or unlikes a visible post through `PUT /posts/{postId}/my-like` and `DELETE /posts/{postId}/my-like`. Both take a shared lock on the visible post, insert (`ON CONFLICT DO NOTHING`) or delete only the requester's row, and return `200` with `postId`, `likeCount` (counting active accounts only), and `likedByMe`.

Public place discovery (`GET /place-filter-options`, `GET /places` and `GET /places/{placeId}`) is enabled when both `R2_PUBLIC_BASE_URL` and `DATABASE_URL` are set. An invalid `R2_PUBLIC_BASE_URL` stops startup with an error that names the setting, with or without `DATABASE_URL`; when it is unset the server starts and the place routes are absent. Place routes need no account settings, ignore any `Authorization` header, and read only the active checked release. `GET /places` and `GET /places/{placeId}` build image URLs from `R2_PUBLIC_BASE_URL`, and `GET /places` orders results with the `vi-x-icu` collation, so the database must list it in `pg_collation`.

## Evaluation Runner

`tripmind-eval` runs the shared planner on a batch of published evaluation requests. It follows the [Evaluation CLI contract](../../docs/features/FEAT-007/evaluation-cli-contract.md) and needs no database. It runs every request in file order through the proposal, confirmation and generation stages of the server, confirming each complete proposal with all of its places.

Build it from `apps/backend` in a Git checkout, because the command records the revision it was built from:

```sh
go build -o bin/tripmind-eval ./cmd/eval
```

Then create `.agenix/evaluation/runs/dev-local/` and run the command from the repository root, on the [committed development inputs](../../tests/evaluation/README.md#prepare-a-development-run):

```sh
apps/backend/bin/tripmind-eval --data tests/evaluation/dev-data --requests tests/evaluation/travel-eval/dev-set/requests.jsonl --calendar data/vn-public-holidays/2026/holidays-VN-2026-r1.json --out .agenix/evaluation/runs/dev-local/out
```

| Argument            | Meaning                                                                                                                                        |
| ------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------- |
| `--data <dir>`      | Required. The shared checked dataset (`places.json`, `menu_items.json`, `travel_time_matrix.json`) and `weather.json`.                         |
| `--requests <file>` | Required. Requests in the published JSONL format.                                                                                              |
| `--calendar <file>` | Required and repeatable. A verified holiday calendar release, at most one for each year.                                                       |
| `--out <dir>`       | Required. A directory that does not exist yet, outside the data folder. Its parent must exist. One invocation reserves it and never reuses it. |
| `--help`            | Prints the usage without reading any input or setting.                                                                                         |

The model comes from `AGENT_MODEL_ENDPOINT`, `AGENT_MODEL_ID`, `AGENT_MODEL_API_KEY` and `AGENT_MODEL_PROFILE_VERSION`, read like the server settings: the process environment first, then `.env` in the working directory.

Use `--debug` to write sanitized planning diagnostics to CLI stderr. On the server, the same diagnostics are enabled by explicit `GIN_MODE=debug`. They include run and stage identifiers, provider status categories, and validation outcomes. Provider bodies, prompts, and credentials are excluded.

A completed batch leaves these files in `--out`:

| File                 | Content                                                                                                         |
| -------------------- | --------------------------------------------------------------------------------------------------------------- |
| `plans.jsonl`        | One plan for each request that has a representable checked result, in the published format.                     |
| `tool-log.jsonl`     | One row for each counted tool attempt, with the arguments as the model made them.                               |
| `run-evidence.jsonl` | Restricted. One record for each tool log row, then one for each request with its repairs, validation and usage. |
| `manifest.json`      | Written last: code revision, model identity, input and output SHA-256 values, and how each request ended.       |

Only a directory with `manifest.json` holds a complete batch. To score one, give `plans.jsonl` and `tool-log.jsonl` to the [unchanged scorer](../../tests/evaluation/README.md).

| Exit code | Meaning                                                                                                                                                                                                             |
| --------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `0`       | The usage was printed, or the batch was completed. A request of a completed batch can still be limited, short of places, failed or unrepresentable.                                                                 |
| `1`       | The batch is incomplete and has no `manifest.json`: it was cancelled, its evidence or an output could not be completed, or the provider's spending cap or quota left requests unexecuted. Retry with a new `--out`. |
| `2`       | The command line, a setting, an input, the build or the output location was rejected. No model or forecast was called.                                                                                              |

## Configuration

Configuration is loaded and validated by [`internal/config`](internal/config/). Do not read environment variables directly from handlers, modules, or adapters.

| Area                | Settings                                                                                                                             | Notes                                                                                                                                                                                                                                                                                                                                                                                                         |
| ------------------- | ------------------------------------------------------------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Server              | `PORT`, `GIN_MODE`, `WEB_ORIGIN`                                                                                                     | `PORT` defaults to `8080`; `GIN_MODE` defaults to `release`. `WEB_ORIGIN` is an exact HTTP(S) origin with no path.                                                                                                                                                                                                                                                                                            |
| Database            | `DATABASE_URL`                                                                                                                       | Required for database-backed routes and migrations.                                                                                                                                                                                                                                                                                                                                                           |
| Accounts            | `ACCESS_TOKEN_SIGNING_KEY`, `REGISTRATION_REF_SIGNING_KEY`, `ACTIVATION_CODE_DIGEST_KEY`                                             | Distinct Base64-encoded random keys of at least 32 bytes. Never commit real keys.                                                                                                                                                                                                                                                                                                                             |
| Administrator Setup | `INITIAL_ADMINISTRATORS`                                                                                                             | JSON array of `{email, displayName, password}` objects. Used only by the operator setup command; keep passwords in protected configuration.                                                                                                                                                                                                                                                                   |
| Email               | `EMAIL_PROVIDER`, `EMAIL_FROM`, `MAILPIT_SMTP_ADDR`, `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET`, `GMAIL_USER`, `GMAIL_REFRESH_TOKEN` | Use Gmail API for manual email testing and deployment, and Mailpit for automated delivery checks. See [Email delivery](#email-delivery).                                                                                                                                                                                                                                                                      |
| Group invitations   | `GROUP_INVITATION_ATTEMPT_WINDOW_MINUTES`, `GROUP_INVITATION_PREVIEW_MAX_ATTEMPTS`, `GROUP_INVITATION_JOIN_MAX_ATTEMPTS`             | Optional per-account limits on invitation previews and joins, counted in one fixed window. Defaults: 15 minutes, 30 previews and 10 joins. Whole numbers: 1 to 1440 minutes, 1 to 10,000 attempts. A set value that is empty or out of range stops startup; confirm the values on the target environment before release.                                                                                      |
| Storage             | `R2_ENDPOINT`, `R2_BUCKET`, `R2_ACCESS_KEY_ID`, `R2_SECRET_ACCESS_KEY`, `R2_PUBLIC_BASE_URL`                                         | Shared Cloudflare R2 bucket for TripMind media assets. Planning-data publication and business avatar uploads use all five; place discovery and want-to-go image URLs read `R2_PUBLIC_BASE_URL`.                                                                                                                                                                                                               |
| Telemetry           | `OTEL_EXPORTER_OTLP_ENDPOINT`, `OTEL_EXPORTER_OTLP_HEADERS`                                                                          | Optional OTLP/HTTP export of logs, traces and metrics. The endpoint is a base HTTPS URL; the server posts to `/v1/logs`, `/v1/traces` and `/v1/metrics` under it. Headers are comma-separated `key=value` pairs with percent-encoded values, required with the endpoint, and hold the export credential. Unset endpoint: nothing is exported and only JSON logs go to stdout. An invalid value stops startup. |

Set `AGENT_MODE_ENABLED=true` only for isolated development, CI, or authorized release verification. It defaults to `false`.

With Agent Mode on and a model configured through `AGENT_MODEL_ENDPOINT`, `AGENT_MODEL_ID` and `AGENT_MODEL_API_KEY`, the server runs the proposal and generation stages. Setting only some of the three stops startup. Optional `AGENT_MODEL_PRICE_INPUT_USD_PER_MTOK` and `AGENT_MODEL_PRICE_OUTPUT_USD_PER_MTOK`, set together, and `AGENT_MODEL_PRICE_CACHED_INPUT_USD_PER_MTOK` price each model call in micro-USD from the reported tokens, rounding half up; cached prompt tokens use the cached price, or the input price without one. Without prices or usable token counts the cost stays unknown. A negative or non-decimal price, a lone base price or a cached price without both base prices stops startup. Optional `AGENT_MODEL_SPEND_CAP_USD` and `AGENT_MODEL_SPEND_CAP_PERIOD` (`day` or `month`), set together, record the provider's spending cap on the model credential and export it as a gauge in micro-USD next to the spend counter. The provider enforces the cap. A partial cap, another period, or an amount that is not positive or finer than one micro-USD stops startup, with or without a model. `AGENT_PROCESSING_LIMIT` sets the maximum number of concurrent Agent runs and defaults to two. `AGENT_PENDING_LIMIT` independently bounds queued runs. With none of the three set, the server only admits runs: they stay queued under the bare `AGENT_MODEL_PROFILE_VERSION` label, and end as `profileUnavailable` once a model is configured. A confirmed run is claimed for generation, which checks the draft against the budget and personal caps recorded when the run was admitted; Save checks the current ones.

With Agent Mode on, `GET /planning-sessions/{sessionId}/agent-runs/{runId}/events` streams a run's saved progress to its creator as server-sent events, rechecking access before each one. The stage runner signals each saved change, and every stream also rereads the run every 10 seconds, sending a heartbeat when nothing changed. A process holds at most 64 streams and answers the next with `503 agent-stream-unavailable`; a write that the reader does not accept within 10 seconds disconnects it, and stopping the server ends the open streams. These bounds are constants, not settings. The signal stays within one process, so a change saved by another reaches a stream at its next reread. The `tripmind.planning.status.snapshot_reads` metric counts every snapshot read, because the web reads the snapshot on each load as well as when a stream is refused or broken; it is an upper bound on fallback reads, not a count of them.

Agent tool arguments and stage outputs are validated against a runtime copy of the [planning schemas](../../docs/contracts/components/schemas/planning/) under `internal/modules/planning/internal/toolschema/schemas/`, in the same directory layout. Edit the contract first, then copy the changed files; a drift test fails while the two differ. A changed file also changes the tool schema revision that execution profiles record.

`search_places`, `get_menu`, `get_travel_time` and `get_weather` read the checked release and holiday calendars that the run pinned, even after newer ones are active. `bootstrap.PlanningAgentEvidence` binds them. The stage that wires them also names the places whose rain it needs.

`compute_cost` and `validate_plan` give a draft and the same pinned evidence to the Schedule Rules. `bootstrap.PlanningAgentChecks` binds them, and the stage supplies the run's budget and caps. Both apply the Agent Mode rules: each checked price is multiplied by its quantity, the listed place price is never charged, and a traveler without the required selection is reported with an incomplete cost. An option that a draft names twice for one traveler at a stop is reported as `optionUnresolved`.

`internal/adapters/model` calls the hosted model through its OpenAI-compatible Chat Completions endpoint, one request per turn and without retries of its own. `bootstrap.PlanningAgentModel` builds it from `AGENT_MODEL_PROFILE_VERSION`, `AGENT_MODEL_ENDPOINT`, `AGENT_MODEL_ID`, `AGENT_MODEL_API_KEY` and the prompt revisions of both stages. Before proposal scoring, the backend reads the selected profile, eligible places and a candidate menu through the scoped tool gateway; these backend attempts are accounted and recorded, and proposal tools are not advertised to the model. Before the first draft, the backend likewise reads the travel legs and the trip weather when the allowance covers both reads, and puts them in the generation input. The generation stage still advertises `get_menu`, `get_travel_time` and `get_weather` for evidence that is missing. A draft with a stop that does not end after it starts goes to repair as `endNotAfterStart` and uses no check. The backend runs `compute_cost` and `validate_plan` on each draft itself and does not offer them to the model. Each request asks for a JSON object (`response_format` of type `json_object`) and states the stage's output schema after the instructions. The Gemini endpoint refuses declared tools together with a JSON schema response format, and refuses the full stage schema as too complex for constrained output, so the schema is not sent as the response format. The backend still checks every answer and tool argument against the pinned schemas, and an answer that breaks them goes to repair. The version a run records is the configured one followed by a digest of model, endpoint, prompt revision and tool schema revision, so a run never resumes on another bundle. The maintainer decided that one bundle per deployment is enough for release, so earlier bundles are not kept resolvable. A run admitted under an earlier one ends as `profileUnavailable` when it is next claimed and keeps its draft. That includes a run waiting for the creator to confirm, which fails once confirmed, even after the queue is empty. The configured model is still to be qualified against the live provider.

Companion Matching scores candidates with its own model, configured through `MATCHING_MODEL_ENDPOINT`, `MATCHING_MODEL_ID` and `MATCHING_MODEL_API_KEY`, with `MATCHING_MODEL_TIMEOUT` (default `10s`) bounding each call. It never reads the `AGENT_MODEL_*` settings; give it a separate provider credential or project with its own quota and spending cap. With none of the three set, `GET /matching/candidates` answers `503 matching-unavailable`; setting only some stops startup. `internal/adapters/model/matchingscorer` sends only labelled interest tags, asks for a JSON schema response and does not retry. `MATCHING_MODEL_MAX_IN_FLIGHT` (default `4`) bounds concurrent scoring calls without queueing: a further request answers `503 matching-unavailable` at once. After the model answers, the requester and each candidate are checked again, so anyone who lost eligibility during the call is left out. The configured model is still to be qualified against the live provider.

New passwords follow the policy in OpenAPI. Password hashes use Argon2id; established passwords remain verifiable even if they do not meet the current new-password policy.

Run the one-time operator setup only after the account migrations are applied to the intended database. Review `DATABASE_URL` before invoking it; the command uses that target and does not expose an HTTP endpoint:

```sh
go run ./cmd/adminsetup
```

The command provisions the complete `INITIAL_ADMINISTRATORS` list atomically. It skips when an administrator already exists or setup has already completed.

### Email delivery

For manual testing with real email, set `EMAIL_PROVIDER=gmail` in `apps/backend/.env` and use a personal Gmail account as the sender. Configure `GOOGLE_CLIENT_ID` and `GOOGLE_CLIENT_SECRET` for the existing Google OAuth client, `GMAIL_USER` for the authorized Gmail address, and `GMAIL_REFRESH_TOKEN` for that account's offline grant. Check delivery in the recipient's inbox.

For Gmail, set `EMAIL_FROM` to the `GMAIL_USER` address with an optional display name, for example `TripMind <your-email@gmail.com>`. Leave `EMAIL_FROM` empty to use `GMAIL_USER` as the sender.

For project test commands that exercise email delivery, use `EMAIL_PROVIDER=mailpit`, `EMAIL_FROM`, and `MAILPIT_SMTP_ADDR` (default `127.0.0.1:1025`). Mailpit captures outgoing messages for delivery checks. Its UI is available at `http://localhost:8025` when running locally.

When deploying the Gmail-enabled backend to Render, set `EMAIL_PROVIDER=gmail` and the Gmail OAuth variables in the backend service's Environment settings.

Enable Gmail API in the OAuth client's Google Cloud project. Authorize the sending account using the OAuth 2.0 Authorization Code Flow with `access_type=offline` and the scope `https://www.googleapis.com/auth/gmail.send`. Exchange the code for a refresh token. The backend uses that token to obtain access tokens for Gmail API `users.messages.send`. [Google OAuth offline access](https://developers.google.com/identity/protocols/oauth2/web-server#offline) [Gmail API send method](https://developers.google.com/workspace/gmail/api/reference/rest/v1/users.messages/send)

Refresh tokens issued to an External OAuth app in Testing expire after seven days with the Gmail send scope. [Google refresh token expiration](https://developers.google.com/identity/protocols/oauth2#expiration)

## Architecture

Startup is a composition root: concrete adapters are created in [`internal/bootstrap`](internal/bootstrap/) and passed into capability operations. Business rules stay independent of Gin, pgx, sqlc, and provider SDKs.

```text
cmd/server
  -> bootstrap.Run
     -> config.Environment / config.Server
     -> httpapi.NewRouter
     -> prepareRouteGroups        validate capability configuration
     -> openServerDatabase        connect PostgreSQL
     -> route registrations       bind adapters and operations to routes
        -> httpapi/<capability>api
           -> modules/<capability>
              -> consumer-owned port
                 -> adapters/postgres | adapters/mail | adapters/media
```

### Directory Responsibilities

| Path                                | Owns                                                                                             |
| ----------------------------------- | ------------------------------------------------------------------------------------------------ |
| `cmd/server/`                       | HTTP process entry point.                                                                        |
| `cmd/journeyharness/`               | Isolated full-stack journey stack (disposable PostgreSQL 18, Go API, SMTP capture, Google JWKS). |
| `cmd/dataimport/`                   | Planning-data import command entry point.                                                        |
| `cmd/eval/`                         | Evaluation Runner command entry point.                                                           |
| `internal/bootstrap/`               | Startup order, configuration validation, and concrete dependency wiring.                         |
| `internal/config/`                  | Environment parsing and validation.                                                              |
| `internal/httpapi/`                 | Shared router, middleware, Problem Details, bounded request decoding, origin and rate limits.    |
| `internal/httpapi/<capability>api/` | Capability routes, wire types, request validation, response mapping, and HTTP tests.             |
| `internal/modules/`                 | Capability rules, operations, domain types, stable errors, and consumer-owned ports.             |
| `internal/adapters/postgres/`       | PostgreSQL implementations of persistence ports.                                                 |
| `internal/adapters/mail/`           | Email delivery implementations.                                                                  |
| `internal/adapters/media/`          | Object-storage implementations.                                                                  |
| `internal/dataimport/`              | Planning-data decode, validation, and publication rules, separate from the HTTP server.          |
| `internal/evaluation/`              | Evaluation inputs, isolated planning runs, and the exported evidence.                            |
| `db/migrations/`                    | One shared PostgreSQL migration history.                                                         |
| `db/queries/`                       | Authored SQL inputs for sqlc.                                                                    |
| `tests/integration/<capability>/`   | PostgreSQL integration suites grouped by capability.                                             |
| `tests/internal/integrationtest/`   | Shared disposable-PostgreSQL and migration helpers.                                              |

Keep dependency direction inward:

- HTTP handlers decode, validate, call one operation, and map its result or error to the documented response.
- Modules own business rules and declare the ports they need.
- Adapters translate database, provider, and transport-specific types at their boundary.
- Shared `httpapi` primitives must not import capability route packages.
- Bootstrap is the only place that knows concrete adapter choices.

## Follow an API Through the Code

Use password registration (`POST /accounts/registrations`) as the example. It starts a pending member registration; it does not activate the account or create a session.

1. **Compose:** [`cmd/server/main.go`](cmd/server/main.go) calls `bootstrap.Run`. [`internal/bootstrap/server.go`](internal/bootstrap/server.go) creates the router and coordinates shared startup. [`internal/bootstrap/capabilities.go`](internal/bootstrap/capabilities.go) validates capability configuration before PostgreSQL connects. [`internal/bootstrap/accounts.go`](internal/bootstrap/accounts.go) creates account adapters and operations and calls `accountsapi.RegisterRoutes`.
2. **Handle HTTP:** [`internal/httpapi/accountsapi/registration.go`](internal/httpapi/accountsapi/registration.go) registers `POST /accounts/registrations`, decodes the bounded JSON object, collects field errors, calls `RegistrationStart.Start`, and maps the result or error to the documented response.
3. **Apply account rules:** [`internal/modules/accounts/registration.go`](internal/modules/accounts/registration.go) owns `RegistrationStart`, its input and result, and its store, reference, code, and delivery ports. It creates the pending registration and activation challenge in one transaction.
4. **Persist:** [`internal/adapters/postgres/account_registrations.go`](internal/adapters/postgres/account_registrations.go) implements the store port. Authored SQL lives in [`db/queries/accounts/registration.sql`](db/queries/accounts/registration.sql); generated sqlc code stays private to the adapter.
5. **Deliver:** [`internal/adapters/mail/factory.go`](internal/adapters/mail/factory.go) selects Mailpit or Gmail API. Delivery happens only after the database transaction commits.
6. **Respond:** the handler returns the documented `202` response with `Cache-Control: no-store` and no session cookie. Verification is a separate operation: follow [`internal/httpapi/accountsapi/registration_verification.go`](internal/httpapi/accountsapi/registration_verification.go) into [`internal/modules/accounts/registration_verify.go`](internal/modules/accounts/registration_verify.go). Successful verification activates the member and issues a session.

## Add or Change an API

Work in this order. Keep the contract, behavior, persistence, and tests in step.

1. **Contract first.** Add or update the path item under [`docs/contracts/paths/`](../../docs/contracts/paths/), its components, and the relevant contract tests. Define required fields, nullable fields, accepted values, status codes, headers, error types, and retry behavior.
2. **Operation and rules.** Add the operation and domain types under `internal/modules/<capability>/`. Define stable application errors. Declare a port when the operation needs persistence or an external service. Keep HTTP, Gin, pgx, sqlc, and provider types out of this package.
3. **Persistence or provider adapter.** Add migrations and authored SQL only when required. Run `sqlc generate` and `sqlc vet`. Implement the port under `internal/adapters/` and translate adapter-specific failures there.
4. **HTTP boundary.** Add a handler under `internal/httpapi/<capability>api/`. Use `httpapi.ReadRequestObject` and its field helpers. Bound input, validate the documented shape, call one operation, and map results and errors to HTTP. Add `httptest` cases for success, validation, and error mapping.
5. **Bootstrap.** For an endpoint in an existing capability, add the operation to the capability's `Services` type and wire it in `internal/bootstrap/<capability>.go`. For a new capability, create `internal/bootstrap/<capability>.go` and add its prepare/register block to [`internal/bootstrap/capabilities.go`](internal/bootstrap/capabilities.go). `server.go` should stay free of capability-specific wiring.
6. **Tests.** Add unit tests beside module behavior, HTTP tests beside handlers, and PostgreSQL tests under `tests/integration/<capability>/`. Reuse `tests/internal/integrationtest/` for disposable databases. Add live contract coverage when the operation is externally visible.
7. **Documentation.** Update this README or the relevant convention when a structural rule changes.

Do not create empty or speculative layers. Small capabilities can stay flat; extract subpackages only when they have a coherent responsibility and a clear import direction.

## HTTP Rules

- Accept `application/json` request bodies with the shared bounded decoder. Unknown fields are rejected unless the operation explicitly allows them.
- Return errors as `application/problem+json` with a stable `type`, safe `title`/`detail`, and `Cache-Control: no-store`. Use the shared response helpers in `internal/httpapi/problem.go`.
- Return field validation failures as `invalid-input` with an `errors` array. Each entry identifies a JSON Pointer, a stable code (`required`, `invalid`, `tooLong`, `weakPassword`), and displayable feedback.
- Never expose SQL, provider, internal error details, secrets, or stack traces. Log the internal failure once; return the generic problem response.
- Protected operations use the shared bearer authorization middleware and recheck current eligibility in the owning operation.
- Browser mutations that use the refresh cookie require the configured `WEB_ORIGIN`. Keep CORS, credential, and refresh-cookie scope changes in the shared HTTP layer.
- Map application errors to documented status codes at the HTTP boundary. Keep stable application errors in the owning module.

## Database and SQL

Use PostgreSQL 18 and Goose. Set `DATABASE_URL` for the target database and confirm the target before applying migrations to a shared database. Goose uses `GOOSE_DBSTRING`:

```powershell
if (-not $env:DATABASE_URL) { throw 'Set DATABASE_URL first.' }
$env:GOOSE_DRIVER = 'postgres'
$env:GOOSE_DBSTRING = $env:DATABASE_URL
goose -env none -dir db/migrations up
goose -env none -dir db/migrations status
```

In Bash or Zsh:

```sh
GOOSE_DRIVER=postgres GOOSE_DBSTRING="$DATABASE_URL" goose -env none -dir db/migrations up
GOOSE_DRIVER=postgres GOOSE_DBSTRING="$DATABASE_URL" goose -env none -dir db/migrations status
```

Validate migration files without connecting:

```sh
goose -env none -dir db/migrations validate
```

When changing authored SQL or migrations, run `sqlc generate` and `sqlc vet`. Generated sqlc files are not authored by hand. Keep query ownership with its capability and keep generated code private to the adapter.

## Tests

| Layer                  | Location                                                 | Purpose                                                                                           |
| ---------------------- | -------------------------------------------------------- | ------------------------------------------------------------------------------------------------- |
| Go unit/application    | Beside the owning module or package                      | Rules, workflows, and operation behavior with controlled dependencies.                            |
| Go HTTP contract       | `internal/httpapi/<capability>api/`                      | Router wiring, decoding, validation, response shape, and error mapping.                           |
| PostgreSQL integration | `tests/integration/<capability>/`                        | Real migrations, transactions, constraints, and concurrency.                                      |
| Live OpenAPI contract  | `docs/contracts/tests/contract/<capability>/`            | Running HTTP responses against the published contract.                                            |
| Browser/manual         | `apps/web/tests/e2e/` and documented procedures          | Acceptance journeys, accessibility, and paired behavior.                                          |
| Full-stack journeys    | `apps/web/tests/e2e/journeys/` via `cmd/journeyharness/` | Chromium + Vite + real Go API + disposable PostgreSQL 18 (`npm run e2e:journeys` in `apps/web/`). |

To extend the harness for a new capability, add `cmd/journeyharness/control_<capability>.go` with a `register<Capability>ControlRoutes` function and register it in `cmd/journeyharness/main.go`.

Database tests use an explicit `integration` build tag so ordinary `go test ./...` runs without Docker. Live contract tests use `integration` and `livecontract`. Keep test fixtures package-local; share database lifecycle helpers only through `tests/internal/`.

## Checks

Run the checks that cover the change. The CI-equivalent backend commands are:

```sh
gofmt -l ./cmd ./internal ./tests
goimports -l ./cmd ./internal ./tests
go vet -tags integration ./...
golangci-lint run --build-tags integration ./...
go test -race ./...
govulncheck ./...
go test -tags integration -count=1 -timeout 20m -v ./tests/integration/...
```

Format commands should print no filenames. The race test requires CGO and a compatible C compiler. The `cmd/eval` tests run the published [evaluation scorer](../../tests/evaluation/README.md), so `go test` requires Node.js 22 or later on `PATH` and fails without it. Run `go mod tidy` after changing dependencies.

### Live Contracts

Start Docker with Linux containers and install the locked contract tools:

```sh
cd ../../docs/contracts
npm ci
go -C ../../apps/backend test -tags integration,livecontract -count=1 -v ./tests/integration/... -run '^TestLiveContracts$'
```

Validate and lint the published OpenAPI description:

```sh
npm run openapi:validate
npm run openapi:lint
```

## Deploy

For Render, set the service root to `apps/backend`, build with `go build -o server ./cmd/server`, start with `./server`, and use `/health` as the health check path. `GET /version` reports `apiVersion` (defaulting to `0.1.0` unless injected with `-ldflags`) for client compatibility checks, and the commit in `RENDER_GIT_COMMIT`, which Render sets, unless the build injects `buildRevision` with `-ldflags`. Because of the service root, Render [deploys on its own](https://render.com/docs/monorepo-support) only when a push changes a file in `apps/backend`. Web-only changes remain compatible without redeploying Render as long as `apiVersion` matches; after a breaking API change, deploy both backend and web with the updated `apiVersion`. See [Render Web Services](https://render.com/docs/web-services#port-binding).
