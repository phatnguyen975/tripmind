# Interface Conventions

## Scope and Sources

- Applies to HTTP interfaces between the web client and backend. Follow the [system design](../system-design.md) and [technology stack](../tech-stack.md).

## Rules

- Define consumer-visible operations, inputs, outputs and failure behavior in the shared OpenAPI contract before implementation depends on them.
- Validate external input at the backend boundary and enforce authorization and domain rules in the owning application operation.
- Map failures to documented HTTP responses and RFC 9457 Problem Details; disclose only safe information.
- Define pagination, filtering, idempotency and retry behavior where an operation supports them. Preserve existing consumers when evolving a contract; explicitly assess breaking changes.
- Document authentication, authorization, relevant headers and error responses for protected operations. Do not rely on client-side checks for access control.
- Keep provider SDK types and internal persistence shapes out of the public contract unless deliberately specified.

## Verification

- Review contract changes for compatibility, authorization and documented success and failure cases.
- Validate OpenAPI and exercise real server success and rejection paths; mocks alone do not establish server compliance.
