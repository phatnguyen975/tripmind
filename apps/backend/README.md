# TripMind — Backend Application

Run the commands in this guide from `apps/backend/` using the Go version declared in [go.mod](go.mod).

## Run the HTTP Server

Copy [`.env.example`](.env.example) to `.env` to set local values. Backend commands read `.env` from their working directory. Process variables take precedence, followed by file values and application defaults.

```sh
go mod download
go run ./cmd/server
```

- `PORT` defaults to `8080` and must be between 1 and 65535.
- `GIN_MODE` defaults to `release`. Set it to `debug` for local development or `test` for tests.

Call `GET /health` to verify that the HTTP process responds with `204 No Content` and an empty body. The endpoint checks process availability independently of PostgreSQL and object storage.

## Deploy to Render

Set the service root to `apps/backend`, use `go build -o server ./cmd/server` to build, and use `./server` to start. Use the port Render supplies and configure `/health` as the health check path. The backend reads deployment settings from the service environment. [Render Web Services](https://render.com/docs/web-services#port-binding)

## Manage Database Migrations

Use UTF-8 PostgreSQL 18 and Goose. Run migrations as a separate operation against the intended database. The backend uses `DATABASE_URL`, and Goose uses `GOOSE_DBSTRING` for its connection.

Ensure `DATABASE_URL` is in the current shell environment before running migrations. For Bash or Zsh, map it to Goose for each command:

```sh
GOOSE_DRIVER=postgres GOOSE_DBSTRING="${DATABASE_URL:?Set DATABASE_URL first}" goose -env none -dir db/migrations up
GOOSE_DRIVER=postgres GOOSE_DBSTRING="${DATABASE_URL:?Set DATABASE_URL first}" goose -env none -dir db/migrations status
```

In PowerShell, set the variables for the current session:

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
go build ./...
go test -race ./...
govulncheck ./...
```

Format checks should print no filenames. Run `go mod tidy` after changing dependencies.

### PostgreSQL Integration Tests

Start Docker, then run the integration suite. Testcontainers starts a disposable PostgreSQL instance, applies the migrations and cleans up after the run.

```sh
go test -tags integration -count=1 ./tests/integration/...
```

## Code Ownership

- `cmd/` contains executable entry points, and `internal/bootstrap/` wires their dependencies.
- `internal/config/` loads settings, and `internal/httpapi/` owns HTTP routing and handlers.
- `internal/dataimport/` validates release inputs. The importer bootstrap and its adapters handle publication independently of the HTTP server.
- `db/migrations/` holds the shared migration history. Each query owner keeps authored SQL under `db/queries/` and generated Go code private to the PostgreSQL adapter. [Codebase Design](../../docs/blueprint/codebase-design.md)
