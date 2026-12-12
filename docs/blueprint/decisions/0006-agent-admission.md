---
status: accepted
date: "2026-11-27"
---

# Atomic Agent Admission and Usage Accounting

## Context and Problem Statement

New Agent Mode runs consume external model capacity. Concurrent starts and retries must respect queue capacity and preserve account and group allowances once daily accounting is active.

## Decision Drivers

- FUN-02 specifies daily defaults, retries and run limits.
- QUA-03 requires bounded provider usage and useful behavior during capacity limits.

See [Goals and Constraints](../system-design.md#1-goals-and-constraints).

## Considered Options

- Check the allowance and start in separate writes. Concurrent requests can oversubscribe the same allowance.
- Admit and charge in one transaction with retry identity and durable pending work. The decision survives a process failure and has a single authority.
- Use an independent quota service. It can centralize cross-system limits but needs coordination with run creation and adds an operational dependency.

## Decision Outcome

Admission atomically commits the run and pending proposal work with the workspace's current-run pointer. Authorize the actor before resolving a retry against the original admission, and refuse a reused identity with different inputs.

Introduce the counter relationship with the daily accounting schema. Once accounting is active, commit one charge atomically with each new run against the applicable account or group allowance for the Ho Chi Minh City calendar day. The counter reference remains nullable for pre-quota history and is required for new admissions after activation. Leave pre-quota runs uncharged and preserve the original mapping on retry, recovery and same-run regeneration.

Only administrators configure daily limits. The defaults are 5 individual runs per account and 10 shared runs per group.

## Consequences

- Parallel starts cannot overdraw an allowance or duplicate a run on retry. Each group allowance is shared and independent of individual allowances.
- Failure or cancellation after processing begins retains the charge. Exhausted allowances report when the local day resets.
- An admitted run waits in the durable work list when processing slots are occupied. A full work list can reject a new start before charging it. The executor's deployment setting controls processing concurrency independently of administrator-managed daily allowances and provider spending limits.

## Confirmation

FF-02 checks admission concurrency, retries and cancellation. With daily accounting active, it also checks single-charge behavior and the Ho Chi Minh City reset boundary. FF-04 checks provider spend ceilings. See [Evaluation and Architecture Checks](../system-design.md#8-evaluation-and-architecture-checks) for the planned verification.
