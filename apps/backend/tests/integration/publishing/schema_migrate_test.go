//go:build integration

package publishingintegration

import (
	"context"
	"database/sql"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

// priorTables are the tables whose rows the publishing migration must leave
// untouched, in the order the seed creates them.
var priorTables = []string{
	"accounts", "travel_groups", "group_memberships", "places", "checked_releases", "checked_places",
	"saved_places", "place_check_ins", "place_reviews", "planning_sessions", "schedules", "schedule_revisions",
}

// TestPublishingSchemaMigrates covers FEAT-012-T01.1-AC-01: the single
// publishing migration applies to an empty database and to one at 00011 with
// account, group, place activity and planning data, and its Down refuses to
// drop member content.
func TestPublishingSchemaMigrates(t *testing.T) {
	t.Run("empty database", func(t *testing.T) {
		ctx, db, migrations, _ := integrationtest.Postgres(t)
		if _, err := migrations.UpTo(ctx, publishingVersion); err != nil {
			t.Fatal(err)
		}
		if version := mustVersion(t, ctx, migrations); version != publishingVersion {
			t.Fatalf("latest version after Up = %d; want %d", version, publishingVersion)
		}
		for _, table := range publishingTables {
			if !tableExists(t, ctx, db, table) {
				t.Errorf("table %s is missing after Up", table)
			}
		}
	})

	t.Run("upgrade from 00011 keeps existing rows unchanged", func(t *testing.T) {
		ctx, db, migrations, _ := integrationtest.Postgres(t)
		if _, err := migrations.UpTo(ctx, publishingVersion-1); err != nil {
			t.Fatal(err)
		}
		seedPriorData(t, ctx, db)
		for _, table := range publishingTables {
			if tableExists(t, ctx, db, table) {
				t.Fatalf("table %s exists before the publishing migration", table)
			}
		}
		before := fingerprints(t, ctx, db)
		for _, table := range priorTables {
			if before[table].rows == 0 {
				t.Fatalf("seed left %s empty", table)
			}
		}

		if _, err := migrations.UpTo(ctx, publishingVersion); err != nil {
			t.Fatal(err)
		}
		if version := mustVersion(t, ctx, migrations); version != publishingVersion {
			t.Fatalf("latest version after Up = %d; want %d", version, publishingVersion)
		}
		for _, table := range publishingTables {
			if !tableExists(t, ctx, db, table) {
				t.Errorf("table %s is missing after the upgrade", table)
			}
		}
		after := fingerprints(t, ctx, db)
		for _, table := range priorTables {
			if after[table] != before[table] {
				t.Errorf("%s changed by the upgrade: before %+v, after %+v", table, before[table], after[table])
			}
		}
	})

	t.Run("guarded Down", func(t *testing.T) {
		ctx, db, migrations, _ := integrationtest.Postgres(t)
		if _, err := migrations.UpTo(ctx, publishingVersion); err != nil {
			t.Fatal(err)
		}
		if version := mustVersion(t, ctx, migrations); version != publishingVersion {
			t.Fatalf("latest version after Up = %d; want %d", version, publishingVersion)
		}
		seedAccounts(t, ctx, db)
		mustInsertMoment(t, ctx, db, postOne, lanID, "key-0000000000001")
		mustExec(t, ctx, db, `INSERT INTO post_likes (post_id, account_id) VALUES ($1, $2)`, postOne, minhID)
		mustExec(t, ctx, db, `INSERT INTO post_comments (id, post_id, author_id, body, created_at, create_key, create_digest)
			VALUES ('00000000-0000-0000-0000-0000000000d1', $1, $2, 'Looks great', '2026-12-09 03:00:00+00', 'comment-key-00001', sha256('c1'::bytea))`, postOne, minhID)

		if _, err := migrations.Down(ctx); err == nil {
			t.Fatal("Down accepted populated publishing tables")
		}
		for _, table := range publishingTables {
			if !tableExists(t, ctx, db, table) {
				t.Errorf("refused Down still dropped %s", table)
			}
		}
		if got := count(t, ctx, db, "posts"); got != 1 {
			t.Fatalf("posts after refused Down = %d; want 1", got)
		}
		if version := mustVersion(t, ctx, migrations); version != publishingVersion {
			t.Fatalf("version after refused Down = %d; want %d", version, publishingVersion)
		}

		mustExecTx(t, ctx, db,
			`DELETE FROM post_comments`, `DELETE FROM post_likes`, `DELETE FROM post_revisions`, `DELETE FROM posts`)
		if _, err := migrations.Down(ctx); err != nil {
			t.Fatalf("Down of empty publishing tables: %v", err)
		}
		for _, table := range publishingTables {
			if tableExists(t, ctx, db, table) {
				t.Errorf("table %s survived Down of an empty schema", table)
			}
		}
		if version := mustVersion(t, ctx, migrations); version != publishingVersion-1 {
			t.Fatalf("version after Down = %d; want %d", version, publishingVersion-1)
		}
	})
}

// fingerprint summarizes one table so a before and after read can be compared
// without listing every column.
type fingerprint struct {
	rows int
	hash string
}

func fingerprints(t *testing.T, ctx context.Context, db *sql.DB) map[string]fingerprint {
	t.Helper()
	out := make(map[string]fingerprint, len(priorTables))
	for _, table := range priorTables {
		var f fingerprint
		err := db.QueryRowContext(ctx, `SELECT count(*), coalesce(md5(string_agg(t::text, '|' ORDER BY t::text)), '') FROM `+table+` AS t`).Scan(&f.rows, &f.hash)
		if err != nil {
			t.Fatalf("fingerprint %s: %v", table, err)
		}
		out[table] = f
	}
	return out
}

// seedPriorData stores accounts, a group, place activity and a saved planning
// schedule, as a database at 00011 holds them.
func seedPriorData(t *testing.T, ctx context.Context, db *sql.DB) {
	t.Helper()
	seedAccounts(t, ctx, db)
	mustExecTx(t, ctx, db,
		`INSERT INTO travel_groups (id, name, organizer_account_id, created_at)
			VALUES ('`+groupID+`', 'Saigon weekend', '`+lanID+`', '2026-12-01 03:00:00+00')`,
		`INSERT INTO group_memberships (group_id, account_id, joined_at) VALUES
			('`+groupID+`', '`+lanID+`', '2026-12-01 03:00:00+00'),
			('`+groupID+`', '`+minhID+`', '2026-12-02 03:00:00+00')`)

	mustExec(t, ctx, db, `INSERT INTO places (id) VALUES ('p001'), ('p002')`)
	mustExec(t, ctx, db, `INSERT INTO checked_releases
		(id, version, content_digest, published_at, is_active, travel_method, travel_source, travel_computed_on)
		VALUES ('00000000-0000-0000-0000-0000000000e0', 'hcm-r1', sha256('release'::bytea), '2026-12-01 00:00:00+00', true, 'fixture', 'fixture', '2026-12-01')`)
	mustExec(t, ctx, db, `INSERT INTO checked_places
		(release_id, place_id, name_vi, category, category_vi, district, address, description, latitude, longitude,
		 coord_precision, indoor_outdoor, listed_visit_price_vnd, has_default_visit_price, price_level, typical_duration_min,
		 interests, checked_at, sources, search_document)
		VALUES ('00000000-0000-0000-0000-0000000000e0', 'p001', 'Bánh mì Huỳnh Hoa', 'Food', 'Ẩm thực', 'District 1', '26 Lê Thị Riêng',
		 'Bakery stall', 10.77, 106.69, 'poi', 'indoor', 0, false, 1, 30, '{food}', '2026-12-01', '[]', ''::tsvector)`)
	mustExec(t, ctx, db, `INSERT INTO saved_places (account_id, place_id, saved_at) VALUES ($1, 'p002', '2026-12-05 03:00:00+00')`, lanID)
	mustExec(t, ctx, db, `INSERT INTO place_check_ins (id, account_id, place_id, checked_in_at)
		VALUES ('00000000-0000-0000-0000-0000000000f1', $1, 'p001', '2026-12-06 03:00:00+00')`, lanID)
	mustExec(t, ctx, db, `INSERT INTO place_reviews (account_id, place_id, check_in_id, stars, rated_at)
		VALUES ($1, 'p001', '00000000-0000-0000-0000-0000000000f1', 5, '2026-12-06 04:00:00+00')`, lanID)

	mustExec(t, ctx, db, `INSERT INTO planning_sessions
		(id, creator_id, mode, state, input_revision, draft_revision, request, draft, created_at, updated_at)
		VALUES ('00000000-0000-0000-0000-0000000000e1', $1, 'manual', 'saved', 1, 1, '{"v": 1}', '{"v": 1}',
		        '2026-12-07 03:00:00+00', '2026-12-07 03:00:00+00')`, lanID)
	mustExecTx(t, ctx, db,
		`INSERT INTO schedules (id, session_id, creator_id, group_id, mode, current_revision_no, created_at, updated_at)
			VALUES ('00000000-0000-0000-0000-0000000000e2', '00000000-0000-0000-0000-0000000000e1', '`+lanID+`', NULL, 'manual', 1,
			        '2026-12-07 04:00:00+00', '2026-12-07 04:00:00+00')`,
		`INSERT INTO schedule_revisions (schedule_id, revision_no, accepted_by, accepted_at, checked_release_id, origin_place_id,
				start_date, end_date, day_windows, budget_vnd, warnings, weather_evidence)
			VALUES ('00000000-0000-0000-0000-0000000000e2', 1, '`+lanID+`', '2026-12-07 04:00:00+00', '00000000-0000-0000-0000-0000000000e0', 'p001',
			        '2026-12-12', '2026-12-12', '[{"date": "2026-12-12", "opensAtMinute": 480, "closesAtMinute": 1320}]', 1000000, '[]', '{}')`)
}
