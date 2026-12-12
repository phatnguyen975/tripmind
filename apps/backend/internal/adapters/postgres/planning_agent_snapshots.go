package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/planningsql"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

type PlanningAgentSnapshots struct {
	Pool *pgxpool.Pool
}

func (s PlanningAgentSnapshots) FindAgentRun(ctx context.Context, creatorID, sessionID, runID string) (planning.AgentAdmissionResult, error) {
	creator, err := parseUUID(creatorID)
	if err != nil {
		return planning.AgentAdmissionResult{}, planning.ErrSessionNotFound
	}
	session, err := parseUUID(sessionID)
	if err != nil {
		return planning.AgentAdmissionResult{}, planning.ErrSessionNotFound
	}
	run, err := parseUUID(runID)
	if err != nil {
		return planning.AgentAdmissionResult{}, planning.ErrAgentRunNotFound
	}
	result, err := readAgentAdmissionResult(ctx, planningsql.New(s.Pool), run, creator, session, false)
	if errors.Is(err, pgx.ErrNoRows) {
		return planning.AgentAdmissionResult{}, planning.ErrAgentRunNotFound
	}
	return result, err
}
