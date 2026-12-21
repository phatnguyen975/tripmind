//go:build integration

// Package planningintegration checks Itinerary Planning against a real
// PostgreSQL database that holds the published checked release and the
// holiday calendars.
package planningintegration

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap/importer"
	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/dataimport"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
	"github.com/pressly/goose/v3"
)

var (
	checkedRoot  = filepath.Join("..", "..", "..", "..", "..", "data", "checked-data")
	calendarRoot = filepath.Join("..", "..", "..", "..", "..", "data", "vn-public-holidays")
)

// upcomingTripDate is a trip date about a week ahead of the server's clock on
// which every place p001 to p010 of hcm-r1 is open. p002, p008 and p010 close
// on Mondays and p009 on Fridays, so a plain week-ahead date would make the
// candidate count depend on the day the test runs.
func upcomingTripDate() string {
	trip := time.Now().AddDate(0, 0, 7)
	for trip.Weekday() == time.Monday || trip.Weekday() == time.Friday {
		trip = trip.AddDate(0, 0, 1)
	}
	return trip.Format(time.DateOnly)
}

// store is a migrated disposable database.
type store struct {
	t          *testing.T
	ctx        context.Context
	db         *sql.DB
	migrations *goose.Provider
	conn       *pgx.Conn
	pool       *pgxpool.Pool
	database   config.PostgreSQLConfig
}

func newStore(t *testing.T) *store {
	t.Helper()
	return newStoreAt(t, 0)
}

// newStoreAt is a disposable database migrated up to the given version, or to
// the latest one for 0. The store keeps the goose provider for tests that move
// the schema further.
func newStoreAt(t *testing.T, version int64) *store {
	t.Helper()
	ctx, db, migrations, dsn := integrationtest.Postgres(t)
	var err error
	if version == 0 {
		_, err = migrations.Up(ctx)
	} else {
		_, err = migrations.UpTo(ctx, version)
	}
	if err != nil {
		t.Fatal(err)
	}
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(ctx) })
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return &store{t: t, ctx: ctx, db: db, migrations: migrations, conn: conn, pool: pool, database: config.PostgreSQLConfig{DSN: dsn}}
}

func (s *store) exec(query string, args ...any) {
	s.t.Helper()
	if _, err := s.conn.Exec(s.ctx, query, args...); err != nil {
		s.t.Fatal(err)
	}
}

// publishCalendars publishes the repository calendars VN-2026-r1 and
// VN-2027-r1.
func (s *store) publishCalendars() {
	s.t.Helper()
	var calendars []dataimport.Calendar
	for _, version := range []string{"2026/holidays-VN-2026-r1.json", "2027/holidays-VN-2027-r1.json"} {
		c, err := dataimport.LoadCalendar(filepath.Join(calendarRoot, version))
		if err != nil {
			s.t.Fatal(err)
		}
		calendars = append(calendars, c)
	}
	if err := importer.Publish(s.ctx, s.database, calendars, nil, nil); err != nil {
		s.t.Fatal(err)
	}
}

// release describes how a published release differs from the repository
// hcm-r1 snapshot and how its review documents read.
type release struct {
	version string
	// edit changes the loaded snapshot before it is written.
	edit func(*dataimport.Checked)
	// defaults lists the places with an established default visit price. The
	// price is the place's listed one.
	defaults []string
	// effects gives the visit price effect of options. Others are unresolved.
	effects map[string]string
	// holidays are the verified holiday hours of places. A date with no
	// periods is a verified closure.
	holidays []holidayHours
}

// holidayHours is the verified holiday hours of one place on one date.
type holidayHours struct {
	place, date string
	periods     [][]string
}

// loadBase reads the repository hcm-r1 snapshot.
func loadBase(t *testing.T) dataimport.Checked {
	t.Helper()
	r := dataimport.Checked{Version: "hcm-r1"}
	dir := filepath.Join(checkedRoot, "hcm-r1")
	for file, value := range map[string]any{"places.json": &r.Places, "menu_items.json": &r.Options, "travel_time_matrix.json": &r.Travel} {
		if err := dataimport.ReadJSON(filepath.Join(dir, file), value); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

// publishRelease writes the release, loads it through the importer's loader
// and publishes it, which activates it.
func (s *store) publishRelease(spec release) {
	s.t.Helper()
	r := loadBase(s.t)
	if spec.edit != nil {
		spec.edit(&r)
	}
	root, review := s.t.TempDir(), s.t.TempDir()
	dir := filepath.Join(root, spec.version)
	if err := os.Mkdir(dir, 0o755); err != nil {
		s.t.Fatal(err)
	}
	writeJSON(s.t, filepath.Join(dir, "places.json"), r.Places)
	writeJSON(s.t, filepath.Join(dir, "menu_items.json"), r.Options)
	writeJSON(s.t, filepath.Join(dir, "travel_time_matrix.json"), r.Travel)

	type evidence struct {
		SourceFile string `json:"source_file,omitempty"`
		SourceID   string `json:"source_id,omitempty"`
		SourceURL  string `json:"source_url,omitempty"`
		CheckedAt  string `json:"checked_at,omitempty"`
		Reason     string `json:"reason"`
	}
	defaults := []map[string]any{}
	for _, id := range spec.defaults {
		index := slices.IndexFunc(r.Places, func(p dataimport.Place) bool { return p.ID == id })
		if index < 0 {
			s.t.Fatalf("default price of unknown place %s", id)
		}
		defaults = append(defaults, map[string]any{
			"place_id": id, "price_vnd": *r.Places[index].Price,
			"evidence": evidence{SourceURL: "https://example.org/" + id, CheckedAt: "2026-11-24", Reason: "Derived for the planning evidence test"},
		})
	}
	options := make([]map[string]any, 0, len(r.Options))
	for _, o := range r.Options {
		effect := "unresolved"
		if e, ok := spec.effects[o.ID]; ok {
			effect = e
		}
		options = append(options, map[string]any{
			"item_id": o.ID, "visit_price_effect": effect,
			"evidence": evidence{SourceFile: "menu_items.json", SourceID: o.ID, Reason: "Derived for the planning evidence test"},
		})
	}
	writeJSON(s.t, filepath.Join(review, "price-evidence.json"), map[string]any{"version": spec.version, "default_visits": defaults, "options": options})
	overrides := []map[string]any{}
	for _, h := range spec.holidays {
		periods := h.periods
		if periods == nil {
			periods = [][]string{}
		}
		overrides = append(overrides, map[string]any{
			"place_id": h.place, "local_date": h.date, "periods": periods,
			"source_url": "https://example.org/holiday/" + h.place, "checked_at": "2026-11-24",
		})
	}
	writeJSON(s.t, filepath.Join(review, "holiday-hours.json"), map[string]any{"version": spec.version, "overrides": overrides})

	loaded, err := dataimport.LoadChecked(root, spec.version, filepath.Join(review, "price-evidence.json"), filepath.Join(review, "holiday-hours.json"))
	if err != nil {
		s.t.Fatalf("load %s: %v", spec.version, err)
	}
	if err := importer.Publish(s.ctx, s.database, nil, &loaded, dataimport.ImageEntries(loaded.Version, loaded.Places)); err != nil {
		s.t.Fatalf("publish %s: %v", spec.version, err)
	}
}

func writeJSON(t *testing.T, path string, value any) {
	t.Helper()
	raw, err := json.Marshal(value)
	if err == nil {
		err = os.WriteFile(path, raw, 0o600)
	}
	if err != nil {
		t.Fatal(err)
	}
}
