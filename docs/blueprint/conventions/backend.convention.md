# Backend Conventions

## Scope and Sources

- Applies to the Go API, worker and evaluation CLI. Follow the [system design](../system-design.md) and [technology stack](../tech-stack.md).

## Rules

- Use idiomatic Go names and package boundaries. Keep domain rules independent of Gin, persistence and provider SDKs.
- Define application-facing ports for external dependencies and translate provider failures at the adapter boundary.
- Pass context for cancellation and deadlines across request and provider boundaries. Bound remote calls and retries by the applicable workflow budget.
- Return errors with actionable context; do not expose internal errors directly to clients. Map errors at the HTTP boundary according to the interface contract.
- Introduce interfaces at actual boundaries; avoid wrapping every internal function.
- Make durable work recoverable across restarts. Enforce leases, revision fences and idempotency at the owning persistence boundary; discard stale results.
- Cache only versioned immutable facts or explicitly freshness-bounded forecasts. Never use cache as authority for permissions, quotas, idempotency or revisions.
- Propagate correlation context across application and provider boundaries without coupling domain rules to telemetry vendors.
- Keep API, worker and evaluation paths on shared application services and rules as specified in the system design.
- Format Go code with gofmt and goimports; use the selected static analysis tools.

## Verification

- Review dependency direction, cancellation, error translation and shared service use.
- Apply configured formatting, static analysis and build checks. Use isolated tests for boundary behavior.
