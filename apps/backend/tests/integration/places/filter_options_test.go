//go:build integration

package placesintegration

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/media"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap/importer"
	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/dataimport"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi/placesapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
	"github.com/pressly/goose/v3"
)

// hcmR1Districts is the Vietnamese-collation order of the 20 districts in
// hcm-r1. Byte order would place "Thủ Đức" before "Tân Bình", so the list
// also proves that the database applied vi-x-icu.
var hcmR1Districts = []string{
	"Bình Tân", "Bình Thạnh", "Cần Giờ", "Củ Chi", "Gò Vấp", "Phú Nhuận",
	"Quận 1", "Quận 10", "Quận 11", "Quận 3", "Quận 4", "Quận 5", "Quận 6", "Quận 7", "Quận 8",
	"Tân Bình", "Tân Phú", "Thủ Đức", "Thủ Đức (Quận 2)", "Thủ Đức (Quận 9)",
}

type filterOptionsBody struct {
	Release struct {
		Version string `json:"version"`
	} `json:"release"`
	Types []struct {
		Code    string `json:"code"`
		LabelVi string `json:"labelVi"`
	} `json:"types"`
	Districts   []string `json:"districts"`
	PriceLevels []int    `json:"priceLevels"`
}

// placesStore is a migrated disposable database with the real places
// adapter and routes in front of it.
type placesStore struct {
	t        *testing.T
	ctx      context.Context
	conn     *pgx.Conn
	pool     *pgxpool.Pool
	database config.PostgreSQLConfig
	services placesapi.Services
	router   http.Handler
}

const mediaBaseURL = "https://media.example.test"

func newPlacesStore(t *testing.T) *placesStore {
	t.Helper()
	return openPlacesStore(t, func() (context.Context, *sql.DB, *goose.Provider, string) { return integrationtest.Postgres(t) })
}

// newCollatedPlacesStore is a places store whose database default collation
// is the given libc collation.
func newCollatedPlacesStore(t *testing.T, collation string) *placesStore {
	t.Helper()
	return openPlacesStore(t, func() (context.Context, *sql.DB, *goose.Provider, string) {
		return integrationtest.PostgresWithCollation(t, collation)
	})
}

func openPlacesStore(t *testing.T, start func() (context.Context, *sql.DB, *goose.Provider, string)) *placesStore {
	t.Helper()
	ctx, _, migrations, dsn := start()
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(ctx) })
	// Browse order depends on the Vietnamese ICU collation, so confirm that
	// this database lists it before any result is trusted.
	var collations int
	if err := conn.QueryRow(ctx, `SELECT count(*) FROM pg_collation WHERE collname = 'vi-x-icu'`).Scan(&collations); err != nil || collations == 0 {
		t.Fatalf("the database must list the vi-x-icu collation, got %d (%v)", collations, err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	urls, err := media.NewPublicURLs(mediaBaseURL)
	if err != nil {
		t.Fatal(err)
	}
	catalog := postgres.PlaceCatalog{Pool: pool}
	services := placesapi.Services{
		FilterOptions: places.FilterOptionsReader{Store: catalog},
		Search:        places.Searcher{Store: catalog, Media: urls},
		Details:       places.DetailsReader{Store: catalog, Media: urls},
	}
	router := httpapi.NewRouter("")
	placesapi.RegisterRoutes(router, services)
	return &placesStore{t: t, ctx: ctx, conn: conn, pool: pool, database: config.PostgreSQLConfig{DSN: dsn}, services: services, router: router}
}

// publish loads the release at root and publishes it through the importer,
// which activates it and deactivates the previous one.
func (s *placesStore) publish(root, version, review string) {
	s.t.Helper()
	r, err := dataimport.LoadChecked(root, version, filepath.Join(review, "price-evidence.json"), filepath.Join(review, "holiday-hours.json"))
	if err != nil {
		s.t.Fatalf("load %s: %v", version, err)
	}
	if err := r.CheckHolidayDates(nil); err != nil {
		s.t.Fatalf("check %s: %v", version, err)
	}
	if err := importer.Publish(s.ctx, s.database, nil, &r, dataimport.ImageEntries(r.Version, r.Places)); err != nil {
		s.t.Fatalf("publish %s: %v", version, err)
	}
}

func (s *placesStore) publishRelease(r dataimport.Checked) {
	s.t.Helper()
	root, review := s.t.TempDir(), s.t.TempDir()
	writeRelease(s.t, root, r)
	writeReviews(s.t, review, r)
	s.publish(root, r.Version, review)
}

func (s *placesStore) getFilterOptions(authorization string) *httptest.ResponseRecorder {
	s.t.Helper()
	request := httptest.NewRequest(http.MethodGet, "/place-filter-options", nil)
	if authorization != "" {
		request.Header.Set("Authorization", authorization)
	}
	response := httptest.NewRecorder()
	s.router.ServeHTTP(response, request)
	return response
}

func decodeFilterOptions(t *testing.T, response *httptest.ResponseRecorder) filterOptionsBody {
	t.Helper()
	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("status=%d headers=%v body=%s", response.Code, response.Header(), response.Body.String())
	}
	var body filterOptionsBody
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body
}

// expectedTypes derives the types a release must list from its own places:
// one entry per code, ordered by code in byte order.
func expectedTypes(r dataimport.Checked) [][2]string {
	labels := map[string]string{}
	for _, p := range r.Places {
		labels[p.Category] = p.CategoryVI
	}
	var types [][2]string
	for code, label := range labels {
		types = append(types, [2]string{code, label})
	}
	slices.SortFunc(types, func(a, b [2]string) int { return strings.Compare(a[0], b[0]) })
	return types
}

func typesOf(body filterOptionsBody) [][2]string {
	types := make([][2]string, 0, len(body.Types))
	for _, placeType := range body.Types {
		types = append(types, [2]string{placeType.Code, placeType.LabelVi})
	}
	return types
}

// TestFilterOptionsServeTheActiveRelease covers T02.1-A to T02.1-C against
// real PostgreSQL 18: the active release is read, an earlier inactive
// release is not, and no active release is reported as unavailable.
func TestFilterOptionsServeTheActiveRelease(t *testing.T) {
	store := newPlacesStore(t)

	// A database that never published a release is unavailable, not empty.
	never := store.getFilterOptions("")
	if never.Code != http.StatusServiceUnavailable || never.Header().Get("Cache-Control") != "no-store" ||
		never.Header().Get("Content-Type") != "application/problem+json" ||
		!strings.Contains(never.Body.String(), "urn:tripmind:problem:places-unavailable") {
		t.Fatalf("without any release: status=%d headers=%v body=%s", never.Code, never.Header(), never.Body.String())
	}

	// hcm-old-r1 is published first and carries a type and a district that
	// hcm-r1 lacks. Publishing hcm-r1 deactivates it.
	base := loadRepositoryRelease(t)
	inactive := cloneRelease(t, base)
	inactive.Version = "hcm-old-r1"
	inactive.Prices.Version, inactive.Holidays.Version = "hcm-old-r1", "hcm-old-r1"
	inactive.Places[0].Category, inactive.Places[0].CategoryVI = "zz_extra", "Loại chỉ có ở bản cũ"
	inactive.Places[0].District = "Quận Chỉ Có Ở Bản Cũ"
	store.publishRelease(inactive)

	old := decodeFilterOptions(t, store.getFilterOptions(""))
	if old.Release.Version != "hcm-old-r1" || !slices.Contains(old.Districts, "Quận Chỉ Có Ở Bản Cũ") {
		t.Fatalf("hcm-old-r1 should be served while it is active, got %+v", old)
	}

	root, review := checkedRoot, t.TempDir()
	writeReviews(t, review, base)
	store.publish(root, "hcm-r1", review)

	body := decodeFilterOptions(t, store.getFilterOptions(""))
	if body.Release.Version != "hcm-r1" {
		t.Fatalf("release = %q, want hcm-r1", body.Release.Version)
	}
	if want := expectedTypes(base); len(want) != 12 || !reflect.DeepEqual(typesOf(body), want) {
		t.Fatalf("types = %v, want the 12 hcm-r1 types %v", typesOf(body), want)
	}
	if !reflect.DeepEqual(body.Districts, hcmR1Districts) {
		t.Fatalf("districts = %v, want %v", body.Districts, hcmR1Districts)
	}
	if !slices.Contains(body.Districts, "Quận 1") || !slices.Contains(body.Districts, "Củ Chi") {
		t.Fatalf("districts must include Quận 1 and Củ Chi: %v", body.Districts)
	}
	if !reflect.DeepEqual(body.PriceLevels, []int{1, 2, 3, 4}) {
		t.Fatalf("price levels = %v, want [1 2 3 4]", body.PriceLevels)
	}
	for _, placeType := range body.Types {
		if placeType.Code == "zz_extra" {
			t.Fatalf("a type that exists only in an inactive release is listed: %v", body.Types)
		}
	}
	if slices.Contains(body.Districts, "Quận Chỉ Có Ở Bản Cũ") {
		t.Fatalf("a district that exists only in an inactive release is listed: %v", body.Districts)
	}

	// T02.1-C: no credential, however malformed, changes the response.
	for _, header := range []string{"Bearer", "Basic dXNlcjpwYXNz", "Bearer not-a-token"} {
		got := store.getFilterOptions(header)
		if got.Code != http.StatusOK || got.Body.String() != store.getFilterOptions("").Body.String() {
			t.Fatalf("authorization %q changed the response: status=%d body=%s", header, got.Code, got.Body.String())
		}
	}

	// T02.1-B: when no release is active the operation is unavailable.
	if _, err := store.conn.Exec(store.ctx, `UPDATE checked_releases SET is_active = false`); err != nil {
		t.Fatal(err)
	}
	none := store.getFilterOptions("")
	if none.Code != http.StatusServiceUnavailable || none.Header().Get("Cache-Control") != "no-store" ||
		!strings.Contains(none.Body.String(), "urn:tripmind:problem:places-unavailable") {
		t.Fatalf("without an active release: status=%d headers=%v body=%s", none.Code, none.Header(), none.Body.String())
	}
}

// TestFilterOptionsOrderTypesByBytes proves that type codes are ordered in
// byte order, not by locale. The four codes order differently in each
// collation: byte order gives a1, a_b, a_c, ab; the ICU collation sorts
// punctuation before digits and gives a_b, a_c, a1, ab; the libc default
// ignores "_" and puts ab before a_c.
func TestFilterOptionsOrderTypesByBytes(t *testing.T) {
	store := newPlacesStore(t)
	release := cloneRelease(t, loadRepositoryRelease(t))
	release.Version = "hcm-r9"
	release.Prices.Version, release.Holidays.Version = "hcm-r9", "hcm-r9"
	codes := []string{"a1", "a_b", "a_c", "ab"}
	for i, code := range codes {
		release.Places[i].Category, release.Places[i].CategoryVI = code, "Loại "+code
	}
	store.publishRelease(release)

	body := decodeFilterOptions(t, store.getFilterOptions(""))
	want := expectedTypes(release)
	if !reflect.DeepEqual(typesOf(body), want) {
		t.Fatalf("types = %v, want byte order %v", typesOf(body), want)
	}
	var got []string
	for _, placeType := range body.Types {
		if slices.Contains(codes, placeType.Code) {
			got = append(got, placeType.Code)
		}
	}
	if !slices.Equal(got, codes) {
		t.Fatalf("test codes are listed as %v, want byte order %v", got, codes)
	}
}
