//go:build integration

package stopfeedbackintegration

import (
	"context"
	"database/sql"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

const stopReportsVersion int64 = 19

var (
	linhID    = "00000000-0000-0000-0000-0000000000a1"
	minhID    = "00000000-0000-0000-0000-0000000000a2"
	releaseID = "00000000-0000-0000-0000-0000000000b1"
	sessionID = "00000000-0000-0000-0000-0000000000c1"
	schedID   = "00000000-0000-0000-0000-0000000000d1"
	stopOneID = "00000000-0000-0000-0000-0000000000e1"
	stopTwoID = "00000000-0000-0000-0000-0000000000e2"
)

// TestStopReportsSchemaMigrates covers FEAT-011-T01.1-AC-01, AC-02, and AC-03:
// migration 00019 applies cleanly and upgrades from 00018 without modifying
// existing planning or place data, enforces reason/FK/uniqueness constraints,
// and guards Down against dropping non-empty reports.
func TestStopReportsSchemaMigrates(t *testing.T) {
	t.Run("empty database", func(t *testing.T) {
		ctx, db, migrations, _ := integrationtest.Postgres(t)
		if _, err := migrations.UpTo(ctx, stopReportsVersion); err != nil {
			t.Fatal(err)
		}
		if version := mustVersion(t, ctx, migrations); version != stopReportsVersion {
			t.Fatalf("latest version after Up = %d; want %d", version, stopReportsVersion)
		}
		if !tableExists(t, ctx, db, "stop_reports") {
			t.Fatal("table stop_reports is missing after Up")
		}
		for _, idx := range []string{
			"stop_reports_reporter_reported_idx",
			"stop_reports_schedule_reported_idx",
			"stop_reports_stop_reported_idx",
			"stop_reports_admin_reported_idx",
		} {
			if !indexExists(t, ctx, db, idx) {
				t.Errorf("index %s is missing after Up", idx)
			}
		}
	})

	t.Run("upgrade from 00018 preserves existing rows", func(t *testing.T) {
		ctx, db, migrations, _ := integrationtest.Postgres(t)
		if _, err := migrations.UpTo(ctx, stopReportsVersion-1); err != nil {
			t.Fatal(err)
		}
		seedScheduleData(t, ctx, db)
		if tableExists(t, ctx, db, "stop_reports") {
			t.Fatal("stop_reports already exists at 00018")
		}
		beforePlaces := rowCount(t, ctx, db, "checked_places")
		beforeStops := rowCount(t, ctx, db, "schedule_stops")

		if _, err := migrations.UpTo(ctx, stopReportsVersion); err != nil {
			t.Fatal(err)
		}
		if version := mustVersion(t, ctx, migrations); version != stopReportsVersion {
			t.Fatalf("latest version after upgrade = %d; want %d", version, stopReportsVersion)
		}
		if !tableExists(t, ctx, db, "stop_reports") {
			t.Fatal("stop_reports missing after upgrade")
		}
		if got := rowCount(t, ctx, db, "checked_places"); got != beforePlaces {
			t.Errorf("checked_places count = %d; want %d", got, beforePlaces)
		}
		if got := rowCount(t, ctx, db, "schedule_stops"); got != beforeStops {
			t.Errorf("schedule_stops count = %d; want %d", got, beforeStops)
		}
	})

	t.Run("constraints and guarded Down", func(t *testing.T) {
		ctx, db, migrations, _ := integrationtest.Postgres(t)
		if _, err := migrations.UpTo(ctx, stopReportsVersion); err != nil {
			t.Fatal(err)
		}
		seedScheduleData(t, ctx, db)

		// Valid insert succeeds.
		insertReport(t, ctx, db, "00000000-0000-0000-0000-000000000f01", linhID, schedID, 1, stopOneID, "closed")

		// Invalid reason is rejected by CHECK constraint.
		if err := tryInsertReport(ctx, db, "00000000-0000-0000-0000-000000000f02", linhID, schedID, 1, stopOneID, "crowded"); err == nil {
			t.Error("expected CHECK error for unsupported reason 'crowded'")
		}

		// Wrong revision for stopOneID is rejected by scoped FK.
		if err := tryInsertReport(ctx, db, "00000000-0000-0000-0000-000000000f03", linhID, schedID, 2, stopOneID, "closed"); err == nil {
			t.Error("expected FK error for stopOneID at revision 2")
		}

		// Nonexistent stop is rejected by scoped FK.
		if err := tryInsertReport(ctx, db, "00000000-0000-0000-0000-000000000f04", linhID, schedID, 1, "00000000-0000-0000-0000-000000000fff", "closed"); err == nil {
			t.Error("expected FK error for nonexistent stop")
		}

		// Duplicate (reporter, schedule, revision, stop, reason) is rejected.
		if err := tryInsertReport(ctx, db, "00000000-0000-0000-0000-000000000f05", linhID, schedID, 1, stopOneID, "closed"); err == nil {
			t.Error("expected UNIQUE error for duplicate report")
		}

		// Distinct reason for same reporter/stop/revision succeeds.
		insertReport(t, ctx, db, "00000000-0000-0000-0000-000000000f06", linhID, schedID, 1, stopOneID, "wrong_price")

		// Same reason for distinct reporter succeeds.
		insertReport(t, ctx, db, "00000000-0000-0000-0000-000000000f07", minhID, schedID, 1, stopOneID, "closed")

		// Guarded Down refuses to drop non-empty stop_reports.
		if _, err := migrations.Down(ctx); err == nil {
			t.Fatal("Down accepted populated stop_reports table")
		}
		if !tableExists(t, ctx, db, "stop_reports") {
			t.Fatal("refused Down still dropped stop_reports")
		}
	})
}

func seedScheduleData(t *testing.T, ctx context.Context, db *sql.DB) {
	t.Helper()
	mustExec(t, ctx, db, `INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at) VALUES
		($1, 'linh@example.test', 'Linh', 'member', 'active', 'hash', now()),
		($2, 'minh@example.test', 'Minh', 'member', 'active', 'hash', now())`, linhID, minhID)
	mustExec(t, ctx, db, `INSERT INTO places (id) VALUES ('p001'), ('p002')`)
	mustExec(t, ctx, db, `INSERT INTO checked_releases (
		id, version, content_digest, published_at, is_active,
		travel_method, travel_source, travel_computed_on
	) VALUES (
		$1, '2026.12.18', sha256('rel'::bytea), '2026-12-18 00:00:00+00', true,
		'haversine', 'checked', '2026-12-18'
	)`, releaseID)
	mustExec(t, ctx, db, `INSERT INTO checked_places (
		release_id, place_id, name, name_vi, category, category_vi,
		district, address, description, latitude, longitude, coord_precision,
		indoor_outdoor, listed_visit_price_vnd, has_default_visit_price,
		price_level, typical_duration_min, interests, checked_at, sources
	) VALUES (
		$1, 'p001', 'Independence Palace', 'Dinh Độc Lập', 'museum', 'Bảo tàng',
		'District 1', '135 Nam Ky Khoi Nghia', 'Historic landmark', 10.7769, 106.6953, 'poi',
		'indoor', 65000, true, 2, 60, ARRAY['history'], '2026-12-18', '[]'::jsonb
	), (
		$1, 'p002', 'Ben Thanh Market', 'Chợ Bến Thành', 'market', 'Chợ',
		'District 1', 'Le Loi', 'Central market', 10.7725, 106.6980, 'poi',
		'indoor', 0, false, 2, 60, ARRAY['shopping'], '2026-12-18', '[]'::jsonb
	)`, releaseID)
	mustExec(t, ctx, db, `INSERT INTO planning_sessions (
		id, creator_id, mode, state, input_revision, draft_revision, request, created_at, updated_at
	) VALUES (
		$1, $2, 'manual', 'saved', 1, 1, '{}'::jsonb,
		'2026-12-18 01:00:00+00', '2026-12-18 01:00:00+00'
	)`, sessionID, linhID)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `INSERT INTO schedules (
		id, session_id, creator_id, mode, current_revision_no, created_at, updated_at
	) VALUES (
		$1, $2, $3, 'manual', 2,
		'2026-12-18 01:05:00+00', '2026-12-18 01:10:00+00'
	)`, schedID, sessionID, linhID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO schedule_revisions (
		schedule_id, revision_no, accepted_by, accepted_at, checked_release_id,
		origin_place_id, start_date, end_date, day_windows, budget_vnd, warnings, weather_evidence
	) VALUES (
		$1, 1, $3, '2026-12-18 01:05:00+00', $2,
		'p001', '2027-01-01', '2027-01-01', '[{"date":"2027-01-01","startMinute":540,"endMinute":720}]'::jsonb, 500000, '[]'::jsonb, '{}'::jsonb
	), (
		$1, 2, $3, '2026-12-18 01:10:00+00', $2,
		'p001', '2027-01-01', '2027-01-01', '[{"date":"2027-01-01","startMinute":540,"endMinute":720}]'::jsonb, 500000, '[]'::jsonb, '{}'::jsonb
	)`, schedID, releaseID, linhID); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	mustExec(t, ctx, db, `INSERT INTO schedule_stops (
		schedule_id, revision_no, stop_id, day_date, position,
		starts_at, ends_at, checked_release_id, place_id
	) VALUES (
		$1, 1, $2, '2027-01-01', 1,
		'2027-01-01 09:00:00+07', '2027-01-01 10:00:00+07', $3, 'p001'
	), (
		$1, 2, $4, '2027-01-01', 1,
		'2027-01-01 09:00:00+07', '2027-01-01 10:00:00+07', $3, 'p002'
	)`, schedID, stopOneID, releaseID, stopTwoID)
}

func insertReport(t *testing.T, ctx context.Context, db *sql.DB, id, reporterID, scheduleID string, rev int64, stopID, reason string) {
	t.Helper()
	if err := tryInsertReport(ctx, db, id, reporterID, scheduleID, rev, stopID, reason); err != nil {
		t.Fatalf("insert stop_report %s failed: %v", id, err)
	}
}

func tryInsertReport(ctx context.Context, db *sql.DB, id, reporterID, scheduleID string, rev int64, stopID, reason string) error {
	_, err := db.ExecContext(ctx, `INSERT INTO stop_reports (
		id, reporter_id, schedule_id, revision_no, stop_id, reason, reported_at
	) VALUES ($1, $2, $3, $4, $5, $6, '2026-12-18 02:00:00+00')`,
		id, reporterID, scheduleID, rev, stopID, reason)
	return err
}

func mustVersion(t *testing.T, ctx context.Context, migrations interface {
	GetDBVersion(context.Context) (int64, error)
}) int64 {
	t.Helper()
	v, err := migrations.GetDBVersion(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func tableExists(t *testing.T, ctx context.Context, db *sql.DB, name string) bool {
	t.Helper()
	var exists bool
	if err := db.QueryRowContext(ctx, `SELECT to_regclass($1) IS NOT NULL`, "public."+name).Scan(&exists); err != nil {
		t.Fatal(err)
	}
	return exists
}

func indexExists(t *testing.T, ctx context.Context, db *sql.DB, name string) bool {
	t.Helper()
	var exists bool
	if err := db.QueryRowContext(ctx, `SELECT to_regclass($1) IS NOT NULL`, "public."+name).Scan(&exists); err != nil {
		t.Fatal(err)
	}
	return exists
}

func rowCount(t *testing.T, ctx context.Context, db *sql.DB, table string) int64 {
	t.Helper()
	var n int64
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM "+table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func mustExec(t *testing.T, ctx context.Context, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.ExecContext(ctx, query, args...); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}
