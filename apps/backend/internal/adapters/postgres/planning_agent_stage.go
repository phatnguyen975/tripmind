package postgres

import (
	"context"
	"errors"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

func (w PlanningAgentWork) LoadAgentStage(ctx context.Context, claim planning.AgentClaim) (planning.AgentStageInput, error) {
	return planning.AgentStageInput{}, errors.New("Agent stage loading is unavailable")
}

func (w PlanningAgentWork) CommitAgentStage(ctx context.Context, claim planning.AgentClaim, data *planning.AgentStageData, progress planning.AgentProgress) error {
	return errors.New("Agent stage checkpoint publication is unavailable")
}
