package planning

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

type agentForecasts struct {
	calls int
	err   error
	rain  map[LocalHour]int
}

func (f *agentForecasts) Forecast(context.Context, float64, float64) (CellForecast, error) {
	f.calls++
	return CellForecast{RainPercent: f.rain}, f.err
}

// The clock is 2026-12-13 10:00 local, so the horizon ends 2026-12-20 10:00.
func weatherTools() (AgentWeather, *agentForecasts, *agentCatalog) {
	_, catalog := evidenceTools()
	today := NewLocalDate(2026, time.December, 13)
	forecasts := &agentForecasts{rain: map[LocalHour]int{{Date: today, Hour: 10}: 0, {Date: today, Hour: 11}: 70}}
	return AgentWeather{Catalog: catalog, Calendars: pinnedCalendars(), Forecasts: forecasts,
		ForecastPlaces: func(context.Context, AgentToolScope) ([]string, error) { return []string{"p3", "p1"}, nil },
		Now:            func() time.Time { return time.Date(2026, 12, 13, 3, 0, 0, 0, time.UTC) },
	}, forecasts, catalog
}

type weather struct {
	Days []struct {
		Date             string
		CalendarCoverage bool
		Holiday          *string
		Forecasts        []struct {
			Place string
			Hours []struct {
				Hour        int
				Coverage    string
				RainPercent *int
			}
		}
	}
}

func askWeather(t *testing.T, tool AgentWeather, arguments string, dates ...string) weather {
	t.Helper()
	var out weather
	scope := evidenceScope()
	if len(dates) > 0 {
		scope.CandidatePlaceIDs = []string{"p3"}
		scope.Days = nil
		for _, date := range dates {
			scope.Days = append(scope.Days, DayDocument{Date: date, ClosesAtMinute: 24 * 60})
		}
	}
	if err := json.Unmarshal([]byte(answered(t, tool.Handle, scope, "get_weather", arguments)), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// hours renders the hours of one day's only place as hour:coverage:rain.
func (w weather) hours(t *testing.T, day int) []string {
	t.Helper()
	if len(w.Days) <= day || len(w.Days[day].Forecasts) != 1 || w.Days[day].Forecasts[0].Place != "p3" {
		t.Fatalf("day %d = %+v", day, w.Days)
	}
	var out []string
	for _, hour := range w.Days[day].Forecasts[0].Hours {
		text, err := json.Marshal([]any{hour.Hour, hour.Coverage, hour.RainPercent})
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, strings.Trim(string(text), "[]"))
	}
	return out
}

// FEAT-006-T03.4-AC-03: a verified zero, a missing in-horizon forecast and a
// time outside the horizon are told apart, for outdoor places only.
func TestWeatherTellsTheForecastStatesApart(t *testing.T) {
	tool, _, _ := weatherTools()
	got := askWeather(t, tool, `{"date":"2026-12-13"}`, "2026-12-13", "2026-12-20", "2026-12-21")
	today := got.hours(t, 0)
	if len(today) != 24 {
		t.Fatalf("hours of today = %v", today)
	}
	for hour, want := range map[int]string{
		9: `9,"outOfHorizon",null`, 10: `10,"available",0`, 11: `11,"available",70`, 12: `12,"unavailable",null`,
	} {
		if today[hour] != want {
			t.Errorf("today = %s, want %s", today[hour], want)
		}
	}
	last := got.hours(t, 1)
	if last[9] != `9,"unavailable",null` || last[10] != `10,"outOfHorizon",null` {
		t.Errorf("last day = %v", last[9:11])
	}
	if beyond := got.hours(t, 2); beyond[0] != `0,"outOfHorizon",null` {
		t.Errorf("after the horizon = %v", beyond[0])
	}
}

func TestScopedWeatherIncludesTheWholeOvernightWindow(t *testing.T) {
	tool, _, _ := weatherTools()
	scope := evidenceScope()
	scope.CandidatePlaceIDs = []string{"p3"}
	scope.Days = []DayDocument{{Date: "2026-12-13", OpensAtMinute: 23*60 + 30, ClosesAtMinute: 25*60 + 10}}
	raw := answered(t, tool.Handle, scope, "get_weather", `{"date":"2026-12-13"}`)
	var got weather
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Days) != 2 || got.Days[1].Date != "2026-12-14" {
		t.Fatalf("forecast dates = %+v", got.Days)
	}
	first, next := got.Days[0].Forecasts[0].Hours, got.Days[1].Forecasts[0].Hours
	if len(first) != 1 || first[0].Hour != 23 || len(next) != 2 || next[0].Hour != 0 || next[1].Hour != 1 {
		t.Fatalf("hour coverage = %+v, %+v", first, next)
	}
}

// FEAT-006-T03.4-AC-03: holidays come from the pinned calendars, and a date no
// calendar covers says so.
func TestWeatherReportsPinnedHolidays(t *testing.T) {
	tool, _, _ := weatherTools()
	got := askWeather(t, tool, `{"date":"2026-12-21"}`, "2026-12-21", "2026-12-22", "2027-01-01")
	if len(got.Days) != 3 {
		t.Fatalf("days = %+v", got.Days)
	}
	named := got.Days[0]
	if named.Date != "2026-12-21" || !named.CalendarCoverage || named.Holiday == nil || *named.Holiday != "Test holiday" {
		t.Errorf("holiday = %+v", named)
	}
	if day := got.Days[1]; !day.CalendarCoverage || day.Holiday != nil {
		t.Errorf("ordinary day = %+v", day)
	}
	if day := got.Days[2]; day.CalendarCoverage || day.Holiday != nil {
		t.Errorf("uncovered day = %+v", day)
	}
}

// FEAT-006-T03.4-AC-03: one hour can be asked for, and no forecast is read when
// nothing asked for is inside the horizon.
func TestWeatherReadsOnlyWhatWasAsked(t *testing.T) {
	tool, forecasts, _ := weatherTools()
	one := askWeather(t, tool, `{"date":"2026-12-13","hour":11}`)
	if got := one.hours(t, 0); !slices.Equal(got, []string{`11,"available",70`}) || forecasts.calls != 1 {
		t.Errorf("one hour = %v after %d reads", got, forecasts.calls)
	}
	forecasts.calls = 0
	far := askWeather(t, tool, `{"date":"2026-12-30"}`)
	if got := far.hours(t, 0); len(got) != 24 || forecasts.calls != 0 {
		t.Errorf("far date = %d hours after %d reads", len(got), forecasts.calls)
	}
}

// FEAT-006-T03.4-AC-03: a provider failure leaves in-horizon hours missing, as
// the evaluation does.
func TestWeatherMarksAFailedForecastAsMissing(t *testing.T) {
	tool, forecasts, _ := weatherTools()
	forecasts.err = errors.New("provider failed")
	got := askWeather(t, tool, `{"date":"2026-12-13","hour":10}`)
	if hours := got.hours(t, 0); !slices.Equal(hours, []string{`10,"unavailable",null`}) {
		t.Errorf("hours = %v", hours)
	}
}

// FEAT-006-T03.4-AC-03: required evidence that cannot be read makes the call
// unavailable, and a failed read or an ended context is an error.
func TestWeatherReportsUnavailableEvidence(t *testing.T) {
	tool, _, catalog := weatherTools()
	uncovered := evidenceScope()
	uncovered.CalendarPins[0].ReleaseID = "gone"
	refused(t, tool.Handle, uncovered, `{"date":"2026-12-13"}`, AgentToolEvidenceUnavailable)
	gone := evidenceScope()
	gone.CheckedReleaseID = "retired"
	refused(t, tool.Handle, gone, `{"date":"2026-12-13"}`, AgentToolEvidenceUnavailable)

	outside := tool
	outside.ForecastPlaces = func(context.Context, AgentToolScope) ([]string, error) { return []string{"p8"}, nil }
	refused(t, outside.Handle, evidenceScope(), `{"date":"2026-12-13"}`, AgentToolEvidenceUnavailable)

	failing := tool
	failing.ForecastPlaces = func(context.Context, AgentToolScope) ([]string, error) { return nil, errors.New("no selection") }
	if _, _, err := failing.Handle(t.Context(), evidenceScope(), json.RawMessage(`{"date":"2026-12-13"}`)); err == nil {
		t.Error("a failed place list is no error")
	}
	catalog.err = errors.New("store failed")
	if _, _, err := tool.Handle(t.Context(), evidenceScope(), json.RawMessage(`{"date":"2026-12-13"}`)); err == nil {
		t.Error("a failed catalog read is no error")
	}
	catalog.err = nil
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := tool.Handle(ended, evidenceScope(), json.RawMessage(`{"date":"2026-12-13"}`)); !errors.Is(err, context.Canceled) {
		t.Errorf("an ended context = %v", err)
	}
}
