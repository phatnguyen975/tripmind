//go:build integration

package placesintegration

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
	"github.com/pressly/goose/v3"
)

// Synthetic accounts and a retired place for the activity schema suite.
const (
	schemaMemberA   = "00000000-0000-0000-0000-0000000000a1"
	schemaMemberB   = "00000000-0000-0000-0000-0000000000a2"
	schemaGroup     = "00000000-0000-0000-0000-0000000000b1"
	schemaPlace     = "p001"
	schemaOtherSpot = "p002"
	// schemaRetired is a stable place identity that no release publishes.
	schemaRetired = "p-retired"
)

// activityTables are the tables FEAT-005's single migration (00008) creates.
var activityTables = []string{"saved_places", "place_check_ins", "place_reviews"}

// activityVersion is the migration number of the place activity schema.
const activityVersion = 8

func activityMustExec(t *testing.T, ctx context.Context, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.ExecContext(ctx, query, args...); err != nil {
		t.Fatalf("%s: %v", strings.Join(strings.Fields(query), " "), err)
	}
}

func activityTableExists(t *testing.T, ctx context.Context, db *sql.DB, table string) bool {
	t.Helper()
	var exists bool
	if err := db.QueryRowContext(ctx, `SELECT to_regclass('public.' || $1) IS NOT NULL`, table).Scan(&exists); err != nil {
		t.Fatal(err)
	}
	return exists
}

func activityCount(t *testing.T, ctx context.Context, db *sql.DB, from string) int {
	t.Helper()
	var n int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM "+from).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func activityVersionOf(t *testing.T, ctx context.Context, migrations *goose.Provider) int64 {
	t.Helper()
	version, err := migrations.GetDBVersion(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return version
}

func requireSQLState(t *testing.T, err error, want string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		t.Fatalf("error = %v; want SQLSTATE %s", err, want)
	}
	if pgErr.Code != want {
		t.Fatalf("SQLSTATE = %s (%s); want %s", pgErr.Code, pgErr.Message, want)
	}
}

func seedSchemaAccounts(t *testing.T, ctx context.Context, db *sql.DB) {
	t.Helper()
	activityMustExec(t, ctx, db, `INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at) VALUES
		($1, 'a@example.test', 'A', 'member', 'active', 'hash', now()),
		($2, 'b@example.test', 'B', 'member', 'active', 'hash', now())`, schemaMemberA, schemaMemberB)
}

// migratedActivityDatabase returns a database at migration 00008 with two
// members and the hcm-r1 release, plus a place no release publishes.
func migratedActivityDatabase(t *testing.T) (context.Context, *sql.DB, *goose.Provider, string) {
	t.Helper()
	ctx, db, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.UpTo(ctx, activityVersion); err != nil {
		t.Fatal(err)
	}
	seedSchemaAccounts(t, ctx, db)
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(ctx) })
	(&placesStore{t: t, ctx: ctx, conn: conn, database: config.PostgreSQLConfig{DSN: dsn}}).seedHcmR1()
	activityMustExec(t, ctx, db, `INSERT INTO places (id) VALUES ($1)`, schemaRetired)
	return ctx, db, migrations, dsn
}

// TestActivitySchemaMigrates covers T01.1-AC-01: the single activity
// migration applies to an empty database and to one at 00007 with accounts,
// groups and an hcm-r1 import, and its Down is guarded.
func TestActivitySchemaMigrates(t *testing.T) {
	t.Run("empty database", func(t *testing.T) {
		ctx, db, migrations, _ := integrationtest.Postgres(t)
		if _, err := migrations.UpTo(ctx, activityVersion); err != nil {
			t.Fatal(err)
		}
		if version := activityVersionOf(t, ctx, migrations); version != activityVersion {
			t.Fatalf("version after Up = %d; want %d", version, activityVersion)
		}
		for _, table := range activityTables {
			if !activityTableExists(t, ctx, db, table) {
				t.Errorf("table %s is missing after Up", table)
			}
		}
	})
}

// TestActivitySchemaUpgradeKeepsExistingRows seeds a database at 00007 and
// checks the upgrade leaves every row in place and discovery reading the
// active release.
func TestActivitySchemaUpgradeKeepsExistingRows(t *testing.T) {
	ctx, db, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.UpTo(ctx, 7); err != nil {
		t.Fatal(err)
	}
	for _, table := range activityTables {
		if activityTableExists(t, ctx, db, table) {
			t.Fatalf("table %s exists before the activity migration", table)
		}
	}
	seedSchemaAccounts(t, ctx, db)
	// The organizer key is deferred, so the group and its membership commit together.
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`INSERT INTO travel_groups (id, name, organizer_account_id, created_at) VALUES ($1, 'Saigon', $2, now())`,
		`INSERT INTO group_memberships (group_id, account_id, joined_at) VALUES ($1, $2, now())`,
	} {
		if _, err := tx.ExecContext(ctx, statement, schemaGroup, schemaMemberA); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(ctx) })
	base := (&placesStore{t: t, ctx: ctx, conn: conn, database: config.PostgreSQLConfig{DSN: dsn}}).seedHcmR1()

	before := map[string]int{}
	tables := []string{"accounts", "travel_groups", "group_memberships", "checked_releases", "checked_places", "places"}
	for _, table := range tables {
		before[table] = activityCount(t, ctx, db, table)
	}
	if before["accounts"] != 2 || before["checked_places"] != len(base.Places) {
		t.Fatalf("seed counts = %v", before)
	}

	if _, err := migrations.UpTo(ctx, activityVersion); err != nil {
		t.Fatal(err)
	}
	if version := activityVersionOf(t, ctx, migrations); version != activityVersion {
		t.Fatalf("version after upgrade = %d; want %d", version, activityVersion)
	}
	for _, table := range tables {
		if got := activityCount(t, ctx, db, table); got != before[table] {
			t.Errorf("%s rows after upgrade = %d; want %d", table, got, before[table])
		}
	}
	var organizer, name string
	if err := db.QueryRowContext(ctx, `SELECT organizer_account_id::text, name FROM travel_groups WHERE id = $1`, schemaGroup).Scan(&organizer, &name); err != nil || organizer != schemaMemberA || name != "Saigon" {
		t.Fatalf("group after upgrade = %q %q, err %v", organizer, name, err)
	}

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	release, err := postgres.PlaceCatalog{Pool: pool}.ActiveRelease(ctx)
	if err != nil || release.Version != "hcm-r1" {
		t.Fatalf("active release after upgrade = %+v, err %v; want hcm-r1", release, err)
	}
}

// TestActivitySchemaGuardedDown covers the Down half of T01.1-AC-01: it
// refuses while any activity table holds data and succeeds on empty tables.
func TestActivitySchemaGuardedDown(t *testing.T) {
	populate := map[string]string{
		"saved_places":    `INSERT INTO saved_places (account_id, place_id, saved_at) VALUES ('` + schemaMemberA + `', '` + schemaPlace + `', now())`,
		"place_check_ins": `INSERT INTO place_check_ins (id, account_id, place_id, checked_in_at) VALUES (gen_random_uuid(), '` + schemaMemberA + `', '` + schemaPlace + `', now())`,
		"place_reviews": `WITH visit AS (
				INSERT INTO place_check_ins (id, account_id, place_id, checked_in_at) VALUES (gen_random_uuid(), '` + schemaMemberA + `', '` + schemaPlace + `', now()) RETURNING id)
			INSERT INTO place_reviews (account_id, place_id, check_in_id, stars, rated_at)
			SELECT '` + schemaMemberA + `', '` + schemaPlace + `', id, 4, now() FROM visit`,
	}
	for _, table := range activityTables {
		t.Run("refuses while "+table+" holds data", func(t *testing.T) {
			ctx, db, migrations, _ := migratedActivityDatabase(t)
			activityMustExec(t, ctx, db, populate[table])
			if _, err := migrations.Down(ctx); err == nil {
				t.Fatalf("Down accepted populated %s", table)
			}
			for _, name := range activityTables {
				if !activityTableExists(t, ctx, db, name) {
					t.Errorf("refused Down still dropped %s", name)
				}
			}
			if version := activityVersionOf(t, ctx, migrations); version != activityVersion {
				t.Fatalf("version after refused Down = %d; want %d", version, activityVersion)
			}
		})
	}

	t.Run("succeeds on empty tables", func(t *testing.T) {
		ctx, db, migrations, _ := migratedActivityDatabase(t)
		if _, err := migrations.Down(ctx); err != nil {
			t.Fatalf("Down of empty activity tables: %v", err)
		}
		for _, table := range activityTables {
			if activityTableExists(t, ctx, db, table) {
				t.Errorf("table %s survived Down of an empty schema", table)
			}
		}
		if version := activityVersionOf(t, ctx, migrations); version != activityVersion-1 {
			t.Fatalf("version after Down = %d; want %d", version, activityVersion-1)
		}
	})
}

// TestSavedPlacesSchema covers T01.1-AC-02.
func TestSavedPlacesSchema(t *testing.T) {
	ctx, db, _, _ := migratedActivityDatabase(t)
	insert := func(account, place string) error {
		_, err := db.ExecContext(ctx, `INSERT INTO saved_places (account_id, place_id, saved_at) VALUES ($1, $2, now())`, account, place)
		return err
	}

	if err := insert(schemaMemberA, schemaPlace); err != nil {
		t.Fatal(err)
	}
	t.Run("one row per account and place", func(t *testing.T) {
		requireSQLState(t, insert(schemaMemberA, schemaPlace), "23505")
		if err := insert(schemaMemberB, schemaPlace); err != nil {
			t.Fatalf("another member saving the same place: %v", err)
		}
	})
	t.Run("references the account and the stable place identity", func(t *testing.T) {
		requireSQLState(t, insert("00000000-0000-0000-0000-0000000000ff", schemaOtherSpot), "23503")
		requireSQLState(t, insert(schemaMemberA, "p999"), "23503")
	})
	t.Run("a place outside the active release stays storable", func(t *testing.T) {
		if err := insert(schemaMemberA, schemaRetired); err != nil {
			t.Fatalf("saving a retired place: %v", err)
		}
	})

	t.Run("the saved-list index serves keyset paging", func(t *testing.T) {
		var indexName, definition string
		err := db.QueryRowContext(ctx, `SELECT indexname, indexdef FROM pg_indexes
			WHERE schemaname = 'public' AND tablename = 'saved_places' AND indexdef LIKE '%(account_id, saved_at DESC, place_id)'`).Scan(&indexName, &definition)
		if err != nil {
			t.Fatalf("no saved-list index on (account_id, saved_at DESC, place_id): %v", err)
		}

		// Many members each save every place, so one account's rows are a small
		// part of the table and an index is worth using.
		activityMustExec(t, ctx, db, `INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at)
			SELECT ('10000000-0000-0000-0000-' || lpad(n::text, 12, '0'))::uuid, 'seed' || n || '@example.test', 'Seed', 'member', 'active', 'hash', now()
			FROM generate_series(1, 40) AS n`)
		activityMustExec(t, ctx, db, `INSERT INTO saved_places (account_id, place_id, saved_at)
			SELECT a.id, p.id, timestamptz '2026-12-01 00:00:00+00' + (row_number() OVER (PARTITION BY a.id ORDER BY p.id) % 20) * interval '1 hour'
			FROM accounts a CROSS JOIN places p WHERE a.email LIKE 'seed%@example.test'`)
		activityMustExec(t, ctx, db, `ANALYZE saved_places`)

		rows, err := db.QueryContext(ctx, `EXPLAIN (COSTS OFF) SELECT place_id FROM saved_places
			WHERE account_id = '10000000-0000-0000-0000-000000000007'
				AND (saved_at < timestamptz '2026-12-01 10:00:00+00' OR (saved_at = timestamptz '2026-12-01 10:00:00+00' AND place_id > 'p050'))
			ORDER BY saved_at DESC, place_id LIMIT 21`)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = rows.Close() }()
		var plan []string
		for rows.Next() {
			var line string
			if err := rows.Scan(&line); err != nil {
				t.Fatal(err)
			}
			plan = append(plan, line)
		}
		joined := strings.Join(plan, "\n")
		if !strings.Contains(joined, indexName) || strings.Contains(joined, "Sort") {
			t.Fatalf("keyset plan does not read the saved-list index in order:\n%s", joined)
		}
	})
}

// TestCheckInAndReviewSchema covers T01.1-AC-03.
func TestCheckInAndReviewSchema(t *testing.T) {
	ctx, db, _, _ := migratedActivityDatabase(t)
	checkIn := func(account, place, at string) (string, error) {
		var id string
		err := db.QueryRowContext(ctx, `INSERT INTO place_check_ins (id, account_id, place_id, checked_in_at)
			VALUES (gen_random_uuid(), $1, $2, $3::timestamptz) RETURNING id::text`, account, place, at).Scan(&id)
		return id, err
	}
	localDate := func(id string) string {
		var date string
		if err := db.QueryRowContext(ctx, `SELECT local_date::text FROM place_check_ins WHERE id = $1`, id).Scan(&date); err != nil {
			t.Fatal(err)
		}
		return date
	}
	rate := func(account, place, checkInID string, stars int) error {
		_, err := db.ExecContext(ctx, `INSERT INTO place_reviews (account_id, place_id, check_in_id, stars, rated_at)
			VALUES ($1, $2, $3, $4, now())`, account, place, checkInID, stars)
		return err
	}

	t.Run("local_date follows Ho Chi Minh City time", func(t *testing.T) {
		before, err := checkIn(schemaMemberA, schemaPlace, "2026-12-08 16:59:59Z")
		if err != nil {
			t.Fatal(err)
		}
		after, err := checkIn(schemaMemberA, schemaPlace, "2026-12-08 17:00:00Z")
		if err != nil {
			t.Fatal(err)
		}
		if got := localDate(before); got != "2026-12-08" {
			t.Errorf("local_date of 16:59:59Z = %s; want 2026-12-08", got)
		}
		if got := localDate(after); got != "2026-12-09" {
			t.Errorf("local_date of 17:00:00Z = %s; want 2026-12-09", got)
		}
	})

	t.Run("local_date cannot be written", func(t *testing.T) {
		_, err := db.ExecContext(ctx, `INSERT INTO place_check_ins (id, account_id, place_id, checked_in_at, local_date)
			VALUES (gen_random_uuid(), $1, $2, now(), '2000-01-01')`, schemaMemberA, schemaOtherSpot)
		requireSQLState(t, err, "428C9")
	})

	t.Run("the daily key admits one visit per member, place and day", func(t *testing.T) {
		if _, err := checkIn(schemaMemberA, schemaOtherSpot, "2026-12-10 01:00:00Z"); err != nil {
			t.Fatal(err)
		}
		_, err := checkIn(schemaMemberA, schemaOtherSpot, "2026-12-10 09:00:00Z") // same local day
		requireSQLState(t, err, "23505")
		if _, err := checkIn(schemaMemberB, schemaOtherSpot, "2026-12-10 09:00:00Z"); err != nil {
			t.Fatalf("another member on the same day: %v", err)
		}
		if _, err := checkIn(schemaMemberA, schemaPlace, "2026-12-10 09:00:00Z"); err != nil {
			t.Fatalf("another place on the same day: %v", err)
		}
	})

	own, err := checkIn(schemaMemberA, schemaRetired, "2026-12-11 02:00:00Z")
	if err != nil {
		t.Fatalf("a check-in at a place outside the active release: %v", err)
	}

	t.Run("stars are limited to 1 to 5", func(t *testing.T) {
		for _, stars := range []int{0, 6} {
			requireSQLState(t, rate(schemaMemberA, schemaRetired, own, stars), "23514")
		}
		if got := activityCount(t, ctx, db, "place_reviews"); got != 0 {
			t.Fatalf("reviews after rejected stars = %d; want 0", got)
		}
	})

	t.Run("one review per member and place, stored for a retired place", func(t *testing.T) {
		if err := rate(schemaMemberA, schemaRetired, own, 5); err != nil {
			t.Fatalf("rating a retired place: %v", err)
		}
		requireSQLState(t, rate(schemaMemberA, schemaRetired, own, 3), "23505")
	})

	t.Run("the scoped key rejects another member's or another place's check-in", func(t *testing.T) {
		theirs, err := checkIn(schemaMemberB, schemaPlace, "2026-12-12 02:00:00Z")
		if err != nil {
			t.Fatal(err)
		}
		mine, err := checkIn(schemaMemberA, schemaPlace, "2026-12-12 02:00:00Z")
		if err != nil {
			t.Fatal(err)
		}
		requireSQLState(t, rate(schemaMemberA, schemaPlace, theirs, 4), "23503")   // another member's visit
		requireSQLState(t, rate(schemaMemberA, schemaOtherSpot, mine, 4), "23503") // a visit at another place
		if err := rate(schemaMemberA, schemaPlace, mine, 4); err != nil {
			t.Fatalf("rating with own check-in at the same place: %v", err)
		}
	})
}
