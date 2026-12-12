package postgres

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

type PlanningAgentAdmissions struct {
	Pool *pgxpool.Pool
}

func (a PlanningAgentAdmissions) AdmitAgentRun(context.Context, planning.AgentAdmissionCommand) (string, error) {
	return "", nil
}
