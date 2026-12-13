package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/planningsql"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// PlanningAgentSelections writes the creator's pins and removals.
type PlanningAgentSelections struct {
	Pool *pgxpool.Pool
}

// ReplaceAgentSelection follows the workspace write order: authority, then the
// session, then the run. It adds no queued work, so it takes no capacity lock.
func (s PlanningAgentSelections) ReplaceAgentSelection(ctx context.Context, command planning.AgentSelectionCommand) (planning.AgentSelectionView, error) {
	var none planning.AgentSelectionView
	creator, err := parseUUID(command.CreatorID)
	if err != nil {
		return none, planning.ErrSessionNotFound
	}
	session, err := parseUUID(command.SessionID)
	if err != nil {
		return none, planning.ErrSessionNotFound
	}
	run, err := parseUUID(command.RunID)
	if err != nil {
		return none, planning.ErrAgentRunNotFound
	}
	// The preliminary read supplies the lock scopes, not the facts.
	sessions := PlanningSessions{Pool: s.Pool, AgentModeEnabled: true}
	before, err := sessions.FindSession(ctx, command.CreatorID, command.SessionID)
	if err != nil {
		return none, err
	}
	var saved planning.AgentSelectionView
	err = pgx.BeginTxFunc(ctx, s.Pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		q := planningsql.New(tx)
		if err := lockAgentWorkspaceWriter(ctx, tx, q, before, creator); err != nil {
			return err
		}
		if _, err := q.LockPlanningSession(ctx, planningsql.LockPlanningSessionParams{SessionID: session, CreatorID: creator}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return planning.ErrSessionNotFound
			}
			return err
		}
		state, err := readAgentSelectionState(ctx, q, run, session, creator)
		if err != nil {
			return err
		}
		change, err := state.Replace(command.Request)
		if err != nil {
			return err
		}
		saved = change.Selection
		if !change.Revise {
			return nil
		}
		return reviseAgentSelection(ctx, q, run, change, pgtype.Timestamptz{Time: command.At, Valid: true})
	})
	if err != nil {
		return none, fmt.Errorf("replace the Agent selection: %w", err)
	}
	return saved, nil
}

func readAgentSelectionState(ctx context.Context, q *planningsql.Queries, run, session, creator pgtype.UUID) (planning.AgentSelectionState, error) {
	var none planning.AgentSelectionState
	row, err := q.LockAgentSelectionRun(ctx, planningsql.LockAgentSelectionRunParams{
		RunID: run, SessionID: session, ActorID: creator,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return none, planning.ErrAgentRunNotFound
	}
	if err != nil {
		return none, err
	}
	accounting, err := q.ReadAgentDispatchUsage(ctx, run)
	if err != nil {
		return none, err
	}
	state := planning.AgentSelectionState{
		Session: row.SessionState, SessionInputRevision: row.SessionInputRevision, RunInputRevision: row.InputRevision,
		CurrentRun: row.CurrentRun, RunState: row.State, Usage: agentUsage(accounting),
		SelectionRevision: row.SelectionRevision,
	}
	if row.ScheduleID.Valid {
		schedule := row.ScheduleID.String()
		state.ScheduleID = &schedule
	}
	if row.SelectionRevision == nil {
		return state, nil
	}
	kept, err := q.ReadAgentCandidateSelection(ctx, planningsql.ReadAgentCandidateSelectionParams{
		RunID: run, SelectionRevision: *row.SelectionRevision,
	})
	if err != nil {
		return none, err
	}
	state.Proposal, state.Confirmed = kept.Proposal, kept.Confirmed
	state.Pinned, state.Removed = kept.PinnedPlaceIds, kept.RemovedPlaceIds
	return state, nil
}

// reviseAgentSelection stores the new revision before the run points at it and
// publishes the change. Only a reopened run records a new wait for
// confirmation, so an edit does not restart the current one.
func reviseAgentSelection(ctx context.Context, q *planningsql.Queries, run pgtype.UUID, change planning.AgentSelectionChange, at pgtype.Timestamptz) error {
	if err := q.InsertRevisedAgentSelection(ctx, planningsql.InsertRevisedAgentSelectionParams{
		RunID: run, PreviousRevision: change.Selection.Revision - 1,
		PinnedPlaceIds: change.Selection.Pinned, RemovedPlaceIds: change.Selection.Removed,
	}); err != nil {
		return err
	}
	advanced, err := q.AdvanceAgentRunSelection(ctx, planningsql.AdvanceAgentRunSelectionParams{
		RunID: run, SelectionRevision: change.Selection.Revision, Reopen: change.Reopen,
	})
	if err != nil {
		return err
	}
	var waiting string
	if change.Reopen {
		waiting = "awaiting_confirmation"
	}
	return q.AppendClaimedAgentProgress(ctx, planningsql.AppendClaimedAgentProgressParams{
		RunID: run, StageRevision: advanced.StageRevision, RecordedAt: at, Milestone: advanced.Milestone, State: waiting,
	})
}
