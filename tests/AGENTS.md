# Repository Test Instructions

## Scope and Ownership

- **Scope:** `tests/`
- **Ownership:** Repository-level live API contract tests, manual Postman collections and Playwright browser journeys.
- **Public boundary:** The running backend, OpenAPI contract and browser application.
- **Parent instructions:** [Root AGENTS.md](../AGENTS.md)

## Designs and Conventions

- [Test Strategy](../docs/blueprint/test-strategy.md) — test levels, boundaries and evidence.
- [Codebase Design](../docs/blueprint/codebase-design.md) — test ownership and repository layout.
- [Security Conventions](../docs/blueprint/conventions/security.convention.md) — credentials, data and isolation.
- [API Contract Guide](../docs/contracts/README.md) — contract ownership and commands.
- [Test Guide](README.md) — setup and test commands.

## Verified Operations

- `openapi-validate` and `openapi-lint` — validate the API contract.
- `api-contract-tests` — run live provider conformance against a local backend.
- `e2e-tests` — run browser journeys; CI covers Chromium, Firefox and WebKit.
- `change-detector-tests` — verify CI flow selection.
- `backend-postgres-integration` — see backend/AGENTS.md for database coverage.
- [Verified Environment](../environment.agenix.json)

## Scope Guardrails

- Keep provider contract tests in `tests/contract` and Postman collections in `tests/api`.
- Keep browser journeys in `tests/e2e` and use the configured Playwright projects.
- API collection runs are manual and not currently in CI. Use an explicit local or isolated test base URL.
- Never run API, browser or database experiments against production or shared datasets.
- Use synthetic fixtures and keep credentials and generated reports out of tracked source.
