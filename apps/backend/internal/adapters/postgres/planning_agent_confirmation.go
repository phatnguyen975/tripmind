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

// PlanningAgentConfirmations seals selections and queues their generation.
type PlanningAgentConfirmations struct {
	Pool *pgxpool.Pool
}

// ConfirmAgentSelection follows the order of every write that adds queued work:
// authority, the pending capacity, the session, then the run.
func (s PlanningAgentConfirmations) ConfirmAgentSelection(ctx context.Context, command planning.AgentConfirmationCommand) (planning.AgentAdmissionResult, error) {
	var none planning.AgentAdmissionResult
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
	var result planning.AgentAdmissionResult
	err = pgx.BeginTxFunc(ctx, s.Pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		q := planningsql.New(tx)
		if err := lockAgentWorkspaceWriter(ctx, tx, q, before, creator); err != nil {
			return err
		}
		if err := q.LockAgentPendingCapacity(ctx); err != nil {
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
		requested, err := q.ReadAgentCandidateSelection(ctx, planningsql.ReadAgentCandidateSelectionParams{
			RunID: run, SelectionRevision: command.Revision,
		})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		replay, err := state.Confirm(command.Revision, requested.Confirmed)
		if err != nil {
			return err
		}
		if !replay {
			if err := queueAgentGeneration(ctx, q, run, command, state); err != nil {
				return err
			}
		}
		result, err = readAgentAdmissionResult(ctx, q, run, creator, session, replay)
		return err
	})
	if err != nil {
		return none, fmt.Errorf("confirm the Agent selection: %w", err)
	}
	return result, nil
}

// queueAgentGeneration seals the current revision and queues it while the
// pending work is below its bound.
func queueAgentGeneration(ctx context.Context, q *planningsql.Queries, run pgtype.UUID, command planning.AgentConfirmationCommand, state planning.AgentSelectionState) error {
	pending, err := q.CountPendingAgentRuns(ctx, int64(command.PendingLimit))
	if err != nil {
		return err
	}
	if pending >= int64(command.PendingLimit) {
		return planning.ErrAgentQueueFull
	}
	at := pgtype.Timestamptz{Time: command.At, Valid: true}
	digest := planning.AgentConfirmationDigest(command.RunID, command.Revision, state.Pinned, state.Removed)
	if err := q.SealAgentSelection(ctx, planningsql.SealAgentSelectionParams{
		RunID: run, SelectionRevision: command.Revision, ConfirmedAt: at, ConfirmationDigest: digest[:],
	}); err != nil {
		return err
	}
	stage, err := q.QueueAgentGeneration(ctx, planningsql.QueueAgentGenerationParams{RunID: run, QueuedAt: at})
	if err != nil {
		return err
	}
	return q.AppendClaimedAgentProgress(ctx, planningsql.AppendClaimedAgentProgressParams{
		RunID: run, StageRevision: stage, RecordedAt: at, Milestone: "queued",
	})
}
