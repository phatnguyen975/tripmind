# Backend

Go backend and evaluation command for TripMind. The current foundation provides an HTTP server and an evaluation CLI entry point.

## Getting started

Use the Go version specified in `go.mod`. Run commands from this directory:

```sh
go mod download
go run ./cmd/server
```

The server listens on port `8080` by default. Set `PORT` to use another port. `GET /health` checks that the HTTP process responds; it does not check external services.

## Development

```sh
go run ./cmd/eval -help
go build ./cmd/server ./cmd/eval
gofmt -w .
goimports -w .
go vet ./...
golangci-lint run ./...
govulncheck ./...
```

Install the Go quality tools separately and make them available on `PATH`. The worker, persistence and evaluation workflow will be implemented in later work.
