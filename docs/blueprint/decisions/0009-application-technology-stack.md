---
status: accepted
date: "2026-11-27"
---

# Go, React and PostgreSQL for TripMind

## Context and Problem Statement

The API, planning executor and evaluation runner share the backend rules. The web client needs an accessible editor, while concurrent schedule writes, quotas and work claims need transactional storage.

## Decision Drivers

- QUA-01 requires current authority and consistent state under failure.
- QUA-03 requires a maintainable deployment and recoverable operation.

See [Goals and Constraints](../system-design.md#1-goals-and-constraints).

## Considered Options

- Go with Gin, React and PostgreSQL supports a single backend release and explicit SQL transactions across authoritative state.
- TypeScript across browser and server shares language tooling and would replace the Go runtime for the backend and evaluation runner.
- A document store with conditional writes supports isolated updates, but the adopted relationships and cross-record transactions fit a relational store directly.

## Decision Outcome

Use Go with Gin for HTTP and one Go codebase for the backend and evaluation runner. Use React, TypeScript and Vite for the browser application. Use PostgreSQL with pgx, sqlc and Goose for explicit transaction handling, typed queries and controlled migrations.

## Consequences

The project maintains Go and TypeScript toolchains and verifies generated queries against migrations. The same PostgreSQL installation supports scheduling consistency and recoverable planning work.

## Confirmation

FF-01 checks transactional integrity and FF-02 exercises work claims and recovery with PostgreSQL. See [Evaluation and Architecture Checks](../system-design.md#8-evaluation-and-architecture-checks).
