package postgres

import (
	"context"
	"encoding/json"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/planningsql"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// FindAgentRunParty reads who the references of a run are. It takes no lock:
// the caller reserves its work under the current claim first.
func (w PlanningAgentWork) FindAgentRunParty(ctx context.Context, runID string) (planning.AgentRunParty, error) {
	id, err := parseUUID(runID)
	if err != nil {
		return planning.AgentRunParty{}, err
	}
	row, err := planningsql.New(w.Pool).ReadAgentRunParty(ctx, id)
	if err != nil {
		return planning.AgentRunParty{}, err
	}
	// Only the reference mapping is decoded; the snapshot also holds private caps.
	var scoped struct {
		Participants []struct {
			Ref       string `json:"ref"`
			AccountID string `json:"accountId"`
		} `json:"participants"`
	}
	if err := json.Unmarshal(row.InputSnapshot, &scoped); err != nil {
		return planning.AgentRunParty{}, planning.ErrAgentCheckpointInvalid
	}
	party := planning.AgentRunParty{
		Creator:  planning.Actor{AccountID: row.ActorID.String(), Role: row.Role, Status: row.Status},
		Accounts: make(map[string]string, len(scoped.Participants)),
	}
	if row.GroupID.Valid {
		group := row.GroupID.String()
		party.GroupID = &group
	}
	for _, participant := range scoped.Participants {
		party.Accounts[participant.Ref] = participant.AccountID
	}
	return party, nil
}

// FindAgentRunLimits reads the budget and caps pinned when the run of a tool
// call was admitted.
func (w PlanningAgentWork) FindAgentRunLimits(ctx context.Context, scope planning.AgentToolScope) (planning.AgentSpendingLimits, error) {
	var none planning.AgentSpendingLimits
	id, err := parseUUID(scope.RunID)
	if err != nil {
		return none, err
	}
	row, err := planningsql.New(w.Pool).ReadAgentRunParty(ctx, id)
	if err != nil {
		return none, err
	}
	var snapshot planning.AgentAdmissionSnapshot
	if err := json.Unmarshal(row.InputSnapshot, &snapshot); err != nil {
		return none, planning.ErrAgentCheckpointInvalid
	}
	return snapshot.SpendingLimits(), nil
}
