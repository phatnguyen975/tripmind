# FEAT-012 — Data Impact

> **Status:** Approved  
> **Owner:** TripMind  
> **Revision:** 1  
> **Last Updated:** 2026-12-09

## Scope and Baseline

FEAT-012 is the first feature to write community content. It creates and writes `posts`, `post_revisions`, `post_likes` and `post_comments`. It reads `accounts` for the actor's eligibility and role, and for the status, display name and avatar of writers. It writes nothing in `accounts`. FEAT-010 suspension and reactivation change `accounts.status`, which FEAT-012 reads at query time. [FEAT-016](../FEAT-016/feature.agenix.json) will later create `post_moderation_events` and write promotion rows in `posts` and `post_revisions`. The browser stores nothing new.

| Evidence               | Revision                                   | Finding                                                                                                                                                                                                                                                                                                                                                                                                     |
| ---------------------- | ------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Integrated Repository  | `0e4370e45965b510916c93f2b47163b0a1a4b091` | Migrations `00001`–`00011` exist. No publishing table exists. `accounts` has `role` (`member`, `business`, `admin`), `status` (`pending_activation`, `active`, `suspended`), `display_name` and `avatar_url`. Suspension updates `status` in one transaction (`00011`). [Migrations](../../../apps/backend/db/migrations/)                                                                                  |
| Behavior Baseline      | `c5a2bf4b754cfd9009fd748be306b06770879b2a` | BR-001–BR-010 and FR-001–FR-016 define member publishing, edits with revision checks, withdrawal, public reads, likes and comments by any active account, comment deletion, hiding suspended accounts' content and retry-safe creation. [Behavior](spec.md)                                                                                                                                                 |
| API Baseline           | `40d96a1040247c2840ebc0a7d11037835968ab98` | Defines `publishedAt` and `editedAt`, counts, `viewer`, `Idempotency-Key` replay returning the current state or `404`, `409 post-revision-stale`, `204` for repeated withdrawal and comment deletion, and keyset pages. [API Notes](api-contract.md)                                                                                                                                                        |
| Shared Database Design | `f9807e423f9e07dd429afaf3fde6701fe1602126` | [Posts and Moderation](../../blueprint/database-design.md#posts-and-moderation) defines the four tables, the deferred revision FK, the visibility constraint and the feed and comment indexes. It has no creation key, no comment deletion, no edit-time rule for moments and no rule for suspended writers. This candidate amends the design; see [Model Changes and Rollout](#model-changes-and-rollout). |
| Parallel Work          | `origin` at the integrated revision        | No open pull request. No remote branch other than this one changes a migration or the database design. No competing publishing migration exists.                                                                                                                                                                                                                                                            |

The Application CI Gate and Agenix Artifacts Gate passed on the integrated revision.

**Limits:** The probes below ran on a disposable PostgreSQL 18.7 container (`postgres@sha256:64c8b0d31e4ab6ea665e8426ea406a94bf52de3c05b3a4a8bf713704eefa9328`) using sketch tables, not a migration. Concurrency cases used two sessions and one ordering each. They did not cover Neon, role privileges, query plans or representative data volume.

## Data Impact

| Requirement / Source                   | Operation and Data                                                                                                                                                                                                                                                                                                                        | Disposition                                                                                                                                      |
| -------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------ |
| BR-001, BR-003, FR-014 · Eligibility   | Read the session account's `role` and `status` before every write. Moment writes need `member` and `active`; likes and comments need `active`. Author checks compare `posts.author_id` or `post_comments.author_id` with the session account. No query takes an account ID from input.                                                    | Supported as is.                                                                                                                                 |
| FR-001, BR-006, BR-010 · Publish       | In one transaction, insert `posts` (`kind = 'moment'`, `state = 'published'`, `visible_since` = now, `current_revision_no = 1`, creation key and digest) with `ON CONFLICT DO NOTHING` on the creation key, then `post_revisions` revision 1. When no row returns, read the existing post in a separate statement and compare the digest. | New creation key in [D-01](#d-01-creation-keys). Probes P1, P1b and P2.                                                                          |
| FR-002, FR-011 · Feed                  | Keyset page on `(visible_since DESC, id)` for `state = 'published'`, joined to `accounts` with `status = 'active'` for the author. Count likes and non-deleted comments per post, each joined to active writers.                                                                                                                          | Supported by the planned partial index `posts(visible_since DESC, id)`. Counts on read in [D-04](#d-04-visibility-and-counts-on-read). Probe P6. |
| FR-003, FR-004 · Post and viewer state | Read one post with the same visibility join and counts. For an active session, read whether `post_likes` has `(post_id, account_id)` and compare authors.                                                                                                                                                                                 | Supported by the primary keys.                                                                                                                   |
| FR-005, BR-008 · Edit                  | Lock the post `FOR UPDATE`, check author, `kind`, `published` state and expected `current_revision_no`, insert the next revision and advance `current_revision_no`. `visible_since` stays. `editedAt` is the current revision's `submitted_at` when the revision is above 1.                                                              | Edit-time rule in [D-02](#d-02-moment-publication-and-edit-time). Probes P3, P3b and P8.                                                         |
| FR-006, BR-004 · Withdraw              | Update the moment to `state = 'withdrawn'` and clear `visible_since`. A repeated request finds the author's withdrawn moment and changes nothing. Revisions, likes and comments stay.                                                                                                                                                     | Supported by the existing visibility constraint; moment states constrained in D-02. Probe P4.                                                    |
| FR-007, BR-009 · Like and unlike       | Take a shared lock on the visible post, then insert `post_likes` with `ON CONFLICT DO NOTHING` or delete the row. Return the active like count.                                                                                                                                                                                           | Supported by the primary key `(post_id, account_id)`. Probes P7a and P7b.                                                                        |
| FR-008, BR-007, BR-010 · Comment       | Take a shared lock on the visible post, then insert `post_comments` with trimmed text and the creation key, `ON CONFLICT DO NOTHING`, with a separate replay read.                                                                                                                                                                        | New creation key in D-01. Probe P5.                                                                                                              |
| FR-009 · Comment list                  | Keyset page on `(created_at, id)` for the post, excluding deleted comments and comments of writers who are not active.                                                                                                                                                                                                                    | Supported by the planned index `post_comments(post_id, created_at, id)`.                                                                         |
| FR-010, BR-003 · Delete comment        | Update the author's comment to set `deleted_at` and clear `body`. A repeated request finds the tombstone and changes nothing.                                                                                                                                                                                                             | New tombstone in [D-03](#d-03-comment-tombstone). Probe P5.                                                                                      |
| BR-005, FR-011 · Suspended writers     | No write on suspension or reactivation. Every public read joins the writer's `accounts.status`.                                                                                                                                                                                                                                           | Rule in D-04. Probe P6.                                                                                                                          |
| BR-004 · Retention                     | Withdrawn moments keep revisions, likes and comments. Suspended accounts' content is kept. Unlike deletes the like row. A deleted comment keeps a tombstone without text.                                                                                                                                                                 | Retention rule in [D-05](#d-05-retention).                                                                                                       |

**Interactions during a withdrawal.** A like or comment holds a shared lock on the visible post until it commits. A concurrent withdrawal waits for it, so an accepted like or comment is kept and then hidden with the moment (P7a). When the withdrawal commits first, the lock read finds no published row and the request returns `404` (P7b). Author suspension takes no post lock. A like accepted just before the suspension commits is kept and hidden on the next read, which matches spec Section 6.

**Concurrent writes.** Concurrent identical publishes or comments leave one row. The losing request returns it through the separate read (P2). Of two edits naming the same revision, one advances the revision and the other updates no row and returns `409` (P3b). Concurrent likes from one account leave one row.

## Model Changes and Rollout

The shared Database Design is amended on this branch, as FEAT-001, FEAT-003 and FEAT-005 did. The amendment is included in this candidate for approval. All changes belong to FEAT-012's first publishing migration, so no existing data needs conversion.

### D-01 Creation Keys

- **Before and After:** `posts` and `post_comments` had no replay identity. `posts` gains `create_key` and `create_digest`, both null or both present, required for moments, with a partial unique key `(author_id, kind, create_key)`. `post_comments` gains required `create_key` and `create_digest` with a unique key `(author_id, create_key)`. The digest is SHA-256 of the canonical request: the content document for a moment, and the post ID and trimmed text for a comment. Keys are 16–128 characters, as the contract requires.
- **Consumers and Compatibility:** FEAT-012 is the only writer. Edits do not change the digest, so a replay after an edit returns the current moment. FEAT-016 decides whether promotions use a key; the nullable column and the `kind` in the key let it choose without a schema change.
- **Owner and Prerequisites:** FEAT-012 creates the tables with these columns and keys.
- **Rollout and Recovery:** Created with the tables.
- **Decision and Integration:** Proposed in this candidate. Columns on the created rows were chosen over a separate request table, such as `schedule_save_requests`, because every accepted create produces exactly one row and the key then needs no second insert. Probe C1 from FEAT-005, repeated here as P2, shows the replay read must be a separate statement.

### D-02 Moment Publication and Edit Time

- **Before and After:** `visible_since` was "publication time of the current revision". For a moment it is now the original publication time and edits leave it unchanged, so the feed order is stable (spec BR-008). `editedAt` is derived from the current revision's `submitted_at` when `current_revision_no` is above 1; no column is added. A new check limits a `moment` to `published` or `withdrawn`.
- **Consumers and Compatibility:** FEAT-012 feed, post reads and edits. FEAT-016 keeps the original meaning for promotions, where re-approval publishes a revision.
- **Owner and Prerequisites:** FEAT-012.
- **Rollout and Recovery:** Created with the table.
- **Decision and Integration:** Proposed in this candidate. Probe P8 shows the derived values after an edit, and P4 shows the visibility and moment-state checks reject invalid combinations.

### D-03 Comment Tombstone

- **Before and After:** `post_comments.body` was required and comments had no deletion. `body` becomes nullable and `deleted_at` is added, with a check that `body` is null exactly when `deleted_at` is present. `body` holds the trimmed text and is limited to 1–1,000 characters. Deletion clears the text and keeps the row.
- **Consumers and Compatibility:** FEAT-012 comment list, counts, deletion and comment replay. The tombstone lets a repeated deletion return `204` and a replay find its key.
- **Owner and Prerequisites:** FEAT-012.
- **Rollout and Recovery:** Created with the table.
- **Decision and Integration:** The stakeholder chose on 2026-12-09 to clear the text and keep a tombstone. Probe P5 covers the checks, the length limit, deletion and a replay against the tombstone.

### D-04 Visibility and Counts on Read

- **Before and After:** The design had no rule for content of suspended accounts. Reads, lists and counts now join the writer's `accounts.status = 'active'`. Like and comment counts are computed on read, with no stored counters.
- **Consumers and Compatibility:** FEAT-012 reads. FEAT-010 suspension and reactivation stay unchanged and need no publishing write. FEAT-016 promotion reads use the same join.
- **Owner and Prerequisites:** FEAT-012.
- **Rollout and Recovery:** Read rule; no structure.
- **Decision and Integration:** Proposed in this candidate. Stored counters were rejected because suspension and reactivation would have to rewrite them in the FEAT-010 transaction. Counting on read uses the like primary key and the comment index. Review the real plan with representative data; if counting is too slow, add counters later as a separate change. Probe P6 shows posts, likes and comments disappear on suspension and return on reactivation.

### D-05 Retention

- **Before and After:** Retention and Recovery covered promotions only. A row now retains withdrawn moments with their revisions, likes and comments, and suspended accounts' content. Unliking deletes the like row. A deleted comment keeps a tombstone without its text. Creation keys have no expiry yet. Posts and comments are public content and are not added to the restricted-data list.
- **Consumers and Compatibility:** FEAT-012 and FEAT-016.
- **Owner and Prerequisites:** FEAT-012.
- **Rollout and Recovery:** Documentation rule; no structure.
- **Decision and Integration:** Proposed in this candidate.

**Rollout order:** One migration creates `posts`, `post_revisions`, `post_likes` and `post_comments` with their keys, checks, the deferred revision FK, the creation keys and the indexes `posts(visible_since DESC, id)` for published rows and `post_comments(post_id, created_at, id)`. The indexes for the moderation queue and a business's submissions belong to FEAT-016, as does `post_moderation_events`. The previous application version ignores these tables, so rolling back the application is safe. Dropping the tables is reversible only while they hold no member content. After the first real post, recovery is forward only.

## Verification and Open Decisions

**Evidence obtained (2026-12-09, disposable PostgreSQL 18.7, sketch DDL):**

| Probe | Result                                                                                                                                                                                                                  |
| ----- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| P1    | Publishing with `ON CONFLICT` on the partial creation key returns the row. A repeat with the same key returns no row, and a separate read finds the original with its digest.                                           |
| P1b   | The deferred revision FK rejects a post committed without its first revision.                                                                                                                                           |
| P2    | With a concurrent session committing first, the second insert returns no row. Its follow-up read returns the winner, and the author has one post.                                                                       |
| P3    | A sequential edit naming revision 1 after an accepted edit updates no row.                                                                                                                                              |
| P3b   | Of two concurrent edits naming revision 1, the second waits, updates no row and sees revision 2.                                                                                                                        |
| P4    | Withdrawal without clearing `visible_since` is rejected, and a moment cannot become `pending_review`.                                                                                                                   |
| P5    | Setting `deleted_at` without clearing `body`, or the reverse, is rejected. Deletion leaves a tombstone, a repeat updates no row, a replay key on the tombstone inserts nothing, and a 1,001-character body is rejected. |
| P6    | Suspending a liker and commenter lowers the counts from 2 and 2 to 1 and 1 and hides the writer's own post. Suspending the author hides the post. Reactivation restores both.                                           |
| P7a   | A like holding a shared lock delays a concurrent withdrawal until it commits. The like is kept and the post is hidden.                                                                                                  |
| P7b   | After a committed withdrawal, the like's locking read finds no published row.                                                                                                                                           |
| P8    | After an edit, `visible_since` keeps the original time and the derived edit time is the new revision's `submitted_at`.                                                                                                  |

**Checks for implementation:**

- Apply the migration to an empty PostgreSQL 18 database and to one at migration `00011` with accounts, groups, place activity and planning data. Both succeed, and the previous application version still serves existing features.
- Under concurrent sessions: identical publishes and comments create one row (AC-030, AC-031). A reused key with different content returns `409` (AC-032). Concurrent edits accept one (AC-028). Concurrent likes leave one row (AC-029). A like or comment racing a withdrawal is either kept and hidden or refused with `404`.
- Through FEAT-010 operations: suspension hides posts, likes and comments and lowers counts, and reactivation restores them (AC-023, AC-024).
- Feed and comment pages stay stable across a concurrent publish or comment, with no repeat or gap (AC-002).
- Withdrawn moments, deleted comments and tombstones keep the retained fields, and deleted comment text is gone (AC-007, AC-021).
- Every write is scoped by the session account, and no query takes an author from input (AC-014, AC-015, AC-019).

**Open decisions:** none.
