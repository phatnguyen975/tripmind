package postgres

import (
	"context"
	"errors"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

func (w PlanningAgentWork) ReserveDispatch(ctx context.Context, claim planning.AgentClaim, request planning.AgentDispatchRequest) (planning.AgentDispatchReservation, error) {
	return planning.AgentDispatchReservation{}, errors.New("durable Agent dispatch reservation is unavailable")
}

func (w PlanningAgentWork) SettleDispatch(ctx context.Context, claim planning.AgentClaim, reservation planning.AgentDispatchReservation, settlement planning.AgentDispatchSettlement) error {
	return errors.New("durable Agent dispatch settlement is unavailable")
}
