//go:build integration

package placesintegration

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/dataimport"
)

// filter is a structured filter and the query string that expresses it.
type filter struct {
	types, districts []string
	levels           []int
}

func (f filter) query() string {
	var parts []string
	for _, value := range f.types {
		parts = append(parts, "type="+url.QueryEscape(value))
	}
	for _, value := range f.districts {
		parts = append(parts, "district="+url.QueryEscape(value))
	}
	for _, value := range f.levels {
		parts = append(parts, "priceLevel="+strconv.Itoa(value))
	}
	return strings.Join(parts, "&")
}

// expected derives the places a filter must return from the release data
// alone: alternatives within a filter, every filter holding, in browse order.
func (f filter) expected(base dataimport.Checked, order []string) []string {
	matches := map[string]bool{}
	for _, p := range base.Places {
		if (len(f.types) == 0 || slices.Contains(f.types, p.Category)) &&
			(len(f.districts) == 0 || slices.Contains(f.districts, p.District)) &&
			(len(f.levels) == 0 || slices.Contains(f.levels, int(p.Level))) {
			matches[p.ID] = true
		}
	}
	var ids []string
	for _, id := range order {
		if matches[id] {
			ids = append(ids, id)
		}
	}
	return ids
}

// TestStructuredFiltersMatchTheReleaseData covers T02.3-A, T02.3-B and the
// page-boundary rule of T02.3-A.
func TestStructuredFiltersMatchTheReleaseData(t *testing.T) {
	store := newPlacesStore(t)
	base := store.seedHcmR1()
	order := store.browseOrder("vi")

	named := filter{types: []string{"museum"}, districts: []string{"Quận 1"}, levels: []int{1, 2}}
	if got := store.traverse(named.query(), 50); !slices.Equal(sorted(idsOf(got)), []string{"p002", "p003", "p004", "p008"}) {
		t.Fatalf("museum in Quận 1 at levels 1 and 2 = %v, want p002 p003 p004 p008 (p006 is level 4)", idsOf(got))
	}

	for name, f := range map[string]filter{
		"one type":                  {types: []string{"museum"}},
		"two types":                 {types: []string{"museum", "cafe"}},
		"district":                  {districts: []string{"Quận 1"}},
		"two districts":             {districts: []string{"Quận 1", "Củ Chi"}},
		"level":                     {levels: []int{4}},
		"widened by a level":        {types: []string{"museum"}, districts: []string{"Quận 1"}, levels: []int{1, 2, 4}},
		"narrowed by a district":    {types: []string{"museum", "cafe"}, districts: []string{"Quận 1"}},
		"type and level":            {types: []string{"restaurant"}, levels: []int{3}},
		"all alternatives":          {types: []string{"museum", "cafe", "market"}, districts: []string{"Quận 1", "Quận 3", "Bình Thạnh"}, levels: []int{1, 2, 3, 4}},
		"District with Thủ Đức tag": {districts: []string{"Thủ Đức (Quận 9)"}},
	} {
		t.Run(name, func(t *testing.T) {
			want := f.expected(base, order)
			if len(want) == 0 {
				t.Fatalf("test data: %v matches nothing in hcm-r1", f)
			}
			for _, limit := range []int{1, 3, 50} {
				if got := idsOf(store.traverse(f.query(), limit)); !slices.Equal(got, want) {
					t.Fatalf("limit=%d returned %v, want %v", limit, got, want)
				}
			}
		})
	}

	// A query that matches nothing is an empty page, not an error.
	empty := store.page("type=nightlife&district=" + url.QueryEscape("Củ Chi"))
	if len(empty.Items) != 0 || empty.NextCursor != nil || empty.Release.Version != "hcm-r1" {
		t.Fatalf("nightlife in Củ Chi = %+v, want no items and a null cursor", empty)
	}
	if raw := store.getPlaces("type=nightlife&district="+url.QueryEscape("Củ Chi"), "").Body.String(); !strings.Contains(raw, `"items":[]`) {
		t.Fatalf("items must be an empty list, got %s", raw)
	}
}

func sorted(values []string) []string {
	out := slices.Clone(values)
	slices.Sort(out)
	return out
}

// TestStructuredFiltersRejectValuesOutsideTheOptions covers T02.3-C.
func TestStructuredFiltersRejectValuesOutsideTheOptions(t *testing.T) {
	store := newPlacesStore(t)
	store.seedHcmR1()

	rejected := func(query string) []string {
		t.Helper()
		response := store.getPlaces(query, "")
		if response.Code != http.StatusBadRequest || response.Header().Get("Cache-Control") != "no-store" ||
			strings.Contains(response.Body.String(), `"items"`) {
			t.Fatalf("%s: status=%d headers=%v body=%s", query, response.Code, response.Header(), response.Body.String())
		}
		var body struct{ InvalidParameters []struct{ Name, Code string } }
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, parameter := range body.InvalidParameters {
			got = append(got, parameter.Name+":"+parameter.Code)
		}
		return got
	}
	for query, want := range map[string][]string{
		"type=bogus":             {"type:unknownValue"},
		"type=museum&type=bogus": {"type:unknownValue"},
		"type=Museum":            {"type:unknownValue"},
		"district=" + url.QueryEscape("Quận 99"): {"district:unknownValue"},
		"district=" + url.QueryEscape("quận 1"):  {"district:unknownValue"},
		"priceLevel=0":              {"priceLevel:outOfRange"},
		"priceLevel=5":              {"priceLevel:outOfRange"},
		"priceLevel=1&priceLevel=1": {"priceLevel:repeated"},
		"type=museum&type=museum":   {"type:repeated"},
		"district=" + url.QueryEscape("Quận 1") + "&district=" + url.QueryEscape("Quận 1"): {"district:repeated"},
		"type=bogus&district=nowhere&priceLevel=7":                                         {"district:unknownValue", "priceLevel:outOfRange", "type:unknownValue"},
	} {
		if got := rejected(query); !slices.Equal(got, want) {
			t.Fatalf("%s: rejected = %v, want %v", query, got, want)
		}
	}
}

// TestEveryFilterOptionIsAcceptedBySearch covers T02.3-D: each value that
// GET /place-filter-options lists returns the places that carry it.
func TestEveryFilterOptionIsAcceptedBySearch(t *testing.T) {
	store := newPlacesStore(t)
	base := store.seedHcmR1()
	order := store.browseOrder("vi")
	options := decodeFilterOptions(t, store.getFilterOptions(""))

	for _, placeType := range options.Types {
		f := filter{types: []string{placeType.Code}}
		if got, want := idsOf(store.traverse(f.query(), 50)), f.expected(base, order); len(want) == 0 || !slices.Equal(got, want) {
			t.Fatalf("type %s returned %v, want %v", placeType.Code, got, want)
		}
	}
	for _, district := range options.Districts {
		f := filter{districts: []string{district}}
		if got, want := idsOf(store.traverse(f.query(), 50)), f.expected(base, order); len(want) == 0 || !slices.Equal(got, want) {
			t.Fatalf("district %s returned %v, want %v", district, got, want)
		}
	}
	for _, level := range options.PriceLevels {
		f := filter{levels: []int{level}}
		if got, want := idsOf(store.traverse(f.query(), 50)), f.expected(base, order); len(want) == 0 || !slices.Equal(got, want) {
			t.Fatalf("price level %d returned %v, want %v", level, got, want)
		}
	}
}
