//go:build integration

package publishingintegration

import (
	"strings"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

// TestMomentCreationKeys covers FEAT-012-T01.1-AC-03: a moment needs a
// creation key and digest of the documented size, and one author cannot reuse
// a key for a second moment.
func TestMomentCreationKeys(t *testing.T) {
	ctx, db, migrations, _ := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	seedAccounts(t, ctx, db)

	const insert = `INSERT INTO posts (id, author_id, kind, current_revision_no, state, created_at, visible_since, create_key, create_digest)
		VALUES (gen_random_uuid(), $1, $2, 1, 'published', now(), now(), $3, $4)`
	digest := make([]byte, 32)

	t.Run("a moment without key and digest is rejected", func(t *testing.T) {
		_, err := db.ExecContext(ctx, insert, lanID, "moment", nil, nil)
		requireState(t, err, "23514", "posts_moment_creation_key")
	})

	t.Run("a post with only one of key and digest is rejected", func(t *testing.T) {
		_, err := db.ExecContext(ctx, insert, lanID, "promotion", "key-0000000000001", nil)
		requireState(t, err, "23514", "posts_creation_key_pair")
		_, err = db.ExecContext(ctx, insert, lanID, "promotion", nil, digest)
		requireState(t, err, "23514", "posts_creation_key_pair")
		_, err = db.ExecContext(ctx, insert, lanID, "moment", "key-0000000000001", nil)
		requireState(t, err, "23514", "")
		_, err = db.ExecContext(ctx, insert, lanID, "moment", nil, digest)
		requireState(t, err, "23514", "")
	})

	t.Run("a key outside 16 to 128 characters is rejected", func(t *testing.T) {
		for _, key := range []string{"", strings.Repeat("k", 15), strings.Repeat("k", 129)} {
			_, err := db.ExecContext(ctx, insert, lanID, "moment", key, digest)
			requireState(t, err, "23514", "posts_creation_key_length")
		}
		boundaries := []struct{ id, key string }{
			{"00000000-0000-0000-0000-000000000016", strings.Repeat("k", 16)},
			{"00000000-0000-0000-0000-000000000128", strings.Repeat("k", 128)},
		}
		for _, boundary := range boundaries {
			mustInsertMoment(t, ctx, db, boundary.id, lanID, boundary.key)
		}
	})

	t.Run("a digest that is not 32 bytes is rejected", func(t *testing.T) {
		for _, size := range []int{0, 31, 33} {
			_, err := db.ExecContext(ctx, insert, lanID, "moment", "key-digest-size-01", make([]byte, size))
			requireState(t, err, "23514", "posts_creation_digest_length")
		}
	})

	t.Run("one author cannot reuse a key but another author can", func(t *testing.T) {
		mustInsertMoment(t, ctx, db, postOne, lanID, "shared-key-0000001")
		err := insertMoment(ctx, db, postTwo, lanID, "shared-key-0000001")
		requireState(t, err, "23505", "posts_creation_key_idx")
		if err := insertMoment(ctx, db, postTwo, minhID, "shared-key-0000001"); err != nil {
			t.Fatalf("another author reusing the key: %v", err)
		}
	})
}
