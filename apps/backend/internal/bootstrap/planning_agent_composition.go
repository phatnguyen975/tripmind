package bootstrap

import (
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/model"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/weather"
	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// The processing window of a model dispatch, which every entry point shares.
const agentModelWindow = planning.AgentModelWindow

// planningStages supplies the stages that a server runs, once it has a pool.
// Supplied stages are kept. Otherwise Agent Mode with a configured model admits
// runs under the pinned bundle and runs both stages, and without a model
// it only admits them. An incomplete model configuration is an error.
func planningStages(get config.Settings, agent config.AgentPlanningConfig, supplied AgentStages) (func(*pgxpool.Pool) AgentStages, error) {
	given := supplied.ProfileVersion != "" || supplied.ResolveProfile != nil || supplied.Execute != nil
	if !agent.Enabled || given || !get.AgentModelConfigured() {
		return func(*pgxpool.Pool) AgentStages { return supplied }, nil
	}
	settings, err := get.AgentModel()
	if err != nil {
		return nil, err
	}
	client, stages, err := PlanningAgentModel(settings, planning.AgentPromptRevision)
	if err != nil {
		return nil, err
	}
	return func(pool *pgxpool.Pool) AgentStages {
		composed := stages
		ports := planningAgentStagePorts(pool, client)
		if get("GIN_MODE") == "debug" {
			ports.Debug = slog.Default()
		}
		composed.Execute = planning.NewAgentPlanningStages(ports).Execute
		composed.Stages = []string{"proposal", "generation"}
		return composed
	}, nil
}

// planningAgentStagePorts binds the ports of the shared stages to PostgreSQL,
// the forecast provider and the model.
func planningAgentStagePorts(pool *pgxpool.Pool, client *model.Client) planning.AgentStagePorts {
	catalog := planningAgentCatalog{source: places.PlanningCatalog{Store: postgres.PlaceCatalog{Pool: pool}}}
	calendars := postgres.PlanningCalendars{Pool: pool}
	forecasts := PlanningForecasts(weather.NewClient(forecastConfig()))
	return planning.AgentStagePorts{
		Model: client, Catalog: catalog, Profile: PlanningAgentProfiles(pool).Handle,
		Places:  planning.AgentPlaces{Catalog: catalog, Calendars: calendars},
		Weather: planning.AgentWeather{Catalog: catalog, Calendars: calendars, Forecasts: forecasts, Now: time.Now},
		Checks: planning.AgentChecks{Catalog: catalog, Calendars: calendars, Forecasts: forecasts, Now: time.Now,
			Limits: postgres.PlanningAgentWork{Pool: pool}.FindAgentRunLimits},
		Now: time.Now,
	}
}
