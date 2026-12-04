//go:build integration

package placesintegration

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap/importer"
	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/dataimport"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

var checkedRoot = filepath.Join("..", "..", "..", "..", "..", "data", "checked-data")

// TestRejectedReleasesLeaveActiveReleaseUnchanged proves the I-01 release
// checks at the database boundary: hcm-r1 publishes, and a candidate that
// breaks one check is rejected before publication without touching the
// active release.
func TestRejectedReleasesLeaveActiveReleaseUnchanged(t *testing.T) {
	ctx, _, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	database := config.PostgreSQLConfig{DSN: dsn}
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(ctx) })

	// seed reproduces the dataimport seed command without images: load and
	// validate, check holiday dates, then publish. A failed load returns
	// before the publication call.
	seed := func(root, version, review string) error {
		r, err := dataimport.LoadChecked(root, version, filepath.Join(review, "price-evidence.json"), filepath.Join(review, "holiday-hours.json"))
		if err != nil {
			return err
		}
		if err := r.CheckHolidayDates(nil); err != nil {
			return err
		}
		return importer.Publish(ctx, database, nil, &r, nil)
	}

	base := loadRepositoryRelease(t)
	assertWithinBounds(t, base)
	review := t.TempDir()
	writeReviews(t, review, base)
	if err := seed(checkedRoot, "hcm-r1", review); err != nil {
		t.Fatalf("publish hcm-r1: %v", err)
	}
	active := activeRelease(t, conn)
	if active.version != "hcm-r1" || active.places != len(base.Places) || active.options != len(base.Options) || active.count != 1 {
		t.Fatalf("expected hcm-r1 as the only active release with %d places and %d options, got %+v", len(base.Places), len(base.Options), active)
	}

	// The first place is the target of every list bound. Another place of
	// the same type receives the conflicting Vietnamese label.
	target := base.Places[0].ID
	sameType := slices.IndexFunc(base.Places[1:], func(p dataimport.Place) bool { return p.Category == base.Places[0].Category }) + 1
	if sameType == 0 {
		t.Fatal("hcm-r1 has no second place of the first place's type")
	}
	for _, tt := range []struct {
		name    string
		message string
		change  func(*dataimport.Checked)
	}{
		{"second Vietnamese label", fmt.Sprintf("type code %q has more than one Vietnamese label", base.Places[0].Category), func(r *dataimport.Checked) {
			r.Places[sameType].CategoryVI = r.Places[0].CategoryVI + " khác"
		}},
		{"21 images", fmt.Sprintf("place %q has more than 20 images", target), func(r *dataimport.Checked) {
			r.Places[0].Images = make([]dataimport.Image, 21)
			for i := range r.Places[0].Images {
				r.Places[0].Images[i] = dataimport.Image{File: fmt.Sprintf("images/bound-%02d.jpg", i), Page: "https://commons.wikimedia.org/x", Author: "Test", License: "CC BY-SA 4.0"}
			}
		}},
		{"201 priced options", fmt.Sprintf("place %q has more than 200 priced options", target), func(r *dataimport.Checked) {
			owned := 0
			for _, o := range r.Options {
				if o.PlaceID == target {
					owned++
				}
			}
			for i := owned; i < 201; i++ {
				price := int64(0)
				r.Options = append(r.Options, dataimport.Option{ID: fmt.Sprintf("%s-bound-%03d", target, i), PlaceID: target, Name: "Bound", Kind: "food", Price: &price})
			}
		}},
		{"21 sources", fmt.Sprintf("place %q has more than 20 sources", target), func(r *dataimport.Checked) {
			r.Places[0].Sources = make([]dataimport.Source, 21)
			for i := range r.Places[0].Sources {
				r.Places[0].Sources[i] = dataimport.Source{URL: fmt.Sprintf("https://example.org/%d", i), Covers: []string{"hours"}}
			}
		}},
		{"9 opening periods on one weekday", fmt.Sprintf("place %q has more than 8 opening periods on mon", target), func(r *dataimport.Checked) {
			hours := map[string][][]string{}
			for _, day := range []string{"tue", "wed", "thu", "fri", "sat", "sun"} {
				hours[day] = [][]string{{"08:00", "09:00"}}
			}
			for i := range 9 {
				hours["mon"] = append(hours["mon"], []string{fmt.Sprintf("%02d:00", 2*i), fmt.Sprintf("%02d:00", 2*i+1)})
			}
			r.Places[0].Hours = hours
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			candidate := cloneRelease(t, base)
			candidate.Version = "hcm-r2"
			candidate.Prices.Version, candidate.Holidays.Version = "hcm-r2", "hcm-r2"
			tt.change(&candidate)
			root, review := t.TempDir(), t.TempDir()
			writeRelease(t, root, candidate)
			writeReviews(t, review, candidate)

			err := seed(root, candidate.Version, review)
			if err == nil || !strings.Contains(err.Error(), tt.message) {
				t.Fatalf("expected the candidate to be rejected with %q, got %v", tt.message, err)
			}
			if after := activeRelease(t, conn); after != active {
				t.Fatalf("active release changed from %+v to %+v", active, after)
			}
			var rejected int
			if err := conn.QueryRow(ctx, "SELECT count(*) FROM checked_releases WHERE version = 'hcm-r2'").Scan(&rejected); err != nil || rejected != 0 {
				t.Fatalf("expected no hcm-r2 row, got %d (%v)", rejected, err)
			}
		})
	}
}

type releaseState struct {
	version         string
	digest          string
	count           int
	places, options int
}

func activeRelease(t *testing.T, conn *pgx.Conn) releaseState {
	t.Helper()
	var s releaseState
	var digest []byte
	err := conn.QueryRow(t.Context(), `
		SELECT r.version, r.content_digest,
		       (SELECT count(*) FROM checked_releases WHERE is_active),
		       (SELECT count(*) FROM checked_places WHERE release_id = r.id),
		       (SELECT count(*) FROM priced_options WHERE release_id = r.id)
		FROM checked_releases r WHERE r.is_active`).Scan(&s.version, &digest, &s.count, &s.places, &s.options)
	if err != nil {
		t.Fatal(err)
	}
	s.digest = fmt.Sprintf("%x", digest)
	return s
}

// loadRepositoryRelease reads the repository hcm-r1 snapshot with empty
// review documents. writeReviews derives the deterministic ones.
func loadRepositoryRelease(t *testing.T) dataimport.Checked {
	t.Helper()
	r := dataimport.Checked{Version: "hcm-r1"}
	dir := filepath.Join(checkedRoot, r.Version)
	for file, value := range map[string]any{"places.json": &r.Places, "menu_items.json": &r.Options, "travel_time_matrix.json": &r.Travel} {
		if err := dataimport.ReadJSON(filepath.Join(dir, file), value); err != nil {
			t.Fatal(err)
		}
	}
	r.Prices.Version, r.Holidays.Version = r.Version, r.Version
	return r
}

// writeReviews writes deterministic review documents: every option is
// reviewed as unresolved from menu_items.json, with no default visit
// prices and no holiday hours.
func writeReviews(t *testing.T, dir string, r dataimport.Checked) {
	t.Helper()
	type evidence struct {
		SourceFile string `json:"source_file"`
		SourceID   string `json:"source_id"`
		Reason     string `json:"reason"`
	}
	type option struct {
		ItemID   string   `json:"item_id"`
		Effect   string   `json:"visit_price_effect"`
		Evidence evidence `json:"evidence"`
	}
	options := make([]option, 0, len(r.Options))
	for _, o := range r.Options {
		options = append(options, option{o.ID, "unresolved", evidence{"menu_items.json", o.ID, "Derived for the release bounds test"}})
	}
	writeJSON(t, filepath.Join(dir, "price-evidence.json"), map[string]any{"version": r.Version, "default_visits": []any{}, "options": options})
	writeJSON(t, filepath.Join(dir, "holiday-hours.json"), map[string]any{"version": r.Version, "overrides": []any{}})
}

func writeRelease(t *testing.T, root string, r dataimport.Checked) {
	t.Helper()
	dir := filepath.Join(root, r.Version)
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeJSON(t, filepath.Join(dir, "places.json"), r.Places)
	writeJSON(t, filepath.Join(dir, "menu_items.json"), r.Options)
	writeJSON(t, filepath.Join(dir, "travel_time_matrix.json"), r.Travel)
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

// cloneRelease deep-copies a release through JSON so that a candidate's
// changes never reach the base snapshot.
func cloneRelease(t *testing.T, r dataimport.Checked) dataimport.Checked {
	t.Helper()
	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var out dataimport.Checked
	if err := json.NewDecoder(bytes.NewReader(raw)).Decode(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

func assertWithinBounds(t *testing.T, r dataimport.Checked) {
	t.Helper()
	labels := map[string]map[string]bool{}
	var images, sources, periods, options int
	perPlace := map[string]int{}
	for _, p := range r.Places {
		if labels[p.Category] == nil {
			labels[p.Category] = map[string]bool{}
		}
		labels[p.Category][p.CategoryVI] = true
		images, sources = max(images, len(p.Images)), max(sources, len(p.Sources))
		for _, day := range p.Hours {
			periods = max(periods, len(day))
		}
	}
	for _, o := range r.Options {
		perPlace[o.PlaceID]++
		options = max(options, perPlace[o.PlaceID])
	}
	if len(labels) != 12 {
		t.Fatalf("expected 12 type codes in hcm-r1, got %d", len(labels))
	}
	for code, set := range labels {
		if len(set) != 1 {
			t.Fatalf("type code %q has %d Vietnamese labels", code, len(set))
		}
	}
	if images > 3 || options > 8 || sources > 6 || periods > 3 {
		t.Fatalf("hcm-r1 largest counts: %d images, %d options, %d sources, %d periods on one weekday", images, options, sources, periods)
	}
}
