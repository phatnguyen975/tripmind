//go:build integration

package publishingintegration

import (
	"strings"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

// TestCommentAndLikeRules covers FEAT-012-T01.1-AC-04: schema evidence only.
// Comment and like behavior belongs to FEAT-012-T02.
func TestCommentAndLikeRules(t *testing.T) {
	ctx, db, migrations, _ := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	seedAccounts(t, ctx, db)
	mustInsertMoment(t, ctx, db, postOne, lanID, "key-0000000000001")

	const insert = `INSERT INTO post_comments (id, post_id, author_id, body, created_at, deleted_at, create_key, create_digest)
		VALUES (gen_random_uuid(), $1, $2, $3, '2026-12-09 03:00:00+00', $4, $5, $6)`
	digest := make([]byte, 32)
	const at = "2026-12-09 04:00:00+00"

	t.Run("a comment keeps its creation key and rejects a repeat", func(t *testing.T) {
		mustExec(t, ctx, db, insert, postOne, minhID, "Looks great", nil, "comment-key-00001", digest)
		_, err := db.ExecContext(ctx, insert, postOne, minhID, "Another one", nil, "comment-key-00001", digest)
		requireState(t, err, "23505", "post_comments_creation_key_key")
		mustExec(t, ctx, db, insert, postOne, lanID, "Thanks", nil, "comment-key-00001", digest)
	})

	t.Run("the body holds 1 to 1000 characters", func(t *testing.T) {
		for i, body := range []string{"", strings.Repeat("b", 1001)} {
			_, err := db.ExecContext(ctx, insert, postOne, minhID, body, nil, "comment-key-len-0"+string(rune('1'+i)), digest)
			requireState(t, err, "23514", "post_comments_body_length")
		}
		mustExec(t, ctx, db, insert, postOne, minhID, "b", nil, "comment-key-min-01", digest)
		mustExec(t, ctx, db, insert, postOne, minhID, strings.Repeat("b", 1000), nil, "comment-key-max-01", digest)
	})

	t.Run("body is null exactly when the comment is deleted", func(t *testing.T) {
		_, err := db.ExecContext(ctx, insert, postOne, minhID, "Still here", at, "comment-key-del-01", digest)
		requireState(t, err, "23514", "post_comments_tombstone")
		_, err = db.ExecContext(ctx, insert, postOne, minhID, nil, nil, "comment-key-del-02", digest)
		requireState(t, err, "23514", "post_comments_tombstone")
	})

	t.Run("a tombstone keeps its post, author and creation key", func(t *testing.T) {
		mustExec(t, ctx, db, insert, postOne, minhID, nil, at, "comment-key-tomb-1", digest)
		var post, author, key string
		err := db.QueryRowContext(ctx, `SELECT post_id::text, author_id::text, create_key FROM post_comments
			WHERE body IS NULL AND deleted_at IS NOT NULL`).Scan(&post, &author, &key)
		if err != nil || post != postOne || author != minhID || key != "comment-key-tomb-1" {
			t.Fatalf("tombstone = %s %s %s, err = %v", post, author, key, err)
		}
		_, err = db.ExecContext(ctx, insert, postOne, minhID, "Reused", nil, "comment-key-tomb-1", digest)
		requireState(t, err, "23505", "post_comments_creation_key_key")
	})

	t.Run("deleting a comment clears its text in one update", func(t *testing.T) {
		_, err := db.ExecContext(ctx, `UPDATE post_comments SET deleted_at = $1 WHERE create_key = 'comment-key-00001' AND author_id = $2`, at, minhID)
		requireState(t, err, "23514", "post_comments_tombstone")
		mustExec(t, ctx, db, `UPDATE post_comments SET body = NULL, deleted_at = $1 WHERE create_key = 'comment-key-00001' AND author_id = $2`, at, minhID)
	})

	t.Run("a creation key and digest have the documented size", func(t *testing.T) {
		for _, key := range []string{strings.Repeat("k", 15), strings.Repeat("k", 129)} {
			_, err := db.ExecContext(ctx, insert, postOne, minhID, "Sized", nil, key, digest)
			requireState(t, err, "23514", "post_comments_creation_key_length")
		}
		for _, size := range []int{0, 31, 33} {
			_, err := db.ExecContext(ctx, insert, postOne, minhID, "Sized", nil, "comment-key-size-1", make([]byte, size))
			requireState(t, err, "23514", "post_comments_creation_digest_length")
		}
	})

	t.Run("one account likes a post once", func(t *testing.T) {
		mustExec(t, ctx, db, `INSERT INTO post_likes (post_id, account_id) VALUES ($1, $2)`, postOne, minhID)
		_, err := db.ExecContext(ctx, `INSERT INTO post_likes (post_id, account_id) VALUES ($1, $2)`, postOne, minhID)
		requireState(t, err, "23505", "post_likes_pkey")
		mustExec(t, ctx, db, `INSERT INTO post_likes (post_id, account_id) VALUES ($1, $2)`, postOne, bitesID)
	})
}
