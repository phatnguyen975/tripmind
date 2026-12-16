package planning

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning/internal/domain"
)

// AgentWeather serves get_weather from the run's pinned calendars and the
// Planning Evidence forecasts.
type AgentWeather struct {
	Catalog   AgentCatalog
	Calendars AgentCalendars
	// ForecastPlaces names the places whose rain a stage needs, such as the
	// places of its confirmed selection. The stage owner supplies it.
	ForecastPlaces func(context.Context, AgentToolScope) ([]string, error)
	Forecasts      ForecastSource
	Now            func() time.Time
}

type agentWeatherHour struct {
	Hour        int    `json:"hour"`
	Coverage    string `json:"coverage"`
	RainPercent *int   `json:"rainPercent"`
}

type agentPlaceForecast struct {
	Place string             `json:"place"`
	Hours []agentWeatherHour `json:"hours"`
}

type agentWeatherDay struct {
	Date             string               `json:"date"`
	CalendarCoverage bool                 `json:"calendarCoverage"`
	Holiday          *string              `json:"holiday"`
	Forecasts        []agentPlaceForecast `json:"forecasts"`
}

// Handle is the AgentToolHandler of get_weather. It answers each asked date
// with the pinned holiday evidence and the rain of the outdoor places the stage
// needs. An hour inside the forecast horizon without a value is unavailable,
// and a forecast is read only when an asked hour is inside the horizon.
func (w AgentWeather) Handle(ctx context.Context, scope AgentToolScope, arguments json.RawMessage) (json.RawMessage, AgentToolRejection, error) {
	if w.ForecastPlaces == nil || w.Forecasts == nil || w.Now == nil {
		return nil, "", fmt.Errorf("agent weather sources: %w", errAgentToolNotConfigured)
	}
	var named struct {
		Date string   `json:"date"`
		Hour *float64 `json:"hour"`
	}
	if err := json.Unmarshal(arguments, &named); err != nil {
		return nil, "", fmt.Errorf("decode weather arguments: %w", err)
	}
	date, err := parseLocalDate(named.Date)
	if err != nil {
		return nil, "", fmt.Errorf("weather date: %w", err)
	}
	dates := []LocalDate{date}
	var tripHours map[LocalDate][24]bool
	if scope.CandidatePlaceIDs != nil {
		tripDates, err := agentTripDates(scope.Days)
		if err != nil {
			return nil, "", fmt.Errorf("weather date: %w", err)
		}
		if !slices.Contains(tripDates, date) {
			return nil, AgentToolResourceNotAllowed, nil
		}
		if named.Hour == nil {
			dates = tripDates
		}
		tripHours, err = agentTripWeatherHours(scope.Days)
		if err != nil {
			return nil, "", err
		}
		if named.Hour != nil && !tripHours[date][int(*named.Hour)] {
			return nil, AgentToolResourceNotAllowed, nil
		}
	}
	var hours []int
	if named.Hour != nil {
		hours = []int{int(*named.Hour)}
	} else {
		for hour := range 24 {
			hours = append(hours, hour)
		}
	}
	hoursOn := func(date LocalDate) []int {
		if tripHours == nil {
			return hours
		}
		mask := tripHours[date]
		return slices.DeleteFunc(slices.Clone(hours), func(hour int) bool { return !mask[hour] })
	}

	calendars, err := agentCalendarReleases(ctx, w.Calendars, scope)
	if err != nil || len(calendars) != len(scope.CalendarPins) {
		return nil, unavailable(err), err
	}
	release, err := releasePlaces(ctx, w.Catalog, scope)
	if err != nil || len(release) == 0 {
		return nil, unavailable(err), err
	}
	outdoor, coordinates, found, err := w.outdoorPlaces(ctx, scope, release)
	if err != nil || !found {
		return nil, unavailable(err), err
	}

	now := localInstant(w.Now())
	inHorizon := func(date LocalDate, hour int) bool {
		return len(domain.ForecastHoursInHorizon("", now, date, Stop{StartMinute: hour * 60, EndMinute: hour*60 + 60})) > 0
	}
	cells := map[forecastCell]*cellRead{}
	if slices.ContainsFunc(dates, func(date LocalDate) bool {
		return slices.ContainsFunc(hoursOn(date), func(hour int) bool { return inHorizon(date, hour) })
	}) {
		cells = Evaluator{Forecasts: w.Forecasts}.cellForecasts(ctx, outdoor, coordinates)
	}
	if err := ctx.Err(); err != nil {
		return nil, "", fmt.Errorf("retrieve forecasts: %w", err)
	}

	result := struct {
		Days []agentWeatherDay `json:"days"`
	}{make([]agentWeatherDay, len(dates))}
	for i, date := range dates {
		hours := hoursOn(date)
		day := agentWeatherDay{Date: date.String(), Forecasts: []agentPlaceForecast{}}
		for _, calendar := range calendars {
			if date.Before(calendar.CoversFrom) || calendar.CoversTo.Before(date) {
				continue
			}
			day.CalendarCoverage = true
			if name, holiday := calendar.Holidays[date]; holiday {
				day.Holiday = &name
			}
		}
		for _, place := range outdoor {
			forecast := agentPlaceForecast{Place: string(place), Hours: make([]agentWeatherHour, len(hours))}
			for j, hour := range hours {
				answer := agentWeatherHour{Hour: hour, Coverage: "outOfHorizon"}
				if inHorizon(date, hour) {
					answer.Coverage = "unavailable"
					if read := cells[cellOf(coordinates[place])]; read.err == nil {
						if percent, ok := read.forecast.RainPercent[LocalHour{Date: date, Hour: hour}]; ok {
							answer.Coverage, answer.RainPercent = "available", &percent
						}
					}
				}
				forecast.Hours[j] = answer
			}
			day.Forecasts = append(day.Forecasts, forecast)
		}
		result.Days[i] = day
	}
	return agentResult(result)
}

// agentTripWeatherHours includes every hour touched by a trip window, including
// the next civil day when a window crosses midnight.
func agentTripWeatherHours(days []DayDocument) (map[LocalDate][24]bool, error) {
	result := make(map[LocalDate][24]bool, len(days))
	for _, day := range days {
		date, err := parseLocalDate(day.Date)
		if err != nil {
			return nil, fmt.Errorf("weather date: %w", err)
		}
		for hour := day.OpensAtMinute / 60; hour*60 < day.ClosesAtMinute; hour++ {
			civil := date.AddDays(hour / 24)
			coverage := result[civil]
			coverage[hour%24] = true
			result[civil] = coverage
		}
	}
	return result, nil
}

// outdoorPlaces are the outdoor places among those the stage needs, which are
// the only ones rain matters to. It reports false when one of the places is not
// in the pinned release.
func (w AgentWeather) outdoorPlaces(ctx context.Context, scope AgentToolScope, release []AgentPlace) (
	[]PlaceID, map[PlaceID]Coordinates, bool, error,
) {
	needed, err := w.ForecastPlaces(ctx, scope)
	if err != nil {
		return nil, nil, false, fmt.Errorf("read the forecast places: %w", err)
	}
	byID := make(map[string]AgentPlace, len(release))
	for _, place := range release {
		byID[place.Facts.ID] = place
	}
	var outdoor []PlaceID
	coordinates := map[PlaceID]Coordinates{}
	for _, id := range needed {
		place, found := byID[id]
		if !found {
			return nil, nil, false, nil
		}
		if _, listed := coordinates[PlaceID(id)]; !listed && place.Facts.Outdoor {
			outdoor = append(outdoor, PlaceID(id))
			coordinates[PlaceID(id)] = Coordinates{Latitude: place.Facts.Latitude, Longitude: place.Facts.Longitude}
		}
	}
	return outdoor, coordinates, true, nil
}
