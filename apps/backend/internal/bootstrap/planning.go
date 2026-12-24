package bootstrap

import (
	"cmp"
	"context"
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/weather"
	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/executor"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi/planningapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/groups"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
	"go.opentelemetry.io/otel"
)

// openMeteoBaseURL is the Open-Meteo forecast service.
const openMeteoBaseURL = "https://api.open-meteo.com"

// forecastConfig is the Open-Meteo client configuration. It leaves the HTTP
// client unset, which selects one with its own five-second timeout: a forecast
// request that several evaluations share does not follow the cancellation of
// the evaluation that started it, so only that timeout ends a hanging one.
func forecastConfig() weather.Config { return weather.Config{BaseURL: openMeteoBaseURL} }

// AgentStages supplies the provider profile lookup and stage implementation.
type AgentStages struct {
	// ProfileVersion is the version runs are admitted under. Empty keeps the
	// configured label, for admission without a stage implementation.
	ProfileVersion string
	ResolveProfile func(context.Context, string) (planning.AgentExecutionProfile, error)
	Execute        func(context.Context, planning.AgentStage) (planning.AgentStageOutput, error)
	// Stages are the run stages that Execute runs; nil means all of them.
	Stages []string
	// Now overrides time.Now for isolated test harnesses when non-nil.
	Now func() time.Time
}

func registerPlanning(ctx context.Context, router *gin.Engine, pool *pgxpool.Pool,
	settings accountSettings, agent config.AgentPlanningConfig, stages AgentStages,
) func() {
	var wake, stop func()
	// The stage runner publishes saved progress here and the streams follow it.
	signals := &planning.AgentProgressSignals{}
	if agent.Enabled && stages.ResolveProfile != nil && stages.Execute != nil {
		store := postgres.PlanningAgentWork{
			Pool: pool, Now: time.Now, Stages: stages.Stages,
			ProfileVersion: cmp.Or(stages.ProfileVersion, agent.ProfileVersion),
		}
		runner := planning.AgentStageRunner{
			Store: store, Now: time.Now,
			ResolveProfile: stages.ResolveProfile, Execute: stages.Execute,
			Evidence: planningRunEvidence(slog.Default(), otel.Tracer("tripmind/planning"), otel.Meter("tripmind/planning")),
			Notify:   signals.Publish,
		}
		const lease = planning.AgentProcessingLimit + 15*time.Second
		wake, stop = executor.StartPlanning(ctx, agent.ProcessingLimit, lease, time.Second, runner.RunOne)
	}
	services := planningServices(pool, settings, agent, stages, wake)
	if agent.Enabled {
		// ctx ends when the server is told to stop, which closes the streams
		// before the server waits for its requests.
		services.AgentProgress = &planning.AgentProgressFollower{
			Snapshots: *services.AgentSnapshots, Signals: signals, Now: time.Now,
		}
		services.AgentStreams = planningapi.AgentStreamBounds{Shutdown: ctx}
		services.AgentReadMetrics = planningReadMetrics(otel.Meter("tripmind/planning"))
	}
	planningapi.RegisterRoutes(router, services)
	return stop
}

// planningServices composes the planning operations.
func planningServices(pool *pgxpool.Pool, settings accountSettings, agent config.AgentPlanningConfig, stages AgentStages, wake func()) planningapi.Services {
	now := stages.Now
	if now == nil {
		now = time.Now
	}
	facts := places.PlanningFacts{Store: postgres.PlaceCatalog{Pool: pool}}
	evaluator := planning.Evaluator{
		Evidence: planning.Evidence{
			Releases:  facts,
			Calendars: postgres.PlanningCalendars{Pool: pool},
			Display:   facts,
		},
		Groups:    PlanningGroups(groups.GroupPlanning{Store: postgres.TravelGroups{Pool: pool}}),
		Forecasts: PlanningForecasts(weather.NewClient(forecastConfig())),
		Now:       now,
	}
	choices := PlanningGroupChoices(groups.GroupTripParticipants{Store: postgres.TravelGroups{Pool: pool}})
	// Runs that a workspace write cancels report the same terminal evidence
	// as the runs the executor finishes.
	cancelled := planningRunEvidence(slog.Default(), otel.Tracer("tripmind/planning"), otel.Meter("tripmind/planning"))
	onEvent := planningSessionEvents(slog.Default())
	sessions := postgres.PlanningSessions{Pool: pool, AgentModeEnabled: agent.Enabled, OnAgentRunCancelled: cancelled, OnEvent: onEvent}
	saves := planning.Saves{
		Evaluator: evaluator, Sessions: sessions,
		Store: postgres.PlanningSchedules{Pool: pool, OnAgentRunCancelled: cancelled, OnEvent: onEvent}, Releases: facts, Choices: choices,
		MemberGroups: PlanningMemberGroups(groups.GroupPlanning{Store: postgres.TravelGroups{Pool: pool}}),
	}
	services := planningapi.Services{
		Authorization: accounts.Authorization{
			Tokens: accounts.NewAccessTokens(settings.accessTokenKey),
			Store:  postgres.AccountSessions{Pool: pool},
		},
		Start:                     planning.SessionStart{Evaluator: evaluator, Store: sessions, Choices: choices, AgentModeEnabled: agent.Enabled},
		Sessions:                  planning.Sessions{Evaluator: evaluator, Store: sessions, Choices: choices},
		Schedules:                 saves,
		ScheduleViews:             saves,
		ScheduleList:              saves,
		SharedScheduleEvaluations: saves,
		SharedScheduleUpdates:     saves,
		AgentUsageLimits: planning.AgentUsageLimitsService{
			Store:          postgres.PlanningAgentUsageLimits{Pool: pool},
			Now:            now,
			OnLimitChanged: planningQuotaLimitChanged(slog.Default(), otel.Tracer("tripmind/planning"), otel.Meter("tripmind/planning")),
		},
	}
	if agent.Enabled {
		services.AgentSnapshots = &planning.AgentSnapshots{
			Sessions: sessions, Groups: evaluator.Groups, Runs: postgres.PlanningAgentSnapshots{Pool: pool},
		}
		services.AgentAllowance = planning.AgentAllowanceReader{
			Sessions:   sessions,
			Groups:     evaluator.Groups,
			Allowances: postgres.PlanningAgentAllowances{Pool: pool},
			Now:        now,
		}
		services.AgentProposals = &planning.AgentProposals{
			Runs: *services.AgentSnapshots, Proposals: postgres.PlanningAgentSnapshots{Pool: pool},
			Releases: facts, Display: facts,
		}
		services.AgentResults = &planning.AgentResults{
			Runs: *services.AgentSnapshots, Results: postgres.PlanningAgentSnapshots{Pool: pool},
			Releases: facts, Display: facts,
		}
		services.AgentAdoptions = &planning.AgentResultAdoptions{
			Sessions: planning.Sessions{Evaluator: evaluator, Store: sessions, Choices: choices}, Runs: *services.AgentSnapshots,
			Results: postgres.PlanningAgentSnapshots{Pool: pool},
			Store:   postgres.PlanningAgentAdoptions{Pool: pool, OnEvent: onEvent},
		}
		services.AgentSelections = &planning.AgentSelections{
			Runs: *services.AgentSnapshots, Store: postgres.PlanningAgentSelections{Pool: pool}, Now: now,
		}
		services.AgentConfirmations = &planning.AgentConfirmations{
			Runs: *services.AgentSnapshots, Store: postgres.PlanningAgentConfirmations{Pool: pool}, Now: now,
			PendingLimit: agent.PendingLimit, Wake: wake,
		}
		services.AgentStart = planning.AgentAdmissions{
			Store: postgres.PlanningAgentAdmissions{Pool: pool, OnAgentRunCancelled: cancelled}, Now: now,
			OnQuotaRejected: planningQuotaRejection(slog.Default(), otel.Tracer("tripmind/planning"), otel.Meter("tripmind/planning")),
			ProfileVersion:  cmp.Or(stages.ProfileVersion, agent.ProfileVersion), PendingLimit: agent.PendingLimit,
			Wake: wake,
		}
	}
	return services
}
