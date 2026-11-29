# TripMind — Web Application

TripMind's browser application uses React, TypeScript, Vite and Tailwind CSS. Run the commands in this guide from `apps/web/` with a Node.js version supported by `package.json`.

## Setup and Run

Use Node.js 24.16.0 or newer in the 24.x line, or Node.js 26 or newer. If you use nvm, run `nvm install` from this directory to install the exact version in `.nvmrc`.

```sh
npm ci
npm run dev
```

Vite prints the local address. Run `npm run build` to produce the static site in `dist/` and `npm run preview` to preview the build.

## Checks

```sh
npm run format:check
npm run lint
npm run typecheck
npm test
npm run test:coverage
npm run e2e:install
npm run e2e:test
```

Vitest finds tests beside application code in `src/`. Testing Library renders components and MSW intercepts requests. Test-local handlers belong with their tests, and reused handlers belong in `tests/support/`.

Use `npm run test:watch` for local feedback and `npm run format` to apply Prettier formatting.

`tsconfig.app.json` covers browser source and colocated tests. `tsconfig.node.json` covers tool configuration and test infrastructure. `npm run typecheck` checks both projects.

Use `@/` for imports rooted in `src/`. Vite and Vitest read the alias from `tsconfig.app.json`.

Playwright starts a local Vite server for the Chromium suite in `tests/e2e/`. Keep browser fixtures with that suite and use axe for automated accessibility checks. For interactive browsing, run `npm run browser:install` and see `npm run browser -- --help` for Playwright CLI commands.

## Code Ownership

`src/app/` owns application composition. Keep feature code and its tests together under `src/features/` and shared styles and assets under `src/shared/`. See the [Codebase Design](../../docs/blueprint/codebase-design.md#react-web-application) for dependency boundaries and test placement.

The TripMind [wordmark](src/shared/assets/logo.svg) is available to application components. The [route mark](public/favicon.svg) is served as the browser favicon.
