package evaluation

import (
	"maps"
	"path/filepath"
	"regexp"
	"slices"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

const weatherName = "weather.json"

var dateShape = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// frozenWeather is what loadWeather could read of weather.json.
type frozenWeather struct {
	// readable is false when the file as a whole was rejected.
	readable bool
	days     map[planning.LocalDate]HourlyRain
	// rejected holds the dates already reported.
	rejected map[planning.LocalDate]bool
}

func loadWeather(dir string, r *report) frozenWeather {
	path := filepath.Join(dir, weatherName)
	weather := frozenWeather{days: map[planning.LocalDate]HourlyRain{}, rejected: map[planning.LocalDate]bool{}}
	document, ok := readDocument(path, r)
	if !ok {
		return weather
	}
	root, _ := document.(object)
	days, ok := root["days"].(object)
	if !ok {
		r.file(path, `the file must hold a "days" object`)
		return weather
	}
	weather.readable = true
	for _, key := range slices.Sorted(maps.Keys(days)) {
		date, ok := civilDate(key)
		if !ok {
			// A key is quoted only when it has the shape of a date.
			v := Violation{File: path, Rule: `every key of "days" must be a real date`}
			if dateShape.MatchString(key) {
				v.Date = key
			}
			r.add(v)
			continue
		}
		rain, ok := hourlyRain(days[key])
		if !ok {
			weather.rejected[date] = true
			r.add(Violation{File: path, Date: key, Rule: `"rain" must hold 24 values, each a whole number from 0 to 100 or null`})
			continue
		}
		weather.days[date] = rain
	}
	return weather
}

func hourlyRain(value any) (HourlyRain, bool) {
	var rain HourlyRain
	day, _ := value.(object)
	values, ok := day["rain"].([]any)
	if !ok || len(values) != len(rain) {
		return rain, false
	}
	for hour, entry := range values {
		if entry == nil {
			continue
		}
		n, ok := integer(entry, 0, 100)
		if !ok {
			return rain, false
		}
		percent := int(n)
		rain[hour] = &percent
	}
	return rain, true
}
