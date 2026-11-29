# TripMind — Backend Application

The backend serves the HTTP API using Gin. Work from `apps/backend/` for the commands in this guide.

## Setup and Run

Use the Go version in `go.mod`. Run these commands to download dependencies and start the server.

```sh
go mod download
go run ./cmd/server
```

- `PORT` sets the HTTP port and defaults to `8080`.
- `GIN_MODE` accepts `debug`, `release`, or `test` and defaults to `debug`.

Use [`.env.example`](.env.example) as a reference. The server reads the process environment. Export local overrides before starting it.

## Render Deployment

Use the port supplied by Render and set `GIN_MODE=release` in the service environment. The backend listens on that port on all interfaces. Render terminates public HTTPS and forwards HTTP to the backend. [Render Web Services](https://render.com/docs/web-services#port-binding)

Set the service's HTTP health check path to `/health`. Verify the endpoint on the deployment's HTTPS URL. [Render Health Checks](https://render.com/docs/health-checks#http-health-checks-web-services-only)

## Health Endpoint

Monitoring services can call `GET /health` to check that the HTTP process is responding. The check has no database or provider dependencies.

```sh
curl -i http://127.0.0.1:8080/health
```

Expect HTTP `204 No Content` with an empty body.

## Checks

```sh
gofmt -l ./cmd ./internal
goimports -l ./cmd ./internal
golangci-lint run ./...
go vet ./...
go build ./...
go test ./...
go test -race ./...
govulncheck ./...
```

The format checks should print no filenames. The build checks Go types, and the tests cover configuration, the router, and the running server.

Use `go mod tidy` after changing imports. Review `go.mod` and `go.sum` together.

## Code Ownership

- `cmd/` holds executable entry points. `internal/bootstrap/` assembles the server and controls its lifecycle.
- `internal/config/` owns environment settings. `internal/httpapi/` owns routes and HTTP behavior.
- Place new capabilities and adapters in the locations defined by the [Codebase Design](../../docs/blueprint/codebase-design.md). Keep package tests beside the behavior they cover.
