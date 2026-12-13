# FEAT-016 — Data Impact

> **Status:** Approved  
> **Owner:** TripMind  
> **Revision:** 1  
> **Last Updated:** 2026-12-13

## Scope and Baseline

FEAT-016 adds business promotional post authoring (with 0–4 optional R2-hosted images per revision) and administrator moderation to the `publishing` capability. It writes promotion rows into the existing `posts` and `post_revisions` tables (created by FEAT-012), creates two new tables (`post_moderation_events` and `post_revision_images`), adds promotion creation-key and listing/queue indexes on `posts`, and reads `accounts` (`role`, `status`, `display_name`, `avatar_url`, `email`) without writing to `accounts`. Public reads, likes, and comments continue using `posts`, `post_likes`, and `post_comments` unchanged. The browser persists no new client-local storage.

| Evidence               | Revision                                   | Finding                                                                                                                                                                                                                                                                                                                   |
| ---------------------- | ------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Integrated Repository  | `f7004842403e8c835e381136246cd52b33ffdaf4` | Migrations `00001`–`00015` exist. [`00012_moment_publishing.sql`](../../../apps/backend/db/migrations/00012_moment_publishing.sql) creates `posts`, `post_revisions`, `post_likes`, and `post_comments` with `kind IN ('moment', 'promotion')` and all five states, but no moderation or image tables.                    |
| Behavior Baseline      | `f11a3ab1816236ea6b99b08fee60abe2f9787e14` | `BR-001`–`BR-010` and `FR-001`–`FR-014` define business authoring with 0–4 images per revision, revision-checked edits/moderation, required `reject`/`remove` reasons, reviewer privacy, suspended-owner approval blocking, retry safety, and planning exclusion. [Behavior](spec.md)                                     |
| API Baseline           | `a908f2312c0e2537c98a726d82ea2bfa124402a6` | Defines 10 operations under `/promotions*` and `/admin/promotions*`, `multipart/form-data` image upload and `retainedImageIds`, additive `Post.images`, cursor pagination, `409 post-revision-stale`, `409 promotion-state-conflict`, and `409 promotion-owner-suspended`. [API Notes](api-contract.md)                   |
| Shared Database Design | `3da3b02ac91d5ad05dabd2efef474922f2116945` | [Posts and Moderation](../../blueprint/database-design.md#posts-and-moderation) defines `post_moderation_events` and initial queue/owner indexes, but lacks `post_revision_images`, `reason` length/requiredness checks, promotion `create_key` enforcement, and admin non-pending list index. Amended in this candidate. |
| Parallel Work          | `origin/main` at `f700484`                 | No open migration in `origin` touches `publishing` tables (`FEAT-006` branches touch `planning` only; `FEAT-012` is merged and `DONE`). No competing publishing migration exists.                                                                                                                                         |

**Limits:** This assessment inspects repository migrations, approved specs/contracts, and shared database design. No live PostgreSQL environment or Neon instance was probed during this step; clean-init, upgrade-from-`00015`, query-plan, and concurrency verification are specified as mandatory implementation checks below.

## Data Impact

| Requirement / Source                       | Operation and Data                                                                                                                                                                                                                                                                                                                                                                                                                               | Disposition                                                                                                                                                                        |
| ------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| BR-001, BR-002, FR-013 · Authority         | Read session account's `role` and `status` from `accounts` before every protected read/write (`business` + `active` for `/promotions*`; `admin` + `active` for `/admin/promotions*`). Compare `posts.author_id` against session account on business reads/writes.                                                                                                                                                                                | Supported as is.                                                                                                                                                                   |
| FR-001, BR-004, BR-009 · Create Promotion  | Upload 0–4 validated images to R2 outside DB tx. In one tx, insert `posts` (`kind = 'promotion'`, `state = 'pending_review'`, `visible_since = NULL`, `current_revision_no = 1`, `create_key`, `create_digest`) with `ON CONFLICT DO NOTHING`, then `post_revisions` revision 1 and `post_revision_images` rows. Separate replay read on conflict.                                                                                               | Additive promotion creation-key check ([D-03](#d-03-promotion-creation-key-and-canonical-digest)) and new `post_revision_images` ([D-02](#d-02-revision-scoped-promotion-images)). |
| FR-002 · List Business Promotions          | Keyset page on `(created_at DESC, id DESC)` for `author_id = $session AND kind = 'promotion'` (optional `state` filter), joined to current `post_revisions`, `post_revision_images`, and lateral latest `post_moderation_events` (excluding `admin_id` projection).                                                                                                                                                                              | New owner list index ([D-04](#d-04-queue-and-listing-indexes)) and moderation history index ([D-01](#d-01-post_moderation_events-table-and-history-index)).                        |
| FR-003, BR-007 · Business Detail & History | Read one `posts` row owned by session business, current `post_revisions`, `post_revision_images`, and ordered `post_moderation_events` (`recorded_at DESC, id DESC`) without joining/projecting admin identity.                                                                                                                                                                                                                                  | Supported by `posts` PK, `post_revision_images` PK, and `post_moderation_events` history index (D-01, D-02).                                                                       |
| FR-004, BR-005 · Edit Promotion            | Validate text, retained image IDs against current revision, and new images; upload new images to R2 outside DB tx. In one tx, lock `posts FOR UPDATE`, verify owner, editable state (`pending_review`, `published`, `rejected`), and `current_revision_no`; insert revision `N+1` into `post_revisions` and final ordered rows into `post_revision_images`; set `current_revision_no = N+1`, `state = 'pending_review'`, `visible_since = NULL`. | Supported by `posts` + `post_revisions` + `post_revision_images` (D-02).                                                                                                           |
| FR-005, BR-006 · Withdraw Promotion        | Lock `posts FOR UPDATE`, verify owner and `kind = 'promotion'`. If `withdrawn`, return `204` no-op; if `removed`, return `409`; otherwise set `state = 'withdrawn'`, `visible_since = NULL`. Retain revisions, images, interactions, and moderation history.                                                                                                                                                                                     | Supported as is (`posts_visibility` check enforces `visible_since IS NULL`).                                                                                                       |
| FR-006 · Admin Moderation Queue & List     | Default `state = 'pending_review'`: keyset page on `(created_at ASC, id ASC)` where `kind = 'promotion' AND state = 'pending_review'`. Other states or `all`: keyset page on `(created_at DESC, id DESC)` where `kind = 'promotion'`. Join `accounts` for author status/display, current revision/images, and lateral latest decision.                                                                                                           | New partial queue and admin list indexes ([D-04](#d-04-queue-and-listing-indexes)).                                                                                                |
| FR-007, BR-007 · Admin Detail & Revisions  | Read `posts` (`kind = 'promotion'`), `accounts` (author), all `post_revisions` (`revision_no DESC`) with `post_revision_images` (`position ASC`), and all `post_moderation_events` (`recorded_at DESC, id DESC`) joined to `accounts` (`admin_id`) for `actedBy`.                                                                                                                                                                                | Supported by PKs and history index (D-01, D-02).                                                                                                                                   |
| FR-008, BR-006, BR-008 · Approve Promotion | In one tx, lock `posts FOR UPDATE` and owning `accounts FOR SHARE`, verify `state = 'pending_review'`, `accounts.status = 'active'`, and `current_revision_no = expected`. Set `state = 'published'`, `visible_since = now()`, and insert `post_moderation_events` (`decision = 'approve'`).                                                                                                                                                     | New `post_moderation_events` (D-01) and lock discipline ([D-05](#d-05-locking-order-r2-retention-and-design-alignment)).                                                           |
| FR-009, FR-010, BR-006 · Reject & Remove   | In one tx, lock `posts FOR UPDATE`, verify permitted state (`pending_review` for `reject`; `published` for `remove`) and `current_revision_no = expected`. Update `state` (`rejected` or `removed`, clearing `visible_since` on `remove`) and insert `post_moderation_events` with trimmed `reason` (1–500 chars).                                                                                                                               | New `post_moderation_events` with reason check (D-01).                                                                                                                             |
| FR-011, BR-003 · Shared Public Feed & Post | Existing FEAT-012 `GET /posts` and `GET /posts/{postId}` queries already filter `state = 'published'` and `accounts.status = 'active'` for both `moment` and `promotion`. Add batch/lateral read of `post_revision_images` for `(post_id, current_revision_no)` ordered by `position`.                                                                                                                                                           | Existing `posts_feed_idx` + `post_revision_images` PK (D-02).                                                                                                                      |
| BR-010 · Planning Exclusion                | `planning` capability queries (`apps/backend/internal/planning/`) MUST NOT reference `posts`, `post_revisions`, `post_revision_images`, or `post_moderation_events`.                                                                                                                                                                                                                                                                             | Structural isolation preserved; verified by code/test inspection.                                                                                                                  |

**Concurrency and Locking Boundaries:**

- Competing writes on one promotion (`edit`, `approve`, `reject`, `remove`, `withdraw`) serialize on `posts` row lock `FOR UPDATE`, ensuring at most one wins for a given `current_revision_no` and losers receive `409 post-revision-stale` or `409 promotion-state-conflict`.
- `approvePromotion` additionally locks the owning `accounts` row `FOR SHARE` to check `status = 'active'`. Because FEAT-010 suspension locks `accounts FOR UPDATE` without ever locking `posts`, no lock-ordering cycle exists, and a racing suspension cannot leave an approved promotion committed for a suspended business.
- Likes and comments continue taking a shared lock (`FOR SHARE`) on `posts` per FEAT-012, serializing cleanly against `edit`, `withdraw`, and `remove`.

## Model Changes and Rollout

All persistence changes are **additive** and backward-compatible with FEAT-012 (`00012_moment_publishing.sql`). The shared [Database Design](../../blueprint/database-design.md#posts-and-moderation) is amended in this candidate to stay aligned.

### D-01 `post_moderation_events` Table and History Index

- **Before and After:** `post_moderation_events` exists in `database-design.md` but has no migration yet. Create `post_moderation_events`:
  - `id uuid PRIMARY KEY`
  - `post_id uuid NOT NULL`
  - `revision_no bigint NOT NULL`
  - `admin_id uuid NOT NULL REFERENCES accounts (id)`
  - `decision text NOT NULL CHECK (decision IN ('approve', 'reject', 'remove'))`
  - `recorded_at timestamptz NOT NULL`
  - `reason text`
  - `FOREIGN KEY (post_id, revision_no) REFERENCES post_revisions (post_id, revision_no)`
  - `CONSTRAINT post_moderation_events_reason_check CHECK ((decision IN ('reject', 'remove') AND reason IS NOT NULL AND char_length(btrim(reason)) BETWEEN 1 AND 500) OR (decision = 'approve' AND (reason IS NULL OR char_length(btrim(reason)) BETWEEN 1 AND 500)))`
  - Add B-tree index `post_moderation_events_history_idx ON post_moderation_events (post_id, recorded_at DESC, id DESC)` to serve newest-first history reads (`FR-003`, `FR-007`) and latest-decision lateral lookups (`FR-002`, `FR-006`).
- **Consumers and Compatibility:** Read/written exclusively by FEAT-016 in the `publishing` capability. Zero impact on existing FEAT-012 moment queries.
- **Owner and Prerequisites:** FEAT-016 migration (depends on `00012_moment_publishing.sql` and `accounts`).
- **Rollout and Recovery:** Additive table creation. Reversible only while empty; once real moderation decisions exist, recovery is forward-only.
- **Decision and Integration:** Proposed in this candidate; aligned with `FEAT-016 BR-006` and `database-design.md`.

### D-02 Revision-Scoped Promotion Images (`post_revision_images`)

- **Before and After:** Neither `00012_moment_publishing.sql` nor `database-design.md` stores promotion images. Create normalized table `post_revision_images`:
  - `post_id uuid NOT NULL`
  - `revision_no bigint NOT NULL`
  - `position smallint NOT NULL CHECK (position BETWEEN 0 AND 3)`
  - `image_id uuid NOT NULL`
  - `url text NOT NULL CHECK (char_length(btrim(url)) > 0)`
  - `PRIMARY KEY (post_id, revision_no, position)`
  - `UNIQUE (post_id, revision_no, image_id)`
  - `FOREIGN KEY (post_id, revision_no) REFERENCES post_revisions (post_id, revision_no)`
- **Consumers and Compatibility:** Read by FEAT-016 business/admin endpoints and by `GET /posts` / `GET /posts/{postId}` (returning `[]` when no rows exist). `post_revisions` is untouched, so existing moment rows need zero backfill and older FEAT-012 readers stay 100% compatible.
- **Owner and Prerequisites:** FEAT-016 migration (depends on `post_revisions` from `00012`).
- **Rollout and Recovery:** Additive table creation; reversible only while empty.
- **Decision and Integration:** Approved by stakeholder on 2026-12-13 over a `jsonb` column on `post_revisions` to enforce the `0`–`4` bound, display order, and unique `image_id` directly via SQL constraints.

### D-03 Promotion Creation Key and Canonical Digest

- **Before and After:** `posts` already has nullable `create_key` / `create_digest`, `posts_creation_key_pair`, `posts_moment_creation_key`, and partial unique index `posts_creation_key_idx` on `(author_id, kind, create_key)`. Add `CONSTRAINT posts_promotion_creation_key CHECK (kind <> 'promotion' OR create_key IS NOT NULL)` on `posts`. Compute `create_digest` as SHA-256 of canonical JSON `content` plus the ordered SHA-256 digests of uploaded image bytes.
- **Consumers and Compatibility:** Zero `promotion` rows exist before FEAT-016 ships, so adding the check constraint is instant and non-breaking. Existing `moment` rows are unaffected.
- **Owner and Prerequisites:** FEAT-016 migration.
- **Rollout and Recovery:** Single additive `ALTER TABLE posts ADD CONSTRAINT ...`; rollback drops the constraint safely while no promotion rows rely on it.
- **Decision and Integration:** Proposed in this candidate; directly reuses `posts_creation_key_idx` from FEAT-012 `D-01`.

### D-04 Queue and Listing Indexes

- **Before and After:** `00012_moment_publishing.sql` only created `posts_feed_idx`. Add three B-tree indexes on `posts` for FEAT-016 access patterns:
  1. `posts_moderation_queue_idx ON posts (created_at ASC, id ASC) WHERE kind = 'promotion' AND state = 'pending_review'` (default admin queue, `FR-006`).
  2. `posts_admin_promotions_idx ON posts (created_at DESC, id DESC) WHERE kind = 'promotion'` (admin filtered/all promotions list, `FR-006`).
  3. `posts_author_promotions_idx ON posts (author_id, created_at DESC, id DESC) WHERE kind = 'promotion'` (business owner's promotions list, `FR-002`).
- **Consumers and Compatibility:** Purely additive read-path indexes scoped to `kind = 'promotion'`, adding zero write overhead to `moment` rows.
- **Owner and Prerequisites:** FEAT-016 migration.
- **Rollout and Recovery:** Created in the same migration as `D-01`–`D-03`; dropping indexes is always safe.
- **Decision and Integration:** Proposed in this candidate; refines `database-design.md#initial-access-paths`.

### D-05 Locking Order, R2 Retention, and Design Alignment

- **Before and After:**
  - **R2 media retention:** Retain all R2 image objects referenced by any committed `post_revision_images` row across edits, withdrawals, and removals so administrators can inspect every historical revision (`FR-007`). Only newly uploaded R2 objects from a _failed_ create/edit transaction are cleaned up on a best-effort basis outside the transaction.
  - **Shared design alignment:** Amend `docs/blueprint/database-design.md` (`Posts and Moderation` and `Initial Access Paths`) to document `post_revision_images`, `post_moderation_events.reason` checks, promotion `create_key`, and the three promotion indexes.
- **Consumers and Compatibility:** Aligns backend `publishing` storage and media adapter with `FEAT-009` R2 conventions.
- **Owner and Prerequisites:** FEAT-016 specification and build.
- **Rollout and Recovery:** Documentation and application behavior; no destructive data migration.
- **Decision and Integration:** R2 retention approved by stakeholder on 2026-12-13.

**Rollout Order:** Ship one additive Goose migration (`00016_promotional_posts.sql` at build time) creating `post_moderation_events`, `post_revision_images`, `posts_promotion_creation_key`, and the four indexes (`D-01`, `D-04`) before deploying the FEAT-016 backend and web release. Existing FEAT-012 binaries continue operating cleanly against the migrated schema; rolling back the application binary is safe. Dropping the new tables is safe only while they contain zero promotional rows; after real promotional data is created, recovery is forward-only.

## Verification and Open Decisions

**Executed Evidence:** None yet (schema migration and persistence tests belong to implementation).

**Planned Implementation Checks (TS-02, TS-13, TS-14):**

- **Clean init & upgrade:** Apply all migrations `00001` through the new FEAT-016 migration on an empty disposable PostgreSQL 18 container, and upgrade from a populated `00015` database containing existing FEAT-012 moments, likes, and comments; verify existing moments remain intact and served.
- **Constraint enforcement:** Verify `post_moderation_events_reason_check` rejects blank/null reasons on `reject`/`remove` and >500-char reasons on all decisions while allowing null reason on `approve`; verify `post_revision_images` rejects `position < 0` or `position > 3` and duplicate `image_id` per revision; verify `posts_promotion_creation_key` rejects promotions with null `create_key`.
- **Concurrency & idempotency:** Exercise concurrent identical `POST /promotions` (single row created, matching replay returns existing row, different text or images with same key returns `409`); concurrent `edit` vs `approve`/`reject` and concurrent admin decisions (exactly one succeeds, loser gets `409 post-revision-stale`); concurrent `approve` vs `FEAT-010` suspension (suspended owner never ends up `published`); concurrent likes/comments racing `edit`, `withdraw`, or `remove`.
- **History & retention:** Verify `withdrawn` and `removed` promotions retain all `post_revisions`, `post_revision_images`, `post_moderation_events`, `post_likes`, and `post_comments`, and that reapproving an edited promotion restores preserved likes and comments with updated `visible_since`.
- **Query isolation:** Verify `apps/backend/internal/planning/` has zero queries or imports touching `posts`, `post_revisions`, `post_revision_images`, or `post_moderation_events`.

**Open Decisions:** None.
