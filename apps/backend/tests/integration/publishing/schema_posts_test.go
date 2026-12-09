//go:build integration

package publishingintegration

import (
	"testing"

	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

// TestPostRevisionAndVisibilityRules covers FEAT-012-T01.1-AC-02: the deferred
// current-revision key, the moment states and the public-visibility rule.
func TestPostRevisionAndVisibilityRules(t *testing.T) {
	ctx, db, migrations, _ := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	seedAccounts(t, ctx, db)

	t.Run("post without its first revision fails at commit", func(t *testing.T) {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback() }()
		if _, err := tx.ExecContext(ctx, `INSERT INTO posts (id, author_id, kind, current_revision_no, state, created_at, visible_since, create_key, create_digest)
			VALUES ($1, $2, 'moment', 1, 'published', now(), now(), 'key-0000000000001', sha256('a'::bytea))`, postOne, lanID); err != nil {
			t.Fatalf("the insert must wait for the deferred check: %v", err)
		}
		requireState(t, tx.Commit(), "23503", "posts_current_revision_fkey")
		if got := count(t, ctx, db, "posts"); got != 0 {
			t.Fatalf("posts after the failed commit = %d; want 0", got)
		}
	})

	t.Run("post committed with revision 1 succeeds", func(t *testing.T) {
		mustInsertMoment(t, ctx, db, postOne, lanID, "key-0000000000001")
		if got := count(t, ctx, db, "posts"); got != 1 {
			t.Fatalf("posts = %d; want 1", got)
		}
		if got := count(t, ctx, db, "post_revisions"); got != 1 {
			t.Fatalf("post_revisions = %d; want 1", got)
		}
	})

	t.Run("a moment cannot take an unpublished moderation state", func(t *testing.T) {
		for _, state := range []string{"pending_review", "rejected", "removed"} {
			_, err := db.ExecContext(ctx, `INSERT INTO posts (id, author_id, kind, current_revision_no, state, created_at, visible_since, create_key, create_digest)
				VALUES (gen_random_uuid(), $1, 'moment', 1, $2, now(), NULL, 'key-moment-state-1', sha256('b'::bytea))`, lanID, state)
			requireState(t, err, "23514", "posts_moment_state")
		}
	})

	t.Run("visibility is present exactly when the post is published", func(t *testing.T) {
		_, err := db.ExecContext(ctx, `INSERT INTO posts (id, author_id, kind, current_revision_no, state, created_at, visible_since, create_key, create_digest)
			VALUES (gen_random_uuid(), $1, 'moment', 1, 'withdrawn', now(), now(), 'key-visible-wd-001', sha256('c'::bytea))`, lanID)
		requireState(t, err, "23514", "posts_visibility")

		_, err = db.ExecContext(ctx, `INSERT INTO posts (id, author_id, kind, current_revision_no, state, created_at, visible_since, create_key, create_digest)
			VALUES (gen_random_uuid(), $1, 'moment', 1, 'published', now(), NULL, 'key-visible-pub-001', sha256('d'::bytea))`, lanID)
		requireState(t, err, "23514", "posts_visibility")
	})

	t.Run("withdrawing a visible moment must clear its visibility", func(t *testing.T) {
		_, err := db.ExecContext(ctx, `UPDATE posts SET state = 'withdrawn' WHERE id = $1`, postOne)
		requireState(t, err, "23514", "posts_visibility")
		mustExec(t, ctx, db, `UPDATE posts SET state = 'withdrawn', visible_since = NULL WHERE id = $1`, postOne)
	})
}
