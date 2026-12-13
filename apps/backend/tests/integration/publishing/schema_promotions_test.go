//go:build integration

package publishingintegration

import (
	"strings"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

// TestPromotionalSchema covers FEAT-016-T01.1: clean migration through 00016,
// upgrade from 00015 with existing moments, constraint enforcement, and indexes.
func TestPromotionalSchema(t *testing.T) {
	t.Run("upgrade from 00015 preserves existing moments and adds promotion structures", func(t *testing.T) {
		ctx, db, migrations, _ := integrationtest.Postgres(t)
		if _, err := migrations.UpTo(ctx, 15); err != nil {
			t.Fatal(err)
		}
		seedAccounts(t, ctx, db)
		mustInsertMoment(t, ctx, db, postOne, lanID, "key-0000000000001")

		if _, err := migrations.Up(ctx); err != nil {
			t.Fatal(err)
		}
		if got := count(t, ctx, db, "posts"); got != 1 {
			t.Fatalf("posts after upgrade = %d; want 1", got)
		}
	})

	t.Run("constraints and indexes on clean 00016", func(t *testing.T) {
		ctx, db, migrations, _ := integrationtest.Postgres(t)
		if _, err := migrations.Up(ctx); err != nil {
			t.Fatal(err)
		}
		seedAccounts(t, ctx, db)

		// Promotion requires non-null create_key.
		_, err := db.ExecContext(ctx, `INSERT INTO posts (id, author_id, kind, current_revision_no, state, created_at, visible_since, create_key, create_digest)
			VALUES (gen_random_uuid(), $1, 'promotion', 1, 'pending_review', now(), NULL, NULL, NULL)`, lanID)
		requireState(t, err, "23514", "posts_promotion_creation_key")

		// Insert valid promotion + revision 1.
		promoID := "3a9e8c12-4b5d-4f6a-9c7e-1d2e3f4a5b6c"
		mustExecTx(t, ctx, db,
			`INSERT INTO posts (id, author_id, kind, current_revision_no, state, created_at, visible_since, create_key, create_digest)
				VALUES ('`+promoID+`', '`+lanID+`', 'promotion', 1, 'pending_review', now(), NULL, 'promo-key-00000001', sha256('p'::bytea))`,
			`INSERT INTO post_revisions (post_id, revision_no, content, submitted_at)
				VALUES ('`+promoID+`', 1, '{"type":"doc","content":[]}', now())`)

		// post_revision_images position bounds (0..3) and unique image_id per revision.
		_, err = db.ExecContext(ctx, `INSERT INTO post_revision_images (post_id, revision_no, position, image_id, url)
			VALUES ($1, 1, 4, gen_random_uuid(), 'https://media.example.test/promotions/a.jpg')`, promoID)
		requireState(t, err, "23514", "post_revision_images_position_check")

		imgID := "2c8f4a10-9e3b-4d7c-8a12-5f6e7d8c9b01"
		mustExec(t, ctx, db, `INSERT INTO post_revision_images (post_id, revision_no, position, image_id, url)
			VALUES ($1, 1, 0, $2, 'https://media.example.test/promotions/a.jpg')`, promoID, imgID)

		_, err = db.ExecContext(ctx, `INSERT INTO post_revision_images (post_id, revision_no, position, image_id, url)
			VALUES ($1, 1, 1, $2, 'https://media.example.test/promotions/b.jpg')`, promoID, imgID)
		requireState(t, err, "23505", "post_revision_images_post_id_revision_no_image_id_key")

		// post_moderation_events reason check: reject/remove require 1..500 trimmed chars; approve allows NULL.
		_, err = db.ExecContext(ctx, `INSERT INTO post_moderation_events (id, post_id, revision_no, admin_id, decision, recorded_at, reason)
			VALUES (gen_random_uuid(), $1, 1, $2, 'reject', now(), '   ')`, promoID, lanID)
		requireState(t, err, "23514", "post_moderation_events_reason_check")

		_, err = db.ExecContext(ctx, `INSERT INTO post_moderation_events (id, post_id, revision_no, admin_id, decision, recorded_at, reason)
			VALUES (gen_random_uuid(), $1, 1, $2, 'approve', now(), $3)`, promoID, lanID, strings.Repeat("a", 501))
		requireState(t, err, "23514", "post_moderation_events_reason_check")

		mustExec(t, ctx, db, `INSERT INTO post_moderation_events (id, post_id, revision_no, admin_id, decision, recorded_at, reason)
			VALUES (gen_random_uuid(), $1, 1, $2, 'approve', now(), NULL)`, promoID, lanID)

		// Verify all 4 new indexes exist.
		for _, idx := range []string{
			"post_moderation_events_history_idx",
			"posts_moderation_queue_idx",
			"posts_admin_promotions_idx",
			"posts_author_promotions_idx",
		} {
			var def string
			if err := db.QueryRowContext(ctx, `SELECT indexdef FROM pg_indexes WHERE schemaname = 'public' AND indexname = $1`, idx).Scan(&def); err != nil {
				t.Fatalf("missing index %s: %v", idx, err)
			}
		}
	})
}
