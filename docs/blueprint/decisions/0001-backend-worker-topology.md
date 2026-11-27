---
status: accepted
date: "2026-11-27"
---

# Modular Backend With an In-Process Planning Executor

## Context and Problem Statement

Agent processing can last longer than a normal request, and the creator may pause before confirming. The service must survive restarts and serve an initial user base of roughly 1,000 on a free-tier deployment.

## Decision Drivers

- FUN-01 requires a consistent Save across planning, account and group facts.
- FUN-02 requires durable progress across an interactive pause and process loss.
- QUA-03 limits the number of independently operated services.

See [Goals and Constraints](../system-design.md#1-goals-and-constraints).

## Considered Options

- Synchronous HTTP execution reduces moving parts but binds model latency and timeout recovery to a browser request.
- A modular backend with a bounded executor and durable datastore work list separates request latency from processing and shares one release.
- A separately deployed worker, with datastore claims or broker delivery, improves isolation and independent capacity at additional hosting and coordination cost.

## Decision Outcome

Use one modular backend process with a Planning Executor pool. The pool processes runs concurrently up to a limit set by deployment configuration.

The API commits pending work before signaling the executor. The executor claims work when capacity is available and checks the durable work list on startup or after a missed signal. Expiring claims and version checks prevent stale results from being committed.

## Consequences

- One transactional datastore supports run recovery and schedule authority without an external broker.
- An idle or restarting host pauses execution until the backend runs again, and the API and executor share resources.
- Increase concurrency using measured queue wait, processing latency, backend capacity and provider quota headroom.
- Move the executor into a separate process if measured contention or hosting lifecycle prevents the single process from meeting delivery checks. The API and worker can still exchange work through the datastore, and a separate broker is justified only by a measured limitation of that approach.

## Confirmation

FF-02 checks bounded concurrent execution, pending work and stale claims. FF-04 measures cold starts, saturation and recovery. See [Evaluation and Architecture Checks](../system-design.md#8-evaluation-and-architecture-checks) for the planned verification.
