---
status: accepted
date: "2026-11-27"
---

# JWT Access and Opaque Refresh Tokens

## Context and Problem Statement

The API uses short-lived signed access tokens and revocable refresh grants. For protected requests, the backend checks current account eligibility, role permissions and access to the requested resource. The same backend issues and verifies access tokens.

## Decision Drivers

- QUA-01 requires current authority and consistent state under failure.
- QUA-03 requires a maintainable deployment and recoverable operation.

See [Goals and Constraints](../system-design.md#1-goals-and-constraints).

## Considered Options

- JWT access with a random opaque refresh token gives renewal one stored source of truth.
- JWT access and refresh tokens add a second signed credential while rotation and reuse detection still require stored state.
- Asymmetric access signing separates issuer and verifier privileges when distinct services require verification keys.

## Decision Outcome

Use short-lived JWTs signed with `HS256` for API access. Require `HS256` and validate the issuer, audience, expiry and access-token type.

Generate opaque refresh tokens with a cryptographically secure random source. Store only their digests alongside grant, token family and expiry information.

Consume a refresh token and issue its successor atomically. Retain consumed token digests for reuse detection until the family expires. Reuse revokes the family, and the browser serializes renewal across tabs.

If a renewal response is lost and the successor cannot be recovered, the browser returns to sign-in.

Keep access tokens in browser memory and send them in the `Authorization` header, including on the SSE request opened with `fetch`. The backend delivers refresh credentials through a host-only cookie with `Secure`, `HttpOnly` and `SameSite=Strict` scoped to the renewal surface and requires a trusted origin on cookie-authenticated operations.

Use `Argon2id` for new password hashes and bound concurrent password verification within the backend memory budget.

## Consequences

Rotating the access signing key requires a controlled verification overlap or reauthentication. Logout revokes the refresh grant and clears browser credentials. Account suspension blocks existing access through the backend's current-state check.

[JWT Best Current Practices](https://www.rfc-editor.org/rfc/rfc8725.html) · [Refresh Rotation Guidance](https://www.rfc-editor.org/rfc/rfc9700.html) · [Password Storage Guidance](https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html)

## Confirmation

`FF-01` checks token validation, renewal, replay, browser origin constraints and suspension. `FF-02` checks stream authentication and revocation. See [Evaluation and Architecture Checks](../system-design.md#8-evaluation-and-architecture-checks).
