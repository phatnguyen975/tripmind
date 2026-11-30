---
status: accepted
date: "2026-11-27"
---

# Staged Agent Context With Scoped Tool History

## Context and Problem Statement

Agent Mode proposes checked candidates, waits for creator confirmation and builds a schedule within shared limits. The backend must preserve that workflow across failures and changes in the model provider. Model context needs enough continuity for tool use while keeping prompts and costs bounded.

## Decision Drivers

- FUN-02 requires confirmation, valid tool use and cumulative limits across stages.
- QUA-01 requires authorization and spending rules to remain under backend control.
- QUA-02 requires reproducible evaluation and observable latency, token usage and cost.

See [Goals and Constraints](../system-design.md#1-goals-and-constraints).

## Considered Options

- **Full transcript.** Replay all prior turns for maximum continuity. This keeps outdated context and raises token cost and correlation risk across stages.
- **Independent requests.** Build each turn from only its current task and typed inputs. This simplifies recovery but can require the application to precompute every lookup or reconstruct the model's tool context.
- **Staged prompts with scoped history.** Carry forward structured checkpoints and retain matching tool messages within each stage. This preserves multi-turn lookups while honoring confirmation and keeping the context bounded.
- **Fixed-order tools with deterministic scheduling.** Use the model for candidate scoring and apply an algorithm for placement. This remains a viable fallback if tool-call quality or cost fails evaluation, and adds responsibility for the scheduling algorithm.

## Decision Outcome

Use an application-owned workflow and staged prompts with scoped tool history. The executor advertises stage tools, routes requests through the Agent Tool Gateway and returns each result using its call reference. The Model Adapter handles provider translation, short-lived continuation data and usage reporting.

Bind the adapter to a common API contract. Verify model tool continuation, structured output and usage for every configured endpoint through the same evaluation.

Keep the reusable prompt prefix stable within a stage. Enable provider caching according to its data handling terms, use explicit caches only for shared non-personal content when measured value justifies them, and preserve identical workflow behavior on cache misses.

## Consequences

- The application keeps one source of truth for run transitions, checkpoints, deadlines, authorization and tool budgets.
- Short prompts limit repeated work. Cache support and token accounting vary across providers, so compare measured cost and latency and represent missing cache data as unknown.
- A compatible model change can reuse the adapter through configuration. Each change requires compatibility checks and real-model evaluation.
- Revisit orchestration if measured tool quality, cost or workflow complexity justifies a different approach.

## Confirmation

FF-02 verifies the tool loop, recovery, progress and usage accounting. FF-03 checks real-model behavior and measured quality. See [Evaluation and Architecture Checks](../system-design.md#8-evaluation-and-architecture-checks) for the verification criteria.
