package domain_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning/internal/domain"
)

// evaluatedAt is the controlled clock of the specification, 2026-12-07 10:00,
// so the forecast horizon ends at 2026-12-14 10:00.
var evaluatedAt = domain.LocalInstant{Date: date(2026, time.December, 7), Minute: at(10, 0)}

func rainy(place domain.PlaceID, d domain.LocalDate, hour, percent int, forecast map[domain.ForecastHour]int) {
	forecast[domain.ForecastHour{PlaceID: place, Date: d, Hour: hour}] = percent
}

// rainTrip is a trip on d evaluated at 2026-12-07 10:00 with the forecast.
func rainTrip(d domain.LocalDate, forecast map[domain.ForecastHour]int, stops ...domain.Stop) domain.FeasibilityInput {
	in := holidayTrip(d, stops...)
	in.Now = evaluatedAt
	in.RainPercent = forecast
	return in
}

func rainViolation(stop domain.StopID, d, civil domain.LocalDate) domain.Violation {
	return domain.Violation{Code: domain.ViolationRain, StopID: stop, Date: d, CivilDate: civil}
}

func forecastWarning(stop domain.StopID, d, civil domain.LocalDate) domain.Warning {
	return domain.Warning{Code: domain.WarningForecastUnavailable, StopID: stop, Date: d, CivilDate: civil}
}

// T02.4-AC-01: an outdoor stop that overlaps an hour above 60% is rejected,
// 60% is allowed, and indoor stops are not checked.
func TestCheckFeasibilityRainAboveSixtyPercent(t *testing.T) {
	forecast := map[domain.ForecastHour]int{}
	for _, place := range []domain.PlaceID{"p015", "p001"} {
		rainy(place, dec12, 14, 70, forecast)
		rainy(place, dec12, 15, 60, forecast)
	}
	rainyHours := func(place domain.PlaceID, start, end int) domain.FeasibilityResult {
		return domain.CheckFeasibility(rainTrip(dec12, forecast, stopAt("s1", place, start, end)))
	}

	wantViolations(t, rainyHours("p015", at(14, 30), at(15, 0)), rainViolation("s1", dec12, domain.LocalDate{}))
	wantViolations(t, rainyHours("p015", at(15, 0), at(15, 45)))
	wantViolations(t, rainyHours("p001", at(14, 0), at(15, 0)))
}

// T02.4-AC-02: a missing in-horizon forecast is a warning, once per stop.
func TestCheckFeasibilityMissingForecastIsWarning(t *testing.T) {
	none := domain.CheckFeasibility(rainTrip(dec12, nil, stopAt("s1", "p017", at(18, 0), at(19, 0))))
	wantViolations(t, none)
	wantWarnings(t, none, forecastWarning("s1", dec12, domain.LocalDate{}))

	several := domain.CheckFeasibility(rainTrip(dec12, nil, stopAt("s1", "p017", at(18, 0), at(21, 0))))
	wantWarnings(t, several, forecastWarning("s1", dec12, domain.LocalDate{}))

	mixed := map[domain.ForecastHour]int{}
	rainy("p017", dec12, 18, 70, mixed)
	both := domain.CheckFeasibility(rainTrip(dec12, mixed, stopAt("s1", "p017", at(18, 0), at(20, 0))))
	wantViolations(t, both, rainViolation("s1", dec12, domain.LocalDate{}))
	wantWarnings(t, both, forecastWarning("s1", dec12, domain.LocalDate{}))
}

// T02.4-AC-03: hours outside the forecast horizon are not checked.
func TestCheckFeasibilityNoRainCheckBeyondHorizon(t *testing.T) {
	dec20 := date(2026, time.December, 20)
	partial := map[domain.ForecastHour]int{}
	rainy("p017", dec20, 9, 90, partial)
	beyond := domain.CheckFeasibility(rainTrip(dec20, partial, stopAt("s1", "p017", at(9, 0), at(11, 0))))
	wantViolations(t, beyond)
	wantWarnings(t, beyond)

	// The horizon ends at 2026-12-14 10:00, so the 10:00 hour is outside it.
	edge := map[domain.ForecastHour]int{}
	rainy("p017", dec14, 9, 90, edge)
	straddle := domain.CheckFeasibility(rainTrip(dec14, edge, stopAt("s1", "p017", at(9, 30), at(10, 30))))
	wantViolations(t, straddle, rainViolation("s1", dec14, domain.LocalDate{}))
	wantWarnings(t, straddle)

	after := map[domain.ForecastHour]int{}
	rainy("p017", dec14, 10, 90, after)
	from := domain.CheckFeasibility(rainTrip(dec14, after, stopAt("s1", "p017", at(10, 0), at(11, 0))))
	wantViolations(t, from)
	wantWarnings(t, from)
}

// T02.4-AC-04: an overnight stop uses the forecast of its civil date.
func TestCheckFeasibilityRainUsesCivilDateAfterMidnight(t *testing.T) {
	trip := func(forecastDate domain.LocalDate) domain.FeasibilityResult {
		forecast := map[domain.ForecastHour]int{}
		rainy("p017", forecastDate, 0, 70, forecast)
		in := rainTrip(dec12, forecast, stopAt("s1", "p017", at(24, 30), at(25, 0)))
		in.Days = []domain.TripDay{day(dec12, at(18, 0), at(26, 0))}
		return domain.CheckFeasibility(in)
	}

	wantViolations(t, trip(dec13), rainViolation("s1", dec12, dec13))
	wantViolations(t, trip(dec12))
}

// T02.4: rain is reported once per stop, and the forecast is read per place.
func TestCheckFeasibilityRainOncePerStopAndPerPlace(t *testing.T) {
	forecast := map[domain.ForecastHour]int{}
	rainy("p017", dec12, 18, 70, forecast)
	rainy("p017", dec12, 19, 80, forecast)
	rainy("p015", dec12, 20, 90, forecast)
	in := rainTrip(dec12, forecast, stopAt("s1", "p017", at(18, 0), at(20, 0)))

	res := domain.CheckFeasibility(in)

	wantViolations(t, res, rainViolation("s1", dec12, domain.LocalDate{}))
	wantWarnings(t, res)
}

// T02.4: a stop on a date outside the trip is not rain-checked.
func TestCheckFeasibilityNoRainCheckOutsideTrip(t *testing.T) {
	forecast := map[domain.ForecastHour]int{}
	rainy("p017", dec13, 9, 90, forecast)
	in := rainTrip(dec12, forecast)
	in.Itinerary = []domain.ItineraryDate{{Date: dec13, Stops: []domain.Stop{stopAt("s1", "p017", at(9, 0), at(10, 0))}}}

	res := domain.CheckFeasibility(in)

	wantViolations(t, res, domain.Violation{Code: domain.ViolationOutsideTripDates, StopID: "s1", Date: dec13})
	if !reflect.DeepEqual(res.Warnings, []domain.Warning(nil)) {
		t.Fatalf("warnings = %+v, want none", res.Warnings)
	}
}

// T02.4-AC-03: an hour that ends before the evaluation instant is outside the
// horizon, and an hour that overlaps it is inside.
func TestCheckFeasibilityNoRainCheckBeforeEvaluationInstant(t *testing.T) {
	dec7 := date(2026, time.December, 7)
	forecast := map[domain.ForecastHour]int{}
	rainy("p017", dec7, 9, 90, forecast)
	in := rainTrip(dec7, forecast, stopAt("s1", "p017", at(9, 30), at(10, 30)))

	res := domain.CheckFeasibility(in)

	wantViolations(t, res)
	wantWarnings(t, res, forecastWarning("s1", dec7, domain.LocalDate{}))
}

// T02.4: a stop on two civil dates reports its first rainy hour and its first
// missing hour.
func TestCheckFeasibilityFirstHourDecidesCivilDate(t *testing.T) {
	stop := stopAt("s1", "p017", at(23, 0), at(25, 0))
	overnight := func(forecast map[domain.ForecastHour]int) domain.FeasibilityResult {
		in := rainTrip(dec12, forecast, stop)
		in.Days = []domain.TripDay{day(dec12, at(18, 0), at(26, 0))}
		return domain.CheckFeasibility(in)
	}

	rainBoth := map[domain.ForecastHour]int{}
	rainy("p017", dec12, 23, 70, rainBoth)
	rainy("p017", dec13, 0, 80, rainBoth)
	wantViolations(t, overnight(rainBoth), rainViolation("s1", dec12, domain.LocalDate{}))

	res := overnight(nil)
	wantWarnings(t, res, forecastWarning("s1", dec12, domain.LocalDate{}))
}
