package planning_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

var ict = time.FixedZone("ICT", 7*60*60)

// at is a controlled evaluation instant, given in Ho Chi Minh City time.
func at(y int, m time.Month, d, hour, minute int) func() time.Time {
	return func() time.Time { return time.Date(y, m, d, hour, minute, 0, 0, ict) }
}

// groupSource is a controlled group source that records each read.
type groupSource struct {
	inputs planning.GroupInputs
	err    error
	reads  []readOf
}

type readOf struct {
	actor   planning.Actor
	groupID string
}

func (g *groupSource) Read(_ context.Context, actor planning.Actor, groupID string) (planning.GroupInputs, error) {
	g.reads = append(g.reads, readOf{actor, groupID})
	return g.inputs, g.err
}

// forecastSource is a controlled forecast source that records each request.
type forecastSource struct {
	forecast planning.CellForecast
	err      error
	mu       sync.Mutex
	requests [][2]float64
}

func (f *forecastSource) Forecast(_ context.Context, latitude, longitude float64) (planning.CellForecast, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, [2]float64{latitude, longitude})
	return f.forecast, f.err
}

const (
	linh = "acct-linh"
	minh = "acct-minh"
)

// everyDay is the same list of periods on every weekday.
func everyDay(periods ...places.Period) [7][]places.Period {
	var week [7][]places.Period
	for i := range week {
		week[i] = periods
	}
	return week
}

// evalFacts is the active release R1: p001 and p002 indoor, p015 and p017
// outdoor, each with a default visit charge, and an option of p002 and one of
// p015. Every pair of places is five minutes apart.
func evalFacts() places.PlanningFactsResult {
	free := ptr(int64(0))
	result := places.PlanningFactsResult{
		Release: places.Release{ID: "r1", Version: "hcm-r1"},
		Places: map[string]places.PlanningPlace{
			"p001": {ID: "p001", NameVI: "Bảo tàng Chứng tích", NameEN: ptr("War Remnants Museum"), WeeklyHours: everyDay(places.Period{OpensAt: 450, ClosesAt: 1050}), DefaultVisitChargeVND: ptr(int64(60000))},
			"p002": {ID: "p002", NameVI: "Bảo tàng Lịch sử", NameEN: ptr("History Museum"), WeeklyHours: everyDay(places.Period{OpensAt: 480, ClosesAt: 1020}), DefaultVisitChargeVND: ptr(int64(60000))},
			"p015": {ID: "p015", NameVI: "Nhà thờ Đức Bà", NameEN: ptr("Notre-Dame Cathedral"), Outdoor: true, Latitude: 10.779722, Longitude: 106.699167,
				WeeklyHours: everyDay(places.Period{OpensAt: 480, ClosesAt: 660}, places.Period{OpensAt: 840, ClosesAt: 960}), DefaultVisitChargeVND: free},
			"p017": {ID: "p017", NameVI: "Phố đi bộ Nguyễn Huệ", NameEN: ptr("Nguyen Hue Walking Street"), Outdoor: true, Latitude: 10.774112, Longitude: 106.703619,
				WeeklyHours: everyDay(places.Period{OpensAt: 0, ClosesAt: 1440}), DefaultVisitChargeVND: free},
		},
		Options: map[string]places.PlanningOption{
			"p015-m2": {ID: "p015-m2", PlaceID: "p015", Name: "Gửi xe máy", PriceVND: 5000, VisitChargeRelation: places.AddOn},
		},
		TravelMinutes:  map[places.TravelLeg]int{},
		RetiredOptions: map[string]places.RetiredOption{"p002-m2": {ID: "p002-m2", PlaceID: "p002", Name: "Vé giảm 50%"}},
	}
	for from := range result.Places {
		for to := range result.Places {
			if from != to {
				result.TravelMinutes[places.TravelLeg{From: from, To: to}] = 5
			}
		}
	}
	return result
}

// release R1 knows p002-m2 and R2 does not.
func withP002M2(result places.PlanningFactsResult) places.PlanningFactsResult {
	result.Options["p002-m2"] = places.PlanningOption{ID: "p002-m2", PlaceID: "p002", Name: "Vé giảm 50%", PriceVND: 30000, VisitChargeRelation: places.CoversVisit}
	delete(result.RetiredOptions, "p002-m2")
	return result
}

func trip(first planning.LocalDate, dates ...planning.LocalDate) []planning.TripDay {
	days := []planning.TripDay{{Date: first, OpensAtMinute: 8 * 60, ClosesAtMinute: 22 * 60}}
	for _, d := range dates {
		days = append(days, planning.TripDay{Date: d, OpensAtMinute: 8 * 60, ClosesAtMinute: 22 * 60})
	}
	return days
}

func stopAt(id string, place planning.PlaceID, startHour, endHour int, selections map[planning.ParticipantID][]planning.OptionID) planning.Stop {
	return planning.Stop{ID: planning.StopID(id), PlaceID: place, StartMinute: startHour * 60, EndMinute: endHour * 60, Selections: selections}
}

func groupInputs(budget int64) planning.GroupInputs {
	return planning.GroupInputs{
		GroupBudgetVnd: &budget,
		Members: []planning.GroupMember{
			{AccountID: linh, DisplayName: "Linh", Eligible: true},
			{AccountID: minh, DisplayName: "Minh", Eligible: true},
		},
	}
}

type rig struct {
	releases  *releaseSource
	calendars *calendarSource
	groups    *groupSource
	forecasts *forecastSource
}

func newRig() *rig {
	return &rig{
		releases:  &releaseSource{result: evalFacts()},
		calendars: &calendarSource{releases: calendars()},
		groups:    &groupSource{inputs: groupInputs(3_000_000)},
		forecasts: &forecastSource{},
	}
}

func (r *rig) evaluator(now func() time.Time) planning.Evaluator {
	return planning.Evaluator{
		Evidence:  planning.Evidence{Releases: r.releases, Calendars: r.calendars},
		Groups:    r.groups,
		Forecasts: r.forecasts,
		Now:       now,
	}
}

var minhActor = planning.Actor{AccountID: minh, Role: "member", Status: "active"}

// groupRequest is Minh's group draft for "Saigon Weekend" with Linh and Minh.
func groupRequest(itinerary ...planning.ItineraryDate) planning.EvaluationRequest {
	first := day(2026, time.December, 12)
	return planning.EvaluationRequest{
		Mode: planning.GroupTrip, Days: trip(first), StartPlaceID: "p001",
		Participants: []planning.ParticipantID{linh, minh},
		GroupID:      "group-1", Actor: minhActor, Itinerary: itinerary, Language: planning.English,
	}
}

func oneDay(date planning.LocalDate, stops ...planning.Stop) planning.ItineraryDate {
	return planning.ItineraryDate{Date: date, Stops: stops}
}

func violationCodes(result planning.EvaluationResult) []string {
	var out []string
	for _, v := range result.Violations {
		out = append(out, string(v.Code))
	}
	return out
}

func warningCodes(result planning.EvaluationResult) []string {
	var out []string
	for _, w := range result.Warnings {
		out = append(out, string(w.Code))
	}
	return out
}

func count(items []string, code string) int {
	n := 0
	for _, item := range items {
		if item == code {
			n++
		}
	}
	return n
}

// FEAT-004-T03.6-AC-01: the group's budget and members are read at every
// evaluation, so a change shows at the next one while the digest stays.
func TestEvaluateReadsTheCurrentGroupBudgetAtEveryEvaluation(t *testing.T) {
	r := newRig()
	evaluator := r.evaluator(at(2026, time.December, 7, 10, 0))
	request := groupRequest(oneDay(day(2026, time.December, 12), stopAt("s1", "p001", 9, 10, nil)))

	first, err := evaluator.Evaluate(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	r.groups.inputs = groupInputs(2_500_000) // Linh changes the group budget
	second, err := evaluator.Evaluate(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}

	if want := (planning.Budget{Kind: planning.GroupBudget, AmountVnd: 3_000_000}); first.Budget == nil || *first.Budget != want {
		t.Errorf("first budget = %+v, want %+v", first.Budget, want)
	}
	if want := (planning.Budget{Kind: planning.GroupBudget, AmountVnd: 2_500_000}); second.Budget == nil || *second.Budget != want {
		t.Errorf("second budget = %+v, want %+v", second.Budget, want)
	}
	if first.EstimateDigest == "" || first.EstimateDigest != second.EstimateDigest || !strings.HasPrefix(first.EstimateDigest, "e1.") {
		t.Errorf("digests = %q and %q, want one non-empty e1. digest", first.EstimateDigest, second.EstimateDigest)
	}
	if len(first.Participants) != 2 || first.Participants[0].DisplayName != "Linh" || first.Participants[1].DisplayName != "Minh" {
		t.Errorf("participants = %+v, want Linh and Minh by display name", first.Participants)
	}
	for _, p := range first.Participants {
		if p.EstimateVnd != 60000 || !p.Complete || p.ExceedsApplicableCap {
			t.Errorf("participant %+v, want a complete 60,000 estimate within the cap", p)
		}
	}
	if first.TotalVnd != 120000 || !first.Saveable || len(first.Violations) != 0 {
		t.Errorf("total=%d saveable=%t violations=%v, want 120,000, saveable and none", first.TotalVnd, first.Saveable, violationCodes(first))
	}
	if len(r.groups.reads) != 2 {
		t.Fatalf("group reads = %d, want one per evaluation", len(r.groups.reads))
	}
	for _, read := range r.groups.reads {
		if read.groupID != "group-1" || read.actor != minhActor {
			t.Errorf("group read = %+v, want group-1 for the unchanged actor %+v", read, minhActor)
		}
	}
	if want := time.Date(2026, time.December, 7, 3, 0, 0, 0, time.UTC); !first.EvaluatedAt.Equal(want) {
		t.Errorf("evaluated at %v, want %v", first.EvaluatedAt, want)
	}
	if first.ReleaseVersion != "hcm-r1" {
		t.Errorf("release = %q, want hcm-r1", first.ReleaseVersion)
	}
}

func TestEvaluateAnIndividualTripUsesItsOwnBudgetAndReadsNoGroup(t *testing.T) {
	r := newRig()
	budget := planning.Vnd(50000)
	request := groupRequest(oneDay(day(2026, time.December, 12), stopAt("s1", "p001", 9, 10, nil)))
	request.Mode, request.GroupID, request.Actor = planning.IndividualTrip, "", planning.Actor{}
	request.Participants, request.IndividualBudgetVnd, request.CreatorDisplayName = []planning.ParticipantID{linh}, &budget, "Linh"

	got, err := r.evaluator(at(2026, time.December, 7, 10, 0)).Evaluate(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}

	if want := (planning.Budget{Kind: planning.IndividualBudget, AmountVnd: 50000}); got.Budget == nil || *got.Budget != want {
		t.Errorf("budget = %+v, want %+v", got.Budget, want)
	}
	if len(got.Participants) != 1 || got.Participants[0].DisplayName != "Linh" || got.Participants[0].ExceedsApplicableCap {
		t.Errorf("participants = %+v", got.Participants)
	}
	if !slices.Equal(violationCodes(got), []string{"individualBudgetExceeded"}) || got.Saveable {
		t.Errorf("violations = %v saveable = %t, want individualBudgetExceeded and not saveable", violationCodes(got), got.Saveable)
	}
	if len(r.groups.reads) != 0 {
		t.Errorf("group reads = %d, want none for an individual trip", len(r.groups.reads))
	}
}

// The group's caps apply: the lowest cap among eligible participants, never
// shown in a message or a field.
func TestEvaluateAppliesTheLowestEligibleCapWithoutRevealingIt(t *testing.T) {
	r := newRig()
	capVnd, lowerVnd := int64(50000), int64(10000)
	r.groups.inputs.Members[1].PersonalCapVnd = &capVnd
	r.groups.inputs.Members = append(r.groups.inputs.Members, planning.GroupMember{
		AccountID: "acct-an", DisplayName: "An", Eligible: false, PersonalCapVnd: &lowerVnd,
	})
	request := groupRequest(oneDay(day(2026, time.December, 12), stopAt("s1", "p001", 9, 10, nil)))

	for _, lang := range []planning.Language{planning.English, planning.Vietnamese} {
		request.Language = lang
		got, err := r.evaluator(at(2026, time.December, 7, 10, 0)).Evaluate(context.Background(), request)
		if err != nil {
			t.Fatal(err)
		}
		if count(violationCodes(got), "participantCapExceeded") != 2 {
			t.Fatalf("violations = %v, want participantCapExceeded for both participants", violationCodes(got))
		}
		for _, p := range got.Participants {
			if !p.ExceedsApplicableCap {
				t.Errorf("%s does not exceed the cap, want both over the 50,000 cap", p.DisplayName)
			}
		}
		for _, v := range got.Violations {
			if strings.IndexFunc(v.Message, unicode.IsDigit) >= 0 || strings.Contains(v.Message, "Linh") || strings.Contains(v.Message, "Minh") {
				t.Errorf("%s message %q reveals a number or a member", lang, v.Message)
			}
		}
	}
}

// FEAT-004-T03.6-AC-02: a reference the active release lacks is one violation
// that names it, and a wrong-place option is not reported as missing.
func TestEvaluateReportsAnOptionThatLeftTheReleaseOnce(t *testing.T) {
	r := newRig()
	evaluator := r.evaluator(at(2026, time.December, 7, 10, 0))
	selection := map[planning.ParticipantID][]planning.OptionID{linh: {"p002-m2"}}
	request := groupRequest(oneDay(day(2026, time.December, 12), stopAt("s1", "p002", 9, 10, selection)))
	request.Participants, request.GroupID = []planning.ParticipantID{linh}, "group-1"

	r.releases.result = withP002M2(evalFacts()) // R1 holds the option
	before, err := evaluator.Evaluate(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	r.releases.result = evalFacts() // R2 does not
	after, err := evaluator.Evaluate(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}

	if n := count(violationCodes(before), "optionNotInRelease") + count(violationCodes(before), "optionWrongPlace"); n != 0 {
		t.Errorf("R1 violations = %v, want no reference violation", violationCodes(before))
	}
	if got := violationCodes(after); !slices.Equal(got, []string{"optionNotInRelease"}) || after.Saveable {
		t.Fatalf("R2 violations = %v saveable = %t, want exactly optionNotInRelease and not saveable", got, after.Saveable)
	}
	v := after.Violations[0]
	if v.StopID != "s1" || v.ParticipantID != linh || v.OptionID != "p002-m2" {
		t.Errorf("violation = %+v, want it to name stop s1, Linh and p002-m2", v.Violation)
	}
	if !strings.Contains(v.Message, "Vé giảm 50%") || !strings.Contains(v.Message, "History Museum") {
		t.Errorf("message %q must name the option and the place", v.Message)
	}

	r.releases.result = evalFacts()
	wrong := groupRequest(oneDay(day(2026, time.December, 12), stopAt("s1", "p001", 9, 10, map[planning.ParticipantID][]planning.OptionID{linh: {"p015-m2"}})))
	wrong.Participants = []planning.ParticipantID{linh}
	got, err := evaluator.Evaluate(context.Background(), wrong)
	if err != nil {
		t.Fatal(err)
	}
	if codes := violationCodes(got); !slices.Equal(codes, []string{"optionWrongPlace"}) {
		t.Errorf("violations = %v, want optionWrongPlace and not optionNotInRelease", codes)
	}
}

// FEAT-004-T03.6-AC-03: a holiday without verified hours and a date without a
// calendar each warn once, and the calendar used is recorded.
func TestEvaluateWarnsAboutAHolidayWithoutVerifiedHoursAndRecordsTheCalendar(t *testing.T) {
	r := newRig()
	friday := day(2027, time.January, 1)
	request := groupRequest(oneDay(friday, stopAt("s1", "p015", 9, 10, nil)))
	request.Days = trip(friday)

	for lang, want := range map[planning.Language]string{
		planning.English:    "Holiday opening hours are not verified for Notre-Dame Cathedral. Regular hours were used.",
		planning.Vietnamese: "Giờ mở cửa dịp lễ của Nhà thờ Đức Bà chưa được xác minh. Đã dùng giờ mở cửa thông thường.",
	} {
		request.Language = lang
		got, err := r.evaluator(at(2026, time.December, 7, 10, 0)).Evaluate(context.Background(), request)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(warningCodes(got), []string{"holidayHoursUnverified"}) || got.Warnings[0].StopID != "s1" {
			t.Fatalf("warnings = %v, want exactly holidayHoursUnverified for s1", warningCodes(got))
		}
		if got.Warnings[0].Message != want {
			t.Errorf("%s message = %q, want %q", lang, got.Warnings[0].Message, want)
		}
		if len(got.HolidayCalendars) != 1 || got.HolidayCalendars[0] != (planning.CalendarUse{Date: friday, Version: "VN-2027-r1"}) {
			t.Errorf("calendars used = %+v, want VN-2027-r1 for 2027-01-01", got.HolidayCalendars)
		}
		if len(got.Violations) != 0 {
			t.Errorf("violations = %v, want none", violationCodes(got))
		}
	}
}

func TestEvaluateWarnsOnceForADateNoCalendarCovers(t *testing.T) {
	r := newRig()
	monday := day(2028, time.January, 3)
	request := groupRequest(oneDay(monday, stopAt("s1", "p001", 9, 10, nil)))
	request.Days, request.Participants = trip(monday), []planning.ParticipantID{linh}

	got, err := r.evaluator(at(2027, time.December, 20, 10, 0)).Evaluate(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(warningCodes(got), []string{"holidayCalendarUnavailable"}) {
		t.Fatalf("warnings = %v, want exactly holidayCalendarUnavailable", warningCodes(got))
	}
	if w := got.Warnings[0]; w.Date != monday || w.StopID != "" || w.Message == "" {
		t.Errorf("warning = %+v, want it for 2028-01-03 with a message and no stop", w)
	}
	if len(got.HolidayCalendars) != 0 {
		t.Errorf("calendars used = %+v, want none", got.HolidayCalendars)
	}
}

// FEAT-004-T03.6-AC-04: a failed forecast is a warning, not an error.
func TestEvaluateTurnsAForecastFailureIntoAWarning(t *testing.T) {
	r := newRig()
	r.forecasts.err = errors.New("forecast provider is down")
	saturday := day(2026, time.December, 12)
	request := groupRequest(oneDay(saturday, stopAt("s1", "p017", 18, 19, nil)))
	request.Participants = []planning.ParticipantID{linh}

	got, err := r.evaluator(at(2026, time.December, 7, 10, 0)).Evaluate(context.Background(), request)
	if err != nil {
		t.Fatalf("a failed forecast must not fail the evaluation: %v", err)
	}

	if len(got.Violations) != 0 || !got.Saveable {
		t.Errorf("violations = %v saveable = %t, want none and saveable", violationCodes(got), got.Saveable)
	}
	if !slices.Equal(warningCodes(got), []string{"forecastUnavailable"}) || got.Warnings[0].StopID != "s1" {
		t.Fatalf("warnings = %v, want exactly forecastUnavailable for s1", warningCodes(got))
	}
	if len(got.Forecasts) != 1 || got.Forecasts[0].PlaceID != "p017" || got.Forecasts[0].Available {
		t.Fatalf("forecast evidence = %+v, want p017 recorded as unavailable", got.Forecasts)
	}
	if hours := got.Forecasts[0].Hours; len(hours) != 1 || hours[0].Hour != 18 || hours[0].RainPercent != nil {
		t.Errorf("hours = %+v, want the missing 18:00 hour", hours)
	}
}

// FEAT-004-T03.6-AC-05: only stops of in-release outdoor places inside the
// horizon cause a forecast request.
func TestEvaluateRequestsNoForecastBeyondTheHorizonOrForIndoorStops(t *testing.T) {
	r := newRig()
	request := groupRequest(
		oneDay(day(2026, time.December, 12), stopAt("s1", "p001", 9, 10, nil)),
		oneDay(day(2026, time.December, 20), stopAt("s2", "p017", 18, 19, nil)),
	)
	request.Days = trip(day(2026, time.December, 12), day(2026, time.December, 20))
	request.Participants = []planning.ParticipantID{linh}

	got, err := r.evaluator(at(2026, time.December, 7, 10, 0)).Evaluate(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}

	if len(r.forecasts.requests) != 0 {
		t.Errorf("forecast requests = %v, want none", r.forecasts.requests)
	}
	if count(violationCodes(got), "rain") != 0 || count(warningCodes(got), "forecastUnavailable") != 0 || len(got.Forecasts) != 0 {
		t.Errorf("violations = %v warnings = %v forecasts = %v, want no rain, no forecastUnavailable and no evidence", violationCodes(got), warningCodes(got), got.Forecasts)
	}
}

// The forecast is used: a likely rain rejects the stop, a place with two stops
// is asked once at its own coordinates, and the evidence records the hours
// read.
func TestEvaluateUsesTheForecastOfAPlaceOnce(t *testing.T) {
	r := newRig()
	r.forecasts.forecast = planning.CellForecast{
		Provider: "open-meteo", RequestedLatitude: 10.8, RequestedLongitude: 106.7, GridLatitude: 10.78, GridLongitude: 106.7,
		RetrievedAt: time.Date(2026, time.December, 7, 3, 0, 0, 0, time.UTC),
		RainPercent: map[planning.LocalHour]int{
			{Date: day(2026, time.December, 12), Hour: 17}: 20,
			{Date: day(2026, time.December, 12), Hour: 18}: 80,
		},
	}
	saturday := day(2026, time.December, 12)
	request := groupRequest(oneDay(saturday,
		stopAt("s1", "p017", 17, 19, nil),
		stopAt("s2", "p017", 19, 20, nil),
	))
	request.Participants = []planning.ParticipantID{linh}

	got, err := r.evaluator(at(2026, time.December, 7, 10, 0)).Evaluate(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}

	if want := [][2]float64{{10.774112, 106.703619}}; !slices.Equal(r.forecasts.requests, want) {
		t.Errorf("forecast requests = %v, want one at p017's coordinates", r.forecasts.requests)
	}
	if !slices.Equal(violationCodes(got), []string{"rain"}) || got.Violations[0].StopID != "s1" {
		t.Errorf("violations = %v, want rain for s1", violationCodes(got))
	}
	// s2 reads 19:00, which the forecast lacks.
	if !slices.Equal(warningCodes(got), []string{"forecastUnavailable"}) || got.Warnings[0].StopID != "s2" {
		t.Errorf("warnings = %v, want forecastUnavailable for s2", warningCodes(got))
	}
	evidence := got.Forecasts
	if len(evidence) != 1 || !evidence[0].Available || evidence[0].Provider != "open-meteo" || evidence[0].GridLatitude != 10.78 ||
		evidence[0].RequestedLatitude != 10.8 || !evidence[0].RetrievedAt.Equal(r.forecasts.forecast.RetrievedAt) {
		t.Fatalf("forecast evidence = %+v", evidence)
	}
	byHour := map[int]*int{}
	for _, h := range evidence[0].Hours {
		byHour[h.Hour] = h.RainPercent
	}
	if len(byHour) != 3 || byHour[17] == nil || *byHour[17] != 20 || byHour[18] == nil || *byHour[18] != 80 || byHour[19] != nil {
		t.Errorf("hours read = %v, want 17:00 at 20, 18:00 at 80 and 19:00 missing", byHour)
	}
}

// The evaluation instant is read in Ho Chi Minh City time, so a late evening
// in UTC is already the next local day.
func TestEvaluateReadsTheClockInLocalTime(t *testing.T) {
	r := newRig()
	request := groupRequest(oneDay(day(2026, time.December, 7), stopAt("s1", "p001", 9, 10, nil)))
	request.Days = trip(day(2026, time.December, 7))
	request.Participants = []planning.ParticipantID{linh}
	utc := func() time.Time { return time.Date(2026, time.December, 7, 17, 30, 0, 0, time.UTC) } // 00:30 on the 8th locally

	got, err := r.evaluator(utc).Evaluate(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(violationCodes(got), "tripDatePast") {
		t.Errorf("violations = %v, want tripDatePast: 2026-12-07 is past at 00:30 on 2026-12-08 locally", violationCodes(got))
	}
	if !got.EvaluatedAt.Equal(utc()) {
		t.Errorf("evaluated at %v, want %v", got.EvaluatedAt, utc())
	}
}

// The feasibility violations come first, then the spending and limit ones.
func TestEvaluateOrdersFeasibilityViolationsBeforeSpendingOnes(t *testing.T) {
	r := newRig()
	r.groups.inputs = groupInputs(1000)
	request := groupRequest(oneDay(day(2026, time.December, 12), stopAt("s1", "p001", 6, 7, nil))) // before the 08:00 window
	request.Participants = []planning.ParticipantID{linh}

	got, err := r.evaluator(at(2026, time.December, 7, 10, 0)).Evaluate(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	codes := violationCodes(got)
	window, budget := slices.Index(codes, "outsideDailyWindow"), slices.Index(codes, "groupBudgetExceeded")
	if window < 0 || budget < 0 || window > budget {
		t.Errorf("violations = %v, want outsideDailyWindow before groupBudgetExceeded", codes)
	}
	for _, v := range got.Violations {
		if v.Message == "" {
			t.Errorf("violation %s has no message", v.Code)
		}
	}
}

// No active release is the typed error, and a failed read is neither it nor a
// result.
func TestEvaluateFailsWithoutAReleaseOrWhenASourceFails(t *testing.T) {
	request := groupRequest(oneDay(day(2026, time.December, 12), stopAt("s1", "p001", 9, 10, nil)))

	r := newRig()
	r.releases.err = places.ErrUnavailable
	if _, err := r.evaluator(at(2026, time.December, 7, 10, 0)).Evaluate(context.Background(), request); !errors.Is(err, planning.ErrReleaseUnavailable) {
		t.Errorf("error = %v, want ErrReleaseUnavailable", err)
	}

	r = newRig()
	r.groups.err = errors.New("group store failed")
	got, err := r.evaluator(at(2026, time.December, 7, 10, 0)).Evaluate(context.Background(), request)
	if err == nil || errors.Is(err, planning.ErrReleaseUnavailable) || got.EstimateDigest != "" {
		t.Errorf("error = %v digest = %q, want the group failure and no result", err, got.EstimateDigest)
	}
}

func TestEvaluateRequiresItsSources(t *testing.T) {
	request := groupRequest()
	r := newRig()
	for name, evaluator := range map[string]planning.Evaluator{
		"groups":    {Evidence: planning.Evidence{Releases: r.releases, Calendars: r.calendars}, Forecasts: r.forecasts, Now: at(2026, time.December, 7, 10, 0)},
		"forecasts": {Evidence: planning.Evidence{Releases: r.releases, Calendars: r.calendars}, Groups: r.groups, Now: at(2026, time.December, 7, 10, 0)},
		"clock":     {Evidence: planning.Evidence{Releases: r.releases, Calendars: r.calendars}, Groups: r.groups, Forecasts: r.forecasts},
	} {
		if _, err := evaluator.Evaluate(context.Background(), request); err == nil {
			t.Errorf("%s: a missing source must be an error", name)
		}
	}
}

// forecastFunc is a controlled forecast source with its own behavior.
type forecastFunc func(ctx context.Context, latitude, longitude float64) (planning.CellForecast, error)

func (f forecastFunc) Forecast(ctx context.Context, latitude, longitude float64) (planning.CellForecast, error) {
	return f(ctx, latitude, longitude)
}

// withOutdoorPlaces adds outdoor places that are open all day to the release,
// five minutes from every other place.
func withOutdoorPlaces(result places.PlanningFactsResult, at map[string]planning.Coordinates) places.PlanningFactsResult {
	for id, where := range at {
		result.Places[id] = places.PlanningPlace{
			ID: id, NameVI: id, Outdoor: true, Latitude: where.Latitude, Longitude: where.Longitude,
			WeeklyHours: everyDay(places.Period{OpensAt: 0, ClosesAt: 1440}), DefaultVisitChargeVND: ptr(int64(0)),
		}
	}
	for from := range result.Places {
		for to := range result.Places {
			if from != to {
				result.TravelMinutes[places.TravelLeg{From: from, To: to}] = 5
			}
		}
	}
	return result
}

// threeInOneCell are outdoor stops on 2026-12-12 at p015, p017 and p030, whose
// coordinates all round to the 10.8, 106.7 cell.
func threeInOneCell(r *rig) planning.EvaluationRequest {
	r.releases.result = withOutdoorPlaces(evalFacts(), map[string]planning.Coordinates{"p030": {Latitude: 10.7769, Longitude: 106.7009}})
	request := groupRequest(oneDay(day(2026, time.December, 12),
		stopAt("s1", "p015", 9, 10, nil),
		stopAt("s2", "p017", 11, 12, nil),
		stopAt("s3", "p030", 13, 14, nil),
	))
	request.Participants = []planning.ParticipantID{linh}
	return request
}

func warnedStops(result planning.EvaluationResult, code string) []string {
	var out []string
	for _, w := range result.Warnings {
		if string(w.Code) == code {
			out = append(out, string(w.StopID))
		}
	}
	return out
}

// FEAT-004-T04.2-AC-01: a failing cell is requested once per evaluation, warns
// for each of its stops and is not remembered afterwards.
func TestEvaluateRequestsAFailingCellOncePerEvaluation(t *testing.T) {
	r := newRig()
	r.forecasts.err = errors.New("forecast provider is down")
	request := threeInOneCell(r)
	evaluator := r.evaluator(at(2026, time.December, 7, 10, 0))

	got, err := evaluator.Evaluate(context.Background(), request)
	if err != nil {
		t.Fatalf("a failed forecast must not fail the evaluation: %v", err)
	}
	if n := len(r.forecasts.requests); n != 1 {
		t.Errorf("requests = %d for three places of one cell, want 1", n)
	}
	if stops := warnedStops(got, "forecastUnavailable"); !slices.Equal(stops, []string{"s1", "s2", "s3"}) {
		t.Errorf("forecastUnavailable stops = %v, want one for each of s1, s2 and s3", stops)
	}
	if len(got.Forecasts) != 3 || got.Forecasts[0].Available || got.Forecasts[1].Available || got.Forecasts[2].Available {
		t.Errorf("forecast evidence = %+v, want the three places recorded as unavailable", got.Forecasts)
	}

	r.forecasts.requests = nil
	if _, err := evaluator.Evaluate(context.Background(), request); err != nil {
		t.Fatal(err)
	}
	if n := len(r.forecasts.requests); n != 1 {
		t.Errorf("requests = %d in a second evaluation, want its own one request", n)
	}
}

// FEAT-004-T04.2-AC-01: the one forecast of a cell applies to every place in it.
func TestEvaluateAppliesTheForecastOfACellToEachOfItsPlaces(t *testing.T) {
	r := newRig()
	saturday := day(2026, time.December, 12)
	r.forecasts.forecast = planning.CellForecast{Provider: "open-meteo", RainPercent: map[planning.LocalHour]int{
		{Date: saturday, Hour: 9}: 80, {Date: saturday, Hour: 11}: 80, {Date: saturday, Hour: 13}: 80,
	}}

	got, err := r.evaluator(at(2026, time.December, 7, 10, 0)).Evaluate(context.Background(), threeInOneCell(r))
	if err != nil {
		t.Fatal(err)
	}
	if n := len(r.forecasts.requests); n != 1 {
		t.Errorf("requests = %d for three places of one cell, want 1", n)
	}
	if n := count(violationCodes(got), "rain"); n != 3 {
		t.Errorf("violations = %v, want rain at each of the three stops", violationCodes(got))
	}
	for _, evidence := range got.Forecasts {
		if !evidence.Available || evidence.Provider != "open-meteo" || len(evidence.Hours) != 1 || evidence.Hours[0].RainPercent == nil {
			t.Errorf("evidence = %+v, want the cell's forecast recorded for the place", evidence)
		}
	}
}

// FEAT-004-T04.2-AC-02: different cells are requested concurrently, so a
// hanging provider delays an evaluation once, not once per cell.
func TestEvaluateRequestsDifferentCellsConcurrently(t *testing.T) {
	r := newRig()
	r.releases.result = withOutdoorPlaces(evalFacts(), map[string]planning.Coordinates{
		"p031": {Latitude: 10.88, Longitude: 106.70}, // the 10.9, 106.7 cell
		"p032": {Latitude: 10.78, Longitude: 106.82}, // the 10.8, 106.8 cell
	})
	var mu sync.Mutex
	var requests [][2]float64
	evaluator := r.evaluator(at(2026, time.December, 7, 10, 0))
	evaluator.Forecasts = forecastFunc(func(_ context.Context, latitude, longitude float64) (planning.CellForecast, error) {
		mu.Lock()
		requests = append(requests, [2]float64{latitude, longitude})
		mu.Unlock()
		time.Sleep(300 * time.Millisecond)
		return planning.CellForecast{}, errors.New("forecast provider is hanging")
	})
	request := groupRequest(oneDay(day(2026, time.December, 12),
		stopAt("s1", "p015", 9, 10, nil),
		stopAt("s2", "p031", 11, 12, nil),
		stopAt("s3", "p032", 13, 14, nil),
	))
	request.Participants = []planning.ParticipantID{linh}

	start := time.Now()
	got, err := evaluator.Evaluate(context.Background(), request)
	took := time.Since(start)
	if err != nil {
		t.Fatal(err)
	}
	if took >= 600*time.Millisecond {
		t.Errorf("evaluation took %v with three cells of 300ms each, want under 600ms", took)
	}
	slices.SortFunc(requests, func(a, b [2]float64) int { return slices.Compare(a[:], b[:]) })
	if want := [][2]float64{{10.779722, 106.699167}, {10.78, 106.82}, {10.88, 106.70}}; !slices.Equal(requests, want) {
		t.Errorf("requests = %v, want each cell once", requests)
	}
	if stops := warnedStops(got, "forecastUnavailable"); !slices.Equal(stops, []string{"s1", "s2", "s3"}) {
		t.Errorf("forecastUnavailable stops = %v, want s1, s2 and s3", stops)
	}
}

// FEAT-004-T04.2-AC-03: a context that ends during forecast retrieval is the
// evaluation's error, not a forecast warning.
func TestEvaluateReturnsTheContextErrorFromForecastRetrieval(t *testing.T) {
	// The source returns a plain error, so the evaluator cannot rely on it to
	// carry the context error.
	failed := errors.New("request failed")
	for name, tc := range map[string]struct {
		context func() (context.Context, context.CancelFunc)
		during  func(ctx context.Context, cancel context.CancelFunc)
		want    error
	}{
		"cancelled": {
			context: func() (context.Context, context.CancelFunc) { return context.WithCancel(context.Background()) },
			during:  func(_ context.Context, cancel context.CancelFunc) { cancel() },
			want:    context.Canceled,
		},
		"deadline passed": {
			context: func() (context.Context, context.CancelFunc) {
				return context.WithTimeout(context.Background(), 50*time.Millisecond)
			},
			during: func(ctx context.Context, _ context.CancelFunc) { <-ctx.Done() },
			want:   context.DeadlineExceeded,
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig()
			ctx, cancel := tc.context()
			defer cancel()
			evaluator := r.evaluator(at(2026, time.December, 7, 10, 0))
			evaluator.Forecasts = forecastFunc(func(ctx context.Context, _, _ float64) (planning.CellForecast, error) {
				tc.during(ctx, cancel)
				return planning.CellForecast{}, failed
			})

			got, err := evaluator.Evaluate(ctx, threeInOneCell(r))

			if !errors.Is(err, tc.want) {
				t.Errorf("error = %v, want %v", err, tc.want)
			}
			if got.EstimateDigest != "" || len(got.Warnings) != 0 {
				t.Errorf("result = %+v, want none with the error", got)
			}
		})
	}
}

// FEAT-004-T04.9-AC-05: a selected participant who is no longer an eligible
// member is reported, in both languages, without a cap or an amount. Saving is
// blocked until the participant is removed.
func TestEvaluateReportsASelectedParticipantWhoIsNoLongerEligible(t *testing.T) {
	r := newRig()
	const an = "acct-an"
	capVnd := int64(10000)
	r.groups.inputs.Members = append(r.groups.inputs.Members, planning.GroupMember{AccountID: an, DisplayName: "An", Eligible: false, PersonalCapVnd: &capVnd})
	request := groupRequest(oneDay(day(2026, time.December, 12), stopAt("s1", "p001", 9, 10, nil)))
	request.Participants = []planning.ParticipantID{linh, minh, an}

	for _, lang := range []planning.Language{planning.English, planning.Vietnamese} {
		request.Language = lang
		got, err := r.evaluator(at(2026, time.December, 7, 10, 0)).Evaluate(context.Background(), request)
		if err != nil {
			t.Fatal(err)
		}
		var found []planning.ExplainedViolation
		for _, v := range got.Violations {
			if v.Code == "participantIneligible" {
				found = append(found, v)
			}
		}
		if len(found) != 1 || found[0].ParticipantID != an {
			t.Fatalf("%s violations = %v, want one participantIneligible naming An", lang, got.Violations)
		}
		if found[0].Message == "" || strings.IndexFunc(found[0].Message, unicode.IsDigit) >= 0 || strings.Contains(found[0].Message, "An") {
			t.Errorf("%s message %q is empty or reveals a number or a member", lang, found[0].Message)
		}
		if got.Saveable {
			t.Errorf("%s: saveable = true with an ineligible participant", lang)
		}
		if len(got.Participants) != 3 {
			t.Errorf("%s: %d estimates, want one per selected participant", lang, len(got.Participants))
		}
	}

	// Removed from the selection, the participant no longer blocks Save.
	request.Participants = []planning.ParticipantID{linh, minh}
	got, err := r.evaluator(at(2026, time.December, 7, 10, 0)).Evaluate(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	if count(violationCodes(got), "participantIneligible") != 0 || !got.Saveable {
		t.Fatalf("after removal: violations %v, saveable %v, want none and true", violationCodes(got), got.Saveable)
	}
}
