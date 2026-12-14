---
status: accepted
date: "2026-11-27"
---

# Managed Hosting and Provider Boundaries

## Context and Problem Statement

The browser, backend executor and transactional state need distinct hosting capabilities. Public HTTPS, provider limits and recovery constrain a free-tier deployment.

## Decision Drivers

- QUA-01 requires current authority and consistent state under failure.
- QUA-03 requires a maintainable deployment and recoverable operation.

See [Goals and Constraints](../system-design.md#1-goals-and-constraints).

## Considered Options

- Serve the browser and API from one backend service to simplify origin handling, accepting a cold start for the entire site.
- Serve static assets from an edge host and send API and SSE requests directly to one backend. This keeps static delivery independent and requires explicit origin configuration.
- Deploy a separate worker or proxy progress through a serverless frontend function, adding another execution boundary to verify.

## Decision Outcome

Serve the static browser bundle from Cloudflare Pages, qualify a single Render service for the API and executor, and keep authoritative data in Neon PostgreSQL. Use sibling hosts under a shared site for browser and API traffic. Send account emails from a personal Gmail account through Gmail API using OAuth 2.0 Authorization Code Flow with offline access.

Use direct backend SSE and recover through saved status reads. Consume hosted inference through the configured API. Verify provider terms, usable capacity and cost before public release.

## Consequences

Static assets remain reachable when the backend is cold. Idle compute, restore limits and provider quotas require measurement, and deployment depends on a controlled domain and usable HTTPS stream delivery.

## Confirmation

FF-04 verifies hosted HTTPS, stream delivery, cold starts, restoration, public email delivery and spend ceilings. See [Evaluation and Architecture Checks](../system-design.md#8-evaluation-and-architecture-checks).
