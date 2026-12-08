package bootstrap

import (
	"context"
	"fmt"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/weather"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/groups"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// PlanningGroups binds groups.GroupPlanning to the group port of Itinerary
// Planning. The actor passes through unchanged, so the group operation
// authorizes it exactly as it does for the group view. Nothing is cached.
func PlanningGroups(source groups.GroupPlanning) planning.GroupInputsSource {
	return planningGroups{source: source}
}

type planningGroups struct{ source groups.GroupPlanning }

func (p planningGroups) Read(ctx context.Context, actor planning.Actor, groupID string) (planning.GroupInputs, error) {
	inputs, err := p.source.Read(ctx, groups.Actor{AccountID: actor.AccountID, Role: actor.Role, Status: actor.Status}, groupID)
	if err != nil {
		return planning.GroupInputs{}, err
	}
	out := planning.GroupInputs{GroupBudgetVnd: inputs.GroupBudgetVnd, Members: make([]planning.GroupMember, len(inputs.Members))}
	for i, member := range inputs.Members {
		out.Members[i] = planning.GroupMember{
			AccountID: member.AccountID, DisplayName: member.DisplayName, Eligible: member.Eligible, PersonalCapVnd: member.PersonalCapVnd,
		}
	}
	return out, nil
}

// PlanningForecasts binds the Open-Meteo client to the forecast port of
// Itinerary Planning.
func PlanningForecasts(client *weather.Client) planning.ForecastSource {
	return planningForecasts{client: client}
}

type planningForecasts struct{ client *weather.Client }

func (p planningForecasts) Forecast(ctx context.Context, latitude, longitude float64) (planning.CellForecast, error) {
	forecast, err := p.client.Forecast(ctx, latitude, longitude)
	if err != nil {
		return planning.CellForecast{}, err
	}
	hours := make(map[planning.LocalHour]int, len(forecast.RainPercent))
	for hour, percent := range forecast.RainPercent {
		date, err := time.Parse(time.DateOnly, hour.Date)
		if err != nil {
			return planning.CellForecast{}, fmt.Errorf("forecast hour date %q: %w", hour.Date, err)
		}
		hours[planning.LocalHour{Date: planning.NewLocalDate(date.Year(), date.Month(), date.Day()), Hour: hour.Hour}] = percent
	}
	return planning.CellForecast{
		Provider:          forecast.Provider,
		RequestedLatitude: forecast.RequestedLatitude, RequestedLongitude: forecast.RequestedLongitude,
		GridLatitude: forecast.GridLatitude, GridLongitude: forecast.GridLongitude,
		RetrievedAt: forecast.RetrievedAt, RainPercent: hours,
	}, nil
}
