---
status: accepted
date: "2026-11-27"
---

# Transactional Schedule Acceptance

## Context and Problem Statement

Manual and Agent Mode schedule writes share rules and must preserve privacy and the last saved revision. Budget, membership, account or schedule changes can make a preview stale before a write commits.

## Decision Drivers

- FUN-01 requires one acceptance policy across modes and shared updates.
- QUA-01 requires accepted schedules to meet spending rules and protects shared revisions from duplicate saves and lost updates.

See [Goals and Constraints](../system-design.md#1-goals-and-constraints).

## Considered Options

- Validate a preview and write with last-writer-wins. A concurrent change can make the write invalid or overwrite an accepted revision.
- Hold a transaction across validation and external requests. It serializes decisions but makes locks depend on provider latency.
- Resolve evidence before the write and commit conditionally against the relevant versions. It keeps transactions short and provides explicit conflict handling.

## Decision Outcome

Use one backend acceptance boundary with a conditional transaction. Check current authority before resolving a Save replay, validate the exact submission outside the write transaction and commit only if the draft or saved revision, published input versions, current access and applicable limits still hold. Commit the accepted revision, warnings and Save identity together.

## Consequences

- A successful replay returns the existing result without duplicate visibility, and conflicting or invalid requests preserve the last accepted version.
- A concurrent edit or changed constraint can require revalidation or a refreshed submission. If current checked prices change the reviewed spending, return the revised estimate for review.
- Later budget changes can make an accepted schedule over budget and are shown as such without rewriting historical acceptance.

## Confirmation

FF-01 exercises competing updates, changes during Save, replay and the exact accepted spending. See [Evaluation and Architecture Checks](../system-design.md#8-evaluation-and-architecture-checks) for the planned verification.
