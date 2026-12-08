package placesapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
)

// detailsStub stands in for the places operation and records the identifiers
// it is asked for.
type detailsStub struct {
	details places.PlaceDetails
	err     error
	reads   []string
}

func (s *detailsStub) Read(_ context.Context, placeID string) (places.PlaceDetails, error) {
	s.reads = append(s.reads, placeID)
	return s.details, s.err
}

func newDetailsRouter(service DetailsService) http.Handler {
	router := httpapi.NewRouter("http://127.0.0.1:5173")
	RegisterRoutes(router, Services{Details: service})
	return router
}

func getPlace(handler http.Handler, target string, authorization *string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, target, nil)
	if authorization != nil {
		request.Header.Set("Authorization", *authorization)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func sampleDetails() places.PlaceDetails {
	english, note := "Sample Fine Arts Museum", "Quầy vé đóng lúc 16:30."
	licenseURL := "https://creativecommons.org/licenses/by-sa/4.0/"
	return places.PlaceDetails{
		Release: places.Release{ID: "release-1", Version: "hcm-r1"},
		ID:      "p900", NameVI: "Bảo tàng Mỹ thuật Mẫu", NameEN: &english,
		Type: places.PlaceType{Code: "museum", LabelVI: "Bảo tàng"}, District: "Quận 1",
		Address: "1 Đường Mẫu, phường Bến Thành, Quận 1, TP.HCM", Description: "Bảo tàng mỹ thuật mẫu dùng cho ví dụ hợp đồng.",
		Location: places.Location{Latitude: 10.77, Longitude: 106.7, Precision: "poi"},
		WeeklyHours: [7][]places.Period{
			1: {{OpensAt: 8*60 + 5, ClosesAt: 11*60 + 30}, {OpensAt: 13 * 60, ClosesAt: 24 * 60}},
			6: {{OpensAt: 19 * 60, ClosesAt: 26 * 60}, {OpensAt: 0, ClosesAt: 48 * 60}},
		},
		Images: []places.PlaceImage{
			{URL: "https://media.tripmind.example/checked-data/hcm-r1/images/p900/1.jpg", Author: "Example Photographer", License: "CC BY-SA 4.0",
				LicenseURL: &licenseURL, SourcePageURL: "https://commons.wikimedia.org/wiki/File:Sample.jpg"},
			{URL: "https://media.tripmind.example/checked-data/hcm-r1/images/p900/2.jpg", Author: "Other", License: "Public domain",
				SourcePageURL: "https://commons.wikimedia.org/wiki/File:Other.jpg"},
		},
		PricedOptions: []places.PricedOption{
			{ID: "m901", Name: "Vé tham quan người lớn", Kind: "ticket", PriceVND: 60000, VisitChargeRelation: places.CoversVisit},
			{ID: "m902", Name: "Nước suối", Kind: "drink", PriceVND: 15000, VisitChargeRelation: places.AddOn},
			{ID: "m903", Name: "Phí chụp ảnh chuyên nghiệp", Kind: "service", PriceVND: 100000, VisitChargeRelation: places.Unresolved},
		},
		OpeningHoursNote: &note, ListedVisitPriceVND: 60000, PriceLevel: 2, TypicalDurationMin: 90,
		Sources:   []places.Source{{URL: "https://example.org/sample-fine-arts-museum", Covers: []string{"address", "hours", "menu"}}},
		CheckedOn: "2026-11-24",
	}
}

func TestDetailsReturnsTheCheckedFactsInTheDocumentedShape(t *testing.T) {
	stub := &detailsStub{details: sampleDetails()}

	response := getPlace(newDetailsRouter(stub), "/places/p900", nil)

	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-cache" ||
		!strings.HasPrefix(response.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("status=%d headers=%v body=%s", response.Code, response.Header(), response.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"release": map[string]any{"version": "hcm-r1"}, "id": "p900",
		"nameVi": "Bảo tàng Mỹ thuật Mẫu", "nameEn": "Sample Fine Arts Museum",
		"type": map[string]any{"code": "museum", "labelVi": "Bảo tàng"}, "district": "Quận 1",
		"address": "1 Đường Mẫu, phường Bến Thành, Quận 1, TP.HCM", "description": "Bảo tàng mỹ thuật mẫu dùng cho ví dụ hợp đồng.",
		"location": map[string]any{"latitude": 10.77, "longitude": 106.7, "precision": "poi"},
		"weeklyHours": map[string]any{
			"mon": []any{},
			"tue": []any{map[string]any{"opens": "08:05", "closes": "11:30"}, map[string]any{"opens": "13:00", "closes": "24:00"}},
			"wed": []any{}, "thu": []any{}, "fri": []any{}, "sat": []any{},
			"sun": []any{map[string]any{"opens": "19:00", "closes": "26:00"}, map[string]any{"opens": "00:00", "closes": "48:00"}},
		},
		"images": []any{
			map[string]any{
				"url": "https://media.tripmind.example/checked-data/hcm-r1/images/p900/1.jpg", "author": "Example Photographer", "license": "CC BY-SA 4.0",
				"licenseUrl": "https://creativecommons.org/licenses/by-sa/4.0/", "sourcePageUrl": "https://commons.wikimedia.org/wiki/File:Sample.jpg",
			},
			map[string]any{
				"url": "https://media.tripmind.example/checked-data/hcm-r1/images/p900/2.jpg", "author": "Other", "license": "Public domain",
				"licenseUrl": nil, "sourcePageUrl": "https://commons.wikimedia.org/wiki/File:Other.jpg",
			},
		},
		"pricedOptions": []any{
			map[string]any{"id": "m901", "name": "Vé tham quan người lớn", "kind": "ticket", "priceVnd": 60000.0, "visitChargeRelation": "coversVisit"},
			map[string]any{"id": "m902", "name": "Nước suối", "kind": "drink", "priceVnd": 15000.0, "visitChargeRelation": "addOn"},
			map[string]any{"id": "m903", "name": "Phí chụp ảnh chuyên nghiệp", "kind": "service", "priceVnd": 100000.0, "visitChargeRelation": "unresolved"},
		},
		"openingHoursNote": "Quầy vé đóng lúc 16:30.", "listedVisitPriceVnd": 60000.0, "priceLevel": 2.0, "typicalDurationMin": 90.0,
		"sources":   []any{map[string]any{"url": "https://example.org/sample-fine-arts-museum", "covers": []any{"address", "hours", "menu"}}},
		"checkedOn": "2026-11-24",
	}
	if !reflect.DeepEqual(body, want) {
		t.Fatalf("body = %s\nwant %v", response.Body.String(), want)
	}
	if !reflect.DeepEqual(stub.reads, []string{"p900"}) {
		t.Fatalf("reads = %v, want p900", stub.reads)
	}
}

func TestDetailsWritesAbsentOptionalFactsAsNull(t *testing.T) {
	details := sampleDetails()
	details.NameEN, details.OpeningHoursNote = nil, nil

	response := getPlace(newDetailsRouter(&detailsStub{details: details}), "/places/p900", nil)

	var body map[string]json.RawMessage
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if string(body["nameEn"]) != "null" || string(body["openingHoursNote"]) != "null" {
		t.Fatalf("nameEn = %s and openingHoursNote = %s, want null for both", body["nameEn"], body["openingHoursNote"])
	}
}

func TestDetailsMarksAStreetLocationAsStreet(t *testing.T) {
	details := sampleDetails()
	details.Location.Precision = "street"

	response := getPlace(newDetailsRouter(&detailsStub{details: details}), "/places/p054", nil)

	var body struct{ Location struct{ Precision string } }
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || body.Location.Precision != "street" {
		t.Fatalf("precision = %q (%v), want street; body=%s", body.Location.Precision, err, response.Body.String())
	}
}

func assertProblem(t *testing.T, response *httptest.ResponseRecorder, status int, kind string) {
	t.Helper()
	var problem struct {
		Type   string
		Title  string
		Status int
		Detail string
	}
	if err := json.Unmarshal(response.Body.Bytes(), &problem); err != nil || response.Code != status ||
		problem.Type != "urn:tripmind:problem:"+kind || problem.Status != status || problem.Title == "" || problem.Detail == "" ||
		!strings.HasPrefix(response.Header().Get("Content-Type"), "application/problem+json") ||
		response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("status=%d headers=%v body=%s; want %d %s", response.Code, response.Header(), response.Body.String(), status, kind)
	}
}

func TestDetailsMapsAnUnknownPlaceToNotFound(t *testing.T) {
	response := getPlace(newDetailsRouter(&detailsStub{err: places.ErrPlaceNotFound}), "/places/p999", nil)

	assertProblem(t, response, http.StatusNotFound, "place-not-found")
	if strings.Contains(response.Body.String(), "p999") {
		t.Fatalf("the problem echoes the requested identifier: %s", response.Body.String())
	}
}

func TestDetailsMapsNoActiveReleaseToUnavailable(t *testing.T) {
	response := getPlace(newDetailsRouter(&detailsStub{err: places.ErrUnavailable}), "/places/p002", nil)

	assertProblem(t, response, http.StatusServiceUnavailable, "places-unavailable")
}

func TestDetailsHidesAnUnexpectedFailure(t *testing.T) {
	response := getPlace(newDetailsRouter(&detailsStub{err: errors.New("pq: connection refused at 10.0.0.5")}), "/places/p002", nil)

	assertProblem(t, response, http.StatusInternalServerError, "internal-error")
	if strings.Contains(response.Body.String(), "10.0.0.5") {
		t.Fatalf("the problem exposes the internal failure: %s", response.Body.String())
	}
}

// The identifier reaches the operation exactly as the path decodes it, so
// the operation alone decides that it names no place.
func TestDetailsPassesTheDecodedIdentifierToTheOperation(t *testing.T) {
	for target, want := range map[string]string{
		"/places/p002":                       "p002",
		"/places/%00":                        "\x00",
		"/places/a%00b":                      "a\x00b",
		"/places/%FF":                        "\xff",
		"/places/%20%20%20":                  "   ",
		"/places/Qu%E1%BA%ADn%201":           "Quận 1",
		"/places/" + strings.Repeat("a", 65): strings.Repeat("a", 65),
	} {
		stub := &detailsStub{err: places.ErrPlaceNotFound}

		response := getPlace(newDetailsRouter(stub), target, nil)

		assertProblem(t, response, http.StatusNotFound, "place-not-found")
		if !reflect.DeepEqual(stub.reads, []string{want}) {
			t.Fatalf("GET %s read %q, want %q", target, stub.reads, want)
		}
	}
}

// A percent-encoded slash belongs to the identifier. It reaches the operation
// and is answered like any other identifier, never by the router with a
// plain-text 404 or a redirect (T03.6-A and T03.6-B).
func TestDetailsTreatsAnEncodedSlashAsPartOfTheIdentifier(t *testing.T) {
	cases := map[string]string{
		"/places/a%2Fb":   "a/b",
		"/places/p002%2F": "p002/",
		"/places/%2F":     "/",
		"/places/a%2fb":   "a/b",
	}
	for name, outcome := range map[string]struct {
		err    error
		status int
		kind   string
	}{
		"release active":    {places.ErrPlaceNotFound, http.StatusNotFound, "place-not-found"},
		"no active release": {places.ErrUnavailable, http.StatusServiceUnavailable, "places-unavailable"},
	} {
		for target, want := range cases {
			t.Run(name+" "+target, func(t *testing.T) {
				stub := &detailsStub{err: outcome.err}

				response := getPlace(newDetailsRouter(stub), target, nil)

				assertProblem(t, response, outcome.status, outcome.kind)
				if !reflect.DeepEqual(stub.reads, []string{want}) {
					t.Fatalf("GET %s read %q, want %q", target, stub.reads, want)
				}
			})
		}
	}
}

// A path with a real second segment still names no details route.
func TestDetailsDoesNotAcceptASecondPathSegment(t *testing.T) {
	stub := &detailsStub{err: places.ErrPlaceNotFound}

	response := getPlace(newDetailsRouter(stub), "/places/a/b", nil)

	if response.Code != http.StatusNotFound || len(stub.reads) != 0 {
		t.Fatalf("GET /places/a/b = %d with reads %q, want a router 404 that reads nothing", response.Code, stub.reads)
	}
}

func TestDetailsIgnoresTheAuthorizationHeader(t *testing.T) {
	router := newDetailsRouter(&detailsStub{details: sampleDetails()})
	anonymous := getPlace(router, "/places/p900", nil)

	for _, credential := range []string{"Bearer valid", "Bearer expired.token.value", "Bearer ", "Basic Zm9vOmJhcg==", "garbage"} {
		response := getPlace(router, "/places/p900", &credential)
		if response.Code != http.StatusOK || response.Body.String() != anonymous.Body.String() {
			t.Fatalf("Authorization %q changed the result: status=%d body=%s", credential, response.Code, response.Body.String())
		}
	}
}

func TestDetailsDoesNotShadowSearch(t *testing.T) {
	router := httpapi.NewRouter("http://127.0.0.1:5173")
	RegisterRoutes(router, Services{
		Search:  &searchStub{page: places.SearchPage{Release: places.Release{ID: "r", Version: "hcm-r1"}}},
		Details: &detailsStub{details: sampleDetails()},
	})

	response := getPlaces(router, "", nil)

	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"items"`) {
		t.Fatalf("GET /places = %d %s, want the search page", response.Code, response.Body.String())
	}
}

// Every weekday is present, and a place with no periods is closed all week:
// each day is an empty list, never null or absent.
func TestDetailsWritesEveryWeekdayEvenWhenThePlaceNeverOpens(t *testing.T) {
	details := sampleDetails()
	details.WeeklyHours = [7][]places.Period{}

	response := getPlace(newDetailsRouter(&detailsStub{details: details}), "/places/p900", nil)

	var body struct {
		WeeklyHours map[string]json.RawMessage `json:"weeklyHours"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.WeeklyHours) != 7 {
		t.Fatalf("weeklyHours = %v, want seven weekdays", body.WeeklyHours)
	}
	for _, day := range []string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"} {
		if string(body.WeeklyHours[day]) != "[]" {
			t.Fatalf("%s = %s, want []", day, body.WeeklyHours[day])
		}
	}
}

// A place without approved images lists none; the field is an empty list,
// never null or absent, and the other facts remain.
func TestDetailsWritesNoImagesAsAnEmptyList(t *testing.T) {
	details := sampleDetails()
	details.Images = nil

	response := getPlace(newDetailsRouter(&detailsStub{details: details}), "/places/p019", nil)

	var body map[string]json.RawMessage
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if string(body["images"]) != "[]" || string(body["id"]) != `"p900"` {
		t.Fatalf("images = %s and id = %s, want [] and the place facts", body["images"], body["id"])
	}
}

// A place without priced options lists none; the field is an empty list,
// never null or absent.
func TestDetailsWritesNoOptionsAsAnEmptyList(t *testing.T) {
	details := sampleDetails()
	details.PricedOptions = nil

	response := getPlace(newDetailsRouter(&detailsStub{details: details}), "/places/p902", nil)

	var body map[string]json.RawMessage
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if string(body["pricedOptions"]) != "[]" {
		t.Fatalf("pricedOptions = %s, want []", body["pricedOptions"])
	}
}
