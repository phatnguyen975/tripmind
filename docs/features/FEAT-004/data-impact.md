# FEAT-004 — Data Impact

> **Status:** Approved  
> **Owner:** TripMind  
> **Revision:** 1  
> **Last Updated:** 2026-12-07

## Scope and Baseline

FEAT-004 is the first feature to write Itinerary Planning data. It creates and writes these tables:

- `planning_sessions`;
- `schedules`, `schedule_revisions`, `schedule_participants`, `schedule_stops` and `schedule_stop_options`;
- `planning_calendar_uses`;
- `schedule_save_requests`;
- a new `planning_events` table.

It reads `accounts` for eligibility, and `travel_groups` and `group_memberships` through the Travel Groups module. It also reads checked releases, places, opening periods, holiday hours, priced options and travel legs, and holiday calendar releases. It writes none of those. Hourly rain forecasts come from Open-Meteo and are cached in process, not stored, except as evidence on accepted revisions. The browser stores nothing new.

| Evidence               | Revision                                   | Finding                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| ---------------------- | ------------------------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Integrated Repository  | `00082b6d6fd53c35bbcf49fb9e3fe55f7e87a25f` | Migrations `00001`–`00008` create checked planning data, accounts, travel groups and personal place activity. No planning table exists, so `00009` is the next free number. Group writes take the account row `FOR SHARE` and then the group row `FOR UPDATE`. The importer takes the exclusive advisory lock `(1414547780, 0)` for checked data and `(1414547780, <year>)` for a calendar year. [Migrations](../../../apps/backend/db/migrations/) |
| Behavior Baseline      | `e2b0a97673396cb20cd2b09a492d030b460d6d8f` | Spec revision 2 defines sessions, drafts, the shared rules, Save with creator-scoped keys, over-budget status, planning events and the unavailable-release behavior. [Behavior](spec.md)                                                                                                                                                                                                                                                            |
| API Baseline           | `e13fc97b7f9752e72288280b49d109a1c0348a90` | Defines the planning operations, revision-checked writes, `estimateDigest`, the order of Save checks, `civilDate` and retired facts from the most recently published release. [API Notes](api-contract.md)                                                                                                                                                                                                                                          |
| Shared Database Design | `00082b6d6fd53c35bbcf49fb9e3fe55f7e87a25f` | [Itinerary Planning](../../blueprint/database-design.md#itinerary-planning) defines the session, schedule, evidence and replay tables. It has no session creation time, no open-session limit, no event table and no Save lock order. Its draft document still names a preview release, and its schedule list index orders by `updated_at`. This assessment amends the design; see [Model Changes and Rollout](#model-changes-and-rollout).         |
| Parallel Work          | `origin` at the integrated revision        | No open pull request and no remote branch other than `main`. No competing migration or planning design change exists.                                                                                                                                                                                                                                                                                                                               |
| Forecast Provider      | Open-Meteo documentation, read 2026-12-07  | `forecast_days` defaults to 7 and allows up to 16. `precipitation_probability` is in percent and describes the **preceding** hour. Probabilities come from ensembles at about 27 km. Times follow the requested `timezone`. The free tier allows under 10,000 calls per day for non-commercial use under CC-BY 4.0. [Docs](https://open-meteo.com/en/docs), [Terms](https://open-meteo.com/en/terms)                                                |

The Agenix Artifacts and CI Orchestration runs passed on the integrated revision.

**Limits:** The probes below ran on disposable PostgreSQL 18.7 containers (`postgres@sha256:64c8b0d31e4ab6ea665e8426ea406a94bf52de3c05b3a4a8bf713704eefa9328`). They used sketch tables and a probe routine, not a migration or the backend. No container published a port, and none kept a volume. Concurrency cases used two sessions each. The probes did not cover Neon, role privileges, query plans, representative data volume, the live Open-Meteo service or the evaluation code.

## Data Impact

| Requirement / Source                     | Operation and Data                                                                                                                                                                                                                                                                                                                                                                              | Disposition                                                                                                                                                                      |
| ---------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| BR-001, BR-016, FR-012 · Access          | Read `accounts.role = 'member'` and `status = 'active'` for the session account first. Scope every session query by `creator_id`. A session of another creator and a missing session both return no row.                                                                                                                                                                                        | Supported as is.                                                                                                                                                                 |
| FR-001, BR-002–BR-006, BR-022 · Start    | Take the account row `FOR SHARE`. For a group, read membership and the budget through Travel Groups. Then take the per-creator advisory lock, count the creator's open sessions and insert the session with `input_revision = 1`, `draft_revision = 1`, the request document, an empty draft and `created_at = updated_at = now()`. Write the `planning_started` event in the same transaction. | New `created_at` column and open-session rule in [D-02](#d-02-session-documents-and-creation-time) and [D-03](#d-03-open-session-limit). Probe P1.                               |
| FR-002, FR-003 · Revision-checked writes | One `UPDATE … WHERE id = $1 AND creator_id = $2 AND state = 'open' AND draft_revision = $3` (or `input_revision` for `PATCH`) advances the revision and `updated_at`. When no row returns, a follow-up read classifies the result as not found, closed or stale. A `PATCH` that removes a participant also advances `draft_revision`. Write the edit event in the same transaction.             | Supported by the primary key. Rule in [D-04](#d-04-revision-checked-writes). Probe P2.                                                                                           |
| FR-003 · Introduced references           | Compare the submitted draft with the stored one. Check each introduced place and option against the active release before the update, without a publication lock.                                                                                                                                                                                                                               | Supported as is. A release activation between the check and the update stores a reference that is retired immediately, which the draft keeps and reports anyway, as in FEAT-005. |
| FR-004 · Open sessions                   | Keyset page on `(updated_at DESC, id)` for the creator's open sessions. Cancel with a conditional update to `state = 'cancelled'`.                                                                                                                                                                                                                                                              | Supported by the partial index `planning_sessions(creator_id, updated_at DESC, id) WHERE state = 'open'`.                                                                        |
| FR-003, BR-011 · Retired facts           | For a place or option that the active release no longer contains, read display facts from the `checked_places` or `priced_options` row of the most recently published release that contains it.                                                                                                                                                                                                 | Supported by `checked_places_place_idx (place_id)` and `priced_options_option_idx (option_id, place_id)`. Rule in D-02.                                                          |
| FR-005, FR-011 · Evaluation              | Load the session, the active checked release facts for the draft's places and options, the travel legs, the calendar releases for each covered civil year and the cached forecast. Read the group budget and the eligible participants' caps through `GroupPlanning`. Call the pure Schedule Rules. Nothing is stored.                                                                          | Supported as is. Forecast handling in [D-09](#d-09-forecast-evidence-and-cache).                                                                                                 |
| FR-006, FR-013, BR-017 · Save            | Validate outside the transaction. Then, in one transaction, take the locks in the order of [D-05](#d-05-save-transaction-and-lock-order), recheck everything and insert the schedule rows.                                                                                                                                                                                                      | Lock order in D-05, digests in [D-06](#d-06-digests), row mapping in [D-07](#d-07-accepted-schedule-rows). Probes P3–P7, P9 and P10.                                             |
| BR-018, FR-008 · Save replay             | After the session lock, read `schedule_save_requests` by `(actor_id, save_key)`. Insert the mapping with `ON CONFLICT DO NOTHING`. If no row is returned, roll back and retry the whole transaction once, which then resolves to replay or `409`.                                                                                                                                               | Supported by the primary key `(actor_id, save_key)`. Probes P3, P4b and P4c.                                                                                                     |
| FR-009, BR-019 · Saved schedules         | Individual schedules by `creator_id` with no group, and group schedules of groups where the viewer is an eligible member. Both are ordered by `(created_at DESC, id)`. Read the current revision's participants, stops and options, and the facts from its accepted release.                                                                                                                    | Index change in [D-08](#d-08-schedule-list-and-budget-status).                                                                                                                   |
| FR-010, BR-020, BR-021 · Budget status   | For each distinct group on a page, read the current budget and the caps of eligible members through `GroupPlanning`. Compare them with the accepted participant estimates. The cap applies only to recorded participants who are currently eligible. Return no cap value.                                                                                                                       | Computed on read in D-08. Probe P12.                                                                                                                                             |
| FR-014, NFR-003 · Planning events        | Insert `planning_events` rows in the same transaction as start, input changes, draft edits and accepted Save. Record rejected Saves in a separate transaction after the decision. Record violations once per revision pair.                                                                                                                                                                     | New table in [D-10](#d-10-planning-events). Probe P11.                                                                                                                           |
| FR-015 · Unavailable release             | Check for an active `checked_releases` row before start, a starting place change, an introduced reference, evaluation and Save. Lists, reads, cancellation and saved schedules don't read the active release.                                                                                                                                                                                   | Supported as is.                                                                                                                                                                 |
| NFR-002, BR-021 · Privacy and retention  | Sessions, drafts, schedules, estimates, caps recorded at acceptance and events are restricted data. Caps recorded at acceptance are never selected by member-facing queries. Drafts are kept after Save.                                                                                                                                                                                        | Retention in [D-11](#d-11-retention-and-privacy).                                                                                                                                |

**Release activation and acceptance.** Save takes the shared publication locks first and then rechecks the active versions. An import waits for any Save in progress, and a Save started during an import waits for it to finish (probe P10). Draft writes and evaluations take no publication lock, because their result is not an acceptance.

## Model Changes and Rollout

The shared Database Design is amended on this branch, as FEAT-003 and FEAT-005 did. The amendment is approved with this assessment. Every change belongs to FEAT-004's first planning migration, so no existing data needs conversion.

### D-01 First Planning Migration

- **Before and After:** No planning table existed. Migration `00009` creates the tables listed under Scope and Baseline, with their keys, checks, scoped foreign keys and the deferred current-revision foreign key. The implementation confirms that `00009` is still free before merging. It omits the Agent Mode columns: `planning_sessions.current_run_id` and `draft_run_id`, and `schedule_revisions.originating_run_id`. FEAT-006 adds them together with `agent_runs` and their scoped foreign keys. `planning_sessions` declares `UNIQUE (id, creator_id)` now for later run admission. This step adds no migration file; the first implementing ticket writes `00009`.
- **Consumers and Compatibility:** FEAT-004 writes all the tables. FEAT-006 reuses sessions, drafts and Save, FEAT-011 references accepted stops, and FEAT-014 adds revisions. Adding nullable columns later is compatible.
- **Owner and Prerequisites:** FEAT-004. It requires migrations `00001`–`00008`.
- **Rollout and Recovery:** The previous application version ignores these tables, so rolling back the application is safe. Dropping them is reversible only while they hold no member data. After the first real session, recovery is forward only.
- **Decision and Integration:** Approved with this assessment. Probe P7 shows that a schedule and its first revision commit together only within one transaction, through the deferred foreign key.

### D-02 Session Documents and Creation Time

- **Before and After:**
  - **Creation time:** `planning_sessions` gains `created_at timestamptz NOT NULL`, the planning start that SC-04 measures from.
  - **Request document:** `{"v": 1, "days": [{date, opensAtMinute, closesAtMinute}], "startingPlaceId", "individualBudgetVnd" or null, "participantIds": [...]}`.
  - **Draft document:** `{"v": 1, "itinerary": [{date, "stops": [{stopId, placeId, startMinute, endMinute, "selections": [{participantId, optionIds}]}]}]}`. A manual session starts with an empty `itinerary`. The draft no longer stores warnings or a preview release, because evaluations are computed on demand.
  - **Retired facts:** Facts for retired places and options come from the most recently published release that contains them.
- **Consumers and Compatibility:** FEAT-004 writes the documents, and FEAT-006 writes agent drafts in the same shape. The `v` field allows later shapes.
- **Owner and Prerequisites:** FEAT-004.
- **Rollout and Recovery:** Created with the table.
- **Decision and Integration:** Approved with this assessment. A preview-release column was rejected: it moves forward on every write, so after a release retires an option, the next unrelated edit would leave no release that still holds its facts.

### D-03 Open-Session Limit

- **Before and After:** The design had no limit. A start now takes `pg_advisory_xact_lock(hashtextextended('planning-open:' || creator_id, 0))` after the account row lock. It then counts open sessions through the partial index and inserts only below 20. Cancellation and Save lower the count and need no advisory lock.
- **Consumers and Compatibility:** FEAT-004 starts, and FEAT-006 agent starts take the same lock.
- **Owner and Prerequisites:** FEAT-004.
- **Rollout and Recovery:** No structure beyond the existing partial index.
- **Decision and Integration:** Approved with this assessment. The account row lock is `FOR SHARE`, so it cannot serialize two starts by the same creator. An advisory lock follows the existing Google sign-in pattern. Probe P1: two concurrent starts with 19 open sessions leave exactly 20.

### D-04 Revision-Checked Writes

- **Before and After:** The design required conditional writes on `draft_revision`. Input changes are now conditional on `input_revision` too. One statement updates and advances the revision. When no row returns, a read of the creator's session classifies the result: no row means not found, a state other than `open` means closed, and otherwise the revision is stale with the current values.
- **Consumers and Compatibility:** `PATCH`, `PUT …/draft` and cancellation in FEAT-004.
- **Owner and Prerequisites:** FEAT-004.
- **Rollout and Recovery:** No structure.
- **Decision and Integration:** Approved with this assessment. Probe P2 shows that the stale write returns no row, the follow-up read reports `stale:2` and `not-found` for another creator, and two concurrent writes on the same revision leave one winner.

### D-05 Save Transaction and Lock Order

- **Before and After:** The design asked for consistent lock scopes. A Save now runs in three phases.
  - **Before validation:** after the access and body checks, read the creator's session; no row returns `404`. Read `schedule_save_requests` by `(actor_id, save_key)`: a mapping returns `200` with the original schedule when the digest matches and `409` when it differs, with no validation. A session that is not open returns `409 planning-session-closed`. Only then check the active release, refresh the forecast and validate. This keeps replay ahead of the release check, as the contract requires.
  - **Locks:** the transaction takes these locks in this order:
    1. **Publication:** the shared publication locks `(1414547780, 0)` and `(1414547780, <year>)` for every civil year covered by the trip, including years without a calendar release, in ascending order.
    2. **Accounts:** the creator's and participants' account rows `FOR SHARE`, ordered by ID, with eligibility rechecked.
    3. **Group:** for a group trip, the group row `FOR UPDATE` through a new Travel Groups operation. It returns the budget and the eligible members' caps from the same snapshot, so planning SQL never reads `group_memberships.personal_cap_vnd` itself.
    4. **Session:** the session row `FOR UPDATE`.

    The participants whose account rows are locked come from the stored inputs. The revision check after the session lock confirms that those inputs are unchanged.

  - **Commit:** after the locks, the Save resolves the replay again, checks the state, active versions and revisions, recalculates and compares the estimate, and inserts the rows. The order of the lock steps matches the FEAT-003 rule of account before group. Holding the publication locks first means a Save waiting on an import blocks no group write.

- **Consumers and Compatibility:** FEAT-004 Save, and FEAT-014 shared updates later. FEAT-003 group writes keep their existing order.
- **Owner and Prerequisites:** FEAT-004 adds the tx-scoped locked read to the Travel Groups module.
- **Rollout and Recovery:** No structure. A deadlock or serialization failure retries the whole transaction within the operation deadline.
- **Decision and Integration:** Approved with this assessment.
  - P5: a suspension waits 1.3 seconds for a Save that holds the account row, and a Save that runs after a suspension rejects the participant.
  - P6: a Save after a concurrent budget cut sees the new budget and rejects the total.
  - P10: the shared lock waits for an exclusive import, and two shared holders don't block each other.

### D-06 Digests

- **Before and After:**
  - **`estimateDigest`:** `e1.` followed by the unpadded base64url SHA-256 of a canonical JSON array with one entry per stop and participant, `[stopId, participantId, visitChargeVnd, addOnsVnd]`. Entries are ordered by trip date, then stop position, then participant ID. An unknown visit charge is JSON `null`, which hashes differently from `0`.
  - **`request_digest`:** the SHA-256 of the canonical JSON `{"draftRevision", "estimateDigest", "inputRevision", "sessionId"}` with sorted keys.
- **Consumers and Compatibility:** The `e1.` prefix lets a later encoding coexist. The digest is a confirmation of what the creator reviewed, not a secret. A client that computes it without reviewing gains nothing, because the backend still validates and recalculates.
- **Owner and Prerequisites:** FEAT-004.
- **Rollout and Recovery:** No structure.
- **Decision and Integration:** Approved with this assessment.

### D-07 Accepted Schedule Rows

- **Before and After:** An accepted Save inserts these rows:
  - the schedule;
  - revision `1` with the accepted release, origin, `day_windows`, budget, warnings and weather evidence;
  - one participant row per traveler with the accepted estimate and the cap at acceptance;
  - stops keyed by `stop_id`, with `day_date`, `position` and `starts_at`/`ends_at` converted from minutes in `Asia/Ho_Chi_Minh`;
  - option rows;
  - one `planning_calendar_uses` row per covered civil year that has a calendar release;
  - the replay mapping.

  It then sets the session to `saved`.
  - **Warnings:** stored as `[{code, date, civilDate, stopId}]`. Messages are generated on read in the viewer's language.

- **Consumers and Compatibility:** FEAT-011 stop reports, FEAT-014 revisions.
- **Owner and Prerequisites:** FEAT-004.
- **Rollout and Recovery:** Created with the tables.
- **Decision and Integration:** Approved with this assessment.
  - P8: minute 1470 of trip date 2026-12-31 is stored as `2026-12-31 17:30 UTC`, falls on civil date 2027-01-01 and converts back to 1470.
  - P9: the scoped foreign keys reject an option of another place, a stop from another release than its revision, and an option for someone who is not a participant.

### D-08 Schedule List and Budget Status

- **Before and After:** The list index used `updated_at`. The contract orders saved schedules by Save time, so the partial indexes become `schedules(creator_id, created_at DESC, id) WHERE group_id IS NULL` and `schedules(group_id, created_at DESC, id) WHERE group_id IS NOT NULL`. Budget status is computed on read for each distinct group on the page. It is never stored.
- **Consumers and Compatibility:** FEAT-004 list and view. FEAT-014 may add an `updated_at` path when edits change list order.
- **Owner and Prerequisites:** FEAT-004.
- **Rollout and Recovery:** Created with the table.
- **Decision and Integration:** Approved with this assessment. P12 shows each state:
  - a budget of 2,500,000 VND gives over budget on the group budget;
  - a cap of 800,000 VND flags all three participants;
  - suspending the cap holder returns the schedule to within limits, and reactivating them flags it again;
  - a 300,000 VND cap held by a member outside the trip changes nothing.

### D-09 Forecast Evidence and Cache

- **Before and After:**
  - **Request:** The design said to reuse forecasts while fresh. Planning Evidence requests Open-Meteo with `hourly=precipitation_probability`, `timezone=Asia/Ho_Chi_Minh` and `forecast_days=8`, because the horizon is the seven days after the evaluation instant.
  - **Hour mapping:** A value stamped `HH:00` covers the preceding hour, so it is the probability for the clock hour that starts one hour earlier.
  - **Cache:** Forecasts are cached in process for 60 minutes per place coordinate rounded to 0.1°, about 11 km, which is finer than the 27 km ensemble grid.
  - **Freshness at Save:** A Save uses a forecast retrieved within that window and refreshes it outside the transaction otherwise.
  - **Evidence:** `weather_evidence` records the provider, the requested rounded coordinates, the returned grid coordinates, the retrieval time and the hourly probabilities used, and it distinguishes missing hours.
- **Consumers and Compatibility:** FEAT-006 uses the same evidence shape. The Evaluation Runner supplies its own weather instead.
- **Owner and Prerequisites:** FEAT-004 adds the Open-Meteo adapter.
- **Rollout and Recovery:** No structure. A provider outage produces `forecastUnavailable` warnings.
- **Decision and Integration:** Approved with this assessment. The 150 `hcm-r1` places fall in 8 cells of 0.1°, with 133 in one cell. Hourly refreshes therefore make at most about 192 calls per day, against the free tier's limit of 10,000. The free tier limits by IP address, so a shared host can reach it sooner, and exceeding it only produces `forecastUnavailable` warnings. The free tier is for non-commercial use. FEAT-013 must confirm that the public deployment qualifies or obtain a commercial key.

### D-10 Planning Events

- **Before and After:** The design sent planning interaction events only through OpenTelemetry. The stakeholder chose to keep them in PostgreSQL as well, so FEAT-007 can retrieve them reliably. The new table is `planning_events`:

  | Column                             | Type          | Rule                                                                                                             |
  | ---------------------------------- | ------------- | ---------------------------------------------------------------------------------------------------------------- |
  | `session_id`                       | `uuid`        | PK part; FK to `planning_sessions`.                                                                              |
  | `sequence_no`                      | `bigint`      | PK part; positive, increasing within the session.                                                                |
  | `kind`                             | `text`        | `planning_started`, `inputs_changed`, `draft_edited`, `violations_observed`, `save_rejected` or `save_accepted`. |
  | `occurred_at`                      | `timestamptz` | Server time.                                                                                                     |
  | `input_revision`, `draft_revision` | `bigint`      | Revisions the event refers to.                                                                                   |
  | `detail`                           | `jsonb`       | Violation codes or the rejection reason only.                                                                    |
  - **Uniqueness:** A partial unique index on `(session_id, input_revision, draft_revision) WHERE kind = 'violations_observed'` records violations once per revision pair.
  - **Which evaluations count:** Only the evaluations that input changes, draft writes and Save attempts produce. `GET` never writes.
  - **`scheduleEmpty`:** It is left out of the recorded codes, and an evaluation whose only violation is `scheduleEmpty` records nothing.
  - **Derived fields:** Mode and scope come from the session.
  - **Order:** `sequence_no` is one more than the session's latest event, allocated while holding the session row lock. The transaction that records a rejected Save takes the session row `FOR UPDATE` first.
  - **Save outcomes:** A rejected Save's transaction rolls back, so its violation event is written with `save_rejected` in the separate transaction. `save_rejected` is recorded only while the session is open. A replay writes no event, so a session has at most one `save_accepted`.
  - **Reading of NFR-003:** "Each evaluation with violations" means one event per evaluated revision pair from a write or Save attempt. A violation caused only by a later limit or eligibility change, with no revision change, is recorded at the next write or Save attempt.

- **Consumers and Compatibility:** FEAT-007 reads events for SC-04. FEAT-006 writes the same kinds for Agent Mode. Events carry no names, email addresses, caps or free text.
- **Owner and Prerequisites:** FEAT-004.
- **Rollout and Recovery:** Created in migration `00009`.
- **Decision and Integration:** Stakeholder decision on 2026-12-07. Probe P11: a repeated violation event for the same revision pair is skipped, and a new draft revision records again.

### D-11 Retention and Privacy

- **Before and After:**
  - **Drafts:** The retention table said to clear mutable draft content after publication. The stakeholder chose to keep the draft after Save in FEAT-004 and leave clearing to a later cleanup job.
  - **Replay mappings:** These are kept indefinitely, because a session is saved only once.
  - **Restricted data:** The restricted-data list names planning sessions, drafts, accepted estimates, caps recorded at acceptance and planning events. Caps recorded at acceptance are used for acceptance evidence only and never returned.
- **Consumers and Compatibility:** FEAT-010 administration does not read planning data.
- **Owner and Prerequisites:** FEAT-004.
- **Rollout and Recovery:** Documentation rule; no structure.
- **Decision and Integration:** Stakeholder decision on 2026-12-07 for drafts. The rest is approved with this assessment.

**Rollout order:** One migration, `00009`, creates the planning tables, keys, checks, partial indexes and `planning_events`. The Open-Meteo adapter and the Travel Groups locked read ship with the backend change that first uses them. The previous application version ignores the new tables.

## Verification and Open Decisions

**Evidence obtained (2026-12-07, disposable PostgreSQL 18.7, sketch DDL):**

| Probe | Result                                                                                                                                                                                                                                                                 |
| ----- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| P1    | With 19 open sessions, two concurrent starts under the per-creator advisory lock insert exactly one session. The open count is 20.                                                                                                                                     |
| P2    | A write with a stale `draft_revision` returns no row. The follow-up read reports `stale:2`, and `not-found` for another creator. Two concurrent writes on the same revision leave one winner.                                                                          |
| P3    | Two concurrent identical Saves on one session produce `201` and `200 replay` with the same schedule, and one schedule row.                                                                                                                                             |
| P4b   | With the same key on two individual sessions, the Save that resolves after the other commits returns `409 idempotency-key-reused`.                                                                                                                                     |
| P4c   | When both Saves pass the replay check before either commits, the later insert gets no row back from `ON CONFLICT DO NOTHING`. Its transaction rolls back, leaving its session open with no schedule. The whole-transaction retry returns `409 idempotency-key-reused`. |
| P5    | A suspension waits 1.3 seconds for a Save that holds the participant's account row `FOR SHARE`. A Save after a suspension returns `participantIneligible`.                                                                                                             |
| P6    | A Save of 2,800,000 VND after a concurrent budget cut to 2,500,000 VND returns `groupBudgetExceeded`.                                                                                                                                                                  |
| P7    | A schedule without its revision fails `schedules_current_revision_fkey` at commit. A schedule and revision 1 in one transaction commit.                                                                                                                                |
| P8    | Minute 1470 of 2026-12-31 is `2026-12-31 17:30 UTC`, civil date 2027-01-01, and converts back to 1470.                                                                                                                                                                 |
| P9    | Scoped foreign keys reject an option of another place, a stop from another release than its revision, and an option for someone who is not a participant.                                                                                                              |
| P10   | A shared publication lock waits 1.3 seconds for an exclusive import lock. Two shared holders do not block each other.                                                                                                                                                  |
| P11   | A second `violations_observed` event for the same revision pair is skipped. A new draft revision records a new event.                                                                                                                                                  |
| P12   | Budget status follows a budget cut, a new cap, the cap holder's suspension and reactivation, and ignores a cap held outside the trip. The probe read caps directly as a stand-in for `GroupPlanning`, which planning SQL uses instead.                                 |

**Checks for implementation:**

- **Migrations:** Apply `00009` to an empty PostgreSQL 18 database and to one at `00008` with account, group, activity and `hcm-r1` data. Both succeed, and the previous application version still serves discovery, accounts, groups and place activity.
- **Concurrency:** Repeat P1 and P3–P6 through the backend.
- **Save outcomes:** Exercise every Save outcome in the documented order of checks, including replay while no release is active.
- **Controlled clock:** Cover `tripDatePast`, the forecast horizon and the preceding-hour mapping of Open-Meteo values.
- **Release changes:** With a fixture release that retires an option, the draft keeps it, its facts come from the most recently published release that contains it, and Save rejects it.
- **Privacy:** No member-facing query selects `schedule_participants.personal_cap_vnd` or another member's cap, and no stored event or log joins planning data with names or email addresses.
- **Query plans:** Review plans for the session list, the saved schedule list across several groups and the budget status read with representative data.

**Open decisions:** none.
