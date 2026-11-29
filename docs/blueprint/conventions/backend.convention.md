# Go Backend Conventions

## Scope

These conventions apply to the Go API, its in-process Planning Executor, and the separate Evaluation Runner. The [System Design](../system-design.md) defines their responsibilities and the [Technology Stack](../tech-stack.md) defines their dependencies.

## Rules

### Packages and Names

- Use short, lowercase package names that describe the owned capability. Choose exported names that read naturally with the package qualifier, and keep helpers unexported until another package needs them. [Effective Go](https://go.dev/doc/effective_go)
- Define small interfaces where a consumer needs to replace an external dependency or a boundary implementation. Use concrete types for ordinary internal collaboration.
- Use domain types for concepts with different semantics, such as revisions, civil dates, and spending amounts. Translate transport, sqlc, and provider types at the corresponding boundary.

### Handlers and Application Services

- Keep Gin handlers responsible for decoding input, resolving the authenticated actor, calling an application operation, and writing the response. Keep Gin context, HTTP status codes, and database records at their respective boundaries.
- Bound request bodies before decoding. Validate the request against the operation's contract, then apply current resource authorization and business invariants in the owning operation.
- Share planning transitions, tool validation, cost calculation, and schedule rules across the API, executor, and Evaluation Runner as applicable. Supply isolated state and fixture data to evaluation through adapters. [Shared Planning Core](../decisions/0005-shared-evaluation.md)

### Context and Errors

- Accept `context.Context` as the first parameter of operations that use cancellation, deadlines, or request-scoped metadata. Pass it through storage and provider calls and release derived contexts with their cancel functions. [Go Context Package](https://pkg.go.dev/context)
- Add operation context to errors and use `errors.Is` and `errors.As` for programmatic decisions. Preserve wrapped causes within the owning boundary and expose stable application errors to callers that need to act on them. [Go Error Handling](https://go.dev/blog/go1.13-errors)
- Translate database and provider failures at the adapter boundary. Convert application errors to documented safe responses at the HTTP boundary. [Interface Conventions](interfaces.convention.md)

### Concurrency and Provider Calls

- Give every goroutine an owning lifecycle, a shutdown path, and a way for its owner to observe completion. Bound concurrent work and use cancellation-aware waits.
- Commit queued work before signaling the executor. Run claimed work within the executor lifecycle and its stage deadline, so an HTTP request ending cannot cancel an admitted run. Commit results only while the claim and relevant revisions are current. [Executor Topology](../decisions/0001-backend-worker-topology.md)
- Reuse configured HTTP clients, close response bodies, and bound every provider call and the response body it reads. Let the owning workflow decide which failures can be retried using the remaining time and call budget. [Go HTTP Package](https://pkg.go.dev/net/http)
- For server-sent events, flush persisted milestones and stop delivery on disconnect, shutdown, or loss of access. Bound stream capacity and write duration so slow readers cannot tie up the server. [Client Synchronization](../decisions/0007-client-synchronization.md)
- Read current permissions, quotas, and revisions from their authoritative owners. Key any in-process immutable checked data by release and reuse forecasts only within their valid time and coverage.

## Verification

- Apply `gofmt` and `goimports`, then run the applicable `go vet`, `golangci-lint`, build, and Go test checks. Use the race detector for exercised concurrent paths.
- Check cancellation, timeouts, error mapping, and shutdown. Exercise stale claims and retries and verify that API and evaluation entry points apply the same planning rules.
