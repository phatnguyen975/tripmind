package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/planningsql"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// PlanningAgentAdoptions writes a reviewed result as the draft.
type PlanningAgentAdoptions struct {
	Pool *pgxpool.Pool
	// OnEvent receives each planning event after its transaction commits.
	OnEvent func(context.Context, planning.SessionEvent)
}

// AdoptAgentResult follows the workspace write order: authority, then the
// session, then the run. It decides on the locked state and writes the draft,
// its events and the run's adoption in one transaction.
func (s PlanningAgentAdoptions) AdoptAgentResult(ctx context.Context, command planning.AgentAdoptionCommand) (planning.SessionRecord, error) {
	var none planning.SessionRecord
	edit := command.Edit
	creator, err := parseUUID(edit.CreatorID)
	if err != nil {
		return none, planning.ErrSessionNotFound
	}
	session, err := parseUUID(edit.SessionID)
	if err != nil {
		return none, planning.ErrSessionNotFound
	}
	run, err := parseUUID(command.RunID)
	if err != nil {
		return none, planning.ErrAgentRunNotFound
	}
	draft, err := json.Marshal(edit.Draft)
	if err != nil {
		return none, fmt.Errorf("encode session draft: %w", err)
	}
	// The preliminary read supplies the lock scopes, not the facts.
	sessions := PlanningSessions{Pool: s.Pool, AgentModeEnabled: true}
	before, err := sessions.FindSession(ctx, edit.CreatorID, edit.SessionID)
	if err != nil {
		return none, err
	}
	at := pgtype.Timestamptz{Time: edit.At, Valid: true}
	var record planning.SessionRecord
	var events []planning.SessionEvent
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
		current, err := sessions.find(ctx, q, edit.CreatorID, edit.SessionID)
		if err != nil {
			return err
		}
		if current.State != planning.StateOpen {
			return &planning.SessionClosedError{State: current.State, ScheduleID: current.ScheduleID}
		}
		if current.InputRevision != edit.ExpectedInputRevision || current.DraftRevision != edit.ExpectedRevision {
			record = current
			return planning.ErrRevisionStale
		}
		checkpoint, err := adoptedCheckpoint(ctx, q, run, session, creator, command.ResultRevision, edit.ExpectedRevision+1)
		if err != nil {
			return err
		}
		revisions, err := q.EditPlanningSession(ctx, planningsql.EditPlanningSessionParams{
			SessionID: session, CreatorID: creator, Basis: string(edit.Basis), Expected: edit.ExpectedRevision,
			ExpectedInput: &edit.ExpectedInputRevision, Draft: draft, DraftStep: 1, At: at,
		})
		if err != nil {
			return err
		}
		if events, err = appendEditEvents(ctx, q, session, current.Mode, edit, revisions.InputRevision, revisions.DraftRevision); err != nil {
			return err
		}
		adopted, err := q.RecordAgentResultAdoption(ctx, planningsql.RecordAgentResultAdoptionParams{RunID: run, Checkpoint: checkpoint})
		if err != nil {
			return err
		}
		if err := q.AppendClaimedAgentProgress(ctx, planningsql.AppendClaimedAgentProgressParams{
			RunID: run, StageRevision: adopted.StageRevision, RecordedAt: at, Milestone: adopted.Milestone,
		}); err != nil {
			return err
		}
		record, err = sessions.find(ctx, q, edit.CreatorID, edit.SessionID)
		return err
	})
	if errors.Is(err, planning.ErrRevisionStale) {
		return record, err
	}
	if err != nil {
		return none, fmt.Errorf("adopt the Agent result: %w", err)
	}
	reportSessionEvents(ctx, s.OnEvent, events...)
	return record, nil
}

// adoptedCheckpoint locks the run, decides the adoption on what it holds now
// and returns its checkpoint with the draft revision the result is written as.
func adoptedCheckpoint(ctx context.Context, q *planningsql.Queries, run, session, creator pgtype.UUID, resultRevision, appliedAs int64) ([]byte, error) {
	row, err := q.LockAgentSelectionRun(ctx, planningsql.LockAgentSelectionRunParams{RunID: run, SessionID: session, ActorID: creator})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, planning.ErrAgentRunNotFound
	}
	if err != nil {
		return nil, err
	}
	stored, err := q.ReadAgentStageInputs(ctx, run)
	if err != nil {
		return nil, err
	}
	checkpoint, err := planning.DecodeAgentCheckpoint(stored.Checkpoint)
	if err != nil {
		return nil, planning.ErrAgentResultNotEditable
	}
	currentRun := row.CurrentRun && row.InputRevision == row.SessionInputRevision
	if _, _, err := checkpoint.Data.Adopt(row.SelectionRevision, currentRun, resultRevision); err != nil {
		return nil, err
	}
	checkpoint.Data.Published.AppliedDraftRevision = &appliedAs
	return json.Marshal(checkpoint)
}
