# Shared Engineering Conventions

## Scope

These conventions apply to all TripMind release units. Use domain names from the [Domain Model](../domain-model.md) and apply the boundaries in the [System Design](../system-design.md) and the tools in the [Technology Stack](../tech-stack.md).

## Rules

### Naming and Readability

- Name variables, functions, and types for their domain meaning and purpose. Use consistent names for the same concept; prefer established language idioms and abbreviations when they remain clear in context.
- Organize each function around a coherent responsibility. Separate distinct stages with blank lines, and keep closely related statements together.
- Extract a named function when it clarifies an independent operation or removes meaningful duplication. Keep control flow and side effects easy to follow, and avoid unnecessary indirection.
- Prefer descriptive names and explicit conditions over unexplained abbreviations, positional values, or compact expressions that obscure intent. Let the formatter govern indentation and mechanical layout.

### Ownership and Dependencies

- Name each module for the capability it owns. Expose a small public interface and access other modules through their application contracts.
- Keep business rules independent of transport, storage, telemetry, and provider libraries. Assemble concrete dependencies at entry points and pass them explicitly.
- Keep initialization explicit. Load and validate configuration before accepting work, and give each component only the settings it uses.

### Changes and Failure Handling

- Use the same domain terms for the same concepts across code, interfaces, and documentation. Keep translations and display formatting at presentation boundaries.
- Give each state change one authoritative owner. Document the units, time zone, or revision whenever a value would otherwise be ambiguous across a boundary.
- Handle failures where the caller has enough information to decide how to recover. Preserve useful context and record a failure once at the boundary responsible for reporting it.
- Change the source of generated artifacts and regenerate the affected outputs. Use the selected formatters and keep unrelated formatting outside the change.
- Record compatible toolchain and dependency versions in the applicable manifests and lockfiles. Keep documented verification commands consistent across local development and CI.

## Verification

- Review ownership, dependency direction, configuration validation, and failure handling.
- Run the applicable formatting, linting, and build checks. Regenerate affected artifacts and check that the output matches its source.
