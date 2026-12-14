package bootstrap

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/model"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/weather"
	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// The processing time requested for one dispatch of a stage. What is
// left of the run's allowance and of its claim shortens either one. A model
// turn may take up to 60 seconds, because a proposal for a full group writes
// a score and a rationale for every traveler and place in one answer.
const (
	agentModelWindow = 60 * time.Second
	agentToolWindow  = 10 * time.Second
)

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
		proposal, generation := planningAgentProposalStage(pool, client), planningAgentGenerationStage(pool, client)
		composed.Execute = func(ctx context.Context, stage planning.AgentStage) (planning.AgentStageOutput, error) {
			if stage.Claim.Stage == "generation" {
				return generation.Execute(ctx, stage)
			}
			// The proposal stage refuses a claim of any other stage.
			return proposal.Execute(ctx, stage)
		}
		composed.Stages = []string{"proposal", "generation"}
		return composed
	}, nil
}

// planningAgentProposalStage binds the proposal stage to the model and to the
// three tools it may call.
func planningAgentProposalStage(pool *pgxpool.Pool, client *model.Client) planning.AgentProposalStage {
	catalog := planningAgentCatalog{source: places.PlanningCatalog{Store: postgres.PlaceCatalog{Pool: pool}}}
	evidence := planning.AgentPlaces{Catalog: catalog, Calendars: postgres.PlanningCalendars{Pool: pool}}
	return planning.AgentProposalStage{
		Model: client, Catalog: catalog, ModelWindow: agentModelWindow, Now: time.Now,
		Tools: planning.AgentToolGateway{Window: agentToolWindow, Handlers: map[string]planning.AgentToolHandler{
			"get_profile":   PlanningAgentProfiles(pool).Handle,
			"search_places": evidence.SearchPlaces,
			"get_menu":      evidence.Menu,
		}},
	}
}

// planningAgentGenerationStage binds the generation stage to the model, to the
// tools it may call and to the backend's mandatory checks. The checks are not
// offered to the model, so they cost the run only their own two attempts.
func planningAgentGenerationStage(pool *pgxpool.Pool, client *model.Client) planning.AgentGenerationStage {
	catalog := planningAgentCatalog{source: places.PlanningCatalog{Store: postgres.PlaceCatalog{Pool: pool}}}
	calendars := postgres.PlanningCalendars{Pool: pool}
	forecasts := PlanningForecasts(weather.NewClient(forecastConfig()))
	return planning.AgentGenerationStage{
		Model:   client,
		Places:  planning.AgentPlaces{Catalog: catalog, Calendars: calendars},
		Weather: planning.AgentWeather{Catalog: catalog, Calendars: calendars, Forecasts: forecasts, Now: time.Now},
		Checks: planning.AgentChecks{Catalog: catalog, Calendars: calendars, Forecasts: forecasts, Now: time.Now,
			Limits: postgres.PlanningAgentWork{Pool: pool}.FindAgentRunLimits},
		ModelWindow: agentModelWindow, ToolWindow: agentToolWindow, Now: time.Now,
	}
}
