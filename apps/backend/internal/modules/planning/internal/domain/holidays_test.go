package domain_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning/internal/domain"
)

var (
	dec31 = date(2026, time.December, 31)
	jan1  = date(2027, time.January, 1)
	jan4  = date(2027, time.January, 4)
	jan3  = date(2028, time.January, 3)
)

func year2026() domain.HolidayCalendar {
	return domain.HolidayCalendar{
		Version:    "VN-2026-r1",
		CoversFrom: date(2026, time.January, 1), CoversTo: dec31,
	}
}

// year2027 lists 2027-01-01 as a public holiday.
func year2027() domain.HolidayCalendar {
	return domain.HolidayCalendar{
		Version:    "VN-2027-r1",
		CoversFrom: jan1, CoversTo: date(2027, time.December, 31),
		Holidays: []domain.LocalDate{jan1},
	}
}

// holidayTrip is a trip on d with the 2026 and 2027 calendars.
func holidayTrip(d domain.LocalDate, stops ...domain.Stop) domain.FeasibilityInput {
	in := dayTrip(d, stops...)
	in.HolidayCalendars = []domain.HolidayCalendar{year2026(), year2027()}
	return in
}

// holidayHours gives a place verified hours on a date. No periods is a
// verified closure.
func holidayHours(in domain.FeasibilityInput, place domain.PlaceID, d domain.LocalDate, periods ...domain.OpeningPeriod) {
	facts := in.Facts.Places[place]
	hours := map[domain.LocalDate][]domain.OpeningPeriod{}
	for k, v := range facts.HolidayHours {
		hours[k] = v
	}
	hours[d] = periods
	facts.HolidayHours = hours
	in.Facts.Places[place] = facts
}

func wantWarnings(t *testing.T, got domain.FeasibilityResult, want ...domain.Warning) {
	t.Helper()
	if len(want) == 0 {
		want = nil
	}
	if !reflect.DeepEqual(got.Warnings, want) {
		t.Fatalf("warnings = %+v, want %+v", got.Warnings, want)
	}
}

// T02.3-AC-01: a verified empty holiday exception is a closure and gives no
// opening period violation.
func TestCheckFeasibilityVerifiedHolidayClosure(t *testing.T) {
	in := holidayTrip(jan1, stopAt("s1", "p002", at(9, 0), at(10, 0)))
	holidayHours(in, "p002", jan1)

	res := domain.CheckFeasibility(in)

	wantViolations(t, res, domain.Violation{Code: domain.ViolationHolidayClosure, StopID: "s1", Date: jan1})
	wantWarnings(t, res)
}

// T02.3-AC-02: verified holiday hours replace the weekly hours.
func TestCheckFeasibilityVerifiedHolidayHoursReplaceWeekly(t *testing.T) {
	trip := func(start, end int) domain.FeasibilityInput {
		in := holidayTrip(jan1, stopAt("s1", "p001", start, end))
		holidayHours(in, "p001", jan1, period(at(8, 0), at(12, 0)))
		return in
	}

	outside := domain.CheckFeasibility(trip(at(13, 0), at(14, 0)))
	wantViolations(t, outside, openingPeriodViolation("s1", jan1, domain.LocalDate{}))

	inside := domain.CheckFeasibility(trip(at(9, 0), at(10, 0)))
	wantViolations(t, inside)
	wantWarnings(t, inside)
}

// T02.3-AC-03: a holiday without verified hours keeps the weekly hours and
// gives a warning for the stop.
func TestCheckFeasibilityUnverifiedHolidayHours(t *testing.T) {
	res := domain.CheckFeasibility(holidayTrip(jan1, stopAt("s1", "p015", at(9, 0), at(10, 0))))

	wantViolations(t, res)
	wantWarnings(t, res, domain.Warning{Code: domain.WarningHolidayHoursUnverified, StopID: "s1", Date: jan1})
}

// T02.3-AC-03: a date inside coverage that is not listed is not a holiday, and
// an exception recorded for it is ignored.
func TestCheckFeasibilityUnlistedDateIsNotHoliday(t *testing.T) {
	in := holidayTrip(jan4, stopAt("s1", "p015", at(9, 0), at(10, 0)))
	holidayHours(in, "p015", jan4)

	res := domain.CheckFeasibility(in)

	wantViolations(t, res)
	wantWarnings(t, res)
}

// T02.3-AC-04: a date outside calendar coverage keeps the weekly hours and
// gives one warning for the date.
func TestCheckFeasibilityDateOutsideCalendarCoverage(t *testing.T) {
	in := holidayTrip(jan3,
		stopAt("s1", "p001", at(9, 0), at(10, 0)),
		stopAt("s2", "p001", at(18, 0), at(19, 0)),
	)

	res := domain.CheckFeasibility(in)

	wantViolations(t, res, openingPeriodViolation("s2", jan3, domain.LocalDate{}))
	wantWarnings(t, res, domain.Warning{Code: domain.WarningHolidayCalendarUnavailable, Date: jan3})
}

// T02.3-AC-04: a calendar whose coverage ends before the date gives the same
// warning.
func TestCheckFeasibilityCalendarCoverageEndsBeforeDate(t *testing.T) {
	sep1 := date(2027, time.September, 1)
	in := holidayTrip(sep1, stopAt("s1", "p001", at(9, 0), at(10, 0)))
	in.HolidayCalendars[1].CoversTo = date(2027, time.June, 30)

	res := domain.CheckFeasibility(in)

	wantViolations(t, res)
	wantWarnings(t, res, domain.Warning{Code: domain.WarningHolidayCalendarUnavailable, Date: sep1})
}

// overnightNewYear is a trip on 2026-12-31 from p001 with a window of 18:00 to
// 02:00 the next day and a stop at place from start to end.
func overnightNewYear(place domain.PlaceID, start, end int) domain.FeasibilityInput {
	in := holidayTrip(dec31, stopAt("s1", place, start, end))
	in.Days = []domain.TripDay{day(dec31, at(18, 0), at(26, 0))}
	in.StartPlaceID = "p001"
	return in
}

// T02.3-AC-05: a stop after midnight uses the calendar and holiday status of
// its civil date.
func TestCheckFeasibilityStopAfterMidnightUsesCivilDate(t *testing.T) {
	res := domain.CheckFeasibility(overnightNewYear("p017", at(24, 30), at(25, 0)))

	wantViolations(t, res)
	wantWarnings(t, res, domain.Warning{
		Code: domain.WarningHolidayHoursUnverified, StopID: "s1", Date: dec31, CivilDate: jan1,
	})
	wantCalendars := []domain.CalendarUse{{Date: jan1, Version: "VN-2027-r1"}}
	if !reflect.DeepEqual(res.HolidayCalendars, wantCalendars) {
		t.Fatalf("calendars = %+v, want %+v", res.HolidayCalendars, wantCalendars)
	}
}

// T02.3-AC-05: a stop on two civil dates reports the calendar of each.
func TestCheckFeasibilityStopOnTwoCivilDatesReportsEachCalendar(t *testing.T) {
	res := domain.CheckFeasibility(overnightNewYear("p017", at(23, 30), at(24, 30)))

	want := []domain.CalendarUse{{Date: dec31, Version: "VN-2026-r1"}, {Date: jan1, Version: "VN-2027-r1"}}
	if !reflect.DeepEqual(res.HolidayCalendars, want) {
		t.Fatalf("calendars = %+v, want %+v", res.HolidayCalendars, want)
	}
	wantWarnings(t, res, domain.Warning{
		Code: domain.WarningHolidayHoursUnverified, StopID: "s1", Date: dec31, CivilDate: jan1,
	})
}

// T02.3-AC-06: a verified exception replaces the weekly period that carries
// over from the previous civil date.
func TestCheckFeasibilityHolidayHoursReplaceCarriedOverPeriod(t *testing.T) {
	trip := func(start, end int, hours domain.OpeningPeriod) domain.FeasibilityInput {
		in := overnightNewYear("pthu", start, end)
		in.Facts.Places["pthu"] = domain.PlaceFacts{
			DefaultVisitChargeVnd: ptr(0),
			WeeklyPeriods:         map[time.Weekday][]domain.OpeningPeriod{time.Thursday: {period(at(18, 0), at(26, 0))}},
		}
		holidayHours(in, "pthu", jan1, hours)
		return in
	}

	morning := domain.CheckFeasibility(trip(at(24, 30), at(25, 0), period(at(8, 0), at(12, 0))))
	wantViolations(t, morning, openingPeriodViolation("s1", dec31, jan1))

	night := domain.CheckFeasibility(trip(at(23, 30), at(24, 30), period(at(0, 0), at(3, 0))))
	wantViolations(t, night)
}

// T02.3: a verified closure on the civil date after midnight is a holiday
// closure, not an opening period violation.
func TestCheckFeasibilityHolidayClosureAfterMidnight(t *testing.T) {
	in := overnightNewYear("p017", at(24, 30), at(25, 0))
	holidayHours(in, "p017", jan1)

	res := domain.CheckFeasibility(in)

	wantViolations(t, res, domain.Violation{Code: domain.ViolationHolidayClosure, StopID: "s1", Date: dec31, CivilDate: jan1})
}

// T02.3: a stop at a place absent from the release, or on a date outside the
// trip, gets no holiday check.
func TestCheckFeasibilityNoHolidayCheckWithoutReference(t *testing.T) {
	absent := holidayTrip(jan1, stopAt("s1", "p404", at(9, 0), at(10, 0)))
	res := domain.CheckFeasibility(absent)
	wantWarnings(t, res)
	if len(res.HolidayCalendars) != 0 {
		t.Fatalf("calendars = %+v, want none", res.HolidayCalendars)
	}

	outside := holidayTrip(dec31)
	outside.Itinerary = []domain.ItineraryDate{{Date: jan1, Stops: []domain.Stop{stopAt("s1", "p015", at(9, 0), at(10, 0))}}}
	wantWarnings(t, domain.CheckFeasibility(outside))
}

// T02.3: an unverified holiday is reported at most once per stop, for its
// first holiday date.
func TestCheckFeasibilityUnverifiedHolidayReportedOncePerStop(t *testing.T) {
	in := overnightNewYear("p017", at(23, 30), at(24, 30))
	in.HolidayCalendars[0].Holidays = []domain.LocalDate{dec31}

	res := domain.CheckFeasibility(in)

	wantWarnings(t, res, domain.Warning{Code: domain.WarningHolidayHoursUnverified, StopID: "s1", Date: dec31})
}

// T02.3-AC-04: a date before the coverage of the only calendar gives the
// warning.
func TestCheckFeasibilityCalendarCoverageStartsAfterDate(t *testing.T) {
	in := holidayTrip(dec31, stopAt("s1", "p001", at(9, 0), at(10, 0)))
	in.HolidayCalendars = []domain.HolidayCalendar{year2027()}

	wantWarnings(t, domain.CheckFeasibility(in),
		domain.Warning{Code: domain.WarningHolidayCalendarUnavailable, Date: dec31})
}

// T02.3-AC-05: the calendar of a civil date is reported once, however many
// stops occur on it.
func TestCheckFeasibilityCalendarReportedOncePerCivilDate(t *testing.T) {
	in := holidayTrip(jan4,
		stopAt("s1", "p001", at(9, 0), at(10, 0)),
		stopAt("s2", "p001", at(11, 0), at(12, 0)),
	)

	want := []domain.CalendarUse{{Date: jan4, Version: "VN-2027-r1"}}
	if got := domain.CheckFeasibility(in).HolidayCalendars; !reflect.DeepEqual(got, want) {
		t.Fatalf("calendars = %+v, want %+v", got, want)
	}
}
