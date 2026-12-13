package bootstrap

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// PlanningAgentChecks binds compute_cost and validate_plan to the pinned
// release and calendars. The stage owner adds them to the Agent tool gateway
// and supplies the run's budget and caps.
func PlanningAgentChecks(pool *pgxpool.Pool, forecasts planning.ForecastSource,
	limits func(context.Context, planning.AgentToolScope) (planning.AgentSpendingLimits, error), now func() time.Time,
) map[string]planning.AgentToolHandler {
	checks := planning.AgentChecks{
		Catalog:   planningAgentCatalog{source: places.PlanningCatalog{Store: postgres.PlaceCatalog{Pool: pool}}},
		Calendars: postgres.PlanningCalendars{Pool: pool},
		Limits:    limits, Forecasts: forecasts, Now: now,
	}
	return map[string]planning.AgentToolHandler{"compute_cost": checks.ComputeCost, "validate_plan": checks.ValidatePlan}
}
