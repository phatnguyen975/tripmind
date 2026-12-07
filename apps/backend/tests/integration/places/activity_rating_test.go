//go:build integration

package placesintegration

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func (s *activityServer) sendJSON(method, target, account, contentType, body string) *httptest.ResponseRecorder {
	s.t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if account != "" {
		req.Header.Set("Authorization", s.bearer(account))
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, req)
	return rec
}

func (s *activityServer) ratePlace(account, placeID, body string) *httptest.ResponseRecorder {
	s.t.Helper()
	return s.sendJSON(http.MethodPut, "/places/"+placeID+"/my-rating", account, "application/json", body)
}

func (s *activityServer) rated(status int, response *httptest.ResponseRecorder) ratingBody {
	s.t.Helper()
	s.documentedFor(myRatingPath, "put", status, response)
	var body ratingBody
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		s.t.Fatalf("rating body %q: %v", response.Body.String(), err)
	}
	return body
}

// TestRateVisitedPlaceAndReflectInVisitedList covers T03.1-AC-01.
func TestRateVisitedPlaceAndReflectInVisitedList(t *testing.T) {
	s := newActivityServer(t)
	s.clock.Set(time.Date(2026, 12, 8, 4, 0, 0, 0, time.UTC))
	s.checkedIn(http.StatusCreated, s.checkIn(activityMember, "p079"))

	s.clock.Set(time.Date(2026, 12, 8, 5, 30, 0, 0, time.UTC))
	got := s.rated(http.StatusOK, s.ratePlace(activityMember, "p079", `{"stars": 4}`))
	if got.Stars != 4 || got.RatedAt != "2026-12-08T05:30:00Z" {
		t.Fatalf("rating = %+v, want stars=4 ratedAt=2026-12-08T05:30:00Z", got)
	}

	if rows := s.count(`SELECT count(*) FROM place_reviews pr
		JOIN place_check_ins pc ON pc.id = pr.check_in_id
		WHERE pr.account_id = $1 AND pr.place_id = 'p079' AND pr.stars = 4`, activityMember); rows != 1 {
		t.Fatalf("place_reviews rows = %d, want 1", rows)
	}
	if saved := s.count(`SELECT count(*) FROM saved_places WHERE account_id = $1`, activityMember); saved != 0 {
		t.Fatalf("saved_places rows = %d, want 0", saved)
	}

	// Reflected in the member's visited list and absent from another member's.
	visited := s.send(http.MethodGet, "/visited-places", activityMember)
	s.documentedFor(visitedPath, "get", http.StatusOK, visited)
	if !strings.Contains(visited.Body.String(), `"stars":4`) || !strings.Contains(visited.Body.String(), `"ratedAt":"2026-12-08T05:30:00Z"`) {
		t.Fatalf("visited list missing rating: %s", visited.Body.String())
	}

	otherVisited := s.send(http.MethodGet, "/visited-places", activityOther)
	s.documentedFor(visitedPath, "get", http.StatusOK, otherVisited)
	if strings.Contains(otherVisited.Body.String(), `"stars":4`) {
		t.Fatalf("other member saw rating: %s", otherVisited.Body.String())
	}
}

// TestRateWithoutCheckInReturnsConflict covers T03.1-AC-02.
func TestRateWithoutCheckInReturnsConflict(t *testing.T) {
	s := newActivityServer(t)
	s.clock.Set(time.Date(2026, 12, 8, 4, 0, 0, 0, time.UTC))
	s.checkedIn(http.StatusCreated, s.checkIn(activityOther, "p002"))

	res := s.ratePlace(activityMember, "p002", `{"stars": 5}`)
	s.documentedFor(myRatingPath, "put", http.StatusConflict, res)
	if !strings.Contains(res.Body.String(), "urn:tripmind:problem:check-in-required") {
		t.Fatalf("body = %s, want check-in-required", res.Body.String())
	}
	if rows := s.count(`SELECT count(*) FROM place_reviews WHERE account_id = $1`, activityMember); rows != 0 {
		t.Fatalf("place_reviews rows = %d, want 0", rows)
	}
}

// TestRateValidationAndFramingPreserveExistingRating covers T03.1-AC-03.
func TestRateValidationAndFramingPreserveExistingRating(t *testing.T) {
	s := newActivityServer(t)
	s.clock.Set(time.Date(2026, 12, 8, 4, 0, 0, 0, time.UTC))
	s.checkedIn(http.StatusCreated, s.checkIn(activityMember, "p079"))
	s.clock.Set(time.Date(2026, 12, 8, 5, 0, 0, 0, time.UTC))
	s.rated(http.StatusOK, s.ratePlace(activityMember, "p079", `{"stars": 3}`))

	invalidJSON := []string{
		`{"stars": 0}`, `{"stars": 6}`, `{"stars": 3.5}`, `{"stars": "4"}`,
		`{"stars": true}`, `{"stars": null}`, `{}`, `[4]`, `{"stars": 4, "accountId": "` + activityOther + `"}`,
	}
	for _, payload := range invalidJSON {
		res := s.ratePlace(activityMember, "p079", payload)
		s.documentedFor(myRatingPath, "put", http.StatusUnprocessableEntity, res)
		if !strings.Contains(res.Body.String(), "urn:tripmind:problem:invalid-input") {
			t.Fatalf("payload %s: body = %s, want invalid-input", payload, res.Body.String())
		}
	}

	res415 := s.sendJSON(http.MethodPut, "/places/p079/my-rating", activityMember, "text/plain", `{"stars": 4}`)
	s.documentedFor(myRatingPath, "put", http.StatusUnsupportedMediaType, res415)

	res400 := s.sendJSON(http.MethodPut, "/places/p079/my-rating", activityMember, "application/json", `{"stars":`)
	s.documentedFor(myRatingPath, "put", http.StatusBadRequest, res400)

	if stars := s.count(`SELECT stars FROM place_reviews WHERE account_id = $1 AND place_id = 'p079'`, activityMember); stars != 3 {
		t.Fatalf("stored stars = %d, want unchanged 3", stars)
	}
}

// TestRateContractCheckOrder covers T03.1-AC-04.
func TestRateContractCheckOrder(t *testing.T) {
	s := newActivityServer(t)
	// Publish a newer release that omits p019 and activate it so p019 is
	// retired, and publish an inactive release containing samplePlaceID.
	base := loadRepositoryRelease(t)
	retired := withoutPlace(t, base, "p019")
	s.publishRelease(retired)
	s.activate(retired.Version)

	inactive := withSamplePlace(t, base)
	inactive.Version = "hcm-r4"
	inactive.Prices.Version, inactive.Holidays.Version = "hcm-r4", "hcm-r4"
	s.publishRelease(inactive)
	s.activate(retired.Version)

	// With active release: 404 outranks 422 and 409.
	for _, placeID := range []string{"p999", "p019", samplePlaceID, strings.Repeat("p", 65)} {
		res := s.ratePlace(activityMember, placeID, `{"stars": 0}`)
		s.documentedFor(myRatingPath, "put", http.StatusNotFound, res)
	}

	// Active place with no check-in + invalid stars: 422 outranks 409.
	res422 := s.ratePlace(activityMember, "p002", `{"stars": 0}`)
	s.documentedFor(myRatingPath, "put", http.StatusUnprocessableEntity, res422)

	// No active release: 503 outranks 404, 422, and 409.
	s.exec(`UPDATE checked_releases SET is_active = false`)
	for _, placeID := range []string{"p079", "p999", strings.Repeat("p", 65)} {
		res503 := s.ratePlace(activityMember, placeID, `{"stars": 0}`)
		s.documentedFor(myRatingPath, "put", http.StatusServiceUnavailable, res503)
	}
}

// TestRateReplacesExistingAndHandlesConcurrency covers T03.1-AC-05.
func TestRateReplacesExistingAndHandlesConcurrency(t *testing.T) {
	s := newActivityServer(t)
	s.clock.Set(time.Date(2026, 12, 8, 4, 0, 0, 0, time.UTC))
	s.checkedIn(http.StatusCreated, s.checkIn(activityMember, "p079"))

	s.clock.Set(time.Date(2026, 12, 8, 5, 0, 0, 0, time.UTC))
	s.rated(http.StatusOK, s.ratePlace(activityMember, "p079", `{"stars": 4}`))

	// Second check-in on a later local day.
	s.clock.Set(time.Date(2026, 12, 10, 4, 0, 0, 0, time.UTC))
	s.checkedIn(http.StatusCreated, s.checkIn(activityMember, "p079"))

	s.clock.Set(time.Date(2026, 12, 10, 5, 0, 0, 0, time.UTC))
	rerated := s.rated(http.StatusOK, s.ratePlace(activityMember, "p079", `{"stars": 2}`))
	if rerated.Stars != 2 || rerated.RatedAt != "2026-12-10T05:00:00Z" {
		t.Fatalf("rerated = %+v", rerated)
	}

	// Verify check_in_id points to the latest check-in.
	if matches := s.count(`SELECT count(*) FROM place_reviews pr
		JOIN place_check_ins pc ON pc.id = pr.check_in_id
		WHERE pr.account_id = $1 AND pr.place_id = 'p079' AND pc.local_date = '2026-12-10'`, activityMember); matches != 1 {
		t.Fatalf("latest check-in match count = %d, want 1", matches)
	}

	// Repeating the same stars advances ratedAt.
	s.clock.Set(time.Date(2026, 12, 10, 6, 0, 0, 0, time.UTC))
	repeated := s.rated(http.StatusOK, s.ratePlace(activityMember, "p079", `{"stars": 2}`))
	if repeated.Stars != 2 || repeated.RatedAt != "2026-12-10T06:00:00Z" {
		t.Fatalf("repeated = %+v", repeated)
	}

	// Concurrent rating updates leave one valid row without server errors.
	s.clock.Set(time.Date(2026, 12, 10, 7, 0, 0, 0, time.UTC))
	const workers = 6
	var wg sync.WaitGroup
	statuses := make([]int, workers)
	for i := range workers {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			star := "3"
			if idx%2 == 0 {
				star = "5"
			}
			res := s.ratePlace(activityMember, "p079", `{"stars": `+star+`}`)
			statuses[idx] = res.Code
		}(i)
	}
	wg.Wait()
	for i, code := range statuses {
		if code != http.StatusOK {
			t.Fatalf("concurrent worker %d status = %d, want 200", i, code)
		}
	}
	if rows := s.count(`SELECT count(*) FROM place_reviews WHERE account_id = $1 AND place_id = 'p079'`, activityMember); rows != 1 {
		t.Fatalf("place_reviews rows after concurrency = %d, want 1", rows)
	}
}

// TestRateAccessControlsAndIsolation covers T03.1-AC-06.
func TestRateAccessControlsAndIsolation(t *testing.T) {
	s := newActivityServer(t)
	s.clock.Set(time.Date(2026, 12, 8, 4, 0, 0, 0, time.UTC))
	s.checkedIn(http.StatusCreated, s.checkIn(activityMember, "p079"))

	// Signed-out -> 401.
	res401 := s.sendJSON(http.MethodPut, "/places/p079/my-rating", "", "application/json", `{"stars": 4}`)
	s.documentedFor(myRatingPath, "put", http.StatusUnauthorized, res401)

	// Ineligible accounts -> 403.
	for _, acct := range []string{activityPending, activitySuspended, activityBusiness, activityAdmin} {
		res403 := s.ratePlace(acct, "p079", `{"stars": 4}`)
		s.documentedFor(myRatingPath, "put", http.StatusForbidden, res403)
	}

	// Concurrent suspension committed while rating waits on LockActivityMember -> 403.
	req := httptest.NewRequest(http.MethodPut, "/places/p079/my-rating", strings.NewReader(`{"stars": 4}`))
	req.Header.Set("Authorization", s.bearer(activityOther))
	req.Header.Set("Content-Type", "application/json")
	s.clock.Set(time.Date(2026, 12, 8, 4, 0, 0, 0, time.UTC))
	s.checkedIn(http.StatusCreated, s.checkIn(activityOther, "p079"))
	resRace := s.sendDuringSuspension(activityOther, req)
	s.documentedFor(myRatingPath, "put", http.StatusForbidden, resRace)
	if rows := s.count(`SELECT count(*) FROM place_reviews WHERE account_id = $1`, activityOther); rows != 0 {
		t.Fatalf("suspended member wrote %d rows, want 0", rows)
	}

	// Query parameter accountId does not affect another member.
	s.rated(http.StatusOK, s.sendJSON(http.MethodPut, "/places/p079/my-rating?accountId="+activityOther, activityMember, "application/json", `{"stars": 5}`))
	if rows := s.count(`SELECT count(*) FROM place_reviews WHERE account_id = $1`, activityOther); rows != 0 {
		t.Fatalf("other member rows = %d, want 0", rows)
	}
}
