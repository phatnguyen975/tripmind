package postgres

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/planningsql"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// BeginAgentStage keeps the draft revision current when the work for a
// selection revision started. A later claim of the same work leaves it, so an
// edit made in between stays newer than the target.
func (w PlanningAgentWork) BeginAgentStage(ctx context.Context, claim planning.AgentClaim) error {
	if !claim.ReplacesDraft() {
		return nil
	}
	return w.withCurrentClaim(ctx, claim, func(q *planningsql.Queries, id pgtype.UUID, _, _ pgtype.Timestamptz) error {
		row, err := q.ReadAgentStageInputs(ctx, id)
		if err != nil {
			return err
		}
		stored, err := readAgentStageSnapshot(row, claim)
		if err != nil || stored.Checkpoint.DraftTarget != nil {
			return err
		}
		stored.Checkpoint.DraftTarget = &planning.AgentDraftTarget{
			SelectionRevision: *claim.SelectionRevision, DraftRevision: claim.DraftRevision,
		}
		checkpoint, err := encodeAgentCheckpoint(claim, stored.Checkpoint)
		if err != nil {
			return err
		}
		return q.SaveAgentClaimedCheckpoint(ctx, planningsql.SaveAgentClaimedCheckpointParams{RunID: id, Checkpoint: checkpoint})
	})
}

func encodeAgentCheckpoint(claim planning.AgentClaim, data planning.AgentStageData) ([]byte, error) {
	return json.Marshal(planning.AgentStageCheckpoint{
		Version: 1, Stage: claim.Stage, StageRevision: claim.StageRevision, Data: data,
	})
}

// agentStageCheckpoint encodes what a commit keeps, or nil to keep the stored
// checkpoint, and writes the draft that planning.PublishAgentStage asks for.
// The result is published under the progress revision the commit takes. The
// caller holds the session and the run.
func agentStageCheckpoint(ctx context.Context, q *planningsql.Queries, id pgtype.UUID, at pgtype.Timestamptz,
	claim planning.AgentClaim, data *planning.AgentStageData, state string,
) ([]byte, error) {
	if !claim.ReplacesDraft() {
		if data == nil {
			return nil, nil
		}
		return encodeAgentCheckpoint(claim, *data)
	}
	row, err := q.ReadAgentStageInputs(ctx, id)
	if err != nil {
		return nil, err
	}
	stored, err := readAgentStageSnapshot(row, claim)
	// A run that ends because its stored stage cannot be read keeps it as it is.
	if data == nil && errors.Is(err, planning.ErrAgentCheckpointInvalid) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	next, write, err := planning.PublishAgentStage(claim, stored.Checkpoint, data, state, row.ProgressRevision+1, row.InputSnapshot)
	if err != nil || next == nil {
		return nil, err
	}
	if write != nil {
		if next.Published.AppliedDraftRevision, err = writeAgentDraft(ctx, q, at, claim, *write); err != nil {
			return nil, err
		}
	}
	if err := next.Validate(); err != nil {
		return nil, err
	}
	return encodeAgentCheckpoint(claim, *next)
}

// writeAgentDraft writes the draft and returns its new revision. It returns
// nil, leaving the draft as it is, when the draft or the inputs moved on after
// the work started.
func writeAgentDraft(ctx context.Context, q *planningsql.Queries, at pgtype.Timestamptz,
	claim planning.AgentClaim, write planning.AgentDraftWrite,
) (*int64, error) {
	draft, err := json.Marshal(write.Draft)
	if err != nil {
		return nil, err
	}
	session, err := parseUUID(claim.SessionID)
	if err != nil {
		return nil, err
	}
	creator, err := parseUUID(claim.ActorID)
	if err != nil {
		return nil, err
	}
	revisions, err := q.EditPlanningSession(ctx, planningsql.EditPlanningSessionParams{
		SessionID: session, CreatorID: creator, Basis: string(planning.DraftBasis), Expected: write.ExpectedRevision,
		ExpectedInput: &claim.InputRevision, Draft: draft, DraftStep: 1, At: at,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &revisions.DraftRevision, nil
}
