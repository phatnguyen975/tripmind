package domain_test

import (
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning/internal/domain"
)

func travelGapViolation(stop domain.StopID) domain.Violation {
	return domain.Violation{Code: domain.ViolationTravelGap, StopID: stop, Date: dec12}
}

// gapTrip starts at p017 with a window of 08:00-21:00 and visits p001 from
// firstStart to 09:30 and then p002 from secondStart to 10:30.
func gapTrip(firstStart, secondStart int) domain.FeasibilityInput {
	in := individualTrip(
		stopAt("s1", "p001", firstStart, at(9, 30)),
		stopAt("s2", "p002", secondStart, at(10, 30)),
	)
	in.Days = []domain.TripDay{day(dec12, at(8, 0), at(21, 0))}
	return in
}

// T02.2-AC-04: a gap must cover the motorbike travel time, and a gap equal to
// the travel time is enough.
func TestCheckFeasibilityGapsCoverTravelTime(t *testing.T) {
	tests := []struct {
		name                    string
		firstStart, secondStart int
		want                    []domain.Violation
	}{
		{"both gaps equal the travel time", at(8, 8), at(9, 38), nil},
		{"first gap from the starting point is short", at(8, 5), at(9, 38), []domain.Violation{travelGapViolation("s1")}},
		{"gap between the stops is short", at(8, 8), at(9, 35), []domain.Violation{travelGapViolation("s2")}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			wantViolations(t, domain.CheckFeasibility(gapTrip(tc.firstStart, tc.secondStart)), tc.want...)
		})
	}
}

// T02.2-AC-05: the gap from the starting point is not checked when the first
// stop starts before its window opens.
func TestCheckFeasibilityNoStartGapBeforeWindowOpens(t *testing.T) {
	in := individualTrip(stopAt("s1", "p001", at(7, 55), at(8, 30)))
	wantViolations(t, domain.CheckFeasibility(in),
		domain.Violation{Code: domain.ViolationOutsideDailyWindow, StopID: "s1", Date: dec12})

	spec := individualTrip(stopAt("s1", "p017", at(7, 0), at(7, 30)))
	wantViolations(t, domain.CheckFeasibility(spec),
		domain.Violation{Code: domain.ViolationOutsideDailyWindow, StopID: "s1", Date: dec12})
}

// T02.2-AC-05: no gap from a starting place that is absent from the release.
func TestCheckFeasibilityNoStartGapFromAbsentStartingPlace(t *testing.T) {
	in := individualTrip(stopAt("s1", "p001", at(8, 0), at(9, 0)))
	in.StartPlaceID = "p404"
	in.Facts.TravelMinutes[domain.Leg{From: "p404", To: "p001"}] = 8
	wantViolations(t, domain.CheckFeasibility(in), domain.Violation{Code: domain.ViolationPlaceNotInRelease})
}

// T02.2-AC-05: no gap into or out of a stop at a place absent from the release.
func TestCheckFeasibilityNoGapAroundAbsentPlace(t *testing.T) {
	in := individualTrip(
		stopAt("s1", "p001", at(9, 0), at(10, 0)),
		stopAt("s2", "p404", at(10, 1), at(10, 30)),
		stopAt("s3", "p002", at(10, 31), at(11, 0)),
	)
	in.Facts.TravelMinutes[domain.Leg{From: "p001", To: "p404"}] = 8
	in.Facts.TravelMinutes[domain.Leg{From: "p404", To: "p002"}] = 8
	wantViolations(t, domain.CheckFeasibility(in),
		domain.Violation{Code: domain.ViolationPlaceNotInRelease, StopID: "s2", Date: dec12})
}

// T02.2-AC-05: a stop on a date outside the trip gets no travel gap.
func TestCheckFeasibilityNoGapOnDateOutsideTrip(t *testing.T) {
	in := individualTrip()
	in.Itinerary = []domain.ItineraryDate{{Date: dec13, Stops: []domain.Stop{
		stopAt("s1", "p001", at(8, 0), at(9, 0)),
		stopAt("s2", "p002", at(9, 1), at(10, 0)),
	}}}
	wantViolations(t, domain.CheckFeasibility(in),
		domain.Violation{Code: domain.ViolationOutsideTripDates, StopID: "s1", Date: dec13},
		domain.Violation{Code: domain.ViolationOutsideTripDates, StopID: "s2", Date: dec13})
}
