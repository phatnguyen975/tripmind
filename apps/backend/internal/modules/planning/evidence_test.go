package planning_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

var errSource = errors.New("source failed")

// releaseSource is a controlled places planning operation.
type releaseSource struct {
	result   places.PlanningFactsResult
	err      error
	requests []places.PlanningFactsRequest
}

func (s *releaseSource) Read(_ context.Context, request places.PlanningFactsRequest) (places.PlanningFactsResult, error) {
	s.requests = append(s.requests, request)
	return s.result, s.err
}

// calendarSource is a controlled holiday calendar reader.
type calendarSource struct {
	releases []planning.HolidayCalendarRelease
	err      error
	years    [][]int
}

func (s *calendarSource) ActiveHolidayCalendars(_ context.Context, years []int) ([]planning.HolidayCalendarRelease, error) {
	s.years = append(s.years, years)
	var out []planning.HolidayCalendarRelease
	for _, r := range s.releases {
		for _, y := range years {
			if r.Year == y {
				out = append(out, r)
			}
		}
	}
	return out, s.err
}

func day(y int, m time.Month, d int) planning.LocalDate { return planning.NewLocalDate(y, m, d) }

func ptr[T any](v T) *T { return &v }

// facts is a release R2 that holds p001, an outdoor p015 and the option
// p015-m2, and remembers p002 and its option p002-m2 from R1.
func facts() places.PlanningFactsResult {
	return places.PlanningFactsResult{
		Release: places.Release{ID: "r2", Version: "hcm-r2"},
		Places: map[string]places.PlanningPlace{
			"p001": {
				ID: "p001", NameVI: "Bảo tàng", NameEN: ptr("Museum"), TypicalDurationMin: 120,
				WeeklyHours:           [7][]places.Period{1: {{OpensAt: 480, ClosesAt: 1020}}, 6: {{OpensAt: 540, ClosesAt: 1560}}},
				DefaultVisitChargeVND: ptr(int64(40000)),
			},
			"p015": {
				ID: "p015", NameVI: "Chợ", Outdoor: true,
				HolidayHours: map[string][]places.Period{"2027-01-01": {{OpensAt: 600, ClosesAt: 900}}, "2027-02-05": {}},
			},
		},
		Options: map[string]places.PlanningOption{
			"p015-m2": {ID: "p015-m2", PlaceID: "p015", Name: "Nước", PriceVND: 15000, VisitChargeRelation: places.AddOn},
			"p001-m1": {ID: "p001-m1", PlaceID: "p001", Name: "Vé", PriceVND: 40000, VisitChargeRelation: places.CoversVisit},
			"p001-m9": {ID: "p001-m9", PlaceID: "p001", Name: "Khác", PriceVND: 1, VisitChargeRelation: places.Unresolved},
		},
		TravelMinutes: map[places.TravelLeg]int{
			{From: "p001", To: "p015"}: 7, {From: "p015", To: "p001"}: 9, {From: "p001", To: "p001"}: 0, {From: "p015", To: "p015"}: 0,
		},
		RetiredPlaces:  map[string]places.RetiredPlace{"p002": {ID: "p002", NameVI: "Nhà hát", NameEN: ptr("Opera")}},
		RetiredOptions: map[string]places.RetiredOption{"p002-m2": {ID: "p002-m2", PlaceID: "p002", Name: "Vé giảm"}},
	}
}

func request() planning.EvidenceRequest {
	return planning.EvidenceRequest{
		Days:         []planning.TripDay{{Date: day(2026, time.December, 31), OpensAtMinute: 18 * 60, ClosesAtMinute: 26 * 60}},
		StartPlaceID: "p001",
		Itinerary: []planning.ItineraryDate{{Date: day(2026, time.December, 31), Stops: []planning.Stop{
			{ID: "s1", PlaceID: "p015", StartMinute: 19 * 60, EndMinute: 20 * 60,
				Selections: map[planning.ParticipantID][]planning.OptionID{"u1": {"p001-m1", "p002-m2"}, "u2": {"p015-m2"}}},
			{ID: "s2", PlaceID: "p002", StartMinute: 21 * 60, EndMinute: 22 * 60},
		}}},
	}
}

func calendars() []planning.HolidayCalendarRelease {
	return []planning.HolidayCalendarRelease{
		{Year: 2026, Calendar: planning.HolidayCalendar{Version: "VN-2026-r1", CoversFrom: day(2026, 1, 1), CoversTo: day(2026, 12, 31), Holidays: []planning.LocalDate{day(2026, 9, 2)}}},
		{Year: 2027, Calendar: planning.HolidayCalendar{Version: "VN-2027-r1", CoversFrom: day(2027, 1, 1), CoversTo: day(2027, 12, 31), Holidays: []planning.LocalDate{day(2027, 1, 1)}}},
	}
}

func newEvidence(releases *releaseSource, cals *calendarSource) planning.Evidence {
	return planning.Evidence{Releases: releases, Calendars: cals}
}

// FEAT-004-T03.3-AC-01, AC-02: the draft's places and options, including the
// starting place and an option of another place, are requested once each.
func TestEvidenceRequestsEveryPlaceAndOptionOfTheDraft(t *testing.T) {
	releases := &releaseSource{result: facts()}

	if _, err := newEvidence(releases, &calendarSource{releases: calendars()}).Resolve(context.Background(), request()); err != nil {
		t.Fatal(err)
	}

	want := []places.PlanningFactsRequest{{
		PlaceIDs:  []string{"p001", "p015", "p002"},
		OptionIDs: []string{"p001-m1", "p002-m2", "p015-m2"},
	}}
	if len(releases.requests) != 1 || !sameRequest(releases.requests[0], want[0]) {
		t.Errorf("requests = %+v, want %+v", releases.requests, want)
	}
}

// sameRequest compares requests ignoring the order of identifiers.
func sameRequest(a, b places.PlanningFactsRequest) bool {
	sorted := func(ids []string) map[string]int {
		m := map[string]int{}
		for _, id := range ids {
			m[id]++
		}
		return m
	}
	return reflect.DeepEqual(sorted(a.PlaceIDs), sorted(b.PlaceIDs)) && reflect.DeepEqual(sorted(a.OptionIDs), sorted(b.OptionIDs))
}

// FEAT-004-T03.3-AC-01, AC-02, AC-05: the release facts map to the rules'
// inputs.
func TestEvidenceMapsReleaseFactsForTheRules(t *testing.T) {
	got, err := newEvidence(&releaseSource{result: facts()}, &calendarSource{releases: calendars()}).Resolve(context.Background(), request())
	if err != nil {
		t.Fatal(err)
	}

	if got.ReleaseVersion != "hcm-r2" {
		t.Errorf("release version = %q, want hcm-r2", got.ReleaseVersion)
	}
	p001 := got.Facts.Places["p001"]
	if p001.Outdoor || p001.DefaultVisitChargeVnd == nil || *p001.DefaultVisitChargeVnd != 40000 {
		t.Errorf("p001 = %+v", p001)
	}
	if periods := p001.WeeklyPeriods[time.Tuesday]; len(periods) != 1 || periods[0].OpensAtMinute != 480 || periods[0].ClosesAtMinute != 1020 {
		t.Errorf("p001 Tuesday periods = %+v, want 08:00-17:00", periods)
	}
	// places numbers weekdays from Monday, the rules from Sunday.
	if periods := p001.WeeklyPeriods[time.Sunday]; len(periods) != 1 || periods[0].ClosesAtMinute != 1560 {
		t.Errorf("p001 Sunday periods = %+v, want the overnight period", periods)
	}
	if len(p001.WeeklyPeriods[time.Monday]) != 0 {
		t.Errorf("p001 Monday = %+v, want closed", p001.WeeklyPeriods[time.Monday])
	}
	p015 := got.Facts.Places["p015"]
	if !p015.Outdoor || p015.DefaultVisitChargeVnd != nil {
		t.Errorf("p015 = %+v, want outdoor with no default charge", p015)
	}
	hours, ok := p015.HolidayHours[day(2027, 1, 1)]
	if !ok || len(hours) != 1 || hours[0].OpensAtMinute != 600 || hours[0].ClosesAtMinute != 900 {
		t.Errorf("p015 holiday hours on 2027-01-01 = %+v (present=%t)", hours, ok)
	}
	if closure, ok := p015.HolidayHours[day(2027, 2, 5)]; !ok || len(closure) != 0 {
		t.Errorf("p015 verified closure on 2027-02-05 = %+v (present=%t), want a key with no periods", closure, ok)
	}
	if _, ok := got.Facts.Places["p002"]; ok {
		t.Error("p002 is not in the active release and must not be in the facts")
	}
	// Options are looked up by ID: p015-m2 belongs to p015 whatever stop picked it.
	if opt := got.Facts.Options["p015-m2"]; opt.PlaceID != "p015" || opt.PriceVnd != 15000 {
		t.Errorf("option p015-m2 = %+v", opt)
	}
	if _, ok := got.Facts.Options["p002-m2"]; ok {
		t.Error("p002-m2 is not in the active release and must not be in the facts")
	}
	if got.Facts.TravelMinutes[planning.Leg{From: "p001", To: "p015"}] != 7 || got.Facts.TravelMinutes[planning.Leg{From: "p015", To: "p001"}] != 9 {
		t.Errorf("travel minutes = %+v", got.Facts.TravelMinutes)
	}
}

// Places are located for forecasts by their coordinates in the release.
func TestEvidenceLocatesTheReleasePlaces(t *testing.T) {
	result := facts()
	p015 := result.Places["p015"]
	p015.Latitude, p015.Longitude = 10.779722, 106.699167
	result.Places["p015"] = p015

	got, err := newEvidence(&releaseSource{result: result}, &calendarSource{releases: calendars()}).Resolve(context.Background(), request())
	if err != nil {
		t.Fatal(err)
	}
	if want := (planning.Coordinates{Latitude: 10.779722, Longitude: 106.699167}); got.Coordinates["p015"] != want {
		t.Errorf("p015 coordinates = %+v, want %+v", got.Coordinates["p015"], want)
	}
	if _, ok := got.Coordinates["p002"]; ok {
		t.Error("p002 is not in the active release and has no coordinates")
	}
}

// FEAT-004-T03.3-AC-01, AC-02: retired references keep their display names,
// marked unavailable, and unknown ones have none.
func TestEvidenceNamesRetiredReferencesAsUnavailable(t *testing.T) {
	got, err := newEvidence(&releaseSource{result: facts()}, &calendarSource{releases: calendars()}).Resolve(context.Background(), request())
	if err != nil {
		t.Fatal(err)
	}

	if want := (planning.Names{VI: "Chợ", Available: true, Outdoor: true}); got.PlaceNames["p015"] != want {
		t.Errorf("p015 names = %+v, want %+v", got.PlaceNames["p015"], want)
	}
	if n := got.PlaceNames["p001"]; n.VI != "Bảo tàng" || n.EN == nil || *n.EN != "Museum" || !n.Available {
		t.Errorf("p001 names = %+v", n)
	}
	if n := got.PlaceNames["p002"]; n.VI != "Nhà hát" || n.EN == nil || *n.EN != "Opera" || n.Available {
		t.Errorf("p002 names = %+v, want its R1 names marked unavailable", n)
	}
	if n := got.OptionNames["p002-m2"]; n.VI != "Vé giảm" || n.Available {
		t.Errorf("p002-m2 names = %+v, want its R1 name marked unavailable", n)
	}
	if n := got.OptionNames["p015-m2"]; n.VI != "Nước" || !n.Available {
		t.Errorf("p015-m2 names = %+v", n)
	}
	if _, ok := got.OptionNames["unknown"]; ok {
		t.Error("an option no release contains has no names")
	}
}

// FEAT-004-T03.3-AC-03: one active calendar per covered civil year, including
// the year an overnight window runs into.
func TestEvidenceResolvesTheCalendarOfEveryCoveredYear(t *testing.T) {
	cals := &calendarSource{releases: calendars()}

	got, err := newEvidence(&releaseSource{result: facts()}, cals).Resolve(context.Background(), planning.EvidenceRequest{
		Days:         []planning.TripDay{{Date: day(2026, time.December, 31), OpensAtMinute: 18 * 60, ClosesAtMinute: 26 * 60}},
		StartPlaceID: "p001",
	})
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(cals.years, [][]int{{2026, 2027}}) {
		t.Errorf("requested years = %v, want 2026 and 2027 in one read", cals.years)
	}
	if len(got.Calendars) != 2 || got.Calendars[0].Version != "VN-2026-r1" || got.Calendars[1].Version != "VN-2027-r1" {
		t.Fatalf("calendars = %+v, want VN-2026-r1 and VN-2027-r1", got.Calendars)
	}
	if !reflect.DeepEqual(got.Calendars[1].Holidays, []planning.LocalDate{day(2027, 1, 1)}) {
		t.Errorf("VN-2027-r1 holidays = %v, want 2027-01-01", got.Calendars[1].Holidays)
	}
}

func TestEvidenceResolvesNoCalendarForAYearWithoutOne(t *testing.T) {
	got, err := newEvidence(&releaseSource{result: facts()}, &calendarSource{releases: calendars()}).Resolve(context.Background(), planning.EvidenceRequest{
		Days:         []planning.TripDay{{Date: day(2028, time.January, 3), OpensAtMinute: 480, ClosesAtMinute: 1200}},
		StartPlaceID: "p001",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Calendars) != 0 {
		t.Errorf("calendars = %+v, want none for 2028", got.Calendars)
	}
}

// The itinerary's own dates and stop spillover select calendar years too,
// even when no trip day lists them.
func TestEvidenceCoversTheYearsOfStopsThatRunPastMidnight(t *testing.T) {
	cals := &calendarSource{releases: calendars()}
	req := planning.EvidenceRequest{
		StartPlaceID: "p001",
		Itinerary: []planning.ItineraryDate{{Date: day(2026, time.December, 31), Stops: []planning.Stop{
			{ID: "s1", PlaceID: "p001", StartMinute: 23 * 60, EndMinute: 25 * 60},
		}}},
	}

	if _, err := newEvidence(&releaseSource{result: facts()}, cals).Resolve(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(cals.years, [][]int{{2026, 2027}}) {
		t.Errorf("requested years = %v, want 2026 and 2027", cals.years)
	}
}

func TestEvidenceReadsNoCalendarWhenThereAreNoDates(t *testing.T) {
	cals := &calendarSource{releases: calendars()}
	got, err := newEvidence(&releaseSource{result: facts()}, cals).Resolve(context.Background(), planning.EvidenceRequest{StartPlaceID: "p001"})
	if err != nil {
		t.Fatal(err)
	}
	if len(cals.years) != 0 || len(got.Calendars) != 0 {
		t.Errorf("years = %v, calendars = %+v, want no calendar read", cals.years, got.Calendars)
	}
}

// FEAT-004-T03.3-AC-04: a missing leg between two in-release places is an
// error, not a silent skip.
func TestEvidenceFailsOnAMissingTravelLegBetweenReleasePlaces(t *testing.T) {
	result := facts()
	delete(result.TravelMinutes, places.TravelLeg{From: "p015", To: "p001"})

	got, err := newEvidence(&releaseSource{result: result}, &calendarSource{releases: calendars()}).Resolve(context.Background(), request())

	if !errors.Is(err, planning.ErrIncompleteRelease) {
		t.Fatalf("error = %v, want ErrIncompleteRelease", err)
	}
	if !reflect.DeepEqual(got, planning.EvidenceResult{}) {
		t.Errorf("result = %+v, want no facts with the error", got)
	}
}

// A leg to or from a place the release lacks is not required.
func TestEvidenceIgnoresLegsOfPlacesOutsideTheRelease(t *testing.T) {
	// p002 is retired, so no leg to or from it exists, and none is required.
	if _, err := newEvidence(&releaseSource{result: facts()}, &calendarSource{releases: calendars()}).Resolve(context.Background(), request()); err != nil {
		t.Fatal(err)
	}
}

// FEAT-004-T03.3-AC-04: no active release is the typed unavailable error.
func TestEvidenceWithoutAnActiveReleaseIsUnavailable(t *testing.T) {
	cals := &calendarSource{releases: calendars()}

	_, err := newEvidence(&releaseSource{err: places.ErrUnavailable}, cals).Resolve(context.Background(), request())

	if !errors.Is(err, planning.ErrReleaseUnavailable) {
		t.Fatalf("error = %v, want ErrReleaseUnavailable", err)
	}
	if len(cals.years) != 0 {
		t.Errorf("calendar reads = %v, want none after the release failed", cals.years)
	}
}

func TestEvidenceWrapsSourceFailures(t *testing.T) {
	for name, evidence := range map[string]planning.Evidence{
		"release":  {Releases: &releaseSource{err: errSource}, Calendars: &calendarSource{}},
		"calendar": {Releases: &releaseSource{result: facts()}, Calendars: &calendarSource{err: errSource}},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := evidence.Resolve(context.Background(), request())
			if !errors.Is(err, errSource) {
				t.Fatalf("error = %v, want the source error", err)
			}
			if errors.Is(err, planning.ErrReleaseUnavailable) {
				t.Errorf("a failed read is not the unavailable outcome: %v", err)
			}
		})
	}
}

func TestEvidenceRequiresItsSources(t *testing.T) {
	if _, err := (planning.Evidence{}).Resolve(context.Background(), request()); err == nil {
		t.Fatal("missing sources must be an error")
	}
}

// A holiday hours key that is not a date is a data-integrity fault.
func TestEvidenceRejectsAMalformedHolidayHoursDate(t *testing.T) {
	result := facts()
	place := result.Places["p015"]
	place.HolidayHours = map[string][]places.Period{"not-a-date": {}}
	result.Places["p015"] = place

	_, err := newEvidence(&releaseSource{result: result}, &calendarSource{releases: calendars()}).Resolve(context.Background(), request())
	if !errors.Is(err, planning.ErrIncompleteRelease) {
		t.Fatalf("error = %v, want ErrIncompleteRelease", err)
	}
}

// displaySource is a controlled display read of the places planning operation.
type displaySource struct {
	result   places.PlanningFactsResult
	err      error
	requests []places.PlanningFactsRequest
}

func (s *displaySource) ReadForDisplay(_ context.Context, request places.PlanningFactsRequest) (places.PlanningFactsResult, error) {
	s.requests = append(s.requests, request)
	return s.result, s.err
}

// FEAT-004-T04.7-AC-06: a place's indoor or outdoor setting reaches its names,
// for places of the active release and for retired ones.
func TestEvidenceNamesCarryTheIndoorOutdoorSetting(t *testing.T) {
	result := facts()
	result.RetiredPlaces["p002"] = places.RetiredPlace{ID: "p002", NameVI: "Nhà hát", Outdoor: true}

	got, err := newEvidence(&releaseSource{result: result}, &calendarSource{releases: calendars()}).Resolve(context.Background(), request())
	if err != nil {
		t.Fatal(err)
	}

	for place, outdoor := range map[planning.PlaceID]bool{"p001": false, "p015": true, "p002": true} {
		if got.PlaceNames[place].Outdoor != outdoor {
			t.Errorf("%s outdoor = %t, want %t", place, got.PlaceNames[place].Outdoor, outdoor)
		}
	}
}

// FEAT-004-T04.7-AC-05: with no active release the references are named from
// an earlier release and none is available.
func TestEvidenceDescribeNamesReferencesWithoutAnActiveRelease(t *testing.T) {
	display := &displaySource{result: places.PlanningFactsResult{
		Places: map[string]places.PlanningPlace{}, Options: map[string]places.PlanningOption{}, TravelMinutes: map[places.TravelLeg]int{},
		RetiredPlaces: map[string]places.RetiredPlace{
			"p001": {ID: "p001", NameVI: "Bảo tàng", NameEN: ptr("Museum")},
			"p015": {ID: "p015", NameVI: "Chợ", Outdoor: true},
		},
		RetiredOptions: map[string]places.RetiredOption{"p015-m2": {ID: "p015-m2", PlaceID: "p015", Name: "Nước"}},
	}}
	evidence := planning.Evidence{Display: display, Calendars: &calendarSource{releases: calendars()}}

	got, err := evidence.Describe(context.Background(), request())
	if err != nil {
		t.Fatal(err)
	}

	if got.ReleaseVersion != "" || len(got.Facts.Places) != 0 || len(got.Facts.Options) != 0 {
		t.Errorf("release %q, places %v, options %v: no release is active", got.ReleaseVersion, got.Facts.Places, got.Facts.Options)
	}
	if n := got.PlaceNames["p015"]; n.VI != "Chợ" || !n.Outdoor || n.Available {
		t.Errorf("p015 names = %+v, want its earlier name, outdoor, unavailable", n)
	}
	if n := got.PlaceNames["p001"]; n.VI != "Bảo tàng" || n.EN == nil || *n.EN != "Museum" || n.Outdoor || n.Available {
		t.Errorf("p001 names = %+v, want its earlier names, indoor, unavailable", n)
	}
	if n := got.OptionNames["p015-m2"]; n.VI != "Nước" || n.Available {
		t.Errorf("p015-m2 names = %+v, want its earlier name, unavailable", n)
	}
	if len(display.requests) != 1 || !sameRequest(display.requests[0], places.PlanningFactsRequest{
		PlaceIDs: []string{"p001", "p015", "p002"}, OptionIDs: []string{"p001-m1", "p002-m2", "p015-m2"},
	}) {
		t.Errorf("requests = %+v, want every place and option of the draft once", display.requests)
	}
}

// With an active release the names and facts are the release's, and no
// calendar is read.
func TestEvidenceDescribeWithAnActiveReleaseUsesItsFacts(t *testing.T) {
	cals := &calendarSource{releases: calendars()}
	evidence := planning.Evidence{Display: &displaySource{result: facts()}, Calendars: cals}

	got, err := evidence.Describe(context.Background(), request())
	if err != nil {
		t.Fatal(err)
	}

	if got.ReleaseVersion != "hcm-r2" {
		t.Errorf("release = %q, want hcm-r2", got.ReleaseVersion)
	}
	if option := got.Facts.Options["p015-m2"]; option.PriceVnd != 15000 || option.Effect != 1 {
		t.Errorf("option p015-m2 = %+v, want its price and add-on effect", option)
	}
	if n := got.PlaceNames["p015"]; !n.Available || !n.Outdoor {
		t.Errorf("p015 names = %+v, want available and outdoor", n)
	}
	if n := got.PlaceNames["p002"]; n.Available || n.VI != "Nhà hát" {
		t.Errorf("p002 names = %+v, want its R1 name, unavailable", n)
	}
	if len(cals.years) != 0 {
		t.Errorf("calendar reads = %v, want none", cals.years)
	}
}

func TestEvidenceDescribeReportsFailures(t *testing.T) {
	if _, err := (planning.Evidence{}).Describe(context.Background(), request()); err == nil {
		t.Error("a missing display source must be an error")
	}
	_, err := planning.Evidence{Display: &displaySource{err: errSource}}.Describe(context.Background(), request())
	if !errors.Is(err, errSource) {
		t.Errorf("error = %v, want the source failure", err)
	}
}
