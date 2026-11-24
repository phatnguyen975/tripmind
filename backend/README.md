# TripMind — Backend

Go backend and evaluation CLI for TripMind.

## Requirements

- Go version specified in `go.mod`.
- Go quality tools on `PATH` for the checks below.
- Docker Compose for disposable PostgreSQL integration tests.

## Run

From `backend/`:

```sh
go mod download
go run ./cmd/server
```

- `PORT`: HTTP port; defaults to `8080`.
- `GET /health`: checks the HTTP process, not external services.
- `DATABASE_URL` is reserved for a future PostgreSQL connection; the server currently exposes only a health endpoint.
- `go run ./cmd/eval -help`: displays the evaluation CLI entry point.

## Configuration

- Copy `.env.example` to `.env` and replace placeholders locally.
- The Go application does not load `.env`; export variables before running it.
- Goose loads `.env` by default. Use `-env none` to disable implicit loading.
- Use separate application and migration roles. Never commit credentials.

## Database

- `db/migrations/`: Goose migration history; migrations run separately from startup.
- Add a separate sqlc entry and private output for each feature that owns queries.
- `sqlc.yaml` is a placeholder; add a query and owner configuration before running `sqlc generate`.
- For Goose, export `GOOSE_DBSTRING` from `MIGRATION_DATABASE_URL`. Review the migration, target and recovery plan before running it.
- `compose.test.yaml`: disposable PostgreSQL for integration tests only. Use a unique Compose project name; remove only resources belonging to that run.

## Checks

```sh
go test ./...
go build ./cmd/server ./cmd/eval
gofmt -w .
goimports -w .
go vet ./...
golangci-lint run ./...
govulncheck ./...
```

Run PostgreSQL migration integration tests separately:

```sh
go test -count=1 -tags=integration -v ./tests/integration
```

The integration test requires Docker Compose and Goose on `PATH`. It creates a uniquely named, disposable PostgreSQL container and removes its resources after the test. It does not use Neon or local `.env` credentials.

Use `go test -race ./...` when a supported C toolchain and CGO are available.
