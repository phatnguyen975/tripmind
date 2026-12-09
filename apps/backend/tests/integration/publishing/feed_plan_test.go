//go:build integration

package publishingintegration

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/publishing"
)

// sqlRecorder keeps the last statement a pool ran and its arguments, so a test
// can explain the SQL the adapter really sends rather than a copy of it.
type sqlRecorder struct {
	mu   sync.Mutex
	sql  string
	args []any
}

func (r *sqlRecorder) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sql, r.args = data.SQL, data.Args
	return ctx
}

func (r *sqlRecorder) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func (r *sqlRecorder) last() (string, []any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.sql, r.args
}

func number(node map[string]any, key string) float64 {
	n, _ := node[key].(float64)
	return n
}

// TestFeedPagesAreBoundedByTheIndexAtDepth covers the shape of the shipped feed
// query: a page after a cursor reads the published-feed index from the cursor,
// whatever the cursor's distance from the newest post, so a deep page costs
// about what the first one does. The size makes the plan difference observable;
// it is not a workload claim.
func TestFeedPagesAreBoundedByTheIndexAtDepth(t *testing.T) {
	s := newServer(t)
	const total, pageSize = 100000, 51
	// Pairs of posts share a publication time, so the tie-break is exercised.
	// One post in ten is withdrawn and one in fifty is a suspended member's.
	mustExecTx(t, t.Context(), s.db,
		`INSERT INTO posts (id, author_id, kind, current_revision_no, state, created_at, visible_since, create_key, create_digest)
			SELECT ('00000000-0000-0000-0001-' || lpad(n::text, 12, '0'))::uuid,
			       CASE WHEN n % 50 = 0 THEN '`+suspendedID+`'::uuid WHEN n % 2 = 0 THEN '`+lanID+`'::uuid ELSE '`+minhID+`'::uuid END,
			       'moment', 1,
			       CASE WHEN n % 10 = 0 THEN 'withdrawn' ELSE 'published' END,
			       timestamptz '2026-01-01 00:00:00+00' + (n / 2) * interval '1 minute',
			       CASE WHEN n % 10 <> 0 THEN timestamptz '2026-01-01 00:00:00+00' + (n / 2) * interval '1 minute' END,
			       'plan-key-' || lpad(n::text, 10, '0'), sha256(convert_to(n::text, 'UTF8'))
			FROM generate_series(1, `+fmt.Sprint(total)+`) AS n`,
		`INSERT INTO post_revisions (post_id, revision_no, content, submitted_at)
			SELECT id, 1, '{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"x"}]}]}', created_at FROM posts`)
	s.exec(`ANALYZE posts`)
	s.exec(`ANALYZE post_revisions`)
	s.exec(`ANALYZE accounts`)

	recorder := &sqlRecorder{}
	config, err := pgxpool.ParseConfig(s.pool.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.Tracer = recorder
	pool, err := pgxpool.NewWithConfig(t.Context(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	store := postgres.Publishing{Pool: pool}

	visible := s.count(`SELECT count(*) FROM posts p JOIN accounts a ON a.id = p.author_id AND a.status = 'active' WHERE p.state = 'published'`)
	buffers := map[string]float64{}
	for _, depth := range []struct {
		name     string
		fraction float64 // of the visible posts, from the newest; 0 is the first page
	}{{"first page", 0}, {"half way", 0.5}, {"near the end", 0.9}} {
		t.Run(depth.name, func(t *testing.T) {
			var after *publishing.FeedPosition
			if depth.fraction > 0 {
				var at time.Time
				var id string
				err := s.db.QueryRowContext(t.Context(), `SELECT p.visible_since, p.id::text FROM posts p
					JOIN accounts a ON a.id = p.author_id AND a.status = 'active' WHERE p.state = 'published'
					ORDER BY p.visible_since DESC, p.id ASC OFFSET $1 LIMIT 1`, int(float64(visible)*depth.fraction)).Scan(&at, &id)
				if err != nil {
					t.Fatal(err)
				}
				after = &publishing.FeedPosition{PublishedAt: at, PostID: id}
			}
			posts, err := store.ListVisiblePosts(t.Context(), "", after, pageSize)
			if err != nil {
				t.Fatal(err)
			}
			if len(posts) != pageSize {
				t.Fatalf("page = %d posts, want %d", len(posts), pageSize)
			}
			// The page is the next posts of the feed order, with no gap or repeat.
			skip := int(float64(visible)*depth.fraction) + 1
			if depth.fraction == 0 {
				skip = 0
			}
			rows, err := s.db.QueryContext(t.Context(), `SELECT p.id::text FROM posts p
				JOIN accounts a ON a.id = p.author_id AND a.status = 'active' WHERE p.state = 'published'
				ORDER BY p.visible_since DESC, p.id ASC OFFSET $1 LIMIT $2`, skip, pageSize)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = rows.Close() }()
			for i := 0; rows.Next(); i++ {
				var want string
				if err := rows.Scan(&want); err != nil {
					t.Fatal(err)
				}
				if posts[i].ID != want {
					t.Fatalf("post %d = %s, want %s from the feed order", i, posts[i].ID, want)
				}
			}
			query, args := recorder.last()
			if !strings.Contains(query, "visible_since") {
				t.Fatalf("the adapter's last statement is not the feed query: %s", query)
			}
			var raw []byte
			if err := pool.QueryRow(t.Context(), `EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON) `+query, args...).Scan(&raw); err != nil {
				t.Fatal(err)
			}
			var plan []map[string]any
			if err := json.Unmarshal(raw, &plan); err != nil || len(plan) != 1 {
				t.Fatalf("plan %s: %v", raw, err)
			}
			root, _ := plan[0]["Plan"].(map[string]any)
			nodes := planNodes(root)

			removed, usesFeedIndex, boundedByCursor := 0.0, false, false
			for _, node := range nodes {
				if node["Relation Name"] == "posts" {
					removed += number(node, "Rows Removed by Filter")
				}
				if node["Index Name"] == "posts_feed_idx" {
					usesFeedIndex = true
					if cond, _ := node["Index Cond"].(string); strings.Contains(cond, "visible_since") {
						boundedByCursor = true
					}
				}
			}
			buffers[depth.name] = number(root, "Shared Hit Blocks") + number(root, "Shared Read Blocks")
			if !usesFeedIndex {
				t.Errorf("the page does not use posts_feed_idx:\n%s", raw)
			}
			if depth.fraction > 0 && !boundedByCursor {
				t.Errorf("the cursor is not an index condition of posts_feed_idx:\n%s", raw)
			}
			if removed > 100 {
				t.Errorf("the scan of posts rejected %.0f rows by filter, want about none", removed)
			}
			if depth.fraction > 0 {
				if first := buffers["first page"]; buffers[depth.name] > 4*first {
					t.Errorf("%.0f buffers, want within 4x the first page's %.0f", buffers[depth.name], first)
				}
			}
		})
	}
}
