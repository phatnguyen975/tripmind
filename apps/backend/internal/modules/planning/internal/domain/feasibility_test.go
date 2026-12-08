package domain_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning/internal/domain"
)

func date(year int, month time.Month, day int) domain.LocalDate {
	return domain.NewLocalDate(year, month, day)
}

// at is a minute counted from midnight at the start of the trip date, so
// at(26, 0) is 02:00 on the next civil date.
func at(hour, minute int) int { return hour*60 + minute }

var (
	dec12 = date(2026, time.December, 12)
	dec13 = date(2026, time.December, 13)
	dec14 = date(2026, time.December, 14)
)

func day(d domain.LocalDate, opens, closes int) domain.TripDay {
	return domain.TripDay{Date: d, OpensAtMinute: opens, ClosesAtMinute: closes}
}

func stopAt(id domain.StopID, place domain.PlaceID, start, end int) domain.Stop {
	return domain.Stop{ID: id, PlaceID: place, StartMinute: start, EndMinute: end}
}

func withOptions(s domain.Stop, participant domain.ParticipantID, options ...domain.OptionID) domain.Stop {
	if s.Selections == nil {
		s.Selections = map[domain.ParticipantID][]domain.OptionID{}
	}
	s.Selections[participant] = options
	return s
}

// everyDay gives the same opening periods on every weekday.
func everyDay(periods ...domain.OpeningPeriod) map[time.Weekday][]domain.OpeningPeriod {
	week := map[time.Weekday][]domain.OpeningPeriod{}
	for d := time.Sunday; d <= time.Saturday; d++ {
		week[d] = periods
	}
	return week
}

func period(open, closes int) domain.OpeningPeriod {
	return domain.OpeningPeriod{OpensAtMinute: open, ClosesAtMinute: closes}
}

// feasibilityFacts are the release facts of the FEAT-004 specification, with
// p017 added as the starting point. The listed Saturday hours apply on every
// weekday except that p002 is closed on Mondays.
func feasibilityFacts() domain.ReleaseFacts {
	facts := specFacts()
	facts.Places["p017"] = domain.PlaceFacts{DefaultVisitChargeVnd: ptr(0)}
	hours := map[domain.PlaceID]map[time.Weekday][]domain.OpeningPeriod{
		"p001": everyDay(period(at(7, 30), at(17, 30))),
		"p002": everyDay(period(at(8, 0), at(11, 30)), period(at(13, 0), at(17, 0))),
		"p015": everyDay(period(at(8, 0), at(11, 0)), period(at(14, 0), at(16, 0))),
		"p017": everyDay(period(at(0, 0), at(24, 0))),
		"p023": everyDay(period(at(7, 0), at(17, 0))),
	}
	delete(hours["p002"], time.Monday)
	for _, id := range []domain.PlaceID{"p015", "p017", "p023"} {
		place := facts.Places[id]
		place.Outdoor = true
		facts.Places[id] = place
	}
	for id, week := range hours {
		place := facts.Places[id]
		place.WeeklyPeriods = week
		facts.Places[id] = place
	}
	facts.TravelMinutes = map[domain.Leg]int{
		{From: "p017", To: "p001"}: 8,
		{From: "p001", To: "p017"}: 8,
		{From: "p001", To: "p002"}: 8,
		{From: "p002", To: "p015"}: 7,
		{From: "p001", To: "p015"}: 7,
	}
	return facts
}

// individualTrip is Linh's trip on 2026-12-12 with a window of 08:00-17:00
// and p017 as the starting point.
func individualTrip(stops ...domain.Stop) domain.FeasibilityInput {
	return domain.FeasibilityInput{
		Days:         []domain.TripDay{day(dec12, at(8, 0), at(17, 0))},
		Itinerary:    []domain.ItineraryDate{{Date: dec12, Stops: stops}},
		StartPlaceID: "p017",
		Participants: []domain.ParticipantID{"linh"},
		Facts:        feasibilityFacts(),
	}
}

func wantViolations(t *testing.T, got domain.FeasibilityResult, want ...domain.Violation) {
	t.Helper()
	if len(want) == 0 {
		want = nil
	}
	if !reflect.DeepEqual(got.Violations, want) {
		t.Fatalf("violations = %+v, want %+v", got.Violations, want)
	}
}

// T02.1-AC-01: a stop must lie within its date's window.
func TestCheckFeasibilityStopMustLieWithinDailyWindow(t *testing.T) {
	tests := []struct {
		name       string
		place      domain.PlaceID
		start, end int
		want       bool
	}{
		{"ends after the window closes", "p001", at(16, 30), at(17, 15), true},
		{"starts before the window opens", "p017", at(7, 0), at(7, 30), true},
		{"ends exactly when the window closes", "p001", at(16, 0), at(17, 0), false},
		{"starts exactly when the window opens", "p017", at(8, 0), at(9, 0), false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res := domain.CheckFeasibility(individualTrip(stopAt("s1", tc.place, tc.start, tc.end)))
			if !tc.want {
				wantViolations(t, res)
				return
			}
			wantViolations(t, res, domain.Violation{Code: domain.ViolationOutsideDailyWindow, StopID: "s1", Date: dec12})
		})
	}
}

// T02.1-AC-01: an overnight window runs into the next civil date.
func TestCheckFeasibilityOvernightWindow(t *testing.T) {
	trip := func(start, end int) domain.FeasibilityInput {
		in := individualTrip(stopAt("s1", "p017", start, end))
		in.Days = []domain.TripDay{day(dec12, at(18, 0), at(26, 0))}
		return in
	}

	wantViolations(t, domain.CheckFeasibility(trip(at(24, 30), at(25, 0))))
	wantViolations(t, domain.CheckFeasibility(trip(at(25, 30), at(26, 30))),
		domain.Violation{Code: domain.ViolationOutsideDailyWindow, StopID: "s1", Date: dec12})
}

// T02.1-AC-02: a stop on a date that is no longer a trip date is reported once
// and gets no window violation.
func TestCheckFeasibilityStopOnDateOutsideTrip(t *testing.T) {
	in := individualTrip()
	in.Itinerary = []domain.ItineraryDate{
		{Date: dec13, Stops: []domain.Stop{stopAt("s1", "p001", at(9, 0), at(10, 0))}},
	}

	wantViolations(t, domain.CheckFeasibility(in),
		domain.Violation{Code: domain.ViolationOutsideTripDates, StopID: "s1", Date: dec13})
}

// T02.1-AC-03: a place or option absent from the active release is reported.
func TestCheckFeasibilityReferencesInRelease(t *testing.T) {
	linhP002 := withOptions(stopAt("s1", "p002", at(9, 0), at(10, 0)), "linh", "p002-m2")

	t.Run("release R1 has the option", func(t *testing.T) {
		wantViolations(t, domain.CheckFeasibility(individualTrip(linhP002)))
	})

	t.Run("release R2 omits the option", func(t *testing.T) {
		in := individualTrip(linhP002)
		delete(in.Facts.Options, "p002-m2")
		wantViolations(t, domain.CheckFeasibility(in), domain.Violation{
			Code: domain.ViolationOptionNotInRelease, StopID: "s1", Date: dec12,
			ParticipantID: "linh", OptionID: "p002-m2",
		})
	})

	t.Run("a stop at a place absent from the facts", func(t *testing.T) {
		in := individualTrip(stopAt("s1", "p404", at(9, 0), at(10, 0)))
		wantViolations(t, domain.CheckFeasibility(in),
			domain.Violation{Code: domain.ViolationPlaceNotInRelease, StopID: "s1", Date: dec12})
	})

	t.Run("a starting place absent from the facts", func(t *testing.T) {
		in := individualTrip(stopAt("s1", "p001", at(9, 0), at(10, 0)))
		in.StartPlaceID = "p404"
		wantViolations(t, domain.CheckFeasibility(in), domain.Violation{Code: domain.ViolationPlaceNotInRelease})
	})
}

// T02.1-AC-04: an option must belong to its stop's place.
func TestCheckFeasibilityOptionMustBelongToStopPlace(t *testing.T) {
	wrong := withOptions(stopAt("s1", "p001", at(9, 0), at(10, 0)), "linh", "p015-m2")
	wantViolations(t, domain.CheckFeasibility(individualTrip(wrong)), domain.Violation{
		Code: domain.ViolationOptionWrongPlace, StopID: "s1", Date: dec12,
		ParticipantID: "linh", OptionID: "p015-m2",
	})

	own := withOptions(stopAt("s1", "p001", at(9, 0), at(10, 0)), "linh", "p001-d1")
	wantViolations(t, domain.CheckFeasibility(individualTrip(own)))
}

// T02.1-AC-05: violations come in the approved deterministic order.
func TestCheckFeasibilityViolationOrder(t *testing.T) {
	in := domain.FeasibilityInput{
		Days:         []domain.TripDay{day(dec12, at(8, 0), at(17, 0)), day(dec13, at(8, 0), at(17, 0))},
		StartPlaceID: "p000",
		Participants: []domain.ParticipantID{"minh", "linh"},
		Facts:        feasibilityFacts(),
		Itinerary: []domain.ItineraryDate{
			{Date: dec12, Stops: []domain.Stop{
				stopAt("s1", "p999", at(6, 0), at(7, 0)),
				withOptions(withOptions(stopAt("s2", "p001", at(17, 0), at(17, 30)),
					"minh", "p015-m2", "p001-gone"), "linh", "p001-gone"),
			}},
			{Date: dec14, Stops: []domain.Stop{
				withOptions(stopAt("s3", "p001", at(9, 0), at(10, 0)), "minh", "p001-gone"),
			}},
		},
	}

	want := []domain.Violation{
		{Code: domain.ViolationPlaceNotInRelease},
		{Code: domain.ViolationOutsideDailyWindow, StopID: "s1", Date: dec12},
		{Code: domain.ViolationPlaceNotInRelease, StopID: "s1", Date: dec12},
		{Code: domain.ViolationOutsideDailyWindow, StopID: "s2", Date: dec12},
		{Code: domain.ViolationOptionWrongPlace, StopID: "s2", Date: dec12, ParticipantID: "minh", OptionID: "p015-m2"},
		{Code: domain.ViolationOptionNotInRelease, StopID: "s2", Date: dec12, ParticipantID: "minh", OptionID: "p001-gone"},
		{Code: domain.ViolationOptionNotInRelease, StopID: "s2", Date: dec12, ParticipantID: "linh", OptionID: "p001-gone"},
		{Code: domain.ViolationOutsideTripDates, StopID: "s3", Date: dec14},
		{Code: domain.ViolationOptionNotInRelease, StopID: "s3", Date: dec14, ParticipantID: "minh", OptionID: "p001-gone"},
	}
	for i := 0; i < 50; i++ {
		res := domain.CheckFeasibility(in)
		if !reflect.DeepEqual(res.Violations, want) {
			t.Fatalf("evaluation %d: violations = %+v, want %+v", i+1, res.Violations, want)
		}
	}
}

// FEAT-004-T05.4-AC-07: a draft without a stop on any date breaks the schedule
// rule, reported first, whether it has no date at all or only dates without stops.
func TestCheckFeasibilityDraftWithoutStops(t *testing.T) {
	noDates := individualTrip()
	noDates.Itinerary = nil
	pastEmpty := individualTrip()
	pastEmpty.Now = domain.LocalInstant{Date: dec13, Minute: at(10, 0)}

	tests := []struct {
		name string
		in   domain.FeasibilityInput
		want []domain.Violation
	}{
		{"no itinerary date", noDates, []domain.Violation{{Code: domain.ViolationScheduleEmpty}}},
		{"an itinerary date without stops", individualTrip(), []domain.Violation{{Code: domain.ViolationScheduleEmpty}}},
		{"it comes before every other violation", pastEmpty, []domain.Violation{
			{Code: domain.ViolationScheduleEmpty},
			{Code: domain.ViolationTripDatePast, Date: dec12},
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			wantViolations(t, domain.CheckFeasibility(tc.in), tc.want...)
		})
	}
}
