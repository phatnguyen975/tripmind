package bootstrap

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// PlanningAgentEvidence binds the tools that read pinned planning evidence:
// search_places, get_menu, get_travel_time and get_weather. The stage owner
// adds them to the Agent tool gateway and names, in forecastPlaces, the places
// whose rain its stage needs.
func PlanningAgentEvidence(pool *pgxpool.Pool, forecasts planning.ForecastSource,
	forecastPlaces func(context.Context, planning.AgentToolScope) ([]string, error), now func() time.Time,
) map[string]planning.AgentToolHandler {
	catalog := planningAgentCatalog{source: places.PlanningCatalog{Store: postgres.PlaceCatalog{Pool: pool}}}
	calendars := postgres.PlanningCalendars{Pool: pool}
	tools := planning.AgentPlaces{Catalog: catalog, Calendars: calendars}
	weather := planning.AgentWeather{Catalog: catalog, Calendars: calendars,
		ForecastPlaces: forecastPlaces, Forecasts: forecasts, Now: now}
	return map[string]planning.AgentToolHandler{
		"search_places":   tools.SearchPlaces,
		"get_menu":        tools.Menu,
		"get_travel_time": tools.TravelTime,
		"get_weather":     weather.Handle,
	}
}

// planningAgentCatalog binds places.PlanningCatalog to the catalog port of the
// Agent evidence tools.
type planningAgentCatalog struct{ source places.PlanningCatalog }

func (c planningAgentCatalog) Places(ctx context.Context, releaseID string) ([]planning.AgentPlace, error) {
	read, err := c.source.Places(ctx, releaseID)
	if err != nil {
		return nil, err
	}
	out := make([]planning.AgentPlace, len(read))
	for i, place := range read {
		out[i] = planning.AgentPlace{Facts: place.Place, Type: place.TypeCode, District: place.District,
			Description: place.Description, PriceLevel: place.PriceLevel, Options: place.Options}
	}
	return out, nil
}

func (c planningAgentCatalog) TravelMinutes(ctx context.Context, releaseID string, placeIDs []string) (map[planning.Leg]int, error) {
	read, err := c.source.TravelMinutes(ctx, releaseID, placeIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[planning.Leg]int, len(read))
	for leg, minutes := range read {
		out[planning.Leg{From: planning.PlaceID(leg.From), To: planning.PlaceID(leg.To)}] = minutes
	}
	return out, nil
}
