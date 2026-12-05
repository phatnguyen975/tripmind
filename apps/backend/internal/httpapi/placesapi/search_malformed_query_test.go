package placesapi

import (
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
)

// repeatedPairs builds "name=value0&name=value1&..." with count distinct values.
func repeatedPairs(name string, count int) string {
	pairs := make([]string, count)
	for i := range pairs {
		pairs[i] = fmt.Sprintf("%s=v%d", name, i)
	}
	return strings.Join(pairs, "&")
}

// T02.8-A: a pair the server cannot read is rejected, never ignored.
func TestSearchRejectsQueryPairsItCannotRead(t *testing.T) {
	for name, tt := range map[string]struct {
		query string
		want  []rejection
	}{
		"invalid escape in a value":         {"q=%ZZ&limit=2", []rejection{{"q", "invalidFormat"}}},
		"invalid escape in a later value":   {"limit=2&q=a%ZZ", []rejection{{"q", "invalidFormat"}}},
		"truncated escape":                  {"q=abc%4", []rejection{{"q", "invalidFormat"}}},
		"semicolon separator":               {"type=museum;district=x", []rejection{{"type", "invalidFormat"}}},
		"semicolon in a value":              {"district=a;b", []rejection{{"district", "invalidFormat"}}},
		"undecodable key is named as sent":  {"%ZZ=1", []rejection{{"%ZZ", "invalidFormat"}}},
		"invalid escape in a numeric value": {"limit=%ZZ", []rejection{{"limit", "invalidFormat"}}},
		"readable twin of a bad pair":       {"q=a%ZZ&q=b", []rejection{{"q", "invalidFormat"}}},
		"bad pair beside a rejected one":    {"q=%ZZ&limit=99", []rejection{{"limit", "outOfRange"}, {"q", "invalidFormat"}}},
		"bad pair beside an unknown one":    {"colour=red&type=a;b", []rejection{{"colour", "unknownParameter"}, {"type", "invalidFormat"}}},
		"several unreadable pairs":          {"q=%ZZ&type=a;b&lang=%", []rejection{{"lang", "invalidFormat"}, {"q", "invalidFormat"}, {"type", "invalidFormat"}}},
	} {
		t.Run(name, func(t *testing.T) {
			stub := &searchStub{page: samplePage()}
			response := getPlaces(newSearchRouter(stub), tt.query, nil)
			if got := problemParameters(t, response); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("rejected = %v, want %v", got, tt.want)
			}
			if strings.Contains(response.Body.String(), `"items"`) {
				t.Fatalf("a rejected query returned items: %s", response.Body.String())
			}
		})
	}
}

// T02.8-B: a query with very many parameters is rejected, not served unfiltered.
func TestSearchRejectsAQueryWithTooManyParameters(t *testing.T) {
	for name, tt := range map[string]struct {
		query string
		want  []rejection
	}{
		"1,001 type values":         {repeatedPairs("type", 1001), []rejection{{"type", "outOfRange"}}},
		"10,000 type values":        {repeatedPairs("type", 10000), []rejection{{"type", "outOfRange"}}},
		"20,000 type values":        {repeatedPairs("type", 20000), []rejection{{"type", "outOfRange"}}},
		"10,000 district values":    {repeatedPairs("district", 10000), []rejection{{"district", "outOfRange"}}},
		"the first pair past limit": {repeatedPairs("limit", 1000) + "&type=museum", []rejection{{"limit", "repeated"}, {"type", "outOfRange"}}},
	} {
		t.Run(name, func(t *testing.T) {
			stub := &searchStub{page: samplePage()}
			response := getPlaces(newSearchRouter(stub), tt.query, nil)
			if got := problemParameters(t, response); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("rejected = %v, want %v", got, tt.want)
			}
			if strings.Contains(response.Body.String(), `"items"`) {
				t.Fatalf("a rejected query returned items: %s", response.Body.String())
			}
		})
	}
}

// T02.8-B: a long but readable query is checked as before, and its response
// stays bounded by the same cap.
func TestSearchChecksALongReadableQueryAsBefore(t *testing.T) {
	t.Run("exactly 1,000 pairs are read and none is reported as too many", func(t *testing.T) {
		response := getPlaces(newSearchRouter(&searchStub{page: samplePage()}), unknownPairs(1000), nil)
		got := problemParameters(t, response)
		if len(got) != 1000 || containsRejection(got, rejection{"p0999", "outOfRange"}) || got[999] != (rejection{"p0999", "unknownParameter"}) {
			t.Fatalf("listed %d parameters, want 1,000 unknown ones and no outOfRange", len(got))
		}
	})
	t.Run("every unknown parameter within the cap is listed", func(t *testing.T) {
		pairs := make([]string, 200)
		want := make([]rejection, 200)
		for i := range pairs {
			pairs[i] = fmt.Sprintf("p%03d=1", i)
			want[i] = rejection{fmt.Sprintf("p%03d", i), "unknownParameter"}
		}
		response := getPlaces(newSearchRouter(&searchStub{page: samplePage()}), strings.Join(pairs, "&"), nil)
		if got := problemParameters(t, response); !reflect.DeepEqual(got, want) {
			t.Fatalf("rejected %d parameters, want %d", len(got), len(want))
		}
	})
	t.Run("the response lists at most one entry past the cap", func(t *testing.T) {
		response := getPlaces(newSearchRouter(&searchStub{page: samplePage()}), unknownPairs(5000), nil)
		got := problemParameters(t, response)
		if len(got) != 1001 || !containsRejection(got, rejection{"p1000", "outOfRange"}) {
			t.Fatalf("listed %d parameters, want 1,001 including p1000 outOfRange", len(got))
		}
	})
}

// unknownPairs builds count distinct unknown parameters, p0000=1&p0001=1&...
func unknownPairs(count int) string {
	pairs := make([]string, count)
	for i := range pairs {
		pairs[i] = fmt.Sprintf("p%04d=1", i)
	}
	return strings.Join(pairs, "&")
}

func containsRejection(list []rejection, want rejection) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}

// T02.8-C: well-formed encodings read exactly as before.
func TestSearchReadsWellFormedEncodingsAsBefore(t *testing.T) {
	for name, tt := range map[string]struct {
		query string
		want  places.SearchQuery
	}{
		"percent-encoded district": {
			"district=Qu%E1%BA%ADn%201",
			places.SearchQuery{Lang: "vi", Limit: 20, Districts: []string{"Quận 1"}},
		},
		"plus is a space in the keyword": {"q=ben+thanh", places.SearchQuery{Lang: "vi", Limit: 20, Keyword: "ben thanh"}},
		"percent-encoded space":          {"q=ben%20thanh", places.SearchQuery{Lang: "vi", Limit: 20, Keyword: "ben thanh"}},
		"encoded equals and ampersand":   {"q=a%3Db%26c", places.SearchQuery{Lang: "vi", Limit: 20, Keyword: "a=b&c"}},
		"encoded semicolon":              {"q=a%3Bb", places.SearchQuery{Lang: "vi", Limit: 20, Keyword: "a;b"}},
		"empty pairs are skipped":        {"&&limit=5&&", places.SearchQuery{Lang: "vi", Limit: 5}},
		"pair without a value":           {"q", places.SearchQuery{Lang: "vi", Limit: 20}},
		"repeated filter values": {
			"type=museum&type=cafe&priceLevel=1&priceLevel=2",
			places.SearchQuery{Lang: "vi", Limit: 20, Types: []string{"museum", "cafe"}, PriceLevels: []int{1, 2}},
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
