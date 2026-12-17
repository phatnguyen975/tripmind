package planning

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

// The processing time requested for one dispatch of a stage. What is left of
// the run's allowance and of its claim shortens either one. A model turn may
// take up to 60 seconds, because a proposal for a full group writes a score
// and a rationale for every traveler and place in one answer.
const (
	AgentModelWindow = 60 * time.Second
	AgentToolWindow  = 10 * time.Second
)

// AgentStagePorts are what an entry point supplies to run the planning stages.
type AgentStagePorts struct {
	Debug *slog.Logger
	Model AgentModel
	// Catalog reads the run's pinned release for the backend's own checks.
	Catalog AgentCatalog
	// Profile serves get_profile.
	Profile AgentToolHandler
	// Places serves search_places, get_menu and get_travel_time.
	Places AgentPlaces
	// Weather serves get_weather.
	Weather AgentWeather
	// Checks are the backend's mandatory cost and validation checks.
	Checks AgentChecks
	// Now measures processing time.
	Now func() time.Time
}

// AgentPlanningStages are the proposal and generation stages of one entry
// point. Every entry point composes them here, so they offer the same tools
// within the same windows.
type AgentPlanningStages struct {
	debug      *slog.Logger
	Proposal   AgentProposalStage
	Generation AgentGenerationStage
}

// NewAgentPlanningStages binds both stages to the supplied ports. The
// mandatory checks are not offered to the model, so they cost a run only their
// own two attempts.
func NewAgentPlanningStages(ports AgentStagePorts) AgentPlanningStages {
	return AgentPlanningStages{
		debug: ports.Debug,
		Proposal: AgentProposalStage{
			Model: ports.Model, Catalog: ports.Catalog, Calendars: ports.Places.Calendars, ModelWindow: AgentModelWindow, Now: ports.Now,
			Tools: AgentToolGateway{Window: AgentToolWindow, Handlers: map[string]AgentToolHandler{
				"get_profile":   ports.Profile,
				"search_places": ports.Places.SearchPlaces,
				"get_menu":      ports.Places.Menu,
			}},
		},
		Generation: AgentGenerationStage{
			Model: ports.Model, Places: ports.Places, Weather: ports.Weather, Checks: ports.Checks,
			ModelWindow: AgentModelWindow, ToolWindow: AgentToolWindow, Now: ports.Now,
		},
	}
}

// Execute runs the stage that the claim names, as the Execute of an
// AgentStageRunner.
func (s AgentPlanningStages) Execute(ctx context.Context, stage AgentStage) (out AgentStageOutput, err error) {
	if s.debug != nil {
		logger := s.debug.With("run_id", stage.Claim.RunID, "stage", stage.Claim.Stage)
		ctx = context.WithValue(ctx, agentDebugKey{}, logger)
		started := time.Now()
		defer func() {
			outcome := out.Progress.Outcome
			var limit AgentLimit
			if errors.As(err, &limit) {
				outcome = string(limit)
			} else if err != nil {
				outcome = "stageError"
			}
			AgentDebug(ctx, "planning stage ended", slog.String("state", out.Progress.State),
				slog.String("outcome", outcome), slog.Int64("duration_ms", time.Since(started).Milliseconds()))
		}()
	}
	if stage.Claim.Stage == "generation" {
		return s.Generation.Execute(ctx, stage)
	}
	// The proposal stage refuses a claim of any other stage.
	return s.Proposal.Execute(ctx, stage)
}
