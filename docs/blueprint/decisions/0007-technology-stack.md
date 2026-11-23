---
status: accepted
date: "2026-11-23"
---

# Select Go and React Technology Stacks

## Context and Problem Statement

TripMind needs a maintainable implementation for its Modular Monolith, browser client and evaluation CLI. PostgreSQL transactions, durable planning work, reliable model integration, shared evaluation behavior and a consistent team toolchain are material constraints. The product proposal allows technology selection. This decision records the proposed implementation stack for review (QUA-01–QUA-04).

## Decision Drivers

- **QUA-01:** Preserve backend authority for authorization, calculation, validation and schedule acceptance.
- **QUA-02:** Run production and evaluation through the same Agent Workflow and record actual model and tool activity.
- **QUA-03:** Keep deployment and operations practical for the initial release while retaining clear boundaries for evolution.
- **QUA-04:** Support bounded concurrent worker execution and measurable operational behavior.

## Considered Options

1. Go with Gin for the backend and React with TypeScript and Vite for the browser client.
2. TypeScript with NestJS for the backend and React with TypeScript and Vite for the browser client.
3. Java with a Spring-based backend and React with TypeScript and Vite for the browser client.

## Decision Outcome

**Decision.** Use Go with Gin for the backend and evaluation CLI, and React with TypeScript, Vite and Tailwind CSS for the web client. Use PostgreSQL through `pgx` and `sqlc`, with Goose for versioned SQL migrations. Keep the API and bounded worker in one Render process. Deploy the client as a Vercel static application. Use explicit provider adapters for model, weather, holiday, email and object storage integrations.

### Consequences

- **Benefit:** One backend language supports the API, durable worker and evaluation entry point. Explicit SQL supports review of transactional and concurrency-sensitive operations.
- **Cost/Trade-Off:** The team maintains Go and TypeScript toolchains. sqlc requires authored SQL and generated code to be kept aligned with migrations.
- **Risk/Uncertainty:** Free service limits, real-model latency and provider quotas can affect operational behavior and must be measured against the approved quality targets.
- **Evolution:** Provider adapters and the Modular Monolith boundary permit changing providers or separating the worker without changing domain rules.

### Confirmation

Review the proposed choices against the architecture and product requirements before acceptance. During scaffold, verify supported versions, compatibility, deployment behavior, model tool calling, migration execution and telemetry delivery.

## Pros and Cons of the Options

### Go with Gin and React with TypeScript

- **Good:** Supports a single backend process for HTTP, bounded work and evaluation. PostgreSQL access uses explicit transactions and generated typed queries.
- **Bad:** The team works across Go and TypeScript and maintains SQL query definitions.

### TypeScript with NestJS and React with TypeScript

- **Good:** Shares a language and package ecosystem across client and server.
- **Bad:** Requires care to keep server framework concerns separate from domain and durable worker behavior.

### Java with Spring and React with TypeScript

- **Good:** Mature server ecosystem and strong relational persistence support.
- **Bad:** Adds a separate language and framework ecosystem without a requirement that offsets the setup and maintenance cost.
