# PostgreSQL Data Conventions

## Scope

These conventions apply to PostgreSQL schemas, queries, migrations, and data access. Use the [Database Design](../database-design.md) for representations, constraints, access paths, and retention.

## Rules

### Schema and Queries

- Follow the database design's naming, identity, money, and time conventions. Enforce durable invariants with the applicable checks, uniqueness constraints, and foreign keys.
- Use pgx and explicit, parameterized SQL with sqlc. Select the fields the caller needs and keep generated query types behind the storage boundary. Change the owning SQL or schema source before regenerating bindings.
- Put writes under the owning application operation and expose authorized projections across boundaries. Follow the database design for scoped access and retention of referenced history.
- Design indexes for documented access patterns and check changes with representative queries and data.

### Transactions and Migrations

- Set the transaction boundary around the full atomic state change. Use the same lock scopes and a consistent lock order across competing writers, and verify current facts and revisions inside the transaction when acceptance depends on them. [PostgreSQL Explicit Locking](https://www.postgresql.org/docs/18/explicit-locking.html)
- When a deadlock or serialization failure can be retried safely, retry the whole transaction within the operation deadline. Resolve uncertain outcomes through the operation's replay contract when available.
- Keep transactions short. Resolve remote dependencies before the transaction and recheck the facts and freshness needed to commit.
- Add versioned Goose migrations. Preserve migrations already applied to shared environments and correct them with a follow-up migration.
- Keep schema changes compatible with application versions that can overlap. Add the new representation, backfill and verify it, then remove the old representation when consumers and recovery no longer need it.

### Dataset Publication

- Validate immutable checked data and holiday releases before activating each independently. Preserve the active release on failed or conflicting imports, and leave activation unchanged on an identical replay. [Versioned Planning Evidence](../decisions/0004-planning-evidence.md)

## Verification

- Apply migrations to a clean disposable PostgreSQL database and exercise the relevant upgrade and recovery paths. Use the PostgreSQL major version selected in the Database Design.
- Regenerate sqlc bindings and verify the affected queries, constraints, transaction behavior, and concurrent writes.
- For import changes, verify activation, replay, and failure behavior against versioned fixtures.
