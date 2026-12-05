//go:build integration

package placesintegration

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/dataimport"
)

func (s *placesStore) keywordIDs(keyword, extra string) []string {
	s.t.Helper()
	query := "q=" + url.QueryEscape(keyword)
	if extra != "" {
		query += "&" + extra
	}
	return s.openIDs(query)
}

// relevanceOrder reads the contract's relevance order directly from the
// database, independently of the adapter: text-search rank, then place id.
func (s *placesStore) relevanceOrder(keyword string) []string {
	s.t.Helper()
	rows, err := s.conn.Query(s.ctx, `
		SELECT place_id FROM checked_places,
			LATERAL (SELECT plainto_tsquery('public.tripmind_search', normalize($1::text, NFC)) AS query) AS q
		WHERE release_id = (SELECT id FROM checked_releases WHERE is_active) AND search_document @@ q.query
		ORDER BY ts_rank(search_document, q.query) DESC, place_id COLLATE "C"`, keyword)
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

// TestKeywordSearchMatchesByTokenIgnoringDiacriticsAndCase covers T02.5-A.
func TestKeywordSearchMatchesByTokenIgnoringDiacriticsAndCase(t *testing.T) {
	store := newPlacesStore(t)
	store.seedHcmR1()

	plain := store.keywordIDs("ben thanh", "")
	for _, id := range []string{"p079", "p080"} {
		if !contains(plain, id) {
			t.Fatalf("ben thanh = %v, want it to include %s", plain, id)
		}
	}
	if contains(plain, "p043") {
		t.Fatal("p043 matches only the token ben, so ben thanh must exclude it")
	}
	// Every token must match: a search for one token alone is wider.
	if only := store.keywordIDs("ben", ""); !contains(only, "p043") || len(only) <= len(plain) {
		t.Fatalf("ben = %v, want it wider than ben thanh and to include p043", only)
	}

	// Case and Unicode form do not change the matching documents.
	for _, variant := range []string{"BEN THANH", "Ben Thanh", "Bến Thành", "bến thành", "Bến Thành", "  ben   thanh  "} {
		if got := store.keywordIDs(variant, ""); !slices.Equal(got, plain) {
			t.Fatalf("%q = %v, want the same places as ben thanh %v", variant, got, plain)
		}
	}
	if got := store.keywordIDs("Dinh Độc Lập", ""); !contains(got, "p013") {
		t.Fatalf("Dinh Độc Lập = %v, want p013", got)
	}
	if got := store.keywordIDs("dinh doc lap", ""); !contains(got, "p013") {
		t.Fatalf("dinh doc lap = %v, want p013", got)
	}
	if got := store.keywordIDs("duong sach", ""); !contains(got, "p018") {
		t.Fatalf("duong sach = %v, want p018", got)
	}

	// Name matches rank above text that mentions the words elsewhere.
	first := store.page("q=ben+thanh&limit=1").Items[0]
	if folded := strings.ToLower(first.NameVi + " " + deref(first.NameEn)); !strings.Contains(folded, "bến thành") && !strings.Contains(folded, "ben thanh") {
		t.Fatalf("the most relevant place for ben thanh is %+v, want a place named for it", first)
	}

	// Relevance then place id, and the cursors return each match once.
	want := store.relevanceOrder("ben thanh")
	for _, limit := range []int{1, 7, 50} {
		if got := idsOf(store.traverse("q=ben+thanh", limit)); !slices.Equal(got, want) {
			t.Fatalf("limit=%d traversal = %v, want relevance order %v", limit, got, want)
		}
	}
}

func deref(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// TestKeywordWithoutTokensMatchesNothing covers T02.5-B.
func TestKeywordWithoutTokensMatchesNothing(t *testing.T) {
	store := newPlacesStore(t)
	store.seedHcmR1()
	for _, keyword := range []string{"!!!", "!!! ...", "?", "---"} {
		response := store.getPlaces("q="+url.QueryEscape(keyword), "")
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"items":[]`) || !strings.Contains(response.Body.String(), `"nextCursor":null`) {
			t.Fatalf("%q: status=%d body=%s, want an empty page and no browse fallback", keyword, response.Code, response.Body.String())
		}
	}
}

// TestBlankKeywordBrowses covers T02.5-C.
func TestBlankKeywordBrowses(t *testing.T) {
	store := newPlacesStore(t)
	base := store.seedHcmR1()
	browse := filter{types: []string{"museum"}}.expected(base, store.browseOrder("vi"))
	for _, blank := range []string{"   ", "", "\t"} {
		if got := store.keywordIDs(blank, "type=museum"); !slices.Equal(got, browse) {
			t.Fatalf("q=%q with type=museum = %v, want the browse order %v", blank, got, browse)
		}
	}
	if got, want := store.keywordIDs("  ben thanh\t", ""), store.keywordIDs("ben thanh", ""); !slices.Equal(got, want) {
		t.Fatalf("surrounding whitespace changed the result: %v and %v", got, want)
	}
}

// TestKeywordLengthAndCombinations covers T02.5-D.
func TestKeywordLengthAndCombinations(t *testing.T) {
	store := newPlacesStore(t)
	base := store.seedHcmR1()

	for _, keyword := range []string{strings.Repeat("a", 100), strings.Repeat("Đ", 100)} {
		if response := store.getPlaces("q="+url.QueryEscape(keyword), ""); response.Code != http.StatusOK {
			t.Fatalf("a keyword of 100 characters was rejected: %d %s", response.Code, response.Body.String())
		}
	}
	for _, keyword := range []string{strings.Repeat("a", 101), strings.Repeat("Đ", 101)} {
		response := store.getPlaces("q="+url.QueryEscape(keyword), "")
		if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), `"name":"q"`) ||
			!strings.Contains(response.Body.String(), `"code":"tooLong"`) {
			t.Fatalf("a keyword of 101 characters: status=%d body=%s", response.Code, response.Body.String())
		}
	}

	// A keyword combines with the structured and opening filters: the result
	// is what each of them returns alone, in relevance order.
	for _, tt := range []struct{ keyword, extra string }{
		{"chợ", "type=market"},
		{"bảo tàng", "type=museum&district=Qu%E1%BA%ADn+1"},
		{"nhà hàng", "priceLevel=2&priceLevel=3"},
		{"cafe", "weekday=mon&time=10:00"},
		{"quận 1", "type=museum&weekday=sun"},
	} {
		alone := store.relevanceOrder(tt.keyword)
		structured, _ := url.ParseQuery(tt.extra)
		f := filter{types: structured["type"], districts: structured["district"]}
		for _, level := range structured["priceLevel"] {
			f.levels = append(f.levels, int(level[0]-'0'))
		}
		var want []string
		for _, id := range alone {
			if !contains(f.expected(base, []string{id}), id) {
				continue
			}
			if weekday, ok := structured["weekday"]; ok {
				minute := -1
				if at, ok := structured["time"]; ok {
					minute = minutes(t, at[0])
				}
				day := slices.Index(weekdayNames, weekday[0]) + 1
				if !openAtPlace(t, base, id, day, minute) {
					continue
				}
			}
			want = append(want, id)
		}
		if got := store.keywordIDs(tt.keyword, tt.extra); !slices.Equal(got, want) {
			t.Fatalf("q=%q with %s = %v, want %v", tt.keyword, tt.extra, got, want)
		}
	}
}

func openAtPlace(t *testing.T, base dataimport.Checked, id string, weekday, minute int) bool {
	t.Helper()
	for _, p := range base.Places {
		if p.ID == id {
			return openAt(t, p, weekday, minute)
		}
	}
	t.Fatalf("unknown place %s", id)
	return false
}
