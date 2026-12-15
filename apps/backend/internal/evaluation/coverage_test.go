package evaluation_test

import (
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/evaluation"
)

// withNull empties one hour of the frozen weather.
func (w *workspace) withNull(date string, hour int) {
	w.t.Helper()
	w.edit(weatherFile, func(d any) { rainOf(d, date)[hour] = nil })
}

func requireHour(t *testing.T, violations []evaluation.Violation, line int, date string, hour int) {
	t.Helper()
	find(t, violations, requestsFile, line, "date "+date, "rain")
	for _, v := range violations {
		if v.Line == line && v.Date == date && v.Hour != nil && *v.Hour == hour {
			return
		}
	}
	t.Errorf("no violation for %s hour %d: %v", date, hour, violations)
}

// Line 1 asks for 08:00 to 18:00, line 2 for 17:30 to 24:00.
func TestLoadBatchRequiresRainForTheRequestedHours(t *testing.T) {
	for name, tc := range map[string]struct {
		line         int
		date         string
		spare, asked int
	}{
		"first hour":         {1, "2026-12-14", 7, 8},
		"last hour":          {1, "2026-12-14", 18, 17},
		"started first hour": {2, "2026-12-20", 16, 17},
		"until midnight":     {2, "2026-12-20", 0, 23},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorkspace(t)
			w.withNull(tc.date, tc.spare)
			w.accepted()
			w.withNull(tc.date, tc.asked)
			requireHour(t, w.rejected(), tc.line, tc.date, tc.asked)
		})
	}
}

func TestLoadBatchRequiresTheHourOfAPartialEnd(t *testing.T) {
	w := newWorkspace(t)
	w.withNull("2026-12-14", 18)
	w.changeRequest(individual, func(r map[string]any) { inside(r, "hours")["to"] = "18:01" })
	requireHour(t, w.rejected(), 1, "2026-12-14", 18)
}

// asOf is 2026-12-14, so 2026-12-20 is the last day of the forecast window.
func TestLoadBatchRequiresWeatherOnlyInsideTheForecastWindow(t *testing.T) {
	w := newWorkspace(t)
	w.changeRequest(group, func(r map[string]any) { r["dates"] = []any{"2026-12-21", "2027-01-05"} })
	w.edit(weatherFile, func(d any) { delete(days(d), "2026-12-20") })
	w.accepted()

	w.changeRequest(group, func(r map[string]any) { r["dates"] = []any{"2026-12-20", "2026-12-21"} })
	violations := w.rejected()
	for hour := 17; hour <= 23; hour++ {
		requireHour(t, violations, 2, "2026-12-20", hour)
	}
	if len(violations) != 7 {
		t.Errorf("want the 7 requested hours, got %v", violations)
	}
}

func TestLoadBatchReportsARejectedDayOnce(t *testing.T) {
	w := newWorkspace(t)
	w.edit(weatherFile, func(d any) { rainOf(d, "2026-12-14")[0] = 101 })
	violations := w.rejected()
	find(t, violations, "weather.json", 0, "date 2026-12-14")
	if len(violations) != 1 {
		t.Errorf("want one violation, got %v", violations)
	}
}
