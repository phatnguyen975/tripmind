//go:build integration

package planningintegration

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
)

// planningVersion is the migration number of the first planning schema.
const planningVersion = 9

// planningTables are the tables FEAT-004's single migration (00009) creates.
var planningTables = []string{
	"planning_sessions", "schedules", "schedule_revisions", "schedule_participants", "schedule_stops",
	"schedule_stop_options", "planning_calendar_uses", "schedule_save_requests", "planning_events",
}

// Synthetic identities for the schema suite. Linh and Minh come from seedGroup.
const (
	sessionOne  = "00000000-0000-0000-0000-0000000000e1"
	sessionTwo  = "00000000-0000-0000-0000-0000000000e2"
	scheduleOne = "00000000-0000-0000-0000-0000000000f1"
	stopOne     = "00000000-0000-0000-0000-0000000000d1"
	stopTwo     = "00000000-0000-0000-0000-0000000000d2"
)

func (s *store) tableExists(table string) bool {
	s.t.Helper()
	var exists bool
	if err := s.conn.QueryRow(s.ctx, `SELECT to_regclass('public.' || $1) IS NOT NULL`, table).Scan(&exists); err != nil {
		s.t.Fatal(err)
	}
	return exists
}

func (s *store) count(table string) int {
	s.t.Helper()
	var n int
	if err := s.conn.QueryRow(s.ctx, "SELECT count(*) FROM "+table).Scan(&n); err != nil {
		s.t.Fatal(err)
	}
	return n
}

func (s *store) version() int64 {
	s.t.Helper()
	version, err := s.migrations.GetDBVersion(s.ctx)
	if err != nil {
		s.t.Fatal(err)
	}
	return version
}

func (s *store) releaseID(version string) string {
	s.t.Helper()
	var id string
	if err := s.conn.QueryRow(s.ctx, `SELECT id::text FROM checked_releases WHERE version = $1`, version).Scan(&id); err != nil {
		s.t.Fatal(err)
	}
	return id
}

// requireState fails unless err is a PostgreSQL error with the SQLSTATE and,
// when given, the constraint or index name.
func requireState(t *testing.T, err error, code, constraint string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		t.Fatalf("error = %v; want SQLSTATE %s", err, code)
	}
	if pgErr.Code != code || (constraint != "" && pgErr.ConstraintName != constraint) {
		t.Fatalf("SQLSTATE = %s on %q (%s); want %s on %q", pgErr.Code, pgErr.ConstraintName, pgErr.Message, code, constraint)
	}
}

// session inserts a planning session for Linh with the given state and
// revisions.
func (s *store) session(id, mode, state string, inputRevision, draftRevision int64) error {
	_, err := s.conn.Exec(s.ctx, `INSERT INTO planning_sessions
		(id, creator_id, mode, state, input_revision, draft_revision, request, draft, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, '{"v": 1}', '{"v": 1, "itinerary": []}', '2026-12-07 03:00:00+00', '2026-12-07 03:00:00+00')`,
		id, linhID, mode, state, inputRevision, draftRevision)
	return err
}

func (s *store) mustSession(id string) {
	s.t.Helper()
	if err := s.session(id, "manual", "open", 1, 1); err != nil {
		s.t.Fatal(err)
	}
}

// schedule inserts a schedule of the session with its first revision in one
// transaction, so the deferred current-revision key holds at commit.
func (s *store) schedule(session, schedule, release string) {
	s.t.Helper()
	err := pgx.BeginFunc(s.ctx, s.conn, func(tx pgx.Tx) error {
		if _, err := tx.Exec(s.ctx, `INSERT INTO schedules (id, session_id, creator_id, group_id, mode, current_revision_no, created_at, updated_at)
			VALUES ($1, $2, $3, NULL, 'manual', 1, '2026-12-07 04:00:00+00', '2026-12-07 04:00:00+00')`, schedule, session, linhID); err != nil {
			return err
		}
		_, err := tx.Exec(s.ctx, `INSERT INTO schedule_revisions (schedule_id, revision_no, accepted_by, accepted_at, checked_release_id, origin_place_id,
				start_date, end_date, day_windows, budget_vnd, warnings, weather_evidence)
			VALUES ($1, 1, $2, '2026-12-07 04:00:00+00', $3, 'p001', '2026-12-12', '2026-12-12',
				'[{"date": "2026-12-12", "opensAtMinute": 480, "closesAtMinute": 1320}]', 1000000, '[]', '{}')`, schedule, linhID, release)
		return err
	})
	if err != nil {
		s.t.Fatal(err)
	}
}

// fullGraph stores one session with an accepted schedule that holds a row in
// every planning table.
func (s *store) fullGraph() {
	s.t.Helper()
	release := s.releaseID("hcm-r1")
	s.mustSession(sessionOne)
	s.schedule(sessionOne, scheduleOne, release)
	for _, statement := range []string{
		`INSERT INTO schedule_participants (schedule_id, revision_no, account_id, personal_cap_vnd, estimated_spend_vnd)
			VALUES ('` + scheduleOne + `', 1, '` + linhID + `', NULL, 60000)`,
		`INSERT INTO schedule_stops (schedule_id, revision_no, stop_id, day_date, position, starts_at, ends_at, checked_release_id, place_id)
			VALUES ('` + scheduleOne + `', 1, '` + stopOne + `', '2026-12-12', 1, '2026-12-12 02:00:00+00', '2026-12-12 03:00:00+00', '` + release + `', 'p001')`,
		`INSERT INTO schedule_stop_options (schedule_id, revision_no, stop_id, account_id, option_id, checked_release_id, place_id)
			VALUES ('` + scheduleOne + `', 1, '` + stopOne + `', '` + linhID + `', 'p001-m1', '` + release + `', 'p001')`,
		`INSERT INTO planning_calendar_uses (id, schedule_id, revision_no, calendar_release_id, calendar_year)
			SELECT gen_random_uuid(), '` + scheduleOne + `', 1, id, calendar_year FROM holiday_calendar_releases WHERE calendar_year = 2026`,
		`INSERT INTO schedule_save_requests (actor_id, save_key, request_digest, schedule_id, revision_no)
			VALUES ('` + linhID + `', 'save-1', sha256('reviewed'::bytea), '` + scheduleOne + `', 1)`,
		`INSERT INTO planning_events (session_id, sequence_no, kind, occurred_at, input_revision, draft_revision)
			VALUES ('` + sessionOne + `', 1, 'planning_started', now(), 1, 1)`,
	} {
		s.exec(statement)
	}
}

// TestPlanningSchemaMigrates covers T04.4-AC-01: 00009 applies to an empty
// database, and its Down removes every planning table while none holds a row.
func TestPlanningSchemaMigrates(t *testing.T) {
	s := newStore(t)
	if got := s.version(); got < planningVersion {
		t.Fatalf("version after Up = %d; want >= %d", got, planningVersion)
	}
	for _, table := range planningTables {
		if !s.tableExists(table) {
			t.Errorf("table %s is missing after Up", table)
		}
	}

	if _, err := s.migrations.Down(s.ctx); err != nil {
		s.t.Fatalf("remove empty business invitation schema: %v", err)
	}
	if _, err := s.migrations.Down(s.ctx); err != nil {
		t.Fatalf("Down of empty planning tables: %v", err)
	}
	for _, table := range planningTables {
		if s.tableExists(table) {
			t.Errorf("table %s survived Down of an empty schema", table)
		}
	}
	if got := s.version(); got != planningVersion-1 {
		t.Fatalf("version after Down = %d; want %d", got, planningVersion-1)
	}
}

// TestPlanningSchemaUpgradeKeepsExistingRows covers the upgrade half of
// T04.4-AC-01: a database at 00008 with accounts, a group with caps, place
// activity and an hcm-r1 import keeps every row, and the previous application
// version still reads the active release.
func TestPlanningSchemaUpgradeKeepsExistingRows(t *testing.T) {
	s := newStoreAt(t, planningVersion-1)
	for _, table := range planningTables {
		if s.tableExists(table) {
			t.Fatalf("table %s exists before the planning migration", table)
		}
	}
	s.seedGroup(3_000_000)
	s.exec(`UPDATE group_memberships SET personal_cap_vnd = 500000 WHERE account_id = $1`, linhID)
	s.publishRelease(release1())
	s.exec(`INSERT INTO saved_places (account_id, place_id, saved_at) VALUES ($1, 'p001', now())`, linhID)
	s.exec(`INSERT INTO place_check_ins (id, account_id, place_id, checked_in_at) VALUES (gen_random_uuid(), $1, 'p001', now())`, linhID)

	existing := []string{"accounts", "travel_groups", "group_memberships", "saved_places", "place_check_ins", "checked_releases", "checked_places", "places"}
	before := map[string]int{}
	for _, table := range existing {
		before[table] = s.count(table)
	}
	if before["accounts"] != 2 || before["group_memberships"] != 2 || before["checked_places"] == 0 {
		t.Fatalf("seed counts = %v", before)
	}

	if _, err := s.migrations.Up(s.ctx); err != nil {
		t.Fatal(err)
	}
	if got := s.version(); got != planningVersion {
		t.Fatalf("version after upgrade = %d; want %d", got, planningVersion)
	}
	for _, table := range existing {
		if got := s.count(table); got != before[table] {
			t.Errorf("%s rows after upgrade = %d; want %d", table, got, before[table])
		}
	}
	var cap int64
	if err := s.conn.QueryRow(s.ctx, `SELECT personal_cap_vnd FROM group_memberships WHERE account_id = $1`, linhID).Scan(&cap); err != nil || cap != 500000 {
		t.Fatalf("cap after upgrade = %d, err %v; want 500000", cap, err)
	}
	release, err := postgres.PlaceCatalog{Pool: s.pool}.ActiveRelease(s.ctx)
	if err != nil || release.Version != "hcm-r1" {
		t.Fatalf("active release after upgrade = %+v, err %v; want hcm-r1", release, err)
	}
}

// TestPlanningSchemaGuardedDown covers the recovery rule of D-01: Down refuses
// once a session exists, because every other planning row belongs to one.
func TestPlanningSchemaGuardedDown(t *testing.T) {
	populate := map[string]func(*store){
		"a session alone": func(s *store) { s.mustSession(sessionOne) },
		"an accepted schedule": func(s *store) {
			s.publishRelease(release1())
			s.publishCalendars()
			s.fullGraph()
		},
	}
	for name, fill := range populate {
		t.Run("refuses with "+name, func(t *testing.T) {
			s := newStore(t)
			s.seedGroup(3_000_000)
			fill(s)
			if _, err := s.migrations.Down(s.ctx); err != nil {
				t.Fatalf("remove empty business invitation schema: %v", err)
			}
			if _, err := s.migrations.Down(s.ctx); err == nil {
				t.Fatal("Down accepted a database that holds planning rows")
			}
			for _, table := range planningTables {
				if !s.tableExists(table) {
					t.Errorf("refused Down still dropped %s", table)
				}
			}
			if got := s.version(); got != planningVersion {
				t.Fatalf("version after refused Down = %d; want %d", got, planningVersion)
			}
		})
	}
}

// TestPlanningSessionsSchema covers T04.4-AC-02.
func TestPlanningSessionsSchema(t *testing.T) {
	s := newStore(t)
	s.seedGroup(3_000_000)

	t.Run("created_at is a required timestamptz", func(t *testing.T) {
		var dataType, nullable string
		err := s.conn.QueryRow(s.ctx, `SELECT data_type, is_nullable FROM information_schema.columns
			WHERE table_schema = 'public' AND table_name = 'planning_sessions' AND column_name = 'created_at'`).Scan(&dataType, &nullable)
		if err != nil || dataType != "timestamp with time zone" || nullable != "NO" {
			t.Fatalf("created_at = %q nullable %q, err %v; want timestamp with time zone NOT NULL", dataType, nullable, err)
		}
	})

	t.Run("declares UNIQUE (id, creator_id)", func(t *testing.T) {
		rows, err := s.conn.Query(s.ctx, `SELECT pg_get_constraintdef(oid) FROM pg_constraint
			WHERE conrelid = 'planning_sessions'::regclass AND contype = 'u'`)
		if err != nil {
			t.Fatal(err)
		}
		defs, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(defs, "UNIQUE (id, creator_id)") {
			t.Fatalf("unique constraints = %v; want UNIQUE (id, creator_id)", defs)
		}
	})

	t.Run("checks mode, state and positive revisions", func(t *testing.T) {
		for _, c := range []struct {
			name          string
			mode, state   string
			input, draft  int64
			wantInsertion bool
		}{
			{"manual open", "manual", "open", 1, 1, true},
			{"agent saved", "agent", "saved", 2, 3, true},
			{"cancelled", "manual", "cancelled", 1, 1, true},
			{"unknown mode", "assisted", "open", 1, 1, false},
			{"unknown state", "manual", "closed", 1, 1, false},
			{"zero input revision", "manual", "open", 0, 1, false},
			{"zero draft revision", "manual", "open", 1, 0, false},
			{"negative draft revision", "manual", "open", 1, -1, false},
		} {
			id := "10000000-0000-0000-0000-000000000001"
			err := s.session(id, c.mode, c.state, c.input, c.draft)
			if c.wantInsertion {
				if err != nil {
					t.Errorf("%s: %v", c.name, err)
				}
				s.exec(`DELETE FROM planning_sessions WHERE id = $1`, id)
				continue
			}
			requireState(t, err, "23514", "")
		}
	})

	t.Run("the creator must be an account", func(t *testing.T) {
		_, err := s.conn.Exec(s.ctx, `INSERT INTO planning_sessions (id, creator_id, mode, state, input_revision, draft_revision, request, created_at, updated_at)
			VALUES ($1, '00000000-0000-0000-0000-0000000000ff', 'manual', 'open', 1, 1, '{}', now(), now())`, sessionTwo)
		requireState(t, err, "23503", "")
	})

	t.Run("has no Agent Mode column", func(t *testing.T) {
		rows, err := s.conn.Query(s.ctx, `SELECT table_name || '.' || column_name FROM information_schema.columns
			WHERE table_schema = 'public' AND column_name IN ('current_run_id', 'draft_run_id', 'originating_run_id', 'run_id')`)
		if err != nil {
			t.Fatal(err)
		}
		found, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil || len(found) != 0 {
			t.Fatalf("Agent Mode columns = %v, err %v; want none", found, err)
		}
	})

	t.Run("the open-session index serves the creator's resume list in order", func(t *testing.T) {
		var name, definition string
		err := s.conn.QueryRow(s.ctx, `SELECT indexname, indexdef FROM pg_indexes
			WHERE schemaname = 'public' AND tablename = 'planning_sessions' AND indexdef LIKE '%(creator_id, updated_at DESC, id) WHERE%'`).Scan(&name, &definition)
		if err != nil {
			t.Fatalf("no index on (creator_id, updated_at DESC, id): %v", err)
		}
		if !strings.Contains(definition, "(state = 'open'::text)") {
			t.Fatalf("index %s = %s; want a partial index on state = 'open'", name, definition)
		}

		// Many creators each hold many sessions, so one creator's open rows are a
		// small part of the table and reading them in index order is cheapest.
		s.exec(`INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at)
			SELECT ('20000000-0000-0000-0000-' || lpad(n::text, 12, '0'))::uuid, 'creator' || n || '@example.test', 'Creator', 'member', 'active', 'hash', now()
			FROM generate_series(1, 30) AS n`)
		s.exec(`INSERT INTO planning_sessions (id, creator_id, mode, state, input_revision, draft_revision, request, created_at, updated_at)
			SELECT gen_random_uuid(), a.id, 'manual', CASE WHEN k % 5 = 0 THEN 'cancelled' ELSE 'open' END, 1, 1, '{}', timestamptz '2026-11-01 00:00:00+00',
				timestamptz '2026-12-01 00:00:00+00' + k * interval '1 hour'
			FROM accounts a CROSS JOIN generate_series(1, 200) AS k WHERE a.email LIKE 'creator%@example.test'`)
		s.exec(`ANALYZE planning_sessions`)
		rows, err := s.conn.Query(s.ctx, `EXPLAIN (COSTS OFF) SELECT id FROM planning_sessions
			WHERE creator_id = '20000000-0000-0000-0000-000000000007' AND state = 'open'
			ORDER BY updated_at DESC, id LIMIT 21`)
		if err != nil {
			t.Fatal(err)
		}
		plan, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		joined := strings.Join(plan, "\n")
		if !strings.Contains(joined, name) || strings.Contains(joined, "Sort") {
			t.Fatalf("first-page plan does not read the open-session index in order:\n%s", joined)
		}
	})
}

// TestScheduleCommitAndScopedKeys covers T04.4-AC-03, which repeats probes P7
// and P9 on the real DDL.
func TestScheduleCommitAndScopedKeys(t *testing.T) {
	s := newStore(t)
	s.seedGroup(3_000_000)
	s.publishRelease(release1())
	first := s.releaseID("hcm-r1")
	s.publishRelease(release{version: "hcm-r2"})
	second := s.releaseID("hcm-r2")
	s.mustSession(sessionOne)

	t.Run("a schedule without its current revision fails at commit", func(t *testing.T) {
		err := pgx.BeginFunc(s.ctx, s.conn, func(tx pgx.Tx) error {
			_, err := tx.Exec(s.ctx, `INSERT INTO schedules (id, session_id, creator_id, mode, current_revision_no, created_at, updated_at)
				VALUES ($1, $2, $3, 'manual', 1, now(), now())`, scheduleOne, sessionOne, linhID)
			return err
		})
		requireState(t, err, "23503", "schedules_current_revision_fkey")
		if got := s.count("schedules"); got != 0 {
			t.Fatalf("schedules after the failed commit = %d; want 0", got)
		}
	})

	t.Run("a schedule and its first revision commit together", func(t *testing.T) {
		s.schedule(sessionOne, scheduleOne, first)
		if got := s.count("schedules") + s.count("schedule_revisions"); got != 2 {
			t.Fatalf("schedule and revision rows = %d; want 2", got)
		}
	})

	s.exec(`INSERT INTO schedule_participants (schedule_id, revision_no, account_id, estimated_spend_vnd) VALUES ($1, 1, $2, 60000)`, scheduleOne, linhID)
	// Each attempt takes the next position of the day, so only the key under
	// test can reject it.
	position := 0
	stop := func(id, release, place string) error {
		position++
		_, err := s.conn.Exec(s.ctx, `INSERT INTO schedule_stops (schedule_id, revision_no, stop_id, day_date, position, starts_at, ends_at, checked_release_id, place_id)
			VALUES ($1, 1, $2, '2026-12-12', $5, '2026-12-12 02:00:00+00', '2026-12-12 03:00:00+00', $3, $4)`, scheduleOne, id, release, place, position)
		return err
	}
	option := func(stopID, account, optionID, release, place string) error {
		_, err := s.conn.Exec(s.ctx, `INSERT INTO schedule_stop_options (schedule_id, revision_no, stop_id, account_id, option_id, checked_release_id, place_id)
			VALUES ($1, 1, $2, $3, $4, $5, $6)`, scheduleOne, stopID, account, optionID, release, place)
		return err
	}

	t.Run("a stop from a release other than its revision's is rejected", func(t *testing.T) {
		requireState(t, stop(stopTwo, second, "p001"), "23503", "")
	})
	if err := stop(stopOne, first, "p001"); err != nil {
		t.Fatalf("a stop from its revision's release: %v", err)
	}
	t.Run("a stop at a place the release does not hold is rejected", func(t *testing.T) {
		requireState(t, stop(stopTwo, first, "p999"), "23503", "")
	})

	t.Run("an option of another place is rejected", func(t *testing.T) {
		requireState(t, option(stopOne, linhID, "p002-m2", first, "p001"), "23503", "")
	})
	t.Run("an option for someone who is not a participant is rejected", func(t *testing.T) {
		requireState(t, option(stopOne, minhID, "p001-m1", first, "p001"), "23503", "")
	})
	t.Run("an option of the stop's place for a participant is accepted", func(t *testing.T) {
		if err := option(stopOne, linhID, "p001-m1", first, "p001"); err != nil {
			t.Fatal(err)
		}
	})
}

// TestPlanningEventsSchema covers T04.4-AC-04, which repeats probe P11.
func TestPlanningEventsSchema(t *testing.T) {
	s := newStore(t)
	s.seedGroup(3_000_000)
	s.mustSession(sessionOne)
	event := func(sequence int64, kind string, input, draft int64) error {
		_, err := s.conn.Exec(s.ctx, `INSERT INTO planning_events (session_id, sequence_no, kind, occurred_at, input_revision, draft_revision)
			VALUES ($1, $2, $3, now(), $4, $5)`, sessionOne, sequence, kind, input, draft)
		return err
	}

	if err := event(1, "planning_started", 1, 1); err != nil {
		t.Fatal(err)
	}
	t.Run("a second violations_observed row for one revision pair is rejected", func(t *testing.T) {
		if err := event(2, "violations_observed", 1, 1); err != nil {
			t.Fatal(err)
		}
		requireState(t, event(3, "violations_observed", 1, 1), "23505", "planning_events_violations_once_idx")
	})
	t.Run("a row for a new draft revision is accepted", func(t *testing.T) {
		if err := event(3, "violations_observed", 1, 2); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("other kinds repeat for one revision pair", func(t *testing.T) {
		for sequence, kind := range map[int64]string{4: "draft_edited", 5: "draft_edited", 6: "save_rejected", 7: "save_rejected", 8: "inputs_changed", 9: "save_accepted"} {
			if err := event(sequence, kind, 1, 2); err != nil {
				t.Errorf("%s at %d: %v", kind, sequence, err)
			}
		}
	})
	t.Run("an unknown kind and a non-positive sequence are rejected", func(t *testing.T) {
		requireState(t, event(10, "viewed", 1, 2), "23514", "")
		requireState(t, event(0, "draft_edited", 1, 2), "23514", "")
		requireState(t, event(-1, "draft_edited", 1, 2), "23514", "")
	})
	t.Run("a sequence number is used once per session", func(t *testing.T) {
		requireState(t, event(1, "draft_edited", 1, 2), "23505", "")
	})
	t.Run("an event belongs to a session", func(t *testing.T) {
		_, err := s.conn.Exec(s.ctx, `INSERT INTO planning_events (session_id, sequence_no, kind, occurred_at, input_revision, draft_revision)
			VALUES ($1, 1, 'planning_started', now(), 1, 1)`, sessionTwo)
		requireState(t, err, "23503", "")
	})
}
