---
status: accepted
date: "2026-11-23"
---

# Use JWT Access and Refresh Tokens with One Signing Secret

## Context and Problem Statement

TripMind APIs need authenticated requests, while browser clients need to remain signed in across reloads. Account suspension must block further product use, and refresh-token theft must be detectable. The backend is a Go modular monolith that issues and validates tokens. The design keeps authentication simple while separating access-token and refresh-token use (FR-01, FR-20–FR-22, QUA-01).

## Decision Drivers

- **QUA-01:** Enforce authentication, current account eligibility, role and resource authorization at the backend boundary.
- **FR-20:** Protect API access and resource ownership using authenticated identity.
- **FR-22:** Suspension prevents sign-in and product use while retaining account data.

## Considered Options

- One HS256 secret for both access and refresh JWTs with distinct validation profiles.
- Separate HS256 secrets for access and refresh JWTs.
- Asymmetric signing with a private signing key and public verification key.

## Decision Outcome

**Decision.** Use HS256 with one high-entropy backend secret to sign access and refresh JWTs. Use distinct token types, audiences, required claims and validation paths. Access JWTs are short lived. Refresh JWTs are rotated on use and represented in PostgreSQL by a stored digest, token-family identity, expiry and consumption/revocation state. Reuse of a consumed refresh token revokes its family. Check account eligibility on protected requests so suspension takes effect immediately. Hash local passwords with bcrypt using the Go `golang.org/x/crypto/bcrypt` package. Use `github.com/golang-jwt/jwt/v5` for JWT handling.

### Consequences

- **Benefit:** One signing secret and two backend packages keep initial setup small while supporting distinct access and refresh token behavior.
- **Cost/Trade-Off:** Access validation checks current account eligibility, and refresh operations require transactional state in PostgreSQL. Signing-secret rotation affects both token types.
- **Risk/Uncertainty:** Browser token storage and transport policy must be specified in the authentication contract. Concurrent refresh attempts must be serialized by the client to avoid triggering reuse detection.

### Confirmation

The design is recorded in system design §8.1 and the backend stack in `tech-stack.md`. Scaffold verifies JWT validation and refresh rotation with security tests and an isolated PostgreSQL database.

## Pros and Cons of the Options

### One HS256 Secret

- **Good:** Smallest key-management setup for a single backend that issues and validates both token types.
- **Bad:** Compromise or rotation of the secret affects both token types, so strict token typing and coordinated rotation are required.

### Separate HS256 Secrets

- **Good:** Limits a signing-key compromise to one token type and permits separate rotation.
- **Bad:** Adds secret configuration and rotation paths without a current separate issuer or verifier boundary.

### Asymmetric Signing

- **Good:** Other services can verify tokens without receiving signing authority.
- **Bad:** There is no separate resource-server boundary in the current single-backend deployment, so key-pair management adds setup without an immediate need.
