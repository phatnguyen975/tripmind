# Data Conventions

## Scope and Sources

- Applies to PostgreSQL access and schema changes. Follow the [database design](../database-design.md), [system design](../system-design.md) and [technology stack](../tech-stack.md).

## Rules

- Keep each shared data structure under its owning module; other modules use explicit contracts and approved projections.
- Use explicit SQL with pgx and sqlc. Parameterize values and keep generated code derived from its SQL source.
- Express constraints and transactional boundaries in the database and application as specified by the database design. Do not hold database transactions open across remote calls.
- Add versioned Goose migrations; do not rewrite migrations already applied to a shared environment.
- Plan compatible expand, backfill and contract changes when releases overlap. Verify rollback or forward recovery before release.
- Use disposable, isolated databases for migration and concurrency checks; never use production data for experiments.

## Verification

- Review ownership, constraints, migration compatibility and recovery against the database design.
- Exercise initialization, upgrade and applicable transaction and concurrency behavior on isolated PostgreSQL.
