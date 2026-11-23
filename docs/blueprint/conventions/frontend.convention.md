# Frontend Conventions

## Scope and Sources

- Applies to the web client. Follow the [technology stack](../tech-stack.md) and [global UI design](../ui-design/README.md).

## Rules

- Use TypeScript types at component and data boundaries; validate untrusted external data before relying on it.
- Keep server state in TanStack Query; use local React state or Zustand for client-owned state. Do not maintain competing authoritative copies of server data.
- Use query keys that include inputs affecting the result; invalidate or update affected queries after mutations. Stop stage polling when it is no longer needed.
- Serialize refresh requests to avoid token rotation reuse; clear account-scoped cached data when the authenticated identity changes.
- Derive display values from existing state when practical. Use effects for synchronization with external systems and clean up subscriptions and timers.
- Fetch independent data concurrently where safe; defer heavy optional UI until needed. Measure before adding memoization.
- Present loading, empty, error and success states with an actionable next step where appropriate.
- Keep components focused on a clear responsibility. Use semantic HTML and the selected accessible primitives for interactive controls.
- Implement keyboard access, visible focus, accessible names and feedback, responsive mobile-first layouts, reduced motion, and both themes according to the global UI design.
- Provide Vietnamese and English text through localization resources; format dates and numbers for the active locale.
- Use React Hook Form and Zod for client feedback; backend validation remains authoritative.
- Render untrusted content safely. Do not expose secrets in client code or logs.
- Format with Prettier and apply ESLint and TypeScript checks using the project configuration.

## Verification

- Review component semantics, state ownership and localization. Check keyboard, focus, themes and responsive behavior in a browser.
- Apply configured lint, type and format checks; use component and browser tests where behavior warrants them.
