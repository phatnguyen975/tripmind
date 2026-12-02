# TripMind — Backend Application

Run commands from `apps/backend/` with the Go version in [go.mod](go.mod).

## Run Locally

The server loads settings from process environment variables, `.env` in the working directory, then application defaults. Copy [`.env.example`](.env.example) when local settings are needed.

```sh
go mod download
go run ./cmd/server
```

`PORT` defaults to `8080`; `GIN_MODE` defaults to `release`. `GET /health` returns `204 No Content` and checks that the HTTP process responds. It does not check PostgreSQL or object storage.

Without `DATABASE_URL`, the server exposes health only. Account routes also require `WEB_ORIGIN`, the account signing keys, and email delivery settings. Use distinct Base64-encoded random keys of at least 32 bytes for access tokens, registration references, and activation-code digests. Never commit real keys.

For local activation email, use `EMAIL_PROVIDER=mailpit`, `EMAIL_FROM`, and `MAILPIT_SMTP_ADDR` (default `127.0.0.1:1025`; Mailpit UI at `http://localhost:8025`). Resend uses `EMAIL_PROVIDER=resend`, a verified `EMAIL_FROM`, and `RESEND_API_KEY`. See [`.env.example`](.env.example) for setting names and examples.

New passwords follow the policy in OpenAPI. Password hashes use Argon2id; established passwords remain verifiable even if they do not meet the current new-password policy.

## Follow an API Through the Code

Use password registration (`POST /accounts/registrations`) as an example. The request starts a pending member registration; it does not activate the account or create a session. Successful verification is a separate operation.

1. **Start and compose:** [`cmd/server/main.go`](cmd/server/main.go) calls `bootstrap.Run` in [`internal/bootstrap/server.go`](internal/bootstrap/server.go). Bootstrap loads settings, creates the router from [`internal/httpapi/router.go`](internal/httpapi/router.go), opens PostgreSQL when configured, and calls `registerAccountRoutes` to wire account operations to their adapters.
2. **Handle HTTP:** [`internal/httpapi/registration.go`](internal/httpapi/registration.go) registers `POST /accounts/registrations`, decodes and validates the request, calls `RegistrationStart.Start`, and maps its result or error to HTTP.
3. **Apply account rules:** [`internal/modules/accounts/registration.go`](internal/modules/accounts/registration.go) owns `RegistrationStart`, its input/result, and the store and delivery ports. It creates the pending registration and challenge in a transaction.
4. **Persist data:** the PostgreSQL adapter in [`account_registrations.go`](internal/adapters/postgres/account_registrations.go) implements the store port. The authored queries are in [`db/queries/accounts/registration.sql`](db/queries/accounts/registration.sql); generated sqlc code stays private to the adapter.
5. **Send the code:** [`internal/adapters/mail/factory.go`](internal/adapters/mail/factory.go) selects Mailpit or Resend. Their implementations are in [`internal/adapters/mail/mailpit.go`](internal/adapters/mail/mailpit.go) and [`internal/adapters/mail/resend.go`](internal/adapters/mail/resend.go). The operation sends only after its database transaction commits.

The response travels back through the operation result to the HTTP handler, which returns the documented `202` response. For verification, follow `internal/httpapi/registration_verification.go` into `internal/modules/accounts/registration_verify.go`; it uses the registration store and session dependencies to activate the member and issue a session.

### Starting Another API

Use the existing capability structure as a starting point, not a required file checklist:

- Put HTTP routing, request parsing, response mapping, and HTTP tests in `internal/httpapi/` when the operation has an HTTP boundary.
- Put the capability rule and operation in `internal/modules/<capability>/`. Define ports there when the operation needs persistence or an external service; keep unit tests with the behavior.
- Add a PostgreSQL adapter and authored SQL only when the operation needs database access. Keep database integration tests in `tests/integration/`.
- Add an adapter only for an actual external boundary, such as email or object storage. Wire dependencies in `internal/bootstrap/`.

Small operations can stay flat. A complex capability such as planning may need more cohesive packages and steps; organize it around its responsibilities and follow [Codebase Design](../../docs/blueprint/codebase-design.md) and the [backend conventions](../../docs/blueprint/conventions/backend.convention.md). Do not create empty or speculative layers.

## Database Migrations

Use PostgreSQL 18 and Goose. Set `DATABASE_URL` for the target database; confirm the target before applying migrations to a shared database. Goose uses `GOOSE_DBSTRING`:

```powershell
if (-not $env:DATABASE_URL) { throw 'Set DATABASE_URL first.' }
$env:GOOSE_DRIVER = 'postgres'
$env:GOOSE_DBSTRING = $env:DATABASE_URL
goose -env none -dir db/migrations up
goose -env none -dir db/migrations status
```

In Bash or Zsh, set `DATABASE_URL` in the current shell and run:

```sh
GOOSE_DRIVER=postgres GOOSE_DBSTRING="$DATABASE_URL" goose -env none -dir db/migrations up
GOOSE_DRIVER=postgres GOOSE_DBSTRING="$DATABASE_URL" goose -env none -dir db/migrations status
```

Use `goose -env none -dir db/migrations validate` to validate migration files without connecting. When changing authored SQL or migrations, run `sqlc generate` and `sqlc vet`. Generated sqlc files are not authored by hand.

## Deploy

For Render, set the service root to `apps/backend`, build with `go build -o server ./cmd/server`, start with `./server`, and use `/health` as the health check path. See [Render Web Services](https://render.com/docs/web-services#port-binding).

## Checks

```sh
gofmt -l ./cmd ./internal ./tests
goimports -l ./cmd ./internal ./tests
golangci-lint run --build-tags integration ./...
go vet -tags integration ./...
go test -race ./...
govulncheck ./...
```

Format commands should print no filenames. The race test requires CGO and a compatible C compiler. `go test ./...` runs the default suite without Docker. Run `go mod tidy` after changing dependencies.

### PostgreSQL Integration Tests

Start Docker with Linux containers. Testcontainers creates disposable PostgreSQL 18, applies migrations, runs the database integration tests, and removes its resources afterward.

```sh
go test -tags integration -count=1 ./tests/integration/...
```

## Code Ownership

- `cmd/` contains process entry points; `internal/bootstrap/` composes them.
- `internal/config/` loads settings; `internal/httpapi/` owns HTTP routes and wire handling; `internal/modules/` owns capability operations.
- `internal/adapters/` implements external and persistence ports.
- `internal/dataimport/` and importer adapters serve planning-data operations, separately from the HTTP server.
- `db/migrations/` holds the shared migration history. Keep authored queries under `db/queries/` and generated sqlc code private to its adapter.
