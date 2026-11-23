---
status: accepted
date: "2026-11-23"
---

# Agent Run Admission and Daily Quotas

## Context and Problem Statement

Agent runs consume model resources. Individual users and groups need predictable daily limits, including when requests are retried or started concurrently. Per-run execution limits and provider spending controls also apply (FR-09, FR-15, NFR-07–NFR-08).

## Decision Drivers

- **FUN-02:** Admit Agent Runs without creating duplicates on retry.
- **QUA-04:** Bound usage and spending across individual and group planning.

See [system design drivers](../system-design.md#1-introduction-and-goals).

## Considered Options

1. **Separate individual and shared group quotas.** Limit each account's Individual runs and each group's combined Group runs.
2. **Per-member quota for all runs.** Simple to attribute to an actor, but does not bound a group's combined usage.
3. **Group quota based on member count.** Adapts to group size, but usage grows with membership rather than a fixed group limit.

## Decision Outcome

**Decision.** Default to 5 Individual runs per account and 10 Group runs per group per day. An administrator can configure both limits. The Group quota is shared by the group's members and independent of Individual quotas. Reset both at the start of each calendar day in `Asia/Ho_Chi_Minh`.

Atomically admit a new run and consume one quota slot. An idempotent retry or resume of the same run does not consume another slot. A run that fails or is cancelled after processing starts retains its charge. Reject admission when the applicable quota is exhausted.

Apply actor-scoped admission throttling across groups in addition to daily quotas. Bound worker concurrency, per-run execution and provider spending independently. Rate limits for sign-in and other sensitive endpoints apply separately.

### Consequences

- **Benefit:** Concurrent group usage is bounded without multiplying the allowance by member count.
- **Trade-off:** A failed run can consume a slot, including during provider failures.
- **Operation:** Restrict quota configuration to administrators and monitor quota changes, rejections, failures and model spending. Review quota values and endpoint limits against observed usage and cost.

## Confirmation

Planned check FF-02 covers administrator authorization for configuration, concurrent admission, idempotent retries and quota accounting. FF-04 covers operational monitoring.
