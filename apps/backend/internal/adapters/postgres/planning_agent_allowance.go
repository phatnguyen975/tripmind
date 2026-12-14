package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/planningsql"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// PlanningAgentAllowances reads daily Agent Mode allowance settings and usage
// counts from PostgreSQL without taking locks.
type PlanningAgentAllowances struct {
	Pool *pgxpool.Pool
}

// ReadDailyAllowance returns the configured daily limit for scope and the
// owner's admitted count on localDate (0 when no counter row exists).
func (a PlanningAgentAllowances) ReadDailyAllowance(ctx context.Context, scope planning.AgentUsageScope, ownerID string, localDate time.Time) (int, int, error) {
	ownerUUID, err := parseUUID(ownerID)
	if err != nil {
		return 0, 0, fmt.Errorf("parse allowance owner id: %w", err)
	}
	q := planningsql.New(a.Pool)
	dailyLimit, err := q.ReadAgentQuotaLimit(ctx, string(scope))
	if err != nil {
		return 0, 0, fmt.Errorf("read agent quota limit: %w", err)
	}

	dateParam := pgtype.Date{Time: localDate, Valid: true}
	var used int32
	switch scope {
	case planning.AgentUsageScopeIndividual:
		used, err = q.ReadIndividualDailyUsage(ctx, planningsql.ReadIndividualDailyUsageParams{
			AccountID: ownerUUID,
			LocalDate: dateParam,
		})
	case planning.AgentUsageScopeGroup:
		used, err = q.ReadGroupDailyUsage(ctx, planningsql.ReadGroupDailyUsageParams{
			GroupID:   ownerUUID,
			LocalDate: dateParam,
		})
	default:
		return 0, 0, fmt.Errorf("unsupported agent usage scope %q", scope)
	}
	if err != nil {
		return 0, 0, fmt.Errorf("read daily usage counter: %w", err)
	}
	return int(dailyLimit), int(used), nil
}
