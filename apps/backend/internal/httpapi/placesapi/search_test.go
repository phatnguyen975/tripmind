package placesapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
)

// searchStub stands in for the places operation. Like the real one, it
// rejects a query that arrives with rejected parameters.
type searchStub struct {
	page  places.SearchPage
	err   error
	calls []places.SearchQuery
}

func (s *searchStub) Search(_ context.Context, query places.SearchQuery) (places.SearchPage, error) {
	s.calls = append(s.calls, query)
	if len(query.Rejected) > 0 {
		return places.SearchPage{}, &places.InvalidQueryError{Parameters: query.Rejected}
	}
	return s.page, s.err
}

func newSearchRouter(service SearchService) http.Handler {
	router := httpapi.NewRouter("http://127.0.0.1:5173")
	RegisterRoutes(router, Services{Search: service})
	return router
}

func getPlaces(handler http.Handler, query string, authorization *string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, "/places?"+query, nil)
	if authorization != nil {
		request.Header.Set("Authorization", *authorization)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func samplePage() places.SearchPage {
	licenseURL := "https://creativecommons.org/licenses/by-sa/4.0/"
	english := "Sample Fine Arts Museum"
	next := "next-cursor"
	return places.SearchPage{
		Release: places.Release{ID: "release-1", Version: "hcm-r1"},
		Items: []places.PlaceSummary{
			{
				ID: "p900", NameVI: "Bảo tàng Mỹ thuật Mẫu", NameEN: &english, Type: places.PlaceType{Code: "museum", LabelVI: "Bảo tàng"},
				District: "Quận 1", PriceLevel: 2,
				PrimaryImage: &places.PlaceImage{
					URL: "https://media.tripmind.example/checked-data/hcm-r1/images/p900/1.jpg", Author: "Example Photographer",
					License: "CC BY-SA 4.0", LicenseURL: &licenseURL, SourcePageURL: "https://commons.wikimedia.org/wiki/File:Sample.jpg",
				},
			},
			{ID: "p109", NameVI: "Chợ", Type: places.PlaceType{Code: "market", LabelVI: "Chợ"}, District: "Quận 5", PriceLevel: 1},
		},
		NextCursor: &next,
	}
}

func TestSearchReturnsThePageInTheDocumentedShape(t *testing.T) {
	response := getPlaces(newSearchRouter(&searchStub{page: samplePage()}), "", nil)

	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-cache" ||
		!strings.HasPrefix(response.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("status=%d headers=%v body=%s", response.Code, response.Header(), response.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"release": map[string]any{"version": "hcm-r1"},
		"items": []any{
			map[string]any{
				"id": "p900", "nameVi": "Bảo tàng Mỹ thuật Mẫu", "nameEn": "Sample Fine Arts Museum",
				"type": map[string]any{"code": "museum", "labelVi": "Bảo tàng"}, "district": "Quận 1", "priceLevel": 2.0,
				"primaryImage": map[string]any{
					"url": "https://media.tripmind.example/checked-data/hcm-r1/images/p900/1.jpg", "author": "Example Photographer",
					"license": "CC BY-SA 4.0", "licenseUrl": "https://creativecommons.org/licenses/by-sa/4.0/",
					"sourcePageUrl": "https://commons.wikimedia.org/wiki/File:Sample.jpg",
				},
			},
			map[string]any{
				"id": "p109", "nameVi": "Chợ", "nameEn": nil, "type": map[string]any{"code": "market", "labelVi": "Chợ"},
				"district": "Quận 5", "priceLevel": 1.0, "primaryImage": nil,
			},
		},
		"nextCursor": "next-cursor",
	}
	if !reflect.DeepEqual(body, want) {
		t.Fatalf("body = %s\nwant %v", response.Body.String(), want)
	}
}

func TestSearchWritesAnEmptyLastPageAsEmptyListAndNullCursor(t *testing.T) {
	page := places.SearchPage{Release: places.Release{ID: "release-1", Version: "hcm-r1"}}
	response := getPlaces(newSearchRouter(&searchStub{page: page}), "", nil)

	var body map[string]json.RawMessage
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if string(body["items"]) != "[]" || string(body["nextCursor"]) != "null" {
		t.Fatalf("items = %s and nextCursor = %s, want [] and null", body["items"], body["nextCursor"])
	}
}

func TestSearchAppliesDefaultsAndPassesDocumentedValues(t *testing.T) {
	for name, tt := range map[string]struct {
		query string
		want  places.SearchQuery
	}{
		"defaults":         {"", places.SearchQuery{Lang: "vi", Limit: 20}},
		"explicit":         {"lang=en&limit=50&cursor=abc", places.SearchQuery{Lang: "en", Limit: 50, Cursor: "abc"}},
		"minimum":          {"limit=1", places.SearchQuery{Lang: "vi", Limit: 1}},
		"weekday and time": {"weekday=sun&time=23:59", places.SearchQuery{Lang: "vi", Limit: 20, Weekday: 7, Minute: intPtr(1439)}},
		"midnight":         {"weekday=mon&time=00:00", places.SearchQuery{Lang: "vi", Limit: 20, Weekday: 1, Minute: intPtr(0)}},
		"weekday only":     {"weekday=wed", places.SearchQuery{Lang: "vi", Limit: 20, Weekday: 3}},
		"time only":        {"time=10:05", places.SearchQuery{Lang: "vi", Limit: 20, Minute: intPtr(605)}},
		"keyword":          {"q=" + url.QueryEscape("  ben thanh  "), places.SearchQuery{Lang: "vi", Limit: 20, Keyword: "ben thanh"}},
		"blank keyword":    {"q=" + url.QueryEscape("   "), places.SearchQuery{Lang: "vi", Limit: 20}},
		"empty keyword":    {"q=", places.SearchQuery{Lang: "vi", Limit: 20}},
		"longest keyword": {
			"q=" + url.QueryEscape(strings.Repeat("Đ", 100)),
			places.SearchQuery{Lang: "vi", Limit: 20, Keyword: strings.Repeat("Đ", 100)},
		},
		"long keyword with spaces around": {
			"q=" + url.QueryEscape("  "+strings.Repeat("a", 100)+"  "),
			places.SearchQuery{Lang: "vi", Limit: 20, Keyword: strings.Repeat("a", 100)},
		},
		"filters": {
			"type=museum&type=cafe&district=" + url.QueryEscape("Quận 1") + "&priceLevel=2&priceLevel=1",
			places.SearchQuery{Lang: "vi", Limit: 20, Types: []string{"museum", "cafe"}, Districts: []string{"Quận 1"}, PriceLevels: []int{2, 1}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			stub := &searchStub{page: samplePage()}
			response := getPlaces(newSearchRouter(stub), tt.query, nil)
			if response.Code != http.StatusOK || len(stub.calls) != 1 || !reflect.DeepEqual(stub.calls[0], tt.want) {
				t.Fatalf("status=%d calls=%+v, want one call with %+v", response.Code, stub.calls, tt.want)
			}
		})
	}
}

type rejection struct{ Name, Code string }

func problemParameters(t *testing.T, response *httptest.ResponseRecorder) []rejection {
	t.Helper()
	if response.Code != http.StatusBadRequest || response.Header().Get("Cache-Control") != "no-store" ||
		response.Header().Get("Content-Type") != "application/problem+json" {
		t.Fatalf("status=%d headers=%v body=%s", response.Code, response.Header(), response.Body.String())
	}
	var problem struct {
		Type, Title, Detail string
		Status              int
		InvalidParameters   []struct{ Name, Code, Message string }
	}
	if err := json.Unmarshal(response.Body.Bytes(), &problem); err != nil {
		t.Fatal(err)
	}
	if problem.Type != "urn:tripmind:problem:invalid-place-query" || problem.Title != "Search filters could not be accepted" ||
		problem.Status != 400 || problem.Detail != "Correct the listed filters and try again." {
		t.Fatalf("problem = %+v", problem)
	}
	var got []rejection
	for _, parameter := range problem.InvalidParameters {
		if parameter.Message == "" {
			t.Fatalf("parameter %s has no message", parameter.Name)
		}
		got = append(got, rejection{parameter.Name, parameter.Code})
	}
	return got
}

func TestSearchRejectsEveryInvalidParameterAtOnce(t *testing.T) {
	for name, tt := range map[string]struct {
		query string
		want  []rejection
	}{
		"unknown parameter":      {"colour=red", []rejection{{"colour", "unknownParameter"}}},
		"limit zero":             {"limit=0", []rejection{{"limit", "outOfRange"}}},
		"limit above maximum":    {"limit=51", []rejection{{"limit", "outOfRange"}}},
		"limit not a number":     {"limit=ten", []rejection{{"limit", "invalidFormat"}}},
		"limit decimal":          {"limit=2.5", []rejection{{"limit", "invalidFormat"}}},
		"language":               {"lang=fr", []rejection{{"lang", "unknownValue"}}},
		"empty language":         {"lang=", []rejection{{"lang", "unknownValue"}}},
		"cursor too long":        {"cursor=" + strings.Repeat("a", 513), []rejection{{"cursor", "tooLong"}}},
		"empty cursor":           {"cursor=", []rejection{{"cursor", "invalidFormat"}}},
		"repeated limit":         {"limit=1&limit=2", []rejection{{"limit", "repeated"}}},
		"repeated language":      {"lang=vi&lang=en", []rejection{{"lang", "repeated"}}},
		"sort is not documented": {"sort=name", []rejection{{"sort", "unknownParameter"}}},
		"q too long":             {"q=" + strings.Repeat("a", 101), []rejection{{"q", "tooLong"}}},
		"q too long in letters":  {"q=" + url.QueryEscape(strings.Repeat("Đ", 101)), []rejection{{"q", "tooLong"}}},
		"repeated q":             {"q=a&q=b", []rejection{{"q", "repeated"}}},
		"weekday name":           {"weekday=funday", []rejection{{"weekday", "unknownValue"}}},
		"weekday case":           {"weekday=Mon", []rejection{{"weekday", "unknownValue"}}},
		"weekday number":         {"weekday=1", []rejection{{"weekday", "unknownValue"}}},
		"empty weekday":          {"weekday=", []rejection{{"weekday", "unknownValue"}}},
		"repeated weekday":       {"weekday=mon&weekday=tue", []rejection{{"weekday", "repeated"}}},
		"time past the day":      {"time=24:30", []rejection{{"time", "invalidFormat"}}},
		"time at midnight end":   {"time=24:00", []rejection{{"time", "invalidFormat"}}},
		"time minutes":           {"time=09:60", []rejection{{"time", "invalidFormat"}}},
		"time without padding":   {"time=9:00", []rejection{{"time", "invalidFormat"}}},
		"time with seconds":      {"time=10:00:00", []rejection{{"time", "invalidFormat"}}},
		"time separator":         {"time=10-00", []rejection{{"time", "invalidFormat"}}},
		"empty time":             {"time=", []rejection{{"time", "invalidFormat"}}},
		"repeated time":          {"time=10:00&time=11:00", []rejection{{"time", "repeated"}}},
		"weekday and time both":  {"weekday=x&time=y", []rejection{{"time", "invalidFormat"}, {"weekday", "unknownValue"}}},
		"price level zero":       {"priceLevel=0", []rejection{{"priceLevel", "outOfRange"}}},
		"price level five":       {"priceLevel=5", []rejection{{"priceLevel", "outOfRange"}}},
		"price level text":       {"priceLevel=cheap", []rejection{{"priceLevel", "invalidFormat"}}},
		"repeated price level":   {"priceLevel=1&priceLevel=1", []rejection{{"priceLevel", "repeated"}}},
		"repeated type":          {"type=museum&type=museum", []rejection{{"type", "repeated"}}},
		"repeated district":      {"district=A&district=A", []rejection{{"district", "repeated"}}},
		"empty type":             {"type=", []rejection{{"type", "invalidFormat"}}},
		"empty district":         {"district=", []rejection{{"district", "invalidFormat"}}},
		"every filter at once": {"type=&district=&priceLevel=9", []rejection{
			{"district", "invalidFormat"}, {"priceLevel", "outOfRange"}, {"type", "invalidFormat"},
		}},
		"several at once": {"zzz=1&limit=99&lang=de&aaa=2", []rejection{
			{"aaa", "unknownParameter"}, {"lang", "unknownValue"}, {"limit", "outOfRange"}, {"zzz", "unknownParameter"},
		}},
	} {
		t.Run(name, func(t *testing.T) {
			response := getPlaces(newSearchRouter(&searchStub{page: samplePage()}), tt.query, nil)
			if got := problemParameters(t, response); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("rejected = %v, want %v", got, tt.want)
			}
			if strings.Contains(response.Body.String(), `"items"`) {
				t.Fatalf("a rejected query returned items: %s", response.Body.String())
			}
		})
	}
}

func TestSearchAcceptsTheBoundaryValues(t *testing.T) {
	for _, query := range []string{"limit=1", "limit=50", "lang=vi", "lang=en", "cursor=" + strings.Repeat("a", 512)} {
		if response := getPlaces(newSearchRouter(&searchStub{page: samplePage()}), query, nil); response.Code != http.StatusOK {
			t.Fatalf("%s: status=%d body=%s", query, response.Code, response.Body.String())
		}
	}
}

func TestSearchMapsOperationErrorsToDocumentedProblems(t *testing.T) {
	staleParameters := []places.InvalidParameter{{Name: "cursor", Code: places.CodeCursorMismatch, Message: "x"}}
	for name, tt := range map[string]struct {
		err    error
		status int
		kind   string
	}{
		"stale cursor":  {places.ErrStaleCursor, 400, "urn:tripmind:problem:stale-place-cursor"},
		"unavailable":   {places.ErrUnavailable, 503, "urn:tripmind:problem:places-unavailable"},
		"cursor reject": {&places.InvalidQueryError{Parameters: staleParameters}, 400, "urn:tripmind:problem:invalid-place-query"},
		"storage":       {errors.New("pq: password=hunter2"), 500, "urn:tripmind:problem:internal-error"},
	} {
		t.Run(name, func(t *testing.T) {
			response := getPlaces(newSearchRouter(&searchStub{err: tt.err}), "", nil)
			if response.Code != tt.status || response.Header().Get("Cache-Control") != "no-store" ||
				response.Header().Get("Content-Type") != "application/problem+json" ||
				!strings.Contains(response.Body.String(), tt.kind) || strings.Contains(response.Body.String(), "hunter2") {
				t.Fatalf("status=%d headers=%v body=%s", response.Code, response.Header(), response.Body.String())
			}
		})
	}
}

func TestSearchStaleCursorProblemTellsTheTravelerToSearchAgain(t *testing.T) {
	response := getPlaces(newSearchRouter(&searchStub{err: places.ErrStaleCursor}), "cursor=x", nil)
	var problem map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &problem); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"type": "urn:tripmind:problem:stale-place-cursor", "title": "These results are no longer available",
		"status": 400.0, "detail": "Search again to see the current places.",
	}
	if !reflect.DeepEqual(problem, want) {
		t.Fatalf("problem = %v, want %v", problem, want)
	}
}

func TestSearchIgnoresCredentials(t *testing.T) {
	credentials := []*string{nil, ptr(""), ptr("Bearer"), ptr("Basic dXNlcjpwYXNz"), ptr("Bearer not-a-token"),
		ptr("Bearer eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiJ4In0.invalid-signature")}
	for name, service := range map[string]*searchStub{"success": {page: samplePage()}, "unavailable": {err: places.ErrUnavailable}} {
		t.Run(name, func(t *testing.T) {
			handler := newSearchRouter(service)
			reference := getPlaces(handler, "limit=5", nil)
			for _, header := range credentials {
				got := getPlaces(handler, "limit=5", header)
				if got.Code != reference.Code || got.Body.String() != reference.Body.String() ||
					got.Header().Get("Cache-Control") != reference.Header().Get("Cache-Control") {
					t.Fatalf("authorization %v changed the response: status=%d body=%s", header, got.Code, got.Body.String())
				}
			}
		})
	}
}

func TestSearchPassesTheCursorThroughUnchanged(t *testing.T) {
	stub := &searchStub{page: samplePage()}
	getPlaces(newSearchRouter(stub), "cursor="+url.QueryEscape("a-b_c"), nil)
	if len(stub.calls) != 1 || stub.calls[0].Cursor != "a-b_c" {
		t.Fatalf("cursor = %+v, want it passed through unchanged", stub.calls)
	}
}

func intPtr(value int) *int { return &value }
