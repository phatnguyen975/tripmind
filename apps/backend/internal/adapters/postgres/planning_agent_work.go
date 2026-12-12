package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

type PlanningAgentWork struct {
	Pool *pgxpool.Pool
	Now  func() time.Time
}

func (w PlanningAgentWork) Claim(ctx context.Context, limit int, lease time.Duration) (planning.AgentClaim, bool, error) {
	return planning.AgentClaim{}, false, errors.New("durable Agent work claiming is unavailable")
}

func (w PlanningAgentWork) PublishProgress(ctx context.Context, claim planning.AgentClaim, progress planning.AgentProgress) error {
	return errors.New("durable Agent progress is unavailable")
}
