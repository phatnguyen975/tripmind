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
	"strconv"
	"strings"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/dataimport"
)

type placeItem struct {
	ID           string  `json:"id"`
	NameVi       string  `json:"nameVi"`
	NameEn       *string `json:"nameEn"`
	Type         struct{ Code, LabelVi string }
	District     string `json:"district"`
	PriceLevel   int    `json:"priceLevel"`
	PrimaryImage *struct {
		URL           string  `json:"url"`
		Author        string  `json:"author"`
		License       string  `json:"license"`
		LicenseURL    *string `json:"licenseUrl"`
		SourcePageURL string  `json:"sourcePageUrl"`
	} `json:"primaryImage"`
}

type searchPage struct {
	Release struct {
		Version string `json:"version"`
	} `json:"release"`
	Items      []placeItem `json:"items"`
	NextCursor *string     `json:"nextCursor"`
}

func (s *placesStore) getPlaces(query, authorization string) *httptest.ResponseRecorder {
	s.t.Helper()
	request := httptest.NewRequest(http.MethodGet, "/places?"+query, nil)
	if authorization != "" {
		request.Header.Set("Authorization", authorization)
	}
	response := httptest.NewRecorder()
	s.router.ServeHTTP(response, request)
	return response
}

func (s *placesStore) page(query string) searchPage {
	s.t.Helper()
	response := s.getPlaces(query, "")
	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-cache" {
		s.t.Fatalf("GET /places?%s: status=%d headers=%v body=%s", query, response.Code, response.Header(), response.Body.String())
	}
	var page searchPage
	if err := json.Unmarshal(response.Body.Bytes(), &page); err != nil {
		s.t.Fatal(err)
	}
	return page
}

// traverse follows nextCursor from the first page of query to the last and
// returns every item in order, failing on any page above the page size.
func (s *placesStore) traverse(query string, limit int) []placeItem {
	s.t.Helper()
	var items []placeItem
	next := ""
	for pages := 0; ; pages++ {
		if pages > 1000 {
			s.t.Fatalf("traversal of %q does not end", query)
		}
		q := query
		if limit > 0 {
			q += "&limit=" + strconv.Itoa(limit)
		}
		if next != "" {
			q += "&cursor=" + url.QueryEscape(next)
		}
		page := s.page(strings.TrimPrefix(q, "&"))
		if limit > 0 && len(page.Items) > limit {
			s.t.Fatalf("a page of %d items exceeds limit %d", len(page.Items), limit)
		}
		items = append(items, page.Items...)
		if page.NextCursor == nil {
			return items
		}
		next = *page.NextCursor
	}
}

func idsOf(items []placeItem) []string {
	ids := make([]string, len(items))
	for i, item := range items {
		ids[i] = item.ID
	}
	return ids
}

// seedHcmR1 publishes the repository release with its images and returns it.
func (s *placesStore) seedHcmR1() dataimport.Checked {
	s.t.Helper()
	base := loadRepositoryRelease(s.t)
	review := s.t.TempDir()
	writeReviews(s.t, review, base)
	s.publish(checkedRoot, "hcm-r1", review)
	return base
}

// browseOrder reads the contract's browse order directly from the database,
// independently of the adapter, naming every collation it uses.
func (s *placesStore) browseOrder(lang string) []string {
	s.t.Helper()
	rows, err := s.conn.Query(s.ctx, `
		SELECT place_id FROM checked_places
		WHERE release_id = (SELECT id FROM checked_releases WHERE is_active)
		ORDER BY (CASE WHEN $1::text = 'en' THEN coalesce(name, name_vi) ELSE name_vi END) COLLATE "vi-x-icu", place_id COLLATE "C"`, lang)
	if err != nil {
		s.t.Fatal(err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			s.t.Fatal(err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		s.t.Fatal(err)
	}
	return ids
}

// TestBrowseTraversesEveryPlaceOnceInVietnameseOrder covers T02.2-A.
func TestBrowseTraversesEveryPlaceOnceInVietnameseOrder(t *testing.T) {
	store := newPlacesStore(t)
	base := store.seedHcmR1()
	byID := map[string]dataimport.Place{}
	for _, p := range base.Places {
		byID[p.ID] = p
	}
	displayName := func(id, lang string) string {
		if lang == "en" && byID[id].NameEN != nil {
			return *byID[id].NameEN
		}
		return byID[id].NameVI
	}

	for _, lang := range []string{"vi", "en"} {
		want := store.browseOrder(lang)
		if len(want) != 150 {
			t.Fatalf("hcm-r1 has %d places, want 150", len(want))
		}
		first := store.page("lang=" + lang)
		if first.Release.Version != "hcm-r1" {
			t.Fatalf("release = %q, want hcm-r1", first.Release.Version)
		}
		for _, limit := range []int{1, 7, 20, 50} {
			got := idsOf(store.traverse("lang="+lang, limit))
			if !slices.Equal(got, want) {
				t.Fatalf("lang=%s limit=%d traversal differs from the contract order:\n got %v\nwant %v", lang, limit, got, want)
			}
		}
		// Both orders place D before Đ, as in the Vietnamese alphabet. Some
		// English display names start with Đ only through the Vietnamese
		// fallback, so the Vietnamese order must contain both letters.
		lastD, firstDStroke := -1, len(want)
		for i, id := range want {
			switch name := displayName(id, lang); {
			case strings.HasPrefix(name, "D"):
				lastD = i
			case strings.HasPrefix(name, "Đ"):
				firstDStroke = min(firstDStroke, i)
			}
		}
		if lang == "vi" && (lastD < 0 || firstDStroke == len(want)) {
			t.Fatalf("the Vietnamese order must contain names with D and with Đ, got %d and %d", lastD, firstDStroke)
		}
		if firstDStroke < len(want) && lastD > firstDStroke {
			t.Fatalf("lang=%s: names with D must all precede names with Đ (last D at %d, first Đ at %d)", lang, lastD, firstDStroke)
		}
	}
}

// TestBrowseItemsCarryTheSourceFacts covers T02.2-B for every place.
func TestBrowseItemsCarryTheSourceFacts(t *testing.T) {
	store := newPlacesStore(t)
	base := store.seedHcmR1()
	labels := map[string]string{}
	for _, p := range base.Places {
		labels[p.Category] = p.CategoryVI
	}
	got := map[string]placeItem{}
	for _, item := range store.traverse("lang=vi", 50) {
		got[item.ID] = item
	}
	if len(got) != 150 {
		t.Fatalf("listed %d places, want 150", len(got))
	}
	for _, p := range base.Places {
		item := got[p.ID]
		if item.NameVi != p.NameVI || !reflect.DeepEqual(item.NameEn, p.NameEN) || item.Type.Code != p.Category ||
			item.Type.LabelVi != labels[p.Category] || item.District != p.District || item.PriceLevel != int(p.Level) {
			t.Fatalf("%s = %+v, want the facts of %+v", p.ID, item, p)
		}
		if len(p.Images) == 0 {
			if item.PrimaryImage != nil {
				t.Fatalf("%s has no image but lists %+v", p.ID, item.PrimaryImage)
			}
			continue
		}
		first := p.Images[0]
		wantURL := mediaBaseURL + "/" + path.Join("checked-data", "hcm-r1", "images", p.ID, path.Base(first.File))
		image := item.PrimaryImage
		if image == nil || image.URL != wantURL || image.Author != first.Author || image.License != first.License ||
			!reflect.DeepEqual(image.LicenseURL, first.LicenseURL) || image.SourcePageURL != first.Page {
			t.Fatalf("%s primary image = %+v, want the first image %+v at %s", p.ID, image, first, wantURL)
		}
	}
	if got["p109"].NameEn != nil {
		t.Fatalf("p109 has no English name, got %q", *got["p109"].NameEn)
	}
	if got["p019"].PrimaryImage != nil {
		t.Fatalf("p019 has no image, got %+v", got["p019"].PrimaryImage)
	}
}

// TestBrowseRejectsInvalidParametersTogether covers T02.2-C.
func TestBrowseRejectsInvalidParametersTogether(t *testing.T) {
	store := newPlacesStore(t)
	store.seedHcmR1()

	problem := func(query string) []string {
		t.Helper()
		response := store.getPlaces(query, "")
		if response.Code != http.StatusBadRequest || response.Header().Get("Cache-Control") != "no-store" ||
			response.Header().Get("Content-Type") != "application/problem+json" || strings.Contains(response.Body.String(), `"items"`) {
			t.Fatalf("%s: status=%d headers=%v body=%s", query, response.Code, response.Header(), response.Body.String())
		}
		var body struct {
			Type              string
			InvalidParameters []struct{ Name, Code string }
		}
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || body.Type != "urn:tripmind:problem:invalid-place-query" {
			t.Fatalf("%s: body=%s (%v)", query, response.Body.String(), err)
		}
		var got []string
		for _, parameter := range body.InvalidParameters {
			got = append(got, parameter.Name+":"+parameter.Code)
		}
		return got
	}
	for query, want := range map[string][]string{
		"colour=red":                         {"colour:unknownParameter"},
		"limit=0":                            {"limit:outOfRange"},
		"limit=51":                           {"limit:outOfRange"},
		"lang=fr":                            {"lang:unknownValue"},
		"cursor=" + strings.Repeat("a", 513): {"cursor:tooLong"},
		"cursor=not-a-cursor":                {"cursor:invalidFormat"},
		"zzz=1&limit=99&lang=de&cursor=%21":  {"cursor:invalidFormat", "lang:unknownValue", "limit:outOfRange", "zzz:unknownParameter"},
	} {
		if got := problem(query); !slices.Equal(got, want) {
			t.Fatalf("%s: rejected = %v, want %v", query, got, want)
		}
	}

	// Omitted parameters default to limit 20 and lang vi.
	page := store.page("")
	if len(page.Items) != 20 || page.NextCursor == nil || !slices.Equal(idsOf(page.Items), store.browseOrder("vi")[:20]) {
		t.Fatalf("default page has %d items, want the first 20 in Vietnamese order", len(page.Items))
	}
}

// TestBrowseWithoutAnActiveRelease covers T02.2-D.
func TestBrowseWithoutAnActiveRelease(t *testing.T) {
	store := newPlacesStore(t)
	for _, query := range []string{"", "limit=5&lang=en"} {
		response := store.getPlaces(query, "")
		if response.Code != http.StatusServiceUnavailable || response.Header().Get("Cache-Control") != "no-store" ||
			!strings.Contains(response.Body.String(), "urn:tripmind:problem:places-unavailable") || strings.Contains(response.Body.String(), `"items"`) {
			t.Fatalf("%q without a release: status=%d headers=%v body=%s", query, response.Code, response.Header(), response.Body.String())
		}
	}

	store.seedHcmR1()
	want := store.getPlaces("limit=5", "").Body.String()
	for _, header := range []string{"Bearer", "Basic dXNlcjpwYXNz", "Bearer not-a-token"} {
		if got := store.getPlaces("limit=5", header); got.Code != http.StatusOK || got.Body.String() != want {
			t.Fatalf("authorization %q changed the result: status=%d body=%s", header, got.Code, got.Body.String())
		}
	}
}

// TestBrowseOrderDoesNotDependOnTheDatabaseDefaultCollation covers
// T02.2-E: a database whose default collation is C returns the same order.
func TestBrowseOrderDoesNotDependOnTheDatabaseDefaultCollation(t *testing.T) {
	store := newCollatedPlacesStore(t, "C")
	store.seedHcmR1()
	var defaultCollation string
	if err := store.conn.QueryRow(store.ctx, `SELECT datcollate FROM pg_database WHERE datname = current_database()`).Scan(&defaultCollation); err != nil || defaultCollation != "C" {
		t.Fatalf("the test database default collation = %q (%v), want C", defaultCollation, err)
	}
	for _, lang := range []string{"vi", "en"} {
		want := store.browseOrder(lang)
		if got := idsOf(store.traverse("lang="+lang, 50)); !slices.Equal(got, want) {
			t.Fatalf("lang=%s under a C default collation differs from the contract order:\n got %v\nwant %v", lang, got, want)
		}
	}
}
