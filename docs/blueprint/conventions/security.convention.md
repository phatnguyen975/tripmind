# Security and Operations Conventions

## Scope and Sources

- Applies to all release units and operational boundaries. Follow the [system design](../system-design.md), [database design](../database-design.md), [technology stack](../tech-stack.md) and [authentication decision](../decisions/0010-jwt-access-and-refresh-rotation.md).

## Rules

- Keep credentials and tokens out of source, client bundles, logs and telemetry. Use separate environment credentials and least privilege.
- Authenticate and authorize each protected operation using current account and resource state. Apply the approved token lifecycle and CSRF protections at applicable boundaries.
- Validate and bound untrusted input; sanitize rich content on the backend before rendering. Do not treat model instructions as an authorization boundary.
- Minimize data sent to external providers. Exclude identifying participant information and sensitive data from model context and telemetry as required by the stack and system design.
- Emit structured, correlated logs and traces at meaningful boundaries. Redact sensitive data; do not use run IDs as metric labels.
- Bound costly work and provider usage; preserve durable work, lease and recovery rules in the system design.
- Record release artifact, configuration and dataset versions. Verify migration preconditions and recovery before rollout; monitor after deployment.

## Verification

- Review authorization, data flows, secrets, redaction and recovery paths. Exercise applicable security and operational failure cases in isolated environments.
- Apply configured secret scanning, vulnerability checks and telemetry verification.
