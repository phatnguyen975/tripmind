# Paired Agent and Manual Time-to-Valid-Save Study (`TS-11`, `FEAT-007-T08`)

This procedure measures elapsed server time from `planning_started` to the first `save_accepted` across ten requests planned in both **Agent Mode** and **Manual Mode** (`FR-007`, `NFR-005`, `AC-014`, `FEAT-004 NFR-003`).

## Prerequisites

- Isolated application environment (PostgreSQL seeded with checked data and verified calendars, Go API, and web client at the candidate revision).
- Synthetic member accounts only; do not record real names, emails, personal caps, or free text in retained event evidence.
- Qualified model configured on the backend for Agent Mode.

## Protocol

1. Select **ten fixed requests** (`r01`–`r10`) representative of the planning workload.
2. Run each request in **both modes** using fresh isolated sessions and **alternate which mode runs first** across the ten pairs (`agent` first on odd pairs, `manual` first on even pairs).
3. Include normal user interaction, review, proposal confirmation (in Agent Mode), draft edits, intermediate rule violations, and rejected Saves until the first valid Save is accepted (`save_accepted`).
4. Retain any failed or incomplete attempts alongside the session events.
5. Export each session's server-recorded `planning_events` (`planning_started`, `draft_edited`, `inputs_changed`, `violations_observed`, `save_rejected`, `save_accepted`) into a study JSON file in `.agenix/` with this shape:

```json
{
  "pairs": [
    {
      "requestId": "r01",
      "firstMode": "agent",
      "agent": {
        "mode": "agent",
        "events": [
          {
            "kind": "planning_started",
            "createdAt": "2026-12-19T08:00:00.000Z"
          },
          { "kind": "save_accepted", "createdAt": "2026-12-19T08:02:30.000Z" }
        ],
        "failedAttempts": 0
      },
      "manual": {
        "mode": "manual",
        "events": [
          {
            "kind": "planning_started",
            "createdAt": "2026-12-19T08:10:00.000Z"
          },
          { "kind": "draft_edited", "createdAt": "2026-12-19T08:12:00.000Z" },
          {
            "kind": "violations_observed",
            "createdAt": "2026-12-19T08:12:30.000Z",
            "rules": ["travelGap"]
          },
          { "kind": "save_accepted", "createdAt": "2026-12-19T08:15:00.000Z" }
        ],
        "failedAttempts": 0
      }
    }
  ]
}
```

## Verification

Run the unit tests for the verifier:

```text
node --test apps/web/tests/e2e/manual/paired-planning-time.test.mjs
```

Score a recorded 10-pair study JSON file:

```text
node apps/web/tests/e2e/manual/paired-planning-time.mjs .agenix/paired-study.json
```

### Qualification Bar (`NFR-005`, `AC-014`)

- All **10** pairs are present with alternating `firstMode` and no duplicate `requestId`.
- Every pair has a valid `planning_started` → first `save_accepted` elapsed time in **both** modes. Any missing timing marks the comparison **incomplete** and exits `1`.
- The **median** of the ten `agentSeconds / manualSeconds` ratios is **≤ 0.5**.
