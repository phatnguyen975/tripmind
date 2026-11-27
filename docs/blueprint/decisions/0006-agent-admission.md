---
status: accepted
date: "2026-11-27"
---

# Atomic Agent Admission and Usage Accounting

## Context and Problem Statement

New Agent Mode runs consume an account or group allowance and external model capacity. Concurrent starts and retries must preserve a shared allowance and make costs predictable.

## Decision Drivers

- FUN-02 specifies daily defaults, retries and run limits.
- QUA-03 requires bounded provider usage and useful behavior during capacity limits.

See [Goals and Constraints](../system-design.md#1-goals-and-constraints).

## Considered Options

- Check the allowance and start in separate writes. Concurrent requests can oversubscribe the same allowance.
- Admit and charge in one transaction with retry identity and durable pending work. The decision survives a process failure and has a single authority.
- Use an independent quota service. It can centralize cross-system limits but needs coordination with run creation and adds an operational dependency.

## Decision Outcome

Commit one charge and one pending run atomically against the applicable account or group allowance for the Ho Chi Minh City calendar day. Authorize the actor and resolve a matching retry against the original admission before charging, and refuse a reused identity with different inputs.

Only administrators configure daily limits. The defaults are 5 individual runs per account and 10 shared runs per group.

## Consequences

- Parallel starts cannot overdraw an allowance or duplicate a run on retry. Each group allowance is shared and independent of individual allowances.
- Failure or cancellation after processing begins retains the charge. Exhausted allowances report when the local day resets.
- An admitted run waits in the durable work list when processing slots are occupied. A full work list can reject a new start before charging it. The executor's deployment setting controls processing concurrency independently of administrator-managed daily allowances and provider spending limits.

## Confirmation

FF-02 checks concurrency, retries, cancellation and the Ho Chi Minh City reset boundary. FF-04 checks provider spend ceilings. See [Evaluation and Architecture Checks](../system-design.md#8-evaluation-and-architecture-checks) for the planned verification.
