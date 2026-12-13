//go:build integration

package planningintegration

import (
	"context"
	"crypto/sha256"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

const (
	// quantityVersion adds accepted quantities and originating runs.
	quantityVersion = 17
	quantityRun     = "00000000-0000-0000-0000-0000000000a5"
	maxQuantity     = int64(9007199254740991)
)

// acceptedStore is a database at the latest version that holds one accepted
// Manual Mode schedule with a row in every planning table.
func acceptedStore(t *testing.T) *store {
	t.Helper()
	s := newStore(t)
	s.seedGroup(3_000_000)
	s.publishRelease(release1())
	s.publishCalendars()
	s.fullGraph()
	return s
}

// queuedRun inserts a queued agent run of Linh's session.
func (s *store) queuedRun(id, session string) {
	s.t.Helper()
	s.exec(`INSERT INTO agent_runs (id, session_id, actor_id, start_key, start_digest, input_revision,
		input_snapshot, checked_release_id, model_profile_version, stage, state, stage_revision,
		progress_revision, queued_at, admitted_at)
		VALUES ($1, $2, $3, $1::uuid::text, sha256('quantity-fixture'::bytea), 1, '{}', $4,
			'fixture-v1', 'proposal', 'queued', 1, 1, now(), now())`, id, session, linhID, s.releaseID("hcm-r1"))
}

// requireColumn fails unless the column exists with the type, nullability and
// default given.
func (s *store) requireColumn(table, column, dataType, nullable, defaultValue string) {
	s.t.Helper()
	var gotType, gotNullable, gotDefault string
	err := s.conn.QueryRow(s.ctx, `SELECT data_type, is_nullable, COALESCE(column_default, '')
		FROM information_schema.columns WHERE table_schema = 'public' AND table_name = $1 AND column_name = $2`,
		table, column).Scan(&gotType, &gotNullable, &gotDefault)
	if errors.Is(err, pgx.ErrNoRows) {
		s.t.Fatalf("column %s.%s is missing", table, column)
	}
	if err != nil {
		s.t.Fatal(err)
	}
	if gotType != dataType || gotNullable != nullable || gotDefault != defaultValue {
		s.t.Fatalf("%s.%s = %s nullable %s default %q; want %s nullable %s default %q",
			table, column, gotType, gotNullable, gotDefault, dataType, nullable, defaultValue)
	}
}

func (s *store) scalar(query string, args ...any) string {
	s.t.Helper()
	var out string
	if err := s.conn.QueryRow(s.ctx, query, args...).Scan(&out); err != nil {
		s.t.Fatal(err)
	}
	return out
}

// planningRows are every planning row without the columns the upgrade adds.
func (s *store) planningRows() map[string]string {
	s.t.Helper()
	rows := map[string]string{}
	for _, table := range planningTables {
		rows[table] = s.scalar(`SELECT jsonb_agg(row ORDER BY row::text)::text
			FROM (SELECT to_jsonb(t) - 'quantity' - 'originating_run_id' AS row FROM ` + table + ` t) AS rows`)
	}
	return rows
}

// FEAT-006-T05.3-AC-01: the upgrade of a populated database adds the columns
// without rewriting a table, and the existing readers return the same schedule.
func TestScheduleQuantityPopulatedUpgrade(t *testing.T) {
	s := newStoreAt(t, quantityVersion-1)
	s.seedGroup(3_000_000)
	s.publishRelease(release1())
	s.publishCalendars()
	s.fullGraph()

	rewritable := []string{"schedule_revisions", "schedule_stop_options"}
	filenodes := map[string]string{}
	for _, table := range rewritable {
		filenodes[table] = s.scalar(`SELECT pg_relation_filenode($1::regclass)::text`, table)
	}
	before := s.planningRows()
	from := s.version()

	if _, err := s.migrations.Up(s.ctx); err != nil {
		t.Fatal(err)
	}
	if got := s.version(); got < quantityVersion {
		t.Fatalf("version after Up = %d; want >= %d", got, quantityVersion)
	}
	t.Logf("PostgreSQL %s, migrated %d to %d and compared %d planning tables",
		s.scalar(`SHOW server_version`), from, s.version(), len(before))

	if after := s.planningRows(); !reflect.DeepEqual(after, before) {
		t.Errorf("planning rows changed:\n%v\nwant\n%v", after, before)
	}
	for _, table := range rewritable {
		if got := s.scalar(`SELECT pg_relation_filenode($1::regclass)::text`, table); got != filenodes[table] {
			t.Errorf("%s was rewritten: filenode %s, want %s", table, got, filenodes[table])
		}
	}
	if got := s.scalar(`SELECT string_agg(quantity::text, ',') FROM schedule_stop_options`); got != "1" {
		t.Errorf("upgraded quantities = %s, want 1", got)
	}
	if got := s.scalar(`SELECT count(*)::text FROM schedule_revisions WHERE originating_run_id IS NOT NULL`); got != "0" {
		t.Errorf("upgraded revisions with a run = %s, want 0", got)
	}

	schedules := postgres.PlanningSchedules{Pool: s.pool}
	got, err := schedules.ReadSchedule(s.ctx, scheduleOne)
	if err != nil {
		t.Fatal(err)
	}
	got.SavedAt = got.SavedAt.UTC()
	for i := range got.Stops {
		got.Stops[i].StartsAt, got.Stops[i].EndsAt = got.Stops[i].StartsAt.UTC(), got.Stops[i].EndsAt.UTC()
	}
	want := planning.StoredSchedule{
		ID: scheduleOne, CreatorID: linhID, CreatorDisplayName: "Linh", Mode: "manual",
		SavedAt: time.Date(2026, 12, 7, 4, 0, 0, 0, time.UTC), ReleaseID: s.releaseID("hcm-r1"), ReleaseVersion: "hcm-r1",
		StartingPlaceID: "p001", BudgetVnd: 1_000_000, Warnings: []planning.StoredWarning{},
		Days:         []planning.DayDocument{{Date: "2026-12-12", OpensAtMinute: 480, ClosesAtMinute: 1320}},
		Participants: []planning.StoredParticipant{{AccountID: linhID, DisplayName: "Linh", EstimateVnd: 60000}},
		Stops: []planning.AcceptedStop{{
			StopID: stopOne, Date: planning.NewLocalDate(2026, time.December, 12), Position: 1, PlaceID: "p001",
			StartsAt: time.Date(2026, 12, 12, 2, 0, 0, 0, time.UTC), EndsAt: time.Date(2026, 12, 12, 3, 0, 0, 0, time.UTC),
			Options: []planning.AcceptedOption{{AccountID: linhID, OptionID: "p001-m1", Quantity: 1}},
		}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("schedule after the upgrade =\n%+v\nwant\n%+v", got, want)
	}
	listed, err := schedules.ListSchedules(s.ctx, planning.ScheduleListRequest{AccountID: linhID, IncludeIndividual: true, Limit: 10})
	if err != nil || len(listed) != 1 || listed[0].ID != scheduleOne || listed[0].Participants[0].EstimateVnd != 60000 {
		t.Errorf("list after the upgrade = %+v, error %v", listed, err)
	}
}

// FEAT-006-T05.3-AC-02: a quantity is a positive integer within the public
// limit, and a traveler still selects an option once at a stop.
func TestScheduleStopOptionQuantityIsBounded(t *testing.T) {
	s := acceptedStore(t)
	s.requireColumn("schedule_stop_options", "quantity", "bigint", "NO", "1")
	const set = `UPDATE schedule_stop_options SET quantity = $1`

	_, err := s.conn.Exec(s.ctx, set, nil)
	requireState(t, err, "23502", "")
	for _, refused := range []int64{0, -1, maxQuantity + 1} {
		_, err := s.conn.Exec(s.ctx, set, refused)
		requireState(t, err, "23514", "schedule_stop_options_quantity_check")
	}
	for _, accepted := range []int64{1, maxQuantity} {
		s.exec(set, accepted)
	}
	_, err = s.conn.Exec(s.ctx, `INSERT INTO schedule_stop_options
		(schedule_id, revision_no, stop_id, account_id, option_id, checked_release_id, place_id, quantity)
		SELECT schedule_id, revision_no, stop_id, account_id, option_id, checked_release_id, place_id, 2
		FROM schedule_stop_options`)
	requireState(t, err, "23505", "schedule_stop_options_pkey")
}

// FEAT-006-T05.3-AC-03: an originating run is null or an existing run.
func TestScheduleRevisionOriginatingRunReferencesARun(t *testing.T) {
	s := acceptedStore(t)
	s.requireColumn("schedule_revisions", "originating_run_id", "uuid", "YES", "")
	const set = `UPDATE schedule_revisions SET originating_run_id = $1`

	_, err := s.conn.Exec(s.ctx, set, quantityRun)
	requireState(t, err, "23503", "schedule_revisions_originating_run_fkey")
	s.queuedRun(quantityRun, sessionOne)
	s.exec(set, quantityRun)
}

// FEAT-006-T05.3-AC-03: the store writes the quantities and the originating run
// of an accepted schedule and reads both back.
func TestScheduleStoreKeepsQuantitiesAndOriginatingRun(t *testing.T) {
	s := newStore(t)
	s.seedGroup(3_000_000)
	s.publishRelease(release1())
	s.publishCalendars()
	// The store writes what Save decided, so a Manual Mode session holds the
	// fixture run.
	s.mustSession(sessionOne)
	s.queuedRun(quantityRun, sessionOne)
	run := quantityRun
	starts := time.Date(2026, 12, 12, 2, 0, 0, 0, time.UTC)
	options := []planning.AcceptedOption{{AccountID: linhID, OptionID: "p001-m1", Quantity: 3}}
	accepted := planning.AcceptedSchedule{
		ScheduleID: scheduleOne, Mode: planning.ManualMode, AcceptedAt: starts, ReleaseID: s.releaseID("hcm-r1"), StartingPlaceID: "p001",
		Days:      []planning.DayDocument{{Date: "2026-12-12", OpensAtMinute: 480, ClosesAtMinute: 1320}},
		StartDate: planning.NewLocalDate(2026, time.December, 12), EndDate: planning.NewLocalDate(2026, time.December, 12),
		BudgetVnd: 1_000_000, Weather: planning.WeatherEvidence{Places: []planning.WeatherPlace{}},
		Participants: []planning.AcceptedParticipant{{AccountID: linhID, EstimateVnd: 180000}},
		Stops: []planning.AcceptedStop{{
			StopID: stopOne, Date: planning.NewLocalDate(2026, time.December, 12), Position: 1, PlaceID: "p001",
			StartsAt: starts, EndsAt: starts.Add(time.Hour), Options: options,
		}},
		OriginatingRunID: &run,
	}

	schedules := postgres.PlanningSchedules{Pool: s.pool}
	_, err := schedules.SaveSchedule(s.ctx, planning.SaveCommand{
		CreatorID: linhID, SessionID: sessionOne, AccountIDs: []string{linhID}, CoveredYears: []int{2026},
		SaveKey: "quantity-save", RequestDigest: sha256.Sum256([]byte("quantity")), At: starts,
	}, func(context.Context, planning.LockedSave) (planning.AcceptedSchedule, error) { return accepted, nil })
	if err != nil {
		t.Fatal(err)
	}

	got, err := schedules.ReadSchedule(s.ctx, scheduleOne)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Stops) != 1 || !reflect.DeepEqual(got.Stops[0].Options, options) {
		t.Errorf("read stops = %+v, want the options %+v", got.Stops, options)
	}
	if got.OriginatingRunID == nil || *got.OriginatingRunID != run {
		t.Errorf("read originating run = %v, want %s", got.OriginatingRunID, run)
	}
}

// FEAT-006-T05.3-AC-03: a Manual Mode Save stores one unit of each selection
// and no originating run.
func TestManualSaveStoresUnitQuantitiesWithoutARun(t *testing.T) {
	s := newSaveServer(t)
	session, _, _ := s.linhsSpecDraft(t)
	response := s.save(t, linhID, saveKey, s.review(t, session).body())
	if response.Code != 201 {
		t.Fatalf("save = %d %s", response.Code, response.Body.String())
	}

	if got := s.scalar(`SELECT string_agg(COALESCE(to_jsonb(o)->>'quantity', 'missing'), ',') FROM schedule_stop_options o`); got != "1,1" {
		t.Errorf("stored quantities = %s, want 1,1", got)
	}
	if got := s.scalar(`SELECT COALESCE(to_jsonb(r)->'originating_run_id', '"missing"')::text FROM schedule_revisions r`); got != "null" {
		t.Errorf("stored originating run = %s, want null", got)
	}
}

// FEAT-006-T05.3-AC-04: Down removes the columns while every accepted row is a
// unit selection without a run, and refuses to drop anything else.
func TestScheduleQuantityDownKeepsAcceptedData(t *testing.T) {
	down := func(t *testing.T, prepare func(*store)) (*store, error) {
		t.Helper()
		s := acceptedStore(t)
		s.requireColumn("schedule_stop_options", "quantity", "bigint", "NO", "1")
		prepare(s)
		if _, err := s.migrations.DownTo(s.ctx, quantityVersion); err != nil {
			t.Fatal(err)
		}
		_, err := s.migrations.Down(s.ctx)
		return s, err
	}
	// Version numbers may have gaps, so Down leaves the database at the highest
	// migration below this one, not at the number before it.
	previous := func(s *store) (version int64) {
		for _, source := range s.migrations.ListSources() {
			if source.Version < quantityVersion {
				version = max(version, source.Version)
			}
		}
		return version
	}
	const columns = `SELECT count(*)::text FROM information_schema.columns
		WHERE table_schema = 'public' AND column_name IN ('quantity', 'originating_run_id')`

	t.Run("unit selections", func(t *testing.T) {
		s, err := down(t, func(*store) {})
		if err != nil || s.version() != previous(s) || s.scalar(columns) != "0" || s.count("schedule_stop_options") != 1 {
			t.Errorf("Down = version %d, %s columns, error %v", s.version(), s.scalar(columns), err)
		}
	})
	for name, prepare := range map[string]func(*store){
		"an accepted quantity": func(s *store) { s.exec(`UPDATE schedule_stop_options SET quantity = 2`) },
		"an originating run": func(s *store) {
			s.queuedRun(quantityRun, sessionOne)
			s.exec(`UPDATE schedule_revisions SET originating_run_id = $1`, quantityRun)
		},
	} {
		t.Run("refuses with "+name, func(t *testing.T) {
			s, err := down(t, prepare)
			requireState(t, err, "P0001", "")
			if s.version() != quantityVersion || s.scalar(columns) != "2" {
				t.Errorf("refused Down left version %d and %s columns", s.version(), s.scalar(columns))
			}
		})
	}
}
