package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap/importer"
	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/dataimport"
)

// 1x1 transparent PNG.
var pngPixel, _ = base64.StdEncoding.DecodeString(
	"iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII=",
)

type mediaStub struct {
	mu       sync.RWMutex
	failures map[string]int
}

func newMediaStub() *mediaStub {
	return &mediaStub{failures: make(map[string]int)}
}

func (m *mediaStub) SetFailure(objectKey string, status int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := strings.TrimPrefix(objectKey, "/")
	if status <= 0 {
		delete(m.failures, key)
		return
	}
	m.failures[key] = status
}

func (m *mediaStub) ClearFailures() {
	m.mu.Lock()
	defer m.mu.Unlock()
	clear(m.failures)
}

func (m *mediaStub) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := strings.TrimPrefix(r.URL.Path, "/")
		m.mu.RLock()
		status, fail := m.failures[key]
		m.mu.RUnlock()
		if fail {
			w.WriteHeader(status)
			return
		}
		if r.Method == http.MethodPut || r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "public, max-age=60")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(pngPixel)
	})
}

// holidayCalendarFiles are the repository's published holiday calendars,
// VN-2026-r1 and VN-2027-r1, relative to the calendar root.
var holidayCalendarFiles = []string{
	filepath.Join("2026", "holidays-VN-2026-r1.json"),
	filepath.Join("2027", "holidays-VN-2027-r1.json"),
}

func loadHolidayCalendars() ([]dataimport.Calendar, error) {
	root := filepath.Join("..", "..", "data", "vn-public-holidays")
	calendars := make([]dataimport.Calendar, 0, len(holidayCalendarFiles))
	for _, file := range holidayCalendarFiles {
		calendar, err := dataimport.LoadCalendar(filepath.Join(root, file))
		if err != nil {
			return nil, fmt.Errorf("load holiday calendar %s: %w", file, err)
		}
		calendars = append(calendars, calendar)
	}
	return calendars, nil
}

// seedHcmR1 publishes and activates the repository's hcm-r1 release together
// with the holiday calendars VN-2026-r1 and VN-2027-r1, which Itinerary
// Planning reads.
func seedHcmR1(ctx context.Context, dsn string) error {
	calendars, err := loadHolidayCalendars()
	if err != nil {
		return err
	}
	checkedRoot := filepath.Join("..", "..", "data", "checked-data")
	reviewDir, err := os.MkdirTemp("", "tripmind-journey-review-*")
	if err != nil {
		return fmt.Errorf("create temp review dir: %w", err)
	}
	defer func() { _ = os.RemoveAll(reviewDir) }()

	if err := writeSyntheticReviewFiles(checkedRoot, "hcm-r1", reviewDir, allFreePlaces); err != nil {
		return err
	}

	r, err := dataimport.LoadChecked(
		checkedRoot,
		"hcm-r1",
		filepath.Join(reviewDir, "price-evidence.json"),
		filepath.Join(reviewDir, "holiday-hours.json"),
	)
	if err != nil {
		return fmt.Errorf("load hcm-r1: %w", err)
	}
	if err := r.CheckHolidayDates(calendars); err != nil {
		return fmt.Errorf("check hcm-r1 holiday dates: %w", err)
	}
	if err := importer.Publish(ctx, config.PostgreSQLConfig{DSN: dsn}, calendars, &r, dataimport.ImageEntries(r.Version, r.Places)); err != nil {
		return fmt.Errorf("publish hcm-r1 and the holiday calendars: %w", err)
	}
	return nil
}

// The synthetic review checks the free-entry options of every free place, or,
// for a release that leaves Agent Mode short of places, of the first seven.
const (
	allFreePlaces       = 0
	shortfallFreePlaces = 7
)

// checkedAddOnItem is motorbike parking at p014, which the synthetic review
// checks as an add-on so that journeys have a priced option to take a quantity
// of.
const checkedAddOnItem = "p014-m2"

func writeSyntheticReviewFiles(checkedRoot, version, dir string, freePlaces int) error {
	raw, err := os.ReadFile(filepath.Join(checkedRoot, "hcm-r1", "menu_items.json"))
	if err != nil {
		return fmt.Errorf("read menu_items.json: %w", err)
	}
	var items []struct {
		ID string `json:"item_id"`
	}
	if err := json.Unmarshal(raw, &items); err != nil {
		return fmt.Errorf("parse menu_items.json: %w", err)
	}
	type evidence struct {
		SourceFile string `json:"source_file"`
		SourceID   string `json:"source_id"`
		Reason     string `json:"reason"`
	}
	type optionReview struct {
		ItemID   string   `json:"item_id"`
		Effect   string   `json:"visit_price_effect"`
		Evidence evidence `json:"evidence"`
	}
	free, err := freeEntryItems(checkedRoot, version, freePlaces)
	if err != nil {
		return err
	}
	options := make([]optionReview, 0, len(items))
	for _, item := range items {
		effect := "unresolved"
		switch {
		case free[item.ID]:
			effect = "covers_visit"
		case item.ID == checkedAddOnItem:
			effect = "add_on"
		}
		options = append(options, optionReview{
			ItemID: item.ID,
			Effect: effect,
			Evidence: evidence{
				SourceFile: "menu_items.json",
				SourceID:   item.ID,
				Reason:     "Derived for the journey harness",
			},
		})
	}
	defaultVisits, err := syntheticDefaultVisits(checkedRoot, version)
	if err != nil {
		return err
	}
	pe, err := json.Marshal(map[string]any{
		"version":        version,
		"default_visits": defaultVisits,
		"options":        options,
	})
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "price-evidence.json"), pe, 0o600); err != nil {
		return fmt.Errorf("write price-evidence.json: %w", err)
	}
	hh, err := json.Marshal(map[string]any{
		"version":   version,
		"overrides": []any{},
	})
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "holiday-hours.json"), hh, 0o600); err != nil {
		return fmt.Errorf("write holiday-hours.json: %w", err)
	}
	return nil
}

// freeEntryItems are the zero-priced options of the places that are free to
// enter, of the first limit of those places when limit is positive. The
// synthetic review checks them as covering the visit, without which Agent Mode
// finds no eligible place.
func freeEntryItems(checkedRoot, version string, limit int) (map[string]bool, error) {
	var places []struct {
		ID    string `json:"id"`
		Price *int64 `json:"ticket_price_vnd"`
	}
	if err := readChecked(checkedRoot, version, "places.json", &places); err != nil {
		return nil, err
	}
	var items []struct {
		ID    string `json:"item_id"`
		Place string `json:"place_id"`
		Price *int64 `json:"price_vnd"`
	}
	if err := readChecked(checkedRoot, "hcm-r1", "menu_items.json", &items); err != nil {
		return nil, err
	}
	free := map[string]bool{}
	for _, place := range places {
		free[place.ID] = place.Price != nil && *place.Price == 0
	}
	offered := map[string][]string{}
	for _, item := range items {
		if free[item.Place] && item.Price != nil && *item.Price == 0 {
			offered[item.Place] = append(offered[item.Place], item.ID)
		}
	}
	covered, eligible := map[string]bool{}, 0
	for _, place := range places {
		if len(offered[place.ID]) == 0 || (limit > 0 && eligible == limit) {
			continue
		}
		eligible++
		for _, item := range offered[place.ID] {
			covered[item] = true
		}
	}
	return covered, nil
}

func readChecked(checkedRoot, version, name string, into any) error {
	raw, err := os.ReadFile(filepath.Join(checkedRoot, version, name))
	if err != nil {
		return fmt.Errorf("read %s: %w", name, err)
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return fmt.Errorf("parse %s: %w", name, err)
	}
	return nil
}

// syntheticDefaultVisits establishes each place's default visit charge at its
// listed ticket price, as a reviewer's price evidence would. Without it a stop
// at a ticketed place has an unresolved visit charge and no draft that holds
// one can be saved, which Itinerary Planning journeys need. Only planning reads
// the default, so place discovery is unchanged.
func syntheticDefaultVisits(checkedRoot, version string) ([]any, error) {
	raw, err := os.ReadFile(filepath.Join(checkedRoot, version, "places.json"))
	if err != nil {
		return nil, fmt.Errorf("read places.json: %w", err)
	}
	var places []struct {
		ID    string `json:"id"`
		Price *int64 `json:"ticket_price_vnd"`
	}
	if err := json.Unmarshal(raw, &places); err != nil {
		return nil, fmt.Errorf("parse places.json: %w", err)
	}
	visits := make([]any, 0, len(places))
	for _, place := range places {
		if place.Price == nil {
			continue
		}
		visits = append(visits, map[string]any{
			"place_id":  place.ID,
			"price_vnd": *place.Price,
			"evidence": map[string]any{
				"source_url": "https://example.test/journey-harness/default-visit/" + place.ID,
				"checked_at": "2026-11-24",
				"reason":     "Derived for the journey harness",
			},
		})
	}
	return visits, nil
}

func activateHcmR2(ctx context.Context, pool *pgxpool.Pool, dsn string) error {
	return activateCopyOfHcmR1(ctx, pool, dsn, "hcm-r2", allFreePlaces, nil)
}

// activateCopyOfHcmR1 activates hcm-r1 published again under another version,
// with the review of freePlaces places and the given change, publishing it on
// first use.
func activateCopyOfHcmR1(ctx context.Context, pool *pgxpool.Pool, dsn, version string, freePlaces int,
	change func(*dataimport.Checked) error,
) error {
	var exists bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM checked_releases WHERE version = $1)`, version).Scan(&exists); err != nil {
		return err
	}
	if exists {
		tx, err := pool.Begin(ctx)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if _, err := tx.Exec(ctx, `UPDATE checked_releases SET is_active = false WHERE is_active`); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE checked_releases SET is_active = true WHERE version = $1`, version); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}

	r, err := loadHcmR1(freePlaces)
	if err != nil {
		return err
	}
	if change != nil {
		if err := change(&r); err != nil {
			return err
		}
	}
	r.Version = version
	return importer.Publish(ctx, config.PostgreSQLConfig{DSN: dsn}, nil, &r, dataimport.ImageEntries(r.Version, r.Places))
}

// loadHcmR1 reads the repository's hcm-r1 release with a synthetic review of
// freePlaces places.
func loadHcmR1(freePlaces int) (dataimport.Checked, error) {
	checkedRoot := filepath.Join("..", "..", "data", "checked-data")
	reviewDir, err := os.MkdirTemp("", "tripmind-journey-review-*")
	if err != nil {
		return dataimport.Checked{}, fmt.Errorf("create temp review dir: %w", err)
	}
	defer func() { _ = os.RemoveAll(reviewDir) }()
	if err := writeSyntheticReviewFiles(checkedRoot, "hcm-r1", reviewDir, freePlaces); err != nil {
		return dataimport.Checked{}, err
	}
	r, err := dataimport.LoadChecked(
		checkedRoot,
		"hcm-r1",
		filepath.Join(reviewDir, "price-evidence.json"),
		filepath.Join(reviewDir, "holiday-hours.json"),
	)
	if err != nil {
		return dataimport.Checked{}, fmt.Errorf("load hcm-r1: %w", err)
	}
	return r, nil
}

func registerPlaceControlRoutes(mux *http.ServeMux, pool *pgxpool.Pool, dsn string, media *mediaStub) {
	mux.HandleFunc("POST /places/restore-hcm-r1", func(w http.ResponseWriter, r *http.Request) {
		media.ClearFailures()
		tx, err := pool.Begin(r.Context())
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		defer func() { _ = tx.Rollback(r.Context()) }()
		if _, err := tx.Exec(r.Context(), `UPDATE checked_releases SET is_active = false WHERE is_active`); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if _, err := tx.Exec(r.Context(), `UPDATE checked_releases SET is_active = true WHERE version = 'hcm-r1'`); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if err := tx.Commit(r.Context()); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("POST /places/activate-hcm-r2", func(w http.ResponseWriter, r *http.Request) {
		if err := activateHcmR2(r.Context(), pool, dsn); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("POST /places/deactivate-releases", func(w http.ResponseWriter, r *http.Request) {
		if _, err := pool.Exec(r.Context(), `UPDATE checked_releases SET is_active = false`); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("POST /places/media-failure", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ObjectKey string `json:"objectKey"`
			Status    int    `json:"status"`
			Clear     bool   `json:"clear"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if req.Clear {
			media.ClearFailures()
		} else {
			media.SetFailure(req.ObjectKey, req.Status)
		}
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("GET /places/activity-state", func(w http.ResponseWriter, r *http.Request) {
		var accountID pgtype.UUID
		if err := accountID.Scan(r.URL.Query().Get("accountId")); err != nil {
			http.Error(w, "accountId must be a UUID", http.StatusBadRequest)
			return
		}
		placeID := strings.TrimSpace(r.URL.Query().Get("placeId"))
		if placeID == "" {
			http.Error(w, "placeId is required", http.StatusBadRequest)
			return
		}
		ctx := r.Context()

		var savedAt *time.Time
		err := pool.QueryRow(ctx, `
			SELECT saved_at FROM saved_places WHERE account_id = $1 AND place_id = $2
		`, accountID, placeID).Scan(&savedAt)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		var visitCount int
		var latestCheckInAt *time.Time
		var checkedInToday bool
		err = pool.QueryRow(ctx, `
			SELECT
				COUNT(*)::int,
				MAX(checked_in_at),
				COALESCE(BOOL_OR(local_date = (NOW() AT TIME ZONE 'Asia/Ho_Chi_Minh')::date), false)
			FROM place_check_ins
			WHERE account_id = $1 AND place_id = $2
		`, accountID, placeID).Scan(&visitCount, &latestCheckInAt, &checkedInToday)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		type ratingState struct {
			Stars   int       `json:"stars"`
			RatedAt time.Time `json:"ratedAt"`
		}
		var rating *ratingState
		var stars int
		var ratedAt time.Time
		err = pool.QueryRow(ctx, `
			SELECT stars, rated_at FROM place_reviews WHERE account_id = $1 AND place_id = $2
		`, accountID, placeID).Scan(&stars, &ratedAt)
		if err == nil {
			rating = &ratingState{Stars: stars, RatedAt: ratedAt}
		} else if !errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"saved":           savedAt != nil,
			"savedAt":         savedAt,
			"visitCount":      visitCount,
			"latestCheckInAt": latestCheckInAt,
			"checkedInToday":  checkedInToday,
			"rating":          rating,
		})
	})

	mux.HandleFunc("POST /places/activate-retired-fixture", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			PlaceID string `json:"placeId"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		placeID := strings.TrimSpace(req.PlaceID)
		if placeID == "" {
			placeID = "p001"
		}
		if err := activateRetiredFixture(r.Context(), pool, dsn, placeID); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

func activateRetiredFixture(ctx context.Context, pool *pgxpool.Pool, dsn, retiredPlaceID string) error {
	if err := activateHcmR2(ctx, pool, dsn); err != nil {
		return err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var releaseID pgtype.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM checked_releases WHERE version = 'hcm-r2'`).Scan(&releaseID); err != nil {
		return err
	}
	for _, q := range []string{
		`DELETE FROM place_opening_periods WHERE release_id = $1 AND place_id = $2`,
		`DELETE FROM place_holiday_hours WHERE release_id = $1 AND place_id = $2`,
		`DELETE FROM place_images WHERE release_id = $1 AND place_id = $2`,
		`DELETE FROM priced_options WHERE release_id = $1 AND place_id = $2`,
		`DELETE FROM travel_legs WHERE release_id = $1 AND (origin_place_id = $2 OR destination_place_id = $2)`,
		`DELETE FROM checked_places WHERE release_id = $1 AND place_id = $2`,
	} {
		if _, err := tx.Exec(ctx, q, releaseID, retiredPlaceID); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
