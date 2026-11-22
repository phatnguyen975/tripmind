---
status: accepted
date: "2026-11-23"
---

# Stage-Controlled Agent with Model-Directed Tools

## Context and Problem Statement

Agent Mode must propose places, wait for the creator's confirmation, and then generate a schedule. The model needs access to checked data and calculations, while the backend enforces permissions, confirmed choices, validation and run limits (FR-06–FR-09, CON-01–CON-03).

## Decision Drivers

- **FUN-02:** Enforce the confirmation checkpoint and preserve confirmed choices.
- **QUA-01:** Keep authorization, spending and schedule validation under backend control.
- **QUA-02:** Ground proposals in checked data and record actual tool calls for evaluation.
- **QUA-04:** Bound tool calls, processing time and repair rounds.

See [system design drivers](../system-design.md#1-introduction-and-goals).

## Considered Options

1. **Stage-controlled workflow with model-directed tools.** The backend controls stages and permits the model to request relevant tools within each stage.
2. **Single autonomous agent loop.** The model directs a broader flow. Enforcing the human checkpoint, confirmed choices and durable recovery requires additional controls around that loop.
3. **Code-orchestrated fallback.** Backend code collects inputs in a fixed order and schedules algorithmically; a real model scores places and proposes the day frame. CON-04 permits this alternative, but it requires its own implementation and evaluation.

## Decision Outcome

**Decision.** Use a stateful backend coordinator for recommendation, candidate confirmation and schedule generation, followed by bounded validation and repair. Within each model stage, the model may request permitted tools. A backend gateway validates each request, derives identity from trusted context and executes authorized operations.

Persist the confirmed selection before generation. Every agent-generated or repaired schedule must include pinned places and exclude removed places. The backend checks model output structure before independently calculating spending and validating the schedule. The creator may override those choices by manually editing the draft before Save.

Enforce one cumulative budget of 12 tool calls and 90 seconds of processing across the run, excluding the wait for confirmation, and at most two repair rounds. Resume preserves the consumed budget. Changing the original trip inputs after confirmation starts a new run and requires a new confirmation.

### Consequences

- **Benefit:** Stages make the user checkpoint, tool access and business authority explicit while allowing the model to request relevant data.
- **Trade-off:** Multiple model turns can increase latency and cost. Backend orchestration must persist state and handle failed or stale responses.
- **Limits and failure:** If a limit is reached, return the best available draft with a red warning; if no draft exists, report the failure and limit warning. A draft still requires final backend validation at Save. Missing evidence or infeasible confirmed choices cannot be silently bypassed.
- **Evolution:** Compare measured tool-call validity, plan quality, latency and cost. If necessary, evaluate the permitted code-orchestrated fallback without weakening confirmation, validation or limits.

## Confirmation

Planned checks FF-01 and FF-02 cover tool authorization, confirmation, schema validation, run limits and recovery. FF-03 covers real-model evaluation.
