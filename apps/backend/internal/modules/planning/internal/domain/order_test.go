package domain_test

import (
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning/internal/domain"
)

// T02.5-AC-01: a stop that starts before the previous stop starts is out of
// order, and the pair gets no travel gap.
func TestCheckFeasibilityStopOutOfOrder(t *testing.T) {
	in := dayTrip(dec12,
		stopAt("s1", "p001", at(10, 0), at(11, 0)),
		stopAt("s2", "p002", at(9, 0), at(9, 30)),
	)

	wantViolations(t, domain.CheckFeasibility(in),
		domain.Violation{Code: domain.ViolationStopOrder, StopID: "s2", Date: dec12})
}

// T02.5-AC-01: a stop that starts before the previous stop ends, but not
// before it starts, overlaps it, and the pair gets no travel gap.
func TestCheckFeasibilityStopOverlap(t *testing.T) {
	in := dayTrip(dec12,
		stopAt("s1", "p001", at(9, 0), at(10, 0)),
		stopAt("s2", "p002", at(9, 30), at(10, 30)),
	)

	wantViolations(t, domain.CheckFeasibility(in),
		domain.Violation{Code: domain.ViolationStopOverlap, StopID: "s2", Date: dec12})
}

// T02.5-AC-01: stops that meet exactly, or start together, are in order.
func TestCheckFeasibilityStopsThatMeetAreInOrder(t *testing.T) {
	meet := dayTrip(dec12,
		stopAt("s1", "p001", at(9, 0), at(10, 0)),
		stopAt("s2", "p001", at(10, 0), at(11, 0)),
	)
	wantViolations(t, domain.CheckFeasibility(meet))

	together := dayTrip(dec12,
		stopAt("s1", "p001", at(9, 0), at(10, 0)),
		stopAt("s2", "p001", at(9, 0), at(9, 30)),
	)
	wantViolations(t, domain.CheckFeasibility(together),
		domain.Violation{Code: domain.ViolationStopOverlap, StopID: "s2", Date: dec12})
}

// T02.5: every stop is compared with the stop before it in visit order, and a
// stop's order violation comes before its other violations.
func TestCheckFeasibilityOrderComparesNeighboursInVisitOrder(t *testing.T) {
	in := dayTrip(dec12,
		stopAt("s1", "p001", at(10, 0), at(11, 0)),
		stopAt("s2", "p404", at(9, 0), at(9, 30)),
		stopAt("s3", "p001", at(9, 15), at(9, 45)),
		stopAt("s4", "p001", at(12, 0), at(13, 0)),
	)

	wantViolations(t, domain.CheckFeasibility(in),
		domain.Violation{Code: domain.ViolationPlaceNotInRelease, StopID: "s2", Date: dec12},
		domain.Violation{Code: domain.ViolationStopOrder, StopID: "s2", Date: dec12},
		domain.Violation{Code: domain.ViolationStopOverlap, StopID: "s3", Date: dec12})
}

// T02.5: a stop on a date outside the trip gets reference checks only.
func TestCheckFeasibilityNoOrderCheckOutsideTrip(t *testing.T) {
	in := dayTrip(dec12)
	in.Itinerary = []domain.ItineraryDate{{Date: dec13, Stops: []domain.Stop{
		stopAt("s1", "p001", at(10, 0), at(11, 0)),
		stopAt("s2", "p001", at(9, 0), at(9, 30)),
	}}}

	wantViolations(t, domain.CheckFeasibility(in),
		domain.Violation{Code: domain.ViolationOutsideTripDates, StopID: "s1", Date: dec13},
		domain.Violation{Code: domain.ViolationOutsideTripDates, StopID: "s2", Date: dec13})
}

// T02.5-AC-02: a first trip date before the evaluation instant's local date
// is in the past.
func TestCheckFeasibilityTripDatePast(t *testing.T) {
	dec6 := date(2026, time.December, 6)
	dec7 := date(2026, time.December, 7)
	trip := func(first domain.LocalDate, stops ...domain.Stop) domain.FeasibilityInput {
		in := holidayTrip(first, stops...)
		in.Now = evaluatedAt
		return in
	}

	// A draft without stops always reports scheduleEmpty (FEAT-004-T05.4-AC-07).
	empty := domain.Violation{Code: domain.ViolationScheduleEmpty}
	wantViolations(t, domain.CheckFeasibility(trip(dec7)), empty)
	wantViolations(t, domain.CheckFeasibility(trip(dec7, stopAt("s1", "p001", at(9, 0), at(10, 0)))))

	past := domain.Violation{Code: domain.ViolationTripDatePast, Date: dec6}
	wantViolations(t, domain.CheckFeasibility(trip(dec6)), empty, past)

	withStops := trip(dec6, stopAt("s1", "p404", at(9, 0), at(10, 0)))
	withStops.StartPlaceID = "p405"
	wantViolations(t, domain.CheckFeasibility(withStops), past,
		domain.Violation{Code: domain.ViolationPlaceNotInRelease},
		domain.Violation{Code: domain.ViolationPlaceNotInRelease, StopID: "s1", Date: dec6})
}

// T02.5-AC-02: only the first trip date decides.
func TestCheckFeasibilityTripDatePastUsesFirstTripDate(t *testing.T) {
	dec7 := date(2026, time.December, 7)
	in := dayTrip(dec7)
	in.Now = domain.LocalInstant{Date: dec7, Minute: at(10, 0)}
	in.Days = []domain.TripDay{day(dec7, at(0, 0), at(24, 0)), day(dec7.AddDays(1), at(0, 0), at(24, 0))}
	empty := domain.Violation{Code: domain.ViolationScheduleEmpty}
	wantViolations(t, domain.CheckFeasibility(in), empty)

	in.Now = domain.LocalInstant{Date: dec7.AddDays(1), Minute: at(10, 0)}
	wantViolations(t, domain.CheckFeasibility(in), empty, domain.Violation{Code: domain.ViolationTripDatePast, Date: dec7})
}

// T02.5-AC-02: the earliest trip date decides whatever the order of the days,
// and a trip without days has no past date.
func TestCheckFeasibilityTripDatePastIgnoresDayOrderAndEmptyTrip(t *testing.T) {
	dec7 := date(2026, time.December, 7)
	in := dayTrip(dec7)
	in.Now = domain.LocalInstant{Date: dec7.AddDays(1), Minute: at(10, 0)}
	in.Days = []domain.TripDay{day(dec7.AddDays(2), at(0, 0), at(24, 0)), day(dec7, at(0, 0), at(24, 0))}
	empty := domain.Violation{Code: domain.ViolationScheduleEmpty}
	wantViolations(t, domain.CheckFeasibility(in), empty, domain.Violation{Code: domain.ViolationTripDatePast, Date: dec7})

	in.Days = nil
	in.Itinerary = nil
	wantViolations(t, domain.CheckFeasibility(in), empty)
}
