//go:build integration

package placesintegration

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// checkInBody is the contract's check-in result.
type checkInBody struct {
	CheckIn struct {
		CheckedInAt string `json:"checkedInAt"`
		LocalDate   string `json:"localDate"`
	} `json:"checkIn"`
	NewVisit   bool `json:"newVisit"`
	VisitCount int  `json:"visitCount"`
}

func (s *activityServer) checkIn(account, placeID string) *httptest.ResponseRecorder {
	s.t.Helper()
	return s.send(http.MethodPost, "/places/"+placeID+"/check-ins", account)
}

// checkedIn requires the documented response of the status and decodes it.
func (s *activityServer) checkedIn(status int, response *httptest.ResponseRecorder) checkInBody {
	s.t.Helper()
	s.documentedFor(checkInsPath, "post", status, response)
	var body checkInBody
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		s.t.Fatalf("check-in body %q: %v", response.Body.String(), err)
	}
	return body
}

func (body checkInBody) is(checkedInAt, localDate string, newVisit bool, visitCount int) bool {
	return body.CheckIn.CheckedInAt == checkedInAt && body.CheckIn.LocalDate == localDate &&
		body.NewVisit == newVisit && body.VisitCount == visitCount
}

// visits counts the account's stored check-ins at the place with that time.
func (s *activityServer) visits(account, placeID, checkedInAt string) int {
	s.t.Helper()
	return s.count(`SELECT count(*) FROM place_check_ins WHERE account_id = $1 AND place_id = $2 AND checked_in_at = $3::timestamptz`,
		account, placeID, checkedInAt)
}

func (s *activityServer) checkInRows() int {
	s.t.Helper()
	return s.count(`SELECT count(*) FROM place_check_ins`)
}

// TestCheckInRecordsAVisitAtAnActiveReleasePlace covers T02.1-AC-01.
func TestCheckInRecordsAVisitAtAnActiveReleasePlace(t *testing.T) {
	s := newActivityServer(t)
	// Another member's visit to the place and this member's visit elsewhere do
	// not count.
	s.exec(`INSERT INTO place_check_ins (id, account_id, place_id, checked_in_at) VALUES
		(gen_random_uuid(), $1, 'p079', '2026-12-01T04:00:00Z'), (gen_random_uuid(), $2, 'p002', '2026-12-01T04:00:00Z')`,
		activityOther, activityMember)
	s.clock.Set(time.Date(2026, 12, 8, 4, 0, 0, 0, time.UTC))

	body := s.checkedIn(http.StatusCreated, s.checkIn(activityMember, "p079"))
	if !body.is("2026-12-08T04:00:00Z", "2026-12-08", true, 1) {
		t.Fatalf("check-in = %+v; want a new first visit at the controlled clock on 2026-12-08", body)
	}
	if got := s.visits(activityMember, "p079", "2026-12-08T04:00:00Z"); got != 1 {
		t.Fatalf("rows for the session account and place = %d; want 1", got)
	}
	if got := s.checkInRows(); got != 3 {
		t.Fatalf("check-in rows = %d; want the two seeded and the new one", got)
	}

	// The day is the Ho Chi Minh City one the stored row holds, not the UTC one.
	s.clock.Set(time.Date(2026, 12, 8, 18, 0, 0, 0, time.UTC))
	body = s.checkedIn(http.StatusCreated, s.checkIn(activityOther, "p002"))
	if !body.is("2026-12-08T18:00:00Z", "2026-12-09", true, 1) {
		t.Fatalf("check-in at 01:00 local = %+v; want local date 2026-12-09", body)
	}
}

// TestCheckInUsesTheServerTimeAndIgnoresTheBody covers T02.1-AC-02.
func TestCheckInUsesTheServerTimeAndIgnoresTheBody(t *testing.T) {
	s := newActivityServer(t)
	s.clock.Set(time.Date(2026, 12, 8, 7, 0, 0, 0, time.UTC))

	for placeID, content := range map[string]string{
		"p079": `{"checkedInAt":"2026-11-01T09:00:00Z","accountId":"` + activityOther + `"}`,
		"p002": `{not json`,
	} {
		request := newRequest(http.MethodPost, "/places/"+placeID+"/check-ins", s.bearer(activityMember))
		request.Header.Set("Content-Type", "application/json")
		request.Body = io.NopCloser(strings.NewReader(content))
		body := s.checkedIn(http.StatusCreated, s.sendRequest(request))
		if !body.is("2026-12-08T07:00:00Z", "2026-12-08", true, 1) {
			t.Fatalf("%s: check-in = %+v; want the server time", placeID, body)
		}
		if got := s.visits(activityMember, placeID, "2026-12-08T07:00:00Z"); got != 1 {
			t.Fatalf("%s: rows at the server time = %d; want 1", placeID, got)
		}
	}
	if got := s.checkInRows(); got != 2 {
		t.Fatalf("check-in rows = %d; want one per request, all owned by the session account", got)
	}
}

// TestCheckInRejectsPlacesOutsideTheActiveRelease covers T02.1-AC-03.
func TestCheckInRejectsPlacesOutsideTheActiveRelease(t *testing.T) {
	s := newActivityServer(t)
	// p151 exists only in an inactive fixture release published after hcm-r1.
	s.publishRelease(withSamplePlace(t, loadRepositoryRelease(t)))
	s.activate("hcm-r1")

	long := "p" + strings.Repeat("9", 70)
	for _, id := range []string{"p999", samplePlaceID, "%20", "%00", "%FF", long} {
		response := s.checkIn(activityMember, id)
		s.documentedFor(checkInsPath, "post", http.StatusNotFound, response)
		if got := problemType(t, response); got != "place-not-found" {
			t.Errorf("check in at %q problem = %s; want place-not-found", id, got)
		}
	}

	s.exec(`UPDATE checked_releases SET is_active = false`)
	for _, id := range []string{"p079", "p999", "%00", long} {
		response := s.checkIn(activityMember, id)
		s.documentedFor(checkInsPath, "post", http.StatusServiceUnavailable, response)
		if got := problemType(t, response); got != "places-unavailable" {
			t.Errorf("check in at %q without a release problem = %s; want places-unavailable", id, got)
		}
	}
	if got := s.checkInRows(); got != 0 {
		t.Fatalf("rows after rejected check-ins = %d; want 0", got)
	}
}

// TestCheckInLeavesTheWantToGoListUnchanged covers T02.1-AC-04.
func TestCheckInLeavesTheWantToGoListUnchanged(t *testing.T) {
	s := newActivityServer(t)
	s.documentedFor(savedPlacePath, "put", http.StatusCreated, s.save(activityMember, "p079"))

	s.clock.Set(time.Date(2026, 12, 9, 4, 0, 0, 0, time.UTC))
	s.checkedIn(http.StatusCreated, s.checkIn(activityMember, "p079"))
	s.checkedIn(http.StatusCreated, s.checkIn(activityMember, "p002"))

	if s.savedRows(activityMember) != 1 || s.count(`SELECT count(*) FROM saved_places WHERE place_id = 'p079'`) != 1 {
		t.Fatalf("saved rows = %d; want exactly p079", s.savedRows(activityMember))
	}
	response := s.send(http.MethodGet, "/saved-places", activityMember)
	s.documentedFor(savedPlacesPath, "get", http.StatusOK, response)
	var list struct {
		Items []savedBody `json:"items"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 1 || list.Items[0].ID != "p079" || list.Items[0].SavedAt != savedAtFirst {
		t.Fatalf("want-to-go list = %+v; want p079 with its original savedAt", list.Items)
	}
}

// TestCheckInRequiresAnEligibleMember covers T02.1-AC-05.
func TestCheckInRequiresAnEligibleMember(t *testing.T) {
	s := newActivityServer(t)
	const target = "/places/p002/check-ins"

	t.Run("signed out and invalid tokens receive 401", func(t *testing.T) {
		expired, err := s.tokens.Issue(activityMember, 1, time.Now().Add(-time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		for name, header := range map[string]string{"signed out": "", "invalid": "Bearer not-a-token", "expired": "Bearer " + expired} {
			response := s.sendRequest(newRequest(http.MethodPost, target, header))
			s.documentedFor(checkInsPath, "post", http.StatusUnauthorized, response)
			if got := problemType(t, response); got != "invalid-access-token" {
				t.Errorf("%s: %s", name, got)
			}
		}
	})

	t.Run("ineligible accounts receive 403, with or without a release", func(t *testing.T) {
		for _, release := range []bool{true, false} {
			if !release {
				s.exec(`UPDATE checked_releases SET is_active = false`)
			}
			for name, account := range map[string]string{
				"pending": activityPending, "suspended": activitySuspended, "business": activityBusiness, "administrator": activityAdmin,
			} {
				response := s.checkIn(account, "p002")
				s.documentedFor(checkInsPath, "post", http.StatusForbidden, response)
				if got := problemType(t, response); got != "access-denied" {
					t.Errorf("%s (release %t): %s", name, release, got)
				}
			}
		}
		s.exec(`UPDATE checked_releases SET is_active = true WHERE version = 'hcm-r1'`)
	})

	t.Run("a member suspended after sign-in is refused with the same token", func(t *testing.T) {
		header := s.bearer(activityOther)
		s.exec(`UPDATE accounts SET status = 'suspended' WHERE id = $1`, activityOther)
		response := s.sendRequest(newRequest(http.MethodPost, target, header))
		s.documentedFor(checkInsPath, "post", http.StatusForbidden, response)
		s.exec(`UPDATE accounts SET status = 'active' WHERE id = $1`, activityOther)
	})

	if got := s.checkInRows(); got != 0 {
		t.Fatalf("rows after refused check-ins = %d; want 0", got)
	}

	t.Run("an account identifier records nothing for another member", func(t *testing.T) {
		request := newRequest(http.MethodPost, target+"?accountId="+activityOther, s.bearer(activityMember))
		request.Body = io.NopCloser(strings.NewReader(`{"accountId":"` + activityOther + `"}`))
		s.checkedIn(http.StatusCreated, s.sendRequest(request))
		if got := s.count(`SELECT count(*) FROM place_check_ins WHERE account_id = $1`, activityMember); got != 1 || s.checkInRows() != 1 {
			t.Fatalf("member rows %d of %d; want the visit owned by the session account only", got, s.checkInRows())
		}
	})
}

// TestCheckInRacingASuspensionIsDenied covers T02.1-AC-05: a suspension that
// commits after the token check and before the write leaves nothing behind.
func TestCheckInRacingASuspensionIsDenied(t *testing.T) {
	s := newActivityServer(t)
	response := s.sendDuringSuspension(activityMember, newRequest(http.MethodPost, "/places/p002/check-ins", s.bearer(activityMember)))

	s.documentedFor(checkInsPath, "post", http.StatusForbidden, response)
	if got := problemType(t, response); got != "access-denied" {
		t.Errorf("problem = %s; want access-denied", got)
	}
	if got := s.checkInRows(); got != 0 {
		t.Errorf("check-in rows for the suspended member = %d; want 0", got)
	}
}

// TestCheckInRepeatOnTheSameDayReturnsTheExistingVisit covers T02.2-AC-01.
func TestCheckInRepeatOnTheSameDayReturnsTheExistingVisit(t *testing.T) {
	s := newActivityServer(t)
	s.clock.Set(time.Date(2026, 12, 8, 2, 0, 0, 0, time.UTC))
	s.checkedIn(http.StatusCreated, s.checkIn(activityMember, "p079"))

	s.clock.Set(time.Date(2026, 12, 8, 11, 0, 0, 0, time.UTC))
	body := s.checkedIn(http.StatusOK, s.checkIn(activityMember, "p079"))
	if !body.is("2026-12-08T02:00:00Z", "2026-12-08", false, 1) {
		t.Fatalf("repeat = %+v; want the 09:00 visit, unchanged", body)
	}
	if s.checkInRows() != 1 || s.visits(activityMember, "p079", "2026-12-08T02:00:00Z") != 1 {
		t.Fatalf("check-in rows = %d; want the one visit of the day", s.checkInRows())
	}
}

// TestCheckInRepeatReturnsTheMembersOwnVisit covers T02.4-AC-01: another
// member's visit to the place that day is never the answer to a repeat. Both
// members repeat, so a read across members is wrong for one of them whichever
// visit it finds.
func TestCheckInRepeatReturnsTheMembersOwnVisit(t *testing.T) {
	s := newActivityServer(t)
	s.checkInAt(activityMember, "p002", time.Date(2026, 12, 8, 2, 0, 0, 0, time.UTC))
	s.checkInAt(activityOther, "p002", time.Date(2026, 12, 8, 3, 0, 0, 0, time.UTC))

	s.clock.Set(time.Date(2026, 12, 8, 11, 0, 0, 0, time.UTC))
	for account, checkedInAt := range map[string]string{
		activityMember: "2026-12-08T02:00:00Z",
		activityOther:  "2026-12-08T03:00:00Z",
	} {
		body := s.checkedIn(http.StatusOK, s.checkIn(account, "p002"))
		if !body.is(checkedInAt, "2026-12-08", false, 1) {
			t.Errorf("repeat by %s = %+v; want checkedInAt %s, its own single visit", account, body, checkedInAt)
		}
	}
}

// TestCheckInStartsANewDayAtLocalMidnight covers T02.2-AC-02. Ho Chi Minh City
// midnight is 17:00 UTC.
func TestCheckInStartsANewDayAtLocalMidnight(t *testing.T) {
	s := newActivityServer(t)
	at := func(hour, minute, second int) {
		s.clock.Set(time.Date(2026, 12, 8, hour, minute, second, 0, time.UTC))
	}
	expect := func(status int, placeID, checkedInAt, localDate string, visitCount int) {
		t.Helper()
		body := s.checkedIn(status, s.checkIn(activityMember, placeID))
		if !body.is(checkedInAt, localDate, status == http.StatusCreated, visitCount) {
			t.Fatalf("%s = %+v; want %s on %s with %d visits", placeID, body, checkedInAt, localDate, visitCount)
		}
	}

	at(10, 0, 0)
	expect(http.StatusCreated, "p002", "2026-12-08T10:00:00Z", "2026-12-08", 1)
	at(16, 59, 59)
	expect(http.StatusOK, "p002", "2026-12-08T10:00:00Z", "2026-12-08", 1)
	at(17, 0, 0)
	expect(http.StatusCreated, "p002", "2026-12-08T17:00:00Z", "2026-12-09", 2)

	at(16, 50, 0)
	expect(http.StatusCreated, "p079", "2026-12-08T16:50:00Z", "2026-12-08", 1)
	at(17, 5, 0)
	expect(http.StatusCreated, "p079", "2026-12-08T17:05:00Z", "2026-12-09", 2)
	// A repeat returns the visit of its own day, not an earlier one.
	at(17, 6, 0)
	expect(http.StatusOK, "p079", "2026-12-08T17:05:00Z", "2026-12-09", 2)
}

// TestConcurrentCheckInsRecordOneVisit covers T02.2-AC-03: requests that reach
// separate database sessions on one day all answer with one visit.
func TestConcurrentCheckInsRecordOneVisit(t *testing.T) {
	s := newActivityServer(t)
	// Every request reads a different time, so equal answers come from the one
	// stored visit.
	s.clock.tick = time.Second
	authorization := s.bearer(activityMember)

	const writers = 8
	responses := make([]*httptest.ResponseRecorder, writers)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range writers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			responses[i] = s.sendRequest(newRequest(http.MethodPost, "/places/p002/check-ins", authorization))
		}()
	}
	close(start)
	wg.Wait()

	created := 0
	var first checkInBody
	for i, response := range responses {
		status := http.StatusOK
		if response.Code == http.StatusCreated {
			status = http.StatusCreated
			created++
		}
		body := s.checkedIn(status, response)
		if i == 0 {
			first = body
		}
		if body.CheckIn != first.CheckIn || body.VisitCount != 1 || body.NewVisit != (status == http.StatusCreated) {
			t.Fatalf("response %d (%d) = %+v; want the visit %+v counted once", i, status, body, first.CheckIn)
		}
	}
	if created != 1 {
		t.Fatalf("%d responses were 201; want exactly one", created)
	}
	if got := s.checkInRows(); got != 1 {
		t.Fatalf("check-in rows = %d; want 1", got)
	}
}

// TestCheckInReturnsAWinnerThatCommitsWhileItWaits covers T02.2-AC-03 without
// relying on timing: the day's visit is still uncommitted when the request
// inserts, so only a later statement can read it, as D-01 requires.
func TestCheckInReturnsAWinnerThatCommitsWhileItWaits(t *testing.T) {
	s := newActivityServer(t)
	response := s.sendWhileUncommitted(newRequest(http.MethodPost, "/places/p002/check-ins", s.bearer(activityMember)),
		`INSERT INTO place_check_ins (id, account_id, place_id, checked_in_at) VALUES (gen_random_uuid(), $1, 'p002', '2026-12-08T01:00:00Z')`,
		activityMember)

	body := s.checkedIn(http.StatusOK, response)
	if !body.is("2026-12-08T01:00:00Z", "2026-12-08", false, 1) {
		t.Fatalf("check-in = %+v; want the winner's visit", body)
	}
	if got := s.checkInRows(); got != 1 {
		t.Fatalf("check-in rows = %d; want 1", got)
	}
}

// TestCheckInRepeatStillAppliesTheChecks covers T02.2-AC-04: an existing visit
// for the day does not get a request past the checks.
func TestCheckInRepeatStillAppliesTheChecks(t *testing.T) {
	s := newActivityServer(t)
	s.checkedIn(http.StatusCreated, s.checkIn(activityMember, "p019"))
	s.checkedIn(http.StatusOK, s.checkIn(activityMember, "p019"))

	refused := func(status int, problem string) {
		t.Helper()
		response := s.checkIn(activityMember, "p019")
		s.documentedFor(checkInsPath, "post", status, response)
		if got := problemType(t, response); got != problem {
			t.Fatalf("problem = %s; want %s", got, problem)
		}
	}
	s.retire("p019")
	refused(http.StatusNotFound, "place-not-found")
	s.exec(`UPDATE checked_releases SET is_active = false`)
	refused(http.StatusServiceUnavailable, "places-unavailable")
	s.exec(`UPDATE accounts SET status = 'suspended' WHERE id = $1`, activityMember)
	refused(http.StatusForbidden, "access-denied")
	if got := s.checkInRows(); got != 1 {
		t.Fatalf("check-in rows = %d; want the one recorded visit", got)
	}
}
