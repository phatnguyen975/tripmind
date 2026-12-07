//go:build integration

package placesintegration

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi/placesapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
)

type myActivityBody struct {
	PlaceID         string      `json:"placeId"`
	Available       bool        `json:"available"`
	SavedAt         *string     `json:"savedAt"`
	VisitCount      int         `json:"visitCount"`
	LastCheckedInAt *string     `json:"lastCheckedInAt"`
	CheckedInToday  bool        `json:"checkedInToday"`
	MyRating        *ratingBody `json:"myRating"`
	CanRate         bool        `json:"canRate"`
}

func (s *activityServer) myActivity(account, placeID string) *httptest.ResponseRecorder {
	s.t.Helper()
	return s.send(http.MethodGet, "/places/"+placeID+"/my-activity", account)
}

func (s *activityServer) readMyActivity(status int, response *httptest.ResponseRecorder) myActivityBody {
	s.t.Helper()
	s.documentedFor(myActivityPath, "get", status, response)
	var body myActivityBody
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		s.t.Fatalf("my-activity body %q: %v", response.Body.String(), err)
	}
	return body
}

// TestMyPlaceActivitySummaryAndRatingReflection covers T03.2-AC-01.
func TestMyPlaceActivitySummaryAndRatingReflection(t *testing.T) {
	s := newActivityServer(t)

	// Unsaved, unvisited active place.
	empty := s.readMyActivity(http.StatusOK, s.myActivity(activityMember, "p079"))
	if empty.PlaceID != "p079" || !empty.Available || empty.SavedAt != nil || empty.VisitCount != 0 ||
		empty.LastCheckedInAt != nil || empty.CheckedInToday || empty.MyRating != nil || empty.CanRate {
		t.Fatalf("empty activity = %+v", empty)
	}

	// Save p002 and check in on 2026-12-06 and 2026-12-08.
	s.clock.Set(time.Date(2026, 12, 1, 1, 0, 0, 0, time.UTC))
	s.documentedFor(savedPlacePath, "put", http.StatusCreated, s.send(http.MethodPut, "/saved-places/p002", activityMember))

	s.clock.Set(time.Date(2026, 12, 6, 4, 0, 0, 0, time.UTC))
	s.checkedIn(http.StatusCreated, s.checkIn(activityMember, "p002"))

	s.clock.Set(time.Date(2026, 12, 8, 4, 0, 0, 0, time.UTC))
	s.checkedIn(http.StatusCreated, s.checkIn(activityMember, "p002"))

	beforeRating := s.readMyActivity(http.StatusOK, s.myActivity(activityMember, "p002"))
	if beforeRating.PlaceID != "p002" || !beforeRating.Available ||
		beforeRating.SavedAt == nil || *beforeRating.SavedAt != "2026-12-01T01:00:00Z" ||
		beforeRating.VisitCount != 2 ||
		beforeRating.LastCheckedInAt == nil || *beforeRating.LastCheckedInAt != "2026-12-08T04:00:00Z" ||
		!beforeRating.CheckedInToday || beforeRating.MyRating != nil || !beforeRating.CanRate {
		t.Fatalf("beforeRating = %+v", beforeRating)
	}

	s.clock.Set(time.Date(2026, 12, 8, 5, 30, 0, 0, time.UTC))
	s.rated(http.StatusOK, s.ratePlace(activityMember, "p002", `{"stars": 4}`))

	afterRating := s.readMyActivity(http.StatusOK, s.myActivity(activityMember, "p002"))
	if afterRating.MyRating == nil || afterRating.MyRating.Stars != 4 || afterRating.MyRating.RatedAt != "2026-12-08T05:30:00Z" {
		t.Fatalf("afterRating.MyRating = %+v", afterRating.MyRating)
	}
}

// TestMyPlaceActivityHoChiMinhMidnightBoundary covers T03.2-AC-02.
func TestMyPlaceActivityHoChiMinhMidnightBoundary(t *testing.T) {
	s := newActivityServer(t)

	// 2026-12-08 23:50+07:00 == 2026-12-08T16:50:00Z
	s.clock.Set(time.Date(2026, 12, 8, 16, 50, 0, 0, time.UTC))
	s.checkedIn(http.StatusCreated, s.checkIn(activityMember, "p079"))

	// 2026-12-08 23:59+07:00 == 2026-12-08T16:59:00Z
	s.clock.Set(time.Date(2026, 12, 8, 16, 59, 0, 0, time.UTC))
	sameDay := s.readMyActivity(http.StatusOK, s.myActivity(activityMember, "p079"))
	if !sameDay.CheckedInToday || sameDay.VisitCount != 1 || !sameDay.CanRate {
		t.Fatalf("sameDay = %+v, want checkedInToday=true", sameDay)
	}

	// 2026-12-09 00:00+07:00 == 2026-12-08T17:00:00Z
	s.clock.Set(time.Date(2026, 12, 8, 17, 0, 0, 0, time.UTC))
	nextDay := s.readMyActivity(http.StatusOK, s.myActivity(activityMember, "p079"))
	if nextDay.CheckedInToday || nextDay.VisitCount != 1 || !nextDay.CanRate ||
		nextDay.LastCheckedInAt == nil || *nextDay.LastCheckedInAt != "2026-12-08T16:50:00Z" {
		t.Fatalf("nextDay = %+v, want checkedInToday=false with preserved visit", nextDay)
	}
}

// TestMyPlaceActivityRetiredInactiveAndNotFound covers T03.2-AC-03.
func TestMyPlaceActivityRetiredInactiveAndNotFound(t *testing.T) {
	s := newActivityServer(t)

	s.clock.Set(time.Date(2026, 12, 8, 1, 0, 0, 0, time.UTC))
	s.documentedFor(savedPlacePath, "put", http.StatusCreated, s.send(http.MethodPut, "/saved-places/p019", activityMember))
	s.checkedIn(http.StatusCreated, s.checkIn(activityMember, "p019"))
	s.rated(http.StatusOK, s.ratePlace(activityMember, "p019", `{"stars": 3}`))

	// Retire p019 in a new active release and publish an inactive release with samplePlaceID.
	base := loadRepositoryRelease(t)
	retired := withoutPlace(t, base, "p019")
	s.publishRelease(retired)
	s.activate(retired.Version)

	inactive := withSamplePlace(t, base)
	inactive.Version = "hcm-r4"
	inactive.Prices.Version, inactive.Holidays.Version = "hcm-r4", "hcm-r4"
	s.publishRelease(inactive)
	s.activate(retired.Version)

	retiredAct := s.readMyActivity(http.StatusOK, s.myActivity(activityMember, "p019"))
	if retiredAct.Available || retiredAct.CanRate || retiredAct.SavedAt == nil ||
		retiredAct.VisitCount != 1 || !retiredAct.CheckedInToday ||
		retiredAct.MyRating == nil || retiredAct.MyRating.Stars != 3 {
		t.Fatalf("retiredAct = %+v", retiredAct)
	}

	inactiveAct := s.readMyActivity(http.StatusOK, s.myActivity(activityMember, samplePlaceID))
	if inactiveAct.Available || inactiveAct.CanRate || inactiveAct.VisitCount != 0 {
		t.Fatalf("inactiveAct = %+v", inactiveAct)
	}

	for _, missing := range []string{"p999", strings.Repeat("p", 65)} {
		s.documentedFor(myActivityPath, "get", http.StatusNotFound, s.myActivity(activityMember, missing))
	}

	// No active release: published places return 200 with available=false, canRate=false;
	// never-published places still return 404.
	s.exec(`UPDATE checked_releases SET is_active = false`)
	noReleaseAct := s.readMyActivity(http.StatusOK, s.myActivity(activityMember, "p019"))
	if noReleaseAct.Available || noReleaseAct.CanRate || noReleaseAct.VisitCount != 1 {
		t.Fatalf("noReleaseAct = %+v", noReleaseAct)
	}
	s.documentedFor(myActivityPath, "get", http.StatusNotFound, s.myActivity(activityMember, "p999"))
}

// TestMyPlaceActivityAccessControlsAndQueryIsolation covers T03.2-AC-04.
func TestMyPlaceActivityAccessControlsAndQueryIsolation(t *testing.T) {
	s := newActivityServer(t)
	s.clock.Set(time.Date(2026, 12, 8, 4, 0, 0, 0, time.UTC))
	s.checkedIn(http.StatusCreated, s.checkIn(activityOther, "p079"))
	s.rated(http.StatusOK, s.ratePlace(activityOther, "p079", `{"stars": 5}`))

	s.documentedFor(myActivityPath, "get", http.StatusUnauthorized, s.myActivity("", "p079"))
	for _, acct := range []string{activityPending, activitySuspended, activityBusiness, activityAdmin} {
		s.documentedFor(myActivityPath, "get", http.StatusForbidden, s.myActivity(acct, "p079"))
	}

	// Passing ?accountId=other does not leak activityOther's visit or rating.
	got := s.readMyActivity(http.StatusOK, s.send(http.MethodGet, "/places/p079/my-activity?accountId="+activityOther, activityMember))
	if got.VisitCount != 0 || got.MyRating != nil || got.CanRate || got.SavedAt != nil {
		t.Fatalf("leaked other member activity: %+v", got)
	}
}

// TestDiscoverySeparationAndLogConfidentiality covers T03.2-AC-05.
func TestDiscoverySeparationAndLogConfidentiality(t *testing.T) {
	s := newActivityServer(t)

	// Capture slog output to verify personal fields are not logged.
	var logBuf bytes.Buffer
	prevLogger := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logBuf, nil)))
	defer slog.SetDefault(prevLogger)

	// Build a combined router exposing both FEAT-002 discovery and FEAT-005 activity.
	catalog := postgres.PlaceCatalog{Pool: s.pool}
	activity := postgres.PlaceActivity{Pool: s.pool}
	urls := mediaURLs(t)
	combined := httpapi.NewRouter("")
	placesapi.RegisterRoutes(combined, placesapi.Services{
		FilterOptions: places.FilterOptionsReader{Store: catalog},
		Search:        places.Searcher{Store: catalog, Media: urls},
		Details:       places.DetailsReader{Store: catalog, Media: urls},
	})
	placesapi.RegisterActivityRoutes(combined, placesapi.ActivityServices{
		Authorization: accounts.Authorization{Tokens: s.tokens, Store: postgres.AccountSessions{Pool: s.pool}},
		Save:          places.PlaceSaver{Store: activity, Media: urls, Now: s.clock.Now},
		Remove:        places.PlaceRemover{Store: activity},
		List:          places.PlaceLister{Store: activity, Media: urls},
		CheckIn:       places.CheckInRecorder{Store: activity, Now: s.clock.Now},
		Visited:       places.VisitedLister{Store: activity},
		Rate:          places.PlaceRater{Store: activity, Now: s.clock.Now},
		MyActivity:    places.PlaceActivityReader{Store: activity, Now: s.clock.Now},
	})
	s.handler = combined

	// Lan saves, checks in, and rates p079.
	s.clock.Set(time.Date(2026, 12, 8, 4, 0, 0, 0, time.UTC))
	s.documentedFor(savedPlacePath, "put", http.StatusCreated, s.send(http.MethodPut, "/saved-places/p079", activityMember))
	s.checkedIn(http.StatusCreated, s.checkIn(activityMember, "p079"))
	s.rated(http.StatusOK, s.ratePlace(activityMember, "p079", `{"stars": 4}`))

	// Public discovery with and without Lan's session must be identical.
	for _, target := range []string{"/places?type=market", "/places/p079"} {
		anon := s.send(http.MethodGet, target, "")
		authed := s.send(http.MethodGet, target, activityMember)
		if anon.Code != http.StatusOK || authed.Code != http.StatusOK {
			t.Fatalf("%s statuses: anon=%d authed=%d", target, anon.Code, authed.Code)
		}
		if anon.Body.String() != authed.Body.String() {
			t.Fatalf("%s differed with session:\nanon: %s\nauthed: %s", target, anon.Body.String(), authed.Body.String())
		}
	}

	// Minh sees none of Lan's activity.
	minh := s.readMyActivity(http.StatusOK, s.myActivity(activityOther, "p079"))
	if minh.MyRating != nil || minh.VisitCount != 0 || minh.SavedAt != nil || minh.CanRate {
		t.Fatalf("minh saw Lan's activity: %+v", minh)
	}

	// Logs must not contain member email or display name.
	logs := logBuf.String()
	for _, sensitive := range []string{"member@example.test", "other@example.test", "Synthetic"} {
		if strings.Contains(logs, sensitive) {
			t.Fatalf("log output leaked %q: %s", sensitive, logs)
		}
	}
}
