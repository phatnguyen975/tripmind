# FEAT-005 — Data Impact

> **Status:** Approved  
> **Owner:** TripMind  
> **Revision:** 1  
> **Last Updated:** 2026-12-07

## Scope and Baseline

FEAT-005 is the first feature to write personal place activity. It creates and writes `saved_places`, `place_check_ins` and `place_reviews`. It reads `accounts` for eligibility, and it reads `places`, `checked_releases` and the release-scoped place facts for availability and display. It writes nothing in those tables. Itinerary Planning (FEAT-006) will read distinct visited place IDs. The browser stores nothing new.

| Evidence               | Revision                                   | Finding                                                                                                                                                                                                                                                                                                                                                          |
| ---------------------- | ------------------------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Integrated Repository  | `038ae01f41a93e8b90387014de74ab363a2d9309` | Migrations `00001`–`00007` create checked planning data, account and travel group tables. No personal activity table exists. `places(id)` is the stable identity, `checked_releases` has `published_at` and one `is_active` row, and `accounts` has `role` and `status`. [Migrations](../../../apps/backend/db/migrations/)                                      |
| Behavior Baseline      | `d43db06c0f292051806dd1253595eaebcdf743b2` | BR-001–BR-008 and FR-001–FR-014 define member-only access, active-release writes, one check-in per place per local day, rating eligibility and replacement, the independent want-to-go list, retired places and visit history for planning. [Behavior](spec.md)                                                                                                  |
| API Baseline           | `347c5fc76241ec0c989e686cb22c559468732417` | Defines `201`/`200` for new and repeated saves and check-ins, `409 check-in-required`, list order and cursors, and `available` for retired places. [API Notes](api-contract.md)                                                                                                                                                                                  |
| Shared Database Design | `b1d49a59a61085bbe390b7ca158e433258ac5761` | [Personal Place Activity](../../blueprint/database-design.md#personal-place-activity) defines the three tables, the rating eligibility key and FK, and the saved-list index. It has no rule for one check-in per day, no rating write rule and no retention rule. This candidate amends the design; see [Model Changes and Rollout](#model-changes-and-rollout). |
| Parallel Work          | `origin` at the integrated revision        | Open PR #244 (`chore/optimize-playwright-ci-workers`) and branch `feat/FEAT-003-T09-real-boundary-verification` change no migration, query or database design file. No competing activity migration exists.                                                                                                                                                      |

The Agenix Artifacts and CI Orchestration runs passed on the integrated revision.

**Limits:** The probes below ran on a disposable PostgreSQL 18.7 container (`postgres@sha256:64c8b0d31e4ab6ea665e8426ea406a94bf52de3c05b3a4a8bf713704eefa9328`) using sketch tables, not a migration. They covered two concurrent sessions for one case only. They did not cover Neon, role privileges, query plans or representative data volume.

## Data Impact

| Requirement / Source                    | Operation and Data                                                                                                                                                                                                                                                                                           | Disposition                                                                                                                              |
| --------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------- |
| BR-001, FR-012 · Eligibility            | Read `accounts.role = 'member'` and `status = 'active'` for the session account before any read or write. Every query is scoped by that `account_id`; no query takes an account ID from input.                                                                                                               | Supported as is.                                                                                                                         |
| BR-002, FR-010, FR-011 · Active release | Read the `checked_releases` row with `is_active` and check that `checked_places(release_id, place_id)` exists before a save, check-in or rating, in the same transaction as the write.                                                                                                                       | Supported as is. No publication lock is taken; see the note below the table.                                                             |
| FR-001, BR-005 · Save                   | Insert `saved_places` with `ON CONFLICT DO NOTHING`. A returned row means `201`. Otherwise read the existing row, which keeps its original `saved_at`, and return `200`.                                                                                                                                     | Supported by the primary key `(account_id, place_id)`. Probe P9.                                                                         |
| FR-002, BR-005 · Remove                 | Delete `saved_places` by `(account_id, place_id)`. A missing row is not an error. No release check.                                                                                                                                                                                                          | Supported as is.                                                                                                                         |
| FR-003 · Want-to-go list                | Keyset page on `(saved_at DESC, place_id)` for the account, then join display facts as described under Retired facts.                                                                                                                                                                                        | Supported by the existing `saved_places(account_id, saved_at DESC, place_id)` index.                                                     |
| FR-004, BR-003 · Check-in               | Insert `place_check_ins` with the server time, with `local_date` generated in `Asia/Ho_Chi_Minh`, and `ON CONFLICT (account_id, place_id, local_date) DO NOTHING`. A returned row means `201`. Otherwise read the day's existing visit in a **separate statement** and return `200`. Return the visit count. | New daily key in [D-01](#d-01-daily-check-in-key). Probes P2–P4 and C1.                                                                  |
| FR-005 · Visited places                 | Group the account's `place_check_ins` by `place_id` into a count and the latest `checked_in_at`, join the current rating and display facts, then page on `(latest DESC, place_id)` after grouping.                                                                                                           | Supported by the D-01 key leading with `(account_id, place_id)`. Aggregation on read; see [D-02](#d-02-visited-list-on-read). Probe P10. |
| FR-006, BR-004 · Rate                   | Upsert `place_reviews` by `(account_id, place_id)` with the member's latest check-in at the place. No check-in means no row is written, and the API returns `409`. A later rating replaces `stars`, `rated_at` and `check_in_id`.                                                                            | Supported by the existing key, `stars` CHECK and scoped FK. Write rule recorded in [D-03](#d-03-rating-write-rule). Probes P5–P8.        |
| FR-007 · Place activity                 | Read the saved row, the visit count, the latest check-in, whether a visit exists for today's `local_date`, and the rating for `(account_id, place_id)`. Report `available` from the active release, and `404` when no `places` row exists.                                                                   | Supported by the existing keys and D-01.                                                                                                 |
| FR-008, BR-007 · Planning history       | Read distinct `place_id` from `place_check_ins` for the requested participant accounts. Return no times, counts, ratings or saved places.                                                                                                                                                                    | Supported by the D-01 key. FEAT-006 owns the caller and its authorization.                                                               |
| BR-006 · Retired facts                  | For a place outside the active release, display facts from the `checked_places` row of the most recently published release that contains it, ordered by `checked_releases.published_at DESC`. Set `available` to false.                                                                                      | Supported by `checked_places_place_idx (place_id)` and `checked_releases`. Rule clarified in D-02.                                       |
| NFR-003 · Privacy and retention         | Activity is restricted personal data. It is retained with the account, including while the account is suspended. Only saved places can be deleted, by the member.                                                                                                                                            | Retention and restricted-data rules added in [D-04](#d-04-retention-and-privacy).                                                        |

**Release activation during a write.** If a release activation commits between the active-release check and the insert, a check-in, save or rating can be recorded for a place that has just been retired. BR-006 keeps such records and lists them with `available: false`, so the outcome stays valid. FEAT-005 therefore takes no publication lock. Only planning acceptance takes one.

**Concurrent writes.** Concurrent saves of one place leave one row. Concurrent same-day check-ins leave one visit, and both responses return it through the follow-up read. Concurrent ratings leave one row, holding the last applied value. Check-ins are never deleted, so a rating's FK target cannot disappear.

## Model Changes and Rollout

The shared Database Design is amended on this branch, as FEAT-001 and FEAT-003 did. The amendment is included in this candidate for approval. All changes belong to FEAT-005's first activity migration, so no existing data needs conversion.

### D-01 Daily Check-in Key

- **Before and After:** `place_check_ins` had no per-day rule. It gains `local_date date NOT NULL`, generated and stored from `checked_in_at` in `Asia/Ho_Chi_Minh`, and a unique key `(account_id, place_id, local_date)`. The write rule is insert with `ON CONFLICT DO NOTHING`, then a separate read when no row is returned.
- **Consumers and Compatibility:** FEAT-005 is the only writer. FEAT-006 reads place IDs through the same key. The existing rating eligibility key `(account_id, place_id, id)` stays for the review FK.
- **Owner and Prerequisites:** FEAT-005 creates the table with the column and key.
- **Rollout and Recovery:** Created with the table.
- **Decision and Integration:** Proposed in this candidate. A generated column was chosen over a backend-written date checked by a CHECK constraint, because no code path can then write a wrong day. Probe P1 shows PostgreSQL 18 accepts the expression, and P1b shows the day changes at 17:00 UTC. Probe C1 shows a single-statement insert-or-read returns no row under concurrency, which is why the follow-up read is a separate statement.

### D-02 Visited List on Read

- **Before and After:** The design said to group visits with the rating eligibility key. Now grouping uses the D-01 key, and the list is ordered by latest check-in, then place ID, after grouping. Retired places use the facts of the most recently published release that contains them. No summary table or new index is added.
- **Consumers and Compatibility:** FEAT-005 visited list and place activity.
- **Owner and Prerequisites:** FEAT-005.
- **Rollout and Recovery:** No structural change beyond D-01.
- **Decision and Integration:** Proposed in this candidate. A member can visit at most the published places, about 150, so grouping on each read is bounded. Review the real plan once representative data exists. If it is too slow, add a per-place summary as a later, separate change.

### D-03 Rating Write Rule

- **Before and After:** The table and FK were defined without a write rule. Now a rating is an upsert by `(account_id, place_id)` that references the member's latest check-in at the place. With no check-in, no row is written. A later rating replaces `stars`, `rated_at` and `check_in_id`.
- **Consumers and Compatibility:** FEAT-005 only. Ratings are never exposed to other members or to planning.
- **Owner and Prerequisites:** FEAT-005.
- **Rollout and Recovery:** Created with the table.
- **Decision and Integration:** Proposed in this candidate. Probes P5–P8.

### D-04 Retention and Privacy

- **Before and After:** Retention and Recovery had no rule for personal activity, and the restricted-data list did not name it. A row now retains saved places, check-ins and ratings with the account, including during suspension. Only saved places have a delete path. Personal place activity joins the restricted-data list.
- **Consumers and Compatibility:** FEAT-010 administration does not read this data. Planning reads only place IDs.
- **Owner and Prerequisites:** FEAT-005.
- **Rollout and Recovery:** Documentation rule; no structure.
- **Decision and Integration:** Proposed in this candidate.

**Rollout order:** One migration creates `saved_places`, `place_check_ins` and `place_reviews` with their keys, the generated column, the CHECK, the scoped FK and the saved-list index. The previous application version ignores these tables, so rolling back the application is safe. Dropping the tables is reversible only while they hold no member data. After the first real check-in, recovery is forward only.

## Verification and Open Decisions

**Evidence obtained (2026-12-07, disposable PostgreSQL 18.7, sketch DDL):**

| Probe | Result                                                                                                                                                                         |
| ----- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| P1    | A stored generated `local_date` from `checked_in_at AT TIME ZONE 'Asia/Ho_Chi_Minh'` is accepted.                                                                              |
| P1b   | `2026-12-08 16:59:59Z` yields `2026-12-08`; `2026-12-08 17:00:00Z` yields `2026-12-09`.                                                                                        |
| P2–P3 | Visits at 23:50 and 00:05 local time on consecutive days are both stored. In the alternative backend-written variant, a CHECK rejects a local date inconsistent with the time. |
| P4    | A second same-day insert with `ON CONFLICT DO NOTHING` returns the existing visit, and the count stays at 2 across both days.                                                  |
| C1    | With a concurrent session committing first, the single-statement insert-or-read returns 0 rows. A follow-up statement returns the winner, and the count is 1.                  |
| P5    | A rating with no check-in at the place writes no row.                                                                                                                          |
| P6    | The scoped FK rejects a check-in of another member and a check-in at another place.                                                                                            |
| P7    | `stars` 0 and 6 are rejected.                                                                                                                                                  |
| P8    | Rating 4, then 2, leaves one row with 2 stars and the later time.                                                                                                              |
| P9    | Saving the same place twice keeps the first `saved_at`.                                                                                                                        |
| P10   | Grouping returns one row per place with its count and latest time, ordered by latest, then place ID.                                                                           |

**Checks for implementation:**

- Apply the migration to an empty PostgreSQL 18 database and to one at migration `00007` with account, group and `hcm-r1` data. Both succeed, and the previous application version still serves discovery, accounts and groups.
- Under concurrent sessions: same-day check-ins leave one visit and both responses return it (AC-016); concurrent saves leave one row; concurrent ratings leave one row.
- Under a controlled clock: the day boundary at 00:00 Ho Chi Minh City time (AC-015) and the ignored client time (AC-017).
- With a fixture release that omits `p019`: retired places are listed with the latest facts and `available: false`, new writes return `404`, and removal succeeds (AC-024).
- Planning history returns distinct place IDs only, and an empty set for a participant without check-ins (AC-025).
- Every query is scoped by the session account, and no stored or logged field joins activity with names or email (NFR-003).

**Open decisions:** none.
