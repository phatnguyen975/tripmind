package bootstrap

import (
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/model"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// The processing time requested for one dispatch of the proposal stage. What is
// left of the run's allowance and of its claim shortens either one.
const (
	agentModelWindow = 30 * time.Second
	agentToolWindow  = 10 * time.Second
)

// planningStages supplies the stages that a server runs, once it has a pool.
// Supplied stages are kept. Otherwise Agent Mode with a configured model admits
// runs under the pinned bundle and runs its proposal stage, and without a model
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
	client, stages, err := PlanningAgentModel(settings, planning.AgentProposalPromptRevision)
	if err != nil {
		return nil, err
	}
	return func(pool *pgxpool.Pool) AgentStages {
		composed := stages
		composed.Execute = planningAgentProposalStage(pool, client).Execute
		// A confirmed run stays queued until a server composes generation.
		composed.Stages = []string{"proposal"}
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
