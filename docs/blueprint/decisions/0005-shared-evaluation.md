---
status: accepted
date: "2026-11-23"
---

# Shared Agent Workflow for Web and Evaluation

## Context and Problem Statement

TripMind needs an evaluation runner that uses supplied data and requests, runs the real model, and produces plans and actual tool-call logs without relying on the deployed application or live forecasts (NFR-01–NFR-03).

## Decision Drivers

- **QUA-02:** Evaluate the same Agent Workflow and planning rules used by the product.
- **QUA-03:** Run evaluation independently with supplied inputs and isolated state.

See [system design drivers](../system-design.md#1-introduction-and-goals).

## Considered Options

1. **Shared workflow with a CLI adapter.** The Web API and CLI invoke the same backend application services, with different input and runtime adapters.
2. **Separate evaluation implementation.** Can be tailored to evaluation, but may diverge from the product workflow and rules.
3. **CLI calling the deployed Web API.** Reuses the product boundary, but couples evaluation to deployment availability and live environment configuration.

## Decision Outcome

**Decision.** Provide a CLI entry point in the backend codebase. The CLI and Web API invoke the same Agent Workflow, tools, calculator and validator through application services. The CLI uses supplied evaluation inputs and isolated state in its own runtime. Confirmation uses the shared workflow transition. The official evaluation specification governs how the runner supplies confirmation and serializes artifacts.

Run scored evaluation with a real model. Produce fresh `plans.jsonl` and `tool-log.jsonl` from the run, capturing actual tool-call evidence during execution with the shared Tool Gateway and recording backend checks separately by origin. The published scorer consumes these outputs.

### Consequences

- **Benefit:** Evaluation exercises the same planning behavior as the product without depending on the deployed application.
- **Trade-off:** Shared application boundaries and evaluation adapters must be maintained together.
- **Reproducibility:** Record the dataset, model, configuration and code version used. Real-model output can vary between runs.

## Confirmation

Planned checks FF-02 and FF-03 cover shared behavior, actual tool-call logging and real-model evaluation.
