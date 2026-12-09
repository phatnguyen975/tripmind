//go:build integration

package publishingintegration

import (
	"encoding/json"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

// TestPublishedFeedIndex covers FEAT-012-T01.1-AC-05: a keyset page of
// published posts, ordered by visible_since DESC and id, can use the
// published-feed index, and the comment list has its index.
func TestPublishedFeedIndex(t *testing.T) {
	ctx, db, migrations, _ := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	seedAccounts(t, ctx, db)
	// 300 published moments in one-minute steps, and 100 withdrawn ones.
	mustExecTx(t, ctx, db,
		`INSERT INTO posts (id, author_id, kind, current_revision_no, state, created_at, visible_since, create_key, create_digest)
			SELECT ('00000000-0000-0000-0000-' || lpad(n::text, 12, '0'))::uuid, '`+lanID+`', 'moment', 1,
			       CASE WHEN n <= 300 THEN 'published' ELSE 'withdrawn' END,
			       timestamptz '2026-12-09 00:00:00+00' + n * interval '1 minute',
			       CASE WHEN n <= 300 THEN timestamptz '2026-12-09 00:00:00+00' + n * interval '1 minute' END,
			       'feed-key-' || lpad(n::text, 8, '0'), sha256(convert_to(n::text, 'UTF8'))
			FROM generate_series(1, 400) AS n`,
		`INSERT INTO post_revisions (post_id, revision_no, content, submitted_at)
			SELECT id, 1, '{"type":"doc","content":[]}', created_at FROM posts`)
	mustExec(t, ctx, db, `ANALYZE posts`)

	queries := map[string]string{
		"first page": `SELECT id FROM posts WHERE state = 'published'
			ORDER BY visible_since DESC, id LIMIT 20`,
		"page after a cursor": `SELECT id FROM posts WHERE state = 'published'
			AND (visible_since < '2026-12-09 03:00:00+00' OR (visible_since = '2026-12-09 03:00:00+00' AND id > '00000000-0000-0000-0000-000000000180'))
			ORDER BY visible_since DESC, id LIMIT 20`,
	}
	for name, query := range queries {
		t.Run(name, func(t *testing.T) {
			tx, err := db.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback() }()
			// A table this small is read sequentially unless the planner is
			// told the index is the only way to get the order.
			if _, err := tx.ExecContext(ctx, `SET LOCAL enable_seqscan = off`); err != nil {
				t.Fatal(err)
			}
			var raw []byte
			if err := tx.QueryRowContext(ctx, `EXPLAIN (FORMAT JSON) `+query).Scan(&raw); err != nil {
				t.Fatal(err)
			}
			var plan []map[string]any
			if err := json.Unmarshal(raw, &plan); err != nil {
				t.Fatal(err)
			}
			nodes := planNodes(plan[0]["Plan"].(map[string]any))
			if !hasIndex(nodes, "posts_feed_idx") {
				t.Errorf("plan does not use posts_feed_idx: %s", raw)
			}
			if hasNodeType(nodes, "Sort") {
				t.Errorf("plan sorts the page instead of reading the index in order: %s", raw)
			}
		})
	}

	t.Run("the feed index covers published posts only", func(t *testing.T) {
		var definition string
		err := db.QueryRowContext(ctx, `SELECT indexdef FROM pg_indexes WHERE schemaname = 'public' AND indexname = 'posts_feed_idx'`).Scan(&definition)
		if err != nil {
			t.Fatalf("posts_feed_idx: %v", err)
		}
		const want = "CREATE INDEX posts_feed_idx ON public.posts USING btree (visible_since DESC, id) WHERE (state = 'published'::text)"
		if definition != want {
			t.Fatalf("posts_feed_idx = %s; want %s", definition, want)
		}
	})

	t.Run("the comment list has its index", func(t *testing.T) {
		var definition string
		err := db.QueryRowContext(ctx, `SELECT indexdef FROM pg_indexes WHERE schemaname = 'public' AND indexname = 'post_comments_list_idx'`).Scan(&definition)
		if err != nil {
			t.Fatalf("post_comments_list_idx: %v", err)
		}
		const want = "CREATE INDEX post_comments_list_idx ON public.post_comments USING btree (post_id, created_at, id)"
		if definition != want {
			t.Fatalf("post_comments_list_idx = %s; want %s", definition, want)
		}
	})
}

// planNodes flattens an EXPLAIN (FORMAT JSON) plan tree.
func planNodes(node map[string]any) []map[string]any {
	nodes := []map[string]any{node}
	children, _ := node["Plans"].([]any)
	for _, child := range children {
		nodes = append(nodes, planNodes(child.(map[string]any))...)
	}
	return nodes
}

func hasIndex(nodes []map[string]any, name string) bool {
	for _, node := range nodes {
		if node["Index Name"] == name {
			return true
		}
	}
	return false
}

func hasNodeType(nodes []map[string]any, nodeType string) bool {
	for _, node := range nodes {
		if node["Node Type"] == nodeType {
			return true
		}
	}
	return false
}
