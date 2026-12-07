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
	"time"
)

type visitedBody struct {
	ID       string  `json:"id"`
	NameVi   string  `json:"nameVi"`
	NameEn   *string `json:"nameEn"`
	Location struct {
		Latitude  float64 `json:"latitude"`
		Longitude float64 `json:"longitude"`
		Precision string  `json:"precision"`
	} `json:"location"`
	VisitCount      int         `json:"visitCount"`
	LastCheckedInAt string      `json:"lastCheckedInAt"`
	MyRating        *ratingBody `json:"myRating"`
	Available       bool        `json:"available"`
}

type ratingBody struct {
	Stars   int    `json:"stars"`
	RatedAt string `json:"ratedAt"`
}

type visitedPageBody struct {
	Items      []visitedBody `json:"items"`
	NextCursor *string       `json:"nextCursor"`
}

func (s *activityServer) visitedRequest(account, query string) *httptest.ResponseRecorder {
	s.t.Helper()
	target := "/visited-places"
	if query != "" {
		target += "?" + query
	}
	return s.send(http.MethodGet, target, account)
}

// visited requires a documented page for the account and decodes it.
func (s *activityServer) visited(account, query string) visitedPageBody {
	s.t.Helper()
	response := s.visitedRequest(account, query)
	s.documentedFor(visitedPath, "get", http.StatusOK, response)
	var body visitedPageBody
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		s.t.Fatal(err)
	}
	return body
}

func visitedIDs(body visitedPageBody) []string {
	ids := make([]string, len(body.Items))
	for i, item := range body.Items {
		ids[i] = item.ID
	}
	return ids
}

// checkInAt records a visit by the account with the clock at the given time.
func (s *activityServer) checkInAt(account, placeID string, at time.Time) {
	s.t.Helper()
	s.clock.Set(at)
	s.checkedIn(http.StatusCreated, s.checkIn(account, placeID))
}

// rate stores a rating of the account's latest visit to the place. The rating
// operation belongs to FEAT-005-T03.
func (s *activityServer) rate(account, placeID string, stars int, ratedAt string) {
	s.t.Helper()
	s.exec(`INSERT INTO place_reviews (account_id, place_id, check_in_id, stars, rated_at)
		SELECT account_id, place_id, id, $3, $4::timestamptz FROM place_check_ins
		WHERE account_id = $1 AND place_id = $2 ORDER BY checked_in_at DESC LIMIT 1`, account, placeID, stars, ratedAt)
}

var visitEpoch = time.Date(2026, 12, 8, 4, 0, 0, 0, time.UTC)

// TestVisitedListShowsOneEntryPerPlace covers T02.3-AC-01.
func TestVisitedListShowsOneEntryPerPlace(t *testing.T) {
	s := newActivityServer(t)
	s.checkInAt(activityMember, "p079", visitEpoch)

	page := s.visited(activityMember, "")
	if len(page.Items) != 1 || page.NextCursor != nil {
		t.Fatalf("list = %+v; want the one visited place", page)
	}
	item, facts := page.Items[0], s.facts("p079")
	if item.ID != "p079" || item.NameVi != facts.NameVi || !reflect.DeepEqual(item.NameEn, facts.NameEn) ||
		item.Location != facts.Location {
		t.Errorf("entry = %+v; want the FEAT-002 names and location %+v", item, facts)
	}
	if item.VisitCount != 1 || item.LastCheckedInAt != "2026-12-08T04:00:00Z" || item.MyRating != nil || !item.Available {
		t.Errorf("entry = %+v; want one unrated, available visit at 04:00", item)
	}

	// Another member's visits and rating of the same place stay theirs.
	s.checkInAt(activityOther, "p079", visitEpoch.Add(time.Hour))
	s.checkInAt(activityOther, "p002", visitEpoch.Add(time.Hour))
	s.rate(activityOther, "p079", 1, "2026-12-08T05:30:00Z")
	s.checkInAt(activityMember, "p079", visitEpoch.Add(24*time.Hour))

	page = s.visited(activityMember, "")
	if !sameIDs(visitedIDs(page), "p079") {
		t.Fatalf("list = %v; want only the member's p079", visitedIDs(page))
	}
	if item := page.Items[0]; item.VisitCount != 2 || item.LastCheckedInAt != "2026-12-09T04:00:00Z" || item.MyRating != nil {
		t.Errorf("entry = %+v; want two visits, the later one last and no rating of this member", item)
	}

	s.rate(activityMember, "p079", 4, "2026-12-09T05:30:00Z")
	page = s.visited(activityMember, "")
	if len(page.Items) != 1 || page.Items[0].MyRating == nil || *page.Items[0].MyRating != (ratingBody{Stars: 4, RatedAt: "2026-12-09T05:30:00Z"}) ||
		page.Items[0].VisitCount != 2 {
		t.Errorf("list = %+v; want the member's 4 stars and rating time", page.Items)
	}
}

// TestVisitedListOrdersByTheLatestVisitAndPages covers T02.3-AC-02.
func TestVisitedListOrdersByTheLatestVisitAndPages(t *testing.T) {
	s := newActivityServer(t)
	// p002 was visited first of all and again last, so only its latest visit
	// puts it first. p079 and p019 share their latest visit time.
	s.checkInAt(activityMember, "p002", visitEpoch.Add(-7*24*time.Hour))
	s.checkInAt(activityMember, "p079", visitEpoch)

	page := s.visited(activityMember, "")
	if !sameIDs(visitedIDs(page), "p079", "p002") {
		t.Fatalf("list = %v; want the latest visit first", visitedIDs(page))
	}
	s.checkInAt(activityMember, "p002", visitEpoch.Add(time.Hour))
	s.checkInAt(activityMember, "p019", visitEpoch)

	first := s.visited(activityMember, "limit=2")
	if !sameIDs(visitedIDs(first), "p002", "p019") || first.NextCursor == nil {
		t.Fatalf("first page = %v, cursor %v; want p002, p019 and a cursor", visitedIDs(first), first.NextCursor)
	}
	// The page boundary splits the tie, and the page size may change.
	second := s.visited(activityMember, "limit=5&cursor="+url.QueryEscape(*first.NextCursor))
	if !sameIDs(visitedIDs(second), "p079") || second.NextCursor != nil {
		t.Fatalf("second page = %v, cursor %v; want p079 and a null cursor", visitedIDs(second), second.NextCursor)
	}

	var seen []string
	query := "limit=1"
	for range 5 {
		page := s.visited(activityMember, query)
		seen = append(seen, visitedIDs(page)...)
		if page.NextCursor == nil {
			break
		}
		query = "limit=1&cursor=" + url.QueryEscape(*page.NextCursor)
	}
	if !sameIDs(seen, "p002", "p019", "p079") {
		t.Fatalf("traversal = %v; want p002, p019, p079 once each", seen)
	}

	s.exec(`INSERT INTO place_check_ins (id, account_id, place_id, checked_in_at)
		SELECT gen_random_uuid(), $1, place_id, timestamptz '2026-11-01 00:00:00+00' FROM checked_places
		WHERE place_id NOT IN ('p002','p019','p079') ORDER BY place_id LIMIT 25`, activityMember)
	page = s.visited(activityMember, "")
	if len(page.Items) != 20 || page.NextCursor == nil {
		t.Fatalf("default page = %d items, cursor %v; want 20 and a cursor", len(page.Items), page.NextCursor)
	}
	if got := len(s.visited(activityMember, "limit=50").Items); got != 28 {
		t.Fatalf("limit=50 page = %d items; want all 28", got)
	}
}

// TestVisitedListKeepsARatingOnItsOwnPlace covers T02.5-AC-01.
func TestVisitedListKeepsARatingOnItsOwnPlace(t *testing.T) {
	s := newActivityServer(t)
	s.checkInAt(activityMember, "p079", visitEpoch)
	s.checkInAt(activityMember, "p002", visitEpoch.Add(time.Hour))
	s.rate(activityMember, "p079", 4, "2026-12-08T05:30:00Z")

	page := s.visited(activityMember, "")
	if !sameIDs(visitedIDs(page), "p002", "p079") {
		t.Fatalf("list = %v; want p002 and p079 once each", visitedIDs(page))
	}
	if item := page.Items[0]; item.MyRating != nil {
		t.Errorf("p002 rating = %+v; want null", *item.MyRating)
	}
	if item := page.Items[1]; item.MyRating == nil || item.MyRating.Stars != 4 {
		t.Errorf("p079 = %+v; want its 4 stars", item)
	}
}

// TestVisitedListOrdersTiedPlacesByPlaceID covers T02.5-AC-02. Pages are keyed
// on the place identifier within one visit time, so any other order among tied
// places skips or repeats some of them.
func TestVisitedListOrdersTiedPlacesByPlaceID(t *testing.T) {
	s := newActivityServer(t)
	// Stored in descending order, so no plan returns them sorted by chance.
	s.exec(`INSERT INTO place_check_ins (id, account_id, place_id, checked_in_at)
		SELECT gen_random_uuid(), $1, place_id, $2::timestamptz
		FROM (SELECT DISTINCT place_id FROM checked_places ORDER BY place_id LIMIT 25) tied
		ORDER BY place_id DESC`, activityMember, visitEpoch)
	var want []string
	if err := s.conn.QueryRow(s.ctx, `SELECT array_agg(place_id ORDER BY place_id) FROM place_check_ins WHERE account_id = $1`,
		activityMember).Scan(&want); err != nil {
		t.Fatal(err)
	}
	if len(want) != 25 {
		t.Fatalf("seeded places = %d; want 25", len(want))
	}

	var seen []string
	query := "limit=3"
	// 25 places make nine pages; the bound stops a cursor that never ends.
	for range 12 {
		page := s.visited(activityMember, query)
		seen = append(seen, visitedIDs(page)...)
		if page.NextCursor == nil {
			query = ""
			break
		}
		query = "limit=3&cursor=" + url.QueryEscape(*page.NextCursor)
	}
	if query != "" {
		t.Fatalf("traversal did not end with a null cursor: %v", seen)
	}
	if !sameIDs(seen, want...) {
		t.Fatalf("traversal = %v; want %v, each once in place ID order", seen, want)
	}
}

// TestVisitedListRejectsInvalidQueries covers T02.3-AC-03.
func TestVisitedListRejectsInvalidQueries(t *testing.T) {
	s := newActivityServer(t)
	s.checkInAt(activityOther, "p001", visitEpoch)
	s.checkInAt(activityMember, "p002", visitEpoch)
	s.checkInAt(activityMember, "p079", visitEpoch.Add(time.Hour))
	first := s.visited(activityMember, "limit=1")
	if first.NextCursor == nil {
		t.Fatalf("first page = %+v; want a next cursor", first)
	}
	// The same position as a real cursor, written another way than the API
	// writes it.
	rewritten := rewriteCursor(t, *first.NextCursor, func(body string) string { return " " + body })

	for name, tc := range map[string]struct{ query, parameter, code string }{
		"zero limit":        {"limit=0", "limit", "outOfRange"},
		"limit above 50":    {"limit=51", "limit", "outOfRange"},
		"non-numeric limit": {"limit=abc", "limit", "invalidFormat"},
		"repeated limit":    {"limit=1&limit=2", "limit", "repeated"},
		"repeated cursor":   {"cursor=a&cursor=b", "cursor", "repeated"},
		"account parameter": {"accountId=" + activityOther, "accountId", "unknownParameter"},
		"malformed cursor":  {"cursor=not-a-cursor", "cursor", "invalidFormat"},
		"overlong cursor":   {"cursor=" + strings.Repeat("a", 513), "cursor", "outOfRange"},
		"rewritten cursor":  {"cursor=" + rewritten, "cursor", "invalidFormat"},
	} {
		response := s.visitedRequest(activityMember, tc.query)
		s.documentedFor(visitedPath, "get", http.StatusBadRequest, response)
		var problem struct {
			Type              string `json:"type"`
			InvalidParameters []struct{ Name, Code string }
		}
		if err := json.Unmarshal(response.Body.Bytes(), &problem); err != nil {
			t.Fatal(err)
		}
		if problem.Type != "urn:tripmind:problem:invalid-place-list-query" || len(problem.InvalidParameters) != 1 ||
			problem.InvalidParameters[0].Name != tc.parameter || problem.InvalidParameters[0].Code != tc.code {
			t.Errorf("%s: %s; want %s %s", name, response.Body.String(), tc.parameter, tc.code)
		}
		if strings.Contains(response.Body.String(), "p001") {
			t.Errorf("%s: the response mentions another member's place: %s", name, response.Body.String())
		}
	}
}

// TestVisitedListIsEmptyWithoutCheckIns covers T02.3-AC-04.
func TestVisitedListIsEmptyWithoutCheckIns(t *testing.T) {
	s := newActivityServer(t)
	s.documentedFor(savedPlacePath, "put", http.StatusCreated, s.save(activityMember, "p002"))
	s.checkInAt(activityOther, "p079", visitEpoch)

	page := s.visited(activityMember, "")
	if page.Items == nil || len(page.Items) != 0 || page.NextCursor != nil {
		t.Fatalf("list = %+v; want an empty list and a null cursor", page)
	}
}

// TestVisitedListKeepsRetiredPlaces covers T02.3-AC-05.
func TestVisitedListKeepsRetiredPlaces(t *testing.T) {
	s := newActivityServer(t)
	base := loadRepositoryRelease(t)
	s.checkInAt(activityMember, "p019", visitEpoch)
	s.checkInAt(activityMember, "p002", visitEpoch.Add(time.Hour))
	s.rate(activityMember, "p019", 3, "2026-12-08T05:30:00Z")

	// hcm-r2 is published after hcm-r1 and renames p019; hcm-r3, which omits
	// p019 and renames p002, becomes the active release.
	r2 := cloneRelease(t, base)
	r2.Version = secondRelease
	r2.Prices.Version, r2.Holidays.Version = secondRelease, secondRelease
	for i := range r2.Places {
		if r2.Places[i].ID == "p019" {
			r2.Places[i].NameVI = "Địa điểm p019 bản r2"
		}
	}
	s.publishRelease(r2)
	r3 := withoutPlace(t, base, "p019")
	for i := range r3.Places {
		if r3.Places[i].ID == "p002" {
			r3.Places[i].NameVI = "Địa điểm p002 bản r3"
		}
	}
	s.publishRelease(r3)
	s.activate(thirdRelease)

	expect := func(p002Available bool) {
		t.Helper()
		page := s.visited(activityMember, "")
		if !sameIDs(visitedIDs(page), "p002", "p019") {
			t.Fatalf("list = %v; want p002 and p019", visitedIDs(page))
		}
		if item := page.Items[0]; item.Available != p002Available || item.NameVi != "Địa điểm p002 bản r3" {
			t.Errorf("p002 = %+v; want the facts of hcm-r3 and available %t", item, p002Available)
		}
		item := page.Items[1]
		if item.Available || item.NameVi != "Địa điểm p019 bản r2" || item.VisitCount != 1 ||
			item.MyRating == nil || item.MyRating.Stars != 3 {
			t.Errorf("p019 = %+v; want the latest published facts, unavailable, one visit and 3 stars", item)
		}
	}
	expect(true)

	response := s.checkIn(activityMember, "p019")
	s.documentedFor(checkInsPath, "post", http.StatusNotFound, response)

	s.exec(`UPDATE checked_releases SET is_active = false`)
	expect(false)
}

// TestVisitedListPrefersTheActiveReleaseOverANewerPublication covers
// T02.3-AC-05: an older release that is active wins over a newer publication.
func TestVisitedListPrefersTheActiveReleaseOverANewerPublication(t *testing.T) {
	s := newActivityServer(t)
	base := loadRepositoryRelease(t)
	activeName := placeNamed(t, base, "p002").NameVI
	s.checkInAt(activityMember, "p002", visitEpoch)

	r2 := cloneRelease(t, base)
	r2.Version = secondRelease
	r2.Prices.Version, r2.Holidays.Version = secondRelease, secondRelease
	for i := range r2.Places {
		if r2.Places[i].ID == "p002" {
			r2.Places[i].NameVI = "Địa điểm p002 bản r2"
		}
	}
	s.publishRelease(r2)
	s.activate("hcm-r1")

	page := s.visited(activityMember, "")
	if len(page.Items) != 1 || !page.Items[0].Available || page.Items[0].NameVi != activeName {
		t.Errorf("list = %+v; want the facts of the active hcm-r1 and available true", page.Items)
	}
}

// TestVisitedListRequiresAnEligibleMember covers T02.3-AC-06.
func TestVisitedListRequiresAnEligibleMember(t *testing.T) {
	s := newActivityServer(t)
	s.checkInAt(activityMember, "p002", visitEpoch)
	expired, err := s.tokens.Issue(activityMember, 1, time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	for name, header := range map[string]string{"signed out": "", "invalid": "Bearer not-a-token", "expired": "Bearer " + expired} {
		response := s.sendRequest(newRequest(http.MethodGet, "/visited-places", header))
		s.documentedFor(visitedPath, "get", http.StatusUnauthorized, response)
		if problemType(t, response) != "invalid-access-token" || strings.Contains(response.Body.String(), "p002") {
			t.Errorf("%s: %s", name, response.Body.String())
		}
	}
	for name, account := range map[string]string{"pending": activityPending, "suspended": activitySuspended, "business": activityBusiness, "administrator": activityAdmin} {
		s.exec(`INSERT INTO place_check_ins (id, account_id, place_id, checked_in_at) VALUES (gen_random_uuid(), $1, 'p001', now())`, account)
		response := s.visitedRequest(account, "")
		s.documentedFor(visitedPath, "get", http.StatusForbidden, response)
		if problemType(t, response) != "access-denied" || strings.Contains(response.Body.String(), "p001") {
			t.Errorf("%s: %s", name, response.Body.String())
		}
	}
}
