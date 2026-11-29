# HTTP Interface Conventions

## Scope

These conventions apply to TripMind's consumer-facing HTTP API, including protected reads and writes and server-sent events (SSE). Use the [PRD](../../PRD.md) for product behavior and the [System Design](../system-design.md) for interface boundaries.

## Rules

### Contract and Compatibility

- Describe each operation in OpenAPI before consumers depend on it. Specify authentication, access requirements, parameters, request and response shapes, status codes, and relevant headers.
- Define the meaning and units of data at the boundary. Specify which fields are required, optional, or nullable, and what omission means for updates. Use public resource types independent of SQL and provider SDK representations.
- Define pagination and accepted filters for list operations, including invalid-filter behavior.
- For retryable mutations, specify how retries are scoped, what a matching replay returns, and how reuse with different inputs is handled. For revision-checked writes, specify the expected revision and how a stale write is rejected.
- Check changes against existing consumers. Assess compatibility before changing field meaning, required inputs, accepted values, or observable error behavior.

### Errors and Progress

- Return documented HTTP errors as `application/problem+json`. Consumers use stable problem types and documented extensions for decisions. Once SSE headers have been sent, follow the stream's documented outcome or closure behavior. [RFC 9457](https://www.rfc-editor.org/rfc/rfc9457.html)
- Describe the SSE media type, authentication, saved status fields and revision, keep-alive behavior, and closure conditions. Document the snapshot read used to resume progress. [Client Synchronization](../decisions/0007-client-synchronization.md)
- Keep protected responses out of shared caches. Specify public cache behavior where consumers can rely on it.

## Verification

- Validate the OpenAPI document and review compatibility and access requirements.
- Exercise documented success, rejection, and recovery behavior against the running server. Use mock responses to check consumer behavior and real server responses to verify contract compliance.
