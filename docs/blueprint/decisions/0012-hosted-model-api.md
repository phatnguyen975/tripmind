---
status: accepted
date: "2026-11-27"
---

# Hosted Model API Integration

## Context and Problem Statement

TripMind uses hosted inference for Agent Mode, companion matching and scored evaluation. The selected API must support the planning tool loop and keep model configuration outside the workflow.

## Decision Drivers

- FUN-02 requires a real model with observable tool calls and bounded execution.
- QUA-02 requires comparable results and measurable usage.
- QUA-03 requires a qualified external service and controlled costs.

See [Goals and Constraints](../system-design.md#1-goals-and-constraints).

## Considered Options

- A provider-specific SDK exposes native request and usage features but needs a compatible integration for each different API.
- A common chat-completion protocol allows configuration changes for compatible endpoints and requires contract checks for exact model behavior.

## Decision Outcome

Use Gemini API through its OpenAI-compatible Chat Completions endpoint with `stream: false` for each turn. The Model Adapter owns HTTP translation and preserves the tool ordering, call references and continuation data required for the selected model. Load the endpoint, model identifier and secret reference from trusted deployment configuration.

## Consequences

- Compatible endpoints can share one adapter, and the workflow, authorization and validators remain unchanged.
- Verify account eligibility, application audience and permitted data use for evaluation and public deployment.
- Provider changes must pass the same tool, output and usage contract and the real-model evaluation before rollout.

## Confirmation

FF-02 checks message pairing, error handling and accounting against fake HTTP responses. FF-03 qualifies the exact model and hosted API on the published evaluation. See [Evaluation and Architecture Checks](../system-design.md#8-evaluation-and-architecture-checks).
