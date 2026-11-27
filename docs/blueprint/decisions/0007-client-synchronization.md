---
status: accepted
date: "2026-11-27"
---

# SSE Progress and Versioned Schedule Writes

## Context and Problem Statement

Agent runs continue after Start or candidate confirmation returns. Creators need timely progress and a way to resume viewing after reload. Shared schedules need to reject edits based on an obsolete revision.

## Decision Drivers

- FUN-01 requires authorized, conflict-safe schedule updates.
- FUN-02 requires visible run progress and recoverable state.
- QUA-03 requires bounded hosting overhead and reliable delivery under interruption.

See [Goals and Constraints](../system-design.md#1-goals-and-constraints).

## Considered Options

- **Polling.** Short requests recover current state on ordinary HTTPS hosting. Frequent polling reduces delivery delay at the cost of more reads while work is unchanged.
- **Server-Sent Events.** A one-way stream sends progress immediately after a persisted change. It requires authorization, reconnect handling and a host that can flush and sustain connections. [Server-Sent Events standard](https://html.spec.whatwg.org/multipage/server-sent-events.html)
- **WebSockets.** A bidirectional stream supports interactive sessions. This adds connection management for actions already handled by HTTPS requests.

## Decision Outcome

Use authenticated SSE for active Agent Mode progress. The backend emits versioned statuses after saving them, and an authenticated status read retrieves the latest snapshot on reconnect or when streaming is unavailable. While recovering through status reads, the browser polls with backoff only while work remains active.

Deliver backend milestones and fetch checked results through ordinary reads. Use expected revisions for shared schedule writes and keep versioned public asset caching independent of protected status delivery.

## Consequences

- Progress changes reach active viewers promptly. The latest saved status is enough to recover a run view, so the system needs no event history for replay.
- The backend must cap active streams, close idle or unauthorized streams and protect normal request capacity. The deployment must verify proxy flushing, timeouts and recovery through status reads.
- Provider response streaming and browser progress delivery operate independently. Incomplete model output remains in the backend until it can be validated.

## Confirmation

FF-01 verifies authorization and stale edits. FF-02 checks status recovery and revocation, while FF-04 measures delivery delay, active connection limits and fallback request load. See [Evaluation and Architecture Checks](../system-design.md#8-evaluation-and-architecture-checks).
