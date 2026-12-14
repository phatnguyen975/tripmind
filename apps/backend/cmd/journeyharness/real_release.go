package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap/importer"
	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/dataimport"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// hcmR9 is the tracked, qualified release a real-model harness plans on.
const hcmR9 = "hcm-r9"

// loadHcmR9 reads hcm-r9 with its tracked review inputs, as shared publication
// would, and checks its holiday dates against the calendars.
func loadHcmR9() (dataimport.Checked, error) {
	data := filepath.Join("..", "..", "data")
	review := filepath.Join(data, "release-inputs", hcmR9)
	release, err := dataimport.LoadChecked(filepath.Join(data, "checked-data"), hcmR9,
		filepath.Join(review, "price-evidence.json"), filepath.Join(review, "holiday-hours.json"))
	if err != nil {
		return release, fmt.Errorf("load %s: %w", hcmR9, err)
	}
	calendars, err := loadHolidayCalendars()
	if err != nil {
		return release, err
	}
	if err := release.CheckHolidayDates(calendars); err != nil {
		return release, fmt.Errorf("check %s holiday dates: %w", hcmR9, err)
	}
	return release, nil
}

// releaseDigest is the content digest of a release published without images.
func releaseDigest(r dataimport.Checked) (string, error) {
	digest, err := dataimport.Digest(struct {
		Release dataimport.Checked
		Images  []dataimport.StoredImage
	}{r, nil})
	return hex.EncodeToString(digest[:]), err
}

// eligiblePlaceIDs are the places Agent Mode can propose, in ID order: those
// with weekly opening hours and a checked option that covers the visit, or,
// for a verified free visit, a checked option priced zero.
func eligiblePlaceIDs(r dataimport.Checked) []string {
	effects := map[string]string{}
	for _, review := range r.Prices.Options {
		effects[review.ItemID] = review.Effect
	}
	free := map[string]bool{}
	for _, visit := range r.Prices.Defaults {
		free[visit.PlaceID] = visit.Price != nil && *visit.Price == 0
	}
	charged := map[string]bool{}
	for _, option := range r.Options {
		effect := effects[option.ID]
		zero := option.Price != nil && *option.Price == 0
		if effect == "covers_visit" || (effect == "add_on" && free[option.PlaceID] && zero) {
			charged[option.PlaceID] = true
		}
	}
	var eligible []string
	for _, place := range r.Places {
		if len(r.Opening[place.ID]) > 0 && charged[place.ID] {
			eligible = append(eligible, place.ID)
		}
	}
	slices.Sort(eligible)
	return eligible
}

// keepEligible leaves the first n eligible places eligible. The options of the
// others become unresolved, so their mandatory cost cannot be established.
func keepEligible(r *dataimport.Checked, n int) error {
	eligible := eligiblePlaceIDs(*r)
	if len(eligible) < n {
		return fmt.Errorf("%s has %d eligible places, fewer than %d", r.Version, len(eligible), n)
	}
	dropped := map[string]bool{}
	for _, id := range eligible[n:] {
		dropped[id] = true
	}
	places := map[string]string{}
	for _, option := range r.Options {
		places[option.ID] = option.PlaceID
	}
	for i := range r.Prices.Options {
		if dropped[places[r.Prices.Options[i].ItemID]] {
			r.Prices.Options[i].Effect = "unresolved"
		}
	}
	return nil
}

// repriceOption raises the price of one priced option.
func repriceOption(r *dataimport.Checked, optionID string, by int64) error {
	i := slices.IndexFunc(r.Options, func(o dataimport.Option) bool { return o.ID == optionID })
	if i < 0 || r.Options[i].Price == nil {
		return fmt.Errorf("%s has no priced option %s", r.Version, optionID)
	}
	price := *r.Options[i].Price + by
	r.Options[i].Price = &price
	return nil
}

// retireOption removes one option and its review from the release.
func retireOption(r *dataimport.Checked, optionID string) error {
	options := len(r.Options)
	r.Options = slices.DeleteFunc(r.Options, func(o dataimport.Option) bool { return o.ID == optionID })
	if len(r.Options) == options {
		return fmt.Errorf("%s has no option %s", r.Version, optionID)
	}
	kept := r.Prices.Options[:0]
	for _, review := range r.Prices.Options {
		if review.ItemID != optionID {
			kept = append(kept, review)
		}
	}
	r.Prices.Options = kept
	return nil
}

// firstSelectedOption is the first option a participant selected in the draft,
// in itinerary order.
func firstSelectedOption(draft []byte) (string, error) {
	var document planning.DraftDocument
	if err := json.Unmarshal(draft, &document); err != nil {
		return "", errors.New("the draft cannot be read")
	}
	for _, date := range document.Itinerary {
		for _, stop := range date.Stops {
			for _, selection := range stop.Selections {
				if selected := selection.Selected(); len(selected) > 0 {
					return selected[0].OptionID, nil
				}
			}
		}
	}
	return "", errors.New("the draft selects no option")
}

// derivedVersion names a release derived from hcm-r9. The names cannot collide
// with the harness's copies of hcm-r1 or with a later shared release, and a
// release that changes one option names it, so that each change is published
// once and never reused for another option.
func derivedVersion(kind, optionID string) string {
	version := "hcm9q-" + kind
	if optionID != "" {
		version += "-" + optionID
	}
	return version + "-r1"
}

// seedHcmR9 publishes hcm-r9 without images together with the holiday
// calendars, which activates it, and returns the digest that was stored.
func seedHcmR9(ctx context.Context, pool *pgxpool.Pool, dsn string) (publishedRelease, error) {
	release, err := loadHcmR9()
	if err != nil {
		return publishedRelease{}, err
	}
	calendars, err := loadHolidayCalendars()
	if err != nil {
		return publishedRelease{}, err
	}
	if err := importer.Publish(ctx, config.PostgreSQLConfig{DSN: dsn}, calendars, &release, nil); err != nil {
		return publishedRelease{}, fmt.Errorf("publish %s: %w", hcmR9, err)
	}
	published := publishedRelease{Version: hcmR9}
	err = pool.QueryRow(ctx, `SELECT encode(content_digest, 'hex') FROM checked_releases WHERE version = $1 AND is_active`,
		hcmR9).Scan(&published.Digest)
	if err != nil {
		return publishedRelease{}, fmt.Errorf("read the digest of %s: %w", hcmR9, err)
	}
	return published, nil
}

// activateRelease activates the release of the version, publishing what build
// returns on first use, under that version. Publication activates the new
// release.
func activateRelease(ctx context.Context, pool *pgxpool.Pool, dsn, version string,
	build func() (dataimport.Checked, []dataimport.StoredImage, error),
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
	release, images, err := build()
	if err != nil {
		return err
	}
	release.Version = version
	return importer.Publish(ctx, config.PostgreSQLConfig{DSN: dsn}, nil, &release, images)
}

// withoutImages builds a release that is published without images.
func withoutImages(build func() (dataimport.Checked, error)) func() (dataimport.Checked, []dataimport.StoredImage, error) {
	return func() (dataimport.Checked, []dataimport.StoredImage, error) {
		release, err := build()
		return release, nil, err
	}
}

// realReleaseControl serves the release controls of a real-model harness. Each
// release derives from hcm-r9.
type realReleaseControl struct {
	pool *pgxpool.Pool
	dsn  string
}

func registerRealReleaseRoutes(mux *http.ServeMux, pool *pgxpool.Pool, dsn string) {
	c := &realReleaseControl{pool: pool, dsn: dsn}
	mux.HandleFunc("POST /agent/release/shortfall", c.handleShortfall)
	mux.HandleFunc("POST /agent/release/selected", c.handleSelected)
	mux.HandleFunc("POST /agent/release/restore", c.handleRestore)
}

// handleShortfall activates a release with seven eligible places.
func (c *realReleaseControl) handleShortfall(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	err := activateRelease(ctx, c.pool, c.dsn, derivedVersion("shortfall", ""), withoutImages(func() (dataimport.Checked, error) {
		release, err := loadHcmR9()
		if err != nil {
			return release, err
		}
		return release, keepEligible(&release, shortfallFreePlaces)
	}))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleSelected activates a release that reprices or retires the first option
// selected in the session's draft, and names the option.
func (c *realReleaseControl) handleSelected(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SessionID string `json:"sessionId"`
		Change    string `json:"change"`
	}
	var id pgtype.UUID
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || id.Scan(req.SessionID) != nil ||
		(req.Change != "repriced" && req.Change != "retired") {
		http.Error(w, "sessionId and a change of repriced or retired are required", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	var draft []byte
	err := c.pool.QueryRow(ctx, `SELECT draft FROM planning_sessions WHERE id = $1 AND draft IS NOT NULL`, id).Scan(&draft)
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "no session with a draft", http.StatusNotFound)
		return
	} else if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	optionID, err := firstSelectedOption(draft)
	if err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	version := derivedVersion(req.Change, optionID)
	err = activateRelease(ctx, c.pool, c.dsn, version, withoutImages(func() (dataimport.Checked, error) {
		release, err := loadHcmR9()
		if err != nil {
			return release, err
		}
		if req.Change == "repriced" {
			return release, repriceOption(&release, optionID, 5_000)
		}
		return release, retireOption(&release, optionID)
	}))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"version": version, "optionId": optionID})
}

// handleRestore activates hcm-r9 again.
func (c *realReleaseControl) handleRestore(w http.ResponseWriter, r *http.Request) {
	err := activateRelease(r.Context(), c.pool, c.dsn, hcmR9, withoutImages(func() (dataimport.Checked, error) {
		return dataimport.Checked{}, errors.New("hcm-r9 was not published")
	}))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
