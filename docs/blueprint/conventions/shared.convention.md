# Shared Engineering Conventions

## Scope and Sources

- Applies to all release units. Follow the [system design](../system-design.md) and [technology stack](../tech-stack.md).

## Rules

- Name modules for their owned domain capability; keep public surfaces small and explicit.
- Keep dependencies directed inward. Access another module through its application contract, not its private storage or internals.
- Compose concrete adapters at application boundaries; pass dependencies explicitly. Avoid initialization with hidden I/O or mutable global state.
- Validate configuration at startup and supply it to its owner. Keep secrets and environment-specific values outside source and build artifacts.
- Handle failures where recovery can be decided. Preserve useful context and avoid silently discarding errors or repeatedly logging the same propagated failure.
- Treat generated artifacts as derived: change their source and regenerate them; do not edit generated output as the source of truth.
- Use the selected language formatters and linters; keep unrelated formatting changes out of a change.

## Verification

- Review module ownership, dependency direction, public surfaces and error handling.
- Use static analysis, formatting and generated-output consistency checks where configured.
