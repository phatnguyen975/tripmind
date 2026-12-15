package evaluation_test

import (
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

const weatherFile = "data/weather.json"

func days(document any) map[string]any {
	return document.(map[string]any)["days"].(map[string]any)
}

func rainOf(document any, date string) []any {
	return days(document)[date].(map[string]any)["rain"].([]any)
}

func TestLoadBatchReadsFrozenWeather(t *testing.T) {
	weather := newWorkspace(t).accepted().Weather
	if len(weather) != 3 {
		t.Fatalf("got %d days", len(weather))
	}
	day := weather[planning.NewLocalDate(2026, time.December, 15)]
	if day[2] != nil || day[3] == nil || *day[3] != 10 {
		t.Errorf("hours = %v", day)
	}
}

// The scorer takes any number from 0 to 100. Rounding up keeps its "above 60"
// rule on the whole percents of the planner.
func TestLoadBatchRoundsRainUpToAWholePercent(t *testing.T) {
	w := newWorkspace(t)
	w.edit(weatherFile, func(d any) { copy(rainOf(d, "2026-12-15")[3:], []any{60, 60.2, 0.01, 99.5}) })
	day := w.accepted().Weather[planning.NewLocalDate(2026, time.December, 15)]
	for i, want := range []int{60, 61, 1, 100} {
		if got := day[3+i]; got == nil || *got != want {
			t.Errorf("hour %d = %v, want %d", 3+i, got, want)
		}
	}
}

func TestLoadBatchRejectsMalformedWeather(t *testing.T) {
	const date = "2026-12-20"
	for name, change := range map[string]func(d any){
		"23 values":     func(d any) { days(d)[date] = map[string]any{"rain": rainOf(d, date)[:23]} },
		"25 values":     func(d any) { days(d)[date] = map[string]any{"rain": append(rainOf(d, date), 1)} },
		"no rain":       func(d any) { days(d)[date] = map[string]any{"holiday": nil} },
		"not an object": func(d any) { days(d)[date] = []any{} },
		"above 100":     func(d any) { rainOf(d, date)[5] = 100.5 },
		"below 0":       func(d any) { rainOf(d, date)[5] = -0.5 },
		"text":          func(d any) { rainOf(d, date)[5] = "10" },
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorkspace(t)
			w.edit(weatherFile, change)
			find(t, w.rejected(), "weather.json", 0, "date "+date, "24")
		})
	}
}

func TestLoadBatchRejectsAWeatherKeyThatIsNoDate(t *testing.T) {
	w := newWorkspace(t)
	w.edit(weatherFile, func(d any) { days(d)["2026-02-30"] = days(d)["2026-12-20"] })
	find(t, w.rejected(), "weather.json", 0, "date 2026-02-30", "real date")

	w = newWorkspace(t)
	w.edit(weatherFile, func(d any) { days(d)["sentinel-key"] = days(d)["2026-12-20"] })
	v := find(t, w.rejected(), "weather.json", 0, "real date")
	if v.Date != "" {
		t.Errorf("a key that is not a date is quoted: %s", v)
	}
}

func TestLoadBatchRejectsAnUnusableWeatherFile(t *testing.T) {
	for name, damage := range map[string]func(w *workspace){
		"missing":   func(w *workspace) { w.remove(weatherFile) },
		"malformed": func(w *workspace) { w.write(weatherFile, `{"days":`) },
		"no days":   func(w *workspace) { w.write(weatherFile, `{}`) },
		"day list":  func(w *workspace) { w.write(weatherFile, `{"days": []}`) },
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorkspace(t)
			damage(w)
			find(t, w.rejected(), "weather.json", 0)
		})
	}
}
