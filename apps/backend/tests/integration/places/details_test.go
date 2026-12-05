//go:build integration

package placesintegration

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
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
	OpeningHoursNote    *string `json:"openingHoursNote"`
	ListedVisitPriceVnd int64   `json:"listedVisitPriceVnd"`
	PriceLevel          int     `json:"priceLevel"`
	Sources             []struct {
		URL    string   `json:"url"`
		Covers []string `json:"covers"`
	} `json:"sources"`
	CheckedOn string `json:"checkedOn"`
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
