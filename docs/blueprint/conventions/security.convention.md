# Security and Operations Conventions

## Scope

These conventions apply to application trust boundaries, credentials, telemetry, and releases. Follow the [System Design](../system-design.md), the [Database Design](../database-design.md), and the [Token Lifecycle](../decisions/0010-jwt-access-and-refresh-rotation.md).

## Rules

### Access and Secrets

- Keep secrets in protected runtime and CI configuration. Exclude them from source and browser bundles. Use separate credentials for each environment and grant only the privileges each service or job needs.
- Authenticate protected operations and check current account eligibility, role, and resource access. Apply the same authority to protected reads, writes, and stream delivery.
- Follow the token lifecycle for rotation, revocation, cookie scope, and trusted-origin checks. Allow only configured browser origins and use HTTPS in deployed environments.

### Untrusted Data and Providers

- Validate and bound untrusted input before using it. Validate supported rich-text content before storage and render it through the supported schema.
- Send providers only the authorized data needed for the operation. Use run-local participant references and remove identifying information from approved model inputs, including free text. Treat user, provider, and third-party text as data and exclude promotions from planning context.
- Route all model tool calls through the gateway for authorization, schema validation, and budget checks. Configure provider spending limits and bound expensive operations independently of executor concurrency.

### Telemetry and Release

- Use structured logs and traces across application and provider boundaries. Record safe operation outcomes and correlate planning evidence with the run ID. Use bounded metric labels and keep run IDs out of those labels.
- Exclude secrets, credentials, raw prompts and responses, and restricted personal data from telemetry. Keep product evidence required for recovery and stop reports in its authorized store.
- Record the deployed revision and applicable data and configuration versions. Verify migration preconditions and recovery, then monitor the deployed service and the planning latency objective.

## Verification

- Exercise access revocation, unauthorized requests, malformed input, and provider limits in isolated environments. Inspect logs and traces for redaction and correlation.
- Run the selected secret and vulnerability checks. Verify release health, alert delivery, and the applicable rollback or forward-recovery path before release.
