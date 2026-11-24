# Web Client Instructions

## Scope and Ownership

- **Scope:** `web/`
- **Ownership:** React single-page client, browser application shell, feature UI and web-owned component tests.
- **Public boundary:** Browser routes and accessible UI; HTTP interactions follow the shared OpenAPI contract.
- **Parent instructions:** [Root AGENTS.md](../AGENTS.md)

## Designs and Conventions

- [Technology Stack](../docs/blueprint/tech-stack.md) — approved web frameworks and tooling.
- [Global UI Design](../docs/blueprint/ui-design/README.md) — shared visual, responsive and accessibility rules.
- [Frontend Conventions](../docs/blueprint/conventions/frontend.convention.md) — state ownership, localization, accessibility and performance.
- [Codebase Design](../docs/blueprint/codebase-design.md) — feature-first structure and import direction.
- [OpenAPI Contract](../docs/contracts/openapi.yaml) — consumer-visible API shapes.

## Verified Operations

- `web-install` — install dependencies from `web/package-lock.json`.
- `web-dev-server` — start the Vite server used by browser tests.
- `web-format-check`, `web-lint`, `web-typecheck`, `web-unit-tests` and `web-build` — web quality and build checks.
- [Verified Environment](../environment.agenix.json)

## Scope Guardrails

- Keep app composition in `web/src/app` and capability behavior in `web/src/features`.
- Keep feature-neutral browser code in `web/src/shared`; avoid cross-feature private imports.
- Preserve Vietnamese and English localization, accessible interactions and responsive behavior.
- Do not add feature implementation or shared UI foundations without an approved feature task or design change.
- Never place credentials or server-only configuration in the browser bundle.
