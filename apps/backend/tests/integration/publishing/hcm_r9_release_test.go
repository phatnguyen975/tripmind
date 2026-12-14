//go:build integration

package publishingintegration

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap/importer"
	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/dataimport"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

// storedOption is one priced_options row without its release.
type storedOption struct {
	PlaceID string
	Price   int64
	Effect  string
}

// TestHCMR9Publication publishes hcm-r1 and then the tracked hcm-r9 with the
// maintained importer, without images, and checks activation, replay and the
// two refusals.
func TestHCMR9Publication(t *testing.T) {
	_, db, migrations, dsn := integrationtest.Postgres(t)
	// Two full releases take longer than the shared helper's deadline allows.
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
	defer cancel()
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}

	data := filepath.Join("..", "..", "..", "..", "..", "data")
	var calendars []dataimport.Calendar
	for _, year := range []string{"2026", "2027"} {
		calendar, err := dataimport.LoadCalendar(filepath.Join(data, "vn-public-holidays", year, "holidays-VN-"+year+"-r1.json"))
		if err != nil {
			t.Fatal(err)
		}
		calendars = append(calendars, calendar)
	}
	load := func(version, review string) (dataimport.Checked, error) {
		r, err := dataimport.LoadChecked(filepath.Join(data, "checked-data"), version,
			filepath.Join(review, "price-evidence.json"), filepath.Join(review, "holiday-hours.json"))
		if err != nil {
			return r, err
		}
		return r, r.CheckHolidayDates(calendars)
	}
	mustLoad := func(t *testing.T, version, review string) dataimport.Checked {
		t.Helper()
		r, err := load(version, review)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	publish := func(r dataimport.Checked) error {
		return importer.Publish(ctx, config.PostgreSQLConfig{DSN: dsn}, calendars, &r, nil)
	}

	// The inputs of hcm-r1 were not retained, so every option is unresolved.
	r1Review := t.TempDir()
	writeUnresolvedReview(t, r1Review, filepath.Join(data, "checked-data", "hcm-r1", "menu_items.json"), "hcm-r1")
	r1 := mustLoad(t, "hcm-r1", r1Review)
	if err := publish(r1); err != nil {
		t.Fatal(err)
	}
	r1Stored := storedOptions(t, ctx, db, "hcm-r1")

	r9Review := filepath.Join(data, "release-inputs", "hcm-r9")
	r9 := mustLoad(t, "hcm-r9", r9Review)
	if err := publish(r9); err != nil {
		t.Fatal(err)
	}

	t.Run("activates hcm-r9 and keeps hcm-r1", func(t *testing.T) {
		digest, err := dataimport.Digest(struct {
			Release dataimport.Checked
			Images  []dataimport.StoredImage
		}{r9, nil})
		if err != nil {
			t.Fatal(err)
		}
		var version, stored string
		if err := db.QueryRowContext(ctx, "SELECT version, encode(content_digest, 'hex') FROM checked_releases WHERE is_active").Scan(&version, &stored); err != nil {
			t.Fatal(err)
		}
		if version != "hcm-r9" || stored != hex.EncodeToString(digest[:]) {
			t.Errorf("active release %s with digest %s; want hcm-r9 with %x", version, stored, digest)
		}
		t.Logf("active release %s, digest without images %s", version, stored)
		for _, calendar := range calendars {
			var active string
			if err := db.QueryRowContext(ctx, "SELECT version FROM holiday_calendar_releases WHERE is_active AND calendar_year = $1", calendar.Year).Scan(&active); err != nil {
				t.Fatal(err)
			}
			if active != calendar.Version {
				t.Errorf("active calendar of %d is %s; want %s", calendar.Year, active, calendar.Version)
			}
			t.Logf("active calendar %s", active)
		}

		if got := storedOptions(t, ctx, db, "hcm-r1"); !maps.Equal(got, r1Stored) {
			t.Error("publishing hcm-r9 changed the stored options of hcm-r1")
		}
		if len(r1Stored) != len(r1.Options) {
			t.Errorf("hcm-r1 stores %d options; want %d", len(r1Stored), len(r1.Options))
		}
		for _, o := range r1.Options {
			if got := r1Stored[o.ID]; got != (storedOption{o.PlaceID, *o.Price, "unresolved"}) {
				t.Errorf("hcm-r1 option %s is stored as %+v", o.ID, got)
			}
		}
	})

	published := publicationState(t, ctx, db)

	t.Run("replays identical content", func(t *testing.T) {
		if err := publish(mustLoad(t, "hcm-r9", r9Review)); err != nil {
			t.Fatal(err)
		}
		if got := publicationState(t, ctx, db); got != published {
			t.Errorf("replay changed the publication:\n%s\nwant:\n%s", got, published)
		}
	})

	t.Run("refuses changed content", func(t *testing.T) {
		// Only one review reason differs, so the digest covers the evidence.
		changed := mustLoad(t, "hcm-r9", r9Review)
		changed.Prices.Options[0].Evidence.Reason += " changed"
		err := publish(changed)
		if err == nil || !strings.Contains(err.Error(), "release hcm-r9 already exists with different content") {
			t.Errorf("publish changed content: %v", err)
		}
		if got := publicationState(t, ctx, db); got != published {
			t.Errorf("refusal changed the publication:\n%s\nwant:\n%s", got, published)
		}
	})

	t.Run("refuses invalid input", func(t *testing.T) {
		invalid := t.TempDir()
		var prices map[string]any
		if err := dataimport.ReadJSON(filepath.Join(r9Review, "price-evidence.json"), &prices); err != nil {
			t.Fatal(err)
		}
		reviews := prices["options"].([]any)
		prices["options"] = reviews[:len(reviews)-1]
		writeInput(t, filepath.Join(invalid, "price-evidence.json"), prices)
		holidays, err := os.ReadFile(filepath.Join(r9Review, "holiday-hours.json"))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(invalid, "holiday-hours.json"), holidays, 0o600); err != nil {
			t.Fatal(err)
		}

		// A release that fails to load never reaches publication.
		r, err := load("hcm-r9", invalid)
		if err == nil {
			err = publish(r)
		}
		if err == nil || !strings.Contains(err.Error(), "price review must cover all 602 options") {
			t.Errorf("load invalid input: %v", err)
		}
		if got := publicationState(t, ctx, db); got != published {
			t.Errorf("refusal changed the publication:\n%s\nwant:\n%s", got, published)
		}
	})

	t.Run("stores the reviewed options", func(t *testing.T) {
		stored := storedOptions(t, ctx, db, "hcm-r9")
		effects := map[string]string{}
		for _, review := range r9.Prices.Options {
			effects[review.ItemID] = review.Effect
		}
		totals, freeEntry := map[string]int{}, 0
		for _, o := range r9.Options {
			got, want := stored[o.ID], storedOption{o.PlaceID, *o.Price, effects[o.ID]}
			if got != want {
				t.Errorf("option %s is stored as %+v; want %+v", o.ID, got, want)
			}
			totals[got.Effect]++
			if got.Price == 0 && got.Effect == "covers_visit" {
				freeEntry++
			}
		}
		if want := map[string]int{"covers_visit": 107, "add_on": 50, "unresolved": 445}; len(stored) != 602 || !maps.Equal(totals, want) {
			t.Errorf("stored %d options as %v; want 602 as %v", len(stored), totals, want)
		}
		if freeEntry != 51 {
			t.Errorf("stored %d zero-priced covering options; want 51", freeEntry)
		}
	})
}

// writeUnresolvedReview writes the review documents of a release whose visit
// charges were not reviewed.
func writeUnresolvedReview(t *testing.T, dir, menu, version string) {
	t.Helper()
	var options []dataimport.Option
	if err := dataimport.ReadJSON(menu, &options); err != nil {
		t.Fatal(err)
	}
	reviews := make([]map[string]any, 0, len(options))
	for _, o := range options {
		reviews = append(reviews, map[string]any{
			"item_id": o.ID, "visit_price_effect": "unresolved",
			"evidence": map[string]string{"source_file": "menu_items.json", "source_id": o.ID, "reason": "Not reviewed"},
		})
	}
	writeInput(t, filepath.Join(dir, "price-evidence.json"), map[string]any{"version": version, "default_visits": []any{}, "options": reviews})
	writeInput(t, filepath.Join(dir, "holiday-hours.json"), map[string]any{"version": version, "overrides": []any{}})
}

func writeInput(t *testing.T, path string, value any) {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

func storedOptions(t *testing.T, ctx context.Context, db *sql.DB, version string) map[string]storedOption {
	t.Helper()
	rows, err := db.QueryContext(ctx, `SELECT o.option_id, o.place_id, o.price_vnd, o.visit_price_effect
		FROM priced_options o JOIN checked_releases r ON r.id = o.release_id WHERE r.version = $1`, version)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	options := map[string]storedOption{}
	for rows.Next() {
		var id string
		var o storedOption
		if err := rows.Scan(&id, &o.PlaceID, &o.Price, &o.Effect); err != nil {
			t.Fatal(err)
		}
		options[id] = o
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return options
}

// publicationState describes every release, its activation and the stored
// options, so that any write by a replay or a refusal is visible.
func publicationState(t *testing.T, ctx context.Context, db *sql.DB) string {
	t.Helper()
	var state string
	if err := db.QueryRowContext(ctx, `SELECT concat_ws(E'\n',
		(SELECT string_agg(concat_ws(' ', id, version, encode(content_digest, 'hex'), published_at, is_active), E'\n' ORDER BY version) FROM checked_releases),
		(SELECT string_agg(concat_ws(' ', id, version, encode(content_digest, 'hex'), published_at, is_active), E'\n' ORDER BY version) FROM holiday_calendar_releases),
		(SELECT md5(string_agg(o::text, E'\n' ORDER BY release_id, place_id, option_id)) FROM priced_options o),
		(SELECT concat_ws(' ', (SELECT count(*) FROM checked_places), (SELECT count(*) FROM place_opening_periods),
			(SELECT count(*) FROM place_holiday_hours), (SELECT count(*) FROM travel_legs))))`).Scan(&state); err != nil {
		t.Fatal(err)
	}
	return state
}
