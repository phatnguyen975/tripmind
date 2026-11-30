# React Frontend Conventions

## Scope

These conventions apply to the TypeScript browser application built with React and Vite. Use the [Technology Stack](../tech-stack.md) for library choices, the [Global UI Design](../ui-design/README.md) for interaction and styling, and the [System Design](../system-design.md) for browser and API behavior.

## Rules

### Components and Types

- Name React components with PascalCase and custom hooks with the `use` prefix. Keep component definitions at module scope and call hooks unconditionally at the top level of components and hooks.
- Compose views from focused components with explicit props. Keep page-specific code near its owner and share components when their behavior and accessibility requirements are genuinely common.
- Use TypeScript types at component and data boundaries. Validate untrusted values at runtime before relying on their shape, and translate API data into view-specific values where needed.
- Use stable record identities as React keys for lists that can change order, including editable schedule stops. Keep local edits attached to the record they belong to.

### State and Data Fetching

- Keep transient UI state with its nearest common owner. Use React Router for navigation and for filters or selections that should be restored from the URL. Use TanStack Query for server state.
- Include every input that changes the response in the query key, including non-secret account scope where relevant. On sign-out or identity change, cancel and remove protected queries and ignore late results from the previous session. [TanStack Query Keys](https://tanstack.com/query/latest/docs/framework/react/guides/query-keys)
- Pass the TanStack Query cancellation signal to the request when fetching data. Keep temporary form and editor changes in their owning view until submitted. [TanStack Query Cancellation](https://tanstack.com/query/latest/docs/framework/react/guides/query-cancellation)
- After a mutation succeeds, update or invalidate affected queries from the server result. Wait for backend acceptance before presenting a draft save or schedule update as accepted. On a revision conflict, retain the editor's work and retrieve the current saved revision.
- Derive display values during render and handle user-initiated actions in event handlers. Reserve effects for external synchronization and clean up timers, listeners, and subscriptions. [React Effects](https://react.dev/learn/you-might-not-need-an-effect)

### Sessions and Run Progress

- Keep access tokens in memory. Use authenticated requests and a shared renewal path that serializes refresh across tabs. Return to sign-in when renewal fails. [Token Lifecycle](../decisions/0010-jwt-access-and-refresh-rotation.md)
- Use one authenticated fetch-based SSE stream for the active run view. Ignore older or duplicate status revisions and fetch checked results through ordinary reads. Close the stream when work pauses for confirmation, finishes, or the view closes.
- On reload or reconnect, read the latest saved status for the same run. If streaming is unavailable, poll with backoff only while work is active. After access renewal, reconnect to the same run. [Client Synchronization](../decisions/0007-client-synchronization.md)

### Forms and Interaction

- Use React Hook Form and Zod for client feedback. Preserve entries on failure, associate feedback with its fields, and handle safe field and form errors from the API. Backend validation determines acceptance.
- Build on semantic HTML, Radix primitives, and shared controls. Apply the Global UI Design's focus, labeling, mobile-first layout, theme, and status rules. Provide keyboard and single-pointer alternatives for drag actions.
- Give icon-only controls accessible names and keep focus visible. When table rows stack on narrow layouts, keep field labels visible, preserve header associations, and keep actions reachable without horizontal scrolling.
- Put visible copy, feedback, and accessible names in Vietnamese and English resources. Format values for the active locale while preserving the underlying currency and planning time zone semantics.
- Present loading, empty, error, and success states in context. Render rich text through the supported content schema and keep important errors and recovery actions visible.

### Rendering and Performance

- Use the approved design tokens through Tailwind and keep feature styling scoped to the owning view. Apply the active theme before the first render.
- Fetch independent data concurrently where useful. Defer heavy optional features such as maps or rich-text editors when they are outside the initial task, and measure before adding memoization.

## Verification

- Apply Prettier, ESLint, and TypeScript checks and verify that the Vite build succeeds.
- Check state ownership, stale requests, protected cache cleanup, form recovery, and run resumption after interruption. Exercise changed interactions with keyboard and touch, both themes and locales, and the viewport and accessibility checks in the Global UI Design.
