# Moments Integration — Evidence Record and Retained-Log Review

This record supports **FEAT-012-T06.9** (an integration evidence record and a review of retained logs and traces) under the parent ticket [#471](https://github.com/phatnguyen975/tripmind/issues/471). It covers FEAT-012-T06.9-AC-01 (the evidence record) and FEAT-012-T06.9-AC-02 (the log and trace review).

> **Confidentiality Rule:** Never record passwords, access tokens, refresh cookies or credentials in this file. Use synthetic accounts only. Where a scan finds sensitive content, record the pattern, the count and the artifact location, never the value.

## Candidate

- **Tested revision:** `870d0ca` on `feat/FEAT-012-T06-moments-integration`, plus one change that was not yet committed when the checks ran: `apps/web/tests/e2e/journeys/publishing/moments-content-safety.spec.ts` (7 insertions, 4 deletions) waits for the publish response before reloading. The backend, the contracts and every other file were those of `870d0ca`. The commit that adds this record also adds that test change, so the revision that contains both is the commit of this record.
- **Date:** 2026-12-11.
- **Scenario:** the Moments journeys of FEAT-012-T06.1 to T06.7, the live OpenAPI conformance test with the Moments Postman scenario (T06.5, T06.6), and the keyboard and VoiceOver run of T06.8.

## Environment and Handoffs

| Handoff                | What was used                                                                                                                                                                                                                                  |
| ---------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Browser                | Chromium 159.0.8154.6, headless, driven by Playwright 1.65.1 on Node.js 26.5.0, one worker. The T06.8 run used Chrome 158.0.8127.108.                                                                                                          |
| Web application        | The Vite dev server on `127.0.0.1:4173`, calling the API directly.                                                                                                                                                                             |
| Go HTTP                | The production handler (`bootstrap.NewHandler`) over loopback HTTP, built with Go 1.26.5. The journey harness (`cmd/journeyharness`) runs it as a process. The live contract test runs it in the test process.                                 |
| PostgreSQL             | A disposable `postgres:18` container, server version 18.7 (`PG_VERSION=18.7-1.pgdg13+5`), started for each run by the harness or the test and removed afterwards.                                                                              |
| FEAT-001 sessions      | Real sign-in and renewal over HTTP: 64 `POST /accounts/session` and 82 `POST /accounts/session/renewal` in the journey log. The 22 renewals answered `401` are signed-out page loads with no session cookie.                                   |
| FEAT-010 status change | The journey of T06.4 calls the administrator's HTTP routes `POST /admin/accounts/{id}/suspension` and `/reactivation` (2 each in the log), then reads the feed, a post and comments as the affected member, a reader and a signed-out visitor. |
| OpenAPI and Postman    | The pinned OpenAPI contract through the live conformance test, and the Moments Postman collection through Postman CLI 1.93.1 against the in-process server.                                                                                    |
| Operating system       | macOS 26.6.2, Docker 27.4.0.                                                                                                                                                                                                                   |

Not used: a hosted environment (Neon, Render, Cloudflare Pages), a real email provider, or any external service. Moments call none.

## Check Outcomes

### Journeys (T06.1 to T06.7)

Command: `npm run e2e:journeys -- publishing/` from `apps/web/`. Result: **18 passed in 1.8 minutes**, one worker. The same folder had also passed once earlier with the same result after the test change.

| Spec                             | Tests | Ticket      | Covers                                                                       |
| -------------------------------- | ----- | ----------- | ---------------------------------------------------------------------------- |
| `moment-authoring.spec.ts`       | 1     | T06.1       | AC-001 publish, AC-027 edit, AC-021 withdraw                                 |
| `reactions-and-comments.spec.ts` | 1     | T06.2       | AC-005 like, AC-006 comment, AC-007 delete a comment                         |
| `signed-out-feed.spec.ts`        | 1     | T06.3       | AC-012 sign-in prompt, AC-016 reads without a session                        |
| `suspension-visibility.spec.ts`  | 1     | T06.4       | AC-023 and AC-024 suspension and reactivation through the FEAT-010 HTTP path |
| `moments-interactions.spec.ts`   | 4     | T06.7 AC-01 | names, states, focus return, announcements (UI-AC-001, 002, 006, 007, 008)   |
| `moments-layout.spec.ts`         | 6     | T06.7 AC-02 | layout, language, theme, touch and reduced motion at 11 widths               |
| `moments-content-safety.spec.ts` | 4     | T06.7 AC-03 | unsafe content refused, pasted markup cleaned, markup shown as text          |

### Live contract and Postman (T06.5, T06.6)

Command, from `docs/contracts/`: `go -C ../../apps/backend test -tags integration,livecontract -count=1 -v ./tests/integration/publishing/ -run '^TestLiveContracts$' -args -postman`. Result: **PASS in 19.96 seconds**. The subtests `conformance`, `denied_writes` (6), `rejected_requests` (4), `replays` (3) and `postman` all passed. Postman CLI reported **77 requests with 0 failed and 246 assertions with 0 failed**.

### T06.8 keyboard and VoiceOver run

Recorded in [`moments-journeys-sign-off.md`](./moments-journeys-sign-off.md). The keyboard-only rows passed. The VoiceOver rows read a caption, not audio, and several are Partial.

### Not run

The whole journeys suite of other features, the mocked end-to-end suite, the full Go test suite and the web unit tests were not run for this record. They run in CI.

## Evidence Locations

| Artifact                           | Location                                                                                                                                               |
| ---------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Journey specs and support          | `apps/web/tests/e2e/journeys/publishing/` and `apps/web/tests/e2e/journeys/support/moments.ts`, `momentsBrowser.ts`                                    |
| Live contract test                 | `apps/backend/tests/integration/publishing/live_contract_test.go`                                                                                      |
| Postman collection                 | `docs/contracts/tests/api/publishing/moments.postman_collection.json`                                                                                  |
| T06.8 record                       | `apps/web/tests/e2e/manual/moments-journeys-sign-off.md`                                                                                               |
| Retained journey backend log (raw) | Not in the repository. Kept on the verifier's machine in the session scratchpad as `t069/backend.log`, 41,730 bytes, sha256 prefix `0d180ad09ca7908a`. |
| Live contract output (raw)         | Not in the repository. `t069/livecontract.out`, 118,057 bytes, sha256 prefix `8005699070783a8b`.                                                       |
| Journey run output                 | Not in the repository. `t069/journeys3.out`, sha256 prefix `b6681d1f0321682a`.                                                                         |

The raw files hold only synthetic, non-sensitive data, as the review below shows. They are kept outside the repository because they are run output.

## Retained-Log and Trace Review (T06.9-AC-02)

### What exists to review

- **Backend logs.** The application writes an access line for each request (time, status, duration, client address, method and path) and four static error messages for failures. It logs no request or response body, header or query string, and the routes carry only identifiers.
- **Traces.** The backend configures **no tracer**. OpenTelemetry appears in `go.mod` only as an indirect dependency of the test container library, and no Go file imports it. There are no backend traces to review. This is a **verification gap**, recorded as the manual procedure requires.
- **Browser traces.** Playwright keeps a trace only for a failed test (`trace: "retain-on-failure"`). The passing runs left none. One earlier run failed once (see the findings), and its trace was removed when the next run cleaned `test-results/`, so it was not reviewed.

### Method

1. Ran the 18 journeys against a harness started with `--log-file` outside `test-results/`, so the log survived (see finding 3).
2. Scanned `backend.log` (389 lines: 385 access lines and 4 error lines) and the live contract output (access lines for 268 further requests) for the patterns below.
3. **Checked every pattern against a control file** that contains a planted example of each. The first version of the non-ASCII pattern failed this control, so it was replaced with a byte-level pattern and re-run.

### Scan results

| Pattern (what it looks for)                                                         | `backend.log`        | Live contract output                    |
| ----------------------------------------------------------------------------------- | -------------------- | --------------------------------------- |
| Email address (`@`)                                                                 | 0                    | 0                                       |
| JWT (`eyJ…`)                                                                        | 0                    | 0                                       |
| `Bearer` or `Authorization`                                                         | 0                    | 0                                       |
| `password` or `secret`                                                              | 0                    | 15 (see below)                          |
| Cookie or refresh token                                                             | 0                    | 0                                       |
| `Idempotency` header                                                                | 0                    | 0                                       |
| Opaque string of 40 or more characters                                              | 0                    | 22 (see below)                          |
| Non-ASCII text (moment or comment text, names)                                      | 0 (only `µ` of `µs`) | none beyond box drawing, tabs and emoji |
| Synthetic display names                                                             | 0                    | 316 (see below)                         |
| Moment or comment words                                                             | 0                    | not applicable                          |
| Markup or probe host (`<img`, `<script`, `onerror`, `javascript:`, `probe.example`) | 0                    | 0                                       |
| `displayName` field                                                                 | 0                    | 0                                       |
| Request or response body (`body=`, `payload`, `content=`)                           | 0                    | not applicable                          |
| Query string in a path                                                              | 0                    | not applicable                          |

The hits in the live contract output are false positives, each checked by reading the lines: the Gin route table printed at start-up (`[GIN-debug] POST /accounts/password-recovery …`, which also contains the module path `phatnguyen975`, matching the name pattern), the names of Go subtests, the Postman "Test SessionID" of the CLI run (a run identifier, not a session), and tabs and emoji in the container library's lines.

**Positive control for the log itself:** the journey log holds 29 comment writes, 31 moment publishes and 31 likes by route, so a clean scan is not an empty log.

### Failure paths present in the retained logs

- **Journey log:** `401` (22, signed-out renewals), `404` (7, withdrawn or missing posts), `422` (11, the unsafe content of T06.7), and the `500` lines below.
- **Live contract run:** `400` (5), `401` (28), `403` (20, not-author and denied roles), `404` (38), `409` (11, stale edit and reused key), `415` (1) and `422` (15).

None of those lines carries user content, a name, an address or session material.

### Findings

1. **No forbidden personal fields, session material or user content** in the retained logs, on success or failure paths. Moment and comment text, display names, emails, tokens, cookies and idempotency keys never appear.
2. **A client that cancels a request gets a `500` and an `ERROR` line.** The journey log has 8 `500` responses. Four are `GET /posts/{id}/comments` with the log line `public read authentication failed` and `error="context canceled"`. They come from `PublicAuthority` (`internal/httpapi/public_authority.go`), which treats any lookup failure, including a cancelled request context, as an internal error. The browser cancels a request when a test reloads or navigates while it is in flight. The other four are `GET /accounts/me/interests` (a FEAT-001 route) with no log line, so their cause is not established, but the timing matches the same pattern. No user data is logged. The effect is operational: cancelled requests inflate error counts and log noise. **Open for the owner of `PublicAuthority`; no product code was changed.**
3. **`npm run e2e:journeys` does not retain the backend log.** The launcher passes `--log-file` under `apps/web/test-results/journeys/`, and Playwright empties `test-results/` when it starts, so the file is deleted while the harness keeps writing to it. The review above needed a harness started by hand with a log path outside that folder. **Open.** Setting a different log path in `run-journeys.mjs` would fix it.
4. **No backend traces exist.** This is the verification gap named above.
5. **A flaky test was found and fixed.** The unsafe link journey of T06.7 reloaded the page before the publish response arrived, so it failed in the first run and passed in the next. It waits for the `201` now. The fixed spec passed 6 repeated runs and the whole folder twice.

## Pending Manual Evidence

- **T06.8:** a person listening to a screen reader. The T06.8 record lists the Partial rows and was closed on the assignee's instruction without that pass.
- **Human review of this record.** The scan and the reading of the lines were done by Claude. The ticket names an Engineering reviewer responsible for privacy and release-verification evidence. **Reviewer and date: Pending.**
- **Hosted release environment:** the log handling, the shared-cache behavior at the edge and the privileges of the application role are not checked outside the local isolated environment.
- **Backend tracing:** a tracer or an agreed statement that none is wanted.
