//go:build integration

package placesintegration

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"
)

type listPageBody struct {
	Items      []savedBody `json:"items"`
	NextCursor *string     `json:"nextCursor"`
}

// list reads one page as the account; the query is sent as written.
func (s *activityServer) list(account, query string) (*httptest.ResponseRecorder, listPageBody) {
	s.t.Helper()
	target := "/saved-places"
	if query != "" {
		target += "?" + query
	}
	response := s.send(http.MethodGet, target, account)
	var body listPageBody
	if response.Code == http.StatusOK {
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
			s.t.Fatal(err)
		}
	}
	return response, body
}

func listedIDs(body listPageBody) []string {
	ids := make([]string, len(body.Items))
	for i, item := range body.Items {
		ids[i] = item.ID
	}
	return ids
}

func sameIDs(got []string, want ...string) bool {
	return strings.Join(got, ",") == strings.Join(want, ",")
}

// saveAt saves the place as the account with the clock at the given time.
func (s *activityServer) saveAt(account, placeID string, at time.Time) {
	s.t.Helper()
	s.clock.Set(at)
	s.documentedFor(savedPlacePath, "put", http.StatusCreated, s.save(account, placeID))
}

var listEpoch = time.Date(2026, 12, 8, 3, 0, 0, 0, time.UTC)

// TestListReturnsTheNewestSavesFirst covers T01.4-AC-01.
func TestListReturnsTheNewestSavesFirst(t *testing.T) {
	s := newActivityServer(t)

	response, empty := s.list(activityMember, "")
	s.documentedFor(savedPlacesPath, "get", http.StatusOK, response)
	if empty.Items == nil || len(empty.Items) != 0 || empty.NextCursor != nil {
		t.Fatalf("a member with no saved places: %s; want an empty list and a null cursor", response.Body.String())
	}

	s.saveAt(activityMember, "p079", listEpoch)
	s.saveAt(activityMember, "p002", listEpoch.Add(time.Hour))
	s.saveAt(activityOther, "p001", listEpoch.Add(2*time.Hour))

	response, page := s.list(activityMember, "")
	s.documentedFor(savedPlacesPath, "get", http.StatusOK, response)
	if !sameIDs(listedIDs(page), "p002", "p079") || page.NextCursor != nil {
		t.Fatalf("list = %v, cursor %v; want p002 then p079 and no other member's place", listedIDs(page), page.NextCursor)
	}
	for _, item := range page.Items {
		facts := s.facts(item.ID)
		var wantImage *string
		if len(facts.Images) > 0 {
			wantImage = &facts.Images[0].URL
		}
		if item.NameVi != facts.NameVi || !reflect.DeepEqual(item.NameEn, facts.NameEn) ||
			item.Type.Code != facts.Type.Code || item.Type.LabelVi != facts.Type.LabelVi || item.District != facts.District || !item.Available {
			t.Errorf("%s facts = %+v; want the FEAT-002 details %+v", item.ID, item, facts)
		}
		if (item.PrimaryImage == nil) != (wantImage == nil) || (wantImage != nil && item.PrimaryImage.URL != *wantImage) {
			t.Errorf("%s primaryImage = %+v; want the first approved image %v", item.ID, item.PrimaryImage, wantImage)
		}
	}
	if page.Items[0].SavedAt != "2026-12-08T04:00:00Z" || page.Items[1].SavedAt != "2026-12-08T03:00:00Z" {
		t.Errorf("savedAt values = %s, %s", page.Items[0].SavedAt, page.Items[1].SavedAt)
	}

	s.documentedFor(savedPlacePath, "delete", http.StatusNoContent, s.remove(activityMember, "p002"))
	response, after := s.list(activityMember, "")
	s.documentedFor(savedPlacesPath, "get", http.StatusOK, response)
	if !sameIDs(listedIDs(after), "p079") {
		t.Fatalf("list after removal = %v; want only p079", listedIDs(after))
	}
}

// TestListPagesByCursor covers T01.4-AC-02.
func TestListPagesByCursor(t *testing.T) {
	s := newActivityServer(t)
	// p003 and p004 share a saved time, so place ID breaks the tie.
	s.saveAt(activityMember, "p002", listEpoch)
	s.saveAt(activityMember, "p004", listEpoch.Add(time.Hour))
	s.saveAt(activityMember, "p003", listEpoch.Add(time.Hour))

	response, first := s.list(activityMember, "limit=2")
	s.documentedFor(savedPlacesPath, "get", http.StatusOK, response)
	if !sameIDs(listedIDs(first), "p003", "p004") || first.NextCursor == nil {
		t.Fatalf("first page = %v, cursor %v; want p003, p004 and a cursor", listedIDs(first), first.NextCursor)
	}

	// A place saved after the first page neither repeats nor displaces later pages.
	s.saveAt(activityMember, "p005", listEpoch.Add(48*time.Hour))

	response, second := s.list(activityMember, "limit=1&cursor="+url.QueryEscape(*first.NextCursor))
	s.documentedFor(savedPlacesPath, "get", http.StatusOK, response)
	if !sameIDs(listedIDs(second), "p002") || second.NextCursor != nil {
		t.Fatalf("second page = %v, cursor %v; want the remaining p002 and a null cursor", listedIDs(second), second.NextCursor)
	}

	t.Run("a traversal returns each place once", func(t *testing.T) {
		var seen []string
		cursor := ""
		for range 10 {
			query := "limit=1"
			if cursor != "" {
				query += "&cursor=" + url.QueryEscape(cursor)
			}
			_, page := s.list(activityMember, query)
			seen = append(seen, listedIDs(page)...)
			if page.NextCursor == nil {
				break
			}
			cursor = *page.NextCursor
		}
		if !sameIDs(seen, "p005", "p003", "p004", "p002") {
			t.Fatalf("traversal = %v; want p005, p003, p004, p002 once each", seen)
		}
	})

	t.Run("a page holds at most 20 items by default", func(t *testing.T) {
		rows := s.count(`SELECT count(*) FROM places WHERE id NOT IN ('p002','p003','p004','p005') AND id IN (SELECT place_id FROM checked_places)`)
		if rows < 20 {
			t.Fatalf("need 20 more places, have %d", rows)
		}
		s.exec(`INSERT INTO saved_places (account_id, place_id, saved_at)
			SELECT $1, place_id, timestamptz '2026-12-01 00:00:00+00' FROM checked_places
			WHERE place_id NOT IN ('p002','p003','p004','p005') ORDER BY place_id LIMIT 25`, activityMember)
		response, page := s.list(activityMember, "")
		s.documentedFor(savedPlacesPath, "get", http.StatusOK, response)
		if len(page.Items) != 20 || page.NextCursor == nil {
			t.Fatalf("default page = %d items, cursor %v; want 20 and a cursor", len(page.Items), page.NextCursor)
		}
		response, _ = s.list(activityMember, "limit=50")
		s.documentedFor(savedPlacesPath, "get", http.StatusOK, response)
	})
}

// TestListRejectsInvalidQueries covers T01.4-AC-03.
func TestListRejectsInvalidQueries(t *testing.T) {
	s := newActivityServer(t)
	s.saveAt(activityOther, "p001", listEpoch)
	s.saveAt(activityMember, "p002", listEpoch)

	for name, tc := range map[string]struct{ query, parameter, code string }{
		"zero limit":        {"limit=0", "limit", "outOfRange"},
		"limit above 50":    {"limit=51", "limit", "outOfRange"},
		"non-numeric limit": {"limit=abc", "limit", "invalidFormat"},
		"repeated limit":    {"limit=1&limit=2", "limit", "repeated"},
		"repeated cursor":   {"cursor=a&cursor=b", "cursor", "repeated"},
		"account parameter": {"accountId=" + activityOther, "accountId", "unknownParameter"},
		"unknown parameter": {"sort=asc", "sort", "unknownParameter"},
		"malformed cursor":  {"cursor=not-a-cursor", "cursor", "invalidFormat"},
		"overlong cursor":   {"cursor=" + strings.Repeat("a", 513), "cursor", "outOfRange"},
		"bad encoding":      {"limit=%ZZ", "limit", "invalidFormat"},
	} {
		response, _ := s.list(activityMember, tc.query)
		s.documentedFor(savedPlacesPath, "get", http.StatusBadRequest, response)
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

	t.Run("every rejected parameter is named once", func(t *testing.T) {
		response, _ := s.list(activityMember, "limit=0&accountId=x&cursor=bad")
		s.documentedFor(savedPlacesPath, "get", http.StatusBadRequest, response)
		for _, name := range []string{`"accountId"`, `"cursor"`, `"limit"`} {
			if strings.Count(response.Body.String(), name) != 1 {
				t.Errorf("%s is not named exactly once in %s", name, response.Body.String())
			}
		}
	})
}

// TestListRejectsACursorItDidNotWrite covers T01.9-AC-02: the position of a
// real cursor written any other way is refused, while the cursor as issued
// still reads the next page.
func TestListRejectsACursorItDidNotWrite(t *testing.T) {
	s := newActivityServer(t)
	s.saveAt(activityMember, "p001", listEpoch)
	s.saveAt(activityMember, "p002", listEpoch.Add(time.Hour))
	response, first := s.list(activityMember, "limit=1")
	s.documentedFor(savedPlacesPath, "get", http.StatusOK, response)
	if first.NextCursor == nil {
		t.Fatalf("first page = %s; want a next cursor", response.Body.String())
	}
	issued, err := base64.RawURLEncoding.DecodeString(*first.NextCursor)
	if err != nil {
		t.Fatal(err)
	}

	for name, body := range map[string]string{
		"leading space":  " " + string(issued),
		"trailing brace": string(issued) + "}",
	} {
		rewritten := base64.RawURLEncoding.EncodeToString([]byte(body))
		response, _ := s.list(activityMember, "cursor="+rewritten)
		s.documentedFor(savedPlacesPath, "get", http.StatusBadRequest, response)
		if got := response.Body.String(); problemType(t, response) != "invalid-place-list-query" ||
			!strings.Contains(got, `"name":"cursor"`) {
			t.Errorf("%s: %s; want invalid-place-list-query naming cursor", name, got)
		}
	}

	response, second := s.list(activityMember, "cursor="+url.QueryEscape(*first.NextCursor))
	s.documentedFor(savedPlacesPath, "get", http.StatusOK, response)
	if !sameIDs(listedIDs(second), "p001") {
		t.Fatalf("second page = %v; want p001", listedIDs(second))
	}
}

// TestListShowsRetiredPlacesAsUnavailable covers T01.4-AC-04.
func TestListShowsRetiredPlacesAsUnavailable(t *testing.T) {
	s := newActivityServer(t)
	base := loadRepositoryRelease(t)
	retiredName := placeNamed(t, base, "p019").NameVI
	activeName := placeNamed(t, base, "p002").NameVI

	s.saveAt(activityMember, "p019", listEpoch)
	s.saveAt(activityMember, "p002", listEpoch.Add(time.Hour))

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

	response, page := s.list(activityMember, "")
	s.documentedFor(savedPlacesPath, "get", http.StatusOK, response)
	if !sameIDs(listedIDs(page), "p002", "p019") {
		t.Fatalf("list = %v; want p002 and p019", listedIDs(page))
	}
	if item := page.Items[0]; !item.Available || item.NameVi != "Địa điểm p002 bản r3" || item.NameVi == activeName {
		t.Errorf("p002 = %+v; want the active release's facts and available true", item)
	}
	if item := page.Items[1]; item.Available || item.NameVi != "Địa điểm p019 bản r2" || item.NameVi == retiredName {
		t.Errorf("p019 = %+v; want the latest published release's facts and available false", item)
	}

	t.Run("no active release", func(t *testing.T) {
		s.exec(`UPDATE checked_releases SET is_active = false`)
		response, page := s.list(activityMember, "")
		s.documentedFor(savedPlacesPath, "get", http.StatusOK, response)
		if !sameIDs(listedIDs(page), "p002", "p019") {
			t.Fatalf("list = %v; want both places", listedIDs(page))
		}
		for _, item := range page.Items {
			if item.Available {
				t.Errorf("%s is available with no active release", item.ID)
			}
		}
		if page.Items[0].NameVi != "Địa điểm p002 bản r3" || page.Items[1].NameVi != "Địa điểm p019 bản r2" {
			t.Errorf("names = %q, %q; want the latest published facts", page.Items[0].NameVi, page.Items[1].NameVi)
		}
	})
}

// TestListPrefersTheActiveReleaseOverANewerPublication covers T01.6-AC-01: an
// older release that is activated again after a newer one was published wins
// over that publication.
func TestListPrefersTheActiveReleaseOverANewerPublication(t *testing.T) {
	s := newActivityServer(t)
	base := loadRepositoryRelease(t)
	activeName := placeNamed(t, base, "p002").NameVI
	s.saveAt(activityMember, "p002", listEpoch)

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

	response, page := s.list(activityMember, "")
	s.documentedFor(savedPlacesPath, "get", http.StatusOK, response)
	if !sameIDs(listedIDs(page), "p002") {
		t.Fatalf("list = %v; want p002", listedIDs(page))
	}
	if item := page.Items[0]; !item.Available || item.NameVi != activeName {
		t.Errorf("p002 = %+v; want the facts of the active hcm-r1 and available true", item)
	}
}

// TestListRequiresAnEligibleMember covers T01.4-AC-05.
func TestListRequiresAnEligibleMember(t *testing.T) {
	s := newActivityServer(t)
	s.saveAt(activityMember, "p002", listEpoch)
	expired, err := s.tokens.Issue(activityMember, 1, time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	for name, header := range map[string]string{"signed out": "", "invalid": "Bearer not-a-token", "expired": "Bearer " + expired} {
		response := s.sendRequest(newRequest(http.MethodGet, "/saved-places", header))
		s.documentedFor(savedPlacesPath, "get", http.StatusUnauthorized, response)
		if problemType(t, response) != "invalid-access-token" || strings.Contains(response.Body.String(), "p002") {
			t.Errorf("%s: %s", name, response.Body.String())
		}
	}
	for name, account := range map[string]string{"pending": activityPending, "suspended": activitySuspended, "business": activityBusiness, "administrator": activityAdmin} {
		s.exec(`INSERT INTO saved_places (account_id, place_id, saved_at) VALUES ($1, 'p001', now())`, account)
		response, _ := s.list(account, "")
		s.documentedFor(savedPlacesPath, "get", http.StatusForbidden, response)
		if problemType(t, response) != "access-denied" || strings.Contains(response.Body.String(), "p001") {
			t.Errorf("%s: %s", name, response.Body.String())
		}
	}
}
