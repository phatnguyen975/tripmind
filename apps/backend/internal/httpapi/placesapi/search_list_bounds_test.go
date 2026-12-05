package placesapi

import (
	"context"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
)

// T02.10-A: the contract's maxItems (type 50, district 50, priceLevel 4) are
// enforced at the boundary.
func TestSearchRejectsFilterListsAboveTheirDocumentedBounds(t *testing.T) {
	for name, tt := range map[string]struct {
		query string
		want  []rejection
	}{
		"51 distinct types":            {repeatedPairs("type", 51), []rejection{{"type", "outOfRange"}}},
		"51 distinct districts":        {repeatedPairs("district", 51), []rejection{{"district", "outOfRange"}}},
		"51 identical types":           {strings.TrimSuffix(strings.Repeat("type=a&", 51), "&"), []rejection{{"type", "outOfRange"}}},
		"51 identical districts":       {strings.TrimSuffix(strings.Repeat("district=a&", 51), "&"), []rejection{{"district", "outOfRange"}}},
		"five price levels":            {"priceLevel=1&priceLevel=2&priceLevel=3&priceLevel=4&priceLevel=5", []rejection{{"priceLevel", "outOfRange"}}},
		"five identical price levels":  {strings.TrimSuffix(strings.Repeat("priceLevel=1&", 5), "&"), []rejection{{"priceLevel", "outOfRange"}}},
		"every list above its bound":   {repeatedPairs("type", 51) + "&" + repeatedPairs("district", 51) + "&priceLevel=1&priceLevel=2&priceLevel=3&priceLevel=4&priceLevel=1", []rejection{{"district", "outOfRange"}, {"priceLevel", "outOfRange"}, {"type", "outOfRange"}}},
		"a list above its bound only":  {repeatedPairs("type", 51) + "&lang=fr", []rejection{{"lang", "unknownValue"}, {"type", "outOfRange"}}},
		"a blank value in a long list": {repeatedPairs("type", 51) + "&type=", []rejection{{"type", "outOfRange"}}},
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

// T02.10-A and T02.10-C: lists exactly at their bounds are read as before.
func TestSearchReadsFilterListsAtTheirBounds(t *testing.T) {
	for name, tt := range map[string]struct {
		query string
		check func(places.SearchQuery) bool
	}{
		"50 types":          {repeatedPairs("type", 50), func(q places.SearchQuery) bool { return len(q.Types) == 50 }},
		"50 districts":      {repeatedPairs("district", 50), func(q places.SearchQuery) bool { return len(q.Districts) == 50 }},
		"four price levels": {"priceLevel=4&priceLevel=3&priceLevel=2&priceLevel=1", func(q places.SearchQuery) bool { return reflect.DeepEqual(q.PriceLevels, []int{4, 3, 2, 1}) }},
	} {
		t.Run(name, func(t *testing.T) {
			stub := &searchStub{page: samplePage()}
			response := getPlaces(newSearchRouter(stub), tt.query, nil)
			if response.Code != http.StatusOK || len(stub.calls) != 1 || !tt.check(stub.calls[0]) {
				t.Fatalf("status=%d calls=%d body=%.200s", response.Code, len(stub.calls), response.Body.String())
			}
		})
	}
}

// T02.10-B: an over-long list is not scanned for duplicates and its values are
// not accumulated, so a request cannot make the parser do quadratic work.
func TestSearchDoesNotKeepOrScanAnOverlongList(t *testing.T) {
	query := readSearchQuery(repeatedPairs("type", 51))
	if query.Types != nil || len(query.Rejected) != 1 || query.Rejected[0].Name != "type" || query.Rejected[0].Code != places.CodeOutOfRange {
		t.Fatalf("types = %v, rejected = %+v, want no kept values and type outOfRange", query.Types, query.Rejected)
	}
	// Identical values would be `repeated` if the duplicate scan ran first.
	query = readSearchQuery(strings.TrimSuffix(strings.Repeat("district=a&", 60), "&"))
	if len(query.Rejected) != 1 || query.Rejected[0].Code != places.CodeOutOfRange {
		t.Fatalf("rejected = %+v, want the bound checked before the duplicate scan", query.Rejected)
	}
}

// countingStore records which reads one search makes.
type countingStore struct{ releases, filterValues, searches int }

func (s *countingStore) ActiveRelease(context.Context) (places.Release, error) {
	s.releases++
	return places.Release{ID: "11111111-1111-4111-8111-111111111111", Version: "hcm-r1"}, nil
}

func (s *countingStore) FilterValues(context.Context, string) ([]places.PlaceType, []string, error) {
	s.filterValues++
	return []places.PlaceType{{Code: "museum", LabelVI: "Bảo tàng"}}, []string{"Quận 1"}, nil
}

func (s *countingStore) SearchPlaces(context.Context, places.SearchParams) ([]places.PlaceRecord, error) {
	s.searches++
	return nil, nil
}

// T02.10-B: a rejected over-long list does not read the release's filter
// values, and a list within bounds still does.
func TestSearchReadsNoFilterValuesForAnOverlongList(t *testing.T) {
	for name, tt := range map[string]struct {
		query                          string
		status, filterValues, searches int
	}{
		"51 types":            {repeatedPairs("type", 51), http.StatusBadRequest, 0, 0},
		"51 districts":        {repeatedPairs("district", 51), http.StatusBadRequest, 0, 0},
		"one valid type":      {"type=museum", http.StatusOK, 1, 1},
		"50 unknown types":    {repeatedPairs("type", 50), http.StatusBadRequest, 1, 0},
		"no type or district": {"priceLevel=1", http.StatusOK, 0, 1},
	} {
		t.Run(name, func(t *testing.T) {
			store := &countingStore{}
			handler := newSearchRouter(places.Searcher{Store: store})
			response := getPlaces(handler, tt.query, nil)
			if response.Code != tt.status || store.filterValues != tt.filterValues || store.searches != tt.searches {
				t.Fatalf("status=%d filterValues=%d searches=%d, want %d, %d, %d (body %.200s)",
					response.Code, store.filterValues, store.searches, tt.status, tt.filterValues, tt.searches, response.Body.String())
			}
		})
	}
}
