---
status: accepted
date: "2026-11-23"
---

# Transactional Schedule Acceptance

## Context and Problem Statement

Both planning modes require backend validation before Save. Group members can also update a saved schedule. Concurrent edits, budget changes or access changes can make a previously validated schedule stale before it is committed (FR-04, FR-11–FR-16, FR-20).

## Decision Drivers

- **FUN-01:** Share calculation and validation across planning modes and scopes.
- **QUA-01:** Prevent unauthorized, invalid or conflicting schedule writes.
- **QUA-03:** Keep the acceptance boundary understandable and testable.

See [system design drivers](../system-design.md#1-introduction-and-goals).

## Considered Options

1. **Shared validation with conditional transactional commit.** Validate the candidate against authoritative inputs, then commit only if relevant state still matches.
2. **Preflight validation with last-write-wins.** Simpler writes, but concurrent changes can invalidate the result or silently overwrite another edit.
3. **Locks across validation and external requests.** Can serialize competing writes, but holds locks during unpredictable provider latency and increases contention.

## Decision Outcome

**Decision.** Use one backend schedule acceptance boundary for Save and Update. Authenticate and authorize the actor, then resolve any successful Save replay before checking the expected revision and draft state. The same key with a different payload conflicts. For a new write, check the expected revision and required confirmation, then recalculate spending and validate the exact submitted schedule.

Obtain required external evidence outside the write transaction. Commit the accepted schedule only if the relevant schedule, access and spending constraint versions remain valid. If they change, reject the stale write or revalidate against current state. Commit the schedule and successful Save idempotency result atomically.

### Consequences

- **Benefit:** Both planning modes use the same rules, and conflicting or invalid writes do not replace the saved schedule.
- **Trade-off:** Relevant state needs version checks. A contested write may require the user to refresh or the backend to revalidate.
- **Recovery:** A repeated successful Save returns the existing result without publishing a duplicate. Authorization is checked before returning it.
- **Scope:** A later budget change can make a saved schedule over budget; the product must surface that status. A later Update must pass validation again.

## Confirmation

Planned check FF-01 covers authorization, Save replay, validation failures and concurrent changes.
