# TripMind — Web Application

TripMind's browser application uses React, TypeScript, Vite and Tailwind CSS. Run the commands in this guide from `apps/web/` with a Node.js version supported by `package.json`.

## Setup and Run

Use Node.js 24.16.0 or newer in the 24.x line, or Node.js 26 or newer. If you use nvm, run `nvm install` from this directory to install the exact version in `.nvmrc`.

```sh
npm ci
npm run dev
```

Vite prints the local address. Run `npm run build` to produce the static site in `dist/` and `npm run preview` to preview the build.

## Build Revision

A release build sets `VITE_APP_REVISION` to the full Git SHA it is built from (40 lowercase hexadecimal characters), `VITE_APP_BUILT_AT` to its build time in RFC 3339 UTC, such as `2026-12-19T12:20:00Z`, and optionally `VITE_API_VERSION` to the expected semantic API contract version (`major.minor.patch`, defaulting to `0.1.0`). All three follow the `GET /version` contract: `apiVersion` determines compatibility between independently deployed web and backend builds, while the web and backend commit SHAs remain visible in the footer details popover for tracing. On Cloudflare Pages, a build without `VITE_APP_REVISION` uses the commit in `CF_PAGES_COMMIT_SHA`, which the host sets, and the time of the build. Otherwise, unset values read as `dev` and no build time. A malformed value stops the app at startup with an error that names the setting.

## Checks

```sh
npm run format:check
npm run lint
npm test
npm run build
```

Vitest finds tests beside application code in `src/`. Testing Library renders components and MSW intercepts requests. Test-local handlers belong with their tests, and reused handlers belong in `tests/support/`.

Use `npm run test:watch` for local feedback, `npm run test:coverage` to inspect coverage and `npm run format` to apply Prettier formatting.

`tsconfig.app.json` covers browser source and colocated tests. `tsconfig.node.json` covers tool configuration and test infrastructure. `npm run build` checks both projects before bundling, and `npm run typecheck` runs the same check on its own.

Use `@/` for imports rooted in `src/`. Vite and Vitest read the alias from `tsconfig.app.json`.

## Browser Tests

```sh
npm run e2e:install
npm run e2e:test
npm run e2e:journeys
```

Playwright starts a local Vite server at `http://127.0.0.1:4173`. `npm run e2e:test` runs the `chromium` project (mocked browser suite in `tests/e2e/`, ignoring `tests/e2e/journeys/`) with axe for automated accessibility checks. `npm run e2e:journeys` requires Docker and Go: it starts a disposable PostgreSQL 18 container, the real Go API on loopback, an in-memory SMTP capture, and a controlled Google JWKS endpoint via `apps/backend/cmd/journeyharness`, runs the `journeys` Playwright project, keeps the backend log of the latest run in `journey-logs/backend.log`, and removes every resource on exit. The harness also enables Agent Mode with a scripted model provider on a reserved host, so no model request leaves the machine; journeys script its turns and interrupt runs through `tests/e2e/journeys/support/agentHarness.ts`. Add new full-stack journey specs under `tests/e2e/journeys/<feature>/` (for example `tests/e2e/journeys/accounts/`) using the helpers in `tests/e2e/journeys/support/journeyHarness.ts`.

For interactive browsing, run `npm run browser:install` and see `npm run browser -- --help` for Playwright CLI commands.

## Code Ownership

`src/app/` owns application composition. Keep feature code and its tests together under `src/features/` and shared styles and assets under `src/shared/`. See the [Codebase Design](../../docs/blueprint/codebase-design.md#react-web-application) for dependency boundaries and test placement.

The TripMind [wordmark](src/shared/assets/logo.svg) is available to application components. The [route mark](public/favicon.svg) is served as the browser favicon.
