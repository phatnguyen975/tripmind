package evaluation_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/evaluation"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// Days of the synthetic batch. asOf is Monday 2026-12-14, so dates from
// 2026-12-21 on are outside the forecast window and need no weather.
var (
	lastForecastDay = planning.NewLocalDate(2026, time.December, 20)
	sunday          = planning.NewLocalDate(2026, time.December, 27)
	monday          = planning.NewLocalDate(2026, time.December, 28)
	tuesday         = planning.NewLocalDate(2026, time.December, 29)
	wednesday       = planning.NewLocalDate(2026, time.December, 30)
)

// trip moves a request to the given dates and daily window.
func (w *workspace) trip(index int, from, to string, dates ...planning.LocalDate) {
	w.t.Helper()
	w.changeRequest(index, func(r map[string]any) {
		list := make([]any, len(dates))
		for i, date := range dates {
			list[i] = date.String()
		}
		r["dates"] = list
		r["hours"] = map[string]any{"from": from, "to": to}
	})
}

func (w *workspace) scope(index int) *evaluation.Scope {
	w.t.Helper()
	batch := w.accepted()
	scope, err := evaluation.NewScope(batch, batch.Requests[index], nil)
	if err != nil {
		w.t.Fatal(err)
	}
	return scope
}

// visit is a stop from and to minutes of its trip date, with one option of
// each listed participant.
func visit(place string, from, to int, selections map[planning.ParticipantID][]planning.OptionID) planning.Stop {
	return planning.Stop{ID: planning.StopID(place), PlaceID: planning.PlaceID(place), StartMinute: from, EndMinute: to, Selections: selections}
}

func by(member string, options ...planning.OptionID) map[planning.ParticipantID][]planning.OptionID {
	return map[planning.ParticipantID][]planning.OptionID{planning.ParticipantID(member): options}
}

func evaluate(t *testing.T, scope *evaluation.Scope, date planning.LocalDate, stops ...planning.Stop) planning.EvaluationResult {
	t.Helper()
	result, err := scope.Evaluator().Evaluate(t.Context(), scope.EvaluationRequest([]planning.ItineraryDate{{Date: date, Stops: stops}}))
	if err != nil {
		t.Errorf("evaluate: %v", err)
	}
	return result
}

func violations(result planning.EvaluationResult) []string {
	codes := []string{}
	for _, v := range result.Violations {
		codes = append(codes, string(v.Code))
	}
	return codes
}

func warnings(result planning.EvaluationResult) []string {
	codes := []string{}
	for _, w := range result.Warnings {
		codes = append(codes, string(w.Code))
	}
	return codes
}

// call runs one tool handler and decodes its result.
func call(t *testing.T, handler planning.AgentToolHandler, scope *evaluation.Scope, arguments string) map[string]any {
	t.Helper()
	content, rejection, err := handler(t.Context(), scope.ToolScope("run-1"), json.RawMessage(arguments))
	if err != nil || rejection != "" {
		t.Fatalf("tool call: rejection %q, error %v", rejection, err)
	}
	var out map[string]any
	if err := json.Unmarshal(content, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// encoded is a value as JSON, for comparing tool results.
func encoded(t *testing.T, value any) string {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func catalog(t *testing.T, scope *evaluation.Scope) []planning.AgentPlace {
	t.Helper()
	read, err := scope.Places().Catalog.Places(t.Context(), scope.ToolScope("run-1").CheckedReleaseID)
	if err != nil {
		t.Fatal(err)
	}
	return read
}

// freeTicket turns the free entry of the cafe into a free ticket.
func freeTicket(w *workspace) {
	w.edit("data/menu_items.json", func(d any) { record(d, 3)["kind"] = "ticket" })
}

func TestScopeKeepsTheCheckedFacts(t *testing.T) {
	w := newWorkspace(t)
	w.edit("data/places.json", func(d any) { record(d, 0)["description"] = "Synthetic exhibits" })
	places := catalog(t, w.scope(individual))
	if len(places) != 3 {
		t.Fatalf("got %d places", len(places))
	}
	museum, market := places[0], places[1]
	facts := museum.Facts
	if facts.ID != "p001" || facts.NameVI != "Synthetic Museum" || facts.Latitude != 10.7769 || facts.Longitude != 106.7009 ||
		facts.Outdoor || facts.TypicalDurationMin != 60 || !market.Facts.Outdoor {
		t.Errorf("museum = %+v", facts)
	}
	// Rationale grounding reads both names, so the English one is kept.
	if facts.NameEN == nil || *facts.NameEN != "Synthetic History Museum" || market.Facts.NameEN != nil {
		t.Errorf("english names = %v, %v", facts.NameEN, market.Facts.NameEN)
	}
	if museum.Type != "museum" || museum.District != "District 1" || museum.PriceLevel != 2 || museum.Description != "Synthetic exhibits" {
		t.Errorf("museum = %+v", museum)
	}
	if len(museum.Options) != 1 || museum.Options[0].ID != "p001-ticket" || museum.Options[0].PlaceID != "p001" || museum.Options[0].PriceVND != 40000 {
		t.Errorf("options = %+v", museum.Options)
	}
}

func TestScopeKeepsTheDirectionOfTravel(t *testing.T) {
	w := newWorkspace(t)
	freeTicket(w)
	w.trip(individual, "00:00", "24:00", wednesday)
	scope := w.scope(individual)
	for arguments, want := range map[string]string{
		`{"from":"p001","to":"p003"}`: `{"legs":[{"from":"p001","minutes":12,"to":"p003"}]}`,
		`{"from":"p003","to":"p001"}`: `{"legs":[{"from":"p003","minutes":11,"to":"p001"}]}`,
	} {
		if got := encoded(t, call(t, scope.Places().TravelTime, scope, arguments)); got != want {
			t.Errorf("%s = %s, want %s", arguments, got, want)
		}
	}
	// A gap of 11 minutes is enough from the cafe to the museum only.
	back := evaluate(t, scope, wednesday,
		visit("p003", 540, 600, by("me", "p003-service")), visit("p001", 611, 660, by("me", "p001-ticket")))
	there := evaluate(t, scope, wednesday,
		visit("p001", 540, 600, by("me", "p001-ticket")), visit("p003", 611, 660, by("me", "p003-service")))
	if slices.Contains(violations(back), "travelGap") || !slices.Contains(violations(there), "travelGap") {
		t.Errorf("back = %v, there = %v", violations(back), violations(there))
	}
}

func TestScopeHoldsNoLegForAnUnknownRoute(t *testing.T) {
	w := newWorkspace(t)
	w.edit("data/travel_time_matrix.json", func(d any) { d.(map[string]any)["minutes"].([]any)[0].([]any)[1] = nil })
	scope := w.scope(individual)
	legs, err := scope.Places().Catalog.TravelMinutes(t.Context(), scope.ToolScope("run-1").CheckedReleaseID, []string{"p001", "p002"})
	if err != nil {
		t.Fatal(err)
	}
	if _, known := legs[planning.Leg{From: "p001", To: "p002"}]; known || legs[planning.Leg{From: "p002", To: "p001"}] != 14 {
		t.Errorf("legs = %v", legs)
	}
}

// The scorer adds up the price of every chosen item and nothing else.
func TestScopeChargesVisitsLikeTheScorer(t *testing.T) {
	w := newWorkspace(t)
	freeTicket(w)
	w.edit("data/places.json", func(d any) {
		record(d, 0)["ticket_price_vnd"] = 99000
		record(d, 1)["ticket_price_vnd"] = 90000 // the market has no ticket item
	})
	w.trip(individual, "00:00", "24:00", wednesday)
	scope := w.scope(individual)
	result := evaluate(t, scope, wednesday,
		visit("p001", 540, 600, by("me", "p001-ticket")),
		visit("p003", 630, 660, by("me", "p003-service", "p003-food")),
		visit("p002", 1140, 1200, by("me", "p002-drink")))
	if len(result.Violations) != 0 || result.TotalVnd != 90000 || result.Participants[0].EstimateVnd != 90000 {
		t.Errorf("violations = %v, total = %d", violations(result), result.TotalVnd)
	}
	menu := encoded(t, call(t, scope.Places().Menu, scope, `{"place":"p003"}`))
	for _, part := range []string{`"item":"p003-food","name":"Banh mi","priceVnd":35000,"visitChargeRelation":"addOn"`,
		`"item":"p003-service","name":"Free entry","priceVnd":0,"visitChargeRelation":"coversVisit"`, `"admissionRequired":false`} {
		if !strings.Contains(menu, part) {
			t.Errorf("menu lacks %s: %s", part, menu)
		}
	}
	// Two units of the drink are two prices.
	cost := encoded(t, call(t, scope.Checks().ComputeCost, scope, `{"stops":[`+
		`{"date":"2026-12-30","place":"p001","start":"09:00","end":"10:00","items":[{"item":"p001-ticket"}]},`+
		`{"date":"2026-12-30","place":"p003","start":"10:30","end":"11:00","items":[{"item":"p003-service"},{"item":"p003-food"}]},`+
		`{"date":"2026-12-30","place":"p002","start":"19:00","end":"20:00","items":[{"item":"p002-drink","qty":2}]}]}`))
	if want := `{"perPersonCost":[{"complete":true,"costVnd":105000,"member":"me"}],"totalVnd":105000}`; cost != want {
		t.Errorf("cost = %s", cost)
	}
}

// cheapest is an option that completes a stop at each place.
var cheapest = map[string]planning.OptionID{"p001": "p001-ticket", "p002": "p002-drink", "p003": "p003-service"}

func TestScopeAppliesOvernightPeriods(t *testing.T) {
	// The market opens 18:00 to 26:00 every day unless a case changes it.
	closedTuesday := func(w *workspace) {
		w.edit("data/places.json", func(d any) { record(d, 1)["opening_hours"].(map[string]any)["tue"] = []any{} })
	}
	for name, tc := range map[string]struct {
		change   func(w *workspace)
		date     planning.LocalDate
		place    string
		from, to int
		open     bool
	}{
		"closed weekday":                  {nil, monday, "p001", 540, 600, false},
		"open weekday":                    {nil, tuesday, "p001", 540, 600, true},
		"break between periods":           {nil, tuesday, "p001", 720, 750, false},
		"before midnight":                 {nil, monday, "p002", 1380, 1440, true},
		"after midnight":                  {nil, monday, "p002", 60, 90, true},
		"closed gap":                      {nil, monday, "p002", 1020, 1050, false},
		"past the night of an empty day":  {closedTuesday, tuesday, "p002", 180, 240, false},
		"night before an empty day":       {closedTuesday, tuesday, "p002", 60, 90, true},
		"evening of an empty day":         {closedTuesday, tuesday, "p002", 1140, 1200, false},
		"evening before the empty day":    {closedTuesday, monday, "p002", 1140, 1200, true},
		"a whole civil day after 24 open": {nil, tuesday, "p003", 540, 600, true},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorkspace(t)
			if tc.change != nil {
				tc.change(w)
			}
			w.trip(individual, "00:00", "24:00", sunday, monday, tuesday)
			result := evaluate(t, w.scope(individual), tc.date, visit(tc.place, tc.from, tc.to, by("me", cheapest[tc.place])))
			want := []string{}
			if !tc.open {
				want = []string{"openingPeriod"}
			}
			if got := violations(result); !slices.Equal(got, want) {
				t.Errorf("violations = %v, want %v", got, want)
			}
		})
	}
}

// setRain sets the rain of one hour of the frozen weather.
func (w *workspace) setRain(date string, hour int, value any) {
	w.t.Helper()
	w.edit(weatherFile, func(d any) {
		if _, listed := days(d)[date]; !listed {
			days(d)[date] = map[string]any{"rain": slices.Repeat([]any{10}, 24)}
		}
		rainOf(d, date)[hour] = value
	})
}

func TestScopePlansAtTheStartOfAsOf(t *testing.T) {
	now := newWorkspace(t).scope(individual).Now()
	if want := time.Date(2026, time.December, 14, 0, 0, 0, 0, time.FixedZone("ICT", 7*60*60)); !now.Equal(want) {
		t.Errorf("now = %v", now)
	}
}

func TestScopeAppliesTheFrozenRain(t *testing.T) {
	asOf := planning.NewLocalDate(2026, time.December, 14)
	after := planning.NewLocalDate(2026, time.December, 21)
	for name, tc := range map[string]struct {
		date    planning.LocalDate
		hour    int
		rain    float64
		refused bool
	}{
		"first hour of asOf":      {asOf, 0, 61, true},
		"exactly the limit":       {asOf, 0, 60, false},
		"just above the limit":    {asOf, 0, 60.2, true},
		"last hour of the window": {lastForecastDay, 23, 61, true},
		"first hour past it":      {after, 0, 90, false},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorkspace(t)
			w.setRain(tc.date.String(), tc.hour, tc.rain)
			w.trip(individual, "00:00", "24:00", tc.date)
			// The stop leaves time to travel from the starting point.
			result := evaluate(t, w.scope(individual), tc.date, visit("p002", tc.hour*60+15, tc.hour*60+60, by("me", "p002-drink")))
			want := []string{}
			if tc.refused {
				want = []string{"rain"}
			}
			if !slices.Equal(violations(result), want) || slices.Contains(warnings(result), "forecastUnavailable") {
				t.Errorf("violations = %v, warnings = %v", violations(result), warnings(result))
			}
		})
	}
}

func TestScopeReportsAMissingRainValue(t *testing.T) {
	w := newWorkspace(t)
	asOfNext := planning.NewLocalDate(2026, time.December, 15)
	w.trip(individual, "00:00", "01:00", asOfNext)
	result := evaluate(t, w.scope(individual), asOfNext, visit("p002", 120, 180, by("me", "p002-drink")))
	if !slices.Contains(warnings(result), "forecastUnavailable") || slices.Contains(violations(result), "rain") {
		t.Errorf("violations = %v, warnings = %v", violations(result), warnings(result))
	}
}

func TestScopeAnswersEveryCoordinateWithTheFrozenWeather(t *testing.T) {
	scope := newWorkspace(t).scope(individual)
	first, err := scope.Evaluator().Forecasts.Forecast(t.Context(), 10.7, 106.7)
	if err != nil {
		t.Fatal(err)
	}
	second, err := scope.Evaluator().Forecasts.Forecast(t.Context(), -33.9, 18.4)
	if err != nil {
		t.Fatal(err)
	}
	// Three days of 24 hours, less the one null hour.
	if len(first.RainPercent) != 71 || !reflect.DeepEqual(first.RainPercent, second.RainPercent) || second.GridLatitude != -33.9 {
		t.Errorf("%d and %d hours", len(first.RainPercent), len(second.RainPercent))
	}
}

func TestScopeServesTheWeatherTool(t *testing.T) {
	scope := newWorkspace(t).scope(individual)
	weather := scope.Weather(func(context.Context, planning.AgentToolScope) ([]string, error) { return []string{"p002"}, nil })
	for arguments, want := range map[string]string{
		`{"date":"2026-12-15","hour":3}`: `"coverage":"available","hour":3,"rainPercent":10`,
		`{"date":"2026-12-15","hour":2}`: `"coverage":"unavailable","hour":2,"rainPercent":null`,
		`{"date":"2026-12-21","hour":0}`: `"coverage":"outOfHorizon","hour":0,"rainPercent":null`,
		`{"date":"2026-12-20","hour":9}`: `"holiday":"Synthetic Holiday"`,
		`{"date":"2027-01-05","hour":9}`: `"calendarCoverage":false`,
	} {
		if got := encoded(t, call(t, weather.Handle, scope, arguments)); !strings.Contains(got, want) {
			t.Errorf("%s = %s, want %s", arguments, got, want)
		}
	}
}

func TestScopeMeasuresTimeApartFromThePlanningClock(t *testing.T) {
	w := newWorkspace(t)
	w.setRain("2026-12-14", 0, 61)
	w.trip(individual, "00:00", "24:00", planning.NewLocalDate(2026, time.December, 14))
	batch := w.accepted()
	for _, measured := range []time.Time{time.Date(1999, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2040, 1, 1, 0, 0, 0, 0, time.UTC)} {
		scope, err := evaluation.NewScope(batch, batch.Requests[individual], func() time.Time { return measured })
		if err != nil {
			t.Fatal(err)
		}
		result := evaluate(t, scope, batch.Requests[individual].Dates[0], visit("p002", 15, 60, by("me", "p002-drink")))
		if !scope.Clock().Equal(measured) || !slices.Contains(violations(result), "rain") {
			t.Errorf("clock = %v, violations = %v", scope.Clock(), violations(result))
		}
	}
	scope, err := evaluation.NewScope(batch, batch.Requests[individual], nil)
	if err != nil {
		t.Fatal(err)
	}
	if time.Since(scope.Clock()) > time.Minute {
		t.Errorf("the default clock is not the real one: %v", scope.Clock())
	}
}

func TestScopeUsesOnlyTheSuppliedCalendars(t *testing.T) {
	museum := visit("p001", 540, 600, by("me", "p001-ticket"))
	t.Run("supplied holiday", func(t *testing.T) {
		w := newWorkspace(t)
		w.trip(individual, "08:00", "18:00", lastForecastDay)
		result := evaluate(t, w.scope(individual), lastForecastDay, museum)
		want := []planning.CalendarUse{{Date: lastForecastDay, Version: "VN-2026-r1"}}
		if len(result.Violations) != 0 || !slices.Equal(warnings(result), []string{"holidayHoursUnverified"}) ||
			!reflect.DeepEqual(result.HolidayCalendars, want) {
			t.Errorf("violations = %v, warnings = %v, calendars = %v", violations(result), warnings(result), result.HolidayCalendars)
		}
	})
	t.Run("uncovered date", func(t *testing.T) {
		later := planning.NewLocalDate(2027, time.January, 5)
		w := newWorkspace(t)
		w.trip(individual, "08:00", "18:00", later)
		result := evaluate(t, w.scope(individual), later, museum)
		if !slices.Equal(warnings(result), []string{"holidayCalendarUnavailable"}) || len(result.HolidayCalendars) != 0 {
			t.Errorf("warnings = %v, calendars = %v", warnings(result), result.HolidayCalendars)
		}
	})
	t.Run("pins", func(t *testing.T) {
		scope := newWorkspace(t).scope(individual)
		pins := scope.ToolScope("run-1").CalendarPins
		if want := []planning.AgentCalendarPin{{Year: 2026, ReleaseID: "VN-2026-r1"}}; !reflect.DeepEqual(pins, want) {
			t.Fatalf("pins = %v", pins)
		}
		read, err := scope.Places().Calendars.PinnedCalendars(t.Context(), []string{"VN-2026-r1", "VN-2027-r1"})
		if err != nil || len(read) != 1 || read[0].Holidays[lastForecastDay] != "Synthetic Holiday" {
			t.Errorf("calendars = %+v, err = %v", read, err)
		}
	})
}

func TestScopeOfAnIndividualRequest(t *testing.T) {
	scope := newWorkspace(t).scope(individual)
	request := scope.EvaluationRequest(nil)
	if request.Mode != planning.IndividualTrip || request.PlanningMode != planning.AgentMode ||
		!slices.Equal(request.Participants, []planning.ParticipantID{"me"}) || request.IndividualBudgetVnd == nil ||
		*request.IndividualBudgetVnd != 300000 || request.CreatorDisplayName != "" || request.GroupID != "" {
		t.Errorf("request = %+v", request)
	}
	tools := scope.ToolScope("run-1")
	want := []planning.DayDocument{{Date: "2026-12-14", OpensAtMinute: 480, ClosesAtMinute: 1080}}
	if tools.RunID != "run-1" || tools.SessionID != "r01" || tools.StartingPlaceID != "p001" ||
		!slices.Equal(tools.ParticipantRefs, []string{"me"}) || !reflect.DeepEqual(tools.Days, want) {
		t.Errorf("tool scope = %+v", tools)
	}
	got := encoded(t, call(t, scope.Profiles().Handle, scope, `{"member":"me"}`))
	if got != `{"profiles":[{"interests":["history"],"member":"me","visitedPlaceIds":[]}]}` {
		t.Errorf("profile = %s", got)
	}
	limits, err := scope.Checks().Limits(t.Context(), tools)
	if err != nil || limits.Mode != planning.IndividualTrip || limits.BudgetVnd == nil || *limits.BudgetVnd != 300000 || len(limits.Members) != 0 {
		t.Errorf("limits = %+v, err = %v", limits, err)
	}
}

// reordered lists the group members as m3, m1, M2.
func reordered(r map[string]any) {
	budget := inside(r, "budget")
	budget["members"] = []any{
		map[string]any{"id": "m3"}, map[string]any{"id": "m1", "cap": 200000}, map[string]any{"id": "M2", "cap": nil},
	}
	r["interests"] = map[string]any{"m1": []any{"food"}, "M2": []any{}, "m3": []any{"nature"}}
}

func TestScopeOfAGroupRequest(t *testing.T) {
	w := newWorkspace(t)
	w.changeRequest(group, reordered)
	w.trip(group, "00:00", "24:00", wednesday, tuesday)
	scope := w.scope(group)
	tools := scope.ToolScope("run-2")
	if !slices.Equal(tools.ParticipantRefs, []string{"m3", "m1", "M2"}) || tools.Days[0].Date != "2026-12-29" || tools.Days[1].Date != "2026-12-30" {
		t.Errorf("tool scope = %+v", tools)
	}
	request := scope.EvaluationRequest(nil)
	inputs, err := scope.Evaluator().Groups.Read(t.Context(), request.Actor, request.GroupID)
	if err != nil || request.Mode != planning.GroupTrip || inputs.GroupBudgetVnd == nil || *inputs.GroupBudgetVnd != 900000 || len(inputs.Members) != 3 {
		t.Fatalf("inputs = %+v, err = %v", inputs, err)
	}
	for i, member := range inputs.Members {
		capped := member.AccountID == "m1"
		if member.AccountID != tools.ParticipantRefs[i] || !member.Eligible || member.DisplayName != "" || (member.PersonalCapVnd != nil) != capped {
			t.Errorf("member = %+v", member)
		}
	}
	got := encoded(t, call(t, scope.Profiles().Handle, scope, `{"member":"M2"}`))
	if got != `{"profiles":[{"interests":["nature"],"member":"m3","visitedPlaceIds":[]},{"interests":["food"],"member":"m1","visitedPlaceIds":[]},{"interests":[],"member":"M2","visitedPlaceIds":[]}]}` {
		t.Errorf("profiles = %s", got)
	}
	// The lowest cap of the group limits every member, as in the scorer.
	stop := visit("p001", 540, 600, map[planning.ParticipantID][]planning.OptionID{
		"m3": {"p001-ticket"}, "m1": {"p001-ticket"}, "M2": {"p001-ticket"}})
	w.edit("data/menu_items.json", func(d any) { record(d, 0)["price_vnd"] = 250000 })
	over := evaluate(t, w.scope(group), wednesday, stop)
	if over.TotalVnd != 750000 || !slices.Equal(violations(over), []string{"participantCapExceeded", "participantCapExceeded", "participantCapExceeded"}) {
		t.Errorf("total = %d, violations = %v", over.TotalVnd, violations(over))
	}
	limits, err := scope.Checks().Limits(t.Context(), tools)
	if err != nil || limits.Mode != planning.GroupTrip || *limits.BudgetVnd != 900000 || len(limits.Members) != 3 ||
		limits.Members[1].Ref != "m1" || *limits.Members[1].CapVnd != 200000 || limits.Members[2].CapVnd != nil || !limits.Members[2].Eligible {
		t.Errorf("limits = %+v, err = %v", limits, err)
	}
}

// The profile tool compares accounts without letter case.
func TestNewScopeRejectsMemberIDsThatDifferOnlyInCase(t *testing.T) {
	w := newWorkspace(t)
	w.changeRequest(group, func(r map[string]any) {
		member(r, 1)["id"] = "M1"
		r["interests"] = map[string]any{"m1": []any{}, "M1": []any{}, "m3": []any{}}
	})
	batch := w.accepted()
	if _, err := evaluation.NewScope(batch, batch.Requests[group], nil); err == nil || !strings.Contains(err.Error(), "letter case") {
		t.Errorf("err = %v", err)
	}
}

func TestScopeAnswersOnlyForItsOwnRequest(t *testing.T) {
	scope := newWorkspace(t).scope(group)
	read, err := scope.Places().Catalog.Places(t.Context(), "another-release")
	if err != nil || len(read) != 0 || len(catalog(t, scope)) != 3 {
		t.Errorf("places = %d, err = %v", len(read), err)
	}
	request := scope.EvaluationRequest(nil)
	if _, err := scope.Evaluator().Groups.Read(t.Context(), request.Actor, "r01"); !errors.Is(err, planning.ErrGroupNotFound) {
		t.Errorf("err = %v", err)
	}
}

// snapshotOf reads everything a scope holds, as text.
func snapshotOf(t *testing.T, scope *evaluation.Scope) string {
	t.Helper()
	forecast, err := scope.Evaluator().Forecasts.Forecast(t.Context(), 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	calendars, err := scope.Places().Calendars.PinnedCalendars(t.Context(), []string{"VN-2026-r1"})
	if err != nil {
		t.Fatal(err)
	}
	legs, err := scope.Places().Catalog.TravelMinutes(t.Context(), scope.ToolScope("run").CheckedReleaseID, []string{"p001", "p002", "p003"})
	if err != nil {
		t.Fatal(err)
	}
	request := scope.EvaluationRequest(nil)
	inputs, err := scope.Evaluator().Groups.Read(t.Context(), request.Actor, request.GroupID)
	if err != nil {
		t.Fatal(err)
	}
	profiles := call(t, scope.Profiles().Handle, scope, `{"member":"m1"}`)
	rain := []string{}
	for hour, percent := range forecast.RainPercent {
		rain = append(rain, encoded(t, []any{hour.Date.String(), hour.Hour, percent}))
	}
	slices.Sort(rain)
	holidays := []string{}
	for _, c := range calendars {
		for date, name := range c.Holidays {
			holidays = append(holidays, date.String()+" "+name)
		}
	}
	slices.Sort(holidays)
	travel := []string{}
	for leg, minutes := range legs {
		travel = append(travel, encoded(t, []any{leg.From, leg.To, minutes}))
	}
	slices.Sort(travel)
	return encoded(t, []any{catalog(t, scope), rain, holidays, travel, inputs, profiles, scope.ToolScope("run"), request})
}

// scribble changes everything that can be changed in what a scope returned.
func scribble(t *testing.T, scope *evaluation.Scope) {
	t.Helper()
	places := catalog(t, scope)
	places[0].Facts.WeeklyHours[1][0].OpensAt = 1
	places[0].Options[0].PriceVND = 1
	*places[0].Facts.DefaultVisitChargeVND = 1
	*places[0].Facts.NameEN = "x"
	forecast, err := scope.Evaluator().Forecasts.Forecast(t.Context(), 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	clear(forecast.RainPercent)
	calendars, err := scope.Places().Calendars.PinnedCalendars(t.Context(), []string{"VN-2026-r1"})
	if err != nil {
		t.Fatal(err)
	}
	clear(calendars[0].Holidays)
	tools := scope.ToolScope("run")
	tools.ParticipantRefs[0], tools.Days[0].Date, tools.CalendarPins[0].ReleaseID = "x", "x", "x"
	request := scope.EvaluationRequest(nil)
	request.Participants[0], request.Days[0].OpensAtMinute = "x", 1
	inputs, err := scope.Evaluator().Groups.Read(t.Context(), request.Actor, request.GroupID)
	if err != nil {
		t.Fatal(err)
	}
	*inputs.GroupBudgetVnd, *inputs.Members[0].PersonalCapVnd = 1, 1
}

func TestScopesShareNoMutableState(t *testing.T) {
	w := newWorkspace(t)
	batch := w.accepted()
	build := func() *evaluation.Scope {
		scope, err := evaluation.NewScope(batch, batch.Requests[group], nil)
		if err != nil {
			t.Fatal(err)
		}
		return scope
	}
	first, second := build(), build()
	before := snapshotOf(t, second)
	if !strings.Contains(before, "p001-ticket") || !strings.Contains(before, "Synthetic Holiday") {
		t.Fatalf("snapshot = %s", before)
	}
	scribble(t, first)
	// The batch the scopes came from changes too.
	batch.Places[0].Interests[0] = "x"
	batch.Places[0].Opening[time.Tuesday][0].OpensAt = 1
	batch.Items[0].PriceVnd = 1
	*batch.Travel.Minutes[0][1] = 1
	clear(batch.Weather)
	batch.Calendars[0].Holidays[0].Names[0] = "x"
	batch.Requests[group].Dates[0] = tuesday
	batch.Requests[group].Interests["m1"][0] = "x"
	*batch.Requests[group].Budget.Members[0].CapVnd = 1
	batch.Requests[group].Budget.Members[0].ID = "x"
	for name, scope := range map[string]*evaluation.Scope{"the scope that was read": first, "the other scope": second} {
		if after := snapshotOf(t, scope); after != before {
			t.Errorf("%s changed:\n%s\n%s", name, before, after)
		}
	}
}

func TestScopesAreSafeForConcurrentUse(t *testing.T) {
	w := newWorkspace(t)
	w.trip(individual, "00:00", "24:00", wednesday)
	scope := w.scope(individual)
	var group sync.WaitGroup
	for range 8 {
		group.Go(func() {
			result := evaluate(t, scope, wednesday, visit("p001", 540, 600, by("me", "p001-ticket")))
			if result.TotalVnd != 40000 {
				t.Errorf("total = %d", result.TotalVnd)
			}
		})
	}
	group.Wait()
}
