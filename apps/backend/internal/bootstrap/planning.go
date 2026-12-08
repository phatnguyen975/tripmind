package bootstrap

import (
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/weather"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi/planningapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/groups"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// openMeteoBaseURL is the Open-Meteo forecast service.
const openMeteoBaseURL = "https://api.open-meteo.com"

// forecastConfig is the Open-Meteo client configuration. It leaves the HTTP
// client unset, which selects one with its own five-second timeout: a forecast
// request that several evaluations share does not follow the cancellation of
// the evaluation that started it, so only that timeout ends a hanging one.
func forecastConfig() weather.Config { return weather.Config{BaseURL: openMeteoBaseURL} }

// registerPlanning binds the planning adapters and operations to the Itinerary
// Planning routes. Like groups and Place Activity, they have no setting of
// their own: they are registered together with accounts, whose access tokens
// and account records they depend on, so the health-only configuration and a
// server without account settings expose no planning route. The server calls
// Open-Meteo for rain forecasts when it evaluates an outdoor stop.
func registerPlanning(router *gin.Engine, pool *pgxpool.Pool, settings accountSettings) {
	planningapi.RegisterRoutes(router, planningServices(pool, settings))
}

// planningServices composes the planning operations.
func planningServices(pool *pgxpool.Pool, settings accountSettings) planningapi.Services {
	facts := places.PlanningFacts{Store: postgres.PlaceCatalog{Pool: pool}}
	evaluator := planning.Evaluator{
		Evidence: planning.Evidence{
			Releases:  facts,
			Calendars: postgres.PlanningCalendars{Pool: pool},
			Display:   facts,
		},
		Groups:    PlanningGroups(groups.GroupPlanning{Store: postgres.TravelGroups{Pool: pool}}),
		Forecasts: PlanningForecasts(weather.NewClient(forecastConfig())),
		Now:       time.Now,
	}
	choices := PlanningGroupChoices(groups.GroupTripParticipants{Store: postgres.TravelGroups{Pool: pool}})
	saves := planning.Saves{
		Evaluator: evaluator, Sessions: postgres.PlanningSessions{Pool: pool},
		Store: postgres.PlanningSchedules{Pool: pool}, Releases: facts, Choices: choices,
		MemberGroups: PlanningMemberGroups(groups.GroupPlanning{Store: postgres.TravelGroups{Pool: pool}}),
	}
	return planningapi.Services{
		Authorization: accounts.Authorization{
			Tokens: accounts.NewAccessTokens(settings.accessTokenKey),
			Store:  postgres.AccountSessions{Pool: pool},
		},
		Start:         planning.SessionStart{Evaluator: evaluator, Store: postgres.PlanningSessions{Pool: pool}, Choices: choices},
		Sessions:      planning.Sessions{Evaluator: evaluator, Store: postgres.PlanningSessions{Pool: pool}, Choices: choices},
		Schedules:     saves,
		ScheduleViews: saves,
		ScheduleList:  saves,
	}
}
