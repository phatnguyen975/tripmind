---
status: accepted
date: "2026-11-27"
---

# Token Authentication and Resource Authorization

## Context and Problem Statement

TripMind must enforce current role, account eligibility and resource access for browser requests over HTTPS. Account suspension must block existing access as well as new sign-ins.

## Decision Drivers

- QUA-01 requires current authority and consistent state under failure.
- QUA-03 requires a maintainable deployment and recoverable operation.

See [Goals and Constraints](../system-design.md#1-goals-and-constraints).

## Considered Options

- Signed access tokens authenticate requests while a server-side refresh grant supports renewal and revocation.
- Opaque browser sessions look up a server-managed session on each request. They simplify session revocation and avoid a separate access credential.
- Self-contained tokens without current-state checks leave a suspended account able to use a previously issued credential until it expires.

## Decision Outcome

Use short-lived signed access tokens and revocable refresh grants. Verify access tokens locally and read current account eligibility, role and resource permissions for protected requests. Apply role-based access control to role permissions and check ownership, group membership and other resource-specific rules separately.

The backend checks the same authority for progress stream events. Sign-in, renewal and credential revocation use server-managed state.

## Consequences

Local token verification avoids looking up a session to identify the requester, while suspension and resource authorization still depend on current state. Refresh rotation, expiry and revocation add implementation work compared with a single opaque session. The signed credential gives the browser an explicit API access boundary across HTTPS.

## Confirmation

FF-01 verifies role and ownership decisions, expired access, invalid refresh grants and account suspension. FF-02 verifies progress stream revocation. See [Evaluation and Architecture Checks](../system-design.md#8-evaluation-and-architecture-checks).
