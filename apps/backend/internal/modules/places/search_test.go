package places

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

type searchStoreStub struct {
	*filterStoreStub
	records []PlaceRecord
	err     error
	calls   []SearchParams
}

func (s *searchStoreStub) SearchPlaces(_ context.Context, params SearchParams) ([]PlaceRecord, error) {
	s.calls = append(s.calls, params)
	if s.err != nil {
		return nil, s.err
	}
	from := min(params.Offset, len(s.records))
	return s.records[from:min(from+params.Limit, len(s.records))], nil
}

type mediaStub struct{}

func (mediaStub) ImageURL(key string) string { return "https://media.example.test/" + key }

const activeReleaseID = "11111111-1111-4111-8111-111111111111"

func newSearcher(records int) (Searcher, *searchStoreStub) {
	store := &searchStoreStub{filterStoreStub: &filterStoreStub{release: Release{ID: activeReleaseID, Version: "hcm-r1"}}}
	for i := range records {
		store.records = append(store.records, PlaceRecord{ID: fmt.Sprintf("p%03d", i+1), NameVI: "Nơi", TypeCode: "museum", TypeLabelVI: "Bảo tàng", District: "Quận 1", PriceLevel: 2})
	}
	return Searcher{Store: store, Media: mediaStub{}}, store
}

func browse(limit int) SearchQuery { return SearchQuery{Lang: LangVI, Limit: limit, Minute: nil} }

func TestSearchPagesThroughOneRelease(t *testing.T) {
	searcher, store := newSearcher(5)

	first, err := searcher.Search(t.Context(), browse(2))
	if err != nil {
		t.Fatal(err)
	}
	if first.Release.Version != "hcm-r1" || len(first.Items) != 2 || first.NextCursor == nil {
		t.Fatalf("first page = %+v, want two items of hcm-r1 and a cursor", first)
	}
	var ids []string
	cursor := first.NextCursor
	for ids = append(ids, itemIDs(first)...); cursor != nil; {
		query := browse(2)
		query.Cursor = *cursor
		page, err := searcher.Search(t.Context(), query)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, itemIDs(page)...)
		cursor = page.NextCursor
	}
	if !slices.Equal(ids, []string{"p001", "p002", "p003", "p004", "p005"}) {
		t.Fatalf("traversal = %v, want every place once in order", ids)
	}
	if store.releaseCalls != 3 {
		t.Fatalf("release resolved %d times for 3 requests, want once each", store.releaseCalls)
	}
	last := store.calls[len(store.calls)-1]
	if last.ReleaseID != activeReleaseID || last.Offset != 4 || last.Limit != 3 || last.Minute != -1 {
		t.Fatalf("last read = %+v, want release scope, offset 4 and limit+1", last)
	}
}

func TestSearchEndsWithoutCursorWhenNothingFollows(t *testing.T) {
	searcher, _ := newSearcher(2)
	page, err := searcher.Search(t.Context(), browse(2))
	if err != nil || len(page.Items) != 2 || page.NextCursor != nil {
		t.Fatalf("page = %+v, %v; want two items and no cursor", page, err)
	}
	searcher, _ = newSearcher(0)
	page, err = searcher.Search(t.Context(), browse(20))
	if err != nil || page.Items == nil || len(page.Items) != 0 || page.NextCursor != nil {
		t.Fatalf("empty release page = %+v, %v; want an empty, non-nil list", page, err)
	}
}

func TestSearchSummarizesPlaces(t *testing.T) {
	searcher, store := newSearcher(2)
	licenseURL := "https://creativecommons.org/licenses/by-sa/4.0/"
	english := "Museum"
	store.records[0].NameEN = &english
	store.records[0].Image = &ImageRecord{ObjectKey: "checked-data/hcm-r1/images/p001/1.jpg", Author: "Ann", License: "CC BY-SA 4.0", LicenseURL: &licenseURL, SourcePageURL: "https://commons.wikimedia.org/wiki/File:A.jpg"}

	page, err := searcher.Search(t.Context(), browse(20))
	if err != nil {
		t.Fatal(err)
	}
	want := PlaceSummary{
		ID: "p001", NameVI: "Nơi", NameEN: &english, Type: PlaceType{Code: "museum", LabelVI: "Bảo tàng"}, District: "Quận 1", PriceLevel: 2,
		PrimaryImage: &PlaceImage{URL: "https://media.example.test/checked-data/hcm-r1/images/p001/1.jpg", Author: "Ann", License: "CC BY-SA 4.0", LicenseURL: &licenseURL, SourcePageURL: "https://commons.wikimedia.org/wiki/File:A.jpg"},
	}
	if !reflect.DeepEqual(page.Items[0], want) {
		t.Fatalf("item = %+v, want %+v", page.Items[0], want)
	}
	if page.Items[1].NameEN != nil || page.Items[1].PrimaryImage != nil {
		t.Fatalf("a place without an English name or image must report nil, got %+v", page.Items[1])
	}
}

func TestSearchReportsUnavailablePlacesBeforeReadingAnything(t *testing.T) {
	searcher, store := newSearcher(3)
	store.releaseErr = ErrUnavailable
	query := browse(20)
	query.Cursor = encodeCursor(cursorToken{Release: activeReleaseID, Query: fingerprint(query), Offset: 20})
	for name, query := range map[string]SearchQuery{"first page": browse(20), "continuation": query} {
		_, err := searcher.Search(t.Context(), query)
		if !errors.Is(err, ErrUnavailable) {
			t.Fatalf("%s: error = %v, want ErrUnavailable", name, err)
		}
	}
	if len(store.calls) != 0 {
		t.Fatalf("places were read %d times without an active release", len(store.calls))
	}
}

func TestSearchKeepsStorageFailuresDistinct(t *testing.T) {
	searcher, store := newSearcher(1)
	failure := errors.New("connection reset")
	store.err = failure
	if _, err := searcher.Search(t.Context(), browse(20)); !errors.Is(err, failure) || errors.Is(err, ErrUnavailable) {
		t.Fatalf("error = %v, want the storage failure", err)
	}
}

func TestSearchRejectsAMalformedCursorWithEveryOtherRejectedParameter(t *testing.T) {
	searcher, store := newSearcher(3)
	query := browse(20)
	query.Cursor = "not-a-cursor"
	query.Rejected = []InvalidParameter{invalid("limit", CodeOutOfRange, "Choose a page size from 1 to 50.")}

	_, err := searcher.Search(t.Context(), query)
	var rejected *InvalidQueryError
	if !errors.As(err, &rejected) {
		t.Fatalf("error = %v, want InvalidQueryError", err)
	}
	got := make([]string, len(rejected.Parameters))
	for i, parameter := range rejected.Parameters {
		got[i] = parameter.Name + ":" + parameter.Code
	}
	if !slices.Equal(got, []string{"cursor:invalidFormat", "limit:outOfRange"}) {
		t.Fatalf("rejected = %v, want cursor and limit", got)
	}
	if len(store.calls) != 0 {
		t.Fatal("a rejected query must not read places")
	}
}

func TestCursorRoundTripsWithinTheDocumentedLength(t *testing.T) {
	token := cursorToken{Release: activeReleaseID, Query: strings.Repeat("a", 32), Offset: 1_000_000}
	raw := encodeCursor(token)
	if raw == "" || len(raw) > 512 {
		t.Fatalf("cursor %q must be nonempty and at most 512 characters", raw)
	}
	got, err := decodeCursor(raw)
	if err != nil || got != token {
		t.Fatalf("decoded = %+v, %v; want %+v", got, err, token)
	}
}

func TestDecodeCursorRejectsAnythingWeDidNotIssue(t *testing.T) {
	good := cursorToken{Release: activeReleaseID, Query: strings.Repeat("a", 32), Offset: 20}
	for name, raw := range map[string]string{
		"empty":          "",
		"not base64":     "!!!",
		"not JSON":       "bm90LWpzb24",
		"no release":     encodeCursor(cursorToken{Query: good.Query, Offset: 20}),
		"release format": encodeCursor(cursorToken{Release: "release-1", Query: good.Query, Offset: 20}),
		"no query":       encodeCursor(cursorToken{Release: good.Release, Offset: 20}),
		"zero offset":    encodeCursor(cursorToken{Release: good.Release, Query: good.Query}),
		"negative":       encodeCursor(cursorToken{Release: good.Release, Query: good.Query, Offset: -1}),
		"huge offset":    encodeCursor(cursorToken{Release: good.Release, Query: good.Query, Offset: 1 << 40}),
	} {
		t.Run(name, func(t *testing.T) {
			if token, err := decodeCursor(raw); err == nil {
				t.Fatalf("decodeCursor(%q) = %+v, want an error", raw, token)
			}
		})
	}
}

func TestFingerprintIgnoresLimitAndOrderOfAlternatives(t *testing.T) {
	a := SearchQuery{Lang: LangVI, Limit: 10, Types: []string{"cafe", "museum"}, PriceLevels: []int{2, 1}}
	b := SearchQuery{Lang: LangVI, Limit: 50, Types: []string{"museum", "cafe"}, PriceLevels: []int{1, 2}}
	if fingerprint(a) == "" || fingerprint(a) != fingerprint(b) {
		t.Fatalf("fingerprints differ for the same query: %q and %q", fingerprint(a), fingerprint(b))
	}
	for name, other := range map[string]SearchQuery{
		"keyword": {Lang: LangVI, Keyword: "ben"}, "language": {Lang: LangEN}, "type": {Lang: LangVI, Types: []string{"museum"}},
		"district": {Lang: LangVI, Districts: []string{"Quận 1"}}, "weekday": {Lang: LangVI, Weekday: 1},
	} {
		if fingerprint(other) == fingerprint(SearchQuery{Lang: LangVI}) {
			t.Fatalf("a different %s must change the fingerprint", name)
		}
	}
}

func itemIDs(page SearchPage) []string {
	ids := make([]string, len(page.Items))
	for i, item := range page.Items {
		ids[i] = item.ID
	}
	return ids
}

func newFilteredSearcher() (Searcher, *searchStoreStub) {
	searcher, store := newSearcher(3)
	store.types = []PlaceType{{Code: "cafe", LabelVI: "Cà phê"}, {Code: "museum", LabelVI: "Bảo tàng"}}
	store.districts = []string{"Củ Chi", "Quận 1"}
	return searcher, store
}

func rejectedNames(t *testing.T, err error) []string {
	t.Helper()
	var rejected *InvalidQueryError
	if !errors.As(err, &rejected) {
		t.Fatalf("error = %v, want InvalidQueryError", err)
	}
	names := make([]string, len(rejected.Parameters))
	for i, parameter := range rejected.Parameters {
		names[i] = parameter.Name + ":" + parameter.Code
	}
	return names
}

func TestSearchPassesKnownFilterValuesToTheStore(t *testing.T) {
	searcher, store := newFilteredSearcher()
	query := browse(20)
	query.Types, query.Districts, query.PriceLevels = []string{"museum", "cafe"}, []string{"Quận 1"}, []int{1, 2}

	if _, err := searcher.Search(t.Context(), query); err != nil {
		t.Fatal(err)
	}
	got := store.calls[0]
	if !slices.Equal(got.Types, []string{"museum", "cafe"}) || !slices.Equal(got.Districts, []string{"Quận 1"}) || !slices.Equal(got.PriceLevels, []int{1, 2}) {
		t.Fatalf("store read = %+v, want the filters unchanged", got)
	}
	if store.valuesCalls != 1 || store.valuesRelease != activeReleaseID {
		t.Fatalf("filter values read %d times for %q, want once for the resolved release", store.valuesCalls, store.valuesRelease)
	}
}

func TestSearchReadsFilterValuesOnlyWhenTheyAreNeeded(t *testing.T) {
	searcher, store := newFilteredSearcher()
	query := browse(20)
	query.PriceLevels = []int{3}
	if _, err := searcher.Search(t.Context(), query); err != nil {
		t.Fatal(err)
	}
	if _, err := searcher.Search(t.Context(), browse(20)); err != nil {
		t.Fatal(err)
	}
	if store.valuesCalls != 0 {
		t.Fatalf("filter values were read %d times for searches with no type or district", store.valuesCalls)
	}
}

func TestSearchRejectsValuesOutsideTheReleaseOptions(t *testing.T) {
	for name, tt := range map[string]struct {
		types, districts []string
		want             []string
	}{
		"type":     {types: []string{"museum", "bogus"}, want: []string{"type:unknownValue"}},
		"district": {districts: []string{"Nowhere"}, want: []string{"district:unknownValue"}},
		"both":     {types: []string{"nightlife"}, districts: []string{"quận 1"}, want: []string{"district:unknownValue", "type:unknownValue"}},
		"case":     {types: []string{"Museum"}, want: []string{"type:unknownValue"}},
	} {
		t.Run(name, func(t *testing.T) {
			searcher, store := newFilteredSearcher()
			query := browse(20)
			query.Types, query.Districts = tt.types, tt.districts
			_, err := searcher.Search(t.Context(), query)
			if got := rejectedNames(t, err); !slices.Equal(got, tt.want) {
				t.Fatalf("rejected = %v, want %v", got, tt.want)
			}
			if len(store.calls) != 0 {
				t.Fatal("a rejected query must not read places")
			}
		})
	}
}

func TestSearchListsUnknownValuesWithTheTransportRejections(t *testing.T) {
	searcher, _ := newFilteredSearcher()
	query := browse(20)
	query.Types = []string{"bogus"}
	query.Rejected = []InvalidParameter{invalid("priceLevel", CodeOutOfRange, "Choose a price level from 1 to 4.")}
	_, err := searcher.Search(t.Context(), query)
	if got := rejectedNames(t, err); !slices.Equal(got, []string{"priceLevel:outOfRange", "type:unknownValue"}) {
		t.Fatalf("rejected = %v", got)
	}
}

func TestSearchPassesTheOpeningFilterToTheStore(t *testing.T) {
	midnight := 0
	for name, tt := range map[string]struct {
		weekday int
		minute  *int
		want    [2]int
	}{
		"neither":      {0, nil, [2]int{0, -1}},
		"both":         {7, &midnight, [2]int{7, 0}},
		"weekday only": {3, nil, [2]int{3, -1}},
		"time only":    {0, &midnight, [2]int{0, 0}},
	} {
		t.Run(name, func(t *testing.T) {
			searcher, store := newSearcher(1)
			query := browse(20)
			query.Weekday, query.Minute = tt.weekday, tt.minute
			if _, err := searcher.Search(t.Context(), query); err != nil {
				t.Fatal(err)
			}
			if got := [2]int{store.calls[0].Weekday, store.calls[0].Minute}; got != tt.want {
				t.Fatalf("store read weekday and minute %v, want %v", got, tt.want)
			}
		})
	}
}

func TestFingerprintSeparatesMidnightFromNoTime(t *testing.T) {
	midnight := 0
	if fingerprint(SearchQuery{Lang: LangVI, Minute: &midnight}) == fingerprint(SearchQuery{Lang: LangVI}) {
		t.Fatal("a search at 00:00 must not share a fingerprint with a search without a time")
	}
}

func cursorFor(releaseID string, query SearchQuery, offset int) string {
	return encodeCursor(cursorToken{Release: releaseID, Query: fingerprint(query), Offset: offset})
}

func TestSearchRejectsAContinuationOfAnotherReleaseAsStale(t *testing.T) {
	const otherRelease = "22222222-2222-4222-8222-222222222222"
	searcher, store := newFilteredSearcher()
	original := browse(20)
	different := browse(20)
	different.Keyword, different.Types = "ben", []string{"bogus"}

	for name, query := range map[string]SearchQuery{
		"same query":                  original,
		"different query":             different, // stale outranks mismatch and unknown values
		"unknown release in a cursor": original,
	} {
		t.Run(name, func(t *testing.T) {
			query.Cursor = cursorFor(otherRelease, original, 20)
			if _, err := searcher.Search(t.Context(), query); !errors.Is(err, ErrStaleCursor) {
				t.Fatalf("error = %v, want ErrStaleCursor", err)
			}
		})
	}
	if len(store.calls) != 0 {
		t.Fatal("a stale continuation must not read places")
	}
}

func TestSearchRejectsAContinuationOfAnotherQuery(t *testing.T) {
	midnight := 0
	issued := SearchQuery{Lang: LangVI, Limit: 20, Keyword: "ben", Types: []string{"cafe"}, Districts: []string{"Quận 1"}, PriceLevels: []int{2}, Weekday: 1, Minute: &midnight}
	for name, change := range map[string]func(*SearchQuery){
		"keyword":    func(q *SearchQuery) { q.Keyword = "thanh" },
		"no keyword": func(q *SearchQuery) { q.Keyword = "" },
		"type":       func(q *SearchQuery) { q.Types = []string{"museum"} },
		"district":   func(q *SearchQuery) { q.Districts = []string{"Củ Chi"} },
		"price":      func(q *SearchQuery) { q.PriceLevels = []int{1} },
		"weekday":    func(q *SearchQuery) { q.Weekday = 2 },
		"time":       func(q *SearchQuery) { later := 1; q.Minute = &later },
		"no time":    func(q *SearchQuery) { q.Minute = nil },
		"language":   func(q *SearchQuery) { q.Lang = LangEN },
	} {
		t.Run(name, func(t *testing.T) {
			searcher, store := newFilteredSearcher()
			query := issued
			change(&query)
			query.Cursor = cursorFor(activeReleaseID, issued, 20)
			_, err := searcher.Search(t.Context(), query)
			if got := rejectedNames(t, err); !slices.Equal(got, []string{"cursor:cursorMismatch"}) {
				t.Fatalf("rejected = %v, want cursor:cursorMismatch", got)
			}
			if len(store.calls) != 0 {
				t.Fatal("a mismatched continuation must not read places")
			}
		})
	}
}

func TestSearchAcceptsAContinuationWithAnotherPageSizeOrOrderOfAlternatives(t *testing.T) {
	searcher, store := newFilteredSearcher()
	issued := SearchQuery{Lang: LangVI, Limit: 20, Types: []string{"cafe", "museum"}, PriceLevels: []int{1, 2}}
	query := SearchQuery{Lang: LangVI, Limit: 5, Types: []string{"museum", "cafe"}, PriceLevels: []int{2, 1}}
	query.Cursor = cursorFor(activeReleaseID, issued, 20)
	if _, err := searcher.Search(t.Context(), query); err != nil {
		t.Fatal(err)
	}
	if got := store.calls[0]; got.Offset != 20 || got.Limit != 6 {
		t.Fatalf("store read = %+v, want offset 20 and the new page size plus one", got)
	}
}

func TestSearchListsAMismatchWithUnknownValues(t *testing.T) {
	searcher, _ := newFilteredSearcher()
	query := browse(20)
	query.Types = []string{"bogus"}
	query.Cursor = cursorFor(activeReleaseID, browse(20), 20)
	_, err := searcher.Search(t.Context(), query)
	if got := rejectedNames(t, err); !slices.Equal(got, []string{"cursor:cursorMismatch", "type:unknownValue"}) {
		t.Fatalf("rejected = %v", got)
	}
}
