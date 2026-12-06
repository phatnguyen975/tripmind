# FEAT-003 — API Contract Notes

This document maps the [approved behavior](spec.md) to the [OpenAPI contract](../../contracts/openapi.yaml). The path fragments under [`paths/groups/`](../../contracts/paths/groups/) own wire shapes, parameters, response codes, problem types and retry semantics.

## Operations

| Operation                                                                                            | Use                                                                                             |
| ---------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------- |
| [`GET /groups`](../../contracts/paths/groups/groups.yaml)                                            | The requester's groups, most recently joined first, with cursor pagination.                     |
| [`POST /groups`](../../contracts/paths/groups/groups.yaml)                                           | Create a group with the requester as organizer.                                                 |
| [`GET /groups/{groupId}`](../../contracts/paths/groups/group.yaml)                                   | Group view: name, members with availability, the group budget, own cap and effective cap.       |
| [`PATCH /groups/{groupId}`](../../contracts/paths/groups/group.yaml)                                 | Organizer renames the group or sets or changes the group budget.                                |
| [`PUT /groups/{groupId}/my-cap`](../../contracts/paths/groups/my-cap.yaml)                           | The requester sets, changes or clears their own personal cap.                                   |
| [`GET /groups/{groupId}/trip-participants`](../../contracts/paths/groups/trip-participants.yaml)     | Eligible participants, all selected by default, unavailable members and current limits.         |
| [`GET`, `POST`, `DELETE /groups/{groupId}/invitation`](../../contracts/paths/groups/invitation.yaml) | Organizer reads the link status, issues a replacement link or revokes the live link.            |
| [`POST /group-invitations/preview`](../../contracts/paths/groups/invitation-preview.yaml)            | Group name and member count for a usable token, with no membership change.                      |
| [`POST /group-invitations/acceptance`](../../contracts/paths/groups/invitation-acceptance.yaml)      | Explicit join. `201` for a new member, `200` with the unchanged membership for an existing one. |

Every operation requires the bearer access token and an active member account. Other accounts receive `403 access-denied`. A group that does not exist and a group the requester does not belong to both return `404 group-not-found`, so responses never reveal a group's existence. Non-organizers receive `403 organizer-required` for organizer operations. All responses, including problems, carry `Cache-Control: no-store`.

## Decisions

The stakeholder confirmed these interface choices on 2026-12-06.

- **Tokens stay out of URLs sent to servers.** Preview and join send the invitation token in a JSON body, so access logs and proxies never record it (spec NFR-002). Issuing a link returns the token only once.
- **Member identity.** `memberId` is the member's account identifier. FEAT-004 uses it to name the trip participants it records. It grants no access to the account or its profile.
- **No idempotency key for group creation.** On 2026-12-06, during the data step, the stakeholder removed the optional `Idempotency-Key` from `POST /groups` rather than add replay storage. Each successful create makes a new group; a retry after a lost response can create a second group with the same name.

## Client Responsibilities

- Build the shareable link from the issued token so that the token reaches the browser but not the web server, for example in a URL fragment. The UI step owns the exact route. Never log the token or send it in a query string.
- After a lost issue response, check `GET …/invitation` and issue again if needed. Retrying the issue always revokes the previous link.
- Show `invitation-unusable` without guessing the cause: expiry, revocation, replacement, an unknown token and a suspended organizer return the same problem. Ask the organizer for a new link.
- Use `limits.myCapVnd` for the requester's own cap and `limits.effectiveCapVnd` for the group's lowest active cap. Never attribute the effective cap to a member.
- Show members with `availableForTrips: false` and entries in `unavailableMembers` as unavailable, without a reason.
- Retry `PATCH`, `PUT …/my-cap`, `DELETE …/invitation` and joins freely. Do not resend `POST /groups` automatically; after a lost response, read the group list before creating again on the user's request. Honour `Retry-After` on `429` from preview and join.

## Planning Consumers

Itinerary Planning (FEAT-004) reads membership, eligibility, the group budget and each eligible member's personal cap through the Travel Groups module, not over HTTP, as the [System Design](../../blueprint/system-design.md#backend-component-view) and spec FR-010 describe. Individual caps never appear in HTTP responses. `GET …/trip-participants` is the member-facing starting point for selecting participants; planning rechecks eligibility and limits when it uses them.

## Open Items for Later Steps

- **Invitation expiry.** Resolved by the data step: `group_invitations.expires_at` is required. See D-02 in the [data impact](data-impact.md#d-02-invitation-links).
- **List order.** Resolved by the data step: the member's groups index is `(account_id, joined_at DESC, group_id)`. See [D-03](data-impact.md#d-03-group-list-index).
- **Invitation rate limits.** Preview and join are counted per account in PostgreSQL windows. See [D-04](data-impact.md#d-04-invitation-attempt-windows). Window length and thresholds belong to operational configuration (spec Technical Constraints).

## Conformance Map

| Behavior Coverage     | Contract Operations                                                                                                                                                                                                                      | Evidence to Collect During Build                                                                                                                                                       |
| --------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| AC-001–AC-003         | [Create](../../contracts/paths/groups/groups.yaml), [update](../../contracts/paths/groups/group.yaml)                                                                                                                                    | Trimmed names, empty and 61-character names rejected with `invalid-input` on `/name`, and no group created or renamed.                                                                 |
| AC-004                | [Update](../../contracts/paths/groups/group.yaml), [invitation](../../contracts/paths/groups/invitation.yaml)                                                                                                                            | `403 organizer-required` for each organizer operation by a member, with the name, budget and link unchanged.                                                                           |
| AC-005, AC-016        | [Create](../../contracts/paths/groups/groups.yaml), [acceptance](../../contracts/paths/groups/invitation-acceptance.yaml)                                                                                                                | `401` signed out and `403 access-denied` for pending, suspended, business and administrator accounts, with no group or membership written.                                             |
| AC-006–AC-011, AC-033 | [Invitation](../../contracts/paths/groups/invitation.yaml), [preview](../../contracts/paths/groups/invitation-preview.yaml)                                                                                                              | Default 7-day and 1- or 30-day expiry, `422` for other values, replacement and revocation under a controlled clock, status without a token, and one live link after concurrent issues. |
| AC-012–AC-015, AC-035 | [Preview](../../contracts/paths/groups/invitation-preview.yaml), [acceptance](../../contracts/paths/groups/invitation-acceptance.yaml)                                                                                                   | Preview without membership change, `201` join and `200` repeat with the cap kept, identical `404 invitation-unusable` bodies for every unusable case including a suspended organizer.  |
| AC-017, AC-018        | [Acceptance](../../contracts/paths/groups/invitation-acceptance.yaml)                                                                                                                                                                    | `409 group-full` at 20 members, and exactly one success for concurrent joins at 19 members.                                                                                            |
| AC-019–AC-022         | [Update](../../contracts/paths/groups/group.yaml), [my cap](../../contracts/paths/groups/my-cap.yaml)                                                                                                                                    | Bounds 1,000 and 1,000,000,000 accepted, 0, 999, negative, fractional and over-maximum amounts rejected, and `null` budget rejected with the budget unchanged.                         |
| AC-023–AC-025, AC-034 | [My cap](../../contracts/paths/groups/my-cap.yaml)                                                                                                                                                                                       | Set, change and clear of one's own cap, unknown `memberId` field rejected, administrator `403`, and both caps kept after concurrent changes by different members.                      |
| AC-026, AC-027        | [Group](../../contracts/paths/groups/group.yaml), [my cap](../../contracts/paths/groups/my-cap.yaml)                                                                                                                                     | Own cap and effective cap only, no other member's cap in any response body, and suspended members excluded from the effective cap.                                                     |
| AC-028, AC-029        | [Trip participants](../../contracts/paths/groups/trip-participants.yaml)                                                                                                                                                                 | All eligible members with `selectedByDefault: true`, the current limits, and a suspended member moved to `unavailableMembers` and back on reactivation.                                |
| AC-030–AC-032         | [List](../../contracts/paths/groups/groups.yaml), [group](../../contracts/paths/groups/group.yaml), [trip participants](../../contracts/paths/groups/trip-participants.yaml), [invitation](../../contracts/paths/groups/invitation.yaml) | Identical `404 group-not-found` for non-members and unknown groups, `403` for a suspended member, complete cursor traversal and `400 invalid-group-query` for `limit=0`.               |
| NFR-002               | All operations                                                                                                                                                                                                                           | `Cache-Control: no-store` on every response, and no token in status responses, logs or traces.                                                                                         |
