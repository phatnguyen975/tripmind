# API Contract Instructions

## Scope and Ownership

- **Scope:** `docs/contracts/`
- **Ownership:** Consumer-visible HTTP contract source and reusable path fragments.
- **Public boundary:** OpenAPI entry document and referenced contract files.
- **Parent instructions:** [Root AGENTS.md](../../AGENTS.md)

## Designs and Conventions

- [Interface Conventions](../blueprint/conventions/interfaces.convention.md) — compatibility, validation and documented behavior.
- [Codebase Design](../blueprint/codebase-design.md) — contract ownership and test boundaries.
- [OpenAPI Guide](README.md) — validation, lint and local preview commands.
- [Test Guide](../../tests/README.md) — live provider contract tests and separate API collections.

## Verified Operations

- `openapi-validate` and `openapi-lint` — validate and lint the complete OpenAPI graph.
- `api-contract-tests` — exercise the running provider against the contract.
- [Verified Environment](../../environment.agenix.json)

## Scope Guardrails

- Treat `openapi.yaml` and referenced fragments as the consumer-facing source of truth.
- Keep operations, reusable schemas and security definitions in the designed contract structure.
- Review compatibility and consumer effects before changing existing operations.
- Keep provider conformance in `tests/contract` and Postman scenarios in `tests/api`.
- Do not mark an API contract implemented because mock or schema validation passes.
