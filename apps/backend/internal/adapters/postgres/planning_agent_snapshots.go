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

// FindAgentProposal reads the kept proposal of one of the creator's runs.
func (s PlanningAgentSnapshots) FindAgentProposal(ctx context.Context, creatorID, sessionID, runID string) (planning.AgentKeptProposal, error) {
	var none planning.AgentKeptProposal
	creator, err := parseUUID(creatorID)
	if err != nil {
		return none, planning.ErrSessionNotFound
	}
	session, err := parseUUID(sessionID)
	if err != nil {
		return none, planning.ErrSessionNotFound
	}
	run, err := parseUUID(runID)
	if err != nil {
		return none, planning.ErrAgentRunNotFound
	}
	row, err := planningsql.New(s.Pool).ReadAgentRunProposal(ctx, planningsql.ReadAgentRunProposalParams{
		RunID: run, ActorID: creator, SessionID: session,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return none, planning.ErrAgentRunNotFound
	}
	if err != nil {
		return none, err
	}
	return planning.AgentKeptProposal{
		InputRevision: row.InputRevision, InputSnapshot: row.InputSnapshot,
		ReleaseID: row.CheckedReleaseID.String(), ReleaseVersion: row.ReleaseVersion,
		Checkpoint: row.Checkpoint, SelectionRevision: row.SelectionRevision, Proposal: row.Proposal,
		Pinned: row.PinnedPlaceIds, Removed: row.RemovedPlaceIds, Confirmed: row.Confirmed,
	}, nil
}
