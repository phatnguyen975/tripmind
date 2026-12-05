//go:build integration

package placesintegration

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/dataimport"
)

// placeFacts is the part of the details body that T03.1 owns.
type placeFacts struct {
	Release struct {
		Version string `json:"version"`
	} `json:"release"`
	ID     string  `json:"id"`
	NameVi string  `json:"nameVi"`
	NameEn *string `json:"nameEn"`
	Type   struct {
		Code    string `json:"code"`
		LabelVi string `json:"labelVi"`
	} `json:"type"`
	District    string `json:"district"`
	Address     string `json:"address"`
	Description string `json:"description"`
	Location    struct {
		Latitude  float64 `json:"latitude"`
		Longitude float64 `json:"longitude"`
		Precision string  `json:"precision"`
	} `json:"location"`
	WeeklyHours         map[string][]hoursPeriod `json:"weeklyHours"`
	Images              []detailsImage           `json:"images"`
	OpeningHoursNote    *string                  `json:"openingHoursNote"`
	ListedVisitPriceVnd int64                    `json:"listedVisitPriceVnd"`
	PriceLevel          int                      `json:"priceLevel"`
	Sources             []struct {
		URL    string   `json:"url"`
		Covers []string `json:"covers"`
	} `json:"sources"`
	CheckedOn string `json:"checkedOn"`
}

type hoursPeriod struct {
	Opens  string `json:"opens"`
	Closes string `json:"closes"`
}

type detailsImage struct {
	URL           string  `json:"url"`
	Author        string  `json:"author"`
	License       string  `json:"license"`
	LicenseURL    *string `json:"licenseUrl"`
	SourcePageURL string  `json:"sourcePageUrl"`
}

// getPlace requests the details of one place. The path is used as written,
// so a test can send an escaped value.
func (s *placesStore) getPlace(path, authorization string) *httptest.ResponseRecorder {
	s.t.Helper()
	request := httptest.NewRequest(http.MethodGet, "/places/"+path, nil)
	if authorization != "" {
		request.Header.Set("Authorization", authorization)
	}
	response := httptest.NewRecorder()
	s.router.ServeHTTP(response, request)
	return response
}

func (s *placesStore) facts(path string) placeFacts {
	s.t.Helper()
	response := s.getPlace(path, "")
	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-cache" {
		s.t.Fatalf("GET /places/%s: status=%d headers=%v body=%s", path, response.Code, response.Header(), response.Body.String())
	}
	var facts placeFacts
	if err := json.Unmarshal(response.Body.Bytes(), &facts); err != nil {
		s.t.Fatal(err)
	}
	return facts
}

// expectDetailsProblem requires one documented problem response and returns
// nothing else: the body must carry no place facts.
func (s *placesStore) expectDetailsProblem(path string, status int, kind string) {
	s.t.Helper()
	response := s.getPlace(path, "")
	var problem struct{ Type string }
	if err := json.Unmarshal(response.Body.Bytes(), &problem); err != nil || response.Code != status ||
		problem.Type != "urn:tripmind:problem:"+kind ||
		!strings.HasPrefix(response.Header().Get("Content-Type"), "application/problem+json") ||
		response.Header().Get("Cache-Control") != "no-store" || strings.Contains(response.Body.String(), `"address"`) {
		s.t.Fatalf("GET /places/%s: status=%d headers=%v body=%s; want %d %s", path, response.Code, response.Header(), response.Body.String(), status, kind)
	}
}

// TestDetailsReturnTheCheckedFactsOfEveryPlace covers T03.1-A and the facts
// of T03.1-B and T03.1-C for every hcm-r1 place.
func TestDetailsReturnTheCheckedFactsOfEveryPlace(t *testing.T) {
	store := newPlacesStore(t)
	base := store.seedHcmR1()
	labels := map[string]string{}
	for _, place := range base.Places {
		labels[place.Category] = place.CategoryVI
	}

	for _, place := range base.Places {
		got := store.facts(url.PathEscape(place.ID))

		sources := make([]struct {
			URL    string   `json:"url"`
			Covers []string `json:"covers"`
		}, len(place.Sources))
		for i, source := range place.Sources {
			sources[i].URL, sources[i].Covers = source.URL, source.Covers
		}
		switch {
		case got.Release.Version != "hcm-r1", got.ID != place.ID, got.NameVi != place.NameVI,
			!reflect.DeepEqual(got.NameEn, place.NameEN), got.Type.Code != place.Category, got.Type.LabelVi != labels[place.Category],
			got.District != place.District, got.Address != place.Address, got.Description != place.Description,
			got.Location.Latitude != *place.Lat, got.Location.Longitude != *place.Lon, got.Location.Precision != place.Precision,
			!reflect.DeepEqual(got.OpeningHoursNote, place.HoursNote), got.ListedVisitPriceVnd != *place.Price,
			got.PriceLevel != int(place.Level), !reflect.DeepEqual(got.Sources, sources), got.CheckedOn != place.CheckedAt:
			t.Fatalf("%s differs from the release:\n got %+v\nwant %+v", place.ID, got, place)
		}
	}

	p002 := store.facts("p002")
	if p002.District != "Quận 1" || p002.PriceLevel != 2 || p002.CheckedOn != "2026-11-24" || p002.Address == "" || p002.Description == "" ||
		len(p002.Sources) == 0 || p002.Location.Latitude == 0 || p002.Location.Longitude == 0 {
		t.Fatalf("p002 = %+v", p002)
	}
	for _, source := range p002.Sources {
		if source.URL == "" || len(source.Covers) == 0 {
			t.Fatalf("p002 source %+v has no URL or topics", source)
		}
	}
}

// TestDetailsCarryNamesAndLocationPrecision covers T03.1-B and T03.1-C.
func TestDetailsCarryNamesAndLocationPrecision(t *testing.T) {
	store := newPlacesStore(t)
	base := store.seedHcmR1()

	p109 := store.facts("p109")
	if p109.NameEn != nil || p109.NameVi != "Bún riêu Gánh Bến Thành - Lê Thánh Tôn" {
		t.Fatalf("p109 names = %q / %v, want no English name", p109.NameVi, p109.NameEn)
	}
	var english *dataimport.Place
	for i := range base.Places {
		if base.Places[i].NameEN != nil {
			english = &base.Places[i]
			break
		}
	}
	if english == nil {
		t.Fatal("hcm-r1 has no place with an English name")
	}
	if got := store.facts(english.ID); got.NameEn == nil || *got.NameEn != *english.NameEN || got.NameVi != english.NameVI {
		t.Fatalf("%s names = %q / %v, want both", english.ID, got.NameVi, got.NameEn)
	}

	if got := store.facts("p054").Location.Precision; got != "street" {
		t.Fatalf("p054 precision = %q, want street", got)
	}
	if got := store.facts("p002").Location.Precision; got != "poi" {
		t.Fatalf("p002 precision = %q, want poi", got)
	}
}

// TestDetailsReadOnlyTheActiveRelease covers T03.1-D.
func TestDetailsReadOnlyTheActiveRelease(t *testing.T) {
	store := newPlacesStore(t)
	base := store.seedHcmR1()
	store.expectDetailsProblem("p999", http.StatusNotFound, "place-not-found")

	store.publishRelease(withSamplePlace(t, base)) // hcm-r2 is now active
	store.activate(releaseVersion1)
	store.expectDetailsProblem(samplePlaceID, http.StatusNotFound, "place-not-found")
	if got := store.facts("p002").Release.Version; got != releaseVersion1 {
		t.Fatalf("p002 release = %q, want hcm-r1", got)
	}

	store.activate(secondRelease)
	if got := store.facts(samplePlaceID); got.Release.Version != secondRelease || got.NameVi != sampleName || got.District != sampleDistrict {
		t.Fatalf("%s after activation = %+v, want the hcm-r2 place", samplePlaceID, got)
	}
}

// TestDetailsTreatAnImpossibleIdentifierAsNotFound covers T03.1-E: none of
// these reaches a query that PostgreSQL rejects.
func TestDetailsTreatAnImpossibleIdentifierAsNotFound(t *testing.T) {
	store := newPlacesStore(t)
	store.seedHcmR1()

	for name, path := range map[string]string{
		"NUL":                  "%00",
		"NUL inside":           "a%00b",
		"invalid UTF-8":        "%FF",
		"65 characters":        strings.Repeat("a", 65),
		"spaces only":          "%20%20%20",
		"single space":         "%20",
		"leading space":        "%20p002",
		"trailing space":       "p002%20",
		"different case":       "P002",
		"over-long Vietnamese": strings.Repeat("%E1%BA%BF", 65),
	} {
		t.Run(name, func(t *testing.T) {
			store.expectDetailsProblem(path, http.StatusNotFound, "place-not-found")
		})
	}
	if got := store.facts("p002").ID; got != "p002" {
		t.Fatalf("p002 = %q after the rejected identifiers", got)
	}
}

// TestDetailsAreUnavailableWithoutAnActiveRelease covers T03.1-F.
func TestDetailsAreUnavailableWithoutAnActiveRelease(t *testing.T) {
	store := newPlacesStore(t)
	for _, id := range []string{"p002", "p999", "%00", "%FF", strings.Repeat("a", 65), "%20"} {
		store.expectDetailsProblem(id, http.StatusServiceUnavailable, "places-unavailable")
	}

	store.seedHcmR1()
	store.facts("p002")
	if _, err := store.conn.Exec(store.ctx, `UPDATE checked_releases SET is_active = false`); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"p002", "p999", "%00"} {
		store.expectDetailsProblem(id, http.StatusServiceUnavailable, "places-unavailable")
	}
}

// TestDetailsIgnoreCredentials covers T03.1-G.
func TestDetailsIgnoreCredentials(t *testing.T) {
	store := newPlacesStore(t)
	store.seedHcmR1()
	anonymous := store.getPlace("p002", "")
	if anonymous.Code != http.StatusOK || anonymous.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("anonymous status=%d headers=%v", anonymous.Code, anonymous.Header())
	}

	for _, credential := range []string{"Bearer not.a.valid.token", "Bearer ", "Basic Zm9vOmJhcg==", "garbage"} {
		response := store.getPlace("p002", credential)
		if response.Code != anonymous.Code || response.Body.String() != anonymous.Body.String() ||
			response.Header().Get("Cache-Control") != "no-cache" {
			t.Fatalf("Authorization %q changed the result: status=%d body=%s", credential, response.Code, response.Body.String())
		}
		missing := store.getPlace("p999", credential)
		if missing.Code != http.StatusNotFound {
			t.Fatalf("Authorization %q changed a missing place to %d", credential, missing.Code)
		}
	}
}

// expectedWeek is the contract's weekly hours of a release place: every
// weekday present, each period only on the weekday it starts, ordered by
// opening time.
func expectedWeek(place dataimport.Place) map[string][]hoursPeriod {
	week := map[string][]hoursPeriod{}
	for _, day := range weekdayNames {
		periods := []hoursPeriod{}
		for _, period := range place.Hours[day] {
			periods = append(periods, hoursPeriod{Opens: period[0], Closes: period[1]})
		}
		slices.SortFunc(periods, func(a, b hoursPeriod) int { return strings.Compare(a.Opens, b.Opens) })
		week[day] = periods
	}
	return week
}

func placeNamed(t *testing.T, base dataimport.Checked, id string) dataimport.Place {
	t.Helper()
	for _, place := range base.Places {
		if place.ID == id {
			return place
		}
	}
	t.Fatalf("hcm-r1 has no place %s", id)
	return dataimport.Place{}
}

// TestDetailsListWeeklyHoursOnTheStartingWeekday covers T03.2-A and T03.2-B.
func TestDetailsListWeeklyHoursOnTheStartingWeekday(t *testing.T) {
	store := newPlacesStore(t)
	base := store.seedHcmR1()

	for _, place := range base.Places {
		got := store.facts(place.ID).WeeklyHours
		if len(got) != 7 {
			t.Fatalf("%s has %d weekday keys, want seven: %v", place.ID, len(got), got)
		}
		if want := expectedWeek(place); !reflect.DeepEqual(got, want) {
			t.Fatalf("%s weekly hours differ from the release:\n got %v\nwant %v", place.ID, got, want)
		}
	}

	p002 := store.facts("p002").WeeklyHours
	if want := []hoursPeriod{{"08:00", "11:30"}, {"13:00", "17:00"}}; !reflect.DeepEqual(p002["tue"], want) {
		t.Fatalf("p002 Tuesday = %v, want %v", p002["tue"], want)
	}
	if len(p002["mon"]) != 0 || p002["mon"] == nil {
		t.Fatalf("p002 Monday = %#v, want an empty list", p002["mon"])
	}

	p144 := store.facts("p144").WeeklyHours
	if !slices.Contains(p144["sun"], hoursPeriod{"19:00", "26:00"}) {
		t.Fatalf("p144 Sunday = %v, want 19:00-26:00 kept on Sunday", p144["sun"])
	}
	// Monday lists only what starts on Monday, never Sunday's overnight tail.
	if want := expectedWeek(placeNamed(t, base, "p144"))["mon"]; !reflect.DeepEqual(p144["mon"], want) {
		t.Fatalf("p144 Monday = %v, want %v", p144["mon"], want)
	}
}

// TestDetailsOrderPeriodsByOpeningTimeWhateverTheStorageOrder covers T03.2-C.
func TestDetailsOrderPeriodsByOpeningTimeWhateverTheStorageOrder(t *testing.T) {
	store := newPlacesStore(t)
	store.seedHcmR1()
	// Rewrite p002's periods, inserting later periods first: Monday gets a
	// period closing exactly at 24:00 and an early one (05:07 checks
	// padding), Thursday one that closes at 48:00 and two others.
	if _, err := store.conn.Exec(store.ctx, `
		DELETE FROM place_opening_periods WHERE place_id = 'p002' AND release_id = (SELECT id FROM checked_releases WHERE is_active);
		INSERT INTO place_opening_periods (release_id, place_id, weekday, opens_at_minute, closes_at_minute)
		SELECT id, 'p002', v.weekday, v.opens, v.closes FROM checked_releases,
			(VALUES (4, 1080, 1440), (1, 1080, 1440), (4, 0, 2880), (1, 307, 540), (4, 600, 700)) AS v(weekday, opens, closes)
		WHERE is_active`); err != nil {
		t.Fatal(err)
	}

	got := store.facts("p002").WeeklyHours
	if want := []hoursPeriod{{"05:07", "09:00"}, {"18:00", "24:00"}}; !reflect.DeepEqual(got["mon"], want) {
		t.Fatalf("Monday = %v, want %v", got["mon"], want)
	}
	if want := []hoursPeriod{{"00:00", "48:00"}, {"10:00", "11:40"}, {"18:00", "24:00"}}; !reflect.DeepEqual(got["thu"], want) {
		t.Fatalf("Thursday = %v, want %v", got["thu"], want)
	}
	for _, day := range []string{"tue", "wed", "fri", "sat", "sun"} {
		if got[day] == nil || len(got[day]) != 0 {
			t.Fatalf("%s = %#v, want an empty list", day, got[day])
		}
	}
}

// withChangedHours is hcm-r1 as hcm-r2 where p002 opens on Tuesday only from
// 09:00 to 10:00.
func withChangedHours(t *testing.T, base dataimport.Checked) dataimport.Checked {
	t.Helper()
	release := cloneRelease(t, base)
	release.Version = secondRelease
	release.Prices.Version, release.Holidays.Version = secondRelease, secondRelease
	for i := range release.Places {
		if release.Places[i].ID == "p002" {
			release.Places[i].Hours["tue"] = [][]string{{"09:00", "10:00"}}
		}
	}
	return release
}

// TestDetailsReadPeriodsOnlyFromTheActiveRelease covers T03.2-D.
func TestDetailsReadPeriodsOnlyFromTheActiveRelease(t *testing.T) {
	store := newPlacesStore(t)
	base := store.seedHcmR1()
	store.publishRelease(withChangedHours(t, base))
	store.activate(releaseVersion1)

	if got, want := store.facts("p002").WeeklyHours["tue"], []hoursPeriod{{"08:00", "11:30"}, {"13:00", "17:00"}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("p002 Tuesday while hcm-r2 is inactive = %v, want %v", got, want)
	}
	store.activate(secondRelease)
	if got, want := store.facts("p002").WeeklyHours["tue"], []hoursPeriod{{"09:00", "10:00"}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("p002 Tuesday once hcm-r2 is active = %v, want %v", got, want)
	}
}

// releaseImages is what the contract lists for a release place: its images
// in recorded order, each at the public media URL of its object key.
func releaseImages(place dataimport.Place) []detailsImage {
	images := []detailsImage{}
	for _, image := range place.Images {
		images = append(images, detailsImage{
			URL:    mediaBaseURL + "/" + path.Join("checked-data", "hcm-r1", "images", place.ID, path.Base(image.File)),
			Author: image.Author, License: image.License, LicenseURL: image.LicenseURL, SourcePageURL: image.Page,
		})
	}
	return images
}

// TestDetailsListApprovedImagesInRecordedOrder covers T03.3-A and the
// image facts of T03.3-C for every hcm-r1 place.
func TestDetailsListApprovedImagesInRecordedOrder(t *testing.T) {
	store := newPlacesStore(t)
	base := store.seedHcmR1()

	for _, place := range base.Places {
		got := store.facts(place.ID).Images
		if got == nil {
			t.Fatalf("%s images = null, want a list", place.ID)
		}
		if want := releaseImages(place); !reflect.DeepEqual(got, want) {
			t.Fatalf("%s images differ from the release:\n got %+v\nwant %+v", place.ID, got, want)
		}
	}
	if got := store.facts("p002").Images; len(got) != 2 {
		t.Fatalf("p002 lists %d images, want 2", len(got))
	}
}

// TestDetailsOrderImagesByNumericPosition covers T03.3-B: the images are
// stored out of order, and position 10 follows position 2.
func TestDetailsOrderImagesByNumericPosition(t *testing.T) {
	store := newPlacesStore(t)
	store.seedHcmR1()
	if _, err := store.conn.Exec(store.ctx, `
		DELETE FROM place_images WHERE place_id = 'p002' AND release_id = (SELECT id FROM checked_releases WHERE is_active);
		INSERT INTO place_images (release_id, place_id, position, object_key, source_page_url, author, license, license_url)
		SELECT id, 'p002', v.position, 'checked-data/hcm-r1/images/p002/' || v.position || '.jpg',
			'https://commons.example.test/' || v.position, 'Author ' || v.position, 'CC BY 4.0', v.license_url
		FROM checked_releases,
			(VALUES (10::smallint, 'https://creativecommons.org/licenses/by/4.0/'), (2::smallint, NULL::text), (1::smallint, 'https://creativecommons.org/licenses/by/4.0/')) AS v(position, license_url)
		WHERE is_active`); err != nil {
		t.Fatal(err)
	}

	got := store.facts("p002").Images
	var authors []string
	for _, image := range got {
		authors = append(authors, image.Author)
	}
	if want := []string{"Author 1", "Author 2", "Author 10"}; !reflect.DeepEqual(authors, want) {
		t.Fatalf("p002 image order = %v, want %v", authors, want)
	}
	if got[1].LicenseURL != nil {
		t.Fatalf("an image without a license URL lists %q, want null", *got[1].LicenseURL)
	}
	if got[2].URL != mediaBaseURL+"/checked-data/hcm-r1/images/p002/10.jpg" {
		t.Fatalf("image URL = %q", got[2].URL)
	}
}

// TestDetailsListNoImagesForAPlaceWithoutThem covers T03.3-C.
func TestDetailsListNoImagesForAPlaceWithoutThem(t *testing.T) {
	store := newPlacesStore(t)
	base := store.seedHcmR1()
	if n := len(placeNamed(t, base, "p019").Images); n != 0 {
		t.Fatalf("p019 has %d images in the release, want none", n)
	}

	response := store.getPlace("p019", "")
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(response.Body.Bytes(), &raw); err != nil || response.Code != http.StatusOK {
		t.Fatalf("status=%d (%v) body=%s", response.Code, err, response.Body.String())
	}
	if string(raw["images"]) != "[]" {
		t.Fatalf("p019 images = %s, want []", raw["images"])
	}
	if got := store.facts("p019"); got.ID != "p019" || got.Address == "" || got.District == "" {
		t.Fatalf("p019 lost its other facts: %+v", got)
	}
}

// withChangedImages is hcm-r1 as hcm-r2 where p002 has one different image.
func withChangedImages(t *testing.T, base dataimport.Checked) dataimport.Checked {
	t.Helper()
	release := cloneRelease(t, base)
	release.Version = secondRelease
	release.Prices.Version, release.Holidays.Version = secondRelease, secondRelease
	for i := range release.Places {
		if release.Places[i].ID == "p002" {
			release.Places[i].Images = release.Places[i].Images[:1]
			release.Places[i].Images[0].Author = "Second release author"
		}
	}
	return release
}

// TestDetailsImagesMatchSearchAndComeFromTheActiveRelease covers T03.3-D.
func TestDetailsImagesMatchSearchAndComeFromTheActiveRelease(t *testing.T) {
	store := newPlacesStore(t)
	base := store.seedHcmR1()

	for _, item := range store.traverse("", 50) {
		images := store.facts(item.ID).Images
		switch {
		case item.PrimaryImage == nil && len(images) != 0:
			t.Fatalf("%s lists images %+v but search has no primary image", item.ID, images)
		case item.PrimaryImage != nil && (len(images) == 0 || images[0].URL != item.PrimaryImage.URL):
			t.Fatalf("%s: details images %+v do not start with the search primary image %+v", item.ID, images, item.PrimaryImage)
		}
	}

	store.publishRelease(withChangedImages(t, base))
	store.activate(releaseVersion1)
	if got := store.facts("p002").Images; len(got) != 2 || got[0].Author == "Second release author" {
		t.Fatalf("p002 images while hcm-r2 is inactive = %+v, want the two hcm-r1 images", got)
	}
	store.activate(secondRelease)
	if got := store.facts("p002").Images; len(got) != 1 || got[0].Author != "Second release author" {
		t.Fatalf("p002 images once hcm-r2 is active = %+v, want the single hcm-r2 image", got)
	}
}
