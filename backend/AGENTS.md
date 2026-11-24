# Backend Instructions

## Scope and Ownership

- **Scope:** `backend/`
- **Ownership:** Go API server, evaluation CLI, backend configuration, migrations and isolated PostgreSQL integration tests.
- **Public boundary:** HTTP operations are defined by docs/contracts/openapi.yaml; cmd/server remains a thin executable entry point.
- **Parent instructions:** [Root AGENTS.md](../AGENTS.md)

## Designs and Conventions

- [System Design](../docs/blueprint/system-design.md) — runtime boundaries and application composition.
- [Codebase Design](../docs/blueprint/codebase-design.md) — Go module and unit ownership.
- [Database Design](../docs/blueprint/database-design.md) — persistence model and constraints.
- [Backend Conventions](../docs/blueprint/conventions/backend.convention.md).
- [Data Conventions](../docs/blueprint/conventions/data.convention.md).
- [Security Conventions](../docs/blueprint/conventions/security.convention.md).
- [API Contract](../docs/contracts/openapi.yaml) — HTTP compatibility baseline.
- [Backend Guide](README.md) — setup and database operations.

## Verified Operations

- `backend-unit-tests`, `backend-build`, `backend-vet`, `backend-lint`, `backend-vulnerability-check` and `backend-format-check` — backend checks.
- `backend-postgres-integration` — isolated migration integration test.
- [Verified Environment](../environment.agenix.json)

## Scope Guardrails

- Keep `cmd/server` thin; compose runtime dependencies in `internal/bootstrap` and HTTP routes in `internal/httpapi`.
- Keep the health endpoint process-level. Do not add database readiness or Neon connectivity without an approved contract and feature requirement.
- Integration tests must use the unique disposable PostgreSQL Compose project. Never point them at Neon or production.
- Keep migrations backend-owned and separate from server startup. Do not rewrite migrations already applied to a shared database.
- Keep sqlc output derived from owned SQL queries; do not generate placeholders or move generated code outside its owning module.
- Do not add feature behavior beyond an approved feature task.
