---
status: accepted
date: "2026-11-27"
---

# Shared Planning Core for Product and Evaluation

## Context and Problem Statement

Published evaluation requires fresh output from supplied planning fixtures while the web product uses authenticated users and current applicable evidence. The same planner behavior must remain measurable in both settings.

## Decision Drivers

- FUN-02 requires equivalent confirmation, tools and limits.
- QUA-02 requires repeatable input handling and unchanged official scoring.

See [Goals and Constraints](../system-design.md#1-goals-and-constraints).

## Considered Options

- Drive evaluation through the deployed web API. It exercises transport but depends on live services and account state.
- Implement a separate planner in the runner. It isolates runs but allows tools, limits and acceptance behavior to drift.
- Invoke a shared planning core through isolated adapters. It exercises the same behavior and keeps evaluation input and credentials separate.

## Decision Outcome

Make the CLI a separate entry point using the application's planner, Model Adapter, Agent Tool Gateway and deterministic rules. Supply isolated state and the published input fixtures, including weather and holiday coverage, through adapters, and apply the same confirmation transition. Use a real model for scored cases and fake dependencies for unit and contract checks.

## Consequences

- Production state and live forecasts are absent from the evaluation path.
- Verify parity at the adapter boundary and export only fresh results and actual calls in the published formats. Run the published scorer unchanged.
- Recorded model and configuration identify comparable runs, while real-model results can vary across repetitions.

## Confirmation

FF-02 verifies behavior parity, and FF-03 runs the unchanged scorer on fresh plans and tool logs. See [Evaluation and Architecture Checks](../system-design.md#8-evaluation-and-architecture-checks) for the planned verification.
