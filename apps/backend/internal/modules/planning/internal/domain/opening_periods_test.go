package domain_test

import (
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning/internal/domain"
)

// dayTrip is a trip on one date with a window that triggers no other rule and
// the starting point p017.
func dayTrip(d domain.LocalDate, stops ...domain.Stop) domain.FeasibilityInput {
	in := individualTrip(stops...)
	in.Days = []domain.TripDay{day(d, at(0, 0), at(24, 0))}
	in.Itinerary = []domain.ItineraryDate{{Date: d, Stops: stops}}
	return in
}

func openingPeriodViolation(stop domain.StopID, d, civil domain.LocalDate) domain.Violation {
	return domain.Violation{Code: domain.ViolationOpeningPeriod, StopID: stop, Date: d, CivilDate: civil}
}

// T02.2-AC-01: a stop must fit entirely within one opening period of its place.
func TestCheckFeasibilityStopMustFitOneOpeningPeriod(t *testing.T) {
	tests := []struct {
		name       string
		place      domain.PlaceID
		start, end int
		violation  bool
	}{
		{"p002 morning period", "p002", at(8, 15), at(11, 30), false},
		{"p002 afternoon period", "p002", at(13, 0), at(14, 0), false},
		{"p002 spans its break", "p002", at(11, 0), at(12, 0), true},
		{"p015 spans its break", "p015", at(10, 30), at(11, 15), true},
		{"p001 ends after closing", "p001", at(17, 0), at(17, 45), true},
		{"p001 starts before opening", "p001", at(7, 0), at(8, 0), true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res := domain.CheckFeasibility(dayTrip(dec12, stopAt("s1", tc.place, tc.start, tc.end)))
			if tc.violation {
				wantViolations(t, res, openingPeriodViolation("s1", dec12, domain.LocalDate{}))
				return
			}
			wantViolations(t, res)
		})
	}
}

// T02.2-AC-01: a weekday without periods is closed.
func TestCheckFeasibilityClosedWeekday(t *testing.T) {
	monday := dec14
	res := domain.CheckFeasibility(dayTrip(monday, stopAt("s1", "p002", at(9, 0), at(10, 0))))
	wantViolations(t, res, openingPeriodViolation("s1", monday, domain.LocalDate{}))
}

// nightFacts add a place open on Friday from 10:00 until 01:00 the next day
// and on Saturday from 10:00 until 22:00.
func nightFacts() domain.ReleaseFacts {
	facts := feasibilityFacts()
	facts.Places["pnight"] = domain.PlaceFacts{
		DefaultVisitChargeVnd: ptr(0),
		WeeklyPeriods: map[time.Weekday][]domain.OpeningPeriod{
			time.Friday:   {period(at(10, 0), at(25, 0))},
			time.Saturday: {period(at(10, 0), at(22, 0))},
		},
	}
	return facts
}

// T02.2-AC-02: a period that extends past midnight applies after midnight.
func TestCheckFeasibilityPeriodCarriedOverMidnight(t *testing.T) {
	friday := date(2026, time.December, 11)
	trip := func(start, end int) domain.FeasibilityInput {
		in := individualTrip(stopAt("s1", "pnight", start, end))
		in.Days = []domain.TripDay{day(friday, at(18, 0), at(26, 0))}
		in.Itinerary = []domain.ItineraryDate{{Date: friday, Stops: in.Itinerary[0].Stops}}
		in.Facts = nightFacts()
		return in
	}

	wantViolations(t, domain.CheckFeasibility(trip(at(24, 0), at(24, 45))))
	wantViolations(t, domain.CheckFeasibility(trip(at(25, 0), at(25, 30))),
		openingPeriodViolation("s1", friday, dec12))
}

// T02.2-AC-02: a period of the previous civil date that extends past midnight
// applies at the start of the trip date.
func TestCheckFeasibilityPeriodCarriedIntoTripDate(t *testing.T) {
	trip := func(start, end int) domain.FeasibilityInput {
		in := dayTrip(dec12, stopAt("s1", "pnight", start, end))
		in.Facts = nightFacts()
		return in
	}

	wantViolations(t, domain.CheckFeasibility(trip(at(0, 30), at(0, 45))))
	wantViolations(t, domain.CheckFeasibility(trip(at(1, 0), at(1, 30))),
		openingPeriodViolation("s1", dec12, domain.LocalDate{}))
}

// T02.2-AC-03: periods that touch are one continuous period, across midnight
// too, and a gap between periods is a break.
func TestCheckFeasibilityTouchingPeriodsAreContinuous(t *testing.T) {
	t.Run("open all day across midnight", func(t *testing.T) {
		in := individualTrip(stopAt("s1", "p017", at(23, 30), at(24, 30)))
		in.Days = []domain.TripDay{day(dec12, at(18, 0), at(26, 0))}
		wantViolations(t, domain.CheckFeasibility(in))
	})

	split := func(firstEnd int) domain.FeasibilityInput {
		in := individualTrip(stopAt("s1", "psplit", at(11, 0), at(12, 0)))
		in.Facts.Places["psplit"] = domain.PlaceFacts{
			DefaultVisitChargeVnd: ptr(0),
			WeeklyPeriods:         everyDay(period(at(8, 0), firstEnd), period(at(11, 30), at(17, 0))),
		}
		return in
	}
	t.Run("periods that touch", func(t *testing.T) {
		wantViolations(t, domain.CheckFeasibility(split(at(11, 30))))
	})
	t.Run("one minute break", func(t *testing.T) {
		wantViolations(t, domain.CheckFeasibility(split(at(11, 29))),
			openingPeriodViolation("s1", dec12, domain.LocalDate{}))
	})
}

// T02.2-AC-05: a stop on a date outside the trip, or at a place absent from
// the release, gets no opening-period check.
func TestCheckFeasibilityNoOpeningPeriodCheckWithoutReference(t *testing.T) {
	absent := dayTrip(dec12, stopAt("s1", "p404", at(9, 0), at(10, 0)))
	wantViolations(t, domain.CheckFeasibility(absent),
		domain.Violation{Code: domain.ViolationPlaceNotInRelease, StopID: "s1", Date: dec12})

	outside := dayTrip(dec12)
	outside.Itinerary = []domain.ItineraryDate{
		{Date: dec14, Stops: []domain.Stop{stopAt("s1", "p002", at(9, 0), at(10, 0))}},
	}
	wantViolations(t, domain.CheckFeasibility(outside),
		domain.Violation{Code: domain.ViolationOutsideTripDates, StopID: "s1", Date: dec14})
}
