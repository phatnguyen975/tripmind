# TripMind — Backend Application

Run the commands in this guide from `apps/backend/` using the Go version declared in [go.mod](go.mod).

## Run the HTTP Server

The health endpoint works with the default settings. Copy [`.env.example`](.env.example) to `.env` when a command needs custom settings. The backend resolves settings from process variables, then `.env` in the working directory, then application defaults.

```sh
go mod download
go run ./cmd/server
```

- `PORT` defaults to `8080` and must be between 1 and 65535.
- `GIN_MODE` defaults to `release`. Set it to `debug` for local development or `test` for tests.

Call `GET /health` to verify that the HTTP process responds with `204 No Content` and an empty body. The endpoint checks process availability independently of PostgreSQL and object storage.

## Account Credential Foundations

Registration references use a purpose-bound HMAC-SHA256 signature and expire exactly 24 hours after the signed registration generation. Parse authenticates a reference before returning its lookup identity; it does not establish current account eligibility. After loading and locking the account, compare the stored generation with Verify and recheck its current state. Issue references from the stored PostgreSQL timestamp so generation precision is preserved.

Activation codes are six decimal digits, including leading zeroes. Persist only the keyed digest bound to the challenge, account and canonical recipient. Keep the raw code within transient delivery scope. Reference signing and OTP digest keys must be distinct from each other and from the access-token key, with at least 32 random bytes each, encoded as Base64 in the existing environment settings. Server startup validates these keys before opening the database and registers account routes only when account settings are complete.

New passwords follow the OpenAPI policy of 8–128 Unicode characters with uppercase, lowercase, digit and punctuation or symbol classes. Whitespace does not satisfy the special-character requirement. Argon2id creation and established password verification share one Passwords instance per server to bound concurrent memory use. Established-password sign-in continues to verify existing credentials without applying the new-password policy.

## Activation Email Delivery

Set `EMAIL_PROVIDER=mailpit`, `EMAIL_FROM` and `MAILPIT_SMTP_ADDR` for local development. Mailpit receives SMTP on `127.0.0.1:1025` by default and shows messages at `http://localhost:8025`; only loopback SMTP addresses are accepted. For an authorized environment using Resend, set `EMAIL_PROVIDER=resend`, a verified sender address in `EMAIL_FROM`, and `RESEND_API_KEY`. Leave `EMAIL_PROVIDER` empty to disable delivery. Do not place real provider credentials in the repository.

`NewActivationDelivery` validates settings and constructs the account delivery interface. Registration composition rejects a disabled sender when enabling registration and invokes delivery only after the challenge transaction commits. The Resend adapter can use an injected HTTP client and a controlled loopback provider in tests; production composition uses the fixed HTTPS Resend endpoint. The server exposes registration routes only when account signing keys, the web origin and email delivery are configured.

## Deploy to Render

Set the service root to `apps/backend`, use `go build -o server ./cmd/server` to build, and use `./server` to start. Use the port Render supplies and configure `/health` as the health check path. The backend reads deployment settings from the service environment. [Render Web Services](https://render.com/docs/web-services#port-binding)

## Manage Database Migrations

Use UTF-8 PostgreSQL 18 and Goose. Confirm the target and obtain authorization before applying migrations to a shared database. The backend uses `DATABASE_URL`, and Goose uses `GOOSE_DBSTRING`.

Set `DATABASE_URL` in the current shell before running migrations. In Bash or Zsh, pass it to Goose for each command.

```sh
GOOSE_DRIVER=postgres GOOSE_DBSTRING="${DATABASE_URL:?Set DATABASE_URL first}" goose -env none -dir db/migrations up
GOOSE_DRIVER=postgres GOOSE_DBSTRING="${DATABASE_URL:?Set DATABASE_URL first}" goose -env none -dir db/migrations status
```

In PowerShell, set the variables for the current session.

```powershell
if (-not $env:DATABASE_URL) { throw 'Set DATABASE_URL first.' }
$env:GOOSE_DRIVER = 'postgres'
$env:GOOSE_DBSTRING = $env:DATABASE_URL
goose -env none -dir db/migrations up
goose -env none -dir db/migrations status
```

Use `goose -env none -dir db/migrations validate` to check migration files without connecting to PostgreSQL. Use `sqlc generate` and `sqlc vet` after changing migrations or queries. See [Planning Data Operations](../../data/README.md) for release publication.

## Run Checks

```sh
gofmt -l ./cmd ./internal ./tests
goimports -l ./cmd ./internal ./tests
golangci-lint run --build-tags integration ./...
go vet -tags integration ./...
go test -race ./...
govulncheck ./...
```

Format checks should print no filenames. Run `go mod tidy` after changing dependencies.

The race check requires CGO and a compatible C compiler. The default unit suite can run with `go test ./...`.

### PostgreSQL Integration Tests

Start Docker with Linux containers, then run the integration suite. Testcontainers starts PostgreSQL 18, applies the migrations, checks publication of the committed calendar releases and removes the container after the suite.

```sh
go test -tags integration -count=1 ./tests/integration/...
```

## Code Ownership

- `cmd/` contains executable entry points, and `internal/bootstrap/` wires their dependencies.
- `internal/config/` loads settings, and `internal/httpapi/` owns HTTP routing and handlers.
- `internal/dataimport/` validates release inputs. The importer bootstrap and its adapters handle publication independently of the HTTP server.
- `db/migrations/` holds the shared migration history. Each query owner keeps authored SQL under `db/queries/` and generated Go code private to the PostgreSQL adapter. [Codebase Design](../../docs/blueprint/codebase-design.md)
