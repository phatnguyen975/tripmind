---
status: accepted
date: "2026-11-23"
---

# Modular Monolith with an In-Process Planning Worker

## Context and Problem Statement

TripMind needs cohesive business boundaries for accounts, places, groups, planning and community features. Agent planning includes external model calls and a human confirmation pause. Its state and Save decisions must remain consistent across retries, restarts and concurrent actions. The initial deployment should be practical on a free web service, while allowing the worker to move to a separate process if needed.

## Decision Drivers

- **FUN-01:** Share planning rules across modes and scopes.
- **FUN-02:** Preserve a durable, confirmation-gated agent workflow.
- **QUA-01:** Protect authorization and schedule consistency.
- **QUA-03:** Keep deployment and change manageable.
- **QUA-04:** Bound background work and resource consumption.

See [system design drivers](../system-design.md#1-introduction-and-goals).

## Considered Options

1. **Modular Monolith with an in-process worker.** One backend codebase and application release. HTTP requests and bounded background work run in the same process. The worker claims durable work from the application store.
2. **Modular Monolith with a separate worker process.** The same application code runs API and worker roles separately, allowing independent scaling and failure isolation. It adds a second runtime to operate and may incur additional hosting cost.
3. **Independently deployed services and broker.** Services can be scaled or released independently but add distributed coordination, deployment and recovery complexity to cross-module workflows.
4. **Synchronous request-only planning.** Avoids a worker, but ties model execution and recovery to an HTTP request despite variable provider latency and the human pause.

## Decision Outcome

**Decision.** Use a Modular Monolith organized by business capability. Each module owns its business rules and data and exposes an application interface to other modules.

Apply Clean Architecture dependency direction. Domain rules are independent of frameworks and infrastructure. Application use cases coordinate domain behavior and define ports for external capabilities. Inbound Web API and CLI adapters invoke use cases. Outbound adapters implement ports for storage and external services. The runtime wires these components together.

Initially run a bounded planning worker in the backend process, using the same application services as the API. Persist work and checkpoints in the transactional store. Use leases, revision fencing and idempotent transitions to protect recovery and concurrent execution. Do not hold a transaction open during a model call.

### Consequences

- **Benefit:** One backend release and shared business rules reduce operational and coordination overhead. Local development can run the backend and worker together against a cloud database.
- **Trade-off:** Worker and API share compute and failure fate. Bound worker concurrency and observe API latency, queue age and resource usage.
- **Sleep and restart:** The initial hosting service may sleep after inactivity or restart. A sleeping process performs no background work. When the service is active again, eligible work can resume from a durable checkpoint. Cold start and interrupted or ambiguous external calls must remain visible in evidence and must not reset run limits.
- **Evolution:** When measured contention, availability or independent scaling warrants it, run the same worker as a separately configured process from the same codebase. Preserve work ownership, fencing, idempotency and input contracts. A broker is a later choice, not a prerequisite.

## Confirmation

Planned checks FF-01 and FF-02 cover consistency, replay and stale worker results. FF-04 covers runtime recovery.
